package main

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/vyrx-dev/obar/internal/island"
	"github.com/vyrx-dev/obar/internal/wallpaper"
)

// wallpaperApplyRequest is one bounded interactive selection posted from the
// island callback to the main loop.
type wallpaperApplyRequest struct {
	Session uint64
	ID      uint64
	Path    string
}

// wallpaperMutationGate is the single-flight mutation lock shared by
// interactive apply requests and IPC next/prev/random/set commands.
type wallpaperMutationGate struct {
	busy atomic.Bool
}

func (g *wallpaperMutationGate) tryBegin() bool {
	if g == nil {
		return false
	}
	return g.busy.CompareAndSwap(false, true)
}

func (g *wallpaperMutationGate) end() {
	if g == nil {
		return
	}
	g.busy.Store(false)
}

func (g *wallpaperMutationGate) Busy() bool {
	return g != nil && g.busy.Load()
}

// wallpaperMutationResult routes both interactive ApplyAndSave and IPC Change
// completions back to the main loop before releasing the gate and replying.
type wallpaperMutationResult struct {
	interactive bool
	session     uint64
	applyID     uint64
	path        string
	previous    string
	changed     bool
	applyErr    error
	stateErr    error
	verb        string
	arg         string
	request     *ipcRequest
	sequence    uint64
}

// validateInteractiveWallpaperRequest revalidates the current session and
// selected path at main-loop dispatch time.
func validateInteractiveWallpaperRequest(instance *island.Island, request wallpaperApplyRequest) (bool, string) {
	if instance == nil {
		return false, "wallpaper unavailable"
	}
	demand := instance.WallpaperDemand()
	if !demand.Open || demand.Session != request.Session {
		return false, ""
	}
	session, _, selected, open := instance.WallpaperSelection()
	if !open || session != request.Session || selected != request.Path || request.Path == "" {
		return false, "wallpaper selection changed"
	}
	return true, ""
}

func validateWallpaperApplyOutputs(outputs []string, roots []string, path string) error {
	if len(outputs) == 0 {
		return errors.New("no outputs")
	}
	if !wallpaper.InRoots(path, roots) {
		return errors.New("wallpaper file is no longer available")
	}
	return nil
}

// executeInteractiveWallpaperApply runs the shared ApplyAndSave pipeline under
// the existing cross-process mutation lock off the event loop.
func executeInteractiveWallpaperApply(manager wallpaper.Applier, statePath string, outputs []string, path string) (applyErr, stateErr error) {
	if manager == nil {
		return errors.New("wallpaper unavailable"), nil
	}
	if len(outputs) == 0 {
		return errors.New("no outputs"), nil
	}
	return wallpaper.ApplyAndSave(manager, statePath, outputs, path)
}

// executeWallpaperChange runs the shared Change pipeline off the event loop.
func executeWallpaperChange(ctx context.Context, manager wallpaper.Applier, roots []string, statePath string, outputs []string, verb, arg string) (wallpaper.ChangeResult, error) {
	if manager == nil {
		return wallpaper.ChangeResult{}, errors.New("wallpaper unavailable")
	}
	if len(outputs) == 0 {
		return wallpaper.ChangeResult{}, errors.New("no outputs")
	}
	return wallpaper.Change(ctx, manager, roots, statePath, outputs, verb, arg)
}

// conciseWallpaperError keeps inline carousel feedback to one readable line.
func conciseWallpaperError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "wallpaper change timed out"
	}
	msg := strings.TrimSpace(err.Error())
	msg = strings.TrimPrefix(msg, "wallpaper: ")
	msg = strings.ReplaceAll(msg, "\n", " ")
	if msg == "" {
		return "could not apply wallpaper"
	}
	const limit = 96
	if len(msg) > limit {
		msg = msg[:limit] + "…"
	}
	return msg
}

func wallpaperApplyBusyReply(err error) string {
	if err == nil {
		return "ok"
	}
	return fmt.Sprintf("error %s", conciseWallpaperError(err))
}
