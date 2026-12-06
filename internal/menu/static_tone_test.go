package menu

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

// TestWarningStaticLabelUsesWarningTone covers the memory card's swap line: a
// static, label-only row must leave its quiet secondary tone and draw the
// warning amber when DetailWarning is set.
func TestWarningStaticLabelUsesWarningTone(t *testing.T) {
	m := meterTestMenu(t, []Item{{
		Label:         "swap · 1.5 GiB / 2.0 GiB",
		DetailWarning: true,
		Static:        true,
		Height:        theme.MenuRowHeight,
	}}, 300)
	canvas := drawSlideTest(m, 300, m.height)
	if !menuInkColor(canvas, theme.MenuMeterWarningText) {
		t.Fatal("a warning static label did not draw the warning tone")
	}
	if menuInkColor(canvas, theme.MenuSecondaryForeground) {
		t.Fatal("a warning static label kept the quiet secondary tone")
	}
}

// TestStaticTrailingUsesWarningTone pins the swap percentage: the trailing
// column follows the row's warning zone.
func TestStaticTrailingUsesWarningTone(t *testing.T) {
	m := meterTestMenu(t, []Item{{
		Trailing:      "60%",
		DetailWarning: true,
		Static:        true,
		Height:        22,
	}}, 300)
	canvas := drawSlideTest(m, 300, m.height)
	if !menuInkColor(canvas, theme.MenuMeterWarningText) {
		t.Fatal("a warning trailing value did not draw the warning tone")
	}
}

// TestStaticTrailingUsesCriticalTone pins the critical swap percentage.
func TestStaticTrailingUsesCriticalTone(t *testing.T) {
	m := meterTestMenu(t, []Item{{
		Trailing:       "85%",
		DetailCritical: true,
		Static:         true,
		Height:         22,
	}}, 300)
	canvas := drawSlideTest(m, 300, m.height)
	if !menuInkColor(canvas, theme.MenuCriticalForeground) {
		t.Fatal("a critical trailing value did not draw the danger tone")
	}
}

// TestNormalStaticTrailingKeepsForeground guards the default: a static row
// without a zone keeps the normal trailing tone.
func TestNormalStaticTrailingKeepsForeground(t *testing.T) {
	m := meterTestMenu(t, []Item{{
		Trailing: "420 MiB",
		Static:   true,
		Height:   22,
	}}, 300)
	canvas := drawSlideTest(m, 300, m.height)
	if !menuInkColor(canvas, theme.MenuForeground) {
		t.Fatal("an unflagged trailing value did not draw the normal foreground")
	}
}
