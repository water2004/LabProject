package httpapi_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"labproject/backend/internal/projectstore"
	"labproject/backend/internal/testutil"
)

func TestProjectHTTPFlowEnforcesPermissionsVersioningFilesSearchAndBackup(t *testing.T) {
	db, handler, cfg := testutil.NewTestHandler(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	transport := server.Client().Transport

	adminClient := newTestClient(t, transport)
	setupAdminViaAPI(t, adminClient, server.URL, "Flow Admin", "flow.admin@example.com", "FlowAdmin123!")
	owner := createLeaderViaAPI(t, adminClient, server.URL, "Flow Owner", "flow.owner@example.com")
	viewer := createLeaderViaAPI(t, adminClient, server.URL, "Flow Viewer", "flow.viewer@example.com")
	createLeaderViaAPI(t, adminClient, server.URL, "Flow Stranger", "flow.stranger@example.com")

	ownerClient := newTestClient(t, transport)
	loginViaAPI(t, ownerClient, server.URL, "flow.owner@example.com", "Leader123!")
	viewerClient := newTestClient(t, transport)
	loginViaAPI(t, viewerClient, server.URL, "flow.viewer@example.com", "Leader123!")
	strangerClient := newTestClient(t, transport)
	loginViaAPI(t, strangerClient, server.URL, "flow.stranger@example.com", "Leader123!")

	var created apiProject
	postJSONT(t, ownerClient, server.URL+"/v1/projects", map[string]string{
		"name":             "流式细胞记录",
		"description":      "permission integration",
		"initial_markdown": "# 初始记录\nsecret-alpha\n样品 A\n",
	}, http.StatusCreated, &created)
	if created.OwnerUserID != owner.ID || created.MyAccessLevel != "owner" || created.HeadCommitNo != 1 {
		t.Fatalf("created project mismatch: %#v", created)
	}

	expectJSONDetailT(t, strangerClient, http.MethodGet, server.URL+"/v1/projects/"+created.ID, nil, http.StatusNotFound, "project not found")
	expectSearchProjectIDsT(t, strangerClient, server.URL, "secret-alpha")

	var initial apiCommit
	getJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/document", http.StatusOK, &initial)
	if initial.CommitNo != 1 || initial.ContentMarkdown != "# 初始记录\nsecret-alpha\n样品 A\n" {
		t.Fatalf("initial document mismatch: %#v", initial)
	}

	postJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/members", map[string]string{
		"user_id":      viewer.ID,
		"access_level": "viewer",
	}, http.StatusOK, nil)
	var members struct {
		Items []apiMember `json:"items"`
	}
	getJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/members", http.StatusOK, &members)
	if len(members.Items) != 1 || members.Items[0].UserID != viewer.ID || members.Items[0].AccessLevel != "viewer" {
		t.Fatalf("members after viewer share mismatch: %#v", members.Items)
	}

	var shared apiProject
	getJSONT(t, viewerClient, server.URL+"/v1/projects/"+created.ID, http.StatusOK, &shared)
	if shared.MyAccessLevel != "viewer" || shared.ID != created.ID {
		t.Fatalf("viewer project detail mismatch: %#v", shared)
	}
	getJSONT(t, viewerClient, server.URL+"/v1/projects/"+created.ID+"/document", http.StatusOK, &initial)
	expectJSONDetailT(t, viewerClient, http.MethodPut, server.URL+"/v1/projects/"+created.ID+"/draft", map[string]string{
		"base_commit_id":   initial.ID,
		"content_markdown": "# viewer cannot edit\n",
	}, http.StatusForbidden, "permission denied")
	expectSearchProjectIDsT(t, viewerClient, server.URL, "secret-alpha", created.ID)

	patchJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/members/user:"+viewer.ID, map[string]string{
		"access_level": "editor",
	}, http.StatusOK, nil)
	getJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/members", http.StatusOK, &members)
	if len(members.Items) != 1 || members.Items[0].AccessLevel != "editor" {
		t.Fatalf("members after editor update mismatch: %#v", members.Items)
	}

	var draft apiDraft
	data, _ := json.Marshal(map[string]string{
		"base_commit_id":   initial.ID,
		"content_markdown": "# 二版记录\nsecret-beta\n样品 B\n",
	})
	req, _ := viewerClient.newRequest(http.MethodPut, server.URL+"/v1/projects/"+created.ID+"/draft", data)
	viewerClient.doJSON(t, req, http.StatusOK, &draft)
	if !draft.Dirty || draft.BaseCommitID != initial.ID || draft.ContentMarkdown != "# 二版记录\nsecret-beta\n样品 B\n" {
		t.Fatalf("draft mismatch: %#v", draft)
	}

	var second apiCommit
	postJSONT(t, viewerClient, server.URL+"/v1/projects/"+created.ID+"/commits", map[string]string{
		"base_commit_id":   initial.ID,
		"content_markdown": "# 二版记录\nsecret-beta\n样品 B\n",
		"message":          "viewer update",
	}, http.StatusCreated, &second)
	if second.CommitNo != 2 || second.ParentCommitID != initial.ID || second.AuthorUserID != viewer.ID || second.Message != "viewer update" {
		t.Fatalf("second commit mismatch: %#v", second)
	}
	expectJSONDetailT(t, viewerClient, http.MethodPost, server.URL+"/v1/projects/"+created.ID+"/commits", map[string]string{
		"base_commit_id":   initial.ID,
		"content_markdown": "# stale edit\n",
		"message":          "stale",
	}, http.StatusConflict, "document commit conflict")

	var commits struct {
		Items []apiCommit `json:"items"`
	}
	getJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/commits", http.StatusOK, &commits)
	if len(commits.Items) != 2 || commits.Items[0].ID != second.ID || commits.Items[1].ID != initial.ID {
		t.Fatalf("commit list mismatch: %#v", commits.Items)
	}
	var diff struct {
		TargetCommitID string `json:"target_commit_id"`
		BaseCommitID   string `json:"base_commit_id"`
		Blocks         []struct {
			Op    string   `json:"op"`
			Lines []string `json:"lines"`
		} `json:"blocks"`
	}
	getJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/commits/"+second.ID+"/diff?against="+initial.ID, http.StatusOK, &diff)
	if diff.TargetCommitID != second.ID || diff.BaseCommitID != initial.ID {
		t.Fatalf("diff ids mismatch: target=%s base=%s", diff.TargetCommitID, diff.BaseCommitID)
	}
	foundInsert := false
	for _, b := range diff.Blocks {
		for _, l := range b.Lines {
			if strings.Contains(l, "二版记录") {
				foundInsert = true
			}
		}
	}
	if !foundInsert {
		t.Fatalf("diff response missing '# 二版记录' in blocks: %#v", diff)
	}
	expectSearchProjectIDsT(t, ownerClient, server.URL, "secret-beta", created.ID)
	expectSearchProjectIDsT(t, strangerClient, server.URL, "secret-beta")

	var rollback apiCommit
	postJSONT(t, viewerClient, server.URL+"/v1/projects/"+created.ID+"/commits/"+initial.ID+"/rollback", map[string]string{
		"base_commit_id": second.ID,
		"message":        "restore initial",
	}, http.StatusCreated, &rollback)
	if rollback.CommitNo != 3 || rollback.ParentCommitID != second.ID || rollback.ContentMarkdown != initial.ContentMarkdown {
		t.Fatalf("rollback mismatch: %#v", rollback)
	}
	var head apiCommit
	getJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/document", http.StatusOK, &head)
	if head.ID != rollback.ID || head.ContentMarkdown != initial.ContentMarkdown {
		t.Fatalf("head after rollback mismatch: %#v", head)
	}

	fileBytes := []byte("immutable upload payload")
	var uploaded apiProjectFile
	doMultipartUpload(t, viewerClient, server.URL+"/v1/projects/"+created.ID+"/files", "file", "report.txt", fileBytes, http.StatusCreated, &uploaded)
	if uploaded.OriginalName != "report.txt" || uploaded.SizeBytes != int64(len(fileBytes)) || uploaded.SHA256 != sha256Hex(fileBytes) {
		t.Fatalf("uploaded file mismatch: %#v", uploaded)
	}
	var files struct {
		Items []apiProjectFile `json:"items"`
	}
	getJSONT(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/files", http.StatusOK, &files)
	if len(files.Items) != 1 || files.Items[0].ID != uploaded.ID {
		t.Fatalf("file list mismatch: %#v", files.Items)
	}
	downloaded := doDownload(t, viewerClient, server.URL+"/v1/projects/"+created.ID+"/files/"+uploaded.ID+"/download", http.StatusOK)
	if string(downloaded) != string(fileBytes) {
		t.Fatalf("downloaded file=%q, want %q", string(downloaded), string(fileBytes))
	}

	backupBytes := doDownload(t, ownerClient, server.URL+"/v1/projects/"+created.ID+"/export", http.StatusOK)
	assertZipContains(t, backupBytes, "manifest.json", "database/projects.json", "projects/"+created.ID+"/project.sqlite")

	// Revoke viewer membership.
	req2, _ := ownerClient.newRequest(http.MethodDelete, server.URL+"/v1/projects/"+created.ID+"/members/user:"+viewer.ID, nil)
	ownerClient.doJSON(t, req2, http.StatusOK, nil)
	expectJSONDetailT(t, viewerClient, http.MethodGet, server.URL+"/v1/projects/"+created.ID, nil, http.StatusNotFound, "project not found")
	expectSearchProjectIDsT(t, viewerClient, server.URL, "secret-alpha")

	beforeImportDelete, err := db.ProjectByID(context.Background(), created.ID)
	if err != nil || beforeImportDelete == nil {
		t.Fatalf("project before import delete got=%#v err=%v", beforeImportDelete, err)
	}
	if _, err := db.Pool().Exec(context.Background(), `DELETE FROM projects WHERE id=$1`, created.ID); err != nil {
		t.Fatalf("delete project before import: %v", err)
	}
	if err := os.RemoveAll(projectstore.ProjectRoot(cfg.StorageDir, beforeImportDelete.StorageKey)); err != nil {
		t.Fatalf("remove project files before import: %v", err)
	}
	if project, err := db.ProjectByID(context.Background(), created.ID); err != nil || project != nil {
		t.Fatalf("project after delete got=%#v err=%v, want nil", project, err)
	}
	var importResult struct {
		ImportedProjects int `json:"imported_projects"`
	}
	doMultipartUpload(t, adminClient, server.URL+"/v1/admin/backups/import", "file", "project.zip", backupBytes, http.StatusOK, &importResult)
	if importResult.ImportedProjects != 1 {
		t.Fatalf("import result mismatch: %#v", importResult)
	}
	imported, err := db.ProjectByID(context.Background(), created.ID)
	if err != nil {
		t.Fatalf("project by id after import: %v", err)
	}
	if imported == nil || imported.HeadCommitNo != rollback.CommitNo || imported.FileCount != 1 {
		t.Fatalf("imported project mismatch: %#v", imported)
	}
}

