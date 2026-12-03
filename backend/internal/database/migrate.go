package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	migratemysql "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

// Migrate applies pending SQL files before the application starts serving requests.
func Migrate(ctx context.Context, dsn, path string) (err error) {
	if dsn == "" {
		return errors.New("database migration requires XH_MYSQL_DSN or mysql_dsn in configuration")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		return errors.New("invalid MySQL migration DSN")
	}
	if cfg.DBName == "" {
		return errors.New("database migration requires a database name in the DSN")
	}
	// Parse the native DSN directly so passwords containing '+' or '%' stay literal.
	// Keep multi-statement execution on this temporary connection, outside the business pool.
	cfg.MultiStatements = true
	if cfg.Timeout == 0 {
		cfg.Timeout = 5 * time.Second
	}
	connector, err := mysql.NewConnector(cfg)
	if err != nil {
		return errors.New("cannot initialize MySQL migration connection")
	}
	source, err := iofs.New(os.DirFS(path), ".")
	if err != nil {
		return fmt.Errorf("open database migrations: %w", err)
	}
	defer source.Close()
	if _, err := source.First(); err != nil {
		return fmt.Errorf("no SQL migrations found: %w", err)
	}
	db := sql.OpenDB(connector)
	defer db.Close()
	conn, err := db.Conn(ctx)
	if err != nil {
		return fmt.Errorf("connect migration database: %w", err)
	}
	defer conn.Close()
	driver, err := migratemysql.WithConnection(ctx, conn, &migratemysql.Config{DatabaseName: cfg.DBName})
	if err != nil {
		return fmt.Errorf("initialize database migrations: %w", err)
	}
	runner, err := migrate.NewWithInstance("iofs", source, cfg.DBName, driver)
	if err != nil {
		return err
	}
	defer func() {
		sourceErr, databaseErr := runner.Close()
		err = errors.Join(err, sourceErr, databaseErr)
	}()
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			runner.GracefulStop <- true
		case <-done:
		}
	}()
	if err := runner.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("apply database migrations: %w", err)
	}
	return ctx.Err()
}
