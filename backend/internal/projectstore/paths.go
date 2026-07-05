package projectstore

import (
	"path/filepath"
)

const (
	projectsDirName = "projects"
	sqliteFileName  = "project.sqlite"
	filesDirName    = "files"
)

func ProjectsRoot(storageDir string) string {
	return filepath.Join(storageDir, projectsDirName)
}

func ProjectRoot(storageDir, storageKey string) string {
	return filepath.Join(ProjectsRoot(storageDir), storageKey)
}

func SQLitePath(storageDir, storageKey string) string {
	return filepath.Join(ProjectRoot(storageDir, storageKey), sqliteFileName)
}

func FilesDir(storageDir, storageKey string) string {
	return filepath.Join(ProjectRoot(storageDir, storageKey), filesDirName)
}

func FileRelativePath(storedName string) string {
	return filepath.ToSlash(filepath.Join(filesDirName, storedName))
}

func FilePath(storageDir, storageKey, storedName string) string {
	return filepath.Join(FilesDir(storageDir, storageKey), storedName)
}
