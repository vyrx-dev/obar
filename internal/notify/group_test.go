package notify

import (
	"image/color"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

func sampleToast(id uint32, summary string) Toast {
	return Toast{ID: id, AppName: "app", Summary: summary, Body: []string{"line one", "line two"}, Urgency: UrgencyNormal, Created: time.Unix(0, 0)}
}

func TestLayoutHeightAndTextFit(t *testing.T) {
	layout := layoutToast(nil, 1, sampleToast(1, "title"))
	if layout.H != 75 {
		t.Fatalf("height = %d, want 75", layout.H)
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
	if layout.H != 111 {
		t.Fatalf("action height = %d, want 111", layout.H)
	}
	if len(layout.Actions) != 1 || layout.Actions[0].Key != "reply" {
		t.Fatalf("actions = %+v", layout.Actions)
	}
	if layout.Close.W != 0 {
		t.Fatal("action toast drew both a button row and the X")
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
	if bottom.Toasts[0].Y != theme.NotifyTravel {
		t.Fatalf("bottom newest y = %d", bottom.Toasts[0].Y)
	}
	if bottom.Toasts[1].Y != theme.NotifyTravel+bottom.Toasts[0].H+theme.NotifyGap {
		t.Fatalf("bottom second y = %d", bottom.Toasts[1].Y)
	}
	wantHeight := bottom.Toasts[0].H + bottom.Toasts[1].H + theme.NotifyGap + theme.NotifyTravel
	if bottom.Height != wantHeight {
		t.Fatalf("height = %d, want %d", bottom.Height, wantHeight)
	}
	for _, toast := range bottom.Toasts {
		if toast.X+toast.W != theme.NotifyMaxWidth {
			t.Fatalf("toast right edge = %d", toast.X+toast.W)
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
	state.Toasts[0].Y = theme.NotifyTravel

	action := layout.Actions[0]
	actionX := layout.X + action.X + action.W/2
	actionY := theme.NotifyTravel + action.Y + action.H/2
	if interaction, ok := pressTarget(state, actionX, actionY, wl.BtnLeft); !ok ||
		interaction.Kind != InteractionAction || interaction.Action != "reply" {
		t.Fatalf("action hit = %+v, %v", interaction, ok)
	}
	if interaction, ok := pressTarget(state, layout.X+30, theme.NotifyTravel+20, wl.BtnLeft); !ok ||
		interaction.Kind != InteractionDefault {
		t.Fatalf("body hit = %+v, %v", interaction, ok)
	}
	if interaction, ok := pressTarget(state, layout.X+30, theme.NotifyTravel+20, wl.BtnRight); !ok ||
		interaction.Kind != InteractionDismiss {
		t.Fatalf("right click = %+v, %v", interaction, ok)
	}
	if _, ok := pressTarget(state, theme.NotifyMaxWidth+10, theme.NotifyTravel+20, wl.BtnLeft); ok {
		t.Fatal("outside click hit a toast")
	}
}

func TestPressTargetCloseGlyphOnActionlessToast(t *testing.T) {
	layout := layoutToast(nil, 1, sampleToast(1, "title"))
	state := &StripState{Toasts: []ToastLayout{layout}}
	state.Toasts[0].Y = theme.NotifyTravel
	closeX := layout.X + layout.Close.X + layout.Close.W/2
	closeY := theme.NotifyTravel + layout.Close.Y + layout.Close.H/2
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
	state.Toasts[0].Y = theme.NotifyTravel

	if id, action := hoverTarget(state, layout.X+30, theme.NotifyTravel+20); id != 7 || action != "" {
		t.Fatalf("body hover = %d %q", id, action)
	}
	box := layout.Actions[0]
	if id, action := hoverTarget(state, layout.X+box.X+box.W/2, theme.NotifyTravel+box.Y+box.H/2); id != 7 || action != "reply" {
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
	state.Toasts[0].Y = theme.NotifyTravel
	if _, ok := pressTarget(state, layout.X+30, theme.NotifyTravel+20, wl.BtnLeft); ok {
		t.Fatal("closing toast accepted a click")
	}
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
	if got := created[0].state.Height; got != created[0].state.Toasts[0].H+theme.NotifyTravel {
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
	width, anchor, top, bottom, right := stripGeometry(theme.BarBottom)
	if width != theme.NotifyMaxWidth || anchor != wl.AnchorRight|wl.AnchorTop ||
		top != theme.NotifyEdgeInset-theme.NotifyTravel || bottom != 0 || right != theme.NotifyEdgeInset {
		t.Fatalf("bottom geometry = %d %d %d %d %d", width, anchor, top, bottom, right)
	}
	_, anchor, top, bottom, _ = stripGeometry(theme.BarTop)
	if anchor != wl.AnchorRight|wl.AnchorBottom || bottom != theme.NotifyEdgeInset-theme.NotifyTravel || top != 0 {
		t.Fatalf("top geometry = %d %d %d", anchor, top, bottom)
	}
}

func TestSettledInputRectsIgnoreTravel(t *testing.T) {
	state := buildStripState(nil, 1, theme.BarBottom, []Toast{sampleToast(1, "one")}, map[uint32]time.Time{1: time.Unix(0, 0)})
	rects := settledInputRects(state)
	if len(rects) != 1 {
		t.Fatalf("rects = %+v", rects)
	}
	toast := state.Toasts[0]
	if rects[0].Y != toast.Y || rects[0].X != toast.X || rects[0].Width != toast.W || rects[0].Height != toast.H {
		t.Fatalf("input rect = %+v, toast = %+v", rects[0], toast)
	}
	if rects[0].Y == 0 {
		t.Fatal("input rect lost the travel band offset")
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
	layout.Y = theme.NotifyTravel
	state := &StripState{
		Scale:     1,
		Placement: theme.BarBottom,
		Toasts:    []ToastLayout{layout},
	}
	const width, height, stride = 400, 160, 400 * 4
	pixels := make([]byte, stride*height)
	Draw(pixels, width, height, stride, 1, state, time.Now())

	pixel := func(x, y int) color.RGBA {
		offset := y*stride + x*4
		return color.RGBA{R: pixels[offset+2], G: pixels[offset+1], B: pixels[offset], A: pixels[offset+3]}
	}
	if got := pixel(int(layout.X+layout.W/2), int(theme.NotifyTravel)); got != theme.MenuDivider {
		t.Fatalf("top border = %+v", got)
	}
	if got := pixel(int(layout.X+30), int(theme.NotifyTravel+30)); got.R != theme.BarBackground.R || got.A != 0xff {
		t.Fatalf("base = %+v", got)
	}
	if got := pixel(0, 0); got.A != 0 {
		t.Fatalf("rounded corner = %+v", got)
	}
	if got := pixel(int(layout.X+1), int(theme.NotifyTravel+20)); got != theme.NotifyUrgencyCritical {
		t.Fatalf("critical accent = %+v", got)
	}

	state.HoveredID = 1
	pixels = make([]byte, stride*height)
	Draw(pixels, width, height, stride, 1, state, time.Now())
	if got := pixel(int(layout.X+30), int(theme.NotifyTravel+30)); got.R != theme.MenuHoverBackground.R {
		t.Fatalf("hover base = %+v", got)
	}
}

func TestDrawReturnsAnimatingOnlyWhileMoving(t *testing.T) {
	now := time.Unix(0, 0)
	toast := Toast{ID: 1, Summary: "x", Urgency: UrgencyNormal, Created: now}
	layout := layoutToast(nil, 1, toast)
	layout.Y = theme.NotifyTravel
	state := &StripState{Scale: 1, Placement: theme.BarBottom, Toasts: []ToastLayout{layout}}
	state.Toasts[0].EnterStart = now
	pixels := make([]byte, 4*400*200)
	if !Draw(pixels, 400, 200, 400*4, 1, state, now) {
		t.Fatal("enter frame not animating")
	}
	if Draw(pixels, 400, 200, 400*4, 1, state, now.Add(theme.NotifyEnterDuration)) {
		t.Fatal("settled toast still animating")
	}
}
