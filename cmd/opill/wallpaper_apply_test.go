package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/wallpaper"
)

type fakeWallpaperApplier struct {
	mu    sync.Mutex
	calls []string
	paths []string
	fail  map[string]error
}

func (f *fakeWallpaperApplier) Apply(output, path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, output)
	f.paths = append(f.paths, path)
	if f.fail != nil {
		if err := f.fail[output]; err != nil {
			return err
		}
	}
	return nil
}

func TestWallpaperMutationGateSingleFlightAndContention(t *testing.T) {
	gate := &wallpaperMutationGate{}
	if gate.Busy() {
		t.Fatal("fresh gate reported busy")
	}
	if !gate.tryBegin() {
		t.Fatal("first mutation was refused")
	}
	if !gate.Busy() {
		t.Fatal("gate did not report busy after begin")
	}
	if gate.tryBegin() {
		t.Fatal("second concurrent mutation was admitted")
	}
	gate.end()
	if gate.Busy() || !gate.tryBegin() {
		t.Fatal("gate stayed busy after completion")
	}
	gate.end()

	// Busy contention is visible to an IPC caller without running mutation work.
	gate.tryBegin()
	if gate.tryBegin() {
		t.Fatal("blocked IPC mutation began")
	}
	gate.end()
}

func TestValidateInteractiveWallpaperApplyOutputsAndErrors(t *testing.T) {
	if ok, _ := validateInteractiveWallpaperRequest(nil, wallpaperApplyRequest{Session: 1, ID: 2, Path: "/w/a.png"}); ok {
		t.Fatal("nil island accepted interactive request")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "wall.png")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := validateWallpaperApplyOutputs(nil, []string{dir}, path); err == nil || !strings.Contains(err.Error(), "no outputs") {
		t.Fatalf("empty outputs error = %v", err)
	}
	if err := validateWallpaperApplyOutputs([]string{"eDP-1"}, []string{dir}, filepath.Join(dir, "missing.png")); err == nil {
		t.Fatal("missing file validated")
	}
	if err := validateWallpaperApplyOutputs([]string{"eDP-1"}, []string{dir}, path); err != nil {
		t.Fatalf("valid output/path rejected: %v", err)
	}
	if got := conciseWallpaperError(context.DeadlineExceeded); got != "wallpaper change timed out" {
		t.Fatalf("timeout message = %q", got)
	}
	if got := conciseWallpaperError(errors.New("wallpaper: swaybg: not found")); !strings.Contains(got, "swaybg") {
		t.Fatalf("concise error = %q", got)
	}
}

func TestExecuteInteractiveWallpaperApplySharedPipeline(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.png")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(t.TempDir(), "wallpaper.json")
	applier := &fakeWallpaperApplier{}
	if applyErr, stateErr := executeInteractiveWallpaperApply(applier, statePath, []string{"eDP-1", "HDMI-A-1"}, path); applyErr != nil || stateErr != nil {
		t.Fatalf("apply = %v / state %v", applyErr, stateErr)
	}
	if len(applier.calls) != 2 || applier.paths[0] != path || applier.paths[1] != path {
		t.Fatalf("apply calls = %v paths = %v", applier.calls, applier.paths)
	}
	if got := wallpaper.LoadState(statePath).Path; got != path {
		t.Fatalf("saved state = %q, want %q", got, path)
	}

	// Empty outputs fail before touching the applier.
	applier = &fakeWallpaperApplier{}
	if applyErr, _ := executeInteractiveWallpaperApply(applier, statePath, nil, path); applyErr == nil {
		t.Fatal("empty output list succeeded")
	}
	if len(applier.calls) != 0 {
		t.Fatal("empty output list called applier")
	}
}

