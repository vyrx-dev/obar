package bar

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
	"github.com/vyrx-dev/obar/internal/workspaces"
)

// fullLayout is the previous full-chain fixture: every module enabled in the
// historical right-side drawing order. Tests that exercise the complete chain
// opt into it explicitly now that the shipped default is minimal.
func fullLayout() Layout {
	return Layout{
		Left:   []ModuleID{ModuleWorkspaces},
		Center: []ModuleID{ModuleMedia},
		Right: []ModuleID{
			ModuleRecording, ModuleTray, ModuleUpdates, ModuleCPU, ModuleMemory,
			ModuleDisk, ModuleAI, ModuleGitHub, ModuleBluetooth, ModuleWiFi,
			ModuleVolume, ModuleBattery, ModuleClock,
		},
	}
}

func layoutWithout(layout Layout, drop ...ModuleID) Layout {
	skip := make(map[ModuleID]bool, len(drop))
	for _, id := range drop {
		skip[id] = true
	}
	remove := func(ids []ModuleID) []ModuleID {
		kept := make([]ModuleID, 0, len(ids))
		for _, id := range ids {
			if !skip[id] {
				kept = append(kept, id)
			}
		}
		return kept
	}
	return Layout{Left: remove(layout.Left), Center: remove(layout.Center), Right: remove(layout.Right)}
}

func opaqueSurface(t *testing.T) {
	t.Helper()
	previous := theme.SurfaceOpacity.Load()
	theme.SurfaceOpacity.Store(uint32(theme.SurfaceOpacityOpaque))
	t.Cleanup(func() { theme.SurfaceOpacity.Store(previous) })
}

func newLayoutBar(t *testing.T) *Bar {
	t.Helper()
	b := &Bar{scale: 1, faces: barTestFaces(t)}
	b.githubUnread = func() (int, bool, bool) { return 3, true, true }
	return b
}

func drawLayoutBar(t *testing.T, b *Bar) *render.Canvas {
	t.Helper()
	width := int32(1920)
	height := int32(theme.BarHeight)
	canvas := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
	b.draw(canvas.Pix, width, height, canvas.Stride, 1)
	return canvas
}

func boxSpan(t *testing.T, b *Bar, id ModuleID) (int32, int32) {
	t.Helper()
	left, right := unpackBox(b.box(id).Load())
	if right <= left {
		t.Fatalf("%s box is empty: %d..%d", id, left, right)
	}
	return left, right
}

func TestLayoutFromModulesSkipsDisabledRows(t *testing.T) {
	layout := LayoutFromModules([]settings.Module{
		{ID: "workspaces", Enabled: true, Section: settings.SectionLeft},
		{ID: "cpu", Enabled: false, Section: settings.SectionLeft},
		{ID: "memory", Enabled: true, Section: settings.SectionLeft},
		{ID: "media", Enabled: true, Section: settings.SectionCenter},
		{ID: "clock", Enabled: true, Section: settings.SectionRight},
		{ID: "ghost", Enabled: true, Section: settings.SectionRight},
	})
	if len(layout.Left) != 2 || layout.Left[0] != ModuleWorkspaces || layout.Left[1] != ModuleMemory {
		t.Fatalf("left = %v, want workspaces then memory", layout.Left)
	}
	if len(layout.Center) != 1 || layout.Center[0] != ModuleMedia {
		t.Fatalf("center = %v", layout.Center)
	}
	if len(layout.Right) != 1 || layout.Right[0] != ModuleClock {
		t.Fatalf("right = %v, want only clock", layout.Right)
	}
}

func TestSectionOfFollowsTheCurrentLayout(t *testing.T) {
	b := newLayoutBar(t)
	if got := b.SectionOf(ModuleWorkspaces); got != settings.SectionLeft {
		t.Fatalf("default workspaces section = %q, want left", got)
	}
	if got := b.SectionOf(ModuleMedia); got != settings.SectionCenter {
		t.Fatalf("default media section = %q, want center", got)
	}
	if got := b.SectionOf(ModuleWiFi); got != settings.SectionRight {
		t.Fatalf("default Wi-Fi section = %q, want right", got)
	}

	b.SetLayout(Layout{
		Left:   []ModuleID{ModuleWiFi},
		Center: []ModuleID{ModuleAI},
		Right:  []ModuleID{ModuleClock},
	})
	if got := b.SectionOf(ModuleWiFi); got != settings.SectionLeft {
		t.Fatalf("moved Wi-Fi section = %q, want left", got)
	}
	if got := b.SectionOf(ModuleAI); got != settings.SectionCenter {
		t.Fatalf("moved AI section = %q, want center", got)
	}
	if got := b.SectionOf(ModuleBattery); got != settings.SectionRight {
		t.Fatalf("undrawn module fallback = %q, want right", got)
	}
}

