package backup_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"labproject/backend/internal/database"
	"labproject/backend/internal/permission"
	"labproject/backend/internal/service/backup"
	"labproject/backend/internal/testutil"
	"labproject/backend/internal/util"
)

func TestBackupImportRejectsInvalidZipWithoutDatabasePollution(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	admin := createBackupAdmin(t, db)
	svc := backup.Service{DB: db, StorageDir: cfg.StorageDir}

	_, err := svc.Import(ctx, actorForBackup(admin), bytes.NewReader([]byte("not a zip")))
	assertHTTPError(t, err, http.StatusBadRequest, "invalid backup zip")
	assertProjectCount(t, db, 0)

	_, err = svc.Import(ctx, actorForBackup(admin), bytes.NewReader(zipWithFiles(t, map[string]any{
		"manifest.json": map[string]any{"format": "lab-project-backup", "format_version": 1},
	})))
	assertHTTPError(t, err, http.StatusBadRequest, "database/projects.json missing from backup")
	assertProjectCount(t, db, 0)
}

func TestBackupImportRejectsTraversalProjectFilesBeforeUpsert(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	admin := createBackupAdmin(t, db)
	svc := backup.Service{DB: db, StorageDir: cfg.StorageDir}
	project := database.Project{
		ID:             "prj_bad",
		Name:           "Bad Backup",
		OwnerUserID:    admin.ID,
		OwnerSubjectID: "user:" + admin.ID,
		Status:         "active",
		StorageKey:     "prj_bad",
		SQLitePath:     "ignored.sqlite",
		HeadCommitID:   "cmt_1",
		HeadCommitNo:   1,
		CreatedAt:      100,
		UpdatedAt:      100,
	}
	payload := zipWithFiles(t, map[string]any{
		"manifest.json":                  map[string]any{"format": "lab-project-backup", "format_version": 1},
		"database/projects.json":         []database.Project{project},
		"projects/prj_bad/../escape.txt": "escape",
	})

	_, err := svc.Import(ctx, actorForBackup(admin), bytes.NewReader(payload))
	if err == nil || err.Error() != "invalid path in backup" {
		t.Fatalf("traversal import error=%v, want invalid path in backup", err)
	}
	if got, err := db.ProjectByID(ctx, project.ID); err != nil || got != nil {
		t.Fatalf("project after rejected import got=%#v err=%v, want nil", got, err)
	}
	assertProjectCount(t, db, 0)
}

func TestBackupImportRejectsInvalidProjectSQLiteWithoutFilesystemPollution(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	admin := createBackupAdmin(t, db)
	svc := backup.Service{DB: db, StorageDir: cfg.StorageDir}
	project := database.Project{
		ID:             "prj_bad_sqlite",
		Name:           "Bad SQLite",
		OwnerUserID:    admin.ID,
		OwnerSubjectID: "user:" + admin.ID,
		Status:         "active",
		StorageKey:     "prj_bad_sqlite",
		SQLitePath:     "ignored.sqlite",
		HeadCommitID:   "cmt_1",
		HeadCommitNo:   1,
		CreatedAt:      100,
		UpdatedAt:      100,
	}
	payload := zipWithFiles(t, map[string]any{
		"manifest.json":                          map[string]any{"format": "lab-project-backup", "format_version": 1},
		"database/projects.json":                 []database.Project{project},
		"projects/prj_bad_sqlite/project.sqlite": "not a sqlite database",
	})

	_, err := svc.Import(ctx, actorForBackup(admin), bytes.NewReader(payload))
	assertHTTPError(t, err, http.StatusBadRequest, "invalid project sqlite")
	assertProjectCount(t, db, 0)
	if _, statErr := os.Stat(filepath.Join(cfg.StorageDir, "projects", project.ID)); !os.IsNotExist(statErr) {
		t.Fatalf("final project dir stat err=%v, want not exist", statErr)
	}
}

func createBackupAdmin(t *testing.T, db *database.DB) database.User {
	t.Helper()
	admin, err := db.CreateInitialAdmin(context.Background(), database.CreateUserInput{
		Email:       "backup-admin@example.com",
		Password:    "Backup123!",
		DisplayName: "Backup Admin",
	})
	if err != nil {
		t.Fatalf("create backup admin: %v", err)
	}
	return *admin
}

func actorForBackup(user database.User) permission.Actor {
	return permission.NewActor(user.ID, user.Permissions)
}

func zipWithFiles(t *testing.T, files map[string]any) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, value := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		switch typed := value.(type) {
		case string:
			if _, err := w.Write([]byte(typed)); err != nil {
				t.Fatalf("write zip entry %s: %v", name, err)
			}
		default:
			if err := json.NewEncoder(w).Encode(typed); err != nil {
				t.Fatalf("write json zip entry %s: %v", name, err)
			}
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func assertHTTPError(t *testing.T, err error, wantStatus int, wantDetail string) {
	t.Helper()
	var httpErr util.HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("error=%v, want util.HTTPError", err)
	}
	if httpErr.Status != wantStatus || httpErr.Detail != wantDetail {
		t.Fatalf("http error=%#v, want status=%d detail=%q", httpErr, wantStatus, wantDetail)
	}
}

func assertProjectCount(t *testing.T, db *database.DB, want int) {
	t.Helper()
	var count int
	if err := db.Pool().QueryRow(context.Background(), `SELECT COUNT(*) FROM projects`).Scan(&count); err != nil {
		t.Fatalf("count projects: %v", err)
	}
	if count != want {
		t.Fatalf("project count=%d, want=%d", count, want)
	}
}
