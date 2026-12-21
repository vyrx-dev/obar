package island

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/rajveermalviya/go-wayland/wayland/client"

	"github.com/vyrx-dev/obar/internal/wl"
)

func TestPanelKindStringAndMask(t *testing.T) {
	cases := []struct {
		kind PanelKind
		want string
	}{
		{PanelNone, "none"},
		{PanelMedia, "media"},
		{PanelQuick, "quick"},
		{PanelWallpaper, "wallpaper"},
		{PanelNotifications, "notifications"},
	}
	for _, tc := range cases {
		if got := tc.kind.String(); got != tc.want {
			t.Fatalf("PanelKind(%d).String() = %q, want %q", tc.kind, got, tc.want)
		}
	}
	var zero PanelMask
	if !zero.Allows(PanelNone) {
		t.Fatal("zero PanelMask rejected PanelNone")
	}
	for _, kind := range []PanelKind{PanelMedia, PanelQuick, PanelWallpaper, PanelNotifications} {
		if zero.Allows(kind) {
			t.Fatalf("zero PanelMask allowed %v", kind)
		}
		if !PanelMaskAll.Allows(kind) {
			t.Fatalf("PanelMaskAll rejected %v", kind)
		}
	}
	if !PanelMaskMedia.Allows(PanelMedia) || PanelMaskMedia.Allows(PanelQuick) {
		t.Fatal("PanelMaskMedia gates wrong panels")
	}
	if !PanelMaskQuick.Allows(PanelQuick) || PanelMaskQuick.Allows(PanelMedia) {
		t.Fatal("PanelMaskQuick gates wrong panels")
	}
	if !PanelMaskWallpaper.Allows(PanelWallpaper) || !PanelMaskNotifications.Allows(PanelNotifications) {
		t.Fatal("wallpaper/notification masks do not allow their panels")
	}
}

func TestPanelStateTransitionsIdlePauseAndCompatibility(t *testing.T) {
	state := NewState()
	base := testBase
	if state.Tick(base) != ModeClock || state.Panel() != PanelNone || state.Expanded() {
		t.Fatal("zero state is not resting clock")
	}

	if got := state.SetPanel(PanelMedia, base); got != PanelMedia {
		t.Fatalf("SetPanel(Media) = %v, want media", got)
	}
	if !state.Expanded() || state.Mode != ModeExpanded || state.Panel() != PanelMedia {
		t.Fatalf("state after open = mode %v panel %v expanded=%v", state.Mode, state.Panel(), state.Expanded())
	}
	deadline := base.Add(ExpandedIdleDuration)
	if got, ok := state.NextExpiry(); !ok || !got.Equal(deadline) {
		t.Fatalf("open deadline = %v ok=%v, want %v", got, ok, deadline)
	}

	switchAt := base.Add(time.Second)
	if got := state.SetPanel(PanelQuick, switchAt); got != PanelQuick {
		t.Fatalf("SetPanel(Quick) = %v, want quick", got)
	}
	wantSwitchDeadline := switchAt.Add(ExpandedIdleDuration)
	if got, ok := state.NextExpiry(); !ok || !got.Equal(wantSwitchDeadline) {
		t.Fatalf("switched deadline = %v ok=%v, want %v", got, ok, wantSwitchDeadline)
	}

	touchAt := base.Add(3 * time.Second)
	if !state.TouchPanel(touchAt) {
		t.Fatal("TouchPanel did not refresh deadline")
	}
	wantTouchDeadline := touchAt.Add(ExpandedIdleDuration)
	if state.TouchPanel(touchAt) {
		t.Fatal("TouchPanel at the same time reported a changed deadline")
	}
	if got, ok := state.NextExpiry(); !ok || !got.Equal(wantTouchDeadline) {
		t.Fatalf("touched deadline = %v ok=%v, want %v", got, ok, wantTouchDeadline)
	}

	pauseAt := base.Add(4 * time.Second)
	if !state.SetPanelIdlePaused(true, pauseAt) {
		t.Fatal("pause did not report a change")
	}
	if state.SetPanelIdlePaused(true, pauseAt.Add(time.Second)) {
		t.Fatal("repeated pause reported a change")
	}
	if _, ok := state.NextExpiry(); ok {
		t.Fatal("paused panel reported an inactivity expiry")
	}
	if state.TouchPanel(pauseAt.Add(2 * time.Second)) {
		t.Fatal("TouchPanel refreshed a paused panel")
	}
	far := base.Add(20 * time.Second)
	if state.Tick(far) != ModeExpanded || state.Panel() != PanelQuick {
		t.Fatalf("paused panel expired: mode %v panel %v", state.Mode, state.Panel())
	}
	if !state.SetPanelIdlePaused(false, far) {
		t.Fatal("resume did not report a change")
	}
	if state.SetPanelIdlePaused(false, far) {
		t.Fatal("repeated resume reported a change")
	}
	resumedDeadline := far.Add(ExpandedIdleDuration)
	if got, ok := state.NextExpiry(); !ok || !got.Equal(resumedDeadline) {
		t.Fatalf("resumed deadline = %v ok=%v, want %v", got, ok, resumedDeadline)
	}
	if state.Tick(resumedDeadline.Add(-time.Nanosecond)) != ModeExpanded {
		t.Fatal("panel expired before resumed deadline")
	}
	if state.Tick(resumedDeadline) != ModeClock || state.Panel() != PanelNone || state.Expanded() {
		t.Fatalf("panel did not expire at deadline: mode %v panel %v", state.Mode, state.Panel())
	}
	if _, ok := state.NextExpiry(); ok {
		t.Fatal("expired panel reported an expiry")
	}

	toggleAt := resumedDeadline.Add(time.Second)
	if got := state.TogglePanel(PanelQuick, toggleAt); got != PanelQuick {
		t.Fatalf("TogglePanel(Quick) opening = %v, want quick", got)
	}
	if got := state.TogglePanel(PanelQuick, toggleAt); got != PanelNone {
		t.Fatalf("TogglePanel(Quick) closing = %v, want none", got)
	}
	if got := state.TogglePanel(PanelNone, toggleAt); got != PanelNone {
		t.Fatalf("TogglePanel(PanelNone) = %v, want none", got)
	}

	// Legacy SetExpanded/ToggleExpanded/TouchExpanded stay compatible while
	// preserving a non-Media panel.
	legacyAt := toggleAt.Add(time.Second)
	if !state.SetExpanded(true, legacyAt) || state.Panel() != PanelMedia {
		t.Fatalf("SetExpanded(true) panel = %v", state.Panel())
	}
	state.SetPanel(PanelWallpaper, legacyAt.Add(100*time.Millisecond))
	preserveAt := legacyAt.Add(200 * time.Millisecond)
	if !state.SetExpanded(true, preserveAt) || state.Panel() != PanelWallpaper {
		t.Fatalf("SetExpanded(true) did not preserve wallpaper: %v", state.Panel())
	}
	if got, ok := state.NextExpiry(); !ok || !got.Equal(preserveAt.Add(ExpandedIdleDuration)) {
		t.Fatalf("SetExpanded(true) deadline = %v ok=%v", got, ok)
	}
	touchExpandedAt := preserveAt.Add(100 * time.Millisecond)
	if !state.TouchExpanded(touchExpandedAt) {
		t.Fatal("TouchExpanded did not refresh deadline")
	}
	if got, ok := state.NextExpiry(); !ok || !got.Equal(touchExpandedAt.Add(ExpandedIdleDuration)) {
		t.Fatalf("TouchExpanded deadline = %v ok=%v", got, ok)
	}
	if state.SetExpanded(false, touchExpandedAt.Add(10*time.Millisecond)) || state.Panel() != PanelNone {
		t.Fatal("SetExpanded(false) did not close")
	}
	if !state.ToggleExpanded(legacyAt.Add(2*time.Second)) || state.Panel() != PanelMedia {
		t.Fatal("ToggleExpanded did not open Media")
	}
	state.SetPanel(PanelQuick, legacyAt.Add(2100*time.Millisecond))
	if state.ToggleExpanded(legacyAt.Add(2200*time.Millisecond)) || state.Panel() != PanelNone {
		t.Fatal("ToggleExpanded did not close an open Quick panel")
	}
}

func TestObserveOSDSuppressedInQuickAndPanelPreservedUnderOSD(t *testing.T) {
	state := NewState()
	base := testBase
	state.Tick(base)
	if state.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 30}, true, base) {
		t.Fatal("baseline volume opened OSD")
	}
	state.SetPanel(PanelQuick, base)

	if state.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 50}, true, base.Add(10*time.Millisecond)) {
		t.Fatal("Quick panel let ObserveOSD hijack the surface")
	}
	if state.Mode != ModeExpanded || state.Panel() != PanelQuick {
		t.Fatalf("mode/panel after suppressed OSD = %v/%v", state.Mode, state.Panel())
	}
	if state.OSD.Kind != OSDVolume || state.OSD.Percent != 50 {
		t.Fatalf("suppressed OSD did not record level: %+v", state.OSD)
	}
	if state.Tick(base.Add(OSDHoldDuration+100*time.Millisecond)) != ModeExpanded {
		t.Fatal("suppressed OSD changed mode")
	}

	// The suppressed sample still updated the volume baseline.
	state.SetPanel(PanelMedia, base.Add(2*time.Second))
	if state.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 50}, true, base.Add(2*time.Second)) {
		t.Fatal("unchanged suppressed volume level opened OSD")
	}
	showAt := base.Add(3 * time.Second)
	if !state.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 60}, true, showAt) {
		t.Fatal("volume change after closing Quick did not open OSD")
	}
	if state.Mode != ModeOSD || state.Panel() != PanelMedia {
		t.Fatalf("OSD over Media = mode %v panel %v", state.Mode, state.Panel())
	}
	if state.Tick(showAt.Add(OSDHoldDuration)) != ModeExpanded || state.Panel() != PanelMedia {
		t.Fatal("OSD expiry lost the underlying Media panel")
	}

	// Explicit ShowOSD still activates over Quick while retaining the panel.
	quickAt := base.Add(10 * time.Second)
	state.SetPanel(PanelQuick, quickAt)
	if !state.ShowOSD(OSDLevel{Kind: OSDBrightness, Percent: 70}, quickAt) {
		t.Fatal("ShowOSD did not activate over Quick")
	}
	if state.Mode != ModeOSD || state.Panel() != PanelQuick {
		t.Fatalf("ShowOSD over Quick = mode %v panel %v", state.Mode, state.Panel())
	}
	if state.Tick(quickAt.Add(OSDHoldDuration)) != ModeExpanded || state.Panel() != PanelQuick {
		t.Fatal("ShowOSD expiry did not reveal Quick")
	}
}

