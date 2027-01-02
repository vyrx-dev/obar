package main

import (
	"slices"

	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wallpaper"
)

// layoutReloadState is the normalized, effective view of every setting the
// main loop applies. Live reload compares file snapshots in this domain, so an
// omitted key and an explicit default normalize to the same state.
type layoutReloadState struct {
	BarState      barStateValue
	Edge          theme.BarPosition
	OSDOverlay    theme.OverlayPosition
	NotifyOverlay theme.OverlayPosition
	BorderRadius  int32
	TimerProgress bool
	DiskPaths     []string
	MediaPlayer   string
	WallpaperDir  string
	TextModules   []string
	LabelModules  []string
	Modules       []settings.Module
}

// layoutReloadChanges names each field that must be applied to the live bar.
// A field is set only when the file actually changed it and the normalized file
// value still differs from the live state, so unrelated and delayed self saves
// never reapply stale values.
type layoutReloadChanges struct {
	BarPosition    bool
	Edge           bool
	Drawer         bool
	Opacity        bool
	MediaCompact   bool
	WorkspaceStyle bool
	OSDOverlay     bool
	NotifyOverlay  bool
	BorderRadius   bool
	TimerProgress  bool
	DiskPaths      bool
	MediaPlayer    bool
	WallpaperDir   bool
	TextModules    bool
	LabelModules   bool
	Modules        bool
}

func (c layoutReloadChanges) any() bool {
	return c != (layoutReloadChanges{})
}

// layoutReloadPlan is the pure result of comparing one validated settings read
// against the previous file snapshot and the live runtime state.
type layoutReloadPlan struct {
	Next       layoutReloadState
	Changes    layoutReloadChanges
	TargetEdge theme.BarPosition
}

// layoutReloadSettingsState converts decoded settings values into effective
// state. Missing keys reset to their shipped defaults: bottom bar, dim
// surface, drawer tray, full media label, pill workspaces, timer progress on,
// automatic overlays, sharp menus, default disk folders, icons and default
// modules.
func layoutReloadSettingsState(values settings.Values) layoutReloadState {
	state, _, _ := initialBarState(values, false, theme.BarBottom, false, "")
	radius := int32(0)
	if values.BorderRadius != nil {
		radius = int32(*values.BorderRadius)
	}
	if values.WallpaperDir == "" {
		values.WallpaperDir = wallpaper.DefaultConfigDir()
	}
	return layoutReloadState{
		BarState:      state,
		Edge:          state.Position,
		OSDOverlay:    overlayPosition(values.OSDPosition),
		NotifyOverlay: overlayPosition(values.NotifyPosition),
		BorderRadius:  radius,
		TimerProgress: values.TimerProgress,
		DiskPaths:     values.DiskPaths,
		MediaPlayer:   values.MediaPlayer,
		WallpaperDir:  values.WallpaperDir,
		TextModules:   values.TextModules,
		LabelModules:  values.LabelModules,
		Modules:       values.Modules,
	}
}

func changed[T comparable](previous, live, next T) bool {
	return next != previous && next != live
}

// planLayoutReload compares the previous validated file snapshot and the live
// state with the newest file snapshot. A value is applied only when the file
// changed it and the normalized value still differs from live. An explicit CLI
// -position remains the effective edge for the session, and a settled drag is
// preserved when an unrelated read still carries the older file position.
func planLayoutReload(previous, live, next layoutReloadState, positionFlagged bool, flagPosition theme.BarPosition) layoutReloadPlan {
	positionChanged := next.BarState.Position != previous.BarState.Position
	targetEdge := live.Edge
	if positionChanged {
		switch {
		case next.BarState.Position == live.BarState.Position:
			// The file caught up with a local change (for example a settled
			// drag whose save was still in flight): keep the live edge.
		case positionFlagged:
			targetEdge = flagPosition
		default:
			targetEdge = next.BarState.Position
		}
	}
	return layoutReloadPlan{
		Next: next,
		Changes: layoutReloadChanges{
			BarPosition:    positionChanged && next.BarState.Position != live.BarState.Position,
			Edge:           positionChanged && targetEdge != live.Edge,
			Drawer:         changed(previous.BarState.Drawer, live.BarState.Drawer, next.BarState.Drawer),
			Opacity:        changed(previous.BarState.Opacity, live.BarState.Opacity, next.BarState.Opacity),
			MediaCompact:   changed(previous.BarState.Compact, live.BarState.Compact, next.BarState.Compact),
			WorkspaceStyle: changed(previous.BarState.Style, live.BarState.Style, next.BarState.Style),
			OSDOverlay:     changed(previous.OSDOverlay, live.OSDOverlay, next.OSDOverlay),
			NotifyOverlay:  changed(previous.NotifyOverlay, live.NotifyOverlay, next.NotifyOverlay),
			BorderRadius:   changed(previous.BorderRadius, live.BorderRadius, next.BorderRadius),
			TimerProgress:  changed(previous.TimerProgress, live.TimerProgress, next.TimerProgress),
			DiskPaths:      !slices.Equal(next.DiskPaths, previous.DiskPaths) && !slices.Equal(next.DiskPaths, live.DiskPaths),
			MediaPlayer:    changed(previous.MediaPlayer, live.MediaPlayer, next.MediaPlayer),
			WallpaperDir:   changed(previous.WallpaperDir, live.WallpaperDir, next.WallpaperDir),
			TextModules:    !slices.Equal(next.TextModules, previous.TextModules) && !slices.Equal(next.TextModules, live.TextModules),
			LabelModules:   !slices.Equal(next.LabelModules, previous.LabelModules) && !slices.Equal(next.LabelModules, live.LabelModules),
			Modules:        !slices.Equal(next.Modules, previous.Modules) && !slices.Equal(next.Modules, live.Modules),
		},
		TargetEdge: targetEdge,
	}
}
