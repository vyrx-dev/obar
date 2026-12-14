package notify

import (
	"fmt"
	"image/color"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func sampleToast(id uint32, summary string) Toast {
	return Toast{ID: id, AppName: "app", Summary: summary, Body: []string{"line one", "line two"}, Urgency: UrgencyNormal, Created: time.Unix(0, 0)}
}

// notifyOverlay builds the automatic notification placement opposite a bar on
// the given edge, which every lifecycle test used before independent placement.
func notifyOverlay(position theme.BarPosition) theme.OverlayPlacement {
	return theme.OverlayPlacement{
		Bar:      theme.BarPlacement{Position: position, Height: theme.BarHeight},
		Position: theme.OverlayAuto,
	}
}

func TestLayoutHeightAndTextFit(t *testing.T) {
	layout := layoutToast(nil, 1, sampleToast(1, "title"))
	if layout.H != 75 {
		t.Fatalf("height = %d, want 75", layout.H)
	}
	if layout.W != theme.NotifyMinWidth {
		t.Fatalf("width = %d, want the 200 px floor", layout.W)
	}
	withActions := sampleToast(2, "title")
	withActions.Actions = []Action{{Key: "default", Label: "Open"}, {Key: "reply", Label: "Reply"}}
	layout = layoutToast(nil, 1, withActions)
	if layout.H != 111 {
		t.Fatalf("action height = %d, want 111", layout.H)
	}
	if len(layout.Actions) != 1 || layout.Actions[0].Key != "reply" {
		t.Fatalf("actions = %+v", layout.Actions)
	}

	empty := Toast{ID: 3, Urgency: UrgencyNormal}
	layout = layoutToast(nil, 1, empty)
	if layout.H != 43 {
		t.Fatalf("empty height = %d, want 43", layout.H)
	}
}

func TestLayoutAdaptiveWidth(t *testing.T) {
	faces := drawTestFaces(t)
	short := layoutToast(faces, 1, sampleToast(1, "hi"))
	if short.W != theme.NotifyMinWidth {
		t.Fatalf("short width = %d", short.W)
	}
	long := sampleToast(2, "this title is deliberately long enough to need the maximum card width available")
	layout := layoutToast(faces, 1, long)
	if layout.W != theme.NotifyMaxWidth {
		t.Fatalf("long width = %d", layout.W)
	}
	if layout.X+layout.W != theme.NotifyMaxWidth {
		t.Fatalf("right edge = %d, want %d", layout.X+layout.W, theme.NotifyMaxWidth)
	}
}

func TestCeilLogicalRoundsUpOnHiDPI(t *testing.T) {
	for _, scale := range []int32{2, 3} {
		// A single physical pixel still occupies one logical pixel at 2x/3x.
		if got := ceilLogical(1, scale); got != 1 {
			t.Fatalf("scale %d: 1 physical pixel -> %d logical, want 1", scale, got)
		}
		exact := int(scale)
		if got := ceilLogical(exact, scale); got != 1 {
			t.Fatalf("scale %d: %d physical -> %d logical, want 1", scale, exact, got)
		}
		// One past an exact multiple rounds up; floor division would give 1.
		odd := int(scale) + 1
		if got := ceilLogical(odd, scale); got != 2 {
			t.Fatalf("scale %d: %d physical -> %d logical, want 2", scale, odd, got)
		}
	}
}

func TestLayoutImageColumn(t *testing.T) {
	toast := sampleToast(1, "title only")
	toast.Body = nil
	toast.HasImage = true
	layout := layoutToast(nil, 1, toast)
	if layout.H != theme.NotifyPadding*2+theme.NotifyImageSize {
		t.Fatalf("image height = %d", layout.H)
	}
	if layout.TitleY != theme.NotifyPadding {
		t.Fatalf("title y = %d", layout.TitleY)
	}
	plain := sampleToast(2, "title only")
	plain.Body = nil
	withoutImage := layoutToast(nil, 1, plain)
	if withoutImage.H >= layout.H {
		t.Fatal("text-only toast reserved image height")
	}
}

func TestLayoutStacksFromTheStripEdge(t *testing.T) {
	entered := map[uint32]time.Time{1: time.Unix(0, 0), 2: time.Unix(0, 0)}
	two := []Toast{sampleToast(1, "one"), sampleToast(2, "two")}

	top := buildStripState(nil, 1, theme.BarTop, two, 0, entered)
	if top.Toasts[0].Y != 0 {
		t.Fatalf("top newest y = %d", top.Toasts[0].Y)
	}
	if top.Toasts[1].Y != top.Toasts[0].H+theme.NotifyGap {
		t.Fatalf("top second y = %d", top.Toasts[1].Y)
	}
	wantHeight := top.Toasts[0].H + top.Toasts[1].H + theme.NotifyGap
	if top.Height != wantHeight {
		t.Fatalf("height = %d, want %d", top.Height, wantHeight)
	}
	maxWidth := int32(0)
	for _, toast := range top.Toasts {
		if toast.W > maxWidth {
			maxWidth = toast.W
		}
	}
	for _, toast := range top.Toasts {
		if toast.X+toast.W != maxWidth {
			t.Fatalf("toast right edge = %d, want %d", toast.X+toast.W, maxWidth)
		}
	}

	bottom := buildStripState(nil, 1, theme.BarBottom, two, 0, entered)
	if bottom.Toasts[1].Y != 0 {
		t.Fatalf("bottom oldest y = %d", bottom.Toasts[1].Y)
	}
	if bottom.Toasts[0].Y != bottom.Toasts[1].H+theme.NotifyGap {
		t.Fatalf("bottom newest y = %d", bottom.Toasts[0].Y)
	}
}

func TestPressTargetRoutesBodyCloseActionAndRightClick(t *testing.T) {
	toast := sampleToast(1, "title")
	toast.Actions = []Action{{Key: "default", Label: "Open"}, {Key: "reply", Label: "Reply"}}
	layout := layoutToast(nil, 1, toast)
	state := &StripState{Toasts: []ToastLayout{layout}, Scale: 1}
	state.Toasts[0].Y = 0

	action := layout.Actions[0]
	actionX := layout.X + action.X + action.W/2
	actionY := action.Y + action.H/2
	if interaction, ok := pressTarget(state, actionX, actionY, wl.BtnLeft); !ok ||
		interaction.Kind != InteractionAction || interaction.Action != "reply" {
		t.Fatalf("action hit = %+v, %v", interaction, ok)
	}
	if interaction, ok := pressTarget(state, layout.X+30, 20, wl.BtnLeft); !ok ||
		interaction.Kind != InteractionDefault {
		t.Fatalf("body hit = %+v, %v", interaction, ok)
	}
	if interaction, ok := pressTarget(state, layout.X+30, 20, wl.BtnRight); !ok ||
		interaction.Kind != InteractionDismiss {
		t.Fatalf("right click = %+v, %v", interaction, ok)
	}
	if _, ok := pressTarget(state, theme.NotifyMaxWidth+10, 20, wl.BtnLeft); ok {
		t.Fatal("outside click hit a toast")
	}
}

func TestHoverTargetReportsToastAndAction(t *testing.T) {
	toast := sampleToast(7, "title")
	toast.Actions = []Action{{Key: "reply", Label: "Reply"}}
	layout := layoutToast(nil, 1, toast)
	state := &StripState{Toasts: []ToastLayout{layout}}
	state.Toasts[0].Y = 0

	if id, action, _ := hoverTarget(state, layout.X+30, 20); id != 7 || action != "" {
		t.Fatalf("body hover = %d %q", id, action)
	}
	box := layout.Actions[0]
	if id, action, _ := hoverTarget(state, layout.X+box.X+box.W/2, box.Y+box.H/2); id != 7 || action != "reply" {
		t.Fatalf("action hover = %d %q", id, action)
	}
	if id, _, _ := hoverTarget(state, theme.NotifyMaxWidth+10, 400); id != 0 {
		t.Fatalf("outside hover id = %d", id)
	}
}

func TestClosingToastIgnoresClicks(t *testing.T) {
	toast := sampleToast(1, "title")
	toast.Closing = true
	layout := layoutToast(nil, 1, toast)
	state := &StripState{Toasts: []ToastLayout{layout}}
	state.Toasts[0].Y = 0
	if _, ok := pressTarget(state, layout.X+30, 20, wl.BtnLeft); ok {
		t.Fatal("closing toast accepted a click")
	}
}

func pixelAtColor(pixels []byte, stride, x, y int) color.RGBA {
	offset := y*stride + x*4
	return color.RGBA{R: pixels[offset+2], G: pixels[offset+1], B: pixels[offset], A: pixels[offset+3]}
}

func countColour(pixels []byte, stride, x0, y0, x1 int, want color.RGBA) int {
	count := 0
	for x := x0; x < x1; x++ {
		if pixelAtColor(pixels, stride, x, y0) == want {
			count++
		}
	}
	return count
}

type fakeSurface struct {
	state      *StripState
	configures int
	destroyed  bool
}

func (f *fakeSurface) Configure(state *StripState) {
	f.state = state
	f.configures++
}
func (f *fakeSurface) Destroy() { f.destroyed = true }
func (f *fakeSurface) Repaint() {}

func TestGroupLifecycle(t *testing.T) {
	output := &wl.Output{}
	now := time.Unix(0, 0)
	var created []*fakeSurface
	group := NewGroup(func(output *wl.Output, info wl.OutputInfo, placement theme.OverlayPlacement, state *StripState) (Surface, error) {
		surface := &fakeSurface{state: state}
		created = append(created, surface)
		return surface, nil
	}, notifyOverlay(theme.BarBottom))
	target := Target{Output: output, Info: wl.OutputInfo{Scale: 1, Width: 1920, Height: 1080}}

	group.Sync([]Target{target}, []Toast{sampleToast(1, "one")}, now)
	if len(created) != 1 || created[0].state.Toasts[0].ID != 1 {
		t.Fatalf("created = %+v", created)
	}
	if len(group.strips) == 0 {
		t.Fatal("group not visible")
	}
	if got := created[0].state.Height; got != created[0].state.Toasts[0].H+0 {
		t.Fatalf("strip height = %d", got)
	}

	group.Sync([]Target{target}, []Toast{sampleToast(1, "one"), sampleToast(2, "two")}, now.Add(time.Second))
	if created[0].configures != 2 || len(created[0].state.Toasts) != 2 {
		t.Fatalf("configures = %d, toasts = %d", created[0].configures, len(created[0].state.Toasts))
	}

	if !group.SetHover(2, "") || group.SetHover(2, "") {
		t.Fatal("hover change was not idempotent")
	}

	group.Sync([]Target{target}, nil, now.Add(time.Second))
	if !created[0].destroyed || len(group.strips) > 0 {
		t.Fatal("empty sync did not destroy the strip")
	}
}

func TestGroupRecreatesOnScaleChange(t *testing.T) {
	output := &wl.Output{}
	now := time.Unix(0, 0)
	var created []*fakeSurface
	group := NewGroup(func(output *wl.Output, info wl.OutputInfo, placement theme.OverlayPlacement, state *StripState) (Surface, error) {
		surface := &fakeSurface{state: state}
		created = append(created, surface)
		return surface, nil
	}, notifyOverlay(theme.BarBottom))
	group.Sync([]Target{{Output: output, Info: wl.OutputInfo{Scale: 1, Width: 1920, Height: 1080}}}, []Toast{sampleToast(1, "one")}, now)
	group.Sync([]Target{{Output: output, Info: wl.OutputInfo{Scale: 2, Width: 1920, Height: 1080}}}, []Toast{sampleToast(1, "one")}, now)
	if len(created) != 2 || !created[0].destroyed {
		t.Fatalf("created = %d, first destroyed = %v", len(created), created[0].destroyed)
	}
}

// TestStripGeometryCoversEveryBarEdgeAndNotificationChoice runs the full four
// bar edges by three notification positions matrix with both a flush bar and a
// 30 px margin. Horizontal bars keep the opposite-edge default, vertical bars
// resolve to top-right, and a right bar shifts the strip left by its offset.
func TestStripGeometryCoversEveryBarEdgeAndNotificationChoice(t *testing.T) {
	bars := []theme.BarPosition{theme.BarTop, theme.BarBottom, theme.BarLeft, theme.BarRight}
	positions := []struct {
		name     string
		position theme.OverlayPosition
	}{
		{"auto", theme.OverlayAuto},
		{"top", theme.OverlayTop},
		{"bottom", theme.OverlayBottom},
	}
	for _, margin := range []int32{0, 30} {
		for _, bar := range bars {
			for _, choice := range positions {
				t.Run(fmt.Sprintf("%s/%s/margin %d", bar.String(), choice.name, margin), func(t *testing.T) {
					edge := choice.position.Resolve(bar)
					inset := theme.NotifyEdgeInset
					if edge == bar {
						inset += theme.BarHeight + margin
					}
					anchor := uint32(wl.AnchorRight | wl.AnchorTop)
					marginTop, marginBottom := inset, int32(0)
					if edge == theme.BarBottom {
						anchor = uint32(wl.AnchorRight | wl.AnchorBottom)
						marginTop, marginBottom = 0, inset
					}
					wantRight := int32(0)
					if bar == theme.BarRight {
						wantRight = theme.BarHeight + margin
					}
					placement := theme.OverlayPlacement{
						Bar:      theme.BarPlacement{Position: bar, Height: theme.BarHeight, Margin: margin},
						Position: choice.position,
					}
					gotAnchor, gotTop, gotBottom, gotRight := stripGeometry(placement)
					if gotAnchor != anchor || gotTop != marginTop || gotBottom != marginBottom || gotRight != wantRight {
						t.Fatalf("geometry = %d %d %d %d, want %d %d %d %d",
							gotAnchor, gotTop, gotBottom, gotRight, anchor, marginTop, marginBottom, wantRight)
					}
				})
			}
		}
	}
}

// TestStripClearanceOnARightBarUsesTheVerticalWidth pins the default-thickness
// path: a right bar with no explicit Height is 36 px wide, and the strip clears
// the bar plus its margin once.
func TestStripClearanceOnARightBarUsesTheVerticalWidth(t *testing.T) {
	placement := theme.OverlayPlacement{
		Bar:      theme.BarPlacement{Position: theme.BarRight, Margin: 4},
		Position: theme.OverlayAuto,
	}
	_, top, _, right := stripGeometry(placement)
	if right != theme.BarVerticalWidth+4 {
		t.Fatalf("right margin = %d, want %d", right, theme.BarVerticalWidth+4)
	}
	if top != theme.NotifyEdgeInset {
		t.Fatalf("top margin = %d, want %d", top, theme.NotifyEdgeInset)
	}
}

// TestStripOnALeftBarStaysOnTheOppositeEdge pins that a left vertical bar needs
// no horizontal shift: the strip already lives on the right edge, 16 px in.
func TestStripOnALeftBarStaysOnTheOppositeEdge(t *testing.T) {
	placement := theme.OverlayPlacement{
		Bar:      theme.BarPlacement{Position: theme.BarLeft, Margin: 4},
		Position: theme.OverlayAuto,
	}
	anchor, top, bottom, right := stripGeometry(placement)
	if anchor != wl.AnchorRight|wl.AnchorTop || top != theme.NotifyEdgeInset || bottom != 0 || right != 0 {
		t.Fatalf("geometry = %d %d %d %d, want %d %d 0 0",
			anchor, top, bottom, right, wl.AnchorRight|wl.AnchorTop, theme.NotifyEdgeInset)
	}
}

func TestStripWidthAndTravelReachTheRightEdge(t *testing.T) {
	now := time.Unix(0, 0)
	entered := map[uint32]time.Time{1: now, 2: now}
	visible := []Toast{sampleToast(1, "one"), sampleToast(2, "two")}
	state := buildStripState(nil, 1, theme.BarBottom, visible, 0, entered)
	maxWidth := int32(0)
	for _, toast := range state.Toasts {
		if toast.W > maxWidth {
			maxWidth = toast.W
		}
	}
	if state.Width != theme.NotifyEdgeInset+maxWidth {
		t.Fatalf("strip width = %d, want %d", state.Width, theme.NotifyEdgeInset+maxWidth)
	}
	if maxWidth > theme.NotifyMaxWidth || state.Width > theme.NotifyEdgeInset+theme.NotifyMaxWidth {
		t.Fatalf("strip width %d is not bounded", state.Width)
	}
	const outputWidth int32 = 1920
	for _, toast := range state.Toasts {
		settledOutputX := outputWidth - state.Width + toast.X
		if got := slideTravel(state.Width, toast.X); got != outputWidth-settledOutputX {
			t.Fatalf("travel = %d, want outputWidth - settledX = %d", got, outputWidth-settledOutputX)
		}
		if settledOutputX+toast.W != outputWidth-theme.NotifyEdgeInset {
			t.Fatalf("settled right edge = %d", settledOutputX+toast.W)
		}
	}
}

func TestSettledInputRectsMatchTheToast(t *testing.T) {
	state := buildStripState(nil, 1, theme.BarBottom, []Toast{sampleToast(1, "one")}, 0, map[uint32]time.Time{1: time.Unix(0, 0)})
	rects := settledInputRects(state)
	if len(rects) != 1 {
		t.Fatalf("rects = %+v", rects)
	}
	toast := state.Toasts[0]
	if rects[0].Y != toast.Y || rects[0].X != toast.X || rects[0].Width != toast.W || rects[0].Height != toast.H {
		t.Fatalf("input rect = %+v, toast = %+v", rects[0], toast)
	}

}

func TestProgressIsEasedAndBounded(t *testing.T) {
	now := time.Unix(0, 0)
	layout := ToastLayout{EnterStart: now}
	if got := enterProgress(layout, now); got != 0 {
		t.Fatalf("enter start = %v", got)
	}
	if got := enterProgress(layout, now.Add(theme.NotifyEnterDuration)); got != 1 {
		t.Fatalf("enter end = %v", got)
	}
	closing := ToastLayout{Closing: true, ClosingSince: now}
	if got := closeProgress(closing, now); got != 0 {
		t.Fatalf("close start = %v", got)
	}
	if got := closeProgress(closing, now.Add(theme.NotifyCloseDuration)); got != 1 {
		t.Fatalf("close end = %v", got)
	}
}

func TestDrawPaintsRoundedToastAndHover(t *testing.T) {
	theme.SetBorderRadius(8)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })
	toast := sampleToast(1, "title")
	toast.Urgency = UrgencyCritical
	layout := layoutToast(nil, 1, toast)
	layout.Y = 0
	state := &StripState{
		Scale:  1,
		Toasts: []ToastLayout{layout},
	}
	const width, height, stride = 400, 160, 400 * 4
	pixels := make([]byte, stride*height)
	Draw(pixels, width, height, stride, 1, state, time.Now())

	pixel := func(x, y int) color.RGBA {
		offset := y*stride + x*4
		return color.RGBA{R: pixels[offset+2], G: pixels[offset+1], B: pixels[offset], A: pixels[offset+3]}
	}
	if got := pixel(int(layout.X+layout.W/2), int(0)); got != theme.MenuDivider {
		t.Fatalf("top border = %+v", got)
	}
	if got := pixel(int(layout.X+30), int(30)); got.R != theme.BarBackground.R || got.A != 0xff {
		t.Fatalf("base = %+v", got)
	}
	if got := pixel(int(layout.X), 0); got.A != 0 {
		t.Fatalf("rounded top-left corner = %+v, want it cut away", got)
	}
	if got := pixel(int(layout.X+1), 20); got != theme.NotifyUrgencyCritical {
		t.Fatalf("critical accent = %+v", got)
	}

	state.HoveredID = 1
	pixels = make([]byte, stride*height)
	Draw(pixels, width, height, stride, 1, state, time.Now())
	if got := pixel(int(layout.X+30), int(30)); got.R != theme.MenuHoverBackground.R {
		t.Fatalf("hover base = %+v", got)
	}
}

