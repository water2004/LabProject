package project

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/projectstore"
	"labproject/backend/internal/util"
)

// CheckCanUpload verifies the actor has upload permission for the project
// without doing any actual upload work — used by handlers to reject
// unauthorized uploads before the multipart body is buffered.
func (s Service) CheckCanUpload(ctx context.Context, actor permission.Actor, projectID string) error {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !s.canUploadFile(actor, project.MyAccessLevel) {
		return permission.ErrForbidden
	}
	return nil
}

func (s Service) ListFiles(ctx context.Context, actor permission.Actor, projectID string, limit int, cursor *projectstore.FileCursor) ([]projectstore.FileRecord, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !s.canReadFile(actor, project.MyAccessLevel) {
		return nil, permission.ErrForbidden
	}
	store, err := projectstore.Open(project.SQLitePath)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	return store.ListFiles(ctx, limit, cursor)
}

func (s Service) UploadFile(ctx context.Context, actor permission.Actor, projectID, originalName, mimeType string, reader io.Reader) (projectstore.FileRecord, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return projectstore.FileRecord{}, err
	}
	if !s.canUploadFile(actor, project.MyAccessLevel) {
		return projectstore.FileRecord{}, permission.ErrForbidden
	}
	fileID := util.NewID("fil")
	safeName := safeFileName(originalName)
	if safeName == "" {
		safeName = "upload.bin"
	}
	storedName := fileID + "-" + safeName
	relativePath := filepath.ToSlash(filepath.Join("files", storedName))
	finalPath := filepath.Join(s.StorageDir, "projects", project.ID, "files", storedName)
	if err := os.MkdirAll(filepath.Dir(finalPath), 0o755); err != nil {
		return projectstore.FileRecord{}, err
	}
	tmpPath := finalPath + ".tmp"
	out, err := os.Create(tmpPath)
	if err != nil {
		return projectstore.FileRecord{}, err
	}
	hash := sha256.New()
	size, copyErr := io.Copy(out, io.TeeReader(reader, hash))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return projectstore.FileRecord{}, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return projectstore.FileRecord{}, closeErr
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return projectstore.FileRecord{}, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = os.Remove(finalPath)
		}
	}()
	file := projectstore.FileRecord{
		ID:                fileID,
		OriginalName:      originalName,
		StoredName:        storedName,
		RelativePath:      relativePath,
		SizeBytes:         size,
		SHA256:            hex.EncodeToString(hash.Sum(nil)),
		MimeType:          mimeType,
		UploaderSubjectID: actor.SubjectID,
		UploaderUserID:    actor.UserID,
		CreatedAt:         database.NowMS(),
	}
	store, err := projectstore.Open(project.SQLitePath)
	if err != nil {
		return projectstore.FileRecord{}, err
	}
	defer store.Close()
	if err := store.AddFile(ctx, file); err != nil {
		return projectstore.FileRecord{}, err
	}
	if err := s.DB.IncrementFileCount(ctx, project.ID); err != nil {
		_ = store.RemoveFile(ctx, file.ID)
		return projectstore.FileRecord{}, err
	}
	committed = true
	_ = s.DB.AddAudit(ctx, project.ID, actor.SubjectID, actor.UserID, "project.file.upload", file.ID, originalName)
	return file, nil
}

func (s Service) File(ctx context.Context, actor permission.Actor, projectID, fileID string) (database.Project, projectstore.FileRecord, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return database.Project{}, projectstore.FileRecord{}, err
	}
	if !s.canReadFile(actor, project.MyAccessLevel) {
		return database.Project{}, projectstore.FileRecord{}, permission.ErrForbidden
	}
	store, err := projectstore.Open(project.SQLitePath)
	if err != nil {
		return database.Project{}, projectstore.FileRecord{}, err
	}
	defer store.Close()
	file, err := store.FileByID(ctx, fileID)
	if errors.Is(err, sql.ErrNoRows) {
		return database.Project{}, projectstore.FileRecord{}, util.HTTPError{Status: http.StatusNotFound, Detail: "file not found"}
	}
	return project, file, err
}

var unsafeFileNameChars = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func safeFileName(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	base = unsafeFileNameChars.ReplaceAllString(base, "_")
	return strings.Trim(base, "._")
}
