//go:build integration

package database

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

func fixtureDatabasePort(t *testing.T) string {
	t.Helper()
	port := os.Getenv("REFLINE_TEST_DATABASE_PORT")
	if port == "" {
		return "5433"
	}
	number, err := strconv.Atoi(port)
	if err != nil || number < 1024 || number > 65535 || strconv.Itoa(number) != port {
		t.Fatal("invalid disposable fixture database port")
	}
	return port
}

func TestDisposableMigrationRoundTrip(t *testing.T) {
	dsn := os.Getenv("REFLINE_TEST_DATABASE_URL")
	parsed, err := url.Parse(dsn)
	if err != nil || parsed.Hostname() != "127.0.0.1" || parsed.Port() != fixtureDatabasePort(t) || !strings.HasPrefix(parsed.Path, "/refline_test_") {
		t.Fatal("REFLINE_TEST_DATABASE_URL must identify the disposable local Refline test database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pool, err := Open(ctx, dsn)
	if err != nil {
		t.Fatal("could not initialize disposable database pool")
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Fatal("disposable database is not ready")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("could not open disposable database")
	}
	defer db.Close()
	var tableExists bool
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('public.refline_foundation_smoke') IS NOT NULL OR to_regclass('public.goose_db_version') IS NOT NULL").Scan(&tableExists); err != nil || tableExists {
		t.Fatal("migration smoke requires a fresh fixture database")
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, os.DirFS("../../testdata/migrations"))
	if err != nil {
		t.Fatal("could not initialize migration provider")
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal("migration up failed")
	}
	assertSmokeTable(t, ctx, db, true)
	if _, err := provider.Down(ctx); err != nil {
		t.Fatal("migration down failed")
	}
	assertSmokeTable(t, ctx, db, false)
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal("migration reapplication failed")
	}
	assertSmokeTable(t, ctx, db, true)
}

func assertSmokeTable(t *testing.T, ctx context.Context, db *sql.DB, expected bool) {
	t.Helper()
	var exists bool
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('public.refline_foundation_smoke') IS NOT NULL").Scan(&exists); err != nil || exists != expected {
		t.Fatalf("smoke table existence = %t, expected %t", exists, expected)
	}
}
