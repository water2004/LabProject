package database

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

func (db *DB) UpdateUserStatus(ctx context.Context, userID, status string) error {
	if status != "active" && status != "disabled" {
		return ErrInvalidStatus
	}
	now := NowMS()
	tag, err := db.pool.Exec(ctx, `
		UPDATE permission_subjects
		SET status=$2, updated_at=$3
		WHERE user_id=$1
	`, userID, status, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	if status != "active" {
		_, err = db.pool.Exec(ctx, `DELETE FROM site_refresh_tokens WHERE user_id=$1`, userID)
	}
	return err
}

func (db *DB) ResetUserPassword(ctx context.Context, userID, password string) error {
	if err := validatePassword(password); err != nil {
		return err
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tag, err := db.pool.Exec(ctx, `
		UPDATE users
		SET password_hash=$2, updated_at=$3
		WHERE id=$1
	`, userID, string(passwordHash), NowMS())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	_, err = db.pool.Exec(ctx, `DELETE FROM site_refresh_tokens WHERE user_id=$1`, userID)
	return err
}

func (db *DB) UpdateOwnAccount(ctx context.Context, userID string, email, displayName *string) (*User, error) {
	if email == nil && displayName == nil {
		return nil, ErrNoAccountChanges
	}
	current, err := db.UserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, ErrUserNotFound
	}
	nextEmail := current.Email
	nextDisplayName := current.DisplayName
	if email != nil {
		if err := validateEmail(*email); err != nil {
			return nil, err
		}
		nextEmail = strings.TrimSpace(*email)
	}
	if displayName != nil {
		if strings.TrimSpace(*displayName) == "" {
			return nil, ErrInvalidDisplayName
		}
		nextDisplayName = strings.TrimSpace(*displayName)
	}
	tag, err := db.pool.Exec(ctx, `
		UPDATE users
		SET email=$2, email_normalized=$3, display_name=$4, updated_at=$5
		WHERE id=$1
	`, userID, nextEmail, NormalizeEmail(nextEmail), nextDisplayName, NowMS())
	if err != nil {
		return nil, mapUserWriteError(err)
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrUserNotFound
	}
	return db.UserByID(ctx, userID)
}

func (db *DB) ChangeOwnPassword(ctx context.Context, userID, currentPassword, newPassword, keepRefreshHash string) error {
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	var currentHash string
	err := db.pool.QueryRow(ctx, `
		SELECT u.password_hash
		FROM users u
		JOIN permission_subjects ps ON ps.user_id=u.id
		WHERE u.id=$1 AND ps.status='active'
	`, userID).Scan(&currentHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrUserNotFound
	}
	if err != nil {
		return err
	}
	if bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(currentPassword)) != nil {
		return ErrInvalidCurrentPass
	}
	nextHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
		UPDATE users
		SET password_hash=$2, updated_at=$3
		WHERE id=$1
	`, userID, string(nextHash), NowMS())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}
	if keepRefreshHash == "" {
		_, err = tx.Exec(ctx, `DELETE FROM site_refresh_tokens WHERE user_id=$1`, userID)
	} else {
		_, err = tx.Exec(ctx, `DELETE FROM site_refresh_tokens WHERE user_id=$1 AND token_hash<>$2`, userID, keepRefreshHash)
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
