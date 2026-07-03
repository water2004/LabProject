package project_test

import (
	"context"
	"errors"
	"testing"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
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
