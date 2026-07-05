package httpapi_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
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

	admin := newTestClient(t, transport)

	var setupStatus struct {
		Initialized bool `json:"initialized"`
	}
	getJSONT(t, admin, server.URL+"/v1/setup/status", http.StatusOK, &setupStatus)
	if setupStatus.Initialized {
		t.Fatal("new test database should not be initialized")
	}

	var setupResponse struct {
		User        apiUser `json:"user"`
		AccessToken string  `json:"access_token"`
	}
	postJSONT(t, admin, server.URL+"/v1/setup/admin", map[string]string{
		"display_name": "Test Admin",
		"email":        "test.admin@example.com",
		"password":     "TestAdmin123!",
	}, http.StatusCreated, &setupResponse)
	admin.accessToken = setupResponse.AccessToken
	if !hasRole(setupResponse.User.Roles, "admin") {
		t.Fatalf("initial user should be admin, got %#v", setupResponse.User.Roles)
	}

	var me apiUser
	getJSONT(t, admin, server.URL+"/v1/users/me", http.StatusOK, &me)
	if !hasRole(me.Roles, "admin") {
		t.Fatalf("session user should be admin, got %#v", me.Roles)
	}

	var updatedMe apiUser
	patchJSONT(t, admin, server.URL+"/v1/users/me", map[string]string{
		"display_name": "Renamed Admin",
		"email":        "renamed.admin@example.com",
	}, http.StatusOK, &updatedMe)
	if updatedMe.DisplayName != "Renamed Admin" || updatedMe.Email != "renamed.admin@example.com" {
		t.Fatalf("account update mismatch: %#v", updatedMe)
	}

	var refresh struct {
		OK          bool   `json:"ok"`
		ExpiresAt   int64  `json:"expires_at"`
		AccessToken string `json:"access_token"`
	}
	oldRefreshCookie := refreshTokenFromJar(t, admin, server.URL)
	postJSONT(t, admin, server.URL+"/v1/auth/refresh", map[string]string{}, http.StatusOK, &refresh)
	if !refresh.OK || refresh.ExpiresAt == 0 {
		t.Fatalf("session refresh response mismatch: %#v", refresh)
	}
	admin.accessToken = refresh.AccessToken
	if refreshTokenExists(t, db, oldRefreshCookie.Value) {
		t.Fatal("old refresh token should be revoked after rotation")
	}

	// Login in a second client — should get a different access token.
	secondClient := newTestClient(t, transport)
	loginViaAPI(t, secondClient, server.URL, "renamed.admin@example.com", "TestAdmin123!")
	if admin.accessToken == secondClient.accessToken {
		t.Fatal("test setup expected distinct access tokens")
	}
	if countRefreshTokens(t, db, me.ID) != 2 {
		t.Fatalf("expected two refresh tokens before password change")
	}

	postJSONT(t, admin, server.URL+"/v1/users/me/password", map[string]string{
		"current_password": "TestAdmin123!",
		"new_password":     "ChangedAdmin123!",
	}, http.StatusOK, nil)
	if countRefreshTokens(t, db, me.ID) != 1 {
		t.Fatalf("expected only current refresh token after password change")
	}
	getJSONT(t, admin, server.URL+"/v1/users/me", http.StatusOK, &me)

	// Second client's access token gets deleted (password change keeps only current access token).
	expectStatusT(t, secondClient, http.MethodGet, server.URL+"/v1/users/me", http.StatusUnauthorized, nil)

	// Old password no longer works.
	loginClient := newTestClient(t, transport)
	postJSONT(t, loginClient, server.URL+"/v1/auth/login", map[string]string{
		"email":    "renamed.admin@example.com",
		"password": "TestAdmin123!",
	}, http.StatusUnauthorized, nil)

	// New password works.
	loginClient2 := newTestClient(t, transport)
	loginViaAPI(t, loginClient2, server.URL, "renamed.admin@example.com", "ChangedAdmin123!")

	var leader apiUser
	postJSONT(t, admin, server.URL+"/v1/admin/users", map[string]string{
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
	getJSONT(t, admin, server.URL+"/v1/admin/users", http.StatusOK, &users)
	if len(users.Items) != 2 {
		t.Fatalf("expected two users, got %d", len(users.Items))
	}

	postJSONT(t, admin, server.URL+"/v1/setup/admin", map[string]string{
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

	admin := newTestClient(t, transport)
	setupAdminViaAPI(t, admin, server.URL, "Search Admin", "search.admin@example.com", "SearchAdmin123!")
	var leader apiUser
	postJSONT(t, admin, server.URL+"/v1/admin/users", map[string]string{
		"display_name": "Search Leader",
		"email":        "search.leader@example.com",
		"password":     "SearchLeader123!",
	}, http.StatusCreated, &leader)

	leaderClient := newTestClient(t, transport)
	loginViaAPI(t, leaderClient, server.URL, "search.leader@example.com", "SearchLeader123!")

	var project struct {
		ID           string `json:"id"`
		HeadCommitID string `json:"head_commit_id"`
	}
	postJSONT(t, leaderClient, server.URL+"/v1/projects", map[string]string{
		"name":             "细胞培养项目",
		"description":      "search test",
		"initial_markdown": "# 细胞培养\n包含关键词 mitochondria-search-token\n",
	}, http.StatusCreated, &project)

	var leaderSearch struct {
		Items []searchItem `json:"items"`
	}
	getJSONT(t, leaderClient, server.URL+"/v1/search?q=mitochondria-search-token", http.StatusOK, &leaderSearch)
	if len(leaderSearch.Items) != 1 || leaderSearch.Items[0].ProjectID != project.ID {
		t.Fatalf("leader search results mismatch: %#v", leaderSearch.Items)
	}
	getJSONT(t, leaderClient, server.URL+"/v1/search?q=%E7%BB%86%E8%83%9E", http.StatusOK, &leaderSearch)
	if len(leaderSearch.Items) != 1 || leaderSearch.Items[0].ProjectID != project.ID {
		t.Fatalf("leader Chinese search results mismatch: %#v", leaderSearch.Items)
	}

	var adminSearch struct {
		Items []searchItem `json:"items"`
	}
	getJSONT(t, admin, server.URL+"/v1/search?q=mitochondria-search-token", http.StatusOK, &adminSearch)
	if len(adminSearch.Items) != 1 || adminSearch.Items[0].ProjectID != project.ID {
		t.Fatalf("admin search results mismatch: %#v", adminSearch.Items)
	}
}

func TestProjectSearchReindexesExistingProjectWhenIndexIsEmpty(t *testing.T) {
	db, cfg := testutil.NewTestDB(t)
	router := httpapi.NewRouterInstance(cfg, db)
	server := httptest.NewServer(router)
	transport := server.Client().Transport

	admin := newTestClient(t, transport)
	setupAdminViaAPI(t, admin, server.URL, "Reindex Admin", "reindex.admin@example.com", "ReindexAdmin123!")
	postJSONT(t, admin, server.URL+"/v1/admin/users", map[string]string{
		"display_name": "Reindex Leader",
		"email":        "reindex.leader@example.com",
		"password":     "ReindexLeader123!",
	}, http.StatusCreated, nil)

	leaderClient := newTestClient(t, transport)
	loginViaAPI(t, leaderClient, server.URL, "reindex.leader@example.com", "ReindexLeader123!")
	var project struct {
		ID string `json:"id"`
	}
	postJSONT(t, leaderClient, server.URL+"/v1/projects", map[string]string{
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

	leaderClient = newTestClient(t, transport)
	loginViaAPI(t, leaderClient, server.URL, "reindex.leader@example.com", "ReindexLeader123!")

	var res struct {
		Items []searchItem `json:"items"`
	}
	getJSONT(t, leaderClient, server.URL+"/v1/search?q=orphan-index-token", http.StatusOK, &res)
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

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
