package database

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type DB struct {
	pool *pgxpool.Pool
}

type User struct {
	ID          string   `json:"id"`
	Email       string   `json:"email"`
	DisplayName string   `json:"display_name"`
	Status      string   `json:"status"`
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
	CreatedAt   int64    `json:"created_at"`
	UpdatedAt   int64    `json:"updated_at"`
}

func Open(ctx context.Context, databaseURL string) (*DB, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &DB{pool: pool}, nil
}

func (db *DB) Close() {
	db.pool.Close()
}

func (db *DB) Pool() *pgxpool.Pool {
	return db.pool
}

func NowMS() int64 {
	return time.Now().UnixMilli()
}

func (db *DB) CreateSession(ctx context.Context, userID, tokenHash string, expiresAt int64) error {
	_, err := db.pool.Exec(ctx, `
		INSERT INTO sessions (token_hash,user_id,expires_at,created_at)
		VALUES ($1,$2,$3,$4)
	`, tokenHash, userID, expiresAt, NowMS())
	return err
}

func (db *DB) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := db.pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, tokenHash)
	return err
}

func (db *DB) RefreshSession(ctx context.Context, userID, tokenHash string, expiresAt int64) (bool, error) {
	tag, err := db.pool.Exec(ctx, `
		UPDATE sessions
		SET expires_at=$3
		WHERE token_hash=$1 AND user_id=$2 AND expires_at>$4
	`, tokenHash, userID, expiresAt, NowMS())
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (db *DB) UserIDForSession(ctx context.Context, tokenHash string) (string, error) {
	var userID string
	err := db.pool.QueryRow(ctx, `
		SELECT s.user_id
		FROM sessions s
		JOIN permission_subjects ps ON ps.user_id=s.user_id
		WHERE s.token_hash=$1 AND s.expires_at>$2 AND ps.status='active'
	`, tokenHash, NowMS()).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return userID, err
}

func (db *DB) AuthenticateUser(ctx context.Context, email, password string) (*User, error) {
	var userID, passwordHash string
	err := db.pool.QueryRow(ctx, `
		SELECT u.id,u.password_hash
		FROM users u
		JOIN permission_subjects ps ON ps.user_id=u.id
		WHERE u.email_normalized=$1 AND ps.status='active'
	`, NormalizeEmail(email)).Scan(&userID, &passwordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)) != nil {
		return nil, nil
	}
	return db.UserByID(ctx, userID)
}

func (db *DB) UserByID(ctx context.Context, userID string) (*User, error) {
	var user User
	err := db.pool.QueryRow(ctx, `
		SELECT u.id,u.email,u.display_name,ps.status,u.created_at,u.updated_at
		FROM users u
		JOIN permission_subjects ps ON ps.user_id=u.id
		WHERE u.id=$1
	`, userID).Scan(&user.ID, &user.Email, &user.DisplayName, &user.Status, &user.CreatedAt, &user.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	roles, err := db.RolesForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	user.Roles = roles
	user.Permissions = PermissionsForRoles(roles)
	return &user, nil
}

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func (db *DB) RolesForUser(ctx context.Context, userID string) ([]string, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT sr.role_id
		FROM subject_roles sr
		JOIN permission_subjects ps ON ps.id=sr.subject_id
		WHERE ps.user_id=$1 AND ps.status='active'
		ORDER BY sr.role_id
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var roles []string
	for rows.Next() {
		var role string
		if err := rows.Scan(&role); err != nil {
			return nil, err
		}
		roles = append(roles, role)
	}
	return roles, rows.Err()
}
