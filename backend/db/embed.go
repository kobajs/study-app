// Package db expõe as migrations embutidas no binário.
package db

import (
	"context"
	"database/sql"
	"embed"
	"io/fs"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

//go:embed migrations/*.sql
var Migrations embed.FS

// NewProvider devolve um provider do goose sobre o pool. Feche o *sql.DB depois.
func NewProvider(pool *pgxpool.Pool) (*goose.Provider, *sql.DB, error) {
	sqlDB := stdlib.OpenDBFromPool(pool)
	migrations, err := fs.Sub(Migrations, "migrations")
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, err
	}
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations)
	if err != nil {
		_ = sqlDB.Close()
		return nil, nil, err
	}
	return p, sqlDB, nil
}

// Migrate aplica todas as migrations pendentes.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	p, sqlDB, err := NewProvider(pool)
	if err != nil {
		return err
	}
	defer func() { _ = sqlDB.Close() }()
	_, err = p.Up(ctx)
	return err
}
