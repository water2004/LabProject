package httpapi

import (
	"net/http"
	"path/filepath"
	"strings"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/projectstore"
	"labproject/backend/internal/search"
	projectsvc "labproject/backend/internal/service/project"
	"labproject/backend/internal/util"
)

func (r *Router) listProjects(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	limit := util.ParsePageSize(req)
	var cursor database.ProjectCursor
	hasCursor, err := util.DecodeCursor(req.URL.Query().Get("cursor"), &cursor)
	if err != nil {
		util.Error(w, err)
		return
	}
	var cursorPtr *database.ProjectCursor
	if hasCursor {
		cursorPtr = &cursor
	}
	// Ask for one extra row so we can tell whether more results follow.
	projects, err := r.projects.ListProjects(req.Context(), actor, limit+1, cursorPtr)
	if err != nil {
		util.Error(w, err)
		return
	}
	if projects == nil {
		projects = []database.Project{}
	}
	nextCursor := ""
	if len(projects) > limit {
		last := projects[limit-1]
		encoded, encErr := util.EncodeCursor(database.ProjectCursor{UpdatedAt: last.UpdatedAt, ID: last.ID})
		if encErr != nil {
			util.Error(w, encErr)
			return
		}
		nextCursor = encoded
		projects = projects[:limit]
	}
	for i := range projects {
		projects[i].OwnerAvatarURL = r.avatarURL(req, projects[i].OwnerUserID, projects[i].OwnerAvatarPath)
	}
	util.JSON(w, http.StatusOK, util.PageJSON(projects, nextCursor, limit))
}

func (r *Router) createProject(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	var input projectsvc.CreateProjectInput
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	project, err := r.projects.CreateProject(req.Context(), actor, input)
	if err != nil {
		util.Error(w, err)
		return
	}
	project.OwnerAvatarURL = r.avatarURL(req, project.OwnerUserID, project.OwnerAvatarPath)
	util.JSON(w, http.StatusCreated, project)
}

func (r *Router) updateProject(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	// Pointer fields so we can tell "absent" from "set to empty" — color=""
	// is a meaningful value (reset to auto).
	var input struct {
		Color *string `json:"color"`
	}
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	projectID := req.PathValue("project_id")
	if input.Color != nil {
		if err := r.projects.SetProjectColor(req.Context(), actor, projectID, *input.Color); err != nil {
			util.Error(w, err)
			return
		}
	}
	// Return the refreshed project so the SPA can update its cached copy.
	project, err := r.projects.Project(req.Context(), actor, projectID)
	if err != nil {
		util.Error(w, err)
		return
	}
	project.OwnerAvatarURL = r.avatarURL(req, project.OwnerUserID, project.OwnerAvatarPath)
	util.JSON(w, http.StatusOK, project)
}

func (r *Router) updateProjectStatus(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	var input struct {
		Status string `json:"status"`
	}
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	if err := r.projects.SetProjectStatus(req.Context(), actor, req.PathValue("project_id"), input.Status); err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (r *Router) transferProjectOwner(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	var input struct {
		NewOwnerUserID       string `json:"new_owner_user_id"`
		KeepOldOwnerAsEditor bool   `json:"keep_old_owner_as_editor"`
	}
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	if err := r.projects.TransferOwner(req.Context(), actor, req.PathValue("project_id"),
		input.NewOwnerUserID, input.KeepOldOwnerAsEditor); err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (r *Router) projectDetail(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	project, err := r.projects.Project(req.Context(), actor, req.PathValue("project_id"))
	if err != nil {
		util.Error(w, err)
		return
	}
	project.OwnerAvatarURL = r.avatarURL(req, project.OwnerUserID, project.OwnerAvatarPath)
	util.JSON(w, http.StatusOK, project)
}

func (r *Router) headDocument(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	commit, err := r.projects.HeadDocument(req.Context(), actor, req.PathValue("project_id"))
	if err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, commit)
}

func (r *Router) draft(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	draft, err := r.projects.Draft(req.Context(), actor, req.PathValue("project_id"))
	if err != nil {
		util.Error(w, err)
		return
	}
	if draft == nil {
		util.JSON(w, http.StatusOK, map[string]any{"draft": nil})
		return
	}
	util.JSON(w, http.StatusOK, draft)
}

func (r *Router) saveDraft(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	var input projectsvc.CommitInput
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	draft, err := r.projects.SaveDraft(req.Context(), actor, req.PathValue("project_id"), input)
	if err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, draft)
}

func (r *Router) discardDraft(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	if err := r.projects.DiscardDraft(req.Context(), actor, req.PathValue("project_id")); err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (r *Router) commitDocument(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	var input projectsvc.CommitInput
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	commit, err := r.projects.Commit(req.Context(), actor, req.PathValue("project_id"), input)
	if err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusCreated, commit)
}

func (r *Router) listCommits(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	limit := util.ParsePageSize(req)
	var cursor projectstore.CommitCursor
	hasCursor, err := util.DecodeCursor(req.URL.Query().Get("cursor"), &cursor)
	if err != nil {
		util.Error(w, err)
		return
	}
	var cursorPtr *projectstore.CommitCursor
	if hasCursor {
		cursorPtr = &cursor
	}
	commits, err := r.projects.ListCommits(req.Context(), actor, req.PathValue("project_id"), limit+1, cursorPtr)
	if err != nil {
		util.Error(w, err)
		return
	}
	if commits == nil {
		commits = []projectstore.Commit{}
	}
	nextCursor := ""
	if len(commits) > limit {
		last := commits[limit-1]
		encoded, encErr := util.EncodeCursor(projectstore.CommitCursor{CommitNo: last.CommitNo})
		if encErr != nil {
			util.Error(w, encErr)
			return
		}
		nextCursor = encoded
		commits = commits[:limit]
	}
	util.JSON(w, http.StatusOK, util.PageJSON(commits, nextCursor, limit))
}

