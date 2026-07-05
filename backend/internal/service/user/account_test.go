package user_test

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/redisstore"
	authsvc "labproject/backend/internal/service/auth"
	usersvc "labproject/backend/internal/service/user"
	"labproject/backend/internal/testutil"
)

func TestUserServiceAccountPasswordStatusSearchAndResetContracts(t *testing.T) {
	ctx := context.Background()
	svc, db, redis := newTrackedUserService(t)
	user := createUserServiceAccount(t, db, "account-service@example.com", "Account Service", database.RoleProjectLeader)
	other := createUserServiceAccount(t, db, "alpha.target@example.com", "Alpha Target", database.RoleProjectLeader)
	disabled := createUserServiceAccount(t, db, "alpha.disabled@example.com", "Alpha Disabled", database.RoleProjectLeader)
	if err := db.UpdateUserStatus(ctx, disabled.ID, "disabled"); err != nil {
		t.Fatalf("disable search fixture: %v", err)
	}

	seedAuthCache(t, redis, user)
	nextEmail := "account-service-renamed@example.com"
	nextName := "Renamed Service User"
	updated, err := svc.UpdateOwnAccount(ctx, user.ID, &nextEmail, &nextName)
	if err != nil {
		t.Fatalf("update own account: %v", err)
	}
	if updated.Email != nextEmail || updated.DisplayName != nextName {
		t.Fatalf("updated account mismatch: %#v", updated)
	}
	assertAuthCacheMiss(t, redis, user.ID)

	firstSession, err := svc.Auth.IssueSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("issue first session: %v", err)
	}
	secondSession, err := svc.Auth.IssueSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("issue second session: %v", err)
	}
	seedAuthCache(t, redis, user)
	if err := svc.ChangeOwnPassword(ctx, user.ID, "Password123!", "Changed123!", firstSession.AccessToken, firstSession.RefreshToken); err != nil {
		t.Fatalf("change own password: %v", err)
	}
	assertAuthCacheMiss(t, redis, user.ID)
	assertAccessTokenExists(t, redis, firstSession.AccessToken, true)
	assertAccessTokenExists(t, redis, secondSession.AccessToken, false)
	assertRefreshTokenExists(t, db, firstSession.RefreshToken, true)
	assertRefreshTokenExists(t, db, secondSession.RefreshToken, false)
	if got, err := db.AuthenticateUser(ctx, nextEmail, "Password123!"); err != nil || got != nil {
		t.Fatalf("old password auth got=%#v err=%v, want nil user nil err", got, err)
	}
	if got, err := db.AuthenticateUser(ctx, nextEmail, "Changed123!"); err != nil || got == nil || got.ID != user.ID {
		t.Fatalf("new password auth got=%#v err=%v", got, err)
	}

	statusSession, err := svc.Auth.IssueSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("issue status session: %v", err)
	}
	seedAuthCache(t, redis, user)
	if err := svc.UpdateStatus(ctx, user.ID, "disabled"); err != nil {
		t.Fatalf("disable user: %v", err)
	}
	assertAuthCacheMiss(t, redis, user.ID)
	assertAccessTokenExists(t, redis, statusSession.AccessToken, false)
	assertRefreshTokenExists(t, db, statusSession.RefreshToken, false)
	readDisabled, err := db.UserByID(ctx, user.ID)
	if err != nil {
		t.Fatalf("read disabled user: %v", err)
	}
	if readDisabled == nil || readDisabled.Status != "disabled" {
		t.Fatalf("disabled user mismatch: %#v", readDisabled)
	}
	if err := svc.UpdateStatus(ctx, user.ID, "active"); err != nil {
		t.Fatalf("reactivate user: %v", err)
	}

	resetSession, err := svc.Auth.IssueSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("issue reset session: %v", err)
	}
	seedAuthCache(t, redis, user)
	if err := svc.ResetPassword(ctx, user.ID, "Reset123!"); err != nil {
		t.Fatalf("reset password: %v", err)
	}
	assertAuthCacheMiss(t, redis, user.ID)
	assertAccessTokenExists(t, redis, resetSession.AccessToken, false)
	assertRefreshTokenExists(t, db, resetSession.RefreshToken, false)
	if got, err := db.AuthenticateUser(ctx, nextEmail, "Changed123!"); err != nil || got != nil {
		t.Fatalf("pre-reset password auth got=%#v err=%v, want nil", got, err)
	}
	if got, err := db.AuthenticateUser(ctx, nextEmail, "Reset123!"); err != nil || got == nil || got.ID != user.ID {
		t.Fatalf("reset password auth got=%#v err=%v", got, err)
	}

	results, err := svc.Search(ctx, actorForUserService(user), "alpha")
	if err != nil {
		t.Fatalf("directory search: %v", err)
	}
	if len(results) != 1 || results[0].ID != other.ID {
		t.Fatalf("directory search mismatch: %#v; disabled user=%s", results, disabled.ID)
	}
	if _, err := svc.Search(ctx, permission.Actor{UserID: user.ID, SubjectID: "user:" + user.ID, Permissions: map[string]bool{}}, "alpha"); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("search without permission error=%v, want ErrForbidden", err)
	}
}

