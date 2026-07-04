package httpapi

import (
	"errors"
	"net/http"
	"time"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	authsvc "labproject/backend/internal/service/auth"
	"labproject/backend/internal/util"
)

func (r *Router) login(w http.ResponseWriter, req *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	user, session, err := r.authService.Login(req.Context(), input.Email, input.Password)
	if err != nil {
		util.Error(w, authHTTPError(err))
		return
	}
	r.setRefreshCookie(w, session)
	util.JSON(w, http.StatusOK, map[string]any{
		"user_id":      user.ID,
		"permissions":  user.Permissions,
		"access_token": session.AccessToken,
		"expires_at":   session.AccessExpiresAt.UnixMilli(),
	})
}

func (r *Router) startSession(w http.ResponseWriter, req *http.Request, user *database.User) (string, error) {
	session, err := r.authService.IssueSession(req.Context(), user.ID)
	if err != nil {
		return "", err
	}
	r.setRefreshCookie(w, session)
	return session.AccessToken, nil
}

func (r *Router) refreshSession(w http.ResponseWriter, req *http.Request) {
	refresh := cookieValue(req, "refresh_token")
	if refresh == "" {
		util.Error(w, util.HTTPError{Status: http.StatusUnauthorized, Detail: "authentication required"})
		return
	}
	session, user, err := r.authService.RotateRefresh(req.Context(), refresh)
	if err != nil {
		util.Error(w, authHTTPError(err))
		return
	}
	r.setRefreshCookie(w, session)
	util.JSON(w, http.StatusOK, map[string]any{
		"ok":                 true,
		"access_token":       session.AccessToken,
		"expires_at":         session.AccessExpiresAt.UnixMilli(),
		"refresh_expires_at": session.RefreshExpiresAt.UnixMilli(),
		"permissions":        user.Permissions,
	})
}

func (r *Router) logout(w http.ResponseWriter, req *http.Request, _ permission.Actor) {
	access := bearerToken(req)
	refresh := cookieValue(req, "refresh_token")
	if err := r.authService.RevokeSession(req.Context(), access, refresh); err != nil {
		util.Error(w, err)
		return
	}
	r.clearRefreshCookie(w)
	util.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (r *Router) setRefreshCookie(w http.ResponseWriter, session authsvc.Session) {
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    session.RefreshToken,
		Path:     "/v1",
		HttpOnly: true,
		Secure:   r.cfg.SecureCookies,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(time.Until(session.RefreshExpiresAt).Seconds()),
		Expires:  session.RefreshExpiresAt,
	})
}

func (r *Router) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    "",
		Path:     "/v1",
		HttpOnly: true,
		Secure:   r.cfg.SecureCookies,
		MaxAge:   -1,
		SameSite: http.SameSiteStrictMode,
	})
}

func cookieValue(req *http.Request, name string) string {
	cookie, err := req.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func authHTTPError(err error) error {
	switch {
	case errors.Is(err, authsvc.ErrInvalidCredentials):
		return util.HTTPError{Status: http.StatusUnauthorized, Detail: "invalid email or password"}
	case errors.Is(err, authsvc.ErrInvalidRefresh):
		return util.HTTPError{Status: http.StatusUnauthorized, Detail: "invalid refresh token"}
	default:
		return err
	}
}
