package httpapi

import (
	"log"
	"net/http"
	"net/url"
	"path"

	"labproject/backend/internal/config"
	"labproject/backend/internal/database"
	"labproject/backend/internal/redisstore"
	"labproject/backend/internal/search"
	authsvc "labproject/backend/internal/service/auth"
	backupsvc "labproject/backend/internal/service/backup"
	projectsvc "labproject/backend/internal/service/project"
	usersvc "labproject/backend/internal/service/user"
	"labproject/backend/internal/util"
)

type Router struct {
	cfg         config.Config
	db          *database.DB
	redis       redisstore.Store
	authService authsvc.Service
	users       usersvc.Service
	projects    projectsvc.Service
	backups     backupsvc.Service
	mux         *http.ServeMux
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
	authService := authsvc.Service{
		Cfg:   cfg,
		DB:    db,
		Redis: redis,
	}
	r := &Router{
		cfg:         cfg,
		db:          db,
		redis:       redis,
		authService: authService,
		users: usersvc.Service{
			DB:         db,
			Auth:       authService,
			StorageDir: cfg.StorageDir,
		},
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

func (r *Router) health(w http.ResponseWriter, req *http.Request) {
	util.JSON(w, http.StatusOK, map[string]any{"ok": true})
}

// baseURL returns the origin (scheme + host) callers should use for shareable
// absolute URLs. Configured PublicURL wins; otherwise fall back to reconstructing
// from the request headers so links still work in dev without config.
func (r *Router) baseURL(req *http.Request) string {
	if r.cfg.PublicURL != "" {
		return r.cfg.PublicURL
	}
	scheme := "http"
	if req.TLS != nil {
		scheme = "https"
	}
	if forwarded := req.Header.Get("X-Forwarded-Proto"); forwarded != "" {
		scheme = forwarded
	}
	host := req.Host
	if forwarded := req.Header.Get("X-Forwarded-Host"); forwarded != "" {
		host = forwarded
	}
	if host == "" {
		return ""
	}
	return scheme + "://" + host
}

// fileDownloadURL builds a full URL to a project file for embedding in Markdown.
func (r *Router) fileDownloadURL(req *http.Request, projectID, fileID string) string {
	return r.baseURL(req) + "/v1/projects/" + projectID + "/files/" + fileID + "/download"
}

// avatarURL builds a cache-busting URL to a user's avatar, or "" when the user
// has no custom avatar. The version query is derived from the stored path's
// final segment (which contains a fresh ID per upload), so the URL changes on
// every change and browsers/CDNs refetch instead of serving a stale image.
func (r *Router) avatarURL(req *http.Request, userID, avatarPath string) string {
	if avatarPath == "" {
		return ""
	}
	version := path.Base(avatarPath)
	return r.baseURL(req) + "/v1/users/" + userID + "/avatar?v=" + url.QueryEscape(version)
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