func TestUserServiceAvatarFileResolvesStoredPath(t *testing.T) {
	ctx := context.Background()
	svc, db, storageDir := newUserService(t)
	user := createUserServiceAccount(t, db, "avatar-file@example.com", "Avatar File", database.RoleProjectLeader)

	path, err := svc.AvatarFile(ctx, user.ID)
	if err != nil {
		t.Fatalf("avatar file before upload: %v", err)
	}
	if path != "" {
		t.Fatalf("avatar file before upload=%q, want empty", path)
	}
	stored, err := svc.SetAvatar(ctx, user.ID, bytes.NewReader(pngBytes(t)))
	if err != nil {
		t.Fatalf("set avatar: %v", err)
	}
	path, err = svc.AvatarFile(ctx, user.ID)
	if err != nil {
		t.Fatalf("avatar file after upload: %v", err)
	}
	wantPath := filepath.Join(storageDir, filepath.FromSlash(stored))
	if path != wantPath {
		t.Fatalf("avatar file path=%q storage=%q stored=%q", path, storageDir, stored)
	}
}

func TestUserServicePropagatesAuthStoreErrorsAfterDatabaseWrites(t *testing.T) {
	ctx := context.Background()
	svc, db, redis := newTrackedUserService(t)
	cacheErr := errors.New("auth cache unavailable")

	updateUser := createUserServiceAccount(t, db, "auth-error-update@example.com", "Auth Error Update", database.RoleProjectLeader)
	nextName := "Updated Despite Cache Error"
	redis.Err = cacheErr
	if _, err := svc.UpdateOwnAccount(ctx, updateUser.ID, nil, &nextName); !errors.Is(err, cacheErr) {
		t.Fatalf("update account auth error=%v, want cache error", err)
	}
	redis.Err = nil
	updated, err := db.UserByID(ctx, updateUser.ID)
	if err != nil {
		t.Fatalf("read user after update auth error: %v", err)
	}
	if updated == nil || updated.DisplayName != nextName {
		t.Fatalf("database update should have committed before cache error: %#v", updated)
	}

	passwordUser := createUserServiceAccount(t, db, "auth-error-password@example.com", "Auth Error Password", database.RoleProjectLeader)
	session, err := svc.Auth.IssueSession(ctx, passwordUser.ID)
	if err != nil {
		t.Fatalf("issue session before password error: %v", err)
	}
	redis.Err = cacheErr
	if err := svc.ChangeOwnPassword(ctx, passwordUser.ID, "Password123!", "Changed123!", session.AccessToken, session.RefreshToken); !errors.Is(err, cacheErr) {
		t.Fatalf("change password auth error=%v, want cache error", err)
	}
	redis.Err = nil
	if got, err := db.AuthenticateUser(ctx, passwordUser.Email, "Changed123!"); err != nil || got == nil {
		t.Fatalf("password should have changed before cache error: user=%#v err=%v", got, err)
	}

	statusUser := createUserServiceAccount(t, db, "auth-error-status@example.com", "Auth Error Status", database.RoleProjectLeader)
	redis.Err = cacheErr
	if err := svc.UpdateStatus(ctx, statusUser.ID, "active"); !errors.Is(err, cacheErr) {
		t.Fatalf("update active status auth error=%v, want cache error", err)
	}
	redis.Err = nil

	resetUser := createUserServiceAccount(t, db, "auth-error-reset@example.com", "Auth Error Reset", database.RoleProjectLeader)
	redis.Err = cacheErr
	if err := svc.ResetPassword(ctx, resetUser.ID, "Reset123!"); !errors.Is(err, cacheErr) {
		t.Fatalf("reset password auth error=%v, want cache error", err)
	}
	redis.Err = nil
	if got, err := db.AuthenticateUser(ctx, resetUser.Email, "Reset123!"); err != nil || got == nil {
		t.Fatalf("reset password should have committed before cache error: user=%#v err=%v", got, err)
	}
}

