package render

// Easing functions for menu transitions. Each takes progress in [0, 1] and
// returns eased progress; values outside the range are clamped so a late frame
// cannot overshoot.

// EaseOutQuad starts fast and settles gently: 1 - (1-t)^2.
func EaseOutQuad(t float64) float64 {
	t = clamp01(t)
	remaining := 1 - t
	return 1 - remaining*remaining
}

// EaseOutCubic starts fast and settles gently: 1 - (1-t)^3.
func EaseOutCubic(t float64) float64 {
	t = clamp01(t)
	remaining := 1 - t
	return 1 - remaining*remaining*remaining
}

// EaseOutQuint is Tide's capsule morph curve: very fast start, long settle.
func EaseOutQuint(t float64) float64 {
	t = clamp01(t)
	remaining := 1 - t
	return 1 - remaining*remaining*remaining*remaining*remaining
}

// EaseInOutQuad accelerates from rest and decelerates to rest:
// 2t^2 below the midpoint, 1 - 2(1-t)^2 above it.
func EaseInOutQuad(t float64) float64 {
	t = clamp01(t)
	if t < 0.5 {
		return 2 * t * t
	}
	remaining := 1 - t
	return 1 - 2*remaining*remaining
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
