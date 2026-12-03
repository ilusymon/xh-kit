package database_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"

	"xh_kit/backend/internal/database"
)

func TestMigrateRejectsInvalidConfiguration(t *testing.T) {
	for _, tc := range []struct {
		name, dsn, path, want string
	}{
		{"missing DSN", "", ".", "requires XH_MYSQL_DSN"},
		{"invalid DSN", "user:private-secret@invalid", ".", "invalid MySQL migration DSN"},
		{"missing database", "user:private-secret@tcp(localhost:3306)/", ".", "requires a database name"},
		{"missing directory", "user:p+%private-secret@tcp(localhost:3306)/kit", filepath.Join(t.TempDir(), "missing"), "open database migrations"},
		{"empty directory", "user:private-secret@tcp(localhost:3306)/kit", t.TempDir(), "no SQL migrations found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := database.Migrate(context.Background(), tc.dsn, tc.path)
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "private-secret") {
				t.Fatalf("expected safe configuration error %q, got %v", tc.want, err)
			}
		})
	}
}

func TestMigrateCanceled(t *testing.T) {
	path := t.TempDir()
	if err := os.WriteFile(filepath.Join(path, "000001_test.up.sql"), []byte("SELECT 1;"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := database.Migrate(ctx, "user:password@tcp(127.0.0.1:1)/kit", path); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation before opening the connection: %v", err)
	}
}

func TestMigrateMySQL(t *testing.T) {
	dsn := os.Getenv("XH_TEST_DSN")
	if dsn == "" {
		t.Skip("set XH_TEST_DSN to disposable MySQL with CREATE/DROP DATABASE privileges")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal("invalid XH_TEST_DSN")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	name := fmt.Sprintf("kit_migrate_test_%d", time.Now().UnixNano())
	if _, err := db.Exec("CREATE DATABASE `" + name + "` CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_bin"); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := db.Exec("DROP DATABASE `" + name + "`"); err != nil {
			t.Error(err)
		}
	}()
	cfg.DBName = name
	ctx := context.Background()
	path := filepath.Join("..", "..", "migrations")
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- database.Migrate(ctx, cfg.FormatDSN(), path)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent startup migration: %v", err)
		}
	}
	if err := database.Migrate(ctx, cfg.FormatDSN(), path); err != nil {
		t.Fatalf("repeat startup migration: %v", err)
	}
	target, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	var count, version int
	var dirty bool
	if err := target.QueryRow("SELECT COUNT(*) FROM ingredient").Scan(&count); err != nil || count != 17 {
		t.Fatalf("baseline dictionary: count=%d err=%v", count, err)
	}
	if err := target.QueryRow("SELECT version, dirty FROM schema_migrations").Scan(&version, &dirty); err != nil || version != 5 || dirty {
		t.Fatalf("migration state: version=%d dirty=%v err=%v", version, dirty, err)
	}
	failing := t.TempDir()
	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(path, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(failing, entry.Name()), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(failing, "000006_failure.up.sql"), []byte("CREATE TABLE migration_probe (id INT); INSERT INTO migration_probe VALUES (1); INSERT INTO nonexistent_migration_table VALUES (1);"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := database.Migrate(ctx, cfg.FormatDSN(), failing); err == nil {
		t.Fatal("expected failed SQL to stop migration")
	}
	var dirtyErr migrate.ErrDirty
	if err := database.Migrate(ctx, cfg.FormatDSN(), failing); !errors.As(err, &dirtyErr) || dirtyErr.Version != 6 {
		t.Fatalf("expected dirty version 6 to block retry: %v", err)
	}
	if err := target.QueryRow("SELECT COUNT(*) FROM migration_probe").Scan(&count); err != nil || count != 1 {
		t.Fatalf("failed migration was replayed: count=%d err=%v", count, err)
	}
}
