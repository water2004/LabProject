package database_test

import (
	"context"
	"testing"

	"labproject/backend/internal/database"
	"labproject/backend/internal/testutil"
)

func TestProjectsListVisibilityMembersCountsAndEventsExactly(t *testing.T) {
	ctx := context.Background()
	db, _ := testutil.NewTestDB(t)

	admin := mustCreateUser(t, db, "admin@example.com", database.RoleAdmin)
	owner := mustCreateUser(t, db, "owner@example.com", database.RoleProjectLeader)
	viewer := mustCreateUser(t, db, "viewer@example.com", database.RoleProjectLeader)
	other := mustCreateUser(t, db, "other@example.com", database.RoleProjectLeader)

	ownerProject := database.Project{
		ID:             "prj_owner",
		Name:           "Owner Project",
		Description:    "owned",
		OwnerUserID:    owner.ID,
		OwnerSubjectID: "user:" + owner.ID,
		Status:         "active",
		StorageKey:     "prj_owner",
		HeadCommitID:   "cmt_owner",
		HeadCommitNo:   1,
		CreatedAt:      100,
		UpdatedAt:      100,
	}
	otherProject := database.Project{
		ID:             "prj_other",
		Name:           "Other Project",
		Description:    "not shared",
		OwnerUserID:    other.ID,
		OwnerSubjectID: "user:" + other.ID,
		Status:         "active",
		StorageKey:     "prj_other",
		HeadCommitID:   "cmt_other",
		HeadCommitNo:   1,
		CreatedAt:      200,
		UpdatedAt:      200,
	}
	if err := db.CreateProject(ctx, ownerProject); err != nil {
		t.Fatalf("create owner project: %v", err)
	}
	if err := db.CreateProject(ctx, otherProject); err != nil {
		t.Fatalf("create other project: %v", err)
	}

	ownerVisible, err := db.ListVisibleProjects(ctx, owner.ID, "user:"+owner.ID, false, 100, nil)
	if err != nil {
		t.Fatalf("list owner visible projects: %v", err)
	}
	if len(ownerVisible) != 1 || ownerVisible[0].ID != ownerProject.ID || ownerVisible[0].MyAccessLevel != "owner" {
		t.Fatalf("owner visible projects mismatch: %#v", ownerVisible)
	}
	viewerVisible, err := db.ListVisibleProjects(ctx, viewer.ID, "user:"+viewer.ID, false, 100, nil)
	if err != nil {
		t.Fatalf("list viewer visible projects before share: %v", err)
	}
	if len(viewerVisible) != 0 {
		t.Fatalf("viewer should not see projects before share, got %#v", viewerVisible)
	}
	adminVisible, err := db.ListVisibleProjects(ctx, admin.ID, "user:"+admin.ID, true, 100, nil)
	if err != nil {
		t.Fatalf("list admin visible projects: %v", err)
	}
	if len(adminVisible) != 2 || adminVisible[0].OwnerDisplayName == "" || adminVisible[0].MyAccessLevel != "admin" || adminVisible[1].MyAccessLevel != "admin" {
		t.Fatalf("admin visible projects mismatch: %#v", adminVisible)
	}
	adminFirstPage, err := db.ListVisibleProjects(ctx, admin.ID, "user:"+admin.ID, true, 1, nil)
	if err != nil {
		t.Fatalf("list admin first page: %v", err)
	}
	if len(adminFirstPage) != 1 || adminFirstPage[0].ID != otherProject.ID {
		t.Fatalf("admin first page=%#v, want newest other project", adminFirstPage)
	}
	adminSecondPage, err := db.ListVisibleProjects(ctx, admin.ID, "user:"+admin.ID, true, 1, &database.ProjectCursor{
		UpdatedAt: adminFirstPage[0].UpdatedAt,
		ID:        adminFirstPage[0].ID,
	})
	if err != nil {
		t.Fatalf("list admin second page: %v", err)
	}
	if len(adminSecondPage) != 1 || adminSecondPage[0].ID != ownerProject.ID {
		t.Fatalf("admin second page=%#v, want owner project", adminSecondPage)
	}

	if err := db.UpsertMember(ctx, ownerProject.ID, viewer.ID, "viewer", "user:"+owner.ID); err != nil {
		t.Fatalf("share project: %v", err)
	}
	member, err := db.MemberForSubject(ctx, ownerProject.ID, "user:"+viewer.ID)
	if err != nil {
		t.Fatalf("member for subject: %v", err)
	}
	if member == nil || member.AccessLevel != "viewer" || member.UserID != viewer.ID || member.GrantedBySubjectID != "user:"+owner.ID {
		t.Fatalf("member mismatch: %#v", member)
	}
	viewerVisible, err = db.ListVisibleProjects(ctx, viewer.ID, "user:"+viewer.ID, false, 100, nil)
	if err != nil {
		t.Fatalf("list viewer visible after share: %v", err)
	}
	if len(viewerVisible) != 1 || viewerVisible[0].ID != ownerProject.ID || viewerVisible[0].MyAccessLevel != "viewer" {
		t.Fatalf("viewer visible after share mismatch: %#v", viewerVisible)
	}
	project, err := db.ProjectByID(ctx, ownerProject.ID)
	if err != nil {
		t.Fatalf("project by id after share: %v", err)
	}
	if project == nil || project.MemberCount != 1 {
		t.Fatalf("member count after share mismatch: %#v", project)
	}

	if err := db.UpsertMember(ctx, ownerProject.ID, viewer.ID, "editor", "user:"+owner.ID); err != nil {
		t.Fatalf("update member access: %v", err)
	}
	members, err := db.ListMembers(ctx, ownerProject.ID)
	if err != nil {
		t.Fatalf("list members: %v", err)
	}
	if len(members) != 1 || members[0].AccessLevel != "editor" || members[0].DisplayName != viewer.DisplayName || members[0].GrantedByDisplayName != owner.DisplayName {
		t.Fatalf("members after update mismatch: %#v", members)
	}

	if err := db.RevokeMember(ctx, ownerProject.ID, "user:"+viewer.ID); err != nil {
		t.Fatalf("revoke member: %v", err)
	}
	if member, err := db.MemberForSubject(ctx, ownerProject.ID, "user:"+viewer.ID); err != nil || member != nil {
		t.Fatalf("revoked member got=%#v err=%v, want nil", member, err)
	}
	project, err = db.ProjectByID(ctx, ownerProject.ID)
	if err != nil {
		t.Fatalf("project by id after revoke: %v", err)
	}
	if project == nil || project.MemberCount != 0 {
		t.Fatalf("member count after revoke mismatch: %#v", project)
	}

	if err := db.IncrementFileCount(ctx, ownerProject.ID); err != nil {
		t.Fatalf("increment file count: %v", err)
	}
	if err := db.UpdateProjectHead(ctx, ownerProject.ID, "cmt_2", 2); err != nil {
		t.Fatalf("update project head: %v", err)
	}
	project, err = db.ProjectByID(ctx, ownerProject.ID)
	if err != nil {
		t.Fatalf("project by id after updates: %v", err)
	}
	if project == nil || project.FileCount != 1 || project.HeadCommitID != "cmt_2" || project.HeadCommitNo != 2 {
		t.Fatalf("project counters/head mismatch: %#v", project)
	}

	if err := db.AddSearchReindexJob(ctx, ownerProject.ID, "test_reason", "needs reindex"); err != nil {
		t.Fatalf("add search job: %v", err)
	}
	if err := db.AddAudit(ctx, ownerProject.ID, "user:"+owner.ID, owner.ID, "project.test", "target_1", "detail"); err != nil {
		t.Fatalf("add audit: %v", err)
	}
	assertTableCount(t, db, "search_reindex_jobs", 1)
	assertTableCount(t, db, "project_audit_logs", 1)
}