func TestTierSizesAndGeometryTargets(t *testing.T) {
	sizes := []struct {
		tier  Tier
		w, h  int32
		clamp int32
	}{
		{TierCompact, CompactWidth, CompactHeight, 0},
		{TierExpanded, 368, 160, 0},
		{TierPanel, 360, 228, 0},
		{TierWide, 600, 228, 0},
	}
	for _, tc := range sizes {
		w, h := tierSizeFor(tc.tier, 1920)
		if w != tc.w {
			t.Fatalf("tier %d width = %d, want %d", tc.tier, w, tc.w)
		}
		if h != tc.h {
			t.Fatalf("tier %d height = %d, want %d", tc.tier, h, tc.h)
		}
	}
	if w, h := tierSizeFor(TierWide, 500); w != 500 || h != 228 {
		t.Fatalf("narrow TierWide = %dx%d, want 500x228", w, h)
	}
	if w, h := tierSizeFor(TierWide, 700); w != 600 || h != 228 {
		t.Fatalf("wide output TierWide = %dx%d, want 600x228", w, h)
	}

	targets := []struct {
		mode    Mode
		panel   PanelKind
		w, h, r float64
	}{
		{ModeExpanded, PanelMedia, 352, 148, 28},
		{ModeExpanded, PanelNone, 352, 148, 28},
		{ModeExpanded, PanelQuick, 344, 216, 28},
		{ModeExpanded, PanelNotifications, 344, 216, 28},
		{ModeExpanded, PanelWallpaper, 584, 216, 28},
	}
	for _, tc := range targets {
		got := targetPillForPanel(tc.mode, tc.panel, 4, false, 0)
		if got.w != tc.w || got.h != tc.h || got.r != tc.r {
			t.Fatalf("target(%v,%v) = %.1fx%.1f r%.1f, want %.1fx%.1f r%.1f",
				tc.mode, tc.panel, got.w, got.h, got.r, tc.w, tc.h, tc.r)
		}
	}
	if got := targetPillForPanel(ModeOSD, PanelNone, 4, true, 0); got.w != 242 || got.h != CompactPillHeight {
		t.Fatalf("compact OSD with recording = %+v", got)
	}
	if got := targetPillForPanel(ModeClock, PanelNone, 4, true, 0); got.w != 76 {
		t.Fatalf("compact clock with recording = %+v", got)
	}

	var geometry Geometry
	geometry.SetMaxWidth(500)
	if geometry.SetTargetPanel(ModeExpanded, PanelWallpaper, 4, false, testBase) {
		t.Fatal("first SetTargetPanel should snap, not animate")
	}
	if geometry.W != 484 || geometry.H != 216 || geometry.Radius != 28 || geometry.Panel != PanelWallpaper {
		t.Fatalf("clamped wallpaper geometry = %.1fx%.1f r%.1f panel=%v", geometry.W, geometry.H, geometry.Radius, geometry.Panel)
	}
	if geometry.SetTargetPanel(ModeExpanded, PanelWallpaper, 4, false, testBase.Add(time.Second)) {
		t.Fatal("unchanged target panel reported a change")
	}
	geometry.SetMaxWidth(590)
	if !geometry.SetTargetPanel(ModeExpanded, PanelWallpaper, 4, false, testBase.Add(2*time.Second)) {
		t.Fatal("clamp change did not retarget wallpaper")
	}
	geometry.StepAt(testBase.Add(2*time.Second + MorphDuration))
	if geometry.W != 574 {
		t.Fatalf("590 output wallpaper width = %.1f, want 574", geometry.W)
	}
	geometry.SetMaxWidth(700)
	geometry.SetTargetPanel(ModeExpanded, PanelWallpaper, 4, false, testBase.Add(3*time.Second))
	geometry.StepAt(testBase.Add(3*time.Second + MorphDuration))
	if geometry.W != 584 {
		t.Fatalf("wide output wallpaper width = %.1f, want 584", geometry.W)
	}

	var same Geometry
	same.SetTargetPanel(ModeExpanded, PanelQuick, 4, false, testBase)
	if !same.SetTargetPanel(ModeExpanded, PanelNotifications, 4, false, testBase.Add(time.Second)) {
		t.Fatal("same-size panel switch was not reported as changed")
	}
	if same.W != 344 || same.H != 216 || same.Panel != PanelNotifications {
		t.Fatalf("same-size switch geometry = %.1fx%.1f panel=%v", same.W, same.H, same.Panel)
	}
	if same.Animating() {
		t.Fatal("same-size panel switch left geometry animating")
	}

	var legacy Geometry
	legacy.SetTarget(ModeExpanded, 4, false, testBase)
	if legacy.Panel != PanelMedia || legacy.W != ExpandedPillWidth || legacy.H != ExpandedPillHeight {
		t.Fatalf("legacy SetTarget(ModeExpanded) = panel %v %.1fx%.1f", legacy.Panel, legacy.W, legacy.H)
	}
}

func TestIslandPanelTiersGrowImmediatelyAndShrinkAfterSettle(t *testing.T) {
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	island.enabledPanels = PanelMaskAll
	var sizes [][2]int32
	island.setSizeFn = func(width, height int32) error {
		sizes = append(sizes, [2]int32{width, height})
		return nil
	}
	island.invalidateFn = func() {}

	openAt := testBase.Add(10 * time.Millisecond)
	if got := island.SetPanel(PanelWallpaper, openAt); got != PanelWallpaper {
		t.Fatalf("SetPanel(Wallpaper) = %v", got)
	}
	if island.Tier() != TierWide {
		t.Fatalf("wallpaper tier = %v, want wide", island.Tier())
	}
	if len(sizes) == 0 || sizes[len(sizes)-1] != [2]int32{600, 228} {
		t.Fatalf("wallpaper tier sizes = %v, want last 600x228", sizes)
	}
	if !island.Advance(openAt.Add(MorphDuration / 2)) {
		t.Fatal("wallpaper morph settled early")
	}
	if island.Tier() != TierWide {
		t.Fatal("open wallpaper lost its wide tier mid-morph")
	}
	island.Advance(openAt.Add(MorphDuration))
	if island.Tier() != TierWide {
		t.Fatal("open wallpaper lost its wide tier after settle")
	}

	// Direct switch Wide -> Panel must retain Wide until the shrink morph settles.
	switchAt := openAt.Add(2 * time.Second)
	island.SetPanel(PanelQuick, switchAt)
	if island.Tier() != TierWide {
		t.Fatalf("tier after Wide->Quick switch = %v, want retained wide during morph", island.Tier())
	}
	if !island.Advance(switchAt.Add(MorphDuration / 2)) {
		t.Fatal("Wide->Quick morph settled early")
	}
	if island.Tier() != TierWide {
		t.Fatal("tier shrank before Wide->Quick morph settled")
	}
	island.Advance(switchAt.Add(MorphDuration))
	if island.Tier() != TierPanel {
		t.Fatalf("tier after Wide->Quick settle = %v, want panel", island.Tier())
	}
	if sizes[len(sizes)-1] != [2]int32{360, 228} {
		t.Fatalf("panel tier size = %v, want 360x228", sizes[len(sizes)-1])
	}

	// Same-size panel switch must still invalidate even though the tier and
	// shape targets are identical.
	invalidations := 0
	island.invalidateFn = func() { invalidations++ }
	notifAt := switchAt.Add(2 * time.Second)
	if got := island.SetPanel(PanelNotifications, notifAt); got != PanelNotifications {
		t.Fatalf("switch to notifications = %v", got)
	}
	if invalidations == 0 {
		t.Fatal("Quick->Notifications same-size switch did not invalidate")
	}
	if island.Tier() != TierPanel {
		t.Fatalf("same-size switch changed tier to %v", island.Tier())
	}

	// Panel -> Expanded keeps the larger tier until the shrink morph settles.
	mediaAt := notifAt.Add(2 * time.Second)
	island.SetPanel(PanelMedia, mediaAt)
	if island.Tier() != TierPanel {
		t.Fatalf("tier during Panel->Expanded morph = %v, want retained panel", island.Tier())
	}
	island.Advance(mediaAt.Add(MorphDuration))
	if island.Tier() != TierExpanded {
		t.Fatalf("tier after Panel->Expanded settle = %v, want expanded", island.Tier())
	}

	// Expanded -> Panel grows before its morph starts.
	quickAt := mediaAt.Add(2 * time.Second)
	island.SetPanel(PanelQuick, quickAt)
	if island.Tier() != TierPanel {
		t.Fatalf("Expanded->Panel did not grow immediately: tier %v", island.Tier())
	}
}

func TestIslandWideTierClampsToNarrowOutput(t *testing.T) {
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	island.enabledPanels = PanelMaskAll
	island.outputLogicalWidth = 500
	island.geom.SetMaxWidth(500)
	var gotSize [2]int32
	island.setSizeFn = func(width, height int32) error {
		gotSize = [2]int32{width, height}
		return nil
	}
	island.invalidateFn = func() {}
	openAt := testBase.Add(10 * time.Millisecond)
	island.SetPanel(PanelWallpaper, openAt)
	if gotSize != [2]int32{500, 228} {
		t.Fatalf("narrow output wide surface = %v, want 500x228", gotSize)
	}
	island.Advance(openAt.Add(MorphDuration))
	island.mu.Lock()
	w, h := island.geom.W, island.geom.H
	island.mu.Unlock()
	if w != 484 || h != 216 {
		t.Fatalf("narrow output wallpaper pill = %.1fx%.1f, want 484x216", w, h)
	}
}

