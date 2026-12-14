// Package menu implements the reusable Obar popup: a row list next to the bar.
// Phase 10 adds the shared card palette and one slide motion: a full-size card
// translates out from behind the bar, so every menu uses the same items and
// motion table and feels the same.
package menu

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"reflect"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Anchor is the horizontal side a card settles by, mirroring the bar's layout
// sections. Left and right attach flush to the monitor edge; center is the
// output centre. AnchorAt follows a screen x instead, for a card that belongs
// to the clicked item rather than its layout section.
type Anchor int

const (
	AnchorRight Anchor = iota
	AnchorCenter
	AnchorLeft
	AnchorAt
)

// Header is the card's top row. ActionID makes the switch or an icon button
// actionable. ExtraActionID and ExtraActionIcon add a second 28 px icon button
// immediately left of the switch or primary icon; ExtraActionSpin replaces its
// glyph with a rotating ring while the card is open, for an in-progress scan.
// SwitchKeepOpen leaves the card up after the switch is clicked, for a switch
// that reports its progress in the card.
type Header struct {
	Title string
	Icon  rune
	// Subtitle is an optional quiet count or suffix drawn 8 px after Title in
	// MenuSecondaryForeground.
	Subtitle       string
	ActionID       string
	ActionDisabled bool
	// ActionIcon draws a 28 px icon button at the card's right edge when the
	// header is not a switch. ActionActive highlights it as on and
	// ActionKeepOpen leaves the card up after a click.
	ActionIcon     rune
	ActionActive   bool
	ActionKeepOpen bool
	// ExtraActionActive highlights the secondary icon button, such as an
	// enabled do-not-disturb toggle.
	ExtraActionActive   bool
	Switch              bool
	SwitchOn            bool
	SwitchKeepOpen      bool
	ExtraActionID       string
	ExtraActionIcon     rune
	ExtraActionSpin     bool
	ExtraActionDisabled bool
}

// Tab is one tab in a tab bar. ID is the action reported by a click.
type Tab struct {
	Label string
	ID    string
}

// Segment is one cell of a horizontal segmented control. ID is the action
// reported by a click; Icon and Label may be used alone or together. Danger
// paints the cell's text in the muted danger tone on the normal neutral frosted
// background, never a red fill, for a destructive choice such as Cancel.
type Segment struct {
	ID     string
	Icon   rune
	Label  string
	Active bool
	Danger bool
	// Primary paints a single-cell button's label in the primary foreground at
	// rest, so a lone Start reads stronger than a quieter secondary action.
	Primary bool
}

// MeterSegment is one coloured slice of a Meter's track. Percent is that
// slice's share of the whole 100% bar, not a share of the filled part.
type MeterSegment struct {
	Percent float64
	Color   color.RGBA
}

// Item is one row in a menu card. Height overrides the default height. Section
// draws a small label; Inset draws a distinct block (the Wi-Fi current
// connection). Icon renders a Nerd Font glyph in a fixed left column. Trailing
// and TrailingDetail are right-aligned values such as a signal percentage and
// the connected marker. ActionLabel is a small right-aligned action inside an
// inset block.
type Item struct {
	ID             string
	Label          string
	Detail         string
	Trailing       string
	TrailingDetail string
	ActionID       string
	ActionLabel    string
	ActionIcon     rune
	// ActionID2/ActionIcon2 add a second icon button left of the first; on its
	// own it is a plain row's only button, rightmost.
	ActionID2   string
	ActionIcon2 rune
	// ActionSpin replaces the first icon button with the shared rotating ring
	// while a read is in flight. ActionDisabled/ActionDisabled2 report a
	// disabled press without closing the card.
	ActionSpin      bool
	ActionDisabled  bool
	ActionDisabled2 bool
	TrailingLock    bool
	Suffix          string
	Icon            rune
	Height          int32
	Section         bool
	Inset           bool
	Pinned          bool
	Spacer          bool
	DetailCritical  bool
	// DetailWarning colours a plain row's detail, trailing value and
	// label-only text, and a Meter's number and fill, with the warning tone
	// between normal and critical.
	DetailWarning bool
	Current       bool
	Disabled      bool
	// Static rows keep the normal text colour but ignore clicks.
	Static bool
	// Heading draws a quiet 11 px regular label at the text edge, used for the
	// AI card's model-pool section labels. It never hovers or clicks.
	Heading bool
	// KeepOpen invokes the selection without closing the card (password flow).
	KeepOpen bool
	// Prompt is the inline password field inserted under its network row.
	Prompt bool
	// Input draws an inline text field in the shared frosted box. The menu owns
	// the typed value while the page is open; InputValue seeds it when the card
	// opens and InputError replaces the trailing return glyph with a warning
	// hint. A page with one Input row takes printable keys immediately.
	Input            bool
	InputPlaceholder string
	InputValue       string
	InputError       string
	// Center centres a plain row's label in the card's text column, for a
	// prominent readout such as the timer countdown.
	Center bool
	// Separator draws a divider row; it is never hovered or clicked.
	Separator bool
	// Submenu draws a chevron in the trailing column.
	Submenu bool
	// Check and Radio draw a toggle glyph in the leading icon column.
	// ToggleOn fills it; Indeterminate draws the mixed state.
	Check         bool
	Radio         bool
	ToggleOn      bool
	Indeterminate bool
	// Slider draws a compact level row: an optional mute glyph in the icon
	// column, a 4 px track and a right-aligned trailing value. The track maps a
	// click or drag to a percentage; ActionID is the glyph's mute action.
	// SliderPercent keeps the trailing value in sync as "<level>%" while the
	// pointer moves, so the number never lags the fill.
	Slider        bool
	SliderPercent bool
	// SliderMin/SliderMax default to 0..100 when both are zero. SliderStep
	// snaps the value to that increment (0 or 1 means every integer).
	SliderMin  int
	SliderMax  int
	SliderStep int
	// SliderMarks adds a framed, marked slider: tick marks and quiet labels
	// under the track. SliderAllowed narrows the selectable stops; marks outside
	// it draw dimmer.
	SliderMarks   []int
	SliderAllowed []int
	// SliderCommitOnRelease previews smoothly while dragging and reports one
	// onLevel on release, or immediately for a wheel step.
	SliderCommitOnRelease bool
	Level                 int
	// Progress draws the playback bar: elapsed and total times at the edges and
	// a rounded filled track between them. Level is the filled percentage,
	// Trailing the elapsed text and ProgressTotal the total. Seekable makes the
	// track a working seek target; a row without a length disables it.
	Progress      bool
	ProgressTotal string
	Seekable      bool
	// Meter draws a read-only metric: a small secondary label, the percent
	// (Trailing) right-aligned bold, a 5 px track under it, and an optional
	// 10 px reset line (TrailingDetail) under the label. It never hovers,
	// selects or starts an interaction.
	Meter bool
	// CoreBars draws the CPU card's compact per-core strip: one vertical mini
	// bar per entry, evenly spread across the text width and filled bottom-up
	// from its 0..100 value. More than 32 cores are bucketed into 32 columns
	// using each bucket's busiest core. It is static and pointer-inert.
	CoreBars []int
	// MeterSegments splits a Meter's track into coloured slices instead of one
	// solid fill. DetailWarning and DetailCritical keep the plain warning fill
	// so low-space urgency stays unmistakable.
	MeterSegments []MeterSegment
	// EndDot draws a 6 px filled status dot at the right text edge, used for
	// the active AI account.
	EndDot bool
	// DetailQuiet draws Detail in the 11 px secondary line instead of the
	// normal 12 px semibold detail.
	DetailQuiet bool
	// Footer draws a 28 px footer row: Label in the 12 px regular tone on the
	// left and ActionIcon in its own 28 px hover box on the right. FooterSpin
	// replaces the glyph with the shared rotating ring while a read runs.
	Footer     bool
	FooterSpin bool
	// Track draws the media card's header: a cover image (or a neutral
	// placeholder), the title (Label), the artist (Detail) and an optional
	// album, with the text column centred beside the art. CornerID and
	// CornerIcon add a small top-right button, used to open the player picker.
	Track      bool
	Album      string
	Art        *image.NRGBA
	ArtSize    int32
	CornerID   string
	CornerIcon rune
	// Corner marks the item a Track row's top-right button reports.
	Corner bool
	// Transport draws a centred previous / play-pause / next cluster. The glyphs
	// come from the three icon fields and each 32 px box reports its own ID, so
	// the caller routes the three controls.
	Transport     bool
	PreviousIcon  rune
	PlayPauseIcon rune
	NextIcon      rune
	PreviousID    string
	PlayPauseID   string
	NextID        string
	// MiddleEllipsis keeps both ends of a long label, for device names.
	MiddleEllipsis bool
	// Box draws the row inside a 1 px divider-toned pane inset 8 px from the
	// card edges. BoxStart and BoxEnd open and close the pane's rounded border.
	Box      bool
	BoxStart bool
	BoxEnd   bool
	// BoxAccent turns a BoxStart..BoxEnd group into an active block: a neutral
	// raised wash with no coloured rail and no outline.
	BoxAccent bool
	// EndMark is a right-aligned text glyph, such as the picker's current
	// marker. It reserves only its own width.
	EndMark string
	// LargeIcon draws the icon from the 16 px fallback face and centres it in
	// the icon column, for device glyphs.
	LargeIcon bool
	// TightIcon hugs a plain row's label to its leading icon: 6 px after the
	// glyph's advance instead of reserving the shared icon column. It is
	// ignored with LargeIcon.
	TightIcon bool
	// Secondary is a dim continuation after the label on the same line, for a
	// media title. It is fitted to the width left after the label.
	Secondary string
	// QuietSecondary is an 11 px secondary continuation after the label, for a
	// panel header's plan. It keeps a 6 px gap and is fitted like Secondary.
	QuietSecondary string
	// TitleFace draws the row's label with the 13 px semibold title face.
	TitleFace bool
	// QuietLabel draws the row's label with the 11 px regular face in the
	// secondary tone, for compact metadata lines inside boxed hero cards.
	QuietLabel bool
	// Dot draws a small secondary dot before the label, marking a stream that
	// is playing without a row highlight.
	Dot bool
	// LeadingDot draws a 6 px colour dot before the label on a plain row, used
	// by the disk card to tie a folder row to its meter segment. LeadingDotSlot
	// reserves the same column when a later row has no dot, so every folder
	// name shares one left edge.
	LeadingDot     color.RGBA
	LeadingDotSlot bool
	// LabelDot draws a 6 px inline status dot immediately after the row's
	// measured, ellipsized label, 6 px past the text. The label column reserves
	// the gap and dot first, so a long device name never collides with it or
	// with the right-hand action icons.
	LabelDot color.RGBA
	// Image draws a raster icon in the icon column instead of Icon. TightIcon
	// hugs the label 6 px after the image's advance.
	Image *image.NRGBA
	// Panel is the id of the soft box this row belongs to; adjacent rows with
	// the same id share one panel-toned rounded surface inset 8 px from the card.
	// StartsPanel marks the first row, whose PanelHeight covers the group.
	Panel       string
	StartsPanel bool
	// Tabs draws the card's tab header. ActiveTab names the selected tab; a
	// click on a tab reports that tab's ID and keeps the card open.
	Tabs      []Tab
	ActiveTab int
	// Segments draws one horizontal frosted-glass segmented control. Each cell
	// reports its ID with KeepOpen, so a battery profile or charge limit is one
	// click without closing the card.
	Segments []Segment
	// Feed draws one inset frosted-glass notification card: a metadata line
	// with an optional subject-type glyph, the source and a right-aligned
	// relative time, a title and a reason. FeedUnread adds a 2 px accent bar and
	// FeedRead makes the title quieter.
	Feed       bool
	FeedSource string
	FeedReason string
	FeedUnread bool
	FeedRead   bool
	// FeedTypeIcon is the subject-type Nerd Font glyph drawn before FeedSource
	// on the metadata line.
	FeedTypeIcon rune
	// AvatarRow draws an inset activity card: a two-line row with a circular
	// initial and an optional small event glyph before the action text.
	AvatarRow     bool
	AvatarInitial string
	AvatarAction  string
	AvatarGlyph   rune
	// ActionRow draws a 28 px row of up to two right-aligned icon buttons.
	ActionRow bool
	// NoHover keeps a clickable row from drawing a hover/selected band.
	NoHover bool
	// PanelHeader draws the panel behind the card header as well, so a list
	// panel includes its glyph/toggle row.
	PanelHeader bool
	// TitleRow draws a list-panel title: an icon and a label with a capsule
	// switch on the right. ActionID is the switch action.
	TitleRow    bool
	PanelHeight int32
	// Notification draws a 52 px two-line history row: Label as the 13 px
	// semibold title with Trailing as the 10 px relative time on that line,
	// and Detail as the 12 px body. Critical adds the 2 px danger accent at
	// the row's left edge. Static rows carry the "… N more" and empty-state
	// text.
	Notification bool
	Critical     bool
	// Delete marks the notification row's 20 px trash hit box in a synthetic
	// item from itemAtLocked; the card's delete callback removes the row.
	Delete bool
	// FeedAction marks a synthetic item from itemAtLocked when the pointer hits
	// a Feed row's per-card mark-read button.
	FeedAction bool
	// Split draws two equal panel-toned device boxes side by side, output on
	// the left and input on the right, each with a small label, a device row
	// with its picker chevron and one level row.
	Split bool
	Left  PanelContent
	Right PanelContent
}

// PanelContent is one device column inside a Split row. Disabled dims the
// name and drops its picker; LevelDisabled keeps the name usable while the
// level row shows no value and ignores clicks and wheel steps.
type PanelContent struct {
	Label         string
	Name          string
	Detail        string
	PickerID      string
	LevelID       string
	Level         int
	Percent       string
	MuteID        string
	MuteIcon      rune
	Disabled      bool
	LevelDisabled bool
}

type drawState struct {
	header   Header
	items    []Item
	position theme.BarPosition
	scroll   int32
	// hover is the row under the pointer, or -1.
	hover int32
	// actionHover reports a footer, notification-delete or feed mark-read
	// button under the pointer. actionHoverID and actionHoverSlot narrow it to
	// one button on a row with two icon actions: slot 0 none, 1 primary
	// (rightmost) and 2 secondary, so only the hovered glyph brightens.
	actionHover     bool
	actionHoverID   string
	actionHoverSlot int
	closing         bool
	prompt          *promptDraw
	confirm         *confirmDraw
	// calendar is the clock month page. When it is non-nil the card draws the
	// grid instead of the item list.
	calendar *calendarDraw
	// layout is the Phase 13 editor page. When it is non-nil the card draws the
	// three module lanes instead of the item list.
	layout *layoutDraw
	// wallpaper is the Phase 12 picker page. When it is non-nil the card draws
	// the five-preview carousel instead of the item list.
	wallpaper *wallpaperDraw
	// transportHover and transportPress are the media transport box the pointer
	// is over or pressing, or -1. They are plain row indices into the cluster
	// (0 previous, 1 play/pause, 2 next).
	transportHover int32
	transportPress int32
	// segmentHover and segmentPress are one-based (0 means none): the row index
	// plus one and the segment index plus one. Keeping 0 as "none" lets a zero
	// value draw state mean no hover, so tests and transient menus never light
	// the first cell by accident.
	segmentHover    int32
	segmentHoverRow int32
	segmentPress    int32
	segmentPressRow int32
	cornerHover     bool
	headerHover     int
	background      color.RGBA
	// cardWidth and cardHeight are the settled card size the list was measured
	// against. The slide draws the card at this size and only its offset along
	// the bar-normal axis changes; the scroll indicator also uses these
	// instead of the animated plate, so a card still sliding never reports a
	// list that overflows.
	cardWidth  int32
	cardHeight int32
	// barTopPad and barBottomPad are the bar-side content band in logical
	// pixels, split across the card's top and bottom edges.
	barTopPad    int32
	barBottomPad int32
	// anchor places the card within its surface, which is the output for a
	// settled card.
	anchor Anchor
	// borders says which of the card's four edges carries the 1 px hairline.
	// An edge is dropped when the card meets the bar or a monitor boundary.
	borders cardBorders
}

// cardBorders reports whether each card edge draws its hairline.
type cardBorders struct {
	top    bool
	right  bool
	bottom bool
	left   bool
}

type prompt struct {
	rowID       string
	savedScroll int32
	ssid        string
	title       string
	unmasked    bool
	numeric     bool
	maxLength   int
	action      string
	password    []rune
	error       string
	connecting  bool
	revealed    bool
	onSubmit    func(string)
	onCancel    func()
}

type confirm struct {
	question string
	detail   string
	label    string
	single   bool
	onYes    func()
	onNo     func()
}

type confirmDraw struct {
	question string
	detail   string
	label    string
	single   bool
}

type promptDraw struct {
	rowID      string
	title      string
	unmasked   bool
	action     string
	masked     string
	plain      string
	error      string
	connecting bool
	revealed   bool
}

// seekDrawState is the seek preview painted by draw while the pointer drags the
// progress row.
type seekDrawState struct {
	id      string
	percent int
}

// Menu is one reusable popup. It owns a full-screen click catcher on the top
// layer and a card on the overlay layer. Closing hides both instead of
// destroying them: a destroyed surface under the pointer can still receive a
// queued enter/leave event, which crashes go-wayland's generated dispatcher.
type Menu struct {
	mu sync.Mutex

	client    *wl.Client
	output    *wl.Output
	scale     int32
	placement theme.BarPlacement
	faces     *render.FaceSet
	pointer   *wl.PointerRouter
	keyboard  *wl.KeyboardRouter

	header Header
	items  []Item
	// calendar makes this menu instance the clock month card. It is set by
	// OpenCalendar and cleared by a normal Open, so the two modes never leak
	// into each other.
	calendar *calendarState
	// layout makes this menu instance the Phase 13 layout editor. It is set by
	// OpenLayoutPanel and cleared by a normal Open.
	layout *layoutState
	// wallpaper makes this menu instance the Phase 12 picker. It is set by
	// OpenWallpaperPicker and cleared by a normal Open.
	wallpaper *wallpaperState
	// wallpaperOffset is the carousel's snap offset in physical pixels. Draw
	// reads it without m.mu, like the other animation atomics.
	wallpaperOffset atomic.Int32
	// layoutScrollOn keeps the autoscroll frame loop alive while a held row is
	// near the content edge. It is read by the frame callback, which cannot
	// take m.mu.
	layoutScrollOn atomic.Bool
	scroll         int32
	popupX         int32
	hover          int32
	actionHover    bool
	// actionHoverID/actionHoverSlot narrow a multi-button row's hover to one
	// glyph: slot 0 none, 1 primary (rightmost) and 2 secondary. Painting
	// compares the action ID, so hovering Forget brightens only Forget.
	actionHoverID   string
	actionHoverSlot int
	promptToken     uint64
	prompt          *prompt
	confirm         *confirm
	// inputValue/inputError back the page's inline text field. The menu owns
	// them so typing survives a SetItems refresh. onInputSubmit/onInputChange
	// are installed once by SetTextInput.
	inputValue    []rune
	inputError    string
	onInputSubmit func(string)
	onInputChange func(string)
	cardWidth     int32
	iconColumn    int32
	maxHeight     int32
	height        int32
	// barInset is the clear band kept between the bar-attached card edge and
	// the card's content. The audio and media cards carry their own spacers,
	// so they leave it at zero.
	barInset   int32
	background color.RGBA
	// Optional per-card presentation overrides. Zero values keep the shared
	// defaults so every existing card is unchanged.
	textIndent int32
	boxInset   int32
	boxFill    color.RGBA
	anchor     Anchor
	anchorLeft int32
	// anchorY targets a vertical bar card at the clicked module's logical Y
	// midpoint. hasAnchorY false keeps the card on its lane: top for
	// AnchorLeft, bottom for AnchorRight and the middle for AnchorCenter.
	anchorY    int32
	hasAnchorY bool
	// Layout editor bar-position control. The optional control is drawn only
	// after SetLayoutPosition, so existing callers keep the plain editor.
	layoutPosition    theme.BarPosition
	layoutPositionSet bool
	onLayoutPosition  func(theme.BarPosition)
	onSelect          func(Item)
	onDelete          func(string)
	onLevel           func(id string, percent int)
	onLevelPreview    func(id string, value int)
	onLevelStep       func(id string, notches int)
	onSeek            func(id string, percent int)
	onClose           func()
	// onCloseSettled runs once the close transition has finished and the popup
	// is hidden. onClose fires when the close starts, so a caller that frees
	// the card's surfaces must wait for this one. It survives a reopen and is
	// cleared only when it runs or the menu is destroyed.
	onCloseSettled func()

	// levelDrag is true from a press inside a Slider row until the release.
	// levelRow and levelID identify the slider being dragged. levelOverride
	// keeps the last locally chosen level on screen until the audio client
	// reports it back, so a slow confirmation cannot snap the bar backwards
	// under the pointer.
	levelDrag      bool
	levelRow       int32
	levelID        string
	levelOverride  int32
	levelSet       bool
	levelStart     int
	levelStartItem Item
	// pendingHeader/pendingItems retain the latest backend rows received while
	// a slider drag owns the row, so cancel/release can restore real hardware
	// values instead of a fabricated local preview.
	pendingHeader   Header
	pendingItems    []Item
	hasPendingItems bool

	// seekDrag is true from a press inside a Seekable Progress row until the
	// release that performs the seek. seekHold keeps the released value on
	// screen until the next item refresh reports the player's real position.
	seekDrag    bool
	seekID      string
	seekPercent int
	seekHold    bool

	// transportPress is the box whose press has not been released yet; the
	// action fires on release so the press colour is visible.
	transportPress int32
	transportID    string
	transportHover int32
	// segmentPress is the one-based row and segment whose press has not been
	// released yet. The action fires on release only when the pointer is still
	// on the same cell, so a drag off cancels like a normal button.
	segmentPress    int32
	segmentPressRow int32
	segmentPressID  string
	segmentHover    int32
	segmentHoverRow int32
	cornerHover     bool
	// headerHover is the header button under the pointer (0 none, 1 extra,
	// 2 primary icon) and calendarHover is the clock card's hovered box
	// (-1 none, 0 prev, 1 next, 2 month title). Both are plain snapshot fields
	// painted without a timer.
	headerHover   int
	calendarHover int
	// splitHover is the side of a Split row (-1, 0 left, 1 right); splitDrag
	// tracks a slider drag inside one of its two columns.
	splitHover   int
	splitDrag    bool
	splitRow     int32
	splitSide    int
	splitLevelID string

	open      bool
	destroyed bool
	popup     *wl.LayerSurface
	catcher   *wl.LayerSurface
	// keyboardRequest sends a keyboard mode to the popup. Production leaves it
	// nil and the popup surface takes the request; a test sets it to watch the
	// focus retake without a compositor.
	keyboardRequest func(mode uint32)

	// drawState is read by Draw, which runs under the Wayland lock during a
	// configure. It must not take m.mu there: another goroutine can hold m.mu
	// while waiting for that same Wayland lock.
	drawState atomic.Pointer[drawState]

	// progress is the animation position in thousandths: 0 is a sliver at the
	// clicked module, 1000 is the settled card. content is the row fade/rise
	// inside the card.
	progress atomic.Int64
	content  atomic.Int64
	// seekDraw is the preview a seek drag paints instead of the item's Level.
	seekDraw atomic.Pointer[seekDrawState]

	// surfaceW/surfaceH are the popup surface's logical size and padX/padY the
	// transparent padding between it and the card. A page swap grows the
	// surface once to the largest page size and never resizes it again while
	// the card is open, so no page commit shows an old buffer at a new size.
	// pageW/pageH are the logical card size being drawn during the page tween;
	// zero means the card is settled.
	surfaceW int32
	surfaceH int32
	padX     atomic.Int32
	padY     atomic.Int32
	pageW    atomic.Int64
	pageH    atomic.Int64

	animMu         sync.Mutex
	animGeneration uint64
	anim           animation
	promptAnim     promptAnimation
	pageAnim       pageAnimation
	wallpaperAnim  wallpaperAnimation
	lastFrame      time.Time
	watchdog       *time.Timer
	promptProgress atomic.Int64

	// spinActive and spinStart drive the refresh button's rotation and
	// are guarded by animMu, like the animations. spinOn and spinAngle are read
	// by Draw, which cannot take m.mu; the angle is a float64 in bits so the
	// draw path needs no lock.
	spinActive bool
	spinStart  time.Time
	spinOn     atomic.Bool
	spinAngle  atomic.Uint64
}

type pageAnimation struct {
	active   bool
	start    time.Time
	fromW    int32
	fromH    int32
	toW      int32
	toH      int32
	duration time.Duration
}

// wallpaperAnimation is the carousel's 200 ms recentre snap. It is advanced
// once per compositor frame like every other card motion, so a closed picker
// owns no timer.
type wallpaperAnimation struct {
	active     bool
	start      time.Time
	from       float64
	to         float64
	duration   time.Duration
	generation uint64
}

type promptAnimation struct {
	active   bool
	start    time.Time
	from, to float64
	duration time.Duration
}

// animation is advanced once per compositor frame, so a dropped frame does not
// stretch the transition and no timer runs at all.
type animation struct {
	active          bool
	start           time.Time
	from, to        float64
	duration        time.Duration
	ease            func(float64) float64
	contentFrom     float64
	contentTo       float64
	contentDelay    time.Duration
	contentDuration time.Duration
	done            func(uint64)
	generation      uint64
}

// New builds a menu for one output. onSelect runs after the card closes; onClose
// runs whenever the card transitions from open to closed, including outside
// clicks and Escape, so a caller can tear down a subscription.
func New(
	client *wl.Client,
	output *wl.Output,
	scale int32,
	placement theme.BarPlacement,
	faces *render.FaceSet,
	pointer *wl.PointerRouter,
	keyboard *wl.KeyboardRouter,
	onSelect func(Item),
	onClose func(),
) *Menu {
	menu := &Menu{
		client:     client,
		output:     output,
		scale:      scale,
		placement:  placement,
		faces:      faces,
		pointer:    pointer,
		keyboard:   keyboard,
		cardWidth:  theme.MenuWidth,
		iconColumn: theme.MenuIconColumn,
		maxHeight:  theme.MenuMaxCardHeight,
		background: theme.MenuBackground,
		onSelect:   onSelect,
		onClose:    onClose,
	}
	menu.promptProgress.Store(1000)
	menu.splitHover = -1
	menu.calendarHover = -1
	return menu
}

// SetCloseSettled installs the callback that runs after the close transition
// has hidden the popup. A close with no transition to wait for runs it before
// Close returns. It runs at most once per registered call and is cleared when
// the menu is destroyed, so a caller can free the card there instead of in
// onClose.
func (m *Menu) SetCloseSettled(settled func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onCloseSettled = settled
}

// SetLevelHandler installs the callback a Slider row reports its percentage to
// while the pointer is pressed. Cards with more than one slider get the row ID
// so each section can control its own device. It is set once, before the first
// Open.
func (m *Menu) SetLevelHandler(handler func(id string, percent int)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onLevel = handler
}

// SetLevelStepHandler installs the callback for a wheel notch over a Slider
// row. notches is positive towards the end of the axis (down), the same
// convention as the bar.
func (m *Menu) SetLevelStepHandler(handler func(id string, notches int)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onLevelStep = handler
}

// SetLevelPreviewHandler installs the callback a commit-on-release Slider row
// reports its live dragged value to. It never fires the real level command.
func (m *Menu) SetLevelPreviewHandler(handler func(id string, value int)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onLevelPreview = handler
}

// SetSeekHandler installs the callback a Seekable Progress row reports its
// percentage to on release. The card keeps the dragged fill on screen until the
// next item refresh, so the bar never snaps back while the player seeks.
func (m *Menu) SetSeekHandler(handler func(id string, percent int)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onSeek = handler
}

// SetTextInput installs the callbacks for a page's Input row. onSubmit runs
// with the current value on Enter; onChange runs after every edit. Both run
// outside the menu lock, so the caller may rebuild the card with SetItems.
// Typing needs no click or focus step: an open card already owns the keyboard.
func (m *Menu) SetTextInput(onSubmit func(string), onChange func(string)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onInputSubmit = onSubmit
	m.onInputChange = onChange
}

// InputValue returns the page's inline text field value exactly as Enter would
// submit it. A button that starts the typed value reads this instead of
// duplicating the menu's editing state. A closed card or a page without an
// Input row returns an empty string.
func (m *Menu) InputValue() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return string(m.inputValue)
}

// SetInputError replaces the trailing return glyph with one warning hint under
// the typed value. An empty string clears it.
func (m *Menu) SetInputError(text string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.inputError == text {
		return
	}
	m.inputError = text
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
}

// SetBackground overrides the card's inner colour. The media card uses the bar
// background so it merges into the bar; every other card keeps MenuBackground.
func (m *Menu) SetBackground(background color.RGBA) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.background = background
}

// SetAnchor selects the layout section the card settles by. The callers set it
// on every open, so a card opened after a layout change follows the module's
// current section.
// SetNotificationDelete installs the callback for a history row's delete box.
// The callback receives the row ID; the card stays open.
func (m *Menu) SetNotificationDelete(handler func(string)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.onDelete = handler
}

func (m *Menu) SetAnchor(anchor Anchor) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.anchor = anchor
	// A section anchor has no clicked midpoint. Callers that follow a module
	// on a vertical bar call SetAnchorPoint after this and the point wins.
	m.hasAnchorY = false
}

// SetAnchorPoint targets a vertical bar card at the clicked module's logical Y
// midpoint. The card is centred on y and clamped to the output, so the first
// and last modules still sit fully on screen. Horizontal bars ignore it. Pass
// the point after SetAnchor; a later SetAnchor clears it.
func (m *Menu) SetAnchorPoint(y int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.anchorY = y
	m.hasAnchorY = true
}

// ClearAnchorPoint drops the midpoint target so a vertical card settles on its
// lane instead: the top, middle or bottom of the output.
func (m *Menu) ClearAnchorPoint() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.hasAnchorY = false
}

// SetAnchorAt settles the card's left edge at a screen x, clamped to the
// output. The tray card uses it so its right edge lands on the clicked icon
// rather than the tray's layout section.
func (m *Menu) SetAnchorAt(left int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.anchor = AnchorAt
	m.anchorLeft = left
	m.hasAnchorY = false
}

// ResetScroll returns the card to the top of its list. A page change uses it
// so a submenu never opens at the previous page's offset.
func (m *Menu) ResetScroll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.destroyed {
		return
	}
	m.scroll = 0
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
}

// ClearHover drops the pointer hover state. A bar scroll or a sink update can
// repaint the card after the pointer left the popup; clearing here prevents a
// stale row from staying brightened or active.
func (m *Menu) ClearHover() {
	m.mu.Lock()
	if m.hover == -1 && !m.actionHover && m.actionHoverID == "" && m.transportHover == -1 && !m.cornerHover &&
		m.headerHover == 0 && m.calendarHover == -1 && m.segmentHoverRow == 0 && m.segmentHover == 0 {
		m.mu.Unlock()
		return
	}
	m.hover, m.actionHover, m.transportHover, m.cornerHover = -1, false, -1, false
	m.actionHoverID, m.actionHoverSlot = "", 0
	m.headerHover, m.calendarHover = 0, -1
	m.segmentHoverRow, m.segmentHover = 0, 0
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
	m.mu.Unlock()
}

// ClearInteraction also ends a slider drag whose release was lost, so a later
// volume refresh cannot keep the slider frozen at the dragged value.
func (m *Menu) ClearInteraction() {
	m.mu.Lock()
	if m.hover == -1 && !m.actionHover && m.actionHoverID == "" && !m.levelDrag && m.segmentPressRow == 0 && m.segmentHoverRow == 0 {
		m.mu.Unlock()
		return
	}
	m.hover, m.actionHover, m.levelDrag = -1, false, false
	m.actionHoverID, m.actionHoverSlot = "", 0
	m.segmentPressRow, m.segmentPress, m.segmentPressID = 0, 0, ""
	m.segmentHoverRow, m.segmentHover = 0, 0
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
	m.mu.Unlock()
}

// clearActionHoverLocked drops every action-button hover marker.
func (m *Menu) clearActionHoverLocked() {
	m.actionHover = false
	m.actionHoverID, m.actionHoverSlot = "", 0
}

// SetIconColumn changes the leading icon column width. It is meant to be called
// once, before the first Open.
func (m *Menu) SetIconColumn(width int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if width >= 12 {
		m.iconColumn = width
	}
}

// SetWidth changes the card width. It is meant to be called once, before the
// first Open.
func (m *Menu) SetWidth(width int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if width < 80 || width == m.cardWidth {
		return
	}
	m.cardWidth = width
	if m.open && !m.destroyed {
		m.height = m.clampedCardHeightLocked(m.header, m.displayItemsLocked())
		m.clampScrollLocked()
		m.publishDrawStateLocked()
		m.syncSurfaceToCardLocked()
	}
}

// SetBarInset keeps a clear band of inset pixels between the bar-attached card
// edge and the card's content, so a card that merges into the bar still reads
// as inset. Cards that already carry their own content spacers (the audio and
// media cards) leave it at zero.
func (m *Menu) SetBarInset(inset int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if inset < 0 {
		inset = 0
	}
	m.barInset = inset
}

// SetTextIndent overrides the card's horizontal text inset. Zero keeps the
// shared 16 px default.
func (m *Menu) SetTextIndent(indent int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.textIndent = indent
}

// SetBoxInset overrides the TUI box's distance from the card edges. Zero keeps
// the shared 8 px default.
func (m *Menu) SetBoxInset(inset int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.boxInset = inset
}

// SetBoxFill sets the box interior. A zero alpha keeps it transparent.
func (m *Menu) SetBoxFill(fill color.RGBA) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.boxFill = fill
}

func (m *Menu) textIndentValue() int32 {
	if m.textIndent > 0 {
		return m.textIndent
	}
	return theme.MenuTextIndent
}

func (m *Menu) boxInsetValue() int32 {
	if m.boxInset > 0 {
		return m.boxInset
	}
	return theme.MenuBoxInset
}

// barInsetPads splits the bar-side band into the content offset at the card's
// top and a gap before its bottom edge. The band always stays at the bottom of
// the card: a top bar does not mirror the content, so the card looks the same
// attached above or below the bar.
func (m *Menu) barInsetPads() (top, bottom int32) {
	if m.barInset <= 0 {
		return 0, 0
	}
	return 0, m.barInset
}

