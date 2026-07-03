package httpapi

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"log"
	"net/http"
	"strings"
	"time"

	"labproject/backend/internal/config"
	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/search"
	backupsvc "labproject/backend/internal/service/backup"
	projectsvc "labproject/backend/internal/service/project"
	"labproject/backend/internal/util"
)

type Router struct {
	cfg      config.Config
	db       *database.DB
	projects projectsvc.Service
	backups  backupsvc.Service
	mux      *http.ServeMux
}

func NewRouter(cfg config.Config, db *database.DB) http.Handler {
	return NewRouterInstance(cfg, db)
}

func NewRouterInstance(cfg config.Config, db *database.DB) *Router {
	searchIndex, err := search.Open(cfg.SearchIndexDir)
	if err != nil {
		log.Printf("open search index: %v", err)
	}
	r := &Router{
		cfg: cfg,
		db:  db,
		projects: projectsvc.Service{
			DB:          db,
			StorageDir:  cfg.StorageDir,
			SearchIndex: searchIndex,
		},
		backups: backupsvc.Service{
			DB:         db,
			StorageDir: cfg.StorageDir,
		},
		mux: http.NewServeMux(),
	}
	r.routes()
	return r
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.withCORS(r.mux).ServeHTTP(w, req)
}

func (r *Router) Close() error {
	return r.projects.SearchIndex.Close()
}

func (r *Router) routes() {
	r.mux.HandleFunc("GET /v1/health", r.health)
	r.mux.HandleFunc("GET /v1/setup/status", r.setupStatus)
	r.mux.HandleFunc("POST /v1/setup/admin", r.setupAdmin)
	r.mux.HandleFunc("POST /v1/auth/login", r.login)
	r.mux.HandleFunc("POST /v1/auth/logout", r.auth(r.logout))
	r.mux.HandleFunc("POST /v1/auth/session/refresh", r.auth(r.refreshSession))
	r.mux.HandleFunc("GET /v1/users/me", r.auth(r.me))
	r.mux.HandleFunc("PATCH /v1/users/me", r.auth(r.updateMe))
	r.mux.HandleFunc("POST /v1/users/me/password", r.auth(r.changeMyPassword))
	r.mux.HandleFunc("GET /v1/admin/users", r.auth(r.listAdminUsers))
	r.mux.HandleFunc("POST /v1/admin/users", r.auth(r.createProjectLeader))
	r.mux.HandleFunc("PATCH /v1/admin/users/{user_id}", r.auth(r.updateAdminUser))
	r.mux.HandleFunc("POST /v1/admin/users/{user_id}/password", r.auth(r.resetAdminUserPassword))
	r.mux.HandleFunc("GET /v1/projects", r.auth(r.listProjects))
	r.mux.HandleFunc("POST /v1/projects", r.auth(r.createProject))
	r.mux.HandleFunc("GET /v1/projects/{project_id}", r.auth(r.projectDetail))
	r.mux.HandleFunc("GET /v1/projects/{project_id}/document", r.auth(r.headDocument))
	r.mux.HandleFunc("GET /v1/projects/{project_id}/draft", r.auth(r.draft))
	r.mux.HandleFunc("PUT /v1/projects/{project_id}/draft", r.auth(r.saveDraft))
	r.mux.HandleFunc("POST /v1/projects/{project_id}/commits", r.auth(r.commitDocument))
	r.mux.HandleFunc("GET /v1/projects/{project_id}/commits", r.auth(r.listCommits))
	r.mux.HandleFunc("GET /v1/projects/{project_id}/commits/{commit_id}", r.auth(r.commitDetail))
	r.mux.HandleFunc("GET /v1/projects/{project_id}/commits/{commit_id}/diff", r.auth(r.commitDiff))
	r.mux.HandleFunc("POST /v1/projects/{project_id}/commits/{commit_id}/rollback", r.auth(r.rollbackCommit))
	r.mux.HandleFunc("GET /v1/projects/{project_id}/files", r.auth(r.listFiles))
	r.mux.HandleFunc("POST /v1/projects/{project_id}/files", r.auth(r.uploadFile))
	r.mux.HandleFunc("GET /v1/projects/{project_id}/files/{file_id}/download", r.auth(r.downloadFile))
	r.mux.HandleFunc("GET /v1/projects/{project_id}/members", r.auth(r.listMembers))
	r.mux.HandleFunc("POST /v1/projects/{project_id}/members", r.auth(r.addMember))
	r.mux.HandleFunc("PATCH /v1/projects/{project_id}/members/{subject_id}", r.auth(r.updateMember))
	r.mux.HandleFunc("DELETE /v1/projects/{project_id}/members/{subject_id}", r.auth(r.revokeMember))
	r.mux.HandleFunc("GET /v1/search", r.auth(r.searchProjects))
	r.mux.HandleFunc("GET /v1/projects/{project_id}/export", r.auth(r.exportProject))
	r.mux.HandleFunc("POST /v1/admin/backups/export", r.auth(r.exportFullBackup))
	r.mux.HandleFunc("POST /v1/admin/backups/import", r.auth(r.importBackup))
}

