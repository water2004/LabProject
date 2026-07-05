package database_test

import (
	"context"
	"errors"
	"testing"

	"labproject/backend/internal/database"
	"labproject/backend/internal/testutil"
)

func TestUsersInitializeAuthenticateAndInvalidateSessionsExactly(t *testing.T) {
	ctx := context.Background()
	db, _ := testutil.NewTestDB(t)

	initialized, err := db.SystemInitialized(ctx)
	if err != nil {
		t.Fatalf("system initialized: %v", err)
	}
	if initialized {
		t.Fatal("fresh test database should not be initialized")
	}

	if _, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "bad-email",
		Password:    "Admin123!",
		DisplayName: "Admin",
	}); !errors.Is(err, database.ErrInvalidEmail) {
		t.Fatalf("invalid initial admin email error=%v, want ErrInvalidEmail", err)
	}

	admin, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "Admin@Example.com",
		Password:    "Admin123!",
		DisplayName: "Admin User",
	})
	if err != nil {
		t.Fatalf("create initial admin: %v", err)
	}
	if admin.Email != "Admin@Example.com" || admin.DisplayName != "Admin User" || admin.Status != "active" {
		t.Fatalf("admin fields mismatch: %#v", admin)
	}
	if !has(admin.Roles, database.RoleAdmin) || !has(admin.Permissions, "project.read.any") {
		t.Fatalf("admin roles/permissions mismatch: roles=%#v permissions=%#v", admin.Roles, admin.Permissions)
	}

	initialized, err = db.SystemInitialized(ctx)
	if err != nil {
		t.Fatalf("system initialized after admin: %v", err)
	}
	if !initialized {
		t.Fatal("database should be initialized after creating admin")
	}
	if _, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "second@example.com",
		Password:    "Admin123!",
		DisplayName: "Second",
	}); !errors.Is(err, database.ErrAlreadyInitialized) {
		t.Fatalf("second initial admin error=%v, want ErrAlreadyInitialized", err)
	}

	authenticated, err := db.AuthenticateUser(ctx, "admin@example.COM", "Admin123!")
	if err != nil {
		t.Fatalf("authenticate admin: %v", err)
	}
	if authenticated == nil || authenticated.ID != admin.ID {
		t.Fatalf("authenticated admin mismatch: %#v", authenticated)
	}
	badLogin, err := db.AuthenticateUser(ctx, "admin@example.com", "wrong-password")
	if err != nil {
		t.Fatalf("authenticate with bad password: %v", err)
	}
	if badLogin != nil {
		t.Fatalf("bad password should not authenticate, got %#v", badLogin)
	}

	leader, err := db.CreateUser(ctx, database.CreateUserInput{
		Email:       "leader@example.com",
		Password:    "Leader123!",
		DisplayName: "Leader User",
		RoleID:      database.RoleProjectLeader,
	})
	if err != nil {
		t.Fatalf("create leader: %v", err)
	}
	if !has(leader.Roles, database.RoleProjectLeader) || has(leader.Permissions, "project.read.any") {
		t.Fatalf("leader roles/permissions mismatch: roles=%#v permissions=%#v", leader.Roles, leader.Permissions)
	}
	if _, err := db.CreateUser(ctx, database.CreateUserInput{
		Email:       "Leader@Example.com",
		Password:    "Leader123!",
		DisplayName: "Duplicate Leader",
		RoleID:      database.RoleProjectLeader,
	}); !errors.Is(err, database.ErrDuplicateEmail) {
		t.Fatalf("duplicate normalized email error=%v, want ErrDuplicateEmail", err)
	}

	if err := db.CreateRefreshToken(ctx, leader.ID, "refresh-one", database.NowMS()+60_000); err != nil {
		t.Fatalf("create first refresh token: %v", err)
	}
	if err := db.CreateRefreshToken(ctx, leader.ID, "refresh-two", database.NowMS()+60_000); err != nil {
		t.Fatalf("create second refresh token: %v", err)
	}
	if err := db.UpdateUserStatus(ctx, leader.ID, "disabled"); err != nil {
		t.Fatalf("disable leader: %v", err)
	}
	disabled, err := db.UserByID(ctx, leader.ID)
	if err != nil {
		t.Fatalf("read disabled leader: %v", err)
	}
	if disabled == nil || disabled.Status != "disabled" {
		t.Fatalf("disabled status mismatch: %#v", disabled)
	}
	assertRefreshCount(t, db, leader.ID, 0)
	if got, err := db.AuthenticateUser(ctx, "leader@example.com", "Leader123!"); err != nil || got != nil {
		t.Fatalf("disabled user auth got=%#v err=%v, want nil user nil err", got, err)
	}

	if err := db.UpdateUserStatus(ctx, leader.ID, "active"); err != nil {
		t.Fatalf("reactivate leader: %v", err)
	}
	if err := db.CreateRefreshToken(ctx, leader.ID, "refresh-three", database.NowMS()+60_000); err != nil {
		t.Fatalf("create refresh before reset: %v", err)
	}
	if err := db.ResetUserPassword(ctx, leader.ID, "NewLeader123!"); err != nil {
		t.Fatalf("reset leader password: %v", err)
	}
	assertRefreshCount(t, db, leader.ID, 0)
	if got, err := db.AuthenticateUser(ctx, "leader@example.com", "Leader123!"); err != nil || got != nil {
		t.Fatalf("old password auth got=%#v err=%v, want nil user nil err", got, err)
	}
	if got, err := db.AuthenticateUser(ctx, "leader@example.com", "NewLeader123!"); err != nil || got == nil || got.ID != leader.ID {
		t.Fatalf("new password auth got=%#v err=%v", got, err)
	}
}

