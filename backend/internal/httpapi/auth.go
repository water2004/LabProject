package httpapi

import (
	"net/http"
	"strings"

	"labproject/backend/internal/permission"
	"labproject/backend/internal/util"
)

type authedHandler func(http.ResponseWriter, *http.Request, permission.Actor)

// bearerToken extracts the token from an Authorization: Bearer <token> header.
func bearerToken(req *http.Request) string {
	header := req.Header.Get("Authorization")
	if header == "" || !strings.HasPrefix(header, "Bearer ") {
		return ""
	}
	return strings.TrimPrefix(header, "Bearer ")
}

// accessToken pulls the access token out of the request, preferring the
// Authorization: Bearer header (used by the SPA's Axios calls) but falling
// back to an HttpOnly access_token cookie so browser-initiated requests
// like <img> or direct navigation work too.
func accessToken(req *http.Request) string {
	if token := bearerToken(req); token != "" {
		return token
	}
	if cookie, err := req.Cookie("access_token"); err == nil {
		return cookie.Value
	}
	return ""
}

func (r *Router) auth(next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		token := accessToken(req)
		if token == "" {
			util.Error(w, util.HTTPError{Status: http.StatusUnauthorized, Detail: "authentication required"})
			return
		}
		actor, ok, err := r.authService.ActorForAccess(req.Context(), token)
		if err != nil {
			util.Error(w, err)
			return
		}
		if !ok {
			util.Error(w, util.HTTPError{Status: http.StatusUnauthorized, Detail: "authentication required"})
			return
		}
		next(w, req, actor)
	}
}
