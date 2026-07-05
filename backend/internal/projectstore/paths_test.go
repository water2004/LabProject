package projectstore

import (
	"path/filepath"
	"testing"
)

func TestProjectWorkspacePathsAreDerivedFromStorageKey(t *testing.T) {
	storageDir := filepath.Join("var", "labproject")
	storageKey := "prj_123"

	if got, want := ProjectsRoot(storageDir), filepath.Join(storageDir, "projects"); got != want {
		t.Fatalf("ProjectsRoot=%q, want %q", got, want)
	}
	if got, want := ProjectRoot(storageDir, storageKey), filepath.Join(storageDir, "projects", storageKey); got != want {
		t.Fatalf("ProjectRoot=%q, want %q", got, want)
	}
	if got, want := SQLitePath(storageDir, storageKey), filepath.Join(storageDir, "projects", storageKey, "project.sqlite"); got != want {
		t.Fatalf("SQLitePath=%q, want %q", got, want)
	}
	if got, want := FilesDir(storageDir, storageKey), filepath.Join(storageDir, "projects", storageKey, "files"); got != want {
		t.Fatalf("FilesDir=%q, want %q", got, want)
	}
	if got, want := FileRelativePath("fil_1-report.txt"), "files/fil_1-report.txt"; got != want {
		t.Fatalf("FileRelativePath=%q, want %q", got, want)
	}
	if got, want := FilePath(storageDir, storageKey, "fil_1-report.txt"), filepath.Join(storageDir, "projects", storageKey, "files", "fil_1-report.txt"); got != want {
		t.Fatalf("FilePath=%q, want %q", got, want)
	}
}
