package island

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

type wallpaperTestRig struct {
	island        *Island
	clock         *fakeClock
	faces         *render.FaceSet
	invalidations int
	scale         int32
	width, height int32
	stride        int32
	pixels        []byte
}

func newWallpaperTestRig(t *testing.T, scale int32, activePath string) *wallpaperTestRig {
	t.Helper()
	if scale < 1 {
		scale = 1
	}
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	rig := &wallpaperTestRig{
		island: island,
		clock:  &fakeClock{now: testBase},
		faces:  testFaces(t, scale),
		scale:  scale,
		width:  WideWidth * scale,
		height: WideHeight * scale,
		stride: WideWidth * scale * 4,
	}
	rig.pixels = make([]byte, int(rig.stride*rig.height))
	island.nowFn = rig.clock.Now
	island.faces = rig.faces
	island.keyboardAttached = true
	island.outputLogicalWidth = WideWidth
	island.enabledPanels = PanelMaskAll
	island.setSizeFn = func(int32, int32) error { return nil }
	island.invalidateFn = func() { rig.invalidations++ }
	island.SetPanel(PanelWallpaper, rig.clock.now)
	rig.clock.now = rig.clock.now.Add(MorphDuration)
	island.Advance(rig.clock.now)
	demand := island.WallpaperDemand()
	items := wallpaperTestItems()
	if !island.SetWallpaperFiles(demand.Session, items, activePath, nil) {
		t.Fatal("SetWallpaperFiles rejected current session")
	}
	rig.draw()
	return rig
}

func (r *wallpaperTestRig) draw() HitRects {
	r.island.draw(r.pixels, r.width, r.height, r.stride, r.scale)
	return r.island.hits
}

func (r *wallpaperTestRig) advance(d time.Duration) {
	r.clock.now = r.clock.now.Add(d)
	r.island.Advance(r.clock.now)
}

func (r *wallpaperTestRig) key(event wl.KeyEvent) {
	r.island.onKey(event)
}

func (r *wallpaperTestRig) typeText(text string) {
	for _, ch := range text {
		r.key(wl.KeyEvent{Rune: ch})
	}
}

func (r *wallpaperTestRig) wallpaper() *wallpaperState {
	r.island.mu.Lock()
	defer r.island.mu.Unlock()
	return r.island.wallpaper
}

func TestWallpaperKeyboardSearchEditingAndEscapeSequence(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "")
	wp := rig.wallpaper()
	if wp.selectedPath() != "/pictures/alpha.png" {
		t.Fatalf("initial selection = %q", wp.selectedPath())
	}
	// Printable character activates search and appends.
	rig.typeText("a")
	if !wp.searching || wp.query != "a" {
		t.Fatalf("after typing: searching=%v query=%q", wp.searching, wp.query)
	}
	rig.island.mu.Lock()
	paused := rig.island.state.panelPaused
	rig.island.mu.Unlock()
	if !paused {
		t.Fatal("active search did not pause panel inactivity")
	}
	// UTF-8 rune append and zero-match handling.
	rig.typeText("é")
	if wp.query != "aé" || wp.selectedPath() != "" {
		t.Fatalf("unicode query=%q selected=%q", wp.query, wp.selectedPath())
	}
	// Ctrl+U clears query and retains search focus.
	rig.key(wl.KeyEvent{Ctrl: true, Rune: 'u'})
	if wp.query != "" || !wp.searching {
		t.Fatalf("Ctrl+U: query=%q searching=%v", wp.query, wp.searching)
	}
	// Backspace removes one UTF-8 rune.
	rig.typeText("é")
	rig.key(wl.KeyEvent{Key: wl.KeyBackspace})
	if wp.query != "" {
		t.Fatalf("backspace query = %q, want empty", wp.query)
	}
	// Slash while inactive activates search without inserting '/'.
	rig.key(wl.KeyEvent{Key: wl.KeyEscape}) // query empty + searching exits search
	if wp.searching {
		t.Fatal("Escape did not exit search")
	}
	rig.key(wl.KeyEvent{Rune: '/'})
	if !wp.searching || wp.query != "" {
		t.Fatalf("slash activation: searching=%v query=%q", wp.searching, wp.query)
	}
	rig.typeText("/")
	if wp.query != "/" {
		t.Fatalf("slash while searching = %q, want /", wp.query)
	}
	// Control/Alt/Logo modified characters are rejected, AltGr printable is accepted.
	rig.key(wl.KeyEvent{Rune: 'x', Ctrl: true})
	if wp.query != "/" {
		t.Fatalf("Ctrl+x mutated query to %q", wp.query)
	}
	rig.key(wl.KeyEvent{Rune: '@', Alt: true})
	if wp.query != "/" {
		t.Fatalf("Alt+@ mutated query to %q", wp.query)
	}
	// Escape clears query and exits search; next Escape closes carousel.
	rig.key(wl.KeyEvent{Key: wl.KeyEscape})
	if wp.query != "" || wp.searching || rig.island.Panel() != PanelWallpaper {
		t.Fatalf("first Escape: query=%q searching=%v panel=%v", wp.query, wp.searching, rig.island.Panel())
	}
	rig.island.mu.Lock()
	paused = rig.island.state.panelPaused
	rig.island.mu.Unlock()
	if paused {
		t.Fatal("exiting search left panel inactivity paused")
	}
	rig.key(wl.KeyEvent{Key: wl.KeyEscape})
	if rig.island.Panel() != PanelNone {
		t.Fatalf("second Escape panel = %v, want none", rig.island.Panel())
	}
	if rig.wallpaper() != nil {
		t.Fatal("closing wallpaper retained state")
	}
	if got := rig.island.KeyboardMode(); got != wl.KeyboardNone {
		t.Fatalf("keyboard mode after close = %d, want none", got)
	}
}

