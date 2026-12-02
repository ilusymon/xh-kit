package database

import (
	"context"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

type Store struct {
	SQL *sqlx.DB
	ORM *gorm.DB
}

func Open(ctx context.Context, dsn string) (*Store, error) {
	db, err := sqlx.ConnectContext(ctx, "mysql", dsn)
	if err != nil {
		return nil, errors.New("MySQL connection failed (check DSN and connectivity)")
	}
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	orm, err := gorm.Open(mysql.New(mysql.Config{Conn: db.DB, SkipInitializeWithVersion: true}), &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		db.Close()
		return nil, errors.New("cannot initialize GORM")
	}
	return &Store{SQL: db, ORM: orm}, nil
}