type gestureCounters struct {
	stop           int
	mediaPrev      int
	mediaPlayPause int
	mediaNext      int
	workspace      int
	volume         int
	brightness     int
	wallpaper      int
	notifications  int
	changes        []string
}

func gestureHits(panel PanelKind, transport, recording bool) HitRects {
	mode := ModeExpanded
	if panel == PanelNone {
		mode = ModeClock
	}
	return HitRects{
		Mode:         mode,
		Panel:        panel,
		Pill:         wl.InputRect{X: 0, Y: 0, Width: 100, Height: 100},
		Recording:    wl.InputRect{X: 5, Y: 5, Width: 10, Height: 10},
		HasRecording: recording,
		Prev:         wl.InputRect{X: 20, Y: 20, Width: 10, Height: 10},
		PlayPause:    wl.InputRect{X: 40, Y: 20, Width: 10, Height: 10},
		Next:         wl.InputRect{X: 60, Y: 20, Width: 10, Height: 10},
		HasTransport: transport,
	}
}

func newGestureIsland(t *testing.T, mask PanelMask) (*Island, *gestureCounters) {
	t.Helper()
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	island.enabledPanels = mask
	island.keyboardAttached = true
	island.setSizeFn = func(int32, int32) error { return nil }
	island.invalidateFn = func() {}
	island.hits = gestureHits(PanelNone, false, false)
	counters := &gestureCounters{}
	island.callbacks = Callbacks{
		OnStopRecordingInstance: func(int, uint64) { counters.stop++ },
		OnMediaPrev:             func(uint64) { counters.mediaPrev++ },
		OnMediaPlayPause:        func(uint64) { counters.mediaPlayPause++ },
		OnMediaNext:             func(uint64) { counters.mediaNext++ },
		OnWorkspaceStep:         func(int) { counters.workspace++ },
		OnVolumeStep:            func(int) { counters.volume++ },
		OnBrightnessStep:        func(int) { counters.brightness++ },
		OnWallpaperStep:         func(int) { counters.wallpaper++ },
		OnNotificationScroll:    func(int) { counters.notifications++ },
		OnPanelChange: func(prev, current PanelKind) {
			// Must run outside locks, so querying the island is safe.
			_ = island.Panel()
			counters.changes = append(counters.changes, fmt.Sprintf("%s->%s", prev, current))
		},
	}
	return island, counters
}

func pressPill(island *Island, button uint32) {
	island.onPress(50, 50, button, 1)
	if button == wl.BtnLeft {
		island.onRelease(50, 50, button, 1)
	}
}

func TestRightClickNeverPausesMediaAndOpensQuick(t *testing.T) {
	island, counters := newGestureIsland(t, PanelMaskAll)
	pressPill(island, wl.BtnRight)
	if counters.mediaPlayPause != 0 {
		t.Fatal("right-click still paused media")
	}
	if island.Panel() != PanelQuick {
		t.Fatalf("right-click on resting pill panel = %v, want quick", island.Panel())
	}
	pressPill(island, wl.BtnRight)
	if island.Panel() != PanelNone {
		t.Fatalf("right-click on Quick panel = %v, want none", island.Panel())
	}
	if counters.mediaPlayPause != 0 {
		t.Fatal("closing Quick paused media")
	}

	// Right-click over an open Media panel switches to Quick, never play/pause.
	island.SetPanel(PanelMedia, time.Now())
	pressPill(island, wl.BtnRight)
	if island.Panel() != PanelQuick || counters.mediaPlayPause != 0 {
		t.Fatalf("right-click on Media = panel %v playPause %d", island.Panel(), counters.mediaPlayPause)
	}

	// Disabled Quick right-click is a no-op and still never pauses media.
	disabled, disabledCounters := newGestureIsland(t, PanelMaskMedia)
	pressPill(disabled, wl.BtnRight)
	if disabled.Panel() != PanelNone || disabledCounters.mediaPlayPause != 0 {
		t.Fatalf("disabled right-click = panel %v playPause %d", disabled.Panel(), disabledCounters.mediaPlayPause)
	}
	pressPill(disabled, wl.BtnMiddle)
	if disabled.Panel() != PanelNone {
		t.Fatal("disabled middle-click opened wallpaper")
	}
}

func TestLeftRightMiddlePanelOpenSwitchCloseAndMaskGating(t *testing.T) {
	island, counters := newGestureIsland(t, PanelMaskAll)
	now := time.Now()
	if island.SetPanel(PanelNotifications, now) != PanelNotifications {
		t.Fatal("failed to open notifications")
	}
	island.SetPanel(PanelNone, now)
	island.Advance(now.Add(MorphDuration * 2))

	// Resting left opens Media and left again closes.
	pressPill(island, wl.BtnLeft)
	if island.Panel() != PanelMedia {
		t.Fatalf("left-click resting pill opened %v, want media", island.Panel())
	}
	pressPill(island, wl.BtnLeft)
	if island.Panel() != PanelNone {
		t.Fatalf("left-click open Media panel left %v, want none", island.Panel())
	}
	// Resting middle opens Wallpaper and middle again closes.
	pressPill(island, wl.BtnMiddle)
	if island.Panel() != PanelWallpaper {
		t.Fatalf("middle-click opened %v, want wallpaper", island.Panel())
	}
	pressPill(island, wl.BtnMiddle)
	if island.Panel() != PanelNone {
		t.Fatalf("middle-click open Wallpaper left %v, want none", island.Panel())
	}
	// Direct open-panel switches with right/middle.
	pressPill(island, wl.BtnLeft)
	pressPill(island, wl.BtnRight)
	if island.Panel() != PanelQuick {
		t.Fatalf("Media right-click switch = %v, want quick", island.Panel())
	}
	pressPill(island, wl.BtnMiddle)
	if island.Panel() != PanelWallpaper {
		t.Fatalf("Quick middle-click switch = %v, want wallpaper", island.Panel())
	}
	pressPill(island, wl.BtnRight)
	if island.Panel() != PanelQuick {
		t.Fatalf("Wallpaper right-click switch = %v, want quick", island.Panel())
	}
	pressPill(island, wl.BtnLeft)
	if island.Panel() != PanelNone {
		t.Fatalf("left-click open Quick = %v, want none", island.Panel())
	}

	// Compact left press expands immediately, before any release, exactly once.
	island.Advance(time.Now().Add(MorphDuration * 2))
	island.hits = gestureHits(PanelNone, false, false)
	island.onPress(50, 50, wl.BtnLeft, 1)
	if island.Panel() != PanelMedia {
		t.Fatalf("compact press did not open Media before release: %v", island.Panel())
	}
	island.onRelease(50, 50, wl.BtnLeft, 1)
	island.onCancel(1)
	if island.Panel() != PanelMedia {
		t.Fatalf("release/cancel changed expanded panel to %v", island.Panel())
	}

	// Media transport fires callbacks immediately on press; expanded panels
	// expose no recording stop hit.
	island.hits = gestureHits(PanelMedia, true, false)
	island.SetPanel(PanelMedia, time.Now())
	island.mu.Lock()
	island.state.Media = MediaInfo{
		Title: "Track", Playing: true, Visible: true,
		CanControl: true, CanPlay: true, CanPause: true, CanGoNext: true, CanGoPrevious: true,
	}
	island.mu.Unlock()
	island.onPress(25, 25, wl.BtnLeft, 2)
	island.onPress(45, 25, wl.BtnLeft, 3)
	island.onPress(65, 25, wl.BtnLeft, 4)
	if counters.mediaPrev != 1 || counters.mediaPlayPause != 1 || counters.mediaNext != 1 || counters.stop != 0 {
		t.Fatalf("media controls = prev %d play %d next %d stop %d", counters.mediaPrev, counters.mediaPlayPause, counters.mediaNext, counters.stop)
	}
	if island.Panel() != PanelMedia {
		t.Fatalf("transport clicks changed panel to %v", island.Panel())
	}

	// PanelMaskMedia permits Media only; Quick/Wallpaper stay gated.
	marker, markerCounters := newGestureIsland(t, PanelMaskMedia)
	pressPill(marker, wl.BtnLeft)
	if marker.Panel() != PanelMedia {
		t.Fatalf("masked left-click opened %v, want media", marker.Panel())
	}
	pressPill(marker, wl.BtnRight)
	if marker.Panel() != PanelMedia || markerCounters.mediaPlayPause != 0 {
		t.Fatalf("masked right-click changed panel to %v", marker.Panel())
	}
	pressPill(marker, wl.BtnMiddle)
	if marker.Panel() != PanelMedia {
		t.Fatalf("masked middle-click changed panel to %v", marker.Panel())
	}

	// Zero Options mask also defaults to Media.
	defaultMask, _ := newGestureIsland(t, 0)
	pressPill(defaultMask, wl.BtnRight)
	if defaultMask.Panel() != PanelNone {
		t.Fatal("zero mask enabled Quick")
	}
	pressPill(defaultMask, wl.BtnLeft)
	if defaultMask.Panel() != PanelMedia {
		t.Fatal("zero mask did not allow Media")
	}

	// Quick-only mask gates Media and Wallpaper; compact recording has no stop hit.
	quickOnly, quickCounters := newGestureIsland(t, PanelMaskQuick)
	pressPill(quickOnly, wl.BtnLeft)
	if quickOnly.Panel() != PanelNone {
		t.Fatal("Quick-only mask allowed left-click Media")
	}
	pressPill(quickOnly, wl.BtnMiddle)
	if quickOnly.Panel() != PanelNone {
		t.Fatal("Quick-only mask allowed Wallpaper")
	}
	quickOnly.hits = gestureHits(PanelNone, false, true)
	quickOnly.hits.RecordingPID = 55
	quickOnly.hits.RecordingStartTicks = 66
	quickOnly.onPress(10, 10, wl.BtnLeft, 1)
	quickOnly.onRelease(10, 10, wl.BtnLeft, 1)
	if quickCounters.stop != 0 || quickOnly.Panel() != PanelNone {
		t.Fatalf("recording dot without matching state stop=%d panel=%v", quickCounters.stop, quickOnly.Panel())
	}
	pressPill(quickOnly, wl.BtnRight)
	if quickOnly.Panel() != PanelQuick {
		t.Fatalf("Quick-only right-click opened %v", quickOnly.Panel())
	}
}

