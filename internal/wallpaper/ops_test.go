package wallpaper

import (
	"context"
	"errors"
	"image/color"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type appliedCall struct {
	output string
	path   string
}

type fakeApplier struct {
	mu      sync.Mutex
	applied []appliedCall
	active  map[string]string
	err     error
	applyFn func(output, path string) error
}

func (f *fakeApplier) Apply(output, path string) error {
	if f.applyFn != nil {
		if err := f.applyFn(output, path); err != nil {
			return err
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.applied = append(f.applied, appliedCall{output: output, path: path})
	if f.active == nil {
		f.active = make(map[string]string)
	}
	f.active[output] = path
	return nil
}

func (f *fakeApplier) IsActive(output, path string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.active[output] == path
}

func (f *fakeApplier) calls() []appliedCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]appliedCall(nil), f.applied...)
}

func TestApplyAllJoinsErrorsAndAppliesEveryOutput(t *testing.T) {
	boom := errors.New("boom")
	manager := &fakeApplier{applyFn: func(output, path string) error {
		if output == "HDMI-A-1" {
			return boom
		}
		return nil
	}}
	err := ApplyAll(manager, []string{"eDP-1", "HDMI-A-1", "DP-1"}, "/wallpapers/a.png")
	if !errors.Is(err, boom) {
		t.Fatalf("ApplyAll error = %v, want %v", err, boom)
	}
	// The error on one output must not skip the remaining outputs.
	if got := len(manager.calls()); got != 2 {
		t.Fatalf("successful Apply calls = %d, want 2", got)
	}
}

func TestRestoreSkipsAlreadyActiveAndOutsideRoots(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	a := filepath.Join(root, "a.png")
	b := filepath.Join(other, "b.png")
	writeTestPNG(t, a, 2, 2, color.White)
	writeTestPNG(t, b, 2, 2, color.White)
	statePath := filepath.Join(t.TempDir(), "state.json")

	t.Run("missing state", func(t *testing.T) {
		manager := &fakeApplier{}
		path, skipped, err := Restore(manager, []string{root}, statePath, []string{"eDP-1"})
		if err != nil || skipped || path != "" || len(manager.calls()) != 0 {
			t.Fatalf("Restore = (%q, %v, %v), calls=%v", path, skipped, err, manager.calls())
		}
	})

	t.Run("skips active output", func(t *testing.T) {
		if err := SaveState(statePath, State{Path: a}); err != nil {
			t.Fatal(err)
		}
		manager := &fakeApplier{active: map[string]string{"eDP-1": a}}
		path, skipped, err := Restore(manager, []string{root}, statePath, []string{"eDP-1", "HDMI-A-1"})
		if err != nil || skipped || path != a {
			t.Fatalf("Restore = (%q, %v, %v), want (%q, false, nil)", path, skipped, err, a)
		}
		want := []appliedCall{{output: "HDMI-A-1", path: a}}
		if got := manager.calls(); !reflect.DeepEqual(got, want) {
			t.Fatalf("applied = %v, want %v", got, want)
		}
	})

	t.Run("skips path outside roots", func(t *testing.T) {
		if err := SaveState(statePath, State{Path: b}); err != nil {
			t.Fatal(err)
		}
		manager := &fakeApplier{}
		path, skipped, err := Restore(manager, []string{root}, statePath, []string{"eDP-1"})
		if err != nil || !skipped || path != b {
			t.Fatalf("Restore = (%q, %v, %v), want (%q, true, nil)", path, skipped, err, b)
		}
		if got := manager.calls(); len(got) != 0 {
			t.Fatalf("applied = %v, want none", got)
		}
	})
}

