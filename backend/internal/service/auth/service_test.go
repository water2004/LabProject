package auth_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"labproject/backend/internal/database"
	"labproject/backend/internal/redisstore"
	"labproject/backend/internal/service/auth"
	"labproject/backend/internal/testutil"
)

func TestAuthServiceIssuesActorsRotatesRefreshTokensAndRevokesSessions(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	user, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "auth@example.com",
		Password:    "Auth12345!",
		DisplayName: "Auth Admin",
	})
	if err != nil {
		t.Fatalf("create auth user: %v", err)
	}
	redis := redisstore.NewMemoryStore()
	svc := auth.Service{Cfg: cfg, DB: db, Redis: redis}

	if _, _, err := svc.Login(ctx, "auth@example.com", "wrong"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("invalid login error=%v, want ErrInvalidCredentials", err)
	}
	loggedIn, session, err := svc.Login(ctx, "AUTH@example.com", "Auth12345!")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if loggedIn.ID != user.ID || session.AccessToken == "" || session.RefreshToken == "" {
		t.Fatalf("login output mismatch: user=%#v session=%#v", loggedIn, session)
	}
	actor, ok, err := svc.ActorForAccess(ctx, session.AccessToken)
	if err != nil {
		t.Fatalf("actor for access: %v", err)
	}
	if !ok || actor.UserID != user.ID || !actor.Has("project.read.any") {
		t.Fatalf("actor mismatch: ok=%v actor=%#v", ok, actor)
	}

	rotated, rotatedUser, err := svc.RotateRefresh(ctx, session.RefreshToken)
	if err != nil {
		t.Fatalf("rotate refresh: %v", err)
	}
	if rotatedUser.ID != user.ID || rotated.AccessToken == session.AccessToken || rotated.RefreshToken == session.RefreshToken {
		t.Fatalf("rotated session mismatch: user=%#v session=%#v old=%#v", rotatedUser, rotated, session)
	}
	if _, _, err := svc.RotateRefresh(ctx, session.RefreshToken); !errors.Is(err, auth.ErrInvalidRefresh) {
		t.Fatalf("old refresh error=%v, want ErrInvalidRefresh", err)
	}
	if _, ok, err := svc.ActorForAccess(ctx, rotated.AccessToken); err != nil || !ok {
		t.Fatalf("rotated access should authenticate: ok=%v err=%v", ok, err)
	}

	if err := svc.RevokeSession(ctx, rotated.AccessToken, rotated.RefreshToken); err != nil {
		t.Fatalf("revoke session: %v", err)
	}
	if _, ok, err := svc.ActorForAccess(ctx, rotated.AccessToken); err != nil || ok {
		t.Fatalf("revoked access got ok=%v err=%v, want not authenticated", ok, err)
	}
	if _, _, err := svc.RotateRefresh(ctx, rotated.RefreshToken); !errors.Is(err, auth.ErrInvalidRefresh) {
		t.Fatalf("revoked refresh error=%v, want ErrInvalidRefresh", err)
	}
}

func TestAuthServiceUsesAuthUserCacheAndInvalidationExactly(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	user, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "cache@example.com",
		Password:    "Cache12345!",
		DisplayName: "Cache Admin",
	})
	if err != nil {
		t.Fatalf("create cached user: %v", err)
	}
	redis := redisstore.NewMemoryStore()
	svc := auth.Service{Cfg: cfg, DB: db, Redis: redis}
	session, err := svc.IssueSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("issue session: %v", err)
	}
	if _, ok, err := svc.ActorForAccess(ctx, session.AccessToken); err != nil || !ok {
		t.Fatalf("initial actor ok=%v err=%v", ok, err)
	}
	if err := db.UpdateUserStatus(ctx, user.ID, "disabled"); err != nil {
		t.Fatalf("disable user: %v", err)
	}
	if _, ok, err := svc.ActorForAccess(ctx, session.AccessToken); err != nil || !ok {
		t.Fatalf("cached active user should still authenticate until invalidated: ok=%v err=%v", ok, err)
	}
	if err := svc.InvalidateAuthUser(ctx, user.ID); err != nil {
		t.Fatalf("invalidate auth user: %v", err)
	}
	if _, ok, err := svc.ActorForAccess(ctx, session.AccessToken); err != nil || ok {
		t.Fatalf("disabled user after invalidation ok=%v err=%v, want not authenticated", ok, err)
	}
}

