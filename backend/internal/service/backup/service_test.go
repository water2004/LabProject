package backup_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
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
	"labproject/backend/internal/service/backup"
	projectsvc "labproject/backend/internal/service/project"
	"labproject/backend/internal/testutil"
	"labproject/backend/internal/util"
)

func TestBackupExportProjectFullAndImportRoundTrip(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	admin := createBackupAdmin(t, db)
	owner := createBackupLeader(t, db, "backup-owner@example.com")
	stranger := createBackupLeader(t, db, "backup-stranger@example.com")
	projects := projectsvc.Service{DB: db, StorageDir: cfg.StorageDir}
	svc := backup.Service{DB: db, StorageDir: cfg.StorageDir}

	created, err := projects.CreateProject(ctx, actorForBackup(owner), projectsvc.CreateProjectInput{
		Name:            "Backup Round Trip",
		Description:     "export/import contract",
		InitialMarkdown: "# Backup\nalpha\n",
	})
	if err != nil {
		t.Fatalf("create project: %v", err)
	}
	uploaded, err := projects.UploadFile(ctx, actorForBackup(owner), created.ID, "report.txt", "text/plain", strings.NewReader("backup file"))
	if err != nil {
		t.Fatalf("upload project file: %v", err)
	}

	projectPath, projectName, err := svc.ExportProject(ctx, actorForBackup(owner), created.ID)
	if err != nil {
		t.Fatalf("export project: %v", err)
	}
	if !strings.HasPrefix(projectName, "project-"+created.ID+"-") || !strings.HasSuffix(projectName, ".zip") {
		t.Fatalf("project export filename=%q", projectName)
	}
	projectZip := readFile(t, projectPath)
	assertZipContainsExact(t, projectZip,
		"manifest.json",
		"database/projects.json",
		"projects/"+created.ID+"/project.sqlite",
		"projects/"+created.ID+"/files/"+uploaded.StoredName,
	)
	manifest := readZipJSON[backup.Manifest](t, projectZip, "manifest.json")
	if manifest.Format != "lab-project-backup" || manifest.Version != 1 || manifest.Kind != "project" ||
		len(manifest.Projects) != 1 || manifest.Projects[0].ID != created.ID {
		t.Fatalf("project export manifest mismatch: %#v", manifest)
	}
	serializedProjects := readZipEntry(t, projectZip, "database/projects.json")
	if strings.Contains(string(serializedProjects), "storage_key") || strings.Contains(string(serializedProjects), "sqlite") {
		t.Fatalf("projects.json leaked physical storage fields: %s", string(serializedProjects))
	}

	if _, _, err := svc.ExportProject(ctx, actorForBackup(stranger), created.ID); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("stranger export project error=%v, want ErrForbidden", err)
	}
	if _, _, err := svc.ExportProject(ctx, actorForBackup(owner), "prj_missing"); !isBackupHTTPError(err, http.StatusNotFound, "project not found") {
		t.Fatalf("missing project export error=%v, want project not found", err)
	}

	fullPath, fullName, err := svc.ExportFull(ctx, actorForBackup(admin))
	if err != nil {
		t.Fatalf("export full backup: %v", err)
	}
	if !strings.HasPrefix(fullName, "full-backup-") || !strings.HasSuffix(fullName, ".zip") {
		t.Fatalf("full export filename=%q", fullName)
	}
	fullZip := readFile(t, fullPath)
	fullManifest := readZipJSON[backup.Manifest](t, fullZip, "manifest.json")
	if fullManifest.Kind != "full" || len(fullManifest.Projects) != 1 || fullManifest.Projects[0].ID != created.ID {
		t.Fatalf("full export manifest mismatch: %#v", fullManifest)
	}
	if _, _, err := svc.ExportFull(ctx, actorForBackup(owner)); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("owner full export error=%v, want ErrForbidden", err)
	}

	existing, err := db.ProjectByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("project before delete: %v", err)
	}
	if existing == nil {
		t.Fatal("project missing before round-trip delete")
	}
	if _, err := db.Pool().Exec(ctx, `DELETE FROM projects WHERE id=$1`, created.ID); err != nil {
		t.Fatalf("delete project before import: %v", err)
	}
	if err := os.RemoveAll(projectstore.ProjectRoot(cfg.StorageDir, existing.StorageKey)); err != nil {
		t.Fatalf("remove project storage before import: %v", err)
	}

	result, err := svc.Import(ctx, actorForBackup(admin), bytes.NewReader(projectZip))
	if err != nil {
		t.Fatalf("import project backup: %v", err)
	}
	if result.ImportedProjects != 1 {
		t.Fatalf("import result=%#v, want one project", result)
	}
	restored, err := db.ProjectByID(ctx, created.ID)
	if err != nil {
		t.Fatalf("project after import: %v", err)
	}
	if restored == nil || restored.StorageKey != restored.ID || restored.FileCount != 1 || restored.HeadCommitNo != created.HeadCommitNo {
		t.Fatalf("restored project mismatch: %#v", restored)
	}
	if err := projectstore.ValidateExisting(projectstore.SQLitePath(cfg.StorageDir, restored.StorageKey)); err != nil {
		t.Fatalf("validate restored sqlite: %v", err)
	}
	restoredFile := projectstore.FilePath(cfg.StorageDir, restored.StorageKey, uploaded.StoredName)
	if got := string(readFile(t, restoredFile)); got != "backup file" {
		t.Fatalf("restored file=%q, want backup file", got)
	}

	_, err = svc.Import(ctx, actorForBackup(admin), bytes.NewReader(projectZip))
	assertHTTPError(t, err, http.StatusConflict, "project already exists")
}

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

