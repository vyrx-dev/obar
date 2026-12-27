package bar

import (
	"image"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/niri"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/tray"
)

type fakeTray struct {
	entries []tray.Entry
}

func (f *fakeTray) VisibleCount() int { return len(f.entries) }

func (f *fakeTray) Entries(int32) []tray.Entry { return f.entries }

func trayEntries(count int) []tray.Entry {
	entries := make([]tray.Entry, 0, count)
	for i := 0; i < count; i++ {
		entries = append(entries, tray.Entry{Target: tray.Target{
			Service: "item", Path: "/StatusNotifierItem",
		}})
	}
	return entries
}

// solidTrayEntries draws opaque 12 px icons, so the test can measure the real
// ink edge of the last icon instead of its hit box.
func solidTrayEntries(count int) []tray.Entry {
	icon := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	for i := range icon.Pix {
		icon.Pix[i] = 0xff
	}
	entries := make([]tray.Entry, 0, count)
	for i := 0; i < count; i++ {
		entries = append(entries, tray.Entry{
			Icon:   icon,
			Target: tray.Target{Service: "item", Path: "/StatusNotifierItem"},
		})
	}
	return entries
}

func newTrayBar(t *testing.T, entries []tray.Entry) *Bar {
	t.Helper()
	b := &Bar{
		scale: 1,
		faces: barTestFaces(t),
		niri:  &niri.Client{},
		tray:  &fakeTray{entries: entries},
	}
	b.SetLayout(fullLayout())
	return b
}

func TestTraySourceFromNilClientIsNilInterface(t *testing.T) {
	if source := traySourceFrom(nil); source != nil {
		t.Fatalf("nil tray client produced %#v, want a nil interface", source)
	}
	client := new(tray.Client)
	if source := traySourceFrom(client); source != client {
		t.Fatalf("tray client source = %#v, want the client", source)
	}
}

func TestNilTrayBackendIsDisabledWithoutRepaintOrHits(t *testing.T) {
	b := newLayoutBar(t)
	repaints := 0
	b.invalidateFn = func() { repaints++ }
	b.SetBackends(Backends{Tray: nil})
	if repaints != 0 {
		t.Fatalf("nil tray backend repainted %d times", repaints)
	}
	if b.tray != nil {
		t.Fatalf("nil tray backend stored as %T", b.tray)
	}
	drawTrayBar(t, b)
	if hits := b.trayHits.Load(); hits != nil && len(*hits) != 0 {
		t.Fatalf("disabled tray had hits: %+v", *hits)
	}
	if b.trayGroupBox.Load() != 0 || b.TrayContains(1900, 14) {
		t.Fatal("disabled tray kept a hit region")
	}
}

func TestTrayHitsClearOnRepaintAndReattach(t *testing.T) {
	b := newTrayBar(t, trayEntries(2))
	drawTrayBar(t, b)
	hits := b.trayHits.Load()
	if hits == nil || len(*hits) != 2 {
		t.Fatalf("initial tray hits = %v, want two icons", hits)
	}
	oldHit := (*hits)[0]
	oldX := (oldHit.Left + oldHit.Right) / (2 * b.scale)
	if _, ok := b.TrayItemAt(oldX, 14); !ok {
		t.Fatal("initial tray item has no hit target")
	}

	// Detaching the backend repaints away the old icon hits.
	repaints := 0
	b.invalidateFn = func() { repaints++ }
	b.SetBackends(Backends{})
	if repaints != 1 || b.tray != nil {
		t.Fatalf("detach = repaints %d, tray %#v; want one repaint and nil", repaints, b.tray)
	}
	drawTrayBar(t, b)
	if hits := b.trayHits.Load(); hits != nil && len(*hits) != 0 {
		t.Fatalf("detached tray kept hits: %+v", *hits)
	}
	if b.trayGroupBox.Load() != 0 {
		t.Fatalf("detached tray group box = %#x, want 0", b.trayGroupBox.Load())
	}

	// Reattaching a fake renderer source refreshes the frame without reviving
	// stale hits or panicking on a typed nil backend.
	reattached := &fakeTray{entries: trayEntries(1)}
	reattached.entries[0].Target.Service = "fresh"
	b.backendMu.Lock()
	b.tray = reattached
	b.backendMu.Unlock()
	drawTrayBar(t, b)
	hits = b.trayHits.Load()
	if hits == nil || len(*hits) != 1 || (*hits)[0].Target.Service != "fresh" {
		t.Fatalf("reattached tray hits = %v, want one fresh icon", hits)
	}
	hit := (*hits)[0]
	x := (hit.Left + hit.Right) / (2 * b.scale)
	target, ok := b.TrayItemAt(x, 14)
	if !ok || target.Service != "fresh" {
		t.Fatalf("reattached tray target = (%+v, %v), want fresh", target, ok)
	}
	if _, ok := b.TrayItemAt(oldX, 14); ok && oldX != x {
		t.Fatal("reattached tray kept the stale hit position")
	}
}