func TestDrawReturnsAnimatingOnlyWhileMoving(t *testing.T) {
	now := time.Unix(0, 0)
	toast := Toast{ID: 1, Summary: "x", Urgency: UrgencyNormal, Created: now}
	layout := layoutToast(nil, 1, toast)
	layout.Y = 0
	state := &StripState{Scale: 1, Toasts: []ToastLayout{layout}}
	state.Toasts[0].EnterStart = now
	pixels := make([]byte, 4*400*200)
	if !Draw(pixels, 400, 200, 400*4, 1, state, now) {
		t.Fatal("enter frame not animating")
	}
	if Draw(pixels, 400, 200, 400*4, 1, state, now.Add(theme.NotifyEnterDuration)) {
		t.Fatal("settled toast still animating")
	}
}

func TestAccentRectSpansFullToastHeight(t *testing.T) {
	single := Toast{ID: 1, Summary: "one line", Urgency: UrgencyCritical, Created: time.Unix(0, 0)}
	multi := Toast{ID: 2, Summary: "three lines", Body: []string{"a", "b", "c"}, Urgency: UrgencyCritical, Created: time.Unix(0, 0)}
	action := Toast{ID: 3, Summary: "action", Actions: []Action{{Key: "open", Label: "Open"}}, Urgency: UrgencyCritical, Created: time.Unix(0, 0)}
	for _, scale := range []int32{1, 2} {
		for name, toast := range map[string]Toast{"single": single, "multi": multi, "action": action} {
			layout := layoutToast(nil, scale, toast)
			layout.X = theme.NotifyMaxWidth - layout.W
			layout.Y = 0
			accent := Rect{
				X: layout.X + layout.Accent.X,
				Y: layout.Y + layout.Accent.Y,
				W: layout.Accent.W,
				H: layout.Accent.H,
			}
			if accent.Y != layout.Y || accent.H != layout.H {
				t.Fatalf("scale %d %s accent = %+v, toast y/h = %d/%d", scale, name, accent, layout.Y, layout.H)
			}
			if accent.W != theme.NotifyAccentWidth || layout.Accent.X != 1 {
				t.Fatalf("scale %d %s accent width/x = %d/%d", scale, name, accent.W, layout.Accent.X)
			}
		}
	}
}

