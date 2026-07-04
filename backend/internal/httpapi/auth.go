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

func (r *Router) auth(next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		token := bearerToken(req)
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
