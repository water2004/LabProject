package redisstore

import (
	"context"
	"errors"
	"testing"
	"time"
)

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