func TestCriticalAccentIsClippedToTheRoundedToast(t *testing.T) {
	theme.SetBorderRadius(8)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })
	for _, scale := range []int32{1, 2} {
		toast := Toast{ID: 1, Summary: "critical", Urgency: UrgencyCritical, Created: time.Unix(0, 0)}
		layout := layoutToast(nil, scale, toast)
		settled := time.Unix(0, 0).Add(-theme.NotifyEnterDuration)
		state := buildStripState(nil, scale, theme.BarBottom, []Toast{toast}, 0, map[uint32]time.Time{1: settled})
		layout = state.Toasts[0]
		const width int32 = 720
		height := int32(200)
		stride := int(width) * 4
		pixels := make([]byte, int(stride)*int(height))
		Draw(pixels, width, height, int32(stride), scale, state, time.Unix(0, 0))
		top := int(layout.Y * scale)
		bottom := int((layout.Y+layout.H)*scale) - 1
		left := int(layout.X * scale)
		wantWidth := int(theme.NotifyAccentWidth * scale)
		radius := int(theme.NotifyCornerRadiusValue() * scale)
		for name, row := range map[string]int{
			"mid":          int((layout.Y + layout.H/2) * scale),
			"below-corner": top + radius,
			"above-corner": bottom - radius,
		} {
			got := countColour(pixels, int(stride), left+int(scale), row, left+int(4*scale), theme.NotifyUrgencyCritical)
			if got != wantWidth {
				t.Fatalf("scale %d %s accent width = %d, want %d", scale, name, got, wantWidth)
			}
		}
		// The very top and bottom rows sit inside the rounded corner cut, so the
		// accent cannot reach them without poking outside the toast.
		for name, row := range map[string]int{"top": top, "bottom": bottom} {
			if got := countColour(pixels, int(stride), left, row, left+int(4*scale), theme.NotifyUrgencyCritical); got != 0 {
				t.Fatalf("scale %d %s row accent width = %d, want the rounded corner to clip it", scale, name, got)
			}
		}
		if got := pixelAtColor(pixels, int(stride), left, top); got.A != 0 {
			t.Fatalf("scale %d rounded corner = %+v, want it cut away", scale, got)
		}
	}
}