func TestExplicitDefaultLayoutMatchesTheBuiltIn(t *testing.T) {
	builtIn := newLayoutBar(t)
	drawLayoutBar(t, builtIn)
	explicit := newLayoutBar(t)
	explicit.SetLayout(LayoutFromModules(settings.DefaultModules()))
	drawLayoutBar(t, explicit)

	for id := ModuleID(0); id < NumModules; id++ {
		if builtIn.box(id).Load() != explicit.box(id).Load() {
			t.Fatalf("%s box changed: built-in %d explicit %d", id, builtIn.box(id).Load(), explicit.box(id).Load())
		}
	}
	if builtIn.moduleBox.Load() != explicit.moduleBox.Load() {
		t.Fatal("the right-chain drag gate changed between the two default spellings")
	}
}

func TestSetLayoutCopiesTheSlices(t *testing.T) {
	b := newLayoutBar(t)
	layout := Layout{Right: []ModuleID{ModuleClock, ModuleCPU}}
	b.SetLayout(layout)
	layout.Right[0] = ModuleUpdates
	if got := b.currentLayout().Right; len(got) != 2 || got[0] != ModuleClock {
		t.Fatalf("layout = %v, want its own clock copy", got)
	}
}

func TestDefaultLayoutMatchesTheHardcodedBoxes(t *testing.T) {
	b := newLayoutBar(t)
	b.SetLayout(fullLayout())
	drawLayoutBar(t, b)

	iconWidths := drawModuleBoxes(t, nil)
	if len(iconWidths) != 9 {
		t.Fatalf("drawModuleBoxes returned %d widths", len(iconWidths))
	}
	named := map[ModuleID]string{
		ModuleUpdates: "updates", ModuleCPU: "cpu", ModuleMemory: "memory", ModuleDisk: "disk",
		ModuleAI: "ai", ModuleGitHub: "github", ModuleWiFi: "wifi", ModuleVolume: "volume", ModuleBattery: "battery",
	}
	for id, name := range named {
		left, right := boxSpan(t, b, id)
		if width := right - left; width != iconWidths[name] {
			t.Fatalf("%s box width = %d, want the shared helper's %d", id, width, iconWidths[name])
		}
	}

	width := int32(1920)
	_, clockRight := boxSpan(t, b, ModuleClock)
	if clockRight != width {
		t.Fatalf("clock box right = %d, want the bar edge %d", clockRight, width)
	}
	chain := []ModuleID{ModuleUpdates, ModuleCPU, ModuleMemory, ModuleDisk, ModuleAI, ModuleGitHub, ModuleWiFi, ModuleVolume, ModuleBattery, ModuleClock}
	for index := 0; index < len(chain)-1; index++ {
		_, right := boxSpan(t, b, chain[index])
		nextLeft, _ := boxSpan(t, b, chain[index+1])
		if right != nextLeft {
			t.Fatalf("%s box right %d does not meet %s left %d", chain[index], right, chain[index+1], nextLeft)
		}
	}
	if left, right := unpackBox(b.box(ModuleRecording).Load()); right > left {
		t.Fatal("recording drew while idle")
	}
	if left, right := unpackBox(b.box(ModuleBluetooth).Load()); right > left {
		t.Fatal("bluetooth drew without an adapter")
	}
	if left, right := unpackBox(b.box(ModuleWorkspaces).Load()); right > left {
		t.Fatalf("workspaces box = %d..%d, want no cells", left, right)
	}
}

