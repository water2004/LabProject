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