func TestBackupImportRejectsPermissionStorageReaderManifestAndDatabaseFailures(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	admin := createBackupAdmin(t, db)
	leader := createBackupLeader(t, db, "backup-import-denied@example.com")
	svc := backup.Service{DB: db, StorageDir: cfg.StorageDir}

	if _, err := svc.Import(ctx, actorForBackup(leader), bytes.NewReader([]byte("not used"))); !errors.Is(err, permission.ErrForbidden) {
		t.Fatalf("import without permission error=%v, want ErrForbidden", err)
	}

	storageFile := filepath.Join(t.TempDir(), "storage-is-file")
	if err := os.WriteFile(storageFile, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("write storage file: %v", err)
	}
	if _, err := (backup.Service{DB: db, StorageDir: storageFile}).Import(ctx, actorForBackup(admin), bytes.NewReader([]byte("not used"))); err == nil {
		t.Fatal("import with file storage root error=nil, want filesystem error")
	}

	readErr := errors.New("backup reader failed")
	if _, err := svc.Import(ctx, actorForBackup(admin), backupFailingReader{err: readErr}); !errors.Is(err, readErr) {
		t.Fatalf("import reader error=%v, want reader failure", err)
	}

	_, err := svc.Import(ctx, actorForBackup(admin), bytes.NewReader(zipWithFiles(t, map[string]any{
		"manifest.json":          "{",
		"database/projects.json": []database.Project{},
	})))
	if err == nil {
		t.Fatal("import with malformed manifest error=nil, want decode failure")
	}

	blankID := database.Project{
		ID:             " ",
		Name:           "Blank",
		OwnerUserID:    admin.ID,
		OwnerSubjectID: "user:" + admin.ID,
		Status:         "active",
		StorageKey:     "blank",
		HeadCommitID:   "cmt_1",
		HeadCommitNo:   1,
		CreatedAt:      100,
		UpdatedAt:      100,
	}
	_, err = svc.Import(ctx, actorForBackup(admin), bytes.NewReader(zipWithFiles(t, map[string]any{
		"manifest.json":          map[string]any{"format": "lab-project-backup", "format_version": 1},
		"database/projects.json": []database.Project{blankID},
	})))
	assertHTTPError(t, err, http.StatusBadRequest, "invalid project id in backup")

	dbFailure := blankID
	dbFailure.ID = "prj_db_query_failure"
	dbFailure.StorageKey = dbFailure.ID
	db.Close()
	_, err = svc.Import(ctx, actorForBackup(admin), bytes.NewReader(zipWithFiles(t, map[string]any{
		"manifest.json":          map[string]any{"format": "lab-project-backup", "format_version": 1},
		"database/projects.json": []database.Project{dbFailure},
	})))
	if err == nil {
		t.Fatal("import with closed DB error=nil, want database failure")
	}
}

type backupFailingReader struct {
	err error
}

func (r backupFailingReader) Read([]byte) (int, error) {
	return 0, r.err
}