func TestReorderedLayoutDrawsTheNewSection(t *testing.T) {
	b := newLayoutBar(t)
	layout := layoutWithout(fullLayout(), ModuleCPU, ModuleMemory)
	layout.Left = append(layout.Left, ModuleCPU, ModuleMemory)
	b.SetLayout(layout)
	drawLayoutBar(t, b)

	cpuLeft, cpuRight := boxSpan(t, b, ModuleCPU)
	memoryLeft, memoryRight := boxSpan(t, b, ModuleMemory)
	if cpuLeft != 0 {
		t.Fatalf("the first left module box started at %d, want the left edge", cpuLeft)
	}
	if memoryLeft != cpuRight {
		t.Fatalf("left section boxes do not touch: cpu right %d memory left %d", cpuRight, memoryLeft)
	}
	if memoryRight > 700 {
		t.Fatalf("memory right %d is still in the right chain", memoryRight)
	}
	if _, right := unpackBox(b.box(ModuleUpdates).Load()); right <= 0 {
		t.Fatal("nix disappeared from the right chain")
	}
	if _, right := unpackBox(b.box(ModuleCPU).Load()); right > 700 {
		t.Fatal("cpu is still in the right chain")
	}
}

func TestDisabledModuleClosesTheRightGap(t *testing.T) {
	b := newLayoutBar(t)
	b.SetLayout(layoutWithout(fullLayout(), ModuleCPU))
	drawLayoutBar(t, b)

	if left, right := unpackBox(b.box(ModuleCPU).Load()); right > left {
		t.Fatal("a disabled module kept its hit box")
	}
	_, nixRight := boxSpan(t, b, ModuleUpdates)
	memoryLeft, _ := boxSpan(t, b, ModuleMemory)
	if nixRight != memoryLeft {
		t.Fatalf("nix box right %d does not meet memory box left %d", nixRight, memoryLeft)
	}
}

func TestAllHiddenLeavesTheBarDraggable(t *testing.T) {
	b := newLayoutBar(t)
	b.SetLayout(Layout{})
	drawLayoutBar(t, b)

	if packed := b.moduleBox.Load(); packed != 0 {
		t.Fatalf("moduleBox = %d, want no gate", packed)
	}
	for id := ModuleID(0); id < NumModules; id++ {
		if left, right := unpackBox(b.box(id).Load()); right > left {
			t.Fatalf("%s still has a box", id)
		}
	}
	if !b.DragAllowed(960, 10) {
		t.Fatal("the empty bar is no longer draggable")
	}
}

func TestHiddenMediaLeavesNoBox(t *testing.T) {
	b := newLayoutBar(t)
	drawLayoutBar(t, b)
	if left, right := unpackBox(b.box(ModuleMedia).Load()); right > left {
		t.Fatalf("media box = %d..%d without a player", left, right)
	}
	if !b.DragAllowed(960, 10) {
		t.Fatal("the centre without media is not draggable")
	}
}

// TestWorkspacesRenderInEverySection covers the Phase 13 exception: the editor
// lets workspaces leave the left lane, so the bar draws the same cell row at a
// right-aligned and a centred offset instead of skipping it.
func TestWorkspacesRenderInEverySection(t *testing.T) {
	b := newLayoutBar(t)
	width := int32(1920)
	canvas := &render.Canvas{Pix: make([]byte, width*theme.BarHeight*4), W: width, H: theme.BarHeight, Stride: width * 4}
	list := []workspaces.Workspace{
		{ID: 1, Idx: 1, Output: "eDP-1", IsActive: true, IsFocused: true},
		{ID: 2, Idx: 2, Output: "eDP-1"},
	}
	d := &moduleDraw{
		bar:           b,
		canvas:        canvas,
		scale:         1,
		state:         moduleSnapshot{workspaces: list},
		measureCanvas: render.Canvas{H: theme.BarHeight},
	}
	wantWidth := modules.WorkspacesWidth(b.faces, list, 1)

	b.box(ModuleWorkspaces).Store(0)
	b.drawRightSection(d, []ModuleID{ModuleWorkspaces})
	rightLeft, rightRight := unpackBox(b.box(ModuleWorkspaces).Load())
	if rightRight-8-(rightLeft+6) != wantWidth || rightRight != width {
		t.Fatalf("right workspaces = %d..%d, want %d px ending at the right edge inset", rightLeft, rightRight, wantWidth)
	}

	b.box(ModuleWorkspaces).Store(0)
	b.drawCenterSection(d, []ModuleID{ModuleWorkspaces}, 0, width)
	centerLeft, centerRight := unpackBox(b.box(ModuleWorkspaces).Load())
	if centerRight-8-(centerLeft+6) != wantWidth {
		t.Fatalf("center workspaces width = %d, want %d", centerRight-8-(centerLeft+6), wantWidth)
	}
	if midpoint := (centerLeft + 6 + centerRight - 8) / 2; midpoint < 958 || midpoint > 962 {
		t.Fatalf("center workspaces midpoint = %d, want 960", midpoint)
	}

	b.box(ModuleWorkspaces).Store(0)
	b.drawLeftSection(d, []ModuleID{ModuleClock, ModuleWorkspaces}, width)
	leftLeft, leftRight := unpackBox(b.box(ModuleWorkspaces).Load())
	if leftRight <= leftLeft {
		t.Fatal("workspaces after another left module drew nothing")
	}
	_, clockRight := unpackBox(b.box(ModuleClock).Load())
	if leftLeft+6 <= clockRight-8 {
		t.Fatalf("left workspaces ink starts at %d, want after the clock ink right %d", leftLeft+6, clockRight-8)
	}
}

