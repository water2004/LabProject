package httpapi

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log"
	"net/http"
	"time"

	"labproject/backend/internal/config"
	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/redisstore"
	"labproject/backend/internal/search"
	backupsvc "labproject/backend/internal/service/backup"
	projectsvc "labproject/backend/internal/service/project"
	"labproject/backend/internal/util"
)

type Router struct {
	cfg      config.Config
	db       *database.DB
	redis    redisstore.Store
	projects projectsvc.Service
	backups  backupsvc.Service
	mux      *http.ServeMux
}

func NewRouter(cfg config.Config, db *database.DB) http.Handler {
	return NewRouterInstance(cfg, db)
}

func NewRouterInstance(cfg config.Config, db *database.DB) *Router {
	return NewRouterWithRedis(cfg, db, redisstore.NewMemoryStore())
}

func NewRouterWithRedis(cfg config.Config, db *database.DB, redis redisstore.Store) *Router {
	if redis == nil {
		redis = redisstore.NewMemoryStore()
	}
	searchIndex, err := search.Open(cfg.SearchIndexDir)
	if err != nil {
		log.Printf("open search index: %v", err)
	}
	r := &Router{
		cfg:   cfg,
		db:    db,
		redis: redis,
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
	var out error
	if r.projects.SearchIndex != nil {
		out = r.projects.SearchIndex.Close()
	}
	if r.redis != nil {
		if err := r.redis.Close(); out == nil {
			out = err
		}
	}
	return out
}

func (r *Router) routes() {
	r.mux.HandleFunc("GET /v1/health", r.health)
	r.mux.HandleFunc("GET /v1/setup/status", r.setupStatus)
	r.mux.HandleFunc("POST /v1/setup/admin", r.setupAdmin)
	r.mux.HandleFunc("POST /v1/auth/login", r.login)
	r.mux.HandleFunc("POST /v1/auth/logout", r.auth(r.logout))
	r.mux.HandleFunc("POST /v1/auth/session/refresh", r.refreshSession)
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
	session, err := r.issueSession(req.Context(), user.ID)
	if err != nil {
		return err
	}
	r.setSessionCookies(w, session)
	return nil
}

type issuedSession struct {
	AccessToken      string
	RefreshToken     string
	AccessExpiresAt  time.Time
	RefreshExpiresAt time.Time
}

func (r *Router) issueSession(ctx context.Context, userID string) (issuedSession, error) {
	now := time.Now()
	session := issuedSession{
		AccessToken:      randomToken(),
		RefreshToken:     randomToken(),
		AccessExpiresAt:  now.Add(r.cfg.AccessDuration),
		RefreshExpiresAt: now.Add(r.cfg.SessionDuration),
	}
	accessHash := hashToken(session.AccessToken)
	if err := r.redis.SetAccessToken(ctx, redisstore.AccessToken{
		TokenHash: accessHash,
		UserID:    userID,
		ExpiresAt: session.AccessExpiresAt.UnixMilli(),
		CreatedAt: now.UnixMilli(),
	}, time.Until(session.AccessExpiresAt)); err != nil {
		return issuedSession{}, err
	}
	if err := r.db.CreateRefreshToken(ctx, userID, hashToken(session.RefreshToken), session.RefreshExpiresAt.UnixMilli()); err != nil {
		_ = r.redis.DeleteAccessToken(ctx, accessHash)
		return issuedSession{}, err
	}
	return session, nil
}

func (r *Router) setSessionCookies(w http.ResponseWriter, session issuedSession) {
	accessMaxAge := int(time.Until(session.AccessExpiresAt).Seconds())
	refreshMaxAge := int(time.Until(session.RefreshExpiresAt).Seconds())
	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    session.AccessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   accessMaxAge,
		Expires:  session.AccessExpiresAt,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    session.RefreshToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.cfg.SecureCookies,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   refreshMaxAge,
		Expires:  session.RefreshExpiresAt,
	})
}

