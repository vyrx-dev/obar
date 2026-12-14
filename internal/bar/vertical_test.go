package bar

import (
	"sync"
	"testing"

	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
	"github.com/vyrx-dev/obar/internal/wl"
)

func newVerticalBar(t *testing.T, scale int32, position theme.BarPosition) *Bar {
	t.Helper()
	b := &Bar{
		scale: scale,
		faces: barTestFaces(t),
	}
	b.storePlacement(theme.BarPlacement{Position: position})
	b.githubUnread = func() (int, bool, bool) { return 3, true, true }
	return b
}

func drawVerticalBar(t *testing.T, b *Bar, logicalHeight int32) *render.Canvas {
	t.Helper()
	width := theme.BarVerticalWidth * b.scale
	height := logicalHeight * b.scale
	canvas := &render.Canvas{
		Pix:    make([]byte, width*height*4),
		W:      width,
		H:      height,
		Stride: width * 4,
	}
	b.draw(canvas.Pix, width, height, canvas.Stride, b.scale)
	return canvas
}

func TestBarGeometryCoversFourEdges(t *testing.T) {
	tests := []struct {
		name          string
		placement     theme.BarPlacement
		wantAnchor    uint32
		wantWidth     int32
		wantHeight    int32
		wantThickness int32
	}{
		{
			"top",
			theme.BarPlacement{Position: theme.BarTop},
			wl.AnchorTop | wl.AnchorLeft | wl.AnchorRight,
			0, theme.BarHeight, theme.BarHeight,
		},
		{
			"bottom",
			theme.BarPlacement{Position: theme.BarBottom},
			wl.AnchorBottom | wl.AnchorLeft | wl.AnchorRight,
			0, theme.BarHeight, theme.BarHeight,
		},
		{
			"left",
			theme.BarPlacement{Position: theme.BarLeft},
			wl.AnchorTop | wl.AnchorBottom | wl.AnchorLeft,
			theme.BarVerticalWidth, 0, theme.BarVerticalWidth,
		},
		{
			"right",
			theme.BarPlacement{Position: theme.BarRight},
			wl.AnchorTop | wl.AnchorBottom | wl.AnchorRight,
			theme.BarVerticalWidth, 0, theme.BarVerticalWidth,
		},
		{
			"left with a thickness override",
			theme.BarPlacement{Position: theme.BarLeft, Height: 40},
			wl.AnchorTop | wl.AnchorBottom | wl.AnchorLeft,
			40, 0, 40,
		},
		{
			"left with the horizontal default",
			theme.BarPlacement{Position: theme.BarLeft, Height: theme.BarHeight},
			wl.AnchorTop | wl.AnchorBottom | wl.AnchorLeft,
			theme.BarVerticalWidth, 0, theme.BarVerticalWidth,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			anchor, width, height := barGeometry(test.placement)
			if anchor != test.wantAnchor || width != test.wantWidth || height != test.wantHeight {
				t.Fatalf("barGeometry = (anchor %d, %dx%d), want (%d, %dx%d)",
					anchor, width, height, test.wantAnchor, test.wantWidth, test.wantHeight)
			}
			if got := normalizePlacement(test.placement).Thickness(); got != test.wantThickness {
				t.Fatalf("Thickness = %d, want %d", got, test.wantThickness)
			}
		})
	}
}

func regionHasInk(canvas *render.Canvas, x0, y0, x1, y1 int32) bool {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			offset := int(y)*int(canvas.Stride) + int(x)*4
			b, g, r := canvas.Pix[offset], canvas.Pix[offset+1], canvas.Pix[offset+2]
			if r != theme.BarBackground.R || g != theme.BarBackground.G || b != theme.BarBackground.B {
				return true
			}
		}
	}
	return false
}

func TestVerticalLanesDrawUprightInkAtBothScales(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		b := newVerticalBar(t, scale, theme.BarLeft)
		b.SetLayout(Layout{
			Left:   []ModuleID{ModuleCPU},
			Center: []ModuleID{ModuleAI, ModuleGitHub},
			Right:  []ModuleID{ModuleClock},
		})
		canvas := drawVerticalBar(t, b, 800)
		for _, id := range []ModuleID{ModuleCPU, ModuleAI, ModuleGitHub, ModuleClock} {
			start, end := boxSpan(t, b, id)
			if !regionHasInk(canvas, 0, start, canvas.W, end) {
				t.Fatalf("scale %d %s lane drew no ink in %d..%d", scale, id, start, end)
			}
		}
	}
}

