package projectstore

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreMaintainsLinearMarkdownHistoryDraftsAndRollback(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	initial, err := store.InitProject(ctx, "prj_test", "# 初始\n样品 A\n", "user:owner", "owner")
	if err != nil {
		t.Fatalf("init project: %v", err)
	}
	if initial.CommitNo != 1 || initial.ParentCommitID != "" || initial.Message != "initial document" {
		t.Fatalf("initial commit mismatch: %#v", initial)
	}
	if initial.ContentHash != ContentHash("# 初始\n样品 A\n") {
		t.Fatalf("initial hash=%q, want content hash", initial.ContentHash)
	}

	again, err := store.InitProject(ctx, "prj_test", "# should not replace\n", "user:owner", "owner")
	if err != nil {
		t.Fatalf("second init: %v", err)
	}
	if again.ID != initial.ID || again.ContentMarkdown != initial.ContentMarkdown {
		t.Fatalf("second init should return existing head, got %#v want %#v", again, initial)
	}

	draft, err := store.SaveDraft(ctx, "user:owner", initial.ID, "# 草稿\n样品 B\n")
	if err != nil {
		t.Fatalf("save draft: %v", err)
	}
	if draft.BaseCommitID != initial.ID || !draft.Dirty || draft.ContentHash != ContentHash("# 草稿\n样品 B\n") {
		t.Fatalf("draft mismatch: %#v", draft)
	}
	gotDraft, err := store.Draft(ctx, "user:owner")
	if err != nil {
		t.Fatalf("read draft: %v", err)
	}
	if gotDraft == nil || gotDraft.ContentMarkdown != "# 草稿\n样品 B\n" || !gotDraft.Dirty {
		t.Fatalf("stored draft mismatch: %#v", gotDraft)
	}
	if err := store.DeleteDraft(ctx, "user:missing"); err != nil {
		t.Fatalf("delete missing draft: %v", err)
	}
	if err := store.DeleteDraft(ctx, "user:owner"); err != nil {
		t.Fatalf("delete draft: %v", err)
	}
	gotDraft, err = store.Draft(ctx, "user:owner")
	if err != nil {
		t.Fatalf("read draft after delete: %v", err)
	}
	if gotDraft != nil {
		t.Fatalf("draft after delete=%#v, want nil", gotDraft)
	}
	if _, err := store.SaveDraft(ctx, "user:owner", initial.ID, "# 草稿\n样品 B\n"); err != nil {
		t.Fatalf("save draft again: %v", err)
	}

	second, err := store.Commit(ctx, initial.ID, "# 二版\n样品 B\n", "记录样品 B", "user:owner", "owner")
	if err != nil {
		t.Fatalf("commit second version: %v", err)
	}
	if second.CommitNo != 2 || second.ParentCommitID != initial.ID || second.Message != "记录样品 B" {
		t.Fatalf("second commit mismatch: %#v", second)
	}
	gotDraft, err = store.Draft(ctx, "user:owner")
	if err != nil {
		t.Fatalf("read draft after commit: %v", err)
	}
	if gotDraft == nil || gotDraft.Dirty {
		t.Fatalf("committing should preserve draft row but mark it clean, got %#v", gotDraft)
	}

	if _, err := store.Commit(ctx, initial.ID, "# 冲突\n", "stale edit", "user:owner", "owner"); !errors.Is(err, ErrConflict) {
		t.Fatalf("stale base commit error=%v, want ErrConflict", err)
	}
	head, err := store.Head(ctx)
	if err != nil {
		t.Fatalf("read head after conflict: %v", err)
	}
	if head.ID != second.ID || head.ContentMarkdown != second.ContentMarkdown {
		t.Fatalf("conflict should not move HEAD, got %#v want %#v", head, second)
	}

	rollback, err := store.Rollback(ctx, initial.ID, second.ID, "", "user:owner", "owner")
	if err != nil {
		t.Fatalf("rollback: %v", err)
	}
	if rollback.CommitNo != 3 || rollback.ParentCommitID != second.ID || rollback.ContentMarkdown != initial.ContentMarkdown {
		t.Fatalf("rollback commit mismatch: %#v", rollback)
	}
	if rollback.Message != "rollback to commit 1" {
		t.Fatalf("rollback message=%q, want default rollback message", rollback.Message)
	}

	commits, err := store.ListCommits(ctx, 100, nil)
	if err != nil {
		t.Fatalf("list commits: %v", err)
	}
	if len(commits) != 3 || commits[0].ID != rollback.ID || commits[1].ID != second.ID || commits[2].ID != initial.ID {
		t.Fatalf("commits should be newest first, got %#v", commits)
	}
	defaultLimitCommits, err := store.ListCommits(ctx, 0, nil)
	if err != nil {
		t.Fatalf("list commits default limit: %v", err)
	}
	if len(defaultLimitCommits) != 3 {
		t.Fatalf("default limit commits=%#v", defaultLimitCommits)
	}
	cursorCommits, err := store.ListCommits(ctx, 10, &CommitCursor{CommitNo: rollback.CommitNo})
	if err != nil {
		t.Fatalf("list commits after cursor: %v", err)
	}
	if len(cursorCommits) != 2 || cursorCommits[0].ID != second.ID || cursorCommits[1].ID != initial.ID {
		t.Fatalf("cursor commits mismatch: %#v", cursorCommits)
	}

	diff, err := store.UnifiedDiff(ctx, second.ID, initial.ID)
	if err != nil {
		t.Fatalf("diff: %v", err)
	}
	for _, want := range []string{"--- base", "+++ target", "-# 初始", "+# 二版", "-样品 A", "+样品 B"} {
		if !strings.Contains(diff, want) {
			t.Fatalf("diff missing %q:\n%s", want, diff)
		}
	}
	initialDiff, err := store.Diff(ctx, initial.ID, "")
	if err != nil {
		t.Fatalf("initial diff: %v", err)
	}
	if initialDiff.BaseCommitID != "" || initialDiff.OldContent != "" || initialDiff.NewContent != initial.ContentMarkdown {
		t.Fatalf("initial diff mismatch: %#v", initialDiff)
	}
}

