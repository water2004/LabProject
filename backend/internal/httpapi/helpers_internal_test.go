package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"labproject/backend/internal/config"
	"labproject/backend/internal/database"
	authsvc "labproject/backend/internal/service/auth"
	"labproject/backend/internal/util"
)

func TestAuthTokenExtractionAndErrorMappingHelpers(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/v1/users/me", nil)
	if token := bearerToken(req); token != "" {
		t.Fatalf("empty bearer token=%q", token)
	}
	req.Header.Set("Authorization", "Basic abc")
	if token := bearerToken(req); token != "" {
		t.Fatalf("basic auth bearer token=%q", token)
	}
	req.Header.Set("Authorization", "Bearer access-header")
	req.AddCookie(&http.Cookie{Name: "access_token", Value: "access-cookie"})
	if token := bearerToken(req); token != "access-header" {
		t.Fatalf("bearer token=%q", token)
	}
	if token := accessToken(req); token != "access-header" {
		t.Fatalf("access token should prefer header, got %q", token)
	}
	cookieOnly := httptest.NewRequest(http.MethodGet, "/v1/users/me", nil)
	cookieOnly.AddCookie(&http.Cookie{Name: "access_token", Value: "access-cookie"})
	if token := accessToken(cookieOnly); token != "access-cookie" {
		t.Fatalf("cookie access token=%q", token)
	}

	assertHTTPMapping(t, authHTTPError(authsvc.ErrInvalidCredentials), http.StatusUnauthorized, "invalid email or password")
	assertHTTPMapping(t, authHTTPError(authsvc.ErrInvalidRefresh), http.StatusUnauthorized, "invalid refresh token")
	passthrough := errors.New("passthrough")
	if got := authHTTPError(passthrough); !errors.Is(got, passthrough) {
		t.Fatalf("auth passthrough=%v, want original", got)
	}

	cases := []struct {
		err    error
		status int
		detail string
	}{
		{database.ErrAlreadyInitialized, http.StatusConflict, "system already initialized"},
		{database.ErrDuplicateEmail, http.StatusConflict, "email already exists"},
		{database.ErrUserNotFound, http.StatusNotFound, "user not found"},
		{database.ErrInvalidEmail, http.StatusBadRequest, "invalid email"},
		{database.ErrInvalidPassword, http.StatusBadRequest, "password must be at least 8 characters"},
		{database.ErrInvalidDisplayName, http.StatusBadRequest, "display name is required"},
		{database.ErrInvalidCurrentPass, http.StatusBadRequest, "current password is incorrect"},
		{database.ErrNoAccountChanges, http.StatusBadRequest, "no account changes provided"},
		{database.ErrInvalidRole, http.StatusBadRequest, "invalid user role"},
		{database.ErrInvalidStatus, http.StatusBadRequest, "invalid user status"},
	}
	for _, tc := range cases {
		assertHTTPMapping(t, userHTTPError(tc.err), tc.status, tc.detail)
	}
	if got := userHTTPError(passthrough); !errors.Is(got, passthrough) {
		t.Fatalf("user passthrough=%v, want original", got)
	}
}

func TestRouterConstructorsAndURLHelpers(t *testing.T) {
	cfg := config.Defaults()
	cfg.StorageDir = t.TempDir()
	cfg.SearchIndexDir = cfg.StorageDir + "/search.bleve"
	cfg.PublicURL = "https://public.example/base"

	handler := NewRouter(cfg, nil)
	router, ok := handler.(*Router)
	if !ok {
		t.Fatalf("NewRouter returned %T, want *Router", handler)
	}
	t.Cleanup(func() {
		if err := router.Close(); err != nil {
			t.Fatalf("close router: %v", err)
		}
	})
	req := httptest.NewRequest(http.MethodGet, "http://internal.local/v1/projects", nil)
	if got := router.baseURL(req); got != cfg.PublicURL {
		t.Fatalf("public baseURL=%q", got)
	}
	if got := router.fileDownloadURL(req, "prj_1", "fil_1"); got != cfg.PublicURL+"/v1/projects/prj_1/files/fil_1/download" {
		t.Fatalf("file download URL=%q", got)
	}
	if got := router.avatarURL(req, "usr_1", "avatars/usr_1/ava 1.png"); got != cfg.PublicURL+"/v1/users/usr_1/avatar?v=ava+1.png" {
		t.Fatalf("avatar URL=%q", got)
	}
	if got := router.avatarURL(req, "usr_1", ""); got != "" {
		t.Fatalf("empty avatar URL=%q", got)
	}

	cfgNoPublic := config.Defaults()
	cfgNoPublic.StorageDir = t.TempDir()
	cfgNoPublic.SearchIndexDir = cfgNoPublic.StorageDir + "/search.bleve"
	routerNoPublic := NewRouterInstance(cfgNoPublic, nil)
	t.Cleanup(func() {
		if err := routerNoPublic.Close(); err != nil {
			t.Fatalf("close router without public URL: %v", err)
		}
	})
	forwarded := httptest.NewRequest(http.MethodGet, "http://internal.local/v1/projects", nil)
	forwarded.Header.Set("X-Forwarded-Proto", "https")
	forwarded.Header.Set("X-Forwarded-Host", "forwarded.example")
	if got := routerNoPublic.baseURL(forwarded); got != "https://forwarded.example" {
		t.Fatalf("forwarded baseURL=%q", got)
	}
	httpsReq := httptest.NewRequest(http.MethodGet, "https://secure.example/v1/projects", nil)
	if got := routerNoPublic.baseURL(httpsReq); got != "https://secure.example" {
		t.Fatalf("https baseURL=%q", got)
	}
}

func assertHTTPMapping(t *testing.T, err error, status int, detail string) {
	t.Helper()
	var httpErr util.HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("error=%v, want util.HTTPError", err)
	}
	if httpErr.Status != status || httpErr.Detail != detail {
		t.Fatalf("http error=%#v, want status=%d detail=%q", httpErr, status, detail)
	}
}
