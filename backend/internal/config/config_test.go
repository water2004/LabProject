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
session:
  access_minutes: 15
  duration_hours: 12
redis:
  addr: "file-redis:6379"
  password: "file-pass"
  db: 2
  key_prefix: "file-prefix:"
  auth_cache_ttl_seconds: 45
`), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("CONFIG_FILE", path)
	t.Setenv("DATABASE_URL", "postgres://env")
	t.Setenv("SECURE_COOKIES", "true")
	t.Setenv("ACCESS_TOKEN_MINUTES", "20")
	t.Setenv("SESSION_DURATION_HOURS", "24")
	t.Setenv("REDIS_ADDR", "env-redis:6379")
	t.Setenv("REDIS_PASSWORD", "env-pass")
	t.Setenv("REDIS_DB", "3")
	t.Setenv("REDIS_KEY_PREFIX", "env-prefix:")
	t.Setenv("AUTH_CACHE_TTL_SECONDS", "60")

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
	if cfg.SessionDuration != 24*time.Hour {
		t.Fatalf("SessionDuration = %v", cfg.SessionDuration)
	}
	if cfg.AccessDuration != 20*time.Minute {
		t.Fatalf("AccessDuration = %v", cfg.AccessDuration)
	}
	if cfg.RedisAddr != "env-redis:6379" || cfg.RedisPassword != "env-pass" || cfg.RedisDB != 3 || cfg.RedisKeyPrefix != "env-prefix:" {
		t.Fatalf("redis config not overridden: %#v", cfg)
	}
	if cfg.AuthCacheTTL != 60*time.Second {
		t.Fatalf("AuthCacheTTL = %v", cfg.AuthCacheTTL)
	}
	if !cfg.SecureCookies {
		t.Fatal("SecureCookies should be overridden by env")
	}
}

func TestFromEnvNormalizesAndIgnoresInvalidDurations(t *testing.T) {
	t.Setenv("PUBLIC_URL", "https://lab.example///")
	t.Setenv("HTTP_ADDR", ":7000")
	t.Setenv("STORAGE_DIR", "env-storage")
	t.Setenv("SEARCH_INDEX_DIR", "env-search")
	t.Setenv("REDIS_DB", "-1")
	t.Setenv("ACCESS_TOKEN_MINUTES", "0")
	t.Setenv("SESSION_DURATION_HOURS", "bad")
	t.Setenv("AUTH_CACHE_TTL_SECONDS", "-5")
	t.Setenv("SECURE_COOKIES", "1")

	cfg := FromEnv()
	if cfg.PublicURL != "https://lab.example" || cfg.HTTPAddr != ":7000" {
		t.Fatalf("env public/http mismatch: %#v", cfg)
	}
	if cfg.StorageDir != "env-storage" || cfg.SearchIndexDir != "env-search" {
		t.Fatalf("env storage/search mismatch: %#v", cfg)
	}
	if cfg.RedisDB != Defaults().RedisDB || cfg.AccessDuration != Defaults().AccessDuration ||
		cfg.SessionDuration != Defaults().SessionDuration || cfg.AuthCacheTTL != Defaults().AuthCacheTTL {
		t.Fatalf("invalid numeric env should keep defaults: %#v", cfg)
	}
	if !cfg.SecureCookies {
		t.Fatal("secure cookies should accept 1")
	}
}

func TestLoadReturnsInvalidYAMLAndConfigPathFallbacks(t *testing.T) {
	dir := t.TempDir()
	badPath := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(badPath, []byte("server: ["), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CONFIG_FILE", badPath)
	if _, err := Load(); err == nil {
		t.Fatal("invalid yaml should fail")
	}

	t.Setenv("CONFIG_FILE", "")
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(cwd); err != nil {
			t.Fatal(err)
		}
	})
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	if got := configPath(); got != "config.yaml" {
		t.Fatalf("missing configPath=%q, want config.yaml", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("server:\n  http_addr: ':7777'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := configPath(); got != "config.yaml" {
		t.Fatalf("local configPath=%q, want config.yaml", got)
	}
	child := filepath.Join(dir, "child")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(child); err != nil {
		t.Fatal(err)
	}
	if got := configPath(); got != "../config.yaml" {
		t.Fatalf("parent configPath=%q, want ../config.yaml", got)
	}
}
