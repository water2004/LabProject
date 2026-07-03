package database

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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
	Roles       []string `json:"roles"`
	Permissions []string `json:"permissions"`
	CreatedAt   int64    `json:"created_at"`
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

func (db *DB) SeedAdmin(ctx context.Context, email, password string) error {
	if email == "" || password == "" {
		return nil
	}
	var exists bool
	err := db.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE email=$1)`, email).Scan(&exists)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	userID := newID("usr")
	subjectID := "user:" + userID
	now := NowMS()
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `
		INSERT INTO users (id,email,password_hash,display_name,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$5)
	`, userID, email, string(passwordHash), "Administrator", now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO permission_subjects (id,user_id,kind,status,created_at,updated_at)
		VALUES ($1,$2,'user','active',$3,$3)
	`, subjectID, userID, now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO subject_roles (subject_id,role_id,created_at)
		VALUES ($1,'super_admin',$2)
	`, subjectID, now); err != nil {
		return err
	}
	return tx.Commit(ctx)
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

func (db *DB) UserIDForSession(ctx context.Context, tokenHash string) (string, error) {
	var userID string
	err := db.pool.QueryRow(ctx, `
		SELECT user_id
		FROM sessions
		WHERE token_hash=$1 AND expires_at>$2
	`, tokenHash, NowMS()).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return userID, err
}

func (db *DB) AuthenticateUser(ctx context.Context, email, password string) (*User, error) {
	var userID, passwordHash string
	err := db.pool.QueryRow(ctx, `
		SELECT id,password_hash FROM users WHERE lower(email)=lower($1)
	`, strings.TrimSpace(email)).Scan(&userID, &passwordHash)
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
		SELECT id,email,display_name,created_at
		FROM users
		WHERE id=$1
	`, userID).Scan(&user.ID, &user.Email, &user.DisplayName, &user.CreatedAt)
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

func newID(prefix string) string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic(err)
	}
	return prefix + "_" + hex.EncodeToString(buf[:])
}
