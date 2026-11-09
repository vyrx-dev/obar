package theme

import "image/color"

const (
	BarHeight            int32 = 28
	WorkspaceCellWidth   int32 = 16
	WorkspaceLeftPadding int32 = 1

	// One pixel over the reference Waybar's 11 px: an owner-requested
	// readability bump, still inside the same 28 px bar.
	FontSize = 12

	// CSS weight 400 for workspaces; 600 for the right-side modules.
	WorkspaceFontPattern = "Inter:weight=regular"
	ModuleFontPattern    = "Inter:weight=semibold"
	// Inter has no private-use glyphs; the Nix logo (U+F2DC) comes from here.
	// Weight 600 matches the module CSS so the glyph has the reference weight.
	NerdFontPattern = "CaskaydiaCove Nerd Font:weight=semibold"

	// Right margin 2 px + right padding 6 px from the Waybar module box.
	ClockRightInset int32 = 8
	// Text-to-text gap between adjacent right-side modules is 6 + 2 + 6 px.
	ModuleTextGap int32 = 14

	// The owner's Waybar has states.critical: 92 for the cpu module. At or
	// above this percentage the label stays the same but turns danger red.
	CPUCriticalUsage = 92

	MenuWidth      int32 = 220
	MenuRowHeight  int32 = 28
	MenuPadding    int32 = 8
	MenuTextIndent int32 = 12

	// Tray: a 12 px icon with 4 px padding on both sides of the container, so
	// the last icon ends 4 px from the screen edge. Adjacent icons keep a 4 px
	// gap.
	TrayIconSize int32 = 12
	TrayPadding  int32 = 4
	TrayIconGap  int32 = 4
)

var (
	BarBackground                 = color.RGBA{R: 0x12, G: 0x12, B: 0x12, A: 0xff}
	WorkspaceActiveBackground     = color.RGBA{R: 0x33, G: 0x33, B: 0x33, A: 0xff}
	WorkspaceActiveForeground     = color.RGBA{R: 0xa0, G: 0xa0, B: 0xa0, A: 0xff}
	WorkspaceInactiveForeground   = color.RGBA{R: 0x50, G: 0x50, B: 0x50, A: 0xff}
	ClockForeground               = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	BatteryForeground             = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	BatteryChargingForeground     = color.RGBA{R: 0x8f, G: 0xa3, B: 0xad, A: 0xff}
	VolumeForeground              = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	ModuleForeground              = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	NetworkDisconnectedForeground = color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}
	CPUCriticalForeground         = color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}
	RecordingForeground           = color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}
	NixUpdateForeground           = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	NixUpdateWarningForeground    = color.RGBA{R: 0x7a, G: 0x8b, B: 0x6e, A: 0xff}
	NixUpdateCriticalForeground   = color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}
	MenuBackground                = color.RGBA{R: 0x20, G: 0x21, B: 0x25, A: 0xff}
	MenuCurrentBackground         = color.RGBA{R: 0x33, G: 0x33, B: 0x33, A: 0xff}
	MenuForeground                = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	MenuCurrentForeground         = color.RGBA{R: 0xa0, G: 0xa0, B: 0xa0, A: 0xff}

	MediaForeground = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	// Paused media is the playing colour at the owner's 0.4 CSS opacity, not a
	// separate solid token. Over #121212 it composites to #5e5e5e.
	MediaPausedForeground = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0x66}

	// A tray item with no usable image gets a dim block instead of an empty
	// hole in the right chain.
	TrayPlaceholderForeground = color.RGBA{R: 0x50, G: 0x50, B: 0x50, A: 0xff}
)
