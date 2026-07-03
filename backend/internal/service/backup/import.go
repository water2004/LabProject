package backup

import (
	"archive/zip"
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/util"
)

func (s Service) Import(ctx context.Context, actor permission.Actor, reader io.Reader) (ImportResult, error) {
	if err := actor.Require("project_backup.import.any"); err != nil {
		return ImportResult{}, err
	}
	backupDir := filepath.Join(s.StorageDir, "backups")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return ImportResult{}, err
	}
	tmp, err := os.CreateTemp(backupDir, "import-*.zip")
	if err != nil {
		return ImportResult{}, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := io.Copy(tmp, reader); err != nil {
		tmp.Close()
		return ImportResult{}, err
	}
	if err := tmp.Close(); err != nil {
		return ImportResult{}, err
	}
	zr, err := zip.OpenReader(tmpPath)
	if err != nil {
		return ImportResult{}, util.HTTPError{Status: http.StatusBadRequest, Detail: "invalid backup zip"}
	}
	defer zr.Close()

	var projects []database.Project
	if err := readJSONFromZip(&zr.Reader, "database/projects.json", &projects); err != nil {
		return ImportResult{}, err
	}

	for _, project := range projects {
		if strings.TrimSpace(project.ID) == "" {
			return ImportResult{}, util.HTTPError{Status: http.StatusBadRequest, Detail: "invalid project id in backup"}
		}
		project.StorageKey = project.ID
		project.SQLitePath = filepath.Join(s.StorageDir, "projects", project.ID, "project.sqlite")
		projectRoot := filepath.Join(s.StorageDir, "projects", project.ID)
		if err := os.MkdirAll(projectRoot, 0o755); err != nil {
			return ImportResult{}, err
		}
		if err := extractProject(&zr.Reader, project.ID, projectRoot); err != nil {
			return ImportResult{}, err
		}
		if err := s.DB.UpsertImportedProject(ctx, project); err != nil {
			return ImportResult{}, err
		}
		_ = s.DB.AddSearchReindexJob(ctx, project.ID, "backup_import", "")
		_ = s.DB.AddAudit(ctx, project.ID, actor.SubjectID, actor.UserID, "project.backup.import", project.ID, "project import")
	}
	return ImportResult{ImportedProjects: len(projects)}, nil
}