func TestWallpaperKeyboardNavigationPageHomeEnd(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "/pictures/charlie.png")
	wp := rig.wallpaper()
	if wp.index != 2 {
		t.Fatalf("active initial index = %d, want 2", wp.index)
	}
	rig.key(wl.KeyEvent{Key: wl.KeyRight})
	if wp.index != 3 || !wp.animation.active {
		t.Fatalf("Right = index %d active=%v", wp.index, wp.animation.active)
	}
	// Navigation during snap retargets from live offset.
	rig.advance(theme.IslandWallpaperSnapDuration / 3)
	live := wp.animation.offsetAt(rig.clock.now)
	rig.key(wl.KeyEvent{Key: wl.KeyRight})
	if wp.index != 4 || wp.animation.from <= live {
		t.Fatalf("retarget index=%d from=%v live=%v", wp.index, wp.animation.from, live)
	}
	if wp.animation.from > 2 || wp.animation.from < -2 {
		t.Fatalf("retarget from %v escaped ±2 bound", wp.animation.from)
	}
	rig.advance(theme.IslandWallpaperSnapDuration)
	if wp.animation.active {
		t.Fatal("snap did not settle")
	}
	// Single-step wrap-around.
	rig.key(wl.KeyEvent{Key: wl.KeyRight})
	if wp.index != 0 {
		t.Fatalf("Right wrap index = %d, want 0", wp.index)
	}
	rig.advance(theme.IslandWallpaperSnapDuration)
	rig.key(wl.KeyEvent{Key: wl.KeyLeft})
	if wp.index != 4 {
		t.Fatalf("Left wrap index = %d, want 4", wp.index)
	}
	// Page keys move three and snap directly.
	rig.key(wl.KeyEvent{Key: wl.KeyPageUp})
	if wp.index != 1 || wp.animation.active {
		t.Fatalf("PageUp index=%d active=%v, want 1 snap", wp.index, wp.animation.active)
	}
	rig.key(wl.KeyEvent{Key: wl.KeyPageDown})
	if wp.index != 4 || wp.animation.active {
		t.Fatalf("PageDown index=%d active=%v, want 4 snap", wp.index, wp.animation.active)
	}
	rig.key(wl.KeyEvent{Key: wl.KeyHome})
	if wp.index != 0 || wp.animation.active {
		t.Fatalf("Home index=%d active=%v", wp.index, wp.animation.active)
	}
	rig.key(wl.KeyEvent{Key: wl.KeyEnd})
	if wp.index != 4 || wp.animation.active {
		t.Fatalf("End index=%d active=%v", wp.index, wp.animation.active)
	}
}

