package notify

import (
	"fmt"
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

// ActionBox is one clickable action button under a toast's text.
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
	TitleText  string
	BodyText   []string
	TitleY     int32
	BodyY      int32
	ImageY     int32
	Accent     Rect
	Actions    []ActionBox
	EnterStart time.Time
}

// StripState is the immutable snapshot a strip surface draws. It is replaced
// atomically on the main loop; the draw path never takes a lock and never
// touches the model.
type StripState struct {
	Toasts        []ToastLayout
	Faces         *render.FaceSet
	Scale         int32
	HoveredID     uint32
	HoveredAction string
	Width         int32
	Height        int32

	OverflowRect    Rect
	OverflowText    string
	OverflowCount   int
	HoveredOverflow bool
}

// Target is one output the strips are drawn on.
type Target struct {
	Output *wl.Output
	Info   wl.OutputInfo
	Faces  *render.FaceSet
}

// Surface is one output's notification strip. Configure replaces the immutable
// state, resizes when the stack height changed, and maps the strip. Destroy
// releases its buffers.
type Surface interface {
	Configure(state *StripState)
	Destroy()
	Repaint()
}

// Factory creates one output's strip. Production is NewStrip; tests inject
// fakes so the group's lifecycle runs without Wayland.
type Factory func(output *wl.Output, info wl.OutputInfo, placement theme.OverlayPlacement, state *StripState) (Surface, error)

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
	// InteractionOverflow opens the Notification Center to reveal hidden notifications.
	InteractionOverflow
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
	HoverOverflow  bool
	Interaction    Interaction
	HasInteraction bool
}

// Group owns one strip per output and the visible-stack animation clocks. It
// runs on the main loop except for Draw and the pointer hit tests, which read
// only the atomic strip state.
type Group struct {
	factory         Factory
	placement       theme.OverlayPlacement
	strips          map[*wl.Output]*stripEntry
	hoveredID       uint32
	hoveredAction   string
	hoveredOverflow bool
	// hoveredOutput names the strip that owns the hover, so destroying that
	// strip can clear the paused toast deadline instead of leaving it frozen.
	hoveredOutput *wl.Output
	onHoverReset  func()
	entered       map[uint32]time.Time
	closed        bool

	lastFailure string
}

type stripEntry struct {
	surface Surface
	info    wl.OutputInfo
	state   *StripState
}

// NewGroup returns an empty group; no surface is created until the first toast.
func NewGroup(factory Factory, placement theme.OverlayPlacement) *Group {
	return &Group{
		factory:   factory,
		placement: placement,
		strips:    make(map[*wl.Output]*stripEntry),
		entered:   make(map[uint32]time.Time),
	}
}

// Sync rebuilds every output's strip from the visible toasts with no hidden
// overflow.
func (g *Group) Sync(targets []Target, visible []Toast, now time.Time) {
	g.SyncWithOverflow(targets, visible, 0, now)
}

// SyncWithOverflow rebuilds every output's strip from the visible toasts and
// the number hidden behind the "+N more" pill. It destroys strips whose output
// disappeared or whose strip has no toast left, and recreates a strip when its
// output's scale or geometry changed.
func (g *Group) SyncWithOverflow(targets []Target, visible []Toast, hidden int, now time.Time) {
	if g.closed {
		return
	}
	if hidden < 0 {
		hidden = 0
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
			g.clearHoverFor(output)
			entry.surface.Destroy()
			delete(g.strips, output)
		}
	}

	if len(visible) == 0 {
		g.destroyStrips()
		g.entered = make(map[uint32]time.Time)
		g.hoveredOverflow = false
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
		state := buildStripState(target.Faces, scale, g.placement.Edge(), visible, hidden, g.entered)
		state.HoveredID = g.hoveredID
		state.HoveredAction = g.hoveredAction
		state.HoveredOverflow = g.hoveredOverflow

		entry := g.strips[output]
		if entry == nil {
			created, err := g.factory(output, target.Info, g.placement, state)
			if err != nil {
				g.logFailure(err)
				continue
			}
			created.Configure(state)
			g.strips[output] = &stripEntry{surface: created, info: target.Info, state: state}
			continue
		}
		entry.state = state
		entry.surface.Configure(state)
	}
	if hidden == 0 {
		g.hoveredOverflow = false
	}
}