func TestChangeSelectionAndState(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a.png")
	b := filepath.Join(root, "b.png")
	c := filepath.Join(root, "c.png")
	writeTestPNG(t, a, 2, 2, color.White)
	writeTestPNG(t, b, 2, 2, color.White)
	writeTestPNG(t, c, 2, 2, color.White)
	statePath := filepath.Join(t.TempDir(), "state.json")
	outputs := []string{"eDP-1", "HDMI-A-1"}

	manager := &fakeApplier{}
	next := func(verb, arg string) (ChangeResult, error) {
		return Change(context.Background(), manager, []string{root}, statePath, outputs, verb, arg)
	}

	result, err := next("next", "")
	if err != nil || result.Path != a || result.Previous != "" || !result.Changed || result.StateErr != nil {
		t.Fatalf("next from empty = %+v, %v", result, err)
	}
	if got := LoadState(statePath).Path; got != a {
		t.Fatalf("state = %q, want %q", got, a)
	}
	if got := len(manager.calls()); got != len(outputs) {
		t.Fatalf("Apply calls = %d, want %d", got, len(outputs))
	}

	result, err = next("next", "")
	if err != nil || result.Path != b || result.Previous != a || !result.Changed {
		t.Fatalf("next = %+v, %v", result, err)
	}
	result, err = next("prev", "")
	if err != nil || result.Path != a || result.Previous != b || !result.Changed {
		t.Fatalf("prev = %+v, %v", result, err)
	}
	result, err = next("random", "")
	if err != nil || result.Path == a || (result.Path != b && result.Path != c) || !result.Changed {
		t.Fatalf("random = %+v, %v", result, err)
	}
	result, err = next("set", "2")
	if err != nil || result.Path != c || result.StateErr != nil {
		t.Fatalf("set 2 = %+v, %v", result, err)
	}
	if got := LoadState(statePath).Path; got != c {
		t.Fatalf("state = %q, want %q", got, c)
	}

	for _, bad := range []string{"-1", "3", "x"} {
		if _, err := next("set", bad); err == nil {
			t.Fatalf("set %q accepted invalid index", bad)
		}
	}
	if _, err := next("bogus", ""); err == nil {
		t.Fatal("unknown command accepted")
	}

	emptyDir := t.TempDir()
	if _, err := Change(context.Background(), manager, []string{emptyDir}, statePath, outputs, "next", ""); err == nil {
		t.Fatal("empty wallpaper directory accepted")
	}
	if _, err := Change(context.Background(), manager, []string{root}, statePath, nil, "next", ""); err == nil {
		t.Fatal("empty output list accepted")
	}
}

func TestChangeApplyFailureDoesNotSaveState(t *testing.T) {
	root := t.TempDir()
	a := filepath.Join(root, "a.png")
	b := filepath.Join(root, "b.png")
	writeTestPNG(t, a, 2, 2, color.White)
	writeTestPNG(t, b, 2, 2, color.White)
	statePath := filepath.Join(t.TempDir(), "state.json")
	if err := SaveState(statePath, State{Path: a}); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	manager := &fakeApplier{applyFn: func(output, path string) error {
		return boom
	}}
	if _, err := Change(context.Background(), manager, []string{root}, statePath, []string{"eDP-1"}, "next", ""); !errors.Is(err, boom) {
		t.Fatalf("Change error = %v, want %v", err, boom)
	}
	if got := LoadState(statePath).Path; got != a {
		t.Fatalf("state = %q, want unchanged %q", got, a)
	}
}

func TestChangeSerializesConcurrentMutations(t *testing.T) {
	root := t.TempDir()
	paths := []string{
		filepath.Join(root, "a.png"),
		filepath.Join(root, "b.png"),
		filepath.Join(root, "c.png"),
	}
	for _, path := range paths {
		writeTestPNG(t, path, 2, 2, color.White)
	}
	statePath := filepath.Join(t.TempDir(), "state.json")

	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	manager := &fakeApplier{applyFn: func(output, path string) error {
		n := inFlight.Add(1)
		for {
			old := maxInFlight.Load()
			if n <= old || maxInFlight.CompareAndSwap(old, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		inFlight.Add(-1)
		return nil
	}}

	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make(chan ChangeResult, len(paths))
	errs := make(chan error, len(paths))
	for range paths {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			result, err := Change(context.Background(), manager, []string{root}, statePath, []string{"eDP-1"}, "next", "")
			results <- result
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent Change: %v", err)
		}
	}
	seen := make(map[string]bool)
	for result := range results {
		if seen[result.Path] {
			t.Fatalf("duplicate concurrent selection %q", result.Path)
		}
		seen[result.Path] = true
	}
	if !seen[paths[0]] || !seen[paths[1]] || !seen[paths[2]] {
		t.Fatalf("selections = %v, want each of %v", seen, paths)
	}
	if got := maxInFlight.Load(); got != 1 {
		t.Fatalf("concurrent Apply calls = %d, want 1 (mutations must serialize)", got)
	}
	if got := LoadState(statePath).Path; got != paths[2] {
		t.Fatalf("final state = %q, want %q", got, paths[2])
	}
}

func TestRestoreEmptyStatePathIsNoOp(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", "")
	t.Setenv("HOME", "")
	manager := &fakeApplier{}
	path, skipped, err := Restore(manager, []string{t.TempDir()}, "", []string{"eDP-1"})
	if err != nil || skipped || path != "" {
		t.Fatalf("Restore = (%q, %v, %v), want empty/no-op", path, skipped, err)
	}
}