func TestPlaceholderPanelsHaveNoTransportHits(t *testing.T) {
	faces := testFaces(t, 1)
	for _, panel := range []PanelKind{PanelQuick, PanelWallpaper, PanelNotifications} {
		width, height := PanelWidth, PanelHeight
		if panel == PanelWallpaper {
			width, height = WideWidth, WideHeight
		}
		target := targetPillForPanel(ModeExpanded, panel, 4, false, 0)
		frame := Frame{
			Mode:       ModeExpanded,
			Panel:      panel,
			Now:        testBase,
			Recording:  true,
			Media:      MediaInfo{Title: "Track", Artist: "Artist", Playing: true, Visible: true},
			PillW:      target.w,
			PillH:      target.h,
			PillRadius: target.r,
		}
		stride := width * 4
		pixels := make([]byte, int(stride*height))
		hits := Draw(pixels, width, height, stride, 1, frame, faces)
		if hits.Panel != panel {
			t.Fatalf("hits.Panel = %v, want %v", hits.Panel, panel)
		}
		if hits.HasTransport {
			t.Fatalf("%v placeholder exposed transport hit rects", panel)
		}
		if hits.HasRecording {
			t.Fatalf("%v placeholder exposed recording hit rects", panel)
		}
		nonEmpty := 0
		for i := 3; i < len(pixels); i += 4 {
			if pixels[i] != 0 {
				nonEmpty++
			}
		}
		if nonEmpty == 0 {
			t.Fatalf("%v placeholder drew nothing", panel)
		}
	}
}

func TestScrollRoutingRestingOSDAndOpenPanels(t *testing.T) {
	island, counters := newGestureIsland(t, PanelMaskAll)
	island.onScroll(50, 50, 1)
	if counters.workspace != 1 {
		t.Fatalf("resting scroll workspace = %d, want 1", counters.workspace)
	}

	island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 60}, time.Now())
	island.onScroll(50, 50, 1)
	if counters.volume != 1 || counters.workspace != 1 {
		t.Fatalf("OSD volume scroll = volume %d workspace %d", counters.volume, counters.workspace)
	}
	island.ShowOSD(OSDLevel{Kind: OSDBrightness, Percent: 70}, time.Now())
	island.onScroll(50, 50, 1)
	if counters.brightness != 1 || counters.workspace != 1 {
		t.Fatalf("OSD brightness scroll = brightness %d workspace %d", counters.brightness, counters.workspace)
	}

	// Consume brightness scroll when no callback is configured.
	consumeIsland, consumeCounters := newGestureIsland(t, PanelMaskAll)
	consumeIsland.callbacks.OnBrightnessStep = nil
	consumeIsland.ShowOSD(OSDLevel{Kind: OSDBrightness, Percent: 70}, time.Now())
	consumeIsland.onScroll(50, 50, 1)
	if consumeCounters.workspace != 0 || consumeCounters.volume != 0 || consumeCounters.brightness != 0 {
		t.Fatalf("unhandled brightness scroll leaked callbacks: %+v", consumeCounters)
	}

	// Open panels never leak workspace steps.
	panelIsland, panelCounters := newGestureIsland(t, PanelMaskAll)
	panelIsland.SetPanel(PanelMedia, time.Now())
	panelIsland.onScroll(50, 50, 1)
	if panelCounters.volume != 1 || panelCounters.workspace != 0 {
		t.Fatalf("Media scroll = volume %d workspace %d", panelCounters.volume, panelCounters.workspace)
	}
	panelIsland.SetPanel(PanelQuick, time.Now())
	panelIsland.onScroll(50, 50, 1)
	if panelCounters.volume != 1 || panelCounters.workspace != 0 {
		t.Fatalf("Quick scroll changed counters: %+v", panelCounters)
	}
	panelIsland.SetPanel(PanelWallpaper, time.Now())
	panelIsland.onScroll(50, 50, 1)
	if panelCounters.wallpaper != 0 || panelCounters.workspace != 0 || panelIsland.Panel() != PanelWallpaper {
		t.Fatalf("Wallpaper scroll leaked callback or closed: wallpaper %d workspace %d panel %v",
			panelCounters.wallpaper, panelCounters.workspace, panelIsland.Panel())
	}
	panelIsland.SetPanel(PanelNotifications, time.Now())
	panelIsland.onScroll(50, 50, 1)
	if panelCounters.notifications != 1 || panelCounters.workspace != 0 {
		t.Fatalf("Notifications scroll = notifications %d workspace %d", panelCounters.notifications, panelCounters.workspace)
	}

	// Temporary OSD over an open panel routes OSD steps, never workspace.
	panelIsland.SetPanel(PanelQuick, time.Now())
	panelIsland.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 50}, time.Now())
	panelIsland.onScroll(50, 50, 1)
	if panelCounters.volume != 2 || panelCounters.workspace != 0 {
		t.Fatalf("OSD volume over Quick: volume %d workspace %d", panelCounters.volume, panelCounters.workspace)
	}
	panelIsland.ShowOSD(OSDLevel{Kind: OSDBrightness, Percent: 50}, time.Now())
	panelIsland.onScroll(50, 50, 1)
	if panelCounters.brightness != 1 || panelCounters.workspace != 0 {
		t.Fatalf("OSD brightness over Quick: brightness %d workspace %d", panelCounters.brightness, panelCounters.workspace)
	}
	panelIsland.callbacks.OnBrightnessStep = nil
	panelIsland.ShowOSD(OSDLevel{Kind: OSDBrightness, Percent: 55}, time.Now())
	panelIsland.onScroll(50, 50, 1)
	if panelCounters.workspace != 0 || panelCounters.brightness != 1 {
		t.Fatalf("unhandled OSD brightness over panel leaked: %+v", panelCounters)
	}
}

type fakeCatcher struct {
	destroyed  int
	realized   int
	shows      int
	hides      int
	realizeErr error
}

func (f *fakeCatcher) Destroy()                 { f.destroyed++ }
func (f *fakeCatcher) Show()                    { f.shows++ }
func (f *fakeCatcher) Hide()                    { f.hides++ }
func (f *fakeCatcher) Surface() *client.Surface { return nil }
func (f *fakeCatcher) Realize() error {
	f.realized++
	return f.realizeErr
}

type panelLifecycleRig struct {
	island      *Island
	layers      []uint32
	catchers    []*fakeCatcher
	createErr   error
	realizeErr  error
	layerErr    func(layer uint32) error
	changes     []string
	callbackIDs []PanelKind
}

func newPanelLifecycleRig(t *testing.T, mask PanelMask) *panelLifecycleRig {
	t.Helper()
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	island.enabledPanels = mask
	island.setSizeFn = func(int32, int32) error { return nil }
	island.invalidateFn = func() {}
	rig := &panelLifecycleRig{island: island}
	island.setLayerFn = func(layer uint32) error {
		rig.layers = append(rig.layers, layer)
		if rig.layerErr != nil {
			return rig.layerErr(layer)
		}
		return nil
	}
	island.newCatcherFn = func() (catcherSurface, error) {
		if rig.createErr != nil {
			return nil, rig.createErr
		}
		catcher := &fakeCatcher{realizeErr: rig.realizeErr}
		rig.catchers = append(rig.catchers, catcher)
		return catcher, nil
	}
	island.callbacks = Callbacks{
		OnPanelChange: func(prev, current PanelKind) {
			// Querying the island proves the callback runs outside locks.
			_ = island.Panel()
			rig.changes = append(rig.changes, fmt.Sprintf("%s->%s", prev, current))
			rig.callbackIDs = append(rig.callbackIDs, current)
		},
	}
	return rig
}

