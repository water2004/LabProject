package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

type RefreshToken struct {
	TokenHash string
	UserID    string
	ExpiresAt int64
	CreatedAt int64
	RotatedAt *int64
	RevokedAt *int64
}

func (db *DB) CreateRefreshToken(ctx context.Context, userID, tokenHash string, expiresAt int64) error {
	_, err := db.pool.Exec(ctx, `
		INSERT INTO site_refresh_tokens (token_hash,user_id,expires_at,created_at)
		VALUES ($1,$2,$3,$4)
	`, tokenHash, userID, expiresAt, NowMS())
	return err
}

func (db *DB) GetRefreshToken(ctx context.Context, tokenHash string) (*RefreshToken, error) {
	var token RefreshToken
	err := db.pool.QueryRow(ctx, `
		SELECT token_hash,user_id,expires_at,created_at,rotated_at,revoked_at
		FROM site_refresh_tokens
		WHERE token_hash=$1
	`, tokenHash).Scan(
		&token.TokenHash,
		&token.UserID,
		&token.ExpiresAt,
		&token.CreatedAt,
		&token.RotatedAt,
		&token.RevokedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &token, err
}

func (db *DB) RotateRefreshToken(ctx context.Context, oldHash, newHash string, expiresAt int64) (string, bool, error) {
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return "", false, err
	}
	defer tx.Rollback(ctx)

	now := NowMS()
	var userID string
	err = tx.QueryRow(ctx, `
		UPDATE site_refresh_tokens
		SET rotated_at=$2, revoked_at=$2
		WHERE token_hash=$1 AND revoked_at IS NULL AND expires_at>$2
		RETURNING user_id
	`, oldHash, now).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO site_refresh_tokens (token_hash,user_id,expires_at,created_at)
		VALUES ($1,$2,$3,$4)
	`, newHash, userID, expiresAt, now); err != nil {
		return "", false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", false, err
	}
	return userID, true, nil
}

func (db *DB) DeleteRefreshToken(ctx context.Context, tokenHash string) error {
	_, err := db.pool.Exec(ctx, `DELETE FROM site_refresh_tokens WHERE token_hash=$1`, tokenHash)
	return err
}

func (db *DB) DeleteRefreshTokensForUser(ctx context.Context, userID string) error {
	_, err := db.pool.Exec(ctx, `DELETE FROM site_refresh_tokens WHERE user_id=$1`, userID)
	return err
}

func (db *DB) DeleteRefreshTokensForUserExcept(ctx context.Context, userID, keepTokenHash string) error {
	if keepTokenHash == "" {
		return db.DeleteRefreshTokensForUser(ctx, userID)
	}
	_, err := db.pool.Exec(ctx, `DELETE FROM site_refresh_tokens WHERE user_id=$1 AND token_hash<>$2`, userID, keepTokenHash)
	return err
}
