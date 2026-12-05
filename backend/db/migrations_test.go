package db_test

import (
	"context"
	"testing"

	"github.com/kobajs/study-app/backend/db"
	"github.com/kobajs/study-app/backend/internal/testdb"
)

// TestMigrationsRoundTrip garante que todo Down desfaz o Up correspondente:
// sobe tudo (testdb.Open), desce até zero e sobe de novo.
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
