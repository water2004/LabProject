package project

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/projectstore"
	"labproject/backend/internal/search"
	"labproject/backend/internal/util"
)

type Service struct {
	DB          *database.DB
	StorageDir  string
	SearchIndex *search.Index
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

type MemberInput struct {
	UserID      string `json:"user_id"`
	AccessLevel string `json:"access_level"`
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
	s.indexProject(ctx, project, commit.ContentMarkdown)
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
	project.HeadCommitID = commit.ID
	project.HeadCommitNo = commit.CommitNo
	project.UpdatedAt = database.NowMS()
	s.indexProject(ctx, project, commit.ContentMarkdown)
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
	project.HeadCommitID = commit.ID
	project.HeadCommitNo = commit.CommitNo
	project.UpdatedAt = database.NowMS()
	s.indexProject(ctx, project, commit.ContentMarkdown)
	_ = s.DB.AddAudit(ctx, project.ID, actor.SubjectID, actor.UserID, "project.commit.rollback", commit.ID, commit.Message)
	return commit, nil
}

func (s Service) Search(ctx context.Context, actor permission.Actor, q string) ([]search.Result, error) {
	if !actor.HasAny("project_search.read.owned", "project_search.read.assigned", "project_search.read.any") {
		return nil, permission.ErrForbidden
	}
	if strings.TrimSpace(q) == "" {
		return []search.Result{}, nil
	}
	if s.SearchIndex == nil {
		return []search.Result{}, nil
	}
	visible, err := s.DB.ListVisibleProjects(ctx, actor.UserID, actor.SubjectID, actor.Has("project_search.read.any"))
	if err != nil {
		return nil, err
	}
	if err := s.ensureVisibleProjectsIndexed(ctx, visible); err != nil {
		return nil, err
	}
	allowed := make(map[string]bool, len(visible))
	for _, project := range visible {
		allowed[project.ID] = true
	}
	out, err := s.filteredSearch(q, allowed)
	if err != nil {
		return nil, err
	}
	if len(out) > 0 {
		return out, nil
	}
	s.reindexProjects(ctx, visible)
	return s.filteredSearch(q, allowed)
}

func (s Service) ListFiles(ctx context.Context, actor permission.Actor, projectID string) ([]projectstore.FileRecord, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return nil, err
	}
	if !s.canReadFile(actor, project.MyAccessLevel) {
		return nil, permission.ErrForbidden
	}
	store, err := projectstore.Open(project.SQLitePath)
	if err != nil {
		return nil, err
	}
	defer store.Close()
	return store.ListFiles(ctx, 100)
}

func (s Service) UploadFile(ctx context.Context, actor permission.Actor, projectID, originalName, mimeType string, reader io.Reader) (projectstore.FileRecord, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return projectstore.FileRecord{}, err
	}
	if !s.canUploadFile(actor, project.MyAccessLevel) {
		return projectstore.FileRecord{}, permission.ErrForbidden
	}
	fileID := util.NewID("fil")
	safeName := safeFileName(originalName)
	if safeName == "" {
		safeName = "upload.bin"
	}
	storedName := fileID + "-" + safeName
	relativePath := filepath.ToSlash(filepath.Join("files", storedName))
	finalPath := filepath.Join(s.StorageDir, "projects", project.ID, "files", storedName)
	if err := os.MkdirAll(filepath.Dir(finalPath), 0o755); err != nil {
		return projectstore.FileRecord{}, err
	}
	tmpPath := finalPath + ".tmp"
	out, err := os.Create(tmpPath)
	if err != nil {
		return projectstore.FileRecord{}, err
	}
	hash := sha256.New()
	size, copyErr := io.Copy(out, io.TeeReader(reader, hash))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(tmpPath)
		return projectstore.FileRecord{}, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmpPath)
		return projectstore.FileRecord{}, closeErr
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return projectstore.FileRecord{}, err
	}
	file := projectstore.FileRecord{
		ID:                fileID,
		OriginalName:      originalName,
		StoredName:        storedName,
		RelativePath:      relativePath,
		SizeBytes:         size,
		SHA256:            hex.EncodeToString(hash.Sum(nil)),
		MimeType:          mimeType,
		UploaderSubjectID: actor.SubjectID,
		UploaderUserID:    actor.UserID,
		CreatedAt:         database.NowMS(),
	}
	store, err := projectstore.Open(project.SQLitePath)
	if err != nil {
		return projectstore.FileRecord{}, err
	}
	defer store.Close()
	if err := store.AddFile(ctx, file); err != nil {
		return projectstore.FileRecord{}, err
	}
	_ = s.DB.IncrementFileCount(ctx, project.ID)
	_ = s.DB.AddAudit(ctx, project.ID, actor.SubjectID, actor.UserID, "project.file.upload", file.ID, originalName)
	return file, nil
}