func TestBackupImportRejectsInvalidManifestIDsDuplicatesExistingAndMissingFiles(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	admin := createBackupAdmin(t, db)
	svc := backup.Service{DB: db, StorageDir: cfg.StorageDir}
	project := database.Project{
		ID:             "prj_import_guard",
		Name:           "Import Guard",
		OwnerUserID:    admin.ID,
		OwnerSubjectID: "user:" + admin.ID,
		Status:         "active",
		StorageKey:     "prj_import_guard",
		HeadCommitID:   "cmt_1",
		HeadCommitNo:   1,
		CreatedAt:      100,
		UpdatedAt:      100,
	}

	_, err := svc.Import(ctx, actorForBackup(admin), bytes.NewReader(zipWithFiles(t, map[string]any{
		"manifest.json":          map[string]any{"format": "wrong", "format_version": 1},
		"database/projects.json": []database.Project{},
	})))
	assertHTTPError(t, err, http.StatusBadRequest, "invalid backup manifest")

	invalidID := project
	invalidID.ID = "../escape"
	_, err = svc.Import(ctx, actorForBackup(admin), bytes.NewReader(zipWithFiles(t, map[string]any{
		"manifest.json":          map[string]any{"format": "lab-project-backup", "format_version": 1},
		"database/projects.json": []database.Project{invalidID},
	})))
	assertHTTPError(t, err, http.StatusBadRequest, "invalid project id in backup")

	_, err = svc.Import(ctx, actorForBackup(admin), bytes.NewReader(zipWithFiles(t, map[string]any{
		"manifest.json":          map[string]any{"format": "lab-project-backup", "format_version": 1},
		"database/projects.json": []database.Project{project, project},
	})))
	assertHTTPError(t, err, http.StatusConflict, "duplicate project id in backup")

	if err := db.ImportProjects(ctx, []database.Project{project}); err != nil {
		t.Fatalf("seed existing project: %v", err)
	}
	_, err = svc.Import(ctx, actorForBackup(admin), bytes.NewReader(zipWithFiles(t, map[string]any{
		"manifest.json":          map[string]any{"format": "lab-project-backup", "format_version": 1},
		"database/projects.json": []database.Project{project},
	})))
	assertHTTPError(t, err, http.StatusConflict, "project already exists")
	if _, err := db.Pool().Exec(ctx, `DELETE FROM projects WHERE id=$1`, project.ID); err != nil {
		t.Fatalf("delete existing project seed: %v", err)
	}

	_, err = svc.Import(ctx, actorForBackup(admin), bytes.NewReader(zipWithFiles(t, map[string]any{
		"manifest.json":          map[string]any{"format": "lab-project-backup", "format_version": 1},
		"database/projects.json": []database.Project{project},
	})))
	assertHTTPError(t, err, http.StatusBadRequest, "project files missing from backup")
	assertProjectCount(t, db, 0)
}

func TestBackupExportProjectWithoutWorkspaceStillWritesDatabaseMetadata(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	owner := createBackupAdmin(t, db)
	svc := backup.Service{DB: db, StorageDir: cfg.StorageDir}
	project := database.Project{
		ID:             "prj_metadata_only",
		Name:           "Metadata Only",
		OwnerUserID:    owner.ID,
		OwnerSubjectID: "user:" + owner.ID,
		Status:         "active",
		StorageKey:     "prj_metadata_only",
		HeadCommitID:   "cmt_1",
		HeadCommitNo:   1,
		CreatedAt:      100,
		UpdatedAt:      100,
	}
	if err := db.ImportProjects(ctx, []database.Project{project}); err != nil {
		t.Fatalf("seed metadata-only project: %v", err)
	}

	path, _, err := svc.ExportProject(ctx, actorForBackup(owner), project.ID)
	if err != nil {
		t.Fatalf("export metadata-only project: %v", err)
	}
	data := readFile(t, path)
	assertZipContainsExact(t, data, "manifest.json", "database/projects.json")
	entries := zipEntryNames(t, data)
	for _, entry := range entries {
		if strings.HasPrefix(entry, "projects/"+project.ID+"/") {
			t.Fatalf("metadata-only export unexpectedly included project files: %#v", entries)
		}
	}
}

