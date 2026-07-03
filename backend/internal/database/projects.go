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

func (db *DB) UpsertImportedProject(ctx context.Context, project Project) error {
	_, err := db.pool.Exec(ctx, `
		INSERT INTO projects (
			id,name,description,owner_user_id,owner_subject_id,status,storage_key,sqlite_path,
			head_commit_id,head_commit_no,file_count,member_count,created_at,updated_at,archived_at
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,NULLIF($15,0))
		ON CONFLICT(id) DO UPDATE
		SET name=EXCLUDED.name,
		    description=EXCLUDED.description,
		    owner_user_id=EXCLUDED.owner_user_id,
		    owner_subject_id=EXCLUDED.owner_subject_id,
		    status=EXCLUDED.status,
		    storage_key=EXCLUDED.storage_key,
		    sqlite_path=EXCLUDED.sqlite_path,
		    head_commit_id=EXCLUDED.head_commit_id,
		    head_commit_no=EXCLUDED.head_commit_no,
		    file_count=EXCLUDED.file_count,
		    member_count=EXCLUDED.member_count,
		    updated_at=EXCLUDED.updated_at,
		    archived_at=EXCLUDED.archived_at
	`, project.ID, project.Name, project.Description, project.OwnerUserID, project.OwnerSubjectID, project.Status,
		project.StorageKey, project.SQLitePath, project.HeadCommitID, project.HeadCommitNo, project.FileCount,
		project.MemberCount, project.CreatedAt, project.UpdatedAt, int64(0))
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

func (db *DB) ListMembers(ctx context.Context, projectID string) ([]ProjectMember, error) {
	rows, err := db.pool.Query(ctx, `
		SELECT pm.project_id,pm.subject_id,COALESCE(pm.user_id,''),COALESCE(u.display_name,''),pm.access_level,pm.status,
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
		if err := rows.Scan(&m.ProjectID, &m.SubjectID, &m.UserID, &m.DisplayName, &m.AccessLevel, &m.Status,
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
	_, err = db.pool.Exec(ctx, `
		UPDATE projects
		SET member_count=(SELECT COUNT(*) FROM project_members WHERE project_id=$1 AND status='active')
		WHERE id=$1
	`, projectID)
	return err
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
	_, err = db.pool.Exec(ctx, `
		UPDATE projects
		SET member_count=(SELECT COUNT(*) FROM project_members WHERE project_id=$1 AND status='active')
		WHERE id=$1
	`, projectID)
	return err
}

func (db *DB) IncrementFileCount(ctx context.Context, projectID string) error {
	_, err := db.pool.Exec(ctx, `
		UPDATE projects
		SET file_count=file_count+1, updated_at=$2
		WHERE id=$1
	`, projectID, NowMS())
	return err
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
