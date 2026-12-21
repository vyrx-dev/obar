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
	// Active workspaces fill the full 28 px bar height flush to the edges and
	// snap immediately on compositor events (zero frame-chasing). Urgent
	// background workspaces show a 2 px edge bar at the bottom of the cell.
	WorkspaceUrgentBarHeight int32 = 2
	// The timer progress line hugs the desktop-facing (inner) edge of the bar
	// at 2 logical px: top on a bottom bar, bottom on a top bar.
	TimerLineHeight int32 = 2
	// A running countdown animates the line at up to 24 fps; narrower/slower
	// refreshes are chosen from the duration per physical bar pixel.
	TimerLineMinInterval = time.Second / 24
	// The pill style keeps the same 16 px cell as the numbered style, so the
	// bar width and WorkspaceCellAt hit-testing are identical in both forms.
	// Every state is a solid capsule that morphs inside its own cell: a bright
	// focused capsule, a quieter solid capsule for an active workspace on an
	// unfocused monitor, a danger dot for urgent and a muted dot at rest.
	WorkspacePillFocusedWidth   int32 = 14
	WorkspacePillUnfocusedWidth int32 = 10
	WorkspacePillHeight         int32 = 6
	WorkspaceDotSize            int32 = 5
	WorkspaceUrgentDotSize      int32 = 6
	// The focus morph runs strictly on compositor frame callbacks, so a rest
	// bar arms no timer and requests no wakeups.
	WorkspaceTransitionDuration = 140 * time.Millisecond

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
	// The CPU card is a compact read-only readout: one usage meter, an
	// optional per-core strip, one load and temperature line, and at most five
	// process rows.
	CPUMenuWidth     int32 = 280
	CPUMenuMaxHeight int32 = 400
	// The battery popover mirrors the memory card's 280 px width: a compact
	// status meter over icon power-mode and charge-limit segmented controls.
	BatteryMenuWidth int32 = 280
	// Battery-card layout rhythm: a 34 px charge meter, a 1 px separator with
	// 4 px above and below before controls, 20 px group headings directly above
	// their segmented control, 32 px segments and a 6 px gap between groups.
	BatteryMenuStatusHeight  int32 = 34
	BatteryMenuHeadingHeight int32 = 20
	BatteryMenuSegmentHeight int32 = 32
	BatteryMenuGroupGap      int32 = 6
	// The disk card is a compact read-only storage summary with cached
	// settings.diskPaths folders.
	DiskMenuWidth     int32 = 280
	DiskMenuMaxHeight int32 = 420
	// The memory card is a compact read-only snapshot: a bounded capacity
	// meter, one conditional swap meter and the five largest processes.
	MemoryMenuWidth     int32 = 280
	MemoryMenuMaxHeight int32 = 420
	MenuRowHeight       int32 = 28
	// The timer card fits the duration field above Reset and Start.
	TimerMenuWidth     int32 = 252
	TimerMenuMaxHeight int32 = 340
	// Every surface is a crisp architectural rectangle by default: the card, its
	// inner frosted-glass panels, the notification center's history cards, the
	// floating notification popups and the OSD all keep sharp 0 px corners so
	// they read as hard architectural planes under the bar. An explicit
	// bar.border_radius in config.toml overrides every menu radius through
	// the *Value getters below.
	MenuCardRadius  int32 = 0
	MenuPanelRadius int32 = 0
	// BorderRadiusMax clamps settings.borderRadius so a menu can never round
	// past a soft 16 px pill.
	BorderRadiusMax int32 = 16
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
	// MenuActiveMarkGap separates a row's sage active check mark from its
	// ellipsized label.
	MenuActiveMarkGap int32 = 6
	// A card taller than this scrolls instead of filling the screen.
	MenuMaxCardHeight int32 = 560
	// The Wi-Fi card is a wide side card, sized to its list rather than the
	// screen.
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
	// The Nix card is a compact, read-only status panel: 280 px keeps the
	// release/rev hero, generation metadata and up to four flake-input rows on
	// their own lines without a second column. The 280 px cap fits the two or
	// three current generations and scrolls smoothly with a pinned header past
	// roughly seven or eight.
	NixMenuWidth     int32 = 280
	NixMenuMaxHeight int32 = 280
	// The GitHub card is a three-section list in the same right-chain slot, so
	// it keeps the Wi-Fi/Bluetooth width. 396 px fits the 38 px tab header, a
	// 6 px top spacer, five 68 px notification cards and the 10 px bar inset
	// without clipping the fifth card (1 + 38 + 6 + 5*68 + 10 = 395).
	GitHubMenuWidth     int32 = 460
	GitHubMenuMaxHeight int32 = 396
	// The GitHub card's pinned tab header and premium feed rows. The 68 px
	// notification row holds a 62 px frosted card with a 3 px top/bottom breath
	// and three clean text lines; the 60 px activity row holds a 54 px card for
	// its two lines.
	GitHubTabHeight         int32 = 38
	GitHubFeedRowHeight     int32 = 68
	GitHubActivityRowHeight int32 = 60
	GitHubAvatarSize        int32 = 28
	GitHubActionSize        int32 = 22
	// Verified CaskaydiaCove Nerd Font Octicons for the notification subject
	// type drawn on each feed card's metadata line.
	GitHubPRGlyph         rune = '\U0000F407'
	GitHubIssueGlyph      rune = '\U0000F41B'
	GitHubReleaseGlyph    rune = '\U0000F412'
	GitHubDiscussionGlyph rune = '\U0000F442'
	GitHubCommitGlyph     rune = '\U0000F417'
	GitHubWorkflowGlyph   rune = '\U0000F427'
	GitHubSecurityGlyph   rune = '\U0000F49C'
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
	// The wallpaper picker is a horizontal carousel: one 960 px card (clamped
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
	// The CPU card's per-core strip is one 16 px column per core with a 1 px
	// gap, so a single pegged thread reads as a tall bar at a glance.
	MenuCoreBarHeight int32 = 16
	MenuCoreBarGap    int32 = 1
	// A dbusmenu separator is a thin divider row, not a full menu row.
	MenuSeparatorHeight int32 = 9
	// A TUI pane is inset 8 px from the card edge.
	MenuBoxInset int32 = 8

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
	TrayChevronSize         int32 = 18
	TrayDrawerOpenDuration        = 150 * time.Millisecond
	TrayDrawerCloseDuration       = 110 * time.Millisecond

	// The OSD is one transient capsule for brightness and volume, in logical
	// pixels and scaled with the output: a 240x54 capsule with a 130x6 track
	// starting at 44 px (18 px outer padding plus a 26 px source-icon slot)
	// and ending at the original 174 px right edge, a right-aligned percentage
	// in the remaining space, plus 16 px of clearance beyond the bar's inner
	// edge. It stays on screen with a 16 px edge floor on very narrow outputs.
	OSDWidth          int32 = 240
	OSDHeight         int32 = 54
	OSDCapsuleRadius  int32 = 0
	OSDTrackWidth     int32 = 130
	OSDTrackHeight    int32 = 6
	OSDTrackInset     int32 = 18
	OSDTrackLeftInset int32 = 44
	// OSDTrackTextGap is the clear space the percentage label keeps from the
	// track's right end, so even "150%" never touches the fill.
	OSDTrackTextGap int32 = 10
	// Reuse the bar's icon face for all three OSD states.
	OSDBrightnessGlyph rune  = '\U000F05A8'
	OSDVolumeGlyph     rune  = '\U0000F028'
	OSDMuteGlyph       rune  = '\U000F075F'
	OSDEdgeInset       int32 = 16
	OSDBarGap          int32 = 16
	OSDHideDelay             = 1300 * time.Millisecond
	OSDCoalesceDelay         = 16 * time.Millisecond

	// Notifications are one right-aligned strip opposite the bar. Toasts are
	// content-measured between 200 and 340 px, right edges aligned, with a
	// 28 px image column only when the client sends one. They slide 10 px from
	// the screen edge and keep that headroom in the strip, so motion never
	// resizes a buffer.
	NotifyMinWidth int32 = 200
	NotifyMaxWidth int32 = 340
	// Floating notification popups keep the same crisp 0 px corners as the
	// Notification Center's inset history cards and the menus.
	// settings.borderRadius overrides both through the *Value getters.
	NotifyCornerRadius      int32 = 0
	NotifyHistoryCardRadius int32 = 0
	NotifyEdgeInset         int32 = 16
	NotifyGap               int32 = 10
	NotifyMaxVisible        int   = 4
	NotifyMaxTotal          int   = 20
	NotifyHistoryLimit      int   = 30
	NotifyOverflowHeight    int32 = 28
	NotifyOverflowGap       int32 = 6
	NotifyPadding           int32 = 14
	NotifyImageSize         int32 = 28
	NotifyImageGap          int32 = 10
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
	// The notification center shows a 40 px header (with DND and clear-all
	// buttons), a 6 px top breathing band and up to 5 visible 64 px inset
	// notification cards (58 px card + 6 px gap) with smooth scrolling for the
	// rest: 1 border + 41 header + 6 top spacer + 5*64 rows + 10 bar inset = 378.
	NotifyHistoryWidth       int32 = 380
	NotifyHistoryMaxHeight   int32 = 378
	NotifyHistoryRowHeight   int32 = 64
	NotifyHistoryVisible     int   = 5
	NotifyHistoryDeleteSize  int32 = 22
	NotifyHistoryCloseGlyph        = '\U000F0156'
	NotifyHistoryCloseLegacy       = '\uf00d'
	NotifyLowTimeout               = 3 * time.Second
	NotifyDefaultTimeout           = 5 * time.Second
	NotifyMinTimeout               = 100 * time.Millisecond
	NotifyMaxTimeout               = 30 * time.Second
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

