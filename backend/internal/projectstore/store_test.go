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

	diff, err := store.UnifiedDiff(ctx, second.ID, initial.ID)
	if err != nil {
		t.Fatalf("diff: %v", err)
	}
	for _, want := range []string{"--- base", "+++ target", "-# 初始", "+# 二版", "-样品 A", "+样品 B"} {
		if !strings.Contains(diff, want) {
			t.Fatalf("diff missing %q:\n%s", want, diff)
		}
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

	got, err := store.FileByID(ctx, "fil_1")
	if err != nil {
		t.Fatalf("file by id: %v", err)
	}
	if got != first {
		t.Fatalf("file by id mismatch: got %#v want %#v", got, first)
	}
	if _, err := store.FileByID(ctx, "missing"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("missing file error=%v, want sql.ErrNoRows", err)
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