func TestCatcherLifecycleOpenSwitchCloseAndReopen(t *testing.T) {
	rig := newPanelLifecycleRig(t, PanelMaskAll)
	island := rig.island
	if len(rig.catchers) != 0 || len(rig.layers) != 0 {
		t.Fatal("resting island created a catcher or changed layers")
	}

	openAt := testBase.Add(10 * time.Millisecond)
	if island.SetPanel(PanelMedia, openAt) != PanelMedia {
		t.Fatal("opening Media failed")
	}
	if len(rig.catchers) != 1 || rig.catchers[0].realized != 1 || rig.catchers[0].shows != 0 ||
		rig.catchers[0].hides != 0 || rig.catchers[0].destroyed != 0 {
		t.Fatalf("open catcher state = %+v", rig.catchers)
	}
	if island.catcher == nil || !island.catcherShown {
		t.Fatal("island catcher is not shown after opening a panel")
	}
	if len(rig.layers) != 1 || rig.layers[0] != wl.LayerOverlay {
		t.Fatalf("open layers = %v, want [overlay]", rig.layers)
	}

	// Switching between open panels reuses catcher and overlay layer.
	if island.SetPanel(PanelQuick, openAt.Add(time.Second)) != PanelQuick {
		t.Fatal("switching to Quick failed")
	}
	if island.SetPanel(PanelWallpaper, openAt.Add(2*time.Second)) != PanelWallpaper {
		t.Fatal("switching to Wallpaper failed")
	}
	if len(rig.catchers) != 1 || rig.catchers[0].destroyed != 0 || rig.catchers[0].realized != 1 ||
		rig.catchers[0].shows != 0 || rig.catchers[0].hides != 0 {
		t.Fatalf("panel switch touched catcher: %+v", rig.catchers)
	}
	if len(rig.layers) != 1 || rig.layers[0] != wl.LayerOverlay {
		t.Fatalf("panel switch changed layers: %v", rig.layers)
	}

	closeAt := openAt.Add(3 * time.Second)
	if island.SetPanel(PanelNone, closeAt) != PanelNone {
		t.Fatal("closing panel failed")
	}
	if rig.catchers[0].hides != 1 || rig.catchers[0].destroyed != 0 {
		t.Fatalf("closing should hide the catcher without destroying it: %+v", rig.catchers[0])
	}
	if island.catcher == nil || island.catcherShown {
		t.Fatal("closing should retain the hidden catcher")
	}
	if len(rig.layers) != 2 || rig.layers[1] != wl.LayerTop {
		t.Fatalf("close layers = %v, want overlay then top", rig.layers)
	}

	// Reopening shows the reused catcher and elevates again.
	reopenAt := openAt.Add(4 * time.Second)
	island.SetPanel(PanelMedia, reopenAt)
	if len(rig.catchers) != 1 || rig.catchers[0].shows != 1 || rig.catchers[0].realized != 1 ||
		rig.catchers[0].destroyed != 0 {
		t.Fatalf("reopen reused catcher state = %+v", rig.catchers)
	}
	if !island.catcherShown {
		t.Fatal("reopen did not mark catcher shown")
	}
	if len(rig.layers) != 3 || rig.layers[2] != wl.LayerOverlay {
		t.Fatalf("reopen layers = %v", rig.layers)
	}
	island.SetPanel(PanelNone, reopenAt.Add(time.Second))
	if rig.catchers[0].hides != 2 || rig.catchers[0].destroyed != 0 || island.catcher == nil {
		t.Fatalf("second close left catcher wrong: %+v", rig.catchers[0])
	}
	if len(rig.layers) != 4 || rig.layers[3] != wl.LayerTop {
		t.Fatalf("second close layers = %v", rig.layers)
	}

	// Close destroys the catcher once after the dispatcher is gone.
	island.Close()
	if rig.catchers[0].destroyed != 1 || island.catcher != nil || island.catcherShown {
		t.Fatalf("Close destroyed/retained catcher wrong: %+v", rig.catchers[0])
	}
	island.Close()
	if rig.catchers[0].destroyed != 1 {
		t.Fatalf("Close destroyed catcher %d times, want 1", rig.catchers[0].destroyed)
	}

	wantChanges := []string{
		"none->media",
		"media->quick",
		"quick->wallpaper",
		"wallpaper->none",
		"none->media",
		"media->none",
	}
	if fmt.Sprint(rig.changes) != fmt.Sprint(wantChanges) {
		t.Fatalf("panel changes = %v, want %v", rig.changes, wantChanges)
	}
}

func TestCatcherHiddenOnExpiryCatcherPressAndDestroyedOnClose(t *testing.T) {
	t.Run("expiry", func(t *testing.T) {
		rig := newPanelLifecycleRig(t, PanelMaskAll)
		openAt := testBase
		rig.island.SetPanel(PanelMedia, openAt)
		if len(rig.catchers) != 1 {
			t.Fatal("catcher was not created")
		}
		rig.island.Tick(openAt.Add(ExpandedIdleDuration))
		if rig.catchers[0].hides != 1 || rig.catchers[0].destroyed != 0 {
			t.Fatalf("expiry catcher hide/destroy = %d/%d, want 1/0", rig.catchers[0].hides, rig.catchers[0].destroyed)
		}
		if rig.island.catcher == nil || rig.island.catcherShown || rig.island.Panel() != PanelNone {
			t.Fatal("expiry left catcher shown or panel open")
		}
		lastLayer := rig.layers[len(rig.layers)-1]
		if lastLayer != wl.LayerTop {
			t.Fatalf("expiry last layer = %d, want top", lastLayer)
		}
		if len(rig.changes) != 2 || rig.changes[1] != "media->none" {
			t.Fatalf("expiry panel changes = %v", rig.changes)
		}
		rig.island.Close()
		if rig.catchers[0].destroyed != 1 || rig.island.catcher != nil {
			t.Fatalf("Close after expiry did not destroy catcher: %+v", rig.catchers[0])
		}
	})

	t.Run("catcher press", func(t *testing.T) {
		rig := newPanelLifecycleRig(t, PanelMaskAll)
		rig.island.SetPanel(PanelQuick, time.Now())
		if len(rig.catchers) != 1 {
			t.Fatal("catcher was not created")
		}
		rig.island.onCatcherPress(wl.BtnLeft)
		if rig.catchers[0].hides != 1 || rig.catchers[0].destroyed != 0 {
			t.Fatalf("catcher press hide/destroy = %d/%d, want 1/0", rig.catchers[0].hides, rig.catchers[0].destroyed)
		}
		if rig.island.Panel() != PanelNone || rig.island.catcher == nil || rig.island.catcherShown {
			t.Fatal("catcher press did not close the panel and hide the catcher")
		}
		if rig.layers[len(rig.layers)-1] != wl.LayerTop {
			t.Fatalf("catcher press layers = %v", rig.layers)
		}
		rig.island.Close()
		if rig.catchers[0].destroyed != 1 {
			t.Fatalf("Close after catcher press destroyed catcher %d times", rig.catchers[0].destroyed)
		}
	})

	t.Run("close", func(t *testing.T) {
		rig := newPanelLifecycleRig(t, PanelMaskAll)
		rig.island.SetPanel(PanelMedia, testBase)
		if len(rig.catchers) != 1 {
			t.Fatal("catcher was not created")
		}
		rig.island.Close()
		if rig.catchers[0].destroyed != 1 {
			t.Fatalf("Close destroyed catcher %d times", rig.catchers[0].destroyed)
		}
		if rig.island.catcher != nil || rig.island.catcherShown {
			t.Fatal("Close retained island.catcher")
		}
		if len(rig.changes) != 2 || rig.changes[1] != "media->none" {
			t.Fatalf("Close panel changes = %v", rig.changes)
		}
		// Close is idempotent and mutators after Close do nothing.
		rig.island.Close()
		rig.island.SetPanel(PanelQuick, time.Now())
		if len(rig.catchers) != 1 || rig.catchers[0].destroyed != 1 {
			t.Fatalf("post-Close actions touched catcher: %+v", rig.catchers)
		}
		if len(rig.changes) != 2 {
			t.Fatalf("post-Close panel changes = %v", rig.changes)
		}
	})
}

func TestCatcherFailuresContinueWithoutCatcher(t *testing.T) {
	t.Run("create error", func(t *testing.T) {
		rig := newPanelLifecycleRig(t, PanelMaskAll)
		rig.createErr = errors.New("catcher unavailable")
		rig.island.SetPanel(PanelMedia, testBase)
		if rig.island.catcher != nil {
			t.Fatal("failed catch creation still stored a catcher")
		}
		if rig.island.Panel() != PanelMedia {
			t.Fatalf("catcher failure blocked panel open: %v", rig.island.Panel())
		}
		if len(rig.layers) != 1 || rig.layers[0] != wl.LayerOverlay {
			t.Fatalf("catcher failure layers = %v, want overlay", rig.layers)
		}
		if len(rig.changes) != 1 || rig.changes[0] != "none->media" {
			t.Fatalf("catcher failure changes = %v", rig.changes)
		}
		rig.island.SetPanel(PanelNone, testBase.Add(time.Second))
		if rig.layers[len(rig.layers)-1] != wl.LayerTop {
			t.Fatalf("catcher failure close layers = %v", rig.layers)
		}
	})

	t.Run("realize error", func(t *testing.T) {
		rig := newPanelLifecycleRig(t, PanelMaskAll)
		rig.realizeErr = errors.New("realize failed")
		rig.island.SetPanel(PanelMedia, testBase)
		if len(rig.catchers) != 1 || rig.catchers[0].destroyed != 1 || rig.catchers[0].realized != 1 {
			t.Fatalf("realize failure catcher state = %+v", rig.catchers)
		}
		if rig.island.catcher != nil || rig.island.catcherShown {
			t.Fatal("realize failure stored a shown catcher")
		}
		// Switching open panels does not attempt to recreate the failed catcher.
		rig.island.SetPanel(PanelQuick, testBase.Add(time.Second))
		if len(rig.catchers) != 1 || rig.catchers[0].shows != 0 || rig.catchers[0].hides != 0 {
			t.Fatalf("panel switch recreated or showed a failed catcher: %+v", rig.catchers)
		}
	})
}

func TestCatcherReusedAcrossOpenSwitchCloseCycles(t *testing.T) {
	rig := newPanelLifecycleRig(t, PanelMaskAll)
	at := testBase
	for cycle := 0; cycle < 20; cycle++ {
		rig.island.SetPanel(PanelMedia, at)
		at = at.Add(10 * time.Millisecond)
		rig.island.SetPanel(PanelQuick, at)
		at = at.Add(10 * time.Millisecond)
		rig.island.SetPanel(PanelNotifications, at)
		at = at.Add(10 * time.Millisecond)
		rig.island.SetPanel(PanelNone, at)
		at = at.Add(10 * time.Millisecond)
		if rig.island.catcher == nil || rig.island.catcherShown {
			t.Fatalf("cycle %d did not retain a hidden catcher", cycle)
		}
	}
	if len(rig.catchers) != 1 {
		t.Fatalf("created catchers = %d, want 1 reused catcher", len(rig.catchers))
	}
	catcher := rig.catchers[0]
	if catcher.realized != 1 || catcher.shows != 19 || catcher.hides != 20 || catcher.destroyed != 0 {
		t.Fatalf("reused catcher counts = %+v, want realized 1 shows 19 hides 20 destroyed 0", catcher)
	}
	if len(rig.layers) != 40 {
		t.Fatalf("layer transitions = %d, want 40", len(rig.layers))
	}
	for index, layer := range rig.layers {
		want := uint32(wl.LayerOverlay)
		if index%2 == 1 {
			want = wl.LayerTop
		}
		if layer != want {
			t.Fatalf("layer[%d] = %d, want %d", index, layer, want)
		}
	}
	rig.island.Close()
	if catcher.destroyed != 1 || rig.island.catcher != nil {
		t.Fatalf("Close did not destroy the single catcher once: %+v", catcher)
	}
}

