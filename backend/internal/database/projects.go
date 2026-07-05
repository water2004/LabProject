package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

func (db *DB) CreateProject(ctx context.Context, project Project) error {
	_, err := db.pool.Exec(ctx, `
		INSERT INTO projects (
			id,name,description,owner_user_id,owner_subject_id,status,color,storage_key,sqlite_path,
			head_commit_id,head_commit_no,created_at,updated_at
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$12)
	`, project.ID, project.Name, project.Description, project.OwnerUserID, project.OwnerSubjectID,
		project.Status, project.Color, project.StorageKey, project.SQLitePath, project.HeadCommitID, project.HeadCommitNo,
		project.CreatedAt)
	return err
}

// UpdateProjectColor sets the card accent palette key. Empty string resets to
// auto (id-derived) color.
func (db *DB) UpdateProjectColor(ctx context.Context, projectID, color string) error {
	_, err := db.pool.Exec(ctx, `
		UPDATE projects SET color=$2, updated_at=$3 WHERE id=$1
	`, projectID, color, NowMS())
	return err
}

func (db *DB) UpsertImportedProject(ctx context.Context, project Project) error {
	_, err := db.pool.Exec(ctx, `
		INSERT INTO projects (
			id,name,description,owner_user_id,owner_subject_id,status,color,storage_key,sqlite_path,
			head_commit_id,head_commit_no,file_count,member_count,created_at,updated_at,archived_at
		)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,NULLIF($16,0))
		ON CONFLICT(id) DO UPDATE
		SET name=EXCLUDED.name,
		    description=EXCLUDED.description,
		    owner_user_id=EXCLUDED.owner_user_id,
		    owner_subject_id=EXCLUDED.owner_subject_id,
		    status=EXCLUDED.status,
		    color=EXCLUDED.color,
		    storage_key=EXCLUDED.storage_key,
		    sqlite_path=EXCLUDED.sqlite_path,
		    head_commit_id=EXCLUDED.head_commit_id,
		    head_commit_no=EXCLUDED.head_commit_no,
		    file_count=EXCLUDED.file_count,
		    member_count=EXCLUDED.member_count,
		    updated_at=EXCLUDED.updated_at,
		    archived_at=EXCLUDED.archived_at
	`, project.ID, project.Name, project.Description, project.OwnerUserID, project.OwnerSubjectID, project.Status,
		project.Color, project.StorageKey, project.SQLitePath, project.HeadCommitID, project.HeadCommitNo, project.FileCount,
		project.MemberCount, project.CreatedAt, project.UpdatedAt, int64(0))
	return err
}

// UpdateProjectStatus flips between 'active' and 'archived', maintaining the
// archived_at timestamp so callers can tell when the archive happened.
func (db *DB) UpdateProjectStatus(ctx context.Context, projectID, status string) error {
	if status != "active" && status != "archived" {
		return errors.New("invalid project status")
	}
	now := NowMS()
	if status == "archived" {
		_, err := db.pool.Exec(ctx, `
			UPDATE projects
			SET status='archived', archived_at=$2, updated_at=$2
			WHERE id=$1
		`, projectID, now)
		return err
	}
	_, err := db.pool.Exec(ctx, `
		UPDATE projects
		SET status='active', archived_at=NULL, updated_at=$2
		WHERE id=$1
	`, projectID, now)
	return err
}

