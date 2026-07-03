package config

import (
	"errors"
	"os"
	"strconv"
	"time"

	"gopkg.in/yaml.v3"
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

type fileConfig struct {
	Server struct {
		HTTPAddr      string `yaml:"http_addr"`
		SecureCookies *bool  `yaml:"secure_cookies"`
	} `yaml:"server"`
	Database struct {
		URL string `yaml:"url"`
	} `yaml:"database"`
	Storage struct {
		Directory string `yaml:"directory"`
	} `yaml:"storage"`
	Search struct {
		IndexDir string `yaml:"index_dir"`
	} `yaml:"search"`
	Admin struct {
		Email    string `yaml:"email"`
		Password string `yaml:"password"`
	} `yaml:"admin"`
	Session struct {
		DurationHours int `yaml:"duration_hours"`
	} `yaml:"session"`
}

func Load() (Config, error) {
	cfg := defaults()
	if err := applyFile(&cfg, configPath()); err != nil {
		return Config{}, err
	}
	applyEnv(&cfg)
	return cfg, nil
}

func FromEnv() Config {
	cfg := defaults()
	applyEnv(&cfg)
	return cfg
}

func defaults() Config {
	return Config{
		HTTPAddr:        ":8080",
		DatabaseURL:     "postgres://postgres:12345678@localhost:5432/labproject?sslmode=disable",
		StorageDir:      "./storage",
		SearchIndexDir:  "./storage/search/projects.bleve",
		AdminEmail:      "admin@example.com",
		AdminPassword:   "ChangeMe123!",
		SessionDuration: 7 * 24 * time.Hour,
		SecureCookies:   false,
	}
}

func applyFile(cfg *Config, path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var raw fileConfig
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.Server.HTTPAddr != "" {
		cfg.HTTPAddr = raw.Server.HTTPAddr
	}
	if raw.Server.SecureCookies != nil {
		cfg.SecureCookies = *raw.Server.SecureCookies
	}
	if raw.Database.URL != "" {
		cfg.DatabaseURL = raw.Database.URL
	}
	if raw.Storage.Directory != "" {
		cfg.StorageDir = raw.Storage.Directory
	}
	if raw.Search.IndexDir != "" {
		cfg.SearchIndexDir = raw.Search.IndexDir
	}
	if raw.Admin.Email != "" {
		cfg.AdminEmail = raw.Admin.Email
	}
	if raw.Admin.Password != "" {
		cfg.AdminPassword = raw.Admin.Password
	}
	if raw.Session.DurationHours > 0 {
		cfg.SessionDuration = time.Duration(raw.Session.DurationHours) * time.Hour
	}
	return nil
}

func applyEnv(cfg *Config) {
	cfg.HTTPAddr = env("HTTP_ADDR", cfg.HTTPAddr)
	cfg.DatabaseURL = env("DATABASE_URL", cfg.DatabaseURL)
	cfg.StorageDir = env("STORAGE_DIR", cfg.StorageDir)
	cfg.SearchIndexDir = env("SEARCH_INDEX_DIR", cfg.SearchIndexDir)
	cfg.AdminEmail = env("ADMIN_EMAIL", cfg.AdminEmail)
	cfg.AdminPassword = env("ADMIN_PASSWORD", cfg.AdminPassword)
	if value := os.Getenv("SESSION_DURATION_HOURS"); value != "" {
		if hours, err := strconv.Atoi(value); err == nil && hours > 0 {
			cfg.SessionDuration = time.Duration(hours) * time.Hour
		}
	}
	if value := os.Getenv("SECURE_COOKIES"); value != "" {
		cfg.SecureCookies = value == "true" || value == "1"
	}
}

func configPath() string {
	if path := os.Getenv("CONFIG_FILE"); path != "" {
		return path
	}
	if _, err := os.Stat("config.yaml"); err == nil {
		return "config.yaml"
	}
	if _, err := os.Stat("../config.yaml"); err == nil {
		return "../config.yaml"
	}
	return "config.yaml"
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
