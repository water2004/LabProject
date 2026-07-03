package httpapi

import (
	"net/http"

	"labproject/backend/internal/permission"
	projectsvc "labproject/backend/internal/service/project"
	"labproject/backend/internal/util"
)

func (r *Router) listProjects(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	projects, err := r.projects.ListProjects(req.Context(), actor)
	if err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, map[string]any{"items": projects})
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
	util.JSON(w, http.StatusCreated, project)
}

func (r *Router) projectDetail(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	project, err := r.projects.Project(req.Context(), actor, req.PathValue("project_id"))
	if err != nil {
		util.Error(w, err)
		return
	}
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
	commits, err := r.projects.ListCommits(req.Context(), actor, req.PathValue("project_id"))
	if err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, map[string]any{"items": commits})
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
	diff, err := r.projects.Diff(req.Context(), actor, req.PathValue("project_id"), req.PathValue("commit_id"), req.URL.Query().Get("against"))
	if err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, map[string]string{
		"target_commit_id": req.PathValue("commit_id"),
		"base_commit_id":   req.URL.Query().Get("against"),
		"diff_unified":     diff,
	})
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