func TestUsersUpdateOwnAccountAndPasswordRotationContracts(t *testing.T) {
	ctx := context.Background()
	db, _ := testutil.NewTestDB(t)
	user, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "account@example.com",
		Password:    "Account123!",
		DisplayName: "Account User",
	})
	if err != nil {
		t.Fatalf("create account: %v", err)
	}

	if _, err := db.UpdateOwnAccount(ctx, user.ID, nil, nil); !errors.Is(err, database.ErrNoAccountChanges) {
		t.Fatalf("no account changes error=%v, want ErrNoAccountChanges", err)
	}
	blankName := "   "
	if _, err := db.UpdateOwnAccount(ctx, user.ID, nil, &blankName); !errors.Is(err, database.ErrInvalidDisplayName) {
		t.Fatalf("blank display name error=%v, want ErrInvalidDisplayName", err)
	}
	nextEmail := "renamed@example.com"
	nextName := "Renamed User"
	updated, err := db.UpdateOwnAccount(ctx, user.ID, &nextEmail, &nextName)
	if err != nil {
		t.Fatalf("update own account: %v", err)
	}
	if updated.Email != nextEmail || updated.DisplayName != nextName {
		t.Fatalf("updated account mismatch: %#v", updated)
	}

	if err := db.CreateRefreshToken(ctx, user.ID, "keep", database.NowMS()+60_000); err != nil {
		t.Fatalf("create keep token: %v", err)
	}
	if err := db.CreateRefreshToken(ctx, user.ID, "drop", database.NowMS()+60_000); err != nil {
		t.Fatalf("create drop token: %v", err)
	}
	if err := db.ChangeOwnPassword(ctx, user.ID, "wrong", "Changed123!", "keep"); !errors.Is(err, database.ErrInvalidCurrentPass) {
		t.Fatalf("wrong password change error=%v, want ErrInvalidCurrentPass", err)
	}
	assertRefreshCount(t, db, user.ID, 2)

	if err := db.ChangeOwnPassword(ctx, user.ID, "Account123!", "Changed123!", "keep"); err != nil {
		t.Fatalf("change password: %v", err)
	}
	assertRefreshExists(t, db, "keep", true)
	assertRefreshExists(t, db, "drop", false)
	if got, err := db.AuthenticateUser(ctx, nextEmail, "Changed123!"); err != nil || got == nil || got.ID != user.ID {
		t.Fatalf("changed password auth got=%#v err=%v", got, err)
	}
}

