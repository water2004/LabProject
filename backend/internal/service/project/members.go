package project

import (
	"context"
	"net/http"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/util"
)

func (s Service) ListMembers(ctx context.Context, actor permission.Actor, projectID string) ([]database.ProjectMember, error) {
	_, err := s.projectWithAccess(ctx, actor, projectID, s.canReadMembers)
	if err != nil {
		return nil, err
	}
	return s.DB.ListMembers(ctx, projectID)
}

func (s Service) UpsertMember(ctx context.Context, actor permission.Actor, projectID string, input MemberInput) error {
	_, err := s.projectWithAccess(ctx, actor, projectID, s.canManageMembers)
	if err != nil {
		return err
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
	_, err := s.projectWithAccess(ctx, actor, projectID, s.canManageMembers)
	if err != nil {
		return err
	}
	if err := s.DB.RevokeMember(ctx, projectID, subjectID); err != nil {
		return err
	}
	_ = s.DB.AddAudit(ctx, projectID, actor.SubjectID, actor.UserID, "project.share.revoke", subjectID, "")
	return nil
}
