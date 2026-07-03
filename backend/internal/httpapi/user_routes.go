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
	if err := r.startSession(w, req, user); err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusCreated, map[string]any{"user": user})
}

func (r *Router) listAdminUsers(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	if err := actor.Require("user.read.any"); err != nil {
		util.Error(w, err)
		return
	}
	users, err := r.db.ListUsers(req.Context())
	if err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, map[string]any{"items": users})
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
	user, err := r.db.UpdateOwnAccount(req.Context(), actor.UserID, input.Email, input.DisplayName)
	if err != nil {
		util.Error(w, userHTTPError(err))
		return
	}
	if err := r.redis.InvalidateAuthUser(req.Context(), actor.UserID); err != nil {
		util.Error(w, err)
		return
	}
	_ = r.db.AddAudit(req.Context(), "", actor.SubjectID, actor.UserID, "user.update_self", actor.UserID, "")
	util.JSON(w, http.StatusOK, user)
}

func (r *Router) changeMyPassword(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	if err := actor.Require("account_password.update.self"); err != nil {
		util.Error(w, err)
		return
	}
	accessCookie, err := req.Cookie("access_token")
	if err != nil {
		util.Error(w, util.HTTPError{Status: http.StatusUnauthorized, Detail: "authentication required"})
		return
	}
	refreshCookie, err := req.Cookie("refresh_token")
	if err != nil {
		util.Error(w, util.HTTPError{Status: http.StatusUnauthorized, Detail: "authentication required"})
		return
	}
	var input struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	if err := r.db.ChangeOwnPassword(req.Context(), actor.UserID, input.CurrentPassword, input.NewPassword, hashToken(refreshCookie.Value)); err != nil {
		util.Error(w, userHTTPError(err))
		return
	}
	if err := r.redis.DeleteAccessTokensByUserExcept(req.Context(), actor.UserID, hashToken(accessCookie.Value)); err != nil {
		util.Error(w, err)
		return
	}
	if err := r.redis.InvalidateAuthUser(req.Context(), actor.UserID); err != nil {
		util.Error(w, err)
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
	if err := r.db.UpdateUserStatus(req.Context(), userID, input.Status); err != nil {
		util.Error(w, userHTTPError(err))
		return
	}
	if err := r.redis.InvalidateAuthUser(req.Context(), userID); err != nil {
		util.Error(w, err)
		return
	}
	if input.Status != "active" {
		if err := r.redis.DeleteAccessTokensByUser(req.Context(), userID); err != nil {
			util.Error(w, err)
			return
		}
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
	if err := r.db.ResetUserPassword(req.Context(), userID, input.Password); err != nil {
		util.Error(w, userHTTPError(err))
		return
	}
	if err := r.redis.InvalidateAuthUser(req.Context(), userID); err != nil {
		util.Error(w, err)
		return
	}
	if err := r.redis.DeleteAccessTokensByUser(req.Context(), userID); err != nil {
		util.Error(w, err)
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
