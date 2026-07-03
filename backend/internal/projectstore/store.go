package projectstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"labproject/backend/internal/database"
	"labproject/backend/internal/util"

	_ "modernc.org/sqlite"
)

var ErrConflict = errors.New("document commit conflict")

type Store struct {
	Path string
	db   *sql.DB
}

type Commit struct {
	ID              string `json:"id"`
	CommitNo        int    `json:"commit_no"`
	ParentCommitID  string `json:"parent_commit_id"`
	ContentHash     string `json:"content_hash"`
	ContentMarkdown string `json:"content_markdown,omitempty"`
	Message         string `json:"message"`
	AuthorSubjectID string `json:"author_subject_id"`
	AuthorUserID    string `json:"author_user_id"`
	CreatedAt       int64  `json:"created_at"`
}

type Draft struct {
	SubjectID       string `json:"subject_id"`
	BaseCommitID    string `json:"base_commit_id"`
	ContentMarkdown string `json:"content_markdown"`
	ContentHash     string `json:"content_hash"`
	AutosavedAt     int64  `json:"autosaved_at"`
	Dirty           bool   `json:"dirty"`
}

type FileRecord struct {
	ID                string `json:"id"`
	OriginalName      string `json:"original_name"`
	StoredName        string `json:"stored_name"`
	RelativePath      string `json:"relative_path"`
	SizeBytes         int64  `json:"size_bytes"`
	SHA256            string `json:"sha256"`
	MimeType          string `json:"mime_type"`
	UploaderSubjectID string `json:"uploader_subject_id"`
	UploaderUserID    string `json:"uploader_user_id"`
	CreatedAt         int64  `json:"created_at"`
}

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	store := &Store{Path: path, db: db}
	if err := store.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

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
	}
	for _, stmt := range statements {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) InitProject(ctx context.Context, projectID, markdown, subjectID, userID string) (Commit, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Commit{}, err
	}
	defer tx.Rollback()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM document_refs WHERE name='HEAD'`).Scan(&exists); err != nil {
		return Commit{}, err
	}
	if exists > 0 {
		return s.Head(ctx)
	}
	now := database.NowMS()
	hash := ContentHash(markdown)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO project_meta (key,value) VALUES ('project_id',$1)
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value
	`, projectID); err != nil {
		return Commit{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO project_meta (key,value) VALUES ('schema_version','1')
		ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value
	`); err != nil {
		return Commit{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO document_blobs (hash,content_markdown,size_bytes,created_at)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT(hash) DO NOTHING
	`, hash, markdown, len([]byte(markdown)), now); err != nil {
		return Commit{}, err
	}
	commit := Commit{
		ID:              util.NewID("cmt"),
		CommitNo:        1,
		ContentHash:     hash,
		Message:         "initial document",
		AuthorSubjectID: subjectID,
		AuthorUserID:    userID,
		CreatedAt:       now,
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO document_commits (id,commit_no,parent_commit_id,content_hash,message,author_subject_id,author_user_id,created_at)
		VALUES ($1,$2,NULL,$3,$4,$5,$6,$7)
	`, commit.ID, commit.CommitNo, commit.ContentHash, commit.Message, commit.AuthorSubjectID, commit.AuthorUserID, commit.CreatedAt); err != nil {
		return Commit{}, err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO document_refs (name,commit_id,updated_at) VALUES ('HEAD',$1,$2)
	`, commit.ID, now); err != nil {
		return Commit{}, err
	}
	if err := tx.Commit(); err != nil {
		return Commit{}, err
	}
	commit.ContentMarkdown = markdown
	return commit, nil
}

func (s *Store) Head(ctx context.Context) (Commit, error) {
	return s.commitByQuery(ctx, `
		SELECT c.id,c.commit_no,COALESCE(c.parent_commit_id,''),c.content_hash,b.content_markdown,
		       c.message,c.author_subject_id,c.author_user_id,c.created_at
		FROM document_refs r
		JOIN document_commits c ON c.id=r.commit_id
		JOIN document_blobs b ON b.hash=c.content_hash
		WHERE r.name='HEAD'
	`)
}

