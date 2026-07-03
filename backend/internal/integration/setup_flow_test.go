package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"testing"

	"labproject/backend/internal/database"
	"labproject/backend/internal/httpapi"
	"labproject/backend/internal/testutil"
)

func TestAdminSetupAndLeaderManagement(t *testing.T) {
	db, handler, _ := testutil.NewTestHandler(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	transport := server.Client().Transport

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: transport, Jar: jar}

	var setupStatus struct {
		Initialized bool `json:"initialized"`
	}
	getJSON(t, client, server.URL+"/v1/setup/status", http.StatusOK, &setupStatus)
	if setupStatus.Initialized {
		t.Fatal("new test database should not be initialized")
	}

	var setupResponse struct {
		User apiUser `json:"user"`
	}
	postJSON(t, client, server.URL+"/v1/setup/admin", map[string]string{
		"display_name": "Test Admin",
		"email":        "test.admin@example.com",
		"password":     "TestAdmin123!",
	}, http.StatusCreated, &setupResponse)
	if !hasRole(setupResponse.User.Roles, "admin") {
		t.Fatalf("initial user should be admin, got %#v", setupResponse.User.Roles)
	}

	var me apiUser
	getJSON(t, client, server.URL+"/v1/users/me", http.StatusOK, &me)
	if !hasRole(me.Roles, "admin") {
		t.Fatalf("session user should be admin, got %#v", me.Roles)
	}

	var updatedMe apiUser
	patchJSON(t, client, server.URL+"/v1/users/me", map[string]string{
		"display_name": "Renamed Admin",
		"email":        "renamed.admin@example.com",
	}, http.StatusOK, &updatedMe)
	if updatedMe.DisplayName != "Renamed Admin" || updatedMe.Email != "renamed.admin@example.com" {
		t.Fatalf("account update mismatch: %#v", updatedMe)
	}

	var refresh struct {
		OK        bool  `json:"ok"`
		ExpiresAt int64 `json:"expires_at"`
	}
	oldRefreshCookie := refreshTokenCookie(t, jar, server.URL)
	postJSON(t, client, server.URL+"/v1/auth/session/refresh", map[string]string{}, http.StatusOK, &refresh)
	if !refresh.OK || refresh.ExpiresAt == 0 {
		t.Fatalf("session refresh response mismatch: %#v", refresh)
	}
	if refreshTokenExists(t, db, oldRefreshCookie.Value) {
		t.Fatal("old refresh token should be revoked after rotation")
	}

	secondCookie := loginCookie(t, &http.Client{Transport: transport}, server.URL+"/v1/auth/login", map[string]string{
		"email":    "renamed.admin@example.com",
		"password": "TestAdmin123!",
	})
	currentCookie := accessTokenCookie(t, jar, server.URL)
	if currentCookie.Value == secondCookie.Value {
		t.Fatal("test setup expected distinct session tokens")
	}
	if countRefreshTokens(t, db, me.ID) != 2 {
		t.Fatalf("expected two refresh tokens before password change")
	}

	postJSON(t, client, server.URL+"/v1/users/me/password", map[string]string{
		"current_password": "TestAdmin123!",
		"new_password":     "ChangedAdmin123!",
	}, http.StatusOK, nil)
	if countRefreshTokens(t, db, me.ID) != 1 {
		t.Fatalf("expected only current refresh token after password change")
	}
	getJSON(t, client, server.URL+"/v1/users/me", http.StatusOK, &me)
	getJSONWithCookie(t, &http.Client{Transport: transport}, server.URL+"/v1/users/me", secondCookie, http.StatusUnauthorized, nil)
	postJSON(t, &http.Client{Transport: transport}, server.URL+"/v1/auth/login", map[string]string{
		"email":    "renamed.admin@example.com",
		"password": "TestAdmin123!",
	}, http.StatusUnauthorized, nil)
	postJSON(t, &http.Client{Transport: transport}, server.URL+"/v1/auth/login", map[string]string{
		"email":    "renamed.admin@example.com",
		"password": "ChangedAdmin123!",
	}, http.StatusOK, nil)

	var leader apiUser
	postJSON(t, client, server.URL+"/v1/admin/users", map[string]string{
		"display_name": "Test Leader",
		"email":        "test.leader@example.com",
		"password":     "TestLeader123!",
	}, http.StatusCreated, &leader)
	if !hasRole(leader.Roles, "project_leader") {
		t.Fatalf("created user should be project_leader, got %#v", leader.Roles)
	}

	var users struct {
		Items []apiUser `json:"items"`
	}
	getJSON(t, client, server.URL+"/v1/admin/users", http.StatusOK, &users)
	if len(users.Items) != 2 {
		t.Fatalf("expected two users, got %d", len(users.Items))
	}

	postJSON(t, client, server.URL+"/v1/setup/admin", map[string]string{
		"display_name": "Another Admin",
		"email":        "another.admin@example.com",
		"password":     "TestAdmin123!",
	}, http.StatusConflict, nil)
}

