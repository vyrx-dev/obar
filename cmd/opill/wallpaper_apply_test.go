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
	"unicode/utf8"

	"github.com/vyrx-dev/obar/internal/island"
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
	if _, ok, _ := validateInteractiveWallpaperRequest(nil, wallpaperApplyRequest{Session: 1, ID: 2, Path: "/w/a.png"}); ok {
		t.Fatal("nil island accepted interactive request")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "wall.png")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := wallpaper.ValidateSource(path, []string{dir}, info.Size(), info.ModTime().UnixNano()); err != nil {
		t.Fatalf("valid source rejected: %v", err)
	}
	if err := wallpaper.ValidateSource(filepath.Join(dir, "missing.png"), []string{dir}, info.Size(), info.ModTime().UnixNano()); err == nil {
		t.Fatal("missing file validated")
	}
	if err := wallpaper.ValidateSource(path, []string{dir}, info.Size()+1, info.ModTime().UnixNano()); err == nil {
		t.Fatal("metadata mismatch accepted")
	}
	if err := wallpaper.ValidateSource(path, []string{t.TempDir()}, info.Size(), info.ModTime().UnixNano()); err == nil {
		t.Fatal("outside-root file accepted")
	}
	if got := conciseWallpaperError(context.DeadlineExceeded); got != "wallpaper change timed out" {
		t.Fatalf("timeout message = %q", got)
	}
	if got := conciseWallpaperError(errors.New("wallpaper: swaybg: not found")); !strings.Contains(got, "swaybg") {
		t.Fatalf("concise error = %q", got)
	}
	// Truncation never splits a UTF-8 sequence.
	long := "wallpaper: " + strings.Repeat("é", 80)
	got := conciseWallpaperError(errors.New(long))
	if !utf8.ValidString(got) || !strings.HasSuffix(got, "…") {
		t.Fatalf("truncated UTF-8 error = %q valid=%v", got, utf8.ValidString(got))
	}
}

func TestExecuteInteractiveWallpaperApplySharedPipeline(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.png")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(t.TempDir(), "wallpaper.json")
	applier := &fakeWallpaperApplier{}
	if applyErr, stateErr := executeInteractiveWallpaperApply(applier, statePath, []string{"eDP-1", "HDMI-A-1"}, path, []string{dir}, info.Size(), info.ModTime().UnixNano()); applyErr != nil || stateErr != nil {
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
	if applyErr, _ := executeInteractiveWallpaperApply(applier, statePath, nil, path, []string{dir}, info.Size(), info.ModTime().UnixNano()); applyErr == nil {
		t.Fatal("empty output list succeeded")
	}
	if len(applier.calls) != 0 {
		t.Fatal("empty output list called applier")
	}
	// Changed source metadata fails under the mutation lock before the applier.
	applier = &fakeWallpaperApplier{}
	if applyErr, _ := executeInteractiveWallpaperApply(applier, statePath, []string{"eDP-1"}, path, []string{dir}, info.Size()+1, info.ModTime().UnixNano()); applyErr == nil {
		t.Fatal("changed metadata succeeded")
	}
	if len(applier.calls) != 0 {
		t.Fatal("changed metadata called applier")
	}
	// Symlink replacement is rejected.
	link := filepath.Join(dir, "link.png")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	applier = &fakeWallpaperApplier{}
	if applyErr, _ := executeInteractiveWallpaperApply(applier, statePath, []string{"eDP-1"}, link, []string{dir}, info.Size(), info.ModTime().UnixNano()); applyErr == nil {
		t.Fatal("symlink source accepted")
	}
	if len(applier.calls) != 0 {
		t.Fatal("symlink source called applier")
	}
}

func TestExecuteInteractiveWallpaperApplyStateSaveFailureStillApplied(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.png")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(path)
	if err != nil {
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
	applyErr, stateErr := executeInteractiveWallpaperApply(applier, statePath, []string{"eDP-1"}, path, []string{dir}, info.Size(), info.ModTime().UnixNano())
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
	info, err := os.Lstat(newPath)
	if err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(t.TempDir(), "wallpaper.json")
	if err := wallpaper.SaveState(statePath, wallpaper.State{Path: oldPath}); err != nil {
		t.Fatal(err)
	}
	applier := &fakeWallpaperApplier{fail: map[string]error{"HDMI-A-1": errors.New("output rejected")}}
	applyErr, stateErr := executeInteractiveWallpaperApply(applier, statePath, []string{"eDP-1", "HDMI-A-1"}, newPath, []string{dir}, info.Size(), info.ModTime().UnixNano())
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

func TestCompleteWallpaperApplyAtomicallyClosesOnlyMatchingReopenedSession(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	instance := island.NewHeadless(now)
	if got := instance.SetPanel(island.PanelWallpaper, now); got != island.PanelWallpaper {
		t.Fatalf("opening wallpaper = %v", got)
	}
	first := instance.WallpaperDemand()
	if !first.Open || first.Session == 0 {
		t.Fatalf("first session demand = %+v", first)
	}
	if !instance.CompleteWallpaperApply(first.Session, 0, "/w/first.png", "", now.Add(time.Second)) {
		t.Fatal("matching apply completion was rejected")
	}
	if instance.Panel() != island.PanelNone {
		t.Fatalf("matching completion left panel %v", instance.Panel())
	}
	// Reopen a fresh session before an older completion arrives.
	reopenAt := now.Add(2 * time.Second)
	if got := instance.SetPanel(island.PanelWallpaper, reopenAt); got != island.PanelWallpaper {
		t.Fatalf("reopening wallpaper = %v", got)
	}
	second := instance.WallpaperDemand()
	if second.Session == first.Session {
		t.Fatalf("reopen reused session %d", first.Session)
	}
	if instance.CompleteWallpaperApply(first.Session, 0, "/w/stale.png", "", reopenAt.Add(time.Second)) {
		t.Fatal("stale completion accepted for reopened session")
	}
	if instance.Panel() != island.PanelWallpaper || instance.WallpaperDemand().Session != second.Session {
		t.Fatalf("stale completion touched reopened session: panel=%v demand=%+v", instance.Panel(), instance.WallpaperDemand())
	}
	if !instance.CompleteWallpaperApply(second.Session, 0, "/w/second.png", "", reopenAt.Add(2*time.Second)) {
		t.Fatal("matching completion for reopened session rejected")
	}
	if instance.Panel() != island.PanelNone {
		t.Fatalf("matching reopened completion left panel %v", instance.Panel())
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
