package projectstore

import (
	"context"
	"database/sql"
)

func (s *Store) AddFile(ctx context.Context, file FileRecord) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO files (id,original_name,stored_name,relative_path,size_bytes,sha256,mime_type,uploader_subject_id,uploader_user_id,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
	`, file.ID, file.OriginalName, file.StoredName, file.RelativePath, file.SizeBytes, file.SHA256,
		file.MimeType, file.UploaderSubjectID, file.UploaderUserID, file.CreatedAt)
	return err
}

func (s *Store) RemoveFile(ctx context.Context, fileID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM files WHERE id=?`, fileID)
	return err
}

// FileCursor identifies a file in the paginated list. Ordering is
// (created_at DESC, id DESC).
type FileCursor struct {
	CreatedAt int64  `json:"c"`
	ID        string `json:"i"`
}

// ListFiles returns up to `limit` files ordered by created_at DESC.
func (s *Store) ListFiles(ctx context.Context, limit int, cursor *FileCursor) ([]FileRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	var (
		rows *sql.Rows
		err  error
	)
	if cursor != nil {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id,original_name,stored_name,relative_path,size_bytes,sha256,mime_type,uploader_subject_id,uploader_user_id,created_at
			FROM files
			WHERE (created_at,id) < (?,?)
			ORDER BY created_at DESC, id DESC
			LIMIT ?
		`, cursor.CreatedAt, cursor.ID, limit)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id,original_name,stored_name,relative_path,size_bytes,sha256,mime_type,uploader_subject_id,uploader_user_id,created_at
			FROM files
			ORDER BY created_at DESC, id DESC
			LIMIT ?
		`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	files := make([]FileRecord, 0, limit)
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
