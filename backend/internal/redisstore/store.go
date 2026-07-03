package redisstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"labproject/backend/internal/config"

	"github.com/redis/go-redis/v9"
)

var ErrCacheMiss = errors.New("redis cache miss")

type AccessToken struct {
	TokenHash string `json:"token_hash"`
	UserID    string `json:"user_id"`
	ExpiresAt int64  `json:"expires_at"`
	CreatedAt int64  `json:"created_at"`
}

type AuthUser struct {
	ID          string   `json:"id"`
	Status      string   `json:"status"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
}

type Store interface {
	Close() error
	SetAccessToken(context.Context, AccessToken, time.Duration) error
	GetAccessToken(context.Context, string) (AccessToken, error)
	DeleteAccessToken(context.Context, string) error
	DeleteAccessTokensByUser(context.Context, string) error
	DeleteAccessTokensByUserExcept(context.Context, string, string) error
	SetAuthUser(context.Context, AuthUser, time.Duration) error
	GetAuthUser(context.Context, string) (AuthUser, error)
	InvalidateAuthUser(context.Context, string) error
}

type RedisStore struct {
	client *redis.Client
	prefix string
}

func Open(ctx context.Context, cfg config.Config) (*RedisStore, error) {
	client := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("connect redis %s: %w", cfg.RedisAddr, err)
	}
	return New(client, cfg.RedisKeyPrefix), nil
}

func New(client *redis.Client, prefix string) *RedisStore {
	return &RedisStore{client: client, prefix: normalizePrefix(prefix)}
}

func (s *RedisStore) Close() error {
	if s == nil || s.client == nil {
		return nil
	}
	return s.client.Close()
}

func (s *RedisStore) key(parts ...string) string {
	return s.prefix + strings.Join(parts, ":")
}

func normalizePrefix(prefix string) string {
	if strings.TrimSpace(prefix) == "" {
		return "labproject:"
	}
	if strings.HasSuffix(prefix, ":") {
		return prefix
	}
	return prefix + ":"
}

func (s *RedisStore) getJSON(ctx context.Context, key string, out any) error {
	raw, err := s.client.Get(ctx, key).Bytes()
	if errors.Is(err, redis.Nil) {
		return ErrCacheMiss
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

func (s *RedisStore) setJSON(ctx context.Context, key string, value any, ttl time.Duration) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return s.client.Set(ctx, key, raw, ttl).Err()
}
