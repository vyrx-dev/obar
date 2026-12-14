package modules

import (
	"image/color"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/lastupdate"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
)

func newVerticalCanvas(scale, height int32) *render.Canvas {
	width := theme.BarVerticalWidth * scale
	canvas := &render.Canvas{
		Pix:    make([]byte, width*height*4),
		W:      width,
		H:      height,
		Stride: width * 4,
	}
	canvas.Fill(theme.BarBackground)
	return canvas
}

// cellColorBounds returns the exact-colour ink bounds inside one rectangle.
func cellColorBounds(canvas *render.Canvas, x0, y0, x1, y1 int32, want color.RGBA) (minX, minY, maxX, maxY int32, ok bool) {
	minX, minY = x1, y1
	maxX, maxY = -1, -1
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			offset := int(y)*int(canvas.Stride) + int(x)*4
			b, g, r, a := canvas.Pix[offset], canvas.Pix[offset+1], canvas.Pix[offset+2], canvas.Pix[offset+3]
			if r != want.R || g != want.G || b != want.B || a != want.A {
				continue
			}
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			ok = true
		}
	}
	return minX, minY, maxX, maxY, ok
}

// cellInkBounds returns the bounds of every pixel that differs from the bar
// background, so antialiased capsule edges count as part of the shape.
func cellInkBounds(canvas *render.Canvas, x0, y0, x1, y1 int32) (minX, minY, maxX, maxY int32, ok bool) {
	minX, minY = x1, y1
	maxX, maxY = -1, -1
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			offset := int(y)*int(canvas.Stride) + int(x)*4
			b, g, r := canvas.Pix[offset], canvas.Pix[offset+1], canvas.Pix[offset+2]
			if r == theme.BarBackground.R && g == theme.BarBackground.G && b == theme.BarBackground.B {
				continue
			}
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			ok = true
		}
	}
	return minX, minY, maxX, maxY, ok
}

func TestVerticalWorkspacePillsAreUprightCapsules(t *testing.T) {
	faces := iconFaces(t)
	for _, scale := range []int32{1, 2} {
		t.Run("scale", func(t *testing.T) {
			canvas := newVerticalCanvas(scale, 120*scale)
			workspaces := []niri.Workspace{
				{ID: 1, Idx: 1, IsActive: true, IsFocused: true},
				{ID: 2, Idx: 2, IsActive: true},
				{ID: 3, Idx: 3},
				{ID: 4, Idx: 4, IsUrgent: true},
			}
			top := int32(5 * scale)
			height := DrawVerticalWorkspaces(canvas, faces, workspaces, scale, top, WorkspacePills, nil)
			if want := int32(len(workspaces)) * theme.VerticalWorkspacePitch * scale; height != want {
				t.Fatalf("scale %d height = %d, want %d", scale, height, want)
			}
			cell := theme.VerticalWorkspacePitch * scale
			tests := []struct {
				name    string
				index   int32
				colour  color.RGBA
				width   int32
				height  int32
				upright bool
			}{
				{"focused", 0, theme.WorkspaceActiveForeground, 6 * scale, 14 * scale, true},
				{"active", 1, theme.WorkspaceUnfocusedForeground, 6 * scale, 10 * scale, true},
				{"inactive", 2, theme.WorkspaceInactiveForeground, 5 * scale, 5 * scale, false},
				{"urgent", 3, theme.WorkspaceUrgentForeground, 6 * scale, 6 * scale, false},
			}
			for _, test := range tests {
				y0 := top + test.index*cell
				minX, minY, maxX, maxY, ok := cellInkBounds(canvas, 0, y0, canvas.W, y0+cell)
				if !ok {
					t.Fatalf("scale %d %s pill drew no ink", scale, test.name)
				}
				if got := maxX - minX + 1; got != test.width {
					t.Fatalf("scale %d %s width = %d, want %d", scale, test.name, got, test.width)
				}
				if got := maxY - minY + 1; got != test.height {
					t.Fatalf("scale %d %s height = %d, want %d", scale, test.name, got, test.height)
				}
				if _, _, _, _, ok := cellColorBounds(canvas, 0, y0, canvas.W, y0+cell, test.colour); !ok {
					t.Fatalf("scale %d %s did not use %+v", scale, test.name, test.colour)
				}
				if center := (minX + maxX) / 2; center < canvas.W/2-scale || center > canvas.W/2+scale {
					t.Fatalf("scale %d %s center = %d, want %d", scale, test.name, center, canvas.W/2)
				}
				if test.upright && test.height <= test.width {
					t.Fatalf("%s capsule is not upright", test.name)
				}
			}
		})
	}
}

