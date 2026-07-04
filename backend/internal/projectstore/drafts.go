package projectstore

import (
	"context"
	"database/sql"
	"errors"

	"labproject/backend/internal/database"
)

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

func (s *Store) DeleteDraft(ctx context.Context, subjectID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM document_drafts WHERE subject_id=?`, subjectID)
	return err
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