func TestStoreRecordsFilesWithoutDeletePathAndReadsExactRows(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	if _, err := store.InitProject(ctx, "prj_files", "# 文件\n", "user:owner", "owner"); err != nil {
		t.Fatalf("init project: %v", err)
	}

	first := FileRecord{
		ID:                "fil_1",
		OriginalName:      "raw data.csv",
		StoredName:        "fil_1-raw_data.csv",
		RelativePath:      "files/fil_1-raw_data.csv",
		SizeBytes:         12,
		SHA256:            "hash-one",
		MimeType:          "text/csv",
		UploaderSubjectID: "user:owner",
		UploaderUserID:    "owner",
		CreatedAt:         100,
	}
	second := FileRecord{
		ID:                "fil_2",
		OriginalName:      "report.pdf",
		StoredName:        "fil_2-report.pdf",
		RelativePath:      "files/fil_2-report.pdf",
		SizeBytes:         34,
		SHA256:            "hash-two",
		MimeType:          "application/pdf",
		UploaderSubjectID: "user:owner",
		UploaderUserID:    "owner",
		CreatedAt:         200,
	}
	if err := store.AddFile(ctx, first); err != nil {
		t.Fatalf("add first file: %v", err)
	}
	if err := store.AddFile(ctx, second); err != nil {
		t.Fatalf("add second file: %v", err)
	}

	files, err := store.ListFiles(ctx, 100, nil)
	if err != nil {
		t.Fatalf("list files: %v", err)
	}
	if len(files) != 2 || files[0] != second || files[1] != first {
		t.Fatalf("files should be exact newest-first rows, got %#v", files)
	}
	defaultLimitFiles, err := store.ListFiles(ctx, 0, nil)
	if err != nil {
		t.Fatalf("list files default limit: %v", err)
	}
	if len(defaultLimitFiles) != 2 {
		t.Fatalf("default limit files=%#v", defaultLimitFiles)
	}
	cursorFiles, err := store.ListFiles(ctx, 10, &FileCursor{CreatedAt: second.CreatedAt, ID: second.ID})
	if err != nil {
		t.Fatalf("list files after cursor: %v", err)
	}
	if len(cursorFiles) != 1 || cursorFiles[0] != first {
		t.Fatalf("cursor files mismatch: %#v", cursorFiles)
	}

	got, err := store.FileByID(ctx, "fil_1")
	if err != nil {
		t.Fatalf("file by id: %v", err)
	}
	if got != first {
		t.Fatalf("file by id mismatch: got %#v want %#v", got, first)
	}
	if err := store.RemoveFile(ctx, first.ID); err != nil {
		t.Fatalf("remove file: %v", err)
	}
	if _, err := store.FileByID(ctx, first.ID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("removed file error=%v, want sql.ErrNoRows", err)
	}
	files, err = store.ListFiles(ctx, 100, nil)
	if err != nil {
		t.Fatalf("list files after remove: %v", err)
	}
	if len(files) != 1 || files[0] != second {
		t.Fatalf("files after remove mismatch: %#v", files)
	}
	if _, err := store.FileByID(ctx, "missing"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("missing file error=%v, want sql.ErrNoRows", err)
	}
}

