package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadUsesFileAndEnvironmentOverrides(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte(`
server:
  http_addr: ":9000"
  secure_cookies: false
database:
  url: "postgres://file"
storage:
  directory: "file-storage"
search:
  index_dir: "file-search"
admin:
  email: "file@example.com"
  password: "file-password"
session:
  duration_hours: 12
`), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("CONFIG_FILE", path)
	t.Setenv("DATABASE_URL", "postgres://env")
	t.Setenv("SECURE_COOKIES", "true")
	t.Setenv("SESSION_DURATION_HOURS", "24")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":9000" {
		t.Fatalf("HTTPAddr = %q", cfg.HTTPAddr)
	}
	if cfg.DatabaseURL != "postgres://env" {
		t.Fatalf("DatabaseURL = %q", cfg.DatabaseURL)
	}
	if cfg.StorageDir != "file-storage" || cfg.SearchIndexDir != "file-search" {
		t.Fatalf("storage/search not loaded: %#v", cfg)
	}
	if cfg.AdminEmail != "file@example.com" || cfg.AdminPassword != "file-password" {
		t.Fatalf("admin not loaded: %#v", cfg)
	}
	if cfg.SessionDuration != 24*time.Hour {
		t.Fatalf("SessionDuration = %v", cfg.SessionDuration)
	}
	if !cfg.SecureCookies {
		t.Fatal("SecureCookies should be overridden by env")
	}
}
