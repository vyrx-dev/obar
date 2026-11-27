package theme

import (
	"image/color"
	"time"
)

const (
	BarHeight            int32 = 28
	WorkspaceCellWidth   int32 = 16
	WorkspaceLeftPadding int32 = 8
	// The active workspace is marked by one 10x1 accent tick under its slot,
	// three pixels in from each 16 px side, at y 23 so it sits four pixels
	// above a 28 px bar's bottom edge. There is no fill and no radius.
	WorkspaceTickWidth   int32 = 10
	WorkspaceTickHeight  int32 = 1
	WorkspaceTickY       int32 = 23
	WorkspaceTickSideAir int32 = 3

	// One pixel over the reference Waybar's 11 px: an owner-requested
	// readability bump, still inside the same 28 px bar.
	FontSize = 12
	// Module glyphs use one 13 px icon face. Values stay 12 px.
	ModuleIconSize = 13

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
	MenuRowHeight    int32 = 28
	// The card's text line. A box is inset 8 px and pads its content 8 px, so
	// a boxed row and a plain row share this 16 px indent.
	MenuTextIndent int32 = 16
	// A row with a Detail line carries the label above and the detail below.
	MenuDetailRowHeight int32 = 42
	MenuTitleHeight     int32 = 40
	MenuHeaderGap       int32 = 0
	// The fixed right column keeps signal, lock and connected markers aligned,
	// with a clear gap from the SSID column.
	MenuTrailingWidth int32 = 104
	MenuTrailingGap   int32 = 16
	// Battery rows put a Nerd Font glyph in this column.
	MenuIconColumn int32 = 22
	MenuIconGap    int32 = 10
	// Every card is square on the outside. Inner elements keep their own
	// radii: section panels and the slider track are drawn separately.
	MenuBorderWidth int32 = 1
	// Two icon buttons in the current block sit 6 px apart.
	MenuActionGap int32 = 6
	// A card taller than this scrolls instead of filling the screen.
	MenuMaxCardHeight int32 = 560
	// The Wi-Fi card follows Tide's expanded detail proportions: a wide side
	// card, sized to its list and not to the screen.
	WifiMenuWidth     int32 = 460
	WifiMenuMaxHeight int32 = 372
	// The Bluetooth card is a device list, so it keeps the Wi-Fi card's width
	// and cap; the two sit in the same right-chain slot.
	BluetoothMenuWidth     int32 = 460
	BluetoothMenuMaxHeight int32 = 372
	// An application menu carries its own labels, including "Repair Vencord";
	// 260 px keeps the longest live row on one line.
	TrayMenuWidth     int32 = 260
	TrayMenuMaxHeight int32 = 420
	// The audio card is a roomy two-level list: output and input side by side,
	// the app list full width below, then a device picker. 440 px gives each
	// column's name, slider and percentage room without a screen-wide panel.
	VolumeMenuWidth         int32 = 440
	VolumeMenuMaxHeight     int32 = 640
	VolumeNameRowHeight     int32 = 28
	VolumeLevelRowHeight    int32 = 26
	VolumePickerWidth       int32 = 370
	VolumeIconColumn        int32 = 20
	VolumePickerRowHeight   int32 = 36
	VolumeBackRowHeight     int32 = 42
	VolumeAppNameRowHeight  int32 = 28
	VolumeAppLevelRowHeight int32 = 24
	VolumeSectionGap        int32 = 8
	VolumeInnerGap          int32 = 8
	// Every card keeps a clear 10 px band on its bar-attached side and 8 px on
	// the other three: left, right and the screen-facing edge. The audio card's
	// boxes use the 8 px side inset directly and the bar-side band as their
	// content offset; the list cards use the audio card's band as a plain
	// spacer at the seam. The screen-facing 1 px divider counts inside the
	// 8 px, so a spacer on that side is one pixel smaller. Only the content is
	// inset, never the card itself, which stays attached to the bar.
	MenuBarSideInset    int32 = 10
	MenuScreenSideInset int32 = 8
	// The audio card groups its rows in soft square boxes: #202020 on the
	// #121212 card, an 8 px inset from the card's left and right edges, an 8 px
	// gap between the boxes and 8 px of padding inside them. No corner radius
	// and no 1 px frame; the padding keeps the content on the card text line.
	MenuPanelGap         int32 = 8
	MenuPanelPadX        int32 = 8
	MenuPanelPadY        int32 = 8
	MenuPanelInset       int32 = 8
	MenuSplitLabelHeight int32 = 18
	MenuSplitNameHeight  int32 = 28
	MenuSplitLevelHeight int32 = 26
	// The media card is 460x200: one border, 15 px top padding, the track,
	// progress and transport rows, and a 10 px bottom gap after transport.
	MediaMenuWidth           int32 = 460
	MediaMenuTopPadding      int32 = 15
	MediaMenuBottomPadding   int32 = 10
	MediaTrackRow            int32 = 96
	MediaArtSize             int32 = 96
	MediaArtGap              int32 = 16
	MediaPickerBox           int32 = 28
	MediaMenuProgressRow     int32 = 34
	MediaMenuTransportRow    int32 = 44
	MediaProgressTrackHeight int32 = 6
	MediaTransportBox        int32 = 32
	MediaTransportGap        int32 = 22
	MediaTransportClusterCap int32 = 240
	// A dbusmenu separator is a thin divider row, not a full menu row.
	MenuSeparatorHeight int32 = 9
	// A TUI pane is inset 8 px from the card edge and padded 6 px vertically.
	MenuBoxInset   int32 = 8
	MenuBoxPadding int32 = 6

	// One motion table for every Phase 10 card. A card is full size from its
	// first frame and slides out from behind the bar (a top bar slides the
	// other way); only a page swap tweens the card rectangle.
	// The slider track is 6 px so it stays readable in the 440 px card.
	MenuSliderTrackHeight int32 = 6
	MenuPromptRowHeight   int32 = 48
	// Border + name + field + action row; the action row ends at the
	// screen-facing edge with no bottom padding.
	MenuPromptCompactHeight int32 = 117
	MenuPromptErrorExtra    int32 = 18
	MenuOpenDuration              = 240 * time.Millisecond
	MenuCloseDuration             = 160 * time.Millisecond
	// Content starts after the card has begun sliding, then settles inside it.
	MenuContentDelay    = 50 * time.Millisecond
	MenuContentDuration = 140 * time.Millisecond
	// A page swap inside the open card tweens the card rectangle and fades the
	// new content in; it never replays the slide.
	MenuPageDuration = 140 * time.Millisecond

	// On a workspace switch the accent tick travels to the new slot; the slots
	// themselves never move. The bar arms a short frame chain while the tick
	// travels and stops it on settle.
	WorkspaceTickDuration = 140 * time.Millisecond
	WorkspaceTickFrame    = 16 * time.Millisecond

	// Tray: a 12 px icon with 4 px padding on both sides of the container, so
	// the last icon ends 4 px from the screen edge. Adjacent icons keep a 4 px
	// gap.
	TrayIconSize int32 = 12
	TrayPadding  int32 = 4
	TrayIconGap  int32 = 4
)