func TestSetLayerOverlayFailureSkipsCatcherAndRetries(t *testing.T) {
	t.Run("retry on next sync", func(t *testing.T) {
		rig := newPanelLifecycleRig(t, PanelMaskAll)
		failOverlay := true
		rig.layerErr = func(layer uint32) error {
			if layer == wl.LayerOverlay && failOverlay {
				return errors.New("overlay unavailable")
			}
			return nil
		}
		island := rig.island
		island.SetPanel(PanelMedia, testBase)
		if island.overlayActive {
			t.Fatal("failed SetLayer(Overlay) left overlayActive set")
		}
		if len(rig.catchers) != 0 || island.catcher != nil || island.catcherShown {
			t.Fatalf("failed overlay still created/showed catcher: %+v", rig.catchers)
		}
		if len(rig.layers) != 1 || rig.layers[0] != wl.LayerOverlay {
			t.Fatalf("layers after failed overlay = %v, want one overlay attempt", rig.layers)
		}

		// Retrying while SetLayer still fails keeps the catcher absent.
		island.applyAction(islandAction{invalidate: true})
		if island.overlayActive || len(rig.catchers) != 0 {
			t.Fatalf("failed sync retry set overlay=%v catchers=%d", island.overlayActive, len(rig.catchers))
		}
		if len(rig.layers) != 2 || rig.layers[1] != wl.LayerOverlay {
			t.Fatalf("sync retry layers = %v", rig.layers)
		}

		// Once elevation succeeds, the same-panel sync creates the catcher.
		failOverlay = false
		island.applyAction(islandAction{invalidate: true})
		if !island.overlayActive || len(rig.layers) != 3 || rig.layers[2] != wl.LayerOverlay {
			t.Fatalf("successful sync retry state overlay=%v layers=%v", island.overlayActive, rig.layers)
		}
		if len(rig.catchers) != 1 || rig.catchers[0].realized != 1 ||
			rig.catchers[0].shows != 0 || rig.catchers[0].hides != 0 {
			t.Fatalf("catcher after successful retry = %+v", rig.catchers)
		}
		if island.catcher == nil || !island.catcherShown {
			t.Fatal("successful sync retry did not show the catcher")
		}
	})

	t.Run("retry on next open", func(t *testing.T) {
		rig := newPanelLifecycleRig(t, PanelMaskAll)
		failOverlay := true
		rig.layerErr = func(layer uint32) error {
			if layer == wl.LayerOverlay && failOverlay {
				return errors.New("overlay unavailable")
			}
			return nil
		}
		island := rig.island
		island.SetPanel(PanelMedia, testBase)
		if len(rig.catchers) != 0 || island.catcher != nil || island.overlayActive {
			t.Fatalf("failed overlay still prepared catcher: %+v", rig.catchers)
		}

		failOverlay = false
		island.SetPanel(PanelQuick, testBase.Add(time.Second))
		if !island.overlayActive {
			t.Fatal("next panel open did not retry overlay elevation")
		}
		if len(rig.layers) != 2 || rig.layers[1] != wl.LayerOverlay {
			t.Fatalf("next open layers = %v, want failed then successful overlay", rig.layers)
		}
		if len(rig.catchers) != 1 || rig.catchers[0].realized != 1 ||
			rig.catchers[0].shows != 0 || rig.catchers[0].hides != 0 {
			t.Fatalf("catcher after next open = %+v", rig.catchers)
		}
		if island.catcher == nil || !island.catcherShown {
			t.Fatal("next open did not show the catcher")
		}
	})
}

func TestSetLayerTopFailureKeepsOverlayAndRetries(t *testing.T) {
	rig := newPanelLifecycleRig(t, PanelMaskAll)
	failTop := true
	rig.layerErr = func(layer uint32) error {
		if layer == wl.LayerTop && failTop {
			return errors.New("top unavailable")
		}
		return nil
	}
	island := rig.island
	island.SetPanel(PanelMedia, testBase)
	if !island.overlayActive || len(rig.layers) != 1 || rig.layers[0] != wl.LayerOverlay {
		t.Fatalf("open state overlay=%v layers=%v", island.overlayActive, rig.layers)
	}

	island.SetPanel(PanelNone, testBase.Add(time.Second))
	if !island.overlayActive {
		t.Fatal("failed SetLayer(Top) cleared overlayActive")
	}
	if island.Panel() != PanelNone {
		t.Fatalf("panel = %v after close, want none", island.Panel())
	}
	if len(rig.layers) != 2 || rig.layers[1] != wl.LayerTop {
		t.Fatalf("close layers after failed top = %v", rig.layers)
	}
	if len(rig.catchers) != 1 || rig.catchers[0].hides != 1 || rig.catchers[0].destroyed != 0 {
		t.Fatalf("close catcher state = %+v", rig.catchers)
	}
	if island.catcher == nil || island.catcherShown {
		t.Fatal("failed SetLayer(Top) did not leave catcher hidden and retained")
	}

	// Retrying while Top still fails keeps overlayActive set.
	island.applyAction(islandAction{invalidate: true})
	if !island.overlayActive {
		t.Fatal("failed sync retry cleared overlayActive")
	}
	if len(rig.layers) != 3 || rig.layers[2] != wl.LayerTop {
		t.Fatalf("failed sync retry layers = %v", rig.layers)
	}

	// Once Top succeeds, overlayActive clears and the catcher stays hidden.
	failTop = false
	island.applyAction(islandAction{invalidate: true})
	if island.overlayActive {
		t.Fatal("successful SetLayer(Top) retry left overlayActive set")
	}
	if len(rig.layers) != 4 || rig.layers[3] != wl.LayerTop {
		t.Fatalf("successful sync retry layers = %v", rig.layers)
	}
	if rig.catchers[0].hides != 1 || rig.catchers[0].destroyed != 0 {
		t.Fatalf("sync retry touched catcher hide/destroy: %+v", rig.catchers[0])
	}
}

func TestMediaViewOSDCoverRestoreAndCrossTierMorphSafety(t *testing.T) {
	rig := newPanelLifecycleRig(t, PanelMaskAll)
	island := rig.island
	var sizes [][2]int32
	island.setSizeFn = func(width, height int32) error {
		sizes = append(sizes, [2]int32{width, height})
		return nil
	}
	playing := MediaInfo{
		Title: "Track", Playing: true, Visible: true, CanControl: true, CanPlay: true, CanPause: true,
	}
	now := testBase
	island.SetMedia(playing, now)
	island.SetPanel(PanelMedia, now)
	if view := island.MediaView(); view.Compact || !view.Card {
		t.Fatalf("open media view = %+v, want card only", view)
	}
	select {
	case <-island.MediaViewChanges():
	default:
		t.Fatal("opening Media panel did not signal MediaViewChanges")
	}
	// OSD covers the open card without changing panel kind or catcher.
	osdAt := now.Add(100 * time.Millisecond)
	island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 60}, osdAt)
	if island.Mode() != ModeOSD || island.Panel() != PanelMedia {
		t.Fatalf("OSD over media = mode %v panel %v", island.Mode(), island.Panel())
	}
	if view := island.MediaView(); view.Compact || view.Card {
		t.Fatalf("OSD-covered view = %+v, want both hidden", view)
	}
	if rig.catchers[0].hides != 0 || !island.catcherShown {
		t.Fatal("OSD mutated catcher visibility")
	}
	select {
	case <-island.MediaViewChanges():
	default:
		t.Fatal("OSD coverage did not signal MediaViewChanges")
	}
	island.Tick(osdAt.Add(OSDHoldDuration))
	if island.Mode() != ModeExpanded || island.Panel() != PanelMedia {
		t.Fatalf("OSD restore = mode %v panel %v", island.Mode(), island.Panel())
	}
	if view := island.MediaView(); !view.Card {
		t.Fatalf("restored view = %+v, want card", view)
	}
	select {
	case <-island.MediaViewChanges():
	default:
		t.Fatal("OSD restore did not signal MediaViewChanges")
	}

	// Media -> Quick grows immediately to the 360x228 panel tier; the outgoing
	// 352 px shell fits with 4 px margins on each side.
	mediaAt := osdAt.Add(2 * time.Second)
	island.SetPanel(PanelMedia, mediaAt)
	island.Advance(mediaAt.Add(MorphDuration))
	if island.Tier() != TierExpanded {
		t.Fatalf("settled media tier = %v, want expanded", island.Tier())
	}
	quickAt := mediaAt.Add(2 * time.Second)
	island.SetPanel(PanelQuick, quickAt)
	if island.Tier() != TierPanel {
		t.Fatalf("Media->Quick tier = %v, want panel immediately", island.Tier())
	}
	if sizes[len(sizes)-1] != [2]int32{360, 228} {
		t.Fatalf("Media->Quick surface = %v, want 360x228", sizes[len(sizes)-1])
	}
	// The first morph frame's pill still fits inside the panel surface.
	island.Advance(quickAt.Add(MorphDuration / 4))
	phys := island.geom.PillRect(360, 228, 1)
	if phys.Width > 352 || phys.X < 4 || phys.X+phys.Width > 356 {
		t.Fatalf("outgoing media pill %+v does not fit 360 panel surface", phys)
	}
	island.Advance(quickAt.Add(MorphDuration))
	if island.Tier() != TierPanel {
		t.Fatalf("settled Quick tier = %v, want panel", island.Tier())
	}

	// Quick -> Media keeps the panel tier until the 352x148 morph settles, then
	// shrinks to the 368x160 expanded tier.
	backAt := quickAt.Add(2 * time.Second)
	island.SetPanel(PanelMedia, backAt)
	if island.Tier() != TierPanel {
		t.Fatalf("Quick->Media tier mid-morph = %v, want retained panel", island.Tier())
	}
	island.Advance(backAt.Add(MorphDuration / 2))
	island.Advance(backAt.Add(MorphDuration))
	if island.Tier() != TierExpanded {
		t.Fatalf("Quick->Media settled tier = %v, want expanded", island.Tier())
	}
	if sizes[len(sizes)-1] != [2]int32{368, 160} {
		t.Fatalf("Media tier surface = %v, want 368x160", sizes[len(sizes)-1])
	}

	// Interrupted Media -> Quick -> Media keeps a surface that fits the
	// outgoing shell and settles back on Expanded.
	interruptAt := backAt.Add(2 * time.Second)
	island.SetPanel(PanelQuick, interruptAt)
	island.Advance(interruptAt.Add(MorphDuration / 3))
	island.SetPanel(PanelMedia, interruptAt.Add(MorphDuration/3))
	if island.Tier() != TierPanel {
		t.Fatalf("interrupted morph tier = %v, want retained panel", island.Tier())
	}
	island.Advance(interruptAt.Add(MorphDuration / 2))
	island.Advance(interruptAt.Add(MorphDuration * 2))
	if island.Tier() != TierExpanded {
		t.Fatalf("interrupted morph settled tier = %v, want expanded", island.Tier())
	}

	// Media view ends with a Date/Info fallback that never exposes media hits,
	// while the lazy catcher still closes on click.
	island.SetMedia(MediaInfo{}, testBase)
	if hitsStep := targetPillForPanel(ModeExpanded, PanelMedia, 4, false, 0); hitsStep.w != 352 || hitsStep.h != 148 {
		t.Fatalf("media target = %+v", hitsStep)
	}
	island.onCatcherPress(wl.BtnLeft)
	if island.Panel() != PanelNone || island.catcherShown {
		t.Fatal("catcher click did not close media panel")
	}
}