func TestAuthServiceDeletesAccessTokensByUserWithOptionalKeep(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	user, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "delete-access@example.com",
		Password:    "DeleteAccess123!",
		DisplayName: "Delete Access Admin",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	redis := redisstore.NewMemoryStore()
	svc := auth.Service{Cfg: cfg, DB: db, Redis: redis}
	first, err := svc.IssueSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("issue first session: %v", err)
	}
	second, err := svc.IssueSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("issue second session: %v", err)
	}

	if err := svc.DeleteAccessTokensByUserExcept(ctx, user.ID, first.AccessToken); err != nil {
		t.Fatalf("delete access tokens except first: %v", err)
	}
	if _, ok, err := svc.ActorForAccess(ctx, first.AccessToken); err != nil || !ok {
		t.Fatalf("kept access token ok=%v err=%v", ok, err)
	}
	if _, ok, err := svc.ActorForAccess(ctx, second.AccessToken); err != nil || ok {
		t.Fatalf("deleted access token ok=%v err=%v, want unauthenticated", ok, err)
	}
	if err := svc.DeleteAccessTokensByUser(ctx, user.ID); err != nil {
		t.Fatalf("delete all access tokens: %v", err)
	}
	if _, ok, err := svc.ActorForAccess(ctx, first.AccessToken); err != nil || ok {
		t.Fatalf("deleted kept token ok=%v err=%v, want unauthenticated", ok, err)
	}
	if err := svc.RevokeSession(ctx, "", ""); err != nil {
		t.Fatalf("revoke empty session should be no-op: %v", err)
	}
}

func TestAuthServiceRejectsExpiredDisabledAndStoreErrorSessions(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	user, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "auth-errors@example.com",
		Password:    "AuthErrors123!",
		DisplayName: "Auth Errors",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	redis := redisstore.NewMemoryStore()
	svc := auth.Service{Cfg: cfg, DB: db, Redis: redis}

	if err := db.CreateRefreshToken(ctx, user.ID, auth.TokenHash("expired-refresh"), database.NowMS()-1); err != nil {
		t.Fatalf("create expired refresh: %v", err)
	}
	if _, _, err := svc.RotateRefresh(ctx, "expired-refresh"); !errors.Is(err, auth.ErrInvalidRefresh) {
		t.Fatalf("expired refresh error=%v, want ErrInvalidRefresh", err)
	}

	session, err := svc.IssueSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("issue session: %v", err)
	}
	if err := db.UpdateUserStatus(ctx, user.ID, "disabled"); err != nil {
		t.Fatalf("disable user: %v", err)
	}
	if _, _, err := svc.RotateRefresh(ctx, session.RefreshToken); !errors.Is(err, auth.ErrInvalidRefresh) {
		t.Fatalf("disabled refresh error=%v, want ErrInvalidRefresh", err)
	}
	if _, ok, err := svc.ActorForAccess(ctx, session.AccessToken); err != nil || ok {
		t.Fatalf("disabled actor ok=%v err=%v, want unauthenticated", ok, err)
	}

	cacheErr := errors.New("redis down")
	redis.Err = cacheErr
	if _, err := svc.IssueSession(ctx, user.ID); !errors.Is(err, cacheErr) {
		t.Fatalf("issue session redis error=%v, want cache error", err)
	}
	if err := svc.RevokeSession(ctx, session.AccessToken, ""); !errors.Is(err, cacheErr) {
		t.Fatalf("revoke access redis error=%v, want cache error", err)
	}
	if _, ok, err := svc.ActorForAccess(ctx, session.AccessToken); !errors.Is(err, cacheErr) || ok {
		t.Fatalf("actor redis error ok=%v err=%v, want cache error", ok, err)
	}
}

