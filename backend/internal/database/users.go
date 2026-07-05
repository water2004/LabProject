package database

import (
	"context"
	"errors"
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

// UserSummary is the lightweight shape returned by directory search — enough
// to render an avatar + name + email in an autocomplete dropdown without
// dragging roles/permissions along.
type UserSummary struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	AvatarPath  string `json:"-"`
	AvatarURL   string `json:"avatar_url"`
}

// SearchUsers finds active users whose display name or email prefix-matches
// the query. Only active accounts are returned so admins don't hand a
// disabled subject to project sharing. Prefix match (rather than substring)
// keeps the query index-friendly on large tenants and mirrors how most
// directory pickers behave.
func (db *DB) SearchUsers(ctx context.Context, query string, limit int) ([]UserSummary, error) {
	q := strings.TrimSpace(query)
	if q == "" || limit <= 0 {
		return []UserSummary{}, nil
	}
	if limit > 20 {
		limit = 20
	}
	// LIKE wildcards in raw user input need to be escaped or `%` would match
	// every user in the tenant. Backslash is our escape char below.
	esc := likeEscape(q)
	pattern := esc + "%"
	rows, err := db.pool.Query(ctx, `
		SELECT u.id, u.email, u.display_name, u.avatar_path
		FROM users u
		JOIN permission_subjects ps ON ps.user_id = u.id
		WHERE ps.status = 'active'
		  AND (u.display_name ILIKE $1 ESCAPE '\'
		       OR u.email_normalized LIKE $2 ESCAPE '\')
		ORDER BY u.display_name ASC, u.id ASC
		LIMIT $3
	`, pattern, strings.ToLower(pattern), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]UserSummary, 0, limit)
	for rows.Next() {
		var u UserSummary
		if err := rows.Scan(&u.ID, &u.Email, &u.DisplayName, &u.AvatarPath); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// likeEscape escapes LIKE metacharacters so user-provided text can't be
// used as wildcards. Backslash is used as the ESCAPE char in the caller.
func likeEscape(s string) string {
	replacer := strings.NewReplacer(
		`\`, `\\`,
		`%`, `\%`,
		`_`, `\_`,
	)
	return replacer.Replace(s)
}

func (db *DB) ListUsers(ctx context.Context, limit int, cursor *UserCursor) ([]User, error) {
	var (
		rows pgx.Rows
		err  error
	)
	if cursor != nil {
		rows, err = db.pool.Query(ctx, `
			SELECT u.id,u.email,u.display_name,ps.status,u.avatar_path,u.created_at,u.updated_at
			FROM users u
			JOIN permission_subjects ps ON ps.user_id=u.id
			WHERE (u.created_at,u.id) < ($2,$3)
			ORDER BY u.created_at DESC, u.id DESC
			LIMIT $1
		`, limit, cursor.CreatedAt, cursor.ID)
	} else {
		rows, err = db.pool.Query(ctx, `
			SELECT u.id,u.email,u.display_name,ps.status,u.avatar_path,u.created_at,u.updated_at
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
		if err := rows.Scan(&user.ID, &user.Email, &user.DisplayName, &user.Status, &user.AvatarPath, &user.CreatedAt, &user.UpdatedAt); err != nil {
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

// SetAvatarPath records the new avatar path and returns the path that was
// previously set (so callers can delete the old file off disk). Returns
// ErrUserNotFound if no such user exists.
func (db *DB) SetAvatarPath(ctx context.Context, userID, avatarPath string) (oldPath string, err error) {
	// The `old` CTE snapshots the current avatar_path before the UPDATE runs,
	// so RETURNING gives us the pre-update value to clean up on disk.
	err = db.pool.QueryRow(ctx, `
		WITH old AS (SELECT id, avatar_path FROM users WHERE id=$1)
		UPDATE users
		SET avatar_path=$2, updated_at=$3
		FROM old
		WHERE users.id=old.id
		RETURNING old.avatar_path
	`, userID, avatarPath, NowMS()).Scan(&oldPath)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrUserNotFound
	}
	return oldPath, err
}

// AvatarPathForUser returns the stored avatar path for a user, or "" if none
// (or the user doesn't exist). Used by the serving endpoint.
func (db *DB) AvatarPathForUser(ctx context.Context, userID string) (string, error) {
	var path string
	err := db.pool.QueryRow(ctx, `SELECT avatar_path FROM users WHERE id=$1`, userID).Scan(&path)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return path, err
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