// contentTopLocked is the first content pixel inside the card, in card-local
// logical pixels: the screen-facing border plus the top band, which is always
// zero because the shared band sits at the bottom of the card.
func (m *Menu) contentTopLocked() int32 {
	top, _ := m.barInsetPads()
	return theme.MenuBorderWidth + top
}

// contentPadsLocked is how much of the card's height the bar-side band takes.
func (m *Menu) contentPadsLocked() int32 {
	top, bottom := m.barInsetPads()
	return top + bottom
}

// SetMaxHeight changes the height cap at which a body list starts scrolling.
func (m *Menu) SetMaxHeight(height int32) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if height < theme.MenuRowHeight {
		return
	}
	m.maxHeight = height
	if m.open && !m.destroyed {
		m.height = m.clampedCardHeightLocked(m.header, m.displayItemsLocked())
		m.clampScrollLocked()
		m.publishDrawStateLocked()
		m.syncSurfaceToCardLocked()
	}
}

// ShowPrompt replaces the card body with the Wi-Fi password prompt and takes
// keyboard focus for it. The list height is restored when the prompt closes.
func (m *Menu) ShowPrompt(rowID, ssid string, onSubmit func(string)) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.showPromptLocked(prompt{
		rowID:     rowID,
		ssid:      ssid,
		title:     ssid,
		maxLength: 63,
		action:    "connect",
		onSubmit:  onSubmit,
	})
}

// ShowPinPrompt asks for a numeric secret with the field unmasked. It is used
// for BlueZ's PIN and passkey requests; Escape cancels and onCancel rejects the
// pending pairing.
func (m *Menu) ShowPinPrompt(title string, maxLength int, onSubmit func(string), onCancel func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if maxLength <= 0 {
		maxLength = 16
	}
	m.showPromptLocked(prompt{
		title:     title,
		unmasked:  true,
		numeric:   true,
		maxLength: maxLength,
		action:    "pair",
		onSubmit:  onSubmit,
		onCancel:  onCancel,
	})
}

func (m *Menu) showPromptLocked(next prompt) {
	if !m.open {
		return
	}
	m.promptToken++
	next.savedScroll = m.scroll
	m.prompt = &next
	m.hover = -1
	m.clearActionHoverLocked()
	m.promptProgress.Store(0)
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.SetKeyboardInteractivity(wl.KeyboardExclusive)
		m.popup.Invalidate()
	}
	m.startPromptAnimationLocked(0, 1)
}

// PromptToken identifies the current prompt, so a late activation result for
// an older network cannot be applied to a new prompt in the same menu.
func (m *Menu) PromptToken() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.promptToken
}

// ShowConfirm replaces the card body with a compact confirmation: one question
// line and a cancel/confirm pair. Nothing happens until the confirm action runs;
// Escape cancels and Enter confirms.
func (m *Menu) ShowConfirm(question, label string, onYes func()) {
	m.ShowConfirmDetail(question, "", label, onYes, nil)
}

// ShowConfirmDetail adds one secondary line under the question, for BlueZ's
// pairing code. onNo runs when the owner cancels, so a pending pairing can be
// rejected instead of waiting for the card to close.
func (m *Menu) ShowConfirmDetail(question, detail, label string, onYes, onNo func()) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.showConfirmLocked(confirm{question: question, detail: detail, label: label, onYes: onYes, onNo: onNo})
}

// ShowNotice is an informational compact card with one close action. BlueZ's
// DisplayPinCode/DisplayPasskey need no answer, so nothing is sent back.
func (m *Menu) ShowNotice(question, detail string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.showConfirmLocked(confirm{question: question, detail: detail, label: "close", single: true})
}

func (m *Menu) showConfirmLocked(next confirm) {
	if !m.open || m.prompt != nil {
		return
	}
	m.confirm = &next
	m.hover = -1
	m.clearActionHoverLocked()
	m.promptProgress.Store(0)
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.SetKeyboardInteractivity(wl.KeyboardExclusive)
		m.popup.Invalidate()
	}
	m.startPromptAnimationLocked(0, 1)
}

// CancelConfirm closes the confirmation without acting.
func (m *Menu) CancelConfirm() {
	m.mu.Lock()
	onNo := m.takeConfirmCancelLocked()
	m.mu.Unlock()
	if onNo != nil {
		onNo()
	}
}

// takeConfirmCancelLocked clears the cancel hook and returns it, so the caller
// can run it outside the lock exactly once.
func (m *Menu) takeConfirmCancelLocked() func() {
	if m.confirm == nil {
		return nil
	}
	onNo := m.confirm.onNo
	m.confirm.onNo = nil
	m.cancelConfirmLocked()
	return onNo
}

func (m *Menu) cancelConfirmLocked() {
	if m.confirm == nil {
		return
	}
	m.startPromptAnimationLocked(m.promptProgressValue(), 0)
}

// ConfirmActive reports whether the confirmation is showing.
func (m *Menu) ConfirmActive() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.confirm != nil
}

const (
	confirmPadding     int32 = 14
	confirmQuestionRow int32 = 32
	confirmDetailRow   int32 = 20
	confirmGap         int32 = 12
	confirmActionRow   int32 = 32
)

func confirmCardBaseHeight(detail bool) int32 {
	// Border + top padding + question + optional detail + gap + action row. No
	// bottom padding: the action row ends at the bar-attached edge, where the
	// bar-side band follows it.
	height := theme.MenuBorderWidth + confirmPadding + confirmQuestionRow + confirmGap + confirmActionRow
	if detail {
		height += confirmDetailRow
	}
	return height
}

// promptCardBaseHeight is the compact password prompt: border, name, gap,
// field, gap and the action row. Like the confirmation it ends flush on the
// bar-attached edge and the card's bar-side band follows it.
func promptCardBaseHeight(hasError bool) int32 {
	height := theme.MenuPromptCompactHeight
	if hasError {
		height += theme.MenuPromptErrorExtra
	}
	return height
}

// confirmCardHeight and promptCardHeight add the card's bar-side band, so the
// prompt and the confirmation keep the same 10 px clear edge as every list.
func (m *Menu) confirmCardHeight() int32 {
	return confirmCardBaseHeight(m.confirm != nil && m.confirm.detail != "") + m.contentPadsLocked()
}

func (m *Menu) promptCardHeight(hasError bool) int32 {
	return promptCardBaseHeight(hasError) + m.contentPadsLocked()
}

// CancelPrompt closes the password prompt without closing the card.

func (m *Menu) CancelPrompt() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cancelPromptLocked()
}

func (m *Menu) cancelPromptLocked() {
	if m.prompt == nil {
		return
	}
	if m.popup != nil {
		m.popup.SetKeyboardInteractivity(wl.KeyboardNone)
	}
	m.startPromptAnimationLocked(m.promptProgressValue(), 0)
}

func (m *Menu) promptProgressValue() float64 {
	return float64(m.promptProgress.Load()) / 1000
}

func (m *Menu) startPromptAnimationLocked(from, to float64) {
	m.animMu.Lock()
	m.promptAnim = promptAnimation{active: true, start: time.Now(), from: from, to: to, duration: 180 * time.Millisecond}
	m.animMu.Unlock()
	m.promptProgress.Store(int64(from*1000 + 0.5))
	if m.popup != nil {
		m.popup.Invalidate()
	}
	m.kickWatchdog()
}

func (m *Menu) finishPromptCollapse() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.confirm != nil {
		m.confirm = nil
		m.promptProgress.Store(0)
		m.publishDrawStateLocked()
		if m.popup != nil {
			m.popup.Invalidate()
		}
		return
	}
	if m.prompt == nil {
		return
	}
	scroll := m.prompt.savedScroll
	m.prompt = nil
	m.hover = -1
	m.clearActionHoverLocked()
	m.promptProgress.Store(0)
	m.scroll = scroll
	m.clampScrollLocked()
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
}

// PromptActive reports whether the password prompt is showing.
func (m *Menu) PromptActive() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.prompt != nil
}

// PromptError shows an inline failure and re-enables the connect action.
func (m *Menu) PromptError(text string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.prompt == nil {
		return
	}
	m.prompt.error = text
	m.prompt.connecting = false
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
}

// Open shows the menu against the bar's inner edge, anchored by the layout
// section the caller set with SetAnchor. The card slides out from behind the
// bar.
func (m *Menu) Open(header Header, items []Item) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.destroyed {
		return fmt.Errorf("menu: destroyed")
	}
	if len(items) == 0 {
		return fmt.Errorf("menu: no items")
	}
	m.stopLayoutInteractionLocked()
	m.layout = nil
	m.calendar = nil
	m.wallpaper = nil
	return m.openLocked(header, items)
}

// openLocked shows a prepared card. The caller holds m.mu and has validated the
// mode-specific content, so the calendar may pass an empty item list.
func (m *Menu) openLocked(header Header, items []Item) error {
	fromProgress := m.progressValue()
	// A menu always opens on its list view; a prompt from a previous open
	// must never leak into the new card.
	m.stopLayoutInteractionLocked()
	m.stopWallpaperAnimationLocked()
	m.prompt = nil
	m.promptProgress.Store(1000)
	m.resetInputLocked(items)
	m.header, m.items = header, items
	m.scroll = 0
	m.clearActionHoverLocked()
	m.levelDrag = false
	m.levelRow = -1
	m.levelID = ""
	m.levelSet = false
	m.seekDrag = false
	m.seekID = ""
	m.seekHold = false
	m.seekDraw.Store(nil)
	m.transportPress = -1
	m.transportID = ""
	m.transportHover = -1
	m.segmentPressRow = 0
	m.segmentPress = 0
	m.segmentPressID = ""
	m.segmentHoverRow = 0
	m.segmentHover = 0
	m.cornerHover = false
	m.headerHover = 0
	m.calendarHover = -1
	m.splitHover = -1
	m.splitDrag = false
	m.levelStartItem = Item{}
	m.pendingHeader = Header{}
	m.pendingItems = nil
	m.hasPendingItems = false

	m.height = m.clampedCardHeightLocked(header, items)
	geo := m.cardGeometryLockedFor(m.cardWidth, m.height, m.cardWidth, m.height)
	m.popupX = geo.Screen.x
	m.publishDrawStateLocked()

	if m.popup == nil {
		if err := m.createLocked(geo); err != nil {
			return err
		}
	} else {
		if err := m.popup.SetMargin(geo.MarginTop, geo.MarginRight, geo.MarginBottom, geo.MarginLeft); err != nil {
			return err
		}
		if err := m.popup.SetSize(m.cardWidth, m.height); err != nil {
			return err
		}
	}

	m.open = true
	m.syncSpinLocked()
	if fromProgress <= 0 {
		// A fully transparent first frame can be culled by the compositor and
		// never get a frame callback; one visible pixel row at the seam keeps
		// the slide frame-synced.
		fromProgress = 0.001
	}
	// A reopened card starts at its own page size with no surface padding.
	m.surfaceW, m.surfaceH = m.cardWidth, m.height
	m.padX.Store(0)
	m.padY.Store(0)
	if m.popup != nil {
		m.popup.SetInputRect(0, 0, m.cardWidth, m.height)
	}
	m.catcher.Show()
	m.popup.Show()
	// The close released keyboard focus, so a reopened card must take it back
	// or Escape stops dismissing it. This has to happen after Show: the unmap
	// discarded the popup's layer state, and a commit on the hidden surface is
	// a protocol error.
	if m.popup != nil {
		m.popup.SetKeyboardInteractivity(wl.KeyboardExclusive)
	}
	// The card is fully composed from its first visible row; the slide reveals
	// it instead of fading it in, so text, icons and borders stay opaque.
	m.startAnimationLocked(m.popup, fromProgress, 1, theme.MenuOpenDuration, render.EaseOutQuint,
		1, 1, 0, 0, nil)
	return nil
}

// retakeKeyboardLocked asks for exclusive keyboard focus again. A layer surface
// ignores a keyboard mode it already sent, so a card that lost focus to another
// surface cannot simply re-request it: dropping to none and back is the pair of
// commits that makes the compositor re-evaluate focus. Only an open card asks,
// and neither commit attaches a buffer, so nothing on screen changes. A card
// that still holds focus is left alone: dropping to none mid-typing would lose
// keystrokes in the Wi-Fi password field or a Bluetooth PIN prompt.
func (m *Menu) retakeKeyboardLocked() {
	if !m.open {
		return
	}
	request := m.keyboardRequest
	if request == nil && m.popup != nil {
		if m.keyboard != nil && m.keyboard.Focused(m.popup.Surface()) {
			return
		}
		request = m.popup.SetKeyboardInteractivity
	}
	if request == nil {
		return
	}
	request(wl.KeyboardNone)
	request(wl.KeyboardExclusive)
}

// SetItems updates an open card in place. The Wi-Fi card uses it when a scan
// result or a NetworkManager signal changes the list; a closed menu ignores it,
// so callers do not need to track whether the card is visible.
func (m *Menu) SetItems(header Header, items []Item) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.destroyed || !m.open || len(items) == 0 {
		return
	}
	if m.calendar != nil {
		return
	}
	if m.layout != nil {
		return
	}
	if m.wallpaper != nil {
		return
	}
	if m.seekDrag {
		// The pointer owns the progress value until it is released.
		if header != m.header {
			m.setHeaderLocked(header)
		}
		return
	}
	if m.seekHold {
		m.seekHold = false
		m.seekID = ""
		m.seekDraw.Store(nil)
	}
	if m.levelDrag {
		// The pointer owns the slider value until it is released. Keep the
		// newest backend rows so cancel or release can restore real hardware
		// values rather than the local preview percentage.
		m.pendingHeader = header
		m.pendingItems = append([]Item(nil), items...)
		m.hasPendingItems = true
		if header != m.header {
			m.setHeaderLocked(header)
		}
		return
	}
	if m.levelSet {
		index := m.levelRow
		if index >= 0 && int(index) < len(items) && items[index].Slider && items[index].ID == m.levelID {
			if items[index].Level == int(m.levelOverride) {
				m.levelSet = false
			} else {
				items[index].Level = int(m.levelOverride)
			}
		} else {
			m.levelSet = false
		}
	}
	if header == m.header && sameItems(m.items, items) {
		return
	}
	if !hasInputRow(m.items) && hasInputRow(items) {
		// A new input page opens with a clean field and no stale error.
		m.resetInputLocked(items)
	}
	m.header, m.items = header, items
	m.syncSpinLocked()
	m.height = m.clampedCardHeightLocked(header, m.displayItemsLocked())
	m.clampScrollLocked()
	m.publishDrawStateLocked()
	m.syncSurfaceToCardLocked()
	// A refresh can steal the card's keyboard focus, so an update while open
	// keeps Escape working.
	m.retakeKeyboardLocked()
}

// syncSurfaceToCardLocked makes the popup surface exactly the rendered card.
// Every in-place resize must update the input region too: a surface still
// locked to its smaller open height sends pointer motion below that seam to the
// catcher instead of the popup.
func (m *Menu) syncSurfaceToCardLocked() {
	m.surfaceW, m.surfaceH = m.cardWidth, m.height
	m.padX.Store(0)
	m.padY.Store(0)
	if m.popup == nil {
		return
	}
	geo := m.cardGeometryLockedFor(m.surfaceW, m.surfaceH, m.cardWidth, m.height)
	_ = m.popup.SetMargin(geo.MarginTop, geo.MarginRight, geo.MarginBottom, geo.MarginLeft)
	_ = m.popup.SetSize(m.cardWidth, m.height)
	m.popup.SetInputRect(geo.Card.x, geo.Card.y, geo.Card.w, geo.Card.h)
	m.popup.Invalidate()
}

// setHeaderLocked applies a new header on an interim path (a drag in progress)
// where the rows are not replaced yet. The spinner still has to follow the
// header, so a scan start or stop can never wait for the release.
func (m *Menu) setHeaderLocked(header Header) {
	m.header = header
	m.syncSpinLocked()
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
}

// SetPage replaces the card's content for a new page. When the page size
// changes, the surface grows to the larger of the two sizes and the card
// rectangle tweens between them, keeping its anchor and bar-side edges, so the
// swap never re-slides or snaps; one SetSize lands the final size.
func (m *Menu) SetPage(header Header, items []Item, width int32) {
	m.mu.Lock()
	if m.destroyed || !m.open || len(items) == 0 {
		m.mu.Unlock()
		return
	}
	if m.calendar != nil {
		m.mu.Unlock()
		return
	}
	if m.layout != nil {
		m.mu.Unlock()
		return
	}
	if m.wallpaper != nil {
		m.mu.Unlock()
		return
	}
	oldW, oldH := m.cardWidth, m.height
	if width >= 80 && width != m.cardWidth {
		m.cardWidth = width
	}
	m.header, m.items = header, items
	m.syncSpinLocked()
	m.scroll = 0
	m.hover = -1
	m.clearActionHoverLocked()
	m.segmentPressRow, m.segmentPress, m.segmentPressID = 0, 0, ""
	m.segmentHoverRow, m.segmentHover = 0, 0
	m.height = m.clampedCardHeightLocked(header, m.displayItemsLocked())
	settled := m.cardGeometryLockedFor(m.cardWidth, m.height, m.cardWidth, m.height)
	m.popupX = settled.Screen.x
	m.publishDrawStateLocked()

	popup := m.popup
	newW, newH := m.cardWidth, m.height
	surfaceW, surfaceH := m.surfaceW, m.surfaceH
	if surfaceW < newW {
		surfaceW = newW
	}
	if surfaceH < newH {
		surfaceH = newH
	}
	padX, padY := surfaceW-newW, surfaceH-newH
	m.padX.Store(padX)
	m.padY.Store(padY)
	if popup != nil {
		geo := m.cardGeometryLockedFor(surfaceW, surfaceH, newW, newH)
		// The margins follow the new card height on a side bar, where a
		// midpoint or lane anchor depends on it.
		_ = popup.SetMargin(geo.MarginTop, geo.MarginRight, geo.MarginBottom, geo.MarginLeft)
		if surfaceW != m.surfaceW || surfaceH != m.surfaceH {
			// Grow once, before the tween starts; the surface never shrinks
			// while the card is open, so no page swap commits a resize.
			_ = popup.SetSize(surfaceW, surfaceH)
			m.surfaceW, m.surfaceH = surfaceW, surfaceH
		}
		// Only the card is interactive while it is smaller than the surface.
		popup.SetInputRect(m.inputRectLocked())
	}
	// The page swap can hand focus to another surface; keep Escape working.
	m.retakeKeyboardLocked()

	m.animMu.Lock()
	m.pageAnim = pageAnimation{
		active:   true,
		start:    time.Now(),
		fromW:    oldW,
		fromH:    oldH,
		toW:      newW,
		toH:      newH,
		duration: theme.MenuPageDuration,
	}
	m.animMu.Unlock()
	m.pageW.Store(int64(oldW))
	m.pageH.Store(int64(oldH))
	m.startAnimationLocked(popup, 1, 1, theme.MenuPageDuration, render.EaseOutCubic,
		0, 1, 0, theme.MenuPageDuration, nil)
	m.mu.Unlock()
	if popup != nil {
		popup.Invalidate()
	}
}

// inputRectLocked is the surface-local input rectangle of the card. The surface
// can be larger than the card after a page swap; the card keeps its anchor and
// bar-side edge, so the padding stays on the screen-facing side.
func (m *Menu) inputRectLocked() (x, y, width, height int32) {
	geo := m.settledGeometryLocked()
	return geo.Card.x, geo.Card.y, geo.Card.w, geo.Card.h
}

// settlePage lands a finished page tween: the surface keeps the largest size
// any page needed, so a settled page is never a resize, and only the card's
// own rectangle takes input.
func (m *Menu) settlePage() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.destroyed || m.popup == nil {
		return
	}
	m.popup.SetInputRect(m.inputRectLocked())
	m.popup.Invalidate()
}

// barOffsets returns the bar's dead band on each screen edge (top, right,
// bottom, left) for the catcher's input region. The band is the bar's full
// reach: the margin another bar leaves plus obar's own thickness, never twice
// the margin.
func (m *Menu) barOffsets() (top, right, bottom, left int32) {
	offset := m.placement.Offset()
	switch m.placement.Position {
	case theme.BarTop:
		top = offset
	case theme.BarRight:
		right = offset
	case theme.BarLeft:
		left = offset
	default:
		bottom = offset
	}
	return top, right, bottom, left
}

// cardTopLocked is the screen Y of the card's top edge, for the catcher's hit
// test: the bar's inner edge below a top bar, the same edge less the card
// height above a bottom bar, and the clamped lane or midpoint top on a side
// bar.
func (m *Menu) cardTopLocked(screenHeight, cardHeight int32) int32 {
	if m.placement.Position.Vertical() {
		return verticalCardTop(screenHeight, cardHeight, m.anchor, m.anchorY, m.hasAnchorY)
	}
	if m.placement.Position == theme.BarBottom {
		return screenHeight - m.placement.Offset() - cardHeight
	}
	return m.placement.Offset()
}

// catcherInputRects is the catcher's pointer region: the output less the bar's
// full strip. A top or bottom bar keeps the surface's built-in exclusion; a
// side bar replaces the region with one full-height rectangle so the vertical
// bar stays clickable while a card is open.
func catcherInputRects(screenWidth, screenHeight, top, right, bottom, left int32) []wl.InputRect {
	if left > 0 && left < screenWidth {
		return []wl.InputRect{{X: left, Y: 0, Width: screenWidth - left, Height: screenHeight}}
	}
	if right > 0 && right < screenWidth {
		return []wl.InputRect{{X: 0, Y: 0, Width: screenWidth - right, Height: screenHeight}}
	}
	return nil
}

func (m *Menu) createLocked(geo cardGeometry) error {
	info := m.output.Snapshot()
	screenWidth, screenHeight := info.Width/m.scale, info.Height/m.scale
	if screenWidth <= 0 || screenHeight <= 0 {
		return fmt.Errorf("menu: output has no size")
	}
	catcherTop, catcherRight, catcherBottom, catcherLeft := m.barOffsets()

	catcher, err := wl.NewLayerSurface(m.client, wl.SurfaceOptions{
		Output:        m.output,
		Namespace:     "obar-menu-catcher",
		Anchor:        wl.AnchorTop | wl.AnchorLeft,
		Width:         screenWidth,
		Height:        screenHeight,
		ExclusiveZone: -1,
		Layer:         wl.LayerTop,
		Keyboard:      wl.KeyboardNone,
		Scale:         m.scale,
		SingleBuffer:  true,
		// Leave the bar strip clickable so a second module click reaches the
		// bar and can close the menu without moving the cursor.
		InputExcludeTop:    catcherTop,
		InputExcludeBottom: catcherBottom,
	})
	if err != nil {
		return err
	}
	if rects := catcherInputRects(screenWidth, screenHeight, catcherTop, catcherRight, catcherBottom, catcherLeft); len(rects) > 0 {
		catcher.SetInputRects(rects)
	}
	catcher.Draw = func(pixels []byte, width, height, stride int32, scale int32) {
		(&render.Canvas{Pix: pixels, W: width, H: height, Stride: stride}).Fill(color.RGBA{})
	}

	popup, err := wl.NewLayerSurface(m.client, wl.SurfaceOptions{
		Output:        m.output,
		Namespace:     "obar-menu",
		Anchor:        geo.LayerAnchor,
		Width:         m.cardWidth,
		Height:        geo.Card.h,
		MarginTop:     geo.MarginTop,
		MarginRight:   geo.MarginRight,
		MarginBottom:  geo.MarginBottom,
		MarginLeft:    geo.MarginLeft,
		ExclusiveZone: -1,
		Layer:         wl.LayerOverlay,
		Keyboard:      wl.KeyboardExclusive,
		Scale:         m.scale,
		SingleBuffer:  false,
	})
	if err != nil {
		catcher.Destroy()
		return err
	}
	popup.Draw = m.draw
	popup.BlurRegion = m.blurRegion
	popup.OnFrame = m.frameStep

	m.catcher, m.popup = catcher, popup
	if m.pointer != nil {
		m.pointer.On(catcher.Surface(), func(x, y int32, button uint32, _ uint64) {
			if m.catcherPress(x, y, button) {
				return
			}
			m.Close()
		})
		m.pointer.OnPointer(popup.Surface(), wl.PointerHandlers{
			Press:   m.handleClick,
			Motion:  m.handleLevelDrag,
			Release: m.handleLevelRelease,
			Cancel:  m.handleLevelCancel,
		})
		m.pointer.OnScroll(popup.Surface(), m.handleScroll)
		m.pointer.OnHover(popup.Surface(), m.handleHover)
	}
	if m.keyboard != nil {
		m.keyboard.On(popup.Surface(), m.handleKey)
	}
	if err := catcher.Realize(); err != nil {
		return err
	}
	if err := popup.Realize(); err != nil {
		return err
	}
	return nil
}

// catcherPress forwards a click inside the card and lets anything outside
// close the menu. In prompt mode only the compact prompt card counts as
// inside; right-clicks inside it are ignored, outside clicks of either button
// use the unified module-anchored close.
func (m *Menu) catcherPress(x, y int32, button uint32) bool {
	m.mu.Lock()
	if !m.open {
		m.mu.Unlock()
		return false
	}
	if m.layout != nil && button == wl.BtnRight {
		// A right click closes the editor card like any other card.
		m.mu.Unlock()
		return false
	}
	if m.prompt != nil {
		promptHeight := m.promptCardHeight(m.prompt != nil && m.prompt.error != "")
		topHeight := promptHeight
		if m.placement.Position.Vertical() {
			// A side-bar prompt keeps the card's settled top and only shrinks
			// its height; a horizontal prompt stays on the bar seam.
			topHeight = m.height
		}
		geo := m.cardGeometryLockedFor(m.cardWidth, topHeight, m.cardWidth, topHeight)
		localX := x - geo.Screen.x
		localY := y - geo.Screen.y
		inside := localX >= 0 && localX < geo.Screen.w && localY >= 0 && localY < promptHeight
		if inside {
			if button == wl.BtnLeft {
				m.mu.Unlock()
				m.handleClick(localX, localY, wl.BtnLeft, 0)
				return true
			}
			m.mu.Unlock()
			return true
		}
		m.mu.Unlock()
		return false
	}
	if button != wl.BtnLeft {
		m.mu.Unlock()
		return false
	}
	geo := m.cardGeometryLockedFor(m.cardWidth, m.height, m.cardWidth, m.height)
	if x < geo.Screen.x || x >= geo.Screen.x+geo.Screen.w ||
		y < geo.Screen.y || y >= geo.Screen.y+geo.Screen.h {
		m.mu.Unlock()
		return false
	}
	localX := x - geo.Screen.x
	localY := y - geo.Screen.y
	m.mu.Unlock()
	m.handleClick(localX, localY, wl.BtnLeft, 0)
	return true
}

func (m *Menu) Close() {
	m.mu.Lock()
	if !m.open {
		m.mu.Unlock()
		return
	}
	wasWallpaper := m.wallpaper != nil
	m.open = false
	m.stopSpinLocked()
	m.stopLayoutInteractionLocked()
	m.stopWallpaperAnimationLocked()
	m.wallpaper = nil
	m.levelDrag = false
	m.seekDrag = false
	m.seekHold = false
	m.seekDraw.Store(nil)
	m.transportPress = -1
	m.transportID = ""
	m.transportHover = -1
	m.segmentPressRow = 0
	m.segmentPress = 0
	m.segmentPressID = ""
	m.segmentHoverRow = 0
	m.segmentHover = 0
	m.cornerHover = false
	m.headerHover = 0
	m.calendarHover = -1
	if m.prompt != nil && m.popup != nil {
		m.popup.SetKeyboardInteractivity(wl.KeyboardNone)
	}
	if m.catcher != nil {
		m.catcher.Hide()
	}
	onClose := m.onClose
	settled := m.onCloseSettled
	if m.popup == nil {
		m.onCloseSettled = nil
		if wasWallpaper {
			m.drawState.Store(nil)
		}
		m.mu.Unlock()
		if settled != nil {
			settled()
		}
		return
	}
	if !m.startCloseAnimationLocked(wasWallpaper) {
		// The card never left the bar, so there is no transition to wait for.
		m.onCloseSettled = nil
		m.mu.Unlock()
		if settled != nil {
			settled()
		}
		if onClose != nil {
			onClose()
		}
		return
	}
	m.mu.Unlock()

	if onClose != nil {
		onClose()
	}
}

// IsOpen reports whether the menu is currently showing.
func (m *Menu) IsOpen() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.open
}

// Invalidate repaints an open card so a global surface change, such as the
// opacity toggle, reaches a card that is already on screen. A closed or
// destroyed menu owns no surface and does nothing.
func (m *Menu) Invalidate() {
	m.mu.Lock()
	popup := m.popup
	destroyed := m.destroyed
	m.mu.Unlock()
	if !destroyed && popup != nil {
		popup.Invalidate()
	}
}

// Destroy closes the menu, removes its surfaces from the input routers and
// destroys them. It is idempotent.
func (m *Menu) Destroy() {
	m.mu.Lock()
	if m.destroyed {
		m.mu.Unlock()
		return
	}
	m.destroyed = true
	m.hideLocked()
	popup, catcher := m.popup, m.catcher
	m.popup, m.catcher = nil, nil
	m.mu.Unlock()

	if popup != nil {
		if m.pointer != nil {
			m.pointer.Forget(popup.Surface())
		}
		if m.keyboard != nil {
			m.keyboard.Forget(popup.Surface())
		}
		popup.Destroy()
	}
	if catcher != nil {
		if m.pointer != nil {
			m.pointer.Forget(catcher.Surface())
		}
		catcher.Destroy()
	}
}

func (m *Menu) hideLocked() {
	m.stopAnimationLocked()
	m.stopLayoutInteractionLocked()
	m.stopWallpaperAnimationLocked()
	m.wallpaper = nil
	m.onCloseSettled = nil
	m.drawState.Store(nil)
	if m.prompt != nil {
		m.prompt = nil
		if m.popup != nil {
			m.popup.SetKeyboardInteractivity(wl.KeyboardNone)
		}
	}
	if m.popup != nil {
		m.popup.Hide()
	}
	if m.catcher != nil {
		m.catcher.Hide()
	}
	m.open = false
	m.levelDrag = false
	m.levelSet = false
	m.seekDrag = false
	m.seekHold = false
	m.seekDraw.Store(nil)
	m.transportPress = -1
	m.transportID = ""
	m.transportHover = -1
	m.segmentPressRow = 0
	m.segmentPress = 0
	m.segmentPressID = ""
	m.segmentHoverRow = 0
	m.segmentHover = 0
	m.cornerHover = false
	m.headerHover = 0
	m.calendarHover = -1
	m.levelStartItem = Item{}
	m.pendingHeader = Header{}
	m.pendingItems = nil
	m.hasPendingItems = false
	m.progress.Store(0)
}

// startAnimationLocked starts one morph. A frame callback advances it, so the
// first step is not taken synchronously while the caller holds m.mu.
func (m *Menu) startAnimationLocked(popup *wl.LayerSurface, from, to float64, duration time.Duration, ease func(float64) float64, contentFrom, contentTo float64, contentDelay, contentDuration time.Duration, done func(uint64)) {
	m.animMu.Lock()
	m.animGeneration++
	generation := m.animGeneration
	m.anim = animation{
		active:          true,
		start:           time.Now(),
		from:            from,
		to:              to,
		duration:        duration,
		ease:            ease,
		contentFrom:     contentFrom,
		contentTo:       contentTo,
		contentDelay:    contentDelay,
		contentDuration: contentDuration,
		done:            done,
		generation:      generation,
	}
	m.animMu.Unlock()

	progressStart := from
	if progressStart <= 0 {
		progressStart = 0.001
	}
	m.progress.Store(int64(progressStart*1000 + 0.5))
	m.content.Store(int64(contentFrom*1000 + 0.5))
	if popup != nil {
		popup.Invalidate()
	}
	m.kickWatchdog()
}

