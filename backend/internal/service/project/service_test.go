package project_test

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/projectstore"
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

func isHTTPNotFound(err error) bool {
	var httpErr util.HTTPError
	return errors.As(err, &httpErr) && httpErr.Status == 404 && httpErr.Detail == "project not found"
}
