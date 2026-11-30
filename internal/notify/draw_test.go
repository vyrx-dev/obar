package notify

import (
	"image/color"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func drawTestFaces(t *testing.T) *render.FaceSet {
	t.Helper()
	title, err := render.LoadFace(theme.ModuleFontPattern, 13)
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	body, err := render.LoadFace(theme.WorkspaceFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	fallback, err := render.LoadFace(theme.NerdFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	action, err := render.LoadFace(theme.NerdFontPattern, 14)
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	return &render.FaceSet{Primary: body, Bold: body, Title: title, Fallback: fallback, Action: action}
}

func pixelAt(pixels []byte, stride, x, y int) color.RGBA {
	offset := y*stride + x*4
	return color.RGBA{R: pixels[offset+2], G: pixels[offset+1], B: pixels[offset], A: pixels[offset+3]}
}

func inkInBand(pixels []byte, stride int, state *StripState, index int, bandTop, bandHeight int32) int {
	toast := state.Toasts[index]
	count := 0
	for y := int(toast.Y + bandTop); y < int(toast.Y+bandTop+bandHeight); y++ {
		for x := int(toast.X + theme.NotifyPadding); x < int(toast.X+toast.W-theme.NotifyPadding); x++ {
			got := pixelAt(pixels, stride, x, y)
			if got != theme.BarBackground && got != theme.MenuHoverBackground && got.A != 0 {
				count++
			}
		}
	}
	return count
}

func TestDrawTextPerToastOffsets(t *testing.T) {
	faces := drawTestFaces(t)
	now := time.Unix(0, 0)
	// A non-default action removes the X, so the only ink in the title band
	// is the title itself.
	visible := []Toast{
		{ID: 1, Summary: "alpha", Actions: []Action{{Key: "dismiss", Label: "Dismiss"}}, Urgency: UrgencyNormal, Created: now},
		{ID: 2, Summary: "beta", Actions: []Action{{Key: "dismiss", Label: "Dismiss"}}, Urgency: UrgencyNormal, Created: now},
		{ID: 3, Summary: "gamma", Actions: []Action{{Key: "dismiss", Label: "Dismiss"}}, Urgency: UrgencyNormal, Created: now},
	}
	entered := map[uint32]time.Time{1: now.Add(-time.Second), 2: now.Add(-time.Second), 3: now.Add(-time.Second)}
	state := buildStripState(faces, 1, theme.BarBottom, visible, entered)
	const width, height, stride = 400, 400, 400 * 4
	pixels := make([]byte, stride*height)
	if Draw(pixels, width, height, stride, 1, state, now) {
		t.Fatal("settled stack reported animating")
	}
	for index := range state.Toasts {
		toast := state.Toasts[index]
		if ink := inkInBand(pixels, stride, state, index, toast.TitleY, theme.NotifyTitleLine); ink == 0 {
			t.Fatalf("toast %d title band blank at y=%d", index, toast.Y+toast.TitleY)
		}
	}
	// The title bands must not overlap: each toast's ink starts below the
	// previous toast's top and above its own bottom.
	for index := 1; index < len(state.Toasts); index++ {
		if state.Toasts[index].Y <= state.Toasts[index-1].Y+state.Toasts[index-1].H {
			t.Fatalf("toast %d overlaps its predecessor", index)
		}
	}
}

func TestDrawTextActionsAndCloseGlyph(t *testing.T) {
	faces := drawTestFaces(t)
	now := time.Unix(0, 0)
	toast := sampleToast(1, "Build finished")
	toast.Body = []string{"the build passed", "in 42 seconds"}
	toast.Actions = []Action{{Key: "default", Label: "Open"}, {Key: "reply", Label: "Reply"}}
	layout := layoutToast(faces, 1, toast)
	layout.EnterStart = now.Add(-theme.NotifyEnterDuration)
	state := &StripState{
		Toasts:        []ToastLayout{layout},
		Faces:         faces,
		Scale:         1,
		Placement:     theme.BarBottom,
		HoveredID:     1,
		HoveredAction: "reply",
		Height:        layout.H + theme.NotifyTravel,
	}
	state.Toasts[0].Y = theme.NotifyTravel
	const width, height, stride = 400, 200, 400 * 4
	pixels := make([]byte, stride*height)
	if Draw(pixels, width, height, stride, 1, state, now) {
		t.Fatal("settled toast reported animating")
	}
	if ink := inkInBand(pixels, stride, state, 0, layout.TitleY, theme.NotifyTitleLine); ink == 0 {
		t.Fatal("title text drew no ink")
	}
	if ink := inkInBand(pixels, stride, state, 0, layout.BodyY, theme.NotifyBodyLine*2); ink == 0 {
		t.Fatal("body text drew no ink")
	}

	action := layout.Actions[0]
	hoverX := int(layout.X + action.X + 2)
	hoverY := int(theme.NotifyTravel + action.Y + action.H/2)
	if got := pixelAt(pixels, stride, hoverX, hoverY); got.R != theme.MenuSelectedBackground.R {
		t.Fatalf("action hover band = %+v", got)
	}
	if got := pixelAt(pixels, stride, int(layout.X+layout.W-1), int(theme.NotifyTravel+20)); got != theme.MenuDivider {
		t.Fatalf("right border = %+v", got)
	}
}

func TestDrawNilStateClearsBuffer(t *testing.T) {
	pixels := make([]byte, 4*10*10)
	for index := range pixels {
		pixels[index] = 0xff
	}
	if Draw(pixels, 10, 10, 40, 1, nil, time.Now()) {
		t.Fatal("nil state animating")
	}
	for index := range pixels {
		if pixels[index] != 0 {
			t.Fatalf("buffer byte %d = %d", index, pixels[index])
		}
	}
}
