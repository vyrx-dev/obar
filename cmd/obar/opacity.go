package main

import (
	"github.com/vyrx-dev/obar/internal/bar"
	"github.com/vyrx-dev/obar/internal/menu"
	"github.com/vyrx-dev/obar/internal/osd"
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

// toggleSurfaceOpacity flips the base alpha and repaints every surface that is
// on screen now. The caller records the settled value in settings; this function
// writes no file and arms no timer.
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

// toggleSurfaceOpacity flips the base alpha and repaints every surface that is
// on screen now. The caller records the settled value in settings; this function
// writes no file and arms no timer.
func toggleSurfaceOpacity(bars []*bar.Bar, menus []*menu.Menu, osdGroup *osd.Group) {
	if theme.SurfaceOpacity.Load() == uint32(theme.SurfaceOpacityOpaque) {
		theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityDimmed))
	} else {
		theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
	}
	for _, b := range bars {
		if b != nil {
			b.Invalidate()
		}
	}
	for _, m := range menus {
		if m != nil {
			m.Invalidate()
		}
	}
	if osdGroup != nil {
		osdGroup.Repaint()
	}
}