func TestExecuteInteractiveWallpaperApplyStateSaveFailureStillApplied(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.png")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	stateDir := t.TempDir()
	statePath := filepath.Join(stateDir, "wallpaper.json")
	if err := os.WriteFile(statePath+".lock", []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stateDir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(stateDir, 0o755)
	applier := &fakeWallpaperApplier{}
	applyErr, stateErr := executeInteractiveWallpaperApply(applier, statePath, []string{"eDP-1"}, path)
	if applyErr != nil {
		t.Fatalf("apply failed when only state save was unwritable: %v", applyErr)
	}
	if stateErr == nil {
		t.Fatal("unwritable state path reported no state error")
	}
	if len(applier.calls) != 1 {
		t.Fatalf("apply calls = %v, want one", applier.calls)
	}
}

func TestExecuteInteractiveWallpaperApplyPartialOutputFailureKeepsState(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.png")
	newPath := filepath.Join(dir, "new.png")
	for _, path := range []string{oldPath, newPath} {
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	statePath := filepath.Join(t.TempDir(), "wallpaper.json")
	if err := wallpaper.SaveState(statePath, wallpaper.State{Path: oldPath}); err != nil {
		t.Fatal(err)
	}
	applier := &fakeWallpaperApplier{fail: map[string]error{"HDMI-A-1": errors.New("output rejected")}}
	applyErr, stateErr := executeInteractiveWallpaperApply(applier, statePath, []string{"eDP-1", "HDMI-A-1"}, newPath)
	if applyErr == nil || !strings.Contains(applyErr.Error(), "output rejected") {
		t.Fatalf("partial failure applyErr = %v", applyErr)
	}
	if stateErr != nil {
		t.Fatalf("partial failure stateErr = %v", stateErr)
	}
	// Both outputs were attempted; state remains the previous successfully
	// applied path.
	if len(applier.calls) != 2 {
		t.Fatalf("partial failure attempted %v, want both outputs", applier.calls)
	}
	if got := wallpaper.LoadState(statePath).Path; got != oldPath {
		t.Fatalf("state after partial failure = %q, want %q", got, oldPath)
	}
}

func TestExecuteWallpaperChangeRoutesIPCResultAndLateCompletionGate(t *testing.T) {
	dir := t.TempDir()
	writeCommandWallpaperForApplyTest(t, dir, "a.png")
	b := writeCommandWallpaperForApplyTest(t, dir, "b.png")
	statePath := filepath.Join(t.TempDir(), "wallpaper.json")
	if err := wallpaper.SaveState(statePath, wallpaper.State{Path: b}); err != nil {
		t.Fatal(err)
	}
	applier := &fakeWallpaperApplier{}
	result, err := executeWallpaperChange(context.Background(), applier, []string{dir}, statePath, []string{"eDP-1"}, "next", "")
	if err != nil {
		t.Fatalf("change: %v", err)
	}
	if result.Path != filepath.Join(dir, "a.png") || !result.Changed {
		t.Fatalf("change result = %+v", result)
	}
	if got := wallpaper.LoadState(statePath).Path; got != result.Path {
		t.Fatalf("change state = %q, want %q", got, result.Path)
	}

	// The gate remains held until the main loop processes a late completion,
	// even if the picker closed/reopened while the mutation was in flight.
	gate := &wallpaperMutationGate{}
	if !gate.tryBegin() {
		t.Fatal("mutation gate refused first")
	}
	resultCh := make(chan wallpaperMutationResult, 1)
	go func() {
		resultCh <- wallpaperMutationResult{
			interactive: true,
			session:     4,
			applyID:     2,
			path:        result.Path,
			sequence:    1,
		}
		// A late completion arrives after the picker switched to session 5.
	}()
	select {
	case completion := <-resultCh:
		if completion.session != 4 || completion.applyID != 2 || completion.path != result.Path {
			t.Fatalf("late completion = %+v", completion)
		}
		if gate.tryBegin() {
			t.Fatal("gate released before late completion was consumed")
		}
		gate.end()
	case <-time.After(time.Second):
		t.Fatal("late completion did not arrive")
	}
}

func writeCommandWallpaperForApplyTest(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	data := tinyPNGBytes(t, 8, 5)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
