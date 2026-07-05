package project

import (
	"context"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
)

type accessCheck func(permission.Actor, string) bool

func (s Service) projectWithAccess(ctx context.Context, actor permission.Actor, projectID string, allowed accessCheck) (database.Project, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return database.Project{}, err
	}
	if !allowed(actor, project.MyAccessLevel) {
		return database.Project{}, permission.ErrForbidden
	}
	return project, nil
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

func (s Service) canReadFile(actor permission.Actor, level string) bool {
	return actor.Has("project_file.read.any") ||
		(level == "owner" && actor.Has("project_file.read.owned")) ||
		((level == "viewer" || level == "editor") && actor.Has("project_file.read.assigned"))
}

func (s Service) canUploadFile(actor permission.Actor, level string) bool {
	return actor.Has("project_file.upload.any") ||
		(level == "owner" && actor.Has("project_file.upload.owned")) ||
		(level == "editor" && actor.Has("project_file.upload.assigned"))
}

func (s Service) canReadMembers(actor permission.Actor, level string) bool {
	return actor.Has("project_share.read.any") ||
		(level == "owner" && actor.Has("project_share.read.owned"))
}

func (s Service) canManageMembers(actor permission.Actor, level string) bool {
	return actor.Has("project_share.manage.any") ||
		(level == "owner" && actor.Has("project_share.manage.owned"))
}
