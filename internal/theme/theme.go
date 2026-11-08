package theme

import "image/color"

const (
	BarHeight            int32 = 28
	WorkspaceCellWidth   int32 = 16
	WorkspaceLeftPadding int32 = 1

	FontSize = 11

	// CSS weight 400. fontconfig spells that "regular".
	WorkspaceFontPattern = "Inter:weight=regular"
)

var (
	BarBackground               = color.RGBA{R: 0x12, G: 0x12, B: 0x12, A: 0xff}
	WorkspaceActiveBackground   = color.RGBA{R: 0x33, G: 0x33, B: 0x33, A: 0xff}
	WorkspaceActiveForeground   = color.RGBA{R: 0xa0, G: 0xa0, B: 0xa0, A: 0xff}
	WorkspaceInactiveForeground = color.RGBA{R: 0x50, G: 0x50, B: 0x50, A: 0xff}
)