func TestUsersListAvatarAndRefreshTokenContracts(t *testing.T) {
	ctx := context.Background()
	db, _ := testutil.NewTestDB(t)

	admin, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "list-admin@example.com",
		Password:    "Admin123!",
		DisplayName: "List Admin",
	})
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	first, err := db.CreateUser(ctx, database.CreateUserInput{
		Email:       "list-first@example.com",
		Password:    "Password123!",
		DisplayName: "List First",
		RoleID:      database.RoleProjectLeader,
	})
	if err != nil {
		t.Fatalf("create first user: %v", err)
	}
	second, err := db.CreateUser(ctx, database.CreateUserInput{
		Email:       "list-second@example.com",
		Password:    "Password123!",
		DisplayName: "List Second",
		RoleID:      database.RoleProjectLeader,
	})
	if err != nil {
		t.Fatalf("create second user: %v", err)
	}

	users, err := db.ListUsers(ctx, 2, nil)
	if err != nil {
		t.Fatalf("list first page users: %v", err)
	}
	if len(users) != 2 || len(users[0].Roles) == 0 || len(users[0].Permissions) == 0 {
		t.Fatalf("first user page mismatch: %#v", users)
	}
	seen := map[string]bool{users[0].ID: true, users[1].ID: true}
	next, err := db.ListUsers(ctx, 2, &database.UserCursor{CreatedAt: users[1].CreatedAt, ID: users[1].ID})
	if err != nil {
		t.Fatalf("list second page users: %v", err)
	}
	if len(next) != 1 || seen[next[0].ID] || !(next[0].ID == admin.ID || next[0].ID == first.ID || next[0].ID == second.ID) {
		t.Fatalf("second user page mismatch: first=%#v second=%#v", users, next)
	}

	old, err := db.SetAvatarPath(ctx, first.ID, "avatars/"+first.ID+"/one.png")
	if err != nil {
		t.Fatalf("set first avatar: %v", err)
	}
	if old != "" {
		t.Fatalf("first avatar old path=%q, want empty", old)
	}
	gotPath, err := db.AvatarPathForUser(ctx, first.ID)
	if err != nil {
		t.Fatalf("avatar path for user: %v", err)
	}
	if gotPath != "avatars/"+first.ID+"/one.png" {
		t.Fatalf("avatar path=%q, want first path", gotPath)
	}
	old, err = db.SetAvatarPath(ctx, first.ID, "avatars/"+first.ID+"/two.png")
	if err != nil {
		t.Fatalf("set second avatar: %v", err)
	}
	if old != "avatars/"+first.ID+"/one.png" {
		t.Fatalf("second avatar old path=%q, want first path", old)
	}
	gotPath, err = db.AvatarPathForUser(ctx, "usr_missing")
	if err != nil || gotPath != "" {
		t.Fatalf("missing avatar path=%q err=%v, want empty nil", gotPath, err)
	}
	if _, err := db.SetAvatarPath(ctx, "usr_missing", "avatars/missing.png"); !errors.Is(err, database.ErrUserNotFound) {
		t.Fatalf("missing set avatar error=%v, want ErrUserNotFound", err)
	}

	if err := db.CreateRefreshToken(ctx, second.ID, "refresh-old", database.NowMS()+60_000); err != nil {
		t.Fatalf("create old refresh: %v", err)
	}
	token, err := db.GetRefreshToken(ctx, "refresh-old")
	if err != nil {
		t.Fatalf("get refresh token: %v", err)
	}
	if token == nil || token.UserID != second.ID || token.RevokedAt != nil {
		t.Fatalf("refresh token mismatch: %#v", token)
	}
	rotatedUserID, rotated, err := db.RotateRefreshToken(ctx, "refresh-old", "refresh-new", database.NowMS()+120_000)
	if err != nil {
		t.Fatalf("rotate refresh token: %v", err)
	}
	if !rotated || rotatedUserID != second.ID {
		t.Fatalf("rotate result user=%q rotated=%v", rotatedUserID, rotated)
	}
	token, err = db.GetRefreshToken(ctx, "refresh-old")
	if err != nil {
		t.Fatalf("get old refresh after rotate: %v", err)
	}
	if token == nil || token.RotatedAt == nil || token.RevokedAt == nil {
		t.Fatalf("old refresh after rotate mismatch: %#v", token)
	}
	if _, rotated, err := db.RotateRefreshToken(ctx, "refresh-old", "refresh-newer", database.NowMS()+120_000); err != nil || rotated {
		t.Fatalf("second rotate rotated=%v err=%v, want false nil", rotated, err)
	}
	if err := db.DeleteRefreshToken(ctx, "refresh-new"); err != nil {
		t.Fatalf("delete refresh token: %v", err)
	}
	assertRefreshExists(t, db, "refresh-new", false)
	if err := db.CreateRefreshToken(ctx, second.ID, "refresh-keep", database.NowMS()+60_000); err != nil {
		t.Fatalf("create keep refresh: %v", err)
	}
	if err := db.CreateRefreshToken(ctx, second.ID, "refresh-drop", database.NowMS()+60_000); err != nil {
		t.Fatalf("create drop refresh: %v", err)
	}
	if err := db.DeleteRefreshTokensForUserExcept(ctx, second.ID, "refresh-keep"); err != nil {
		t.Fatalf("delete refresh except keep: %v", err)
	}
	assertRefreshExists(t, db, "refresh-keep", true)
	assertRefreshExists(t, db, "refresh-drop", false)
	if err := db.DeleteRefreshTokensForUser(ctx, second.ID); err != nil {
		t.Fatalf("delete all refresh tokens for user: %v", err)
	}
	assertRefreshExists(t, db, "refresh-keep", false)
	if err := db.CreateRefreshToken(ctx, second.ID, "refresh-empty-keep", database.NowMS()+60_000); err != nil {
		t.Fatalf("create empty keep refresh: %v", err)
	}
	if err := db.DeleteRefreshTokensForUserExcept(ctx, second.ID, ""); err != nil {
		t.Fatalf("delete refresh tokens with empty keep: %v", err)
	}
	assertRefreshExists(t, db, "refresh-empty-keep", false)
}