// SetHover records the toast and action under the pointer and repaints every
// strip, so the hover band and the paused deadline agree on every output.
func (g *Group) SetHover(id uint32, action string) bool {
	return g.SetHoverState(id, action, false)
}

// SetHoverState records the toast and overflow pill under the pointer without
// a strip owner. Production hover events use SetHoverStateAt so destroying the
// owning strip can clear the paused deadline.
func (g *Group) SetHoverState(id uint32, action string, overflow bool) bool {
	return g.setHover(nil, id, action, overflow)
}

// SetHoverStateAt records the toast, action and overflow pill under the pointer
// and names the strip that owns the hover. It repaints every strip so the hover
// band and the paused deadline agree on every output.
func (g *Group) SetHoverStateAt(output *wl.Output, id uint32, action string, overflow bool) bool {
	return g.setHover(output, id, action, overflow)
}

func (g *Group) setHover(output *wl.Output, id uint32, action string, overflow bool) bool {
	if id == 0 {
		output = nil
	}
	if g.hoveredID == id && g.hoveredAction == action && g.hoveredOverflow == overflow && g.hoveredOutput == output {
		return false
	}
	g.hoveredID, g.hoveredAction, g.hoveredOverflow = id, action, overflow
	g.hoveredOutput = output
	for _, entry := range g.strips {
		if entry.state == nil {
			continue
		}
		// Draw reads the stored state lock-free. Publishing a shallow copy
		// keeps the hover band race-free without rebuilding the toast layout.
		next := *entry.state
		next.HoveredID = id
		next.HoveredAction = action
		next.HoveredOverflow = overflow
		entry.state = &next
		entry.surface.Configure(&next)
	}
	return true
}

// SetHoverResetHandler installs the main-loop callback that clears the model's
// paused deadline when the owning strip disappears.
func (g *Group) SetHoverResetHandler(handler func()) {
	g.onHoverReset = handler
}

// clearHoverFor drops the global hover before its owning strip is destroyed.
func (g *Group) clearHoverFor(output *wl.Output) bool {
	if g.hoveredOutput != output || g.hoveredID == 0 {
		return false
	}
	g.hoveredID, g.hoveredAction, g.hoveredOverflow = 0, "", false
	g.hoveredOutput = nil
	if g.onHoverReset != nil {
		g.onHoverReset()
	}
	return true
}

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