func TestWallpaperPointerHoverCardRecenterApplyAndStaleHits(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "/pictures/charlie.png")
	hits := rig.draw()
	if !hits.HasWallpaperSearch || hits.WallpaperCards[2].Width == 0 {
		t.Fatalf("settled hits missing: %+v", hits)
	}
	// Hovering the side card sets hover state and renders an outline/caption change.
	side := hits.WallpaperCards[1]
	rig.island.onHover(side.X+side.Width/2, side.Y+side.Height/2, true)
	wp := rig.wallpaper()
	if !wp.hasHover || wp.hoverSlot != -1 {
		t.Fatalf("hover state = %v/%d, want -1", wp.hasHover, wp.hoverSlot)
	}
	before := append([]byte(nil), rig.pixels...)
	rig.draw()
	if countDifferentPixels(rig.pixels, before) == 0 {
		t.Fatal("hover did not change rendered side card")
	}
	rig.island.onHover(0, 0, false)
	if wp.hasHover {
		t.Fatal("pointer leave retained wallpaper hover")
	}
	// Clicking a side card recentres it with an eased snap.
	hits = rig.draw()
	side = hits.WallpaperCards[1]
	rig.island.onPress(side.X+side.Width/2, side.Y+side.Height/2, wl.BtnLeft, 1)
	if wp.selectedPath() != "/pictures/bravo.jpg" || wp.index != 1 || !wp.animation.active {
		t.Fatalf("side click selection=%q index=%d active=%v", wp.selectedPath(), wp.index, wp.animation.active)
	}
	// Card presses during a snap are suppressed even if using fresh hits.
	if hits := rig.draw(); hits.WallpaperCards[2].Width != 0 {
		t.Fatalf("snap published card hits: %+v", hits.WallpaperCards)
	}
	rig.advance(theme.IslandWallpaperSnapDuration)
	hits = rig.draw()
	// Centre card applies selected path and blocks duplicate apply while in flight.
	type applied struct {
		session, revision, id uint64
		path                  string
	}
	applies := make(chan applied, 2)
	rig.island.callbacks.OnWallpaperApply = func(session, revision, id uint64, path string) {
		applies <- applied{session, revision, id, path}
	}
	center := hits.WallpaperCards[2]
	rig.island.onPress(center.X+center.Width/2, center.Y+10, wl.BtnLeft, 2)
	var got applied
	select {
	case got = <-applies:
	default:
		t.Fatal("centre card press did not request apply")
	}
	if got.path != "/pictures/bravo.jpg" || got.session != wp.session || got.id == 0 {
		t.Fatalf("apply request = %+v", got)
	}
	if !wp.applying {
		t.Fatal("apply request did not mark applying")
	}
	rig.key(wl.KeyEvent{Key: wl.KeyEnter})
	select {
	case duplicate := <-applies:
		t.Fatalf("duplicate apply dispatched: %+v", duplicate)
	default:
	}
	if !rig.island.SetWallpaperApplyResult(got.session, got.id, got.path, "", rig.clock.now) {
		t.Fatal("matching apply result rejected")
	}
	if wp.applying || wp.activePath != got.path {
		t.Fatalf("apply result state applying=%v active=%q", wp.applying, wp.activePath)
	}
	// Search button/field/clear hit testing.
	hits = rig.draw()
	toggle := hits.WallpaperToggle
	rig.island.onPress(toggle.X+toggle.Width/2, toggle.Y+toggle.Height/2, wl.BtnLeft, 3)
	if !wp.searching {
		t.Fatal("search toggle did not enter search")
	}
	rig.island.onPress(toggle.X+toggle.Width/2, toggle.Y+toggle.Height/2, wl.BtnLeft, 4)
	if wp.searching {
		t.Fatal("search toggle did not exit search")
	}
	field := hits.WallpaperField
	rig.island.onPress(field.X+field.Width/2, field.Y+field.Height/2, wl.BtnLeft, 5)
	if !wp.searching {
		t.Fatal("search field press did not activate search")
	}
	rig.typeText("b")
	hits = rig.draw()
	clear := hits.WallpaperClear
	rig.island.onPress(clear.X+clear.Width/2, clear.Y+clear.Height/2, wl.BtnLeft, 6)
	if wp.query != "" || !wp.searching {
		t.Fatalf("clear press query=%q searching=%v", wp.query, wp.searching)
	}
	// Stale hits from a previous revision are ignored.
	hits = rig.draw()
	center = hits.WallpaperCards[2]
	oldRevision := hits.WallpaperRevision
	rig.key(wl.KeyEvent{Key: wl.KeyRight})
	rig.advance(theme.IslandWallpaperSnapDuration)
	if wp.revision == oldRevision {
		t.Fatal("selection did not increment preview revision")
	}
	rig.island.onPress(center.X+center.Width/2, center.Y+10, wl.BtnLeft, 7)
	if wp.applying {
		t.Fatal("stale card hit dispatched apply")
	}
}