func TestUsersRejectInvalidWritesAndMissingRowsExactly(t *testing.T) {
	ctx := context.Background()
	db, _ := testutil.NewTestDB(t)

	if _, err := db.CreateUser(ctx, database.CreateUserInput{
		Email:       "bad",
		Password:    "Password123!",
		DisplayName: "Bad Email",
		RoleID:      database.RoleProjectLeader,
	}); !errors.Is(err, database.ErrInvalidEmail) {
		t.Fatalf("invalid create email error=%v, want ErrInvalidEmail", err)
	}
	if _, err := db.CreateUser(ctx, database.CreateUserInput{
		Email:       "short@example.com",
		Password:    "short",
		DisplayName: "Short Password",
		RoleID:      database.RoleProjectLeader,
	}); !errors.Is(err, database.ErrInvalidPassword) {
		t.Fatalf("invalid create password error=%v, want ErrInvalidPassword", err)
	}
	if _, err := db.CreateUser(ctx, database.CreateUserInput{
		Email:       "blank@example.com",
		Password:    "Password123!",
		DisplayName: "   ",
		RoleID:      database.RoleProjectLeader,
	}); !errors.Is(err, database.ErrInvalidDisplayName) {
		t.Fatalf("blank display name error=%v, want ErrInvalidDisplayName", err)
	}
	if _, err := db.CreateUser(ctx, database.CreateUserInput{
		Email:       "role@example.com",
		Password:    "Password123!",
		DisplayName: "Bad Role",
		RoleID:      "unknown",
	}); !errors.Is(err, database.ErrInvalidRole) {
		t.Fatalf("invalid role error=%v, want ErrInvalidRole", err)
	}

	admin, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email:       "validation-admin@example.com",
		Password:    "Admin123!",
		DisplayName: "Validation Admin",
	})
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}
	leader, err := db.CreateUser(ctx, database.CreateUserInput{
		Email:       "validation-leader@example.com",
		Password:    "Password123!",
		DisplayName: "Validation Leader",
		RoleID:      database.RoleProjectLeader,
	})
	if err != nil {
		t.Fatalf("create leader: %v", err)
	}
	duplicate := admin.Email
	if _, err := db.UpdateOwnAccount(ctx, leader.ID, &duplicate, nil); !errors.Is(err, database.ErrDuplicateEmail) {
		t.Fatalf("duplicate update email error=%v, want ErrDuplicateEmail", err)
	}
	if _, err := db.UpdateOwnAccount(ctx, "usr_missing", &duplicate, nil); !errors.Is(err, database.ErrUserNotFound) {
		t.Fatalf("missing update account error=%v, want ErrUserNotFound", err)
	}
	if err := db.UpdateUserStatus(ctx, leader.ID, "deleted"); !errors.Is(err, database.ErrInvalidStatus) {
		t.Fatalf("invalid status error=%v, want ErrInvalidStatus", err)
	}
	if err := db.UpdateUserStatus(ctx, "usr_missing", "disabled"); !errors.Is(err, database.ErrUserNotFound) {
		t.Fatalf("missing status update error=%v, want ErrUserNotFound", err)
	}
	if err := db.ResetUserPassword(ctx, leader.ID, "short"); !errors.Is(err, database.ErrInvalidPassword) {
		t.Fatalf("short reset password error=%v, want ErrInvalidPassword", err)
	}
	if err := db.ResetUserPassword(ctx, "usr_missing", "Valid123!"); !errors.Is(err, database.ErrUserNotFound) {
		t.Fatalf("missing reset password error=%v, want ErrUserNotFound", err)
	}
	if err := db.ChangeOwnPassword(ctx, leader.ID, "Password123!", "short", ""); !errors.Is(err, database.ErrInvalidPassword) {
		t.Fatalf("short change password error=%v, want ErrInvalidPassword", err)
	}
	if err := db.ChangeOwnPassword(ctx, "usr_missing", "Password123!", "Valid123!", ""); !errors.Is(err, database.ErrUserNotFound) {
		t.Fatalf("missing change password error=%v, want ErrUserNotFound", err)
	}
	if err := db.UpdateUserStatus(ctx, leader.ID, "disabled"); err != nil {
		t.Fatalf("disable leader: %v", err)
	}
	if err := db.ChangeOwnPassword(ctx, leader.ID, "Password123!", "Valid123!", ""); !errors.Is(err, database.ErrUserNotFound) {
		t.Fatalf("disabled change password error=%v, want ErrUserNotFound", err)
	}
}