func TestVerticalWorkspaceNumberCellsAndHeight(t *testing.T) {
	faces := iconFaces(t)
	canvas := newVerticalCanvas(1, 120)
	workspaces := []niri.Workspace{
		{ID: 1, Idx: 1, IsActive: true, IsFocused: true},
		{ID: 2, Idx: 2},
	}
	if got := VerticalWorkspacesHeight(len(workspaces), 1); got != 2*theme.VerticalWorkspacePitch {
		t.Fatalf("VerticalWorkspacesHeight = %d, want %d", got, 2*theme.VerticalWorkspacePitch)
	}
	if got := VerticalWorkspacesHeight(0, 1); got != 0 {
		t.Fatalf("empty VerticalWorkspacesHeight = %d, want 0", got)
	}
	height := DrawVerticalWorkspaces(canvas, faces, workspaces, 1, 0, WorkspaceNumbers, nil)
	if height != 2*theme.VerticalWorkspacePitch {
		t.Fatalf("number height = %d, want %d", height, 2*theme.VerticalWorkspacePitch)
	}
	if _, _, _, _, ok := cellColorBounds(canvas, 0, 0, canvas.W, theme.VerticalWorkspacePitch, theme.WorkspaceActiveBackground); !ok {
		t.Fatal("focused number cell has no active background")
	}
	if _, _, _, _, ok := inkColorBounds(canvas, 0, 0, canvas.W, theme.VerticalWorkspacePitch, theme.WorkspaceActiveForeground); !ok {
		t.Fatal("focused workspace number drew no upright label")
	}
}

// inkColorBounds is the antialiased-ink check: it ignores the exact background
// and reports whether any pixel of the requested colour family is present.
func inkColorBounds(canvas *render.Canvas, x0, y0, x1, y1 int32, want color.RGBA) (minX, minY, maxX, maxY int32, ok bool) {
	minX, minY = x1, y1
	maxX, maxY = -1, -1
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			offset := int(y)*int(canvas.Stride) + int(x)*4
			b, g, r := canvas.Pix[offset], canvas.Pix[offset+1], canvas.Pix[offset+2]
			if r < want.R/2 || g < want.G/2 || b < want.B/2 {
				continue
			}
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
			ok = true
		}
	}
	return minX, minY, maxX, maxY, ok
}

func TestVerticalTransitionTurnsPillsUpright(t *testing.T) {
	workspaces := []niri.Workspace{{ID: 1, Idx: 1, IsFocused: true}}
	var transition WorkspaceTransition
	horizontal, settled := transition.AdvanceOriented(workspaces, WorkspacePills, false, time.Time{})
	if !settled || len(horizontal) != 1 {
		t.Fatalf("horizontal advance = (%v, %v)", horizontal, settled)
	}
	if horizontal[0].Width != float64(theme.WorkspacePillFocusedWidth) || horizontal[0].Height != float64(theme.WorkspacePillHeight) {
		t.Fatalf("horizontal focused pill = %+v", horizontal[0])
	}
	vertical, settled := transition.AdvanceOriented(workspaces, WorkspacePills, true, time.Time{})
	if !settled {
		t.Fatal("an orientation change did not snap")
	}
	if vertical[0].Width != 6 || vertical[0].Height != float64(theme.WorkspacePillFocusedWidth) {
		t.Fatalf("vertical focused pill = %+v, want 6 x 14", vertical[0])
	}

	active := workspacePillTargetOriented(niri.Workspace{IsActive: true}, true)
	if active.Width != 6 || active.Height != float64(theme.WorkspacePillUnfocusedWidth) {
		t.Fatalf("vertical active pill = %+v, want 6 x 10", active)
	}
	inactive := workspacePillTargetOriented(niri.Workspace{}, true)
	if inactive.Width != 5 || inactive.Height != 5 {
		t.Fatalf("vertical inactive dot = %+v, want 5 x 5", inactive)
	}
	urgent := workspacePillTargetOriented(niri.Workspace{IsUrgent: true}, true)
	if urgent.Width != 6 || urgent.Height != 6 {
		t.Fatalf("vertical urgent dot = %+v, want 6 x 6", urgent)
	}
}

