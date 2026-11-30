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
	tiny, err := render.LoadFace(theme.WorkspaceFontPattern, 10)
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	bold, err := render.LoadFace(theme.ModuleFontPattern, float64(theme.FontSize))
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	small, err := render.LoadFace(theme.WorkspaceFontPattern, 11)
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
	placeholder, err := render.LoadFace(theme.NerdFontPattern, 24)
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	return &render.FaceSet{Tiny: tiny, Bold: bold, Small: small, Fallback: fallback,
		Action: action, Placeholder: placeholder}
}

func TestDrawTextActionsAndCloseGlyph(t *testing.T) {
	faces := drawTestFaces(t)
	now := time.Unix(0, 0)
	toast := sampleToast(1, "Build finished")
	toast.Body = []string{"the build passed", "in 42 seconds"}
	toast.Actions = []Action{{Key: "default", Label: "Open"}, {Key: "reply", Label: "Reply"}}
	layout := layoutToast(faces, 1, toast)
	layout.EnterStart = now.Add(-theme.NotifyEnterDuration)
	layout.Closing = false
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
	const width, height, stride = 400, 160, 400 * 4
	pixels := make([]byte, stride*height)
	if Draw(pixels, width, height, stride, 1, state, now) {
		t.Fatal("settled toast reported animating")
	}
	pixel := func(x, y int) color.RGBA {
		offset := y*stride + x*4
		return color.RGBA{R: pixels[offset+2], G: pixels[offset+1], B: pixels[offset], A: pixels[offset+3]}
	}

	titleTop := theme.NotifyTravel + theme.NotifyPadding + theme.NotifyAppLine
	textPixels := 0
	for y := titleTop; y < titleTop+theme.NotifyTitleLine; y++ {
		for x := theme.NotifyTextIndent; x < theme.NotifyWidth-theme.NotifyPadding; x++ {
			got := pixel(int(x), int(y))
			if got != theme.BarBackground && got.R != theme.MenuHoverBackground.R {
				textPixels++
			}
		}
	}
	if textPixels == 0 {
		t.Fatal("title text drew no ink")
	}

	action := layout.Actions[0]
	hoverX := int(action.X + action.W/2)
	hoverY := int(action.Y + action.H/2 + theme.NotifyTravel)
	if got := pixel(hoverX, hoverY); got.R != theme.MenuSelectedBackground.R {
		t.Fatalf("action hover band = %+v", got)
	}

	placeholderX := theme.NotifyPadding + theme.NotifyImageSize/2
	placeholderY := theme.NotifyTravel + theme.NotifyPadding + theme.NotifyImageSize/2
	if got := pixel(int(placeholderX), int(placeholderY)); got == theme.BarBackground {
		t.Fatal("missing image drew no placeholder glyph")
	}

	if got := pixel(int(theme.NotifyWidth-1), int(theme.NotifyTravel+20)); got != theme.MenuDivider {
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