func TestDatabaseMethodsPropagateClosedPoolErrors(t *testing.T) {
	ctx := context.Background()
	db, _ := testutil.NewTestDB(t)
	nextEmail := "closed-next@example.com"
	nextName := "Closed Next"
	db.Close()

	if _, err := db.SystemInitialized(ctx); err == nil {
		t.Fatal("SystemInitialized error=nil, want closed pool error")
	}
	if _, err := db.CreateInitialAdmin(ctx, database.CreateUserInput{
		Email: "closed-admin@example.com", Password: "Password123!", DisplayName: "Closed Admin",
	}); err == nil {
		t.Fatal("CreateInitialAdmin error=nil, want closed pool error")
	}
	if _, err := db.CreateUser(ctx, database.CreateUserInput{
		Email: "closed-user@example.com", Password: "Password123!", DisplayName: "Closed User", RoleID: database.RoleProjectLeader,
	}); err == nil {
		t.Fatal("CreateUser error=nil, want closed pool error")
	}
	if _, err := db.SearchUsers(ctx, "closed", 10); err == nil {
		t.Fatal("SearchUsers error=nil, want closed pool error")
	}
	if _, err := db.ListUsers(ctx, 10, nil); err == nil {
		t.Fatal("ListUsers error=nil, want closed pool error")
	}
	if _, err := db.SetAvatarPath(ctx, "usr_closed", "avatars/usr_closed/a.png"); err == nil {
		t.Fatal("SetAvatarPath error=nil, want closed pool error")
	}
	if _, err := db.AvatarPathForUser(ctx, "usr_closed"); err == nil {
		t.Fatal("AvatarPathForUser error=nil, want closed pool error")
	}
	if err := db.UpdateUserStatus(ctx, "usr_closed", "active"); err == nil {
		t.Fatal("UpdateUserStatus error=nil, want closed pool error")
	}
	if err := db.ResetUserPassword(ctx, "usr_closed", "Password123!"); err == nil {
		t.Fatal("ResetUserPassword error=nil, want closed pool error")
	}
	if _, err := db.UpdateOwnAccount(ctx, "usr_closed", &nextEmail, &nextName); err == nil {
		t.Fatal("UpdateOwnAccount error=nil, want closed pool error")
	}
	if err := db.ChangeOwnPassword(ctx, "usr_closed", "Password123!", "Changed123!", ""); err == nil {
		t.Fatal("ChangeOwnPassword error=nil, want closed pool error")
	}
	if err := db.CreateProject(ctx, database.Project{ID: "prj_closed"}); err == nil {
		t.Fatal("CreateProject error=nil, want closed pool error")
	}
	if err := db.UpdateProjectColor(ctx, "prj_closed", "blue"); err == nil {
		t.Fatal("UpdateProjectColor error=nil, want closed pool error")
	}
	if err := db.ImportProjects(ctx, []database.Project{{ID: "prj_closed"}}); err == nil {
		t.Fatal("ImportProjects error=nil, want closed pool error")
	}
	if err := db.UpdateProjectStatus(ctx, "prj_closed", "archived"); err == nil {
		t.Fatal("UpdateProjectStatus error=nil, want closed pool error")
	}
	if err := db.TransferProjectOwner(ctx, "prj_closed", "usr_new", "user:usr_new", "usr_old", "user:usr_old", "user:actor", false); err == nil {
		t.Fatal("TransferProjectOwner error=nil, want closed pool error")
	}
	if err := db.UpdateProjectHead(ctx, "prj_closed", "cmt_closed", 2); err == nil {
		t.Fatal("UpdateProjectHead error=nil, want closed pool error")
	}
	if project, err := db.ProjectByID(ctx, "prj_closed"); err == nil {
		t.Fatalf("ProjectByID project=%#v err=nil, want closed pool error", project)
	}
	if _, err := db.ListAllVisibleProjects(ctx, "usr_closed", "user:usr_closed", false); err == nil {
		t.Fatal("ListAllVisibleProjects error=nil, want closed pool error")
	}
	if _, err := db.ListVisibleProjects(ctx, "usr_closed", "user:usr_closed", false, 10, nil); err == nil {
		t.Fatal("ListVisibleProjects error=nil, want closed pool error")
	}
	if err := db.IncrementFileCount(ctx, "prj_closed"); err == nil {
		t.Fatal("IncrementFileCount error=nil, want closed pool error")
	}
	if err := db.AddSearchReindexJob(ctx, "prj_closed", "closed", "closed pool"); err == nil {
		t.Fatal("AddSearchReindexJob error=nil, want closed pool error")
	}
	if err := db.AddAudit(ctx, "prj_closed", "user:actor", "usr_actor", "closed", "", ""); err == nil {
		t.Fatal("AddAudit error=nil, want closed pool error")
	}
}

