package projectstore

import "context"

func (s *Store) AddFile(ctx context.Context, file FileRecord) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO files (id,original_name,stored_name,relative_path,size_bytes,sha256,mime_type,uploader_subject_id,uploader_user_id,created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
	`, file.ID, file.OriginalName, file.StoredName, file.RelativePath, file.SizeBytes, file.SHA256,
		file.MimeType, file.UploaderSubjectID, file.UploaderUserID, file.CreatedAt)
	return err
}

func (s *Store) ListFiles(ctx context.Context, limit int) ([]FileRecord, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id,original_name,stored_name,relative_path,size_bytes,sha256,mime_type,uploader_subject_id,uploader_user_id,created_at
		FROM files
		ORDER BY created_at DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var files []FileRecord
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
