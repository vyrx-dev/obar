package theme

import (
	"image/color"
	"sync/atomic"
	"time"
)

const (
	BarHeight            int32 = 28
	WorkspaceCellWidth   int32 = 16
	WorkspaceLeftPadding int32 = 1
	// The active workspace renders as a compact 16x20 rounded keycap inside
	// the 28 px bar. Transitions snap immediately on compositor events so rapid
	// workspace switching stays zero-latency with zero frame-chasing.
	WorkspacePillHeight      int32 = 20
	WorkspacePillRadius      int32 = 4
	WorkspaceUrgentBarWidth  int32 = 6
	WorkspaceUrgentBarHeight int32 = 2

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
	// AI usage moves through three zones: normal, a muted warning while there
	// is still room to change course, and the critical tone at the top.
	AIUsageWarningUsage  = 75
	AIUsageCriticalUsage = 92

	MenuWidth int32 = 220
	// The battery card carries only power-profile names; 160 px fits
	// power-saver plus both margins without the old empty right side.
	BatteryMenuWidth int32 = 180
	MenuRowHeight    int32 = 28
	// Subtle intentional rounding: only the card's free screen-facing corners
	// round (the bar-side edge stays square and attached). Inner panels, boxes
	// and the cover art take a smaller radius so a card reads as one surface.
	MenuCardRadius  int32 = 8
	MenuPanelRadius int32 = 6
	// Every 6 px track (volume, media seek, AI meter) uses a full-pill end.
	MenuTrackRadius int32 = 3
	// The header and title-row switch: a 36x20 capsule with a 14 px knob inset
	// 3 px from the end.
	MenuSwitchWidth     int32 = 36
	MenuSwitchHeight    int32 = 20
	MenuSwitchKnobSize  int32 = 14
	MenuSwitchKnobInset int32 = 3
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
	// Only the card's free screen-facing corners round; every card keeps its
	// bar-side edge square and attached. Inner elements keep their own radii:
	// section panels, boxes and the 6 px tracks are drawn separately.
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
	// The AI usage card is a flat account list in the same right-chain slot,
	// so it keeps the volume card's width and cap.
	AIMenuWidth     int32 = 460
	AIMenuMaxHeight int32 = 640
	// The GitHub card is a three-section list in the same right-chain slot, so
	// it keeps the Wi-Fi/Bluetooth width and cap.
	GitHubMenuWidth     int32 = 460
	GitHubMenuMaxHeight int32 = 372
	// The GitHub card's pinned tab header and premium feed rows.
	GitHubTabHeight             int32 = 38
	GitHubFeedRowHeight         int32 = 60
	GitHubAvatarSize            int32 = 28
	GitHubNotificationRowHeight int32 = 60
	// The Phase 13 layout editor is a three-column panel: 460 px wide, a 12 px
	// column inset and two 8 px gaps leave three equal 140 px columns. A quiet
	// 20 px column-label band, a 6 px breath, a 1 px divider and 28 px rows.
	// There is no title, action row or footer.
	LayoutMenuWidth     int32 = 460
	LayoutMenuMaxHeight int32 = 560
	LayoutCardInset     int32 = 12
	LayoutColumnGap     int32 = 8
	LayoutHeaderHeight  int32 = 20
	LayoutLabelGap      int32 = 6
	LayoutDividerHeight int32 = 1
	LayoutRowHeight     int32 = 28
	LayoutCheckboxHit   int32 = 22
	LayoutCheckboxSize  int32 = 12
	LayoutGripSize      int32 = 16
	// The editor keeps the screen-facing edge slightly wider than the 10 px
	// bar-side band, so the label row never sits against the card's top edge on
	// a bottom bar. A top bar mirrors the two bands.
	LayoutScreenEdgeInset int32 = 12
	// The wallpaper picker is a Tide-style carousel: one 960 px card (clamped
	// to the output width minus 24 px) with a 204x115 centre preview and 159x90
	// side previews on a 187 px pitch. Five previews are visible at rest; the
	// centre keeps a 2 px selected border plus a 1 px card-coloured gap. The
	// row pages and snaps 200 ms with the shared frame loop.
	WallpaperMenuWidth         int32 = 960
	WallpaperScreenMargin      int32 = 12
	WallpaperPreviewWidth      int32 = 204
	WallpaperPreviewHeight     int32 = 115
	WallpaperSidePreviewWidth  int32 = 159
	WallpaperSidePreviewHeight int32 = 90
	WallpaperSpacing           int32 = 187
	WallpaperLabelGap          int32 = 4
	WallpaperLabelHeight       int32 = 22
	// The search row is borderless: a 14 px magnifier at x=26 and either a
	// centred placeholder or a left-aligned query after the glyph. The row is
	// 34 px tall with an 8 px breath above the carousel; the helpers in
	// wallpaperSearchTopLocked/wallpaperCarouselTopLocked keep a later
	// reference measurement to these three numbers.
	WallpaperSearchHeight    int32 = 34
	WallpaperSearchGap       int32 = 8
	WallpaperSearchIconInset int32 = 26
	WallpaperSearchIconSize  int32 = 14
	WallpaperSearchTextGap   int32 = 10
	WallpaperSnapDuration          = 200 * time.Millisecond
	// The in-memory preview set is bounded; the disk JPEG cache stays.
	WallpaperThumbLimit = 12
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
	// The audio card groups its rows in soft boxes: the panel tone on the card
	// surface, an 8 px inset from the card's left and right edges, an 8 px gap
	// between the boxes, 8 px of padding inside them and a 6 px corner radius
	// with the shared 1 px hairline.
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
	// The clock calendar is a fixed month page: seven 44 px cells plus the
	// shared 16 px text inset on both sides, a 40 px title row, a 20 px
	// weekday header and six 32 px day rows so the card never changes height.
	CalendarMenuWidth     int32 = 340
	CalendarHeaderHeight  int32 = 40
	CalendarWeekdayHeight int32 = 20
	CalendarCellWidth     int32 = 44
	CalendarCellHeight    int32 = 32
	// A short output shrinks the six day rows to this floor before the card
	// stops shrinking, so every row still has room for a legible numeral.
	CalendarMinCellHeight int32 = 20
	CalendarChevronSize   int32 = 28
	CalendarChevronGap    int32 = 6
	// A Meter row is read-only. Without a detail line it is the AI card's
	// compact line: a label, a reset countdown and a percent, then a track.
	MenuMeterRowHeight        int32 = 56
	MenuMeterCompactRowHeight int32 = 34
	MeterTrackHeight          int32 = 6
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
	// A page swap inside the open card tweens the card rectangle and fades the
	// new content in; it never replays the slide.
	MenuPageDuration = 140 * time.Millisecond

	// Tray: a 12 px icon with 4 px padding on both sides of the container, so
	// the last icon ends 4 px from the screen edge. Adjacent icons keep a 4 px
	// gap.
	TrayIconSize int32 = 12
	TrayPadding  int32 = 4
	TrayIconGap  int32 = 4
	// The drawer chevron uses its own 18 px Nerd face, so its 5x10 ink keeps
	// an even 2 px stroke inside the same 20 px slot.
	TrayChevronSize int32 = 18

	// The OSD is one transient capsule for brightness and volume, in logical
	// pixels and scaled with the output: a 240x48 capsule, a 184x4 track inset
	// 28 px from each end, and 16 px of clearance beyond the bar's inner edge.
	// It stays on screen with a 16 px edge floor on very narrow outputs.
	OSDWidth         int32 = 240
	OSDHeight        int32 = 48
	OSDCapsuleRadius int32 = 8
	OSDTrackWidth    int32 = 184
	OSDTrackHeight   int32 = 4
	OSDTrackInset    int32 = 28
	OSDEdgeInset     int32 = 16
	OSDBarGap        int32 = 16
	OSDHideDelay           = 1300 * time.Millisecond
	OSDCoalesceDelay       = 16 * time.Millisecond

	// Notifications are one right-aligned strip opposite the bar. Toasts are
	// content-measured between 200 and 340 px, right edges aligned, with a
	// 28 px image column only when the client sends one. They slide 10 px from
	// the screen edge and keep that headroom in the strip, so motion never
	// resizes a buffer.
	NotifyMinWidth     int32 = 200
	NotifyMaxWidth     int32 = 340
	NotifyCornerRadius int32 = 8
	NotifyEdgeInset    int32 = 16
	NotifyGap          int32 = 10
	NotifyMaxVisible   int   = 3
	NotifyMaxTotal     int   = 20
	NotifyHistoryLimit int   = 10
	NotifyPadding      int32 = 14
	NotifyImageSize    int32 = 28
	NotifyImageGap     int32 = 10
	// Notification images and app icons are decoded once at 40 px per 1x of the
	// largest live output scale, then drawn at 28 px logical.
	NotifyImageBaseSize int32 = 40
	NotifyAccentWidth   int32 = 2
	NotifyActionHeight  int32 = 28
	NotifyActionPad     int32 = 8
	NotifyActionGap     int32 = 6
	NotifyTitleLine     int32 = 15
	NotifyBodyLine      int32 = 14
	NotifyTitleBodyGap  int32 = 4
	NotifyBodyLines     int   = 3
	NotifyTextBytes     int   = 1024
	NotifyIconCacheSize int   = 8
	// The notification history card reuses the row-list page: 460 px wide,
	// 5 visible 52 px two-line rows plus a 28 px "… N more" row, capped at
	// 372 px.
	NotifyHistoryWidth         int32 = 460
	NotifyHistoryMaxHeight     int32 = 372
	NotifyHistoryRowHeight     int32 = 52
	NotifyHistoryVisible       int   = 5
	NotifyHistoryMoreHeight    int32 = 28
	NotifyHistoryDeleteSize    int32 = 20
	NotifyHistoryTrashGlyph          = '\U000F01B4'
	NotifyHistoryTrashFallback       = '\U000F0156'
	NotifyLowTimeout                 = 3 * time.Second
	NotifyDefaultTimeout             = 5 * time.Second
	NotifyMinTimeout                 = 100 * time.Millisecond
	NotifyMaxTimeout                 = 30 * time.Second
	// The toast uses the repo motion table: the menus' 240 ms EaseOutQuint
	// entrance and 160 ms close, slid horizontally from the right edge.
	NotifyEnterDuration = MenuOpenDuration
	NotifyCloseDuration = MenuCloseDuration

	// Global surface opacity is persisted as settings.surfaceOpacity: a double
	// left click on empty bar background toggles the bar, every card, the
	// wallpaper picker and the OSD between fully opaque and 0.85, and the
	// settled choice is restored at startup. Text, icons, borders, dividers and
	// content panels stay opaque, so only the base surface fades. 0.85 is the
	// documented fallback for a compositor with no blur rule.
	SurfaceOpacityOpaque uint8 = 255
	SurfaceOpacityDimmed uint8 = 217
	// The double click is recognised without a timer: the second plain click
	// evaluates this window and Manhattan distance.
	SurfaceOpacityClickWindow         = 350 * time.Millisecond
	SurfaceOpacityClickDistance int32 = 6
)

