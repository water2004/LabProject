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
	r.setSessionCookies(w, session)
	util.JSON(w, http.StatusOK, map[string]any{
		"user_id":     user.ID,
		"permissions": user.Permissions,
	})
}

func (r *Router) startSession(w http.ResponseWriter, req *http.Request, user *database.User) error {
	session, err := r.authService.IssueSession(req.Context(), user.ID)
	if err != nil {
		return err
	}
	r.setSessionCookies(w, session)
	return nil
}

func (r *Router) logout(w http.ResponseWriter, req *http.Request, _ permission.Actor) {
	access := cookieValue(req, "access_token")
	refresh := cookieValue(req, "refresh_token")
	if err := r.authService.RevokeSession(req.Context(), access, refresh); err != nil {
		util.Error(w, err)
		return
	}
	r.clearSessionCookies(w)
	util.JSON(w, http.StatusOK, map[string]bool{"ok": true})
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
	r.setSessionCookies(w, session)
	util.JSON(w, http.StatusOK, map[string]any{
		"ok":                 true,
		"expires_at":         session.AccessExpiresAt.UnixMilli(),
		"refresh_expires_at": session.RefreshExpiresAt.UnixMilli(),
		"permissions":        user.Permissions,
	})
}

func (r *Router) setSessionCookies(w http.ResponseWriter, session authsvc.Session) {
	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    session.AccessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(time.Until(session.AccessExpiresAt).Seconds()),
		Expires:  session.AccessExpiresAt,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    session.RefreshToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(time.Until(session.RefreshExpiresAt).Seconds()),
		Expires:  session.RefreshExpiresAt,
	})
}

func (r *Router) clearSessionCookies(w http.ResponseWriter) {
	for _, name := range []string{"access_token", "refresh_token"} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			HttpOnly: true,
			Secure:   r.cfg.SecureCookies,
			MaxAge:   -1,
			SameSite: http.SameSiteLaxMode,
		})
	}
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