func TestAuthServiceCleansAccessTokenWhenRefreshPersistenceFails(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	redis := &callbackRedis{MemoryStore: redisstore.NewMemoryStore()}
	svc := auth.Service{Cfg: cfg, DB: db, Redis: redis}
	db.Close()

	if _, err := svc.IssueSession(ctx, "usr_missing"); err == nil {
		t.Fatal("IssueSession error=nil, want refresh token persistence failure")
	}
	if len(redis.deletedAccess) != 1 {
		t.Fatalf("deleted access hashes=%#v, want one cleanup", redis.deletedAccess)
	}
	if _, err := redis.GetAccessToken(ctx, redis.deletedAccess[0]); !errors.Is(err, redisstore.ErrCacheMiss) {
		t.Fatalf("cleaned access token err=%v, want ErrCacheMiss", err)
	}
}

func TestAuthServiceCleansRotatedAccessTokenWhenRotationPersistenceFails(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	user, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "rotate-cleanup@example.com",
		Password:    "RotateCleanup123!",
		DisplayName: "Rotate Cleanup",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	redis := &callbackRedis{MemoryStore: redisstore.NewMemoryStore()}
	svc := auth.Service{Cfg: cfg, DB: db, Redis: redis}
	session, err := svc.IssueSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("issue session: %v", err)
	}
	redis.afterSetAccess = db.Close

	if _, _, err := svc.RotateRefresh(ctx, session.RefreshToken); err == nil {
		t.Fatal("RotateRefresh error=nil, want persistence failure")
	}
	if len(redis.deletedAccess) != 1 {
		t.Fatalf("deleted access hashes=%#v, want rotated access cleanup", redis.deletedAccess)
	}
	if _, err := redis.GetAccessToken(ctx, redis.deletedAccess[0]); !errors.Is(err, redisstore.ErrCacheMiss) {
		t.Fatalf("rotated access token err=%v, want ErrCacheMiss", err)
	}
}

func TestAuthServiceRejectsMissingRefreshAndPropagatesCacheSetFailures(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	user, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "cache-set@example.com",
		Password:    "CacheSet123!",
		DisplayName: "Cache Set",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	cacheErr := errors.New("auth user cache write failed")
	redis := &callbackRedis{MemoryStore: redisstore.NewMemoryStore(), setAuthErr: cacheErr}
	svc := auth.Service{Cfg: cfg, DB: db, Redis: redis}

	if _, ok, err := svc.ActorForAccess(ctx, ""); err != nil || ok {
		t.Fatalf("empty access actor ok=%v err=%v, want unauthenticated nil error", ok, err)
	}
	if _, _, err := svc.RotateRefresh(ctx, "missing-refresh"); !errors.Is(err, auth.ErrInvalidRefresh) {
		t.Fatalf("missing refresh error=%v, want ErrInvalidRefresh", err)
	}
	session, err := svc.IssueSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("issue session: %v", err)
	}
	if _, ok, err := svc.ActorForAccess(ctx, session.AccessToken); !errors.Is(err, cacheErr) || ok {
		t.Fatalf("actor cache set failure ok=%v err=%v, want cache error", ok, err)
	}
}

func TestAuthServiceRejectsDisabledRefreshWithoutDeletingTokenFirst(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	user, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "disabled-refresh@example.com",
		Password:    "DisabledRefresh123!",
		DisplayName: "Disabled Refresh",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	svc := auth.Service{Cfg: cfg, DB: db, Redis: redisstore.NewMemoryStore()}
	session, err := svc.IssueSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("issue session: %v", err)
	}
	if _, err := db.Pool().Exec(ctx, `UPDATE permission_subjects SET status='disabled' WHERE user_id=$1`, user.ID); err != nil {
		t.Fatalf("disable subject without deleting refresh token: %v", err)
	}
	if _, _, err := svc.RotateRefresh(ctx, session.RefreshToken); !errors.Is(err, auth.ErrInvalidRefresh) {
		t.Fatalf("disabled user refresh error=%v, want ErrInvalidRefresh", err)
	}
}