func TestVerticalLaneOrderReservesBottomFirst(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		b := newVerticalBar(t, scale, theme.BarLeft)
		b.SetLayout(Layout{
			Left:   []ModuleID{ModuleCPU},
			Center: []ModuleID{ModuleAI},
			Right:  []ModuleID{ModuleClock},
		})
		const logicalHeight int32 = 800
		drawVerticalBar(t, b, logicalHeight)

		inset := theme.VerticalEndInset * scale
		gap := theme.VerticalModuleGap * scale
		cell := int32(32) * scale

		cpuStart, cpuEnd := boxSpan(t, b, ModuleCPU)
		if cpuStart != inset || cpuEnd != inset+cell {
			t.Fatalf("scale %d CPU lane = %d..%d, want %d..%d", scale, cpuStart, cpuEnd, inset, inset+cell)
		}
		clockStart, clockEnd := boxSpan(t, b, ModuleClock)
		wantClockEnd := logicalHeight*scale - inset
		if clockEnd != wantClockEnd || clockEnd-clockStart != cell {
			t.Fatalf("scale %d clock lane = %d..%d, want %d px ending at %d",
				scale, clockStart, clockEnd, cell, wantClockEnd)
		}
		aiStart, aiEnd := boxSpan(t, b, ModuleAI)
		if aiStart < cpuEnd+gap || aiEnd > clockStart-gap {
			t.Fatalf("scale %d middle lane = %d..%d, outside %d..%d", scale, aiStart, aiEnd, cpuEnd+gap, clockStart-gap)
		}
		if midpoint := (aiStart + aiEnd) / 2; midpoint != logicalHeight*scale/2 {
			t.Fatalf("scale %d middle lane midpoint = %d, want %d", scale, midpoint, logicalHeight*scale/2)
		}
		for _, id := range []ModuleID{ModuleCPU, ModuleAI, ModuleClock} {
			mid, ok := b.ModuleMidpoint(id)
			start, end := unpackBox(b.box(id).Load())
			if !ok || mid != int32((int64(start)+int64(end))/(2*int64(scale))) {
				t.Fatalf("scale %d %s ModuleMidpoint = (%d, %v) for %d..%d", scale, id, mid, ok, start, end)
			}
		}
		if b.DragAllowed(theme.BarVerticalWidth/2, (cpuStart+cpuEnd)/(2*scale)) {
			t.Fatalf("scale %d CPU cell starts a drag", scale)
		}
		if !b.DragAllowed(theme.BarVerticalWidth/2, 60) {
			t.Fatalf("scale %d empty lane does not start a drag", scale)
		}
	}
}

func TestVerticalOverflowDropsWholeCells(t *testing.T) {
	b := newVerticalBar(t, 1, theme.BarLeft)
	b.SetLayout(Layout{
		Left:  []ModuleID{ModuleCPU, ModuleMemory, ModuleDisk, ModuleAI, ModuleUpdates, ModuleVolume, ModuleBattery},
		Right: []ModuleID{ModuleClock},
	})
	drawVerticalBar(t, b, 100)

	cpuStart, cpuEnd := boxSpan(t, b, ModuleCPU)
	if cpuStart != theme.VerticalEndInset || cpuEnd != theme.VerticalEndInset+32 {
		t.Fatalf("first top cell = %d..%d, want 8..40", cpuStart, cpuEnd)
	}
	for _, id := range []ModuleID{ModuleMemory, ModuleDisk, ModuleAI, ModuleUpdates, ModuleVolume, ModuleBattery} {
		if left, right := unpackBox(b.box(id).Load()); right > left {
			t.Fatalf("%s was not dropped: %d..%d", id, left, right)
		}
	}
	clockStart, clockEnd := boxSpan(t, b, ModuleClock)
	if clockStart != 60 || clockEnd != 92 {
		t.Fatalf("reserved bottom lane = %d..%d, want 60..92", clockStart, clockEnd)
	}
	if cpuEnd >= clockStart {
		t.Fatal("top lane overlaps the reserved bottom lane")
	}
	if !b.DragAllowed(theme.BarVerticalWidth/2, 50) {
		t.Fatal("the dropped middle region does not drag")
	}
}

