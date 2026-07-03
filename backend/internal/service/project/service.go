package project

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/projectstore"
	"labproject/backend/internal/util"
)

type Service struct {
	DB         *database.DB
	StorageDir string
}

type CreateProjectInput struct {
	Name            string `json:"name"`
	Description     string `json:"description"`
	InitialMarkdown string `json:"initial_markdown"`
}

type CommitInput struct {
	BaseCommitID    string `json:"base_commit_id"`
	ContentMarkdown string `json:"content_markdown"`
	Message         string `json:"message"`
}

func (s Service) ListProjects(ctx context.Context, actor permission.Actor) ([]database.Project, error) {
	if !actor.HasAny("project.read.owned", "project.read.assigned", "project.read.any") {
		return nil, permission.ErrForbidden
	}
	return s.DB.ListVisibleProjects(ctx, actor.UserID, actor.SubjectID, actor.Has("project.read.any"))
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
	_ = s.DB.AddAudit(ctx, project.ID, actor.SubjectID, actor.UserID, "project.create", project.ID, name)
	return project, nil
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

func (s Service) HeadDocument(ctx context.Context, actor permission.Actor, projectID string) (projectstore.Commit, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return projectstore.Commit{}, err
	}
	if !s.canReadDocument(actor, project.MyAccessLevel) {
		return projectstore.Commit{}, permission.ErrForbidden
	}
	store, err := projectstore.Open(project.SQLitePath)
	if err != nil {
		return projectstore.Commit{}, err
	}
	defer store.Close()
	return store.Head(ctx)
}

func (s Service) Draft(ctx context.Context, actor permission.Actor, projectID string) (*projectstore.Draft, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !s.canReadDocument(actor, project.MyAccessLevel) {
		return nil, permission.ErrForbidden
	}
	store, err := projectstore.Open(project.SQLitePath)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	return store.Draft(ctx, actor.SubjectID)
}

func (s Service) SaveDraft(ctx context.Context, actor permission.Actor, projectID string, input CommitInput) (projectstore.Draft, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return projectstore.Draft{}, err
	}
	if !s.canEditDocument(actor, project.MyAccessLevel) {
		return projectstore.Draft{}, permission.ErrForbidden
	}
	if strings.TrimSpace(input.BaseCommitID) == "" {
		return projectstore.Draft{}, util.HTTPError{Status: http.StatusBadRequest, Detail: "base_commit_id required"}
	}
	store, err := projectstore.Open(project.SQLitePath)
	if err != nil {
		return projectstore.Draft{}, err
	}
	defer store.Close()
	return store.SaveDraft(ctx, actor.SubjectID, input.BaseCommitID, input.ContentMarkdown)
}

func (s Service) Commit(ctx context.Context, actor permission.Actor, projectID string, input CommitInput) (projectstore.Commit, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return projectstore.Commit{}, err
	}
	if !s.canEditDocument(actor, project.MyAccessLevel) {
		return projectstore.Commit{}, permission.ErrForbidden
	}
	store, err := projectstore.Open(project.SQLitePath)
	if err != nil {
		return projectstore.Commit{}, err
	}
	defer store.Close()
	commit, err := store.Commit(ctx, input.BaseCommitID, input.ContentMarkdown, input.Message, actor.SubjectID, actor.UserID)
	if errors.Is(err, projectstore.ErrConflict) {
		return projectstore.Commit{}, util.HTTPError{Status: http.StatusConflict, Detail: "document commit conflict"}
	}
	if err != nil {
		return projectstore.Commit{}, err
	}
	if err := s.DB.UpdateProjectHead(ctx, project.ID, commit.ID, commit.CommitNo); err != nil {
		return projectstore.Commit{}, err
	}
	_ = s.DB.AddAudit(ctx, project.ID, actor.SubjectID, actor.UserID, "project.document.commit", commit.ID, commit.Message)
	return commit, nil
}

func (s Service) ListCommits(ctx context.Context, actor permission.Actor, projectID string) ([]projectstore.Commit, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !s.canReadCommit(actor, project.MyAccessLevel) {
		return nil, permission.ErrForbidden
	}
	store, err := projectstore.Open(project.SQLitePath)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	return store.ListCommits(ctx, 100)
}