func drawTrayBar(t *testing.T, b *Bar) *render.Canvas {
	t.Helper()
	width := int32(1920)
	height := int32(theme.BarHeight)
	canvas := &render.Canvas{Pix: make([]byte, width*height*4), W: width, H: height, Stride: width * 4}
	b.draw(canvas.Pix, width, height, canvas.Stride, 1)
	return canvas
}

// finishTray draws once to start a new tray segment, backdates its start past
// any drawer duration, then draws the settled frame.
func finishTray(t *testing.T, b *Bar) *render.Canvas {
	t.Helper()
	drawTrayBar(t, b)
	b.trayTransition.started = b.trayTransition.started.Add(-time.Second)
	return drawTrayBar(t, b)
}

func inkInRegion(canvas *render.Canvas, x0, x1 int32) bool {
	if x0 < 0 {
		x0 = 0
	}
	if x1 > canvas.W {
		x1 = canvas.W
	}
	for y := int32(0); y < canvas.H; y++ {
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

func nixInkLeft(b *Bar) int32 {
	left, _ := unpackBox(b.box(ModuleUpdates).Load())
	return left + 6*b.scale
}

// trayRightEdge is where the group must end so its own 4 px inner padding
// leaves the standard ink-to-ink module gap to nix.
func trayRightEdge(b *Bar) int32 {
	return nixInkLeft(b) - (theme.ModuleTextGap-theme.TrayPadding)*b.scale
}

func TestTrayHitBoxesNeverStartADrag(t *testing.T) {
	b := &Bar{scale: 1}
	hits := []tray.Hit{
		{Left: 1900, Right: 1912, Target: tray.Target{Service: "item", Path: "/StatusNotifierItem"}},
	}
	b.trayHits.Store(&hits)
	// The right chain is a no-drag area even without the explicit tray box.
	b.moduleBox.Store(packBox(1800, 1920))

	target, ok := b.TrayItemAt(1905, 14)
	if !ok || target.Service != "item" {
		t.Fatalf("TrayItemAt = (%+v, %v)", target, ok)
	}
	if !b.TrayContains(1905, 14) {
		t.Fatal("TrayContains missed the icon")
	}
	if b.DragAllowed(1905, 14) {
		t.Fatal("a tray icon starts a bar drag")
	}
	if _, ok := b.TrayItemAt(1890, 14); ok {
		t.Fatal("TrayItemAt hit the gap between icons")
	}
}

func TestTrayGroupCoversGapsButItemsStayPerIcon(t *testing.T) {
	b := &Bar{scale: 1}
	hits := []tray.Hit{
		{Left: 1880, Right: 1892, Target: tray.Target{Service: "first", Path: "/StatusNotifierItem"}},
		{Left: 1896, Right: 1908, Target: tray.Target{Service: "second", Path: "/StatusNotifierItem"}},
	}
	b.trayHits.Store(&hits)
	b.trayGroupBox.Store(packBox(1876, 1912))

	if !b.TrayContains(1893, 14) {
		t.Fatal("the gap between icons is outside the tray group")
	}
	if _, ok := b.TrayItemAt(1893, 14); ok {
		t.Fatal("the gap between icons carried an item")
	}
	if !b.TrayContains(1910, 14) {
		t.Fatal("the group padding is outside the tray group")
	}
	if b.TrayContains(1875, 14) {
		t.Fatal("a point left of the group was inside it")
	}
	if b.DragAllowed(1893, 14) {
		t.Fatal("a tray gap starts a bar drag")
	}
}

func TestNormalTrayDrawsIconsOnlyBeforeNix(t *testing.T) {
	b := newTrayBar(t, trayEntries(2))
	canvas := drawTrayBar(t, b)

	left, right := unpackBox(b.trayGroupBox.Load())
	if want := trayRightEdge(b); right != want {
		t.Fatalf("tray group right = %d, want %d", right, want)
	}
	if want := right - (4*2 + 12*2 + 4); left != want {
		t.Fatalf("tray group left = %d, want %d", left, want)
	}
	hits := b.trayHits.Load()
	if hits == nil || len(*hits) != 2 {
		t.Fatalf("normal tray hits = %v, want two icons", hits)
	}
	if gap := nixInkLeft(b) - (*hits)[1].Right; gap != theme.ModuleTextGap*b.scale {
		t.Fatalf("last icon ink to nix ink = %d, want %d", gap, theme.ModuleTextGap*b.scale)
	}
	if _, ok := b.TrayItemAt(left+4, 14); !ok {
		t.Fatal("the first icon has no hit box")
	}
	// The fake entries draw no pixels, so ink in the chevron slot would be a
	// chevron. The nix glyph's bearing sits just past the group's right edge.
	if inkInRegion(canvas, right-16, right-4) {
		t.Fatal("normal mode drew a chevron")
	}
	clockLeft, clockRight := unpackBox(b.box(ModuleClock).Load())
	if clockRight != 1920 || clockLeft <= right {
		t.Fatalf("clock = %d..%d, want it rightmost of the tray", clockLeft, clockRight)
	}
}

func inkMaxX(canvas *render.Canvas, x0, x1 int32) (int32, bool) {
	if x0 < 0 {
		x0 = 0
	}
	if x1 > canvas.W {
		x1 = canvas.W
	}
	found := false
	var maxX int32
	for y := int32(0); y < canvas.H; y++ {
		for x := x0; x < x1; x++ {
			offset := int(y)*int(canvas.Stride) + int(x)*4
			b, g, r := canvas.Pix[offset], canvas.Pix[offset+1], canvas.Pix[offset+2]
			if r == theme.BarBackground.R && g == theme.BarBackground.G && b == theme.BarBackground.B {
				continue
			}
			if !found || x > maxX {
				maxX, found = x, true
			}
		}
	}
	return maxX, found
}

func inkMinX(canvas *render.Canvas, x0, x1 int32) (int32, bool) {
	if x0 < 0 {
		x0 = 0
	}
	if x1 > canvas.W {
		x1 = canvas.W
	}
	found := false
	var minX int32
	for y := int32(0); y < canvas.H; y++ {
		for x := x0; x < x1; x++ {
			offset := int(y)*int(canvas.Stride) + int(x)*4
			b, g, r := canvas.Pix[offset], canvas.Pix[offset+1], canvas.Pix[offset+2]
			if r == theme.BarBackground.R && g == theme.BarBackground.G && b == theme.BarBackground.B {
				continue
			}
			if !found || x < minX {
				minX, found = x, true
			}
		}
	}
	return minX, found
}

func TestDrawerTrayCollapsedShowsOnlyTheChevron(t *testing.T) {
	b := newTrayBar(t, solidTrayEntries(2))
	b.SetTrayDrawer(true)
	canvas := drawTrayBar(t, b)

	left, right := unpackBox(b.trayGroupBox.Load())
	if want := trayRightEdge(b); right != want {
		t.Fatalf("drawer group right = %d, want %d", right, want)
	}
	if left != right-20 {
		t.Fatalf("drawer group left = %d, want one 20 px slot", left)
	}
	if hits := b.trayHits.Load(); hits != nil && len(*hits) != 0 {
		t.Fatalf("collapsed drawer exposed hits: %+v", *hits)
	}

	chevronInkRight, ok := inkMaxX(canvas, left, right)
	if !ok {
		t.Fatal("drawer drew no chevron ink")
	}
	drawerGap := nixInkLeft(b) - (chevronInkRight + 1)

	normal := newTrayBar(t, solidTrayEntries(2))
	normalCanvas := drawTrayBar(t, normal)
	normalLeft, normalRight := unpackBox(normal.trayGroupBox.Load())
	lastIconInkRight, ok := inkMaxX(normalCanvas, normalLeft, normalRight)
	if !ok {
		t.Fatal("normal row drew no icon ink")
	}
	normalGap := nixInkLeft(normal) - (lastIconInkRight + 1)
	if drawerGap != normalGap || drawerGap != theme.ModuleTextGap*b.scale {
		t.Fatalf("chevron ink gap = %d, last-icon ink gap = %d, want %d", drawerGap, normalGap, theme.ModuleTextGap)
	}
}

func TestDrawerTrayHoverExpandsToIcons(t *testing.T) {
	b := newTrayBar(t, solidTrayEntries(2))
	b.SetTrayDrawer(true)
	canvas := drawTrayBar(t, b)
	collapsedLeft, collapsedRight := unpackBox(b.trayGroupBox.Load())
	collapsedChevronLeft, ok := inkMinX(canvas, collapsedLeft, collapsedRight)
	if !ok {
		t.Fatal("collapsed drawer drew no chevron")
	}
	collapsedChevronRight, ok := inkMaxX(canvas, collapsedLeft, collapsedRight)
	if !ok {
		t.Fatal("collapsed drawer drew no chevron")
	}

	b.SetTrayHovered(true)
	canvas = finishTray(t, b)
	left, right := unpackBox(b.trayGroupBox.Load())
	if right != collapsedRight {
		t.Fatalf("expand moved the group right edge: %d -> %d", collapsedRight, right)
	}
	if left >= collapsedLeft {
		t.Fatalf("expand did not grow the group leftwards: %d -> %d", collapsedLeft, left)
	}
	hits := b.trayHits.Load()
	if hits == nil || len(*hits) != 2 {
		t.Fatalf("expanded drawer hits = %v, want two icons", hits)
	}
	padding := theme.TrayPadding * b.scale
	gap := theme.TrayIconGap * b.scale
	iconSize := theme.TrayIconSize * b.scale
	wantIconsLeft := right - padding - (2*iconSize + gap)
	if (*hits)[0].Left != wantIconsLeft {
		t.Fatalf("first icon left = %d, want right-anchored %d", (*hits)[0].Left, wantIconsLeft)
	}
	if (*hits)[1].Left-(*hits)[0].Right != gap {
		t.Fatalf("icon gap = %d, want %d", (*hits)[1].Left-(*hits)[0].Right, gap)
	}
	last := (*hits)[1]
	if last.Right != right-padding {
		t.Fatalf("last icon right = %d, want groupRight-padding %d", last.Right, right-padding)
	}
	chevronLeft, ok := inkMinX(canvas, left, (*hits)[0].Left)
	if !ok {
		t.Fatal("expanded drawer drew no chevron")
	}
	if chevronLeft != left+padding {
		t.Fatalf("expanded chevron ink left = %d, want groupLeft+padding %d", chevronLeft, left+padding)
	}
	chevronRight, ok := inkMaxX(canvas, left, (*hits)[0].Left)
	if !ok {
		t.Fatal("expanded drawer drew no chevron")
	}
	if chevronRight+1+gap != (*hits)[0].Left {
		t.Fatalf("chevron ink right = %d, first icon left = %d, want a %d px gap", chevronRight+1, (*hits)[0].Left, gap)
	}
	if chevronLeft >= collapsedChevronLeft || chevronRight >= collapsedChevronRight {
		t.Fatalf("chevron did not travel left: collapsed %d..%d, expanded %d..%d",
			collapsedChevronLeft, collapsedChevronRight+1, chevronLeft, chevronRight+1)
	}
	if _, ok := inkMinX(canvas, chevronRight+1, (*hits)[0].Left); ok {
		t.Fatal("ink leaked into the chevron-to-icon gap")
	}
	if inkInRegion(canvas, last.Right, right) {
		t.Fatal("icons bled into the right group padding")
	}
	if gapToNix := nixInkLeft(b) - last.Right; gapToNix != theme.ModuleTextGap*b.scale {
		t.Fatalf("last icon ink to nix ink = %d, want %d", gapToNix, theme.ModuleTextGap*b.scale)
	}
}

func TestDrawerHoldOpenShowsIcons(t *testing.T) {
	entries := solidTrayEntries(1)
	b := newTrayBar(t, entries)
	b.SetTrayDrawer(true)
	b.SetTrayHoldOpen(true)
	drawTrayBar(t, b)
	hits := b.trayHits.Load()
	if hits == nil || len(*hits) != 1 {
		t.Fatalf("holdOpen hits = %v, want one icon", hits)
	}
	full := modules.TrayWidth(b.faces, entries, 1, true, true)
	left, right := unpackBox(b.trayGroupBox.Load())
	if right-left != full || b.trayAnimating.Load() {
		t.Fatalf("holdOpen group = %d..%d (width %d, want %d), animating %v", left, right, right-left, full, b.trayAnimating.Load())
	}
}

func TestTrayHoverRepaintsOnlyOnChange(t *testing.T) {
	b := &Bar{scale: 1}
	repaints := 0
	b.invalidateFn = func() { repaints++ }

	// Normal mode records the pointer-inside state without repainting.
	b.SetTrayHovered(true)
	if repaints != 0 || !b.trayHovered.Load() {
		t.Fatalf("normal hover = repaints %d, hovered %v", repaints, b.trayHovered.Load())
	}

	// Entering drawer collapses every output, including this hovered one.
	b.SetTrayDrawer(true)
	if repaints != 1 || b.trayHovered.Load() {
		t.Fatalf("entering drawer = repaints %d, hovered %v; want 1 and collapsed", repaints, b.trayHovered.Load())
	}
	b.SetTrayHovered(true)
	if repaints != 2 {
		t.Fatalf("hover after the mode switch repaints = %d, want 2", repaints)
	}
	b.SetTrayHovered(true)
	if repaints != 2 {
		t.Fatalf("repeated hover repaints = %d, want 2", repaints)
	}
	b.SetTrayHovered(false)
	if repaints != 3 {
		t.Fatalf("leave repaints = %d, want 3", repaints)
	}
}

func TestTrayHoverRegionCoversChevronAndIcons(t *testing.T) {
	b := newTrayBar(t, trayEntries(2))
	b.SetTrayDrawer(true)
	drawTrayBar(t, b)
	collapsedLeft, right := unpackBox(b.trayGroupBox.Load())
	if !b.TrayContains(right-1, 14) || b.TrayContains(collapsedLeft-1, 14) {
		t.Fatal("collapsed hover region is not the chevron slot")
	}

	b.SetTrayHovered(true)
	finishTray(t, b)
	left, _ := unpackBox(b.trayGroupBox.Load())
	if left >= collapsedLeft {
		t.Fatalf("expanded hover region did not grow: %d -> %d", collapsedLeft, left)
	}
	if !b.TrayContains(left+1, 14) || b.TrayContains(left-1, 14) {
		t.Fatal("expanded hover region does not cover chevron and icons")
	}
}

func TestNormalTrayHoverIsStoredWithoutRepainting(t *testing.T) {
	b := &Bar{scale: 1}
	repaints := 0
	b.invalidateFn = func() { repaints++ }
	b.SetTrayHovered(true)
	if !b.trayHovered.Load() || repaints != 0 {
		t.Fatalf("normal hover = hovered %v repaints %d", b.trayHovered.Load(), repaints)
	}
	b.SetTrayHoldOpen(true)
	if repaints != 1 {
		t.Fatalf("holdOpen repaints = %d, want 1", repaints)
	}
}

func TestModeSwitchCollapsesAStoredHoverUntilThePointerMoves(t *testing.T) {
	b := newTrayBar(t, trayEntries(2))
	b.SetTrayHovered(true) // enter the slot while still in normal mode
	if !b.trayHovered.Load() {
		t.Fatal("normal mode dropped the pointer-inside state")
	}
	b.SetTrayDrawer(true)
	if b.trayHovered.Load() {
		t.Fatal("entering drawer kept the stale hover and would open asymmetrically")
	}
	canvas := drawTrayBar(t, b)
	hits := b.trayHits.Load()
	if hits != nil && len(*hits) != 0 {
		t.Fatalf("drawer after the mode switch hits = %v, want a collapsed chevron", hits)
	}
	left, right := unpackBox(b.trayGroupBox.Load())
	if left != right-20 {
		t.Fatalf("drawer was not collapsed after the switch: group %d..%d", left, right)
	}
	if !inkInRegion(canvas, left, right) {
		t.Fatal("collapsed drawer drew no chevron")
	}

	// A fresh motion over the tray expands it again.
	b.SetTrayHovered(true)
	finishTray(t, b)
	hits = b.trayHits.Load()
	if hits == nil || len(*hits) != 2 {
		t.Fatalf("drawer after a fresh hover hits = %v, want two icons", hits)
	}
}

// TestSetTrayDrawerCollapsesEveryOutputSymmetrically pins the multi-monitor
// fix: one hovered bar and one idle bar must both end collapsed on the same
// mode switch, then both return to the normal row on the next switch.
func TestSetTrayDrawerCollapsesEveryOutputSymmetrically(t *testing.T) {
	hovered := &Bar{scale: 1}
	idle := &Bar{scale: 1}
	hoveredRepaints, idleRepaints := 0, 0
	hovered.invalidateFn = func() { hoveredRepaints++ }
	idle.invalidateFn = func() { idleRepaints++ }

	// The pointer stays inside the first monitor's tray while the second bar
	// never saw it.
	hovered.SetTrayHovered(true)
	hovered.SetTrayHoldOpen(true)
	for _, b := range []*Bar{hovered, idle} {
		b.SetTrayDrawer(true)
	}
	if hovered.trayHovered.Load() || hovered.trayHoldOpen.Load() {
		t.Fatalf("first bar kept drawer state: hovered %v hold %v", hovered.trayHovered.Load(), hovered.trayHoldOpen.Load())
	}
	if idle.trayHovered.Load() || idle.trayHoldOpen.Load() {
		t.Fatalf("second bar kept drawer state: hovered %v hold %v", idle.trayHovered.Load(), idle.trayHoldOpen.Load())
	}
	if !hovered.trayDrawer.Load() || !idle.trayDrawer.Load() {
		t.Fatal("the mode switch did not reach every output")
	}
	if hoveredRepaints != 2 || idleRepaints != 1 {
		t.Fatalf("repaints = %d/%d, want the hover change plus one mode switch on the first and one on the second", hoveredRepaints, idleRepaints)
	}

	// Both bars are now in drawer mode and collapsed.
	for i, b := range []*Bar{hovered, idle} {
		if !b.trayDrawer.Load() || b.trayHovered.Load() || b.trayHoldOpen.Load() {
			t.Fatalf("bar %d stayed expanded after the switch", i)
		}
	}

	// Leaving drawer clears the hold-open flag too and repaints both bars.
	hovered.SetTrayHoldOpen(true)
	hoveredRepaints, idleRepaints = 0, 0
	for _, b := range []*Bar{hovered, idle} {
		b.SetTrayDrawer(false)
	}
	if hovered.trayHoldOpen.Load() || idle.trayHoldOpen.Load() {
		t.Fatal("leaving drawer kept the hold-open flag")
	}
	if hovered.trayDrawer.Load() || idle.trayDrawer.Load() {
		t.Fatal("leaving drawer did not reach every output")
	}
	if hoveredRepaints != 1 || idleRepaints != 1 {
		t.Fatalf("leave repaints = %d/%d, want one per output", hoveredRepaints, idleRepaints)
	}
}

func TestTrayModeStateIsPerBar(t *testing.T) {
	first, second := &Bar{scale: 1}, &Bar{scale: 1}
	first.invalidateFn = func() {}
	second.invalidateFn = func() {}
	first.SetTrayDrawer(true)
	second.SetTrayDrawer(true)
	first.SetTrayHovered(true)
	if !first.trayHovered.Load() {
		t.Fatal("first bar did not record its hover")
	}
	if second.trayHovered.Load() {
		t.Fatal("hover leaked into the second bar")
	}
}

func TestEmptyTrayLeavesNoSlotInEitherMode(t *testing.T) {
	b := newTrayBar(t, nil)
	for _, drawer := range []bool{false, true} {
		b.SetTrayDrawer(drawer)
		b.SetTrayHovered(true)
		drawTrayBar(t, b)
		if box := b.trayGroupBox.Load(); box != 0 {
			t.Fatalf("drawer=%v empty tray group box = %#x, want 0", drawer, box)
		}
		hits := b.trayHits.Load()
		if hits != nil && len(*hits) != 0 {
			t.Fatalf("drawer=%v empty tray drew hits: %+v", drawer, hits)
		}
		if b.TrayContains(1900, 14) {
			t.Fatalf("drawer=%v empty tray had a hit region", drawer)
		}
	}
}

func TestSetTrayDrawerReachesEveryBar(t *testing.T) {
	bars := []*Bar{{scale: 1}, {scale: 2}}
	for _, b := range bars {
		b.SetTrayDrawer(true)
	}
	for i, b := range bars {
		if !b.trayDrawer.Load() {
			t.Fatalf("bar %d did not enter drawer mode", i)
		}
	}
}

func TestTrayHitBoxesClearWhenNoEntryIsDrawn(t *testing.T) {
	b := &Bar{scale: 1}
	hits := []tray.Hit{{
		Left: 1888, Right: 1900,
		Target: tray.Target{Service: ":1.2266", Path: "/org/ayatana/NotificationItem/spotify_client"},
	}}
	b.trayHits.Store(&hits)
	if !b.TrayContains(1894, 14) {
		t.Fatal("visible item has no hit box")
	}

	// A hidden Passive item is filtered out of Entries, and DrawTray then
	// returns no hits for it; the next draw replaces the whole list.
	empty := []tray.Hit{}
	b.trayHits.Store(&empty)
	if b.TrayContains(1894, 14) {
		t.Fatal("stale hit box after the item was hidden")
	}
	if _, ok := b.TrayItemAt(1894, 14); ok {
		t.Fatal("stale tray target after the item was hidden")
	}
}

// TestTrayIconHitAtReturnsThePressedIconBox keeps the clicked icon's physical
// right edge available to the card anchor, not just its target.
func TestTrayIconHitAtReturnsThePressedIconBox(t *testing.T) {
	b := &Bar{scale: 2}
	hits := []tray.Hit{
		{Left: 1800, Right: 1824, Target: tray.Target{Service: "first", Path: "/first"}},
		{Left: 1832, Right: 1856, Target: tray.Target{Service: "second", Path: "/second"}},
	}
	b.trayHits.Store(&hits)

	hit, ok := b.TrayIconHitAt(916, 10) // physical x 1832, the second icon's left edge
	if !ok || hit.Target.Service != "second" || hit.Right != 1856 {
		t.Fatalf("TrayIconHitAt = %+v / %v, want the second icon ending at 1856", hit, ok)
	}
	target, ok := b.TrayItemAt(916, 10)
	if !ok || target.Service != "second" {
		t.Fatalf("TrayItemAt = %+v / %v, want the same second icon", target, ok)
	}
	if _, ok := b.TrayIconHitAt(928, 10); ok {
		t.Fatal("a click in the gap between icons returned a box")
	}
	if _, ok := b.TrayIconHitAt(916, 40); ok {
		t.Fatal("a click below the bar returned a box")
	}
}

type mutableTray struct {
	entries    []tray.Entry
	entryCalls int
}

func (m *mutableTray) VisibleCount() int { return len(m.entries) }

func (m *mutableTray) Entries(int32) []tray.Entry {
	m.entryCalls++
	return m.entries
}

func TestTrayDrawerAnimatesMidWidthWithoutMovingHits(t *testing.T) {
	entries := solidTrayEntries(2)
	entries[0].Target.Service = "one"
	entries[1].Target.Service = "two"
	b := newTrayBar(t, entries)
	b.SetTrayDrawer(true)
	drawTrayBar(t, b)
	collapsed := modules.TrayWidth(b.faces, nil, 1, true, false)
	full := modules.TrayWidth(b.faces, entries, 1, true, true)
	if left, right := unpackBox(b.trayGroupBox.Load()); right-left != collapsed {
		t.Fatalf("collapsed width = %d, want %d", right-left, collapsed)
	}

	b.SetTrayHovered(true)
	drawTrayBar(t, b)
	b.trayTransition.started = b.trayTransition.started.Add(-theme.TrayDrawerOpenDuration / 2)
	drawTrayBar(t, b)
	midLeft, midRight := unpackBox(b.trayGroupBox.Load())
	midWidth := midRight - midLeft
	if midWidth <= collapsed || midWidth >= full {
		t.Fatalf("mid-open width = %d, want between %d and %d", midWidth, collapsed, full)
	}
	if !b.trayAnimating.Load() {
		t.Fatal("mid-open did not arm tray animation")
	}
	hits := b.trayHits.Load()
	if hits != nil && len(*hits) != 0 {
		t.Fatalf("mid-open exposed hits: %+v", *hits)
	}
	if _, ok := b.TrayItemAt(midLeft+theme.TrayPadding, 14); ok {
		t.Fatal("mid-open click hit a moving icon")
	}
	padding := theme.TrayPadding * b.scale
	gap := theme.TrayIconGap * b.scale
	iconSize := theme.TrayIconSize * b.scale
	iconRowWidth := int32(len(entries))*iconSize + int32(len(entries)-1)*gap
	firstIconLeft := midRight - padding - iconRowWidth
	if _, ok := b.TrayItemAt(firstIconLeft+iconSize/2, 14); ok {
		t.Fatal("mid-open click hit an un-settled anchored icon")
	}
	if !b.TrayContains(midLeft+1, 14) || b.TrayContains(midLeft-1, 14) {
		t.Fatal("mid-open hover region does not track the actual group width")
	}

	b.trayTransition.started = b.trayTransition.started.Add(-time.Second)
	drawTrayBar(t, b)
	if left, right := unpackBox(b.trayGroupBox.Load()); right-left != full {
		t.Fatalf("full-open width = %d, want %d", right-left, full)
	}
	hits = b.trayHits.Load()
	if hits == nil || len(*hits) != 2 || (*hits)[0].Target.Service != "one" || (*hits)[1].Target.Service != "two" {
		t.Fatalf("full-open hits lost identity: %v", hits)
	}
	if (*hits)[0].Left != firstIconLeft || (*hits)[1].Right != midRight-padding {
		t.Fatalf("full-open hits = %+v, want right-anchored %d..%d", hits, firstIconLeft, midRight-padding)
	}
	if _, ok := b.TrayItemAt((*hits)[0].Left+theme.TrayIconSize/2, 14); !ok {
		t.Fatal("fully expanded first item has no click target")
	}

	b.SetTrayHovered(false)
	drawTrayBar(t, b)
	b.trayTransition.started = b.trayTransition.started.Add(-theme.TrayDrawerCloseDuration / 2)
	drawTrayBar(t, b)
	closeLeft, closeRight := unpackBox(b.trayGroupBox.Load())
	closeWidth := closeRight - closeLeft
	if closeWidth <= collapsed || closeWidth >= full {
		t.Fatalf("mid-close width = %d, want between %d and %d", closeWidth, collapsed, full)
	}
	hits = b.trayHits.Load()
	if hits != nil && len(*hits) != 0 {
		t.Fatalf("mid-close exposed hits: %+v", *hits)
	}
	if _, ok := b.TrayItemAt(closeRight-padding-iconRowWidth+iconSize/2, 14); ok {
		t.Fatal("mid-close click hit an un-settled anchored icon")
	}
	b.trayTransition.started = b.trayTransition.started.Add(-time.Second)
	drawTrayBar(t, b)
	if left, right := unpackBox(b.trayGroupBox.Load()); right-left != collapsed || b.trayAnimating.Load() {
		t.Fatalf("settled close = width %d, animating %v", right-left, b.trayAnimating.Load())
	}
}

func TestTrayEntriesFetchOnlyWhileOpenOrCollapsing(t *testing.T) {
	source := &mutableTray{entries: trayEntries(2)}
	b := &Bar{scale: 1, faces: barTestFaces(t), niri: &niri.Client{}, tray: source}
	b.SetTrayDrawer(true)
	drawTrayBar(t, b)
	if source.entryCalls != 0 {
		t.Fatalf("settled collapsed drawer fetched entries %d times", source.entryCalls)
	}

	b.SetTrayHovered(true)
	drawTrayBar(t, b)
	if source.entryCalls != 1 {
		t.Fatalf("opening drawer entry calls = %d, want 1", source.entryCalls)
	}
	drawTrayBar(t, b)
	b.trayTransition.started = b.trayTransition.started.Add(-theme.TrayDrawerOpenDuration)
	drawTrayBar(t, b)
	if source.entryCalls != 3 || b.trayAnimating.Load() {
		t.Fatalf("open drawer = entries %d, animating %v", source.entryCalls, b.trayAnimating.Load())
	}

	b.SetTrayHovered(false)
	drawTrayBar(t, b)
	b.trayTransition.started = b.trayTransition.started.Add(-theme.TrayDrawerCloseDuration / 2)
	drawTrayBar(t, b)
	if source.entryCalls != 5 || !b.trayAnimating.Load() {
		t.Fatalf("collapsing drawer = entries %d, animating %v", source.entryCalls, b.trayAnimating.Load())
	}
	b.trayTransition.started = b.trayTransition.started.Add(-time.Second)
	drawTrayBar(t, b)
	if source.entryCalls != 5 || b.trayAnimating.Load() {
		t.Fatalf("settled collapse fetched entries: calls %d, animating %v", source.entryCalls, b.trayAnimating.Load())
	}

	b.SetTrayHovered(true)
	drawTrayBar(t, b)
	b.trayTransition.started = b.trayTransition.started.Add(-time.Second)
	drawTrayBar(t, b)
	calls := source.entryCalls
	source.entries = nil
	drawTrayBar(t, b)
	if source.entryCalls != calls || b.trayAnimating.Load() || b.trayGroupBox.Load() != 0 {
		t.Fatalf("removed tray = entries %d (was %d), animating %v, box %#x", source.entryCalls, calls, b.trayAnimating.Load(), b.trayGroupBox.Load())
	}
}

func TestTrayDrawerLayoutMatchesWidthInEverySection(t *testing.T) {
	entries := solidTrayEntries(2)
	layouts := map[string]Layout{
		"left":   {Left: []ModuleID{ModuleTray}, Right: []ModuleID{ModuleClock}},
		"center": {Center: []ModuleID{ModuleTray}, Right: []ModuleID{ModuleClock}},
		"right":  {Right: []ModuleID{ModuleTray}},
	}
	for name, layout := range layouts {
		b := newTrayBar(t, entries)
		b.SetLayout(layout)
		b.SetTrayDrawer(true)
		b.SetTrayHovered(true)
		drawTrayBar(t, b)
		b.trayTransition.started = b.trayTransition.started.Add(-time.Second)
		drawTrayBar(t, b)
		full := modules.TrayWidth(b.faces, entries, 1, true, true)
		left, right := unpackBox(b.trayGroupBox.Load())
		if right-left != full {
			t.Fatalf("%s tray group width = %d, want %d", name, right-left, full)
		}
		switch name {
		case "left":
			if want := theme.ModuleEdgeInset - theme.TrayPadding; left != want {
				t.Fatalf("left tray group starts at %d, want %d", left, want)
			}
		case "center":
			if want := (int32(1920) - full) / 2; left != want {
				t.Fatalf("center tray group starts at %d, want %d", left, want)
			}
		case "right":
			if want := int32(1920) - (theme.ModuleEdgeInset - theme.TrayPadding); right != want {
				t.Fatalf("right tray group ends at %d, want %d", right, want)
			}
		}
	}
}

func TestEmptyTrayLeavesNoWidthInLeftAndCenter(t *testing.T) {
	for _, layout := range []Layout{
		{Left: []ModuleID{ModuleTray, ModuleClock}},
		{Center: []ModuleID{ModuleTray}},
	} {
		b := newTrayBar(t, nil)
		b.SetLayout(layout)
		b.SetTrayDrawer(true)
		drawTrayBar(t, b)
		if b.trayGroupBox.Load() != 0 || b.trayAnimating.Load() {
			t.Fatalf("empty tray layout %+v box=%#x animating=%v", layout, b.trayGroupBox.Load(), b.trayAnimating.Load())
		}
		if hits := b.trayHits.Load(); hits != nil && len(*hits) != 0 {
			t.Fatalf("empty tray layout hits: %+v", *hits)
		}
	}
}

func TestTrayTransitionsAreIndependentPerOutput(t *testing.T) {
	first := newTrayBar(t, solidTrayEntries(2))
	second := newTrayBar(t, solidTrayEntries(2))
	first.SetTrayDrawer(true)
	second.SetTrayDrawer(true)
	drawTrayBar(t, first)
	drawTrayBar(t, second)

	first.SetTrayHovered(true)
	finishTray(t, first)
	drawTrayBar(t, second)
	firstLeft, firstRight := unpackBox(first.trayGroupBox.Load())
	secondLeft, secondRight := unpackBox(second.trayGroupBox.Load())
	if firstRight-firstLeft <= secondRight-secondLeft {
		t.Fatalf("per-output widths = %d and %d, want first expanded", firstRight-firstLeft, secondRight-secondLeft)
	}
	if first.trayAnimating.Load() || second.trayAnimating.Load() {
		t.Fatal("settled outputs kept tray animation armed")
	}
	if hits := second.trayHits.Load(); hits != nil && len(*hits) != 0 {
		t.Fatalf("second output expanded from first output's hover: %+v", *hits)
	}
}

func TestFrameStepCombinedTrayAndWorkspaceAtRest(t *testing.T) {
	b := &Bar{}
	repaints := 0
	b.invalidateFn = func() { repaints++ }
	b.frameStep()
	if repaints != 0 {
		t.Fatal("idle frameStep armed a frame")
	}
	b.trayAnimating.Store(true)
	b.frameStep()
	if repaints != 1 {
		t.Fatalf("tray animation armed %d frames, want 1", repaints)
	}
	b.workspaceAnimating.Store(true)
	b.frameStep()
	if repaints != 2 {
		t.Fatalf("combined animation armed %d frames, want one per callback", repaints)
	}
	b.hidden.Store(true)
	b.frameStep()
	if repaints != 2 {
		t.Fatalf("hidden bar armed a frame: %d", repaints)
	}
	b.hidden.Store(false)
	b.trayAnimating.Store(false)
	b.workspaceAnimating.Store(false)
	b.frameStep()
	if repaints != 2 {
		t.Fatalf("settled bar armed a frame: %d", repaints)
	}
}