func TestSlideClipVisibilityAt1xAnd2x(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		now := time.Unix(0, 0)
		toast := Toast{ID: 1, Summary: "critical", Urgency: UrgencyCritical, Created: now}
		state := buildStripState(nil, scale, theme.BarBottom, []Toast{toast}, 0, map[uint32]time.Time{1: now})
		width := int32(state.Width * scale)
		height := state.Height * scale
		stride := width * 4
		count := func(enterStart, closingSince time.Time, closing bool, at time.Time) (int, bool) {
			state.Toasts[0].EnterStart = enterStart
			state.Toasts[0].Closing = closing
			state.Toasts[0].ClosingSince = closingSince
			pixels := make([]byte, int(stride)*int(height))
			animating := Draw(pixels, width, height, stride, scale, state, at)
			visible := 0
			for offset := 3; offset < len(pixels); offset += 4 {
				if pixels[offset] != 0 {
					visible++
				}
			}
			return visible, animating
		}

		settledCount, settledAnimating := count(now.Add(-theme.NotifyEnterDuration), time.Time{}, false, now)
		if settledCount == 0 || settledAnimating {
			t.Fatalf("scale %d settled count=%d animating=%v", scale, settledCount, settledAnimating)
		}
		firstCount, firstAnimating := count(now, time.Time{}, false, now)
		if firstCount != 0 || !firstAnimating {
			t.Fatalf("scale %d first frame count=%d animating=%v, want fully clipped", scale, firstCount, firstAnimating)
		}
		midCount, midAnimating := count(now.Add(-theme.NotifyEnterDuration/4), time.Time{}, false, now)
		if midCount == 0 || midCount >= settledCount || !midAnimating {
			t.Fatalf("scale %d mid count=%d settled=%d animating=%v", scale, midCount, settledCount, midAnimating)
		}

		state.Toasts[0].EnterStart = now.Add(-theme.NotifyEnterDuration)
		startClose, closeAnimating := count(now.Add(-theme.NotifyEnterDuration), now, true, now)
		if startClose != settledCount || !closeAnimating {
			t.Fatalf("scale %d close start count=%d animating=%v", scale, startClose, closeAnimating)
		}
		halfClose, halfAnimating := count(now.Add(-theme.NotifyEnterDuration), now, true, now.Add(theme.NotifyCloseDuration/2))
		if halfClose == 0 || halfClose >= settledCount || !halfAnimating {
			t.Fatalf("scale %d half close count=%d settled=%d animating=%v", scale, halfClose, settledCount, halfAnimating)
		}
		endClose, endAnimating := count(now.Add(-theme.NotifyEnterDuration), now, true, now.Add(theme.NotifyCloseDuration))
		if endClose != 0 || endAnimating {
			t.Fatalf("scale %d close end count=%d animating=%v", scale, endClose, endAnimating)
		}
	}
}