func TestVerticalWorkspaceColumnHitTesting(t *testing.T) {
	workspaces := []niri.Workspace{
		{ID: 11, Idx: 1, IsActive: true},
		{ID: 12, Idx: 2},
		{ID: 13, Idx: 3},
	}
	for _, scale := range []int32{1, 2} {
		b := &Bar{scale: scale}
		b.storePlacement(theme.BarPlacement{Position: theme.BarLeft})
		logicalTop := int32(10)
		top := logicalTop * scale
		b.storeWorkspaceColumn(top, workspaces, scale)
		pitch := theme.VerticalWorkspacePitch
		tests := []struct {
			name string
			x, y int32
			want uint64
			ok   bool
		}{
			{"above column", theme.BarVerticalWidth / 2, logicalTop - 1, 0, false},
			{"first cell start", theme.BarVerticalWidth / 2, logicalTop, 11, true},
			{"first cell end", theme.BarVerticalWidth / 2, logicalTop + pitch - 1, 11, true},
			{"second cell start", theme.BarVerticalWidth / 2, logicalTop + pitch, 12, true},
			{"third cell start", theme.BarVerticalWidth / 2, logicalTop + 2*pitch, 13, true},
			{"third cell end", theme.BarVerticalWidth / 2, logicalTop + 3*pitch - 1, 13, true},
			{"after the column", theme.BarVerticalWidth / 2, logicalTop + 3*pitch, 0, false},
			{"outside the cross axis", theme.BarVerticalWidth, logicalTop + 1, 0, false},
		}
		for _, test := range tests {
			t.Run(test.name, func(t *testing.T) {
				workspace, ok := b.WorkspaceAt(test.x, test.y)
				if ok != test.ok || workspace.ID != test.want {
					t.Fatalf("scale %d WorkspaceAt(%d, %d) = (%d, %v), want (%d, %v)",
						scale, test.x, test.y, workspace.ID, ok, test.want, test.ok)
				}
			})
		}
	}
}

func TestVerticalWorkspaceColumnStartsADragOnlyOutsideCells(t *testing.T) {
	b := &Bar{scale: 1}
	b.storePlacement(theme.BarPlacement{Position: theme.BarLeft})
	b.storeWorkspaceColumn(10, []niri.Workspace{{ID: 1, Idx: 1}, {ID: 2, Idx: 2}}, 1)
	b.box(ModuleWorkspaces).Store(packBox(10, 42))
	if b.DragAllowed(18, 20) {
		t.Fatal("a vertical workspace cell starts a drag")
	}
	if !b.DragAllowed(18, 50) {
		t.Fatal("the gap after the column does not drag")
	}
}

func TestVerticalTrayHitBoxesUseThePrimaryAxis(t *testing.T) {
	b := newVerticalBar(t, 1, theme.BarRight)
	b.tray = &fakeTray{entries: trayEntries(3)}
	b.SetLayout(Layout{Right: []ModuleID{ModuleTray, ModuleClock}})
	drawVerticalBar(t, b, 400)

	// Bottom lane: tray 52 px, an 8 px gap, clock 32 px, then the 8 px inset.
	if start, end := unpackBox(b.trayGroupBox.Load()); start != 300 || end != 352 {
		t.Fatalf("tray group = %d..%d, want 300..352", start, end)
	}
	hits := b.trayHits.Load()
	if hits == nil || len(*hits) != 3 {
		t.Fatalf("tray hits = %v, want three icons", hits)
	}
	for index, hit := range *hits {
		wantStart := int32(304 + index*16)
		if hit.Left != wantStart || hit.Right != wantStart+12 {
			t.Fatalf("icon %d = [%d, %d), want [%d, %d)", index, hit.Left, hit.Right, wantStart, wantStart+12)
		}
	}
	if item, ok := b.TrayItemAt(theme.BarVerticalWidth/2, 304); !ok || item.Service != "item" {
		t.Fatalf("TrayItemAt = (%+v, %v)", item, ok)
	}
	if _, ok := b.TrayItemAt(theme.BarVerticalWidth, 304); ok {
		t.Fatal("TrayItemAt matched outside the cross axis")
	}
	if !b.TrayContains(theme.BarVerticalWidth/2, 318) {
		t.Fatal("the vertical tray gap is outside the group")
	}
	if b.DragAllowed(theme.BarVerticalWidth/2, 310) {
		t.Fatal("a vertical tray icon starts a drag")
	}
	if !b.DragAllowed(theme.BarVerticalWidth/2, 356) {
		t.Fatal("the gap between tray and clock does not drag")
	}
	mid, ok := b.TrayIconMidpoint(0)
	if !ok || mid != 310 {
		t.Fatalf("TrayIconMidpoint(0) = (%d, %v), want (310, true)", mid, ok)
	}
	if _, ok := b.TrayIconMidpoint(3); ok {
		t.Fatal("TrayIconMidpoint reported an undrawn icon")
	}
}

