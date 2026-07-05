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
	created := false
	defer func() {
		if !created {
			_ = os.RemoveAll(projectDir)
		}
	}()
	if err := os.MkdirAll(filepath.Join(projectDir, "files"), 0o755); err != nil {
		return database.Project{}, err
	}
	store, err := projectstore.Open(sqlitePath)
	if err != nil {
		return database.Project{}, err
	}
	initial := input.InitialMarkdown
	if strings.TrimSpace(initial) == "" {
		initial = "# " + name + "\n"
	}
	commit, err := store.InitProject(ctx, projectID, initial, actor.SubjectID, actor.UserID)
	if err != nil {
		_ = store.Close()
		return database.Project{}, err
	}
	if err := store.Close(); err != nil {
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
	created = true
	s.indexProject(ctx, project, commit.ContentMarkdown)
	_ = s.DB.AddAudit(ctx, project.ID, actor.SubjectID, actor.UserID, "project.create", project.ID, name)
	return project, nil
}

// TransferOwner hands the project to a different user. The outgoing owner
// can optionally be kept on as an editor so they don't lose access. Admins
// pass through .any; owners self-transfer via .owned.
func (s Service) TransferOwner(ctx context.Context, actor permission.Actor, projectID, newOwnerUserID string, keepOldOwnerAsEditor bool) error {
	newOwnerUserID = strings.TrimSpace(newOwnerUserID)
	if newOwnerUserID == "" {
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "new_owner_user_id required"}
	}
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !s.canTransfer(actor, project) {
		return permission.ErrForbidden
	}
	if newOwnerUserID == project.OwnerUserID {
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "new owner is already the current owner"}
	}
	newOwner, err := s.DB.UserByID(ctx, newOwnerUserID)
	if err != nil {
		return err
	}
	if newOwner == nil {
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "new owner not found"}
	}
	if newOwner.Status != "active" {
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "new owner account is not active"}
	}
	// project_leader is the minimum bar to own a project. Admins already
	// have .any elsewhere so they qualify too.
	if !hasRole(newOwner.Roles, database.RoleProjectLeader) && !hasRole(newOwner.Roles, database.RoleAdmin) {
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "new owner must be a project leader"}
	}
	newOwnerSubjectID := "user:" + newOwner.ID
	oldOwnerSubjectID := project.OwnerSubjectID
	if err := s.DB.TransferProjectOwner(ctx, project.ID, newOwner.ID, newOwnerSubjectID,
		project.OwnerUserID, oldOwnerSubjectID, actor.SubjectID, keepOldOwnerAsEditor); err != nil {
		return err
	}
	detail := newOwner.ID
	if keepOldOwnerAsEditor {
		detail += " (kept old owner as editor)"
	}
	_ = s.DB.AddAudit(ctx, project.ID, actor.SubjectID, actor.UserID, "project.transfer", newOwner.ID, detail)
	return nil
}

func (s Service) canTransfer(actor permission.Actor, project database.Project) bool {
	if actor.Has("project.transfer.any") {
		return true
	}
	return project.OwnerUserID == actor.UserID && actor.Has("project.transfer.owned")
}

func hasRole(roles []string, target string) bool {
	for _, r := range roles {
		if r == target {
			return true
		}
	}
	return false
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

// validProjectColors are the palette keys the card accent bar accepts. Empty
// string is also allowed and means "auto" (frontend derives from the id).
// Keep in sync with the frontend palette in util/projectColor.ts.
var validProjectColors = map[string]bool{
	"blue": true, "green": true, "orange": true, "pink": true,
	"violet": true, "teal": true, "amber": true, "indigo": true,
}

// SetProjectColor updates the card accent color. Uses the same edit gate as
// other project metadata (.update.owned for the owner, .update.any for admin).
func (s Service) SetProjectColor(ctx context.Context, actor permission.Actor, projectID, color string) error {
	if color != "" && !validProjectColors[color] {
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "invalid color"}
	}
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return err
	}
	if !s.canUpdateProject(actor, project) {
		return permission.ErrForbidden
	}
	if err := s.DB.UpdateProjectColor(ctx, projectID, color); err != nil {
		return err
	}
	_ = s.DB.AddAudit(ctx, projectID, actor.SubjectID, actor.UserID, "project.color", projectID, color)
	return nil
}

func (s Service) canUpdateProject(actor permission.Actor, project database.Project) bool {
	if actor.Has("project.update.any") {
		return true
	}
	return project.OwnerUserID == actor.UserID && actor.Has("project.update.owned")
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
