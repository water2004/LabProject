package database

import (
	"context"
	"strings"

	"labproject/backend/internal/util"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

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

// UserCursor identifies a user in the paginated list. Ordering is
// (created_at DESC, id DESC).
type UserCursor struct {
	CreatedAt int64  `json:"c"`
	ID        string `json:"i"`
}

func (db *DB) ListUsers(ctx context.Context, limit int, cursor *UserCursor) ([]User, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if cursor != nil {
		rows, err = db.pool.Query(ctx, `
			SELECT u.id,u.email,u.display_name,ps.status,u.created_at,u.updated_at
			FROM users u
			JOIN permission_subjects ps ON ps.user_id=u.id
			WHERE (u.created_at,u.id) < ($2,$3)
			ORDER BY u.created_at DESC, u.id DESC
			LIMIT $1
		`, limit, cursor.CreatedAt, cursor.ID)
	} else {
		rows, err = db.pool.Query(ctx, `
			SELECT u.id,u.email,u.display_name,ps.status,u.created_at,u.updated_at
			FROM users u
			JOIN permission_subjects ps ON ps.user_id=u.id
			ORDER BY u.created_at DESC, u.id DESC
			LIMIT $1
		`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := make([]User, 0, limit)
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
