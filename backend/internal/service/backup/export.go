package backup

import (
	"context"
	"net/http"
	"path/filepath"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/util"
)

func (s Service) ExportProject(ctx context.Context, actor permission.Actor, projectID string) (string, string, error) {
	project, err := s.DB.ProjectByID(ctx, projectID)
	if err != nil {
		return "", "", err
	}
	if project == nil {
		return "", "", util.HTTPError{Status: http.StatusNotFound, Detail: "project not found"}
	}
	if !(actor.Has("project_backup.export.any") || (actor.Has("project_backup.export.owned") && project.OwnerUserID == actor.UserID)) {
		return "", "", permission.ErrForbidden
	}
	path, err := s.createZip("project-"+projectID+"-*.zip", Manifest{
		Format:    "lab-project-backup",
		Version:   1,
		Kind:      "project",
		CreatedAt: database.NowMS(),
		Projects:  []database.Project{*project},
	}, []database.Project{*project})
	if err != nil {
		return "", "", err
	}
	_ = s.DB.AddAudit(ctx, projectID, actor.SubjectID, actor.UserID, "project.backup.export", projectID, "project export")
	return path, filepath.Base(path), nil
}

func (s Service) ExportFull(ctx context.Context, actor permission.Actor) (string, string, error) {
	if err := actor.Require("project_backup.export.any"); err != nil {
		return "", "", err
	}
	projects, err := s.DB.ListAllVisibleProjects(ctx, actor.UserID, actor.SubjectID, true)
	if err != nil {
		return "", "", err
	}
	path, err := s.createZip("full-backup-*.zip", Manifest{
		Format:    "lab-project-backup",
		Version:   1,
		Kind:      "full",
		CreatedAt: database.NowMS(),
		Projects:  projects,
	}, projects)
	if err != nil {
		return "", "", err
	}
	_ = s.DB.AddAudit(ctx, "", actor.SubjectID, actor.UserID, "project.backup.export", "full", "full export")
	return path, filepath.Base(path), nil
}
