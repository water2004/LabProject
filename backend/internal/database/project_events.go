package database

import (
	"context"
	"errors"

	"labproject/backend/internal/util"
)

func (db *DB) IncrementFileCount(ctx context.Context, projectID string) error {
	tag, err := db.pool.Exec(ctx, `
		UPDATE projects
		SET file_count=file_count+1, updated_at=$2
		WHERE id=$1
	`, projectID, NowMS())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("project not found")
	}
	return nil
}

func (db *DB) AddSearchReindexJob(ctx context.Context, projectID, reason, message string) error {
	_, err := db.pool.Exec(ctx, `
		INSERT INTO search_reindex_jobs (id,project_id,reason,status,error_message,created_at)
		VALUES ($1,$2,$3,'pending',$4,$5)
	`, util.NewID("srj"), projectID, reason, message, NowMS())
	return err
}

func (db *DB) AddAudit(ctx context.Context, projectID, actorSubjectID, actorUserID, action, targetID, detail string) error {
	var projectValue any = projectID
	if projectID == "" {
		projectValue = nil
	}
	_, err := db.pool.Exec(ctx, `
		INSERT INTO project_audit_logs (id,project_id,actor_subject_id,actor_user_id,action,target_id,detail,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`, util.NewID("aud"), projectValue, actorSubjectID, actorUserID, action, targetID, detail, NowMS())
	return err
}
