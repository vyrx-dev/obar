package wallpaper

import (
	"context"
	"image/color"
	"os"
	"path/filepath"
	"testing"
)

func TestListReturnsTheSortedScannedFiles(t *testing.T) {
	dir := t.TempDir()
	writeTestPNG(t, filepath.Join(dir, "b.png"), 4, 4, color.RGBA{0xff, 0, 0, 0xff})
	writeTestPNG(t, filepath.Join(dir, "a.png"), 4, 4, color.RGBA{0, 0xff, 0, 0xff})
	writeTestPNG(t, filepath.Join(dir, "skip.txt"), 4, 4, color.RGBA{0, 0, 0xff, 0xff})
	// A broken image must be skipped by the same scan the picker uses.
	if err := os.WriteFile(filepath.Join(dir, "broken.png"), []byte("nope"), 0o644); err != nil {
		t.Fatal(err)
	}

	files, err := List(context.Background(), []string{dir})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(files) != 2 {
		t.Fatalf("List returned %d files, want 2: %+v", len(files), files)
	}
	if files[0].Name != "a.png" || files[1].Name != "b.png" {
		t.Fatalf("List order = %q,%q, want a.png then b.png", files[0].Name, files[1].Name)
	}
}

func TestListMissingDirectory(t *testing.T) {
	if _, err := List(context.Background(), []string{filepath.Join(t.TempDir(), "missing")}); err == nil {
		t.Fatal("List accepted a missing directory")
	}
}

func TestInRoots(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.png")
	writeTestPNG(t, path, 2, 2, color.White)
	other := t.TempDir()
	otherPath := filepath.Join(other, "b.png")
	writeTestPNG(t, otherPath, 2, 2, color.White)

	if !InRoots(path, []string{other, dir}) {
		t.Errorf("InRoots missed %s in %s", path, dir)
	}
	if InRoots(path, []string{other}) {
		t.Errorf("InRoots accepted a path outside the roots")
	}
	if InRoots(otherPath, []string{dir}) {
		t.Errorf("InRoots accepted a path from another root")
	}
	if InRoots(filepath.Join(dir, "missing.png"), []string{dir}) {
		t.Errorf("InRoots accepted a missing file")
	}
	if InRoots("", []string{dir}) {
		t.Errorf("InRoots accepted an empty path")
	}
}