// TransferProjectOwner reassigns ownership to a different user atomically.
// If the new owner previously held a member row on the project, that row is
// revoked (ownership supersedes it). Optionally the previous owner is
// re-admitted as an editor member so they don't lose access.
//
// Returns the newly-refreshed member count so the caller can spot rare cases
// where the ON CONFLICT branch actually reactivated an existing revoked row.
func (db *DB) TransferProjectOwner(ctx context.Context, projectID, newOwnerUserID, newOwnerSubjectID, oldOwnerUserID, oldOwnerSubjectID, actorSubjectID string, keepOldOwnerAsEditor bool) error {
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	now := NowMS()
	// Owner update is first: if it fails (missing project, FK violation) we
	// never touch the members table.
	tag, err := tx.Exec(ctx, `
		UPDATE projects
		SET owner_user_id=$2, owner_subject_id=$3, updated_at=$4
		WHERE id=$1
	`, projectID, newOwnerUserID, newOwnerSubjectID, now)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return errors.New("project not found")
	}
	// New owner shouldn't also live in project_members — retire any active
	// row for them. Ownership is the stronger grant.
	if _, err := tx.Exec(ctx, `
		UPDATE project_members
		SET status='revoked', revoked_at=$3, updated_at=$3
		WHERE project_id=$1 AND subject_id=$2 AND status='active'
	`, projectID, newOwnerSubjectID, now); err != nil {
		return err
	}
	// Optionally keep the outgoing owner around as an editor. Upsert so an
	// old revoked row is reactivated instead of causing a PK collision.
	if keepOldOwnerAsEditor && oldOwnerSubjectID != "" && oldOwnerSubjectID != newOwnerSubjectID {
		if _, err := tx.Exec(ctx, `
			INSERT INTO project_members
				(project_id,subject_id,user_id,access_level,status,granted_by_subject_id,created_at,updated_at)
			VALUES ($1,$2,$3,'editor','active',$4,$5,$5)
			ON CONFLICT(project_id,subject_id) DO UPDATE
			SET access_level='editor',
			    status='active',
			    granted_by_subject_id=EXCLUDED.granted_by_subject_id,
			    updated_at=EXCLUDED.updated_at,
			    revoked_at=NULL
		`, projectID, oldOwnerSubjectID, oldOwnerUserID, actorSubjectID, now); err != nil {
			return err
		}
	}
	// Rebuild the cached member_count so /projects listings stay honest.
	if _, err := tx.Exec(ctx, `
		UPDATE projects
		SET member_count=(SELECT COUNT(*) FROM project_members WHERE project_id=$1 AND status='active')
		WHERE id=$1
	`, projectID); err != nil {
		return err
	}
	return tx.Commit(ctx)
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
		SELECT p.id,p.name,p.description,p.owner_user_id,p.owner_subject_id,u.display_name,u.avatar_path,p.color,p.status,
		       p.storage_key,p.sqlite_path,p.head_commit_id,p.head_commit_no,p.file_count,p.member_count,
		       p.created_at,p.updated_at
		FROM projects p
		JOIN users u ON u.id=p.owner_user_id
		WHERE p.id=$1
	`, projectID).Scan(&p.ID, &p.Name, &p.Description, &p.OwnerUserID, &p.OwnerSubjectID, &p.OwnerDisplayName, &p.OwnerAvatarPath,
		&p.Color, &p.Status, &p.StorageKey, &p.SQLitePath, &p.HeadCommitID, &p.HeadCommitNo, &p.FileCount,
		&p.MemberCount, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &p, err
}

// ProjectCursor identifies a project in the paginated list. Ordering is
// (updated_at DESC, id DESC) so ties resolve stably even at ms granularity.
type ProjectCursor struct {
	UpdatedAt int64  `json:"u"`
	ID        string `json:"i"`
}

// ListAllVisibleProjects returns every project visible to the caller,
// unpaginated. Only for internal callers that genuinely need to iterate
// all projects (backup export, search index scan).
func (db *DB) ListAllVisibleProjects(ctx context.Context, userID, subjectID string, includeAny bool) ([]Project, error) {
	// Loop through pages of a large size so we don't hold every project
	// in a single query result when the corpus grows large.
	const pageSize = 500
	var (
		all    []Project
		cursor *ProjectCursor
	)
	for {
		batch, err := db.ListVisibleProjects(ctx, userID, subjectID, includeAny, pageSize, cursor)
		if err != nil {
			return nil, err
		}
		all = append(all, batch...)
		if len(batch) < pageSize {
			return all, nil
		}
		last := batch[len(batch)-1]
		cursor = &ProjectCursor{UpdatedAt: last.UpdatedAt, ID: last.ID}
	}
}

// ListVisibleProjects returns up to `limit` projects visible to the caller,
// ordered by updated_at DESC. Pass a non-nil cursor to fetch the page after
// that item.
func (db *DB) ListVisibleProjects(ctx context.Context, userID, subjectID string, includeAny bool, limit int, cursor *ProjectCursor) ([]Project, error) {
	// Cursor filter appended in-line so the two query shapes below stay
	// as close as possible to what they used to be.
	var (
		rows pgx.Rows
		err  error
	)
	if includeAny {
		if cursor != nil {
			rows, err = db.pool.Query(ctx, `
				SELECT p.id,p.name,p.description,p.owner_user_id,p.owner_subject_id,u.display_name,p.status,
				       p.storage_key,p.sqlite_path,p.head_commit_id,p.head_commit_no,p.file_count,p.member_count,
				       p.created_at,p.updated_at,
				       CASE WHEN p.owner_user_id=$1 THEN 'owner' ELSE 'admin' END AS access_level,
				       u.avatar_path,p.color
				FROM projects p
				JOIN users u ON u.id=p.owner_user_id
				WHERE (p.updated_at,p.id) < ($3,$4)
				ORDER BY p.updated_at DESC, p.id DESC
				LIMIT $2
			`, userID, limit, cursor.UpdatedAt, cursor.ID)
		} else {
			rows, err = db.pool.Query(ctx, `
				SELECT p.id,p.name,p.description,p.owner_user_id,p.owner_subject_id,u.display_name,p.status,
				       p.storage_key,p.sqlite_path,p.head_commit_id,p.head_commit_no,p.file_count,p.member_count,
				       p.created_at,p.updated_at,
				       CASE WHEN p.owner_user_id=$1 THEN 'owner' ELSE 'admin' END AS access_level,
				       u.avatar_path,p.color
				FROM projects p
				JOIN users u ON u.id=p.owner_user_id
				ORDER BY p.updated_at DESC, p.id DESC
				LIMIT $2
			`, userID, limit)
		}
	} else {
		if cursor != nil {
			rows, err = db.pool.Query(ctx, `
				SELECT DISTINCT p.id,p.name,p.description,p.owner_user_id,p.owner_subject_id,u.display_name,p.status,
				       p.storage_key,p.sqlite_path,p.head_commit_id,p.head_commit_no,p.file_count,p.member_count,
				       p.created_at,p.updated_at,
				       CASE
				         WHEN p.owner_user_id=$1 THEN 'owner'
				         ELSE pm.access_level
				       END AS access_level,
				       u.avatar_path,p.color
				FROM projects p
				JOIN users u ON u.id=p.owner_user_id
				LEFT JOIN project_members pm ON pm.project_id=p.id AND pm.subject_id=$2 AND pm.status='active'
				WHERE (p.owner_user_id=$1 OR pm.subject_id IS NOT NULL)
				  AND (p.updated_at,p.id) < ($4,$5)
				ORDER BY p.updated_at DESC, p.id DESC
				LIMIT $3
			`, userID, subjectID, limit, cursor.UpdatedAt, cursor.ID)
		} else {
			rows, err = db.pool.Query(ctx, `
				SELECT DISTINCT p.id,p.name,p.description,p.owner_user_id,p.owner_subject_id,u.display_name,p.status,
				       p.storage_key,p.sqlite_path,p.head_commit_id,p.head_commit_no,p.file_count,p.member_count,
				       p.created_at,p.updated_at,
				       CASE
				         WHEN p.owner_user_id=$1 THEN 'owner'
				         ELSE pm.access_level
				       END AS access_level,
				       u.avatar_path,p.color
				FROM projects p
				JOIN users u ON u.id=p.owner_user_id
				LEFT JOIN project_members pm ON pm.project_id=p.id AND pm.subject_id=$2 AND pm.status='active'
				WHERE p.owner_user_id=$1 OR pm.subject_id IS NOT NULL
				ORDER BY p.updated_at DESC, p.id DESC
				LIMIT $3
			`, userID, subjectID, limit)
		}
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	projects := make([]Project, 0, limit)
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Description, &p.OwnerUserID, &p.OwnerSubjectID, &p.OwnerDisplayName,
			&p.Status, &p.StorageKey, &p.SQLitePath, &p.HeadCommitID, &p.HeadCommitNo, &p.FileCount,
			&p.MemberCount, &p.CreatedAt, &p.UpdatedAt, &p.MyAccessLevel, &p.OwnerAvatarPath, &p.Color); err != nil {
			return nil, err
		}
		projects = append(projects, p)
	}
	return projects, rows.Err()
}
