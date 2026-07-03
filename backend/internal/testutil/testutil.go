package testutil

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"labproject/backend/internal/config"
	"labproject/backend/internal/database"
	"labproject/backend/internal/httpapi"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const testDBPrefix = "labproject_go_test"

var dbCounter uint64

func TestConfig(t testing.TB) config.Config {
	t.Helper()
	cfg := config.Defaults()
	storageDir := t.TempDir()
	cfg.HTTPAddr = ":0"
	cfg.DatabaseURL = ""
	cfg.StorageDir = storageDir
	cfg.SearchIndexDir = filepath.Join(storageDir, "search", "projects.bleve")
	cfg.SecureCookies = false
	return cfg
}

func NewTestDB(t testing.TB) (*database.DB, config.Config) {
	t.Helper()
	ctx := context.Background()
	cfg := TestConfig(t)

	if explicitURL := os.Getenv("TEST_DATABASE_URL"); explicitURL != "" {
		dbName := databaseNameFromURL(t, explicitURL)
		requireTestDatabaseName(t, dbName)
		cfg.DatabaseURL = explicitURL
		db, err := database.Open(ctx, cfg.DatabaseURL)
		if err != nil {
			t.Fatalf("open explicit test database: %v", err)
		}
		resetPublicSchema(t, ctx, db.Pool())
		if err := db.Migrate(ctx); err != nil {
			db.Close()
			t.Fatalf("migrate explicit test database: %v", err)
		}
		t.Cleanup(db.Close)
		t.Cleanup(func() { resetPublicSchema(t, context.Background(), db.Pool()) })
		return db, cfg
	}

	dbName := fmt.Sprintf("%s_%d_%d", testDBPrefix, os.Getpid(), atomic.AddUint64(&dbCounter, 1))
	ensureTestDatabase(t, ctx, dbName)
	cfg.DatabaseURL = localDatabaseURL(dbName)
	db, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		dropTestDatabase(t, context.Background(), dbName)
		t.Fatalf("open test database: %v", err)
	}
	if err := db.Migrate(ctx); err != nil {
		db.Close()
		dropTestDatabase(t, context.Background(), dbName)
		t.Fatalf("migrate test database: %v", err)
	}
	t.Cleanup(func() { dropTestDatabase(t, context.Background(), dbName) })
	t.Cleanup(db.Close)
	return db, cfg
}

func NewTestHandler(t testing.TB) (*database.DB, http.Handler, config.Config) {
	t.Helper()
	db, cfg := NewTestDB(t)
	router := httpapi.NewRouterInstance(cfg, db)
	t.Cleanup(func() {
		if err := router.Close(); err != nil {
			t.Fatalf("close test router: %v", err)
		}
	})
	return db, router, cfg
}

func ensureTestDatabase(t testing.TB, ctx context.Context, dbName string) {
	t.Helper()
	conn, err := pgx.Connect(ctx, adminDatabaseURL())
	if err != nil {
		t.Fatalf("connect admin database: %v", err)
	}
	defer conn.Close(ctx)

	var exists int
	err = conn.QueryRow(ctx, `SELECT 1 FROM pg_database WHERE datname=$1`, dbName).Scan(&exists)
	if errors.Is(err, pgx.ErrNoRows) {
		_, err = conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbName}.Sanitize())
	}
	if err != nil {
		t.Fatalf("ensure test database: %v", err)
	}
}

func dropTestDatabase(t testing.TB, ctx context.Context, dbName string) {
	t.Helper()
	conn, err := pgx.Connect(ctx, adminDatabaseURL())
	if err != nil {
		t.Fatalf("connect admin database for cleanup: %v", err)
	}
	defer conn.Close(ctx)

	_, _ = conn.Exec(ctx, `
		SELECT pg_terminate_backend(pid)
		FROM pg_stat_activity
		WHERE datname=$1 AND pid <> pg_backend_pid()
	`, dbName)
	if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{dbName}.Sanitize()); err != nil {
		t.Fatalf("drop test database: %v", err)
	}
}

func resetPublicSchema(t testing.TB, ctx context.Context, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(ctx, `
		DROP SCHEMA IF EXISTS public CASCADE;
		CREATE SCHEMA public;
		GRANT ALL ON SCHEMA public TO public;
	`); err != nil {
		t.Fatalf("reset public schema: %v", err)
	}
}

func adminDatabaseURL() string {
	if value := os.Getenv("ADMIN_DATABASE_URL"); value != "" {
		return value
	}
	return "postgresql://postgres:12345678@localhost:5432/postgres?sslmode=disable"
}

func localDatabaseURL(dbName string) string {
	return "postgresql://postgres:12345678@localhost:5432/" + dbName + "?sslmode=disable"
}

func databaseNameFromURL(t testing.TB, rawURL string) string {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: %v", err)
	}
	dbName := path.Base(parsed.Path)
	if dbName == "." || dbName == "/" || strings.TrimSpace(dbName) == "" {
		t.Fatal("TEST_DATABASE_URL must include a database name")
	}
	return dbName
}

func requireTestDatabaseName(t testing.TB, dbName string) {
	t.Helper()
	if !strings.Contains(strings.ToLower(dbName), "test") {
		t.Fatalf("refusing to use non-test database %q from TEST_DATABASE_URL", dbName)
	}
}
