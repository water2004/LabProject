package user_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"labproject/backend/internal/database"
	"labproject/backend/internal/redisstore"
	authsvc "labproject/backend/internal/service/auth"
	usersvc "labproject/backend/internal/service/user"
	"labproject/backend/internal/testutil"
	"labproject/backend/internal/util"
)

func newUserService(t *testing.T) (usersvc.Service, *database.DB, string) {
	t.Helper()
	db, cfg := testutil.NewTestDB(t)
	auth := authsvc.Service{Cfg: cfg, DB: db, Redis: redisstore.NewMemoryStore()}
	svc := usersvc.Service{DB: db, Auth: auth, StorageDir: cfg.StorageDir}
	return svc, db, cfg.StorageDir
}

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func TestSetAvatarStoresFileUpdatesPathAndReplacesOld(t *testing.T) {
	ctx := context.Background()
	svc, db, storageDir := newUserService(t)
	user, err := db.CreateUser(ctx, database.CreateUserInput{
		Email: "ava@example.com", Password: "Password123!", DisplayName: "Ava", RoleID: database.RoleProjectLeader,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	// First upload writes a file and records its path.
	firstPath, err := svc.SetAvatar(ctx, user.ID, bytes.NewReader(pngBytes(t)))
	if err != nil {
		t.Fatalf("set avatar: %v", err)
	}
	if !strings.HasPrefix(firstPath, "avatars/"+user.ID+"/") || !strings.HasSuffix(firstPath, ".png") {
		t.Fatalf("unexpected avatar path: %q", firstPath)
	}
	firstAbs := filepath.Join(storageDir, filepath.FromSlash(firstPath))
	if _, err := os.Stat(firstAbs); err != nil {
		t.Fatalf("avatar file missing: %v", err)
	}
	stored, err := db.AvatarPathForUser(ctx, user.ID)
	if err != nil || stored != firstPath {
		t.Fatalf("stored path=%q err=%v, want %q", stored, err, firstPath)
	}

	// Second upload must produce a new path (cache-busting) and delete the old file.
	secondPath, err := svc.SetAvatar(ctx, user.ID, bytes.NewReader(pngBytes(t)))
	if err != nil {
		t.Fatalf("set avatar 2: %v", err)
	}
	if secondPath == firstPath {
		t.Fatalf("second avatar path should differ from first")
	}
	if _, err := os.Stat(firstAbs); !os.IsNotExist(err) {
		t.Fatalf("old avatar file should be deleted, stat err=%v", err)
	}

	// Delete reverts to no avatar and removes the current file.
	secondAbs := filepath.Join(storageDir, filepath.FromSlash(secondPath))
	if err := svc.DeleteAvatar(ctx, user.ID); err != nil {
		t.Fatalf("delete avatar: %v", err)
	}
	if stored, _ := db.AvatarPathForUser(ctx, user.ID); stored != "" {
		t.Fatalf("avatar path should be empty after delete, got %q", stored)
	}
	if _, err := os.Stat(secondAbs); !os.IsNotExist(err) {
		t.Fatalf("avatar file should be deleted, stat err=%v", err)
	}
}

func TestSetAvatarRejectsNonImageAndOversizedInput(t *testing.T) {
	ctx := context.Background()
	svc, db, _ := newUserService(t)
	user, err := db.CreateUser(ctx, database.CreateUserInput{
		Email: "ava2@example.com", Password: "Password123!", DisplayName: "Ava2", RoleID: database.RoleProjectLeader,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	// A text blob is not a recognized image type.
	_, err = svc.SetAvatar(ctx, user.ID, strings.NewReader("this is definitely not an image"))
	if !isHTTPStatus(err, 400) {
		t.Fatalf("non-image error=%v, want 400", err)
	}

	// Empty upload is rejected.
	_, err = svc.SetAvatar(ctx, user.ID, bytes.NewReader(nil))
	if !isHTTPStatus(err, 400) {
		t.Fatalf("empty error=%v, want 400", err)
	}

	// Oversized (>5 MiB) is rejected before storing.
	big := bytes.Repeat([]byte{0}, (5<<20)+10)
	// Prefix with PNG magic so it's not rejected purely on type — the size
	// check must fire.
	copy(big, pngBytes(t))
	_, err = svc.SetAvatar(ctx, user.ID, bytes.NewReader(big))
	if !isHTTPStatus(err, 413) {
		t.Fatalf("oversized error=%v, want 413", err)
	}

	// Nothing should have been recorded after all rejections.
	if stored, _ := db.AvatarPathForUser(ctx, user.ID); stored != "" {
		t.Fatalf("avatar path should remain empty, got %q", stored)
	}
}

func TestSetAvatarPropagatesReaderErrorsAndCleansFileOnDatabaseFailure(t *testing.T) {
	ctx := context.Background()
	svc, db, storageDir := newUserService(t)
	user, err := db.CreateUser(ctx, database.CreateUserInput{
		Email: "ava-cleanup@example.com", Password: "Password123!", DisplayName: "Ava Cleanup", RoleID: database.RoleProjectLeader,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	readErr := errors.New("avatar reader failed")
	if _, err := svc.SetAvatar(ctx, user.ID, avatarFailingReader{err: readErr}); !errors.Is(err, readErr) {
		t.Fatalf("reader error=%v, want reader failure", err)
	}
	if _, statErr := os.Stat(filepath.Join(storageDir, "avatars", user.ID)); !os.IsNotExist(statErr) {
		t.Fatalf("avatar dir after reader failure stat err=%v, want not exist", statErr)
	}

	db.Close()
	if _, err := svc.SetAvatar(ctx, user.ID, bytes.NewReader(pngBytes(t))); err == nil {
		t.Fatal("SetAvatar with closed DB error=nil, want database failure")
	}
	entries, err := os.ReadDir(filepath.Join(storageDir, "avatars", user.ID))
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("read avatar dir after DB failure: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("avatar files after DB failure=%#v, want cleanup", entries)
	}
}

type avatarFailingReader struct {
	err error
}

func (r avatarFailingReader) Read([]byte) (int, error) {
	return 0, r.err
}

func isHTTPStatus(err error, status int) bool {
	var httpErr util.HTTPError
	return errors.As(err, &httpErr) && httpErr.Status == status
}
