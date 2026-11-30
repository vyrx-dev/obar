package wallpaper

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStateRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "obar", "wallpaper.json")
	want := State{Path: "/home/me/Pictures/Wallpapers/a.png"}
	if err := SaveState(path, want); err != nil {
		t.Fatalf("SaveState: %v", err)
	}
	if got := LoadState(path); got != want {
		t.Fatalf("LoadState = %+v, want %+v", got, want)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("state file: %v", err)
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "wallpaper.json" {
		t.Fatalf("state directory = %v, want only wallpaper.json", entries)
	}
}

func TestLoadStateMissingCorruptAndEmpty(t *testing.T) {
	dir := t.TempDir()
	if got := LoadState(filepath.Join(dir, "missing.json")); got != (State{}) {
		t.Errorf("missing state = %+v, want empty", got)
	}
	corrupt := filepath.Join(dir, "corrupt.json")
	if err := os.WriteFile(corrupt, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadState(corrupt); got != (State{}) {
		t.Errorf("corrupt state = %+v, want empty", got)
	}
	empty := filepath.Join(dir, "empty.json")
	if err := os.WriteFile(empty, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadState(empty); got != (State{}) {
		t.Errorf("empty object state = %+v, want empty", got)
	}
}

func TestStatePathUsesXdgCache(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", "/tmp/cache-root")
	path, err := StatePath()
	if err != nil {
		t.Fatalf("StatePath: %v", err)
	}
	if want := filepath.Join("/tmp/cache-root", "obar", "wallpaper.json"); path != want {
		t.Fatalf("StatePath = %q, want %q", path, want)
	}
}
