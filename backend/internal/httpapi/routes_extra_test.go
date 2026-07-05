package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	"labproject/backend/internal/projectstore"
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

func TestHTTPRouteValidationAndErrorBranches(t *testing.T) {
	_, handler, _ := testutil.NewTestHandler(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	transport := server.Client().Transport

	anonymous := newTestClient(t, transport)
	expectJSONDetailT(t, anonymous, http.MethodGet, server.URL+"/v1/users/me", nil, http.StatusUnauthorized, "authentication required")
	expectJSONDetailT(t, anonymous, http.MethodPost, server.URL+"/v1/auth/refresh", nil, http.StatusUnauthorized, "authentication required")
	expectRawStatusT(t, anonymous, http.MethodPost, server.URL+"/v1/auth/login", "{", http.StatusBadRequest)

	admin := newTestClient(t, transport)
	setupAdminViaAPI(t, admin, server.URL, "Validation Admin", "validation.admin@example.com", "ValidationAdmin123!")
	leader := createLeaderViaAPI(t, admin, server.URL, "Validation Leader", "validation.leader@example.com")
	expectRawStatusT(t, admin, http.MethodPost, server.URL+"/v1/admin/users", "{", http.StatusBadRequest)
	expectJSONDetailT(t, admin, http.MethodPost, server.URL+"/v1/admin/users", map[string]string{
		"display_name": "Duplicate",
		"email":        "validation.leader@example.com",
		"password":     "Leader123!",
	}, http.StatusConflict, "email already exists")
	expectJSONDetailT(t, admin, http.MethodGet, server.URL+"/v1/admin/users?cursor=not-a-cursor", nil, http.StatusBadRequest, "invalid cursor")
	expectJSONDetailT(t, admin, http.MethodPatch, server.URL+"/v1/admin/users/"+leader.ID, map[string]string{"status": "deleted"}, http.StatusBadRequest, "invalid user status")
	var me apiUser
	getJSONT(t, admin, server.URL+"/v1/users/me", http.StatusOK, &me)
	expectJSONDetailT(t, admin, http.MethodPatch, server.URL+"/v1/admin/users/"+me.ID, map[string]string{"status": "disabled"}, http.StatusBadRequest, "cannot disable current user")
	expectRawStatusT(t, admin, http.MethodPatch, server.URL+"/v1/admin/users/"+leader.ID, "{", http.StatusBadRequest)
	expectJSONDetailT(t, admin, http.MethodPost, server.URL+"/v1/admin/users/"+me.ID+"/password", map[string]string{"password": "Nope12345!"}, http.StatusBadRequest, "use self password change")
	expectRawMultipartStatusT(t, admin, http.MethodPost, server.URL+"/v1/admin/backups/import", "bad multipart", http.StatusBadRequest)
	expectRawStatusT(t, admin, http.MethodPost, server.URL+"/v1/admin/backups/import", "", http.StatusBadRequest)
	doMultipartUpload(t, admin, server.URL+"/v1/admin/backups/import", "wrong", "bad.zip", []byte("not a zip"), http.StatusBadRequest, nil)
	doMultipartUpload(t, admin, server.URL+"/v1/admin/backups/import", "file", "bad.zip", []byte("not a zip"), http.StatusBadRequest, nil)

	leaderClient := newTestClient(t, transport)
	loginViaAPI(t, leaderClient, server.URL, "validation.leader@example.com", "Leader123!")
	expectJSONDetailT(t, leaderClient, http.MethodGet, server.URL+"/v1/admin/users", nil, http.StatusForbidden, "permission denied")
	expectJSONDetailT(t, leaderClient, http.MethodPost, server.URL+"/v1/admin/users", map[string]string{
		"display_name": "Blocked",
		"email":        "blocked@example.com",
		"password":     "Blocked123!",
	}, http.StatusForbidden, "permission denied")
	expectJSONDetailT(t, leaderClient, http.MethodPatch, server.URL+"/v1/admin/users/"+leader.ID, map[string]string{"status": "active"}, http.StatusForbidden, "permission denied")
	expectJSONDetailT(t, leaderClient, http.MethodPost, server.URL+"/v1/admin/users/"+leader.ID+"/password", map[string]string{"password": "Blocked123!"}, http.StatusForbidden, "permission denied")
	expectJSONDetailT(t, leaderClient, http.MethodPost, server.URL+"/v1/projects", map[string]string{
		"name": "   ",
	}, http.StatusBadRequest, "project name required")
	expectRawStatusT(t, leaderClient, http.MethodPost, server.URL+"/v1/projects", "{", http.StatusBadRequest)

	var created apiProject
	postJSONT(t, leaderClient, server.URL+"/v1/projects", map[string]string{
		"name":             "Validation Project",
		"initial_markdown": "# Validation\nalpha\n",
	}, http.StatusCreated, &created)
	expectJSONDetailT(t, leaderClient, http.MethodGet, server.URL+"/v1/projects?cursor=broken", nil, http.StatusBadRequest, "invalid cursor")
	expectRawStatusT(t, leaderClient, http.MethodPatch, server.URL+"/v1/projects/"+created.ID, "{", http.StatusBadRequest)
	expectJSONDetailT(t, leaderClient, http.MethodPatch, server.URL+"/v1/projects/"+created.ID, map[string]string{"color": "wrong"}, http.StatusBadRequest, "invalid color")
	expectRawStatusT(t, leaderClient, http.MethodPatch, server.URL+"/v1/projects/"+created.ID+"/status", "{", http.StatusBadRequest)
	expectJSONDetailT(t, leaderClient, http.MethodPatch, server.URL+"/v1/projects/"+created.ID+"/status", map[string]string{"status": "deleted"}, http.StatusBadRequest, "status must be 'active' or 'archived'")
	expectRawStatusT(t, leaderClient, http.MethodPost, server.URL+"/v1/projects/"+created.ID+"/transfer", "{", http.StatusBadRequest)
	expectJSONDetailT(t, leaderClient, http.MethodPost, server.URL+"/v1/projects/"+created.ID+"/transfer", map[string]string{}, http.StatusBadRequest, "new_owner_user_id required")

	var initial apiCommit
	getJSONT(t, leaderClient, server.URL+"/v1/projects/"+created.ID+"/document", http.StatusOK, &initial)
	expectRawStatusT(t, leaderClient, http.MethodPut, server.URL+"/v1/projects/"+created.ID+"/draft", "{", http.StatusBadRequest)
	expectJSONDetailT(t, leaderClient, http.MethodPut, server.URL+"/v1/projects/"+created.ID+"/draft", map[string]string{
		"content_markdown": "# Missing base\n",
	}, http.StatusBadRequest, "base_commit_id required")
	expectRawStatusT(t, leaderClient, http.MethodPost, server.URL+"/v1/projects/"+created.ID+"/commits", "{", http.StatusBadRequest)
	expectJSONDetailT(t, leaderClient, http.MethodGet, server.URL+"/v1/projects/"+created.ID+"/commits?cursor=broken", nil, http.StatusBadRequest, "invalid cursor")
	expectJSONDetailT(t, leaderClient, http.MethodGet, server.URL+"/v1/projects/"+created.ID+"/commits/cmt_missing", nil, http.StatusNotFound, "commit not found")
	expectJSONDetailT(t, leaderClient, http.MethodGet, server.URL+"/v1/projects/"+created.ID+"/commits/cmt_missing/diff", nil, http.StatusInternalServerError, "internal server error")
	expectRawStatusT(t, leaderClient, http.MethodPost, server.URL+"/v1/projects/"+created.ID+"/commits/"+initial.ID+"/rollback", "{", http.StatusBadRequest)
	expectJSONDetailT(t, leaderClient, http.MethodGet, server.URL+"/v1/projects/"+created.ID+"/files?cursor=broken", nil, http.StatusBadRequest, "invalid cursor")
	expectRawMultipartStatusT(t, leaderClient, http.MethodPost, server.URL+"/v1/projects/"+created.ID+"/files", "bad multipart", http.StatusBadRequest)
	doMultipartUpload(t, leaderClient, server.URL+"/v1/projects/"+created.ID+"/files", "wrong", "missing.txt", []byte("no file field"), http.StatusBadRequest, nil)
	expectRawStatusT(t, leaderClient, http.MethodPost, server.URL+"/v1/projects/"+created.ID+"/members", "{", http.StatusBadRequest)
	expectJSONDetailT(t, leaderClient, http.MethodPost, server.URL+"/v1/projects/"+created.ID+"/members", map[string]string{
		"user_id":      leader.ID,
		"access_level": "owner",
	}, http.StatusBadRequest, "access_level must be viewer or editor")
	expectRawStatusT(t, leaderClient, http.MethodPatch, server.URL+"/v1/projects/"+created.ID+"/members/user:"+leader.ID, "{", http.StatusBadRequest)
}

func TestHTTPPaginationAccountAndAvatarValidationBranches(t *testing.T) {
	_, handler, _ := testutil.NewTestHandler(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	transport := server.Client().Transport

	admin := newTestClient(t, transport)
	setupAdminViaAPI(t, admin, server.URL, "Paging Admin", "paging.admin@example.com", "PagingAdmin123!")
	createLeaderViaAPI(t, admin, server.URL, "Paging Leader A", "paging.a@example.com")
	createLeaderViaAPI(t, admin, server.URL, "Paging Leader B", "paging.b@example.com")

	var setupStatus struct {
		Initialized bool `json:"initialized"`
	}
	getJSONT(t, admin, server.URL+"/v1/setup/status", http.StatusOK, &setupStatus)
	if !setupStatus.Initialized {
		t.Fatalf("setup status after admin=%#v, want initialized", setupStatus)
	}
	var usersPage struct {
		Items      []apiUser `json:"items"`
		HasNext    bool      `json:"has_next"`
		NextCursor string    `json:"next_cursor"`
		PageSize   int       `json:"page_size"`
	}
	getJSONT(t, admin, server.URL+"/v1/admin/users?limit=1", http.StatusOK, &usersPage)
	if len(usersPage.Items) != 1 || !usersPage.HasNext || usersPage.NextCursor == "" || usersPage.PageSize != 1 {
		t.Fatalf("admin user page mismatch: %#v", usersPage)
	}
	var usersSecondPage struct {
		Items []apiUser `json:"items"`
	}
	getJSONT(t, admin, server.URL+"/v1/admin/users?limit=1&cursor="+url.QueryEscape(usersPage.NextCursor), http.StatusOK, &usersSecondPage)
	if len(usersSecondPage.Items) != 1 || usersSecondPage.Items[0].ID == usersPage.Items[0].ID {
		t.Fatalf("admin user second page mismatch: first=%#v second=%#v", usersPage.Items, usersSecondPage.Items)
	}
	expectRawStatusT(t, admin, http.MethodPatch, server.URL+"/v1/users/me", "{", http.StatusBadRequest)
	expectJSONDetailT(t, admin, http.MethodPatch, server.URL+"/v1/users/me", map[string]string{}, http.StatusBadRequest, "no account changes provided")
	expectRawStatusT(t, admin, http.MethodPost, server.URL+"/v1/users/me/password", "{", http.StatusBadRequest)
	expectJSONDetailT(t, admin, http.MethodPost, server.URL+"/v1/users/me/password", map[string]string{
		"current_password": "wrong",
		"new_password":     "StillValid123!",
	}, http.StatusBadRequest, "current password is incorrect")
	expectRawMultipartStatusT(t, admin, http.MethodPost, server.URL+"/v1/users/me/avatar", "bad multipart", http.StatusBadRequest)
	doMultipartUpload(t, admin, server.URL+"/v1/users/me/avatar", "wrong", "avatar.png", pngBytesHTTP(t), http.StatusBadRequest, nil)
	doMultipartUpload(t, admin, server.URL+"/v1/users/me/avatar", "file", "avatar.txt", []byte("not an image"), http.StatusBadRequest, nil)

	leader := newTestClient(t, transport)
	loginViaAPI(t, leader, server.URL, "paging.a@example.com", "Leader123!")
	var firstProject apiProject
	postJSONT(t, leader, server.URL+"/v1/projects", map[string]string{
		"name":             "Paging Project A",
		"initial_markdown": "# A\n",
	}, http.StatusCreated, &firstProject)
	postJSONT(t, leader, server.URL+"/v1/projects", map[string]string{
		"name":             "Paging Project B",
		"initial_markdown": "# B\n",
	}, http.StatusCreated, nil)
	var projectPage struct {
		Items      []apiProject `json:"items"`
		HasNext    bool         `json:"has_next"`
		NextCursor string       `json:"next_cursor"`
		PageSize   int          `json:"page_size"`
	}
	getJSONT(t, leader, server.URL+"/v1/projects?limit=1", http.StatusOK, &projectPage)
	if len(projectPage.Items) != 1 || !projectPage.HasNext || projectPage.NextCursor == "" || projectPage.PageSize != 1 {
		t.Fatalf("project page mismatch: %#v", projectPage)
	}
	var projectSecondPage struct {
		Items []apiProject `json:"items"`
	}
	getJSONT(t, leader, server.URL+"/v1/projects?limit=1&cursor="+url.QueryEscape(projectPage.NextCursor), http.StatusOK, &projectSecondPage)
	if len(projectSecondPage.Items) != 1 || projectSecondPage.Items[0].ID == projectPage.Items[0].ID {
		t.Fatalf("project second page mismatch: first=%#v second=%#v", projectPage.Items, projectSecondPage.Items)
	}

	var initial apiCommit
	getJSONT(t, leader, server.URL+"/v1/projects/"+firstProject.ID+"/document", http.StatusOK, &initial)
	postJSONT(t, leader, server.URL+"/v1/projects/"+firstProject.ID+"/commits", map[string]string{
		"base_commit_id":   initial.ID,
		"content_markdown": "# A\nv2\n",
	}, http.StatusCreated, nil)
	var commitPage struct {
		Items      []apiCommit `json:"items"`
		HasNext    bool        `json:"has_next"`
		NextCursor string      `json:"next_cursor"`
	}
	getJSONT(t, leader, server.URL+"/v1/projects/"+firstProject.ID+"/commits?limit=1", http.StatusOK, &commitPage)
	if len(commitPage.Items) != 1 || !commitPage.HasNext || commitPage.NextCursor == "" {
		t.Fatalf("commit page mismatch: %#v", commitPage)
	}
	var commitSecondPage struct {
		Items []apiCommit `json:"items"`
	}
	getJSONT(t, leader, server.URL+"/v1/projects/"+firstProject.ID+"/commits?limit=1&cursor="+url.QueryEscape(commitPage.NextCursor), http.StatusOK, &commitSecondPage)
	if len(commitSecondPage.Items) != 1 || commitSecondPage.Items[0].ID == commitPage.Items[0].ID {
		t.Fatalf("commit second page mismatch: first=%#v second=%#v", commitPage.Items, commitSecondPage.Items)
	}

	doMultipartUpload(t, leader, server.URL+"/v1/projects/"+firstProject.ID+"/files", "file", "one.txt", []byte("one"), http.StatusCreated, nil)
	doMultipartUpload(t, leader, server.URL+"/v1/projects/"+firstProject.ID+"/files", "file", "two.txt", []byte("two"), http.StatusCreated, nil)
	var filePage struct {
		Items      []apiProjectFile `json:"items"`
		HasNext    bool             `json:"has_next"`
		NextCursor string           `json:"next_cursor"`
	}
	getJSONT(t, leader, server.URL+"/v1/projects/"+firstProject.ID+"/files?limit=1", http.StatusOK, &filePage)
	if len(filePage.Items) != 1 || !filePage.HasNext || filePage.NextCursor == "" {
		t.Fatalf("file page mismatch: %#v", filePage)
	}
	var fileSecondPage struct {
		Items []apiProjectFile `json:"items"`
	}
	getJSONT(t, leader, server.URL+"/v1/projects/"+firstProject.ID+"/files?limit=1&cursor="+url.QueryEscape(filePage.NextCursor), http.StatusOK, &fileSecondPage)
	if len(fileSecondPage.Items) != 1 || fileSecondPage.Items[0].ID == filePage.Items[0].ID {
		t.Fatalf("file second page mismatch: first=%#v second=%#v", filePage.Items, fileSecondPage.Items)
	}
	var emptySearch struct {
		Items []searchItem `json:"items"`
	}
	getJSONT(t, leader, server.URL+"/v1/search?q=%20%20%20", http.StatusOK, &emptySearch)
	if len(emptySearch.Items) != 0 {
		t.Fatalf("empty search returned %#v", emptySearch.Items)
	}
}

func TestHTTPRemainingRouteErrorsAndReadBranches(t *testing.T) {
	_, freshHandler, _ := testutil.NewTestHandler(t)
	freshServer := httptest.NewServer(freshHandler)
	t.Cleanup(freshServer.Close)
	fresh := newTestClient(t, freshServer.Client().Transport)
	expectRawStatusT(t, fresh, http.MethodPost, freshServer.URL+"/v1/setup/admin", "{", http.StatusBadRequest)
	expectJSONDetailT(t, fresh, http.MethodPost, freshServer.URL+"/v1/setup/admin", map[string]string{
		"display_name": "Bad Setup",
		"email":        "bad-email",
		"password":     "Setup123!",
	}, http.StatusBadRequest, "invalid email")

	db, handler, _ := testutil.NewTestHandler(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	transport := server.Client().Transport
	admin := newTestClient(t, transport)
	setupAdminViaAPI(t, admin, server.URL, "Remaining Admin", "remaining.admin@example.com", "RemainingAdmin123!")
	createLeaderViaAPI(t, admin, server.URL, "Remaining Leader", "remaining.leader@example.com")
	viewerUser := createLeaderViaAPI(t, admin, server.URL, "Remaining Viewer", "remaining.viewer@example.com")
	ghostUser := createLeaderViaAPI(t, admin, server.URL, "Remaining Ghost", "remaining.ghost@example.com")

	leader := newTestClient(t, transport)
	loginViaAPI(t, leader, server.URL, "remaining.leader@example.com", "Leader123!")
	viewer := newTestClient(t, transport)
	loginViaAPI(t, viewer, server.URL, "remaining.viewer@example.com", "Leader123!")

	expectJSONDetailT(t, leader, http.MethodGet, server.URL+"/v1/projects/prj_missing/document", nil, http.StatusNotFound, "project not found")
	expectJSONDetailT(t, leader, http.MethodGet, server.URL+"/v1/projects/prj_missing/members", nil, http.StatusNotFound, "project not found")
	expectJSONDetailT(t, leader, http.MethodGet, server.URL+"/v1/projects/prj_missing/export", nil, http.StatusNotFound, "project not found")
	expectJSONDetailT(t, leader, http.MethodPost, server.URL+"/v1/admin/backups/export", nil, http.StatusForbidden, "permission denied")

	var created apiProject
	postJSONT(t, leader, server.URL+"/v1/projects", map[string]string{
		"name":             "Remaining Project",
		"initial_markdown": "# Remaining\n",
	}, http.StatusCreated, &created)
	var head apiCommit
	getJSONT(t, leader, server.URL+"/v1/projects/"+created.ID+"/document", http.StatusOK, &head)
	var draft apiDraft
	putJSONT(t, leader, server.URL+"/v1/projects/"+created.ID+"/draft", map[string]string{
		"base_commit_id":   head.ID,
		"content_markdown": "# Remaining Draft\n",
	}, http.StatusOK, &draft)
	var gotDraft apiDraft
	getJSONT(t, leader, server.URL+"/v1/projects/"+created.ID+"/draft", http.StatusOK, &gotDraft)
	if gotDraft.BaseCommitID != head.ID || gotDraft.ContentMarkdown != "# Remaining Draft\n" {
		t.Fatalf("read draft mismatch: %#v", gotDraft)
	}
	postJSONT(t, leader, server.URL+"/v1/projects/"+created.ID+"/members", map[string]string{
		"user_id":      viewerUser.ID,
		"access_level": "viewer",
	}, http.StatusOK, nil)
	doMultipartUpload(t, viewer, server.URL+"/v1/projects/"+created.ID+"/files", "file", "blocked.txt", []byte("blocked"), http.StatusForbidden, nil)
	expectJSONDetailT(t, viewer, http.MethodDelete, server.URL+"/v1/projects/"+created.ID+"/draft", nil, http.StatusForbidden, "permission denied")
	expectJSONDetailT(t, viewer, http.MethodDelete, server.URL+"/v1/projects/"+created.ID+"/members/user:"+viewerUser.ID, nil, http.StatusForbidden, "permission denied")
	expectStatusT(t, leader, http.MethodDelete, server.URL+"/v1/projects/"+created.ID+"/members/user:"+viewerUser.ID, http.StatusOK, nil)
	expectJSONDetailT(t, viewer, http.MethodGet, server.URL+"/v1/projects/"+created.ID+"/members", nil, http.StatusNotFound, "project not found")

	expectRawStatusT(t, admin, http.MethodPost, server.URL+"/v1/admin/users/"+viewerUser.ID+"/password", "{", http.StatusBadRequest)
	expectJSONDetailT(t, admin, http.MethodPost, server.URL+"/v1/admin/users/usr_missing/password", map[string]string{
		"password": "Missing123!",
	}, http.StatusNotFound, "user not found")

	ghost := newTestClient(t, transport)
	loginViaAPI(t, ghost, server.URL, "remaining.ghost@example.com", "Leader123!")
	var ghostMe apiUser
	getJSONT(t, ghost, server.URL+"/v1/users/me", http.StatusOK, &ghostMe)
	if _, err := db.Pool().Exec(context.Background(), `DELETE FROM users WHERE id=$1`, ghostUser.ID); err != nil {
		t.Fatalf("delete ghost behind session: %v", err)
	}
	expectJSONDetailT(t, ghost, http.MethodGet, server.URL+"/v1/users/me", nil, http.StatusUnauthorized, "invalid session")
}

func TestHTTPDatabaseFailureBranchesAfterAuthCache(t *testing.T) {
	db, handler, _ := testutil.NewTestHandler(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	admin := newTestClient(t, server.Client().Transport)
	setupAdminViaAPI(t, admin, server.URL, "DB Failure Admin", "db.failure.admin@example.com", "DbFailure123!")

	var me apiUser
	getJSONT(t, admin, server.URL+"/v1/users/me", http.StatusOK, &me)
	db.Close()

	expectStatusT(t, admin, http.MethodGet, server.URL+"/v1/setup/status", http.StatusInternalServerError, nil)
	expectStatusT(t, admin, http.MethodPost, server.URL+"/v1/setup/admin", http.StatusInternalServerError, map[string]string{
		"display_name": "After Close",
		"email":        "after.close@example.com",
		"password":     "AfterClose123!",
	})
	expectStatusT(t, admin, http.MethodGet, server.URL+"/v1/admin/users", http.StatusInternalServerError, nil)
	expectStatusT(t, admin, http.MethodGet, server.URL+"/v1/users/me", http.StatusInternalServerError, nil)
	expectStatusT(t, admin, http.MethodGet, server.URL+"/v1/users/search?q=db-failure", http.StatusInternalServerError, nil)
	expectStatusT(t, admin, http.MethodGet, server.URL+"/v1/users/"+me.ID+"/avatar", http.StatusInternalServerError, nil)
	doMultipartUpload(t, admin, server.URL+"/v1/users/me/avatar", "file", "avatar.png", pngBytesHTTP(t), http.StatusInternalServerError, nil)
	expectStatusT(t, admin, http.MethodDelete, server.URL+"/v1/users/me/avatar", http.StatusInternalServerError, nil)
	expectStatusT(t, admin, http.MethodGet, server.URL+"/v1/projects", http.StatusInternalServerError, nil)
	expectStatusT(t, admin, http.MethodGet, server.URL+"/v1/search?q=db-failure", http.StatusInternalServerError, nil)
	expectStatusT(t, admin, http.MethodPost, server.URL+"/v1/auth/logout", http.StatusInternalServerError, map[string]string{})
}

func TestHTTPProjectStoreFailureBranches(t *testing.T) {
	_, handler, cfg := testutil.NewTestHandler(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	transport := server.Client().Transport

	admin := newTestClient(t, transport)
	setupAdminViaAPI(t, admin, server.URL, "Store Failure Admin", "store.failure.admin@example.com", "StoreFailure123!")
	createLeaderViaAPI(t, admin, server.URL, "Store Failure Owner", "store.failure.owner@example.com")
	owner := newTestClient(t, transport)
	loginViaAPI(t, owner, server.URL, "store.failure.owner@example.com", "Leader123!")

	var created apiProject
	postJSONT(t, owner, server.URL+"/v1/projects", map[string]string{
		"name":             "Store Failure Project",
		"initial_markdown": "# Store Failure\n",
	}, http.StatusCreated, &created)
	var members struct {
		Items []apiMember `json:"items"`
	}
	getJSONT(t, owner, server.URL+"/v1/projects/"+created.ID+"/members", http.StatusOK, &members)
	if len(members.Items) != 0 {
		t.Fatalf("new project members=%#v, want empty", members.Items)
	}

	projectRoot := projectstore.ProjectRoot(cfg.StorageDir, created.ID)
	if err := os.RemoveAll(projectRoot); err != nil {
		t.Fatalf("remove project root: %v", err)
	}
	if err := os.WriteFile(projectRoot, []byte("blocks sqlite"), 0o644); err != nil {
		t.Fatalf("write blocking project root: %v", err)
	}

	expectStatusT(t, owner, http.MethodGet, server.URL+"/v1/projects/"+created.ID+"/draft", http.StatusInternalServerError, nil)
	expectStatusT(t, owner, http.MethodGet, server.URL+"/v1/projects/"+created.ID+"/commits", http.StatusInternalServerError, nil)
	expectStatusT(t, owner, http.MethodPost, server.URL+"/v1/projects/"+created.ID+"/commits/"+created.HeadCommitID+"/rollback", http.StatusInternalServerError, map[string]string{
		"base_commit_id": created.HeadCommitID,
	})
	expectStatusT(t, owner, http.MethodGet, server.URL+"/v1/projects/"+created.ID+"/files", http.StatusInternalServerError, nil)
	expectStatusT(t, owner, http.MethodGet, server.URL+"/v1/projects/"+created.ID+"/files/fil_missing/download", http.StatusInternalServerError, nil)
	expectJSONDetailT(t, owner, http.MethodPatch, server.URL+"/v1/projects/"+created.ID+"/members/user:"+created.OwnerUserID, map[string]string{
		"user_id":      "usr_missing",
		"access_level": "viewer",
	}, http.StatusInternalServerError, "internal server error")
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

func expectRawStatusT(t *testing.T, c *testClient, method, urlStr, body string, wantStatus int) {
	t.Helper()
	req, err := c.newRequest(method, urlStr, []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	c.doJSON(t, req, wantStatus, nil)
}

func expectRawMultipartStatusT(t *testing.T, c *testClient, method, urlStr, body string, wantStatus int) {
	t.Helper()
	req, err := http.NewRequest(method, urlStr, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "multipart/form-data; boundary=missing")
	if c.accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.accessToken)
	}
	c.doJSON(t, req, wantStatus, nil)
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
