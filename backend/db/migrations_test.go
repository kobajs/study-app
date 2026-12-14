package db_test

import (
	"context"
	"testing"

	"github.com/kobajs/study-app/backend/db"
	"github.com/kobajs/study-app/backend/internal/testdb"
)

// TestMigrationsRoundTrip ensures every Down undoes its Up:
// migrate all the way up (testdb.Open), down to zero, and up again.
func TestMigrationsRoundTrip(t *testing.T) {
	ctx := context.Background()
	tdb, skip, err := testdb.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if tdb == nil {
		t.Skip(skip)
	}
	t.Cleanup(func() { _ = tdb.Close(ctx) })

	p, sqlDB, err := db.NewProvider(tdb.Pool)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sqlDB.Close() }()

	if _, err := p.DownTo(ctx, 0); err != nil {
		t.Fatalf("down to 0: %v", err)
	}
	var tables int
	if err := tdb.Pool.QueryRow(ctx,
		`SELECT count(*) FROM information_schema.tables
		 WHERE table_schema = 'public' AND table_name <> 'goose_db_version'`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	if tables != 0 {
		t.Errorf("after down to 0, %d tables/views remain", tables)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
}

// TestUsersDownWithSeveralUsers runs 0004's Down on a database with more than one
// user: every user owns a track named "My catalog", which the global UNIQUE (name)
// that the Down restores would otherwise reject.
func TestUsersDownWithSeveralUsers(t *testing.T) {
	ctx := context.Background()
	tdb, skip, err := testdb.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if tdb == nil {
		t.Skip(skip)
	}
	t.Cleanup(func() { _ = tdb.Close(ctx) })

	for _, sql := range []string{
		`INSERT INTO users (id, email, role, status) VALUES
		   ('alice', 'alice@example.com', 'member', 'active'),
		   ('bob',   'bob@example.com',   'member', 'active')`,
		`INSERT INTO tracks (user_id, name) VALUES ('alice', 'My catalog'), ('bob', 'My catalog')`,
	} {
		if _, err := tdb.Pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}

	p, sqlDB, err := db.NewProvider(tdb.Pool)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sqlDB.Close() }()

	if _, err := p.DownTo(ctx, 3); err != nil {
		t.Fatalf("down to 3: %v", err)
	}
	var tracks, names int
	if err := tdb.Pool.QueryRow(ctx,
		`SELECT count(*), count(DISTINCT name) FROM tracks`).Scan(&tracks, &names); err != nil {
		t.Fatal(err)
	}
	if tracks < 3 || names != tracks {
		t.Errorf("after down: %d tracks with %d distinct names, want every track kept with a unique name", tracks, names)
	}
	if _, err := p.Up(ctx); err != nil {
		t.Fatalf("up again: %v", err)
	}
}