func assertRefreshCount(t *testing.T, db *database.DB, userID string, want int) {
	t.Helper()
	var count int
	if err := db.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM site_refresh_tokens WHERE user_id=$1`, userID).Scan(&count); err != nil {
		t.Fatalf("count refresh tokens: %v", err)
	}
	if count != want {
		t.Fatalf("refresh token count=%d, want=%d", count, want)
	}
}

func assertRefreshExists(t *testing.T, db *database.DB, tokenHash string, want bool) {
	t.Helper()
	var exists bool
	if err := db.Pool().QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM site_refresh_tokens WHERE token_hash=$1)`, tokenHash).Scan(&exists); err != nil {
		t.Fatalf("check refresh token existence: %v", err)
	}
	if exists != want {
		t.Fatalf("refresh token %q exists=%v, want=%v", tokenHash, exists, want)
	}
}

func has(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestSearchUsersMatchesNameAndEmailPrefixesAndEscapesWildcards(t *testing.T) {
	ctx := context.Background()
	db, _ := testutil.NewTestDB(t)

	// Seed enough variety to catch prefix vs substring, case folding, and
	// the wildcard-escaping behaviour separately.
	seed := []database.CreateUserInput{
		{Email: "Alice@example.com", Password: "Password123!", DisplayName: "Alice Chen", RoleID: database.RoleAdmin},
		{Email: "alex.wu@example.com", Password: "Password123!", DisplayName: "Alex Wu", RoleID: database.RoleProjectLeader},
		{Email: "bob@example.com", Password: "Password123!", DisplayName: "Bob Zhao", RoleID: database.RoleProjectLeader},
	}
	// Use the initial admin path for the first entry so a permission_subjects row exists.
	if _, err := db.CreateInitialAdmin(ctx, seed[0]); err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	for _, in := range seed[1:] {
		if _, err := db.CreateUser(ctx, in); err != nil {
			t.Fatalf("seed user %s: %v", in.Email, err)
		}
	}

	// Case-insensitive prefix on display_name.
	results, err := db.SearchUsers(ctx, "al", 10)
	if err != nil {
		t.Fatalf("search 'al': %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("search 'al' returned %d results, want 2: %#v", len(results), results)
	}
	if !(results[0].DisplayName == "Alex Wu" && results[1].DisplayName == "Alice Chen") &&
		!(results[0].DisplayName == "Alice Chen" && results[1].DisplayName == "Alex Wu") {
		t.Fatalf("search 'al' unexpected order: %#v", results)
	}

	// Email prefix match.
	results, err = db.SearchUsers(ctx, "bob@", 10)
	if err != nil {
		t.Fatalf("search 'bob@': %v", err)
	}
	if len(results) != 1 || results[0].Email != "bob@example.com" {
		t.Fatalf("email search: %#v", results)
	}

	// Wildcard characters in query must not act as wildcards.
	results, err = db.SearchUsers(ctx, "%", 10)
	if err != nil {
		t.Fatalf("wildcard search: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("wildcard '%%' should match nothing, got %#v", results)
	}

	// Blank query returns empty, no error.
	results, err = db.SearchUsers(ctx, "   ", 10)
	if err != nil {
		t.Fatalf("blank search: %v", err)
	}
	if len(results) != 0 {
		t.Fatalf("blank search returned %#v", results)
	}
}
