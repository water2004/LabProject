package projectstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"labproject/backend/internal/database"
	"labproject/backend/internal/util"
)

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

// CommitCursor identifies a commit in the paginated list. Ordering is
// commit_no DESC — commit_no is monotonic and unique per project so we
// don't need a tie-breaker.
type CommitCursor struct {
	CommitNo int `json:"n"`
}

// ListCommits returns up to `limit` commits ordered by commit_no DESC. If
// cursor is non-nil, only rows with commit_no < cursor.CommitNo are returned.
func (s *Store) ListCommits(ctx context.Context, limit int, cursor *CommitCursor) ([]Commit, error) {
	if limit <= 0 {
		limit = 50
	}
	var (
		rows *sql.Rows
		err  error
	)
	if cursor != nil {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id,commit_no,COALESCE(parent_commit_id,''),content_hash,message,author_subject_id,author_user_id,created_at
			FROM document_commits
			WHERE commit_no < ?
			ORDER BY commit_no DESC
			LIMIT ?
		`, cursor.CommitNo, limit)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id,commit_no,COALESCE(parent_commit_id,''),content_hash,message,author_subject_id,author_user_id,created_at
			FROM document_commits
			ORDER BY commit_no DESC
			LIMIT ?
		`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	commits := make([]Commit, 0, limit)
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
