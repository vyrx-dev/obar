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
	theme.SetBorderRadius(12)
	if got := theme.NotifyCornerRadiusValue(); got != 12 {
		t.Fatalf("overridden toast radius = %d, want 12", got)
	}
	theme.SetBorderRadius(-1)
	if got := theme.NotifyCornerRadiusValue(); got != theme.NotifyCornerRadius {
		t.Fatalf("reset toast radius = %d, want %d", got, theme.NotifyCornerRadius)
	}
}