func TestStoreCommitDefaultsAndClosedStoreErrors(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)
	initial, err := store.InitProject(ctx, "prj_defaults", "# Defaults\n", "user:owner", "owner")
	if err != nil {
		t.Fatalf("init project: %v", err)
	}
	second, err := store.Commit(ctx, initial.ID, "# Defaults\nv2\n", "   ", "user:owner", "owner")
	if err != nil {
		t.Fatalf("commit with blank message: %v", err)
	}
	if second.Message != "update document" || second.ParentCommitID != initial.ID || second.CommitNo != 2 {
		t.Fatalf("default commit mismatch: %#v", second)
	}
	if _, err := store.Rollback(ctx, "cmt_missing", second.ID, "", "user:owner", "owner"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("rollback missing target error=%v, want sql.ErrNoRows", err)
	}

	closed, err := Open(filepath.Join(t.TempDir(), "closed.sqlite"))
	if err != nil {
		t.Fatalf("open closed store: %v", err)
	}
	if err := closed.Close(); err != nil {
		t.Fatalf("close store: %v", err)
	}
	if _, err := closed.InitProject(ctx, "prj_closed", "# Closed\n", "user:owner", "owner"); err == nil {
		t.Fatal("InitProject on closed store error=nil, want error")
	}
	if _, err := closed.ListCommits(ctx, 10, nil); err == nil {
		t.Fatal("ListCommits on closed store error=nil, want error")
	}
	if _, err := closed.Commit(ctx, initial.ID, "# Closed\n", "", "user:owner", "owner"); err == nil {
		t.Fatal("Commit on closed store error=nil, want error")
	}
}

func TestOpenRejectsDirectoryPath(t *testing.T) {
	if store, err := Open(t.TempDir()); err == nil {
		store.Close()
		t.Fatal("open directory path should fail")
	}
}

func TestValidateExistingAcceptsCurrentSchemaAndRejectsInvalidStores(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "valid.sqlite")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("open valid store: %v", err)
	}
	if _, err := store.InitProject(ctx, "prj_valid", "# Valid\n", "user:owner", "owner"); err != nil {
		store.Close()
		t.Fatalf("init valid project: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close valid store: %v", err)
	}
	if err := ValidateExisting(path); err != nil {
		t.Fatalf("validate current schema: %v", err)
	}

	noHeadPath := filepath.Join(t.TempDir(), "no-head.sqlite")
	noHead, err := Open(noHeadPath)
	if err != nil {
		t.Fatalf("open no-head store: %v", err)
	}
	if err := noHead.Close(); err != nil {
		t.Fatalf("close no-head store: %v", err)
	}
	if err := ValidateExisting(noHeadPath); !errors.Is(err, ErrInvalidSchema) {
		t.Fatalf("no-head validation error=%v, want ErrInvalidSchema", err)
	}

	badVersionPath := filepath.Join(t.TempDir(), "bad-version.sqlite")
	badVersion, err := Open(badVersionPath)
	if err != nil {
		t.Fatalf("open bad-version store: %v", err)
	}
	if _, err := badVersion.InitProject(ctx, "prj_bad_version", "# Bad Version\n", "user:owner", "owner"); err != nil {
		badVersion.Close()
		t.Fatalf("init bad-version project: %v", err)
	}
	if _, err := badVersion.db.Exec(`UPDATE project_meta SET value='999' WHERE key='schema_version'`); err != nil {
		badVersion.Close()
		t.Fatalf("set bad schema version: %v", err)
	}
	if err := badVersion.Close(); err != nil {
		t.Fatalf("close bad-version store: %v", err)
	}
	if err := ValidateExisting(badVersionPath); !errors.Is(err, ErrInvalidSchema) {
		t.Fatalf("bad-version validation error=%v, want ErrInvalidSchema", err)
	}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "project.sqlite"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Fatalf("close store: %v", err)
		}
	})
	return store
}