// borderRadiusOverride is the runtime settings.borderRadius value; -1 means
// "use the defaults" (0 px for menus, panels, history cards, floating
// notification popups and the OSD).
var borderRadiusOverride atomic.Int32

func init() {
	SurfaceOpacity.Store(uint32(SurfaceOpacityOpaque))
	borderRadiusOverride.Store(-1)
}

// SetBorderRadius stores the runtime settings.borderRadius override. A negative
// value resets to the defaults; a value above BorderRadiusMax is clamped.
func SetBorderRadius(radius int32) {
	if radius < 0 {
		borderRadiusOverride.Store(-1)
		return
	}
	if radius > BorderRadiusMax {
		radius = BorderRadiusMax
	}
	borderRadiusOverride.Store(radius)
}

// BorderRadiusOverride reports the active override and whether one is set.
func BorderRadiusOverride() (int32, bool) {
	value := borderRadiusOverride.Load()
	if value >= 0 {
		return value, true
	}
	return 0, false
}

// MenuCardRadiusValue is the outer menu card radius at paint time.
func MenuCardRadiusValue() int32 {
	if value := borderRadiusOverride.Load(); value >= 0 {
		return value
	}
	return MenuCardRadius
}

// MenuPanelRadiusValue is the inner panel and card radius at paint time. An
// explicit radius keeps the outer card one step rounder than the cards and
// panels inside it, so borderRadius: 8 yields 8 px cards with 6 px inner
// panels, borderRadius: 4 yields 4 px / 2 px and 0 stays sharp everywhere.
func MenuPanelRadiusValue() int32 {
	value := borderRadiusOverride.Load()
	if value < 0 {
		return MenuPanelRadius
	}
	switch {
	case value == 0:
		return 0
	case value <= 2:
		return value
	default:
		return value - 2
	}
}