// frameStep advances the slide by elapsed monotonic time after a frame
// callback, then asks for exactly one more frame. It is not a timer: there is
// no wakeup while the card is still.
func (m *Menu) frameStep() {
	m.animMu.Lock()
	current := m.anim
	promptAnim := m.promptAnim
	pageAnim := m.pageAnim
	wallpaperAnim := m.wallpaperAnim
	spinning, spinStart := m.spinActive, m.spinStart
	layoutScrolling := m.layoutScrollOn.Load()
	if !current.active && !promptAnim.active && !pageAnim.active && !wallpaperAnim.active && !spinning && !layoutScrolling {
		m.animMu.Unlock()
		return
	}
	if m.watchdog != nil {
		m.watchdog.Stop()
		m.watchdog = nil
	}
	m.lastFrame = time.Now()
	menuActive := current.active
	menuFinished := false
	progress := 0.0
	content := 0.0
	if menuActive {
		elapsed := time.Since(current.start)
		menuFinished = elapsed >= current.duration
		progress = current.to
		if !menuFinished {
			t := float64(elapsed) / float64(current.duration)
			progress = current.from + (current.to-current.from)*current.ease(t)
		} else {
			current.active = false
			m.anim = current
		}
		content = current.contentTo
		if !menuFinished {
			if elapsed < current.contentDelay {
				content = current.contentFrom
			} else {
				ct := float64(elapsed-current.contentDelay) / float64(current.contentDuration)
				if ct >= 1 {
					content = current.contentTo
				} else {
					content = current.contentFrom + (current.contentTo-current.contentFrom)*render.EaseOutCubic(ct)
				}
			}
		}
	}
	promptFinished := false
	promptProgress := 0.0
	if promptAnim.active {
		elapsed := time.Since(promptAnim.start)
		promptFinished = elapsed >= promptAnim.duration
		promptProgress = promptAnim.to
		if !promptFinished {
			t := float64(elapsed) / float64(promptAnim.duration)
			promptProgress = promptAnim.from + (promptAnim.to-promptAnim.from)*render.EaseOutCubic(t)
		} else {
			promptAnim.active = false
			m.promptAnim = promptAnim
		}
	}
	pageActive := pageAnim.active
	pageFinished := false
	pageWidth, pageHeight := int32(0), int32(0)
	if pageActive {
		elapsed := time.Since(pageAnim.start)
		pageFinished = elapsed >= pageAnim.duration
		if pageFinished {
			pageAnim.active = false
			m.pageAnim = pageAnim
		} else {
			t := render.EaseOutCubic(float64(elapsed) / float64(pageAnim.duration))
			pageWidth = pageAnim.fromW + int32(math.Round(float64(pageAnim.toW-pageAnim.fromW)*t))
			pageHeight = pageAnim.fromH + int32(math.Round(float64(pageAnim.toH-pageAnim.fromH)*t))
		}
	}
	wallpaperActive := wallpaperAnim.active
	wallpaperGeneration := wallpaperAnim.generation
	wallpaperOffset := int32(0)
	if wallpaperActive {
		elapsed := time.Since(wallpaperAnim.start)
		if elapsed >= wallpaperAnim.duration {
			wallpaperAnim.active = false
			m.wallpaperAnim = wallpaperAnim
		} else {
			t := render.EaseOutCubic(float64(elapsed) / float64(wallpaperAnim.duration))
			wallpaperOffset = int32(math.Round(wallpaperAnim.from + (wallpaperAnim.to-wallpaperAnim.from)*t))
		}
	}
	m.animMu.Unlock()

	if menuActive {
		m.progress.Store(int64(progress*1000 + 0.5))
		m.content.Store(int64(content*1000 + 0.5))
	}
	if promptAnim.active || promptFinished {
		m.promptProgress.Store(int64(promptProgress*1000 + 0.5))
	}
	if pageActive {
		if pageFinished {
			m.pageW.Store(0)
			m.pageH.Store(0)
		} else {
			m.pageW.Store(int64(pageWidth))
			m.pageH.Store(int64(pageHeight))
		}
	}
	if wallpaperActive {
		m.animMu.Lock()
		current := m.animGeneration == wallpaperGeneration
		m.animMu.Unlock()
		if current {
			m.wallpaperOffset.Store(wallpaperOffset)
			if popup := m.popupSurface(); popup != nil {
				popup.Invalidate()
			}
		}
	}
	if spinning {
		// One continuous turn every spinTurnDuration, phased from the scan
		// start so a refreshed card resumes the same motion instead of
		// jumping. The frame request below keeps the loop alive while the card
		// is open; each frame paints a small flat arc.
		turns := math.Mod(time.Since(spinStart).Seconds()/spinTurnDuration.Seconds(), 1)
		m.spinAngle.Store(math.Float64bits(turns * 2 * math.Pi))
		if popup := m.popupSurface(); popup != nil {
			popup.Invalidate()
		}
	}
	if layoutScrolling {
		// One row per compositor frame while a held row sits in the top or
		// bottom band; the frame request stops as soon as the edge is left.
		m.layoutScrollStep()
	}

	if menuFinished {

		if current.to > 0 {
			if popup := m.popupSurface(); popup != nil {
				popup.Invalidate()
			}
		}
		if current.done != nil {
			current.done(current.generation)
		}
	}
	if promptFinished {
		if promptAnim.to == 0 {
			m.finishPromptCollapse()
			return
		}
	}
	if (menuActive && !menuFinished) || (promptAnim.active && !promptFinished) || promptFinished {
		if popup := m.popupSurface(); popup != nil {
			popup.Invalidate()
		}
	}
	if pageFinished {
		m.settlePage()
		return
	}
	if pageActive {
		if popup := m.popupSurface(); popup != nil {
			popup.Invalidate()
		}
	}
}

// animationActiveLocked reports whether any frame-driven motion still needs
// another step. Callers hold animMu. The watchdog uses it to decide whether a
// stalled animation has to keep its fallback timer armed.
func (m *Menu) animationActiveLocked() bool {
	return m.anim.active || m.promptAnim.active || m.pageAnim.active ||
		m.wallpaperAnim.active || m.spinActive || m.layoutScrollOn.Load()
}

// kickWatchdog is a fallback only: frame callbacks drive the animation, but a
// fully transparent first frame can be culled and never call back. The
// watchdog checks for a stale animation and advances it once, without
// competing with healthy callbacks.
func (m *Menu) kickWatchdog() {
	m.animMu.Lock()
	if m.watchdog != nil {
		m.animMu.Unlock()
		return
	}
	m.watchdog = time.AfterFunc(30*time.Millisecond, m.watchdogStep)
	m.animMu.Unlock()
}

func (m *Menu) watchdogStep() {
	m.animMu.Lock()
	stale := m.animationActiveLocked() && time.Since(m.lastFrame) > 25*time.Millisecond
	m.watchdog = nil
	m.animMu.Unlock()
	if !stale {
		return
	}
	m.frameStep()
	// A frame callback that never arrives would otherwise stall the morph after
	// this single advance, leaving a closing surface mapped at its last frame
	// (the ghost card). Keep the fallback armed while the slide/close tween
	// remains; a healthy callback stops the timer again at the top of
	// frameStep. Prompt and page motions live inside an open card, so their
	// surfaces are still mapped and the next real frame resumes them.
	m.animMu.Lock()
	closing := m.anim.active
	m.animMu.Unlock()
	if closing {
		m.kickWatchdog()
	}
}

func (m *Menu) startCloseAnimationLocked(releaseDraw bool) bool {
	from := m.progressValue()
	if from <= 0 {
		m.popup.Hide()
		if releaseDraw {
			m.drawState.Store(nil)
		}
		return false
	}
	m.startAnimationLocked(m.popup, from, 0, theme.MenuCloseDuration, render.EaseInOutQuad,
		m.contentValue(), m.contentValue(), 0, 0, func(generation uint64) {
			m.mu.Lock()
			if m.destroyed || m.open || !m.animationCurrent(generation) {
				m.mu.Unlock()
				return
			}
			m.prompt = nil
			m.promptProgress.Store(1000)
			if m.popup != nil {
				m.popup.SetKeyboardInteractivity(wl.KeyboardNone)
				m.popup.Hide()
			}
			// Release the picker's last preview references once the card is
			// fully hidden, so a closed picker returns its memory.
			if releaseDraw {
				m.drawState.Store(nil)
			}
			settled := m.onCloseSettled
			m.onCloseSettled = nil
			m.mu.Unlock()
			// The surface teardown a caller does here takes m.mu, so it must
			// not run while the frame callback holds it.
			if settled != nil {
				settled()
			}
		})
	return true
}

func (m *Menu) stopAnimationLocked() {
	m.stopSpinLocked()
	m.animMu.Lock()
	defer m.animMu.Unlock()
	m.animGeneration++
	m.anim.active = false
	m.promptAnim.active = false
	m.pageAnim.active = false
	m.wallpaperAnim = wallpaperAnimation{}
	m.wallpaperOffset.Store(0)
	m.pageW.Store(0)
	m.pageH.Store(0)
	m.lastFrame = time.Time{}
	if m.watchdog != nil {
		m.watchdog.Stop()
		m.watchdog = nil
	}
}

func (m *Menu) popupSurface() *wl.LayerSurface {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.destroyed {
		return nil
	}
	return m.popup
}

const promptItemID = "menu:password-prompt"

func (m *Menu) displayItemsLocked() []Item {
	if !hasInputRow(m.items) {
		return m.items
	}
	items := append([]Item(nil), m.items...)
	for i := range items {
		if items[i].Input {
			items[i].InputValue = string(m.inputValue)
			items[i].InputError = m.inputError
		}
	}
	return items
}

// hasInputRow reports whether a page owns an inline text field.
func hasInputRow(items []Item) bool {
	for _, item := range items {
		if item.Input {
			return true
		}
	}
	return false
}

// resetInputLocked seeds the field from the page the card is opening and drops
// any error from the previous page.
func (m *Menu) resetInputLocked(items []Item) {
	m.inputValue = nil
	m.inputError = ""
	for _, item := range items {
		if item.Input {
			if item.InputValue != "" {
				m.inputValue = []rune(item.InputValue)
			}
			return
		}
	}
}

func (m *Menu) publishDrawStateLocked() {
	items := m.displayItemsLocked()
	if m.prompt != nil {
		height := int32(float64(theme.MenuPromptRowHeight) * m.promptProgressValue())
		if height < 1 {
			height = 1
		}
		for i := range items {
			if items[i].Prompt {
				items[i].Height = height
			}
		}
	}
	var calendar *calendarDraw
	if m.calendar != nil {
		calendar = &calendarDraw{month: m.calendar.month, hover: m.calendarHover}
	}
	layout := m.layoutDrawLocked()
	var wallpaperPage *wallpaperDraw
	if m.wallpaper != nil {
		wallpaperPage = m.wallpaperDrawLocked()
	}
	var confirmation *confirmDraw
	if m.confirm != nil {
		confirmation = &confirmDraw{
			question: m.confirm.question,
			detail:   m.confirm.detail,
			label:    m.confirm.label,
			single:   m.confirm.single,
		}
	}
	var prompt *promptDraw
	if m.prompt != nil {
		masked := ""
		if !m.prompt.unmasked {
			for range m.prompt.password {
				masked += "•"
			}
		}
		title := m.prompt.title
		if title == "" {
			title = m.prompt.ssid
		}
		action := m.prompt.action
		if action == "" {
			action = "connect"
		}
		prompt = &promptDraw{
			revealed:   m.prompt.revealed,
			unmasked:   m.prompt.unmasked,
			action:     action,
			plain:      string(m.prompt.password),
			rowID:      m.prompt.rowID,
			title:      title,
			masked:     masked,
			error:      m.prompt.error,
			connecting: m.prompt.connecting,
		}
	}
	topPad, bottomPad := m.barInsetPads()
	if m.wallpaper != nil {
		// The picker carries its own 12/10 px bands, independent of the
		// caller's bar inset.
		topPad, bottomPad = m.wallpaperBandsLocked()
	} else if m.layout != nil {
		// The editor mirrors the bar-side band with a wider screen-facing one,
		// so its label row never sits on the bottom-bar card's top edge.
		topPad, bottomPad = m.layoutBandsLocked()
	}
	cardHeight := m.currentHeightLocked()
	geo := m.cardGeometryLockedFor(m.cardWidth, cardHeight, m.cardWidth, cardHeight)
	m.drawState.Store(&drawState{
		header:          m.header,
		items:           items,
		position:        m.placement.Position,
		scroll:          m.scroll,
		hover:           m.hover,
		actionHover:     m.actionHover,
		actionHoverID:   m.actionHoverID,
		actionHoverSlot: m.actionHoverSlot,
		closing:         !m.open,
		prompt:          prompt,
		confirm:         confirmation,
		calendar:        calendar,
		layout:          layout,
		wallpaper:       wallpaperPage,
		transportHover:  m.transportHover,
		transportPress:  m.transportPress,
		segmentHover:    m.segmentHover,
		segmentHoverRow: m.segmentHoverRow,
		segmentPress:    m.segmentPress,
		segmentPressRow: m.segmentPressRow,
		cornerHover:     m.cornerHover,
		headerHover:     m.headerHover,
		background:      m.background,
		cardWidth:       m.cardWidth,
		cardHeight:      cardHeight,
		barTopPad:       topPad,
		barBottomPad:    bottomPad,
		anchor:          m.anchor,
		borders:         geo.Borders,
	})
}

func (m *Menu) progressValue() float64 {
	return float64(m.progress.Load()) / 1000
}

func (m *Menu) contentValue() float64 {
	return float64(m.content.Load()) / 1000
}

func (m *Menu) animationCurrent(generation uint64) bool {
	m.animMu.Lock()
	defer m.animMu.Unlock()
	return m.animGeneration == generation
}

// headerPrimaryButton is the primary header icon button's logical box at the
// card's right edge, vertically centred.
func (m *Menu) headerPrimaryButton() (left, top int32) {
	const buttonSize int32 = 28
	right := m.cardWidth - m.textIndentValue()
	return right - buttonSize, (theme.MenuTitleHeight - buttonSize) / 2
}

// headerExtraButton is the second header button's logical box inside the card:
// immediately left of the switch or the primary icon, vertically centred.
func (m *Menu) headerExtraButton() (left, top int32) {
	const buttonSize int32 = 28
	right := m.cardWidth - m.textIndentValue()
	switch {
	case m.header.Switch:
		right -= theme.MenuSwitchWidth + theme.MenuActionGap
	case m.header.ActionID != "" && m.header.ActionIcon != 0:
		right -= buttonSize + theme.MenuActionGap
	}
	return right - buttonSize, (theme.MenuTitleHeight - buttonSize) / 2
}

// drawHeaderIconButton paints one 28 px header icon button. Activation is a
// colour-only state and hover is foreground-only: an enabled DND bell never
// gains a background box, it just brightens its glyph.
func (m *Menu) drawHeaderIconButton(canvas *render.Canvas, icon rune, buttonX, buttonY, buttonSize, scale int32,
	disabled, active, hovered, spin bool, withContent func(color.RGBA) color.RGBA) {
	glyph := theme.MenuSecondaryForeground
	switch {
	case disabled:
		glyph = theme.MenuDimForeground
	case active:
		glyph = theme.WarningForeground
	case hovered:
		glyph = theme.MenuHoverForeground
	}
	colour := withContent(glyph)
	if spin && m.spinOn.Load() {
		drawSpinRing(canvas,
			float64(buttonX)+float64(buttonSize)/2,
			float64(buttonY)+float64(buttonSize)/2,
			float64(scale),
			math.Float64frombits(m.spinAngle.Load()),
			colour)
		return
	}
	face := m.faces
	if m.faces.Large != nil {
		face = &render.FaceSet{Primary: m.faces.Large, Fallback: m.faces.Fallback}
	}
	glyphX := buttonX
	if bounds, ok := face.InkBounds(icon); ok {
		glyphX = buttonX + (buttonSize-int32(bounds.Dx()))/2 - int32(bounds.Min.X)
	} else {
		glyphWidth := int32(face.MeasureString(string(icon)))
		glyphX = buttonX + (buttonSize-glyphWidth)/2
	}
	gAscent, gDescent, _ := face.Metrics()
	baseline := buttonY + (buttonSize+int32(gAscent)-int32(gDescent))/2
	canvas.DrawString(face, glyphX, baseline, string(icon), colour)
}

func (m *Menu) draw(pixels []byte, width, height, stride int32, scale int32) {
	canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: stride}
	canvas.Fill(color.RGBA{})

	progress := m.progressValue()
	state := m.drawState.Load()
	if progress <= 0 || state == nil {
		return
	}
	header, items, scroll := state.header, state.items, state.scroll

	card, plate, ok := m.cardRects(state, width, height, scale, progress)
	if !ok {
		return
	}
	canvas.SetClip(plate.x, plate.y, plate.w, plate.h)

	// The card is fully composed from the first visible row: the slide reveals
	// it instead of fading it, so text, icons and borders stay opaque. Only a
	// page swap fades content in, and the list is never painted behind the
	// focused prompt.
	content := m.contentValue()
	if state.prompt != nil || state.confirm != nil {
		content = 0
	}
	withContent := func(col color.RGBA) color.RGBA {
		col.A = uint8(float64(col.A)*content + 0.5)
		return col
	}

	border := theme.MenuBorderWidth * scale
	contentPads := state.barTopPad + state.barBottomPad
	topPad := state.barTopPad * scale
	bottomPad := state.barBottomPad * scale
	cardBackground := state.background
	if state.prompt != nil || state.confirm != nil {
		// The focused password prompt is a compact sub-card with its own
		// opaque surface, drawn by the same card path as the list.
		cardBackground = theme.MenuPromptBackground
	}
	// The card rounds only its free screen-facing corners: the bar-attached
	// edge and a flush monitor edge stay square, so the card meets both with no
	// see-through notch. The base is the only surface fill that takes the
	// global opacity; the hairline border is drawn as a separate layer at the
	// very end of draw so no row, divider or grid can overwrite it.
	tl, tr, br, bl := cardCornerRadii(state.borders, scale)
	canvas.FillRoundRectCorners(card.x, card.y, card.w, card.h, tl, tr, br, bl,
		theme.WithSurfaceOpacity(cardBackground))
	// Row backgrounds stay inside the border and are clipped to the rounded
	// card, so a hover or selected fill never pokes outside a free corner.
	fillRow := func(top, height int32, col color.RGBA) {
		canvas.FillRoundRectSegment(card.x, card.y, card.w, card.h, tl, tr, br, bl,
			card.x+border, top, card.w-2*border, height, col)
	}
	ascent, descent, _ := m.faces.Metrics()
	textIndent := m.textIndentValue()
	contentX := card.x + textIndent*scale
	contentW := card.w - 2*textIndent*scale
	rightEdge := card.x + card.w - textIndent*scale
	top := card.y + border + topPad

	if header.Title != "" {
		titleHeight := theme.MenuTitleHeight
		titleBaseline := top + (titleHeight*scale+int32(ascent)-int32(descent))/2
		titleX := contentX
		if header.Icon != 0 {
			canvas.DrawString(m.faces, contentX, titleBaseline, string(header.Icon), withContent(theme.MenuForeground))
			titleX += int32(m.faces.MeasureString(string(header.Icon))) + 10*scale
		}
		canvas.DrawStringBold(m.faces, titleX, titleBaseline, header.Title, withContent(theme.MenuForeground))
		if header.Subtitle != "" {
			subtitle := m.cardFace(m.faces.Small)
			subtitleAscent, subtitleDescent, _ := subtitle.Metrics()
			subtitleBaseline := top + (titleHeight*scale+int32(subtitleAscent)-int32(subtitleDescent))/2
			subtitleX := titleX + int32(m.faces.MeasureStringBold(header.Title)) + 8*scale
			canvas.DrawString(subtitle, subtitleX, subtitleBaseline, header.Subtitle,
				withContent(theme.MenuSecondaryForeground))
		}
		if header.Switch {
			switchWidth, switchHeight := theme.MenuSwitchWidth*scale, theme.MenuSwitchHeight*scale
			switchX := card.x + card.w - theme.MenuTextIndent*scale - switchWidth
			switchY := top + (titleHeight*scale-switchHeight)/2
			trackColour := theme.MenuDivider
			knobColour := theme.MenuSecondaryForeground
			if header.SwitchOn {
				trackColour = theme.MenuSelectedBackground
				knobColour = theme.MenuForeground
			}
			canvas.FillCapsule(switchX, switchY, switchWidth, switchHeight, withContent(trackColour))
			knobDiameter := theme.MenuSwitchKnobSize * scale
			knobY := switchY + (switchHeight-knobDiameter)/2
			knobX := switchX + theme.MenuSwitchKnobInset*scale
			if header.SwitchOn {
				knobX = switchX + switchWidth - theme.MenuSwitchKnobInset*scale - knobDiameter
			}
			canvas.FillCircle(knobX+knobDiameter/2, knobY+knobDiameter/2, knobDiameter/2, withContent(knobColour))
		}
		const headerButtonSize int32 = 28
		if header.ExtraActionID != "" && header.ExtraActionIcon != 0 {
			buttonLeft, buttonTop := m.headerExtraButton()
			m.drawHeaderIconButton(canvas, header.ExtraActionIcon,
				card.x+buttonLeft*scale, top+buttonTop*scale,
				headerButtonSize*scale, scale,
				header.ExtraActionDisabled, header.ExtraActionActive,
				state.headerHover == 1, header.ExtraActionSpin, withContent)
		}
		if !header.Switch && header.ActionID != "" && header.ActionIcon != 0 {
			buttonLeft, buttonTop := m.headerPrimaryButton()
			m.drawHeaderIconButton(canvas, header.ActionIcon,
				card.x+buttonLeft*scale, top+buttonTop*scale,
				headerButtonSize*scale, scale,
				header.ActionDisabled, header.ActionActive,
				state.headerHover == 2, false, withContent)
		}
		dividerY := top + titleHeight*scale
		canvas.FillRect(card.x+border, dividerY, card.w-2*border, border, withContent(theme.MenuDivider))
		top = dividerY + border + theme.MenuHeaderGap*scale
	}

	if state.calendar != nil {
		cellHeight := calendarCellHeightFor(state.cardHeight, state.barTopPad, state.barBottomPad)
		m.drawCalendar(canvas, state.calendar, card, top, contentX, cellHeight, scale, withContent)
		drawCardBorder(canvas, card, state.borders, tl, tr, br, bl, border)
		return
	}

	if state.layout != nil {
		m.drawLayout(canvas, state.layout, card, top, scale, withContent)
		drawCardBorder(canvas, card, state.borders, tl, tr, br, bl, border)
		return
	}

	if state.wallpaper != nil {
		m.drawWallpaper(canvas, state.wallpaper, card, top, scale, withContent)
		drawCardBorder(canvas, card, state.borders, tl, tr, br, bl, border)
		return
	}

	drawRight := func(text string, baseline, right int32, colour color.RGBA, fade func(color.RGBA) color.RGBA) {
		textWidth := int32(m.faces.MeasureStringBold(text))
		canvas.DrawStringBold(m.faces, right-textWidth, baseline, text, fade(colour))
	}

	rowRise := int32((1 - content) * 6 * float64(scale))
	drawItem := func(item Item, top int32, index int32) {
		top += rowRise
		rowHeight := itemHeight(item) * scale
		if item.TitleRow {
			baseline := top + (rowHeight+int32(ascent)-int32(descent))/2
			labelX := contentX
			if item.Icon != 0 {
				canvas.DrawString(m.faces, contentX, baseline, string(item.Icon), withContent(theme.MenuSecondaryForeground))
				labelX += int32(m.faces.MeasureString(string(item.Icon))) + 8*scale
			}
			canvas.DrawStringBold(m.faces, labelX, baseline, item.Label, withContent(theme.MenuForeground))
			if item.ActionID != "" {
				switchWidth, switchHeight := theme.MenuSwitchWidth*scale, theme.MenuSwitchHeight*scale
				switchX := card.x + card.w - theme.MenuTextIndent*scale - switchWidth
				switchY := top + (rowHeight-switchHeight)/2
				track := theme.MenuDivider
				knob := theme.MenuSecondaryForeground
				if item.ToggleOn {
					track = theme.MenuSelectedBackground
					knob = theme.MenuForeground
				}
				canvas.FillCapsule(switchX, switchY, switchWidth, switchHeight, track)
				knobSize := theme.MenuSwitchKnobSize * scale
				knobX := switchX + theme.MenuSwitchKnobInset*scale
				if item.ToggleOn {
					knobX = switchX + switchWidth - theme.MenuSwitchKnobInset*scale - knobSize
				}
				canvas.FillCircle(knobX+knobSize/2, switchY+(switchHeight-knobSize)/2+knobSize/2, knobSize/2, knob)
			}
			return
		}
		if item.Split {
			hoverSide := int32(-1)
			if state.hover == index {
				hoverSide = int32(m.splitHover)
			}
			m.drawSplit(canvas, item, card, top, index, scale, ascent, descent, hoverSide, withContent)
			return
		}
		if item.StartsPanel {
			inset := theme.MenuPanelInset * scale
			panelX := card.x + inset
			panelW := card.w - 2*inset
			panelH := item.PanelHeight * scale
			radius := theme.MenuPanelRadiusValue() * scale
			canvas.FillAndStrokeRoundRect(panelX, top, panelW, panelH,
				radius, radius, radius, radius, theme.MenuBorderWidth*scale,
				withContent(theme.MenuPanelBackground), withContent(theme.MenuDivider))
		}
		if item.Spacer {
			return
		}
		if item.Separator {
			lineY := top + rowHeight/2
			canvas.FillRect(contentX, lineY, contentW, theme.MenuBorderWidth*scale, withContent(theme.MenuDivider))
			return
		}
		if item.Input {
			m.drawInput(canvas, item, card, top, rowHeight, scale, withContent)
			return
		}
		if item.Prompt {
			m.drawPromptRow(canvas, state.prompt, top, rowHeight, contentX, contentW, rightEdge, scale, ascent, descent, withContent)
			return
		}
		if len(item.Tabs) > 0 {
			m.drawTabs(canvas, item, card, top, rowHeight, scale, tl, tr, br, bl, withContent)
			return
		}
		if len(item.Segments) > 0 {
			m.drawSegments(canvas, item, card, top, rowHeight, int32(index), scale, state, withContent)
			return
		}
		if item.Feed {
			hovered := index == state.hover && !item.Static && !item.NoHover
			actionHovered := hovered && state.actionHoverID == item.ActionID
			m.drawFeedRow(canvas, item, hovered, actionHovered, card, top, rowHeight, scale, withContent, fillRow)
			return
		}
		if item.AvatarRow {
			hovered := index == state.hover && !item.Static && !item.NoHover
			m.drawAvatarRow(canvas, item, hovered, card, top, rowHeight, scale, withContent, fillRow)
			return
		}
		if item.ActionRow {
			m.drawActionRow(canvas, item, card, top, rowHeight, scale, withContent)
			return
		}
		if item.Heading {
			face := m.cardFace(m.faces.Small)
			headingAscent, headingDescent, _ := face.Metrics()
			baseline := top + (rowHeight+int32(headingAscent)-int32(headingDescent))/2
			labelWidth := int32(face.MeasureString(item.Label))
			canvas.DrawString(face, contentX, baseline, item.Label, withContent(theme.MenuSecondaryForeground))
			if item.Trailing != "" {
				avail := rightEdge - (contentX + labelWidth + 8*scale)
				if avail > 0 {
					fitted := fitText(face, item.Trailing, avail)
					trailingWidth := int32(face.MeasureString(fitted))
					canvas.DrawString(face, rightEdge-trailingWidth, baseline, fitted,
						withContent(theme.MenuForeground))
				}
			}
			return
		}
		if item.Section {
			baseline := top + (rowHeight+int32(ascent)-int32(descent))/2
			canvas.DrawStringBold(m.faces, contentX, baseline, item.Label, withContent(theme.MenuSecondaryForeground))
			return
		}
		if item.Slider {
			m.drawSlider(canvas, item, card, top, rowHeight, rightEdge, scale, ascent, descent, withContent)
			return
		}
		if item.Track {
			m.drawTrack(canvas, item, card, top, rowHeight, contentX, scale, ascent, descent, withContent)
			return
		}
		if item.Progress {
			m.drawProgress(canvas, item, card, top, contentX, contentW, rightEdge, scale, withContent)
			return
		}
		if item.Transport {
			m.drawTransport(canvas, item, card, top, scale, withContent)
			return
		}
		if len(item.CoreBars) > 0 {
			m.drawCoreBars(canvas, item, top, rowHeight, contentX, contentW, scale, withContent)
			return
		}
		if item.Meter {
			m.drawMeter(canvas, item, top, rowHeight, contentX, contentW, rightEdge, scale, ascent, descent, withContent)
			return
		}
		if item.Footer {
			m.drawFooter(canvas, item, top, rowHeight, contentX, rightEdge, scale, withContent)
			return
		}
		if item.Notification {
			hovered := index == state.hover && !item.Static
			deleteHovered := hovered && state.actionHoverID == item.ID
			m.drawNotificationRow(canvas, item, hovered, deleteHovered, card, top, rowHeight, scale, withContent, fillRow)
			return
		}

		hovered := index == state.hover && !item.Disabled && !item.Static && !item.NoHover
		labelColour := theme.MenuForeground
		detailColour := theme.MenuSecondaryForeground
		if item.DetailCritical {
			detailColour = theme.MenuCriticalForeground
			// A one-line critical row carries its message in Label (the
			// Bluetooth action error); with no Detail it would otherwise stay
			// in the normal foreground.
			if item.Detail == "" {
				labelColour = theme.MenuCriticalForeground
			}
		} else if item.DetailWarning {
			detailColour = theme.MenuMeterWarningText
			// A one-line warning row (such as battery percentage or swap usage)
			// keeps its message in Label, so tint that too.
			if item.Detail == "" {
				labelColour = theme.MenuMeterWarningText
			}
		}
		if item.Disabled {
			labelColour = theme.MenuDimForeground
		} else if quietStaticRow(item) {
			// A plain static row is an empty state, status line or quiet label
			// ("no networks", "bluetooth is off", "loading…"): it reads in the
			// secondary tone instead of competing with interactive content.
			labelColour = theme.MenuSecondaryForeground
		}
		// Hover is foreground-only: the row's label steps one tone brighter and
		// its detail follows, while danger and warning messages keep their own
		// semantic colour.
		if hovered && !item.DetailCritical && !item.DetailWarning {
			labelColour = theme.MenuHoverForeground
			detailColour = theme.MenuForeground
		}

		if item.Inset || item.Current || (state.prompt != nil && item.ID == state.prompt.rowID) {
			fillRow(top, rowHeight, withContent(theme.MenuSelectedBackground))
			if item.Inset {
				canvas.FillRect(card.x+border, top, 2*scale, rowHeight, withContent(theme.MenuForeground))
			}
		}

		labelX := contentX
		toggle := itemToggleGlyph(item)
		column := m.iconColumn * scale
		if item.Image != nil {
			bounds := item.Image.Bounds()
			imageWidth, imageHeight := int32(bounds.Dx()), int32(bounds.Dy())
			imageX := contentX + (column-imageWidth)/2
			if item.TightIcon {
				imageX = contentX
			}
			canvas.DrawImage(item.Image,
				imageX,
				top+(rowHeight-imageHeight)/2)
			labelX = contentX + m.plainImageLabelOffset(item, imageWidth, scale)
		} else if item.Icon != 0 {
			iconColour := theme.MenuSecondaryForeground
			if item.Current && !item.LargeIcon {
				iconColour = labelColour
			}
			if hovered {
				iconColour = theme.MenuHoverForeground
			}
			iconFace := m.faces
			iconBaseline := top + (rowHeight+int32(ascent)-int32(descent))/2
			if item.LargeIcon && m.faces.Large != nil {
				iconFace = &render.FaceSet{Primary: m.faces.Large}
				iconAscent, iconDescent, _ := iconFace.Metrics()
				iconBaseline = top + (rowHeight+int32(iconAscent)-int32(iconDescent))/2
			}
			glyph := string(item.Icon)
			iconX := contentX
			if item.LargeIcon {
				iconX += (column - int32(iconFace.MeasureString(glyph))) / 2
			}
			canvas.DrawString(iconFace, iconX, iconBaseline, glyph, withContent(iconColour))
			labelX = contentX + m.plainIconLabelOffset(item, iconFace, item.Icon, scale)
		} else if item.Check || item.Radio {
			// An unchecked checkmark draws nothing but still reserves the
			// column, so every row in a toggle group aligns.
			if toggle != 0 {
				iconColour := theme.MenuSecondaryForeground
				if item.ToggleOn || item.Indeterminate {
					iconColour = labelColour
				}
				iconBaseline := top + (rowHeight+int32(ascent)-int32(descent))/2
				canvas.DrawString(m.faces, contentX, iconBaseline, string(toggle), withContent(iconColour))
			}
			labelX = contentX + (m.iconColumn+theme.MenuIconGap)*scale
		}
		if item.Dot {
			canvas.FillCircle(labelX+2*scale, top+rowHeight/2, 2*scale,
				withContent(theme.MenuSecondaryForeground))
			labelX += 8 * scale
		}
		if item.LeadingDot.A > 0 {
			canvas.FillCircle(labelX+3*scale, top+rowHeight/2, 3*scale,
				withContent(item.LeadingDot))
			labelX += 10 * scale
		} else if item.LeadingDotSlot {
			// A folder without its own meter colour keeps the same text edge
			// as the coloured rows above it.
			labelX += 10 * scale
		}

		// A plain row ends with up to two icon buttons: the primary action
		// rightmost, the second action to its left. Trailing text is measured
		// against the whole column so it never sits under a button.
		actions := plainRowActions(item)
		actionColumn := int32(0)
		if !item.Inset {
			actionColumn = rowActionColumn(len(actions)) * scale
		}
		trailingColumn := int32(0)
		if item.Trailing != "" || item.TrailingDetail != "" {
			trailingColumn = (theme.MenuTrailingWidth + theme.MenuTrailingGap) * scale
			if actionColumn > 0 {
				// A value such as a battery percentage sits immediately left
				// of the forget button, never underneath it.
				trailingColumn = actionColumn + theme.MenuIconGap*scale +
					int32(m.faces.MeasureStringBold(item.Trailing))
			}
		}
		if item.Submenu {
			trailingColumn += (theme.MenuIconGap + theme.MenuIconColumn) * scale
		}
		if item.Inset && item.ActionID != "" {
			if item.ActionID2 != "" {
				trailingColumn = (2*28 + theme.MenuActionGap + 8) * scale
			} else {
				trailingColumn = (28 + 8) * scale
			}
		} else if actionColumn > 0 && item.Trailing == "" && item.TrailingDetail == "" {
			trailingColumn = actionColumn
		}
		textWidth := contentW - trailingColumn - (labelX - contentX)
		endFace := m.cardFace(m.faces.Small)
		if item.EndDot {
			textWidth -= 10 * scale
		}
		if textWidth < 0 {
			textWidth = 0
		}
		labelArea := rowHeight
		if item.Detail != "" || item.Inset {
			labelArea = 26 * scale
		}
		labelBaseline := top + (labelArea+int32(ascent)-int32(descent))/2
		labelWidth := textWidth
		secondaryGap := int32(0)
		if item.Secondary != "" {
			reserve := int32(m.faces.MeasureStringBold(item.Secondary))
			if reserve > textWidth/2 {
				reserve = textWidth / 2
			}
			labelWidth = textWidth - reserve - 8*scale
			if labelWidth < 0 {
				labelWidth = 0
			}
			secondaryGap = 8 * scale
		}
		quietGap := int32(0)
		if item.QuietSecondary != "" {
			reserve := int32(endFace.MeasureString(item.QuietSecondary))
			if reserve > textWidth/2 {
				reserve = textWidth / 2
			}
			labelWidth -= reserve + 6*scale
			if labelWidth < 0 {
				labelWidth = 0
			}
			quietGap = 6 * scale
		}
		// An inline status dot reserves its 6 px gap plus its 6 px diameter
		// before the label is fitted, so a long name ellipsizes instead of
		// running under the dot or the action icons.
		labelDot := item.LabelDot.A > 0
		if labelDot {
			labelWidth -= 12 * scale
			if labelWidth < 0 {
				labelWidth = 0
			}
		}
		labelFace := m.faces
		labelMeasure := func(text string) int32 { return int32(m.faces.MeasureStringBold(text)) }
		labelDraw := func(x, baseline int32, text string, colour color.RGBA) {
			canvas.DrawStringBold(m.faces, x, baseline, text, withContent(colour))
		}
		if item.TitleFace {
			labelFace = m.cardFace(m.faces.Title)
			labelMeasure = func(text string) int32 { return int32(labelFace.MeasureString(text)) }
			labelDraw = func(x, baseline int32, text string, colour color.RGBA) {
				canvas.DrawString(labelFace, x, baseline, text, withContent(colour))
			}
		} else if item.QuietLabel {
			labelFace = endFace
			labelMeasure = func(text string) int32 { return int32(labelFace.MeasureString(text)) }
			quietColour := theme.MenuSecondaryForeground
			if item.DetailCritical {
				quietColour = theme.MenuCriticalForeground
			} else if item.DetailWarning {
				quietColour = theme.WarningForeground
			}
			labelDraw = func(x, baseline int32, text string, _ color.RGBA) {
				canvas.DrawString(labelFace, x, baseline, text, withContent(quietColour))
			}
		}
		fitted := fitText(labelFace, item.Label, labelWidth)
		if item.MiddleEllipsis {
			fitted = fitTextMiddle(labelFace, item.Label, labelWidth)
		}
		if item.Center {
			labelX = contentX + (contentW-labelMeasure(fitted))/2
			if labelX < contentX {
				labelX = contentX
			}
		}
		labelDraw(labelX, labelBaseline, fitted, labelColour)
		textEnd := labelX + labelMeasure(fitted)
		if labelDot {
			canvas.FillCircle(textEnd+9*scale, top+rowHeight/2, 3*scale,
				withContent(item.LabelDot))
			textEnd += 12 * scale
		}
		secondaryColour := theme.MenuSecondaryForeground
		if hovered {
			secondaryColour = theme.MenuForeground
		}
		if item.Secondary != "" {
			remaining := textWidth - labelMeasure(fitted) - secondaryGap
			if remaining > 0 {
				secondary := fitText(m.faces, item.Secondary, remaining)
				secondaryX := textEnd + secondaryGap
				canvas.DrawStringBold(m.faces, secondaryX, labelBaseline, secondary,
					withContent(secondaryColour))
				textEnd = secondaryX + int32(m.faces.MeasureStringBold(secondary))
			}
		}
		if item.Suffix != "" {
			canvas.DrawString(m.faces, textEnd+6*scale, labelBaseline,
				item.Suffix, withContent(secondaryColour))
		}
		if item.QuietSecondary != "" {
			remaining := textWidth - labelMeasure(fitted) - quietGap
			if remaining > 0 {
				quiet := fitText(endFace, item.QuietSecondary, remaining)
				quietAscent, quietDescent, _ := endFace.Metrics()
				quietBaseline := top + (rowHeight+int32(quietAscent)-int32(quietDescent))/2
				canvas.DrawString(endFace, textEnd+quietGap, quietBaseline, quiet,
					withContent(theme.MenuSecondaryForeground))
				textEnd += quietGap + int32(endFace.MeasureString(quiet))
			}
		}

		// Every trailing value ends left of the action buttons, so a
		// percentage, lock or detail marker never sits under one.
		trailingRight := rowTrailingRight(rightEdge, actionColumn, scale)
		if item.Trailing != "" {
			trailingWidth := int32(m.faces.MeasureStringBold(item.Trailing))
			trailingColour := theme.MenuForeground
			if item.DetailWarning {
				trailingColour = theme.MenuMeterWarningText
			}
			if item.DetailCritical {
				trailingColour = theme.MenuCriticalForeground
			}
			canvas.DrawStringBold(m.faces, trailingRight-trailingWidth, labelBaseline,
				item.Trailing, withContent(trailingColour))
			if item.TrailingLock {
				lock := "\uf023"
				lockWidth := int32(m.faces.MeasureStringBold(lock))
				lockX := trailingRight - trailingWidth - 8*scale - lockWidth
				canvas.DrawStringBold(m.faces, lockX, labelBaseline, lock, withContent(theme.MenuSecondaryForeground))
			}
		}
		if item.EndMark != "" {
			markColour := theme.MenuForeground
			if hovered {
				markColour = theme.MenuHoverForeground
			}
			markWidth := int32(m.faces.MeasureStringBold(item.EndMark))
			canvas.DrawStringBold(m.faces, rightEdge-markWidth, labelBaseline, item.EndMark,
				withContent(markColour))
		}
		if item.EndDot {
			canvas.FillCircle(rightEdge-3*scale, top+rowHeight/2, 3*scale,
				withContent(theme.StatusActiveGreen))
		}
		if item.Submenu {
			chevron := "\uf054"
			chevronColour := theme.MenuSecondaryForeground
			if hovered {
				chevronColour = theme.MenuHoverForeground
			}
			chevronWidth := int32(m.faces.MeasureString(chevron))
			canvas.DrawString(m.faces, rightEdge-chevronWidth, labelBaseline, chevron,
				withContent(chevronColour))
		}
		detailBaseline := top + labelArea + (rowHeight-labelArea+int32(ascent)-int32(descent))/2
		if item.Detail != "" {
			if item.DetailQuiet {
				canvas.DrawString(endFace, labelX, detailBaseline,
					fitText(endFace, item.Detail, textWidth), withContent(theme.MenuSecondaryForeground))
			} else {
				canvas.DrawStringBold(m.faces, labelX, detailBaseline,
					fitText(m.faces, item.Detail, textWidth), withContent(detailColour))
			}
			if item.TrailingDetail != "" {
				drawRight(item.TrailingDetail, detailBaseline, trailingRight, theme.MenuSecondaryForeground, withContent)
			}
		}
		if item.Inset && item.ActionID != "" {
			// Keep only the button under the pointer bright: each 28 px box
			// compares its own action ID, so Forget and Disconnect never light
			// together.
			actionColour := func(id string) color.RGBA {
				if id != "" && state.actionHoverID == id {
					return theme.MenuHoverForeground
				}
				return theme.MenuSecondaryForeground
			}
			buttonSize := 28 * scale
			buttonX := card.x + card.w - theme.MenuTextIndent*scale - buttonSize
			buttonY := top + (rowHeight-buttonSize)/2
			if item.ActionIcon2 != 0 {
				secondX := buttonX - buttonSize - theme.MenuActionGap*scale
				iconSize := 16 * scale
				iconX := secondX + (buttonSize-iconSize)/2
				iconY := buttonY + (buttonSize-iconSize)/2
				iconBase := iconY + iconSize - 3*scale
				if m.faces.Large != nil {
					large := &render.FaceSet{Primary: m.faces.Large}
					iconWidth := int32(large.MeasureString(string(item.ActionIcon2)))
					canvas.DrawString(large, iconX+(iconSize-iconWidth)/2, iconBase, string(item.ActionIcon2), withContent(actionColour(item.ActionID2)))
				} else {
					iconWidth := int32(m.faces.MeasureString(string(item.ActionIcon2)))
					canvas.DrawString(m.faces, iconX+(iconSize-iconWidth)/2, iconBase, string(item.ActionIcon2), withContent(actionColour(item.ActionID2)))
				}
			}
			if item.ActionIcon != 0 {
				iconSize := 16 * scale
				iconX := buttonX + (buttonSize-iconSize)/2
				iconY := buttonY + (buttonSize-iconSize)/2
				iconBase := iconY + iconSize - 3*scale
				if m.faces.Large != nil {
					large := &render.FaceSet{Primary: m.faces.Large}
					iconWidth := int32(large.MeasureString(string(item.ActionIcon)))
					canvas.DrawString(large, iconX+(iconSize-iconWidth)/2, iconBase, string(item.ActionIcon), withContent(actionColour(item.ActionID)))
				} else {
					iconWidth := int32(m.faces.MeasureString(string(item.ActionIcon)))
					canvas.DrawString(m.faces, iconX+(iconSize-iconWidth)/2, iconBase, string(item.ActionIcon), withContent(actionColour(item.ActionID)))
				}
			} else if item.ActionLabel != "" {
				actionWidth := int32(m.faces.MeasureStringBold(item.ActionLabel))
				canvas.DrawStringBold(m.faces, rightEdge-actionWidth, detailBaseline, item.ActionLabel, withContent(theme.MenuCriticalForeground))
			}
		} else if len(actions) > 0 {
			// Each row's two buttons report their own action ID, so the dark
			// trash icon brightens only while the pointer is on it.
			actionColour := func(id string) color.RGBA {
				if id != "" && state.actionHoverID == id {
					return theme.MenuHoverForeground
				}
				return theme.MenuSecondaryForeground
			}
			buttonSize := rowActionButton * scale
			buttonY := top + (rowHeight-buttonSize)/2
			iconSize := 16 * scale
			for index, action := range actions {
				buttonX := card.x + rowActionLeft(m.cardWidth, int32(index))*scale
				iconX := buttonX + (buttonSize-iconSize)/2
				iconY := buttonY + (buttonSize-iconSize)/2
				iconBase := iconY + iconSize - 3*scale
				glyph := string(action.icon)
				if m.faces.Large != nil {
					large := &render.FaceSet{Primary: m.faces.Large, Fallback: m.faces.Fallback}
					iconWidth := int32(large.MeasureString(glyph))
					canvas.DrawString(large, iconX+(iconSize-iconWidth)/2, iconBase, glyph, withContent(actionColour(action.id)))
				} else {
					iconWidth := int32(m.faces.MeasureString(glyph))
					canvas.DrawString(m.faces, iconX+(iconSize-iconWidth)/2, iconBase, glyph, withContent(actionColour(action.id)))
				}
			}
		}
	}

	// Boxed groups (the AI account boxes) are painted once as one rounded
	// panel before any row: a group from BoxStart to BoxEnd keeps a single
	// seamless 1 px perimeter instead of a line between every row, and its top
	// and bottom corners round like the volume card's panels.
	prefix := pinnedCount(items)
	boxInset := m.boxInsetValue() * scale
	boxWidth := card.w - 2*boxInset
	type boxPanel struct {
		top, height        int32
		roundTop, roundEnd bool
		accent             bool
	}
	var boxPanels []boxPanel
	boxOpen := false
	boxRoundTop := false
	boxAccent := false
	boxPanelTop, boxPanelHeight := int32(0), int32(0)
	boxCursor := top
	collectBox := func(item Item) {
		height := itemHeight(item) * scale
		if !item.Box {
			if boxOpen {
				boxPanels = append(boxPanels, boxPanel{boxPanelTop, boxPanelHeight, boxRoundTop, false, boxAccent})
				boxOpen = false
			}
			boxCursor += height
			return
		}
		if !boxOpen {
			boxOpen = true
			boxPanelTop = boxCursor
			boxPanelHeight = 0
			boxAccent = false
			// A group cut by the scroll offset starts mid-pane: its top edge is
			// not the box's real top, so it must stay square.
			boxRoundTop = item.BoxStart
		}
		if item.BoxAccent {
			boxAccent = true
		}
		boxPanelHeight += height
		if item.BoxEnd {
			boxPanels = append(boxPanels, boxPanel{boxPanelTop, boxPanelHeight, boxRoundTop, true, boxAccent})
			boxOpen = false
		}
		boxCursor += height
	}
	for _, item := range items[:prefix] {
		collectBox(item)
	}
	if scroll < 0 {
		scroll = 0
	}
	body := int32(len(items)) - prefix
	if scroll > body {
		scroll = body
	}
	for _, item := range items[prefix+scroll:] {
		collectBox(item)
	}
	if boxOpen {
		boxPanels = append(boxPanels, boxPanel{boxPanelTop, boxPanelHeight, boxRoundTop, false, boxAccent})
	}
	clipBottom := plate.y + plate.h
	if bottomPad > 0 && card.y+card.h-bottomPad < clipBottom {
		clipBottom = card.y + card.h - bottomPad
	}
	if clipBottom > plate.y {
		canvas.SetClip(plate.x, plate.y, plate.w, clipBottom-plate.y)
		for _, panel := range boxPanels {
			if panel.top >= clipBottom {
				continue
			}
			drawMenuBoxPanel(canvas, card.x+boxInset, panel.top+rowRise, panel.height, boxWidth,
				m.boxFill, scale, panel.roundTop, panel.roundEnd, panel.accent, withContent)
		}

		for index, item := range items[:prefix] {
			if top >= clipBottom {
				break
			}
			drawItem(item, top, int32(index))
			top += itemHeight(item) * scale
		}
		listTop := top

		for offset, item := range items[prefix+scroll:] {
			if top >= clipBottom {
				break
			}
			drawItem(item, top, prefix+scroll+int32(offset))
			top += itemHeight(item) * scale
		}
		canvas.SetClip(plate.x, plate.y, plate.w, plate.h)
		top = listTop
	}
	listTop := top

	// A subtle scroll indicator, only when the body list is longer than the
	// settled card. The pinned current block and section label do not scroll.
	visible := bodyVisibleCount(header, items, state.cardHeight-contentPads)
	maxScroll := body - visible
	if scrollIndicatorVisible(header, items, state.cardHeight-contentPads, progress >= 1, state.prompt != nil) {
		trackX := card.x + card.w - 4*scale
		thumbWidth := 2 * scale
		trackTop := listTop
		trackBottom := card.y + card.h - border - bottomPad
		trackHeight := trackBottom - trackTop
		if trackHeight > 0 {
			canvas.FillRect(trackX, trackTop, thumbWidth, trackHeight, withContent(theme.MenuDivider))
			thumbHeight := trackHeight * visible / body
			if thumbHeight < 20*scale {
				thumbHeight = 20 * scale
			}
			if thumbHeight > trackHeight {
				thumbHeight = trackHeight
			}
			travel := trackHeight - thumbHeight
			thumbY := trackTop
			if maxScroll > 0 {
				thumbY += travel * scroll / maxScroll
			}
			canvas.FillRect(trackX, thumbY, thumbWidth, thumbHeight, withContent(theme.MenuScrollThumb))
		}
	}
	// The hairline is painted last so rows, dividers, grid cells and image
	// edges can never overwrite the card's crisp 1 px outline.
	promptRatio := m.promptProgressValue()
	if state.prompt != nil {
		fade := promptRatio
		if state.closing {
			fade = 1
		}
		withPrompt := func(col color.RGBA) color.RGBA {
			col.A = uint8(float64(col.A)*fade + 0.5)
			return col
		}
		promptTop := card.y + border + topPad
		m.drawPrompt(canvas, state.prompt, card, contentX, contentW, rightEdge, promptTop, scale, ascent, descent, withPrompt)
	}
	if state.confirm != nil {
		fade := promptRatio
		if state.closing {
			fade = 1
		}
		withConfirm := func(col color.RGBA) color.RGBA {
			col.A = uint8(float64(col.A)*fade + 0.5)
			return col
		}
		confirmTop := card.y + border + topPad
		m.drawConfirm(canvas, state.confirm, contentX, contentW, rightEdge, confirmTop, scale, withConfirm)
	}
	drawCardBorder(canvas, card, state.borders, tl, tr, br, bl, border)
}

