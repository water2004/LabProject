package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"encoding/hex"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"testing"

	"labproject/backend/internal/database"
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
	postJSON(t, client, server.URL+"/v1/auth/session/refresh", map[string]string{}, http.StatusOK, &refresh)
	if !refresh.OK || refresh.ExpiresAt == 0 {
		t.Fatalf("session refresh response mismatch: %#v", refresh)
	}

	secondCookie := loginCookie(t, &http.Client{Transport: transport}, server.URL+"/v1/auth/login", map[string]string{
		"email":    "renamed.admin@example.com",
		"password": "TestAdmin123!",
	})
	currentCookie := accessTokenCookie(t, jar, server.URL)
	if currentCookie.Value == secondCookie.Value {
		t.Fatal("test setup expected distinct session tokens")
	}
	if countSessions(t, db, me.ID) != 2 {
		t.Fatalf("expected two sessions before password change")
	}

	postJSON(t, client, server.URL+"/v1/users/me/password", map[string]string{
		"current_password": "TestAdmin123!",
		"new_password":     "ChangedAdmin123!",
	}, http.StatusOK, nil)
	if countSessions(t, db, me.ID) != 1 {
		t.Fatalf("expected only current session after password change")
	}
	if !sessionExists(t, db, currentCookie.Value) || sessionExists(t, db, secondCookie.Value) {
		t.Fatalf("password change kept wrong session")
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

type apiUser struct {
	ID          string   `json:"id"`
	Email       string   `json:"email"`
	DisplayName string   `json:"display_name"`
	Status      string   `json:"status"`
	Roles       []string `json:"roles"`
}

func countSessions(t *testing.T, db *database.DB, userID string) int {
	t.Helper()
	var count int
	if err := db.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM sessions WHERE user_id=$1`, userID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func sessionExists(t *testing.T, db *database.DB, token string) bool {
	t.Helper()
	var exists bool
	if err := db.Pool().QueryRow(context.Background(), `SELECT EXISTS (SELECT 1 FROM sessions WHERE token_hash=$1)`, tokenHash(token)).Scan(&exists); err != nil {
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
