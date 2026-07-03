package database

import (
	"context"
	"errors"
	"net/mail"
	"strings"

	"labproject/backend/internal/util"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

const (
	RoleProjectLeader = "project_leader"
	RoleAdmin         = "admin"
)

var (
	ErrAlreadyInitialized = errors.New("system already initialized")
	ErrDuplicateEmail     = errors.New("email already exists")
	ErrInvalidEmail       = errors.New("invalid email")
	ErrInvalidPassword    = errors.New("password must be at least 8 characters")
	ErrInvalidRole        = errors.New("invalid user role")
	ErrInvalidStatus      = errors.New("invalid user status")
	ErrInvalidDisplayName = errors.New("display name is required")
	ErrInvalidCurrentPass = errors.New("current password is incorrect")
	ErrNoAccountChanges   = errors.New("no account changes provided")
	ErrUserNotFound       = errors.New("user not found")
)

type CreateUserInput struct {
	Email       string
	Password    string
	DisplayName string
	RoleID      string
}

func (db *DB) SystemInitialized(ctx context.Context) (bool, error) {
	var count int
	err := db.pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count)
	return count > 0, err
}

func (db *DB) CreateInitialAdmin(ctx context.Context, input CreateUserInput) (*User, error) {
	input.RoleID = RoleAdmin
	if err := validateCreateUserInput(input); err != nil {
		return nil, err
	}
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `LOCK TABLE users IN EXCLUSIVE MODE`); err != nil {
		return nil, err
	}
	var count int
	if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, ErrAlreadyInitialized
	}

	userID, err := createUserTx(ctx, tx, input)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return db.UserByID(ctx, userID)
}

func (db *DB) CreateUser(ctx context.Context, input CreateUserInput) (*User, error) {
	if err := validateCreateUserInput(input); err != nil {
		return nil, err
	}
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	userID, err := createUserTx(ctx, tx, input)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return db.UserByID(ctx, userID)
}

func (db *DB) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT u.id,u.email,u.display_name,ps.status,u.created_at,u.updated_at
		FROM users u
		JOIN permission_subjects ps ON ps.user_id=u.id
		ORDER BY u.created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		var user User
		if err := rows.Scan(&user.ID, &user.Email, &user.DisplayName, &user.Status, &user.CreatedAt, &user.UpdatedAt); err != nil {
			return nil, err
		}
		roles, err := db.RolesForUser(ctx, user.ID)
		if err != nil {
			return nil, err
		}
		user.Roles = roles
		user.Permissions = PermissionsForRoles(roles)
		users = append(users, user)
	}
	return users, rows.Err()
}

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

func createUserTx(ctx context.Context, tx pgx.Tx, input CreateUserInput) (string, error) {
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	email := strings.TrimSpace(input.Email)
	userID := util.NewID("usr")
	subjectID := "user:" + userID
	now := NowMS()
	if _, err := tx.Exec(ctx, `
		INSERT INTO users (id,email,email_normalized,password_hash,display_name,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$6)
	`, userID, email, NormalizeEmail(email), string(passwordHash), strings.TrimSpace(input.DisplayName), now); err != nil {
		return "", mapUserWriteError(err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO permission_subjects (id,user_id,kind,status,created_at,updated_at)
		VALUES ($1,$2,'user','active',$3,$3)
	`, subjectID, userID, now); err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO subject_roles (subject_id,role_id,created_at)
		VALUES ($1,$2,$3)
	`, subjectID, input.RoleID, now); err != nil {
		return "", err
	}
	return userID, nil
}

func validateCreateUserInput(input CreateUserInput) error {
	if err := validateEmail(input.Email); err != nil {
		return err
	}
	if err := validatePassword(input.Password); err != nil {
		return err
	}
	if strings.TrimSpace(input.DisplayName) == "" {
		return ErrInvalidDisplayName
	}
	if input.RoleID != RoleProjectLeader && input.RoleID != RoleAdmin {
		return ErrInvalidRole
	}
	return nil
}

func validateEmail(email string) error {
	trimmed := strings.TrimSpace(email)
	parsed, err := mail.ParseAddress(trimmed)
	if err != nil || parsed.Address != trimmed {
		return ErrInvalidEmail
	}
	return nil
}

func validatePassword(password string) error {
	if len(password) < 8 {
		return ErrInvalidPassword
	}
	return nil
}

func mapUserWriteError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if strings.Contains(pgErr.ConstraintName, "email") {
			return ErrDuplicateEmail
		}
	}
	return err
}
