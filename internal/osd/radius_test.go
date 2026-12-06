package osd

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

func TestBorderRadiusOverrideAffectsCapsuleRadius(t *testing.T) {
	theme.SetBorderRadius(-1)
	t.Cleanup(func() { theme.SetBorderRadius(-1) })

	if got := theme.OSDCapsuleRadiusValue(); got != theme.OSDCapsuleRadius {
		t.Fatalf("default capsule radius = %d, want %d", got, theme.OSDCapsuleRadius)
	}
	theme.SetBorderRadius(12)
	if got := theme.OSDCapsuleRadiusValue(); got != 12 {
		t.Fatalf("overridden capsule radius = %d, want 12", got)
	}
	theme.SetBorderRadius(-1)
	if got := theme.OSDCapsuleRadiusValue(); got != theme.OSDCapsuleRadius {
		t.Fatalf("reset capsule radius = %d, want %d", got, theme.OSDCapsuleRadius)
	}
}