var (
	BarBackground               = color.RGBA{R: 0x12, G: 0x12, B: 0x12, A: 0xff}
	WorkspaceActiveBackground   = color.RGBA{R: 0x33, G: 0x33, B: 0x33, A: 0xff}
	WorkspaceActiveForeground   = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	WorkspaceInactiveForeground = color.RGBA{R: 0x50, G: 0x50, B: 0x50, A: 0xff}
	WorkspaceTickForeground     = color.RGBA{R: 0xa0, G: 0xa0, B: 0xa0, A: 0xff}
	ClockForeground             = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	BatteryForeground           = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	BatteryChargingForeground   = color.RGBA{R: 0x8f, G: 0xa3, B: 0xad, A: 0xff}
	// A battery at or below 10 % takes the same danger red as the CPU. The
	// alert wins over the charging colour so a very low battery still reads as
	// critical while plugged in.
	BatteryCriticalForeground = color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}
	VolumeForeground          = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	// A powered-off Bluetooth adapter keeps a dim glyph, never the danger red.
	BluetoothOffForeground        = color.RGBA{R: 0x50, G: 0x50, B: 0x50, A: 0xff}
	ModuleForeground              = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	NetworkDisconnectedForeground = color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}
	CPUCriticalForeground         = color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}
	RecordingForeground           = color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}
	NixUpdateForeground           = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	NixUpdateWarningForeground    = color.RGBA{R: 0x7a, G: 0x8b, B: 0x6e, A: 0xff}
	NixUpdateCriticalForeground   = color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}
	// Phase 10 menu card palette. Flat dark neutral. The card base is the bar's
	// own surface so an open menu reads as one native surface with the bar;
	// #181818 is gone rather than leaving a tone seam at the junction.
	MenuBackground = color.RGBA{R: 0x12, G: 0x12, B: 0x12, A: 0xff}
	// The focused password prompt is a compact sub-card; a slightly raised
	// tone keeps it readable as its own card while every list stays on the
	// bar surface.
	MenuPromptBackground = color.RGBA{R: 0x18, G: 0x18, B: 0x18, A: 0xff}
	// Soft section panels on the audio card: a raised tone with no frame.
	MenuPanelBackground     = color.RGBA{R: 0x20, G: 0x20, B: 0x20, A: 0xff}
	MenuDivider             = color.RGBA{R: 0x2a, G: 0x2a, B: 0x2a, A: 0xff}
	MenuSelectedBackground  = color.RGBA{R: 0x33, G: 0x33, B: 0x33, A: 0xff}
	MenuForeground          = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	MenuSecondaryForeground = color.RGBA{R: 0x8a, G: 0x8a, B: 0x8a, A: 0xff}
	MenuCriticalForeground  = color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}
	MenuScrollThumb         = color.RGBA{R: 0x50, G: 0x50, B: 0x50, A: 0xff}
	MenuHoverBackground     = color.RGBA{R: 0x24, G: 0x24, B: 0x24, A: 0xff}
	// Quiet hover brightens the text of an interactive audio row instead of
	// filling it.
	MenuHoverForeground = color.RGBA{R: 0xf0, G: 0xf0, B: 0xf0, A: 0xff}
	// The media cover placeholder is a neutral dark block, never a coloured
	// random square.
	MenuArtPlaceholder = color.RGBA{R: 0x24, G: 0x24, B: 0x24, A: 0xff}
	MenuArtGlyph       = color.RGBA{R: 0x50, G: 0x50, B: 0x50, A: 0xff}
	// A pressed transport glyph reads #a0a0a0, matching the active workspace
	// label's tone without reusing that token.
	MenuPressForeground = color.RGBA{R: 0xa0, G: 0xa0, B: 0xa0, A: 0xff}

	MediaForeground = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}
	// Paused media is the playing colour at the owner's 0.4 CSS opacity, not a
	// separate solid token. Over #121212 it composites to #5e5e5e.
	MediaPausedForeground = color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0x66}

	// A tray item with no usable image gets a dim block instead of an empty
	// hole in the right chain.
	TrayPlaceholderForeground = color.RGBA{R: 0x50, G: 0x50, B: 0x50, A: 0xff}
)