func (r *Router) commitDetail(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	commit, err := r.projects.CommitByID(req.Context(), actor, req.PathValue("project_id"), req.PathValue("commit_id"))
	if err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, commit)
}

func (r *Router) commitDiff(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	result, err := r.projects.Diff(req.Context(), actor, req.PathValue("project_id"), req.PathValue("commit_id"), req.URL.Query().Get("against"))
	if err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, result)
}

func (r *Router) rollbackCommit(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	var input projectsvc.CommitInput
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	commit, err := r.projects.Rollback(req.Context(), actor, req.PathValue("project_id"), req.PathValue("commit_id"), input)
	if err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusCreated, commit)
}

func (r *Router) listFiles(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	projectID := req.PathValue("project_id")
	limit := util.ParsePageSize(req)
	var cursor projectstore.FileCursor
	hasCursor, err := util.DecodeCursor(req.URL.Query().Get("cursor"), &cursor)
	if err != nil {
		util.Error(w, err)
		return
	}
	var cursorPtr *projectstore.FileCursor
	if hasCursor {
		cursorPtr = &cursor
	}
	files, err := r.projects.ListFiles(req.Context(), actor, projectID, limit+1, cursorPtr)
	if err != nil {
		util.Error(w, err)
		return
	}
	if files == nil {
		files = []projectstore.FileRecord{}
	}
	nextCursor := ""
	if len(files) > limit {
		last := files[limit-1]
		encoded, encErr := util.EncodeCursor(projectstore.FileCursor{CreatedAt: last.CreatedAt, ID: last.ID})
		if encErr != nil {
			util.Error(w, encErr)
			return
		}
		nextCursor = encoded
		files = files[:limit]
	}
	for i := range files {
		files[i].DownloadURL = r.fileDownloadURL(req, projectID, files[i].ID)
	}
	util.JSON(w, http.StatusOK, util.PageJSON(files, nextCursor, limit))
}

func (r *Router) uploadFile(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	projectID := req.PathValue("project_id")
	// Reject viewers before we buffer up to 64 MiB of body just to say no.
	if err := r.projects.CheckCanUpload(req.Context(), actor, projectID); err != nil {
		util.Error(w, err)
		return
	}
	if err := req.ParseMultipartForm(64 << 20); err != nil {
		util.Error(w, util.HTTPError{Status: http.StatusBadRequest, Detail: "invalid multipart form"})
		return
	}
	file, header, err := req.FormFile("file")
	if err != nil {
		util.Error(w, util.HTTPError{Status: http.StatusBadRequest, Detail: "file required"})
		return
	}
	defer file.Close()
	record, err := r.projects.UploadFile(req.Context(), actor, projectID, header.Filename, header.Header.Get("Content-Type"), file)
	if err != nil {
		util.Error(w, err)
		return
	}
	record.DownloadURL = r.fileDownloadURL(req, projectID, record.ID)
	util.JSON(w, http.StatusCreated, record)
}

func (r *Router) downloadFile(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	project, file, err := r.projects.File(req.Context(), actor, req.PathValue("project_id"), req.PathValue("file_id"))
	if err != nil {
		util.Error(w, err)
		return
	}
	path := filepath.Join(r.cfg.StorageDir, "projects", project.ID, filepath.FromSlash(file.RelativePath))
	w.Header().Set("Content-Disposition", `attachment; filename="`+file.OriginalName+`"`)
	if file.MimeType != "" {
		w.Header().Set("Content-Type", file.MimeType)
	}
	http.ServeFile(w, req, path)
}

func (r *Router) listMembers(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	members, err := r.projects.ListMembers(req.Context(), actor, req.PathValue("project_id"))
	if err != nil {
		util.Error(w, err)
		return
	}
	if members == nil {
		members = []database.ProjectMember{}
	}
	for i := range members {
		members[i].AvatarURL = r.avatarURL(req, members[i].UserID, members[i].AvatarPath)
	}
	util.JSON(w, http.StatusOK, map[string]any{"items": members})
}

func (r *Router) addMember(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	var input projectsvc.MemberInput
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	if err := r.projects.UpsertMember(req.Context(), actor, req.PathValue("project_id"), input); err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (r *Router) updateMember(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	var input projectsvc.MemberInput
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	if input.UserID == "" {
		input.UserID = strings.TrimPrefix(req.PathValue("subject_id"), "user:")
	}
	if err := r.projects.UpsertMember(req.Context(), actor, req.PathValue("project_id"), input); err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (r *Router) revokeMember(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	if err := r.projects.RevokeMember(req.Context(), actor, req.PathValue("project_id"), req.PathValue("subject_id")); err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (r *Router) searchProjects(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	results, err := r.projects.Search(req.Context(), actor, req.URL.Query().Get("q"))
	if err != nil {
		util.Error(w, err)
		return
	}
	if results == nil {
		results = []search.Result{}
	}
	util.JSON(w, http.StatusOK, map[string]any{"items": results})
}