func TestProjectSearchFindsVisibleMarkdown(t *testing.T) {
	_, handler, _ := testutil.NewTestHandler(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	transport := server.Client().Transport

	adminJar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	adminClient := &http.Client{Transport: transport, Jar: adminJar}
	postJSON(t, adminClient, server.URL+"/v1/setup/admin", map[string]string{
		"display_name": "Search Admin",
		"email":        "search.admin@example.com",
		"password":     "SearchAdmin123!",
	}, http.StatusCreated, nil)
	var leader apiUser
	postJSON(t, adminClient, server.URL+"/v1/admin/users", map[string]string{
		"display_name": "Search Leader",
		"email":        "search.leader@example.com",
		"password":     "SearchLeader123!",
	}, http.StatusCreated, &leader)

	leaderJar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	leaderClient := &http.Client{Transport: transport, Jar: leaderJar}
	postJSON(t, leaderClient, server.URL+"/v1/auth/login", map[string]string{
		"email":    "search.leader@example.com",
		"password": "SearchLeader123!",
	}, http.StatusOK, nil)

	var project struct {
		ID           string `json:"id"`
		HeadCommitID string `json:"head_commit_id"`
	}
	postJSON(t, leaderClient, server.URL+"/v1/projects", map[string]string{
		"name":             "细胞培养项目",
		"description":      "search test",
		"initial_markdown": "# 细胞培养\n包含关键词 mitochondria-search-token\n",
	}, http.StatusCreated, &project)

	var leaderSearch struct {
		Items []searchItem `json:"items"`
	}
	getJSON(t, leaderClient, server.URL+"/v1/search?q=mitochondria-search-token", http.StatusOK, &leaderSearch)
	if len(leaderSearch.Items) != 1 || leaderSearch.Items[0].ProjectID != project.ID {
		t.Fatalf("leader search results mismatch: %#v", leaderSearch.Items)
	}
	getJSON(t, leaderClient, server.URL+"/v1/search?q=%E7%BB%86%E8%83%9E", http.StatusOK, &leaderSearch)
	if len(leaderSearch.Items) != 1 || leaderSearch.Items[0].ProjectID != project.ID {
		t.Fatalf("leader Chinese search results mismatch: %#v", leaderSearch.Items)
	}

	var adminSearch struct {
		Items []searchItem `json:"items"`
	}
	getJSON(t, adminClient, server.URL+"/v1/search?q=mitochondria-search-token", http.StatusOK, &adminSearch)
	if len(adminSearch.Items) != 1 || adminSearch.Items[0].ProjectID != project.ID {
		t.Fatalf("admin search results mismatch: %#v", adminSearch.Items)
	}
}

func TestProjectSearchReindexesExistingProjectWhenIndexIsEmpty(t *testing.T) {
	db, cfg := testutil.NewTestDB(t)
	router := httpapi.NewRouterInstance(cfg, db)
	server := httptest.NewServer(router)
	transport := server.Client().Transport

	adminJar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	adminClient := &http.Client{Transport: transport, Jar: adminJar}
	postJSON(t, adminClient, server.URL+"/v1/setup/admin", map[string]string{
		"display_name": "Reindex Admin",
		"email":        "reindex.admin@example.com",
		"password":     "ReindexAdmin123!",
	}, http.StatusCreated, nil)
	postJSON(t, adminClient, server.URL+"/v1/admin/users", map[string]string{
		"display_name": "Reindex Leader",
		"email":        "reindex.leader@example.com",
		"password":     "ReindexLeader123!",
	}, http.StatusCreated, nil)

	leaderJar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	leaderClient := &http.Client{Transport: transport, Jar: leaderJar}
	postJSON(t, leaderClient, server.URL+"/v1/auth/login", map[string]string{
		"email":    "reindex.leader@example.com",
		"password": "ReindexLeader123!",
	}, http.StatusOK, nil)
	var project struct {
		ID string `json:"id"`
	}
	postJSON(t, leaderClient, server.URL+"/v1/projects", map[string]string{
		"name":             "既有项目",
		"description":      "reindex test",
		"initial_markdown": "# 既有项目\norphan-index-token\n",
	}, http.StatusCreated, &project)
	server.Close()
	if err := router.Close(); err != nil {
		t.Fatal(err)
	}

	cfg.SearchIndexDir = filepath.Join(t.TempDir(), "fresh-search.bleve")
	router = httpapi.NewRouterInstance(cfg, db)
	t.Cleanup(func() {
		if err := router.Close(); err != nil {
			t.Fatal(err)
		}
	})
	server = httptest.NewServer(router)
	t.Cleanup(server.Close)
	transport = server.Client().Transport
	leaderJar, err = cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	leaderClient = &http.Client{Transport: transport, Jar: leaderJar}
	postJSON(t, leaderClient, server.URL+"/v1/auth/login", map[string]string{
		"email":    "reindex.leader@example.com",
		"password": "ReindexLeader123!",
	}, http.StatusOK, nil)

	var res struct {
		Items []searchItem `json:"items"`
	}
	getJSON(t, leaderClient, server.URL+"/v1/search?q=orphan-index-token", http.StatusOK, &res)
	if len(res.Items) != 1 || res.Items[0].ProjectID != project.ID {
		t.Fatalf("reindexed search results mismatch: %#v", res.Items)
	}
}

type apiUser struct {
	ID          string   `json:"id"`
	Email       string   `json:"email"`
	DisplayName string   `json:"display_name"`
	Status      string   `json:"status"`
	Roles       []string `json:"roles"`
}

type searchItem struct {
	ProjectID string `json:"project_id"`
}

func countRefreshTokens(t *testing.T, db *database.DB, userID string) int {
	t.Helper()
	var count int
	if err := db.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM site_refresh_tokens WHERE user_id=$1 AND revoked_at IS NULL`, userID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func refreshTokenExists(t *testing.T, db *database.DB, token string) bool {
	t.Helper()
	var exists bool
	if err := db.Pool().QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM site_refresh_tokens WHERE token_hash=$1 AND revoked_at IS NULL)`, tokenHash(token)).Scan(&exists); err != nil {
		t.Fatal(err)
	}
	return exists
}