func TestAuthServicePropagatesSessionIssueAndRevocationFailures(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	user, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "issue-failure@example.com",
		Password:    "IssueFailure123!",
		DisplayName: "Issue Failure",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	cacheErr := errors.New("set access failed")
	redis := redisstore.NewMemoryStore()
	redis.Err = cacheErr
	svc := auth.Service{Cfg: cfg, DB: db, Redis: redis}
	if _, _, err := svc.Login(ctx, user.Email, "IssueFailure123!"); !errors.Is(err, cacheErr) {
		t.Fatalf("login issue-session error=%v, want cache error", err)
	}

	redis.Err = nil
	session, err := svc.IssueSession(ctx, user.ID)
	if err != nil {
		t.Fatalf("issue session before revoke failure: %v", err)
	}
	db.Close()
	if err := svc.RevokeSession(ctx, "", session.RefreshToken); err == nil {
		t.Fatal("RevokeSession refresh delete error=nil, want database error")
	}
}

func TestAuthServiceRejectsAccessTokenForMissingUserAndPropagatesAuthUserDatabaseErrors(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	user, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "missing-access@example.com",
		Password:    "MissingAccess123!",
		DisplayName: "Missing Access",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	redis := redisstore.NewMemoryStore()
	svc := auth.Service{Cfg: cfg, DB: db, Redis: redis}
	if err := redis.SetAccessToken(ctx, redisstore.AccessToken{
		TokenHash: auth.TokenHash("ghost-access"),
		UserID:    "usr_missing",
		ExpiresAt: database.NowMS() + 60_000,
		CreatedAt: database.NowMS(),
	}, cfg.AccessDuration); err != nil {
		t.Fatalf("seed ghost access token: %v", err)
	}
	if _, ok, err := svc.ActorForAccess(ctx, "ghost-access"); !errors.Is(err, auth.ErrInvalidRefresh) || ok {
		t.Fatalf("ghost access ok=%v err=%v, want ErrInvalidRefresh", ok, err)
	}

	if err := redis.SetAccessToken(ctx, redisstore.AccessToken{
		TokenHash: auth.TokenHash("db-error-access"),
		UserID:    user.ID,
		ExpiresAt: database.NowMS() + 60_000,
		CreatedAt: database.NowMS(),
	}, cfg.AccessDuration); err != nil {
		t.Fatalf("seed db-error access token: %v", err)
	}
	db.Close()
	if _, ok, err := svc.ActorForAccess(ctx, "db-error-access"); err == nil || ok {
		t.Fatalf("db-error access ok=%v err=%v, want database error", ok, err)
	}
}

func TestAuthServicePropagatesDatabaseErrors(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	svc := auth.Service{Cfg: cfg, DB: db, Redis: redisstore.NewMemoryStore()}
	db.Close()

	if _, _, err := svc.Login(ctx, "closed@example.com", "Password123!"); err == nil {
		t.Fatal("Login error=nil, want database error")
	}
	if _, _, err := svc.RotateRefresh(ctx, "closed-refresh"); err == nil {
		t.Fatal("RotateRefresh error=nil, want database error")
	}
}

type callbackRedis struct {
	*redisstore.MemoryStore
	afterSetAccess func()
	setAuthErr     error
	deletedAccess  []string
}

func (r *callbackRedis) SetAccessToken(ctx context.Context, token redisstore.AccessToken, ttl time.Duration) error {
	if err := r.MemoryStore.SetAccessToken(ctx, token, ttl); err != nil {
		return err
	}
	if r.afterSetAccess != nil {
		r.afterSetAccess()
		r.afterSetAccess = nil
	}
	return nil
}

func (r *callbackRedis) DeleteAccessToken(ctx context.Context, tokenHash string) error {
	r.deletedAccess = append(r.deletedAccess, tokenHash)
	return r.MemoryStore.DeleteAccessToken(ctx, tokenHash)
}

func (r *callbackRedis) SetAuthUser(ctx context.Context, user redisstore.AuthUser, ttl time.Duration) error {
	if r.setAuthErr != nil {
		return r.setAuthErr
	}
	return r.MemoryStore.SetAuthUser(ctx, user, ttl)
}
