package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/notify"
	"github.com/vyrx-dev/obar/internal/wallpaper"
)

type fakeWallpaperApplier struct {
	calls []string
	paths []string
	err   error
}

func (f *fakeWallpaperApplier) Apply(output, path string) error {
	f.calls = append(f.calls, output)
	f.paths = append(f.paths, path)
	return f.err
}

func writeCommandWallpaper(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	writeTestWallpaper(t, dir, name)
	return path
}

func TestRunWallpaperChangeAppliesEveryOutputAndSavesState(t *testing.T) {
	dir := t.TempDir()
	writeCommandWallpaper(t, dir, "a.png")
	b := writeCommandWallpaper(t, dir, "b.png")
	statePath := filepath.Join(t.TempDir(), "obar", "wallpaper.json")
	if err := wallpaper.SaveState(statePath, wallpaper.State{Path: b}); err != nil {
		t.Fatal(err)
	}
	configHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configHome)

	applier := &fakeWallpaperApplier{}
	chosen, err := runWallpaperChange(applier, []string{dir}, statePath, []string{"eDP-1", "HDMI-A-1"}, "next", "")
	if err != nil {
		t.Fatalf("runWallpaperChange: %v", err)
	}
	want := filepath.Join(dir, "a.png")
	if chosen != want {
		t.Fatalf("chosen = %q, want %q (next wraps)", chosen, want)
	}
	if len(applier.calls) != 2 || applier.calls[0] != "eDP-1" || applier.calls[1] != "HDMI-A-1" {
		t.Fatalf("apply calls = %v, want both outputs", applier.calls)
	}
	for _, path := range applier.paths {
		if path != want {
			t.Fatalf("applied %q, want %q", path, want)
		}
	}
	if got := wallpaper.LoadState(statePath).Path; got != want {
		t.Fatalf("saved state = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(configHome, "obar", "config.toml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a wallpaper change wrote config.toml: %v", err)
	}
}

func TestRunWallpaperChangeEdgesAndSet(t *testing.T) {
	dir := t.TempDir()
	a := writeCommandWallpaper(t, dir, "a.png")
	b := writeCommandWallpaper(t, dir, "b.png")
	statePath := filepath.Join(t.TempDir(), "wallpaper.json")

	applier := &fakeWallpaperApplier{}
	chosen, err := runWallpaperChange(applier, []string{dir}, statePath, []string{"eDP-1"}, "prev", "")
	if err != nil {
		t.Fatalf("prev: %v", err)
	}
	if chosen != b {
		t.Fatalf("prev without state = %q, want the last file %q", chosen, b)
	}
	chosen, err = runWallpaperChange(applier, []string{dir}, statePath, []string{"eDP-1"}, "next", "")
	if err != nil {
		t.Fatalf("next: %v", err)
	}
	if chosen != a {
		t.Fatalf("next = %q, want the first file %q", chosen, a)
	}
	chosen, err = runWallpaperChange(applier, []string{dir}, statePath, []string{"eDP-1"}, "set", "1")
	if err != nil {
		t.Fatalf("set: %v", err)
	}
	if chosen != b {
		t.Fatalf("set 1 = %q, want %q", chosen, b)
	}
	if _, err := runWallpaperChange(applier, []string{dir}, statePath, []string{"eDP-1"}, "set", "9"); err == nil {
		t.Fatal("set 9 accepted an out-of-range index")
	}
}

func TestRunWallpaperChangeEmptyAndFailure(t *testing.T) {
	empty := t.TempDir()
	applier := &fakeWallpaperApplier{}
	if _, err := runWallpaperChange(applier, []string{empty}, filepath.Join(t.TempDir(), "wallpaper.json"), []string{"eDP-1"}, "next", ""); err == nil {
		t.Fatal("empty directory reported success")
	}
	if len(applier.calls) != 0 {
		t.Fatal("empty directory applied something")
	}

	dir := t.TempDir()
	a := writeCommandWallpaper(t, dir, "a.png")
	writeCommandWallpaper(t, dir, "b.png")
	statePath := filepath.Join(t.TempDir(), "wallpaper.json")
	if err := wallpaper.SaveState(statePath, wallpaper.State{Path: a}); err != nil {
		t.Fatal(err)
	}
	failing := &fakeWallpaperApplier{err: errors.New("wallpaper: swaybg: not found")}
	if _, err := runWallpaperChange(failing, []string{dir}, statePath, []string{"eDP-1"}, "next", ""); err == nil {
		t.Fatal("a failed apply reported success")
	}
	if got := wallpaper.LoadState(statePath).Path; got != a {
		t.Fatalf("state moved to %q after a failed apply, want %q", got, a)
	}
}