func TestBackupImportRejectsExistingFilesAndCleansMovedFilesOnDatabaseFailure(t *testing.T) {
	ctx := context.Background()
	db, cfg := testutil.NewTestDB(t)
	admin := createBackupAdmin(t, db)
	svc := backup.Service{DB: db, StorageDir: cfg.StorageDir}
	sqlite := validProjectSQLiteBytes(t, "prj_file_conflict")
	project := database.Project{
		ID:             "prj_file_conflict",
		Name:           "File Conflict",
		OwnerUserID:    admin.ID,
		OwnerSubjectID: "user:" + admin.ID,
		Status:         "active",
		StorageKey:     "prj_file_conflict",
		HeadCommitID:   "cmt_1",
		HeadCommitNo:   1,
		CreatedAt:      100,
		UpdatedAt:      100,
	}
	payload := zipWithFiles(t, map[string]any{
		"manifest.json":                                  map[string]any{"format": "lab-project-backup", "format_version": 1},
		"database/projects.json":                         []database.Project{project},
		"projects/prj_file_conflict/project.sqlite":      sqlite,
		"projects/prj_file_conflict/files/placeholder":   []byte("placeholder"),
		"projects/prj_file_conflict/files/nested/entry":  []byte("nested"),
		"projects/prj_file_conflict/files/nested/.keep/": "",
	})
	if err := os.MkdirAll(projectstore.ProjectRoot(cfg.StorageDir, project.ID), 0o755); err != nil {
		t.Fatalf("precreate final project root: %v", err)
	}
	_, err := svc.Import(ctx, actorForBackup(admin), bytes.NewReader(payload))
	assertHTTPError(t, err, http.StatusConflict, "project files already exist")

	missingOwner := project
	missingOwner.ID = "prj_db_failure"
	missingOwner.StorageKey = "prj_db_failure"
	missingOwner.OwnerUserID = "usr_missing"
	missingOwner.OwnerSubjectID = "user:usr_missing"
	sqlite = validProjectSQLiteBytes(t, missingOwner.ID)
	payload = zipWithFiles(t, map[string]any{
		"manifest.json":                             map[string]any{"format": "lab-project-backup", "format_version": 1},
		"database/projects.json":                    []database.Project{missingOwner},
		"projects/prj_db_failure/project.sqlite":    sqlite,
		"projects/prj_db_failure/files/placeholder": []byte("placeholder"),
	})
	_, err = svc.Import(ctx, actorForBackup(admin), bytes.NewReader(payload))
	if err == nil {
		t.Fatal("import with missing owner should fail")
	}
	if _, statErr := os.Stat(projectstore.ProjectRoot(cfg.StorageDir, missingOwner.ID)); !os.IsNotExist(statErr) {
		t.Fatalf("moved project root stat err=%v, want cleanup", statErr)
	}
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
	if _, statErr := os.Stat(projectstore.ProjectRoot(cfg.StorageDir, project.StorageKey)); !os.IsNotExist(statErr) {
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

func createBackupLeader(t *testing.T, db *database.DB, email string) database.User {
	t.Helper()
	user, err := db.CreateUser(context.Background(), database.CreateUserInput{
		Email:       email,
		Password:    "Leader123!",
		DisplayName: email,
		RoleID:      database.RoleProjectLeader,
	})
	if err != nil {
		t.Fatalf("create backup leader %s: %v", email, err)
	}
	return *user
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
		case []byte:
			if _, err := w.Write(typed); err != nil {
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

func validProjectSQLiteBytes(t *testing.T, projectID string) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "project.sqlite")
	store, err := projectstore.Open(path)
	if err != nil {
		t.Fatalf("open project sqlite fixture: %v", err)
	}
	if _, err := store.InitProject(context.Background(), projectID, "# Backup Fixture\n", "user:owner", "owner"); err != nil {
		store.Close()
		t.Fatalf("init project sqlite fixture: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close project sqlite fixture: %v", err)
	}
	return readFile(t, path)
}

func assertHTTPError(t *testing.T, err error, wantStatus int, wantDetail string) {
	t.Helper()
	if !isBackupHTTPError(err, wantStatus, wantDetail) {
		t.Fatalf("error=%v, want util.HTTPError status=%d detail=%q", err, wantStatus, wantDetail)
	}
}

func isBackupHTTPError(err error, wantStatus int, wantDetail string) bool {
	var httpErr util.HTTPError
	return errors.As(err, &httpErr) && httpErr.Status == wantStatus && httpErr.Detail == wantDetail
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

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file %s: %v", path, err)
	}
	return data
}

func readZipJSON[T any](t *testing.T, data []byte, name string) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(readZipEntry(t, data, name), &out); err != nil {
		t.Fatalf("decode zip json %s: %v", name, err)
	}
	return out
}

func readZipEntry(t *testing.T, data []byte, name string) []byte {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	for _, file := range reader.File {
		if filepath.ToSlash(file.Name) != name {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			t.Fatalf("open zip entry %s: %v", name, err)
		}
		defer rc.Close()
		raw, err := io.ReadAll(rc)
		if err != nil {
			t.Fatalf("read zip entry %s: %v", name, err)
		}
		return raw
	}
	t.Fatalf("zip entry %q missing", name)
	return nil
}

func assertZipContainsExact(t *testing.T, data []byte, names ...string) {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	seen := make(map[string]bool, len(reader.File))
	for _, file := range reader.File {
		seen[filepath.ToSlash(file.Name)] = true
	}
	for _, name := range names {
		if !seen[name] {
			t.Fatalf("zip missing %q; entries=%#v", name, seen)
		}
	}
}

func zipEntryNames(t *testing.T, data []byte) []string {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	names := make([]string, 0, len(reader.File))
	for _, file := range reader.File {
		names = append(names, filepath.ToSlash(file.Name))
	}
	return names
}