func TestClockMovedToTheLeftStillDraws(t *testing.T) {
	b := newLayoutBar(t)
	layout := layoutWithout(fullLayout(), ModuleClock)
	layout.Left = append(layout.Left, ModuleClock)
	b.SetLayout(layout)
	drawLayoutBar(t, b)

	left, right := boxSpan(t, b, ModuleClock)
	if left != 0 || right <= left {
		t.Fatalf("left clock box = %d..%d, want a measured label box at the left edge", left, right)
	}
	if _, right := unpackBox(b.box(ModuleUpdates).Load()); right <= 0 {
		t.Fatal("the rest of the right chain disappeared")
	}
}

func TestMultipleCenterModulesAreCentredAsAGroup(t *testing.T) {
	b := newLayoutBar(t)
	layout := layoutWithout(fullLayout(), ModuleCPU, ModuleMemory)
	layout.Center = []ModuleID{ModuleCPU, ModuleMemory}
	b.SetLayout(layout)
	drawLayoutBar(t, b)

	cpuLeft, cpuRight := boxSpan(t, b, ModuleCPU)
	memoryLeft, memoryRight := boxSpan(t, b, ModuleMemory)
	if cpuLeft >= memoryLeft {
		t.Fatal("center order is not cpu then memory")
	}
	if cpuRight != memoryLeft {
		t.Fatalf("center boxes do not touch: %d and %d", cpuRight, memoryLeft)
	}
	center := (cpuLeft + memoryRight) / 2
	if difference := center - 960; difference < -2 || difference > 2 {
		t.Fatalf("center group midpoint = %d, want 960", center)
	}
}

func TestTrayKeepsTheGapToItsSuccessor(t *testing.T) {
	b := newTrayBar(t, trayEntries(3))
	drawTrayBar(t, b)

	left, right := unpackBox(b.trayGroupBox.Load())
	if right <= left {
		t.Fatal("tray drew no group")
	}
	nixLeft := nixInkLeft(b)
	if right-theme.TrayPadding != nixLeft-theme.ModuleTextGap {
		t.Fatalf("tray right ink %d does not keep the %d px gap to nix ink %d",
			right-theme.TrayPadding, theme.ModuleTextGap, nixLeft)
	}
}

func TestEveryContainsMatchesItsModuleBox(t *testing.T) {
	b := &Bar{scale: 1}
	contains := map[ModuleID]func(int32, int32) bool{
		ModuleBattery:   b.BatteryContains,
		ModuleVolume:    b.VolumeContains,
		ModuleWiFi:      b.WiFiContains,
		ModuleBluetooth: b.BluetoothContains,
		ModuleCPU:       b.CPUContains,
		ModuleMemory:    b.MemoryContains,
		ModuleDisk:      b.DiskContains,
		ModuleAI:        b.AIContains,
		ModuleGitHub:    b.GitHubContains,
		ModuleUpdates:   b.UpdatesContains,
		ModuleRecording: b.RecordingContains,
		ModuleClock:     b.ClockContains,
		ModuleMedia:     b.MediaContains,
	}
	for id, match := range contains {
		b.box(id).Store(packBox(1000, 1080))
		if !match(1000, 10) || !match(1079, 27) {
			t.Fatalf("%s does not contain its own span", id)
		}
		if match(999, 10) || match(1080, 10) || match(1000, 28) {
			t.Fatalf("%s contains a point outside its box", id)
		}
		b.box(id).Store(0)
		if match(1000, 10) {
			t.Fatalf("%s still matches after its box was cleared", id)
		}
	}
}

