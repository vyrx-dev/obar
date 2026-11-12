package theme

import (
	"image/color"
	"time"
)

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

	MenuWidth int32 = 220
	// The battery card carries only power-profile names; 160 px fits
	// power-saver plus both margins without the old empty right side.
	BatteryMenuWidth int32 = 180
	// Shared menu-design tokens (Phase 10.4b). Every card takes its padding,
	// row heights, icon column, radius and motion from these values, so a
	// per-menu number is a bug unless it is documented.
	MenuPadding         int32 = 12
	MenuRowHeight       int32 = 36
	MenuTextIndent      int32 = 12
	MenuSectionGap      int32 = 10
	MenuDetailRowHeight int32 = 64
	MenuTitleHeight     int32 = 48
	MenuHeaderGap       int32 = 0
	// The fixed right column keeps signal, lock and connected markers aligned,
	// with a clear gap from the SSID column.
	MenuTrailingWidth int32 = 104
	MenuTrailingGap   int32 = 16
	// Glyph rows put a 16 px Nerd Font glyph in a 20 px column.
	MenuIconColumn int32 = 20
	MenuIconGap    int32 = 10
	// Every card uses one small 4 px screen-facing radius; the media card keeps
	// the same value. All cards stay square on the bar side, and every inner
	// element is square.
	MenuCornerRadius int32 = 4
	// The password field is the one rounded inner element: a 36 px Tide-like
	// well inside its 44 px hit row, no border.
	MenuFieldRadius int32 = 12
	MenuFieldHeight int32 = 36
	MenuBorderWidth int32 = 1
	// Functional tiles sit inset 6 px on the elevated plate with a 12 px
	// radius: the current network, the selected battery profile.
	MenuTileInset  int32 = 6
	MenuTileRadius int32 = 12
	// A card taller than this scrolls instead of filling the screen.
	MenuMaxCardHeight int32 = 560
	// The Wi-Fi card follows Tide's expanded detail proportions: a wide side
	// card, sized to its list and not to the screen.
	WifiMenuWidth     int32 = 420
	WifiMenuMaxHeight int32 = 404
	// An application menu carries its own labels, including "Repair Vencord";
	// 260 px keeps the longest live row on one line. It has no height cap: it
	// sizes to the application's own menu up to the output height.
	TrayMenuWidth int32 = 260
	// The audio card is a roomy two-level list: output, input and apps on the
	// main page, then a device picker. 440 px gives names, detail, sliders and
	// percentages room without a screen-wide panel.
	VolumeMenuWidth         int32 = 420
	VolumeMenuMaxHeight     int32 = 640
	VolumeNameRowHeight     int32 = 36
	VolumeLevelRowHeight    int32 = 28
	VolumePickerWidth       int32 = 420
	VolumeIconColumn        int32 = 20
	VolumePickerRowHeight   int32 = 40
	VolumeAppNameRowHeight  int32 = 36
	VolumeAppLevelRowHeight int32 = 28
	VolumeSectionGap        int32 = MenuSectionGap
	VolumeInnerGap          int32 = 8
	// The media card is 460x200: a 96 px cover with the title, artist and
	// optional album beside it, the seekable progress line and one centred
	// transport cluster.
	MediaMenuWidth           int32 = 440
	MediaTrackRow            int32 = 96
	MediaArtSize             int32 = 96
	MediaArtGap              int32 = 16
	MediaPickerBox           int32 = 28
	MediaMenuProgressRow     int32 = 34
	MediaMenuTransportRow    int32 = 40
	MediaProgressTrackHeight int32 = 8
	MediaTransportBox        int32 = 40
	MediaTransportGap        int32 = 22
	MediaTransportClusterCap int32 = 240
	// The media card shares the 4 px screen-facing radius; it stays square on the
	// bar side like every other card.
	MediaCornerRadius int32 = 4
	// A nested page's back control is one compact icon-only 24 px row at the
	// top-left; the 16 px chevron is centred in it.
	MenuBackRowHeight int32 = 32
	// A section label is one 24 px line.
	MenuSectionHeight int32 = 24
	// A row's primary action is a 28 px icon button at the right edge; a second
	// action sits one 6 px gap to its left.
	MenuActionGap int32 = 6
	// A dbusmenu separator is a thin divider row, not a full menu row.
	MenuSeparatorHeight int32 = 9
	// One motion table for every Phase 10 card. The card is always its final
	// size and slides out from behind the bar; it never grows or scales.
	// The CPU card's hero row: a 36 px header line holding the 13 px semibold
	// label and the 22 px value on one baseline, then a 56 px area graph with one
	// line and a fill that fades from 0.18 under the line to nothing at the
	// baseline. No grid, axis, legend or markers.
	MenuChartLineHeight  int32 = 36
	MenuChartGraphGap    int32 = 6
	MenuChartGraphHeight int32 = 56
	MenuChartCaptionGap  int32 = 10
	MenuGraphAreaAlpha   uint8 = 0x2e
	// A note is one quiet 22 px line; with a caption it becomes a two-line 36 px
	// row holding the value line and the small caption under it.
	MenuNoteRowHeight        int32 = 22
	MenuNoteCaptionRowHeight int32 = 36
	// The CPU card is a hero figure and graph plus one detail row; 460 px is the
	// widest shared card and gives the graph room to breathe.
	CPUMenuWidth int32 = 460
	// The card turns the CPU value critical above this many degrees; the bar's
	// CPU label stays temperature-free.
	CPUTemperatureHigh = 90
	// The slider track is 6 px so it stays readable in the 440 px card.
	MenuSliderTrackHeight int32 = 10
	MenuPromptRowHeight   int32 = 48
	// The focused password prompt is a compact sub-card: one name row, one
	// field, one action row and a reserved error line on the shared rhythm.
	MenuPromptCompactHeight int32 = 138
	MenuOpenDuration              = 240 * time.Millisecond
	MenuCloseDuration             = 160 * time.Millisecond
	// A page swap inside the open card fades the new content in; it never
	// replays the slide.
	MenuPageDuration = 140 * time.Millisecond
	// A plain double left-click on empty bar background within this long and
	// this many (Manhattan) pixels toggles the surface alpha.
	SurfaceDoubleClickWindow       = 300 * time.Millisecond
	SurfaceDoubleClickSlop   int32 = 6
	// The surface alpha applies to the bar and every card together. Text,
	// icons and borders stay opaque.
	SurfaceAlphaOpaque = 1.0
	SurfaceAlphaSoft   = 0.8

	// Tray: a 12 px icon with 4 px padding on both sides of the container, so
	// the last icon ends 4 px from the screen edge. Adjacent icons keep a 4 px
	// gap.
	TrayIconSize int32 = 12
	TrayPadding  int32 = 4
	TrayIconGap  int32 = 4
)