func TestWallpaperWheelAndHorizontalScrollNavigation(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "/pictures/charlie.png")
	wp := rig.wallpaper()
	hits := rig.draw()
	center := hits.WallpaperCards[2]
	rig.island.onScroll(center.X+10, center.Y+10, 1)
	if wp.index != 3 || !wp.animation.active {
		t.Fatalf("wheel down index=%d active=%v, want 3", wp.index, wp.animation.active)
	}
	rig.advance(theme.IslandWallpaperSnapDuration)
	rig.island.onScroll(center.X+10, center.Y+10, -1)
	if wp.index != 2 {
		t.Fatalf("wheel up index = %d, want 2", wp.index)
	}
	rig.advance(theme.IslandWallpaperSnapDuration)
	// Horizontal wheel is opt-in and delivers the full signed notch count;
	// wallpaper ignores the compact-only first flag.
	rig.draw()
	rig.island.onHorizontalScroll(center.X+10, center.Y+10, 1, true)
	if wp.index != 3 {
		t.Fatalf("horizontal right index = %d, want 3", wp.index)
	}
	rig.advance(theme.IslandWallpaperSnapDuration)
	rig.island.onHorizontalScroll(center.X+10, center.Y+10, -1, false)
	if wp.index != 2 {
		t.Fatalf("horizontal left index = %d, want 2", wp.index)
	}
	rig.advance(theme.IslandWallpaperSnapDuration)
	rig.island.onHorizontalScroll(center.X+10, center.Y+10, 2, false)
	if wp.index != 4 { // 2 + 2 = 4
		t.Fatalf("horizontal multi-step selection = %d, want 4", wp.index)
	}
	// Burst coalesces to the latest logical selection and stays bounded.
	rig.advance(theme.IslandWallpaperSnapDuration)
	rig.island.onScroll(center.X+10, center.Y+10, 17)
	if wp.index != 1 { // 4 + 17 = 21 mod 5 = 1
		t.Fatalf("burst selection = %d, want 1", wp.index)
	}
}

func TestWallpaperDemandAdvertisesMissingAndPresentKeys(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "/pictures/charlie.png")
	demand := rig.island.WallpaperDemand()
	if demand.Count == 0 || !demand.Open || !demand.Visible {
		t.Fatalf("initial demand = %+v", demand)
	}
	if demand.Present[0] {
		t.Fatal("initial demand advertised an unloaded preview as present")
	}
	preview := makeWallpaperTestPreview(1)
	key := demand.Keys[0]
	if !rig.island.SetWallpaperPreview(demand.Session, demand.Revision, key, preview, false) {
		t.Fatal("SetWallpaperPreview rejected requested key")
	}
	demand = rig.island.WallpaperDemand()
	if !demand.Present[0] {
		t.Fatal("demand did not advertise accepted preview as present")
	}
	rig.typeText("zzz")
	zero := rig.island.WallpaperDemand()
	if zero.Count != 0 || !zero.Open || !zero.Visible {
		t.Fatalf("zero-match demand = %+v", zero)
	}
}

