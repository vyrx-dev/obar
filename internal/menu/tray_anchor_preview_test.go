package menu

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// TestTrayAnchorPreview writes an offscreen picture of the tray card at a
// mid-bar icon x. It is gated because it only exists for a manual visual check:
//
//	OBAR_TRAY_ANCHOR_PREVIEW=/tmp/opencode/tray-anchor-preview.png \
//	  go test ./internal/menu -run TestTrayAnchorPreview -count=1
func TestTrayAnchorPreview(t *testing.T) {
	path := os.Getenv("OBAR_TRAY_ANCHOR_PREVIEW")
	if path == "" {
		t.Skip("set OBAR_TRAY_ANCHOR_PREVIEW to write the preview")
	}
	const (
		outputWidth = 960
		barHeight   = theme.BarHeight
		iconRight   = 780
	)
	cardLeft := iconRight - theme.TrayMenuWidth

	m := slideTestMenu(t, theme.BarTop, theme.TrayMenuWidth, 180)
	m.SetItems(Header{}, []Item{
		{ID: "one", Label: "Open"},
		{ID: "two", Label: "Pause"},
		{ID: "three", Label: "Next"},
		{ID: "four", Label: "Previous"},
		{ID: "five", Label: "Settings"},
		{ID: "six", Label: "Quit"},
	})
	cardHeight := m.height
	m.anchor = AnchorAt
	m.anchorLeft = cardLeft
	m.popupX = cardLeft
	m.publishDrawStateLocked()
	card := drawSlideTest(m, theme.TrayMenuWidth, cardHeight)

	height := barHeight + cardHeight + 16
	out := &render.Canvas{
		Pix:    make([]byte, outputWidth*height*4),
		W:      outputWidth,
		H:      height,
		Stride: outputWidth * 4,
	}
	out.Fill(color.RGBA{R: 0x2e, G: 0x2e, B: 0x2e, A: 0xff})
	out.FillRect(0, 0, outputWidth, barHeight, theme.BarBackground)
	// Three tray icons ending exactly on the card's right edge.
	for i := int32(0); i < 3; i++ {
		x := iconRight - (3-i)*16
		out.FillRect(x, 8, 12, 12, theme.ModuleForeground)
	}
	out.FillRect(iconRight-1, 0, 1, barHeight, theme.NixUpdateWarningForeground)

	// The card surface is drawn card-local, so lift it onto the output at the
	// documented screen x.
	for y := int32(0); y < cardHeight; y++ {
		src := y * card.Stride
		dst := (barHeight + y) * out.Stride
		copy(out.Pix[dst+cardLeft*4:dst+(cardLeft+theme.TrayMenuWidth)*4],
			card.Pix[src:src+theme.TrayMenuWidth*4])
	}

	img := image.NewNRGBA(image.Rect(0, 0, int(outputWidth), int(height)))
	for i := 0; i+3 < len(out.Pix); i += 4 {
		img.Pix[i+0] = out.Pix[i+2]
		img.Pix[i+1] = out.Pix[i+1]
		img.Pix[i+2] = out.Pix[i+0]
		img.Pix[i+3] = out.Pix[i+3]
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("preview dir: %v", err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("preview file: %v", err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatalf("preview encode: %v", err)
	}
	t.Logf("wrote %s", path)
}
