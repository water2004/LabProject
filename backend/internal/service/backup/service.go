package backup

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/util"
)

type Service struct {
	DB         *database.DB
	StorageDir string
}

type Manifest struct {
	Format    string             `json:"format"`
	Version   int                `json:"format_version"`
	Kind      string             `json:"kind"`
	CreatedAt int64              `json:"created_at"`
	Projects  []database.Project `json:"projects"`
}

type ImportResult struct {
	ImportedProjects int `json:"imported_projects"`
}

func (s Service) ExportProject(ctx context.Context, actor permission.Actor, projectID string) (string, string, error) {
	project, err := s.DB.ProjectByID(ctx, projectID)
	if err != nil {
		return "", "", err
	}
	if project == nil {
		return "", "", util.HTTPError{Status: http.StatusNotFound, Detail: "project not found"}
	}
	if !(actor.Has("project_backup.export.any") || (actor.Has("project_backup.export.owned") && project.OwnerUserID == actor.UserID)) {
		return "", "", permission.ErrForbidden
	}
	path, err := s.createZip("project-"+projectID+"-*.zip", Manifest{
		Format:    "lab-project-backup",
		Version:   1,
		Kind:      "project",
		CreatedAt: database.NowMS(),
		Projects:  []database.Project{*project},
	}, []database.Project{*project})
	if err != nil {
		return "", "", err
	}
	_ = s.DB.AddAudit(ctx, projectID, actor.SubjectID, actor.UserID, "project.backup.export", projectID, "project export")
	return path, filepath.Base(path), nil
}

func (s Service) ExportFull(ctx context.Context, actor permission.Actor) (string, string, error) {
	if err := actor.Require("project_backup.export.any"); err != nil {
		return "", "", err
	}
	projects, err := s.DB.ListVisibleProjects(ctx, actor.UserID, actor.SubjectID, true)
	if err != nil {
		return "", "", err
	}
	path, err := s.createZip("full-backup-*.zip", Manifest{
		Format:    "lab-project-backup",
		Version:   1,
		Kind:      "full",
		CreatedAt: database.NowMS(),
		Projects:  projects,
	}, projects)
	if err != nil {
		return "", "", err
	}
	_ = s.DB.AddAudit(ctx, "", actor.SubjectID, actor.UserID, "project.backup.export", "full", "full export")
	return path, filepath.Base(path), nil
}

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

func (s Service) createZip(pattern string, manifest Manifest, projects []database.Project) (string, error) {
	backupDir := filepath.Join(s.StorageDir, "backups")
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(backupDir, pattern)
	if err != nil {
		return "", err
	}
	defer tmp.Close()

	zw := zip.NewWriter(tmp)
	if err := writeJSON(zw, "manifest.json", manifest); err != nil {
		zw.Close()
		return "", err
	}
	if err := writeJSON(zw, "database/projects.json", projects); err != nil {
		zw.Close()
		return "", err
	}
	for _, project := range projects {
		projectRoot := filepath.Join(s.StorageDir, "projects", project.ID)
		if err := addPath(zw, projectRoot, filepath.Join("projects", project.ID)); err != nil {
			zw.Close()
			return "", err
		}
	}
	if err := zw.Close(); err != nil {
		return "", err
	}
	return tmp.Name(), nil
}

func writeJSON(zw *zip.Writer, name string, value any) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}

func addPath(zw *zip.Writer, root, zipRoot string) error {
	if _, err := os.Stat(root); os.IsNotExist(err) {
		return nil
	}
	return filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		header, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(filepath.Join(zipRoot, rel))
		header.Modified = time.UnixMilli(info.ModTime().UnixMilli())
		writer, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		_, err = writer.Write(data)
		return err
	})
}

func readJSONFromZip(zr *zip.Reader, name string, out any) error {
	for _, file := range zr.File {
		if file.Name != name {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			return err
		}
		defer rc.Close()
		return json.NewDecoder(rc).Decode(out)
	}
	return util.HTTPError{Status: http.StatusBadRequest, Detail: name + " missing from backup"}
}

func extractProject(zr *zip.Reader, projectID, destRoot string) error {
	prefix := filepath.ToSlash(filepath.Join("projects", projectID)) + "/"
	found := false
	for _, file := range zr.File {
		if !strings.HasPrefix(file.Name, prefix) {
			continue
		}
		found = true
		rel := strings.TrimPrefix(file.Name, prefix)
		if rel == "" {
			continue
		}
		cleanRel := filepath.Clean(filepath.FromSlash(rel))
		if cleanRel == "." || strings.HasPrefix(cleanRel, ".."+string(os.PathSeparator)) || filepath.IsAbs(cleanRel) {
			return errors.New("invalid path in backup")
		}
		target := filepath.Join(destRoot, cleanRel)
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := file.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		closeErr := out.Close()
		rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if !found {
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "project files missing from backup"}
	}
	return nil
}
