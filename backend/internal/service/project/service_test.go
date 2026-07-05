package project_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/projectstore"
	"labproject/backend/internal/search"
	"labproject/backend/internal/service/project"
	"labproject/backend/internal/testutil"
	"labproject/backend/internal/util"
)

func TestProjectServiceEnforcesOwnerViewerAndEditorDocumentPermissions(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	owner := createProjectTestUser(t, db, "svc-owner@example.com")
	viewer := createProjectTestUser(t, db, "svc-viewer@example.com")
	stranger := createProjectTestUser(t, db, "svc-stranger@example.com")
	svc := project.Service{DB: db, StorageDir: cfg.StorageDir}

	created, err := svc.CreateProject(ctx, actorFor(owner), project.CreateProjectInput{
		Name:            "Service Project",
		Description:     "service test",
		InitialMarkdown: "# Service\nalpha\n",
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if created.MyAccessLevel != "owner" || created.HeadCommitNo != 1 {
		t.Fatalf("created project mismatch: %#v", created)
	}
	if _, err := svc.Project(ctx, actorFor(stranger), created.ID); !isHTTPNotFound(err) {
		t.Fatalf("stranger project error=%v, want not found", err)
	}

	head, err := svc.HeadDocument(ctx, actorFor(owner), created.ID)
	if err != nil {
		t.Fatalf("owner head document: %v", err)
	}
	if head.ContentMarkdown != "# Service\nalpha\n" {
		t.Fatalf("head content=%q", head.ContentMarkdown)
	}
	if err := svc.UpsertMember(ctx, actorFor(owner), created.ID, project.MemberInput{
		UserID:      viewer.ID,
		AccessLevel: "viewer",
	}); err != nil {
		t.Fatalf("share viewer: %v", err)
	}
	if _, err := svc.SaveDraft(ctx, actorFor(viewer), created.ID, project.CommitInput{
		BaseCommitID:    head.ID,
		ContentMarkdown: "# viewer draft\n",
	}); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("viewer save draft error=%v, want ErrForbidden", err)
	}

	if err := svc.UpsertMember(ctx, actorFor(owner), created.ID, project.MemberInput{
		UserID:      viewer.ID,
		AccessLevel: "editor",
	}); err != nil {
		t.Fatalf("promote editor: %v", err)
	}
	draft, err := svc.SaveDraft(ctx, actorFor(viewer), created.ID, project.CommitInput{
		BaseCommitID:    head.ID,
		ContentMarkdown: "# editor draft\n",
	})
	if err != nil {
		t.Fatalf("editor save draft: %v", err)
	}
	if !draft.Dirty || draft.BaseCommitID != head.ID {
		t.Fatalf("editor draft mismatch: %#v", draft)
	}
	commit, err := svc.Commit(ctx, actorFor(viewer), created.ID, project.CommitInput{
		BaseCommitID:    head.ID,
		ContentMarkdown: "# editor commit\n",
		Message:         "editor update",
	})
	if err != nil {
		t.Fatalf("editor commit: %v", err)
	}
	if commit.CommitNo != 2 || commit.AuthorUserID != viewer.ID || commit.ParentCommitID != head.ID {
		t.Fatalf("editor commit mismatch: %#v", commit)
	}
}

func TestProjectServiceTransferOwnerReassignsAndOptionallyKeepsOldOwnerAsEditor(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	owner := createProjectTestUser(t, db, "transfer-owner@example.com")
	successor := createProjectTestUser(t, db, "transfer-successor@example.com")
	stranger := createProjectTestUser(t, db, "transfer-stranger@example.com")
	svc := project.Service{DB: db, StorageDir: cfg.StorageDir}

	created, err := svc.CreateProject(ctx, actorFor(owner), project.CreateProjectInput{
		Name:            "Transfer",
		Description:     "transfer test",
		InitialMarkdown: "# t\n",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// Stranger has no relationship to the project and no .any code, so they
	// cannot see it and therefore cannot transfer it — expect not-found.
	if err := svc.TransferOwner(ctx, actorFor(stranger), created.ID, successor.ID, false); !isHTTPNotFound(err) {
		t.Fatalf("stranger transfer error=%v, want not found", err)
	}

	// Empty new-owner arg is a client error, caught before we hit DB.
	if err := svc.TransferOwner(ctx, actorFor(owner), created.ID, "", false); err == nil {
		t.Fatalf("empty transfer target should error")
	}
	// Same-owner is refused so we don't clobber timestamps for a no-op.
	if err := svc.TransferOwner(ctx, actorFor(owner), created.ID, owner.ID, false); err == nil {
		t.Fatalf("self-transfer should error")
	}
	// Nonexistent user is refused explicitly rather than surfacing a FK error.
	if err := svc.TransferOwner(ctx, actorFor(owner), created.ID, "usr_nonexistent", false); err == nil {
		t.Fatalf("nonexistent target should error")
	}

	// Happy path — transfer to successor and keep the old owner as an editor.
	if err := svc.TransferOwner(ctx, actorFor(owner), created.ID, successor.ID, true); err != nil {
		t.Fatalf("transfer: %v", err)
	}
	// Successor now sees themselves as owner.
	after, err := svc.Project(ctx, actorFor(successor), created.ID)
	if err != nil {
		t.Fatalf("successor read after transfer: %v", err)
	}
	if after.MyAccessLevel != "owner" || after.OwnerUserID != successor.ID {
		t.Fatalf("after transfer: %#v", after)
	}
	// Original owner survives as an editor member and can still commit.
	fromOldOwner, err := svc.Project(ctx, actorFor(owner), created.ID)
	if err != nil {
		t.Fatalf("old owner read after transfer: %v", err)
	}
	if fromOldOwner.MyAccessLevel != "editor" {
		t.Fatalf("old owner should be editor, got %q", fromOldOwner.MyAccessLevel)
	}

	// Transfer back without keeping old owner — they should lose access entirely.
	if err := svc.TransferOwner(ctx, actorFor(successor), created.ID, owner.ID, false); err != nil {
		t.Fatalf("transfer back: %v", err)
	}
	if _, err := svc.Project(ctx, actorFor(successor), created.ID); !isHTTPNotFound(err) {
		t.Fatalf("dropped successor error=%v, want not found", err)
	}
	// And the reactivated owner should have shed their prior editor row —
	// (they were an editor between transfers, ownership must supersede).
	back, err := svc.Project(ctx, actorFor(owner), created.ID)
	if err != nil {
		t.Fatalf("owner after re-transfer: %v", err)
	}
	if back.MyAccessLevel != "owner" || back.MemberCount != 0 {
		t.Fatalf("after re-transfer without keep: %#v", back)
	}
}

func TestProjectServiceDocumentsDraftHistoryAndRollback(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	owner := createProjectTestUser(t, db, "docs-owner@example.com")
	svc := project.Service{DB: db, StorageDir: cfg.StorageDir}

	created, err := svc.CreateProject(ctx, actorFor(owner), project.CreateProjectInput{
		Name:            "Document Flow",
		Description:     "history and rollback",
		InitialMarkdown: "# Lab\nalpha\n",
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	head, err := svc.HeadDocument(ctx, actorFor(owner), created.ID)
	if err != nil {
		t.Fatalf("head document: %v", err)
	}
	if head.CommitNo != 1 || head.ContentMarkdown != "# Lab\nalpha\n" {
		t.Fatalf("initial head mismatch: %#v", head)
	}

	draft, err := svc.Draft(ctx, actorFor(owner), created.ID)
	if err != nil {
		t.Fatalf("draft before save: %v", err)
	}
	if draft != nil {
		t.Fatalf("draft before save=%#v, want nil", draft)
	}
	if _, err := svc.SaveDraft(ctx, actorFor(owner), created.ID, project.CommitInput{
		ContentMarkdown: "# bad draft\n",
	}); !isProjectHTTPError(err, http.StatusBadRequest, "base_commit_id required") {
		t.Fatalf("save draft without base error=%v, want base_commit_id required", err)
	}
	savedDraft, err := svc.SaveDraft(ctx, actorFor(owner), created.ID, project.CommitInput{
		BaseCommitID:    head.ID,
		ContentMarkdown: "# Lab\nalpha draft\n",
	})
	if err != nil {
		t.Fatalf("save draft: %v", err)
	}
	if !savedDraft.Dirty || savedDraft.BaseCommitID != head.ID || savedDraft.ContentHash != projectstore.ContentHash(savedDraft.ContentMarkdown) {
		t.Fatalf("saved draft mismatch: %#v", savedDraft)
	}
	readDraft, err := svc.Draft(ctx, actorFor(owner), created.ID)
	if err != nil {
		t.Fatalf("read draft: %v", err)
	}
	if readDraft == nil || readDraft.ContentMarkdown != savedDraft.ContentMarkdown || !readDraft.Dirty {
		t.Fatalf("stored draft mismatch: %#v", readDraft)
	}
	if err := svc.DiscardDraft(ctx, actorFor(owner), created.ID); err != nil {
		t.Fatalf("discard draft: %v", err)
	}
	readDraft, err = svc.Draft(ctx, actorFor(owner), created.ID)
	if err != nil {
		t.Fatalf("read draft after discard: %v", err)
	}
	if readDraft != nil {
		t.Fatalf("draft after discard=%#v, want nil", readDraft)
	}

	second, err := svc.Commit(ctx, actorFor(owner), created.ID, project.CommitInput{
		BaseCommitID:    head.ID,
		ContentMarkdown: "# Lab\nalpha\nbeta\n",
		Message:         "add beta",
	})
	if err != nil {
		t.Fatalf("commit second: %v", err)
	}
	if second.CommitNo != 2 || second.ParentCommitID != head.ID || second.Message != "add beta" {
		t.Fatalf("second commit mismatch: %#v", second)
	}
	if _, err := svc.Commit(ctx, actorFor(owner), created.ID, project.CommitInput{
		BaseCommitID:    head.ID,
		ContentMarkdown: "# stale\n",
		Message:         "stale edit",
	}); !isProjectHTTPError(err, http.StatusConflict, "document commit conflict") {
		t.Fatalf("stale commit error=%v, want 409 conflict", err)
	}

	firstPage, err := svc.ListCommits(ctx, actorFor(owner), created.ID, 1, nil)
	if err != nil {
		t.Fatalf("list first commits page: %v", err)
	}
	if len(firstPage) != 1 || firstPage[0].ID != second.ID || firstPage[0].CommitNo != second.CommitNo {
		t.Fatalf("first commit page mismatch: %#v", firstPage)
	}
	secondPage, err := svc.ListCommits(ctx, actorFor(owner), created.ID, 10, &projectstore.CommitCursor{CommitNo: firstPage[0].CommitNo})
	if err != nil {
		t.Fatalf("list second commits page: %v", err)
	}
	if len(secondPage) != 1 || secondPage[0].ID != head.ID || secondPage[0].CommitNo != head.CommitNo {
		t.Fatalf("second commit page mismatch: %#v", secondPage)
	}
	gotSecond, err := svc.CommitByID(ctx, actorFor(owner), created.ID, second.ID)
	if err != nil {
		t.Fatalf("commit by id: %v", err)
	}
	if gotSecond.ID != second.ID || gotSecond.ContentMarkdown != second.ContentMarkdown {
		t.Fatalf("commit by id mismatch: %#v want %#v", gotSecond, second)
	}
	if _, err := svc.CommitByID(ctx, actorFor(owner), created.ID, "cmt_missing"); !isProjectHTTPError(err, http.StatusNotFound, "commit not found") {
		t.Fatalf("missing commit error=%v, want not found", err)
	}

	diff, err := svc.Diff(ctx, actorFor(owner), created.ID, second.ID, "")
	if err != nil {
		t.Fatalf("diff: %v", err)
	}
	if diff.TargetCommitID != second.ID || diff.BaseCommitID != head.ID || !strings.Contains(diff.DiffUnified, "+beta") {
		t.Fatalf("diff mismatch: %#v", diff)
	}
	if diff.Stats.LinesAdded != 1 || diff.Stats.LinesDeleted != 0 {
		t.Fatalf("diff stats=%#v, want one inserted line", diff.Stats)
	}

	rollback, err := svc.Rollback(ctx, actorFor(owner), created.ID, head.ID, project.CommitInput{
		BaseCommitID: second.ID,
	})
	if err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if rollback.CommitNo != 3 || rollback.ParentCommitID != second.ID || rollback.ContentMarkdown != head.ContentMarkdown {
		t.Fatalf("rollback mismatch: %#v", rollback)
	}
	afterRollback, err := svc.HeadDocument(ctx, actorFor(owner), created.ID)
	if err != nil {
		t.Fatalf("head after rollback: %v", err)
	}
	if afterRollback.ID != rollback.ID || afterRollback.ContentMarkdown != head.ContentMarkdown {
		t.Fatalf("head after rollback mismatch: %#v", afterRollback)
	}
}

func TestProjectServiceFilesMembersAndMetadata(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	owner := createProjectTestUser(t, db, "files-owner@example.com")
	viewer := createProjectTestUser(t, db, "files-viewer@example.com")
	stranger := createProjectTestUser(t, db, "files-stranger@example.com")
	svc := project.Service{DB: db, StorageDir: cfg.StorageDir}

	created, err := svc.CreateProject(ctx, actorFor(owner), project.CreateProjectInput{
		Name:            "Files Metadata",
		Description:     "files and members",
		InitialMarkdown: "# Files\n",
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	projects, err := svc.ListProjects(ctx, actorFor(owner), 10, nil)
	if err != nil {
		t.Fatalf("list projects: %v", err)
	}
	if len(projects) != 1 || projects[0].ID != created.ID || projects[0].MyAccessLevel != "owner" {
		t.Fatalf("list projects mismatch: %#v", projects)
	}
	if _, err := svc.ListProjects(ctx, actorWithoutProjectPermissions(owner), 10, nil); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("list projects without permissions error=%v, want ErrForbidden", err)
	}
	if err := svc.CheckCanUpload(ctx, actorFor(owner), created.ID); err != nil {
		t.Fatalf("owner check can upload: %v", err)
	}

	payload := "sample payload\nline two\n"
	uploaded, err := svc.UploadFile(ctx, actorFor(owner), created.ID, `..\raw report?.txt`, "text/plain", strings.NewReader(payload))
	if err != nil {
		t.Fatalf("upload file: %v", err)
	}
	if uploaded.OriginalName != `..\raw report?.txt` ||
		!strings.HasPrefix(uploaded.StoredName, uploaded.ID+"-") ||
		!strings.HasSuffix(uploaded.StoredName, "raw_report_.txt") ||
		uploaded.RelativePath != projectstore.FileRelativePath(uploaded.StoredName) ||
		uploaded.SizeBytes != int64(len(payload)) ||
		uploaded.SHA256 != sha256Hex(payload) ||
		uploaded.UploaderSubjectID != actorFor(owner).SubjectID {
		t.Fatalf("uploaded file mismatch: %#v", uploaded)
	}
	storedBytes, err := os.ReadFile(projectstore.FilePath(cfg.StorageDir, created.StorageKey, uploaded.StoredName))
	if err != nil {
		t.Fatalf("read stored upload: %v", err)
	}
	if string(storedBytes) != payload {
		t.Fatalf("stored upload=%q, want original payload", string(storedBytes))
	}
	files, err := svc.ListFiles(ctx, actorFor(owner), created.ID, 0, nil)
	if err != nil {
		t.Fatalf("list files: %v", err)
	}
	if len(files) != 1 || files[0] != uploaded {
		t.Fatalf("list files mismatch: %#v", files)
	}
	gotProject, gotFile, err := svc.File(ctx, actorFor(owner), created.ID, uploaded.ID)
	if err != nil {
		t.Fatalf("file by id: %v", err)
	}
	if gotProject.ID != created.ID || gotFile != uploaded {
		t.Fatalf("file lookup got project=%#v file=%#v", gotProject, gotFile)
	}
	if _, _, err := svc.File(ctx, actorFor(owner), created.ID, "fil_missing"); !isProjectHTTPError(err, http.StatusNotFound, "file not found") {
		t.Fatalf("missing file error=%v, want not found", err)
	}

	members, err := svc.ListMembers(ctx, actorFor(owner), created.ID)
	if err != nil {
		t.Fatalf("list members before share: %v", err)
	}
	if len(members) != 0 {
		t.Fatalf("members before share=%#v, want empty", members)
	}
	if err := svc.UpsertMember(ctx, actorFor(owner), created.ID, project.MemberInput{
		UserID:      viewer.ID,
		AccessLevel: "owner",
	}); !isProjectHTTPError(err, http.StatusBadRequest, "access_level must be viewer or editor") {
		t.Fatalf("invalid member access error=%v, want bad request", err)
	}
	if err := svc.UpsertMember(ctx, actorFor(owner), created.ID, project.MemberInput{
		UserID:      viewer.ID,
		AccessLevel: "viewer",
	}); err != nil {
		t.Fatalf("share viewer: %v", err)
	}
	members, err = svc.ListMembers(ctx, actorFor(owner), created.ID)
	if err != nil {
		t.Fatalf("list members after share: %v", err)
	}
	if len(members) != 1 || members[0].UserID != viewer.ID || members[0].AccessLevel != "viewer" ||
		members[0].GrantedBySubjectID != actorFor(owner).SubjectID {
		t.Fatalf("members after share mismatch: %#v", members)
	}
	if err := svc.CheckCanUpload(ctx, actorFor(viewer), created.ID); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("viewer upload check error=%v, want ErrForbidden", err)
	}
	viewerFiles, err := svc.ListFiles(ctx, actorFor(viewer), created.ID, 10, nil)
	if err != nil {
		t.Fatalf("viewer list files: %v", err)
	}
	if len(viewerFiles) != 1 || viewerFiles[0].ID != uploaded.ID {
		t.Fatalf("viewer files mismatch: %#v", viewerFiles)
	}
	if _, _, err := svc.File(ctx, actorFor(viewer), created.ID, uploaded.ID); err != nil {
		t.Fatalf("viewer file by id: %v", err)
	}
	if err := svc.RevokeMember(ctx, actorFor(owner), created.ID, actorFor(viewer).SubjectID); err != nil {
		t.Fatalf("revoke member: %v", err)
	}
	members, err = svc.ListMembers(ctx, actorFor(owner), created.ID)
	if err != nil {
		t.Fatalf("list members after revoke: %v", err)
	}
	if len(members) != 0 {
		t.Fatalf("members after revoke=%#v, want empty", members)
	}
	if _, err := svc.Project(ctx, actorFor(viewer), created.ID); !isHTTPNotFound(err) {
		t.Fatalf("viewer project after revoke error=%v, want not found", err)
	}

	if err := svc.SetProjectColor(ctx, actorFor(owner), created.ID, "teal"); err != nil {
		t.Fatalf("set color: %v", err)
	}
	colored, err := svc.Project(ctx, actorFor(owner), created.ID)
	if err != nil {
		t.Fatalf("project after color: %v", err)
	}
	if colored.Color != "teal" {
		t.Fatalf("project color=%q, want teal", colored.Color)
	}
	if err := svc.SetProjectColor(ctx, actorFor(owner), created.ID, "ultraviolet"); !isProjectHTTPError(err, http.StatusBadRequest, "invalid color") {
		t.Fatalf("invalid color error=%v, want bad request", err)
	}
	if err := svc.SetProjectColor(ctx, actorFor(stranger), created.ID, "blue"); !isHTTPNotFound(err) {
		t.Fatalf("stranger set color error=%v, want project not found", err)
	}
	if err := svc.SetProjectStatus(ctx, actorFor(owner), created.ID, "archived"); err != nil {
		t.Fatalf("archive project: %v", err)
	}
	archived, err := svc.Project(ctx, actorFor(owner), created.ID)
	if err != nil {
		t.Fatalf("project after archive: %v", err)
	}
	if archived.Status != "archived" {
		t.Fatalf("archived project status=%q, want archived", archived.Status)
	}
	if err := svc.SetProjectStatus(ctx, actorFor(owner), created.ID, "deleted"); !isProjectHTTPError(err, http.StatusBadRequest, "status must be 'active' or 'archived'") {
		t.Fatalf("invalid status error=%v, want bad request", err)
	}
	if err := svc.SetProjectStatus(ctx, actorFor(owner), created.ID, "active"); err != nil {
		t.Fatalf("unarchive project: %v", err)
	}
}

func TestProjectServiceRejectsCreateAndMetadataPermissionEdges(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	owner := createProjectTestUser(t, db, "metadata-owner@example.com")
	editor := createProjectTestUser(t, db, "metadata-editor@example.com")
	successor := createProjectTestUser(t, db, "metadata-successor@example.com")
	disabled := createProjectTestUser(t, db, "metadata-disabled@example.com")
	if err := db.UpdateUserStatus(ctx, disabled.ID, "disabled"); err != nil {
		t.Fatalf("disable transfer target: %v", err)
	}
	svc := project.Service{DB: db, StorageDir: cfg.StorageDir}

	if _, err := svc.CreateProject(ctx, actorFor(owner), project.CreateProjectInput{Name: "   "}); !isProjectHTTPError(err, http.StatusBadRequest, "project name required") {
		t.Fatalf("blank project name error=%v, want bad request", err)
	}
	if _, err := svc.CreateProject(ctx, actorWithoutProjectPermissions(owner), project.CreateProjectInput{Name: "No Permission"}); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("create without permission error=%v, want ErrForbidden", err)
	}
	storageFile := filepath.Join(t.TempDir(), "storage-is-file")
	if err := os.WriteFile(storageFile, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("write storage file: %v", err)
	}
	if _, err := (project.Service{DB: db, StorageDir: storageFile}).CreateProject(ctx, actorFor(owner), project.CreateProjectInput{Name: "Bad Storage"}); err == nil {
		t.Fatal("CreateProject with file storage root error=nil, want filesystem error")
	}

	created, err := svc.CreateProject(ctx, actorFor(owner), project.CreateProjectInput{
		Name:            "Metadata Permission",
		InitialMarkdown: "# Metadata\n",
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	if err := svc.UpsertMember(ctx, actorFor(owner), created.ID, project.MemberInput{
		UserID:      editor.ID,
		AccessLevel: "editor",
	}); err != nil {
		t.Fatalf("share editor: %v", err)
	}
	if err := svc.SetProjectStatus(ctx, actorFor(editor), created.ID, "archived"); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("editor archive error=%v, want ErrForbidden", err)
	}
	if err := svc.SetProjectColor(ctx, actorFor(editor), created.ID, "blue"); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("editor color error=%v, want ErrForbidden", err)
	}
	if err := svc.TransferOwner(ctx, actorFor(editor), created.ID, successor.ID, false); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("editor transfer error=%v, want ErrForbidden", err)
	}
	if err := svc.TransferOwner(ctx, actorFor(owner), created.ID, disabled.ID, false); !isProjectHTTPError(err, http.StatusBadRequest, "new owner account is not active") {
		t.Fatalf("disabled transfer target error=%v, want inactive target", err)
	}

	projectRoot := projectstore.ProjectRoot(cfg.StorageDir, created.StorageKey)
	if err := os.RemoveAll(projectRoot); err != nil {
		t.Fatalf("remove project root: %v", err)
	}
	if err := os.WriteFile(projectRoot, []byte("blocks sqlite parent"), 0o644); err != nil {
		t.Fatalf("write blocking project root file: %v", err)
	}
	if _, err := svc.HeadDocument(ctx, actorFor(owner), created.ID); err == nil {
		t.Fatal("HeadDocument with blocked project root error=nil, want project store open failure")
	}
	if _, err := svc.Draft(ctx, actorFor(owner), created.ID); err == nil {
		t.Fatal("Draft with blocked project root error=nil, want project store open failure")
	}
	if err := svc.DiscardDraft(ctx, actorFor(owner), created.ID); err == nil {
		t.Fatal("DiscardDraft with blocked project root error=nil, want project store open failure")
	}
	if _, err := svc.SaveDraft(ctx, actorFor(owner), created.ID, project.CommitInput{BaseCommitID: created.HeadCommitID}); err == nil {
		t.Fatal("SaveDraft with blocked project root error=nil, want project store open failure")
	}
	if _, err := svc.Commit(ctx, actorFor(owner), created.ID, project.CommitInput{BaseCommitID: created.HeadCommitID}); err == nil {
		t.Fatal("Commit with blocked project root error=nil, want project store open failure")
	}
	if _, err := svc.ListCommits(ctx, actorFor(owner), created.ID, 10, nil); err == nil {
		t.Fatal("ListCommits with blocked project root error=nil, want project store open failure")
	}
	if _, err := svc.Diff(ctx, actorFor(owner), created.ID, created.HeadCommitID, ""); err == nil {
		t.Fatal("Diff with blocked project root error=nil, want project store open failure")
	}
	if _, err := svc.Rollback(ctx, actorFor(owner), created.ID, created.HeadCommitID, project.CommitInput{BaseCommitID: created.HeadCommitID}); err == nil {
		t.Fatal("Rollback with blocked project root error=nil, want project store open failure")
	}
}

func TestProjectServiceUploadFileCleansPartialWritesOnReaderAndSQLiteFailures(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	owner := createProjectTestUser(t, db, "upload-edge-owner@example.com")
	svc := project.Service{DB: db, StorageDir: cfg.StorageDir}
	created, err := svc.CreateProject(ctx, actorFor(owner), project.CreateProjectInput{
		Name:            "Upload Edge Cleanup",
		InitialMarkdown: "# Upload Edge\n",
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	readErr := errors.New("reader failed")
	if _, err := svc.UploadFile(ctx, actorFor(owner), created.ID, "broken.txt", "text/plain", failingReader{err: readErr}); !errors.Is(err, readErr) {
		t.Fatalf("reader upload error=%v, want reader failure", err)
	}
	filesRoot := projectstore.FilesDir(cfg.StorageDir, created.StorageKey)
	assertDirEntries(t, filesRoot, nil)

	fallback, err := svc.UploadFile(ctx, actorFor(owner), created.ID, "...", "application/octet-stream", strings.NewReader("fallback name"))
	if err != nil {
		t.Fatalf("upload fallback name: %v", err)
	}
	if !strings.HasSuffix(fallback.StoredName, "-upload.bin") || fallback.OriginalName != "..." {
		t.Fatalf("fallback stored name mismatch: %#v", fallback)
	}
	before := entryNames(mustReadDir(t, filesRoot))

	sqlitePath := projectstore.SQLitePath(cfg.StorageDir, created.StorageKey)
	if err := os.Remove(sqlitePath); err != nil {
		t.Fatalf("remove project sqlite: %v", err)
	}
	if err := os.Mkdir(sqlitePath, 0o755); err != nil {
		t.Fatalf("replace project sqlite with directory: %v", err)
	}
	if _, err := svc.UploadFile(ctx, actorFor(owner), created.ID, "orphan.txt", "text/plain", strings.NewReader("must be removed")); err == nil {
		t.Fatal("UploadFile with sqlite directory error=nil, want store open failure")
	}
	after := entryNames(mustReadDir(t, filesRoot))
	if strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Fatalf("files after sqlite failure=%#v, want unchanged %#v", after, before)
	}
}

func TestProjectServiceSearchFiltersVisibilityAndReindexes(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	owner := createProjectTestUser(t, db, "search-owner@example.com")
	stranger := createProjectTestUser(t, db, "search-stranger@example.com")

	indexed, err := search.Open(filepath.Join(t.TempDir(), "indexed.bleve"))
	if err != nil {
		t.Fatalf("open indexed search: %v", err)
	}
	defer indexed.Close()
	svc := project.Service{DB: db, StorageDir: cfg.StorageDir, SearchIndex: indexed}
	created, err := svc.CreateProject(ctx, actorFor(owner), project.CreateProjectInput{
		Name:            "Spectral Assay",
		Description:     "searchable",
		InitialMarkdown: "# Spectral Assay\nprivate peptide sample\n",
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	empty, err := svc.Search(ctx, actorFor(owner), "   ")
	if err != nil {
		t.Fatalf("empty search: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("empty search results=%#v, want empty", empty)
	}
	ownerResults, err := svc.Search(ctx, actorFor(owner), "peptide")
	if err != nil {
		t.Fatalf("owner search: %v", err)
	}
	if len(ownerResults) != 1 || ownerResults[0].ProjectID != created.ID || ownerResults[0].ProjectName != created.Name {
		t.Fatalf("owner search mismatch: %#v", ownerResults)
	}
	strangerResults, err := svc.Search(ctx, actorFor(stranger), "peptide")
	if err != nil {
		t.Fatalf("stranger search: %v", err)
	}
	if len(strangerResults) != 0 {
		t.Fatalf("stranger search results=%#v, want visibility-filtered empty", strangerResults)
	}
	noIndexSvc := project.Service{DB: db, StorageDir: cfg.StorageDir}
	noIndexResults, err := noIndexSvc.Search(ctx, actorFor(owner), "peptide")
	if err != nil {
		t.Fatalf("search without index: %v", err)
	}
	if len(noIndexResults) != 0 {
		t.Fatalf("search without index results=%#v, want empty", noIndexResults)
	}
	if _, err := svc.Search(ctx, actorWithoutProjectPermissions(owner), "peptide"); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("search without permissions error=%v, want ErrForbidden", err)
	}

	reindex, err := search.Open(filepath.Join(t.TempDir(), "reindex.bleve"))
	if err != nil {
		t.Fatalf("open empty search index: %v", err)
	}
	defer reindex.Close()
	reindexSvc := project.Service{DB: db, StorageDir: cfg.StorageDir, SearchIndex: reindex}
	reindexedResults, err := reindexSvc.Search(ctx, actorFor(owner), "peptide")
	if err != nil {
		t.Fatalf("search through empty index reindex: %v", err)
	}
	if len(reindexedResults) != 1 || reindexedResults[0].ProjectID != created.ID {
		t.Fatalf("reindexed search mismatch: %#v", reindexedResults)
	}
}

func TestProjectServiceSearchRecordsReindexFailuresAndPropagatesIndexErrors(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	owner := createProjectTestUser(t, db, "search-error-owner@example.com")
	closedIndex, err := search.Open(filepath.Join(t.TempDir(), "closed-index.bleve"))
	if err != nil {
		t.Fatalf("open closed search index: %v", err)
	}
	svc := project.Service{DB: db, StorageDir: cfg.StorageDir, SearchIndex: closedIndex}
	if err := closedIndex.Close(); err != nil {
		t.Fatalf("close search index: %v", err)
	}
	if _, err := svc.CreateProject(ctx, actorFor(owner), project.CreateProjectInput{
		Name:            "Closed Index",
		InitialMarkdown: "# Closed Index\n",
	}); err != nil {
		t.Fatalf("create with closed search index should still succeed: %v", err)
	}
	assertTableCountProjectService(t, db, "search_reindex_jobs", 1)
	if _, err := svc.Search(ctx, actorFor(owner), "closed"); err == nil {
		t.Fatal("Search with closed search index error=nil, want index error")
	}

	reindex, err := search.Open(filepath.Join(t.TempDir(), "reindex-errors.bleve"))
	if err != nil {
		t.Fatalf("open reindex search index: %v", err)
	}
	defer reindex.Close()
	createWithoutIndex := project.Service{DB: db, StorageDir: cfg.StorageDir}
	broken, err := createWithoutIndex.CreateProject(ctx, actorFor(owner), project.CreateProjectInput{
		Name:            "Broken Reindex",
		InitialMarkdown: "# Broken Reindex\nmissing-head-token\n",
	})
	if err != nil {
		t.Fatalf("create broken reindex project: %v", err)
	}
	svc = project.Service{DB: db, StorageDir: cfg.StorageDir, SearchIndex: reindex}
	if err := os.RemoveAll(projectstore.ProjectRoot(cfg.StorageDir, broken.StorageKey)); err != nil {
		t.Fatalf("remove project root before reindex: %v", err)
	}
	if err := os.WriteFile(projectstore.ProjectRoot(cfg.StorageDir, broken.StorageKey), []byte("blocks sqlite"), 0o644); err != nil {
		t.Fatalf("write blocking project root: %v", err)
	}
	results, err := svc.Search(ctx, actorFor(owner), "missing-head-token")
	if err != nil {
		t.Fatalf("search with reindex open failure: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("search results with failed reindex=%#v, want none", results)
	}
	assertTableCountProjectService(t, db, "search_reindex_jobs", 3)
}

func TestProjectServiceAdminAnyPermissionsAndDefaultDocument(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	admin, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "project-admin@example.com",
		Password:    "Admin123!",
		DisplayName: "Project Admin",
	})
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	owner := createProjectTestUser(t, db, "admin-any-owner@example.com")
	viewer := createProjectTestUser(t, db, "admin-any-viewer@example.com")
	index, err := search.Open(filepath.Join(t.TempDir(), "admin-any.bleve"))
	if err != nil {
		t.Fatalf("open search index: %v", err)
	}
	defer index.Close()
	svc := project.Service{DB: db, StorageDir: cfg.StorageDir, SearchIndex: index}

	if _, err := svc.CreateProject(ctx, actorFor(*admin), project.CreateProjectInput{Name: "Admin Should Not Create"}); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("admin create project error=%v, want ErrForbidden", err)
	}
	created, err := svc.CreateProject(ctx, actorFor(owner), project.CreateProjectInput{
		Name:        "Default Document",
		Description: "admin any",
	})
	if err != nil {
		t.Fatalf("owner create project: %v", err)
	}
	head, err := svc.HeadDocument(ctx, actorFor(*admin), created.ID)
	if err != nil {
		t.Fatalf("admin head document: %v", err)
	}
	if head.ContentMarkdown != "# Default Document\n" {
		t.Fatalf("default document=%q", head.ContentMarkdown)
	}
	adminView, err := svc.Project(ctx, actorFor(*admin), created.ID)
	if err != nil {
		t.Fatalf("admin project: %v", err)
	}
	if adminView.MyAccessLevel != "admin" {
		t.Fatalf("admin access level=%q", adminView.MyAccessLevel)
	}
	if err := svc.SetProjectColor(ctx, actorFor(*admin), created.ID, "indigo"); err != nil {
		t.Fatalf("admin set color: %v", err)
	}
	if err := svc.SetProjectStatus(ctx, actorFor(*admin), created.ID, "archived"); err != nil {
		t.Fatalf("admin archive project: %v", err)
	}
	if err := svc.SetProjectStatus(ctx, actorFor(*admin), created.ID, "active"); err != nil {
		t.Fatalf("admin unarchive project: %v", err)
	}
	if err := svc.UpsertMember(ctx, actorFor(*admin), created.ID, project.MemberInput{
		UserID:      viewer.ID,
		AccessLevel: "editor",
	}); err != nil {
		t.Fatalf("admin upsert member: %v", err)
	}
	members, err := svc.ListMembers(ctx, actorFor(*admin), created.ID)
	if err != nil {
		t.Fatalf("admin list members: %v", err)
	}
	if len(members) != 1 || members[0].UserID != viewer.ID {
		t.Fatalf("admin members mismatch: %#v", members)
	}
	file, err := svc.UploadFile(ctx, actorFor(*admin), created.ID, "admin.txt", "text/plain", strings.NewReader("admin file"))
	if err != nil {
		t.Fatalf("admin upload file: %v", err)
	}
	if _, _, err := svc.File(ctx, actorFor(*admin), created.ID, file.ID); err != nil {
		t.Fatalf("admin read file: %v", err)
	}
	adminDraft, err := svc.SaveDraft(ctx, actorFor(*admin), created.ID, project.CommitInput{
		BaseCommitID:    head.ID,
		ContentMarkdown: "# Admin Edit\nadmin-search-token\n",
	})
	if err != nil {
		t.Fatalf("admin save draft: %v", err)
	}
	if !adminDraft.Dirty {
		t.Fatalf("admin draft mismatch: %#v", adminDraft)
	}
	commit, err := svc.Commit(ctx, actorFor(*admin), created.ID, project.CommitInput{
		BaseCommitID:    head.ID,
		ContentMarkdown: "# Admin Edit\nadmin-search-token\n",
	})
	if err != nil {
		t.Fatalf("admin commit: %v", err)
	}
	results, err := svc.Search(ctx, actorFor(*admin), "admin-search-token")
	if err != nil {
		t.Fatalf("admin search: %v", err)
	}
	if len(results) != 1 || results[0].ProjectID != created.ID {
		t.Fatalf("admin search results mismatch: %#v", results)
	}
	rollback, err := svc.Rollback(ctx, actorFor(*admin), created.ID, head.ID, project.CommitInput{
		BaseCommitID: commit.ID,
	})
	if err != nil {
		t.Fatalf("admin rollback: %v", err)
	}
	if rollback.ContentMarkdown != head.ContentMarkdown {
		t.Fatalf("admin rollback mismatch: %#v", rollback)
	}
	if err := svc.TransferOwner(ctx, actorFor(*admin), created.ID, admin.ID, false); err != nil {
		t.Fatalf("admin transfer to self: %v", err)
	}
	transferred, err := svc.Project(ctx, actorFor(*admin), created.ID)
	if err != nil {
		t.Fatalf("admin project after transfer: %v", err)
	}
	if transferred.OwnerUserID != admin.ID || transferred.MyAccessLevel != "admin" {
		t.Fatalf("admin transfer mismatch: %#v", transferred)
	}
}

func TestCreateProjectCleansStorageWhenPostgresCreateFails(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	owner := createProjectTestUser(t, db, "create-cleanup-owner@example.com")
	db.Close()

	svc := project.Service{DB: db, StorageDir: cfg.StorageDir}
	_, err := svc.CreateProject(ctx, actorFor(owner), project.CreateProjectInput{
		Name:            "Will Roll Back",
		Description:     "db is closed before postgres create",
		InitialMarkdown: "# Cleanup\n",
	})
	if err == nil {
		t.Fatal("CreateProject error=nil, want postgres create failure")
	}

	projectRoot := projectstore.ProjectsRoot(cfg.StorageDir)
	entries, readErr := os.ReadDir(projectRoot)
	if os.IsNotExist(readErr) {
		return
	}
	if readErr != nil {
		t.Fatalf("read project root after failed create: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("project storage entries after failed create=%v, want empty", entryNames(entries))
	}
}

func TestUploadFileRollsBackSQLiteAndDiskWhenPostgresCountFails(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	owner := createProjectTestUser(t, db, "upload-cleanup-owner@example.com")
	svc := project.Service{DB: db, StorageDir: cfg.StorageDir}
	created, err := svc.CreateProject(ctx, actorFor(owner), project.CreateProjectInput{
		Name:            "Upload Cleanup",
		Description:     "cleanup test",
		InitialMarkdown: "# Upload Cleanup\n",
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}

	reader := &closeOnEOFReader{
		reader: strings.NewReader("payload that reaches sqlite before postgres fails"),
		close:  db.Close,
	}
	_, err = svc.UploadFile(ctx, actorFor(owner), created.ID, "report.txt", "text/plain", reader)
	if err == nil {
		t.Fatal("UploadFile error=nil, want postgres count failure")
	}

	filesRoot := projectstore.FilesDir(cfg.StorageDir, created.StorageKey)
	entries, readErr := os.ReadDir(filesRoot)
	if readErr != nil {
		t.Fatalf("read files root after failed upload: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("file entries after failed upload=%v, want empty", entryNames(entries))
	}

	store, err := projectstore.Open(projectstore.SQLitePath(cfg.StorageDir, created.StorageKey))
	if err != nil {
		t.Fatalf("open project sqlite after failed upload: %v", err)
	}
	defer store.Close()
	files, err := store.ListFiles(ctx, 10, nil)
	if err != nil {
		t.Fatalf("list sqlite files after failed upload: %v", err)
	}
	if len(files) != 0 {
		t.Fatalf("sqlite files after failed upload=%#v, want empty", files)
	}
}

type closeOnEOFReader struct {
	reader *strings.Reader
	close  func()
	closed bool
}

func (r *closeOnEOFReader) Read(p []byte) (int, error) {
	n, err := r.reader.Read(p)
	if errors.Is(err, io.EOF) && !r.closed {
		r.closed = true
		r.close()
	}
	return n, err
}

type failingReader struct {
	err error
}

func (r failingReader) Read([]byte) (int, error) {
	return 0, r.err
}

func mustReadDir(t *testing.T, path string) []os.DirEntry {
	t.Helper()
	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatalf("read dir %s: %v", path, err)
	}
	return entries
}

func assertDirEntries(t *testing.T, path string, want []string) {
	t.Helper()
	got := entryNames(mustReadDir(t, path))
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("dir %s entries=%#v, want %#v", path, got, want)
	}
}

func assertTableCountProjectService(t *testing.T, db *database.DB, table string, want int) {
	t.Helper()
	var count int
	if err := db.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM `+table).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	if count != want {
		t.Fatalf("%s count=%d, want %d", table, count, want)
	}
}

func entryNames(entries []os.DirEntry) []string {
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func createProjectTestUser(t *testing.T, db *database.DB, email string) database.User {
	t.Helper()
	user, err := db.CreateUser(context.Background(), database.CreateUserInput{
		Email:       email,
		Password:    "Password123!",
		DisplayName: email,
		RoleID:      database.RoleProjectLeader,
	})
	if err != nil {
		t.Fatalf("create project test user %s: %v", email, err)
	}
	return *user
}

func actorFor(user database.User) permission.Actor {
	return permission.NewActor(user.ID, user.Permissions)
}

func actorWithoutProjectPermissions(user database.User) permission.Actor {
	return permission.Actor{
		UserID:      user.ID,
		SubjectID:   "user:" + user.ID,
		Permissions: map[string]bool{},
	}
}

func isHTTPNotFound(err error) bool {
	return isProjectHTTPError(err, http.StatusNotFound, "project not found")
}

func isProjectHTTPError(err error, status int, detail string) bool {
	var httpErr util.HTTPError
	return errors.As(err, &httpErr) && httpErr.Status == status && httpErr.Detail == detail
}

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