func TestTextToggleSurvivesALayoutChange(t *testing.T) {
	b := newLayoutBar(t)
	b.SetModuleModes([]string{"cpu"}, nil)
	if b.textMode("cpu") != modules.ModeText {
		t.Fatal("text mode did not turn on")
	}
	b.SetLayout(layoutWithout(fullLayout(), ModuleCPU))
	drawLayoutBar(t, b)
	if b.textMode("cpu") != modules.ModeText {
		t.Fatal("a layout change reset the text toggle")
	}
}

func TestTrayGroupMiddleModeIsUnaffectedByLayout(t *testing.T) {
	b := newTrayBar(t, trayEntries(2))
	b.SetTrayDrawer(true)
	drawTrayBar(t, b)
	if !b.trayDrawer.Load() {
		t.Fatal("layout drawing reset the tray mode")
	}
	if _, ok := b.TrayItemAt(0, 0); ok {
		t.Fatal("drawer hit boxes were published without hover")
	}
}

var _ = tray.Entry{}

func edgeInsetModuleDraw(t *testing.T, scale int32, state moduleSnapshot) (*Bar, *moduleDraw, int32) {
	t.Helper()
	b := &Bar{scale: scale, faces: barTestFacesAtScale(t, scale)}
	width := int32(1920) * scale
	height := theme.BarHeight * scale
	canvas := &render.Canvas{
		Pix:    make([]byte, width*height*4),
		W:      width,
		H:      height,
		Stride: width * 4,
	}
	d := &moduleDraw{
		bar:           b,
		canvas:        canvas,
		scale:         scale,
		state:         state,
		measureCanvas: render.Canvas{H: height},
	}
	return b, d, width
}

func measuredModuleWidth(d *moduleDraw, id ModuleID, rightBound int32) int32 {
	if id == ModuleMedia {
		_, width := d.mediaLabel(0, rightBound, 0)
		return width
	}
	return d.measure(id)
}

func assertNoDragInLogicalRange(t *testing.T, b *Bar, startX, endX int32) {
	t.Helper()
	for x := startX; x < endX; x++ {
		if b.DragAllowed(x, 10) {
			t.Fatalf("DragAllowed(%d, 10) = true, want false across [%d, %d)", x, startX, endX)
		}
	}
}

func TestLeftSectionWorkspacesStayFlushBeforeModules(t *testing.T) {
	list := []workspaces.Workspace{
		{ID: 1, Idx: 1, IsActive: true},
		{ID: 2, Idx: 2},
	}
	b, d, width := edgeInsetModuleDraw(t, 1, moduleSnapshot{workspaces: list})
	b.drawLeftSection(d, []ModuleID{ModuleWorkspaces, ModuleCPU}, width)

	wsLeft, wsRight := boxSpan(t, b, ModuleWorkspaces)
	if wsLeft != 0 {
		t.Fatalf("left workspaces box starts at %d, want the left edge", wsLeft)
	}
	if want := modules.WorkspacesWidth(b.faces, list, 1); wsRight != want {
		t.Fatalf("left workspaces box right = %d, want the full row width %d", wsRight, want)
	}
	cpuLeft, cpuRight := boxSpan(t, b, ModuleCPU)
	if inkLeft := cpuLeft + 6*1; inkLeft != wsRight+theme.ModuleTextGap*1 {
		t.Fatalf("cpu ink starts at %d, want %d px after workspaces right %d",
			inkLeft, theme.ModuleTextGap, wsRight)
	}
	assertNoDragInLogicalRange(t, b, 0, cpuRight)
	if !b.DragAllowed(cpuRight+10, 10) {
		t.Fatalf("empty background after left section at %d is not draggable", cpuRight+10)
	}
}