func TestWallpaperHoverBothSideCards(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "/pictures/charlie.png")
	hits := rig.draw()
	wp := rig.wallpaper()
	for _, tc := range []struct {
		card int
		slot int
	}{
		{card: 1, slot: -1},
		{card: 3, slot: 1},
		{card: 4, slot: 2},
	} {
		rect := hits.WallpaperCards[tc.card]
		if rect.Width == 0 {
			t.Fatalf("card %d missing hit rect", tc.card)
		}
		rig.island.onHover(rect.X+rect.Width/2, rect.Y+rect.Height/2, true)
		if !wp.hasHover || wp.hoverSlot != tc.slot {
			t.Fatalf("card %d hover = %v/%d, want %d", tc.card, wp.hasHover, wp.hoverSlot, tc.slot)
		}
	}
	rig.island.onHover(0, 0, false)
	if wp.hasHover {
		t.Fatal("pointer leave retained wallpaper hover")
	}
}

func TestWallpaperConcurrentVerticalScrollPreviewAndCollapse(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "/pictures/charlie.png")
	hits := rig.draw()
	center := hits.WallpaperCards[2]
	x, y := center.X+10, center.Y+10
	preview := makeWallpaperTestPreview(1)
	now := rig.clock.now
	var wg sync.WaitGroup
	start := make(chan struct{})
	wg.Add(3)
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < 300; i++ {
			rig.island.onScroll(x, y, 1)
		}
	}()
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < 300; i++ {
			demand := rig.island.WallpaperDemand()
			if demand.Open && demand.Count > 0 && demand.Keys[0].Path != "" {
				rig.island.SetWallpaperPreview(demand.Session, demand.Revision, demand.Keys[0], preview, false)
			}
		}
	}()
	go func() {
		defer wg.Done()
		<-start
		for i := 0; i < 60; i++ {
			rig.island.SetPanel(PanelNone, now)
			rig.island.SetPanel(PanelWallpaper, now)
		}
	}()
	close(start)
	wg.Wait()
}

func TestWallpaperNonvisualUpdatePreservesFinalSettledFrame(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "/pictures/charlie.png")
	rig.key(wl.KeyEvent{Key: wl.KeyRight})
	if !rig.wallpaper().animation.active {
		t.Fatal("Right key did not start snap")
	}
	rig.clock.now = rig.clock.now.Add(theme.IslandWallpaperSnapDuration - 10*time.Millisecond)
	rig.island.Advance(rig.clock.now)
	if !rig.wallpaper().animation.active {
		t.Fatal("snap completed before penultimate frame")
	}
	rig.island.draw(rig.pixels, rig.width, rig.height, rig.stride, rig.scale)
	if rig.island.hits.WallpaperCards[2].Width != 0 {
		t.Fatal("penultimate snap frame published hit rects")
	}
	rig.invalidations = 0
	rig.clock.now = rig.clock.now.Add(30 * time.Millisecond)
	// A nonvisual media update lands after the snap deadline but before the
	// final compositor callback.
	rig.island.SetMedia(MediaInfo{Title: "Updated", Artist: "Artist", Visible: true}, rig.clock.now)
	if rig.invalidations == 0 {
		t.Fatal("nonvisual update swallowed final snap frame invalidation")
	}
	rig.island.draw(rig.pixels, rig.width, rig.height, rig.stride, rig.scale)
	if rig.island.hits.WallpaperCards[2].Width == 0 {
		t.Fatal("final settled frame did not restore hit rects")
	}
}