func TestVerticalDrawerTrayHitBoxesFollowTheExpansion(t *testing.T) {
	b := newVerticalBar(t, 1, theme.BarLeft)
	b.tray = &fakeTray{entries: solidTrayEntries(2)}
	b.SetLayout(Layout{Right: []ModuleID{ModuleTray}})
	b.SetTrayDrawer(true)
	b.SetTrayHovered(true)
	drawVerticalBar(t, b, 200)

	hits := b.trayHits.Load()
	if hits == nil || len(*hits) != 2 {
		t.Fatalf("expanded drawer hits = %v, want two", hits)
	}
	for index := 1; index < len(*hits); index++ {
		if (*hits)[index].Left != (*hits)[index-1].Right+theme.TrayIconGap {
			t.Fatalf("drawer icons do not keep the 4 px gap: %+v", *hits)
		}
	}
	if mid, ok := b.TrayIconMidpoint(1); !ok || mid <= 0 {
		t.Fatalf("second drawer icon midpoint = (%d, %v)", mid, ok)
	}
}

func TestSideEdgeForSnapsLeftRightOnly(t *testing.T) {
	left := theme.BarPlacement{Position: theme.BarLeft}
	right := theme.BarPlacement{Position: theme.BarRight}
	tests := []struct {
		name       string
		surfaceX   int32
		placement  theme.BarPlacement
		outputSize int32
		want       theme.BarPosition
	}{
		{"left bar at home", 0, left, 1920, theme.BarLeft},
		{"left bar just before the middle", 959, left, 1920, theme.BarLeft},
		{"left bar exactly at the middle", 960, left, 1920, theme.BarRight},
		{"left bar with margin before the middle", 929, theme.BarPlacement{Position: theme.BarLeft, Margin: 30}, 1920, theme.BarLeft},
		{"left bar with margin at the middle", 930, theme.BarPlacement{Position: theme.BarLeft, Margin: 30}, 1920, theme.BarRight},
		{"right bar at home", 0, right, 1920, theme.BarRight},
		{"right bar just before the middle", -925, right, 1920, theme.BarLeft},
		{"right bar exactly at the middle", -924, right, 1920, theme.BarRight},
		{"right bar with margin", -925, theme.BarPlacement{Position: theme.BarRight, Margin: 30}, 1920, theme.BarLeft},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := sideEdgeFor(test.surfaceX, test.placement, test.outputSize)
			if got != test.want {
				t.Fatalf("sideEdgeFor(%d) = %v, want %v", test.surfaceX, got, test.want)
			}
			if got != theme.BarLeft && got != theme.BarRight {
				t.Fatalf("sideEdgeFor returned the horizontal edge %v", got)
			}
		})
	}
}

func TestSetPlacementClearsOldOrientationHitBoxes(t *testing.T) {
	b := &Bar{scale: 1}
	b.storePlacement(theme.BarPlacement{Position: theme.BarTop})
	b.box(ModuleCPU).Store(packBox(100, 200))
	b.moduleBox.Store(packBox(100, 400))
	b.trayGroupBox.Store(packBox(300, 500))
	hits := []tray.Hit{{Left: 300, Right: 312}}
	b.trayHits.Store(&hits)
	b.storeWorkspaceRow(100, []niri.Workspace{{ID: 1, Idx: 1}}, 1)

	b.SetPlacement(theme.BarPlacement{Position: theme.BarLeft, Height: theme.BarHeight})
	if !b.Placement().Position.Vertical() {
		t.Fatal("placement did not turn vertical")
	}
	if got := b.Placement().Thickness(); got != theme.BarVerticalWidth {
		t.Fatalf("vertical thickness = %d, want %d", got, theme.BarVerticalWidth)
	}
	for id := ModuleID(0); id < NumModules; id++ {
		if left, right := unpackBox(b.box(id).Load()); right > left {
			t.Fatalf("%s kept its stale box %d..%d", id, left, right)
		}
	}
	if b.moduleBox.Load() != 0 || b.trayGroupBox.Load() != 0 {
		t.Fatal("stale group boxes survived the placement change")
	}
	if b.trayHits.Load() != nil {
		t.Fatal("stale tray hits survived the placement change")
	}
	if b.workspaceRow.Load() != nil {
		t.Fatal("stale workspace run survived the placement change")
	}
}

