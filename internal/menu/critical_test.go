package menu

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// menuInkColor reports whether the canvas contains a pixel in exactly the
// requested colour; glyph cores reach the solid colour before anti-aliasing.
func menuInkColor(canvas *render.Canvas, want color.RGBA) bool {
	for y := int32(0); y < canvas.H; y++ {
		for x := int32(0); x < canvas.W; x++ {
			offset := int(y)*int(canvas.Stride) + int(x)*4
			b, g, r, a := canvas.Pix[offset], canvas.Pix[offset+1], canvas.Pix[offset+2], canvas.Pix[offset+3]
			if b == want.B && g == want.G && r == want.R && a == want.A {
				return true
			}
		}
	}
	return false
}

// TestCriticalRowsUseTheReadableDangerTone pins the shared danger red on the
// card: error and critical rows draw #d08a8a and never the old #6b3a3a.
func TestCriticalRowsUseTheReadableDangerTone(t *testing.T) {
	readable := theme.DangerForeground
	oldDim := color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}

	if theme.MenuCriticalForeground != readable {
		t.Fatalf("MenuCriticalForeground = %#v, want %#v", theme.MenuCriticalForeground, readable)
	}
	if theme.MenuMeterCriticalText != readable {
		t.Fatalf("MenuMeterCriticalText = %#v, want %#v", theme.MenuMeterCriticalText, readable)
	}

	row := meterTestMenu(t, []Item{{
		ID:             "failed",
		Label:          "airtel",
		Detail:         "wrong password",
		DetailCritical: true,
		Height:         theme.MenuDetailRowHeight,
	}}, 300)
	canvas := drawSlideTest(row, 300, row.height)
	if !menuInkColor(canvas, readable) {
		t.Fatal("a critical row did not draw the readable danger tone")
	}
	if menuInkColor(canvas, oldDim) {
		t.Fatal("a critical row kept the dim #6b3a3a tone")
	}

	promptMenu := slideTestMenu(t, theme.BarBottom, 240, 320)
	promptMenu.ShowPrompt("wifi", "airtel", nil)
	promptMenu.PromptError("wrong password")
	promptMenu.promptProgress.Store(1000)
	promptMenu.publishDrawStateLocked()
	promptCanvas := drawSlideTest(promptMenu, 240, 320)
	if !menuInkColor(promptCanvas, readable) {
		t.Fatal("the prompt error did not draw the readable danger tone")
	}
	if menuInkColor(promptCanvas, oldDim) {
		t.Fatal("the prompt error kept the dim #6b3a3a tone")
	}
}

// TestWarningLabelOnlyRowUsesTheWarningTone covers both plain static warning
// shapes: the battery card's percentage with a trailing state and a label-only
// row. quietStaticRow must not dim either one back to the secondary tone.
func TestWarningLabelOnlyRowUsesTheWarningTone(t *testing.T) {
	cases := []struct {
		name string
		item Item
	}{
		{
			name: "battery status",
			item: Item{
				Label:         "20%",
				Trailing:      "on battery",
				Icon:          '\uf244',
				TightIcon:     true,
				DetailWarning: true,
				Static:        true,
				Height:        30,
			},
		},
		{
			name: "label only",
			item: Item{
				Label:         "20%",
				DetailWarning: true,
				Static:        true,
				Height:        30,
			},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			row := meterTestMenu(t, []Item{test.item}, 300)
			canvas := drawSlideTest(row, 300, row.height)
			if !menuInkColor(canvas, theme.MenuMeterWarningText) {
				t.Fatal("a warning row did not draw the warning tone on its label")
			}
			if menuInkColor(canvas, theme.MenuCriticalForeground) {
				t.Fatal("a warning row used the critical tone")
			}
		})
	}
}

// TestCriticalLabelOnlyRowUsesTheDangerTone covers a one-line static error row
// like the Bluetooth card's failed action: the message is the label, and it
// must still draw the readable danger red rather than the normal foreground.
func TestCriticalLabelOnlyRowUsesTheDangerTone(t *testing.T) {
	readable := theme.DangerForeground
	row := meterTestMenu(t, []Item{{
		Label:          "connection failed",
		DetailCritical: true,
		Static:         true,
		Height:         theme.MenuRowHeight,
	}}, 300)
	canvas := drawSlideTest(row, 300, row.height)
	if !menuInkColor(canvas, readable) {
		t.Fatal("a critical row without a detail line did not draw the danger tone on its label")
	}
}
