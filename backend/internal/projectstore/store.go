package projectstore

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"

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