func TestReplaceDoesNotRestartTheSlide(t *testing.T) {
	output := &wl.Output{}
	now := time.Unix(0, 0)
	var created []*fakeSurface
	group := NewGroup(func(output *wl.Output, info wl.OutputInfo, placement theme.OverlayPlacement, state *StripState) (Surface, error) {
		surface := &fakeSurface{state: state}
		created = append(created, surface)
		return surface, nil
	}, notifyOverlay(theme.BarBottom))
	target := Target{Output: output, Info: wl.OutputInfo{Scale: 1, Width: 1920, Height: 1080}}
	first := sampleToast(1, "original")
	group.Sync([]Target{target}, []Toast{first}, now)
	start := created[0].state.Toasts[0].EnterStart
	if start.IsZero() {
		t.Fatal("first toast has no enter start")
	}

	updated := first
	updated.Summary = "updated"
	group.Sync([]Target{target}, []Toast{updated}, now.Add(100*time.Millisecond))
	if got := created[0].state.Toasts[0].EnterStart; !got.Equal(start) {
		t.Fatalf("replace restarted the slide: %v -> %v", start, got)
	}
	if got := created[0].state.Toasts[0].Summary; got != "updated" {
		t.Fatalf("replace did not update in place: %q", got)
	}
}

func TestActionlessBodyClickDismisses(t *testing.T) {
	layout := layoutToast(nil, 1, sampleToast(1, "title"))
	state := &StripState{Toasts: []ToastLayout{layout}}
	if interaction, ok := pressTarget(state, layout.X+30, layout.Y+20, wl.BtnLeft); !ok ||
		interaction.Kind != InteractionDismiss {
		t.Fatalf("actionless body = %+v, %v", interaction, ok)
	}
}

