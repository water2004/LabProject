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