func (s Service) File(ctx context.Context, actor permission.Actor, projectID, fileID string) (database.Project, projectstore.FileRecord, error) {
	project, err := s.Project(ctx, actor, projectID)
	if err != nil {
		return database.Project{}, projectstore.FileRecord{}, err
	}
	if !s.canReadFile(actor, project.MyAccessLevel) {
		return database.Project{}, projectstore.FileRecord{}, permission.ErrForbidden
	}
	store, err := projectstore.Open(project.SQLitePath)
	if err != nil {
		return database.Project{}, projectstore.FileRecord{}, err
	}
	defer store.Close()
	file, err := store.FileByID(ctx, fileID)
	if errors.Is(err, sql.ErrNoRows) {
		return database.Project{}, projectstore.FileRecord{}, util.HTTPError{Status: http.StatusNotFound, Detail: "file not found"}
	}
	return project, file, err
}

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

func (s Service) indexProject(ctx context.Context, project database.Project, markdown string) {
	if s.SearchIndex == nil {
		return
	}
	err := s.SearchIndex.Index(search.Document{
		ProjectID:        project.ID,
		ProjectName:      project.Name,
		OwnerUserID:      project.OwnerUserID,
		OwnerDisplayName: project.OwnerDisplayName,
		HeadCommitID:     project.HeadCommitID,
		HeadCommitNo:     project.HeadCommitNo,
		Title:            project.Name,
		Content:          search.PlainMarkdown(markdown),
		UpdatedAt:        project.UpdatedAt,
	})
	if err != nil {
		_ = s.DB.AddSearchReindexJob(ctx, project.ID, "index_project", err.Error())
	}
}

func (s Service) ensureVisibleProjectsIndexed(ctx context.Context, projects []database.Project) error {
	for _, project := range projects {
		ok, err := s.SearchIndex.Has(project.ID)
		if err != nil {
			return err
		}
		if !ok {
			s.reindexProjects(ctx, projects)
			return nil
		}
	}
	return nil
}

func (s Service) reindexProjects(ctx context.Context, projects []database.Project) {
	for _, project := range projects {
		store, err := projectstore.Open(project.SQLitePath)
		if err != nil {
			_ = s.DB.AddSearchReindexJob(ctx, project.ID, "search_reindex", err.Error())
			continue
		}
		head, err := store.Head(ctx)
		_ = store.Close()
		if err != nil {
			_ = s.DB.AddSearchReindexJob(ctx, project.ID, "search_reindex", err.Error())
			continue
		}
		project.HeadCommitID = head.ID
		project.HeadCommitNo = head.CommitNo
		s.indexProject(ctx, project, head.ContentMarkdown)
	}
}

func (s Service) filteredSearch(q string, allowed map[string]bool) ([]search.Result, error) {
	results, err := s.SearchIndex.Search(q, 50)
	if err != nil {
		return nil, err
	}
	out := make([]search.Result, 0, len(results))
	for _, result := range results {
		if allowed[result.ProjectID] {
			out = append(out, result)
		}
	}
	return out, nil
}

var unsafeFileNameChars = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

func safeFileName(name string) string {
	base := filepath.Base(strings.TrimSpace(name))
	base = unsafeFileNameChars.ReplaceAllString(base, "_")
	return strings.Trim(base, "._")
}