func TestWallpaperPointerOnlyModeDisablesSearchButKeepsPointerActions(t *testing.T) {
	t.Run("no keyboard router", func(t *testing.T) {
		rig := newWallpaperTestRig(t, 1, "/pictures/charlie.png")
		rig.island.mu.Lock()
		rig.island.keyboardAttached = false
		rig.island.mu.Unlock()
		rig.island.reconcileKeyboardLocked(PanelWallpaper)
		if got := rig.island.KeyboardMode(); got != wl.KeyboardNone {
			t.Fatalf("pointer-only keyboard mode = %d, want none", got)
		}
		wp := rig.wallpaper()
		hits := rig.draw()
		toggle := hits.WallpaperToggle
		rig.island.onPress(toggle.X+toggle.Width/2, toggle.Y+toggle.Height/2, wl.BtnLeft, 1)
		field := hits.WallpaperField
		rig.island.onPress(field.X+field.Width/2, field.Y+field.Height/2, wl.BtnLeft, 2)
		if wp.searching {
			t.Fatal("pointer-only mode activated search")
		}
		rig.island.mu.Lock()
		paused := rig.island.state.panelPaused
		rig.island.mu.Unlock()
		if paused {
			t.Fatal("pointer-only mode paused inactivity for unavailable search")
		}
		rig.key(wl.KeyEvent{Key: wl.KeyRight})
		if wp.index != 2 {
			t.Fatalf("pointer-only keyboard event moved selection to %d", wp.index)
		}
		// Pointer wheel scrolling still navigates.
		center := hits.WallpaperCards[2]
		rig.island.onScroll(center.X+10, center.Y+10, 1)
		if wp.index != 3 || !wp.animation.active {
			t.Fatalf("pointer-only wheel = index %d active=%v", wp.index, wp.animation.active)
		}
		rig.advance(theme.IslandWallpaperSnapDuration)
		hits = rig.draw()
		// Side-card recentering still works.
		right := hits.WallpaperCards[3]
		rig.island.onPress(right.X+right.Width/2, right.Y+right.Height/2, wl.BtnLeft, 3)
		if wp.index != 4 {
			t.Fatalf("pointer-only side press index = %d, want 4", wp.index)
		}
		rig.advance(theme.IslandWallpaperSnapDuration)
		// Centre-card apply still works.
		hits = rig.draw()
		type applied struct {
			session, id uint64
			path        string
		}
		applies := make(chan applied, 1)
		rig.island.callbacks.OnWallpaperApply = func(session, revision, id uint64, path string) {
			applies <- applied{session: session, id: id, path: path}
		}
		center = hits.WallpaperCards[2]
		rig.island.onPress(center.X+center.Width/2, center.Y+10, wl.BtnLeft, 4)
		select {
		case got := <-applies:
			if got.path != "/pictures/echo.png" || got.id == 0 {
				t.Fatalf("pointer-only apply = %+v", got)
			}
		default:
			t.Fatal("pointer-only centre press did not request apply")
		}
	})
}

func TestWallpaperArrowKeysWorkImmediatelyOnOpen(t *testing.T) {
	clock := &fakeClock{now: testBase}
	island := newHeadlessIsland(clock.now)
	island.nowFn = clock.Now
	island.faces = testFaces(t, 1)
	island.keyboardAttached = true
	island.outputLogicalWidth = WideWidth
	island.enabledPanels = PanelMaskAll
	island.setSizeFn = func(int32, int32) error { return nil }
	island.setKeyboardFn = func(uint32) {}
	island.SetPanel(PanelWallpaper, clock.now)
	if got := island.KeyboardMode(); got != wl.KeyboardExclusive {
		t.Fatalf("keyboard mode on open = %d, want exclusive", got)
	}
	demand := island.WallpaperDemand()
	if !island.SetWallpaperFiles(demand.Session, wallpaperTestItems(), "/pictures/charlie.png", nil) {
		t.Fatal("SetWallpaperFiles rejected current session")
	}
	// Do not advance past MorphDuration: arrow navigation must still work
	// immediately while the carousel morphs open.
	island.onKey(wl.KeyEvent{Key: wl.KeyRight})
	island.mu.Lock()
	gotRight := island.wallpaper.index
	island.mu.Unlock()
	if gotRight != 3 {
		t.Fatalf("immediate Right index = %d, want 3", gotRight)
	}
	island.onKey(wl.KeyEvent{Key: wl.KeyLeft})
	island.mu.Lock()
	gotLeft := island.wallpaper.index
	island.mu.Unlock()
	if gotLeft != 2 {
		t.Fatalf("immediate Left index = %d, want 2", gotLeft)
	}
}

func TestWallpaperPointerOnlyDrawSuppressesCaret(t *testing.T) {
	faces := testFaces(t, 1)
	items := wallpaperTestItems()
	frameFor := func(keyboard bool) Frame {
		state := newWallpaperState(3)
		state.setItems(items, "")
		snap := state.snapshot(testBase, 1, true, "")
		snap.Visible = true
		frame := wallpaperTestFrame(1, snap)
		frame.Wallpaper.Query = "alpha"
		frame.Wallpaper.Searching = true
		frame.Wallpaper.Keyboard = keyboard
		return frame
	}
	width, height := WideWidth, WideHeight
	stride := width * 4
	withCaret := make([]byte, int(stride*height))
	withoutCaret := make([]byte, int(stride*height))
	Draw(withCaret, width, height, stride, 1, frameFor(true), faces)
	Draw(withoutCaret, width, height, stride, 1, frameFor(false), faces)
	if countDifferentPixels(withCaret, withoutCaret) == 0 {
		t.Fatal("keyboard availability did not control caret rendering")
	}
}