func TestFormerCloseAreaIsTheBodyHitRect(t *testing.T) {
	withDefault := sampleToast(1, "title")
	withDefault.Actions = []Action{{Key: "default", Label: "Open"}}
	layout := layoutToast(nil, 1, withDefault)
	state := &StripState{Toasts: []ToastLayout{layout}}
	x := layout.X + layout.W - theme.NotifyPadding - 10
	y := layout.Y + theme.NotifyPadding + 10
	if interaction, ok := pressTarget(state, x, y, wl.BtnLeft); !ok ||
		interaction.Kind != InteractionDefault {
		t.Fatalf("former X area with default = %+v, %v", interaction, ok)
	}

	plain := layoutToast(nil, 1, sampleToast(2, "title"))
	state = &StripState{Toasts: []ToastLayout{plain}}
	if interaction, ok := pressTarget(state, x, y, wl.BtnLeft); !ok ||
		interaction.Kind != InteractionDismiss {
		t.Fatalf("former X area without default = %+v, %v", interaction, ok)
	}
}

func TestNoXInkOnActionlessToast(t *testing.T) {
	now := time.Unix(0, 0)
	toast := Toast{ID: 1, Summary: "", Urgency: UrgencyNormal, Created: now}
	state := buildStripState(nil, 1, theme.BarBottom, []Toast{toast}, 0, map[uint32]time.Time{1: now.Add(-theme.NotifyEnterDuration)})
	state.Toasts[0].EnterStart = now.Add(-theme.NotifyEnterDuration)
	width := state.Width
	height := state.Height
	stride := width * 4
	pixels := make([]byte, int(stride)*int(height))
	if Draw(pixels, width, height, stride, 1, state, now) {
		t.Fatal("settled toast animating")
	}
	layout := state.Toasts[0]
	for y := int(layout.Y + theme.NotifyPadding); y < int(layout.Y+layout.H-theme.NotifyPadding); y++ {
		for x := int(layout.X + theme.NotifyPadding); x < int(layout.X+layout.W-theme.NotifyPadding); x++ {
			got := pixelAtColor(pixels, int(stride), x, y)
			if got != theme.BarBackground {
				t.Fatalf("unexpected ink at %d,%d: %+v", x, y, got)
			}
		}
	}
}