func TestHorizontalBoxesAndMidpointAreUnchanged(t *testing.T) {
	b := &Bar{scale: 1}
	b.storePlacement(theme.BarPlacement{Position: theme.BarBottom})
	b.box(ModuleCPU).Store(packBox(1000, 1080))
	if !b.CPUContains(1000, 10) || !b.CPUContains(1079, 27) {
		t.Fatal("horizontal CPU box no longer contains its span")
	}
	if b.CPUContains(1000, 28) || b.CPUContains(999, 10) {
		t.Fatal("horizontal CPU box contains a point outside it")
	}
	mid, ok := b.ModuleMidpoint(ModuleCPU)
	if !ok || mid != 1040 {
		t.Fatalf("horizontal ModuleMidpoint = (%d, %v), want (1040, true)", mid, ok)
	}
	if b.DragAllowed(1040, 10) {
		t.Fatal("the horizontal CPU box starts a drag")
	}
}

func TestModuleMidpointRequiresADrawnBox(t *testing.T) {
	b := &Bar{scale: 2}
	if _, ok := b.ModuleMidpoint(ModuleCPU); ok {
		t.Fatal("an empty box reported a midpoint")
	}
	if _, ok := b.ModuleMidpoint(ModuleTray); ok {
		t.Fatal("an empty tray reported a midpoint")
	}
	b.box(ModuleCPU).Store(packBox(120, 200))
	mid, ok := b.ModuleMidpoint(ModuleCPU)
	if !ok || mid != 80 {
		t.Fatalf("scaled midpoint = (%d, %v), want (80, true)", mid, ok)
	}
	b.trayGroupBox.Store(packBox(600, 700))
	trayMid, ok := b.ModuleMidpoint(ModuleTray)
	if !ok || trayMid != 325 {
		t.Fatalf("tray midpoint = (%d, %v), want (325, true)", trayMid, ok)
	}
}

func TestSetPlacementConcurrentWithHitTesting(t *testing.T) {
	b := newVerticalBar(t, 1, theme.BarLeft)
	b.box(ModuleCPU).Store(packBox(40, 80))
	b.trayGroupBox.Store(packBox(100, 140))
	hits := []tray.Hit{{Left: 100, Right: 120}}
	b.trayHits.Store(&hits)

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		positions := []theme.BarPosition{theme.BarBottom, theme.BarLeft, theme.BarTop, theme.BarRight}
		for i := 0; i < 200; i++ {
			b.SetPlacement(theme.BarPlacement{Position: positions[i%len(positions)]})
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			_ = b.CPUContains(10, 60)
			_ = b.TrayContains(10, 110)
			_, _ = b.TrayIconHitAt(10, 110)
			_ = b.Placement()
		}
	}()
	wg.Wait()
}

func TestSetLayoutClearsDisabledModuleMidpoints(t *testing.T) {
	b := newVerticalBar(t, 1, theme.BarLeft)
	b.box(ModuleCPU).Store(packBox(100, 140))
	b.box(ModuleClock).Store(packBox(200, 240))
	b.trayGroupBox.Store(packBox(300, 340))
	hits := []tray.Hit{{Left: 300, Right: 320}}
	b.trayHits.Store(&hits)

	b.SetLayout(Layout{Right: []ModuleID{ModuleClock}})
	if _, ok := b.ModuleMidpoint(ModuleCPU); ok {
		t.Fatal("disabled CPU kept stale midpoint after SetLayout")
	}
	if _, ok := b.ModuleMidpoint(ModuleTray); ok {
		t.Fatal("disabled Tray kept stale midpoint after SetLayout")
	}
	if _, ok := b.TrayIconMidpoint(0); ok {
		t.Fatal("disabled Tray kept stale icon hits after SetLayout")
	}
	if mid, ok := b.ModuleMidpoint(ModuleClock); !ok || mid != 220 {
		t.Fatalf("enabled Clock midpoint = (%d, %v), want (220, true)", mid, ok)
	}
}
