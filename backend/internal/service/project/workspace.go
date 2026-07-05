package project

import (
	"context"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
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

func (s Service) projectStoreWithAccess(ctx context.Context, actor permission.Actor, projectID string, allowed accessCheck) (database.Project, *projectstore.Store, error) {
	project, err := s.projectWithAccess(ctx, actor, projectID, allowed)
	if err != nil {
		return database.Project{}, nil, err
	}
	store, err := s.openProjectStore(project)
	if err != nil {
		return database.Project{}, nil, err
	}
	return project, store, nil
}
