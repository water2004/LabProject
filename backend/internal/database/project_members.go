package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

func (db *DB) MemberForSubject(ctx context.Context, projectID, subjectID string) (*ProjectMember, error) {
	var m ProjectMember
	err := db.pool.QueryRow(ctx, `
		SELECT project_id,subject_id,COALESCE(user_id,''),access_level,status,
		       COALESCE(granted_by_subject_id,''),created_at,updated_at
		FROM project_members
		WHERE project_id=$1 AND subject_id=$2 AND status='active'
	`, projectID, subjectID).Scan(&m.ProjectID, &m.SubjectID, &m.UserID, &m.AccessLevel, &m.Status,
		&m.GrantedBySubjectID, &m.CreatedAt, &m.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &m, err
}

func (db *DB) ListMembers(ctx context.Context, projectID string) ([]ProjectMember, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT pm.project_id,pm.subject_id,COALESCE(pm.user_id,''),COALESCE(u.display_name,''),COALESCE(u.avatar_path,''),pm.access_level,pm.status,
		       COALESCE(pm.granted_by_subject_id,''),COALESCE(grantor.display_name,''),pm.created_at,pm.updated_at
		FROM project_members pm
		LEFT JOIN users u ON u.id=pm.user_id
		LEFT JOIN permission_subjects gps ON gps.id=pm.granted_by_subject_id
		LEFT JOIN users grantor ON grantor.id=gps.user_id
		WHERE pm.project_id=$1 AND pm.status='active'
		ORDER BY u.display_name ASC
	`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var members []ProjectMember
	for rows.Next() {
		var m ProjectMember
		if err := rows.Scan(&m.ProjectID, &m.SubjectID, &m.UserID, &m.DisplayName, &m.AvatarPath, &m.AccessLevel, &m.Status,
			&m.GrantedBySubjectID, &m.GrantedByDisplayName, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, rows.Err()
}

func (db *DB) UpsertMember(ctx context.Context, projectID, userID, accessLevel, grantedBySubjectID string) error {
	var subjectID string
	if err := db.pool.QueryRow(ctx, `SELECT id FROM permission_subjects WHERE user_id=$1`, userID).Scan(&subjectID); err != nil {
		return err
	}
	now := NowMS()
	_, err := db.pool.Exec(ctx, `
		INSERT INTO project_members (project_id,subject_id,user_id,access_level,status,granted_by_subject_id,created_at,updated_at)
		VALUES ($1,$2,$3,$4,'active',$5,$6,$6)
		ON CONFLICT(project_id,subject_id) DO UPDATE
		SET access_level=EXCLUDED.access_level,
		    status='active',
		    granted_by_subject_id=EXCLUDED.granted_by_subject_id,
		    updated_at=EXCLUDED.updated_at,
		    revoked_at=NULL
	`, projectID, subjectID, userID, accessLevel, grantedBySubjectID, now)
	if err != nil {
		return err
	}
	return db.refreshProjectMemberCount(ctx, projectID)
}

func (db *DB) RevokeMember(ctx context.Context, projectID, subjectID string) error {
	now := NowMS()
	_, err := db.pool.Exec(ctx, `
		UPDATE project_members
		SET status='revoked', revoked_at=$3, updated_at=$3
		WHERE project_id=$1 AND subject_id=$2
	`, projectID, subjectID, now)
	if err != nil {
		return err
	}
	return db.refreshProjectMemberCount(ctx, projectID)
}

func (db *DB) refreshProjectMemberCount(ctx context.Context, projectID string) error {
	_, err := db.pool.Exec(ctx, `
		UPDATE projects
		SET member_count=(SELECT COUNT(*) FROM project_members WHERE project_id=$1 AND status='active')
		WHERE id=$1
	`, projectID)
	return err
}
