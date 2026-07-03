package project

import (
	"context"
	"net/http"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/util"
)

func (s Service) ListMembers(ctx context.Context, actor permission.Actor, projectID string) ([]database.ProjectMember, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !(actor.Has("project_share.read.any") || (project.MyAccessLevel == "owner" && actor.Has("project_share.read.owned"))) {
		return nil, permission.ErrForbidden
	}
	return s.DB.ListMembers(ctx, projectID)
}

func (s Service) UpsertMember(ctx context.Context, actor permission.Actor, projectID string, input MemberInput) error {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !(actor.Has("project_share.manage.any") || (project.MyAccessLevel == "owner" && actor.Has("project_share.manage.owned"))) {
		return permission.ErrForbidden
	}
	if input.AccessLevel != "viewer" && input.AccessLevel != "editor" {
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "access_level must be viewer or editor"}
	}
	if err := s.DB.UpsertMember(ctx, projectID, input.UserID, input.AccessLevel, actor.SubjectID); err != nil {
		return err
	}
	_ = s.DB.AddAudit(ctx, projectID, actor.SubjectID, actor.UserID, "project.share.grant", input.UserID, input.AccessLevel)
	return nil
}

func (s Service) RevokeMember(ctx context.Context, actor permission.Actor, projectID, subjectID string) error {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !(actor.Has("project_share.manage.any") || (project.MyAccessLevel == "owner" && actor.Has("project_share.manage.owned"))) {
		return permission.ErrForbidden
	}
	if err := s.DB.RevokeMember(ctx, projectID, subjectID); err != nil {
		return err
	}
	_ = s.DB.AddAudit(ctx, projectID, actor.SubjectID, actor.UserID, "project.share.revoke", subjectID, "")
	return nil
}
