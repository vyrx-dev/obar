package modules

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/nixupdate"
	"github.com/vyrx-dev/obar/internal/theme"
)

func TestNixLabel(t *testing.T) {
	tests := []struct {
		name   string
		status nixupdate.Status
		want   string
	}{
		{"ok", nixupdate.Status{Days: 8}, "\uf2dc  8d"},
		{"missing", nixupdate.Status{Missing: true}, "\uf2dc  ?"},
	}
	for _, tt := range tests {
		if got := nixLabel(tt.status, ModeIcon); got != tt.want {
			t.Errorf("%s: nixLabel() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestNixUpdateForeground(t *testing.T) {
	tests := []struct {
		name   string
		status nixupdate.Status
		want   color.RGBA
	}{
		{"ok", nixupdate.Status{Days: 0}, color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}},
		{"six days", nixupdate.Status{Days: 6}, color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff}},
		{"warning", nixupdate.Status{Days: 8}, color.RGBA{R: 0x7a, G: 0x8b, B: 0x6e, A: 0xff}},
		{"thirteen days", nixupdate.Status{Days: 13}, color.RGBA{R: 0x7a, G: 0x8b, B: 0x6e, A: 0xff}},
		{"critical", nixupdate.Status{Days: 14}, theme.NixUpdateCriticalForeground},
		{"missing", nixupdate.Status{Missing: true}, theme.NixUpdateCriticalForeground},
	}
	if theme.NixUpdateCriticalForeground == (color.RGBA{R: 0x6b, G: 0x3a, B: 0x3a, A: 0xff}) {
		t.Fatal("nix critical still uses the unreadable #6b3a3a tone")
	}
	for _, tt := range tests {
		if got := nixUpdateForeground(tt.status); got != tt.want {
			t.Errorf("%s: nixUpdateForeground() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestNixTextLabel(t *testing.T) {
	tests := []struct {
		name   string
		status nixupdate.Status
		want   string
	}{
		{"ok", nixupdate.Status{Days: 8}, "nix 8d"},
		{"zero", nixupdate.Status{Days: 0}, "nix 0d"},
		{"missing", nixupdate.Status{Missing: true}, "nix ?"},
	}
	for _, tt := range tests {
		if got := nixLabel(tt.status, ModeText); got != tt.want {
			t.Errorf("%s: nixLabel() = %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestNixLabelKeepsTheSnowflakeInIconMode(t *testing.T) {
	status := nixupdate.Status{Days: 8}
	if got := nixLabel(status, ModeIcon); got != "\uf2dc  8d" {
		t.Fatalf("icon label = %q, want the snowflake label", got)
	}
	if got := nixLabel(nixupdate.Status{Missing: true}, ModeIcon); got != "\uf2dc  ?" {
		t.Fatalf("missing icon label = %q, want the snowflake placeholder", got)
	}
}

func TestNixTextModeWidthColourAndGap(t *testing.T) {
	faces := iconFaces(t)
	tests := []struct {
		name   string
		status nixupdate.Status
		want   color.RGBA
	}{
		{"ok", nixupdate.Status{Days: 6}, theme.NixUpdateForeground},
		{"warning", nixupdate.Status{Days: 8}, theme.NixUpdateWarningForeground},
		{"critical", nixupdate.Status{Days: 14}, theme.NixUpdateCriticalForeground},
		{"missing", nixupdate.Status{Missing: true}, theme.NixUpdateCriticalForeground},
	}
	for _, tt := range tests {
		canvas := newIconCanvas()
		left, right := DrawNixUpdate(canvas, faces, 1, 1900, tt.status, ModeText)
		label := nixLabel(tt.status, ModeText)
		wantWidth := int32(faces.MeasureStringBold(label))
		if width := right - left; width != wantWidth {
			t.Fatalf("%s width = %d, want %d for %q", tt.name, width, wantWidth, label)
		}
		if right+theme.ModuleTextGap != 1900 {
			t.Fatalf("%s right edge = %d, want %d", tt.name, right, 1900-theme.ModuleTextGap)
		}
		if !hasInkColor(canvas, left, right, tt.want) {
			t.Fatalf("%s did not use %v", tt.name, tt.want)
		}
	}
}
