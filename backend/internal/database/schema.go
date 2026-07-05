package database

import "context"

func (db *DB) Migrate(ctx context.Context) error {
	statements := []string{
		`CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			email TEXT NOT NULL UNIQUE,
			email_normalized TEXT NOT NULL UNIQUE,
			password_hash TEXT NOT NULL,
			display_name TEXT NOT NULL,
			created_at BIGINT NOT NULL,
			updated_at BIGINT NOT NULL
		)`,
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS email_normalized TEXT`,
		`UPDATE users SET email_normalized=lower(btrim(email)) WHERE email_normalized IS NULL OR email_normalized=''`,
		`ALTER TABLE users ALTER COLUMN email_normalized SET NOT NULL`,
		`CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_normalized ON users(email_normalized)`,
		// avatar_path holds a storage-relative path like "avatars/usr_x/fil_y.png".
		// Empty string means the user has no custom avatar (fall back to initials).
		// The final path segment is content-versioned so the served URL changes
		// on every upload, side-stepping browser image caching.
		`ALTER TABLE users ADD COLUMN IF NOT EXISTS avatar_path TEXT NOT NULL DEFAULT ''`,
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
		`CREATE TABLE IF NOT EXISTS site_refresh_tokens (
			token_hash TEXT PRIMARY KEY,
			user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
			expires_at BIGINT NOT NULL,
			created_at BIGINT NOT NULL,
			rotated_at BIGINT,
			revoked_at BIGINT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_site_refresh_tokens_user ON site_refresh_tokens(user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_site_refresh_tokens_expires ON site_refresh_tokens(expires_at)`,
		`CREATE TABLE IF NOT EXISTS projects (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			description TEXT NOT NULL DEFAULT '',
			owner_user_id TEXT NOT NULL REFERENCES users(id),
			owner_subject_id TEXT NOT NULL REFERENCES permission_subjects(id),
			status TEXT NOT NULL CHECK(status IN ('active','archived')),
			storage_key TEXT NOT NULL UNIQUE,
			head_commit_id TEXT NOT NULL DEFAULT '',
			head_commit_no INTEGER NOT NULL DEFAULT 0,
			file_count INTEGER NOT NULL DEFAULT 0,
			member_count INTEGER NOT NULL DEFAULT 0,
			created_at BIGINT NOT NULL,
			updated_at BIGINT NOT NULL,
			archived_at BIGINT
		)`,
		`ALTER TABLE projects DROP COLUMN IF EXISTS sqlite_path`,
		// color is a palette key (e.g. "blue") chosen by the owner for the card
		// accent bar. Empty means "auto" — the frontend derives one from the id.
		`ALTER TABLE projects ADD COLUMN IF NOT EXISTS color TEXT NOT NULL DEFAULT ''`,
		`CREATE INDEX IF NOT EXISTS idx_projects_owner ON projects(owner_user_id)`,
		`CREATE INDEX IF NOT EXISTS idx_projects_status_updated ON projects(status, updated_at DESC)`,
		`CREATE TABLE IF NOT EXISTS project_members (
			project_id TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
			subject_id TEXT NOT NULL REFERENCES permission_subjects(id) ON DELETE CASCADE,
			user_id TEXT REFERENCES users(id) ON DELETE CASCADE,
			access_level TEXT NOT NULL CHECK(access_level IN ('viewer','editor')),
			status TEXT NOT NULL CHECK(status IN ('active','revoked')),
			granted_by_subject_id TEXT REFERENCES permission_subjects(id) ON DELETE SET NULL,
			created_at BIGINT NOT NULL,
			updated_at BIGINT NOT NULL,
			revoked_at BIGINT,
			PRIMARY KEY(project_id, subject_id)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_members_subject ON project_members(subject_id, status)`,
		`CREATE INDEX IF NOT EXISTS idx_project_members_project_status ON project_members(project_id, status)`,
		`CREATE TABLE IF NOT EXISTS search_reindex_jobs (
			id TEXT PRIMARY KEY,
			project_id TEXT REFERENCES projects(id) ON DELETE CASCADE,
			reason TEXT NOT NULL,
			status TEXT NOT NULL CHECK(status IN ('pending','running','done','failed')),
			error_message TEXT NOT NULL DEFAULT '',
			created_at BIGINT NOT NULL,
			started_at BIGINT,
			finished_at BIGINT
		)`,
		`CREATE INDEX IF NOT EXISTS idx_search_reindex_jobs_status_created ON search_reindex_jobs(status, created_at ASC)`,
		`CREATE TABLE IF NOT EXISTS project_audit_logs (
			id TEXT PRIMARY KEY,
			project_id TEXT REFERENCES projects(id) ON DELETE SET NULL,
			actor_subject_id TEXT REFERENCES permission_subjects(id) ON DELETE SET NULL,
			actor_user_id TEXT REFERENCES users(id) ON DELETE SET NULL,
			action TEXT NOT NULL,
			target_id TEXT NOT NULL DEFAULT '',
			detail TEXT NOT NULL DEFAULT '',
			created_at BIGINT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_project_audit_project_created ON project_audit_logs(project_id, created_at DESC)`,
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