func TestWallpaperCompleteApplyAtomicSessionClose(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "/pictures/charlie.png")
	type applied struct {
		session, id uint64
		path        string
	}
	applies := make(chan applied, 2)
	rig.island.callbacks.OnWallpaperApply = func(session, revision, id uint64, path string) {
		applies <- applied{session: session, id: id, path: path}
	}
	hits := rig.draw()
	center := hits.WallpaperCards[2]
	rig.island.onPress(center.X+center.Width/2, center.Y+10, wl.BtnLeft, 1)
	first := <-applies
	// Close and reopen a new session before the older apply completes.
	rig.island.SetPanel(PanelNone, rig.clock.now)
	rig.clock.now = rig.clock.now.Add(time.Second)
	rig.island.SetPanel(PanelWallpaper, rig.clock.now)
	rig.clock.now = rig.clock.now.Add(MorphDuration)
	rig.island.Advance(rig.clock.now)
	reopened := rig.wallpaper()
	if reopened == nil || reopened.session == first.session {
		t.Fatalf("reopen state = %+v, want new session after %d", reopened, first.session)
	}
	if rig.island.CompleteWallpaperApply(first.session, first.id, first.path, "", rig.clock.now) {
		t.Fatal("late completion accepted for reopened session")
	}
	if rig.island.Panel() != PanelWallpaper || rig.wallpaper() == nil || rig.wallpaper().session != reopened.session {
		t.Fatal("late completion closed or mutated the reopened session")
	}
	// A matching completion for the reopened session closes it atomically.
	demand := rig.island.WallpaperDemand()
	if !rig.island.SetWallpaperFiles(demand.Session, wallpaperTestItems(), "/pictures/charlie.png", nil) {
		t.Fatal("SetWallpaperFiles rejected reopened session")
	}
	hits = rig.draw()
	center = hits.WallpaperCards[2]
	rig.island.onPress(center.X+center.Width/2, center.Y+10, wl.BtnLeft, 2)
	second := <-applies
	if !rig.island.CompleteWallpaperApply(second.session, second.id, second.path, "", rig.clock.now) {
		t.Fatal("matching apply completion rejected")
	}
	if rig.island.Panel() != PanelNone || rig.wallpaper() != nil {
		t.Fatalf("matching completion left panel=%v wallpaper=%v", rig.island.Panel(), rig.wallpaper())
	}
}

func TestWallpaperSnapFinalFrameInvalidationAndNoFurtherRequests(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "/pictures/charlie.png")
	rig.invalidations = 0
	rig.key(wl.KeyEvent{Key: wl.KeyRight})
	if !rig.wallpaper().animation.active {
		t.Fatal("Right key did not start snap")
	}
	rig.advance(theme.IslandWallpaperSnapDuration / 2)
	rig.invalidations = 0
	rig.advance(theme.IslandWallpaperSnapDuration)
	if rig.invalidations == 0 {
		t.Fatal("final settled snap frame was not invalidated")
	}
	rig.invalidations = 0
	rig.advance(10 * time.Millisecond)
	if rig.invalidations != 0 {
		t.Fatalf("settled carousel invalidated %d times after completion", rig.invalidations)
	}
	rig.island.onFrame()
	if rig.invalidations != 0 {
		t.Fatalf("post-settle compositor frame requested %d extra frames", rig.invalidations)
	}
}

