package httpapi_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"labproject/backend/internal/testutil"
)

func TestProjectManagementDraftTransferFullBackupAndLogoutRoutes(t *testing.T) {
	_, handler, _ := testutil.NewTestHandler(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	transport := server.Client().Transport

	healthReq, err := http.NewRequest(http.MethodOptions, server.URL+"/v1/health", nil)
	if err != nil {
		t.Fatal(err)
	}
	healthReq.Header.Set("Origin", "https://client.example")
	healthRes, err := server.Client().Do(healthReq)
	if err != nil {
		t.Fatal(err)
	}
	healthRes.Body.Close()
	if healthRes.StatusCode != http.StatusNoContent ||
		healthRes.Header.Get("Access-Control-Allow-Origin") != "https://client.example" {
		t.Fatalf("CORS preflight status=%d allow-origin=%q", healthRes.StatusCode, healthRes.Header.Get("Access-Control-Allow-Origin"))
	}
	anon := newTestClient(t, transport)
	var health struct {
		OK bool `json:"ok"`
	}
	getJSONT(t, anon, server.URL+"/v1/health", http.StatusOK, &health)
	if !health.OK {
		t.Fatalf("health response mismatch: %#v", health)
	}

	admin := newTestClient(t, transport)
	setupAdminViaAPI(t, admin, server.URL, "Extra Admin", "extra.admin@example.com", "ExtraAdmin123!")
	createLeaderViaAPI(t, admin, server.URL, "Extra Owner", "extra.owner@example.com")
	successor := createLeaderViaAPI(t, admin, server.URL, "Extra Successor", "extra.successor@example.com")

	ownerClient := newTestClient(t, transport)
	loginViaAPI(t, ownerClient, server.URL, "extra.owner@example.com", "Leader123!")
	successorClient := newTestClient(t, transport)
	loginViaAPI(t, successorClient, server.URL, "extra.successor@example.com", "Leader123!")

	var created apiProject
	postJSONT(t, ownerClient, server.URL+"/v1/projects", map[string]string{
		"name":             "Extra Managed Project",
		"description":      "extra route coverage",
		"initial_markdown": "# Extra\nalpha\n",
	}, http.StatusCreated, &created)

	var list struct {
		Items []apiProject `json:"items"`
	}
	getJSONT(t, ownerClient, server.URL+"/v1/projects?limit=1", http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].ID != created.ID {
		t.Fatalf("project list mismatch: %#v", list.Items)
	}

	var colored struct {
		ID    string `json:"id"`
		Color string `json:"color"`
	}
	patchJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID, map[string]string{"color": "amber"}, http.StatusOK, &colored)
	if colored.ID != created.ID || colored.Color != "amber" {
		t.Fatalf("colored project mismatch: %#v", colored)
	}
	patchJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/status", map[string]string{"status": "archived"}, http.StatusOK, nil)
	patchJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/status", map[string]string{"status": "active"}, http.StatusOK, nil)

	var draftState struct {
		Draft any `json:"draft"`
	}
	getJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/draft", http.StatusOK, &draftState)
	if draftState.Draft != nil {
		t.Fatalf("initial draft response=%#v, want nil draft", draftState)
	}
	var initial apiCommit
	getJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/document", http.StatusOK, &initial)
	var draft apiDraft
	data := map[string]string{
		"base_commit_id":   initial.ID,
		"content_markdown": "# Extra\nbeta\n",
	}
	putJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/draft", data, http.StatusOK, &draft)
	if !draft.Dirty || draft.BaseCommitID != initial.ID {
		t.Fatalf("draft response mismatch: %#v", draft)
	}
	expectStatusT(t, ownerClient, http.MethodDelete, server.URL+"/v1/projects/"+created.ID+"/draft", http.StatusOK, nil)
	getJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/draft", http.StatusOK, &draftState)
	if draftState.Draft != nil {
		t.Fatalf("draft after delete=%#v, want nil", draftState)
	}

	var second apiCommit
	postJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/commits", map[string]string{
		"base_commit_id":   initial.ID,
		"content_markdown": "# Extra\nbeta\n",
		"message":          "beta",
	}, http.StatusCreated, &second)
	var detail apiCommit
	getJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/commits/"+second.ID, http.StatusOK, &detail)
	if detail.ID != second.ID || detail.ContentMarkdown != "# Extra\nbeta\n" {
		t.Fatalf("commit detail mismatch: %#v", detail)
	}

	postJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/transfer", map[string]any{
		"new_owner_user_id":        successor.ID,
		"keep_old_owner_as_editor": true,
	}, http.StatusOK, nil)
	var transferred apiProject
	getJSONT(t, successorClient, server.URL+"/v1/projects/"+created.ID, http.StatusOK, &transferred)
	if transferred.OwnerUserID != successor.ID || transferred.MyAccessLevel != "owner" {
		t.Fatalf("transferred project mismatch: %#v", transferred)
	}

	fullBackup := doRequestDownload(t, admin, http.MethodPost, server.URL+"/v1/admin/backups/export", http.StatusOK)
	assertZipContains(t, fullBackup, "manifest.json", "database/projects.json", "projects/"+created.ID+"/project.sqlite")

	postJSONT(t, ownerClient, server.URL+"/v1/auth/logout", map[string]string{}, http.StatusOK, nil)
	expectStatusT(t, ownerClient, http.MethodGet, server.URL+"/v1/users/me", http.StatusUnauthorized, nil)
}

