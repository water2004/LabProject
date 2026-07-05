package redisstore

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"labproject/backend/internal/config"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestRedisStoreAccessTokensAndAuthCacheLifecycle(t *testing.T) {
	ctx := context.Background()
	server := miniredis.RunT(t)
	opened, err := Open(ctx, config.Config{RedisAddr: server.Addr(), RedisKeyPrefix: "open-test"})
	if err != nil {
		t.Fatalf("open redis store: %v", err)
	}
	if err := opened.Close(); err != nil {
		t.Fatalf("close opened redis store: %v", err)
	}

	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	store := New(client, "test")
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatalf("close redis store: %v", err)
		}
	})

	first := AccessToken{TokenHash: "redis-access-one", UserID: "usr_redis", ExpiresAt: 2000, CreatedAt: 1000}
	second := AccessToken{TokenHash: "redis-access-two", UserID: "usr_redis", ExpiresAt: 3000, CreatedAt: 1000}
	if err := store.SetAccessToken(ctx, first, time.Minute); err != nil {
		t.Fatalf("set first redis access token: %v", err)
	}
	if err := store.SetAccessToken(ctx, second, time.Minute); err != nil {
		t.Fatalf("set second redis access token: %v", err)
	}
	got, err := store.GetAccessToken(ctx, first.TokenHash)
	if err != nil {
		t.Fatalf("get first redis access token: %v", err)
	}
	if got != first {
		t.Fatalf("redis access token mismatch: got %#v want %#v", got, first)
	}
	if err := store.DeleteAccessTokensByUserExcept(ctx, first.UserID, second.TokenHash); err != nil {
		t.Fatalf("delete redis access tokens except second: %v", err)
	}
	if _, err := store.GetAccessToken(ctx, first.TokenHash); !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("deleted redis access token error=%v, want ErrCacheMiss", err)
	}
	if got, err := store.GetAccessToken(ctx, second.TokenHash); err != nil || got != second {
		t.Fatalf("kept redis access token got=%#v err=%v", got, err)
	}
	if err := store.DeleteAccessToken(ctx, second.TokenHash); err != nil {
		t.Fatalf("delete one redis access token: %v", err)
	}
	if _, err := store.GetAccessToken(ctx, second.TokenHash); !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("single deleted redis access token error=%v, want ErrCacheMiss", err)
	}
	if err := store.SetAccessToken(ctx, first, time.Minute); err != nil {
		t.Fatalf("set redis access token again: %v", err)
	}
	if err := store.DeleteAccessTokensByUser(ctx, first.UserID); err != nil {
		t.Fatalf("delete redis access tokens by user: %v", err)
	}
	if _, err := store.GetAccessToken(ctx, first.TokenHash); !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("deleted all redis access token error=%v, want ErrCacheMiss", err)
	}

	user := AuthUser{
		ID:          "usr_redis",
		Status:      "active",
		Roles:       []string{"admin"},
		Permissions: []string{"project.read.any"},
	}
	if err := store.SetAuthUser(ctx, user, time.Minute); err != nil {
		t.Fatalf("set redis auth user: %v", err)
	}
	gotUser, err := store.GetAuthUser(ctx, user.ID)
	if err != nil {
		t.Fatalf("get redis auth user: %v", err)
	}
	if gotUser.ID != user.ID || gotUser.Roles[0] != "admin" || gotUser.Permissions[0] != "project.read.any" {
		t.Fatalf("redis auth user mismatch: %#v", gotUser)
	}
	if err := store.InvalidateAuthUser(ctx, user.ID); err != nil {
		t.Fatalf("invalidate redis auth user: %v", err)
	}
	if _, err := store.GetAuthUser(ctx, user.ID); !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("invalidated redis auth user error=%v, want ErrCacheMiss", err)
	}
}

