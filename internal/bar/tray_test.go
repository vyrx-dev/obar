package bar

import (
	"image"
	"testing"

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
	return &Bar{
		scale: 1,
		faces: barTestFaces(t),
		niri:  &niri.Client{},
		tray:  &fakeTray{entries: entries},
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
			if !(r == theme.BarBackground.R && g == theme.BarBackground.G && b == theme.BarBackground.B) {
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

func TestDrawerTrayHoverShowsIconsInstantly(t *testing.T) {
	b := newTrayBar(t, solidTrayEntries(2))
	b.SetTrayDrawer(true)
	canvas := drawTrayBar(t, b)
	collapsedLeft, collapsedRight := unpackBox(b.trayGroupBox.Load())
	collapsedChevronRight, ok := inkMaxX(canvas, collapsedLeft, collapsedRight)
	if !ok {
		t.Fatal("collapsed drawer drew no chevron")
	}

	b.SetTrayHovered(true)
	canvas = drawTrayBar(t, b)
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
	if want := left + theme.TrayPadding*b.scale; (*hits)[0].Left != want {
		t.Fatalf("first icon left = %d, want %d", (*hits)[0].Left, want)
	}
	last := (*hits)[1]
	chevronLeft, ok := inkMinX(canvas, last.Right, right)
	if !ok {
		t.Fatal("expanded drawer drew no chevron")
	}
	if last.Right+theme.TrayIconGap*b.scale != chevronLeft {
		t.Fatalf("last icon right = %d, chevron ink left = %d, want a %d px gap", last.Right, chevronLeft, theme.TrayIconGap)
	}
	chevronRight, ok := inkMaxX(canvas, last.Right, right)
	if !ok || chevronRight != collapsedChevronRight {
		t.Fatalf("chevron moved when expanded: %d -> %d", collapsedChevronRight, chevronRight)
	}
	if gap := nixInkLeft(b) - (chevronRight + 1); gap != theme.ModuleTextGap*b.scale {
		t.Fatalf("chevron ink to nix ink = %d, want %d", gap, theme.ModuleTextGap*b.scale)
	}
}

func TestDrawerHoldOpenShowsIcons(t *testing.T) {
	b := newTrayBar(t, trayEntries(1))
	b.SetTrayDrawer(true)
	b.SetTrayHoldOpen(true)
	drawTrayBar(t, b)
	hits := b.trayHits.Load()
	if hits == nil || len(*hits) != 1 {
		t.Fatalf("holdOpen hits = %v, want one icon", hits)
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
	drawTrayBar(t, b)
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
	drawTrayBar(t, b)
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
		if b.trayExpanded() {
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