func accessTokenCookie(t *testing.T, jar http.CookieJar, rawURL string) *http.Cookie {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	for _, cookie := range jar.Cookies(parsed) {
		if cookie.Name == "access_token" {
			return cookie
		}
	}
	t.Fatal("cookie jar missing access_token")
	return nil
}

func refreshTokenCookie(t *testing.T, jar http.CookieJar, rawURL string) *http.Cookie {
	t.Helper()
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	for _, cookie := range jar.Cookies(parsed) {
		if cookie.Name == "refresh_token" {
			return cookie
		}
	}
	t.Fatal("cookie jar missing refresh_token")
	return nil
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func getJSON(t *testing.T, client *http.Client, url string, wantStatus int, out any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	doJSON(t, client, req, wantStatus, out)
}

func getJSONWithCookie(t *testing.T, client *http.Client, url string, cookie *http.Cookie, wantStatus int, out any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.AddCookie(cookie)
	doJSON(t, client, req, wantStatus, out)
}

func loginCookie(t *testing.T, client *http.Client, url string, body any) *http.Cookie {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("login status=%d, want=%d", res.StatusCode, http.StatusOK)
	}
	for _, cookie := range res.Cookies() {
		if cookie.Name == "access_token" {
			return cookie
		}
	}
	t.Fatal("login response missing access_token cookie")
	return nil
}

func postJSON(t *testing.T, client *http.Client, url string, body any, wantStatus int, out any) {
	t.Helper()
	writeJSON(t, client, http.MethodPost, url, body, wantStatus, out)
}

func patchJSON(t *testing.T, client *http.Client, url string, body any, wantStatus int, out any) {
	t.Helper()
	writeJSON(t, client, http.MethodPatch, url, body, wantStatus, out)
}

func writeJSON(t *testing.T, client *http.Client, method, url string, body any, wantStatus int, out any) {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(method, url, bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	doJSON(t, client, req, wantStatus, out)
}

func doJSON(t *testing.T, client *http.Client, req *http.Request, wantStatus int, out any) {
	t.Helper()
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != wantStatus {
		t.Fatalf("%s %s status=%d, want=%d", req.Method, req.URL.Path, res.StatusCode, wantStatus)
	}
	if out != nil {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
}

func hasRole(roles []string, role string) bool {
	for _, item := range roles {
		if item == role {
			return true
		}
	}
	return false
}