// drawSlider paints a compact level row: mute glyph in the icon column, a 6 px
// track and the trailing value. The fill is the primary text colour so the
// level reads at a glance without a knob or a gradient.
// rowPositionLocked maps a surface-local y to a row index and its top edge,
// including the pinned prefix and the scroll offset.
func (m *Menu) rowPositionLocked(y int32) (int32, int32, bool) {
	card := m.cardRectLocked()
	_, bottomPad := m.barInsetPads()
	if y < card.y || y >= card.y+card.h-bottomPad {
		return 0, 0, false
	}
	relative := y - card.y
	top := m.contentTopLocked()
	if m.header.Title != "" {
		top += theme.MenuTitleHeight + theme.MenuBorderWidth + theme.MenuHeaderGap
	}
	items := m.displayItemsLocked()
	prefix := pinnedCount(items)
	for index := int32(0); index < prefix; index++ {
		height := itemHeight(items[index])
		if relative < top+height {
			return index, top, true
		}
		top += height
	}
	start := prefix + m.scroll
	if start > int32(len(items)) {
		start = int32(len(items))
	}
	if start < prefix {
		start = prefix
	}
	for index := start; index < int32(len(items)); index++ {
		height := itemHeight(items[index])
		if relative < top+height {
			return index, top, true
		}
		top += height
	}
	return 0, 0, false
}

const (
	splitZoneLabel = iota
	splitZoneName
	splitZoneMute
	splitZoneTrack
)

type splitHit struct {
	index   int32
	side    int
	zone    int
	percent int
	column  PanelContent
}

// splitPanelWidth is the logical width of one of the two equal device boxes:
// the card width less the 8 px inset on both sides and the 8 px gap between
// them. Drawing and hit testing share it so the boxes always agree.
func splitPanelWidth(cardWidth int32) int32 {
	width := (cardWidth - 2*theme.MenuPanelInset - theme.MenuPanelGap) / 2
	if width < 1 {
		width = 1
	}
	return width
}

// splitColumnWidth is the text line inside one device box: the box width less
// its 8 px padding on both sides. The box inset plus that padding lands on the
// card's normal text indent, so boxed and plain rows agree.
func splitColumnWidth(cardWidth int32) int32 {
	width := splitPanelWidth(cardWidth) - 2*theme.MenuPanelPadX
	if width < 1 {
		width = 1
	}
	return width
}

// splitColumnX is one device box's content left edge in logical pixels
// relative to the card's left edge.
func splitColumnX(cardWidth int32, side int) int32 {
	x := theme.MenuPanelInset + theme.MenuPanelPadX
	if side == 1 {
		x += splitPanelWidth(cardWidth) + theme.MenuPanelGap
	}
	return x
}

// splitPercentWidth is a Split column's right-aligned percentage width in
// logical pixels. A nil face set is only possible in tests that do not draw.
func (m *Menu) splitPercentWidth(text string) int32 {
	if text == "" || m.faces == nil {
		return 0
	}
	width := int32(m.faces.MeasureStringBold(text))
	if m.scale > 1 {
		width /= m.scale
	}
	return width
}

// splitTrackX returns one column's track left edge and width in logical
// pixels, relative to the card's left edge.
func (m *Menu) splitTrackX(cardWidth int32, side int, percent string) (trackX, trackWidth int32) {
	columnX := splitColumnX(cardWidth, side)
	trackX = columnX + m.iconColumn + theme.MenuIconGap
	right := columnX + splitColumnWidth(cardWidth) - m.splitPercentWidth(percent)
	if percent != "" {
		right -= theme.MenuIconGap
	}
	trackWidth = right - trackX
	if trackWidth < 1 {
		trackWidth = 1
	}
	return trackX, trackWidth
}

// splitRowHeight is the device box's full row height: 8 px of box padding,
// the small label, the device row and the level row, then 8 px again.
func splitRowHeight() int32 {
	return 2*theme.MenuPanelPadY + theme.MenuSplitLabelHeight +
		theme.MenuSplitNameHeight + theme.MenuSplitLevelHeight
}

// splitAtLocked maps a point to one column and zone of a Split row.
func (m *Menu) splitAtLocked(x, y int32) (splitHit, bool) {
	index, top, ok := m.rowPositionLocked(y)
	if !ok {
		return splitHit{}, false
	}
	items := m.displayItemsLocked()
	if int(index) >= len(items) || !items[index].Split {
		return splitHit{}, false
	}
	item := items[index]
	card := m.cardRectLocked()
	relative := y - card.y
	width := splitColumnWidth(card.w)
	row := relative - top - theme.MenuPanelPadY
	labelH := theme.MenuSplitLabelHeight
	nameH := theme.MenuSplitNameHeight
	levelH := theme.MenuSplitLevelHeight
	if row < 0 || row >= labelH+nameH+levelH {
		return splitHit{}, false
	}
	left := card.x + splitColumnX(card.w, 0)
	right := card.x + splitColumnX(card.w, 1)
	x0 := left
	side := 0
	if x >= right {
		side = 1
		x0 = right
	}
	if x < x0 || x >= x0+width {
		return splitHit{}, false
	}
	column := item.Left
	if side == 1 {
		column = item.Right
	}
	hit := splitHit{index: index, side: side, column: column}
	switch {
	case row < labelH:
		hit.zone = splitZoneLabel
	case row < labelH+nameH:
		hit.zone = splitZoneName
	default:
		trackX, trackWidth := m.splitTrackX(card.w, side, column.Percent)
		hit.percent = levelFromX(x, card.x+trackX, trackWidth)
		if x < x0+m.iconColumn {
			hit.zone = splitZoneMute
		} else {
			hit.zone = splitZoneTrack
		}
	}
	return hit, true
}

// setSplitLevelLocked shows a locally chosen level in one Split column at once.
func (m *Menu) setSplitLevelLocked(index int32, side, percent int) {
	if index < 0 || int(index) >= len(m.items) {
		return
	}
	column := &m.items[index].Left
	if side == 1 {
		column = &m.items[index].Right
	}
	column.Level = percent
	column.Percent = fmt.Sprintf("%d%%", percent)
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
}

// drawSplit paints the two device boxes: one rounded panel surface per side,
// inset 8 px from the card edge and 8 px apart, each with a small label, a
// device name with its picker chevron and one level row with a single device
// glyph, a rounded track and the percentage.
// tabFace returns the 13 px semibold active face or the 13 px regular
// inactive face, falling back to the menu's 12 px pair.
func (m *Menu) tabFace(active bool) *render.FaceSet {
	if active {
		return m.cardFace(m.faces.Title)
	}
	if m.faces.TitleRegular != nil {
		return m.cardFace(m.faces.TitleRegular)
	}
	return m.cardFace(m.faces.Primary)
}

// tabChips returns each tab's left edge and width: 14 px horizontal padding
// around the 13 px label, adjacent from the card's left edge so the active
// fill has no gap above or beside it.
func (m *Menu) tabChips(item Item, card rect, scale int32) (lefts, widths []int32) {
	left := card.x
	for index, tab := range item.Tabs {
		face := m.tabFace(index == item.ActiveTab)
		width := int32(face.MeasureString(tab.Label)) + 28*scale
		lefts = append(lefts, left)
		widths = append(widths, width)
		left += width
	}
	return lefts, widths
}

// segmentInnerRect is the shared segmented-control geometry in whatever unit
// the caller works in: the draw path passes physical pixels, hit-testing passes
// logical pixels. The border stays outside the cells so hairlines never eat a
// cell's centring.
func segmentInnerRect(card rect, top, rowHeight, inset, border int32, count int) (x, y, width, height int32) {
	if count <= 0 {
		return 0, 0, 0, 0
	}
	boxX := card.x + inset
	boxW := card.w - 2*inset
	if boxW <= 2*border || rowHeight <= 2*border {
		return 0, 0, 0, 0
	}
	return boxX + border, top + border, boxW - 2*border, rowHeight - 2*border
}

// segmentCellSpan returns a cell's left and right edges. Multiplying before
// dividing keeps every cell within one pixel of the others instead of
// accumulating rounding drift.
func segmentCellSpan(innerX, innerW int32, index, count int) (left, right int32) {
	if count <= 0 {
		return 0, 0
	}
	left = innerX + int32(int64(innerW)*int64(index)/int64(count))
	right = innerX + int32(int64(innerW)*int64(index+1)/int64(count))
	return left, right
}

// segmentHit maps a point inside one Segments row to its cell. It converts to
// the physical drawing space and walks the same segmentCellSpan boundaries the
// renderer paints, so a non-divisible width never makes a boundary pixel
// activate the cell to its left.
func segmentHit(item Item, card rect, top, x, y, inset, border, scale int32) (int, Segment, bool) {
	if len(item.Segments) == 0 || item.Disabled || item.Static {
		return 0, Segment{}, false
	}
	if scale < 1 {
		scale = 1
	}
	physical := rect{x: card.x * scale, y: card.y * scale, w: card.w * scale, h: card.h * scale}
	innerX, innerY, innerW, innerH := segmentInnerRect(physical, top*scale, itemHeight(item)*scale,
		inset*scale, border*scale, len(item.Segments))
	if innerW <= 0 || innerH <= 0 {
		return 0, Segment{}, false
	}
	physicalX, physicalY := x*scale, y*scale
	if physicalX < innerX || physicalX >= innerX+innerW || physicalY < innerY || physicalY >= innerY+innerH {
		return 0, Segment{}, false
	}
	for index := range item.Segments {
		left, right := segmentCellSpan(innerX, innerW, index, len(item.Segments))
		if physicalX >= left && physicalX < right {
			return index, item.Segments[index], true
		}
	}
	return 0, Segment{}, false
}

// segmentAtLocked resolves the segmented cell under a surface-local point.
func (m *Menu) segmentAtLocked(x, y int32) (row int32, index int, segment Segment, ok bool) {
	row, top, ok := m.rowPositionLocked(y)
	if !ok {
		return 0, 0, Segment{}, false
	}
	items := m.displayItemsLocked()
	if row < 0 || int(row) >= len(items) {
		return 0, 0, Segment{}, false
	}
	index, segment, ok = segmentHit(items[row], m.cardRectLocked(), top, x, y-m.cardRectLocked().y,
		m.boxInsetValue(), theme.MenuBorderWidth, m.scale)
	if !ok {
		return 0, 0, Segment{}, false
	}
	return row, index, segment, true
}

// segmentIconFace matches drawHeaderIconButton's true-ink icon face.
func (m *Menu) segmentIconFace() *render.FaceSet {
	if m.faces.Large != nil {
		return &render.FaceSet{Primary: m.faces.Large, Fallback: m.faces.Fallback}
	}
	if m.faces.Icon != nil {
		return &render.FaceSet{Primary: m.faces.Icon, Fallback: m.faces.Fallback}
	}
	return m.faces
}

// drawSegmentContent centres an icon-only, label-only or icon+label cluster in
// one cell. Icons use their real ink box, so a leaf, scale and gauge never drift
// by a bearing pixel.
func (m *Menu) drawSegmentContent(canvas *render.Canvas, segment Segment, left, right, top, rowHeight, scale int32,
	colour color.RGBA, withContent func(color.RGBA) color.RGBA) {
	labelFace := m.cardFace(m.faces.Primary)
	var iconFace *render.FaceSet
	if segment.Icon != 0 {
		iconFace = m.segmentIconFace()
	}

	labelWidth := int32(0)
	if segment.Label != "" {
		labelWidth = int32(labelFace.MeasureString(segment.Label))
	}
	iconWidth := int32(0)
	bounds := image.Rectangle{}
	hasBounds := false
	if segment.Icon != 0 && iconFace != nil {
		if b, ok := iconFace.InkBounds(segment.Icon); ok {
			bounds, hasBounds = b, true
			iconWidth = int32(b.Dx())
		} else {
			iconWidth = int32(iconFace.MeasureString(string(segment.Icon)))
		}
	}
	gap := int32(0)
	if iconWidth > 0 && labelWidth > 0 {
		gap = 5 * scale
	}
	start := left + (right-left-(iconWidth+gap+labelWidth))/2

	if segment.Icon != 0 && iconFace != nil {
		x := start
		ascent, descent, _ := iconFace.Metrics()
		baseline := top + (rowHeight+int32(ascent)-int32(descent))/2
		if hasBounds {
			x = start - int32(bounds.Min.X)
			baseline = top + (rowHeight-int32(bounds.Dy()))/2 - int32(bounds.Min.Y)
		}
		canvas.DrawString(iconFace, x, baseline, string(segment.Icon), withContent(colour))
		start += iconWidth + gap
	}
	if segment.Label != "" {
		ascent, descent, _ := labelFace.Metrics()
		baseline := top + (rowHeight+int32(ascent)-int32(descent))/2
		canvas.DrawString(labelFace, start, baseline, segment.Label, withContent(colour))
	}
}

// drawSegments paints one framed horizontal control: a frosted bar inset like
// the battery hero box, equal-width cells, one hairline between neighbours, and
// a lifted active treatment: a translucent neutral wash, a crisp 2 px bottom
// accent, and the brightest foreground so the selection reads over any blurred
// wallpaper. Hover and press are foreground-only. A Danger cell keeps the
// neutral background and only tints its text.
func (m *Menu) drawSegments(canvas *render.Canvas, item Item, card rect, top, rowHeight, index, scale int32,
	state *drawState, withContent func(color.RGBA) color.RGBA) {
	count := len(item.Segments)
	if count == 0 || rowHeight <= 0 {
		return
	}
	inset := m.boxInsetValue() * scale
	border := theme.MenuBorderWidth * scale
	if border < 1 {
		border = 1
	}
	boxX := card.x + inset
	boxW := card.w - 2*inset
	if boxW <= 2*border {
		return
	}
	radius := theme.MenuPanelRadiusValue() * scale
	canvas.FillAndStrokeRoundRect(boxX, top, boxW, rowHeight,
		radius, radius, radius, radius, border,
		withContent(theme.MenuBoxFill), withContent(theme.MenuDivider))

	innerX, innerY, innerW, innerH := segmentInnerRect(card, top, rowHeight, inset, border, count)
	if innerW <= 0 || innerH <= 0 {
		return
	}
	innerRadius := radius - border
	if innerRadius < 0 {
		innerRadius = 0
	}

	hoverIndex := -1
	if state.segmentHoverRow == index+1 && state.segmentHover > 0 {
		hoverIndex = int(state.segmentHover - 1)
	}
	pressIndex := -1
	if state.segmentPressRow == index+1 && state.segmentHoverRow == state.segmentPressRow &&
		state.segmentHover == state.segmentPress && state.segmentPress > 0 {
		pressIndex = int(state.segmentPress - 1)
	}

	for i, segment := range item.Segments {
		left, right := segmentCellSpan(innerX, innerW, i, count)
		cellWidth := right - left
		if cellWidth <= 0 {
			continue
		}
		colour := theme.MenuSecondaryForeground
		if segment.Primary {
			colour = theme.MenuForeground
		}
		fill := color.RGBA{}
		switch {
		case segment.Active:
			fill = theme.MenuSegmentActiveFill
			colour = theme.MenuHoverForeground
		case i == pressIndex:
			colour = theme.MenuPressForeground
		case i == hoverIndex:
			colour = theme.MenuHoverForeground
		}
		if segment.Danger && !segment.Active {
			colour = theme.DangerForeground
		}
		if fill.A != 0 {
			tl, tr, br, bl := int32(0), int32(0), int32(0), int32(0)
			switch {
			case count == 1:
				tl, tr, br, bl = innerRadius, innerRadius, innerRadius, innerRadius
			case i == 0:
				tl, bl = innerRadius, innerRadius
			case i == count-1:
				tr, br = innerRadius, innerRadius
			}
			canvas.FillRoundRectSegment(innerX, innerY, innerW, innerH, tl, tr, br, bl,
				left, innerY, cellWidth, innerH, withContent(fill))
			if segment.Active {
				accentH := theme.MenuSegmentActiveAccentHeight * scale
				if accentH > innerH {
					accentH = innerH
				}
				if accentH > 0 {
					canvas.FillRoundRectSegment(innerX, innerY, innerW, innerH, tl, tr, br, bl,
						left, innerY+innerH-accentH, cellWidth, accentH,
						withContent(theme.MenuSegmentActiveAccent))
				}
			}
		}
		m.drawSegmentContent(canvas, segment, left, right, top, rowHeight, scale, colour, withContent)
	}
	// Dividers paint after the fills so neighbouring cells always share one
	// crisp hairline; the active cell's accent is clipped to its own span and
	// only loses the 1 px column the divider owns.
	for i := 1; i < count; i++ {
		x, _ := segmentCellSpan(innerX, innerW, i, count)
		canvas.FillRect(x, innerY, border, innerH, withContent(theme.MenuDivider))
	}
}

// drawTabs paints compact chips at the left and the action buttons on the same
// 38 px row. There is no full-width fill, pill or underline; the row closes with
// the same 1 px divider as the Wi-Fi/Bluetooth/calendar headers.
func (m *Menu) drawTabs(canvas *render.Canvas, item Item, card rect, top, rowHeight, scale, tl, tr, br, bl int32,
	withContent func(color.RGBA) color.RGBA) {
	buttonSize := 28 * scale
	gap := 6 * scale
	border := theme.MenuBorderWidth * scale
	lefts, widths := m.tabChips(item, card, scale)
	for index, tab := range item.Tabs {
		active := index == item.ActiveTab
		if active {
			// Clip to the card's rounded top corners so an active left chip
			// never bleeds outside a rounded corner.
			canvas.FillRoundRectSegment(card.x, card.y, card.w, card.h, tl, tr, br, bl,
				lefts[index], top, widths[index], rowHeight-border,
				withContent(theme.MenuSelectedBackground))
		}
		face := m.tabFace(active)
		colour := theme.MenuSecondaryForeground
		if active {
			colour = theme.MenuForeground
		}
		ascent, descent, _ := face.Metrics()
		baseline := top + (rowHeight+int32(ascent)-int32(descent))/2
		canvas.DrawString(face, lefts[index]+14*scale, baseline, tab.Label, withContent(colour))
	}
	canvas.FillRect(card.x+border, top+rowHeight-border, card.w-2*border, border,
		withContent(theme.MenuDivider))

	drawAction := func(id string, icon rune, spin, disabled bool, left int32) {
		if id == "" || icon == 0 {
			return
		}
		buttonY := top + (rowHeight-buttonSize)/2
		if spin && m.spinOn.Load() {
			drawSpinRing(canvas,
				float64(card.x+left)+float64(buttonSize)/2,
				float64(buttonY)+float64(buttonSize)/2,
				float64(scale),
				math.Float64frombits(m.spinAngle.Load()),
				withContent(theme.MenuSecondaryForeground))
			return
		}
		colour := theme.MenuSecondaryForeground
		if disabled {
			colour = theme.MenuDimForeground
		}
		face := m.faces
		if m.faces.Action != nil {
			face = &render.FaceSet{Primary: m.faces.Action, Fallback: m.faces.Fallback}
		}
		ascent, descent, _ := face.Metrics()
		glyphWidth := int32(face.MeasureString(string(icon)))
		glyphSize := 14 * scale
		glyphX := card.x + left + (buttonSize-glyphSize)/2 + (glyphSize-glyphWidth)/2
		baseline := buttonY + (buttonSize+int32(ascent)-int32(descent))/2
		canvas.DrawString(face, glyphX, baseline, string(icon), withContent(colour))
	}
	right := card.w - 14*scale
	drawAction(item.ActionID, item.ActionIcon, item.ActionSpin, item.ActionDisabled, right-buttonSize)
	if item.ActionID2 != "" {
		right -= buttonSize + gap
		drawAction(item.ActionID2, item.ActionIcon2, false, item.ActionDisabled2, right-buttonSize)
	}
}

