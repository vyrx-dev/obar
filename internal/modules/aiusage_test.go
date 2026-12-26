package modules

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func TestAIUsageIconAndPercent(t *testing.T) {
	faces := iconFaces(t)
	if aiUsageIcon != '\U000F16A3' {
		t.Fatalf("AI usage glyph = %U, want md-robot_excited U+F16A3", aiUsageIcon)
	}
	if !faces.HasIcon(aiUsageIcon) {
		t.Fatalf("the 13 px icon face has no %U glyph", aiUsageIcon)
	}
	canvas := newIconCanvas()
	const nextLeft int32 = 1900
	left, right := DrawAIUsage(canvas, faces, 1, nextLeft, 62, -1, true, ModeIconText)

	inkWidth := iconInkWidth(t, faces, aiUsageIcon)
	wantWidth := inkWidth + iconValueGap + int32(faces.MeasureStringBold("62%"))
	if width := right - left; width != wantWidth {
		t.Fatalf("AI usage width = %d, want %d", right-left, wantWidth)
	}
	if right+theme.ModuleTextGap != nextLeft {
		t.Fatalf("AI usage right edge = %d, want %d", right, nextLeft-theme.ModuleTextGap)
	}
	if !hasInkColor(canvas, left, left+inkWidth, theme.ModuleForeground) {
		t.Fatal("AI usage glyph is not in the normal module colour")
	}
	if !hasInkColor(canvas, left+inkWidth+iconValueGap, right, theme.ModuleForeground) {
		t.Fatal("AI usage value is not in the normal module colour")
	}
	if hasInkColor(canvas, left, right, theme.AIUsageWarningForeground) ||
		hasInkColor(canvas, left, right, theme.AIUsageCriticalForeground) {
		t.Fatal("normal AI usage drew in a zone colour")
	}
}

func TestAIUsageCriticalToneIsTheReadableRed(t *testing.T) {
	want := theme.DangerForeground
	if theme.AIUsageCriticalForeground != want {
		t.Fatalf("AI critical tone = %#v, want %#v", theme.AIUsageCriticalForeground, want)
	}
	if theme.AIUsageCriticalForeground != theme.CPUCriticalForeground {
		t.Fatal("the AI module does not share the bar's readable danger tone")
	}
}

func TestAIUsageZoneThresholds(t *testing.T) {
	cases := []struct {
		percent int
		want    uint8 // blue channel distinguishes the three tones
	}{
		{-1, theme.ModuleForeground.B},
		{0, theme.ModuleForeground.B},
		{theme.AIUsageWarningUsage - 1, theme.ModuleForeground.B},
		{theme.AIUsageWarningUsage, theme.AIUsageWarningForeground.B},
		{theme.AIUsageCriticalUsage - 1, theme.AIUsageWarningForeground.B},
		{theme.AIUsageCriticalUsage, theme.AIUsageCriticalForeground.B},
		{100, theme.AIUsageCriticalForeground.B},
	}
	for _, tc := range cases {
		if got := aiUsageZoneForeground(tc.percent).B; got != tc.want {
			t.Fatalf("zone for %d%% = %#x, want %#x", tc.percent, got, tc.want)
		}
	}
}

func TestAIUsageLongWindowTintsOnlyTheGlyph(t *testing.T) {
	faces := iconFaces(t)
	const nextLeft int32 = 1900
	inkWidth := iconInkWidth(t, faces, aiUsageIcon)

	cases := []struct {
		name      string
		long      int
		wantGlyph color.RGBA
	}{
		{"normal", theme.AIUsageWarningUsage - 1, theme.ModuleForeground},
		{"warning", theme.AIUsageWarningUsage, theme.AIUsageWarningForeground},
		{"critical", theme.AIUsageCriticalUsage, theme.AIUsageCriticalForeground},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			canvas := newIconCanvas()
			left, right := DrawAIUsage(canvas, faces, 1, nextLeft, 8, tc.long, true, ModeIconText)
			if !hasInkColor(canvas, left, left+inkWidth, tc.wantGlyph) {
				t.Fatalf("glyph did not take the %s tone %#v", tc.name, tc.wantGlyph)
			}
			if !hasInkColor(canvas, left+inkWidth+iconValueGap, right, theme.ModuleForeground) {
				t.Fatalf("the 5h value changed colour in the %s zone", tc.name)
			}
			if hasInkColor(canvas, left+inkWidth+iconValueGap, right, theme.AIUsageCriticalForeground) ||
				hasInkColor(canvas, left+inkWidth+iconValueGap, right, theme.AIUsageWarningForeground) {
				t.Fatalf("the 5h value took a zone tone in the %s zone", tc.name)
			}
		})
	}
}

func TestAIUsageHighValueWithNoLongWindowStaysNormal(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	left, right := DrawAIUsage(canvas, faces, 1, 1900, 95, -1, true, ModeIcon)
	if hasInkColor(canvas, left, right, theme.AIUsageCriticalForeground) ||
		hasInkColor(canvas, left, right, theme.AIUsageWarningForeground) {
		t.Fatal("a high 5h value without a long-horizon metric tinted the module")
	}
}