func TestVerticalModuleHeightsAndValues(t *testing.T) {
	faces := iconFaces(t)
	for _, scale := range []int32{1, 2} {
		canvas := newVerticalCanvas(scale, 300*scale)
		single := verticalCellSingle * scale
		double := verticalCellDouble * scale
		tests := []struct {
			name   string
			height int32
			draw   func() int32
		}{
			{"media", single, func() int32 { return DrawVerticalMedia(canvas, faces, scale, 0, true, false) }},
			{"recording", single, func() int32 { return DrawVerticalRecording(canvas, faces, scale, 0, true, ModeIcon) }},
			{"updates", double, func() int32 {
				return DrawVerticalUpdates(canvas, faces, scale, 0, lastupdate.Status{Days: 3}, ModeIcon)
			}},
			{"cpu", double, func() int32 { return DrawVerticalCPU(canvas, faces, scale, 0, 24, true, ModeIcon) }},
			{"cpu text", double, func() int32 { return DrawVerticalCPU(canvas, faces, scale, 0, 24, true, ModeText) }},
			{"memory", double, func() int32 { return DrawVerticalMemory(canvas, faces, scale, 0, 6.4, true, ModeIcon) }},
			{"disk", double, func() int32 { return DrawVerticalDisk(canvas, faces, scale, 0, 67, true, ModeIcon) }},
			{"ai", double, func() int32 { return DrawVerticalAIUsage(canvas, faces, scale, 0, 42, 95, true, ModeIcon) }},
			{"github", double, func() int32 { return DrawVerticalGitHub(canvas, faces, scale, 0, 120, true, true, ModeIcon) }},
			{"bluetooth", single, func() int32 { return DrawVerticalBluetooth(canvas, faces, scale, 0, true, true, 0, ModeIcon) }},
			{"bluetooth text", double, func() int32 { return DrawVerticalBluetooth(canvas, faces, scale, 0, true, true, 2, ModeText) }},
			{"wifi", single, func() int32 {
				return DrawVerticalWiFi(canvas, faces, scale, 0, 76, true, false, true, 4, ModeIcon)
			}},
			{"ethernet", single, func() int32 {
				return DrawVerticalWiFi(canvas, faces, scale, 0, 0, false, false, false, 4, ModeIcon)
			}},
			{"wifi text", double, func() int32 {
				return DrawVerticalWiFi(canvas, faces, scale, 0, 76, true, false, true, 4, ModeText)
			}},
			{"volume", double, func() int32 { return DrawVerticalVolume(canvas, faces, scale, 0, 150, false, true, ModeIcon) }},
			{"volume text muted", double, func() int32 { return DrawVerticalVolume(canvas, faces, scale, 0, 40, true, true, ModeText) }},
			{"battery", double, func() int32 { return DrawVerticalBattery(canvas, faces, scale, 0, 79, 2, true, ModeIcon) }},
			{"battery text", double, func() int32 { return DrawVerticalBattery(canvas, faces, scale, 0, 79, 2, true, ModeText) }},
		}
		for _, test := range tests {
			if got := test.draw(); got != test.height {
				t.Fatalf("scale %d %s height = %d, want %d", scale, test.name, got, test.height)
			}
		}
	}
}