func newTrackedUserService(t *testing.T) (usersvc.Service, *database.DB, *redisstore.MemoryStore) {
	t.Helper()
	db, cfg := testutil.NewTestDB(t)
	redis := redisstore.NewMemoryStore()
	auth := authsvc.Service{Cfg: cfg, DB: db, Redis: redis}
	return usersvc.Service{DB: db, Auth: auth, StorageDir: cfg.StorageDir}, db, redis
}

func createUserServiceAccount(t *testing.T, db *database.DB, email, displayName, role string) database.User {
	t.Helper()
	user, err := db.CreateUser(context.Background(), database.CreateUserInput{
		Email:       email,
		Password:    "Password123!",
		DisplayName: displayName,
		RoleID:      role,
	})
	if err != nil {
		t.Fatalf("create user service account %s: %v", email, err)
	}
	return *user
}

func seedAuthCache(t *testing.T, redis *redisstore.MemoryStore, user database.User) {
	t.Helper()
	if err := redis.SetAuthUser(context.Background(), redisstore.AuthUser{
		ID:          user.ID,
		Status:      user.Status,
		Roles:       user.Roles,
		Permissions: user.Permissions,
	}, time.Minute); err != nil {
		t.Fatalf("seed auth cache: %v", err)
	}
}

func assertAuthCacheMiss(t *testing.T, redis *redisstore.MemoryStore, userID string) {
	t.Helper()
	if _, err := redis.GetAuthUser(context.Background(), userID); !errors.Is(err, redisstore.ErrCacheMiss) {
		t.Fatalf("auth cache for %s error=%v, want ErrCacheMiss", userID, err)
	}
}

func assertAccessTokenExists(t *testing.T, redis *redisstore.MemoryStore, rawAccess string, want bool) {
	t.Helper()
	_, err := redis.GetAccessToken(context.Background(), authsvc.TokenHash(rawAccess))
	if want && err != nil {
		t.Fatalf("access token exists error=%v, want present", err)
	}
	if !want && !errors.Is(err, redisstore.ErrCacheMiss) {
		t.Fatalf("access token err=%v, want ErrCacheMiss", err)
	}
}

func assertRefreshTokenExists(t *testing.T, db *database.DB, rawRefresh string, want bool) {
	t.Helper()
	token, err := db.GetRefreshToken(context.Background(), authsvc.TokenHash(rawRefresh))
	if err != nil {
		t.Fatalf("get refresh token: %v", err)
	}
	if (token != nil) != want {
		t.Fatalf("refresh token present=%v, want %v", token != nil, want)
	}
}

func actorForUserService(user database.User) permission.Actor {
	return permission.NewActor(user.ID, user.Permissions)
}
