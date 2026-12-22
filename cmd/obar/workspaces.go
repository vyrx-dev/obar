package main

import (
	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/wl"
)

type scrollTarget int

const (
	scrollNone scrollTarget = iota
	scrollVolume
	scrollWorkspaces
)

type barScroll struct {
	bar     *bar.Bar
	target  scrollTarget
	notches int
}

// scrollBar is the hit-test subset needed to classify bar scroll events.
type scrollBar interface {
	VolumeContains(x, y int32) bool
	WorkspaceAt(x, y int32) (niri.Workspace, bool)
}

// pressBar is the hit-test set a press is classified against. *bar.Bar is the
// production implementation; the interface keeps the priority order testable
// without a Wayland surface.
type pressBar interface {
	TrayContains(x, y int32) bool
	ClockContains(x, y int32) bool
	RecordingContains(x, y int32) bool
	BatteryContains(x, y int32) bool
	VolumeContains(x, y int32) bool
	BluetoothContains(x, y int32) bool
	AIContains(x, y int32) bool
	GitHubContains(x, y int32) bool
	WiFiContains(x, y int32) bool
	UpdatesContains(x, y int32) bool
	CPUContains(x, y int32) bool
	MemoryContains(x, y int32) bool
	DiskContains(x, y int32) bool
	WorkspaceAt(x, y int32) (niri.Workspace, bool)
	MediaContains(x, y int32) bool
}

// pressTargetFor picks the module a press landed in. Workspace cells are
// checked after every right-side module and before the media label, so a cell
// never falls through to the empty-background gestures.
func pressTargetFor(b pressBar, x, y int32) clickTarget {
	switch {
	case b.TrayContains(x, y):
		return targetTray
	case b.ClockContains(x, y):
		return targetClock
	case b.RecordingContains(x, y):
		return targetRecording
	case b.BatteryContains(x, y):
		return targetBattery
	case b.VolumeContains(x, y):
		return targetVolume
	case b.BluetoothContains(x, y):
		return targetBluetooth
	case b.AIContains(x, y):
		return targetAI
	case b.GitHubContains(x, y):
		return targetGitHub
	case b.WiFiContains(x, y):
		return targetWiFi
	case b.UpdatesContains(x, y):
		return targetUpdates
	case b.CPUContains(x, y):
		return targetCPU
	case b.MemoryContains(x, y):
		return targetMemory
	case b.DiskContains(x, y):
		return targetDisk
	case workspacePressAt(b, x, y):
		return targetWorkspaces
	case b.MediaContains(x, y):
		return targetMedia
	}
	return targetElsewhere
}

func workspacePressAt(b interface {
	WorkspaceAt(x, y int32) (niri.Workspace, bool)
}, x, y int32) bool {
	_, ok := b.WorkspaceAt(x, y)
	return ok
}

// Volume always gets vertical travel, including the vertical part of a
// diagonal. Workspace navigation follows only the first axis to reach a notch.
func classifyBarScroll(b scrollBar, x, y int32, event wl.ScrollEvent) (scrollTarget, int) {
	if b == nil || event.Notches == 0 {
		return scrollNone, 0
	}
	if b.VolumeContains(x, y) {
		if event.Horizontal {
			return scrollNone, 0
		}
		return scrollVolume, event.Notches
	}
	if event.Secondary || !workspacePressAt(b, x, y) {
		return scrollNone, 0
	}
	if !event.Horizontal {
		return scrollWorkspaces, event.Notches
	}
	if !event.First {
		return scrollNone, 0
	}
	if event.Notches < 0 {
		return scrollWorkspaces, -1
	}
	return scrollWorkspaces, 1
}

func dispatchBarScroll(
	bars map[*wl.Output]*bar.Bar,
	scroll barScroll,
	focusWorkspace func(uint64),
	stepVolume func(int),
) {
	b := scroll.bar
	if b == nil || bars[b.Output()] != b || !b.Visible() {
		return
	}
	switch scroll.target {
	case scrollWorkspaces:
		if id, ok := workspaceStepID(b.Workspaces(), scroll.notches); ok {
			focusWorkspace(id)
		}
	case scrollVolume:
		// Scrolling up turns the volume up.
		stepVolume(-scroll.notches)
	}
}

// workspaceStepID picks the target workspace ID for a scroll wheel step
// (positive notches move forward, negative move backward) on one output's
// workspace list, clamped to the ends.
func workspaceStepID(workspaces []niri.Workspace, notches int) (uint64, bool) {
	if notches == 0 || len(workspaces) == 0 {
		return 0, false
	}
	active := -1
	for i, ws := range workspaces {
		if ws.IsActive {
			active = i
			break
		}
	}
	if active < 0 {
		return 0, false
	}
	next := active + notches
	if next < 0 {
		next = 0
	}
	if next >= len(workspaces) {
		next = len(workspaces) - 1
	}
	if next == active {
		return 0, false
	}
	return workspaces[next].ID, true
}

// workspaceFocusID returns the workspace to focus for a press. Only a left
// press on an inactive, unfocused cell does anything; right and middle stay
// inert, and clicking the active workspace is a no-op.
func workspaceFocusID(button uint32, workspace niri.Workspace) (uint64, bool) {
	if button != wl.BtnLeft || workspace.IsActive || workspace.IsFocused {
		return 0, false
	}
	return workspace.ID, true
}
