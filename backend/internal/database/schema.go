package database

import "context"

func (db *DB) Migrate(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			email TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			display_name TEXT NOT NULL,
			created_at BIGINT NOT NULL,
			updated_at BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS permission_subjects (
			id TEXT PRIMARY KEY,
			user_id TEXT UNIQUE REFERENCES users(id) ON DELETE CASCADE,
			kind TEXT NOT NULL CHECK(kind IN ('user','system')),
			status TEXT NOT NULL CHECK(status IN ('active','disabled','locked')),
			created_at BIGINT NOT NULL,
			updated_at BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS roles (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			system_role BOOLEAN NOT NULL DEFAULT TRUE,
			protected BOOLEAN NOT NULL DEFAULT FALSE,
			created_at BIGINT NOT NULL,
			updated_at BIGINT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS subject_roles (
			subject_id TEXT NOT NULL REFERENCES permission_subjects(id) ON DELETE CASCADE,
			role_id TEXT NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
			created_at BIGINT NOT NULL,
			PRIMARY KEY(subject_id, role_id)
		)`,
		`CREATE TABLE IF NOT EXISTS sessions (
			token_hash TEXT PRIMARY KEY,
			user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			expires_at BIGINT NOT NULL,
			created_at BIGINT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at)`,
	}
	for _, stmt := range statements {
		if _, err := db.pool.Exec(ctx, stmt); err != nil {
			return err
		}
	}
	return db.seedRoles(ctx)
}

func (db *DB) seedRoles(ctx context.Context) error {
	now := NowMS()
	roles := []struct {
		id          string
		name        string
		description string
		protected   bool
	}{
		{"project_leader", "项目负责人", "创建和管理自己负责或共享的项目", false},
		{"admin", "管理员", "查看和管理全站项目", false},
		{"super_admin", "超级管理员", "拥有全部非系统权限", true},
	}
	for _, role := range roles {
		if _, err := db.pool.Exec(ctx, `
			INSERT INTO roles (id,name,description,system_role,protected,created_at,updated_at)
			VALUES ($1,$2,$3,TRUE,$4,$5,$5)
			ON CONFLICT (id) DO UPDATE
			SET name=EXCLUDED.name,
			    description=EXCLUDED.description,
			    protected=EXCLUDED.protected,
			    updated_at=EXCLUDED.updated_at
		`, role.id, role.name, role.description, role.protected, now); err != nil {
			return err
		}
	}
	return nil
}
