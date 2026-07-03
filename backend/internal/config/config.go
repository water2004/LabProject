package config

import (
	"os"
	"time"
)

type Config struct {
	HTTPAddr        string
	DatabaseURL     string
	StorageDir      string
	SearchIndexDir  string
	AdminEmail      string
	AdminPassword   string
	SessionDuration time.Duration
	SecureCookies   bool
}

func FromEnv() Config {
	return Config{
		HTTPAddr:        env("HTTP_ADDR", ":8080"),
		DatabaseURL:     env("DATABASE_URL", "postgres://labproject:labproject@localhost:5432/labproject?sslmode=disable"),
		StorageDir:      env("STORAGE_DIR", "./storage"),
		SearchIndexDir:  env("SEARCH_INDEX_DIR", "./storage/search/projects.bleve"),
		AdminEmail:      env("ADMIN_EMAIL", "admin@example.com"),
		AdminPassword:   env("ADMIN_PASSWORD", "ChangeMe123!"),
		SessionDuration: 7 * 24 * time.Hour,
		SecureCookies:   env("SECURE_COOKIES", "false") == "true",
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
