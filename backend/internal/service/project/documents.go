package project

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/projectstore"
	"labproject/backend/internal/util"
)

func (s Service) HeadDocument(ctx context.Context, actor permission.Actor, projectID string) (projectstore.Commit, error) {
	_, store, err := s.projectStoreWithAccess(ctx, actor, projectID, s.canReadDocument)
	if err != nil {
		return projectstore.Commit{}, err
	}
	defer store.Close()
	return store.Head(ctx)
}

func (s Service) Draft(ctx context.Context, actor permission.Actor, projectID string) (*projectstore.Draft, error) {
	_, store, err := s.projectStoreWithAccess(ctx, actor, projectID, s.canReadDocument)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	return store.Draft(ctx, actor.SubjectID)
}

func (s Service) DiscardDraft(ctx context.Context, actor permission.Actor, projectID string) error {
	// Draft is per-subject, so anyone who was allowed to save one can drop it;
	// the same edit permission gates that.
	_, store, err := s.projectStoreWithAccess(ctx, actor, projectID, s.canEditDocument)
	if err != nil {
		return err
	}
	defer store.Close()
	return store.DeleteDraft(ctx, actor.SubjectID)
}

func (s Service) SaveDraft(ctx context.Context, actor permission.Actor, projectID string, input CommitInput) (projectstore.Draft, error) {
	project, err := s.projectWithAccess(ctx, actor, projectID, s.canEditDocument)
	if err != nil {
		return projectstore.Draft{}, err
	}
	if strings.TrimSpace(input.BaseCommitID) == "" {
		return projectstore.Draft{}, util.HTTPError{Status: http.StatusBadRequest, Detail: "base_commit_id required"}
	}
	store, err := s.openProjectStore(project)
	if err != nil {
		return projectstore.Draft{}, err
	}
	defer store.Close()
	return store.SaveDraft(ctx, actor.SubjectID, input.BaseCommitID, input.ContentMarkdown)
}

func (s Service) Commit(ctx context.Context, actor permission.Actor, projectID string, input CommitInput) (projectstore.Commit, error) {
	project, store, err := s.projectStoreWithAccess(ctx, actor, projectID, s.canEditDocument)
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
	project.HeadCommitID = commit.ID
	project.HeadCommitNo = commit.CommitNo
	project.UpdatedAt = database.NowMS()
	s.indexProject(ctx, project, commit.ContentMarkdown)
	_ = s.DB.AddAudit(ctx, project.ID, actor.SubjectID, actor.UserID, "project.document.commit", commit.ID, commit.Message)
	return commit, nil
}

func (s Service) ListCommits(ctx context.Context, actor permission.Actor, projectID string, limit int, cursor *projectstore.CommitCursor) ([]projectstore.Commit, error) {
	_, store, err := s.projectStoreWithAccess(ctx, actor, projectID, s.canReadCommit)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	return store.ListCommits(ctx, limit, cursor)
}

func (s Service) CommitByID(ctx context.Context, actor permission.Actor, projectID, commitID string) (projectstore.Commit, error) {
	_, store, err := s.projectStoreWithAccess(ctx, actor, projectID, s.canReadCommit)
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

func (s Service) Diff(ctx context.Context, actor permission.Actor, projectID, commitID, againstID string) (projectstore.DiffResult, error) {
	_, store, err := s.projectStoreWithAccess(ctx, actor, projectID, s.canReadCommit)
	if err != nil {
		return projectstore.DiffResult{}, err
	}
	defer store.Close()
	return store.Diff(ctx, commitID, againstID)
}

func (s Service) Rollback(ctx context.Context, actor permission.Actor, projectID, targetCommitID string, input CommitInput) (projectstore.Commit, error) {
	project, store, err := s.projectStoreWithAccess(ctx, actor, projectID, s.canRollback)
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
	project.HeadCommitID = commit.ID
	project.HeadCommitNo = commit.CommitNo
	project.UpdatedAt = database.NowMS()
	s.indexProject(ctx, project, commit.ContentMarkdown)
	_ = s.DB.AddAudit(ctx, project.ID, actor.SubjectID, actor.UserID, "project.commit.rollback", commit.ID, commit.Message)
	return commit, nil
}