func TestFirstLeftModulesUseSharedEdgeInset(t *testing.T) {
	mediaState := moduleSnapshot{
		mediaVisible: true,
		mediaText:    "kensuke ushio • in the pool",
		mediaTitle:   "in the pool",
	}
	tests := []struct {
		name     string
		section  []ModuleID
		state    moduleSnapshot
		first    ModuleID
		adjacent bool
	}{
		{"workspaces empty then cpu", []ModuleID{ModuleWorkspaces, ModuleCPU}, moduleSnapshot{}, ModuleCPU, false},
		{"cpu and memory", []ModuleID{ModuleCPU, ModuleMemory}, moduleSnapshot{}, ModuleCPU, true},
		{"clock", []ModuleID{ModuleClock}, moduleSnapshot{}, ModuleClock, false},
		{"media", []ModuleID{ModuleMedia}, mediaState, ModuleMedia, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b, d, width := edgeInsetModuleDraw(t, 1, test.state)
			b.drawLeftSection(d, test.section, width)

			left, right := boxSpan(t, b, test.first)
			if left != 0 {
				t.Fatalf("%s box starts at %d, want 0", test.first, left)
			}
			widthPx := measuredModuleWidth(d, test.first, width)
			inkRight := right - 8*1
			inkLeft := inkRight - widthPx
			if inkLeft != theme.ModuleEdgeInset {
				t.Fatalf("%s ink starts at %d, want the shared edge inset %d", test.first, inkLeft, theme.ModuleEdgeInset)
			}
			if b.DragAllowed(0, 10) {
				t.Fatalf("%s first module box did not cover x=0", test.first)
			}
			if test.adjacent {
				nextLeft, _ := boxSpan(t, b, test.section[1])
				if right != nextLeft {
					t.Fatalf("%s box right %d does not meet %s box left %d",
						test.first, right, test.section[1], nextLeft)
				}
			}
		})
	}
}

func TestLeftSectionTrayKeepsInkGaps(t *testing.T) {
	b, d, width := edgeInsetModuleDraw(t, 1, moduleSnapshot{
		trayPresent: true,
		trayEntries: trayEntries(2),
	})
	b.drawLeftSection(d, []ModuleID{ModuleCPU, ModuleTray, ModuleMemory}, width)

	_, cpuRight := boxSpan(t, b, ModuleCPU)
	cpuInkRight := cpuRight - 8*1
	groupLeft, groupRight := unpackBox(b.trayGroupBox.Load())
	if groupRight <= groupLeft {
		t.Fatal("left tray drew no group box")
	}
	padding := theme.TrayPadding * 1
	trayInkLeft := groupLeft + padding
	trayInkRight := groupRight - padding
	if gap := trayInkLeft - cpuInkRight; gap != theme.ModuleTextGap {
		t.Fatalf("cpu ink to tray ink = %d, want %d", gap, theme.ModuleTextGap)
	}
	memoryLeft, memoryRight := boxSpan(t, b, ModuleMemory)
	memoryInkLeft := memoryLeft + 6*1
	if gap := memoryInkLeft - trayInkRight; gap != theme.ModuleTextGap {
		t.Fatalf("tray ink to memory ink = %d, want %d", gap, theme.ModuleTextGap)
	}
	assertNoDragInLogicalRange(t, b, 0, memoryRight)
	if !b.DragAllowed(memoryRight+10, 10) {
		t.Fatalf("empty background after left tray chain at %d is not draggable", memoryRight+10)
	}
}

func TestLeftSectionFirstTrayEdgePaddingBlocksDrag(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		for _, drawer := range []bool{false, true} {
			state := moduleSnapshot{
				trayPresent: true,
				trayEntries: trayEntries(2),
				trayDrawer:  drawer,
			}
			b, d, width := edgeInsetModuleDraw(t, scale, state)
			if drawer {
				d.state.trayWidth = modules.TrayWidth(b.faces, state.trayEntries, scale, true, false)
			}
			b.drawLeftSection(d, []ModuleID{ModuleTray}, width)
			groupLeft, groupRight := unpackBox(b.trayGroupBox.Load())
			if want := (theme.ModuleEdgeInset - theme.TrayPadding) * scale; groupLeft != want {
				t.Fatalf("scale=%d drawer=%v tray groupLeft = %d, want %d", scale, drawer, groupLeft, want)
			}
			logicalRight := groupRight / scale
			assertNoDragInLogicalRange(t, b, 0, logicalRight)
			if !b.DragAllowed(logicalRight+10, 10) {
				t.Fatalf("scale=%d drawer=%v background after tray at %d is not draggable", scale, drawer, logicalRight+10)
			}
		}
	}
}

