package main

import (
	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/settings"
)

// workspaceStyle selects the workspace visual style shared by every output.
// Pills draw the compact dot and capsule row and are the shipped default; the
// numbered style is the flush-block row. The choice is persisted as
// settings.workspaceStyle and runs no timer.
var workspaceStyle = modules.WorkspacePills

// toggleWorkspaceStyle flips the shared style and returns the new value.
func toggleWorkspaceStyle() modules.WorkspaceStyle {
	if workspaceStyle == modules.WorkspacePills {
		workspaceStyle = modules.WorkspaceNumbers
	} else {
		workspaceStyle = modules.WorkspacePills
	}
	return workspaceStyle
}

// workspaceStyleFromName maps the persisted setting to the module style. Any
// missing or unknown value falls back to the pill default.
func workspaceStyleFromName(name string) modules.WorkspaceStyle {
	if name == settings.WorkspaceStyleNumbers {
		return modules.WorkspaceNumbers
	}
	return modules.WorkspacePills
}

// workspaceStyleName maps the module style back to the persisted setting name.
func workspaceStyleName(style modules.WorkspaceStyle) string {
	if style == modules.WorkspaceNumbers {
		return settings.WorkspaceStyleNumbers
	}
	return settings.WorkspaceStylePills
}

// workspaceStyleBar is the bar surface a style toggle stores the form on and
// repaints.
type workspaceStyleBar interface {
	SetWorkspaceStyle(modules.WorkspaceStyle)
}

// applyWorkspaceStyle stores style on every output; each bar repaints once in
// SetWorkspaceStyle, so a toggle never leaves an output on the old form.
func applyWorkspaceStyle(bars []workspaceStyleBar, style modules.WorkspaceStyle) {
	for _, bar := range bars {
		bar.SetWorkspaceStyle(style)
	}
}
