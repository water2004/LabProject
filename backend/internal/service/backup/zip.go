package backup

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"labproject/backend/internal/database"
	"labproject/backend/internal/projectstore"
	"labproject/backend/internal/util"
)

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
		projectRoot := projectstore.ProjectRoot(s.StorageDir, project.StorageKey)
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
