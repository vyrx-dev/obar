package render

import (
	"math"
	"testing"
)

func TestEaseOutQuad(t *testing.T) {
	tests := []struct{ input, want float64 }{
		{-0.5, 0},
		{0, 0},
		{0.25, 0.4375},
		{0.5, 0.75},
		{1, 1},
		{1.5, 1},
	}
	for _, test := range tests {
		if got := EaseOutQuad(test.input); math.Abs(got-test.want) > 1e-9 {
			t.Errorf("EaseOutQuad(%v) = %v, want %v", test.input, got, test.want)
		}
	}
}

func TestEaseOutCubic(t *testing.T) {
	tests := []struct{ input, want float64 }{
		{-0.5, 0},
		{0, 0},
		{0.5, 0.875},
		{1, 1},
		{1.5, 1},
	}
	for _, test := range tests {
		if got := EaseOutCubic(test.input); math.Abs(got-test.want) > 1e-9 {
			t.Errorf("EaseOutCubic(%v) = %v, want %v", test.input, got, test.want)
		}
	}
}

func TestEaseInOutQuad(t *testing.T) {
	tests := []struct{ input, want float64 }{
		{-0.5, 0},
		{0, 0},
		{0.25, 0.125},
		{0.5, 0.5},
		{0.75, 0.875},
		{1, 1},
		{2, 1},
	}
	for _, test := range tests {
		if got := EaseInOutQuad(test.input); math.Abs(got-test.want) > 1e-9 {
			t.Errorf("EaseInOutQuad(%v) = %v, want %v", test.input, got, test.want)
		}
	}
}

func TestEaseOutQuint(t *testing.T) {
	for _, test := range []struct{ input, want float64 }{
		{0, 0}, {0.5, 1 - 0.5*0.5*0.5*0.5*0.5}, {1, 1}, {-1, 0}, {2, 1},
	} {
		if got := EaseOutQuint(test.input); math.Abs(got-test.want) > 1e-9 {
			t.Errorf("EaseOutQuint(%v) = %v, want %v", test.input, got, test.want)
		}
	}
}

func TestEasingIsMonotonic(t *testing.T) {
	for _, ease := range []func(float64) float64{EaseOutQuad, EaseOutCubic, EaseOutQuint, EaseInOutQuad} {
		previous := 0.0
		for step := 0; step <= 100; step++ {
			value := ease(float64(step) / 100)
			if value < previous {
				t.Fatalf("easing went backwards at %d: %v < %v", step, value, previous)
			}
			previous = value
		}
	}
}
