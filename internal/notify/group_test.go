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
	if layout.H != 84 {
		t.Fatalf("height = %d, want 84", layout.H)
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
	empty := Toast{ID: 3}
	layout = layoutToast(nil, 1, empty)
	if layout.H != 64 {
		t.Fatalf("empty height = %d, want 64", layout.H)
	}
}

func TestLayoutPositionsOppositeTheBar(t *testing.T) {
	now := time.Unix(0, 0)
	entered := map[uint32]time.Time{1: now, 2: now}
	two := []Toast{sampleToast(1, "one"), sampleToast(2, "two")}

	bottom := buildStripState(nil, 1, theme.BarBottom, two, entered, now)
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

	top := buildStripState(nil, 1, theme.BarTop, two, entered, now)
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

	closeX := layout.Close.X + layout.Close.W/2
	closeY := layout.Close.Y + layout.Close.H/2 + theme.NotifyTravel
	interaction, ok := pressTarget(state, closeX, closeY, wl.BtnLeft)
	if !ok || interaction.Kind != InteractionDismiss {
		t.Fatalf("close hit = %+v, %v", interaction, ok)
	}

	action := layout.Actions[0]
	actionX := action.X + action.W/2
	actionY := action.Y + action.H/2 + theme.NotifyTravel
	interaction, ok = pressTarget(state, actionX, actionY, wl.BtnLeft)
	if !ok || interaction.Kind != InteractionAction || interaction.Action != "reply" {
		t.Fatalf("action hit = %+v, %v", interaction, ok)
	}

	interaction, ok = pressTarget(state, 100, theme.NotifyTravel+40, wl.BtnLeft)
	if !ok || interaction.Kind != InteractionDefault {
		t.Fatalf("body hit = %+v, %v", interaction, ok)
	}

	interaction, ok = pressTarget(state, 100, theme.NotifyTravel+40, wl.BtnRight)
	if !ok || interaction.Kind != InteractionDismiss {
		t.Fatalf("right click = %+v, %v", interaction, ok)
	}

	if _, ok := pressTarget(state, 400, 400, wl.BtnLeft); ok {
		t.Fatal("outside click hit a toast")
	}
}

func TestHoverTargetReportsToastAndAction(t *testing.T) {
	toast := sampleToast(7, "title")
	toast.Actions = []Action{{Key: "reply", Label: "Reply"}}
	layout := layoutToast(nil, 1, toast)
	state := &StripState{Toasts: []ToastLayout{layout}}
	state.Toasts[0].Y = theme.NotifyTravel

	if id, action := hoverTarget(state, 100, theme.NotifyTravel+40); id != 7 || action != "" {
		t.Fatalf("body hover = %d %q", id, action)
	}
	box := layout.Actions[0]
	if id, action := hoverTarget(state, box.X+box.W/2, box.Y+box.H/2+theme.NotifyTravel); id != 7 || action != "reply" {
		t.Fatalf("action hover = %d %q", id, action)
	}
	if id, _ := hoverTarget(state, 400, 400); id != 0 {
		t.Fatalf("outside hover id = %d", id)
	}
}

func TestClosingToastIgnoresClicks(t *testing.T) {
	toast := sampleToast(1, "title")
	toast.Closing = true
	layout := layoutToast(nil, 1, toast)
	state := &StripState{Toasts: []ToastLayout{layout}}
	state.Toasts[0].Y = theme.NotifyTravel
	if _, ok := pressTarget(state, 100, theme.NotifyTravel+40, wl.BtnLeft); ok {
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
func (f *fakeSurface) Hide()    {}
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

func TestDrawPaintsSquareToastAndHover(t *testing.T) {
	state := &StripState{
		Scale:     1,
		Placement: theme.BarBottom,
		Toasts: []ToastLayout{{
			Toast: sampleToast(1, "title"),
			W:     theme.NotifyWidth,
			H:     84,
			Y:     theme.NotifyTravel,
		}},
	}
	state.Toasts[0].Y = theme.NotifyTravel
	const width, height, stride = 400, 120, 400 * 4
	pixels := make([]byte, stride*height)
	Draw(pixels, width, height, stride, 1, state, time.Now())

	pixel := func(x, y int) color.RGBA {
		offset := y*stride + x*4
		return color.RGBA{R: pixels[offset+2], G: pixels[offset+1], B: pixels[offset], A: pixels[offset+3]}
	}
	if got := pixel(0, 20); got != theme.MenuDivider {
		t.Fatalf("border = %+v", got)
	}
	if got := pixel(5, 20); got.R != theme.BarBackground.R || got.A != 0xff {
		t.Fatalf("base = %+v", got)
	}
	if got := pixel(390, 20); got.A != 0 {
		t.Fatalf("outside = %+v", got)
	}
	if got := pixel(2, 20); got != theme.NotifyUrgencyNormal {
		t.Fatalf("accent = %+v", got)
	}

	state.HoveredID = 1
	pixels = make([]byte, stride*height)
	Draw(pixels, width, height, stride, 1, state, time.Now())
	if got := pixel(5, 20); got.R != theme.MenuHoverBackground.R {
		t.Fatalf("hover base = %+v", got)
	}
}

func TestDrawReturnsAnimatingOnlyWhileMoving(t *testing.T) {
	now := time.Unix(0, 0)
	state := &StripState{Scale: 1, Placement: theme.BarBottom, Toasts: []ToastLayout{{
		Toast: Toast{ID: 1, Summary: "x", Created: now}, W: theme.NotifyWidth, H: 64, Y: theme.NotifyTravel,
		EnterStart: now,
	}}}
	pixels := make([]byte, 4*80*200)
	if !Draw(pixels, 200, 80, 200*4, 1, state, now) {
		t.Fatal("enter frame not animating")
	}
	if Draw(pixels, 200, 80, 200*4, 1, state, now.Add(theme.NotifyEnterDuration)) {
		t.Fatal("settled toast still animating")
	}
}
