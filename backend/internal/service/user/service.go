package user

import (
	"context"

	"labproject/backend/internal/database"
	authsvc "labproject/backend/internal/service/auth"
)

type Service struct {
	DB   *database.DB
	Auth authsvc.Service
}

func (s Service) UpdateOwnAccount(ctx context.Context, userID string, email, displayName *string) (*database.User, error) {
	user, err := s.DB.UpdateOwnAccount(ctx, userID, email, displayName)
	if err != nil {
		return nil, err
	}
	if err := s.Auth.InvalidateAuthUser(ctx, userID); err != nil {
		return nil, err
	}
	return user, nil
}

func (s Service) ChangeOwnPassword(ctx context.Context, userID, currentPassword, newPassword, rawAccess, rawRefresh string) error {
	if err := s.DB.ChangeOwnPassword(ctx, userID, currentPassword, newPassword, authsvc.TokenHash(rawRefresh)); err != nil {
		return err
	}
	if err := s.Auth.DeleteAccessTokensByUserExcept(ctx, userID, rawAccess); err != nil {
		return err
	}
	return s.Auth.InvalidateAuthUser(ctx, userID)
}

func (s Service) UpdateStatus(ctx context.Context, userID, status string) error {
	if err := s.DB.UpdateUserStatus(ctx, userID, status); err != nil {
		return err
	}
	if err := s.Auth.InvalidateAuthUser(ctx, userID); err != nil {
		return err
	}
	if status != "active" {
		return s.Auth.DeleteAccessTokensByUser(ctx, userID)
	}
	return nil
}

func (s Service) ResetPassword(ctx context.Context, userID, password string) error {
	if err := s.DB.ResetUserPassword(ctx, userID, password); err != nil {
		return err
	}
	if err := s.Auth.InvalidateAuthUser(ctx, userID); err != nil {
		return err
	}
	return s.Auth.DeleteAccessTokensByUser(ctx, userID)
}
