package wallpaper

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"

	"golang.org/x/sys/unix"
)

// Applier applies a wallpaper path to one output.
type Applier interface {
	Apply(output, path string) error
}

// ActiveChecker reports whether an output already shows path.
type ActiveChecker interface {
	IsActive(output, path string) bool
}

// ApplyAll applies path to every output and joins all failures so a partial
// failure is still reported without skipping the remaining outputs.
func ApplyAll(manager Applier, outputs []string, path string) error {
	var failures []error
	for _, output := range outputs {
		if err := manager.Apply(output, path); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

// Restore re-applies the remembered wallpaper to every output that is not
// already showing it. A missing state, a missing file, or a remembered path
// outside the scan roots is skipped. skippedOutsideRoots reports the last case
// so the caller can log it once.
func Restore(manager Applier, roots []string, statePath string, outputs []string) (restoredPath string, skippedOutsideRoots bool, err error) {
	lock, err := lockMutation(statePath)
	if err != nil {
		return "", false, fmt.Errorf("wallpaper: lock state: %w", err)
	}
	defer unlockMutation(lock)

	if statePath == "" || len(outputs) == 0 {
		return "", false, nil
	}
	state := LoadState(statePath)
	if state.Path == "" {
		return "", false, nil
	}
	if !InRoots(state.Path, roots) {
		return state.Path, true, nil
	}
	pending := outputs
	if checker, ok := manager.(ActiveChecker); ok {
		filtered := make([]string, 0, len(outputs))
		for _, output := range outputs {
			if !checker.IsActive(output, state.Path) {
				filtered = append(filtered, output)
			}
		}
		pending = filtered
	}
	if len(pending) == 0 {
		return state.Path, false, nil
	}
	if err := ApplyAll(manager, pending, state.Path); err != nil {
		return state.Path, false, err
	}
	return state.Path, false, nil
}

// ChangeResult reports the wallpaper selected by Change. StateErr carries a
// state-save failure separately so a succeeded apply still counts as changed
// and the caller can log the cache warning once.
type ChangeResult struct {
	Path     string
	Previous string
	Changed  bool
	StateErr error
}

// Change serializes a wallpaper mutation across processes, scans the roots,
// selects the next/prev/random/set wallpaper, applies it to every output, and
// records it as the last applied path.
func Change(ctx context.Context, manager Applier, roots []string, statePath string, outputs []string, verb, arg string) (ChangeResult, error) {
	if len(outputs) == 0 {
		return ChangeResult{}, errors.New("no outputs")
	}
	lock, err := lockMutation(statePath)
	if err != nil {
		return ChangeResult{}, fmt.Errorf("wallpaper: lock state: %w", err)
	}
	defer unlockMutation(lock)

	files, err := List(ctx, roots)
	if err != nil {
		return ChangeResult{}, fmt.Errorf("scan: %w", err)
	}
	if len(files) == 0 {
		return ChangeResult{}, errors.New("no wallpapers")
	}
	paths := make([]string, len(files))
	for index, file := range files {
		paths[index] = file.Path
	}
	previous := LoadState(statePath).Path
	var index int
	if verb == "set" {
		parsed, err := strconv.Atoi(arg)
		if err != nil || parsed < 0 || parsed >= len(paths) {
			return ChangeResult{}, fmt.Errorf("index %s is outside 0-%d", arg, len(paths)-1)
		}
		index = parsed
	} else {
		found, ok := ChooseIndex(paths, previous, verb, rand.IntN)
		if !ok {
			return ChangeResult{}, fmt.Errorf("unknown wallpaper command %q", verb)
		}
		index = found
	}
	chosen := paths[index]
	if err := ApplyAll(manager, outputs, chosen); err != nil {
		return ChangeResult{}, err
	}
	result := ChangeResult{
		Path:     chosen,
		Previous: previous,
		Changed:  chosen != previous,
	}
	if statePath != "" {
		if err := SaveState(statePath, State{Path: chosen}); err != nil {
			result.StateErr = fmt.Errorf("save state: %w", err)
		}
	}
	return result, nil
}

// ValidateSource checks path is still a regular direct child of one of roots
// without following a final symlink, and that its size and modification time
// match the scanned entry. Callers run it immediately before applying while
// holding the shared mutation lock.
func ValidateSource(path string, roots []string, size, modTime int64) error {
	if path == "" {
		return errors.New("wallpaper file is no longer available")
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("wallpaper file is no longer available")
	}
	dir := filepath.Clean(filepath.Dir(path))
	inRoots := false
	for _, root := range roots {
		if filepath.Clean(root) == dir {
			inRoots = true
			break
		}
	}
	if !inRoots {
		return errors.New("wallpaper file is outside the wallpaper directories")
	}
	if info.Size() != size || info.ModTime().UnixNano() != modTime {
		return errors.New("wallpaper file changed since it was scanned")
	}
	return nil
}

// ApplyAndSave serializes an explicit wallpaper apply (such as from an
// interactive picker) with Change and Restore so saved state never disagrees
// with the live wallpaper.
func ApplyAndSave(manager Applier, statePath string, outputs []string, path string) (applyErr, stateErr error) {
	return applyAndSave(manager, statePath, outputs, path, nil)
}

// ApplyAndSaveValidated revalidates the source inside the shared mutation lock
// immediately before applying it, comparing against the scanned metadata.
func ApplyAndSaveValidated(manager Applier, statePath string, outputs []string, path string, roots []string, size, modTime int64) (applyErr, stateErr error) {
	return applyAndSave(manager, statePath, outputs, path, func() error {
		return ValidateSource(path, roots, size, modTime)
	})
}

func applyAndSave(manager Applier, statePath string, outputs []string, path string, validate func() error) (applyErr, stateErr error) {
	if len(outputs) == 0 {
		return errors.New("no outputs"), nil
	}
	lock, err := lockMutation(statePath)
	if err != nil {
		return fmt.Errorf("wallpaper: lock state: %w", err), nil
	}
	defer unlockMutation(lock)

	if validate != nil {
		if err := validate(); err != nil {
			return err, nil
		}
	}
	if err := ApplyAll(manager, outputs, path); err != nil {
		return err, nil
	}
	if statePath != "" {
		if err := SaveState(statePath, State{Path: path}); err != nil {
			return nil, fmt.Errorf("save state: %w", err)
		}
	}
	return nil, nil
}

// lockMutation serializes full wallpaper mutations (select, apply, save state)
// across processes with an advisory flock on a sibling of the state file.
// Callers must acquire this lock before any registry lock.
func lockMutation(statePath string) (*os.File, error) {
	if statePath == "" {
		return nil, nil
	}
	dir := filepath.Dir(statePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(statePath+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for {
		err = unix.Flock(int(file.Fd()), unix.LOCK_EX)
		if !errors.Is(err, unix.EINTR) {
			break
		}
	}
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

func unlockMutation(file *os.File) {
	if file == nil {
		return
	}
	_ = unix.Flock(int(file.Fd()), unix.LOCK_UN)
	_ = file.Close()
}
