package main

import (
	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// opacityClickCandidate reports whether a press can be part of the opacity
// gesture: a left press on empty bar background, the same region that arms the
// bar drag. Module, workspace, tray, media and clock presses, right-click and
// middle-click never qualify.
func opacityClickCandidate(button uint32, target clickTarget, dragAllowed bool) bool {
	return button == wl.BtnLeft && target == targetElsewhere && dragAllowed
}

// opacityMenuList flattens every card map the opacity toggle must repaint.
// GitHub is included here so an open GitHub card follows the global alpha.
func opacityMenuList(groups ...map[*bar.Bar]*menu.Menu) []*menu.Menu {
	total := 0
	for _, group := range groups {
		total += len(group)
	}
	menus := make([]*menu.Menu, 0, total)
	for _, group := range groups {
		for _, m := range group {
			menus = append(menus, m)
		}
	}
	return menus
}

// toggleSurfaceOpacity returns the setting to persist. The caller repaints
// through the same path used by live configuration changes.
func toggleSurfaceOpacity() string {
	if theme.SurfaceOpacity.Load() == uint32(theme.SurfaceOpacityOpaque) {
		theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
		return settings.SurfaceOpacityDimmed
	}
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
	return settings.SurfaceOpacityOpaque
}