func (m *Menu) drawActionRow(canvas *render.Canvas, item Item, card rect, top, rowHeight, scale int32,
	withContent func(color.RGBA) color.RGBA) {
	buttonSize := 28 * scale
	gap := 6 * scale
	right := card.w - 14*scale
	drawAction := func(id string, icon rune, spin, disabled bool, left int32) {
		if id == "" || icon == 0 {
			return
		}
		buttonY := top + (rowHeight-buttonSize)/2
		if spin && m.spinOn.Load() {
			drawSpinRing(canvas,
				float64(card.x+left)+float64(buttonSize)/2,
				float64(buttonY)+float64(buttonSize)/2,
				float64(scale),
				math.Float64frombits(m.spinAngle.Load()),
				withContent(theme.MenuSecondaryForeground))
			return
		}
		colour := theme.MenuSecondaryForeground
		if disabled {
			colour = theme.MenuDimForeground
		}
		face := m.faces
		if m.faces.Action != nil {
			face = &render.FaceSet{Primary: m.faces.Action, Fallback: m.faces.Fallback}
		}
		ascent, descent, _ := face.Metrics()
		glyphWidth := int32(face.MeasureString(string(icon)))
		glyphSize := 14 * scale
		glyphX := card.x + left + (buttonSize-glyphSize)/2 + (glyphSize-glyphWidth)/2
		baseline := buttonY + (buttonSize+int32(ascent)-int32(descent))/2
		canvas.DrawString(face, glyphX, baseline, string(icon), withContent(colour))
	}
	drawAction(item.ActionID, item.ActionIcon, item.ActionSpin, item.ActionDisabled, right-buttonSize)
	if item.ActionID2 != "" {
		right -= buttonSize + gap
		drawAction(item.ActionID2, item.ActionIcon2, false, item.ActionDisabled2, right-buttonSize)
	}
}

// tabsHit maps a press on the compact chip row to a chip or action button.
func (m *Menu) tabsHit(item Item, card rect, top, x, y int32) (Item, bool) {
	if len(item.Tabs) == 0 || y < top || y >= top+itemHeight(item) {
		return Item{}, false
	}
	const buttonSize, gap, inset = int32(28), int32(6), int32(14)
	buttonY := top + (itemHeight(item)-buttonSize)/2
	right := card.w - inset
	if item.ActionID != "" {
		left := right - buttonSize
		if x >= card.x+left && x < card.x+left+buttonSize && y >= buttonY && y < buttonY+buttonSize {
			return Item{ID: item.ActionID, KeepOpen: true, Disabled: item.ActionDisabled}, true
		}
	}
	if item.ActionID2 != "" {
		left := right - buttonSize - gap - buttonSize
		if x >= card.x+left && x < card.x+left+buttonSize && y >= buttonY && y < buttonY+buttonSize {
			return Item{ID: item.ActionID2, KeepOpen: true, Disabled: item.ActionDisabled2}, true
		}
	}
	scale := m.scale
	if scale < 1 {
		scale = 1
	}
	physCard := rect{x: card.x * scale, y: card.y * scale, w: card.w * scale, h: card.h * scale}
	physX := x * scale
	lefts, widths := m.tabChips(item, physCard, scale)
	for index := range item.Tabs {
		if physX >= lefts[index] && physX < lefts[index]+widths[index] {
			return Item{ID: item.Tabs[index].ID, KeepOpen: true}, true
		}
	}
	return Item{}, false
}

// actionRowHit maps a press on the 28 px action row to its button.
func (m *Menu) actionRowHit(item Item, card rect, top, x, y int32) (Item, bool) {
	const buttonSize, gap, inset = int32(28), int32(6), int32(14)
	buttonY := top + (itemHeight(item)-buttonSize)/2
	if y < buttonY || y >= buttonY+buttonSize {
		return Item{}, false
	}
	right := card.w - inset
	if item.ActionID != "" {
		left := right - buttonSize
		if x >= card.x+left && x < card.x+left+buttonSize {
			return Item{ID: item.ActionID, KeepOpen: true, Disabled: item.ActionDisabled}, true
		}
	}
	if item.ActionID2 != "" {
		left := right - buttonSize - gap - buttonSize
		if x >= card.x+left && x < card.x+left+buttonSize {
			return Item{ID: item.ActionID2, KeepOpen: true, Disabled: item.ActionDisabled2}, true
		}
	}
	return Item{}, false
}

func (m *Menu) drawSplit(canvas *render.Canvas, item Item, card rect, top, index, scale int32, ascent, descent int, hoverSide int32, withContent func(color.RGBA) color.RGBA) {
	boxInset := theme.MenuPanelInset * scale
	boxHeight := itemHeight(item) * scale
	panelWidth := splitPanelWidth(m.cardWidth) * scale
	gap := theme.MenuPanelGap * scale
	drawMenuBoxPanel(canvas, card.x+boxInset, top, boxHeight, panelWidth,
		theme.MenuPanelBackground, scale, true, true, false, withContent)
	drawMenuBoxPanel(canvas, card.x+boxInset+panelWidth+gap, top, boxHeight, panelWidth,
		theme.MenuPanelBackground, scale, true, true, false, withContent)
	padY := theme.MenuPanelPadY * scale
	columnW := splitColumnWidth(m.cardWidth) * scale
	labelH := theme.MenuSplitLabelHeight * scale
	nameH := theme.MenuSplitNameHeight * scale
	levelH := theme.MenuSplitLevelHeight * scale
	trackHeight := theme.MenuSliderTrackHeight * scale
	trackRadius := theme.MenuTrackRadius * scale
	if trackRadius > trackHeight/2 {
		trackRadius = trackHeight / 2
	}

	for side := int32(0); side < 2; side++ {
		column := item.Left
		x := card.x + splitColumnX(m.cardWidth, int(side))*scale
		if side == 1 {
			column = item.Right
		}

		labelBase := top + padY + (labelH+int32(ascent)-int32(descent))/2
		canvas.DrawStringBold(m.faces, x, labelBase, column.Label,
			withContent(theme.MenuSecondaryForeground))

		nameTop := top + padY + labelH
		nameBase := nameTop + (nameH+int32(ascent)-int32(descent))/2
		hovered := index >= 0 && hoverSide == side
		nameColour := theme.MenuForeground
		if column.Disabled {
			nameColour = theme.MenuSecondaryForeground
		} else if hovered {
			nameColour = theme.MenuHoverForeground
		}
		chevronW := int32(0)
		if column.PickerID != "" {
			chevronW = int32(m.faces.MeasureString("\uf054"))
		}
		nameW := columnW - chevronW
		if column.PickerID != "" {
			nameW -= theme.MenuIconGap * scale
		}
		canvas.DrawStringBold(m.faces, x, nameBase, fitTextMiddle(m.faces, column.Name, nameW),
			withContent(nameColour))
		if chevronW > 0 {
			chevronColour := theme.MenuSecondaryForeground
			if hovered {
				chevronColour = theme.MenuHoverForeground
			}
			canvas.DrawString(m.faces, x+columnW-chevronW, nameBase, "\uf054",
				withContent(chevronColour))
		}

		levelTop := nameTop + nameH
		levelBase := levelTop + (levelH+int32(ascent)-int32(descent))/2
		levelY := levelTop + (levelH-trackHeight)/2
		glyphBox := m.iconColumn * scale
		percentW := int32(0)
		if column.Percent != "" {
			percentW = int32(m.faces.MeasureStringBold(column.Percent))
		}
		trackX := x + glyphBox + theme.MenuIconGap*scale
		trackW := x + columnW - percentW - theme.MenuIconGap*scale - trackX
		if trackW < scale {
			trackW = scale
		}
		if column.MuteIcon != 0 {
			iconFace := m.faces
			iconBase := levelBase
			if m.faces.Large != nil {
				iconFace = &render.FaceSet{Primary: m.faces.Large}
				iconAscent, iconDescent, _ := iconFace.Metrics()
				iconBase = levelTop + (levelH+int32(iconAscent)-int32(iconDescent))/2
			}
			glyphWidth := int32(iconFace.MeasureString(string(column.MuteIcon)))
			glyphColour := theme.MenuSecondaryForeground
			if hovered {
				glyphColour = theme.MenuHoverForeground
			}
			canvas.DrawString(iconFace, x+(glyphBox-glyphWidth)/2, iconBase,
				string(column.MuteIcon), withContent(glyphColour))
		}
		level := column.Level
		if level < 0 {
			level = 0
		}
		if level > 100 {
			level = 100
		}
		canvas.FillRoundRectCorners(trackX, levelY, trackW, trackHeight,
			trackRadius, trackRadius, trackRadius, trackRadius,
			withContent(theme.MenuSelectedBackground))
		if level > 0 && !column.LevelDisabled {
			fill := int32(math.Round(float64(trackW) * float64(level) / 100))
			if fill < scale {
				fill = scale
			}
			canvas.FillRoundRectCorners(trackX, levelY, fill, trackHeight,
				trackRadius, trackRadius, trackRadius, trackRadius,
				withContent(theme.MenuForeground))
		}
		if column.Percent != "" {
			canvas.DrawStringBold(m.faces, x+columnW-percentW, levelBase, column.Percent,
				withContent(theme.MenuForeground))
		}
	}
}

func (m *Menu) drawSlider(canvas *render.Canvas, item Item, card rect, top, rowHeight, rightEdge, scale int32, ascent, descent int, withContent func(color.RGBA) color.RGBA) {
	if len(item.SliderMarks) > 0 {
		m.drawMarkedSlider(canvas, item, card, top, rowHeight, scale, withContent)
		return
	}
	percentWidth := m.trailingWidth(item)
	muteX, trackX, trackWidth := sliderTrackX(m.cardWidth, percentWidth, m.iconColumn)
	baseline := top + (rowHeight+int32(ascent)-int32(descent))/2
	if item.ActionIcon != 0 {
		glyph := string(item.ActionIcon)
		iconFace := m.faces
		iconBaseline := baseline
		if m.faces.Large != nil {
			iconFace = &render.FaceSet{Primary: m.faces.Large}
			iconAscent, iconDescent, _ := iconFace.Metrics()
			iconBaseline = top + (rowHeight+int32(iconAscent)-int32(iconDescent))/2
		}
		glyphWidth := int32(iconFace.MeasureString(glyph))
		column := m.iconColumn * scale
		canvas.DrawString(iconFace, card.x+muteX*scale+(column-glyphWidth)/2, iconBaseline,
			glyph, withContent(theme.MenuSecondaryForeground))
	}
	level := item.Level
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}
	trackHeight := theme.MenuSliderTrackHeight * scale
	trackY := top + (rowHeight-trackHeight)/2
	trackColour := theme.MenuSelectedBackground
	if item.Box {
		trackColour = theme.MenuDivider
	}
	radius := theme.MenuTrackRadius * scale
	if radius > trackHeight/2 {
		radius = trackHeight / 2
	}
	canvas.FillRoundRectCorners(card.x+trackX*scale, trackY, trackWidth*scale, trackHeight,
		radius, radius, radius, radius, withContent(trackColour))
	if level > 0 {
		fillWidth := int32(math.Round(float64(trackWidth*scale) * float64(level) / 100))
		if fillWidth < scale {
			fillWidth = scale
		}
		canvas.FillRoundRectCorners(card.x+trackX*scale, trackY, fillWidth, trackHeight,
			radius, radius, radius, radius, withContent(theme.MenuForeground))
	}
	if item.Trailing != "" {
		width := int32(m.faces.MeasureStringBold(item.Trailing))
		canvas.DrawStringBold(m.faces, rightEdge-width, baseline, item.Trailing,
			withContent(theme.MenuForeground))
	}
}

// drawMarkedSlider paints the framed, marked slider used by charge limits. It
// aligns with the battery hero box and segmented rows, keeps tick labels below
// the track, and shows the live value at the frame's top-right corner.
func (m *Menu) drawMarkedSlider(canvas *render.Canvas, item Item, card rect, top, rowHeight, scale int32,
	withContent func(color.RGBA) color.RGBA) {
	inset := m.boxInsetValue() * scale
	frameX := card.x + inset
	frameY := top
	frameW := card.w - 2*inset
	frameH := rowHeight
	if frameW <= 0 || frameH <= 0 {
		return
	}
	radius := theme.MenuPanelRadiusValue() * scale
	canvas.FillAndStrokeRoundRect(frameX, frameY, frameW, frameH,
		radius, radius, radius, radius, theme.MenuBorderWidth*scale,
		withContent(theme.MenuBoxFill), withContent(theme.MenuDivider))

	trackLeft, trackWidth := markedSliderTrackX(card.w, inset, scale)
	trackX := card.x + trackLeft
	trackHeight := theme.MenuSliderTrackHeight * scale
	if trackHeight < 4*scale {
		trackHeight = 4 * scale
	}
	labelBaseline := frameY + frameH - 9*scale
	trackY := labelBaseline - 11*scale - trackHeight
	if trackY < frameY+8*scale {
		trackY = frameY + 8*scale
	}
	if trackY+trackHeight > frameY+frameH {
		trackY = frameY + frameH - trackHeight
	}

	min, max := sliderBounds(item)
	level := item.Level
	if level < min {
		level = min
	}
	if level > max {
		level = max
	}
	fraction := float64(0)
	if max > min {
		fraction = float64(level-min) / float64(max-min)
	}
	trackRadius := trackHeight / 2
	canvas.FillRoundRect(trackX, trackY, trackWidth, trackHeight,
		trackRadius, withContent(theme.MenuSelectedBackground))

	fillColour := theme.MenuForeground
	thumbColour := theme.MenuForeground
	valueColour := theme.MenuForeground
	if item.Disabled {
		fillColour = theme.MenuSecondaryForeground
		thumbColour = theme.MenuDimForeground
		valueColour = theme.MenuSecondaryForeground
	}
	fillWidth := int32(math.Round(float64(trackWidth) * fraction))
	if fillWidth > 0 {
		canvas.FillRoundRectCorners(trackX, trackY, fillWidth, trackHeight,
			trackRadius, 0, 0, trackRadius, withContent(fillColour))
	}

	labelFace := m.cardFace(m.faces.Small)
	for _, mark := range item.SliderMarks {
		if mark < min || mark > max {
			continue
		}
		markX := trackX
		if max > min {
			markX += int32(math.Round(float64(trackWidth) * float64(mark-min) / float64(max-min)))
		}
		tickColour := theme.MenuSecondaryForeground
		labelColour := theme.MenuSecondaryForeground
		if !sliderMarkAllowed(item, mark) || item.Disabled {
			tickColour = theme.MenuDimForeground
			labelColour = theme.MenuDimForeground
		}
		canvas.FillRect(markX, trackY-2*scale, scale, trackHeight+4*scale,
			withContent(tickColour))
		label := fmt.Sprintf("%d%%", mark)
		labelWidth := int32(labelFace.MeasureString(label))
		labelX := markX - labelWidth/2
		if mark == min {
			labelX = markX
		} else if mark == max {
			labelX = markX - labelWidth
		}
		if labelX < frameX+4*scale {
			labelX = frameX + 4*scale
		}
		if labelX+labelWidth > frameX+frameW-4*scale {
			labelX = frameX + frameW - 4*scale - labelWidth
		}
		canvas.DrawString(labelFace, labelX, labelBaseline, label, withContent(labelColour))
	}

	thumbX := trackX + int32(math.Round(float64(trackWidth)*fraction))
	thumbY := trackY + trackHeight/2
	canvas.FillCircle(thumbX, thumbY, 6*scale, withContent(thumbColour))

	if item.Trailing != "" {
		valueWidth := int32(labelFace.MeasureStringBold(item.Trailing))
		valueX := frameX + frameW - 10*scale - valueWidth
		valueBaseline := trackY - 5*scale
		if valueBaseline < frameY+12*scale {
			valueBaseline = frameY + 12*scale
		}
		canvas.DrawStringBold(labelFace, valueX, valueBaseline, item.Trailing,
			withContent(valueColour))
	}
}

// cardFace returns a one-face set for a card-specific size, falling back to the
// primary face when that size was not loaded.
func (m *Menu) cardFace(face *render.Face) *render.FaceSet {
	if face == nil {
		return m.faces
	}
	return &render.FaceSet{Primary: face, Fallback: m.faces.Fallback}
}

// drawTrack paints the media header: a 96 px cover top-aligned on the left and
// a title / artist / optional album column centred beside it. Missing art is a
// neutral block with a centred music glyph, so the text column never shifts.
func (m *Menu) drawTrack(canvas *render.Canvas, item Item, card rect, top, rowHeight, contentX, scale int32, ascent, descent int, withContent func(color.RGBA) color.RGBA) {
	artSize := item.ArtSize
	if artSize <= 0 {
		artSize = theme.MediaArtSize
	}
	size := artSize * scale
	if item.Art != nil {
		canvas.DrawImage(item.Art, contentX, top)
	} else {
		radius := theme.MenuPanelRadiusValue() * scale
		canvas.FillRoundRect(contentX, top, size, size, radius,
			withContent(theme.MenuArtPlaceholder))
		canvas.StrokeRoundRectCorners(contentX, top, size, size,
			radius, radius, radius, radius, theme.MenuBorderWidth*scale,
			withContent(theme.MenuDivider))
		glyph := "\uf001"
		face := m.faces
		if m.faces.Placeholder != nil {
			face = m.cardFace(m.faces.Placeholder)
		} else if m.faces.Large != nil {
			face = m.cardFace(m.faces.Large)
		}
		glyphAscent, glyphDescent, _ := face.Metrics()
		glyphWidth := int32(face.MeasureString(glyph))
		canvas.DrawString(face,
			contentX+(size-glyphWidth)/2,
			top+(size+int32(glyphAscent)-int32(glyphDescent))/2,
			glyph, withContent(theme.MenuArtGlyph))
	}

	textX := contentX + size + theme.MediaArtGap*scale
	textW := card.x + card.w - theme.MenuTextIndent*scale - textX
	if item.CornerID != "" {
		textW -= (theme.MediaPickerBox + 8) * scale
	}
	if textW <= 0 {
		return
	}
	titleFace := m.cardFace(m.faces.Title)
	smallFace := m.cardFace(m.faces.Small)
	titleAscent, titleDescent, _ := titleFace.Metrics()
	smallAscent, smallDescent, _ := smallFace.Metrics()
	lineGap := 4 * scale
	titleHeight := int32(titleAscent + titleDescent)
	smallHeight := int32(smallAscent + smallDescent)

	block := titleHeight + lineGap + int32(ascent+descent)
	album := item.Album != ""
	if album {
		block += lineGap + smallHeight
	}
	textTop := top + (size-block)/2
	if textTop < top {
		textTop = top
	}
	titleBaseline := textTop + int32(titleAscent)
	canvas.DrawString(titleFace, textX, titleBaseline,
		fitText(titleFace, item.Label, textW), withContent(theme.MenuForeground))
	artistBaseline := textTop + titleHeight + lineGap + int32(ascent)
	canvas.DrawString(m.faces, textX, artistBaseline,
		fitText(m.faces, item.Detail, textW), withContent(theme.MenuSecondaryForeground))
	if album {
		albumBaseline := artistBaseline + int32(descent) + lineGap + int32(smallAscent)
		canvas.DrawString(smallFace, textX, albumBaseline,
			fitText(smallFace, item.Album, textW), withContent(theme.MenuSecondaryForeground))
	}
	if item.CornerID != "" && item.CornerIcon != 0 {
		size := theme.MediaPickerBox * scale
		left, _ := cornerButton(m.cardWidth)
		boxX := card.x + left*scale
		hovered := false
		if state := m.drawState.Load(); state != nil {
			hovered = state.cornerHover
		}
		face := m.faces
		if m.faces.Large != nil {
			face = m.cardFace(m.faces.Large)
		}
		glyph := string(item.CornerIcon)
		glyphAscent, glyphDescent, _ := face.Metrics()
		glyphWidth := int32(face.MeasureString(glyph))
		colour := theme.MenuSecondaryForeground
		if hovered {
			colour = theme.MenuHoverForeground
		}
		canvas.DrawString(face,
			boxX+(size-glyphWidth)/2,
			top+(size+int32(glyphAscent)-int32(glyphDescent))/2,
			glyph, withContent(colour))
	}
}

// cornerButton is the top-right button's logical box inside a Track row.
func cornerButton(cardWidth int32) (left, size int32) {
	size = theme.MediaPickerBox
	return cardWidth - theme.MenuTextIndent - size, size
}

// drawProgress paints the seek row: 10 px elapsed and total times at the edges
// and a 6 px rounded track. A drag preview replaces the item's level, and a row
// without a length draws only the elapsed time and takes no clicks.
func (m *Menu) drawProgress(canvas *render.Canvas, item Item, card rect, top, contentX, contentW, rightEdge, scale int32, withContent func(color.RGBA) color.RGBA) {
	level := item.Level
	if preview := m.seekDraw.Load(); preview != nil && preview.id == item.ID {
		level = preview.percent
	}
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}

	timeFace := m.cardFace(m.faces.Tiny)
	timeAscent, timeDescent, _ := timeFace.Metrics()
	captionTop := top + 12*scale
	baseline := captionTop + int32(timeAscent)
	if item.Trailing != "" {
		canvas.DrawString(timeFace, contentX, baseline, item.Trailing,
			withContent(theme.MenuSecondaryForeground))
	}
	if item.ProgressTotal != "" {
		width := int32(timeFace.MeasureString(item.ProgressTotal))
		canvas.DrawString(timeFace, rightEdge-width, baseline, item.ProgressTotal,
			withContent(theme.MenuSecondaryForeground))
	}
	if !item.Seekable {
		return
	}
	trackHeight := theme.MediaProgressTrackHeight * scale
	trackY := baseline + int32(timeDescent) + 3*scale
	radius := theme.MenuTrackRadius * scale
	if radius > trackHeight/2 {
		radius = trackHeight / 2
	}
	canvas.FillRoundRect(contentX, trackY, contentW, trackHeight, radius,
		withContent(theme.MenuDivider))
	if level > 0 {
		fillWidth := int32(math.Round(float64(contentW) * float64(level) / 100))
		if fillWidth < scale {
			fillWidth = scale
		}
		canvas.FillRoundRect(contentX, trackY, fillWidth, trackHeight, radius,
			withContent(theme.MenuForeground))
	}
}

// meterTrackGap is the clear band under a Meter row's track, and the same
// distance between the track and its last text line is left above it by the
// row height table.
const meterTrackGap int32 = 4

// drawMeter paints the read-only metric block: a 12 px label, the 13 px
// semibold percent on the same line, an 11 px reset line under the label and a
// 6 px track along the bottom. The row never takes a hover fill.
func (m *Menu) drawMeter(canvas *render.Canvas, item Item, top, rowHeight, contentX, contentW, rightEdge, scale int32, ascent, descent int, withContent func(color.RGBA) color.RGBA) {
	trackHeight := theme.MeterTrackHeight * scale
	textArea := rowHeight - meterTrackGap*scale - trackHeight

	numberColour := theme.MenuForeground
	detailColour := theme.MenuSecondaryForeground
	fillColour := theme.MenuForeground
	if item.DetailCritical {
		numberColour = theme.MenuMeterCriticalText
		detailColour = theme.MenuMeterCriticalText
		fillColour = theme.MenuMeterCriticalFill
	} else if item.DetailWarning {
		numberColour = theme.MenuMeterWarningText
		fillColour = theme.MenuMeterWarningFill
	}

	smallFace := m.cardFace(m.faces.Small)
	titleFace := m.cardFace(m.faces.Title)
	if item.Detail == "" {
		// The AI metric block is one Noctalia-style line: the label on the
		// left, the bare reset countdown before the right-edge percent, then
		// an 8 px gap and the 6 px track.
		lineHeight := textArea - 8*scale
		if lineHeight < 0 {
			lineHeight = 0
		}
		labelBaseline := top + (lineHeight+int32(ascent)-int32(descent))/2
		titleAscent, titleDescent, _ := titleFace.Metrics()
		percentBaseline := top + (lineHeight+int32(titleAscent)-int32(titleDescent))/2
		smallAscent, smallDescent, _ := smallFace.Metrics()
		detailBaseline := top + (lineHeight+int32(smallAscent)-int32(smallDescent))/2

		layout := m.meterInlineLayout(item, smallFace, titleFace, contentX, contentW, rightEdge, scale)
		if item.Trailing != "" {
			canvas.DrawString(titleFace, layout.percentX, percentBaseline, item.Trailing,
				withContent(numberColour))
		}
		if item.TrailingDetail != "" {
			canvas.DrawString(smallFace, layout.detailX, detailBaseline,
				item.TrailingDetail, withContent(theme.MenuSecondaryForeground))
		}
		canvas.DrawString(m.faces, contentX, labelBaseline,
			fitText(m.faces, item.Label, layout.labelWidth), withContent(theme.MenuPressForeground))
	} else {
		labelArea := int32(26 * scale)
		labelBaseline := top + (labelArea+int32(ascent)-int32(descent))/2
		percentWidth := int32(0)
		if item.Trailing != "" {
			percentWidth = int32(titleFace.MeasureString(item.Trailing))
			canvas.DrawString(titleFace, rightEdge-percentWidth, labelBaseline, item.Trailing,
				withContent(numberColour))
		}
		labelWidth := contentW
		if percentWidth > 0 {
			labelWidth = contentW - percentWidth - 8*scale
		}
		canvas.DrawStringBold(m.faces, contentX, labelBaseline,
			fitText(m.faces, item.Label, labelWidth), withContent(theme.MenuForeground))
		detailBaseline := top + labelArea + (textArea-labelArea+int32(ascent)-int32(descent))/2
		canvas.DrawStringBold(m.faces, contentX, detailBaseline,
			fitText(m.faces, item.Detail, contentW), withContent(detailColour))
	}

	level := item.Level
	if level < 0 {
		level = 0
	}
	if level > 100 {
		level = 100
	}
	trackY := top + textArea
	radius := theme.MenuTrackRadius * scale
	if radius > trackHeight/2 {
		radius = trackHeight / 2
	}
	if len(item.MeterSegments) > 0 && !item.DetailWarning && !item.DetailCritical {
		// A segmented storage meter paints its slices and only the uncovered
		// gaps, so no pixel is faded twice at partial content opacity.
		drawMeterSegments(canvas, item.MeterSegments, contentX, trackY, contentW,
			trackHeight, radius, scale, withContent)
		return
	}
	canvas.FillRoundRectCorners(contentX, trackY, contentW, trackHeight,
		radius, radius, radius, radius, withContent(theme.MenuMeterTrack))
	if level > 0 {
		fillWidth := int32(math.Round(float64(contentW) * float64(level) / 100))
		if fillWidth < scale {
			fillWidth = scale
		}
		canvas.FillRoundRectCorners(contentX, trackY, fillWidth, trackHeight,
			radius, radius, radius, radius, withContent(fillColour))
	}
}

// coreBarColumns buckets a high-core-count strip into at most 32 columns. Each
// bucket keeps its busiest core, so one pegged thread on a 64-core workstation
// still paints a full-height bar instead of disappearing into an average.
func coreBarColumns(cores []int) []int {
	const maxColumns = 32
	if len(cores) <= maxColumns {
		return cores
	}
	columns := make([]int, maxColumns)
	for i, level := range cores {
		bucket := i * maxColumns / len(cores)
		if bucket >= maxColumns {
			bucket = maxColumns - 1
		}
		if level > columns[bucket] {
			columns[bucket] = level
		}
	}
	return columns
}

// drawCoreBars paints the CPU card's per-core strip: one crisp vertical column
// per core, evenly spaced across the text width, with a dark unfilled track and
// a bottom-up fill in the foreground, warning and critical tones.
func (m *Menu) drawCoreBars(canvas *render.Canvas, item Item, top, rowHeight, contentX, contentW, scale int32, withContent func(color.RGBA) color.RGBA) {
	columns := coreBarColumns(item.CoreBars)
	if len(columns) == 0 || contentW <= 0 {
		return
	}
	barHeight := theme.MenuCoreBarHeight * scale
	if barHeight > rowHeight {
		barHeight = rowHeight
	}
	barTop := top + (rowHeight-barHeight)/2
	gap := theme.MenuCoreBarGap * scale
	trackColour := withContent(theme.MenuMeterTrack)
	count := int32(len(columns))
	for i, raw := range columns {
		x0 := contentX + int32(i)*contentW/count
		x1 := contentX + int32(i+1)*contentW/count
		width := x1 - x0 - gap
		if width < scale {
			width = scale
		}

		level := raw
		if level < 0 {
			level = 0
		}
		if level > 100 {
			level = 100
		}
		fillHeight := int32(0)
		if level > 0 {
			fillHeight = int32(math.Round(float64(barHeight) * float64(level) / 100))
			if fillHeight < scale {
				fillHeight = scale
			}
			if fillHeight > barHeight {
				fillHeight = barHeight
			}
		}
		fillTop := barTop + barHeight - fillHeight

		// Track and fill are disjoint rectangles so a partially faded card
		// composites each pixel exactly once instead of stacking the fill over
		// the track and darkening the whole bar.
		if fillTop > barTop {
			canvas.FillRect(x0, barTop, width, fillTop-barTop, trackColour)
		}
		if fillHeight > 0 {
			fillColour := theme.MenuForeground
			if level >= 92 {
				fillColour = theme.MenuMeterCriticalFill
			} else if level >= 75 {
				fillColour = theme.MenuMeterWarningFill
			}
			canvas.FillRect(x0, fillTop, width, fillHeight, withContent(fillColour))
		}
	}
}

// drawMeterSegments paints a segmented meter as disjoint pixels: coloured
// slices clipped to the track's capsule geometry, and the neutral track only in
// the gaps between slices and the free space after them. Because every pixel is
// painted once, a partially faded row blends the slice colour directly instead
// of fading it over an already-faded track.
func drawMeterSegments(canvas *render.Canvas, segments []MeterSegment, x, y, width, height, radius, scale int32, withContent func(color.RGBA) color.RGBA) {
	if width <= 0 || height <= 0 {
		return
	}
	paintTrack := func(clipX, clipW int32) {
		if clipW <= 0 {
			return
		}
		canvas.FillRoundRectSegment(x, y, width, height,
			radius, radius, radius, radius,
			clipX, y, clipW, height, withContent(theme.MenuMeterTrack))
	}

	// Normalize by the largest finite slice first. Even two 1e307 shares then
	// become weights 1 and 1, so neither the weight sum nor a width product can
	// overflow float64 or round into a bogus int32.
	maxPercent := 0.0
	for _, segment := range segments {
		if meterSegmentPercent(segment.Percent) && segment.Percent > maxPercent {
			maxPercent = segment.Percent
		}
	}
	type meterSlice struct {
		left  int32
		right int32
		color color.RGBA
	}
	slices := make([]meterSlice, 0, len(segments))
	if maxPercent > 0 {
		weights := make([]float64, 0, len(segments))
		colours := make([]color.RGBA, 0, len(segments))
		totalWeight := 0.0
		for _, segment := range segments {
			if !meterSegmentPercent(segment.Percent) {
				continue
			}
			weight := segment.Percent / maxPercent
			weights = append(weights, weight)
			colours = append(colours, segment.Color)
			totalWeight += weight
		}
		if totalWeight > 0 {
			filledFraction := 1.0
			if maxPercent < 100 {
				// Below 100 the product stays far from overflow, and the
				// clamp covers slices whose sum exceeds the whole track.
				filledFraction = maxPercent * totalWeight / 100
				if filledFraction > 1 {
					filledFraction = 1
				}
			}
			filledWidth := int32(math.Round(float64(width) * filledFraction))
			if filledWidth > width {
				filledWidth = width
			}
			if filledWidth > 0 {
				edges := make([]int32, 1, len(weights)+1)
				edges[0] = x
				cumulative := 0.0
				for _, weight := range weights {
					cumulative += weight
					edges = append(edges, x+int32(math.Round(float64(filledWidth)*cumulative/totalWeight)))
				}
				edges[len(edges)-1] = x + filledWidth

				// A hairline gap only earns its place between two slices wide
				// enough to survive it without turning into slivers.
				const minGapSlice int32 = 3
				minSlice := scale
				if minSlice < 1 {
					minSlice = 1
				}
				widths := make([]int32, len(weights))
				for index := range weights {
					widths[index] = edges[index+1] - edges[index]
				}
				// Guarantee every positive slice at least minSlice non-overlapping
				// pixels inside filledWidth by borrowing from the widest slices.
				if filledWidth >= int32(len(widths))*minSlice {
					var deficit int32
					for index := range widths {
						if widths[index] < minSlice {
							deficit += minSlice - widths[index]
							widths[index] = minSlice
						}
					}
					for deficit > 0 {
						widest := -1
						for index, w := range widths {
							if w > minSlice && (widest < 0 || w > widths[widest]) {
								widest = index
							}
						}
						if widest < 0 {
							break
						}
						take := widths[widest] - minSlice
						if take > deficit {
							take = deficit
						}
						widths[widest] -= take
						deficit -= take
					}
					cursorX := x
					edges[0] = cursorX
					for index, w := range widths {
						cursorX += w
						edges[index+1] = cursorX
					}
				}
				for index, colour := range colours {
					left, right := edges[index], edges[index+1]
					sliceWidth := right - left
					if sliceWidth <= 0 {
						continue
					}
					if index+1 < len(weights) {
						nextWidth := edges[index+2] - edges[index+1]
						if sliceWidth >= minGapSlice*scale && nextWidth >= minGapSlice*scale && sliceWidth > scale {
							right -= scale
						}
					}
					if right > left {
						slices = append(slices, meterSlice{left: left, right: right, color: colour})
					}
				}
			}
		}
	}

	if len(slices) == 0 {
		paintTrack(x, width)
		return
	}
	cursor := x
	for _, slice := range slices {
		if slice.left > cursor {
			paintTrack(cursor, slice.left-cursor)
		}
		if slice.right > cursor {
			cursor = slice.right
		}
	}
	if cursor < x+width {
		paintTrack(cursor, x+width-cursor)
	}
	for _, slice := range slices {
		canvas.FillRoundRectSegment(x, y, width, height,
			radius, radius, radius, radius,
			slice.left, y, slice.right-slice.left, height, withContent(slice.color))
	}
}

