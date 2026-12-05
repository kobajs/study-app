// Package testdb cria um banco Postgres descartável para testes de integração.
//
// Usa TEST_DATABASE_URL (ou DATABASE_URL) como conexão de administração,
// cria um banco novo com as migrations aplicadas e o remove no fim.
// Sem nenhuma das duas variáveis, os testes que dependem dele são pulados,
// a menos que REQUIRE_TEST_DB esteja definido (make check e CI), quando falham.
package testdb

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kobajs/study-app/backend/db"
)

type DB struct {
	Pool    *pgxpool.Pool
	adminDS string
	name    string
}

// Open cria o banco de teste. Retorna nil (e uma razão) se não houver Postgres configurado.
func Open(ctx context.Context) (*DB, string, error) {
	admin := os.Getenv("TEST_DATABASE_URL")
	if admin == "" {
		admin = os.Getenv("DATABASE_URL")
	}
	if admin == "" {
		if os.Getenv("REQUIRE_TEST_DB") != "" {
			return nil, "", fmt.Errorf("REQUIRE_TEST_DB is set but TEST_DATABASE_URL/DATABASE_URL is empty")
		}
		return nil, "TEST_DATABASE_URL/DATABASE_URL not set", nil
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	name := "study_test_" + hex.EncodeToString(b)

	conn, err := pgx.Connect(ctx, admin)
	if err != nil {
		return nil, "", fmt.Errorf("connect admin: %w", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		return nil, "", fmt.Errorf("create database: %w", err)
	}

	u, err := url.Parse(admin)
	if err != nil {
		return nil, "", err
	}
	u.Path = "/" + name
	pool, err := pgxpool.New(ctx, u.String())
	if err != nil {
		return nil, "", err
	}
	if err := db.Migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, "", fmt.Errorf("migrate: %w", err)
	}
	return &DB{Pool: pool, adminDS: admin, name: name}, "", nil
}

func (d *DB) Close(ctx context.Context) error {
	d.Pool.Close()
	conn, err := pgx.Connect(ctx, d.adminDS)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	_, err = conn.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{d.name}.Sanitize()+" WITH (FORCE)")
	return err
}

// Reset apaga os dados do usuário, mantendo settings e tracks semeados pela migration.
func (d *DB) Reset(t testing.TB) {
	t.Helper()
	_, err := d.Pool.Exec(context.Background(), `
		TRUNCATE attempts, study_sessions, questions, concept_mastery, concept_resources,
		         resources, concept_edges, concepts, areas RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("reset db: %v", err)
	}
}
