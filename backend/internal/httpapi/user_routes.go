package httpapi

import (
	"errors"
	"net/http"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/util"
)

func (r *Router) setupStatus(w http.ResponseWriter, req *http.Request) {
	initialized, err := r.db.SystemInitialized(req.Context())
	if err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, map[string]bool{"initialized": initialized})
}

func (r *Router) setupAdmin(w http.ResponseWriter, req *http.Request) {
	initialized, err := r.db.SystemInitialized(req.Context())
	if err != nil {
		util.Error(w, err)
		return
	}
	if initialized {
		util.Error(w, util.HTTPError{Status: http.StatusConflict, Detail: "system already initialized"})
		return
	}

	var input struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
	}
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	user, err := r.db.CreateInitialAdmin(req.Context(), database.CreateUserInput{
		Email:       input.Email,
		Password:    input.Password,
		DisplayName: input.DisplayName,
	})
	if err != nil {
		util.Error(w, userHTTPError(err))
		return
	}
	accessToken, err := r.startSession(w, req, user)
	if err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusCreated, map[string]any{
		"user":         user,
		"access_token": accessToken,
	})
}

func (r *Router) listAdminUsers(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	if err := actor.Require("user.read.any"); err != nil {
		util.Error(w, err)
		return
	}
	limit := util.ParsePageSize(req)
	var cursor database.UserCursor
	hasCursor, err := util.DecodeCursor(req.URL.Query().Get("cursor"), &cursor)
	if err != nil {
		util.Error(w, err)
		return
	}
	var cursorPtr *database.UserCursor
	if hasCursor {
		cursorPtr = &cursor
	}
	users, err := r.db.ListUsers(req.Context(), limit+1, cursorPtr)
	if err != nil {
		util.Error(w, err)
		return
	}
	if users == nil {
		users = []database.User{}
	}
	for i := range users {
		users[i].AvatarURL = r.avatarURL(req, users[i].ID, users[i].AvatarPath)
	}
	nextCursor := ""
	if len(users) > limit {
		last := users[limit-1]
		encoded, encErr := util.EncodeCursor(database.UserCursor{CreatedAt: last.CreatedAt, ID: last.ID})
		if encErr != nil {
			util.Error(w, encErr)
			return
		}
		nextCursor = encoded
		users = users[:limit]
	}
	util.JSON(w, http.StatusOK, util.PageJSON(users, nextCursor, limit))
}

func (r *Router) uploadMyAvatar(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	if err := actor.Require("account.update.self"); err != nil {
		util.Error(w, err)
		return
	}
	// Cap the request body up front so a hostile client can't stream an
	// enormous payload before the service's own size check runs.
	req.Body = http.MaxBytesReader(w, req.Body, (5<<20)+1024)
	if err := req.ParseMultipartForm(5 << 20); err != nil {
		util.Error(w, util.HTTPError{Status: http.StatusBadRequest, Detail: "invalid multipart form"})
		return
	}
	file, _, err := req.FormFile("file")
	if err != nil {
		util.Error(w, util.HTTPError{Status: http.StatusBadRequest, Detail: "file required"})
		return
	}
	defer file.Close()
	if _, err := r.users.SetAvatar(req.Context(), actor.UserID, file); err != nil {
		util.Error(w, err)
		return
	}
	_ = r.db.AddAudit(req.Context(), "", actor.SubjectID, actor.UserID, "user.avatar.update", actor.UserID, "")
	// Return the refreshed user so the SPA can update its cached copy (and the
	// freshly-versioned avatar_url) without a second round-trip.
	user, err := r.db.UserByID(req.Context(), actor.UserID)
	if err != nil {
		util.Error(w, err)
		return
	}
	if user != nil {
		user.AvatarURL = r.avatarURL(req, user.ID, user.AvatarPath)
	}
	util.JSON(w, http.StatusOK, user)
}