// SetPlacement recreates every strip on the new overlay placement on the next
// Sync.
func (g *Group) SetPlacement(placement theme.OverlayPlacement) {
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
		g.clearHoverFor(output)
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

func (g *Group) destroyStrips() {
	if g.hoveredOutput != nil {
		g.clearHoverFor(g.hoveredOutput)
	}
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

// stripGeometry is the pure part of the layer surface setup: a right anchored
// strip 16 px in from the strip's own resolved screen edge, with one bounded
// toast area plus the 16 px settled inset. A strip that shares a horizontal
// bar's edge also clears the bar's offset. A right vertical bar pushes the
// whole strip left by the bar's offset on every notification position, so the
// strip never sits under the column and its own internal 16 px inset is not
// counted twice. A left vertical bar needs no horizontal shift because the
// strip already lives on the opposite right edge.
func stripGeometry(placement theme.OverlayPlacement) (anchor uint32, marginTop, marginBottom, marginRight int32) {
	anchor = wl.AnchorRight
	edge := placement.Edge()
	inset := theme.NotifyEdgeInset
	if placement.SameEdgeAsBar() {
		inset += placement.Bar.Offset()
	}
	if placement.Bar.Position == theme.BarRight {
		marginRight = placement.Bar.Offset()
	}
	if edge == theme.BarBottom {
		anchor |= wl.AnchorBottom
		marginBottom = inset
	} else {
		anchor |= wl.AnchorTop
		marginTop = inset
	}
	return anchor, marginTop, marginBottom, marginRight
}

// slideTravel is the horizontal distance a toast covers: from its settled left
// edge to the strip's right edge, i.e. outputWidth - settledX. The strip is
// flush with the output, so the strip's local right edge is the output's right
// edge.
func slideTravel(stripWidth, settledX int32) int32 {
	if stripWidth <= settledX {
		return 0
	}
	return stripWidth - settledX
}

// settledInputRects is the strip's input region: each toast's settled rectangle
// only. The travel band and the gaps stay click-through, and because the rects
// are the settled positions clicks work for the whole tween.
func settledInputRects(state *StripState) []wl.InputRect {
	if state == nil {
		return nil
	}
	rects := make([]wl.InputRect, 0, len(state.Toasts)+1)
	for _, toast := range state.Toasts {
		rects = append(rects, wl.InputRect{X: toast.X, Y: toast.Y, Width: toast.W, Height: toast.H})
	}
	if state.OverflowCount > 0 && state.OverflowRect.W > 0 && state.OverflowRect.H > 0 {
		rects = append(rects, wl.InputRect{
			X:      state.OverflowRect.X,
			Y:      state.OverflowRect.Y,
			Width:  state.OverflowRect.W,
			Height: state.OverflowRect.H,
		})
	}
	return rects
}

// buildStripState lays the stack out from the strip's own resolved screen
// edge: newest sits at that edge and older toasts push away with a 10 px gap.
// Each toast is content-measured and right-aligned inside the fixed 340 px
// strip. When toasts are hidden, a "+N more" pill takes the far end of the
// stack.
func buildStripState(faces *render.FaceSet, scale int32, edge theme.BarPosition, visible []Toast, hidden int, entered map[uint32]time.Time) *StripState {
	if scale < 1 {
		scale = 1
	}
	if hidden < 0 {
		hidden = 0
	}
	state := &StripState{
		Faces: faces,
		Scale: scale,
	}
	layouts := make([]ToastLayout, 0, len(visible))
	total := int32(0)
	maxWidth := int32(theme.NotifyMinWidth)
	for _, toast := range visible {
		layout := layoutToast(faces, scale, toast)
		layout.EnterStart = entered[toast.ID]
		if layout.W > maxWidth {
			maxWidth = layout.W
		}
		layouts = append(layouts, layout)
		total += layout.H
	}
	if len(layouts) > 1 {
		total += theme.NotifyGap * int32(len(layouts)-1)
	}

	var overflowText string
	overflowW := int32(0)
	if hidden > 0 && len(layouts) > 0 {
		overflowText = fmt.Sprintf("+%d more", hidden)
		var overflowFace *render.Face
		if faces != nil {
			overflowFace = faces.Bold
			if overflowFace == nil {
				overflowFace = faces.Primary
			}
		}
		labelW := int32(0)
		if overflowFace != nil {
			labelW = ceilLogical(overflowFace.MeasureString(overflowText), scale)
		}
		overflowW = labelW + 24
		if overflowW < 76 {
			overflowW = 76
		}
		if overflowW > maxWidth {
			overflowW = maxWidth
		}
		total += theme.NotifyOverflowGap + theme.NotifyOverflowHeight
	}

	// The strip is exactly the settled left edge to the output's right edge:
	// the 16 px gap plus the widest toast. Narrower toasts are right-aligned
	// against the 16 px edge inside it.
	state.Width = theme.NotifyEdgeInset + maxWidth
	for index := range layouts {
		layouts[index].X = maxWidth - layouts[index].W
	}

	if edge == theme.BarBottom {
		// A bottom-anchored strip grows upwards: newest at the bottom edge,
		// oldest at the top, with the overflow pill above the whole stack.
		y := total
		for index := range layouts {
			y -= layouts[index].H
			layouts[index].Y = y
			if index != len(layouts)-1 {
				y -= theme.NotifyGap
			}
		}
		if overflowW > 0 {
			state.OverflowRect = Rect{X: maxWidth - overflowW, Y: 0, W: overflowW, H: theme.NotifyOverflowHeight}
		}
	} else {
		// A top-anchored strip grows downwards: newest at the top edge and the
		// overflow pill below the oldest visible toast.
		y := int32(0)
		for index := range layouts {
			layouts[index].Y = y
			y += layouts[index].H + theme.NotifyGap
		}
		if overflowW > 0 {
			state.OverflowRect = Rect{
				X: maxWidth - overflowW,
				Y: total - theme.NotifyOverflowHeight,
				W: overflowW,
				H: theme.NotifyOverflowHeight,
			}
		}
	}

	state.Toasts = layouts
	state.Height = total
	state.OverflowText = overflowText
	state.OverflowCount = hidden
	return state
}

// layoutToast measures the content, picks a width between 200 and 340 px and
// fits the title and body. Faces are loaded at the output scale, so their
// measurements are divided back to logical units to keep hit testing
// independent of HiDPI.
func layoutToast(faces *render.FaceSet, scale int32, toast Toast) ToastLayout {
	if scale < 1 {
		scale = 1
	}
	layout := ToastLayout{Toast: toast}
	measure := func(face *render.Face, text string) int32 {
		if face == nil || text == "" {
			return 0
		}
		return ceilLogical(face.MeasureString(text), scale)
	}
	fit := func(face *render.Face, text string, width int32) string {
		if face == nil || width <= 0 {
			return ""
		}
		// Pass the physical advances and the physical budget straight through so
		// per-rune advance is never divided (and truncated) by scale.
		return fitLine(func(candidate string) int { return face.MeasureString(candidate) }, text, int(width*scale))
	}

	var titleFace, bodyFace *render.Face
	if faces != nil {
		titleFace, bodyFace = faces.Title, faces.Primary
	}

	imageIndent := int32(0)
	if toast.HasImage {
		imageIndent = theme.NotifyImageSize + theme.NotifyImageGap
	}
	buttons := actionKeys(toast.Actions)

	titleNatural := measure(titleFace, toast.Summary)
	bodyNatural := int32(0)
	for _, line := range toast.Body {
		if width := measure(bodyFace, line); width > bodyNatural {
			bodyNatural = width
		}
	}
	actionsNatural := measureActions(faces, scale, buttons)
	contentWidth := titleNatural
	if bodyNatural > contentWidth {
		contentWidth = bodyNatural
	}
	if actionsNatural > contentWidth {
		contentWidth = actionsNatural
	}

	width := contentWidth + 2*theme.NotifyPadding + imageIndent
	if width < theme.NotifyMinWidth {
		width = theme.NotifyMinWidth
	}
	if width > theme.NotifyMaxWidth {
		width = theme.NotifyMaxWidth
	}
	textWidth := width - 2*theme.NotifyPadding - imageIndent

	layout.TitleText = fit(titleFace, toast.Summary, textWidth)
	for _, line := range toast.Body {
		layout.BodyText = append(layout.BodyText, fit(bodyFace, line, textWidth))
	}

	layout.TitleY = theme.NotifyPadding
	layout.BodyY = theme.NotifyPadding + theme.NotifyTitleLine + theme.NotifyTitleBodyGap
	layout.ImageY = theme.NotifyPadding

	textHeight := theme.NotifyTitleLine
	if len(layout.BodyText) > 0 {
		textHeight += theme.NotifyTitleBodyGap + int32(len(layout.BodyText))*theme.NotifyBodyLine
	}
	contentHeight := textHeight
	if toast.HasImage && contentHeight < theme.NotifyImageSize {
		contentHeight = theme.NotifyImageSize
	}
	actionHeight := int32(0)
	if len(buttons) > 0 {
		actionHeight = 8 + theme.NotifyActionHeight
	}
	layout.W = width
	layout.H = 2*theme.NotifyPadding + contentHeight + actionHeight

	// The accent's rect runs the toast's full settled height; drawing is a
	// plain straight 2 px bar at the left inner edge.
	layout.Accent = Rect{X: 1, Y: 0, W: 2, H: layout.H}

	actionY := theme.NotifyPadding + contentHeight + 8
	layout.Actions = layoutActions(faces, scale, buttons, width, actionY)

	return layout
}

// actionKeys filters the default action out; it is the body click, never a
// rendered button.
func actionKeys(actions []Action) []Action {
	keys := make([]Action, 0, len(actions))
	for _, action := range actions {
		if action.Key == "default" {
			continue
		}
		keys = append(keys, action)
	}
	return keys
}

// ceilLogical converts a physical-pixel FreeType measurement back to logical
// pixels, rounding up so a natural width on HiDPI never underestimates by one
// pixel when per-rune advances are not multiples of the scale.
func ceilLogical(physical int, scale int32) int32 {
	if scale < 1 {
		scale = 1
	}
	return int32((physical + int(scale) - 1) / int(scale))
}

func measureActions(faces *render.FaceSet, scale int32, actions []Action) int32 {
	if len(actions) == 0 {
		return 0
	}
	total := int32(0)
	for _, action := range actions {
		label := action.Label
		if label == "" {
			label = action.Key
		}
		width := 2 * theme.NotifyActionPad
		if faces != nil && faces.Bold != nil {
			width += ceilLogical(faces.Bold.MeasureString(label), scale)
		}
		total += width
	}
	return total + theme.NotifyActionGap*int32(len(actions)-1)
}

// layoutActions lays the buttons out right-aligned on one 28 px row, 8 px under
// the content. A label that would overflow the card is fitted to the row.
func layoutActions(faces *render.FaceSet, scale int32, actions []Action, width, y int32) []ActionBox {
	if len(actions) == 0 {
		return nil
	}
	right := width - theme.NotifyPadding
	var boxes []ActionBox
	for index := len(actions) - 1; index >= 0; index-- {
		action := actions[index]
		label := action.Label
		if label == "" {
			label = action.Key
		}
		buttonWidth := 2 * theme.NotifyActionPad
		if faces != nil && faces.Bold != nil {
			buttonWidth += ceilLogical(faces.Bold.MeasureString(label), scale)
		}
		x := right - buttonWidth
		if x < theme.NotifyPadding {
			x = theme.NotifyPadding
			buttonWidth = right - x
			if faces != nil && faces.Bold != nil {
				label = fitLine(func(candidate string) int { return faces.Bold.MeasureString(candidate) },
					label, int((buttonWidth-2*theme.NotifyActionPad)*scale))
			}
		}
		if buttonWidth <= 0 || right <= theme.NotifyPadding {
			break
		}
		boxes = append([]ActionBox{{
			Rect:  Rect{X: x, Y: y, W: buttonWidth, H: theme.NotifyActionHeight},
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

// hoverTarget returns the toast, action and overflow pill under a strip-local
// point.
func hoverTarget(state *StripState, localX, localY int32) (uint32, string, bool) {
	if state == nil {
		return 0, "", false
	}
	if state.OverflowCount > 0 && state.OverflowRect.contains(localX, localY) {
		return 0, "", true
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
				return toast.ID, action.Key, false
			}
		}
		return toast.ID, "", false
	}
	return 0, "", false
}

// pressTarget returns the interaction under a strip-local point.
func pressTarget(state *StripState, localX, localY int32, button uint32) (Interaction, bool) {
	if state == nil {
		return Interaction{}, false
	}
	if state.OverflowCount > 0 && state.OverflowRect.contains(localX, localY) {
		if button == wl.BtnLeft {
			return Interaction{Kind: InteractionOverflow}, true
		}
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
// been visible for the full 240 ms sits at 1.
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
