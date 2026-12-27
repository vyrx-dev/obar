package bar

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/workspaces"
)

func TestWiFiBox(t *testing.T) {
	b := &Bar{scale: 1}
	b.box(ModuleWiFi).Store(packBox(1400, 1490))
	if !b.WiFiContains(1400, 10) || !b.WiFiContains(1489, 27) {
		t.Fatal("Wi-Fi hit box does not contain its own edges")
	}
	if b.WiFiContains(1399, 10) || b.WiFiContains(1490, 10) || b.WiFiContains(1400, 28) {
		t.Fatal("Wi-Fi hit box contains a point outside it")
	}
}

func TestClockBox(t *testing.T) {
	b := &Bar{scale: 1}
	b.box(ModuleClock).Store(packBox(1640, 1694))
	if !b.ClockContains(1640, 10) || !b.ClockContains(1693, 27) {
		t.Fatal("clock hit box does not contain its own edges")
	}
	if b.ClockContains(1639, 10) || b.ClockContains(1694, 10) || b.ClockContains(1640, 28) {
		t.Fatal("clock hit box contains a point outside it")
	}
	if b.DragAllowed(1650, 10) {
		t.Fatal("the clock starts a bar drag")
	}
	if !b.DragAllowed(1639, 10) {
		t.Fatal("the gap left of the clock is no longer draggable")
	}
}

func TestDragAllowedOnlyOnEmptyBackground(t *testing.T) {
	b := &Bar{scale: 1}
	b.box(ModuleWorkspaces).Store(packBox(0, 50))
	b.box(ModuleMedia).Store(packBox(700, 1000))
	b.moduleBox.Store(packBox(1400, 1920))
	b.box(ModuleBattery).Store(packBox(1814, 1869))

	tests := []struct {
		name string
		x, y int32
		want bool
	}{
		{"workspace cell", 10, 10, false},
		{"workspace right edge", 49, 10, false},
		{"empty centre", 600, 10, true},
		{"media text", 800, 10, false},
		{"media right edge", 999, 10, false},
		{"empty after the media text", 1000, 10, true},
		{"empty just before the right chain", 1399, 10, true},
		{"right chain starts", 1400, 10, false},
		{"module label", 1500, 10, false},
		{"battery hit box", 1840, 10, false},
		{"clock and right margin", 1900, 10, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := b.DragAllowed(test.x, test.y); got != test.want {
				t.Fatalf("DragAllowed(%d, %d) = %v, want %v", test.x, test.y, got, test.want)
			}
		})
	}
}

func TestWorkspaceAndVolumeHitBoxesAcrossScalesAndEdges(t *testing.T) {
	for _, scale := range []int32{1, 2, 3} {
		for _, pos := range []theme.BarPosition{theme.BarTop, theme.BarBottom} {
			b := &Bar{
				scale:     scale,
				placement: theme.BarPlacement{Position: pos},
			}
			b.workspaceRow.Store(&workspaceRowState{
				left:  8 * scale,
				scale: scale,
				workspaces: []workspaces.Workspace{
					{ID: 1, Idx: 1, IsActive: true},
					{ID: 2, Idx: 2},
				},
			})
			b.box(ModuleVolume).Store(packBox(1800*scale, 1850*scale))
			leadX := int32(8)
			cell1X := int32(8 + theme.WorkspaceLeftPadding + theme.WorkspaceCellWidth/2)
			cell2X := int32(8 + theme.WorkspaceLeftPadding + theme.WorkspaceCellWidth + theme.WorkspaceCellWidth/2)
			afterX := int32(8 + theme.WorkspaceLeftPadding + 2*theme.WorkspaceCellWidth)
			if ws, ok := b.WorkspaceAt(leadX, 10); ok {
				t.Fatalf("scale=%d pos=%v lead pixel hit workspace %+v", scale, pos, ws)
			}
			if ws, ok := b.WorkspaceAt(cell1X, 10); !ok || ws.ID != 1 {
				t.Fatalf("scale=%d pos=%v cell 1 hit = (%+v, %v), want ID 1", scale, pos, ws, ok)
			}
			if ws, ok := b.WorkspaceAt(cell2X, theme.BarHeight-1); !ok || ws.ID != 2 {
				t.Fatalf("scale=%d pos=%v cell 2 hit = (%+v, %v), want ID 2", scale, pos, ws, ok)
			}
			if ws, ok := b.WorkspaceAt(afterX, 10); ok {
				t.Fatalf("scale=%d pos=%v right-edge pixel hit workspace %+v", scale, pos, ws)
			}
			if _, ok := b.WorkspaceAt(cell1X, theme.BarHeight); ok {
				t.Fatalf("scale=%d pos=%v y=BarHeight hit workspace", scale, pos)
			}
			if !b.VolumeContains(1820, 10) || b.VolumeContains(1850, 10) || b.VolumeContains(1820, theme.BarHeight) {
				t.Fatalf("scale=%d pos=%v volume box hit mismatch", scale, pos)
			}
		}
	}
}