func (s *Store) CommitByID(ctx context.Context, id string) (Commit, error) {
	return s.commitByQuery(ctx, `
		SELECT c.id,c.commit_no,COALESCE(c.parent_commit_id,''),c.content_hash,b.content_markdown,
		       c.message,c.author_subject_id,c.author_user_id,c.created_at
		FROM document_commits c
		JOIN document_blobs b ON b.hash=c.content_hash
		WHERE c.id=?
	`, id)
}

func (s *Store) commitByQuery(ctx context.Context, query string, args ...any) (Commit, error) {
	var c Commit
	err := s.db.QueryRowContext(ctx, query, args...).Scan(&c.ID, &c.CommitNo, &c.ParentCommitID, &c.ContentHash,
		&c.ContentMarkdown, &c.Message, &c.AuthorSubjectID, &c.AuthorUserID, &c.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return Commit{}, sql.ErrNoRows
	}
	return c, err
}

func (s *Store) ListCommits(ctx context.Context, limit int) ([]Commit, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,commit_no,COALESCE(parent_commit_id,''),content_hash,message,author_subject_id,author_user_id,created_at
		FROM document_commits
		ORDER BY commit_no DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var commits []Commit
	for rows.Next() {
		var c Commit
		if err := rows.Scan(&c.ID, &c.CommitNo, &c.ParentCommitID, &c.ContentHash, &c.Message,
			&c.AuthorSubjectID, &c.AuthorUserID, &c.CreatedAt); err != nil {
			return nil, err
		}
		commits = append(commits, c)
	}
	return commits, rows.Err()
}

func (s *Store) Draft(ctx context.Context, subjectID string) (*Draft, error) {
	var d Draft
	var dirty int
	err := s.db.QueryRowContext(ctx, `
		SELECT subject_id,base_commit_id,content_markdown,content_hash,autosaved_at,dirty
		FROM document_drafts
		WHERE subject_id=?
	`, subjectID).Scan(&d.SubjectID, &d.BaseCommitID, &d.ContentMarkdown, &d.ContentHash, &d.AutosavedAt, &dirty)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	d.Dirty = dirty == 1
	return &d, nil
}