func TestRestoreWallpaper(t *testing.T) {
	dir := t.TempDir()
	a := writeCommandWallpaper(t, dir, "a.png")
	statePath := filepath.Join(t.TempDir(), "wallpaper.json")
	if err := wallpaper.SaveState(statePath, wallpaper.State{Path: a}); err != nil {
		t.Fatal(err)
	}

	applier := &fakeWallpaperApplier{}
	var logged []string
	restoreWallpaper(applier, []string{dir}, statePath, []string{"eDP-1", "HDMI-A-1"}, func(format string, args ...any) {
		logged = append(logged, format)
	})
	if len(applier.calls) != 2 || applier.paths[0] != a || applier.paths[1] != a {
		t.Fatalf("restore applied %v %v, want %q to both outputs", applier.calls, applier.paths, a)
	}
	if len(logged) != 0 {
		t.Fatalf("restore logged %v on success", logged)
	}

	// The restore path is a refresh, not a user change: its completion reports
	// changed=false and must not post.
	posted := 0
	notifier := localNotifier{
		add: func(uint32, notify.Content, time.Time) uint32 {
			posted++
			return 1
		},
		sync: func() {},
	}
	if _, ok := notifyWallpaperChange(notifier, 0, a, false, nil); ok {
		t.Fatal("startup restore completion posted a notification")
	}
	if posted != 0 {
		t.Fatalf("startup restore posted %d notifications", posted)
	}

	// A deleted file is not restored and logs once.
	if err := os.Remove(a); err != nil {
		t.Fatal(err)
	}
	applier = &fakeWallpaperApplier{}
	logged = nil
	restoreWallpaper(applier, []string{dir}, statePath, []string{"eDP-1"}, func(format string, args ...any) {
		logged = append(logged, format)
	})
	if len(applier.calls) != 0 {
		t.Fatal("restore applied a deleted file")
	}
	if len(logged) != 1 || !strings.Contains(logged[0], "is gone") {
		t.Fatalf("restore log = %v, want one gone line", logged)
	}

	// A missing swaybg is attempted, fails and logs; the bar continues.
	if err := wallpaper.SaveState(statePath, wallpaper.State{Path: a}); err != nil {
		t.Fatal(err)
	}
	writeCommandWallpaper(t, dir, "a.png")
	failing := &fakeWallpaperApplier{err: errors.New("wallpaper: swaybg: not found")}
	logged = nil
	restoreWallpaper(failing, []string{dir}, statePath, []string{"eDP-1"}, func(format string, args ...any) {
		logged = append(logged, format)
	})
	if len(failing.calls) != 1 {
		t.Fatal("restore did not try the missing swaybg output")
	}
	if len(logged) != 1 || !strings.Contains(logged[0], "restore") {
		t.Fatalf("restore log = %v, want one failure line", logged)
	}

	// No state, no work.
	applier = &fakeWallpaperApplier{}
	restoreWallpaper(applier, []string{dir}, filepath.Join(t.TempDir(), "missing.json"), []string{"eDP-1"}, func(string, ...any) {})
	if len(applier.calls) != 0 {
		t.Fatal("restore ran without a state file")
	}
}

func TestSaveWallpaperState(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "obar", "wallpaper.json")
	saveWallpaperState(statePath, "/w/a.png", func(string, ...any) {})
	if got := wallpaper.LoadState(statePath).Path; got != "/w/a.png" {
		t.Fatalf("saved state = %q, want /w/a.png", got)
	}
	// An unavailable state path is a no-op, not a crash.
	saveWallpaperState("", "/w/b.png", func(string, ...any) {})
}

func TestListFindsOnlyRealWallpapers(t *testing.T) {
	dir := t.TempDir()
	writeTestWallpaper(t, dir, "one.png")
	if err := os.WriteFile(filepath.Join(dir, "readme.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	files, err := wallpaper.List(t.Context(), []string{dir})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].Name != "one.png" {
		t.Fatalf("List = %+v, want one.png", files)
	}
}