// SurfaceOpacity is the current base-surface alpha, 255 = opaque. Every
// surface reads it at paint time, so a card or OSD opened after a toggle
// inherits the new value with no extra wiring.
var SurfaceOpacity atomic.Uint32

func init() { SurfaceOpacity.Store(uint32(SurfaceOpacityOpaque)) }

// WithSurfaceOpacity scales a base fill's alpha by the global surface opacity.
// It is applied only to the bar, card and OSD base fills, never to text,
// icons, borders, dividers or content panels, so translucent fills never stack.
func WithSurfaceOpacity(base color.RGBA) color.RGBA {
	base.A = uint8(uint32(base.A) * SurfaceOpacity.Load() / 255)
	return base
}

var (
	// The shared semantic tones. Every danger/critical token aliases
	// DangerForeground and every warning/active token aliases WarningForeground
	// or ActiveGreen, so a palette change cannot make two names drift.
	DangerForeground  = color.RGBA{R: 0xd8, G: 0x84, B: 0x84, A: 0xff}
	WarningForeground = color.RGBA{R: 0xcc, G: 0xa8, B: 0x6e, A: 0xff}
	ActiveGreen       = color.RGBA{R: 0x7d, G: 0xa6, B: 0x80, A: 0xff}

	BarBackground             = color.RGBA{R: 0x14, G: 0x15, B: 0x18, A: 0xff}
	WorkspaceActiveBackground = color.RGBA{R: 0x2e, G: 0x32, B: 0x3d, A: 0xff}
	WorkspaceActiveBorder     = color.RGBA{R: 0x41, G: 0x47, B: 0x56, A: 0xff}
	WorkspaceActiveForeground = color.RGBA{R: 0xe8, G: 0xea, B: 0xf0, A: 0xff}
	// An active workspace on an unfocused monitor stays visible as a quieter
	// recessed keycap so multi-monitor keyboard focus is readable at a glance.
	WorkspaceUnfocusedBackground = color.RGBA{R: 0x1c, G: 0x1e, B: 0x24, A: 0xff}
	WorkspaceUnfocusedBorder     = color.RGBA{R: 0x2d, G: 0x31, B: 0x3c, A: 0xff}
	WorkspaceUnfocusedForeground = color.RGBA{R: 0xa6, G: 0xac, B: 0xba, A: 0xff}
	WorkspaceInactiveForeground  = color.RGBA{R: 0x60, G: 0x65, B: 0x73, A: 0xff}
	WorkspaceUrgentForeground    = DangerForeground
	ClockForeground              = color.RGBA{R: 0xe0, G: 0xe2, B: 0xe8, A: 0xff}
	BatteryForeground            = color.RGBA{R: 0xe0, G: 0xe2, B: 0xe8, A: 0xff}
	BatteryChargingForeground    = color.RGBA{R: 0x89, G: 0xab, B: 0xc2, A: 0xff}
	// A battery at or below 10 % takes the same danger red as the CPU. The
	// alert wins over the charging colour so a very low battery still reads as
	// critical while plugged in.
	BatteryCriticalForeground = DangerForeground
	VolumeForeground          = color.RGBA{R: 0xe0, G: 0xe2, B: 0xe8, A: 0xff}
	// A powered-off Bluetooth adapter keeps a dim glyph, never the danger red.
	BluetoothOffForeground = color.RGBA{R: 0x60, G: 0x65, B: 0x73, A: 0xff}
	// A GitHub count of zero dims the glyph and value without hiding the slot.
	GitHubZeroForeground = color.RGBA{R: 0x60, G: 0x65, B: 0x73, A: 0xff}
	// GitHubFollowGlyph and GitHubStarGlyph are Font Awesome's user-plus and
	// star, verified in CaskaydiaCove 3.5.0 for the activity rows.
	GitHubFollowGlyph rune = '\U0000F234'
	GitHubStarGlyph   rune = '\U0000F005'
	ModuleForeground       = color.RGBA{R: 0xe0, G: 0xe2, B: 0xe8, A: 0xff}
	// Every danger tone shares the readable danger red.
	NetworkDisconnectedForeground = DangerForeground
	CPUCriticalForeground         = DangerForeground
	RecordingForeground           = DangerForeground
	NixUpdateForeground           = color.RGBA{R: 0xe0, G: 0xe2, B: 0xe8, A: 0xff}
	NixUpdateWarningForeground    = WarningForeground
	NixUpdateCriticalForeground   = DangerForeground
	// The AI module reuses the nix warning tone rather than introducing a new
	// colour, so "attention" reads the same across the bar.
	AIUsageWarningForeground = WarningForeground
	// The AI bar's critical red is the shared readable danger tone. Its value
	// stays the normal foreground, so only the glyph takes this tone.
	AIUsageCriticalForeground = DangerForeground
	// Phase 10 menu card palette. A cohesive cool-charcoal family. The card
	// base is the bar's own surface so an open menu reads as one native
	// surface with the bar.
	MenuBackground = color.RGBA{R: 0x14, G: 0x15, B: 0x18, A: 0xff}
	// The focused password prompt is a compact sub-card; a slightly raised
	// tone keeps it readable as its own card while every list stays on the
	// bar surface.
	MenuPromptBackground = color.RGBA{R: 0x19, G: 0x1b, B: 0x20, A: 0xff}
	// Inner panels, boxes and the AI account surface: a raised tone with a
	// hairline frame.
	MenuPanelBackground     = color.RGBA{R: 0x1c, G: 0x1e, B: 0x24, A: 0xff}
	MenuDivider             = color.RGBA{R: 0x2a, G: 0x2d, B: 0x36, A: 0xff}
	MenuSelectedBackground  = color.RGBA{R: 0x2e, G: 0x32, B: 0x3d, A: 0xff}
	MenuForeground          = color.RGBA{R: 0xe0, G: 0xe2, B: 0xe8, A: 0xff}
	MenuSecondaryForeground = color.RGBA{R: 0x8e, G: 0x93, B: 0xa0, A: 0xff}
	// MenuReadForeground is a read feed title: quieter than unread but still
	// legible on the card surface.
	MenuReadForeground = color.RGBA{R: 0xa3, G: 0xa8, B: 0xb5, A: 0xff}
	// MenuDimForeground keeps a disabled row readable but clearly inactive.
	MenuDimForeground = color.RGBA{R: 0x60, G: 0x65, B: 0x73, A: 0xff}
	// LayoutCheckboxBorder outlines the Phase 13 editor's 12 px checkbox mark.
	LayoutCheckboxBorder = color.RGBA{R: 0x55, G: 0x5a, B: 0x66, A: 0xff}
	// Menu error and critical rows share the bar's readable danger tone.
	MenuCriticalForeground = DangerForeground
	// The AI meter's critical text is that same readable tone; only the fill
	// stays softer so the 6 px track does not glare.
	MenuMeterCriticalText = DangerForeground
	MenuMeterCriticalFill = color.RGBA{R: 0xb2, G: 0x63, B: 0x63, A: 0xff}
	// The warning zone keeps the number and fill in the warm muted amber,
	// while the reset line stays quiet.
	MenuMeterWarningText = WarningForeground
	MenuMeterWarningFill = WarningForeground
	// MenuBoxFill is the AI account box's inner surface, the same tone as the
	// volume card's boxes; the default menu box stays transparent.
	MenuBoxFill = color.RGBA{R: 0x1c, G: 0x1e, B: 0x24, A: 0xff}
	// StatusActiveGreen is the quiet dot on the active AI account: the same
	// muted sage green as the nix-update warning, never neon.
	StatusActiveGreen   = ActiveGreen
	MenuScrollThumb     = color.RGBA{R: 0x55, G: 0x5a, B: 0x66, A: 0xff}
	MenuHoverBackground = color.RGBA{R: 0x24, G: 0x27, B: 0x30, A: 0xff}
	// Quiet hover brightens the text of an interactive audio row instead of
	// filling it.
	MenuHoverForeground = color.RGBA{R: 0xf2, G: 0xf4, B: 0xf8, A: 0xff}
	// The media cover placeholder is a neutral dark block, never a coloured
	// random square.
	MenuArtPlaceholder = color.RGBA{R: 0x22, G: 0x25, B: 0x2d, A: 0xff}
	MenuArtGlyph       = color.RGBA{R: 0x55, G: 0x5a, B: 0x66, A: 0xff}
	// A pressed transport glyph reads a step dimmer than the primary text
	// without reusing that token.
	MenuPressForeground = color.RGBA{R: 0xa3, G: 0xa8, B: 0xb5, A: 0xff}

	MediaForeground = color.RGBA{R: 0xe0, G: 0xe2, B: 0xe8, A: 0xff}
	// Paused media is the playing colour at the owner's 0.4 CSS opacity, not a
	// separate solid token. Over the card surface it composites to a dim gray.
	MediaPausedForeground = color.RGBA{R: 0xe0, G: 0xe2, B: 0xe8, A: 0x66}

	// A tray item with no usable image gets a dim block instead of an empty
	// hole in the right chain.
	TrayPlaceholderForeground = color.RGBA{R: 0x55, G: 0x5a, B: 0x66, A: 0xff}

	// The OSD capsule base alpha follows the global surface opacity. The track
	// reuses the selected-row tone and the fill the bar's primary text tone; a
	// muted volume keeps the level at 0.4 alpha.
	OSDCapsuleBackground = color.RGBA{R: 0x14, G: 0x15, B: 0x18, A: 0xff}
	OSDTrackBackground   = color.RGBA{R: 0x2e, G: 0x32, B: 0x3d, A: 0xff}
	OSDForeground        = color.RGBA{R: 0xe0, G: 0xe2, B: 0xe8, A: 0xff}
	OSDForegroundMuted   = color.RGBA{R: 0xe0, G: 0xe2, B: 0xe8, A: 0x66}

	// Only a critical notification gets a 2 px danger accent; low and normal
	// have no accent. The body line uses the read-tone gray.
	NotifyUrgencyCritical = DangerForeground
	NotifyBodyForeground  = MenuReadForeground

	// WallpaperDimOverlay fades a side preview towards the card surface without
	// copying the image, so the carousel keeps its 0.65 opacity rhythm.
	WallpaperDimOverlay = color.RGBA{R: 0x14, G: 0x15, B: 0x18, A: 0x73}
)