func (r *Router) logout(w http.ResponseWriter, req *http.Request, actor permission.Actor) {
	if cookie, err := req.Cookie("access_token"); err == nil {
		_ = r.redis.DeleteAccessToken(req.Context(), hashToken(cookie.Value))
	}
	if cookie, err := req.Cookie("refresh_token"); err == nil {
		_ = r.db.DeleteRefreshToken(req.Context(), hashToken(cookie.Value))
	}
	r.clearSessionCookies(w)
	util.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (r *Router) clearSessionCookies(w http.ResponseWriter) {
	clear := func(name string) {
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
	clear("access_token")
	clear("refresh_token")
}

func (r *Router) refreshSession(w http.ResponseWriter, req *http.Request) {
	cookie, err := req.Cookie("refresh_token")
	if err != nil || cookie.Value == "" {
		util.Error(w, util.HTTPError{Status: http.StatusUnauthorized, Detail: "authentication required"})
		return
	}
	oldHash := hashToken(cookie.Value)
	oldRefresh, err := r.db.GetRefreshToken(req.Context(), oldHash)
	if err != nil {
		util.Error(w, err)
		return
	}
	if oldRefresh == nil || oldRefresh.RevokedAt != nil || oldRefresh.ExpiresAt <= database.NowMS() {
		util.Error(w, util.HTTPError{Status: http.StatusUnauthorized, Detail: "invalid refresh token"})
		return
	}
	user, err := r.db.UserByID(req.Context(), oldRefresh.UserID)
	if err != nil {
		util.Error(w, err)
		return
	}
	if user == nil || user.Status != "active" {
		util.Error(w, util.HTTPError{Status: http.StatusUnauthorized, Detail: "invalid refresh token"})
		return
	}
	session, err := r.prepareRotatedSession(req.Context(), oldHash, user.ID)
	if err != nil {
		util.Error(w, err)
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

func (r *Router) prepareRotatedSession(ctx context.Context, oldRefreshHash, userID string) (issuedSession, error) {
	now := time.Now()
	session := issuedSession{
		AccessToken:      randomToken(),
		RefreshToken:     randomToken(),
		AccessExpiresAt:  now.Add(r.cfg.AccessDuration),
		RefreshExpiresAt: now.Add(r.cfg.SessionDuration),
	}
	accessHash := hashToken(session.AccessToken)
	if err := r.redis.SetAccessToken(ctx, redisstore.AccessToken{
		TokenHash: accessHash,
		UserID:    userID,
		ExpiresAt: session.AccessExpiresAt.UnixMilli(),
		CreatedAt: now.UnixMilli(),
	}, time.Until(session.AccessExpiresAt)); err != nil {
		return issuedSession{}, err
	}
	rotatedUserID, rotated, err := r.db.RotateRefreshToken(ctx, oldRefreshHash, hashToken(session.RefreshToken), session.RefreshExpiresAt.UnixMilli())
	if err != nil {
		_ = r.redis.DeleteAccessToken(ctx, accessHash)
		return issuedSession{}, err
	}
	if !rotated || rotatedUserID != userID {
		_ = r.redis.DeleteAccessToken(ctx, accessHash)
		return issuedSession{}, util.HTTPError{Status: http.StatusUnauthorized, Detail: "invalid refresh token"}
	}
	return session, nil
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
		actor, ok, err := r.actor(req)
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

func (r *Router) actor(req *http.Request) (permission.Actor, bool, error) {
	cookie, err := req.Cookie("access_token")
	if err != nil || cookie.Value == "" {
		return permission.Actor{}, false, nil
	}
	access, err := r.redis.GetAccessToken(req.Context(), hashToken(cookie.Value))
	if errors.Is(err, redisstore.ErrCacheMiss) {
		return permission.Actor{}, false, nil
	}
	if err != nil {
		return permission.Actor{}, false, err
	}
	authUser, err := r.authUser(req.Context(), access.UserID)
	if err != nil || authUser.Status != "active" {
		return permission.Actor{}, false, err
	}
	return permission.NewActor(authUser.ID, authUser.Permissions), true, nil
}

func (r *Router) authUser(ctx context.Context, userID string) (redisstore.AuthUser, error) {
	authUser, err := r.redis.GetAuthUser(ctx, userID)
	if err == nil {
		return authUser, nil
	}
	if err != nil && !errors.Is(err, redisstore.ErrCacheMiss) {
		return redisstore.AuthUser{}, err
	}
	user, err := r.db.UserByID(ctx, userID)
	if err != nil {
		return redisstore.AuthUser{}, err
	}
	if user == nil {
		return redisstore.AuthUser{}, util.HTTPError{Status: http.StatusUnauthorized, Detail: "invalid session"}
	}
	authUser = redisstore.AuthUser{
		ID:          user.ID,
		Status:      user.Status,
		Roles:       user.Roles,
		Permissions: user.Permissions,
	}
	if err := r.redis.SetAuthUser(ctx, authUser, r.cfg.AuthCacheTTL); err != nil {
		return redisstore.AuthUser{}, err
	}
	return authUser, nil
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
