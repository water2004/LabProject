package project

import (
	"labproject/backend/internal/database"
	"labproject/backend/internal/projectstore"
)

func (s Service) projectSQLitePath(project database.Project) string {
	return projectstore.SQLitePath(s.StorageDir, project.StorageKey)
}

func (s Service) projectFilePath(project database.Project, storedName string) string {
	return projectstore.FilePath(s.StorageDir, project.StorageKey, storedName)
}

func (s Service) openProjectStore(project database.Project) (*projectstore.Store, error) {
	return projectstore.Open(s.projectSQLitePath(project))
}
