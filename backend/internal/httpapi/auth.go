package httpapi

import (
	"net/http"

	"labproject/backend/internal/permission"
	"labproject/backend/internal/util"
)

type authedHandler func(http.ResponseWriter, *http.Request, permission.Actor)

func (r *Router) auth(next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		cookie, err := req.Cookie("access_token")
		if err != nil || cookie.Value == "" {
			util.Error(w, util.HTTPError{Status: http.StatusUnauthorized, Detail: "authentication required"})
			return
		}
		actor, ok, err := r.authService.ActorForAccess(req.Context(), cookie.Value)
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
