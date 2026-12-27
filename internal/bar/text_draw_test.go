package bar

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func barTestFaces(t *testing.T) *render.FaceSet {
	return barTestFacesAtScale(t, 1)
}

func barTestFacesAtScale(t *testing.T, scale int32) *render.FaceSet {
	t.Helper()
	if scale < 1 {
		scale = 1
	}
	fontSize := float64(theme.FontSize * scale)
	iconSize := float64(theme.ModuleIconSize * scale)
	primary, err := render.LoadFace(theme.WorkspaceFontPattern, fontSize)
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	bold, err := render.LoadFace(theme.ModuleFontPattern, fontSize)
	if err != nil {
		t.Skipf("font unavailable: %v", err)
	}
	fallback, err := render.LoadFace(theme.NerdFontPattern, fontSize)
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	icon, err := render.LoadFace(theme.NerdFontPattern, iconSize)
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	return &render.FaceSet{Primary: primary, Bold: bold, Fallback: fallback, Icon: icon}
}

// drawModuleBoxes runs the real draw path with no clients, so every label is a
// placeholder, and returns each module box's logical width.
func drawModuleBoxes(t *testing.T, textIDs []string) map[string]int32 {
	return drawModuleBoxesWithModes(t, textIDs, nil)
}

func drawModuleBoxesWithModes(t *testing.T, textIDs, labelIDs []string) map[string]int32 {
	t.Helper()
	b := &Bar{scale: 1, faces: barTestFaces(t), niri: &niri.Client{}}
	b.githubUnread = func() (int, bool, bool) { return 3, true, true }
	b.SetLayout(fullLayout())
	b.SetModuleModes(textIDs, labelIDs)
	width := int32(1920)
	height := int32(theme.BarHeight)
	pixels := make([]byte, width*height*4)
	b.draw(pixels, width, height, width*4, 1)

	boxes := map[string]int64{
		"updates": b.box(ModuleUpdates).Load(),
		"cpu":     b.box(ModuleCPU).Load(),
		"memory":  b.box(ModuleMemory).Load(),
		"disk":    b.box(ModuleDisk).Load(),
		"ai":      b.box(ModuleAI).Load(),
		"github":  b.box(ModuleGitHub).Load(),
		"wifi":    b.box(ModuleWiFi).Load(),
		"volume":  b.box(ModuleVolume).Load(),
		"battery": b.box(ModuleBattery).Load(),
	}
	widths := make(map[string]int32, len(boxes))
	for name, packed := range boxes {
		left, right := unpackBox(packed)
		if right <= left {
			t.Fatalf("%s box is empty: %d..%d", name, left, right)
		}
		widths[name] = right - left
	}

	// Every box is the draw return plus the shared 6 px left / 8 px right
	// padding. Adjacent boxes touch, so the drawn labels keep the 14 px gap.
	chain := []string{"updates", "cpu", "memory", "disk", "ai", "github", "wifi", "volume", "battery"}
	for i := 0; i < len(chain)-1; i++ {
		_, right := unpackBox(boxes[chain[i]])
		nextLeft, _ := unpackBox(boxes[chain[i+1]])
		if right != nextLeft {
			t.Fatalf("%s box right edge %d does not meet %s left edge %d", chain[i], right, chain[i+1], nextLeft)
		}
		if gap := nextLeft + 6 - (right - 8); gap != theme.ModuleTextGap {
			t.Fatalf("%s to %s label gap = %d, want %d", chain[i], chain[i+1], gap, theme.ModuleTextGap)
		}
	}
	return widths
}

func TestDrawDerivesTheModuleBoxes(t *testing.T) {
	iconWidths := drawModuleBoxes(t, nil)
	textWidths := drawModuleBoxes(t, []string{"cpu", "memory", "disk", "github", "wifi", "volume", "battery", "bluetooth", "updates"})
	for _, name := range []string{"cpu", "memory", "disk", "github"} {
		if textWidths[name] <= iconWidths[name] {
			t.Fatalf("%s text width %d is not wider than its icon width %d", name, textWidths[name], iconWidths[name])
		}
	}
}

func TestLabelModeWidensModulesWithSyntheticValues(t *testing.T) {
	iconWidths := drawModuleBoxes(t, nil)
	labels := []string{"cpu", "memory", "disk", "ai", "github", "updates"}
	labelWidths := drawModuleBoxesWithModes(t, nil, labels)
	for _, name := range labels {
		if labelWidths[name] <= iconWidths[name] {
			t.Fatalf("%s icon+text width %d is not wider than its icon width %d",
				name, labelWidths[name], iconWidths[name])
		}
	}
	// With no data, Wi-Fi and battery stay icon-only/placeholder in both modes
	// and volume is never a label module.
	for _, name := range []string{"wifi", "battery"} {
		if labelWidths[name] != iconWidths[name] {
			t.Fatalf("%s unavailable width changed in label mode: %d vs %d",
				name, labelWidths[name], iconWidths[name])
		}
	}
}
