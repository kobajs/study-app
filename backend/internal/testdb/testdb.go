// Package testdb creates a throwaway Postgres database for integration tests.
//
// It uses TEST_DATABASE_URL (or DATABASE_URL) as the admin connection,
// creates a fresh database with the migrations applied, and drops it at the end.
// Without either variable, tests that depend on it are skipped, unless
// REQUIRE_TEST_DB is set (make check and CI), in which case they fail.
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

// Open creates the test database. It returns nil (and a reason) when no Postgres is configured.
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

// Reset wipes user data, keeping the settings and the `local` user and track
// seeded by the migrations.
func (d *DB) Reset(t testing.TB) {
	t.Helper()
	_, err := d.Pool.Exec(context.Background(), `
		TRUNCATE attempts, study_sessions, questions, concept_mastery, concept_resources,
		         resources, concept_edges, concepts, areas, ai_usage RESTART IDENTITY CASCADE;
		DELETE FROM tracks WHERE user_id <> 'local';
		DELETE FROM users WHERE id <> 'local';`)
	if err != nil {
		t.Fatalf("reset db: %v", err)
	}
}
