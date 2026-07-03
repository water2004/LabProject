package httpapi

import (
	"net/http"
	"os"

	"labproject/backend/internal/permission"
	"labproject/backend/internal/util"
)

func (r *Router) exportProject(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	path, filename, err := r.backups.ExportProject(req.Context(), actor, req.PathValue("project_id"))
	if err != nil {
		util.Error(w, err)
		return
	}
	defer os.Remove(path)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	http.ServeFile(w, req, path)
}

func (r *Router) exportFullBackup(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	path, filename, err := r.backups.ExportFull(req.Context(), actor)
	if err != nil {
		util.Error(w, err)
		return
	}
	defer os.Remove(path)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	http.ServeFile(w, req, path)
}

func (r *Router) importBackup(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	if err := req.ParseMultipartForm(256 << 20); err != nil {
		util.Error(w, util.HTTPError{Status: http.StatusBadRequest, Detail: "invalid multipart form"})
		return
	}
	file, _, err := req.FormFile("file")
	if err != nil {
		util.Error(w, util.HTTPError{Status: http.StatusBadRequest, Detail: "file required"})
		return
	}
	defer file.Close()
	result, err := r.backups.Import(req.Context(), actor, file)
	if err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, result)
}
