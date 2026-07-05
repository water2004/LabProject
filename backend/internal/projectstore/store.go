package projectstore

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

var ErrConflict = errors.New("document commit conflict")
var ErrInvalidSchema = errors.New("invalid project sqlite schema")

const CurrentSchemaVersion = "1"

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
	// DownloadURL is populated by the HTTP layer at response time (never persisted).
	DownloadURL string `json:"download_url,omitempty"`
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

func ValidateExisting(path string) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return err
	}
	defer db.Close()

	var version string
	err = db.QueryRow(`SELECT value FROM project_meta WHERE key='schema_version'`).Scan(&version)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: schema_version missing", ErrInvalidSchema)
	}
	if err != nil {
		return err
	}
	if version != CurrentSchemaVersion {
		return fmt.Errorf("%w: unsupported schema_version %s", ErrInvalidSchema, version)
	}

	var headID string
	if err := db.QueryRow(`SELECT commit_id FROM document_refs WHERE name='HEAD'`).Scan(&headID); err != nil {
		return fmt.Errorf("%w: HEAD missing", ErrInvalidSchema)
	}
	return nil
}
