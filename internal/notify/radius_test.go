package notify

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestBorderRadiusOverrideAffectsToastRadius(t *testing.T) {
	theme.SetBorderRadius(-1)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })

	if got := theme.NotifyCornerRadiusValue(); got != theme.NotifyCornerRadius {
		t.Fatalf("default toast radius = %d, want %d", got, theme.NotifyCornerRadius)
	}
	if got := theme.NotifyCornerRadiusValue(); got != 0 {
		t.Fatalf("default toast radius = %d, want the sharp 0 px default", got)
	}
	theme.SetBorderRadius(8)
	if got := theme.NotifyCornerRadiusValue(); got != 8 {
		t.Fatalf("8 px override toast radius = %d, want 8", got)
	}
	theme.SetBorderRadius(12)
	if got := theme.NotifyCornerRadiusValue(); got != 12 {
		t.Fatalf("overridden toast radius = %d, want 12", got)
	}
	theme.SetBorderRadius(-1)
	if got := theme.NotifyCornerRadiusValue(); got != theme.NotifyCornerRadius {
		t.Fatalf("reset toast radius = %d, want %d", got, theme.NotifyCornerRadius)
	}
}
