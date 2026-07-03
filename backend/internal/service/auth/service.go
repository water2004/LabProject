package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"

	"labproject/backend/internal/config"
	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/redisstore"
)

var (
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidRefresh     = errors.New("invalid refresh token")
)

type Service struct {
	Cfg   config.Config
	DB    *database.DB
	Redis redisstore.Store
}

type Session struct {
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
}

func (s Service) Login(ctx context.Context, email, password string) (*database.User, Session, error) {
	user, err := s.DB.AuthenticateUser(ctx, email, password)
	if err != nil {
		return nil, Session{}, err
	}
	if user == nil {
		return nil, Session{}, ErrInvalidCredentials
	}
	session, err := s.IssueSession(ctx, user.ID)
	if err != nil {
		return nil, Session{}, err
	}
	return user, session, nil
}

func (s Service) IssueSession(ctx context.Context, userID string) (Session, error) {
	now := time.Now()
	session := Session{
		AccessToken:      randomToken(),
		RefreshToken:     randomToken(),
		AccessExpiresAt:  now.Add(s.Cfg.AccessDuration),
		RefreshExpiresAt: now.Add(s.Cfg.SessionDuration),
	}
	accessHash := TokenHash(session.AccessToken)
	if err := s.Redis.SetAccessToken(ctx, redisstore.AccessToken{
		TokenHash: accessHash,
		UserID:    userID,
		ExpiresAt: session.AccessExpiresAt.UnixMilli(),
		CreatedAt: now.UnixMilli(),
	}, time.Until(session.AccessExpiresAt)); err != nil {
		return Session{}, err
	}
	if err := s.DB.CreateRefreshToken(ctx, userID, TokenHash(session.RefreshToken), session.RefreshExpiresAt.UnixMilli()); err != nil {
		_ = s.Redis.DeleteAccessToken(ctx, accessHash)
		return Session{}, err
	}
	return session, nil
}

func (s Service) RotateRefresh(ctx context.Context, rawRefresh string) (Session, *database.User, error) {
	oldHash := TokenHash(rawRefresh)
	oldRefresh, err := s.DB.GetRefreshToken(ctx, oldHash)
	if err != nil {
		return Session{}, nil, err
	}
	if oldRefresh == nil || oldRefresh.RevokedAt != nil || oldRefresh.ExpiresAt <= database.NowMS() {
		return Session{}, nil, ErrInvalidRefresh
	}
	user, err := s.DB.UserByID(ctx, oldRefresh.UserID)
	if err != nil {
		return Session{}, nil, err
	}
	if user == nil || user.Status != "active" {
		return Session{}, nil, ErrInvalidRefresh
	}
	session, err := s.prepareRotatedSession(ctx, oldHash, user.ID)
	if err != nil {
		return Session{}, nil, err
	}
	return session, user, nil
}

func (s Service) RevokeSession(ctx context.Context, rawAccess, rawRefresh string) error {
	if rawAccess != "" {
		if err := s.Redis.DeleteAccessToken(ctx, TokenHash(rawAccess)); err != nil {
			return err
		}
	}
	if rawRefresh != "" {
		if err := s.DB.DeleteRefreshToken(ctx, TokenHash(rawRefresh)); err != nil {
			return err
		}
	}
	return nil
}

func (s Service) DeleteAccessTokensByUser(ctx context.Context, userID string) error {
	return s.Redis.DeleteAccessTokensByUser(ctx, userID)
}

func (s Service) DeleteAccessTokensByUserExcept(ctx context.Context, userID, keepRawAccess string) error {
	return s.Redis.DeleteAccessTokensByUserExcept(ctx, userID, TokenHash(keepRawAccess))
}

func (s Service) InvalidateAuthUser(ctx context.Context, userID string) error {
	return s.Redis.InvalidateAuthUser(ctx, userID)
}

func (s Service) ActorForAccess(ctx context.Context, rawAccess string) (permission.Actor, bool, error) {
	if rawAccess == "" {
		return permission.Actor{}, false, nil
	}
	access, err := s.Redis.GetAccessToken(ctx, TokenHash(rawAccess))
	if errors.Is(err, redisstore.ErrCacheMiss) {
		return permission.Actor{}, false, nil
	}
	if err != nil {
		return permission.Actor{}, false, err
	}
	authUser, err := s.authUser(ctx, access.UserID)
	if err != nil {
		return permission.Actor{}, false, err
	}
	if authUser.Status != "active" {
		return permission.Actor{}, false, nil
	}
	return permission.NewActor(authUser.ID, authUser.Permissions), true, nil
}

func (s Service) prepareRotatedSession(ctx context.Context, oldRefreshHash, userID string) (Session, error) {
	now := time.Now()
	session := Session{
		AccessToken:      randomToken(),
		RefreshToken:     randomToken(),
		AccessExpiresAt:  now.Add(s.Cfg.AccessDuration),
		RefreshExpiresAt: now.Add(s.Cfg.SessionDuration),
	}
	accessHash := TokenHash(session.AccessToken)
	if err := s.Redis.SetAccessToken(ctx, redisstore.AccessToken{
		TokenHash: accessHash,
		UserID:    userID,
		ExpiresAt: session.AccessExpiresAt.UnixMilli(),
		CreatedAt: now.UnixMilli(),
	}, time.Until(session.AccessExpiresAt)); err != nil {
		return Session{}, err
	}
	rotatedUserID, rotated, err := s.DB.RotateRefreshToken(ctx, oldRefreshHash, TokenHash(session.RefreshToken), session.RefreshExpiresAt.UnixMilli())
	if err != nil {
		_ = s.Redis.DeleteAccessToken(ctx, accessHash)
		return Session{}, err
	}
	if !rotated || rotatedUserID != userID {
		_ = s.Redis.DeleteAccessToken(ctx, accessHash)
		return Session{}, ErrInvalidRefresh
	}
	return session, nil
}

func (s Service) authUser(ctx context.Context, userID string) (redisstore.AuthUser, error) {
	authUser, err := s.Redis.GetAuthUser(ctx, userID)
	if err == nil {
		return authUser, nil
	}
	if err != nil && !errors.Is(err, redisstore.ErrCacheMiss) {
		return redisstore.AuthUser{}, err
	}
	user, err := s.DB.UserByID(ctx, userID)
	if err != nil {
		return redisstore.AuthUser{}, err
	}
	if user == nil {
		return redisstore.AuthUser{}, ErrInvalidRefresh
	}
	authUser = redisstore.AuthUser{
		ID:          user.ID,
		Status:      user.Status,
		Roles:       user.Roles,
		Permissions: user.Permissions,
	}
	if err := s.Redis.SetAuthUser(ctx, authUser, s.Cfg.AuthCacheTTL); err != nil {
		return redisstore.AuthUser{}, err
	}
	return authUser, nil
}

func randomToken() string {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf[:])
}

func TokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