func TestCenterSectionTrayInkGapsAndDragGate(t *testing.T) {
	b, d, width := edgeInsetModuleDraw(t, 1, moduleSnapshot{
		trayPresent: true,
		trayEntries: trayEntries(2),
	})
	b.drawCenterSection(d, []ModuleID{ModuleCPU, ModuleTray, ModuleMemory}, 0, width)

	cpuLeft, cpuRight := boxSpan(t, b, ModuleCPU)
	cpuInkRight := cpuRight - 8
	groupLeft, groupRight := unpackBox(b.trayGroupBox.Load())
	if groupRight <= groupLeft {
		t.Fatal("center tray drew no group box")
	}
	trayInkLeft := groupLeft + theme.TrayPadding
	trayInkRight := groupRight - theme.TrayPadding
	if gap := trayInkLeft - cpuInkRight; gap != theme.ModuleTextGap {
		t.Fatalf("center cpu ink to tray ink = %d, want %d", gap, theme.ModuleTextGap)
	}
	memoryLeft, memoryRight := boxSpan(t, b, ModuleMemory)
	memoryInkLeft := memoryLeft + 6
	if gap := memoryInkLeft - trayInkRight; gap != theme.ModuleTextGap {
		t.Fatalf("center tray ink to memory ink = %d, want %d", gap, theme.ModuleTextGap)
	}
	assertNoDragInLogicalRange(t, b, cpuLeft, memoryRight)
	if !b.DragAllowed(cpuLeft-10, 10) || !b.DragAllowed(memoryRight+10, 10) {
		t.Fatal("empty bar space around center section is not draggable")
	}
}

func TestCenterSectionClampsAndSkipsToAvoidOverlap(t *testing.T) {
	list := make([]workspaces.Workspace, 6)
	for i := range list {
		list[i] = workspaces.Workspace{ID: uint64(i + 1), Idx: i + 1, IsActive: i == 0}
	}
	state := moduleSnapshot{
		workspaces:  list,
		trayPresent: true,
		trayEntries: trayEntries(8),
	}

	// On a 356 px bar, eight left tray icons reach close to center; six centered
	// workspaces must clamp right instead of overlapping the left tray.
	b := &Bar{scale: 1, faces: barTestFaces(t)}
	narrowW := int32(356)
	canvas := &render.Canvas{Pix: make([]byte, narrowW*theme.BarHeight*4), W: narrowW, H: theme.BarHeight, Stride: narrowW * 4}
	d := &moduleDraw{bar: b, canvas: canvas, scale: 1, state: state, measureCanvas: render.Canvas{H: theme.BarHeight}}
	leftBound := b.drawLeftSection(d, []ModuleID{ModuleTray}, narrowW)
	b.drawCenterSection(d, []ModuleID{ModuleWorkspaces}, leftBound, narrowW)
	wsLeft, wsRight := boxSpan(t, b, ModuleWorkspaces)
	wsInkLeft := wsLeft + 6
	if wsInkLeft < leftBound+theme.ModuleTextGap {
		t.Fatalf("center workspaces ink left %d overlaps left tray bound %d (need >= %d)",
			wsInkLeft, leftBound, leftBound+theme.ModuleTextGap)
	}
	if wsRight-8 > narrowW {
		t.Fatalf("center workspaces ink right %d exceeds bar width %d", wsRight-8, narrowW)
	}

	// When neither centering nor clamping can fit between left and right, skip
	// drawing the center group instead of overlapping.
	b2 := &Bar{scale: 1, faces: barTestFaces(t)}
	tinyW := int32(240)
	canvas2 := &render.Canvas{Pix: make([]byte, tinyW*theme.BarHeight*4), W: tinyW, H: theme.BarHeight, Stride: tinyW * 4}
	d2 := &moduleDraw{bar: b2, canvas: canvas2, scale: 1, state: state, measureCanvas: render.Canvas{H: theme.BarHeight}}
	leftBound2 := b2.drawLeftSection(d2, []ModuleID{ModuleTray}, tinyW)
	b2.drawCenterSection(d2, []ModuleID{ModuleWorkspaces}, leftBound2, tinyW)
	if left, right := unpackBox(b2.box(ModuleWorkspaces).Load()); right > left {
		t.Fatalf("squeezed-out center workspaces still drew %d..%d", left, right)
	}
	if b2.workspaceRow.Load() != nil {
		t.Fatal("squeezed-out center workspaces still stored workspaceRow")
	}
}