func (r *Router) health(w http.ResponseWriter, req *http.Request) {
	util.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (r *Router) login(w http.ResponseWriter, req *http.Request) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := util.DecodeJSON(req, &input); err != nil {
		util.Error(w, err)
		return
	}
	user, err := r.db.AuthenticateUser(req.Context(), input.Email, input.Password)
	if err != nil {
		util.Error(w, err)
		return
	}
	if user == nil {
		util.Error(w, util.HTTPError{Status: http.StatusUnauthorized, Detail: "invalid email or password"})
		return
	}
	if err := r.startSession(w, req, user); err != nil {
		util.Error(w, err)
		return
	}
	util.JSON(w, http.StatusOK, map[string]any{
		"user_id":     user.ID,
		"permissions": user.Permissions,
	})
}

func (r *Router) startSession(w http.ResponseWriter, req *http.Request, user *database.User) error {
	token := randomToken()
	expiresAt := time.Now().Add(r.cfg.SessionDuration)
	if err := r.db.CreateSession(req.Context(), user.ID, hashToken(token), expiresAt.UnixMilli()); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
		Expires:  expiresAt,
	})
	return nil
}

func (r *Router) logout(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	cookie, err := req.Cookie("access_token")
	if err == nil {
		_ = r.db.DeleteSession(req.Context(), hashToken(cookie.Value))
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   r.cfg.SecureCookies,
		MaxAge:   -1,
		SameSite: http.SameSiteLaxMode,
	})
	util.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (r *Router) refreshSession(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	cookie, err := req.Cookie("access_token")
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		util.Error(w, util.HTTPError{Status: http.StatusUnauthorized, Detail: "authentication required"})
		return
	}
	expiresAt := time.Now().Add(r.cfg.SessionDuration)
	ok, err := r.db.RefreshSession(req.Context(), actor.UserID, hashToken(cookie.Value), expiresAt.UnixMilli())
	if err != nil {
		util.Error(w, err)
		return
	}
	if !ok {
		util.Error(w, util.HTTPError{Status: http.StatusUnauthorized, Detail: "invalid session"})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    cookie.Value,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
		Expires:  expiresAt,
	})
	util.JSON(w, http.StatusOK, map[string]any{"ok": true, "expires_at": expiresAt.UnixMilli()})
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
	util.JSON(w, http.StatusOK, user)
}

type authedHandler func(http.ResponseWriter, *http.Request, permission.Actor)

func (r *Router) auth(next authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		actor, ok := r.actor(req)
		if !ok {
			util.Error(w, util.HTTPError{Status: http.StatusUnauthorized, Detail: "authentication required"})
			return
		}
		next(w, req, actor)
	}
}

func (r *Router) actor(req *http.Request) (permission.Actor, bool) {
	cookie, err := req.Cookie("access_token")
	if err != nil || strings.TrimSpace(cookie.Value) == "" {
		return permission.Actor{}, false
	}
	userID, err := r.db.UserIDForSession(req.Context(), hashToken(cookie.Value))
	if err != nil || userID == "" {
		return permission.Actor{}, false
	}
	user, err := r.db.UserByID(req.Context(), userID)
	if err != nil || user == nil {
		return permission.Actor{}, false
	}
	return permission.NewActor(user.ID, user.Permissions), true
}

func (r *Router) withCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		origin := req.Header.Get("Origin")
		if origin != "" {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
		}
		if req.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, req)
	})
}

func randomToken() string {
	var buf [32]byte
	if _, err := rand.Read(buf[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf[:])
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
