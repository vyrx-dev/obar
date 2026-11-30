package notify

import (
	"log"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// Rect is one logical-pixel rectangle in a strip's surface space.
type Rect struct {
	X, Y, W, H int32
}

func (r Rect) contains(x, y int32) bool {
	return x >= r.X && y >= r.Y && x < r.X+r.W && y < r.Y+r.H
}

// ActionBox is one clickable action button under a toast's body.
type ActionBox struct {
	Rect
	Key   string
	Label string
}

// ToastLayout is one toast with its position and pre-fitted text. Text is
// fitted during Sync on the main loop, so drawing never measures a whole line.
type ToastLayout struct {
	Toast
	X, Y       int32
	W, H       int32
	AppText    string
	TitleText  string
	BodyText   []string
	Actions    []ActionBox
	Close      Rect
	EnterStart time.Time
}

// StripState is the immutable snapshot a strip surface draws. It is replaced
// atomically on the main loop; the draw path never takes a lock and never
// touches the model.
type StripState struct {
	Toasts        []ToastLayout
	Faces         *render.FaceSet
	Scale         int32
	Placement     theme.BarPosition
	HoveredID     uint32
	HoveredAction string
	Height        int32
}

// Target is one output the strips are drawn on.
type Target struct {
	Output *wl.Output
	Info   wl.OutputInfo
	Faces  *render.FaceSet
}

// Surface is one output's notification strip. Configure replaces the immutable
// state, resizes when the stack height changed, and maps the strip. Hide and
// Destroy release its buffers.
type Surface interface {
	Configure(state *StripState)
	Hide()
	Destroy()
	Repaint()
}

// Factory creates one output's strip. Production is NewStrip; tests inject
// fakes so the group's lifecycle runs without Wayland.
type Factory func(output *wl.Output, info wl.OutputInfo, placement theme.BarPlacement, state *StripState) (Surface, error)

// EventKind is a pointer event forwarded from a strip to the main loop.
type EventKind int

const (
	// EventHover reports that the toast or action under the pointer changed.
	EventHover EventKind = iota
	// EventPress reports one hit-tested click.
	EventPress
)

// InteractionKind is what a click on a toast asked for.
type InteractionKind int

const (
	// InteractionDismiss closes the toast without invoking an action.
	InteractionDismiss InteractionKind = iota
	// InteractionDefault invokes the "default" action.
	InteractionDefault
	// InteractionAction invokes the named action button.
	InteractionAction
)

// Interaction is one settled click, ready for the main loop to apply.
type Interaction struct {
	Output *wl.Output
	ID     uint32
	Kind   InteractionKind
	Action string
}

// Event is the one message a strip's pointer callbacks post. Coordinates are
// resolved on the dispatch goroutine against the atomic strip state, so a burst
// of motion only posts when the hover target really changes.
type Event struct {
	Kind           EventKind
	Output         *wl.Output
	HoverID        uint32
	HoverAction    string
	Interaction    Interaction
	HasInteraction bool
}

// Group owns one strip per output and the visible-stack animation clocks. It
// runs on the main loop except for Draw and the pointer hit tests, which read
// only the atomic strip state.
type Group struct {
	factory       Factory
	placement     theme.BarPlacement
	strips        map[*wl.Output]*stripEntry
	hoveredID     uint32
	hoveredAction string
	entered       map[uint32]time.Time
	closed        bool

	lastFailure string
}

type stripEntry struct {
	surface Surface
	info    wl.OutputInfo
	scale   int32
	state   *StripState
}

// NewGroup returns an empty group; no surface is created until the first toast.
func NewGroup(factory Factory, placement theme.BarPlacement) *Group {
	return &Group{
		factory:   factory,
		placement: placement,
		strips:    make(map[*wl.Output]*stripEntry),
		entered:   make(map[uint32]time.Time),
	}
}

// Sync rebuilds every output's strip from the visible toasts. It destroys
// strips whose output disappeared or whose strip has no toast left, and
// recreates a strip when its output's scale or geometry changed.
func (g *Group) Sync(targets []Target, visible []Toast, now time.Time) {
	if g.closed {
		return
	}
	if len(targets) == 0 {
		g.destroyStrips()
		return
	}

	wanted := make(map[*wl.Output]Target, len(targets))
	for _, target := range targets {
		if target.Output != nil {
			wanted[target.Output] = target
		}
	}
	for output, entry := range g.strips {
		target, present := wanted[output]
		if !present || target.Info.Scale != entry.info.Scale ||
			target.Info.Width != entry.info.Width || target.Info.Height != entry.info.Height {
			entry.surface.Destroy()
			delete(g.strips, output)
		}
	}

	if len(visible) == 0 {
		g.destroyStrips()
		g.entered = make(map[uint32]time.Time)
		return
	}

	live := make(map[uint32]bool, len(visible))
	for index := range visible {
		id := visible[index].ID
		live[id] = true
		if _, ok := g.entered[id]; !ok {
			g.entered[id] = now
		}
	}
	for id := range g.entered {
		if !live[id] {
			delete(g.entered, id)
		}
	}

	for output, target := range wanted {
		scale := target.Info.Scale
		if scale < 1 {
			scale = 1
		}
		state := buildStripState(target.Faces, scale, g.placement.Position, visible, g.entered, now)
		state.HoveredID = g.hoveredID
		state.HoveredAction = g.hoveredAction

		entry := g.strips[output]
		if entry == nil {
			created, err := g.factory(output, target.Info, g.placement, state)
			if err != nil {
				g.logFailure(err)
				continue
			}
			created.Configure(state)
			g.strips[output] = &stripEntry{surface: created, info: target.Info, scale: scale, state: state}
			continue
		}
		entry.state = state
		entry.surface.Configure(state)
	}
}

// SetHover records the toast and action under the pointer and repaints every
// strip, so the hover band and the paused deadline agree on every output.
func (g *Group) SetHover(id uint32, action string) bool {
	if g.hoveredID == id && g.hoveredAction == action {
		return false
	}
	g.hoveredID, g.hoveredAction = id, action
	for _, entry := range g.strips {
		if entry.state == nil {
			continue
		}
		// Draw reads the stored state lock-free. Publishing a shallow copy
		// keeps the hover band race-free without rebuilding the toast layout.
		next := *entry.state
		next.HoveredID = id
		next.HoveredAction = action
		entry.state = &next
		entry.surface.Configure(&next)
	}
	return true
}

// Hovered returns the current hover target.
func (g *Group) Hovered() (uint32, string) { return g.hoveredID, g.hoveredAction }

// Repaint redraws every visible strip in place after the global opacity
// changes. A hidden group owns no strip.
func (g *Group) Repaint() {
	if g.closed {
		return
	}
	for _, entry := range g.strips {
		entry.surface.Repaint()
	}
}

// SetPlacement recreates every strip on the new bar edge on the next Sync.
func (g *Group) SetPlacement(placement theme.BarPlacement) {
	if g.closed || placement == g.placement {
		return
	}
	g.placement = placement
	g.destroyStrips()
}

// Remove destroys one output's strip. It is safe for an output that never had
// a notification.
func (g *Group) Remove(output *wl.Output) {
	if entry := g.strips[output]; entry != nil {
		entry.surface.Destroy()
		delete(g.strips, output)
	}
}

// Close destroys every strip. The model's timer is stopped by Manager.Close.
func (g *Group) Close() {
	if g.closed {
		return
	}
	g.closed = true
	g.destroyStrips()
}

// Visible reports whether any strip is mapped.
func (g *Group) Visible() bool { return len(g.strips) > 0 }

func (g *Group) destroyStrips() {
	for output, entry := range g.strips {
		entry.surface.Destroy()
		delete(g.strips, output)
	}
}

func (g *Group) logFailure(err error) {
	if g.lastFailure == err.Error() {
		return
	}
	g.lastFailure = err.Error()
	log.Printf("obar: notifications: %v", err)
}

// buildStripState lays the stack out opposite the bar. Newest sits at the
// screen edge and older toasts push away with a 12 px gap. The strip keeps one
// 12 px travel band on the screen-facing side so the enter/close motion never
// resizes a buffer.
func buildStripState(faces *render.FaceSet, scale int32, position theme.BarPosition, visible []Toast, entered map[uint32]time.Time, now time.Time) *StripState {
	if scale < 1 {
		scale = 1
	}
	state := &StripState{
		Faces:     faces,
		Scale:     scale,
		Placement: position,
	}
	layouts := make([]ToastLayout, 0, len(visible))
	total := int32(0)
	for _, toast := range visible {
		layout := layoutToast(faces, scale, toast)
		layout.EnterStart = entered[toast.ID]
		layouts = append(layouts, layout)
		total += layout.H
	}
	if len(layouts) > 1 {
		total += theme.NotifyGap * int32(len(layouts)-1)
	}

	if position == theme.BarTop {
		// Opposite a top bar the stack is anchored to the bottom, newest at
		// the bottom edge. Fill y from the bottom upwards.
		y := total
		for index := range layouts {
			y -= layouts[index].H
			layouts[index].Y = y
			if index != len(layouts)-1 {
				y -= theme.NotifyGap
			}
		}
	} else {
		y := int32(0)
		for index := range layouts {
			layouts[index].Y = y
			y += layouts[index].H + theme.NotifyGap
		}
	}
	if position != theme.BarTop {
		for index := range layouts {
			layouts[index].Y += theme.NotifyTravel
		}
	}

	state.Toasts = layouts
	state.Height = total + theme.NotifyTravel
	return state
}

// layoutToast computes one toast's height, fitted text and hit boxes in logical
// pixels. Faces are loaded at the output scale, so their measurements are
// divided back to logical units to keep hit testing independent of HiDPI.
func layoutToast(faces *render.FaceSet, scale int32, toast Toast) ToastLayout {
	if scale < 1 {
		scale = 1
	}
	layout := ToastLayout{
		Toast: toast,
		W:     theme.NotifyWidth,
	}
	measure := func(face *render.Face, text string, width int32) string {
		if face == nil {
			return text
		}
		logicalWidth := func(candidate string) int { return face.MeasureString(candidate) / int(scale) }
		if width <= 0 {
			return ""
		}
		return fitLine(logicalWidth, text, int(width))
	}
	titleWidth := theme.NotifyWidth - theme.NotifyTextIndent - theme.NotifyPadding - theme.NotifyCloseBox - 6
	bodyWidth := theme.NotifyWidth - theme.NotifyTextIndent - theme.NotifyPadding

	var tinyFace, boldFace, smallFace *render.Face
	if faces != nil {
		tinyFace, boldFace, smallFace = faces.Tiny, faces.Bold, faces.Small
	}
	appLine := int32(0)
	if toast.AppName != "" {
		layout.AppText = measure(tinyFace, toast.AppName, titleWidth)
		appLine = theme.NotifyAppLine
	}
	titleLine := int32(0)
	if toast.Summary != "" {
		layout.TitleText = measure(boldFace, toast.Summary, titleWidth)
		titleLine = theme.NotifyTitleLine
	}
	for _, line := range toast.Body {
		if line == "" {
			layout.BodyText = append(layout.BodyText, "")
			continue
		}
		layout.BodyText = append(layout.BodyText, measure(smallFace, line, bodyWidth))
	}

	textHeight := appLine + titleLine + int32(len(layout.BodyText))*theme.NotifyBodyLine
	contentHeight := textHeight
	if contentHeight < theme.NotifyImageSize {
		contentHeight = theme.NotifyImageSize
	}

	buttons := actionButtons(faces, scale, toast.Actions, contentHeight)
	actionHeight := int32(0)
	if len(buttons) > 0 {
		actionHeight = 8 + theme.NotifyActionHeight
	}
	layout.Actions = buttons
	layout.H = theme.NotifyPadding + contentHeight + actionHeight + theme.NotifyPadding
	layout.Close = Rect{
		X: theme.NotifyWidth - theme.NotifyPadding - theme.NotifyCloseBox,
		Y: theme.NotifyPadding,
		W: theme.NotifyCloseBox,
		H: theme.NotifyCloseBox,
	}
	return layout
}

// actionButtons lays the buttons out right-aligned on one 28 px row, 8 px under
// the body. "default" is the body click, not a button.
func actionButtons(faces *render.FaceSet, scale int32, actions []Action, contentHeight int32) []ActionBox {
	if len(actions) == 0 {
		return nil
	}
	y := theme.NotifyPadding + contentHeight + 8
	right := theme.NotifyWidth - theme.NotifyPadding
	var boxes []ActionBox
	for index := len(actions) - 1; index >= 0; index-- {
		action := actions[index]
		if action.Key == "default" {
			continue
		}
		label := action.Label
		if label == "" {
			label = action.Key
		}
		width := int32(0)
		if faces != nil && faces.Bold != nil {
			width = int32(faces.Bold.MeasureString(label)) / scale
		}
		width += 2 * theme.NotifyActionPad
		x := right - width
		if x < theme.NotifyPadding {
			x = theme.NotifyPadding
			width = right - x
			if faces != nil && faces.Bold != nil {
				label = fitLine(func(candidate string) int { return faces.Bold.MeasureString(candidate) / int(scale) },
					label, int(width-2*theme.NotifyActionPad))
			}
		}
		if width <= 0 || right <= theme.NotifyPadding {
			break
		}
		boxes = append([]ActionBox{{
			Rect:  Rect{X: x, Y: y, W: width, H: theme.NotifyActionHeight},
			Key:   action.Key,
			Label: label,
		}}, boxes...)
		right = x - theme.NotifyActionGap
	}
	return boxes
}

// hitInteraction resolves a click against one toast's layout. Body clicks use
// the default action when the client offered one.
func hitInteraction(toast ToastLayout, localX, localY int32) (InteractionKind, string, bool) {
	x := localX - toast.X
	y := localY - toast.Y
	if !(Rect{0, 0, toast.W, toast.H}).contains(x, y) {
		return InteractionDismiss, "", false
	}
	if toast.Close.contains(x, y) {
		return InteractionDismiss, "", true
	}
	for _, action := range toast.Actions {
		if action.contains(x, y) {
			return InteractionAction, action.Key, true
		}
	}
	if toast.HasAction("default") {
		return InteractionDefault, "default", true
	}
	return InteractionDismiss, "", true
}

// hoverTarget returns the toast and action under a strip-local point.
func hoverTarget(state *StripState, localX, localY int32) (uint32, string) {
	if state == nil {
		return 0, ""
	}
	for _, toast := range state.Toasts {
		if toast.Closing {
			continue
		}
		x := localX - toast.X
		y := localY - toast.Y
		if !(Rect{0, 0, toast.W, toast.H}).contains(x, y) {
			continue
		}
		for _, action := range toast.Actions {
			if action.contains(x, y) {
				return toast.ID, action.Key
			}
		}
		return toast.ID, ""
	}
	return 0, ""
}

// pressTarget returns the interaction under a strip-local point.
func pressTarget(state *StripState, localX, localY int32, button uint32) (Interaction, bool) {
	if state == nil {
		return Interaction{}, false
	}
	for _, toast := range state.Toasts {
		x := localX - toast.X
		y := localY - toast.Y
		if !(Rect{0, 0, toast.W, toast.H}).contains(x, y) {
			continue
		}
		if toast.Closing {
			return Interaction{}, false
		}
		if button != wl.BtnLeft {
			return Interaction{ID: toast.ID, Kind: InteractionDismiss}, true
		}
		kind, action, ok := hitInteraction(toast, localX, localY)
		if !ok {
			return Interaction{}, false
		}
		return Interaction{ID: toast.ID, Kind: kind, Action: action}, true
	}
	return Interaction{}, false
}

// enterProgress is the eased 0..1 enter position of one toast. A toast that has
// been visible for the full 160 ms sits at 1.
func enterProgress(toast ToastLayout, now time.Time) float64 {
	if toast.EnterStart.IsZero() {
		return 1
	}
	elapsed := now.Sub(toast.EnterStart)
	if elapsed <= 0 {
		return 0
	}
	if elapsed >= theme.NotifyEnterDuration {
		return 1
	}
	return float64(elapsed) / float64(theme.NotifyEnterDuration)
}

// closeProgress is the eased 0..1 exit position; 1 means fully gone toward the
// screen edge.
func closeProgress(toast ToastLayout, now time.Time) float64 {
	if !toast.Closing {
		return 0
	}
	elapsed := now.Sub(toast.ClosingSince)
	if elapsed <= 0 {
		return 0
	}
	if elapsed >= theme.NotifyCloseDuration {
		return 1
	}
	return float64(elapsed) / float64(theme.NotifyCloseDuration)
}