func (r *Router) deleteMyAvatar(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	if err := actor.Require("account.update.self"); err != nil {
		util.Error(w, err)
		return
	}
	if err := r.users.DeleteAvatar(req.Context(), actor.UserID); err != nil {
		util.Error(w, err)
		return
	}
	_ = r.db.AddAudit(req.Context(), "", actor.SubjectID, actor.UserID, "user.avatar.delete", actor.UserID, "")
	util.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (r *Router) serveAvatar(w http.ResponseWriter, req *http.Request, _ permission.Actor) {
	userID := req.PathValue("user_id")
	absPath, err := r.users.AvatarFile(req.Context(), userID)
	if err != nil {
		util.Error(w, err)
		return
	}
	if absPath == "" {
		util.Error(w, util.HTTPError{Status: http.StatusNotFound, Detail: "no avatar"})
		return
	}
	// The URL carries a per-upload version token, so a given URL always maps
	// to immutable bytes — safe to cache aggressively.
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeFile(w, req, absPath)
}

func (r *Router) searchUsers(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	query := req.URL.Query().Get("q")
	results, err := r.users.Search(req.Context(), actor, query)
	if err != nil {
		util.Error(w, err)
		return
	}
	if results == nil {
		results = []database.UserSummary{}
	}
	for i := range results {
		results[i].AvatarURL = r.avatarURL(req, results[i].ID, results[i].AvatarPath)
	}
	util.JSON(w, http.StatusOK, map[string]any{"items": results})
}

func (r *Router) me(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	user, err := r.db.UserByID(req.Context(), actor.UserID)
	if err != nil {
		util.Error(w, err)
		return
	}
	if user == nil {
		util.Error(w, util.HTTPError{Status: http.StatusUnauthorized, Detail: "invalid session"})
		return
	}
	user.AvatarURL = r.avatarURL(req, user.ID, user.AvatarPath)
	util.JSON(w, http.StatusOK, user)
}

func (r *Router) updateMe(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	if err := actor.Require("account.update.self"); err != nil {
		util.Error(w, err)
		return
	}
	var input struct {
		Email       *string `json:"email"`
		DisplayName *string `json:"display_name"`
	}
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	user, err := r.users.UpdateOwnAccount(req.Context(), actor.UserID, input.Email, input.DisplayName)
	if err != nil {
		util.Error(w, userHTTPError(err))
		return
	}
	if user != nil {
		user.AvatarURL = r.avatarURL(req, user.ID, user.AvatarPath)
	}
	_ = r.db.AddAudit(req.Context(), "", actor.SubjectID, actor.UserID, "user.update_self", actor.UserID, "")
	util.JSON(w, http.StatusOK, user)
}

func (r *Router) changeMyPassword(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	if err := actor.Require("account_password.update.self"); err != nil {
		util.Error(w, err)
		return
	}
	access := accessToken(req)
	refreshToken := cookieValue(req, "refresh_token")
	var input struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	if err := r.users.ChangeOwnPassword(req.Context(), actor.UserID, input.CurrentPassword, input.NewPassword, access, refreshToken); err != nil {
		util.Error(w, userHTTPError(err))
		return
	}
	_ = r.db.AddAudit(req.Context(), "", actor.SubjectID, actor.UserID, "user.change_password", actor.UserID, "")
	util.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (r *Router) createProjectLeader(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	if err := actor.Require("user.create.leader"); err != nil {
		util.Error(w, err)
		return
	}
	var input struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
	}
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	user, err := r.db.CreateUser(req.Context(), database.CreateUserInput{
		Email:       input.Email,
		Password:    input.Password,
		DisplayName: input.DisplayName,
		RoleID:      database.RoleProjectLeader,
	})
	if err != nil {
		util.Error(w, userHTTPError(err))
		return
	}
	_ = r.db.AddAudit(req.Context(), "", actor.SubjectID, actor.UserID, "user.create", user.ID, "project_leader")
	util.JSON(w, http.StatusCreated, user)
}

func (r *Router) updateAdminUser(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	if err := actor.Require("user.update.any"); err != nil {
		util.Error(w, err)
		return
	}
	userID := req.PathValue("user_id")
	var input struct {
		Status string `json:"status"`
	}
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	if userID == actor.UserID && input.Status != "active" {
		util.Error(w, util.HTTPError{Status: http.StatusBadRequest, Detail: "cannot disable current user"})
		return
	}
	if err := r.users.UpdateStatus(req.Context(), userID, input.Status); err != nil {
		util.Error(w, userHTTPError(err))
		return
	}
	_ = r.db.AddAudit(req.Context(), "", actor.SubjectID, actor.UserID, "user.update_status", userID, input.Status)
	util.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (r *Router) resetAdminUserPassword(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	if err := actor.Require("user_password.reset.any"); err != nil {
		util.Error(w, err)
		return
	}
	userID := req.PathValue("user_id")
	if userID == actor.UserID {
		util.Error(w, util.HTTPError{Status: http.StatusBadRequest, Detail: "use self password change"})
		return
	}
	var input struct {
		Password string `json:"password"`
	}
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	if err := r.users.ResetPassword(req.Context(), userID, input.Password); err != nil {
		util.Error(w, userHTTPError(err))
		return
	}
	_ = r.db.AddAudit(req.Context(), "", actor.SubjectID, actor.UserID, "user.reset_password", userID, "")
	util.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func userHTTPError(err error) error {
	switch {
	case errors.Is(err, database.ErrAlreadyInitialized):
		return util.HTTPError{Status: http.StatusConflict, Detail: "system already initialized"}
	case errors.Is(err, database.ErrDuplicateEmail):
		return util.HTTPError{Status: http.StatusConflict, Detail: "email already exists"}
	case errors.Is(err, database.ErrUserNotFound):
		return util.HTTPError{Status: http.StatusNotFound, Detail: "user not found"}
	case errors.Is(err, database.ErrInvalidEmail):
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "invalid email"}
	case errors.Is(err, database.ErrInvalidPassword):
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "password must be at least 8 characters"}
	case errors.Is(err, database.ErrInvalidDisplayName):
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "display name is required"}
	case errors.Is(err, database.ErrInvalidCurrentPass):
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "current password is incorrect"}
	case errors.Is(err, database.ErrNoAccountChanges):
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "no account changes provided"}
	case errors.Is(err, database.ErrInvalidRole):
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "invalid user role"}
	case errors.Is(err, database.ErrInvalidStatus):
		return util.HTTPError{Status: http.StatusBadRequest, Detail: "invalid user status"}
	default:
		return err
	}
}