func TestStaleMediaTransportHitsIgnoredOnQuick(t *testing.T) {
	island, counters := newGestureIsland(t, PanelMaskAll)
	island.SetPanel(PanelQuick, time.Now())
	island.hits = gestureHits(PanelMedia, true, false)

	island.onPress(25, 25, wl.BtnLeft, 1)
	island.onPress(45, 25, wl.BtnLeft, 1)
	island.onPress(65, 25, wl.BtnLeft, 1)
	if counters.mediaPrev != 0 || counters.mediaPlayPause != 0 || counters.mediaNext != 0 {
		t.Fatalf("stale Media transport hits fired on Quick: prev=%d play=%d next=%d",
			counters.mediaPrev, counters.mediaPlayPause, counters.mediaNext)
	}
	if island.Panel() != PanelQuick {
		t.Fatalf("stale transport hit changed Quick panel to %v", island.Panel())
	}

	island.onHover(25, 25, true)
	island.mu.Lock()
	hover := island.hover
	island.mu.Unlock()
	if hover != HitNone {
		t.Fatalf("hover over stale Media transport hit = %v, want none", hover)
	}

	// A non-media panel suppresses transport hits even with matching hit panel.
	island.hits = gestureHits(PanelQuick, true, false)
	island.onPress(45, 25, wl.BtnLeft, 1)
	if counters.mediaPlayPause != 0 || island.Panel() != PanelQuick {
		t.Fatalf("Quick transport hit fired or closed: play=%d panel=%v", counters.mediaPlayPause, island.Panel())
	}

	// A media panel with matching Media hits still dispatches transport.
	island.SetPanel(PanelMedia, time.Now())
	island.hits = gestureHits(PanelMedia, true, false)
	island.mu.Lock()
	island.state.Media = MediaInfo{
		Title: "Track", Playing: true, Visible: true,
		CanControl: true, CanPlay: true, CanPause: true,
	}
	island.mu.Unlock()
	island.onPress(45, 25, wl.BtnLeft, 1)
	if counters.mediaPlayPause != 1 {
		t.Fatalf("Media transport hit play=%d, want 1", counters.mediaPlayPause)
	}
}

func TestWallpaperPanelMaskMiddleClickKeyboardAndOSD(t *testing.T) {
	island, _ := newGestureIsland(t, PanelMaskMedia|PanelMaskWallpaper)
	var modes []uint32
	island.setKeyboardFn = func(mode uint32) { modes = append(modes, mode) }
	pressPill(island, wl.BtnRight)
	if island.Panel() != PanelNone {
		t.Fatalf("disabled Quick opened via right-click: %v", island.Panel())
	}
	pressPill(island, wl.BtnMiddle)
	if island.Panel() != PanelWallpaper {
		t.Fatalf("middle-click resting opened %v, want wallpaper", island.Panel())
	}
	if got := island.KeyboardMode(); got != wl.KeyboardExclusive {
		t.Fatalf("open wallpaper keyboard mode = %d, want exclusive", got)
	}
	// Expand while open preserves the carousel state, collapse closes it.
	if !island.SetExpanded(true, testBase.Add(time.Second)) || island.Panel() != PanelWallpaper {
		t.Fatal("expand did not preserve wallpaper panel")
	}
	island.SetPanel(PanelMedia, testBase.Add(2*time.Second))
	if island.KeyboardMode() != wl.KeyboardNone {
		t.Fatal("switch to Media retained exclusive keyboard")
	}
	pressPill(island, wl.BtnMiddle)
	if island.Panel() != PanelWallpaper || island.KeyboardMode() != wl.KeyboardExclusive {
		t.Fatalf("Media middle-click switch = panel %v keyboard %d", island.Panel(), island.KeyboardMode())
	}
	// OSD coverage preserves the underlying wallpaper panel and keyboard mode.
	island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 55}, testBase.Add(3*time.Second))
	if island.Mode() != ModeOSD || island.Panel() != PanelWallpaper {
		t.Fatalf("OSD over wallpaper = mode %v panel %v", island.Mode(), island.Panel())
	}
	if island.KeyboardMode() != wl.KeyboardExclusive {
		t.Fatal("OSD coverage released wallpaper keyboard eligibility")
	}
	demand := island.WallpaperDemand()
	if !demand.Open || demand.Visible {
		t.Fatalf("OSD-covered demand open=%v visible=%v, want open hidden", demand.Open, demand.Visible)
	}
	pressPill(island, wl.BtnMiddle)
	if island.Panel() != PanelNone || island.KeyboardMode() != wl.KeyboardNone {
		t.Fatalf("middle-click closed while OSD covered: panel=%v keyboard=%d", island.Panel(), island.KeyboardMode())
	}
	if len(modes) == 0 || modes[0] != wl.KeyboardExclusive {
		t.Fatalf("keyboard modes = %v", modes)
	}
}

func TestWallpaperCarouselStatePreservedAcrossOSDRestoreAndApplyPause(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "/pictures/charlie.png")
	wp := rig.wallpaper()
	rig.typeText("a")
	// Start a snap, then cover with OSD: motion stops at selected index.
	rig.key(wl.KeyEvent{Key: wl.KeyEscape}) // exit search (query cleared)
	rig.key(wl.KeyEvent{Key: wl.KeyRight})
	if !wp.animation.active {
		t.Fatal("Right key did not start snap")
	}
	rig.draw()
	rig.island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 50}, rig.clock.now)
	rig.island.mu.Lock()
	coveredPanel := rig.island.state.Panel()
	coveredMode := rig.island.state.Mode
	coveredActive := wp.animation.active
	rig.island.mu.Unlock()
	if coveredMode != ModeOSD || coveredPanel != PanelWallpaper || coveredActive {
		t.Fatalf("OSD coverage mode=%v panel=%v animation=%v", coveredMode, coveredPanel, coveredActive)
	}
	if demand := rig.island.WallpaperDemand(); !demand.Open || demand.Visible {
		t.Fatalf("covered demand open=%v visible=%v", demand.Open, demand.Visible)
	}
	// Keys and wheel are suppressed while covered.
	beforeIndex := wp.index
	rig.key(wl.KeyEvent{Key: wl.KeyRight})
	rig.island.onHorizontalScroll(0, 0, 1, true)
	if wp.index != beforeIndex {
		t.Fatalf("covered carousel moved to %d, want %d", wp.index, beforeIndex)
	}
	// OSD expiry reveals the retained carousel and hits immediately.
	rig.clock.now = rig.clock.now.Add(OSDHoldDuration)
	rig.island.Tick(rig.clock.now)
	if rig.island.Mode() != ModeExpanded || rig.island.Panel() != PanelWallpaper {
		t.Fatalf("after OSD expiry mode=%v panel=%v", rig.island.Mode(), rig.island.Panel())
	}
	if demand := rig.island.WallpaperDemand(); !demand.Open || !demand.Visible {
		t.Fatalf("restored demand open=%v visible=%v", demand.Open, demand.Visible)
	}
	rig.advance(MorphDuration)
	hits := rig.draw()
	if !hits.HasWallpaperSearch || hits.WallpaperCards[2].Width == 0 {
		t.Fatalf("restored carousel hits missing: %+v", hits)
	}
	// Interactive apply pauses inactivity until its result arrives.
	rig.island.callbacks.OnWallpaperApply = func(session, revision, applyID uint64, path string) {}
	center := hits.WallpaperCards[2]
	rig.island.onPress(center.X+center.Width/2, center.Y+10, wl.BtnLeft, 9)
	if !wp.applying {
		t.Fatal("apply request did not start")
	}
	rig.island.mu.Lock()
	paused := rig.island.state.panelPaused
	rig.island.mu.Unlock()
	if !paused {
		t.Fatal("active apply did not pause panel inactivity")
	}
	rig.clock.now = rig.clock.now.Add(ExpandedIdleDuration * 2)
	rig.island.Tick(rig.clock.now)
	if rig.island.Panel() != PanelWallpaper {
		t.Fatal("paused apply panel expired")
	}
	if !rig.island.SetWallpaperApplyResult(wp.session, wp.applyID, wp.selectedPath(), "", rig.clock.now) {
		t.Fatal("apply result rejected")
	}
	rig.island.mu.Lock()
	paused = rig.island.state.panelPaused
	rig.island.mu.Unlock()
	if paused {
		t.Fatal("apply completion left panel paused")
	}
}

func TestIslandCloseResetsLogicalKeyboardMode(t *testing.T) {
	island := newHeadlessIsland(testBase)
	island.enabledPanels = PanelMaskAll
	island.keyboardAttached = true
	island.setKeyboardFn = func(uint32) {}
	island.SetPanel(PanelWallpaper, testBase)
	if got := island.KeyboardMode(); got != wl.KeyboardExclusive {
		t.Fatalf("open wallpaper keyboard mode = %d, want exclusive", got)
	}
	island.Close()
	if got := island.KeyboardMode(); got != wl.KeyboardNone {
		t.Fatalf("Close keyboard mode = %d, want none", got)
	}
}