func TestWallpaperLatePreviewPastExpiryDiscardsSession(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "/pictures/charlie.png")
	demand := rig.island.WallpaperDemand()
	expiredSession := demand.Session
	if demand.Count == 0 {
		t.Fatal("expected initial preview demand")
	}
	// Advance clock past idle expiry WITHOUT calling Island.Tick() first.
	rig.clock.now = rig.clock.now.Add(ExpandedIdleDuration + time.Second)
	rig.island.SetWallpaperPreview(demand.Session, demand.Revision, demand.Keys[0], makeWallpaperTestPreview(1), false)
	if rig.island.Panel() != PanelNone {
		t.Fatalf("panel after late preview past expiry = %v, want none", rig.island.Panel())
	}
	if rig.wallpaper() != nil {
		t.Fatal("late preview past expiry retained closed wallpaper state")
	}
	after := rig.island.WallpaperDemand()
	if after.Open || after.Session == expiredSession {
		t.Fatalf("demand after expiry = open:%v session:%d (old %d)", after.Open, after.Session, expiredSession)
	}
	// Immediate reopen must allocate a fresh session rather than reusing the expired one.
	if got := rig.island.SetPanel(PanelWallpaper, rig.clock.now); got != PanelWallpaper {
		t.Fatalf("reopen panel = %v, want wallpaper", got)
	}
	reopened := rig.wallpaper()
	if reopened == nil || reopened.session == expiredSession {
		t.Fatalf("reopened session = %+v, want fresh session after %d", reopened, expiredSession)
	}
}

func TestWallpaperWrappedSideClickAnimatesSmoothly(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "/pictures/alpha.png")
	wp := rig.wallpaper()
	if wp.index != 0 {
		t.Fatalf("initial index = %d, want 0", wp.index)
	}
	hits := rig.draw()
	leftNeighbor := hits.WallpaperCards[1]
	if leftNeighbor.Width == 0 {
		t.Fatal("left neighbor card hit missing at index 0")
	}
	rig.island.onPress(leftNeighbor.X+leftNeighbor.Width/2, leftNeighbor.Y+10, wl.BtnLeft, 1)
	if wp.index != 4 {
		t.Fatalf("wrapped left click index = %d, want 4", wp.index)
	}
	if !wp.animation.active || wp.animation.from != -1 {
		t.Fatalf("wrapped left click animation active=%v from=%v, want active with from=-1", wp.animation.active, wp.animation.from)
	}
}

func TestWallpaperTransitionDemandReservesOuterSlots(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "")
	items := make([]WallpaperItem, 10)
	for i := range items {
		items[i] = WallpaperItem{
			Path:    fmt.Sprintf("/pictures/wall-%02d.png", i),
			Name:    fmt.Sprintf("wall-%02d.png", i),
			Size:    100,
			ModTime: int64(i + 1),
		}
	}
	demand := rig.island.WallpaperDemand()
	if !rig.island.SetWallpaperFiles(demand.Session, items, items[5].Path, nil) {
		t.Fatal("SetWallpaperFiles rejected")
	}
	// Single-step snap (from == 1) must not demand ±4 slots.
	rig.key(wl.KeyEvent{Key: wl.KeyRight})
	d1 := rig.island.WallpaperDemand()
	if d1.Count != wallpaperWindowSize {
		t.Fatalf("single-step snap demand count = %d, want %d (no ±4)", d1.Count, wallpaperWindowSize)
	}
	rig.advance(theme.IslandWallpaperSnapDuration)
	hits := rig.draw()
	// Two-step right click (from == +2) needs only -4 (count == 8, not 9).
	outerRight := hits.WallpaperCards[4]
	rig.island.onPress(outerRight.X+outerRight.Width/2, outerRight.Y+10, wl.BtnLeft, 2)
	d2 := rig.island.WallpaperDemand()
	if d2.Count != wallpaperWindowSize+1 {
		t.Fatalf("two-step right snap demand count = %d, want %d (only -4)", d2.Count, wallpaperWindowSize+1)
	}
	rig.advance(theme.IslandWallpaperSnapDuration)
	hits = rig.draw()
	// Two-step left click (from == -2) needs only +4 (count == 8, not 9).
	outerLeft := hits.WallpaperCards[0]
	rig.island.onPress(outerLeft.X+outerLeft.Width/2, outerLeft.Y+10, wl.BtnLeft, 3)
	d3 := rig.island.WallpaperDemand()
	if d3.Count != wallpaperWindowSize+1 {
		t.Fatalf("two-step left snap demand count = %d, want %d (only +4)", d3.Count, wallpaperWindowSize+1)
	}
}