func TestBuildStripStateOverflowLayout(t *testing.T) {
	now := time.Unix(0, 0)
	visible := []Toast{sampleToast(1, "one"), sampleToast(2, "two")}
	entered := map[uint32]time.Time{1: now.Add(-time.Hour), 2: now.Add(-time.Hour)}

	for _, edge := range []theme.BarPosition{theme.BarTop, theme.BarBottom} {
		state := buildStripState(nil, 1, edge, visible, 3, entered)
		if state.OverflowCount != 3 || state.OverflowText != "+3 more" {
			t.Fatalf("%v overflow = %d %q", edge, state.OverflowCount, state.OverflowText)
		}
		if state.OverflowRect.H != theme.NotifyOverflowHeight {
			t.Fatalf("%v overflow height = %d", edge, state.OverflowRect.H)
		}
		if state.OverflowRect.W < 76 || state.OverflowRect.W > theme.NotifyMaxWidth {
			t.Fatalf("%v overflow width = %d", edge, state.OverflowRect.W)
		}
		maxWidth := int32(0)
		for _, toast := range state.Toasts {
			if toast.W > maxWidth {
				maxWidth = toast.W
			}
		}
		if state.OverflowRect.X+state.OverflowRect.W != maxWidth {
			t.Fatalf("%v overflow right edge = %d, want %d", edge, state.OverflowRect.X+state.OverflowRect.W, maxWidth)
		}
		wantHeight := state.Toasts[0].H + state.Toasts[1].H + theme.NotifyGap +
			theme.NotifyOverflowGap + theme.NotifyOverflowHeight
		if state.Height != wantHeight {
			t.Fatalf("%v height = %d, want %d", edge, state.Height, wantHeight)
		}

		oldest := state.Toasts[1]
		if edge == theme.BarBottom {
			if state.OverflowRect.Y != 0 {
				t.Fatalf("bottom pill y = %d, want 0", state.OverflowRect.Y)
			}
			if oldest.Y != theme.NotifyOverflowHeight+theme.NotifyOverflowGap {
				t.Fatalf("bottom oldest y = %d, want %d", oldest.Y, theme.NotifyOverflowHeight+theme.NotifyOverflowGap)
			}
		} else if state.OverflowRect.Y != oldest.Y+oldest.H+theme.NotifyOverflowGap {
			t.Fatalf("top pill y = %d, want %d", state.OverflowRect.Y, oldest.Y+oldest.H+theme.NotifyOverflowGap)
		}
	}

	plain := buildStripState(nil, 1, theme.BarBottom, visible, 0, entered)
	if plain.OverflowCount != 0 || plain.OverflowText != "" || plain.OverflowRect != (Rect{}) {
		t.Fatalf("hidden zero still built a pill: %+v", plain)
	}
	if plain.Height != plain.Toasts[0].H+plain.Toasts[1].H+theme.NotifyGap {
		t.Fatalf("plain height = %d", plain.Height)
	}
}

func TestOverflowInputHoverAndPress(t *testing.T) {
	now := time.Unix(0, 0)
	visible := []Toast{sampleToast(1, "one"), sampleToast(2, "two")}
	entered := map[uint32]time.Time{1: now.Add(-time.Hour), 2: now.Add(-time.Hour)}
	state := buildStripState(nil, 1, theme.BarBottom, visible, 2, entered)

	rects := settledInputRects(state)
	if len(rects) != len(state.Toasts)+1 {
		t.Fatalf("input rects = %+v", rects)
	}
	pill := state.OverflowRect
	if rects[len(rects)-1] != (wl.InputRect{X: pill.X, Y: pill.Y, Width: pill.W, Height: pill.H}) {
		t.Fatalf("overflow input rect = %+v", rects[len(rects)-1])
	}

	x := pill.X + pill.W/2
	y := pill.Y + pill.H/2
	if id, action, overflow := hoverTarget(state, x, y); id != 0 || action != "" || !overflow {
		t.Fatalf("overflow hover = %d %q %v", id, action, overflow)
	}
	if interaction, ok := pressTarget(state, x, y, wl.BtnLeft); !ok || interaction.Kind != InteractionOverflow {
		t.Fatalf("left click = %+v, %v", interaction, ok)
	}
	if _, ok := pressTarget(state, x, y, wl.BtnRight); ok {
		t.Fatal("right click on the pill produced an interaction")
	}

	state.OverflowCount = 0
	if _, _, overflow := hoverTarget(state, x, y); overflow {
		t.Fatal("hovered a pill that is not drawn")
	}
}

func TestOverflowBlurRegionCoversThePill(t *testing.T) {
	translucentSurface(t)
	theme.SetBorderRadius(8)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })
	now := time.Unix(0, 0)
	visible := []Toast{sampleToast(1, "one")}
	entered := map[uint32]time.Time{1: now.Add(-time.Hour)}
	state := buildStripState(nil, 1, theme.BarBottom, visible, 4, entered)

	rects := toastBlurRects(state, now, 1, state.Width, state.Height)
	pill := state.OverflowRect
	if !blurCovers(rects, pill.X+pill.W/2, pill.Y+pill.H/2) {
		t.Fatalf("rects = %v, want the overflow pill covered", rects)
	}
	if !blurCovers(rects, pill.X+theme.NotifyCornerRadiusValue(), pill.Y+pill.H-1) {
		t.Fatalf("rects = %v, want the pill's straight lower edge covered", rects)
	}
	if blurCovers(rects, pill.X, pill.Y) {
		t.Fatalf("rects = %v, want the rounded corner excluded", rects)
	}
}