func TestMemoryStoreAccessTokensAndAuthCacheLifecycle(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()

	first := AccessToken{TokenHash: "access-one", UserID: "usr_1", ExpiresAt: 2000, CreatedAt: 1000}
	second := AccessToken{TokenHash: "access-two", UserID: "usr_1", ExpiresAt: 3000, CreatedAt: 1000}
	if err := store.SetAccessToken(ctx, first, time.Minute); err != nil {
		t.Fatalf("set first access token: %v", err)
	}
	if err := store.SetAccessToken(ctx, second, time.Minute); err != nil {
		t.Fatalf("set second access token: %v", err)
	}
	got, err := store.GetAccessToken(ctx, "access-one")
	if err != nil {
		t.Fatalf("get first access token: %v", err)
	}
	if got != first {
		t.Fatalf("first access token mismatch: got %#v want %#v", got, first)
	}
	if err := store.DeleteAccessToken(ctx, "access-one"); err != nil {
		t.Fatalf("delete one access token: %v", err)
	}
	if _, err := store.GetAccessToken(ctx, "access-one"); !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("single deleted token error=%v, want ErrCacheMiss", err)
	}
	if err := store.SetAccessToken(ctx, first, time.Minute); err != nil {
		t.Fatalf("set first access token again: %v", err)
	}

	if err := store.DeleteAccessTokensByUserExcept(ctx, "usr_1", "access-two"); err != nil {
		t.Fatalf("delete access tokens except second: %v", err)
	}
	if _, err := store.GetAccessToken(ctx, "access-one"); !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("deleted first token error=%v, want ErrCacheMiss", err)
	}
	got, err = store.GetAccessToken(ctx, "access-two")
	if err != nil {
		t.Fatalf("kept second access token: %v", err)
	}
	if got != second {
		t.Fatalf("second access token mismatch: got %#v want %#v", got, second)
	}
	if err := store.DeleteAccessTokensByUser(ctx, "usr_1"); err != nil {
		t.Fatalf("delete all user access tokens: %v", err)
	}
	if _, err := store.GetAccessToken(ctx, "access-two"); !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("deleted second token error=%v, want ErrCacheMiss", err)
	}

	user := AuthUser{
		ID:          "usr_1",
		Status:      "active",
		Roles:       []string{"project_leader"},
		Permissions: []string{"project.read.owned"},
	}
	if err := store.SetAuthUser(ctx, user, time.Minute); err != nil {
		t.Fatalf("set auth user: %v", err)
	}
	gotUser, err := store.GetAuthUser(ctx, "usr_1")
	if err != nil {
		t.Fatalf("get auth user: %v", err)
	}
	if gotUser.ID != user.ID || gotUser.Status != user.Status || gotUser.Roles[0] != "project_leader" || gotUser.Permissions[0] != "project.read.owned" {
		t.Fatalf("auth user mismatch: %#v", gotUser)
	}
	gotUser.Roles[0] = "mutated"
	again, err := store.GetAuthUser(ctx, "usr_1")
	if err != nil {
		t.Fatalf("get cloned auth user: %v", err)
	}
	if again.Roles[0] != "project_leader" {
		t.Fatalf("auth user should be cloned on read, got %#v", again)
	}
	if err := store.InvalidateAuthUser(ctx, "usr_1"); err != nil {
		t.Fatalf("invalidate auth user: %v", err)
	}
	if _, err := store.GetAuthUser(ctx, "usr_1"); !errors.Is(err, ErrCacheMiss) {
		t.Fatalf("invalidated auth user error=%v, want ErrCacheMiss", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close memory store: %v", err)
	}
}

func TestMemoryStoreReturnsConfiguredErrorsWithoutMutatingState(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	store.Err = errors.New("redis unavailable")

	if err := store.SetAccessToken(ctx, AccessToken{TokenHash: "a", UserID: "usr_1"}, time.Minute); err == nil || err.Error() != "redis unavailable" {
		t.Fatalf("set access token error=%v, want configured error", err)
	}
	if _, err := store.GetAccessToken(ctx, "a"); err == nil || err.Error() != "redis unavailable" {
		t.Fatalf("get access token error=%v, want configured error", err)
	}
	if err := store.DeleteAccessTokensByUser(ctx, "usr_1"); err == nil || err.Error() != "redis unavailable" {
		t.Fatalf("delete access tokens error=%v, want configured error", err)
	}
	if err := store.SetAuthUser(ctx, AuthUser{ID: "usr_1"}, time.Minute); err == nil || err.Error() != "redis unavailable" {
		t.Fatalf("set auth user error=%v, want configured error", err)
	}
}

func TestRedisStorePureKeyAndJSONHelpers(t *testing.T) {
	defaulted := New(nil, "")
	if got := defaulted.key("a", "b"); got != "labproject:a:b" {
		t.Fatalf("default key=%q, want labproject:a:b", got)
	}
	prefixed := New(nil, "tenant")
	if got := prefixed.key("auth", "user", "usr_1"); got != "tenant:auth:user:usr_1" {
		t.Fatalf("prefixed key=%q", got)
	}
	withColon := New(nil, "tenant:")
	if got := withColon.accessTokenKey("tok"); got != "tenant:auth:access:tok" {
		t.Fatalf("access token key=%q", got)
	}
	if got := withColon.accessUserKey("usr_1"); got != "tenant:auth:access_by_user:usr_1" {
		t.Fatalf("access user key=%q", got)
	}
	if got := withColon.authUserKey("usr_1"); got != "tenant:auth:user:usr_1" {
		t.Fatalf("auth user key=%q", got)
	}
	if err := withColon.Close(); err != nil {
		t.Fatalf("close nil redis store: %v", err)
	}

	raw, err := encodeJSON(AccessToken{TokenHash: "tok", UserID: "usr_1"})
	if err != nil {
		t.Fatalf("encode access token: %v", err)
	}
	var decoded AccessToken
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("decode encoded access token: %v", err)
	}
	if decoded.TokenHash != "tok" || decoded.UserID != "usr_1" {
		t.Fatalf("decoded access token mismatch: %#v", decoded)
	}
	gotHashes := hashesExcept([]string{"keep", "drop-a", "drop-b"}, "keep")
	if len(gotHashes) != 2 || gotHashes[0] != "drop-a" || gotHashes[1] != "drop-b" {
		t.Fatalf("hashesExcept=%#v", gotHashes)
	}
}
