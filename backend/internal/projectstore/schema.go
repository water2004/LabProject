package projectstore

func (s *Store) migrate() error {
	statements := []string{
		`PRAGMA foreign_keys = ON`,
		`CREATE TABLE IF NOT EXISTS project_meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS document_blobs (
			hash TEXT PRIMARY KEY,
			content_markdown TEXT NOT NULL,
			size_bytes INTEGER NOT NULL,
			created_at INTEGER NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS document_commits (
			id TEXT PRIMARY KEY,
			commit_no INTEGER NOT NULL UNIQUE,
			parent_commit_id TEXT,
			content_hash TEXT NOT NULL,
			message TEXT NOT NULL DEFAULT '',
			author_subject_id TEXT NOT NULL,
			author_user_id TEXT NOT NULL,
			created_at INTEGER NOT NULL,
			FOREIGN KEY(parent_commit_id) REFERENCES document_commits(id),
			FOREIGN KEY(content_hash) REFERENCES document_blobs(hash)
		)`,
		`CREATE INDEX IF NOT EXISTS idx_document_commits_created ON document_commits(created_at DESC)`,
		`CREATE TABLE IF NOT EXISTS document_refs (
			name TEXT PRIMARY KEY,
			commit_id TEXT NOT NULL,
			updated_at INTEGER NOT NULL,
			FOREIGN KEY(commit_id) REFERENCES document_commits(id)
		)`,
		`CREATE TABLE IF NOT EXISTS document_drafts (
			subject_id TEXT PRIMARY KEY,
			base_commit_id TEXT NOT NULL,
			content_markdown TEXT NOT NULL,
			content_hash TEXT NOT NULL,
			autosaved_at INTEGER NOT NULL,
			dirty INTEGER NOT NULL DEFAULT 1,
			FOREIGN KEY(base_commit_id) REFERENCES document_commits(id)
		)`,
		`CREATE TABLE IF NOT EXISTS files (
			id TEXT PRIMARY KEY,
			original_name TEXT NOT NULL,
			stored_name TEXT NOT NULL,
			relative_path TEXT NOT NULL,
			size_bytes INTEGER NOT NULL,
			sha256 TEXT NOT NULL,
			mime_type TEXT NOT NULL DEFAULT '',
			uploader_subject_id TEXT NOT NULL,
			uploader_user_id TEXT NOT NULL,
			created_at INTEGER NOT NULL
		)`,
		`INSERT INTO project_meta (key,value)
		 VALUES ('schema_version','1')
		 ON CONFLICT(key) DO UPDATE SET value=EXCLUDED.value`,
	}
	for _, stmt := range statements {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}