func TestVerticalModuleFallbacksAndHiddenStates(t *testing.T) {
	faces := iconFaces(t)
	canvas := newVerticalCanvas(1, 100)
	if got := DrawVerticalMedia(canvas, faces, 1, 0, false, false); got != 0 {
		t.Fatalf("hidden media height = %d, want 0", got)
	}
	if got := DrawVerticalRecording(canvas, faces, 1, 0, false, ModeIcon); got != 0 {
		t.Fatalf("idle recording height = %d, want 0", got)
	}
	if got := DrawVerticalBluetooth(canvas, faces, 1, 0, false, false, 0, ModeIcon); got != 0 {
		t.Fatalf("missing adapter height = %d, want 0", got)
	}
	if got := DrawVerticalGitHub(canvas, faces, 1, 0, 0, true, false, ModeIcon); got != 0 {
		t.Fatalf("hidden github height = %d, want 0", got)
	}
	if got := DrawVerticalMedia(canvas, nil, 1, 0, true, false); got != 0 {
		t.Fatalf("media without faces height = %d, want 0", got)
	}

	if got := verticalMemoryValue(6.4, true); got != "6G" {
		t.Fatalf("memory value = %q, want 6G", got)
	}
	if got := verticalMemoryValue(12.6, true); got != "13G" {
		t.Fatalf("memory value = %q, want 13G", got)
	}
	if got := verticalMemoryValue(0, false); got != "--" {
		t.Fatalf("unavailable memory value = %q, want --", got)
	}
	if got := verticalGitHubValue(120); got != "99+" {
		t.Fatalf("github value = %q, want 99+", got)
	}
	if got := verticalBluetoothValue(false, 2); got != "off" {
		t.Fatalf("off bluetooth value = %q", got)
	}
	if got := verticalBluetoothValue(true, 0); got != "on" {
		t.Fatalf("on bluetooth value = %q", got)
	}
	if got := verticalBluetoothValue(true, 3); got != "3" {
		t.Fatalf("count bluetooth value = %q", got)
	}
	if got := verticalWiFiValue(76, true, false, true); got != "76" {
		t.Fatalf("wifi value = %q, want 76", got)
	}
	if got := verticalWiFiValue(0, false, true, true); got != "off" {
		t.Fatalf("disconnected wifi value = %q, want off", got)
	}
}

func TestVerticalClockAndTimerRows(t *testing.T) {
	faces := iconFaces(t)
	for _, scale := range []int32{1, 2} {
		canvas := newVerticalCanvas(scale, 200*scale)
		if got := VerticalClockHeight(scale, "", ""); got != verticalCellDouble*scale {
			t.Fatalf("scale %d plain clock height = %d, want %d", scale, got, verticalCellDouble*scale)
		}
		if got := VerticalClockHeight(scale, "24:59", "00:00"); got != verticalCellDouble*scale+2*verticalLine(scale) {
			t.Fatalf("scale %d two-row timer height = %d", scale, got)
		}
		reference := "1:00:00"
		if got := VerticalClockHeight(scale, "59:59", reference); got != verticalCellDouble*scale+3*verticalLine(scale) {
			t.Fatalf("scale %d stable three-row timer height = %d", scale, got)
		}
		if got := DrawVerticalClock(canvas, faces, scale, 0, "", "", false); got != verticalCellDouble*scale {
			t.Fatalf("scale %d plain clock draw height = %d", scale, got)
		}
		if got := DrawVerticalClock(canvas, faces, scale, 0, "24:59", "00:00", false); got != verticalCellDouble*scale+2*verticalLine(scale) {
			t.Fatalf("scale %d timer draw height = %d", scale, got)
		}
	}
	rows := verticalTimerParts("24:59", 2)
	if len(rows) != 2 || rows[0] != "24" || rows[1] != "59" {
		t.Fatalf("two-row parts = %#v", rows)
	}
	rows = verticalTimerParts("59:59", 3)
	if len(rows) != 3 || rows[0] != "" || rows[1] != "59" || rows[2] != "59" {
		t.Fatalf("padded three-row parts = %#v", rows)
	}
}