// NotifyHistoryCardRadiusValue is the Notification Center card radius: it
// follows the inner menu panel radius.
func NotifyHistoryCardRadiusValue() int32 {
	return MenuPanelRadiusValue()
}

// NotifyCornerRadiusValue is the floating notification popup radius at paint
// time.
func NotifyCornerRadiusValue() int32 {
	if value := borderRadiusOverride.Load(); value >= 0 {
		return value
	}
	return NotifyCornerRadius
}

// OSDCapsuleRadiusValue is the OSD capsule radius at paint time.
func OSDCapsuleRadiusValue() int32 {
	if value := borderRadiusOverride.Load(); value >= 0 {
		return value
	}
	return OSDCapsuleRadius
}

// MenuButtonRadiusValue is the small interactive pill radius inside a menu:
// sharp by default, softly rounded up to 4 px when borderRadius is set.
func MenuButtonRadiusValue() int32 {
	value := MenuPanelRadiusValue()
	if value > 4 {
		return 4
	}
	return value
}

var (
	// IslandEQPeriods and IslandEQPhases are the per-bar secondary equalizer
	// periods and phases.
	IslandEQPeriods        = [5]float64{0.73, 0.91, 0.67, 0.83, 1.03}
	IslandEQPhases         = [5]float64{0.10, 1.55, 3.05, 4.25, 5.80}
	IslandEQPausedExpanded = [5]float64{4, 6, 4, 6, 4}
)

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

	// Monochrome architectural silver accent for interactive controls: silver
	// signals interaction and selection without clashing with arbitrary desktop
	// wallpapers, while ActiveGreen, WarningForeground and DangerForeground stay
	// strictly semantic (charging/connected, warning, danger/recording/boost).
	AccentForeground = color.RGBA{R: 0xd4, G: 0xd4, B: 0xd4, A: 0xff}
	// IslandWallpaperAccent is the slightly brighter silver reserved for the
	// expanded island wallpaper picker chrome, without changing the rest of
	// OBAR's shared accent.
	IslandWallpaperAccent = color.RGBA{R: 0xe2, G: 0xe2, B: 0xe6, A: 0xff}
	AccentSurface         = color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x1a}
	AccentOnStrong        = BarBackground

	// The bar surface and every neutral token are pure neutral obsidian / graphite:
	// R, G and B stay equal so no cool-blue cast leaks into the chrome. The
	// workspace states below keep the same neutral family while preserving a
	// strong active / unfocused / inactive contrast.
	BarBackground             = color.RGBA{R: 0x14, G: 0x14, B: 0x14, A: 0xff}
	WorkspaceActiveBackground = color.RGBA{R: 0x32, G: 0x32, B: 0x32, A: 0xff}
	WorkspaceActiveForeground = color.RGBA{R: 0xf0, G: 0xf0, B: 0xf0, A: 0xff}
	// An active workspace on an unfocused monitor stays visible as a quieter
	// recessed block so multi-monitor keyboard focus is readable at a glance.
	WorkspaceUnfocusedBackground = color.RGBA{R: 0x20, G: 0x20, B: 0x20, A: 0xff}
	WorkspaceUnfocusedForeground = color.RGBA{R: 0xa8, G: 0xa8, B: 0xa8, A: 0xff}
	WorkspaceInactiveForeground  = color.RGBA{R: 0x66, G: 0x66, B: 0x66, A: 0xff}
	WorkspaceUrgentForeground    = DangerForeground
	ClockForeground              = color.RGBA{R: 0xe4, G: 0xe4, B: 0xe4, A: 0xff}
	BatteryForeground            = color.RGBA{R: 0xe4, G: 0xe4, B: 0xe4, A: 0xff}
	BatteryChargingForeground    = ActiveGreen
	// A battery at or below 10 % takes the same danger red as the CPU. The
	// alert wins over the charging colour so a very low battery still reads as
	// critical while plugged in.
	BatteryCriticalForeground = DangerForeground
	VolumeForeground          = color.RGBA{R: 0xe4, G: 0xe4, B: 0xe4, A: 0xff}
	// A powered-off Bluetooth adapter keeps a dim glyph, never the danger red.
	BluetoothOffForeground = color.RGBA{R: 0x66, G: 0x66, B: 0x66, A: 0xff}
	// A GitHub count of zero dims the glyph and value without hiding the slot.
	GitHubZeroForeground = color.RGBA{R: 0x66, G: 0x66, B: 0x66, A: 0xff}
	// GitHubFollowGlyph and GitHubStarGlyph are Font Awesome's user-plus and
	// star, verified in CaskaydiaCove 3.5.0 for the activity rows.
	GitHubFollowGlyph rune = '\U0000F234'
	GitHubStarGlyph   rune = '\U0000F005'
	ModuleForeground       = color.RGBA{R: 0xe4, G: 0xe4, B: 0xe4, A: 0xff}
	// Every danger tone shares the readable danger red.
	NetworkDisconnectedForeground = DangerForeground
	CPUCriticalForeground         = DangerForeground
	RecordingForeground           = DangerForeground
	RecordingDot                  = DangerForeground
	NixUpdateForeground           = color.RGBA{R: 0xe4, G: 0xe4, B: 0xe4, A: 0xff}
	NixUpdateWarningForeground    = WarningForeground
	NixUpdateCriticalForeground   = DangerForeground
	// The AI module reuses the nix warning tone rather than introducing a new
	// colour, so "attention" reads the same across the bar.
	AIUsageWarningForeground = WarningForeground
	// The AI bar's critical red is the shared readable danger tone. Its value
	// stays the normal foreground, so only the glyph takes this tone.
	AIUsageCriticalForeground = DangerForeground
	// Phase 10 menu card palette. A pure neutral obsidian / graphite family:
	// every token keeps R == G == B so the chrome never picks up a blue cast.
	// The card base is the bar's own surface so an open menu reads as one
	// native plane with the bar.
	MenuBackground = color.RGBA{R: 0x14, G: 0x14, B: 0x14, A: 0xff}
	// The focused password prompt is a compact sub-card; a slightly raised
	// tone keeps it readable as its own card while every list stays on the
	// bar surface.
	MenuPromptBackground = color.RGBA{R: 0x1a, G: 0x1a, B: 0x1a, A: 0xff}
	// Inner panels and boxes are a translucent frosted-glass white wash, not
	// dead opaque slabs: the compositor's wallpaper blur stays visible through
	// them in 0.85 translucent mode, and they still lift a step to #1e1e1e
	// over the opaque card surface. The 1 px hairline frames them.
	MenuPanelBackground    = color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x0b}
	MenuDivider            = color.RGBA{R: 0x2a, G: 0x2a, B: 0x2a, A: 0xff}
	MenuSelectedBackground = color.RGBA{R: 0x2b, G: 0x2b, B: 0x2b, A: 0xff}
	// CalendarTodayFill is today's quiet sage-tinted cell wash. It is a
	// semantic token of its own: the calendar keeps this subtle block with no
	// bottom rail even though popup rows no longer fill on hover.
	CalendarTodayFill = AccentSurface
	// MenuMeterTrack is the recessed track behind a read-only meter. It stays
	// the same dark graphite as a selected row so the fill, not the trough,
	// carries the metric.
	MenuMeterTrack          = MenuSelectedBackground
	MenuForeground          = color.RGBA{R: 0xe4, G: 0xe4, B: 0xe4, A: 0xff}
	MenuSecondaryForeground = color.RGBA{R: 0x94, G: 0x94, B: 0x94, A: 0xff}
	// TimerLineRunningForeground is the warm amber progress line while a
	// countdown runs. A paused timer freezes in the secondary gray and a
	// Pomodoro break uses the shared active green.
	TimerLineRunningForeground = color.RGBA{R: 0xed, G: 0xbd, B: 0x75, A: 0xff}
	TimerLinePausedForeground  = MenuSecondaryForeground
	TimerLineBreakForeground   = ActiveGreen
	// MenuReadForeground is a read feed title: quieter than unread but still
	// legible on the card surface.
	MenuReadForeground = color.RGBA{R: 0xa8, G: 0xa8, B: 0xa8, A: 0xff}
	// MenuDimForeground keeps a disabled row readable but clearly inactive.
	MenuDimForeground = color.RGBA{R: 0x66, G: 0x66, B: 0x66, A: 0xff}
	// LayoutCheckboxBorder outlines the Phase 13 editor's 12 px checkbox mark.
	LayoutCheckboxBorder = color.RGBA{R: 0x59, G: 0x59, B: 0x59, A: 0xff}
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
	// DiskSegmentColors are the six calm, desaturated folder tones on the disk
	// card's segmented storage meter. They stay muted enough to sit on obsidian
	// without reading as an alarm palette; the sage first tone matches
	// ActiveGreen so the card still belongs to the shared theme, while the
	// remaining tones give every root-pool folder its own categorical dot.
	DiskSegmentColors = [6]color.RGBA{
		{R: 0x7d, G: 0xa6, B: 0x80, A: 0xff},
		{R: 0x6f, G: 0x97, B: 0xb8, A: 0xff},
		{R: 0xc4, G: 0xa2, B: 0x65, A: 0xff},
		{R: 0x9e, G: 0x82, B: 0xb0, A: 0xff},
		{R: 0xb7, G: 0x7f, B: 0x89, A: 0xff},
		{R: 0x66, G: 0xa5, B: 0xa3, A: 0xff},
	}
	// DiskOtherFill is the neutral cool-gray segment for used space that the
	// scanned home folders do not account for. It stays distinct from both the
	// coloured folder segments and the dark free-space track.
	DiskOtherFill = color.RGBA{R: 0x8a, G: 0x8f, B: 0x98, A: 0xff}
	// MenuBoxFill is the AI account box's inner surface, the same translucent
	// frosted-glass wash as the volume card's boxes; the default menu box stays
	// transparent.
	MenuBoxFill = color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0x0b}
	// Segmented controls keep their selected cell readable over both the opaque
	// card and a bright blurred wallpaper. The active cell is a clean sage-tinted
	// fill with no bottom rail, matching Calendar today, and the dividers remain
	// crisp neutral hairlines. Hover is foreground-only, never a fill.
	MenuSegmentActiveFill = AccentSurface
	// StatusActiveGreen is the quiet sage-green dot on the active AI account.
	StatusActiveGreen = ActiveGreen
	MenuScrollThumb   = color.RGBA{R: 0x59, G: 0x59, B: 0x59, A: 0xff}
	// MenuHoverBackground is only for the floating notification strip's "+N
	// more" affordance; popup menus brighten their foreground instead of
	// filling a hover band.
	MenuHoverBackground = color.RGBA{R: 0x22, G: 0x22, B: 0x22, A: 0xff}
	// Menu hover is a foreground-only lift: a primary label steps from
	// MenuForeground (#e4e4e4) to this brightest neutral, a secondary label
	// from MenuSecondaryForeground (#949494) to MenuForeground, and an icon or
	// chevron from #949494 straight to this tone.
	MenuHoverForeground = color.RGBA{R: 0xf5, G: 0xf5, B: 0xf5, A: 0xff}
	// The media cover placeholder is a neutral dark block, never a coloured
	// random square.
	MenuArtPlaceholder = color.RGBA{R: 0x20, G: 0x20, B: 0x20, A: 0xff}
	MenuArtGlyph       = color.RGBA{R: 0x59, G: 0x59, B: 0x59, A: 0xff}
	// A pressed transport glyph reads a step dimmer than the primary text
	// without reusing that token.
	MenuPressForeground = color.RGBA{R: 0xa8, G: 0xa8, B: 0xa8, A: 0xff}

	MediaForeground = color.RGBA{R: 0xe4, G: 0xe4, B: 0xe4, A: 0xff}
	// Paused media is the playing colour at the owner's 0.4 CSS opacity, not a
	// separate solid token. Over the card surface it composites to a dim gray.
	MediaPausedForeground = color.RGBA{R: 0xe4, G: 0xe4, B: 0xe4, A: 0x66}

	// A tray item with no usable image gets a dim block instead of an empty
	// hole in the right chain.
	TrayPlaceholderForeground = color.RGBA{R: 0x59, G: 0x59, B: 0x59, A: 0xff}

	// Only the background follows surface opacity. The progress fill is sage
	// accent in normal use while the icon and percentage stay neutral; mute
	// uses muted gray (0.4 alpha) for both and takes precedence over the red
	// danger tone for amplified audio above 100 %.
	OSDCapsuleBackground   = color.RGBA{R: 0x14, G: 0x14, B: 0x14, A: 0xff}
	OSDTrackBackground     = color.RGBA{R: 0x2b, G: 0x2b, B: 0x2b, A: 0xff}
	OSDForeground          = color.RGBA{R: 0xe4, G: 0xe4, B: 0xe4, A: 0xff}
	OSDForegroundMuted     = color.RGBA{R: 0xe4, G: 0xe4, B: 0xe4, A: 0x66}
	OSDAmplifiedForeground = DangerForeground

	// Only a critical notification gets a 2 px danger accent; low and normal
	// have no accent. The body line uses the read-tone gray.
	NotifyUrgencyCritical = DangerForeground
	NotifyBodyForeground  = MenuReadForeground

	// WallpaperDimOverlay fades a side preview towards the card surface without
	// copying the image, so the carousel keeps its 0.65 opacity rhythm.
	WallpaperDimOverlay = color.RGBA{R: 0x14, G: 0x14, B: 0x14, A: 0x73}

	// Island timer tones. Idle and running use the clock foreground, paused
	// steps down to secondary, and completion uses the shared warning amber.
	IslandTimerIdleForeground      = ClockForeground
	IslandTimerRunningForeground   = ClockForeground
	IslandTimerPausedForeground    = MenuSecondaryForeground
	IslandTimerDoneForeground      = WarningForeground
	IslandTimerButtonFill          = MenuPanelBackground
	IslandTimerButtonHoverFill     = AccentSurface
	IslandTimerButtonForeground    = MenuForeground
	IslandTimerButtonHoverText     = MenuHoverForeground
	IslandTimerPauseBarsForeground = MenuSecondaryForeground
)