var (
	// Graphite: one surface for the bar plate and every menu card, so the two
	// read as one piece separated only by the 1 px border.
	BarBackground                 = color.RGBA{R: 0x1a, G: 0x1b, B: 0x1e, A: 0xff}
	WorkspaceActiveBackground     = color.RGBA{R: 0x33, G: 0x33, B: 0x33, A: 0xff}
	WorkspaceActiveForeground     = color.RGBA{R: 0xa0, G: 0xa0, B: 0xa0, A: 0xff}
	WorkspaceInactiveForeground   = color.RGBA{R: 0x50, G: 0x50, B: 0x50, A: 0xff}
	ClockForeground               = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	BatteryForeground             = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	BatteryChargingForeground     = color.RGBA{R: 0x8f, G: 0xa3, B: 0xad, A: 0xff}
	VolumeForeground              = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	ModuleForeground              = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	NetworkDisconnectedForeground = color.RGBA{R: 0xb3, G: 0x70, B: 0x70, A: 0xff}
	CPUCriticalForeground         = color.RGBA{R: 0xb3, G: 0x70, B: 0x70, A: 0xff}
	RecordingForeground           = color.RGBA{R: 0xb3, G: 0x70, B: 0x70, A: 0xff}
	NixUpdateForeground           = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	NixUpdateWarningForeground    = color.RGBA{R: 0x7a, G: 0x8b, B: 0x6e, A: 0xff}
	NixUpdateCriticalForeground   = color.RGBA{R: 0xb3, G: 0x70, B: 0x70, A: 0xff}
	// Shared menu palette. The card is the bar's own surface; no second tone.
	MenuBackground          = BarBackground
	MenuElevatedSurface     = color.RGBA{R: 0x22, G: 0x24, B: 0x28, A: 0xff}
	MenuDivider             = color.RGBA{R: 0x33, G: 0x37, B: 0x3c, A: 0xff}
	MenuSelectedBackground  = color.RGBA{R: 0x33, G: 0x33, B: 0x33, A: 0xff}
	MenuForeground          = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	MenuSecondaryForeground = color.RGBA{R: 0x9d, G: 0xa0, B: 0xa4, A: 0xff}
	MenuCriticalForeground  = color.RGBA{R: 0xb3, G: 0x70, B: 0x70, A: 0xff}
	MenuScrollThumb         = color.RGBA{R: 0x50, G: 0x50, B: 0x50, A: 0xff}
	MenuHoverBackground     = color.RGBA{R: 0x26, G: 0x29, B: 0x2d, A: 0xff}
	// Quiet hover brightens the text of an interactive audio row instead of
	// filling it.
	MenuHoverForeground = color.RGBA{R: 0xf0, G: 0xf0, B: 0xf0, A: 0xff}
	// The media cover placeholder is a neutral elevated block, never a coloured
	// random square.
	MenuArtPlaceholder = MenuElevatedSurface
	MenuArtGlyph       = color.RGBA{R: 0x50, G: 0x50, B: 0x50, A: 0xff}
	// A pressed transport glyph reads #a0a0a0, matching the active workspace
	// label's tone without reusing that token.
	MenuPressForeground = color.RGBA{R: 0xa0, G: 0xa0, B: 0xa0, A: 0xff}

	MediaForeground = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	// Paused media is the playing colour at the owner's 0.4 CSS opacity, not a
	// separate solid token. Over the bar it composites to a dim grey.
	MediaPausedForeground = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0x66}

	// A tray item with no usable image gets a dim block instead of an empty
	// hole in the right chain.
	TrayPlaceholderForeground = color.RGBA{R: 0x50, G: 0x50, B: 0x50, A: 0xff}
)
