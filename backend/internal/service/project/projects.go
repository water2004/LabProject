package project

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/projectstore"
	"labproject/backend/internal/util"
)

func (s Service) ListProjects(ctx context.Context, actor permission.Actor, limit int, cursor *database.ProjectCursor) ([]database.Project, error) {
	if !actor.HasAny("project.read.owned", "project.read.assigned", "project.read.any") {
		return nil, permission.ErrForbidden
	}
	return s.DB.ListVisibleProjects(ctx, actor.UserID, actor.SubjectID, actor.Has("project.read.any"), limit, cursor)
}

func (s Service) CreateProject(ctx context.Context, actor permission.Actor, input CreateProjectInput) (database.Project, error) {
	if err := actor.Require("project.create.owned"); err != nil {
		return database.Project{}, err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return database.Project{}, util.HTTPError{Status: http.StatusBadRequest, Detail: "project name required"}
	}
	projectID := util.NewID("prj")
	projectDir := filepath.Join(s.StorageDir, "projects", projectID)
	sqlitePath := filepath.Join(projectDir, "project.sqlite")
	if err := os.MkdirAll(filepath.Join(projectDir, "files"), 0o755); err != nil {
		return database.Project{}, err
	}
	store, err := projectstore.Open(sqlitePath)
	if err != nil {
		return database.Project{}, err
	}
	defer store.Close()
	initial := input.InitialMarkdown
	if strings.TrimSpace(initial) == "" {
		initial = "# " + name + "\n"
	}
	commit, err := store.InitProject(ctx, projectID, initial, actor.SubjectID, actor.UserID)
	if err != nil {
		return database.Project{}, err
	}
	now := database.NowMS()
	project := database.Project{
		ID:             projectID,
		Name:           name,
		Description:    input.Description,
		OwnerUserID:    actor.UserID,
		OwnerSubjectID: actor.SubjectID,
		Status:         "active",
		StorageKey:     projectID,
		SQLitePath:     sqlitePath,
		HeadCommitID:   commit.ID,
		HeadCommitNo:   commit.CommitNo,
		CreatedAt:      now,
		UpdatedAt:      now,
		MyAccessLevel:  "owner",
	}
	if err := s.DB.CreateProject(ctx, project); err != nil {
		return database.Project{}, err
	}
	s.indexProject(ctx, project, commit.ContentMarkdown)
	_ = s.DB.AddAudit(ctx, project.ID, actor.SubjectID, actor.UserID, "project.create", project.ID, name)
	return project, nil
}

// SetProjectStatus archives or unarchives a project. Requires project.archive.any
// for admins, project.archive.owned for the owner.
func (s Service) SetProjectStatus(ctx context.Context, actor permission.Actor, projectID, status string) error {
	if status != "active" && status != "archived" {
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "status must be 'active' or 'archived'"}
	}
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !s.canArchive(actor, project) {
		return permission.ErrForbidden
	}
	if err := s.DB.UpdateProjectStatus(ctx, projectID, status); err != nil {
		return err
	}
	action := "project.archive"
	if status == "active" {
		action = "project.unarchive"
	}
	_ = s.DB.AddAudit(ctx, projectID, actor.SubjectID, actor.UserID, action, projectID, status)
	return nil
}

func (s Service) canArchive(actor permission.Actor, project database.Project) bool {
	if actor.Has("project.archive.any") {
		return true
	}
	return project.OwnerUserID == actor.UserID && actor.Has("project.archive.owned")
}

func (s Service) Project(ctx context.Context, actor permission.Actor, projectID string) (database.Project, error) {
	project, err := s.DB.ProjectByID(ctx, projectID)
	if err != nil {
		return database.Project{}, err
	}
	if project == nil {
		return database.Project{}, util.HTTPError{Status: http.StatusNotFound, Detail: "project not found"}
	}
	level, err := s.accessLevel(ctx, actor, *project)
	if err != nil {
		return database.Project{}, err
	}
	if level == "" {
		return database.Project{}, util.HTTPError{Status: http.StatusNotFound, Detail: "project not found"}
	}
	project.MyAccessLevel = level
	return *project, nil
}
