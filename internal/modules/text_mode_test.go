package modules

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// Text mode draws the module's existing label with the same right-aligned
// geometry, the 14 px module gap and its usual colour.
func TestTextModuleLabelsAndGaps(t *testing.T) {
	faces := iconFaces(t)
	const nextLeft int32 = 1900

	tests := []struct {
		name  string
		label string
		draw  func(*render.Canvas) (int32, int32)
	}{
		{
			name:  "cpu",
			label: "cpu 12%",
			draw: func(c *render.Canvas) (int32, int32) {
				return DrawCPU(c, faces, 1, nextLeft, 12, true, ModeText)
			},
		},
		{
			name:  "memory",
			label: "mem 5.8gb",
			draw: func(c *render.Canvas) (int32, int32) {
				return DrawMemory(c, faces, 1, nextLeft, 5.8, true, ModeText)
			},
		},
		{
			name:  "disk",
			label: "disk 67%",
			draw: func(c *render.Canvas) (int32, int32) {
				return DrawDisk(c, faces, 1, nextLeft, 67, true, ModeText)
			},
		},
		{
			name:  "wifi",
			label: "wifi home",
			draw: func(c *render.Canvas) (int32, int32) {
				return DrawWiFi(c, faces, 1, nextLeft, "wifi home", 76, true, false, true, 4, ModeText)
			},
		},
		{
			name:  "volume",
			label: "vol 85%",
			draw: func(c *render.Canvas) (int32, int32) {
				return DrawVolume(c, faces, 1, nextLeft, 85, false, true, ModeText)
			},
		},
		{
			name:  "battery",
			label: "bat 79%",
			draw: func(c *render.Canvas) (int32, int32) {
				return DrawBattery(c, faces, 1, nextLeft, 79, 2, true, ModeText)
			},
		},
	}

	for _, tc := range tests {
		canvas := newIconCanvas()
		left, right := tc.draw(canvas)
		wantWidth := int32(faces.MeasureStringBold(tc.label))
		if width := right - left; width != wantWidth {
			t.Fatalf("%s text width = %d, want %d for %q", tc.name, width, wantWidth, tc.label)
		}
		if right+theme.ModuleTextGap != nextLeft {
			t.Fatalf("%s right edge = %d, want %d", tc.name, right, nextLeft-theme.ModuleTextGap)
		}
		if !hasInkColor(canvas, left, right, theme.ModuleForeground) {
			t.Fatalf("%s text did not use the normal module colour", tc.name)
		}
	}
}

func TestTextModePlaceholders(t *testing.T) {
	faces := iconFaces(t)
	const nextLeft int32 = 1900

	tests := []struct {
		name  string
		label string
		draw  func(*render.Canvas) (int32, int32)
	}{
		{"cpu", "cpu --", func(c *render.Canvas) (int32, int32) {
			return DrawCPU(c, faces, 1, nextLeft, 0, false, ModeText)
		}},
		{"memory", "mem --", func(c *render.Canvas) (int32, int32) {
			return DrawMemory(c, faces, 1, nextLeft, 0, false, ModeText)
		}},
		{"disk", "disk --", func(c *render.Canvas) (int32, int32) {
			return DrawDisk(c, faces, 1, nextLeft, 0, false, ModeText)
		}},
		{"volume", "vol --", func(c *render.Canvas) (int32, int32) {
			return DrawVolume(c, faces, 1, nextLeft, 0, false, false, ModeText)
		}},
		{"battery", "bat --", func(c *render.Canvas) (int32, int32) {
			return DrawBattery(c, faces, 1, nextLeft, 0, 2, false, ModeText)
		}},
	}
	for _, tc := range tests {
		canvas := newIconCanvas()
		left, right := tc.draw(canvas)
		wantWidth := int32(faces.MeasureStringBold(tc.label))
		if width := right - left; width != wantWidth {
			t.Fatalf("%s placeholder width = %d, want %d for %q", tc.name, width, wantWidth, tc.label)
		}
	}
}

func TestTextModeColoursFollowTheirRules(t *testing.T) {
	faces := iconFaces(t)
	const nextLeft int32 = 1900

	tests := []struct {
		name string
		want color.RGBA
		draw func(*render.Canvas) (int32, int32)
	}{
		{"critical cpu", theme.CPUCriticalForeground, func(c *render.Canvas) (int32, int32) {
			return DrawCPU(c, faces, 1, nextLeft, 95, true, ModeText)
		}},
		{"disconnected wifi", theme.NetworkDisconnectedForeground, func(c *render.Canvas) (int32, int32) {
			return DrawWiFi(c, faces, 1, nextLeft, "wifi --", 0, false, true, true, 0, ModeText)
		}},
		{"muted volume keeps its colour", theme.VolumeForeground, func(c *render.Canvas) (int32, int32) {
			return DrawVolume(c, faces, 1, nextLeft, 85, true, true, ModeText)
		}},
		{"charging battery", theme.BatteryChargingForeground, func(c *render.Canvas) (int32, int32) {
			return DrawBattery(c, faces, 1, nextLeft, 79, 1, true, ModeText)
		}},
		{"critical battery", theme.BatteryCriticalForeground, func(c *render.Canvas) (int32, int32) {
			return DrawBattery(c, faces, 1, nextLeft, 10, 2, true, ModeText)
		}},
	}
	for _, tc := range tests {
		canvas := newIconCanvas()
		left, right := tc.draw(canvas)
		if !hasInkColor(canvas, left, right, tc.want) {
			t.Fatalf("%s did not draw in its usual colour", tc.name)
		}
	}
}

func TestTextModeLabelsAreWiderThanTheIcon(t *testing.T) {
	faces := iconFaces(t)
	const nextLeft int32 = 1900

	iconLeft, iconRight := DrawCPU(newIconCanvas(), faces, 1, nextLeft, 12, true, ModeIcon)
	textLeft, textRight := DrawCPU(newIconCanvas(), faces, 1, nextLeft, 12, true, ModeText)
	if textRight-textLeft <= iconRight-iconLeft {
		t.Fatalf("cpu text width %d is not wider than its icon %d", textRight-textLeft, iconRight-iconLeft)
	}
}

func TestTextModeNeedsNoIconFace(t *testing.T) {
	faces := iconFaces(t)
	textFaces := &render.FaceSet{Primary: faces.Primary, Bold: faces.Bold}
	canvas := newIconCanvas()
	left, right := DrawBattery(canvas, textFaces, 1, 1900, 79, 2, true, ModeText)
	wantWidth := int32(textFaces.MeasureStringBold("bat 79%"))
	if width := right - left; width != wantWidth {
		t.Fatalf("text-only faces drew width %d, want %d", width, wantWidth)
	}
}