// Opill panel logical dimensions and gutter bounds, shared between geometry,
// tier sizing, and panel renderers.
const (
	IslandMediaWidth  int32 = 352
	IslandMediaHeight int32 = 148
	IslandPanelWidth  int32 = 344
	IslandPanelHeight int32 = 216
	IslandWideWidth   int32 = 584
	IslandWideHeight  int32 = 216
	IslandWideGutter  int32 = 8
	IslandTierPadX    int32 = 16
	IslandTierPadY    int32 = 12
	IslandPanelRadius int32 = 28

	// Compact media pill (220x28) and expanded media card (352x148) layout.
	// All values are logical pixels relative to the pill's top-left corner.
	IslandCompactMediaWidth    int32 = 220
	IslandCompactMediaHeight   int32 = 28
	IslandCompactMediaRadius   int32 = 14
	IslandCompactArtX          int32 = 8
	IslandCompactArtY          int32 = 5
	IslandCompactArtSize       int32 = 18
	IslandCompactArtRadius     int32 = 4
	IslandCompactTitleX        int32 = 34
	IslandCompactTitleWidth    int32 = 152
	IslandCompactTitleHeight   int32 = 28
	IslandCompactEQX           int32 = 194
	IslandCompactEQY           int32 = 7
	IslandCompactEQWidth       int32 = 18
	IslandCompactEQHeight      int32 = 14
	IslandMediaArtX            int32 = 16
	IslandMediaArtY            int32 = 14
	IslandMediaArtSize         int32 = 52
	IslandMediaArtRadius       int32 = 10
	IslandMediaTitleX          int32 = 80
	IslandMediaTitleY          int32 = 20
	IslandMediaTitleWidth      int32 = 220
	IslandMediaTitleHeight     int32 = 20
	IslandMediaSubtitleY       int32 = 40
	IslandMediaSubtitleHeight  int32 = 18
	IslandMediaEQX             int32 = 314
	IslandMediaEQY             int32 = 32
	IslandMediaEQWidth         int32 = 22
	IslandMediaEQHeight        int32 = 16
	IslandMediaElapsedX        int32 = 16
	IslandMediaTimeY           int32 = 72
	IslandMediaTimeWidth       int32 = 44
	IslandMediaTimeHeight      int32 = 24
	IslandMediaTrackX          int32 = 64
	IslandMediaTrackY          int32 = 81
	IslandMediaTrackWidth      int32 = 224
	IslandMediaTrackHeight     int32 = 6
	IslandMediaSeekY           int32 = 72
	IslandMediaSeekHeight      int32 = 24
	IslandMediaTotalX          int32 = 292
	IslandMediaPrevX           int32 = 100
	IslandMediaPlayPauseX      int32 = 156
	IslandMediaNextX           int32 = 212
	IslandMediaTransportY      int32 = 102
	IslandMediaTransportWidth  int32 = 40
	IslandMediaTransportHeight int32 = 36
	IslandEQBarWidth           int32 = 2
	IslandEQBarGapCompact      int32 = 2
	IslandEQBarGapExpanded     int32 = 3
	IslandEQBarRadius          int32 = 1
	IslandMediaThumbRadius     int32 = 4
	IslandMediaTimestampGap    int32 = 4
	IslandMediaTrackMinWidth   int32 = 120
	IslandEQInterval                 = time.Second / 30

	// Continuous five-bar synthetic equalizer motion (island section). The
	// primary travelling wave keeps the bars coherent left to right while each
	// bar adds a slower independent secondary wave.
	IslandEQPrimaryPeriod  = 0.50
	IslandEQPrimaryOffset  = 0.35
	IslandEQPrimarySlope   = 1.08
	IslandEQPrimaryAmp     = 3.5
	IslandEQSecondaryAmp   = 1.5
	IslandEQBaseHeight     = 9.0
	IslandEQExpandedOffset = 2.0

	// Compact recording dot geometry (logical pill-local px).
	IslandCompactRecordingSlot      int32 = 18 // legacy +18 reserve, superseded below
	IslandCompactRecordingInset     int32 = 12
	IslandCompactRecordingDotRadius int32 = 3
	IslandCompactRecordingHitSize   int32 = 20
	// Unified compact layout: primary ink always ends at W-PrimaryClearance so
	// the red dot keeps at least 7 px of clear gap.
	IslandCompactPrimaryClearance int32 = 22

	IslandCompactClockWidth       int32 = 76
	IslandCompactClockTimeRight   int32 = 54
	IslandCompactElapsedWidth     int32 = 128
	IslandCompactElapsedHourWidth int32 = 152
	IslandCompactElapsedClockCX   int32 = 32
	IslandCompactElapsedDividerX  int32 = 59
	IslandCompactElapsedDividerY  int32 = 8
	IslandCompactElapsedDividerH  int32 = 12
	IslandCompactElapsedRight     int32 = 106
	IslandCompactElapsedHourRight int32 = 130
	IslandCompactMediaRecWidth    int32 = 234
	IslandCompactOSDWidth         int32 = 232
	IslandCompactOSDRecWidth      int32 = 242
	IslandCompactMaxElapsedIndexW int32 = 30

	// Compact workspace row geometry (logical px). Normal rows use a 14x6
	// active capsule, 4x4 dots and 6 px gaps; overflow rows (>11 workspaces)
	// use a numbered 34x16 active capsule with 4 px dots/gaps so both full
	// rows measure 114 px inside 12 px side padding.
	IslandWorkspaceActiveWidth     = 14.0
	IslandWorkspaceActiveHeight    = 6.0
	IslandWorkspaceDotDiameter     = 4.0
	IslandWorkspaceGap             = 6.0
	IslandWorkspaceOverflowActiveW = 34.0
	IslandWorkspaceOverflowActiveH = 16.0
	IslandWorkspaceOverflowRadius  = 8.0
	IslandWorkspaceOverflowGap     = 4.0
	IslandWorkspaceOverflowDot     = 2.0
	IslandWorkspacePadX            = 12.0

	IslandDateInfoTimeX      int32 = 20
	IslandDateInfoTimeY      int32 = 25
	IslandDateInfoTimeWidth  int32 = 312
	IslandDateInfoTimeHeight int32 = 28
	IslandDateInfoDateY      int32 = 55
	IslandDateInfoDateHeight int32 = 22
	IslandDateInfoSubtitleY  int32 = 83
	IslandDateInfoSubtitleH  int32 = 18

	// Expanded island wallpaper carousel geometry, in logical pill-local
	// pixels (584x216 at rest; narrower outputs keep the same vertical
	// anchors around the resolved pill centre).
	IslandWallpaperSnapDuration                  = 180 * time.Millisecond
	IslandWallpaperSearchToggleX           int32 = 16
	IslandWallpaperSearchToggleY           int32 = 12
	IslandWallpaperSearchToggleSize        int32 = 32
	IslandWallpaperSearchToggleRadius      int32 = 16
	IslandWallpaperSearchFieldMaxWidth     int32 = 296
	IslandWallpaperSearchFieldHeight       int32 = 32
	IslandWallpaperSearchFieldRadius       int32 = 16
	IslandWallpaperSearchHorizontalReserve int32 = 120
	IslandWallpaperClearHitInsetRight      int32 = 4
	IslandWallpaperClearHitInsetY          int32 = 2
	IslandWallpaperClearHitSize            int32 = 28
	IslandWallpaperClearHitRadius          int32 = 14
	IslandWallpaperCarouselInsetX          int32 = 12
	IslandWallpaperCarouselTop             int32 = 54
	IslandWallpaperCarouselHeight          int32 = 150
	IslandWallpaperCardCenterY             int32 = 118
	IslandWallpaperSideOffset              int32 = 172
	IslandWallpaperOuterOffset             int32 = 312
	IslandWallpaperFocalWidth              int32 = 192
	IslandWallpaperFocalHeight             int32 = 108
	IslandWallpaperFocalRadius             int32 = 12
	IslandWallpaperSideWidth               int32 = 128
	IslandWallpaperSideHeight              int32 = 72
	IslandWallpaperSideRadius              int32 = 8
	IslandWallpaperCaptionGap              int32 = 6
	IslandWallpaperFocalCaptionHeight      int32 = 20
	IslandWallpaperSideCaptionHeight       int32 = 18
	IslandWallpaperFocusOutline            int32 = 2
	IslandWallpaperFocusSeparation         int32 = 1
	IslandWallpaperHoverOutline            int32 = 1
	IslandWallpaperAppliedBadgeSize        int32 = 20
	IslandWallpaperAppliedBadgeInset       int32 = 6
	IslandWallpaperAppliedBadgeRadius      int32 = 10
	IslandWallpaperErrorClipInset          int32 = 10
	IslandWallpaperErrorPillHeight         int32 = 26
	IslandWallpaperErrorPillRadius         int32 = 13
	IslandWallpaperErrorTextInset          int32 = 10

	// Compact timer pill (124x28, 138x28 with recording dot) and expanded
	// timer control card (252x108, r28). All values are logical pixels relative
	// to the pill's top-left corner unless noted.
	IslandCompactTimerWidth      int32 = 124
	IslandCompactTimerRecWidth   int32 = 138
	IslandTimerTextInsetX        int32 = 4
	IslandTimerCardWidth         int32 = 252
	IslandTimerCardHeight        int32 = 108
	IslandTimerHeaderCenterY     int32 = 30
	IslandTimerHeaderHeight      int32 = 24
	IslandTimerButtonY           int32 = 56
	IslandTimerButtonHeight      int32 = 34
	IslandTimerButtonMarginX     int32 = 16
	IslandTimerButtonGap         int32 = 8
	IslandTimerButtonPresetWidth int32 = 68
	IslandTimerButtonActionWidth int32 = 106
	IslandTimerButtonRadius      int32 = 17
	IslandTimerPauseBarWidth     int32 = 2
	IslandTimerPauseBarHeight    int32 = 8
	IslandTimerPauseBarGap       int32 = 2
	IslandTimerPauseBarRadius    int32 = 1
	IslandTimerPauseTextGap      int32 = 4
	IslandTimerDoneCueWidth      int32 = 18
	IslandTimerDoneCueHeight     int32 = 2
	IslandTimerDoneCueBottom     int32 = 6
	IslandTimerDoneCueRadius     int32 = 1
)