func (s Service) CommitByID(ctx context.Context, actor permission.Actor, projectID, commitID string) (projectstore.Commit, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return projectstore.Commit{}, err
	}
	if !s.canReadCommit(actor, project.MyAccessLevel) {
		return projectstore.Commit{}, permission.ErrForbidden
	}
	store, err := projectstore.Open(project.SQLitePath)
	if err != nil {
		return projectstore.Commit{}, err
	}
	defer store.Close()
	commit, err := store.CommitByID(ctx, commitID)
	if errors.Is(err, sql.ErrNoRows) {
		return projectstore.Commit{}, util.HTTPError{Status: http.StatusNotFound, Detail: "commit not found"}
	}
	return commit, err
}

func (s Service) Diff(ctx context.Context, actor permission.Actor, projectID, commitID, againstID string) (string, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return "", err
	}
	if !s.canReadCommit(actor, project.MyAccessLevel) {
		return "", permission.ErrForbidden
	}
	store, err := projectstore.Open(project.SQLitePath)
	if err != nil {
		return "", err
	}
	defer store.Close()
	return store.UnifiedDiff(ctx, commitID, againstID)
}

func (s Service) Rollback(ctx context.Context, actor permission.Actor, projectID, targetCommitID string, input CommitInput) (projectstore.Commit, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return projectstore.Commit{}, err
	}
	if !s.canRollback(actor, project.MyAccessLevel) {
		return projectstore.Commit{}, permission.ErrForbidden
	}
	store, err := projectstore.Open(project.SQLitePath)
	if err != nil {
		return projectstore.Commit{}, err
	}
	defer store.Close()
	commit, err := store.Rollback(ctx, targetCommitID, input.BaseCommitID, input.Message, actor.SubjectID, actor.UserID)
	if errors.Is(err, projectstore.ErrConflict) {
		return projectstore.Commit{}, util.HTTPError{Status: http.StatusConflict, Detail: "document commit conflict"}
	}
	if err != nil {
		return projectstore.Commit{}, err
	}
	if err := s.DB.UpdateProjectHead(ctx, project.ID, commit.ID, commit.CommitNo); err != nil {
		return projectstore.Commit{}, err
	}
	_ = s.DB.AddAudit(ctx, project.ID, actor.SubjectID, actor.UserID, "project.commit.rollback", commit.ID, commit.Message)
	return commit, nil
}

func (s Service) accessLevel(ctx context.Context, actor permission.Actor, project database.Project) (string, error) {
	if actor.Has("project.read.any") {
		return "admin", nil
	}
	if project.OwnerUserID == actor.UserID && actor.Has("project.read.owned") {
		return "owner", nil
	}
	if actor.Has("project.read.assigned") {
		member, err := s.DB.MemberForSubject(ctx, project.ID, actor.SubjectID)
		if err != nil {
			return "", err
		}
		if member != nil {
			return member.AccessLevel, nil
		}
	}
	return "", nil
}

func (s Service) canReadDocument(actor permission.Actor, level string) bool {
	return actor.Has("project_document.read.any") ||
		(level == "owner" && actor.Has("project_document.read.owned")) ||
		((level == "viewer" || level == "editor") && actor.Has("project_document.read.assigned"))
}

func (s Service) canEditDocument(actor permission.Actor, level string) bool {
	return actor.Has("project_document.update.any") ||
		(level == "owner" && actor.Has("project_document.update.owned")) ||
		(level == "editor" && actor.Has("project_document.update.assigned"))
}

func (s Service) canReadCommit(actor permission.Actor, level string) bool {
	return actor.Has("project_commit.read.any") ||
		(level == "owner" && actor.Has("project_commit.read.owned")) ||
		((level == "viewer" || level == "editor") && actor.Has("project_commit.read.assigned"))
}

func (s Service) canRollback(actor permission.Actor, level string) bool {
	return actor.Has("project_commit.rollback.any") ||
		(level == "owner" && actor.Has("project_commit.rollback.owned")) ||
		(level == "editor" && actor.Has("project_commit.rollback.assigned"))
}