func TestProjectsImportMetadataStatusTransferAndAllVisibleContracts(t *testing.T) {
	ctx := context.Background()
	db, _ := testutil.NewTestDB(t)

	admin := mustCreateUser(t, db, "import-admin@example.com", database.RoleAdmin)
	owner := mustCreateUser(t, db, "import-owner@example.com", database.RoleProjectLeader)
	successor := mustCreateUser(t, db, "import-successor@example.com", database.RoleProjectLeader)
	viewer := mustCreateUser(t, db, "import-viewer@example.com", database.RoleProjectLeader)

	imported := []database.Project{
		{
			ID:             "prj_import_one",
			Name:           "Imported One",
			Description:    "first import",
			OwnerUserID:    owner.ID,
			OwnerSubjectID: "user:" + owner.ID,
			Status:         "active",
			Color:          "teal",
			StorageKey:     "prj_import_one",
			HeadCommitID:   "cmt_one",
			HeadCommitNo:   7,
			FileCount:      2,
			MemberCount:    0,
			CreatedAt:      100,
			UpdatedAt:      300,
		},
		{
			ID:             "prj_import_two",
			Name:           "Imported Two",
			Description:    "second import",
			OwnerUserID:    successor.ID,
			OwnerSubjectID: "user:" + successor.ID,
			Status:         "active",
			StorageKey:     "prj_import_two",
			HeadCommitID:   "cmt_two",
			HeadCommitNo:   1,
			CreatedAt:      200,
			UpdatedAt:      200,
		},
	}
	if err := db.ImportProjects(ctx, imported); err != nil {
		t.Fatalf("import projects: %v", err)
	}
	got, err := db.ProjectByID(ctx, imported[0].ID)
	if err != nil {
		t.Fatalf("project by id after import: %v", err)
	}
	if got == nil || got.Name != imported[0].Name || got.StorageKey != imported[0].StorageKey ||
		got.HeadCommitNo != imported[0].HeadCommitNo || got.FileCount != imported[0].FileCount ||
		got.Color != imported[0].Color {
		t.Fatalf("imported project mismatch: %#v", got)
	}

	if err := db.UpdateProjectColor(ctx, imported[0].ID, "amber"); err != nil {
		t.Fatalf("update project color: %v", err)
	}
	got, err = db.ProjectByID(ctx, imported[0].ID)
	if err != nil {
		t.Fatalf("project by id after color: %v", err)
	}
	if got == nil || got.Color != "amber" {
		t.Fatalf("project color after update: %#v", got)
	}
	if err := db.UpdateProjectStatus(ctx, imported[0].ID, "archived"); err != nil {
		t.Fatalf("archive imported project: %v", err)
	}
	got, err = db.ProjectByID(ctx, imported[0].ID)
	if err != nil {
		t.Fatalf("project by id after archive: %v", err)
	}
	if got == nil || got.Status != "archived" {
		t.Fatalf("project status after archive: %#v", got)
	}
	if err := db.UpdateProjectStatus(ctx, imported[0].ID, "active"); err != nil {
		t.Fatalf("unarchive imported project: %v", err)
	}
	if err := db.UpdateProjectStatus(ctx, imported[0].ID, "deleted"); err == nil {
		t.Fatal("invalid project status should fail")
	}

	if err := db.UpsertMember(ctx, imported[0].ID, viewer.ID, "viewer", "user:"+owner.ID); err != nil {
		t.Fatalf("seed viewer member: %v", err)
	}
	if err := db.UpsertMember(ctx, imported[1].ID, owner.ID, "viewer", "user:"+successor.ID); err != nil {
		t.Fatalf("seed owner visibility member: %v", err)
	}
	visible, err := db.ListAllVisibleProjects(ctx, owner.ID, "user:"+owner.ID, false)
	if err != nil {
		t.Fatalf("list all visible for owner: %v", err)
	}
	if len(visible) != 2 {
		t.Fatalf("owner visible projects=%#v, want two imported projects", visible)
	}
	adminVisible, err := db.ListAllVisibleProjects(ctx, admin.ID, "user:"+admin.ID, true)
	if err != nil {
		t.Fatalf("list all visible for admin: %v", err)
	}
	if len(adminVisible) != 2 || adminVisible[0].MyAccessLevel != "admin" || adminVisible[1].MyAccessLevel != "admin" {
		t.Fatalf("admin all visible mismatch: %#v", adminVisible)
	}

	if err := db.TransferProjectOwner(ctx, imported[0].ID, successor.ID, "user:"+successor.ID,
		owner.ID, "user:"+owner.ID, "user:"+admin.ID, true); err != nil {
		t.Fatalf("transfer imported project: %v", err)
	}
	transferred, err := db.ProjectByID(ctx, imported[0].ID)
	if err != nil {
		t.Fatalf("project after transfer: %v", err)
	}
	if transferred == nil || transferred.OwnerUserID != successor.ID || transferred.OwnerSubjectID != "user:"+successor.ID ||
		transferred.MemberCount != 2 {
		t.Fatalf("transferred project mismatch: %#v", transferred)
	}
	oldOwnerMember, err := db.MemberForSubject(ctx, imported[0].ID, "user:"+owner.ID)
	if err != nil {
		t.Fatalf("old owner member after transfer: %v", err)
	}
	if oldOwnerMember == nil || oldOwnerMember.AccessLevel != "editor" || oldOwnerMember.UserID != owner.ID {
		t.Fatalf("old owner editor member mismatch: %#v", oldOwnerMember)
	}
	if err := db.UpsertMember(ctx, imported[1].ID, viewer.ID, "editor", "user:"+successor.ID); err != nil {
		t.Fatalf("seed future owner member: %v", err)
	}
	if err := db.TransferProjectOwner(ctx, imported[1].ID, viewer.ID, "user:"+viewer.ID,
		successor.ID, "user:"+successor.ID, "user:"+admin.ID, false); err != nil {
		t.Fatalf("transfer to existing member: %v", err)
	}
	transferredTwo, err := db.ProjectByID(ctx, imported[1].ID)
	if err != nil {
		t.Fatalf("second project after transfer: %v", err)
	}
	if transferredTwo == nil || transferredTwo.OwnerUserID != viewer.ID || transferredTwo.MemberCount != 1 {
		t.Fatalf("second transferred project mismatch: %#v", transferredTwo)
	}
	newOwnerMember, err := db.MemberForSubject(ctx, imported[1].ID, "user:"+viewer.ID)
	if err != nil {
		t.Fatalf("new owner member after transfer: %v", err)
	}
	if newOwnerMember != nil {
		t.Fatalf("new owner member should be revoked, got %#v", newOwnerMember)
	}
	if err := db.TransferProjectOwner(ctx, "prj_missing", viewer.ID, "user:"+viewer.ID,
		successor.ID, "user:"+successor.ID, "user:"+admin.ID, false); err == nil {
		t.Fatal("missing project transfer should fail")
	}
}

func mustCreateUser(t *testing.T, db *database.DB, email, role string) database.User {
	t.Helper()
	user, err := db.CreateUser(context.Background(), database.CreateUserInput{
		Email:       email,
		Password:    "Password123!",
		DisplayName: email[:len(email)-len("@example.com")],
		RoleID:      role,
	})
	if err != nil {
		t.Fatalf("create user %s: %v", email, err)
	}
	return *user
}

func assertTableCount(t *testing.T, db *database.DB, table string, want int) {
	t.Helper()
	var count int
	if err := db.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM `+table).Scan(&count); err != nil {
		t.Fatalf("count %s: %v", table, err)
	}
	if count != want {
		t.Fatalf("%s count=%d, want=%d", table, count, want)
	}
}
