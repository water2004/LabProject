package integration

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"testing"

	"labproject/backend/internal/testutil"
)

func TestAdminSetupAndLeaderManagement(t *testing.T) {
	_, handler, _ := testutil.NewTestHandler(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := server.Client()
	client.Jar = jar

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

func getJSON(t *testing.T, client *http.Client, url string, wantStatus int, out any) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	doJSON(t, client, req, wantStatus, out)
}

func postJSON(t *testing.T, client *http.Client, url string, body any, wantStatus int, out any) {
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
