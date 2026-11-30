package notify

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func sampleToast(id uint32, summary string) Toast {
	return Toast{ID: id, AppName: "app", Summary: summary, Body: []string{"line one", "line two"}, Urgency: UrgencyNormal, Created: time.Unix(0, 0)}
}

func TestLayoutHeightAndTextFit(t *testing.T) {
	layout := layoutToast(nil, 1, sampleToast(1, "title"))
	if layout.H != 84 {
		t.Fatalf("height = %d, want 84", layout.H)
	}
	if layout.W != theme.NotifyMinWidth {
		t.Fatalf("width = %d, want the 200 px floor", layout.W)
	}
	if layout.Close.W != theme.NotifyCloseBox {
		t.Fatalf("actionless toast lost its close box: %+v", layout.Close)
	}
	withActions := sampleToast(2, "title")
	withActions.Actions = []Action{{Key: "default", Label: "Open"}, {Key: "reply", Label: "Reply"}}
	layout = layoutToast(nil, 1, withActions)
	if layout.H != 120 {
		t.Fatalf("action height = %d, want 120", layout.H)
	}
	if len(layout.Actions) != 1 || layout.Actions[0].Key != "reply" {
		t.Fatalf("actions = %+v", layout.Actions)
	}
	if layout.Close.W != 0 {
		t.Fatal("action toast drew both a button row and the X")
	}
	empty := Toast{ID: 3, Urgency: UrgencyNormal}
	layout = layoutToast(nil, 1, empty)
	if layout.H != 52 {
		t.Fatalf("empty height = %d, want 52", layout.H)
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

func TestLayoutImageColumn(t *testing.T) {
	toast := sampleToast(1, "title only")
	toast.Body = nil
	toast.HasImage = true
	layout := layoutToast(nil, 1, toast)
	if layout.H != theme.NotifyPadding*2+theme.NotifyImageSize {
		t.Fatalf("image height = %d", layout.H)
	}
	if layout.TitleY != theme.NotifyPadding+(theme.NotifyImageSize-theme.NotifyTitleLine)/2 {
		t.Fatalf("title y = %d", layout.TitleY)
	}
	plain := sampleToast(2, "title only")
	plain.Body = nil
	withoutImage := layoutToast(nil, 1, plain)
	if withoutImage.H >= layout.H {
		t.Fatal("text-only toast reserved image height")
	}
}

func TestLayoutPositionsOppositeTheBar(t *testing.T) {
	entered := map[uint32]time.Time{1: time.Unix(0, 0), 2: time.Unix(0, 0)}
	two := []Toast{sampleToast(1, "one"), sampleToast(2, "two")}

	bottom := buildStripState(nil, 1, theme.BarBottom, two, entered)
	if bottom.Toasts[0].Y != 0 {
		t.Fatalf("bottom newest y = %d", bottom.Toasts[0].Y)
	}
	if bottom.Toasts[1].Y != bottom.Toasts[0].H+theme.NotifyGap {
		t.Fatalf("bottom second y = %d", bottom.Toasts[1].Y)
	}
	wantHeight := bottom.Toasts[0].H + bottom.Toasts[1].H + theme.NotifyGap
	if bottom.Height != wantHeight {
		t.Fatalf("height = %d, want %d", bottom.Height, wantHeight)
	}
	maxWidth := int32(0)
	for _, toast := range bottom.Toasts {
		if toast.W > maxWidth {
			maxWidth = toast.W
		}
	}
	for _, toast := range bottom.Toasts {
		if toast.X+toast.W != maxWidth {
			t.Fatalf("toast right edge = %d, want %d", toast.X+toast.W, maxWidth)
		}
	}

	top := buildStripState(nil, 1, theme.BarTop, two, entered)
	if top.Toasts[1].Y != 0 {
		t.Fatalf("top oldest y = %d", top.Toasts[1].Y)
	}
	if top.Toasts[0].Y != top.Toasts[1].H+theme.NotifyGap {
		t.Fatalf("top newest y = %d", top.Toasts[0].Y)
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

func TestPressTargetCloseGlyphOnActionlessToast(t *testing.T) {
	layout := layoutToast(nil, 1, sampleToast(1, "title"))
	state := &StripState{Toasts: []ToastLayout{layout}}
	state.Toasts[0].Y = 0
	closeX := layout.X + layout.Close.X + layout.Close.W/2
	closeY := layout.Close.Y + layout.Close.H/2
	if interaction, ok := pressTarget(state, closeX, closeY, wl.BtnLeft); !ok ||
		interaction.Kind != InteractionDismiss {
		t.Fatalf("close hit = %+v, %v", interaction, ok)
	}
}

func TestHoverTargetReportsToastAndAction(t *testing.T) {
	toast := sampleToast(7, "title")
	toast.Actions = []Action{{Key: "reply", Label: "Reply"}}
	layout := layoutToast(nil, 1, toast)
	state := &StripState{Toasts: []ToastLayout{layout}}
	state.Toasts[0].Y = 0

	if id, action := hoverTarget(state, layout.X+30, 20); id != 7 || action != "" {
		t.Fatalf("body hover = %d %q", id, action)
	}
	box := layout.Actions[0]
	if id, action := hoverTarget(state, layout.X+box.X+box.W/2, box.Y+box.H/2); id != 7 || action != "reply" {
		t.Fatalf("action hover = %d %q", id, action)
	}
	if id, _ := hoverTarget(state, theme.NotifyMaxWidth+10, 400); id != 0 {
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

func countReddish(pixels []byte, stride, x0, y0, x1 int) int {
	count := 0
	for x := x0; x < x1; x++ {
		pixel := pixelAtColor(pixels, stride, x, y0)
		if pixel.A > 0 && pixel.R > pixel.G+20 && pixel.R > pixel.B+20 {
			count++
		}
	}
	return count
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
	group := NewGroup(func(output *wl.Output, info wl.OutputInfo, placement theme.BarPlacement, state *StripState) (Surface, error) {
		surface := &fakeSurface{state: state}
		created = append(created, surface)
		return surface, nil
	}, theme.BarPlacement{Position: theme.BarBottom})
	target := Target{Output: output, Info: wl.OutputInfo{Scale: 1, Width: 1920, Height: 1080}}

	group.Sync([]Target{target}, []Toast{sampleToast(1, "one")}, now)
	if len(created) != 1 || created[0].state.Toasts[0].ID != 1 {
		t.Fatalf("created = %+v", created)
	}
	if !group.Visible() {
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
	if !created[0].destroyed || group.Visible() {
		t.Fatal("empty sync did not destroy the strip")
	}
}

func TestGroupRecreatesOnScaleChange(t *testing.T) {
	output := &wl.Output{}
	now := time.Unix(0, 0)
	var created []*fakeSurface
	group := NewGroup(func(output *wl.Output, info wl.OutputInfo, placement theme.BarPlacement, state *StripState) (Surface, error) {
		surface := &fakeSurface{state: state}
		created = append(created, surface)
		return surface, nil
	}, theme.BarPlacement{Position: theme.BarBottom})
	group.Sync([]Target{{Output: output, Info: wl.OutputInfo{Scale: 1, Width: 1920, Height: 1080}}}, []Toast{sampleToast(1, "one")}, now)
	group.Sync([]Target{{Output: output, Info: wl.OutputInfo{Scale: 2, Width: 1920, Height: 1080}}}, []Toast{sampleToast(1, "one")}, now)
	if len(created) != 2 || !created[0].destroyed {
		t.Fatalf("created = %d, first destroyed = %v", len(created), created[0].destroyed)
	}
}

func TestStripGeometryAnchorsOppositeTheBar(t *testing.T) {
	anchor, top, bottom, right := stripGeometry(theme.BarBottom)
	if anchor != wl.AnchorRight|wl.AnchorTop || top != theme.NotifyEdgeInset || bottom != 0 || right != 0 {
		t.Fatalf("bottom geometry = %d %d %d %d", anchor, top, bottom, right)
	}
	anchor, top, bottom, right = stripGeometry(theme.BarTop)
	if anchor != wl.AnchorRight|wl.AnchorBottom || bottom != theme.NotifyEdgeInset || top != 0 || right != 0 {
		t.Fatalf("top geometry = %d %d %d %d", anchor, top, bottom, right)
	}
}

func TestStripWidthAndTravelReachTheRightEdge(t *testing.T) {
	now := time.Unix(0, 0)
	entered := map[uint32]time.Time{1: now, 2: now}
	visible := []Toast{sampleToast(1, "one"), sampleToast(2, "two")}
	state := buildStripState(nil, 1, theme.BarBottom, visible, entered)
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
	state := buildStripState(nil, 1, theme.BarBottom, []Toast{sampleToast(1, "one")}, map[uint32]time.Time{1: time.Unix(0, 0)})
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
	if got := pixel(0, 0); got.A != 0 {
		t.Fatalf("rounded corner = %+v", got)
	}
	if got := pixel(int(layout.X+1), int(20)); got != theme.NotifyUrgencyCritical {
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

func TestCriticalAccentPixelsReachTopAndBottom(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		toast := Toast{ID: 1, Summary: "critical", Urgency: UrgencyCritical, Created: time.Unix(0, 0)}
		layout := layoutToast(nil, scale, toast)
		settled := time.Unix(0, 0).Add(-theme.NotifyEnterDuration)
		state := buildStripState(nil, scale, theme.BarBottom, []Toast{toast}, map[uint32]time.Time{1: settled})
		layout = state.Toasts[0]
		const width int32 = 720
		height := int32(200)
		stride := int(width) * 4
		pixels := make([]byte, int(stride)*int(height))
		Draw(pixels, width, height, int32(stride), scale, state, time.Unix(0, 0))
		top := int((layout.Y + 1) * scale)
		bottom := int((layout.Y+layout.H-1)*scale) - 1
		left := int(layout.X * scale)
		if got := countReddish(pixels, int(stride), left, top, left+int(theme.NotifyCornerRadius*scale)+4); got == 0 {
			t.Fatalf("scale %d top edge has no accent", scale)
		}
		if got := countReddish(pixels, int(stride), left, bottom, left+int(theme.NotifyCornerRadius*scale)+4); got == 0 {
			t.Fatalf("scale %d bottom edge has no accent", scale)
		}
		mid := int((layout.Y + layout.H/2) * scale)
		if got := countColour(pixels, int(stride), left+int(scale), mid, left+int(4*scale), theme.NotifyUrgencyCritical); got != int(theme.NotifyAccentWidth*scale) {
			t.Fatalf("scale %d mid accent width = %d", scale, got)
		}
		if got := pixelAtColor(pixels, int(stride), left, top); got.A != 0 {
			t.Fatalf("scale %d accent poked outside the top-left corner: %+v", scale, got)
		}
	}
}

func TestCloseBoxMovesWithToastYAndCentresOnTitle(t *testing.T) {
	toast := Toast{ID: 1, Summary: "", Body: nil, Urgency: UrgencyNormal, Created: time.Unix(0, 0)}
	layout := layoutToast(nil, 1, toast)
	if layout.Close.W != theme.NotifyCloseBox || layout.Close.H != theme.NotifyCloseBox {
		t.Fatalf("close size = %+v", layout.Close)
	}
	if layout.Close.X+layout.Close.W != layout.W-theme.NotifyPadding {
		t.Fatalf("close right edge = %d", layout.Close.X+layout.Close.W)
	}
	if layout.Close.Y < theme.NotifyPadding || layout.Close.Y+layout.Close.H > layout.H-theme.NotifyPadding {
		t.Fatalf("close box outside padding: %+v height %d", layout.Close, layout.H)
	}
	closeCenter := layout.Close.Y*2 + layout.Close.H
	titleCenter := layout.TitleY*2 + theme.NotifyTitleLine
	if diff := closeCenter - titleCenter; diff < -2 || diff > 2 {
		t.Fatalf("close/title centre off by %d: close %+v title y %d", diff, layout.Close, layout.TitleY)
	}
}

func TestCloseGlyphMovesWithSlide(t *testing.T) {
	now := time.Unix(0, 0)
	faces := drawTestFaces(t)
	toast := Toast{ID: 1, Summary: "", Urgency: UrgencyNormal, Created: now}
	state := buildStripState(faces, 1, theme.BarBottom, []Toast{toast}, map[uint32]time.Time{1: now})
	layout := state.Toasts[0]
	width := int(state.Width)
	const height = 160
	stride := width * 4

	glyphLeft := func(enterStart time.Time) int {
		state.Toasts[0].EnterStart = enterStart
		pixels := make([]byte, stride*height)
		Draw(pixels, int32(width), height, int32(stride), 1, state, now)
		x0 := int(layout.X+layout.Close.X) - 2
		x1 := int(state.Width)
		y0 := int(layout.Y + layout.Close.Y)
		y1 := int(layout.Y + layout.Close.Y + layout.Close.H)
		for x := x0; x < x1; x++ {
			for y := y0; y < y1; y++ {
				pixel := pixelAtColor(pixels, stride, x, y)
				if pixel.R > 0x70 && pixel.R < 0xc0 {
					return x
				}
			}
		}
		return -1
	}

	settled := glyphLeft(now.Add(-theme.NotifyEnterDuration))
	mid := glyphLeft(now.Add(-theme.NotifyEnterDuration / 2))
	if settled < 0 || mid < 0 {
		t.Fatalf("close glyph not found: settled=%d mid=%d", settled, mid)
	}
	if mid <= settled {
		t.Fatalf("close glyph did not slide right: settled %d, mid %d", settled, mid)
	}
	expected := float64(slideTravel(state.Width, layout.X)) * (1 - render.EaseOutQuint(0.5))
	if diff := mid - settled - int(math.Round(expected)); diff < -1 || diff > 1 {
		t.Fatalf("close glyph slide = %d, want %d", mid-settled, int(math.Round(expected)))
	}
	if first := glyphLeft(now); first != -1 {
		t.Fatalf("close glyph visible on the first frame at x=%d", first)
	}
}

func TestSlideClipVisibilityAt1xAnd2x(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		now := time.Unix(0, 0)
		toast := Toast{ID: 1, Summary: "critical", Urgency: UrgencyCritical, Created: now}
		state := buildStripState(nil, scale, theme.BarBottom, []Toast{toast}, map[uint32]time.Time{1: now})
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
	group := NewGroup(func(output *wl.Output, info wl.OutputInfo, placement theme.BarPlacement, state *StripState) (Surface, error) {
		surface := &fakeSurface{state: state}
		created = append(created, surface)
		return surface, nil
	}, theme.BarPlacement{Position: theme.BarBottom})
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

func TestCloseGlyphFollowsToastY(t *testing.T) {
	now := time.Unix(0, 0)
	faces := drawTestFaces(t)
	toast := Toast{ID: 1, Summary: "", Urgency: UrgencyNormal, Created: now}
	state := buildStripState(faces, 1, theme.BarBottom, []Toast{toast}, map[uint32]time.Time{1: now.Add(-theme.NotifyEnterDuration)})
	state.Toasts[0].EnterStart = now.Add(-theme.NotifyEnterDuration)
	width := int(state.Width)
	const height = 300
	stride := width * 4

	glyphTop := func(y int32) int {
		state.Toasts[0].Y = y
		pixels := make([]byte, stride*height)
		Draw(pixels, int32(width), height, int32(stride), 1, state, now)
		x0 := int(state.Toasts[0].X + state.Toasts[0].Close.X)
		x1 := int(state.Toasts[0].X + state.Toasts[0].Close.X + state.Toasts[0].Close.W)
		for y := 0; y < height; y++ {
			for x := x0; x < x1; x++ {
				pixel := pixelAtColor(pixels, stride, x, y)
				if pixel.R > 0x70 && pixel.R < 0xc0 {
					return y
				}
			}
		}
		return -1
	}

	first := glyphTop(0)
	shifted := glyphTop(50)
	if first < 0 || shifted < 0 {
		t.Fatalf("close glyph not found: %d %d", first, shifted)
	}
	if shifted-first != 50 {
		t.Fatalf("close glyph did not follow toast.Y: %d -> %d", first, shifted)
	}
}
