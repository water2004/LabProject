package backup

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestCreateZipAndAddPathErrorBoundaries(t *testing.T) {
	storageFile := filepath.Join(t.TempDir(), "storage-is-file")
	if err := os.WriteFile(storageFile, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("write storage file: %v", err)
	}
	if _, err := (Service{StorageDir: storageFile}).createZip("bad-*.zip", Manifest{}, nil); err == nil {
		t.Fatal("createZip with file storage root error=nil, want filesystem error")
	}
	if _, err := (Service{StorageDir: t.TempDir()}).createZip(filepath.Join("missing", "bad-*.zip"), Manifest{}, nil); err == nil {
		t.Fatal("createZip with missing pattern parent error=nil, want temp file error")
	}

	var missing bytes.Buffer
	zw := zip.NewWriter(&missing)
	if err := addPath(zw, filepath.Join(t.TempDir(), "missing"), "projects/prj_missing"); err != nil {
		t.Fatalf("add missing root: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close missing-root zip: %v", err)
	}
	reader, err := zip.NewReader(bytes.NewReader(missing.Bytes()), int64(missing.Len()))
	if err != nil {
		t.Fatalf("read missing-root zip: %v", err)
	}
	if len(reader.File) != 0 {
		t.Fatalf("missing root zip entries=%#v, want none", reader.File)
	}
}

func TestExtractProjectCreatesDirectoriesAndFiles(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	dir := &zip.FileHeader{Name: "projects/prj_zip/nested/"}
	dir.SetMode(os.ModeDir | 0o755)
	if _, err := zw.CreateHeader(dir); err != nil {
		t.Fatalf("create dir header: %v", err)
	}
	w, err := zw.Create("projects/prj_zip/nested/data.txt")
	if err != nil {
		t.Fatalf("create file header: %v", err)
	}
	if _, err := w.Write([]byte("zip data")); err != nil {
		t.Fatalf("write file payload: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}

	reader, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatalf("open zip: %v", err)
	}
	dest := t.TempDir()
	if err := extractProject(reader, "prj_zip", dest); err != nil {
		t.Fatalf("extract project: %v", err)
	}
	info, err := os.Stat(filepath.Join(dest, "nested"))
	if err != nil || !info.IsDir() {
		t.Fatalf("nested dir info=%#v err=%v, want directory", info, err)
	}
	data, err := os.ReadFile(filepath.Join(dest, "nested", "data.txt"))
	if err != nil {
		t.Fatalf("read extracted file: %v", err)
	}
	if string(data) != "zip data" {
		t.Fatalf("extracted data=%q, want zip data", string(data))
	}
}
