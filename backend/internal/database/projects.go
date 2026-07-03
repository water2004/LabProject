package database

import (
	"context"
	"errors"

	"labproject/backend/internal/util"

	"github.com/jackc/pgx/v5"
)

type Project struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	OwnerUserID      string `json:"owner_user_id"`
	OwnerSubjectID   string `json:"owner_subject_id"`
	OwnerDisplayName string `json:"owner_display_name"`
	Status           string `json:"status"`
	StorageKey       string `json:"-"`
	SQLitePath       string `json:"-"`
	HeadCommitID     string `json:"head_commit_id"`
	HeadCommitNo     int    `json:"head_commit_no"`
	FileCount        int    `json:"file_count"`
	MemberCount      int    `json:"member_count"`
	MyAccessLevel    string `json:"my_access_level"`
	CreatedAt        int64  `json:"created_at"`
	UpdatedAt        int64  `json:"updated_at"`
}

type ProjectMember struct {
	ProjectID            string `json:"project_id"`
	SubjectID            string `json:"subject_id"`
	UserID               string `json:"user_id"`
	DisplayName          string `json:"display_name"`
	AccessLevel          string `json:"access_level"`
	Status               string `json:"status"`
	GrantedBySubjectID   string `json:"granted_by_subject_id"`
	GrantedByDisplayName string `json:"granted_by_display_name"`
	CreatedAt            int64  `json:"created_at"`
	UpdatedAt            int64  `json:"updated_at"`
}

func (db *DB) CreateProject(ctx context.Context, project Project) error {
	_, err := db.pool.Exec(ctx, `
		INSERT INTO projects (
			id,name,description,owner_user_id,owner_subject_id,status,storage_key,sqlite_path,
			head_commit_id,head_commit_no,created_at,updated_at
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$11)
	`, project.ID, project.Name, project.Description, project.OwnerUserID, project.OwnerSubjectID,
		project.Status, project.StorageKey, project.SQLitePath, project.HeadCommitID, project.HeadCommitNo,
		project.CreatedAt)
	return err
}

func (db *DB) UpdateProjectHead(ctx context.Context, projectID, headCommitID string, headCommitNo int) error {
	_, err := db.pool.Exec(ctx, `
		UPDATE projects
		SET head_commit_id=$2, head_commit_no=$3, updated_at=$4
		WHERE id=$1
	`, projectID, headCommitID, headCommitNo, NowMS())
	return err
}

func (db *DB) ProjectByID(ctx context.Context, projectID string) (*Project, error) {
	var p Project
	err := db.pool.QueryRow(ctx, `
		SELECT p.id,p.name,p.description,p.owner_user_id,p.owner_subject_id,u.display_name,p.status,
		       p.storage_key,p.sqlite_path,p.head_commit_id,p.head_commit_no,p.file_count,p.member_count,
		       p.created_at,p.updated_at
		FROM projects p
		JOIN users u ON u.id=p.owner_user_id
		WHERE p.id=$1
	`, projectID).Scan(&p.ID, &p.Name, &p.Description, &p.OwnerUserID, &p.OwnerSubjectID, &p.OwnerDisplayName,
		&p.Status, &p.StorageKey, &p.SQLitePath, &p.HeadCommitID, &p.HeadCommitNo, &p.FileCount,
		&p.MemberCount, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

func (db *DB) ListVisibleProjects(ctx context.Context, userID, subjectID string, includeAny bool) ([]Project, error) {
	var rows pgx.Rows
	var err error
	if includeAny {
		rows, err = db.pool.Query(ctx, `
			SELECT p.id,p.name,p.description,p.owner_user_id,p.owner_subject_id,u.display_name,p.status,
			       p.storage_key,p.sqlite_path,p.head_commit_id,p.head_commit_no,p.file_count,p.member_count,
			       p.created_at,p.updated_at,
			       CASE WHEN p.owner_user_id=$1 THEN 'owner' ELSE 'admin' END AS access_level
			FROM projects p
			JOIN users u ON u.id=p.owner_user_id
			ORDER BY u.display_name ASC, p.updated_at DESC
		`, userID)
	} else {
		rows, err = db.pool.Query(ctx, `
			SELECT DISTINCT p.id,p.name,p.description,p.owner_user_id,p.owner_subject_id,u.display_name,p.status,
			       p.storage_key,p.sqlite_path,p.head_commit_id,p.head_commit_no,p.file_count,p.member_count,
			       p.created_at,p.updated_at,
			       CASE
			         WHEN p.owner_user_id=$1 THEN 'owner'
			         ELSE pm.access_level
			       END AS access_level
			FROM projects p
			JOIN users u ON u.id=p.owner_user_id
			LEFT JOIN project_members pm ON pm.project_id=p.id AND pm.subject_id=$2 AND pm.status='active'
			WHERE p.owner_user_id=$1 OR pm.subject_id IS NOT NULL
			ORDER BY p.updated_at DESC
		`, userID, subjectID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var projects []Project
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.OwnerUserID, &p.OwnerSubjectID, &p.OwnerDisplayName,
			&p.Status, &p.StorageKey, &p.SQLitePath, &p.HeadCommitID, &p.HeadCommitNo, &p.FileCount,
			&p.MemberCount, &p.CreatedAt, &p.UpdatedAt, &p.MyAccessLevel); err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}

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

func (db *DB) AddAudit(ctx context.Context, projectID, actorSubjectID, actorUserID, action, targetID, detail string) error {
	_, err := db.pool.Exec(ctx, `
		INSERT INTO project_audit_logs (id,project_id,actor_subject_id,actor_user_id,action,target_id,detail,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
	`, util.NewID("aud"), projectID, actorSubjectID, actorUserID, action, targetID, detail, NowMS())
	return err
}