func TestDrawOverflowPillAt1xAnd2x(t *testing.T) {
	faces := drawTestFaces(t)
	now := time.Unix(0, 0)
	visible := []Toast{sampleToast(1, "one")}
	entered := map[uint32]time.Time{1: now.Add(-time.Hour)}

	for _, scale := range []int32{1, 2} {
		state := buildStripState(faces, scale, theme.BarBottom, visible, 2, entered)
		width := state.Width * scale
		height := state.Height * scale
		stride := width * 4
		pixels := make([]byte, int(stride)*int(height))
		if Draw(pixels, width, height, stride, scale, state, now) {
			t.Fatalf("scale %d: settled strip reported animating", scale)
		}
		pill := state.OverflowRect
		baseX := int((pill.X + 4) * scale)
		baseY := int((pill.Y + pill.H/2) * scale)
		if got := pixelAtColor(pixels, int(stride), baseX, baseY); got != theme.BarBackground {
			t.Fatalf("scale %d pill base = %+v", scale, got)
		}

		ink := 0
		for y := int((pill.Y + 4) * scale); y < int((pill.Y+pill.H-4)*scale); y++ {
			for x := int((pill.X + 4) * scale); x < int((pill.X+pill.W-4)*scale); x++ {
				got := pixelAtColor(pixels, int(stride), x, y)
				if got != theme.BarBackground && got.A != 0 {
					ink++
				}
			}
		}
		if ink == 0 {
			t.Fatalf("scale %d: painted no %q text", scale, state.OverflowText)
		}

		state.HoveredOverflow = true
		pixels = make([]byte, int(stride)*int(height))
		Draw(pixels, width, height, stride, scale, state, now)
		if got := pixelAtColor(pixels, int(stride), baseX, baseY); got != theme.MenuHoverBackground {
			t.Fatalf("scale %d hovered pill base = %+v", scale, got)
		}
	}
}

func TestRemoveHoveredStripClearsHover(t *testing.T) {
	var created []*fakeSurface
	group := NewGroup(func(output *wl.Output, info wl.OutputInfo, placement theme.OverlayPlacement, state *StripState) (Surface, error) {
		surface := &fakeSurface{state: state}
		created = append(created, surface)
		return surface, nil
	}, notifyOverlay(theme.BarBottom))
	removed := 0
	group.SetHoverResetHandler(func() { removed++ })

	output := &wl.Output{}
	other := &wl.Output{}
	targets := []Target{
		{Output: output, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}},
		{Output: other, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}},
	}
	group.Sync(targets, []Toast{sampleToast(1, "one")}, time.Now())
	if !group.SetHoverStateAt(output, 1, "", false) {
		t.Fatal("hover was not recorded")
	}

	// Removing a different strip must not clear the hovered strip's pause.
	group.Remove(other)
	if removed != 0 || group.hoveredID != 1 || group.hoveredOutput != output {
		t.Fatalf("removing a non-owner changed hover: removed=%d id=%d owner=%p", removed, group.hoveredID, group.hoveredOutput)
	}

	group.Remove(output)
	if removed != 1 {
		t.Fatalf("hover reset callbacks = %d, want 1", removed)
	}
	if group.hoveredID != 0 || group.hoveredOutput != nil {
		t.Fatalf("hover after owner removal = %d/%p, want cleared", group.hoveredID, group.hoveredOutput)
	}
	if len(created) != 2 || !created[0].destroyed {
		t.Fatalf("created/destroyed strips = %d/%v", len(created), created[0].destroyed)
	}
}

func TestHoveredStripRecreationClearsHover(t *testing.T) {
	var created []*fakeSurface
	group := NewGroup(func(output *wl.Output, info wl.OutputInfo, placement theme.OverlayPlacement, state *StripState) (Surface, error) {
		surface := &fakeSurface{state: state}
		created = append(created, surface)
		return surface, nil
	}, notifyOverlay(theme.BarBottom))
	removed := 0
	group.SetHoverResetHandler(func() { removed++ })

	output := &wl.Output{}
	target := []Target{{Output: output, Info: wl.OutputInfo{Width: 1920, Height: 1080, Scale: 1}}}
	group.Sync(target, []Toast{sampleToast(1, "one")}, time.Now())
	group.SetHoverStateAt(output, 1, "", false)

	target[0].Info.Scale = 2
	group.Sync(target, []Toast{sampleToast(1, "one")}, time.Now())
	if removed != 1 {
		t.Fatalf("strip recreation reset callbacks = %d, want 1", removed)
	}
	if group.hoveredID != 0 || group.hoveredOutput != nil {
		t.Fatalf("hover after recreation = %d/%p, want cleared", group.hoveredID, group.hoveredOutput)
	}
	if len(created) != 2 || !created[0].destroyed {
		t.Fatalf("created/destroyed strips = %d/%v, want a recreated strip", len(created), created[0].destroyed)
	}
}
