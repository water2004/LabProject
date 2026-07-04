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
	PublicURL       string // e.g. https://lab.example.com — used to build absolute URLs for shareable links
	DatabaseURL     string
	StorageDir      string
	SearchIndexDir  string
	AccessDuration  time.Duration
	SessionDuration time.Duration
	AuthCacheTTL    time.Duration
	SecureCookies   bool
	RedisAddr       string
	RedisPassword   string
	RedisDB         int
	RedisKeyPrefix  string
}

type fileConfig struct {
	Server struct {
		HTTPAddr      string `yaml:"http_addr"`
		PublicURL     string `yaml:"public_url"`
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
	Session struct {
		AccessMinutes int `yaml:"access_minutes"`
		DurationHours int `yaml:"duration_hours"`
	} `yaml:"session"`
	Redis struct {
		Addr                string `yaml:"addr"`
		Password            string `yaml:"password"`
		DB                  int    `yaml:"db"`
		KeyPrefix           string `yaml:"key_prefix"`
		AuthCacheTTLSeconds int    `yaml:"auth_cache_ttl_seconds"`
	} `yaml:"redis"`
}

func Load() (Config, error) {
	cfg := Defaults()
	if err := applyFile(&cfg, configPath()); err != nil {
		return Config{}, err
	}
	applyEnv(&cfg)
	cfg.PublicURL = normalizePublicURL(cfg.PublicURL)
	return cfg, nil
}

func FromEnv() Config {
	cfg := Defaults()
	applyEnv(&cfg)
	cfg.PublicURL = normalizePublicURL(cfg.PublicURL)
	return cfg
}

// normalizePublicURL strips any trailing slash so callers can concatenate paths directly.
func normalizePublicURL(u string) string {
	for len(u) > 0 && u[len(u)-1] == '/' {
		u = u[:len(u)-1]
	}
	return u
}

func Defaults() Config {
	return Config{
		HTTPAddr:        ":8080",
		DatabaseURL:     "postgres://postgres:12345678@localhost:5432/labproject?sslmode=disable",
		StorageDir:      "./storage",
		SearchIndexDir:  "./storage/search/projects.bleve",
		AccessDuration:  30 * time.Minute,
		SessionDuration: 7 * 24 * time.Hour,
		AuthCacheTTL:    30 * time.Second,
		SecureCookies:   false,
		RedisAddr:       "127.0.0.1:6379",
		RedisPassword:   "",
		RedisDB:         0,
		RedisKeyPrefix:  "labproject:",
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
	if raw.Server.PublicURL != "" {
		cfg.PublicURL = raw.Server.PublicURL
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
	if raw.Session.AccessMinutes > 0 {
		cfg.AccessDuration = time.Duration(raw.Session.AccessMinutes) * time.Minute
	}
	if raw.Session.DurationHours > 0 {
		cfg.SessionDuration = time.Duration(raw.Session.DurationHours) * time.Hour
	}
	if raw.Redis.Addr != "" {
		cfg.RedisAddr = raw.Redis.Addr
	}
	if raw.Redis.Password != "" {
		cfg.RedisPassword = raw.Redis.Password
	}
	if raw.Redis.DB >= 0 {
		cfg.RedisDB = raw.Redis.DB
	}
	if raw.Redis.KeyPrefix != "" {
		cfg.RedisKeyPrefix = raw.Redis.KeyPrefix
	}
	if raw.Redis.AuthCacheTTLSeconds > 0 {
		cfg.AuthCacheTTL = time.Duration(raw.Redis.AuthCacheTTLSeconds) * time.Second
	}
	return nil
}

func applyEnv(cfg *Config) {
	cfg.HTTPAddr = env("HTTP_ADDR", cfg.HTTPAddr)
	cfg.PublicURL = env("PUBLIC_URL", cfg.PublicURL)
	cfg.DatabaseURL = env("DATABASE_URL", cfg.DatabaseURL)
	cfg.StorageDir = env("STORAGE_DIR", cfg.StorageDir)
	cfg.SearchIndexDir = env("SEARCH_INDEX_DIR", cfg.SearchIndexDir)
	cfg.RedisAddr = env("REDIS_ADDR", cfg.RedisAddr)
	cfg.RedisPassword = env("REDIS_PASSWORD", cfg.RedisPassword)
	cfg.RedisKeyPrefix = env("REDIS_KEY_PREFIX", cfg.RedisKeyPrefix)
	if value := os.Getenv("REDIS_DB"); value != "" {
		if db, err := strconv.Atoi(value); err == nil && db >= 0 {
			cfg.RedisDB = db
		}
	}
	if value := os.Getenv("ACCESS_TOKEN_MINUTES"); value != "" {
		if minutes, err := strconv.Atoi(value); err == nil && minutes > 0 {
			cfg.AccessDuration = time.Duration(minutes) * time.Minute
		}
	}
	if value := os.Getenv("SESSION_DURATION_HOURS"); value != "" {
		if hours, err := strconv.Atoi(value); err == nil && hours > 0 {
			cfg.SessionDuration = time.Duration(hours) * time.Hour
		}
	}
	if value := os.Getenv("AUTH_CACHE_TTL_SECONDS"); value != "" {
		if seconds, err := strconv.Atoi(value); err == nil && seconds > 0 {
			cfg.AuthCacheTTL = time.Duration(seconds) * time.Second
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