// meterSegmentPercent reports whether a slice share is usable: a finite value
// greater than zero. Negative, NaN and infinite shares are dropped rather than
// poisoning the normalization.
func meterSegmentPercent(value float64) bool {
	return value > 0 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

// meterInlineLayout places the compact meter's right-hand cluster. The
// countdown text sits 8 px left of the percent and the label takes the space
// that remains.
type meterInlineLayout struct {
	percentX     int32
	percentWidth int32
	detailX      int32
	detailWidth  int32
	labelWidth   int32
}

func (m *Menu) meterInlineLayout(item Item, smallFace, titleFace *render.FaceSet, contentX, contentW, rightEdge, scale int32) meterInlineLayout {
	var layout meterInlineLayout
	if item.Trailing != "" {
		layout.percentWidth = int32(titleFace.MeasureString(item.Trailing))
		layout.percentX = rightEdge - layout.percentWidth
	}
	right := rightEdge
	if layout.percentWidth > 0 {
		right = layout.percentX - 8*scale
	}
	if item.TrailingDetail != "" {
		layout.detailWidth = int32(smallFace.MeasureString(item.TrailingDetail))
		layout.detailX = right - layout.detailWidth
		right = layout.detailX
	}
	labelRight := right
	if item.TrailingDetail != "" {
		labelRight -= 8 * scale
	}
	layout.labelWidth = labelRight - contentX
	if layout.labelWidth < 0 {
		layout.labelWidth = 0
	}
	if layout.labelWidth > contentW {
		layout.labelWidth = contentW
	}
	return layout
}

// drawFooter paints a 28 px footer line: a 12 px regular label on the left and
// the action glyph in its own 28 px box on the right. Hover brightens the glyph
// without a fill. While FooterSpin is set, the shared rotating ring replaces the
// glyph.
func (m *Menu) drawFooter(canvas *render.Canvas, item Item, top, rowHeight, contentX, _ int32, scale int32, withContent func(color.RGBA) color.RGBA) {
	labelFace := m.faces
	labelAscent, labelDescent, _ := labelFace.Metrics()
	baseline := top + (rowHeight+int32(labelAscent)-int32(labelDescent))/2
	buttonLeft, buttonSize := m.footerActionBox()
	indent := m.textIndentValue()
	labelWidth := buttonLeft*scale - indent*scale - 8*scale
	canvas.DrawString(labelFace, contentX, baseline,
		fitTextMiddle(labelFace, item.Label, labelWidth), withContent(theme.MenuPressForeground))

	if item.ActionIcon == 0 {
		return
	}
	buttonPixels := buttonSize * scale
	buttonX := contentX + (buttonLeft-indent)*scale
	if item.FooterSpin && m.spinOn.Load() {
		drawSpinRing(canvas,
			float64(buttonX)+float64(buttonPixels)/2,
			float64(top)+float64(rowHeight)/2,
			float64(scale),
			math.Float64frombits(m.spinAngle.Load()),
			withContent(theme.MenuSecondaryForeground))
		return
	}
	hovered := false
	if state := m.drawState.Load(); state != nil {
		hovered = state.actionHover && state.actionHoverID == item.ActionID
	}
	iconFace := m.faces
	if m.faces.Action != nil {
		iconFace = &render.FaceSet{Primary: m.faces.Action, Fallback: m.faces.Fallback}
	}
	iconAscent, iconDescent, _ := iconFace.Metrics()
	iconBaseline := top + (rowHeight+int32(iconAscent)-int32(iconDescent))/2
	glyph := string(item.ActionIcon)
	glyphWidth := int32(iconFace.MeasureString(glyph))
	colour := theme.MenuSecondaryForeground
	if hovered {
		colour = theme.MenuHoverForeground
	}
	canvas.DrawString(iconFace, buttonX+(buttonPixels-glyphWidth)/2, iconBaseline, glyph, withContent(colour))
}

// footerActionBox is the footer's 28 px action box relative to the card's left
// edge, aligned to the card's text indent. Drawing and hit testing use it.
func (m *Menu) footerActionBox() (left, size int32) {
	size = 28
	return m.cardWidth - m.textIndentValue() - size, size
}

// drawTransport paints the centred cluster: three 32 px boxes, previous and
// next in the secondary colour and play/pause in the primary one. Hover
// brightens the glyph only and press dims it; no box ever fills.
func (m *Menu) drawTransport(canvas *render.Canvas, item Item, card rect, top, scale int32, withContent func(color.RGBA) color.RGBA) {
	state := m.drawState.Load()
	hover, press := int32(-1), int32(-1)
	if state != nil {
		hover, press = state.transportHover, state.transportPress
	}
	glyphs := []rune{item.PreviousIcon, item.PlayPauseIcon, item.NextIcon}
	left, box, gap := transportCluster(m.cardWidth)
	boxSize := box * scale
	boxTop := top + 12*scale
	face := m.faces
	if m.faces.Large != nil {
		face = m.cardFace(m.faces.Large)
	}
	glyphAscent, glyphDescent, _ := face.Metrics()
	for index, glyph := range glyphs {
		if glyph == 0 {
			continue
		}
		boxX := card.x + (left+int32(index)*(box+gap))*scale
		colour := theme.MenuSecondaryForeground
		if index == 1 {
			colour = theme.MenuForeground
		}
		switch {
		case int32(index) == press:
			colour = theme.MenuPressForeground
		case int32(index) == hover:
			colour = theme.MenuHoverForeground
		}
		text := string(glyph)
		width := int32(face.MeasureString(text))
		canvas.DrawString(face,
			boxX+(boxSize-width)/2,
			boxTop+(boxSize+int32(glyphAscent)-int32(glyphDescent))/2,
			text, withContent(colour))
	}
}

// transportCluster is the centred three-box cluster: 32 px boxes with 22 px
// gaps, never wider than the card.
func transportCluster(cardWidth int32) (left, box, gap int32) {
	box, gap = theme.MediaTransportBox, theme.MediaTransportGap
	total := 3*box + 2*gap
	if total > theme.MediaTransportClusterCap {
		gap = (theme.MediaTransportClusterCap - 3*box) / 2
		total = 3*box + 2*gap
	}
	return (cardWidth - total) / 2, box, gap
}

// drawPrompt paints the focused password prompt: network name, lock, masked
// field and actions. The list is not drawn while it is open.
func (m *Menu) drawPrompt(canvas *render.Canvas, prompt *promptDraw, card rect, contentX, contentW, rightEdge, top, scale int32, ascent, descent int, withContent func(color.RGBA) color.RGBA) {
	if prompt == nil {
		return
	}
	canvas.DrawStringBold(m.faces, contentX, top+14*scale+int32(ascent), fitText(m.faces, prompt.title, contentW), withContent(theme.MenuForeground))
	fieldTop := top + 44*scale
	fieldHeight := 36 * scale
	canvas.FillRect(contentX, fieldTop, contentW, fieldHeight, withContent(theme.MenuDivider))
	canvas.FillRect(contentX+scale, fieldTop+scale, contentW-2*scale, fieldHeight-2*scale, withContent(theme.BarBackground))
	lockX := contentX + 10*scale
	fieldBaseline := fieldTop + (fieldHeight+int32(ascent)-int32(descent))/2
	canvas.DrawString(m.faces, lockX, fieldBaseline, "\uf023", withContent(theme.MenuSecondaryForeground))
	bulletX := lockX + int32(m.faces.MeasureString("\uf023")) + 8*scale
	fieldText := prompt.masked
	if prompt.unmasked || prompt.revealed {
		fieldText = prompt.plain
	}
	textWidth := contentW - 64*scale
	if textWidth < 20*scale {
		textWidth = 20 * scale
	}
	canvas.DrawStringBold(m.faces, bulletX, fieldBaseline, fitText(m.faces, fieldText, textWidth), withContent(theme.MenuForeground))
	cursorX := bulletX + int32(m.faces.MeasureStringBold(fitText(m.faces, fieldText, textWidth))) + scale
	canvas.FillRect(cursorX, fieldBaseline-10*scale, scale, 14*scale, withContent(theme.MenuForeground))
	eye := "\uf06e"
	if prompt.revealed {
		eye = "\uf070"
	}
	eyeSize := 16 * scale
	eyeX := contentX + contentW - 24*scale
	eyeY := fieldTop + (fieldHeight-eyeSize)/2
	eyeBase := eyeY + eyeSize - 3*scale
	if !prompt.unmasked {
		if m.faces.Large != nil {
			large := &render.FaceSet{Primary: m.faces.Large}
			eyeWidth := int32(large.MeasureString(eye))
			canvas.DrawString(large, eyeX+(24*scale-eyeWidth)/2, eyeBase, eye, withContent(theme.MenuSecondaryForeground))
		} else {
			canvas.DrawString(m.faces, eyeX, eyeBase, eye, withContent(theme.MenuSecondaryForeground))
		}
	}
	if prompt.error != "" {
		canvas.DrawStringBold(m.faces, contentX, fieldTop+fieldHeight+12*scale+int32(ascent), fitText(m.faces, prompt.error, contentW), withContent(theme.MenuCriticalForeground))
	}
	if prompt.connecting {
		label := "connecting…"
		width := int32(m.faces.MeasureStringBold(label))
		canvas.DrawStringBold(m.faces, rightEdge-width, fieldTop+fieldHeight+18*scale, label, withContent(theme.MenuSecondaryForeground))
		return
	}
	actionBaseline := fieldTop + fieldHeight + 12*scale + int32(ascent)
	if prompt.error != "" {
		actionBaseline += theme.MenuPromptErrorExtra * scale
	}
	connect := prompt.action
	if connect == "" {
		connect = "connect"
	}
	connectWidth := int32(m.faces.MeasureStringBold(connect))
	connectX := rightEdge - connectWidth
	canvas.DrawStringBold(m.faces, connectX, actionBaseline, connect, withContent(theme.MenuForeground))
	cancel := "cancel"
	cancelWidth := int32(m.faces.MeasureStringBold(cancel))
	cancelX := connectX - 20*scale - cancelWidth
	canvas.DrawStringBold(m.faces, cancelX, actionBaseline, cancel, withContent(theme.MenuSecondaryForeground))
}

// drawConfirm paints the compact confirmation: one question line and a
// cancel/confirm pair, right-aligned like the prompt actions.
func (m *Menu) drawConfirm(canvas *render.Canvas, confirmation *confirmDraw, contentX, contentW, rightEdge, top, scale int32, withConfirm func(color.RGBA) color.RGBA) {
	if confirmation == nil {
		return
	}
	ascent, descent, _ := m.faces.Metrics()
	questionTop := top + confirmPadding*scale
	questionBaseline := questionTop + (confirmQuestionRow*scale+int32(ascent)-int32(descent))/2
	canvas.DrawStringBold(m.faces, contentX, questionBaseline,
		fitText(m.faces, confirmation.question, contentW), withConfirm(theme.MenuForeground))
	actionTop := questionTop + (confirmQuestionRow+confirmGap)*scale
	if confirmation.detail != "" {
		detailBaseline := questionTop + confirmQuestionRow*scale +
			(confirmDetailRow*scale+int32(ascent)-int32(descent))/2
		canvas.DrawStringBold(m.faces, contentX, detailBaseline,
			fitText(m.faces, confirmation.detail, contentW), withConfirm(theme.MenuSecondaryForeground))
		actionTop += confirmDetailRow * scale
	}
	actionBaseline := actionTop + (confirmActionRow*scale+int32(ascent)-int32(descent))/2
	label := confirmation.label
	labelWidth := int32(m.faces.MeasureStringBold(label))
	canvas.DrawStringBold(m.faces, rightEdge-labelWidth, actionBaseline, label,
		withConfirm(theme.MenuForeground))
	if confirmation.single {
		return
	}
	cancel := "cancel"
	cancelWidth := int32(m.faces.MeasureStringBold(cancel))
	canvas.DrawStringBold(m.faces, rightEdge-labelWidth-theme.MenuActionGap*3*scale-cancelWidth,
		actionBaseline, cancel, withConfirm(theme.MenuSecondaryForeground))
}

// drawInput paints the inline text field: a frosted box with the shared
// hairline, the placeholder in the dim tone, the typed value in the primary
// tone, a quiet cursor bar and a trailing return glyph. An error hint replaces
// the glyph in the warning tone.
func (m *Menu) drawInput(canvas *render.Canvas, item Item, card rect, top, rowHeight, scale int32, withContent func(color.RGBA) color.RGBA) {
	inset := m.boxInsetValue() * scale
	border := theme.MenuBorderWidth * scale
	if border < 1 {
		border = 1
	}
	boxX := card.x + inset
	boxW := card.w - 2*inset
	if boxW <= 2*border {
		return
	}
	radius := theme.MenuPanelRadiusValue() * scale
	canvas.FillAndStrokeRoundRect(boxX, top, boxW, rowHeight,
		radius, radius, radius, radius, border,
		withContent(theme.MenuBoxFill), withContent(theme.MenuDivider))

	textInset := 10 * scale
	textX := boxX + border + textInset
	right := boxX + boxW - border - textInset
	if right <= textX {
		return
	}
	ascent, descent, _ := m.faces.Metrics()
	baseline := top + (rowHeight+int32(ascent)-int32(descent))/2

	small := m.cardFace(m.faces.Small)
	smallAscent, smallDescent, _ := small.Metrics()
	smallBaseline := top + (rowHeight+int32(smallAscent)-int32(smallDescent))/2

	const returnGlyph = "\u21b5"
	trailing := returnGlyph
	trailingColor := theme.MenuDimForeground
	if item.InputError != "" {
		trailing = item.InputError
		trailingColor = theme.WarningForeground
	}
	trailingWidth := int32(small.MeasureString(trailing))
	maxTrailing := (right - textX) / 2
	if item.InputValue == "" && item.InputError != "" {
		maxTrailing = right - textX
	}
	if trailingWidth > maxTrailing && maxTrailing > 0 {
		trailing = fitText(small, trailing, maxTrailing)
		trailingWidth = int32(small.MeasureString(trailing))
	}
	trailingX := right - trailingWidth
	if trailingX < textX {
		trailingX = textX
	}
	textRight := trailingX - 8*scale
	if textRight < textX {
		textRight = textX
	}

	if textRight > textX {
		if item.InputValue == "" {
			if item.InputPlaceholder != "" {
				canvas.DrawString(m.faces, textX, baseline,
					fitText(m.faces, item.InputPlaceholder, textRight-textX),
					withContent(theme.MenuDimForeground))
			}
		} else {
			fitted := fitText(m.faces, item.InputValue, textRight-textX)
			canvas.DrawString(m.faces, textX, baseline,
				fitted,
				withContent(theme.MenuForeground))
			cursorX := textX + int32(m.faces.MeasureString(fitted)) + 2*scale
			if cursorX+scale <= textRight {
				cursorHeight := rowHeight - 16*scale
				if cursorHeight < 2*scale {
					cursorHeight = 2 * scale
				}
				canvas.FillRect(cursorX, top+(rowHeight-cursorHeight)/2, scale, cursorHeight,
					withContent(theme.MenuSecondaryForeground))
			}
		}
	}

	canvas.DrawString(small, trailingX, smallBaseline,
		fitText(small, trailing, right-trailingX),
		withContent(trailingColor))
}

// drawPromptRow paints the inline password field directly under its network
// row. The rest of the list stays visible.
func (m *Menu) drawPromptRow(canvas *render.Canvas, prompt *promptDraw, top, rowHeight, contentX, contentW, rightEdge, scale int32, ascent, descent int, withContent func(color.RGBA) color.RGBA) {
	if prompt == nil {
		return
	}
	indent := 18 * scale
	canvas.FillRect(contentX, top, 2*scale, rowHeight, withContent(theme.MenuDivider))
	if rowHeight < 16*scale {
		return
	}
	lockX := contentX + indent - 10*scale
	lockBaseline := top + (rowHeight+int32(ascent)-int32(descent))/2
	canvas.DrawString(m.faces, lockX, lockBaseline, "\uf023", withContent(theme.MenuSecondaryForeground))

	fieldTop := top + 5*scale
	fieldHeight := 26 * scale
	if fieldHeight > rowHeight-8*scale {
		fieldHeight = rowHeight - 8*scale
	}
	if fieldHeight < 8*scale {
		return
	}
	actionsWidth := 140 * scale
	fieldX := contentX + indent
	fieldWidth := contentW - indent - actionsWidth
	if fieldWidth < 40*scale {
		fieldWidth = 40 * scale
	}
	canvas.FillRect(fieldX, fieldTop, fieldWidth, fieldHeight, withContent(theme.MenuDivider))
	canvas.FillRect(fieldX+scale, fieldTop+scale, fieldWidth-2*scale, fieldHeight-2*scale, withContent(theme.BarBackground))

	fieldBaseline := fieldTop + (fieldHeight+int32(ascent)-int32(descent))/2
	bulletX := fieldX + 10*scale
	canvas.DrawStringBold(m.faces, bulletX, fieldBaseline, prompt.masked, withContent(theme.MenuForeground))
	cursorX := bulletX + int32(m.faces.MeasureStringBold(prompt.masked)) + scale
	canvas.FillRect(cursorX, fieldBaseline-10*scale, scale, 14*scale, withContent(theme.MenuForeground))

	if rowHeight < 30*scale {
		return
	}
	actionBaseline := fieldTop + (fieldHeight+int32(ascent)-int32(descent))/2
	connect := "connect"
	connectWidth := int32(m.faces.MeasureStringBold(connect))
	connectX := rightEdge - connectWidth
	canvas.DrawStringBold(m.faces, connectX, actionBaseline, connect, withContent(theme.MenuForeground))
	cancel := "cancel"
	cancelWidth := int32(m.faces.MeasureStringBold(cancel))
	cancelX := connectX - 16*scale - cancelWidth
	canvas.DrawStringBold(m.faces, cancelX, actionBaseline, cancel, withContent(theme.MenuSecondaryForeground))

	if prompt.error != "" {
		errorBaseline := top + 43*scale
		canvas.DrawStringBold(m.faces, fieldX, errorBaseline, fitText(m.faces, prompt.error, fieldWidth), withContent(theme.MenuCriticalForeground))
	}
}

// fitText ellipsises a label to the available width so it never collides with
// a right-aligned trailing value.
func fitText(faces *render.FaceSet, text string, maxWidth int32) string {
	if maxWidth <= 0 {
		return ""
	}
	return render.Ellipsize(func(r rune) int32 {
		return int32(faces.MeasureStringBold(string(r)))
	}, text, maxWidth)
}

// fitTextMiddle keeps the start and end of a long device name, so "Ryzen HD
// Audio Controller Analog Stereo" still reads as both its family and its kind.
func fitTextMiddle(faces *render.FaceSet, text string, maxWidth int32) string {
	return fitTextMiddleBy(faces.MeasureStringBold, text, maxWidth)
}

func fitTextMiddleBy(measure func(string) int, text string, maxWidth int32) string {
	if maxWidth <= 0 {
		return ""
	}
	return render.EllipsizeMiddle(func(r rune) int32 {
		return int32(measure(string(r)))
	}, text, maxWidth)
}

func (m *Menu) handleClick(x, y int32, button uint32, pressID uint64) {
	m.mu.Lock()
	if m.open && m.prompt != nil && !m.promptContainsLocked(x, y) {
		m.mu.Unlock()
		m.Close()
		return
	}
	if m.open && m.confirm != nil && !m.confirmContainsLocked(x, y) {
		m.mu.Unlock()
		m.Close()
		return
	}
	if m.open && m.layout != nil && button == wl.BtnRight {
		m.mu.Unlock()
		m.Close()
		return
	}
	if m.open && m.wallpaper != nil && button == wl.BtnRight {
		m.mu.Unlock()
		m.Close()
		return
	}
	m.mu.Unlock()
	if button != wl.BtnLeft {
		return
	}
	m.mu.Lock()
	if !m.open {
		m.mu.Unlock()
		return
	}
	// A fresh press means any previous drag ended, even if its release was
	// swallowed by a surface the pointer left.
	m.levelDrag = false
	m.seekDrag = false
	m.seekDraw.Store(nil)
	m.seekHold = false
	m.transportPress = -1
	m.transportID = ""
	m.segmentPressRow = 0
	m.segmentPress = 0
	m.segmentPressID = ""
	if m.prompt != nil {
		action := m.promptActionAtLocked(x, y)
		var submit func(string)
		var submitValue string
		var onCancel func()
		switch action {
		case "prompt:cancel":
			onCancel = m.prompt.onCancel
			m.prompt.onCancel = nil
			m.cancelPromptLocked()
		case "prompt:connect":
			submit, submitValue = m.submitPromptLocked()
		case "prompt:reveal":
			m.prompt.revealed = !m.prompt.revealed
			m.publishDrawStateLocked()
			if m.popup != nil {
				m.popup.Invalidate()
			}
		}
		m.mu.Unlock()
		if onCancel != nil {
			onCancel()
		}
		if submit != nil {
			submit(submitValue)
		}
		return
	}
	if m.confirm != nil {
		action := m.confirmActionAtLocked(x, y)
		var onYes, onNo func()
		switch action {
		case "confirm:cancel":
			onNo = m.takeConfirmCancelLocked()
		case "confirm:yes":
			onYes = m.confirm.onYes
			m.confirm.onNo = nil
			m.cancelConfirmLocked()
		}
		m.mu.Unlock()
		if onNo != nil {
			onNo()
		}
		if onYes != nil {
			onYes()
		}
		return
	}
	if m.calendar != nil {
		delta, chevron := m.calendarActionAtLocked(x, y)
		callback := m.calendar.onMonth
		m.mu.Unlock()
		if chevron && callback != nil {
			callback(delta)
		}
		return
	}
	if m.wallpaper != nil {
		apply, path, needs, visible := m.wallpaperPressLocked(x, y, button)
		m.mu.Unlock()
		if visible != nil && len(needs) > 0 {
			visible(needs)
		}
		if apply != nil {
			apply(path)
		}
		return
	}
	if m.layout != nil {
		m.layoutPressLocked(x, y, button, pressID)
		return
	}
	if hit, ok := m.splitAtLocked(x, y); ok {
		switch hit.zone {
		case splitZoneName, splitZoneMute:
			id := hit.column.PickerID
			if hit.zone == splitZoneMute {
				if hit.column.LevelDisabled {
					m.mu.Unlock()
					return
				}
				id = hit.column.MuteID
			} else if hit.column.Disabled {
				m.mu.Unlock()
				return
			}
			handler := m.onSelect
			m.mu.Unlock()
			if handler != nil && id != "" {
				handler(Item{ID: id, KeepOpen: true})
			}
			return
		case splitZoneTrack:
			if hit.column.LevelDisabled {
				m.mu.Unlock()
				return
			}
			percent := hit.percent
			m.setSplitLevelLocked(hit.index, hit.side, percent)
			m.levelDrag = true
			m.splitDrag = true
			m.splitRow = hit.index
			m.splitSide = hit.side
			m.splitLevelID = hit.column.LevelID
			id, handler := hit.column.LevelID, m.onLevel
			m.mu.Unlock()
			if handler != nil {
				handler(id, percent)
			}
			return
		}
		m.mu.Unlock()
		return
	}
	if row, index, segment, hit := m.segmentAtLocked(x, y); hit {
		m.segmentPressRow = row + 1
		m.segmentPress = int32(index + 1)
		m.segmentPressID = segment.ID
		m.segmentHoverRow = row + 1
		m.segmentHover = int32(index + 1)
		m.publishDrawStateLocked()
		if m.popup != nil {
			m.popup.Invalidate()
		}
		m.mu.Unlock()
		return
	}
	item, ok := m.itemAtLocked(x, y)
	if ok && (item.ID == "prompt:connect" || item.ID == "prompt:cancel") {
		var submit func(string)
		var submitValue string
		switch item.ID {
		case "prompt:connect":
			submit, submitValue = m.submitPromptLocked()
		case "prompt:cancel":
			m.cancelPromptLocked()
		}
		m.mu.Unlock()
		if submit != nil {
			submit(submitValue)
		}
		return
	}
	deleteHandler := m.onDelete
	m.mu.Unlock()
	if !ok || item.Disabled || item.Static {
		return
	}
	if item.Delete {
		if deleteHandler != nil {
			deleteHandler(item.ID)
		}
		return
	}
	if item.Transport {
		// The action fires on release so the press colour is visible and a
		// drag off the box can still cancel.
		m.mu.Lock()
		m.transportPress = int32(item.Level)
		m.transportID = item.ID
		m.publishDrawStateLocked()
		if m.popup != nil {
			m.popup.Invalidate()
		}
		m.mu.Unlock()
		return
	}
	if item.Progress {
		m.mu.Lock()
		row := progressRowIndexByID(m.items, item.ID)
		if row < 0 {
			m.mu.Unlock()
			return
		}
		m.seekDrag = true
		m.seekID = item.ID
		m.seekPercent = item.Level
		m.seekDraw.Store(&seekDrawState{id: item.ID, percent: item.Level})
		m.publishDrawStateLocked()
		if m.popup != nil {
			m.popup.Invalidate()
		}
		m.mu.Unlock()
		return
	}
	if item.Slider {
		percent := item.Level
		m.mu.Lock()
		row := levelRowIndexByID(m.items, item.ID)
		if row < 0 {
			m.mu.Unlock()
			return
		}
		m.levelDrag = true
		m.levelRow = row
		m.levelID = item.ID
		m.levelStartItem = m.items[row]
		m.levelStart = m.items[row].Level
		m.setLevelLocked(row, percent)
		commitOnRelease := m.items[row].SliderCommitOnRelease
		handler := m.onLevel
		preview := m.onLevelPreview
		m.mu.Unlock()
		if commitOnRelease {
			if preview != nil {
				preview(item.ID, percent)
			}
		} else if handler != nil {
			handler(item.ID, percent)
		}
		return
	}
	if item.KeepOpen {
		if m.onSelect != nil {
			m.onSelect(item)
		}
		return
	}
	m.Close()
	if m.onSelect != nil {
		m.onSelect(item)
	}
}

// itemAtLocked maps a surface-local logical point to a row, skipping the header
// and any part of the surface outside the morphing card.
func (m *Menu) itemAtLocked(x, y int32) (Item, bool) {
	card := m.cardRectLocked()
	if x < card.x || x >= card.x+card.w || y < card.y || y >= card.y+card.h {
		return Item{}, false
	}
	cardY := y
	y -= card.y
	top := m.contentTopLocked()
	if m.header.Title != "" {
		if m.header.ExtraActionID != "" && m.header.ExtraActionIcon != 0 {
			buttonLeft, buttonTop := m.headerExtraButton()
			buttonSize := int32(28)
			if x >= card.x+buttonLeft && x < card.x+buttonLeft+buttonSize &&
				y >= top+buttonTop && y < top+buttonTop+buttonSize {
				return Item{
					ID:       m.header.ExtraActionID,
					KeepOpen: true,
					Disabled: m.header.ExtraActionDisabled,
				}, true
			}
		}
		if m.header.Switch && m.header.ActionID != "" {
			switchWidth, switchHeight := theme.MenuSwitchWidth, theme.MenuSwitchHeight
			switchX := m.cardWidth - theme.MenuTextIndent - switchWidth
			switchY := m.contentTopLocked() + (theme.MenuTitleHeight-switchHeight)/2
			if x >= card.x+switchX && x < card.x+switchX+switchWidth && y >= switchY && y < switchY+switchHeight {
				return Item{ID: m.header.ActionID, Disabled: m.header.ActionDisabled, KeepOpen: m.header.SwitchKeepOpen}, true
			}
		}
		if !m.header.Switch && m.header.ActionID != "" && m.header.ActionIcon != 0 {
			buttonLeft, buttonTop := m.headerPrimaryButton()
			const buttonSize int32 = 28
			if x >= card.x+buttonLeft && x < card.x+buttonLeft+buttonSize &&
				y >= top+buttonTop && y < top+buttonTop+buttonSize {
				return Item{
					ID:       m.header.ActionID,
					Disabled: m.header.ActionDisabled,
					KeepOpen: m.header.ActionKeepOpen,
				}, true
			}
		}
		top += theme.MenuTitleHeight + theme.MenuBorderWidth + theme.MenuHeaderGap
	}
	if y < top {
		return Item{}, false
	}
	items := m.displayItemsLocked()
	prefix := pinnedCount(items)
	promptRow := func(item Item, x, y, top int32) (Item, bool) {
		fieldTop := top + 5
		fieldHeight := int32(26)
		if y >= fieldTop && y < fieldTop+fieldHeight {
			connectWidth := int32(m.faces.MeasureStringBold("connect")) / m.scale
			connectRight := m.cardWidth - theme.MenuTextIndent
			connectLeft := connectRight - connectWidth
			if x >= connectLeft-6 && x <= connectRight+6 {
				return Item{ID: "prompt:connect"}, true
			}
			cancelWidth := int32(m.faces.MeasureStringBold("cancel")) / m.scale
			cancelRight := connectLeft - 16
			cancelLeft := cancelRight - cancelWidth
			if x >= cancelLeft-6 && x <= cancelRight {
				return Item{ID: "prompt:cancel"}, true
			}
		}
		return Item{ID: promptItemID, Static: true}, true
	}
	check := func(item Item, top int32) (Item, bool) {
		if item.Notification {
			if item.Static {
				return Item{}, false
			}
			deleteLeft, deleteTop, deleteSize := notificationDeleteBox(m.cardWidth, itemHeight(item))
			deleteX := card.x + deleteLeft
			deleteY := card.y + top + deleteTop
			if x >= deleteX && x < deleteX+deleteSize && cardY >= deleteY && cardY < deleteY+deleteSize {
				return Item{ID: item.ID, Delete: true}, true
			}
			return Item{ID: item.ID}, true
		}
		if item.Feed {
			if item.Static {
				return Item{}, false
			}
			if item.ActionID != "" {
				actionLeft, actionTop, actionSize := feedActionBox(m.cardWidth, itemHeight(item))
				actionX := card.x + actionLeft
				actionY := card.y + top + actionTop
				if x >= actionX && x < actionX+actionSize && cardY >= actionY && cardY < actionY+actionSize {
					return Item{ID: item.ActionID, FeedAction: true, KeepOpen: true}, true
				}
			}
			return item, true
		}
		if item.Track {
			if item.CornerID != "" {
				left, size := cornerButton(m.cardWidth)
				boxX := card.x + left
				if x >= boxX && x < boxX+size && y >= top && y < top+size {
					return Item{ID: item.CornerID, Corner: true, KeepOpen: true}, true
				}
			}
			return Item{}, false
		}
		if len(item.Tabs) > 0 {
			return m.tabsHit(item, card, top, x, y)
		}
		if len(item.Segments) > 0 {
			if _, segment, ok := segmentHit(item, card, top, x, y,
				m.boxInsetValue(), theme.MenuBorderWidth, m.scale); ok {
				return Item{ID: segment.ID, KeepOpen: true}, true
			}
			return Item{}, false
		}
		if item.ActionRow {
			return m.actionRowHit(item, card, top, x, y)
		}
		if item.Input {
			return Item{}, false
		}
		if item.Section || item.Spacer || item.Separator || item.Split {
			return Item{}, false
		}
		if item.Meter {
			return Item{}, false
		}
		if item.Footer {
			left, size := m.footerActionBox()
			buttonX := card.x + left
			if x >= buttonX && x < buttonX+size {
				return Item{ID: item.ActionID, Footer: true, KeepOpen: true}, true
			}
			return Item{}, false
		}
		if item.Transport {
			boxTop := top + 12
			if y < boxTop || y >= boxTop+theme.MediaTransportBox {
				return Item{}, false
			}
			left, box, gap := transportCluster(m.cardWidth)
			for index := int32(0); index < 3; index++ {
				boxLeft := card.x + left + index*(box+gap)
				if x >= boxLeft && x < boxLeft+box {
					ids := [3]string{item.PreviousID, item.PlayPauseID, item.NextID}
					return Item{ID: ids[index], Transport: true, KeepOpen: true, Level: int(index)}, true
				}
			}
			return Item{}, false
		}
		if item.Progress {
			if !item.Seekable {
				return Item{}, false
			}
			left, width := progressTrack(m.cardWidth)
			if x >= card.x+left && x < card.x+left+width {
				return Item{
					ID:       item.ID,
					Progress: true,
					Seekable: true,
					Level:    progressFromX(x-card.x, m.cardWidth),
				}, true
			}
			return Item{}, false
		}
		if item.Slider {
			if len(item.SliderMarks) > 0 {
				value, left, width := m.markedSliderValueAtLocked(item, card, x)
				scale := m.scale
				if scale < 1 {
					scale = 1
				}
				physicalX := x * scale
				leftX := card.x*scale + left
				thumbRadius := 6 * scale
				if physicalX >= leftX-thumbRadius && physicalX < leftX+width+thumbRadius {
					return Item{
						ID:       item.ID,
						Slider:   true,
						Level:    value,
						Disabled: item.Disabled,
					}, true
				}
				return Item{}, false
			}
			percentWidth := m.trailingWidth(item)
			muteX, trackX, trackWidth := sliderTrackX(m.cardWidth, percentWidth, m.iconColumn)
			if x >= card.x+muteX && x < card.x+muteX+m.iconColumn && item.ActionID != "" {
				return Item{ID: item.ActionID, KeepOpen: true, Disabled: item.Disabled}, true
			}
			if x >= card.x+trackX && x < card.x+trackX+trackWidth {
				return Item{
					ID:       item.ID,
					Slider:   true,
					Level:    levelFromX(x, card.x+trackX, trackWidth),
					Disabled: item.Disabled,
				}, true
			}
			return Item{}, false
		}
		if item.TitleRow && item.ActionID != "" {
			switchWidth, switchHeight := theme.MenuSwitchWidth, theme.MenuSwitchHeight
			switchX := m.cardWidth - theme.MenuTextIndent - switchWidth
			switchY := top + (itemHeight(item)-switchHeight)/2
			if x >= card.x+switchX && x < card.x+switchX+switchWidth && cardY >= card.y+switchY && cardY < card.y+switchY+switchHeight {
				return Item{ID: item.ActionID, KeepOpen: true}, true
			}
			return Item{}, false
		}
		if item.Inset && item.ActionID != "" {
			buttonSize := int32(28)
			buttonX := m.cardWidth - theme.MenuTextIndent - buttonSize
			buttonY := top + (itemHeight(item)-buttonSize)/2
			if x >= card.x+buttonX && x < card.x+buttonX+buttonSize && cardY >= card.y+buttonY && cardY < card.y+buttonY+buttonSize {
				return Item{ID: item.ActionID, Label: item.ActionLabel}, true
			}
			if item.ActionID2 != "" {
				secondX := buttonX - buttonSize - theme.MenuActionGap
				if x >= card.x+secondX && x < card.x+secondX+buttonSize && cardY >= card.y+buttonY && cardY < card.y+buttonY+buttonSize {
					return Item{ID: item.ActionID2, KeepOpen: true}, true
				}
			}
		}
		if !item.Inset {
			if actions := plainRowActions(item); len(actions) > 0 {
				buttonSize := rowActionButton
				buttonY := top + (itemHeight(item)-buttonSize)/2
				if cardY >= card.y+buttonY && cardY < card.y+buttonY+buttonSize {
					for index, action := range actions {
						buttonX := card.x + rowActionLeft(m.cardWidth, int32(index))
						if x >= buttonX && x < buttonX+buttonSize {
							return Item{ID: action.id, KeepOpen: true, Disabled: item.Disabled}, true
						}
					}
				}
			}
		}
		return item, true
	}
	for _, item := range items[:prefix] {
		height := itemHeight(item)
		if y < top+height {
			if item.Prompt {
				return promptRow(item, x, y, top)
			}
			return check(item, top)
		}
		top += height
	}
	start := prefix + m.scroll
	if start > int32(len(items)) {
		start = int32(len(items))
	}
	for _, item := range items[start:] {
		height := itemHeight(item)
		if y < top+height {
			if item.Prompt {
				return promptRow(item, x, y, top)
			}
			return check(item, top)
		}
		top += height
	}
	return Item{}, false
}

// hoverIndexAtLocked is the row under the pointer, or -1 for a non-row area.
func (m *Menu) hoverIndexAtLocked(x, y int32) int32 {
	card := m.cardRectLocked()
	if y < card.y || y >= card.y+card.h {
		return -1
	}
	y -= card.y
	top := m.contentTopLocked()
	if m.header.Title != "" {
		top += theme.MenuTitleHeight + theme.MenuBorderWidth + theme.MenuHeaderGap
	}
	if y < top {
		return -1
	}
	items := m.displayItemsLocked()
	prefix := pinnedCount(items)
	consider := func(item Item, index int32) (int32, bool) {
		if item.Spacer || item.Section || item.Inset || item.Separator || item.Slider ||
			item.Progress || item.Transport || item.Track || item.Meter || item.Footer ||
			len(item.Segments) > 0 {
			return -1, false
		}
		return index, true
	}
	for index, item := range m.items[:prefix] {
		height := itemHeight(item)
		if y < top+height {
			return func() int32 {
				i, ok := consider(item, int32(index))
				if ok {
					return i
				}
				return -1
			}()
		}
		top += height
	}
	start := prefix + m.scroll
	if start > int32(len(m.items)) {
		start = int32(len(m.items))
	}
	for offset, item := range m.items[start:] {
		height := itemHeight(item)
		if y < top+height {
			i, ok := consider(item, start+int32(offset))
			if ok {
				return i
			}
			return -1
		}
		top += height
	}
	return -1
}

func (m *Menu) handleHover(x, y int32, inside bool) {
	m.mu.Lock()
	if !m.open || m.prompt != nil {
		m.mu.Unlock()
		return
	}
	if m.layout != nil {
		// The editor draws its own lane highlight; a row hover would fight the
		// drag marker and no row is a list row.
		if m.layout.drag != nil && m.layout.drag.active {
			m.mu.Unlock()
			return
		}
		positionHover := -1
		if inside {
			positionHover = m.layoutPositionAtLocked(x, y)
		}
		if m.hover != -1 || m.actionHover || m.segmentHoverRow != 0 || m.layout.positionHover != positionHover {
			m.hover = -1
			m.clearActionHoverLocked()
			m.segmentHoverRow, m.segmentHover = 0, 0
			m.layout.positionHover = positionHover
			m.publishDrawStateLocked()
			if m.popup != nil {
				m.popup.Invalidate()
			}
		}
		m.mu.Unlock()
		return
	}
	actionID, actionSlot := "", 0
	if inside {
		actionID, actionSlot = m.actionHoverAtLocked(x, y)
	}
	action := actionID != ""
	index := int32(-1)
	transportHover := int32(-1)
	cornerHover := false
	headerHover := 0
	if inside {
		headerHover = m.headerHoverAtLocked(x, y)
	}
	calendarHover := -1
	if inside && m.calendar != nil {
		calendarHover = m.calendarHoverAtLocked(x, y)
	}
	splitHover := -1
	segmentHover := int32(0)
	segmentHoverRow := int32(0)
	if inside && !action {
		index = m.hoverIndexAtLocked(x, y)
		transportHover = m.transportHoverAtLocked(x, y)
		cornerHover = m.cornerHoverAtLocked(x, y)
		if row, segmentIndex, _, ok := m.segmentAtLocked(x, y); ok {
			segmentHoverRow = row + 1
			segmentHover = int32(segmentIndex + 1)
		}
		if hit, ok := m.splitAtLocked(x, y); ok {
			index = hit.index
			if hit.zone == splitZoneName {
				splitHover = hit.side
			}
		}
	}
	if inside && action {
		// A dismiss or mark-read button is part of its card, so keep the row
		// hovered too. The card then brightens its title while the button gets
		// its own foreground treatment.
		if item, ok := m.itemAtLocked(x, y); ok && (item.Delete || item.FeedAction) {
			index = m.hoverIndexAtLocked(x, y)
		}
	}
	if index == m.hover && action == m.actionHover && actionID == m.actionHoverID && actionSlot == m.actionHoverSlot &&
		transportHover == m.transportHover && cornerHover == m.cornerHover && splitHover == m.splitHover && headerHover == m.headerHover && calendarHover == m.calendarHover &&
		segmentHover == m.segmentHover && segmentHoverRow == m.segmentHoverRow {
		m.mu.Unlock()
		return
	}
	m.hover = index
	m.actionHover = action
	m.actionHoverID, m.actionHoverSlot = actionID, actionSlot
	m.transportHover = transportHover
	m.cornerHover = cornerHover
	m.headerHover = headerHover
	m.calendarHover = calendarHover
	m.splitHover = splitHover
	m.segmentHover = segmentHover
	m.segmentHoverRow = segmentHoverRow
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
	m.mu.Unlock()
}

// transportHoverAtLocked is the transport box under the pointer, or -1.
func (m *Menu) transportHoverAtLocked(x, y int32) int32 {
	item, ok := m.itemAtLocked(x, y)
	if !ok || !item.Transport {
		return -1
	}
	return int32(item.Level)
}

// cornerHoverAtLocked reports whether the pointer is over a Track row's
// top-right button.
func (m *Menu) cornerHoverAtLocked(x, y int32) bool {
	item, ok := m.itemAtLocked(x, y)
	return ok && item.Corner
}

// actionHoverAtLocked identifies the action button under the pointer. It
// returns the button's action ID and its slot on the row (1 = primary,
// rightmost; 2 = secondary), or an empty ID when the pointer is on the row body.
// The scan mirrors itemAtLocked's row walk so scrolled rows keep working.
func (m *Menu) actionHoverAtLocked(x, y int32) (string, int) {
	if item, ok := m.itemAtLocked(x, y); ok && (item.Footer || item.Delete || item.FeedAction) {
		return item.ID, 1
	}
	card := m.cardRectLocked()
	if y < card.y || y >= card.y+card.h {
		return "", 0
	}
	relativeY := y - card.y
	top := m.contentTopLocked()
	if m.header.Title != "" {
		top += theme.MenuTitleHeight + theme.MenuBorderWidth + theme.MenuHeaderGap
	}
	hit := func(item Item, top int32) (string, int) {
		if relativeY < top || relativeY >= top+itemHeight(item) {
			return "", 0
		}
		if item.Feed || item.AvatarRow || item.Notification {
			return "", 0
		}
		buttonSize := int32(28)
		buttonY := top + (itemHeight(item)-buttonSize)/2
		if relativeY < buttonY || relativeY >= buttonY+buttonSize {
			return "", 0
		}
		if item.Inset && item.ActionID != "" {
			buttonX := m.cardWidth - theme.MenuTextIndent - buttonSize
			if x >= card.x+buttonX && x < card.x+buttonX+buttonSize {
				return item.ActionID, 1
			}
			if item.ActionID2 != "" {
				secondX := buttonX - buttonSize - theme.MenuActionGap
				if x >= card.x+secondX && x < card.x+secondX+buttonSize {
					return item.ActionID2, 2
				}
			}
			return "", 0
		}
		if !item.Inset && !item.Disabled {
			for index, action := range plainRowActions(item) {
				buttonX := card.x + rowActionLeft(m.cardWidth, int32(index))
				if x >= buttonX && x < buttonX+buttonSize {
					return action.id, index + 1
				}
			}
		}
		return "", 0
	}
	items := m.displayItemsLocked()
	prefix := pinnedCount(items)
	for _, item := range items[:prefix] {
		if id, slot := hit(item, top); id != "" {
			return id, slot
		}
		top += itemHeight(item)
	}
	start := prefix + m.scroll
	if start > int32(len(items)) {
		start = int32(len(items))
	}
	for _, item := range items[start:] {
		if id, slot := hit(item, top); id != "" {
			return id, slot
		}
		top += itemHeight(item)
	}
	return "", 0
}

// headerHoverAtLocked reports which enabled header button is under the
// pointer: 0 none, 1 the extra action, 2 the primary icon button.
func (m *Menu) headerHoverAtLocked(x, y int32) int {
	if m.header.Title == "" {
		return 0
	}
	card := m.cardRectLocked()
	top := card.y + m.contentTopLocked()
	const buttonSize int32 = 28
	inside := func(left, buttonTop int32) bool {
		buttonX := card.x + left
		buttonY := top + buttonTop
		return x >= buttonX && x < buttonX+buttonSize &&
			y >= buttonY && y < buttonY+buttonSize
	}
	if m.header.ExtraActionID != "" && m.header.ExtraActionIcon != 0 && !m.header.ExtraActionDisabled {
		left, buttonTop := m.headerExtraButton()
		if inside(left, buttonTop) {
			return 1
		}
	}
	if !m.header.Switch && m.header.ActionID != "" && m.header.ActionIcon != 0 && !m.header.ActionDisabled {
		left, buttonTop := m.headerPrimaryButton()
		if inside(left, buttonTop) {
			return 2
		}
	}
	return 0
}

// calendarHoverAtLocked returns the clock card header box under the pointer:
// -1 none, 0 previous month, 1 next month, 2 the month title.
func (m *Menu) calendarHoverAtLocked(x, y int32) int {
	delta, ok := m.calendarActionAtLocked(x, y)
	if !ok {
		return -1
	}
	switch {
	case delta < 0:
		return 0
	case delta > 0:
		return 1
	default:
		return 2
	}
}

// promptActionAtLocked maps a click to the compact prompt's actions. The
// whole action row is split in half, so a click in the visual gap still picks
// the nearer action instead of doing nothing.
func (m *Menu) promptActionAtLocked(x, y int32) string {
	if m.prompt == nil || m.prompt.connecting {
		return ""
	}
	promptTop := int32(0)
	if m.placement.Position == theme.BarBottom {
		promptTop = m.height - m.promptCardHeight(m.prompt != nil && m.prompt.error != "")
	}
	fieldTop := promptTop + 44
	fieldHeight := int32(36)
	if !m.prompt.unmasked && x >= m.cardWidth-theme.MenuTextIndent-24 && x <= m.cardWidth-theme.MenuTextIndent && y >= fieldTop && y < fieldTop+fieldHeight {
		return "prompt:reveal"
	}
	actionTop := promptTop + 44 + 36 + 12
	if m.prompt.error != "" {
		actionTop += theme.MenuPromptErrorExtra
	}
	if y < actionTop-4 || y >= actionTop+24 {
		return ""
	}
	connectWidth := int32(m.faces.MeasureStringBold(m.prompt.action)) / m.scale
	connectRight := m.cardWidth - theme.MenuTextIndent + 8
	connectLeft := connectRight - connectWidth
	cancelWidth := int32(m.faces.MeasureStringBold("cancel")) / m.scale
	cancelRight := connectLeft - 20
	cancelLeft := cancelRight - cancelWidth
	midpoint := (cancelRight + connectLeft) / 2
	if x >= cancelLeft-10 && x < midpoint {
		return "prompt:cancel"
	}
	if x >= midpoint && x <= connectRight {
		return "prompt:connect"
	}
	return ""
}

// handleLevelDrag follows a held left press inside a Slider row. The implicit
// pointer grab keeps delivering motion outside the card, so the level clamps at
// 0 and 100 instead of stopping at the card edge.
func (m *Menu) handleLevelDrag(x, y int32, pressID uint64) {
	m.mu.Lock()
	if !m.open {
		m.mu.Unlock()
		return
	}
	if m.layout != nil {
		m.layoutMotionLocked(x, y, pressID)
		m.mu.Unlock()
		return
	}
	if m.segmentPressRow != 0 {
		row, index, _, inside := m.segmentAtLocked(x, y)
		hoverRow, hoverIndex := int32(0), int32(0)
		if inside {
			hoverRow, hoverIndex = row+1, int32(index+1)
		}
		if hoverRow == m.segmentHoverRow && hoverIndex == m.segmentHover {
			m.mu.Unlock()
			return
		}
		m.segmentHoverRow, m.segmentHover = hoverRow, hoverIndex
		m.publishDrawStateLocked()
		popup := m.popup
		m.mu.Unlock()
		if popup != nil {
			popup.Invalidate()
		}
		return
	}
	if m.seekDrag {
		percent := progressFromX(x, m.cardWidth)
		if percent == m.seekPercent {
			m.mu.Unlock()
			return
		}
		m.seekPercent = percent
		m.seekDraw.Store(&seekDrawState{id: m.seekID, percent: percent})
		popup := m.popup
		m.mu.Unlock()
		if popup != nil {
			popup.Invalidate()
		}
		return
	}
	if m.splitDrag {
		if m.splitRow < 0 || int(m.splitRow) >= len(m.items) {
			m.splitDrag = false
			m.mu.Unlock()
			return
		}
		percent := m.splitPercentAtLocked(m.splitRow, m.splitSide, x)
		column := m.items[m.splitRow].Left
		if m.splitSide == 1 {
			column = m.items[m.splitRow].Right
		}
		if column.Level == percent {
			m.mu.Unlock()
			return
		}
		m.setSplitLevelLocked(m.splitRow, m.splitSide, percent)
		id, handler := m.splitLevelID, m.onLevel
		m.mu.Unlock()
		if handler != nil {
			handler(id, percent)
		}
		return
	}
	if !m.levelDrag || m.levelRow < 0 || int(m.levelRow) >= len(m.items) {
		m.mu.Unlock()
		return
	}
	row := m.levelRow
	percent := m.levelAtRowLocked(row, x)
	if m.items[row].Level == percent {
		m.mu.Unlock()
		return
	}
	m.setLevelLocked(row, percent)
	id := m.levelID
	if m.items[row].SliderCommitOnRelease {
		preview := m.onLevelPreview
		m.mu.Unlock()
		if preview != nil {
			preview(id, percent)
		}
		return
	}
	handler := m.onLevel
	m.mu.Unlock()
	if handler != nil {
		handler(id, percent)
	}
}

// handleLevelRelease ends a seek or slider drag. A seek reports its final
// percentage once, keeps the fill on screen until the next refresh, and lets the
// main loop run SetPosition off the dispatch path.
func (m *Menu) handleLevelRelease(x, y int32, button uint32, pressID uint64) {
	if button != wl.BtnLeft {
		return
	}
	m.mu.Lock()
	if !m.open {
		m.mu.Unlock()
		return
	}
	if m.layout != nil {
		result := m.layoutReleaseLocked(x, y, pressID)
		m.mu.Unlock()
		if result.changed && result.onChange != nil {
			result.onChange(result.entries)
		}
		if result.positionChanged && result.onPosition != nil {
			result.onPosition(result.position)
		}
		return
	}
	if m.seekDrag {
		percent := progressFromX(x, m.cardWidth)
		id := m.seekID
		m.seekDrag = false
		m.seekHold = true
		m.seekPercent = percent
		m.seekDraw.Store(&seekDrawState{id: id, percent: percent})
		handler := m.onSeek
		m.mu.Unlock()
		if handler != nil {
			handler(id, percent)
		}
		return
	}
	if m.segmentPressRow != 0 {
		row, index, segment, inside := m.segmentAtLocked(x, y)
		id := m.segmentPressID
		fire := inside && row+1 == m.segmentPressRow && index+1 == int(m.segmentPress) && segment.ID == id
		m.segmentPressRow = 0
		m.segmentPress = 0
		m.segmentPressID = ""
		if inside {
			m.segmentHoverRow = row + 1
			m.segmentHover = int32(index + 1)
		} else {
			m.segmentHoverRow = 0
			m.segmentHover = 0
		}
		handler := m.onSelect
		m.publishDrawStateLocked()
		popup := m.popup
		m.mu.Unlock()
		if popup != nil {
			popup.Invalidate()
		}
		if fire && handler != nil {
			handler(Item{ID: id, KeepOpen: true})
		}
		return
	}
	if m.transportPress >= 0 {
		// The action only fires when the release lands in the same box; a
		// press dragged off the control cancels like a normal button.
		item, inside := m.itemAtLocked(x, y)
		id := m.transportID
		fire := inside && item.Transport && item.ID == id
		m.transportPress = -1
		m.transportID = ""
		handler := m.onSelect
		m.publishDrawStateLocked()
		popup := m.popup
		m.mu.Unlock()
		if popup != nil {
			popup.Invalidate()
		}
		if fire && handler != nil {
			handler(Item{ID: id, KeepOpen: true})
		}
		return
	}
	if m.splitDrag {
		m.splitDrag = false
		m.levelDrag = false
		m.mu.Unlock()
		return
	}
	if !m.levelDrag || m.levelRow < 0 || int(m.levelRow) >= len(m.items) {
		m.mu.Unlock()
		return
	}
	m.levelDrag = false
	row := m.levelRow
	percent := m.levelAtRowLocked(row, x)
	if m.items[row].SliderCommitOnRelease {
		if m.items[row].Level != percent {
			m.setLevelLocked(row, percent)
		}
		// The real hardware read-back owns the row after this commit.
		m.levelSet = false
		m.hasPendingItems = false
		m.pendingItems = nil
		m.pendingHeader = Header{}
		id := m.levelID
		handler := m.onLevel
		m.publishDrawStateLocked()
		popup := m.popup
		m.mu.Unlock()
		if popup != nil {
			popup.Invalidate()
		}
		if handler != nil {
			handler(id, percent)
		}
		return
	}
	if m.items[row].Level == percent {
		m.mu.Unlock()
		return
	}
	m.setLevelLocked(row, percent)
	id, handler := m.levelID, m.onLevel
	m.mu.Unlock()
	if handler != nil {
		handler(id, percent)
	}
}

func (m *Menu) handleLevelCancel(pressID uint64) {
	m.mu.Lock()
	if m.layout != nil {
		m.cancelLayoutLocked()
		m.mu.Unlock()
		return
	}
	if m.levelDrag && m.levelRow >= 0 && int(m.levelRow) < len(m.items) &&
		m.items[m.levelRow].SliderCommitOnRelease {
		if m.hasPendingItems {
			m.items = append([]Item(nil), m.pendingItems...)
			m.header = m.pendingHeader
			m.syncSpinLocked()
			m.height = m.clampedCardHeightLocked(m.header, m.displayItemsLocked())
			m.clampScrollLocked()
		} else {
			m.items = append([]Item(nil), m.items...)
			m.items[m.levelRow] = m.levelStartItem
		}
		m.levelSet = false
	}
	m.hasPendingItems = false
	m.pendingItems = nil
	m.pendingHeader = Header{}
	m.levelDrag = false
	m.splitDrag = false
	m.seekDrag = false
	m.seekHold = false
	m.seekDraw.Store(nil)
	m.transportPress = -1
	m.transportID = ""
	m.segmentPressRow = 0
	m.segmentPress = 0
	m.segmentPressID = ""
	m.segmentHoverRow = 0
	m.segmentHover = 0
	m.publishDrawStateLocked()
	m.syncSurfaceToCardLocked()
	m.mu.Unlock()
}

// setLevelLocked shows a locally chosen level at once and remembers it until
// the audio client confirms the same value through SetItems.
func (m *Menu) setLevelLocked(row int32, percent int) {
	if row < 0 || int(row) >= len(m.items) {
		return
	}
	// Published draw frames retain the previous slice. Clone before writing so
	// the renderer can keep reading its frame without taking m.mu.
	m.items = append([]Item(nil), m.items...)
	m.items[row].Level = percent
	if m.items[row].SliderPercent {
		m.items[row].Trailing = fmt.Sprintf("%d%%", percent)
	}
	m.levelOverride = int32(percent)
	m.levelSet = true
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
}

func (m *Menu) levelAtRowLocked(row int32, x int32) int {
	if row < 0 || int(row) >= len(m.items) {
		return 0
	}
	item := m.items[row]
	card := m.cardRectLocked()
	if len(item.SliderMarks) > 0 {
		value, _, _ := m.markedSliderValueAtLocked(item, card, x)
		return value
	}
	percentWidth := m.trailingWidth(item)
	_, trackX, trackWidth := sliderTrackX(m.cardWidth, percentWidth, m.iconColumn)
	return levelFromX(x, card.x+trackX, trackWidth)
}

// splitPercentAtLocked maps an x to a percentage inside one Split column.
func (m *Menu) splitPercentAtLocked(index int32, side int, x int32) int {
	if index < 0 || int(index) >= len(m.items) {
		return 0
	}
	card := m.cardRectLocked()
	column := m.items[index].Left
	if side == 1 {
		column = m.items[index].Right
	}
	trackX, trackW := m.splitTrackX(card.w, side, column.Percent)
	return levelFromX(x, card.x+trackX, trackW)
}

func (m *Menu) handleScroll(x, y int32, notches int) {
	m.mu.Lock()
	if !m.open || notches == 0 || m.calendar != nil {
		m.mu.Unlock()
		return
	}
	if m.wallpaper != nil {
		needs, visible := m.wallpaperStepLocked(notches * wallpaperPageStep)
		m.mu.Unlock()
		if visible != nil && len(needs) > 0 {
			visible(needs)
		}
		return
	}
	if m.layout != nil {
		m.layout.scroll = m.clampLayoutScrollLocked(m.layout.scroll + int32(notches))
		m.publishDrawStateLocked()
		if m.popup != nil {
			m.popup.Invalidate()
		}
		m.mu.Unlock()
		return
	}
	if item, ok := m.rowAtLocked(y); ok && item.Slider && !item.Disabled {
		if item.SliderCommitOnRelease {
			row := levelRowIndexByID(m.items, item.ID)
			if row >= 0 {
				// Axis notches are positive down; scrolling up raises the limit,
				// matching the volume slider convention.
				next := sliderStepValue(item, -notches)
				if next != m.items[row].Level {
					m.setLevelLocked(row, next)
					m.levelSet = false
					handler := m.onLevel
					m.mu.Unlock()
					if handler != nil {
						handler(item.ID, next)
					}
					return
				}
			}
			m.mu.Unlock()
			return
		}
		if m.onLevelStep != nil {
			handler, id := m.onLevelStep, item.ID
			m.mu.Unlock()
			handler(id, notches)
			return
		}
	}
	if hit, ok := m.splitAtLocked(x, y); ok &&
		(hit.zone == splitZoneMute || hit.zone == splitZoneTrack) &&
		!hit.column.LevelDisabled && m.onLevelStep != nil {
		handler, id := m.onLevelStep, hit.column.LevelID
		m.mu.Unlock()
		handler(id, notches)
		return
	}
	m.scroll += int32(notches)
	m.clampScrollLocked()
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
	m.mu.Unlock()
}

// rowAtLocked is the row under a surface-local y, ignoring x. Slider rows use it
// so a wheel notch anywhere on the row steps that device instead of scrolling.
func (m *Menu) rowAtLocked(y int32) (Item, bool) {
	card := m.cardRectLocked()
	if y < card.y || y >= card.y+card.h {
		return Item{}, false
	}
	y -= card.y
	top := m.contentTopLocked()
	if m.header.Title != "" {
		top += theme.MenuTitleHeight + theme.MenuBorderWidth + theme.MenuHeaderGap
	}
	if y < top {
		return Item{}, false
	}
	items := m.displayItemsLocked()
	prefix := pinnedCount(items)
	for _, item := range items[:prefix] {
		height := itemHeight(item)
		if y < top+height {
			return item, true
		}
		top += height
	}
	start := prefix + m.scroll
	if start > int32(len(items)) {
		start = int32(len(items))
	}
	for _, item := range items[start:] {
		height := itemHeight(item)
		if y < top+height {
			return item, true
		}
		top += height
	}
	return Item{}, false
}

func (m *Menu) confirmContainsLocked(x, y int32) bool {
	if m.confirm == nil {
		return false
	}
	height := m.confirmCardHeight()
	top := int32(0)
	if m.placement.Position == theme.BarBottom {
		top = m.height - height
	}
	return x >= 0 && x < m.cardWidth && y >= top && y < top+height
}

// confirmActionAtLocked maps a click to the confirmation's two actions.
func (m *Menu) confirmActionAtLocked(x, y int32) string {
	if m.confirm == nil {
		return ""
	}
	cardHeight := m.confirmCardHeight()
	top := int32(0)
	if m.placement.Position == theme.BarBottom {
		top = m.height - cardHeight
	}
	actionTop := top + theme.MenuBorderWidth + confirmPadding + confirmQuestionRow + confirmGap
	if m.confirm.detail != "" {
		actionTop += confirmDetailRow
	}
	if y < actionTop || y >= actionTop+confirmActionRow {
		return ""
	}
	if m.confirm.single {
		if x >= theme.MenuTextIndent && x <= m.cardWidth-theme.MenuTextIndent+8 {
			return "confirm:yes"
		}
		return ""
	}
	labelWidth := int32(m.faces.MeasureStringBold(m.confirm.label)) / m.scale
	labelRight := m.cardWidth - m.textIndentValue() + 8
	labelLeft := labelRight - labelWidth
	cancelWidth := int32(m.faces.MeasureStringBold("cancel")) / m.scale
	cancelRight := labelLeft - theme.MenuActionGap*3
	cancelLeft := cancelRight - cancelWidth
	midpoint := (cancelRight + labelLeft) / 2
	if x >= cancelLeft-10 && x < midpoint {
		return "confirm:cancel"
	}
	if x >= midpoint && x <= labelRight {
		return "confirm:yes"
	}
	return ""
}

func (m *Menu) promptContainsLocked(x, y int32) bool {
	if m.prompt == nil {
		return false
	}
	top := int32(0)
	if m.placement.Position == theme.BarBottom {
		top = m.height - m.promptCardHeight(m.prompt != nil && m.prompt.error != "")
	}
	return x >= 0 && x < m.cardWidth && y >= top && y < top+m.promptCardHeight(m.prompt != nil && m.prompt.error != "")
}

func (m *Menu) handleKey(event wl.KeyEvent) {
	m.mu.Lock()
	if m.confirm != nil {
		var onYes, onNo func()
		switch event.Key {
		case wl.KeyEscape:
			onNo = m.takeConfirmCancelLocked()
		case wl.KeyEnter:
			onYes = m.confirm.onYes
			m.confirm.onNo = nil
			m.cancelConfirmLocked()
		}
		m.mu.Unlock()
		if onNo != nil {
			onNo()
		}
		if onYes != nil {
			onYes()
		}
		return
	}
	if m.layout != nil && m.cancelLayoutLocked() {
		// Escape abandons a drag with no write and leaves the panel open.
		m.mu.Unlock()
		return
	}
	if m.wallpaper != nil {
		var apply func(string)
		var path string
		var needs []WallpaperNeed
		var visible func([]WallpaperNeed)
		closeCard := false
		query := m.wallpaper.query
		switch event.Key {
		case wl.KeyEscape:
			if query != "" {
				// The first Escape clears the filter; a second one dismisses.
				needs, visible = m.wallpaperSetQueryLocked("")
			} else {
				closeCard = true
			}
		case wl.KeyEnter:
			path, apply = m.wallpaperApplyLocked()
		case wl.KeyBackspace:
			if query != "" {
				runes := []rune(query)
				needs, visible = m.wallpaperSetQueryLocked(string(runes[:len(runes)-1]))
			}
		case wl.KeyLeft:
			needs, visible = m.wallpaperStepLocked(-1)
		case wl.KeyRight:
			needs, visible = m.wallpaperStepLocked(1)
		case wl.KeyPageUp:
			needs, visible = m.wallpaperStepLocked(-wallpaperPageStep)
		case wl.KeyPageDown:
			needs, visible = m.wallpaperStepLocked(wallpaperPageStep)
		default:
			if event.Rune >= 0x20 && event.Rune != 0x7f {
				runes := []rune(query)
				if len(runes) < wallpaperSearchLimit {
					needs, visible = m.wallpaperSetQueryLocked(string(append(runes, event.Rune)))
				}
			}
		}
		m.mu.Unlock()
		if visible != nil && len(needs) > 0 {
			visible(needs)
		}
		if closeCard {
			m.Close()
		}
		if apply != nil {
			apply(path)
		}
		return
	}
	if hasInputRow(m.items) {
		var submit func(string)
		var change func(string)
		value := ""
		edited := false
		switch event.Key {
		case wl.KeyEscape:
			if len(m.inputValue) == 0 {
				m.mu.Unlock()
				m.Close()
				return
			}
			// The first Escape clears the field; a second one dismisses.
			m.inputValue = nil
			m.inputError = ""
			edited = true
		case wl.KeyEnter:
			submit = m.onInputSubmit
			value = string(m.inputValue)
			m.inputError = ""
			m.publishDrawStateLocked()
			if m.popup != nil {
				m.popup.Invalidate()
			}
		case wl.KeyBackspace:
			if n := len(m.inputValue); n > 0 {
				m.inputValue = m.inputValue[:n-1]
				m.inputError = ""
				edited = true
			}
		default:
			if event.Rune >= 0x20 && event.Rune != 0x7f && len(m.inputValue) < 24 {
				m.inputValue = append(m.inputValue, event.Rune)
				m.inputError = ""
				edited = true
			}
		}
		if edited {
			change = m.onInputChange
			value = string(m.inputValue)
			m.publishDrawStateLocked()
			if m.popup != nil {
				m.popup.Invalidate()
			}
		}
		m.mu.Unlock()
		if change != nil {
			change(value)
		}
		if submit != nil {
			submit(value)
		}
		return
	}
	if m.prompt == nil {
		// The card takes keyboard focus so Escape can dismiss it, even
		// without the password prompt.
		m.mu.Unlock()
		if event.Key == wl.KeyEscape {
			m.Close()
		}
		return
	}
	var submit func(string)
	var submitValue string
	var onCancel func()
	switch event.Key {
	case wl.KeyEscape:
		onCancel = m.prompt.onCancel
		m.prompt.onCancel = nil
		m.cancelPromptLocked()
	case wl.KeyEnter:
		submit, submitValue = m.submitPromptLocked()
	case wl.KeyBackspace:
		if n := len(m.prompt.password); n > 0 {
			m.prompt.password = m.prompt.password[:n-1]
			m.publishDrawStateLocked()
			if m.popup != nil {
				m.popup.Invalidate()
			}
		}
	default:
		maxLength := m.prompt.maxLength
		if maxLength <= 0 {
			maxLength = 63
		}
		digit := event.Rune >= '0' && event.Rune <= '9'
		if m.prompt.numeric && !digit {
			break
		}
		if event.Rune >= 0x20 && event.Rune != 0x7f && len(m.prompt.password) < maxLength {
			m.prompt.password = append(m.prompt.password, event.Rune)
			m.publishDrawStateLocked()
			if m.popup != nil {
				m.popup.Invalidate()
			}
		}
	}
	m.mu.Unlock()
	if onCancel != nil {
		onCancel()
	}
	if submit != nil {
		submit(submitValue)
	}
}

// submitPromptLocked copies the password to the caller and clears the buffer.
// The string exists only until the main loop hands it to NetworkManager.
func (m *Menu) submitPromptLocked() (func(string), string) {
	p := m.prompt
	if p == nil || p.connecting || len(p.password) == 0 {
		return nil, ""
	}
	value := string(p.password)
	for i := range p.password {
		p.password[i] = 0
	}
	p.password = nil
	p.connecting = true
	p.error = ""
	m.publishDrawStateLocked()
	if m.popup != nil {
		m.popup.Invalidate()
	}
	return p.onSubmit, value
}

func (m *Menu) currentHeightLocked() int32 {
	if m.height > 0 {
		return m.height
	}
	return m.clampedCardHeightLocked(m.header, m.items)
}

// plainIconLabelOffset is the label start for a plain row's leading icon.
// TightIcon uses the glyph's ink right edge plus a 6 px gap, so an overhanging
// mark (some Nerd Font provider glyphs draw past their advance) never touches
// the label; every other icon row keeps the card's shared icon column and 10 px
// gap.
func (m *Menu) plainIconLabelOffset(item Item, face *render.FaceSet, glyph rune, scale int32) int32 {
	if item.TightIcon && !item.LargeIcon {
		width := int32(face.MeasureString(string(glyph)))
		if ink, ok := face.InkRight(glyph); ok && int32(ink) > width {
			width = int32(ink)
		}
		return width + 6*scale
	}
	return (m.iconColumn + theme.MenuIconGap) * scale
}

// plainImageLabelOffset is the label start after a raster mark. A tight mark
// puts the label 6 px after the image's advance; every other image keeps the
// shared icon column and 10 px gap.
func (m *Menu) plainImageLabelOffset(item Item, width, scale int32) int32 {
	if item.TightIcon {
		return width + 6*scale
	}
	return (m.iconColumn + theme.MenuIconGap) * scale
}

func itemHeight(item Item) int32 {
	if item.Height > 0 {
		return item.Height
	}
	if item.Input {
		return 32
	}
	if len(item.Tabs) > 0 {
		return theme.GitHubTabHeight
	}
	if len(item.Segments) > 0 {
		return 36
	}
	if item.Feed || item.AvatarRow {
		return theme.GitHubFeedRowHeight
	}
	if item.ActionRow {
		return theme.MenuRowHeight
	}
	if item.Slider && len(item.SliderMarks) > 0 {
		return 56
	}
	if item.Split {
		return splitRowHeight()
	}
	if item.Separator {
		return theme.MenuSeparatorHeight
	}
	if item.Meter {
		if item.Detail != "" {
			return theme.MenuMeterRowHeight
		}
		return theme.MenuMeterCompactRowHeight
	}
	if item.Notification {
		return theme.NotifyHistoryRowHeight
	}
	if item.Detail != "" {
		return theme.MenuDetailRowHeight
	}
	return theme.MenuRowHeight
}

// quietStaticRow reports a plain, non-interactive row that is really an empty
// state or status line: it has no detail or trailing value and none of the
// richer row shapes, so its label should read in the secondary tone.
func quietStaticRow(item Item) bool {
	return item.Static && !item.Disabled && !item.DetailCritical &&
		!item.DetailWarning && !item.Box && !item.Feed && !item.Meter && !item.Slider &&
		!item.ActionRow && !item.Notification && !item.AvatarRow &&
		len(item.Tabs) == 0 && item.Detail == "" && item.Trailing == "" &&
		item.TrailingDetail == ""
}

// itemToggleGlyph is the check, radio or mixed-state marker drawn in the
// leading icon column. An unchecked checkmark draws nothing, like a native
// menu.
func itemToggleGlyph(item Item) rune {
	switch {
	case item.Indeterminate:
		return '\uf068'
	case item.Check && item.ToggleOn:
		return '\uf00c'
	case item.Radio && item.ToggleOn:
		return '\uf111'
	case item.Radio:
		return '\uf10c'
	default:
		return 0
	}
}

const (
	rowActionButton int32 = 28
	rowActionMargin int32 = 8
)

// rowAction is one trailing icon button on a row.
type rowAction struct {
	id   string
	icon rune
}

// plainRowActions lists a row's trailing icon buttons from right to left, so
// the primary action is rightmost and a row carrying only the second action,
// the Bluetooth forget button, keeps its position. An action without an ID or
// a glyph draws nothing and cannot be hit.
func plainRowActions(item Item) []rowAction {
	var actions []rowAction
	if item.ActionID != "" && item.ActionIcon != 0 {
		actions = append(actions, rowAction{id: item.ActionID, icon: item.ActionIcon})
	}
	if item.ActionID2 != "" && item.ActionIcon2 != 0 {
		actions = append(actions, rowAction{id: item.ActionID2, icon: item.ActionIcon2})
	}
	return actions
}

// rowActionColumn is the trailing width the buttons reserve in logical pixels:
// up to two 28 px buttons whose right edge sits on the 16 px text indent, 6 px
// apart, plus the 8 px margin and 10 px clear space that keep trailing text off
// them.
func rowActionColumn(count int) int32 {
	if count <= 0 {
		return 0
	}
	return int32(count)*rowActionButton + int32(count-1)*theme.MenuActionGap + rowActionMargin
}

// rowTrailingRight is the right limit of a row's trailing column in scaled
// pixels: the content edge, or one gap left of the action buttons.
func rowTrailingRight(rightEdge, actionColumn, scale int32) int32 {
	if actionColumn > 0 {
		return rightEdge - actionColumn - theme.MenuIconGap*scale
	}
	return rightEdge
}

// rowActionLeft is the left edge of the index-th button from the right, in
// card-local logical pixels.
func rowActionLeft(cardWidth, index int32) int32 {
	return cardWidth - theme.MenuTextIndent - rowActionButton - index*(rowActionButton+theme.MenuActionGap)
}

func cardHeight(header Header, items []Item) int32 {
	height := theme.MenuBorderWidth
	if header.Title != "" {
		height += theme.MenuTitleHeight + theme.MenuBorderWidth + theme.MenuHeaderGap
	}
	for _, item := range items {
		height += itemHeight(item)
	}
	return height
}

// scrollCardHeight returns the tallest card that ends on a full row and fits
// the limit. A scrollable card has no dead band below its last visible row.
func scrollCardHeight(header Header, items []Item, limit, topPad, bottomPad int32) int32 {
	height := theme.MenuBorderWidth + topPad + bottomPad
	if header.Title != "" {
		height += theme.MenuTitleHeight + theme.MenuBorderWidth + theme.MenuHeaderGap
	}
	prefix := pinnedCount(items)
	for _, item := range items[:prefix] {
		height += itemHeight(item)
	}
	bodyRows := int32(0)
	for _, item := range items[prefix:] {
		row := itemHeight(item)
		if height+row > limit {
			break
		}
		height += row
		bodyRows++
	}
	if bodyRows == 0 && int32(len(items)) > prefix {
		// Keep at least one body row clickable even on a tiny cap.
		height += itemHeight(items[prefix])
	}
	return height
}

// clampedCardHeight keeps a long list on screen and caps it at the menu's own
// maximum; body rows past the cap scroll. A clamped card is sized to its last
// fully visible row instead of to the arbitrary cap.
func (m *Menu) clampedCardHeightLocked(header Header, items []Item) int32 {
	if m.calendar != nil {
		return m.calendarCardHeightLocked()
	}
	if m.layout != nil {
		return m.layoutCardHeightLocked()
	}
	if m.wallpaper != nil {
		return m.wallpaperCardHeightLocked()
	}
	height := cardHeight(header, items) + m.contentPadsLocked()
	limit := m.maxHeight
	if m.output != nil {
		if info := m.output.Snapshot(); info.Height > 0 && m.scale > 0 {
			if available := m.availableCardHeight(info.Height / m.scale); available > 0 && available < limit {
				limit = available
			}
		}
	}
	if height > limit {
		top, bottom := m.barInsetPads()
		return scrollCardHeight(header, items, limit, top, bottom)
	}
	return height
}

// pinnedCount is how many leading items stay fixed. The first Section label
// pins itself and everything before it, so the Wi-Fi current block stays under
// the header while only the available list scrolls.
func pinnedCount(items []Item) int32 {
	var count int32
	for _, item := range items {
		if !item.Pinned {
			break
		}
		count++
	}
	return count
}

// scrollIndicatorVisible reports whether the body list really overflows the
// settled card. A card that is still morphing open, or that is showing the
// password prompt over a hidden list, never draws it, so a short menu cannot
// flash a scrollbar for the few frames it spends growing.
func scrollIndicatorVisible(header Header, items []Item, cardHeight int32, settled, prompt bool) bool {
	if !settled || prompt || cardHeight <= 0 {
		return false
	}
	body := int32(len(items)) - pinnedCount(items)
	return body > bodyVisibleCount(header, items, cardHeight)
}

// bodyVisibleCount is how many scrollable rows fit after the pinned prefix.
func bodyVisibleCount(header Header, items []Item, height int32) int32 {
	space := height - theme.MenuBorderWidth
	if header.Title != "" {
		space -= theme.MenuTitleHeight + theme.MenuBorderWidth + theme.MenuHeaderGap
	}
	prefix := pinnedCount(items)
	for _, item := range items[:prefix] {
		space -= itemHeight(item)
	}
	if space < 0 {
		return 0
	}
	var count int32
	for _, item := range items[prefix:] {
		row := itemHeight(item)
		if row > space {
			break
		}
		space -= row
		count++
	}
	if count == 0 && int32(len(items)) > prefix {
		count = 1
	}
	return count
}

func (m *Menu) clampScrollLocked() {
	items := m.displayItemsLocked()
	body := int32(len(items)) - pinnedCount(items)
	visible := bodyVisibleCount(m.header, items, m.currentHeightLocked()-m.contentPadsLocked())
	maxScroll := body - visible
	if maxScroll < 0 {
		maxScroll = 0
	}
	if m.scroll > maxScroll {
		m.scroll = maxScroll
	}
	if m.scroll < 0 {
		m.scroll = 0
	}
}

type rect struct {
	x, y, w, h int32
}

// cardGeometryInput is the pure input for one card's settled placement. Screen
// is the logical output, Surface the layer surface and Card the settled card.
type cardGeometryInput struct {
	Position   theme.BarPosition
	Offset     int32
	Anchor     Anchor
	AnchorLeft int32
	AnchorY    int32
	HasAnchorY bool
	ScreenW    int32
	ScreenH    int32
	SurfaceW   int32
	SurfaceH   int32
	CardW      int32
	CardH      int32
}

// cardGeometry is one card's settled placement: its rectangle inside the layer
// surface, the same rectangle on screen, the layer-shell anchors and margins,
// which monitor edges it touches, and the edges that keep a hairline. The
// painting, blur, input and catcher paths all read this one description.
type cardGeometry struct {
	Card         rect
	Screen       rect
	LayerAnchor  uint32
	MarginTop    int32
	MarginRight  int32
	MarginBottom int32
	MarginLeft   int32
	Edge         theme.BarPosition
	FlushTop     bool
	FlushRight   bool
	FlushBottom  bool
	FlushLeft    bool
	Borders      cardBorders
}

// verticalCardTop settles a side-bar card vertically: a clicked module midpoint
// wins, otherwise the top, middle or bottom lane. The result always stays on
// the output, so the first and last modules clamp flush to its edges.
func verticalCardTop(screenHeight, cardHeight int32, anchor Anchor, anchorY int32, hasAnchorY bool) int32 {
	maxTop := screenHeight - cardHeight
	if maxTop < 0 {
		maxTop = 0
	}
	if hasAnchorY {
		top := anchorY - cardHeight/2
		if top < 0 {
			top = 0
		}
		if top > maxTop {
			top = maxTop
		}
		return top
	}
	switch anchor {
	case AnchorLeft:
		return 0
	case AnchorRight:
		return maxTop
	default:
		return maxTop / 2
	}
}

// cardSurfaceX aligns a card inside its layer surface along x. A vertical card
// is flush to its attached side; a horizontal one follows its layout anchor.
func cardSurfaceX(position theme.BarPosition, anchor Anchor, surfaceWidth, cardWidth int32) int32 {
	pad := surfaceWidth - cardWidth
	if pad < 0 {
		pad = 0
	}
	if position.Vertical() {
		if position == theme.BarRight {
			return pad
		}
		return 0
	}
	switch anchor {
	case AnchorCenter:
		return pad / 2
	case AnchorRight:
		return pad
	default:
		return 0
	}
}

// cardSurfaceY aligns a card inside its layer surface along y. Only a bottom
// bar is bar-side at the bottom; every other edge settles at the top.
func cardSurfaceY(position theme.BarPosition, surfaceHeight, cardHeight int32) int32 {
	if position == theme.BarBottom && surfaceHeight > cardHeight {
		return surfaceHeight - cardHeight
	}
	return 0
}

// cardGeometryFor resolves a card's placement and its four-edge borders. It is
// pure: every caller passes the output, surface and card sizes explicitly.
func cardGeometryFor(in cardGeometryInput) cardGeometry {
	geo := cardGeometry{Edge: in.Position}
	cardWidth, cardHeight := in.CardW, in.CardH
	if cardWidth < 0 {
		cardWidth = 0
	}
	if cardHeight < 0 {
		cardHeight = 0
	}
	surfaceWidth, surfaceHeight := in.SurfaceW, in.SurfaceH
	if surfaceWidth < cardWidth {
		surfaceWidth = cardWidth
	}
	if surfaceHeight < cardHeight {
		surfaceHeight = cardHeight
	}
	geo.Card = rect{w: cardWidth, h: cardHeight}
	surfaceX := int32(0)

	switch in.Position {
	case theme.BarLeft, theme.BarRight:
		geo.LayerAnchor = wl.AnchorTop
		geo.MarginTop = verticalCardTop(in.ScreenH, cardHeight, in.Anchor, in.AnchorY, in.HasAnchorY)
		geo.Card.y = 0
		if in.Position == theme.BarLeft {
			geo.LayerAnchor |= wl.AnchorLeft
			geo.MarginLeft = in.Offset
			geo.Card.x = 0
		} else {
			geo.LayerAnchor |= wl.AnchorRight
			geo.MarginRight = in.Offset
			geo.Card.x = cardSurfaceX(in.Position, in.Anchor, surfaceWidth, cardWidth)
		}
	default:
		geo.LayerAnchor = wl.AnchorLeft
		if in.Position == theme.BarTop {
			geo.LayerAnchor |= wl.AnchorTop
			geo.MarginTop = in.Offset
		} else {
			geo.LayerAnchor |= wl.AnchorBottom
			geo.MarginBottom = in.Offset
		}
		switch in.Anchor {
		case AnchorCenter:
			surfaceX = centeredLeft(in.ScreenW, surfaceWidth)
		case AnchorRight:
			surfaceX = in.ScreenW - surfaceWidth
			if surfaceX < 0 {
				surfaceX = 0
			}
		case AnchorAt:
			surfaceX = clampCardLeft(in.AnchorLeft, in.ScreenW, cardWidth)
		}
		geo.MarginLeft = surfaceX
		geo.Card.x = cardSurfaceX(in.Position, in.Anchor, surfaceWidth, cardWidth)
		geo.Card.y = cardSurfaceY(in.Position, surfaceHeight, cardHeight)
	}

	geo.Screen = rect{x: surfaceX + geo.Card.x, y: geo.MarginTop + geo.Card.y, w: cardWidth, h: cardHeight}
	switch in.Position {
	case theme.BarLeft:
		geo.Screen.x = in.Offset + geo.Card.x
	case theme.BarRight:
		if in.ScreenW > 0 {
			geo.Screen.x = in.ScreenW - in.Offset - cardWidth
		} else {
			geo.Screen.x = geo.Card.x
		}
	case theme.BarBottom:
		geo.Screen.y = in.ScreenH - in.Offset - cardHeight
	}

	if in.ScreenW > 0 {
		geo.FlushLeft = geo.Screen.x <= 0
		geo.FlushRight = geo.Screen.x+cardWidth >= in.ScreenW
	} else if !in.Position.Vertical() {
		// A surface without a known output still has an authoritative anchor:
		// a left or right section card is flush by construction.
		switch in.Anchor {
		case AnchorLeft:
			geo.FlushLeft = true
		case AnchorRight:
			geo.FlushRight = true
		case AnchorAt:
			geo.FlushLeft = in.AnchorLeft <= 0
			geo.FlushRight = false
		}
	}
	if in.ScreenH > 0 {
		geo.FlushTop = geo.Screen.y <= 0
		geo.FlushBottom = geo.Screen.y+cardHeight >= in.ScreenH
	}
	geo.Borders = cardBorders{
		top:    in.Position != theme.BarTop && !geo.FlushTop,
		right:  in.Position != theme.BarRight && !geo.FlushRight,
		bottom: in.Position != theme.BarBottom && !geo.FlushBottom,
		left:   in.Position != theme.BarLeft && !geo.FlushLeft,
	}
	return geo
}

// slideDelta is the card's displacement at progress: the full bar-normal travel
// at 0 (fully behind the bar) and zero at 1 (settled). It is clamped so a first
// frame still shows one pixel and keeps the animation frame-synced.
func slideDelta(progress float64, position theme.BarPosition, width, height int32) (dx, dy int32) {
	progress = math.Max(0, math.Min(1, progress))
	travel := height
	if position.Vertical() {
		travel = width
	}
	if progress >= 1 || travel <= 0 {
		return 0, 0
	}
	offset := int32(math.Round(float64(travel) * (1 - progress)))
	if offset > travel-1 {
		offset = travel - 1
	}
	if offset < 1 {
		offset = 1
	}
	switch position {
	case theme.BarTop:
		dy = -offset
	case theme.BarBottom:
		dy = offset
	case theme.BarLeft:
		dx = -offset
	case theme.BarRight:
		dx = offset
	}
	return dx, dy
}

// cardRects resolves the painted card and its clip plate in physical pixels for
// one draw state. draw paints through it and the blur region reuses it, so the
// frost can never drift from the card it belongs to.
func (m *Menu) cardRects(state *drawState, width, height, scale int32, progress float64) (rect, rect, bool) {
	contentWidth, contentHeight := state.cardWidth*scale, state.cardHeight*scale
	if contentWidth <= 0 || contentHeight <= 0 {
		return rect{}, rect{}, false
	}
	// The card is always its final size; only its offset along the bar-normal
	// axis changes. The surface can be larger than the card after a page swap,
	// so the card keeps its anchor and bar-side edges.
	dx, dy := slideDelta(progress, state.position, width, height)
	card := rect{
		x: cardSurfaceX(state.position, state.anchor, width, contentWidth),
		y: cardSurfaceY(state.position, height, contentHeight),
		w: contentWidth,
		h: contentHeight,
	}
	card.x += dx
	card.y += dy

	if state.prompt != nil || state.confirm != nil {
		// The focused prompt and the confirmation are compact sub-cards at the
		// seam. They ride the same slide, so a list-height card never appears
		// behind them.
		promptRatio := m.promptProgressValue()
		promptBase := promptCardBaseHeight(state.prompt != nil && state.prompt.error != "")
		if state.confirm != nil {
			promptBase = confirmCardBaseHeight(state.confirm.detail != "")
		}
		promptHeight := (promptBase + state.barTopPad + state.barBottomPad) * scale
		h := promptHeight
		if !state.closing {
			h = int32(math.Round(float64(contentHeight)*(1-promptRatio) + float64(promptHeight)*promptRatio))
			if h < 1 {
				h = 1
			}
		}
		card.h = h
		card.y = cardSurfaceY(state.position, height, h)
		card.y += dy
	}
	if card.w <= 0 || card.h <= 0 {
		return rect{}, rect{}, false
	}
	// A page swap with a size change draws the plate at the interpolated size
	// while the content keeps its final frame; both are anchored at the card's
	// right and bar-side edges, and the plate is the clip.
	plate := card
	if pageW := int32(m.pageW.Load()); pageW > 0 {
		pageH := int32(m.pageH.Load())
		plate = rect{
			x: cardSurfaceX(state.position, state.anchor, width, pageW*scale),
			y: cardSurfaceY(state.position, height, pageH*scale),
			w: pageW * scale,
			h: pageH * scale,
		}
		plate.x += dx
		plate.y += dy
	}
	if plate.w <= 0 || plate.h <= 0 {
		return rect{}, rect{}, false
	}
	return card, plate, true
}

// blurRegion is the popup's blur region for one commit: the painted rounded
// card intersected with the animated clip plate and surface, in physical pixels.
// A closed or still-hidden card returns nothing, which the surface turns into
// an empty region and a vanished effect.
func (m *Menu) blurRegion(width, height, scale int32) []wl.InputRect {
	if theme.SurfaceOpacity.Load() >= uint32(theme.SurfaceOpacityOpaque) {
		return nil
	}
	state := m.drawState.Load()
	progress := m.progressValue()
	if state == nil || progress <= 0 {
		return nil
	}
	if scale < 1 {
		scale = 1
	}
	card, plate, ok := m.cardRects(state, width, height, scale, progress)
	if !ok {
		return nil
	}
	logicalCard, ok := wl.InwardLogicalRect(card.x, card.y, card.w, card.h, scale)
	if !ok {
		return nil
	}
	tl, tr, br, bl := cardCornerRadii(state.borders, 1)
	rects := wl.RoundedBlurRects(logicalCard.X, logicalCard.Y, logicalCard.Width, logicalCard.Height, tl, tr, br, bl)
	wl.ScaleInputRectsInPlace(rects, scale)
	return wl.ClipInputRects(rects, plate.x, plate.y, plate.w, plate.h)
}

// cardCornerRadii returns the per-corner radius for one card. A corner rounds
// only when both of its edges are free: the bar-attached edge, and any edge
// flush with the monitor, stays square so the card meets both with no
// see-through notch.
func cardCornerRadii(borders cardBorders, scale int32) (tl, tr, br, bl int32) {
	r := theme.MenuCardRadiusValue() * scale
	if borders.top && borders.left {
		tl = r
	}
	if borders.top && borders.right {
		tr = r
	}
	if borders.bottom && borders.right {
		br = r
	}
	if borders.bottom && borders.left {
		bl = r
	}
	return
}

// drawCardBorder paints the card's 1 px hairline on its visible edges only. A
// bar-attached or flush monitor edge stays borderless: the stroked rectangle is
// expanded by the border width on those sides and clipped away again, so no
// line falls between the card and the bar or inside the screen boundary. It
// runs after the content so no row or divider can overwrite it.
func drawCardBorder(canvas *render.Canvas, card rect, borders cardBorders, tl, tr, br, bl, border int32) {
	if border <= 0 {
		return
	}
	x, y, w, h := card.x, card.y, card.w, card.h
	if !borders.left {
		x -= border
		w += border
	}
	if !borders.right {
		w += border
	}
	if !borders.top {
		y -= border
		h += border
	}
	if !borders.bottom {
		h += border
	}
	clipX, clipY, clipW, clipH := card.x, card.y, card.w, card.h
	if !borders.left {
		clipX += border
		clipW -= border
	}
	if !borders.right {
		clipW -= border
	}
	if !borders.top {
		clipY += border
		clipH -= border
	}
	if !borders.bottom {
		clipH -= border
	}
	if clipW <= 0 || clipH <= 0 {
		return
	}
	canvas.SetClip(clipX, clipY, clipW, clipH)
	canvas.StrokeRoundRectCorners(x, y, w, h, tl, tr, br, bl, border, theme.MenuDivider)
}

// drawMenuBoxPanel paints one boxed group's rounded panel and hairline. The
// group is drawn before its rows so a multi-row box has one seamless perimeter.
// roundTop/roundEnd square an edge that is cut by the scroll offset or left
// open at the end of the list.
func drawMenuBoxPanel(canvas *render.Canvas, x, top, height, width int32, fill color.RGBA, scale int32, roundTop, roundEnd, accent bool, withContent func(color.RGBA) color.RGBA) {
	if width <= 0 || height <= 0 {
		return
	}
	radius := theme.MenuPanelRadiusValue() * scale
	tl, tr, br, bl := radius, radius, radius, radius
	if !roundTop {
		tl, tr = 0, 0
	}
	if !roundEnd {
		br, bl = 0, 0
	}
	if accent {
		// Active block: one neutral raised wash with no left rail and no
		// outline, so the active state stays a calm surface in the monochrome
		// palette rather than a coloured sidebar.
		canvas.FillRoundRectCorners(x, top, width, height, tl, tr, br, bl,
			withContent(theme.MenuBoxActiveFill))
		return
	}
	if fill.A != 0 {
		// A translucent glass fill and its hairline resolve in one pass so the
		// curved edge never accumulates double coverage.
		canvas.FillAndStrokeRoundRect(x, top, width, height, tl, tr, br, bl,
			theme.MenuBorderWidth*scale, withContent(fill), withContent(theme.MenuDivider))
		return
	}
	canvas.StrokeRoundRectCorners(x, top, width, height, tl, tr, br, bl,
		theme.MenuBorderWidth*scale, withContent(theme.MenuDivider))
}

// cardRectLocked is the card's rectangle in surface-local logical pixels at the
// current slide progress. The card is always its final size and keeps the
// surface's attached and bar-side edges, which can be larger than the card
// after a page swap.
func (m *Menu) cardRectLocked() rect {
	surfaceWidth, surfaceHeight := m.surfaceW, m.surfaceH
	if surfaceWidth < m.cardWidth {
		surfaceWidth = m.cardWidth
	}
	if surfaceHeight < m.height {
		surfaceHeight = m.height
	}
	geo := m.cardGeometryLockedFor(surfaceWidth, surfaceHeight, m.cardWidth, m.height)
	dx, dy := slideDelta(m.progressValue(), m.placement.Position, surfaceWidth, surfaceHeight)
	geo.Card.x += dx
	geo.Card.y += dy
	return geo.Card
}

// screenSizeLocked is the output's logical size. A menu without an output (a
// unit test) reports zero, which skips monitor-flush border suppression.
func (m *Menu) screenSizeLocked() (width, height int32) {
	if m.output == nil || m.scale <= 0 {
		return 0, 0
	}
	info := m.output.Snapshot()
	return info.Width / m.scale, info.Height / m.scale
}

// availableCardHeight is the output height a card may use. A side bar runs
// along the side, so it reserves no vertical strip; a top or bottom bar takes
// its full reach off the height.
func (m *Menu) availableCardHeight(outputHeight int32) int32 {
	if outputHeight <= 0 {
		return 0
	}
	if m.placement.Position.Vertical() {
		return outputHeight - 8
	}
	return outputHeight - m.placement.Offset() - 8
}

// cardGeometryLockedFor resolves the shared four-edge geometry for an explicit
// surface and card size. Every positioning path goes through it.
func (m *Menu) cardGeometryLockedFor(surfaceWidth, surfaceHeight, cardWidth, cardHeight int32) cardGeometry {
	screenWidth, screenHeight := m.screenSizeLocked()
	return cardGeometryFor(cardGeometryInput{
		Position:   m.placement.Position,
		Offset:     m.placement.Offset(),
		Anchor:     m.anchor,
		AnchorLeft: m.anchorLeft,
		AnchorY:    m.anchorY,
		HasAnchorY: m.hasAnchorY,
		ScreenW:    screenWidth,
		ScreenH:    screenHeight,
		SurfaceW:   surfaceWidth,
		SurfaceH:   surfaceHeight,
		CardW:      cardWidth,
		CardH:      cardHeight,
	})
}

// settledGeometryLocked is the current card's geometry at its final size.
func (m *Menu) settledGeometryLocked() cardGeometry {
	return m.cardGeometryLockedFor(m.surfaceW, m.surfaceH, m.cardWidth, m.height)
}

// anchoredLeft is the card's final left edge for a layout section. Left and
// right attach flush to the output's monitor edge, centre is the output centre,
// and a card as wide as or wider than the output is clamped to x=0.
func anchoredLeft(anchor Anchor, screenWidth, cardWidth int32) int32 {
	if screenWidth <= 0 || cardWidth >= screenWidth {
		return 0
	}
	switch anchor {
	case AnchorLeft:
		return 0
	case AnchorCenter:
		return (screenWidth - cardWidth) / 2
	default:
		return screenWidth - cardWidth
	}
}

// clampCardLeft clamps a requested screen x so the card stays on the output.
// An unknown width keeps the requested x instead of guessing an edge.
func clampCardLeft(left, screenWidth, cardWidth int32) int32 {
	if left < 0 {
		left = 0
	}
	if screenWidth <= 0 {
		return left
	}
	limit := screenWidth - cardWidth
	if limit < 0 {
		return 0
	}
	if left > limit {
		return limit
	}
	return left
}

// settledLeft is the card's final left edge in logical screen pixels. A side
// bar attaches the card flush to the bar's inner edge.
func (m *Menu) settledLeft(screenWidth int32) int32 {
	if m.placement.Position == theme.BarLeft {
		return m.placement.Offset()
	}
	if m.placement.Position == theme.BarRight {
		if screenWidth <= 0 {
			return 0
		}
		return clampCardLeft(screenWidth-m.placement.Offset()-m.cardWidth, screenWidth, m.cardWidth)
	}
	if m.anchor == AnchorAt {
		return clampCardLeft(m.anchorLeft, screenWidth, m.cardWidth)
	}
	return anchoredLeft(m.anchor, screenWidth, m.cardWidth)
}

func centeredLeft(screenWidth, cardWidth int32) int32 {
	x := (screenWidth - cardWidth) / 2
	if x < 0 {
		x = 0
	}
	if x+cardWidth > screenWidth {
		x = screenWidth - cardWidth
		if x < 0 {
			x = 0
		}
	}
	return x
}

func sameItems(a, b []Item) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !reflect.DeepEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

// sliderTrackX returns the mute box's left edge and the track's left edge and
// width for a Slider row, relative to the card's left edge. The drawing and hit
// testing share it so the glyph, track and percent always agree.
func sliderTrackX(cardWidth, percentWidth, iconColumn int32) (muteX, trackX, trackWidth int32) {
	muteX = theme.MenuTextIndent
	trackX = muteX + iconColumn + theme.MenuIconGap
	right := cardWidth - theme.MenuTextIndent - percentWidth
	if percentWidth > 0 {
		right -= theme.MenuIconGap
	}
	trackWidth = right - trackX
	if trackWidth < 1 {
		trackWidth = 1
	}
	return muteX, trackX, trackWidth
}

// progressTrack is the seek track's logical rect: the card's text column, from
// the 16 px content indent to the matching right inset.
func progressTrack(cardWidth int32) (left, width int32) {
	left = theme.MenuTextIndent
	width = cardWidth - 2*theme.MenuTextIndent
	if width < 1 {
		width = 1
	}
	return left, width
}

// progressFromX maps a logical x inside the card to 0-100.
func progressFromX(x, cardWidth int32) int {
	left, width := progressTrack(cardWidth)
	percent := int(math.Round(float64(x-left) / float64(width) * 100))
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

// trailingWidth measures a right-aligned value in logical pixels. A nil face
// set is only possible in tests that do not draw.
func (m *Menu) trailingWidth(item Item) int32 {
	if item.Trailing == "" || m.faces == nil {
		return 0
	}
	width := int32(m.faces.MeasureStringBold(item.Trailing))
	if m.scale > 1 {
		width /= m.scale
	}
	return width
}

// levelRowIndexByID is the Slider row with this ID, or -1.
func levelRowIndexByID(items []Item, id string) int32 {
	for index := range items {
		if items[index].Slider && items[index].ID == id {
			return int32(index)
		}
	}
	return -1
}

func progressRowIndexByID(items []Item, id string) int32 {
	for index := range items {
		if items[index].Progress && items[index].ID == id {
			return int32(index)
		}
	}
	return -1
}

// levelFromX maps a pointer x to a whole percentage across a 0-100 slider. The
// left edge is 0, the right edge is 100, and everything outside clamps.
func levelFromX(x, left, width int32) int {
	if width <= 0 {
		return 0
	}
	percent := int(math.Round(float64(x-left) / float64(width) * 100))
	if percent < 0 {
		return 0
	}
	if percent > 100 {
		return 100
	}
	return percent
}

// sliderBounds returns a slider's logical value range. A zero pair keeps the
// original 0..100 volume behaviour.
func sliderBounds(item Item) (min, max int) {
	min, max = item.SliderMin, item.SliderMax
	if min == 0 && max == 0 {
		return 0, 100
	}
	if max <= min {
		max = min + 1
	}
	return min, max
}

// sliderMarkAllowed reports whether a mark is a selectable stop.
func sliderMarkAllowed(item Item, value int) bool {
	if len(item.SliderAllowed) == 0 {
		return true
	}
	for _, allowed := range item.SliderAllowed {
		if allowed == value {
			return true
		}
	}
	return false
}

// sliderSnapValue clamps and snaps a requested value to the step or the exact
// hardware-supported list. SliderAllowed wins over SliderStep.
func sliderSnapValue(item Item, value int) int {
	min, max := sliderBounds(item)
	if value < min {
		value = min
	}
	if value > max {
		value = max
	}
	if len(item.SliderAllowed) > 0 {
		best := value
		bestDistance := -1
		for _, allowed := range item.SliderAllowed {
			if allowed < min || allowed > max {
				continue
			}
			distance := allowed - value
			if distance < 0 {
				distance = -distance
			}
			if bestDistance < 0 || distance < bestDistance {
				best, bestDistance = allowed, distance
			}
		}
		return best
	}
	if step := item.SliderStep; step > 1 {
		value = min + int(math.Round(float64(value-min)/float64(step)))*step
		if value < min {
			value = min
		}
		if value > max {
			value = max
		}
	}
	return value
}

// sliderFromX maps a track position to a snapped value.
func sliderFromX(x, left, width int32, item Item) int {
	min, max := sliderBounds(item)
	if width <= 0 || max <= min {
		return min
	}
	fraction := float64(x-left) / float64(width)
	if fraction < 0 {
		fraction = 0
	} else if fraction > 1 {
		fraction = 1
	}
	value := min + int(math.Round(fraction*float64(max-min)))
	return sliderSnapValue(item, value)
}

// sliderStepValue moves one wheel notch through the allowed stops or by the
// configured step.
func sliderStepValue(item Item, notches int) int {
	if notches == 0 {
		return item.Level
	}
	if len(item.SliderAllowed) > 0 {
		allowed := append([]int(nil), item.SliderAllowed...)
		sort.Ints(allowed)
		index := 0
		bestDistance := -1
		for i, value := range allowed {
			distance := value - item.Level
			if distance < 0 {
				distance = -distance
			}
			if bestDistance < 0 || distance < bestDistance {
				index, bestDistance = i, distance
			}
		}
		index += notches
		if index < 0 {
			index = 0
		}
		if index >= len(allowed) {
			index = len(allowed) - 1
		}
		return allowed[index]
	}
	step := item.SliderStep
	if step < 1 {
		step = 1
	}
	return sliderSnapValue(item, item.Level+notches*step)
}

// markedSliderTrackX returns the track horizontal geometry in the same unit as
// cardWidth/inset. The 14 logical px side padding scales exactly once.
func markedSliderTrackX(cardWidth, inset, scale int32) (left, width int32) {
	if scale < 1 {
		scale = 1
	}
	side := 14 * scale
	left = inset + side
	width = cardWidth - 2*left
	if width < 1 {
		width = 1
	}
	return left, width
}

// markedSliderGeometryLocked returns the physical track horizontal geometry
// and maps x into the same snapped value the renderer shows at 1x or HiDPI.
func (m *Menu) markedSliderValueAtLocked(item Item, card rect, x int32) (value int, left, width int32) {
	scale := m.scale
	if scale < 1 {
		scale = 1
	}
	left, width = markedSliderTrackX(card.w*scale, m.boxInsetValue()*scale, scale)
	physicalLeft := card.x*scale + left
	return sliderFromX(x*scale, physicalLeft, width, item), left, width
}