func TestUserDirectoryAvatarAndAdminRoutes(t *testing.T) {
	_, handler, _ := testutil.NewTestHandler(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	transport := server.Client().Transport

	admin := newTestClient(t, transport)
	setupAdminViaAPI(t, admin, server.URL, "User Extra Admin", "user.extra.admin@example.com", "UserExtraAdmin123!")
	leader := createLeaderViaAPI(t, admin, server.URL, "Avatar Leader", "avatar.leader@example.com")

	var search struct {
		Items []apiUser `json:"items"`
	}
	getJSONT(t, admin, server.URL+"/v1/users/search?q=Avatar", http.StatusOK, &search)
	if len(search.Items) != 1 || search.Items[0].ID != leader.ID {
		t.Fatalf("user search mismatch: %#v", search.Items)
	}

	expectJSONDetailT(t, admin, http.MethodGet, server.URL+"/v1/users/"+leader.ID+"/avatar", nil, http.StatusNotFound, "no avatar")

	leaderClient := newTestClient(t, transport)
	loginViaAPI(t, leaderClient, server.URL, "avatar.leader@example.com", "Leader123!")
	var avatarResponse apiUserWithAvatar
	doMultipartUpload(t, leaderClient, server.URL+"/v1/users/me/avatar", "file", "avatar.png", pngBytesHTTP(t), http.StatusOK, &avatarResponse)
	if avatarResponse.ID != leader.ID || avatarResponse.AvatarURL == "" || !strings.Contains(avatarResponse.AvatarURL, "/v1/users/"+leader.ID+"/avatar?v=") {
		t.Fatalf("avatar response mismatch: %#v", avatarResponse)
	}
	avatarBytes := doDownload(t, leaderClient, avatarResponse.AvatarURL, http.StatusOK)
	if len(avatarBytes) < 4 || !bytes.HasPrefix(avatarBytes, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("avatar response is not png: %d bytes", len(avatarBytes))
	}
	expectStatusT(t, leaderClient, http.MethodDelete, server.URL+"/v1/users/me/avatar", http.StatusOK, nil)
	expectJSONDetailT(t, leaderClient, http.MethodGet, server.URL+"/v1/users/"+leader.ID+"/avatar", nil, http.StatusNotFound, "no avatar")

	patchJSONT(t, admin, server.URL+"/v1/admin/users/"+leader.ID, map[string]string{"status": "disabled"}, http.StatusOK, nil)
	expectStatusT(t, leaderClient, http.MethodGet, server.URL+"/v1/users/me", http.StatusUnauthorized, nil)
	expectJSONDetailT(t, admin, http.MethodPatch, server.URL+"/v1/admin/users/"+leader.ID, map[string]string{"status": "wrong"}, http.StatusBadRequest, "invalid user status")
	expectJSONDetailT(t, admin, http.MethodPatch, server.URL+"/v1/admin/users/"+avatarResponse.ID, map[string]string{"status": "disabled"}, http.StatusOK, "")

	postJSONT(t, admin, server.URL+"/v1/admin/users/"+leader.ID+"/password", map[string]string{"password": "ResetLeader123!"}, http.StatusOK, nil)
	patchJSONT(t, admin, server.URL+"/v1/admin/users/"+leader.ID, map[string]string{"status": "active"}, http.StatusOK, nil)
	postJSONT(t, leaderClient, server.URL+"/v1/auth/login", map[string]string{
		"email":    "avatar.leader@example.com",
		"password": "Leader123!",
	}, http.StatusUnauthorized, nil)
	resetClient := newTestClient(t, transport)
	loginViaAPI(t, resetClient, server.URL, "avatar.leader@example.com", "ResetLeader123!")
}

type apiUserWithAvatar struct {
	apiUser
	AvatarURL string `json:"avatar_url"`
}

func putJSONT(t *testing.T, c *testClient, urlStr string, body any, wantStatus int, out any) {
	t.Helper()
	data, _ := json.Marshal(body)
	req, err := c.newRequest(http.MethodPut, urlStr, data)
	if err != nil {
		t.Fatal(err)
	}
	c.doJSON(t, req, wantStatus, out)
}

func doRequestDownload(t *testing.T, c *testClient, method, urlStr string, wantStatus int) []byte {
	t.Helper()
	req, err := c.newRequest(method, urlStr, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if res.StatusCode != wantStatus {
		t.Fatalf("%s %s status=%d, want=%d body=%s", method, req.URL.Path, res.StatusCode, wantStatus, string(data))
	}
	return data
}

func pngBytesHTTP(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 255, G: 40, B: 20, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}