func TestVerticalTrayStacksIconsAndDrawer(t *testing.T) {
	faces := iconFaces(t)
	entries := trayEntriesForTest(3)
	if got := TrayHeight(faces, entries, 1, false, false); got != 8+3*12+2*4 {
		t.Fatalf("normal tray height = %d, want %d", got, 8+3*12+2*4)
	}
	if got := TrayHeight(faces, entries, 1, true, false); got != 20 {
		t.Fatalf("collapsed drawer height = %d, want 20", got)
	}
	expanded := TrayHeight(faces, entries, 1, true, true)
	if expanded <= 20 {
		t.Fatalf("expanded drawer height = %d, want more than the 20 px slot", expanded)
	}

	canvas := newVerticalCanvas(1, 200)
	groupTop, hits := DrawTrayVertical(canvas, faces, entries, 1, 10, 52, false, false)
	if groupTop != 10 {
		t.Fatalf("tray group top = %d, want 10", groupTop)
	}
	if len(hits) != 3 {
		t.Fatalf("normal tray hits = %d, want 3", len(hits))
	}
	for index, hit := range hits {
		wantStart := int32(10+4) + int32(index)*16
		if hit.Left != wantStart || hit.Right != wantStart+12 {
			t.Fatalf("icon %d bounds = [%d, %d), want [%d, %d)", index, hit.Left, hit.Right, wantStart, wantStart+12)
		}
	}

	groupTop, hits = DrawTrayVertical(canvas, faces, entries, 1, 10, expanded, true, true)
	if groupTop != 10 || len(hits) != 3 {
		t.Fatalf("expanded drawer = top %d hits %d", groupTop, len(hits))
	}
	for index := 1; index < len(hits); index++ {
		if hits[index].Left != hits[index-1].Right+4 {
			t.Fatalf("drawer icon %d does not keep the 4 px gap: %+v", index, hits)
		}
	}
	if hits[len(hits)-1].Right > 10+expanded {
		t.Fatalf("drawer icons overflow the group: %+v", hits)
	}
}

func TestVerticalModuleRendersValuesWithoutUnits(t *testing.T) {
	faces := iconFaces(t)
	tests := []struct {
		name  string
		value string
		draw  func(*render.Canvas) int32
	}{
		{"cpu", "24", func(c *render.Canvas) int32 { return DrawVerticalCPU(c, faces, 1, 0, 24, true, ModeIcon) }},
		{"disk", "67", func(c *render.Canvas) int32 { return DrawVerticalDisk(c, faces, 1, 0, 67, true, ModeIcon) }},
		{"ai", "42", func(c *render.Canvas) int32 { return DrawVerticalAIUsage(c, faces, 1, 0, 42, 42, true, ModeIcon) }},
		{"volume over 100", "150", func(c *render.Canvas) int32 { return DrawVerticalVolume(c, faces, 1, 0, 150, false, true, ModeIcon) }},
		{"battery", "79", func(c *render.Canvas) int32 { return DrawVerticalBattery(c, faces, 1, 0, 79, 2, true, ModeIcon) }},
		{"memory", "6G", func(c *render.Canvas) int32 { return DrawVerticalMemory(c, faces, 1, 0, 6.4, true, ModeIcon) }},
		{"github cap", "99+", func(c *render.Canvas) int32 { return DrawVerticalGitHub(c, faces, 1, 0, 120, true, true, ModeIcon) }},
		{"cpu unavailable", "--", func(c *render.Canvas) int32 { return DrawVerticalCPU(c, faces, 1, 0, 0, false, ModeIcon) }},
		{"memory unavailable", "--", func(c *render.Canvas) int32 { return DrawVerticalMemory(c, faces, 1, 0, 0, false, ModeIcon) }},
		{"text cpu", "24", func(c *render.Canvas) int32 { return DrawVerticalCPU(c, faces, 1, 0, 24, true, ModeText) }},
		{"text wifi", "76", func(c *render.Canvas) int32 {
			return DrawVerticalWiFi(c, faces, 1, 0, 76, true, false, true, 4, ModeText)
		}},
		{"text bluetooth count", "2", func(c *render.Canvas) int32 { return DrawVerticalBluetooth(c, faces, 1, 0, true, true, 2, ModeText) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			canvas := newVerticalCanvas(1, 40)
			height := test.draw(canvas)
			if height != verticalCellDouble {
				t.Fatalf("height = %d, want %d", height, verticalCellDouble)
			}
			lineTop := (verticalCellDouble - 2*verticalLine(1)) / 2
			minX, _, maxX, _, ok := cellInkBounds(canvas, 0, lineTop+verticalLine(1), canvas.W, verticalCellDouble)
			if !ok {
				t.Fatalf("value line drew no ink")
			}
			got := maxX - minX + 1
			want := int32(faces.MeasureStringBold(test.value))
			if got < want-3 || got > want+3 {
				t.Fatalf("value ink width = %d, want about %d for %q (percent signs would be much wider)", got, want, test.value)
			}
		})
	}
}