func TestWallpaperSearchExpirySwitchAndCatcherOutsideClose(t *testing.T) {
	rig := newWallpaperTestRig(t, 1, "/pictures/charlie.png")
	wp := rig.wallpaper()
	session := wp.session
	rig.typeText("b")
	rig.clock.now = rig.clock.now.Add(ExpandedIdleDuration * 3)
	rig.island.Tick(rig.clock.now)
	if rig.island.Panel() != PanelWallpaper {
		t.Fatal("paused search panel expired")
	}
	// Escape clears and exits search, resuming a fresh 8 s deadline.
	rig.key(wl.KeyEvent{Key: wl.KeyEscape})
	if wp.query != "" || wp.searching {
		t.Fatal("escape did not clear search")
	}
	deadline := rig.clock.now.Add(ExpandedIdleDuration)
	rig.island.Tick(deadline.Add(-time.Millisecond))
	if rig.island.Panel() != PanelWallpaper {
		t.Fatal("panel expired before resumed deadline")
	}
	rig.island.Tick(deadline)
	if rig.island.Panel() != PanelNone || rig.wallpaper() != nil {
		t.Fatal("resumed deadline did not close wallpaper panel")
	}
	if rig.island.WallpaperDemand().Session == session {
		t.Fatal("closing did not advance wallpaper session")
	}
	// Switching to another panel releases wallpaper state immediately.
	rig = newWallpaperTestRig(t, 1, "/pictures/charlie.png")
	firstSession := rig.wallpaper().session
	rig.typeText("a")
	rig.island.SetPanel(PanelMedia, rig.clock.now)
	if rig.wallpaper() != nil {
		t.Fatal("switch away retained wallpaper state")
	}
	if demand := rig.island.WallpaperDemand(); demand.Open || demand.Session == firstSession {
		t.Fatalf("switch away demand = open %v session %d (old %d)", demand.Open, demand.Session, firstSession)
	}
	if rig.island.KeyboardMode() != wl.KeyboardNone {
		t.Fatal("switch away retained keyboard mode")
	}
	// Reopening opens a fresh session and loading state.
	if got := rig.island.SetPanel(PanelWallpaper, rig.clock.now); got != PanelWallpaper {
		t.Fatal("reopen failed")
	}
	wp = rig.wallpaper()
	if wp == nil || wp.session == firstSession || wp.query != "" || wp.scanning != true {
		t.Fatalf("reopened state = %+v", wp)
	}

	// Outside click on the catcher closes wallpaper immediately.
	lifecycle := newPanelLifecycleRig(t, PanelMaskMedia|PanelMaskWallpaper)
	lifecycle.island.SetPanel(PanelWallpaper, testBase)
	if lifecycle.island.Panel() != PanelWallpaper {
		t.Fatal("lifecycle wallpaper open failed")
	}
	lifecycle.island.onCatcherPress(wl.BtnLeft)
	if lifecycle.island.Panel() != PanelNone || lifecycle.island.wallpaper != nil {
		t.Fatal("catcher outside click did not release wallpaper immediately")
	}
	if len(lifecycle.catchers) != 1 || lifecycle.catchers[0].hides != 1 {
		t.Fatalf("catcher state after wallpaper outside close = %+v", lifecycle.catchers)
	}
}

func TestCompactPressExpansionScrollOnlyAndTailAfterPress(t *testing.T) {
	island, counters := newGestureIsland(t, PanelMaskAll)
	island.faces = testFaces(t, 1)
	clock := &fakeClock{now: testBase}
	island.nowFn = clock.Now
	pixels := make([]byte, int(CompactWidth*CompactHeight*4))

	// Scroll-only on the compact clock never opens a panel or leaks sidebar
	// callbacks: positive X advances to Timer, negative X returns to Clock, and
	// negative X from Clock with no eligible media stays put.
	island.hits = gestureHits(PanelNone, false, false)
	island.onHorizontalScroll(50, 50, 1, true)
	if island.Panel() != PanelNone || island.Mode() != ModeTimer {
		t.Fatalf("positive flick from clock panel=%v mode=%v, want timer", island.Panel(), island.Mode())
	}
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	island.draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1)
	timerCX := island.hits.Pill.X + island.hits.Pill.Width/2
	timerCY := island.hits.Pill.Y + island.hits.Pill.Height/2
	island.onHorizontalScroll(timerCX, timerCY, -1, true)
	if island.Panel() != PanelNone || island.Mode() != ModeClock {
		t.Fatalf("negative flick from timer panel=%v mode=%v, want clock", island.Panel(), island.Mode())
	}
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	island.draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1)
	clockCX := island.hits.Pill.X + island.hits.Pill.Width/2
	clockCY := island.hits.Pill.Y + island.hits.Pill.Height/2
	island.onHorizontalScroll(clockCX, clockCY, -1, true)
	if island.Panel() != PanelNone || island.Mode() != ModeClock {
		t.Fatalf("negative flick from ineligible clock panel=%v mode=%v, want clock", island.Panel(), island.Mode())
	}
	if counters.workspace != 0 || counters.volume != 0 || counters.brightness != 0 ||
		counters.wallpaper != 0 || counters.notifications != 0 || counters.mediaNext != 0 ||
		counters.mediaPrev != 0 || counters.mediaPlayPause != 0 || counters.stop != 0 {
		t.Fatalf("horizontal compact scroll leaked callbacks: %+v", counters)
	}

	// Playing media: one flick maps positive X to Clock and negative X to
	// Media independent of magnitude; only the first delivery counts.
	playing := MediaInfo{
		Title: "Track", Artist: "Artist", Playing: true, Visible: true,
		Length: 100 * time.Second, CanControl: true, CanPlay: true, CanPause: true,
		TrackGeneration: 7,
	}
	island.SetMedia(playing, clock.now)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	island.draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1)
	if island.Mode() != ModeMedia || island.hits.Mode != ModeMedia || island.hits.Panel != PanelNone {
		t.Fatalf("media setup mode=%v hits=%v/%v", island.Mode(), island.hits.Mode, island.hits.Panel)
	}
	centerX := island.hits.Pill.X + island.hits.Pill.Width/2
	centerY := island.hits.Pill.Y + island.hits.Pill.Height/2
	island.onHorizontalScroll(centerX, centerY, 1, true)
	if island.Mode() != ModeClock || island.Panel() != PanelNone {
		t.Fatalf("positive first flick mode=%v panel=%v, want clock", island.Mode(), island.Panel())
	}
	// Tail deliveries and stale painted hits cannot change the view.
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	island.draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1)
	island.onHorizontalScroll(centerX, centerY, -1, false)
	if island.Mode() != ModeClock {
		t.Fatalf("non-first tail changed mode to %v", island.Mode())
	}
	island.onHorizontalScroll(0, 0, -1, true)
	if island.Mode() != ModeClock {
		t.Fatalf("outside-pill first flick changed mode to %v", island.Mode())
	}
	// Magnitude -3 still maps to Media on a single first delivery.
	island.onHorizontalScroll(centerX, centerY, -3, true)
	if island.Mode() != ModeMedia {
		t.Fatalf("negative first flick mode=%v, want media", island.Mode())
	}
	// Repeating the current destination is a no-op.
	island.onHorizontalScroll(centerX, centerY, -1, true)
	if island.Mode() != ModeMedia {
		t.Fatalf("repeated negative flick mode=%v", island.Mode())
	}

	// OSD and workspace coverage are ignored entirely; preference is unchanged.
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	island.draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1)
	island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 50}, clock.now)
	if island.Mode() != ModeOSD {
		t.Fatalf("OSD setup mode=%v", island.Mode())
	}
	island.onHorizontalScroll(centerX, centerY, 1, true)
	island.onHorizontalScroll(centerX, centerY, -1, true)
	if island.Mode() != ModeOSD {
		t.Fatalf("horizontal scroll over OSD changed mode to %v", island.Mode())
	}
	island.Tick(clock.now.Add(OSDHoldDuration))
	if island.Mode() != ModeMedia {
		t.Fatalf("after OSD expiry mode=%v, want media without pin", island.Mode())
	}
	clock.now = clock.now.Add(OSDHoldDuration + MorphDuration)
	island.Advance(clock.now)
	island.mu.Lock()
	if !island.state.clockPreferenceAt.IsZero() {
		island.mu.Unlock()
		t.Fatal("horizontal scroll during OSD set a Clock preference")
	}
	island.mu.Unlock()

	// A press expands immediately on press exactly once; an X tail after the
	// press cannot alter compact preference, and release/cancel are harmless.
	island.draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1)
	beforeChanges := len(counters.changes)
	island.onPress(centerX, centerY, wl.BtnLeft, 31)
	if island.Panel() != PanelMedia || island.Mode() != ModeExpanded {
		t.Fatalf("compact press panel=%v mode=%v, want expanded media before release", island.Panel(), island.Mode())
	}
	if len(counters.changes)-beforeChanges != 1 {
		t.Fatalf("compact press panel changes = %d, want once", len(counters.changes)-beforeChanges)
	}
	island.onHorizontalScroll(centerX, centerY, 1, true)
	island.onRelease(centerX, centerY, wl.BtnLeft, 31)
	island.onCancel(31)
	if island.Panel() != PanelMedia || len(counters.changes)-beforeChanges != 1 {
		t.Fatalf("release/cancel/tail changed expanded panel=%v changes=%d", island.Panel(), len(counters.changes)-beforeChanges)
	}
	island.SetPanel(PanelNone, clock.now)
	if island.Mode() != ModeMedia {
		t.Fatalf("panel close after press tail mode=%v, want media", island.Mode())
	}
	island.mu.Lock()
	prefZero := island.state.clockPreferenceAt.IsZero()
	island.mu.Unlock()
	if !prefZero {
		t.Fatal("horizontal tail after press set a Clock preference")
	}
}