func TestAIUsageWithoutDataUsesTextPlaceholder(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	left, right := DrawAIUsage(canvas, faces, 1, 1900, 0, -1, false, ModeText)
	wantWidth := int32(faces.MeasureStringBold("ai --"))
	if width := right - left; width != wantWidth {
		t.Fatalf("AI usage placeholder width = %d, want %d", width, wantWidth)
	}
	if !hasInkColor(canvas, left, right, theme.ModuleForeground) {
		t.Fatal("AI usage placeholder is not in the normal colour")
	}
	iconCanvas := newIconCanvas()
	iconLeft, iconRight := DrawAIUsage(iconCanvas, faces, 1, 1900, 0, -1, false, ModeIcon)
	if width, want := iconRight-iconLeft, iconInkWidth(t, faces, aiUsageIcon); width != want {
		t.Fatalf("AI usage placeholder icon width = %d, want %d", width, want)
	}
	iconTextCanvas := newIconCanvas()
	iconTextLeft, iconTextRight := DrawAIUsage(iconTextCanvas, faces, 1, 1900, 0, -1, false, ModeIconText)
	wantWidth = int32(faces.MeasureStringBold("--")) + iconInkWidth(t, faces, aiUsageIcon) + iconValueGap
	if width := iconTextRight - iconTextLeft; width != wantWidth {
		t.Fatalf("AI usage placeholder icon+text width = %d, want %d", width, wantWidth)
	}
}

func TestAIUsageMissingGlyphFallsBackToText(t *testing.T) {
	faces := iconFaces(t)
	textFaces := &render.FaceSet{Primary: faces.Primary, Bold: faces.Bold}
	canvas := newIconCanvas()
	left, right := DrawAIUsage(canvas, textFaces, 1, 1900, 62, theme.AIUsageWarningUsage, true, ModeIcon)
	wantWidth := int32(textFaces.MeasureStringBold("ai 62%"))
	if width := right - left; width != wantWidth {
		t.Fatalf("AI usage text fallback width = %d, want %d", width, wantWidth)
	}
	labelWidth := int32(textFaces.MeasureStringBold("ai "))
	if !hasInkColor(canvas, left, left+labelWidth, theme.AIUsageWarningForeground) {
		t.Fatal("the text fallback did not tint its ai token")
	}
	if !hasInkColor(canvas, left+labelWidth, right, theme.ModuleForeground) {
		t.Fatal("the text fallback tinted its value")
	}
}

func TestAIUsageTextMode(t *testing.T) {
	faces := iconFaces(t)
	canvas := newIconCanvas()
	left, right := DrawAIUsage(canvas, faces, 1, 1900, 4, -1, true, ModeText)
	wantWidth := int32(faces.MeasureStringBold("ai 4%"))
	if width := right - left; width != wantWidth {
		t.Fatalf("text mode width = %d, want %d", width, wantWidth)
	}
	if !hasInkColor(canvas, left, right, theme.ModuleForeground) {
		t.Fatal("text mode is not in the normal colour")
	}

	labelWidth := int32(faces.MeasureStringBold("ai "))
	critical := newIconCanvas()
	left, right = DrawAIUsage(critical, faces, 1, 1900, 95, 95, true, ModeText)
	wantCriticalWidth := int32(faces.MeasureStringBold("ai 95%"))
	if width := right - left; width != wantCriticalWidth {
		t.Fatalf("critical text mode width = %d, want %d", width, wantCriticalWidth)
	}
	if !hasInkColor(critical, left, left+labelWidth, theme.AIUsageCriticalForeground) {
		t.Fatal("critical text mode did not tint its ai token")
	}
	if !hasInkColor(critical, left+labelWidth, right, theme.ModuleForeground) {
		t.Fatal("critical text mode tinted its value")
	}
	if hasInkColor(critical, left, right, color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}) {
		t.Fatal("critical text mode kept the unreadable #6b3a3a tone")
	}

	// The real split case: a low rolling value (4 %) with a critical monthly
	// long-horizon metric (95 %). Only the `ai` token takes the zone; the
	// displayed number stays the normal #d0d0d0.
	split := newIconCanvas()
	left, right = DrawAIUsage(split, faces, 1, 1900, 4, 95, true, ModeText)
	if !hasInkColor(split, left, left+labelWidth, theme.AIUsageCriticalForeground) {
		t.Fatal("the split case did not tint its ai token")
	}
	if !hasInkColor(split, left+labelWidth, right, theme.ModuleForeground) {
		t.Fatal("the split case did not keep its 4% value in the normal tone")
	}
	if hasInkColor(split, left+labelWidth, right, theme.AIUsageCriticalForeground) ||
		hasInkColor(split, left+labelWidth, right, theme.AIUsageWarningForeground) {
		t.Fatal("the split case let the long-horizon zone reach the value")
	}

	none := newIconCanvas()
	left, right = DrawAIUsage(none, faces, 1, 1900, 0, -1, false, ModeText)
	wantWidth = int32(faces.MeasureStringBold("ai --"))
	if width := right - left; width != wantWidth {
		t.Fatalf("empty text mode width = %d, want %d", width, wantWidth)
	}
}