type apiProject struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	OwnerUserID      string `json:"owner_user_id"`
	MyAccessLevel    string `json:"my_access_level"`
	HeadCommitID     string `json:"head_commit_id"`
	HeadCommitNo     int    `json:"head_commit_no"`
	FileCount        int    `json:"file_count"`
	MemberCount      int    `json:"member_count"`
	OwnerDisplayName string `json:"owner_display_name"`
}

type apiCommit struct {
	ID              string `json:"id"`
	CommitNo        int    `json:"commit_no"`
	ParentCommitID  string `json:"parent_commit_id"`
	ContentMarkdown string `json:"content_markdown"`
	Message         string `json:"message"`
	AuthorUserID    string `json:"author_user_id"`
}

type apiDraft struct {
	BaseCommitID    string `json:"base_commit_id"`
	ContentMarkdown string `json:"content_markdown"`
	Dirty           bool   `json:"dirty"`
}

type apiMember struct {
	UserID      string `json:"user_id"`
	AccessLevel string `json:"access_level"`
}

type apiProjectFile struct {
	ID           string `json:"id"`
	OriginalName string `json:"original_name"`
	SizeBytes    int64  `json:"size_bytes"`
	SHA256       string `json:"sha256"`
}

func expectSearchProjectIDsT(t *testing.T, c *testClient, baseURL, q string, wantIDs ...string) {
	t.Helper()
	var res struct {
		Items []searchItem `json:"items"`
	}
	getJSONT(t, c, baseURL+"/v1/search?q="+q, http.StatusOK, &res)
	if len(res.Items) != len(wantIDs) {
		t.Fatalf("search %q result count=%d, want=%d: %#v", q, len(res.Items), len(wantIDs), res.Items)
	}
	for i, wantID := range wantIDs {
		if res.Items[i].ProjectID != wantID {
			t.Fatalf("search %q result[%d]=%q, want=%q: %#v", q, i, res.Items[i].ProjectID, wantID, res.Items)
		}
	}
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func assertZipContains(t *testing.T, data []byte, names ...string) {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open backup zip: %v", err)
	}
	seen := map[string]bool{}
	for _, file := range reader.File {
		seen[file.Name] = true
	}
	for _, name := range names {
		if !seen[name] {
			t.Fatalf("backup zip missing %q; entries=%#v", name, seen)
		}
	}
}