func (s *Store) SaveDraft(ctx context.Context, subjectID, baseCommitID, markdown string) (Draft, error) {
	hash := ContentHash(markdown)
	now := database.NowMS()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO document_drafts (subject_id,base_commit_id,content_markdown,content_hash,autosaved_at,dirty)
		VALUES ($1,$2,$3,$4,$5,1)
		ON CONFLICT(subject_id) DO UPDATE
		SET base_commit_id=EXCLUDED.base_commit_id,
		    content_markdown=EXCLUDED.content_markdown,
		    content_hash=EXCLUDED.content_hash,
		    autosaved_at=EXCLUDED.autosaved_at,
		    dirty=1
	`, subjectID, baseCommitID, markdown, hash, now)
	return Draft{
		SubjectID:       subjectID,
		BaseCommitID:    baseCommitID,
		ContentMarkdown: markdown,
		ContentHash:     hash,
		AutosavedAt:     now,
		Dirty:           true,
	}, err
}

func (s *Store) Commit(ctx context.Context, baseCommitID, markdown, message, subjectID, userID string) (Commit, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Commit{}, err
	}
	defer tx.Rollback()
	var headID string
	if err := tx.QueryRowContext(ctx, `SELECT commit_id FROM document_refs WHERE name='HEAD'`).Scan(&headID); err != nil {
		return Commit{}, err
	}
	if headID != baseCommitID {
		return Commit{}, ErrConflict
	}
	var headNo int
	if err := tx.QueryRowContext(ctx, `SELECT commit_no FROM document_commits WHERE id=?`, headID).Scan(&headNo); err != nil {
		return Commit{}, err
	}
	now := database.NowMS()
	hash := ContentHash(markdown)
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO document_blobs (hash,content_markdown,size_bytes,created_at)
		VALUES ($1,$2,$3,$4)
		ON CONFLICT(hash) DO NOTHING
	`, hash, markdown, len([]byte(markdown)), now); err != nil {
		return Commit{}, err
	}
	if strings.TrimSpace(message) == "" {
		message = "update document"
	}
	commit := Commit{
		ID:              util.NewID("cmt"),
		CommitNo:        headNo + 1,
		ParentCommitID:  headID,
		ContentHash:     hash,
		ContentMarkdown: markdown,
		Message:         message,
		AuthorSubjectID: subjectID,
		AuthorUserID:    userID,
		CreatedAt:       now,
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO document_commits (id,commit_no,parent_commit_id,content_hash,message,author_subject_id,author_user_id,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`, commit.ID, commit.CommitNo, commit.ParentCommitID, commit.ContentHash, commit.Message,
		commit.AuthorSubjectID, commit.AuthorUserID, commit.CreatedAt); err != nil {
		return Commit{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE document_refs SET commit_id=$1, updated_at=$2 WHERE name='HEAD'`, commit.ID, now); err != nil {
		return Commit{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE document_drafts SET dirty=0 WHERE subject_id=$1`, subjectID); err != nil {
		return Commit{}, err
	}
	if err := tx.Commit(); err != nil {
		return Commit{}, err
	}
	return commit, nil
}

func (s *Store) Rollback(ctx context.Context, targetCommitID, baseCommitID, message, subjectID, userID string) (Commit, error) {
	target, err := s.CommitByID(ctx, targetCommitID)
	if err != nil {
		return Commit{}, err
	}
	if strings.TrimSpace(message) == "" {
		message = fmt.Sprintf("rollback to commit %d", target.CommitNo)
	}
	return s.Commit(ctx, baseCommitID, target.ContentMarkdown, message, subjectID, userID)
}

func (s *Store) UnifiedDiff(ctx context.Context, targetID, againstID string) (string, error) {
	target, err := s.CommitByID(ctx, targetID)
	if err != nil {
		return "", err
	}
	if againstID == "" {
		againstID = target.ParentCommitID
	}
	var base Commit
	if againstID != "" {
		base, err = s.CommitByID(ctx, againstID)
		if err != nil {
			return "", err
		}
	}
	return simpleDiff(base.ContentMarkdown, target.ContentMarkdown), nil
}

func (s *Store) AddFile(ctx context.Context, file FileRecord) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO files (id,original_name,stored_name,relative_path,size_bytes,sha256,mime_type,uploader_subject_id,uploader_user_id,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
	`, file.ID, file.OriginalName, file.StoredName, file.RelativePath, file.SizeBytes, file.SHA256,
		file.MimeType, file.UploaderSubjectID, file.UploaderUserID, file.CreatedAt)
	return err
}

func (s *Store) ListFiles(ctx context.Context, limit int) ([]FileRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,original_name,stored_name,relative_path,size_bytes,sha256,mime_type,uploader_subject_id,uploader_user_id,created_at
		FROM files
		ORDER BY created_at DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var files []FileRecord
	for rows.Next() {
		var file FileRecord
		if err := rows.Scan(&file.ID, &file.OriginalName, &file.StoredName, &file.RelativePath, &file.SizeBytes,
			&file.SHA256, &file.MimeType, &file.UploaderSubjectID, &file.UploaderUserID, &file.CreatedAt); err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, rows.Err()
}

func (s *Store) FileByID(ctx context.Context, fileID string) (FileRecord, error) {
	var file FileRecord
	err := s.db.QueryRowContext(ctx, `
		SELECT id,original_name,stored_name,relative_path,size_bytes,sha256,mime_type,uploader_subject_id,uploader_user_id,created_at
		FROM files
		WHERE id=?
	`, fileID).Scan(&file.ID, &file.OriginalName, &file.StoredName, &file.RelativePath, &file.SizeBytes,
		&file.SHA256, &file.MimeType, &file.UploaderSubjectID, &file.UploaderUserID, &file.CreatedAt)
	return file, err
}

func ContentHash(markdown string) string {
	sum := sha256.Sum256([]byte(markdown))
	return hex.EncodeToString(sum[:])
}

func simpleDiff(a, b string) string {
	aLines := strings.Split(a, "\n")
	bLines := strings.Split(b, "\n")
	var out strings.Builder
	out.WriteString("--- base\n+++ target\n")
	max := len(aLines)
	if len(bLines) > max {
		max = len(bLines)
	}
	for i := 0; i < max; i++ {
		var av, bv string
		if i < len(aLines) {
			av = aLines[i]
		}
		if i < len(bLines) {
			bv = bLines[i]
		}
		if av == bv {
			out.WriteString(" " + av + "\n")
			continue
		}
		if i < len(aLines) {
			out.WriteString("-" + av + "\n")
		}
		if i < len(bLines) {
			out.WriteString("+" + bv + "\n")
		}
	}
	return out.String()
}
