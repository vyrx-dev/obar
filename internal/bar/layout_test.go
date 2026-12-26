package bar

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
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

func newLayoutBar(t *testing.T) *Bar {
	t.Helper()
	b := &Bar{scale: 1, faces: barTestFaces(t), niri: &niri.Client{}}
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
	if cpuLeft+6 != 0 {
		t.Fatalf("the first left module ink started at %d, want the left edge", cpuLeft+6)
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
	workspaces := []niri.Workspace{
		{ID: 1, Idx: 1, Output: "eDP-1", IsActive: true, IsFocused: true},
		{ID: 2, Idx: 2, Output: "eDP-1"},
	}
	d := &moduleDraw{
		bar:           b,
		canvas:        canvas,
		scale:         1,
		state:         moduleSnapshot{workspaces: workspaces},
		measureCanvas: render.Canvas{H: theme.BarHeight},
	}
	wantWidth := modules.WorkspacesWidth(b.faces, workspaces, 1)

	b.box(ModuleWorkspaces).Store(0)
	b.drawRightSection(d, []ModuleID{ModuleWorkspaces})
	rightLeft, rightRight := unpackBox(b.box(ModuleWorkspaces).Load())
	if rightRight-8-(rightLeft+6) != wantWidth || rightRight != width+8-theme.ModuleTextGap {
		t.Fatalf("right workspaces = %d..%d, want %d px ending one module gap from the bar edge", rightLeft, rightRight, wantWidth)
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
	if left+6 != 0 || right <= left {
		t.Fatalf("left clock box = %d..%d, want a measured label at the left edge", left, right)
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
