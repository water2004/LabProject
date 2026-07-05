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
	"labproject/backend/internal/projectstore"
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

	var manifest Manifest
	if err := readJSONFromZip(&zr.Reader, "manifest.json", &manifest); err != nil {
		return ImportResult{}, err
	}
	if manifest.Format != "lab-project-backup" || manifest.Version != 1 {
		return ImportResult{}, util.HTTPError{Status: http.StatusBadRequest, Detail: "invalid backup manifest"}
	}
	var projects []database.Project
	if err := readJSONFromZip(&zr.Reader, "database/projects.json", &projects); err != nil {
		return ImportResult{}, err
	}

	seen := make(map[string]bool, len(projects))
	for i := range projects {
		project := &projects[i]
		if strings.TrimSpace(project.ID) == "" {
			return ImportResult{}, util.HTTPError{Status: http.StatusBadRequest, Detail: "invalid project id in backup"}
		}
		if project.ID != filepath.Base(project.ID) || strings.ContainsAny(project.ID, `/\`) {
			return ImportResult{}, util.HTTPError{Status: http.StatusBadRequest, Detail: "invalid project id in backup"}
		}
		if seen[project.ID] {
			return ImportResult{}, util.HTTPError{Status: http.StatusConflict, Detail: "duplicate project id in backup"}
		}
		seen[project.ID] = true
		existing, err := s.DB.ProjectByID(ctx, project.ID)
		if err != nil {
			return ImportResult{}, err
		}
		if existing != nil {
			return ImportResult{}, util.HTTPError{Status: http.StatusConflict, Detail: "project already exists"}
		}
		project.StorageKey = project.ID
		project.SQLitePath = filepath.Join(s.StorageDir, "projects", project.ID, "project.sqlite")
	}

	stageRoot, err := os.MkdirTemp(backupDir, "import-stage-*")
	if err != nil {
		return ImportResult{}, err
	}
	defer os.RemoveAll(stageRoot)

	for _, project := range projects {
		projectRoot := filepath.Join(stageRoot, project.ID)
		if err := os.MkdirAll(projectRoot, 0o755); err != nil {
			return ImportResult{}, err
		}
		if err := extractProject(&zr.Reader, project.ID, projectRoot); err != nil {
			return ImportResult{}, err
		}
		if err := projectstore.ValidateExisting(filepath.Join(projectRoot, "project.sqlite")); err != nil {
			return ImportResult{}, util.HTTPError{Status: http.StatusBadRequest, Detail: "invalid project sqlite"}
		}
	}

	finalParent := filepath.Join(s.StorageDir, "projects")
	if err := os.MkdirAll(finalParent, 0o755); err != nil {
		return ImportResult{}, err
	}
	moved := make([]string, 0, len(projects))
	cleanupMoved := func() {
		for _, root := range moved {
			_ = os.RemoveAll(root)
		}
	}
	for _, project := range projects {
		finalRoot := filepath.Join(finalParent, project.ID)
		if _, err := os.Stat(finalRoot); err == nil {
			cleanupMoved()
			return ImportResult{}, util.HTTPError{Status: http.StatusConflict, Detail: "project files already exist"}
		} else if !os.IsNotExist(err) {
			cleanupMoved()
			return ImportResult{}, err
		}
		if err := os.Rename(filepath.Join(stageRoot, project.ID), finalRoot); err != nil {
			cleanupMoved()
			return ImportResult{}, err
		}
		moved = append(moved, finalRoot)
	}

	if err := s.DB.ImportProjects(ctx, projects); err != nil {
		cleanupMoved()
		return ImportResult{}, err
	}
	for _, project := range projects {
		_ = s.DB.AddSearchReindexJob(ctx, project.ID, "backup_import", "")
		_ = s.DB.AddAudit(ctx, project.ID, actor.SubjectID, actor.UserID, "project.backup.import", project.ID, "project import")
	}
	return ImportResult{ImportedProjects: len(projects)}, nil
}
