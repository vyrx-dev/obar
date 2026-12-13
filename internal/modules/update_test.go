package modules

import (
	"image/color"
	"testing"

	"github.com/vyrx-dev/obar/internal/lastupdate"
	"github.com/vyrx-dev/obar/internal/theme"
)

func updateStatus(days int, missing bool) lastupdate.Status {
	return lastupdate.Status{
		Days:    days,
		Missing: missing,
		Distro:  lastupdate.Distro{ID: "nixos", Family: lastupdate.FamilyNixOS, DisplayName: "NixOS"},
	}
}

func TestDistroGlyphUsesTheVerifiedLogo(t *testing.T) {
	cases := []struct {
		id   string
		want rune
	}{
		{"nixos", '\uf2dc'},
		{"arch", '\uf303'},
		{"cachyos", '\uf385'},
		{"endeavouros", '\uf322'},
		{"manjaro", '\uf312'},
		{"ubuntu", '\uf31b'},
		{"debian", '\uf306'},
		{"pop", '\uf32a'},
		{"fedora", '\uf30a'},
		{"nobara", '\uf380'},
		{"void", '\uf32e'},
		{"opensuse-tumbleweed", '\uf37d'},
		{"opensuse-leap", '\uf37e'},
		{"opensuse", '\uf314'},
	}
	for _, tc := range cases {
		got := DistroGlyph(lastupdate.Distro{ID: tc.id})
		if got != tc.want {
			t.Errorf("%s glyph = %U, want %U", tc.id, got, tc.want)
		}
	}
}

func TestVerifiedDistroGlyphsExistInTheIconFont(t *testing.T) {
	faces := iconFaces(t)
	ids := []string{
		"nixos", "arch", "cachyos", "endeavouros", "manjaro", "garuda", "artix", "archcraft",
		"ubuntu", "debian", "pop", "linuxmint", "kubuntu", "neon", "elementary", "zorin", "kali", "mx",
		"fedora", "nobara", "almalinux", "rocky", "void", "opensuse-tumbleweed", "opensuse-leap", "opensuse",
	}
	for _, id := range ids {
		glyph := DistroGlyph(lastupdate.Distro{ID: id})
		if !faces.HasIcon(glyph) {
			t.Errorf("%s glyph %U is missing from the installed icon font", id, glyph)
		}
	}
}

func TestUpdateLabel(t *testing.T) {
	faces := iconFaces(t)
	cases := []struct {
		name   string
		status lastupdate.Status
		mode   Mode
		want   string
	}{
		{"icon", updateStatus(8, false), ModeIcon, "\uf2dc  8d"},
		{"missing", updateStatus(0, true), ModeIcon, "\uf2dc  --"},
		{"text", updateStatus(8, false), ModeText, "update 8d"},
		{"text missing", updateStatus(0, true), ModeText, "update --"},
	}
	for _, tc := range cases {
		if got := updateLabel(faces, tc.status, tc.mode); got != tc.want {
			t.Errorf("%s: updateLabel() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestUpdateForeground(t *testing.T) {
	tests := []struct {
		name   string
		status lastupdate.Status
		want   color.RGBA
	}{
		{"ok", updateStatus(0, false), theme.NixUpdateForeground},
		{"six days", updateStatus(6, false), theme.NixUpdateForeground},
		{"warning", updateStatus(8, false), theme.NixUpdateWarningForeground},
		{"thirteen days", updateStatus(13, false), theme.NixUpdateWarningForeground},
		{"critical", updateStatus(14, false), theme.NixUpdateCriticalForeground},
		{"missing", updateStatus(0, true), theme.NixUpdateCriticalForeground},
	}
	for _, tt := range tests {
		if got := updateForeground(tt.status); got != tt.want {
			t.Errorf("%s: updateForeground() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestUpdateTextModeWidthColourAndGap(t *testing.T) {
	faces := iconFaces(t)
	tests := []struct {
		name   string
		status lastupdate.Status
		want   color.RGBA
	}{
		{"ok", updateStatus(6, false), theme.NixUpdateForeground},
		{"warning", updateStatus(8, false), theme.NixUpdateWarningForeground},
		{"critical", updateStatus(14, false), theme.NixUpdateCriticalForeground},
		{"missing", updateStatus(0, true), theme.NixUpdateCriticalForeground},
	}
	for _, tt := range tests {
		canvas := newIconCanvas()
		left, right := DrawUpdate(canvas, faces, 1, 1900, tt.status, ModeText)
		label := updateLabel(faces, tt.status, ModeText)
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

func TestUpdateIconFallsBackThroughTheDistroChain(t *testing.T) {
	faces := iconFaces(t)
	distro := lastupdate.Distro{ID: "cachyos", Family: lastupdate.FamilyArch}
	if got := UpdateIcon(faces, distro); got != '\uf385' {
		t.Fatalf("cachyos icon = %U, want the exact logo", got)
	}
	unknown := lastupdate.Distro{ID: "mystery", Family: lastupdate.FamilyUnknown}
	if got := UpdateIcon(faces, unknown); got != '\uf31a' {
		t.Fatalf("unknown icon = %U, want the Tux fallback", got)
	}
}