func TestRightSectionWithoutClockUsesSharedEdgeInset(t *testing.T) {
	b, d, width := edgeInsetModuleDraw(t, 1, moduleSnapshot{})
	b.drawRightSection(d, []ModuleID{ModuleBattery})

	left, right := boxSpan(t, b, ModuleBattery)
	if right != width {
		t.Fatalf("battery box right = %d, want the bar edge %d", right, width)
	}
	if inkRight := right - 8*1; inkRight != width-theme.ModuleEdgeInset {
		t.Fatalf("battery ink ends at %d, want %d", inkRight, width-theme.ModuleEdgeInset)
	}
	if left <= 0 || b.DragAllowed(width-theme.ModuleEdgeInset, 10) {
		t.Fatal("rightmost battery module box does not cover its label")
	}
}

func TestModuleEdgeInsetScalesWithOutput(t *testing.T) {
	const scale int32 = 2
	b, d, width := edgeInsetModuleDraw(t, scale, moduleSnapshot{})
	b.drawLeftSection(d, []ModuleID{ModuleCPU, ModuleMemory}, width)

	left, right := boxSpan(t, b, ModuleCPU)
	if left != 0 {
		t.Fatalf("scaled first module box starts at %d, want 0", left)
	}
	widthPx := measuredModuleWidth(d, ModuleCPU, width)
	inkLeft := right - 8*scale - widthPx
	if want := theme.ModuleEdgeInset * scale; inkLeft != want {
		t.Fatalf("scaled first ink starts at %d, want %d", inkLeft, want)
	}
	nextLeft, nextRight := boxSpan(t, b, ModuleMemory)
	if right != nextLeft {
		t.Fatalf("scaled boxes do not touch: %d and %d", right, nextLeft)
	}
	assertNoDragInLogicalRange(t, b, 0, nextRight/scale)

	rightBar, rightDraw, rightWidth := edgeInsetModuleDraw(t, scale, moduleSnapshot{})
	rightBar.drawRightSection(rightDraw, []ModuleID{ModuleBattery})
	_, rightEdge := boxSpan(t, rightBar, ModuleBattery)
	if rightEdge != rightWidth {
		t.Fatalf("scaled right box edge = %d, want %d", rightEdge, rightWidth)
	}
	if inkRight := rightEdge - 8*scale; inkRight != rightWidth-theme.ModuleEdgeInset*scale {
		t.Fatalf("scaled right ink ends at %d, want %d", inkRight, rightWidth-theme.ModuleEdgeInset*scale)
	}
}

func TestMovedLaneModulesAndTheirGapsBlockTheDrag(t *testing.T) {
	b := newLayoutBar(t)
	layout := layoutWithout(fullLayout(), ModuleCPU, ModuleMemory)
	layout.Left = append(layout.Left, ModuleCPU, ModuleMemory)
	b.SetLayout(layout)
	drawLayoutBar(t, b)

	cpuLeft, cpuRight := boxSpan(t, b, ModuleCPU)
	memoryLeft, memoryRight := boxSpan(t, b, ModuleMemory)
	if b.DragAllowed(cpuLeft+2, 10) {
		t.Fatal("a module moved to the left lane still arms the bar drag")
	}
	if b.DragAllowed(cpuRight-1, 10) {
		t.Fatal("the 14 px gap after a moved module still arms the bar drag")
	}
	if cpuRight != memoryLeft {
		t.Fatalf("left lane boxes do not cover the gap: cpu right %d memory left %d", cpuRight, memoryLeft)
	}
	if b.DragAllowed(memoryRight+40, 10) != true {
		t.Fatal("empty background after the moved modules no longer drags")
	}
}