func TestVerticalClockStacksHHOverMMAndTimerRows(t *testing.T) {
	faces := iconFaces(t)
	line := verticalLine(1)
	plain := newVerticalCanvas(1, 40)
	if got := DrawVerticalClock(plain, faces, 1, 0, "", "", false); got != verticalCellDouble {
		t.Fatalf("plain clock height = %d", got)
	}
	topLine := (verticalCellDouble - 2*line) / 2
	if _, _, _, _, ok := cellInkBounds(plain, 0, topLine, plain.W, topLine+line); !ok {
		t.Fatal("the clock drew no hour line")
	}
	if _, _, _, _, ok := cellInkBounds(plain, 0, topLine+line, plain.W, verticalCellDouble); !ok {
		t.Fatal("the clock drew no minute line")
	}

	two := newVerticalCanvas(1, 80)
	if got := DrawVerticalClock(two, faces, 1, 0, "24:59", "00:00", false); got != verticalCellDouble+2*line {
		t.Fatalf("two-row timer height = %d", got)
	}
	for row := 0; row < 2; row++ {
		y := verticalCellDouble + int32(row)*line
		if _, _, _, _, ok := cellInkBounds(two, 0, y, two.W, y+line); !ok {
			t.Fatalf("timer row %d drew no ink", row)
		}
	}

	three := newVerticalCanvas(1, 90)
	if got := DrawVerticalClock(three, faces, 1, 0, "59:59", "1:00:00", false); got != verticalCellDouble+3*line {
		t.Fatalf("three-row timer height = %d", got)
	}
	if _, _, _, _, ok := cellInkBounds(three, 0, verticalCellDouble, three.W, verticalCellDouble+line); ok {
		t.Fatal("the hours row drew ink before the hour part exists")
	}
	for row := 1; row < 3; row++ {
		y := verticalCellDouble + int32(row)*line
		if _, _, _, _, ok := cellInkBounds(three, 0, y, three.W, y+line); !ok {
			t.Fatalf("timer row %d drew no ink", row)
		}
	}

	paused := newVerticalCanvas(1, 80)
	DrawVerticalClock(paused, faces, 1, 0, "24:59", "00:00", true)
	if !hasInkColor(paused, 0, paused.W, theme.MenuSecondaryForeground) {
		t.Fatal("a paused timer did not use the secondary tone")
	}
}

func TestVerticalTransitionMorphsBetweenStates(t *testing.T) {
	var transition WorkspaceTransition
	start := time.Now()
	focused := []niri.Workspace{{ID: 1, Idx: 1, IsFocused: true}}
	transition.AdvanceOriented(focused, WorkspacePills, true, start)
	active := []niri.Workspace{{ID: 1, Idx: 1, IsActive: true}}
	transition.AdvanceOriented(active, WorkspacePills, true, start.Add(theme.WorkspaceTransitionDuration/2))
	cells, settled := transition.AdvanceOriented(active, WorkspacePills, true, start.Add(theme.WorkspaceTransitionDuration))
	if settled || len(cells) != 1 {
		t.Fatalf("mid-morph = (%v, %v)", cells, settled)
	}
	if cells[0].Height >= float64(theme.WorkspacePillFocusedWidth) || cells[0].Height <= float64(theme.WorkspacePillUnfocusedWidth) {
		t.Fatalf("mid-morph height = %v, want between 10 and 14", cells[0].Height)
	}
	cells, settled = transition.AdvanceOriented(active, WorkspacePills, true, start.Add(theme.WorkspaceTransitionDuration*2))
	if !settled || cells[0].Height != float64(theme.WorkspacePillUnfocusedWidth) {
		t.Fatalf("settled morph = (%+v, %v)", cells[0], settled)
	}
}

func trayEntriesForTest(count int) []tray.Entry {
	entries := make([]tray.Entry, 0, count)
	for i := 0; i < count; i++ {
		entries = append(entries, tray.Entry{Target: tray.Target{Service: "item", Path: "/StatusNotifierItem"}})
	}
	return entries
}
