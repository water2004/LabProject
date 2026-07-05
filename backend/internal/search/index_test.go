package search

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlainMarkdownStripsSyntaxAndCollapsesWhitespace(t *testing.T) {
	input := "# Title\n\n- **Alpha** `beta`\n[docs](https://example.com) > quote"
	got := PlainMarkdown(input)
	want := "Title - Alpha beta docs https://example.com quote"
	if got != want {
		t.Fatalf("PlainMarkdown=%q, want %q", got, want)
	}
}

func TestNilIndexIsNoop(t *testing.T) {
	var idx *Index
	if err := idx.Close(); err != nil {
		t.Fatalf("nil Close err=%v, want nil", err)
	}
	if err := idx.Index(Document{ProjectID: "prj_nil"}); err != nil {
		t.Fatalf("nil Index err=%v, want nil", err)
	}
	has, err := idx.Has("prj_nil")
	if err != nil || has {
		t.Fatalf("nil Has has=%v err=%v, want false nil", has, err)
	}
	results, err := idx.Search("alpha", 10)
	if err != nil || results != nil {
		t.Fatalf("nil Search results=%#v err=%v, want nil nil", results, err)
	}
}

func TestIndexSearchHasAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.bleve")
	idx, err := Open(path)
	if err != nil {
		t.Fatalf("Open index: %v", err)
	}
	doc := Document{
		ProjectID:        "prj_alpha",
		ProjectName:      "Alpha Project",
		OwnerUserID:      "usr_owner",
		OwnerDisplayName: "Owner One",
		HeadCommitID:     "cmt_head",
		HeadCommitNo:     7,
		Title:            "Alpha Project",
		Content:          "flow cytometry alpha beta sample",
		UpdatedAt:        123456789,
	}
	if err := idx.Index(doc); err != nil {
		t.Fatalf("Index document: %v", err)
	}
	has, err := idx.Has(doc.ProjectID)
	if err != nil || !has {
		t.Fatalf("Has indexed project has=%v err=%v, want true nil", has, err)
	}
	has, err = idx.Has("prj_missing")
	if err != nil || has {
		t.Fatalf("Has missing project has=%v err=%v, want false nil", has, err)
	}
	results, err := idx.Search("alpha", 0)
	if err != nil {
		t.Fatalf("Search alpha: %v", err)
	}
	if len(results) != 1 {
		t.Fatalf("Search alpha result count=%d, want 1: %#v", len(results), results)
	}
	got := results[0]
	if got.ProjectID != doc.ProjectID || got.ProjectName != doc.ProjectName ||
		got.OwnerDisplayName != doc.OwnerDisplayName || got.HeadCommitID != doc.HeadCommitID ||
		got.UpdatedAt != doc.UpdatedAt {
		t.Fatalf("Search fields=%#v, want document metadata %#v", got, doc)
	}
	if got.Rank <= 0 {
		t.Fatalf("Search rank=%f, want positive", got.Rank)
	}
	if err := idx.Close(); err != nil {
		t.Fatalf("Close index: %v", err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatalf("reopen index: %v", err)
	}
	defer reopened.Close()
	has, err = reopened.Has(doc.ProjectID)
	if err != nil || !has {
		t.Fatalf("reopened Has has=%v err=%v, want true nil", has, err)
	}
}

func TestOpenRebuildsCorruptIndexPath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "projects.bleve")
	if err := os.WriteFile(path, []byte("not a bleve index"), 0o644); err != nil {
		t.Fatalf("write corrupt index placeholder: %v", err)
	}

	idx, err := Open(path)
	if err != nil {
		t.Fatalf("Open corrupt path should rebuild: %v", err)
	}
	defer idx.Close()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat rebuilt index path: %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("rebuilt index path is file, want directory")
	}
	if err := idx.Index(Document{ProjectID: "prj_rebuilt", Title: "rebuilt", Content: "rebuilt token"}); err != nil {
		t.Fatalf("index into rebuilt index: %v", err)
	}
	has, err := idx.Has("prj_rebuilt")
	if err != nil || !has {
		t.Fatalf("rebuilt Has has=%v err=%v, want true nil", has, err)
	}
}
