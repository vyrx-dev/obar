package island

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

var testBase = time.Date(2026, 12, 21, 12, 34, 0, 0, time.UTC)

func testFaces(t testing.TB, scale int32) *render.FaceSet {
	t.Helper()
	load := func(pattern string, size int32) *render.Face {
		face, err := render.LoadFace(pattern, float64(size*scale))
		if err != nil {
			t.Fatalf("load %s at %dpx: %v", pattern, size*scale, err)
		}
		return face
	}
	return &render.FaceSet{
		Primary:  load(theme.WorkspaceFontPattern, theme.FontSize),
		Bold:     load(theme.ModuleFontPattern, theme.FontSize),
		Fallback: load(theme.NerdFontPattern, theme.FontSize),
		Icon:     load(theme.NerdFontPattern, theme.ModuleIconSize),
		Large:    load(theme.NerdFontPattern, 16),
		Title:    load(theme.ModuleFontPattern, 13),
		Small:    load(theme.WorkspaceFontPattern, 11),
	}
}

func TestStatePriorityOrder(t *testing.T) {
	state := NewState()
	base := testBase
	if got := state.Tick(base); got != ModeClock {
		t.Fatalf("initial mode = %v, want clock", got)
	}
	// Seed silent OSD and workspace baselines.
	if state.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 30}, true, base) {
		t.Fatal("first volume reading showed the initial baseline")
	}
	state.SetWorkspaces([]Workspace{{ID: 1, Idx: 1, Label: "1", Focused: true, Active: true}}, base)

	if !state.SetMedia(MediaInfo{Title: "Track", Artist: "Artist", Playing: true, Visible: true}, base) {
		t.Fatal("media change not reported")
	}
	if state.Mode != ModeMedia {
		t.Fatalf("media mode = %v, want media", state.Mode)
	}

	now := base.Add(100 * time.Millisecond)
	state.SetWorkspaces([]Workspace{
		{ID: 1, Idx: 1, Label: "1"},
		{ID: 2, Idx: 2, Label: "2", Focused: true, Active: true},
	}, now)
	if state.Mode != ModeWorkspace {
		t.Fatalf("workspace mode = %v, want workspace", state.Mode)
	}

	now = now.Add(100 * time.Millisecond)
	state.ToggleExpanded(now)
	if state.Mode != ModeExpanded {
		t.Fatalf("expanded mode = %v, want expanded", state.Mode)
	}

	now = now.Add(100 * time.Millisecond)
	if !state.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 45}, true, now) {
		t.Fatal("volume change did not open OSD")
	}
	if state.Mode != ModeOSD {
		t.Fatalf("OSD mode = %v, want osd", state.Mode)
	}

	// OSD expires first and reveals the still-open expanded panel.
	if got := state.Tick(now.Add(OSDHoldDuration)); got != ModeExpanded {
		t.Fatalf("after OSD expiry mode = %v, want expanded", got)
	}
	// Expanded expiry reveals media because the workspace pulse already ended.
	if got := state.Tick(now.Add(ExpandedIdleDuration)); got != ModeMedia {
		t.Fatalf("after expanded expiry mode = %v, want media", got)
	}
	state.SetMedia(MediaInfo{}, now.Add(ExpandedIdleDuration))
	if state.Mode != ModeClock {
		t.Fatalf("without media mode = %v, want clock", state.Mode)
	}
}

func TestObserveOSDSuppressesInitialBaselineAndExpiresExactly(t *testing.T) {
	state := NewState()
	base := testBase
	// Brightness and volume each have their own initial baseline.
	if state.ObserveOSD(OSDLevel{Kind: OSDBrightness, Percent: 60}, true, base) {
		t.Fatal("brightness baseline showed OSD")
	}
	if state.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 40}, true, base) {
		t.Fatal("volume baseline showed OSD")
	}
	if state.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 40}, true, base.Add(time.Second)) {
		t.Fatal("unchanged volume showed OSD")
	}
	if !state.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 40, Muted: true}, true, base.Add(2*time.Second)) {
		t.Fatal("mute change did not show OSD")
	}
	deadline := base.Add(2*time.Second + OSDHoldDuration)
	if state.Mode != ModeOSD {
		t.Fatalf("mode = %v, want osd", state.Mode)
	}
	if state.Tick(deadline.Add(-time.Nanosecond)) != ModeOSD {
		t.Fatal("OSD expired before its exact 1.6 s deadline")
	}
	if state.Tick(deadline) != ModeClock {
		t.Fatal("OSD did not expire exactly at its deadline")
	}
	if _, ok := state.NextExpiry(); ok {
		t.Fatal("resting Clock state still reported a hold expiry")
	}
	// Unavailable readings never count as a change or show OSD.
	if state.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 99}, false, deadline.Add(time.Second)) {
		t.Fatal("unavailable reading showed OSD")
	}
}

func TestWorkspacePulseOnlyOnFocusedChange(t *testing.T) {
	state := NewState()
	base := testBase
	state.SetWorkspaces([]Workspace{{ID: 1, Idx: 1, Label: "1", Focused: true}}, base)
	if state.Mode != ModeClock {
		t.Fatalf("baseline workspace changed mode to %v", state.Mode)
	}
	// A list-only change keeps the same focus and must not pulse.
	state.SetWorkspaces([]Workspace{
		{ID: 1, Idx: 1, Label: "1", Focused: true},
		{ID: 2, Idx: 2, Label: "2", Urgent: true},
	}, base.Add(time.Second))
	if state.Mode != ModeClock {
		t.Fatalf("unfocused list change pulsed workspace: %v", state.Mode)
	}
	state.SetWorkspaces([]Workspace{
		{ID: 1, Idx: 1, Label: "1"},
		{ID: 2, Idx: 2, Label: "2", Focused: true},
	}, base.Add(2*time.Second))
	if state.Mode != ModeWorkspace {
		t.Fatalf("focus change mode = %v, want workspace", state.Mode)
	}
	deadline := base.Add(2*time.Second + WorkspacePulseDuration)
	if state.Tick(deadline.Add(-time.Nanosecond)) != ModeWorkspace {
		t.Fatal("workspace pulse ended early")
	}
	if state.Tick(deadline) != ModeClock {
		t.Fatal("workspace pulse did not end at its exact 1.4 s deadline")
	}
}

func TestExpandedHoldIdleTimeoutAndTouch(t *testing.T) {
	state := NewState()
	base := testBase
	if !state.ToggleExpanded(base) {
		t.Fatal("first toggle did not expand")
	}
	if state.Mode != ModeExpanded {
		t.Fatalf("mode = %v, want expanded", state.Mode)
	}
	if deadline, ok := state.NextExpiry(); !ok || !deadline.Equal(base.Add(ExpandedIdleDuration)) {
		t.Fatalf("expanded deadline = %v ok=%v, want %v", deadline, ok, base.Add(ExpandedIdleDuration))
	}
	if !state.TouchExpanded(base.Add(3 * time.Second)) {
		t.Fatal("touch did not refresh the deadline")
	}
	want := base.Add(3*time.Second + ExpandedIdleDuration)
	if deadline, ok := state.NextExpiry(); !ok || !deadline.Equal(want) {
		t.Fatalf("touched deadline = %v ok=%v, want %v", deadline, ok, want)
	}
	if state.Tick(want.Add(-time.Nanosecond)) != ModeExpanded {
		t.Fatal("expanded collapsed before touched deadline")
	}
	if state.Tick(want) != ModeClock {
		t.Fatal("expanded did not auto-collapse at the touched deadline")
	}
	if _, ok := state.NextExpiry(); ok {
		t.Fatal("expired expanded state reported a deadline")
	}
	if !state.ToggleExpanded(want.Add(time.Second)) {
		t.Fatal("toggle did not reopen expanded")
	}
	if state.ToggleExpanded(want.Add(2 * time.Second)) {
		t.Fatal("second toggle did not collapse expanded")
	}
	if state.Mode != ModeClock {
		t.Fatalf("collapsed mode = %v, want clock", state.Mode)
	}
}

func TestNextExpiryReturnsEarliestActiveHold(t *testing.T) {
	state := NewState()
	base := testBase
	state.ObserveOSD(OSDLevel{Kind: OSDBrightness, Percent: 50}, true, base)
	state.SetWorkspaces([]Workspace{{ID: 1, Idx: 1, Label: "1", Focused: true}}, base)
	// Resting in Media with no holds still reports no timer.
	state.SetMedia(MediaInfo{Title: "Track", Visible: true, Playing: true}, base)
	if _, ok := state.NextExpiry(); ok {
		t.Fatal("resting Media reported a hold expiry")
	}
	if !state.ObserveOSD(OSDLevel{Kind: OSDBrightness, Percent: 70}, true, base) {
		t.Fatal("brightness change did not open OSD")
	}
	osdDeadline := base.Add(OSDHoldDuration)
	state.SetWorkspaces([]Workspace{
		{ID: 1, Idx: 1, Label: "1"},
		{ID: 2, Idx: 2, Label: "2", Focused: true},
	}, base.Add(100*time.Millisecond))
	workspaceDeadline := base.Add(100*time.Millisecond + WorkspacePulseDuration)
	if workspaceDeadline.After(osdDeadline) {
		t.Fatal("test setup expected workspace deadline before OSD deadline")
	}
	if deadline, ok := state.NextExpiry(); !ok || !deadline.Equal(workspaceDeadline) {
		t.Fatalf("next expiry = %v ok=%v, want workspace deadline %v", deadline, ok, workspaceDeadline)
	}
	if state.Tick(workspaceDeadline) != ModeOSD {
		t.Fatalf("expiring workspace under OSD changed mode to %v, want osd", state.Mode)
	}
	if deadline, ok := state.NextExpiry(); !ok || !deadline.Equal(osdDeadline) {
		t.Fatalf("next expiry after workspace = %v ok=%v, want OSD deadline %v", deadline, ok, osdDeadline)
	}
	if state.Tick(osdDeadline) != ModeMedia {
		t.Fatalf("after both holds expired mode = %v, want media", state.Mode)
	}
	if _, ok := state.NextExpiry(); ok {
		t.Fatal("resting Media after expiry reported a deadline")
	}
}

func TestRecordingToggleAndIdentityReplacement(t *testing.T) {
	state := NewState()
	state.Tick(testBase)
	active := RecordingState{Active: true, PID: 42, StartTicks: 99}
	if !state.SetRecording(active, testBase) || !state.Recording || state.RecordingInfo != active {
		t.Fatal("recording did not turn on with identity")
	}
	if state.SetRecording(active, testBase) {
		t.Fatal("unchanged recording reported a change")
	}
	replacement := RecordingState{Active: true, PID: 43, StartTicks: 100}
	if !state.SetRecording(replacement, testBase) || state.RecordingInfo != replacement {
		t.Fatal("same-active replacement did not refresh painted identity")
	}
	noIdentity := RecordingState{Active: true}
	if !state.SetRecording(noIdentity, testBase) || !state.Recording || state.RecordingInfo != noIdentity {
		t.Fatal("missing identity did not stay active")
	}
	if !state.SetRecording(RecordingState{}, testBase) || state.Recording || state.RecordingInfo != (RecordingState{}) {
		t.Fatal("recording did not turn off and clear identity")
	}
	if state.SetRecording(RecordingState{}, testBase) {
		t.Fatal("inactive unchanged recording reported a change")
	}
}

func TestGeometryMorphUsesEaseOutQuintAndSettles(t *testing.T) {
	var geometry Geometry
	if geometry.SetMode(ModeClock, testBase) {
		t.Fatal("first SetMode should snap, not animate")
	}
	if geometry.W != ClockPillWidth || geometry.H != CompactPillHeight {
		t.Fatalf("clock geometry = %.2fx%.2f", geometry.W, geometry.H)
	}
	if geometry.StepAt(testBase) {
		t.Fatal("settled clock reported animating")
	}
	if !geometry.SetMode(ModeMedia, testBase) {
		t.Fatal("clock->media did not start a morph")
	}
	if geometry.W != ClockPillWidth || geometry.H != CompactPillHeight {
		t.Fatalf("morph start geometry = %.2fx%.2f, want clock start", geometry.W, geometry.H)
	}
	mid := testBase.Add(MorphDuration / 2)
	if !geometry.StepAt(mid) {
		t.Fatal("mid-morph reported settled")
	}
	progress := render.EaseOutQuint(0.5)
	wantW := ClockPillWidth + (MediaPillWidth-ClockPillWidth)*progress
	if math.Abs(geometry.W-wantW) > 1e-9 {
		t.Fatalf("mid width = %.6f, want %.6f", geometry.W, wantW)
	}
	if math.Abs(geometry.H-CompactPillHeight) > 1e-9 {
		t.Fatalf("mid height = %.6f, want compact", geometry.H)
	}
	end := testBase.Add(MorphDuration)
	if geometry.StepAt(end) {
		t.Fatal("morph still animating at its duration")
	}
	if geometry.W != MediaPillWidth || geometry.H != CompactPillHeight || geometry.Animating() {
		t.Fatalf("settled geometry = %.2fx%.2f animating=%v", geometry.W, geometry.H, geometry.Animating())
	}
}

func TestGeometryRetargetMidMorphDoesNotJump(t *testing.T) {
	var geometry Geometry
	geometry.SetMode(ModeClock, testBase)
	geometry.SetMode(ModeMedia, testBase)
	mid := testBase.Add(110 * time.Millisecond)
	geometry.StepAt(mid)
	beforeW, beforeH, beforeR := geometry.W, geometry.H, geometry.Radius
	if !geometry.SetMode(ModeOSD, mid) {
		t.Fatal("retarget did not start a morph")
	}
	if geometry.W != beforeW || geometry.H != beforeH || geometry.Radius != beforeR {
		t.Fatalf("retarget jumped from %.3fx%.3f r%.3f to %.3fx%.3f r%.3f",
			beforeW, beforeH, beforeR, geometry.W, geometry.H, geometry.Radius)
	}
	if !geometry.StepAt(mid.Add(10 * time.Millisecond)) {
		t.Fatal("retargeted morph reported settled")
	}
	if geometry.StepAt(mid.Add(MorphDuration)) {
		t.Fatal("retargeted morph did not settle")
	}
	if geometry.W != OSDPillWidth || geometry.Mode != ModeOSD {
		t.Fatalf("retargeted target = %.2f mode=%v, want %.2f osd", geometry.W, geometry.Mode, OSDPillWidth)
	}
}

func TestPillRectCenteredAtTopMarginAcrossScales(t *testing.T) {
	var geometry Geometry
	geometry.SetMode(ModeClock, testBase)
	got := geometry.PillRect(CompactWidth, CompactHeight, 1)
	want := wl.InputRect{X: (CompactWidth - int32(ClockPillWidth)) / 2, Y: TopMargin, Width: int32(ClockPillWidth), Height: int32(CompactPillHeight)}
	if got != want {
		t.Fatalf("1x clock pill = %+v, want %+v", got, want)
	}
	got = geometry.PillRect(CompactWidth*2, CompactHeight*2, 2)
	want = wl.InputRect{X: (CompactWidth*2 - int32(ClockPillWidth)*2) / 2, Y: TopMargin * 2, Width: int32(ClockPillWidth) * 2, Height: int32(CompactPillHeight) * 2}
	if got != want {
		t.Fatalf("2x clock pill = %+v, want %+v", got, want)
	}
	geometry.SetMode(ModeExpanded, testBase)
	geometry.StepAt(testBase.Add(MorphDuration))
	got = geometry.PillRect(ExpandedWidth, ExpandedHeight, 1)
	want = wl.InputRect{X: (ExpandedWidth - int32(ExpandedPillWidth)) / 2, Y: TopMargin, Width: int32(ExpandedPillWidth), Height: int32(ExpandedPillHeight)}
	if got != want {
		t.Fatalf("expanded pill = %+v, want %+v", got, want)
	}
	if got.Y+got.Height+TopMargin != ExpandedHeight {
		t.Fatalf("expanded pill vertical margins are not symmetric: %+v", got)
	}
	blur := geometry.BlurRects(ExpandedWidth, ExpandedHeight, 1)
	if len(blur) == 0 {
		t.Fatal("expanded blur rects are empty")
	}
	for _, rect := range blur {
		if rect.X < got.X || rect.Y < got.Y || rect.X+rect.Width > got.X+got.Width || rect.Y+rect.Height > got.Y+got.Height {
			t.Fatalf("blur rect %+v escapes pill %+v", rect, got)
		}
	}
}

func newHeadlessIsland(base time.Time) *Island {
	state := NewState()
	state.Tick(base)
	geometry := NewGeometry()
	geometry.SetMode(ModeClock, base)
	return &Island{
		state:            state,
		geom:             geometry,
		tier:             TierCompact,
		expiries:         make(chan struct{}, 1),
		mediaViewChanges: make(chan struct{}, 1),
		paintScale:       1,
	}
}

func stopHeadlessIsland(t *testing.T, island *Island) {
	t.Helper()
	t.Cleanup(func() {
		island.mu.Lock()
		if island.timer != nil {
			island.timer.Stop()
			island.timer = nil
		}
		island.mu.Unlock()
	})
}

func TestTierSwitchesOnlyOnExpandAndAfterCollapseSettles(t *testing.T) {
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	if island.Tier() != TierCompact {
		t.Fatalf("initial tier = %v, want compact", island.Tier())
	}
	// Compact morphs stay in the compact tier.
	island.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 25}, true, testBase) // baseline
	island.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 45}, true, testBase.Add(10*time.Millisecond))
	if island.Mode() != ModeOSD {
		t.Fatalf("mode = %v, want osd", island.Mode())
	}
	if island.Tier() != TierCompact {
		t.Fatal("compact Clock->OSD morph changed the tier")
	}
	island.Advance(testBase.Add(10*time.Millisecond + MorphDuration))
	if island.Tier() != TierCompact {
		t.Fatal("compact OSD morph changed the tier")
	}

	expandAt := testBase.Add(2 * time.Second)
	if !island.ToggleExpanded(expandAt) {
		t.Fatal("toggle did not expand")
	}
	if island.Tier() != TierExpanded {
		t.Fatal("expand did not upgrade to expanded tier immediately")
	}
	if !island.Advance(expandAt.Add(MorphDuration / 2)) {
		t.Fatal("expanded morph settled early")
	}
	if island.Tier() != TierExpanded {
		t.Fatal("expanded tier changed mid-morph")
	}
	island.Advance(expandAt.Add(MorphDuration))
	if island.Tier() != TierExpanded {
		t.Fatal("settled expanded panel lost its tier")
	}

	collapseAt := expandAt.Add(500 * time.Millisecond)
	if island.ToggleExpanded(collapseAt) {
		t.Fatal("second toggle did not collapse")
	}
	if island.Mode() != ModeClock {
		t.Fatalf("after collapse mode = %v, want clock", island.Mode())
	}
	if island.Tier() != TierExpanded {
		t.Fatal("tier shrank before the collapse morph started")
	}
	if !island.Advance(collapseAt.Add(MorphDuration / 2)) {
		t.Fatal("collapse morph settled early")
	}
	if island.Tier() != TierExpanded {
		t.Fatal("tier shrank before the collapse morph settled")
	}
	if island.Advance(collapseAt.Add(MorphDuration)) {
		t.Fatal("collapse morph still reported animating at duration")
	}
	if island.Tier() != TierCompact {
		t.Fatalf("tier after settled collapse = %v, want compact", island.Tier())
	}
}

func TestExpandedStaysExpandedTierUnderOSD(t *testing.T) {
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	island.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 25}, true, testBase)
	island.ToggleExpanded(testBase.Add(100 * time.Millisecond))
	if island.Tier() != TierExpanded {
		t.Fatal("expand did not set expanded tier")
	}
	osdAt := testBase.Add(200 * time.Millisecond)
	island.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 60}, true, osdAt)
	if island.Mode() != ModeOSD {
		t.Fatalf("mode = %v, want osd", island.Mode())
	}
	if island.Tier() != TierExpanded {
		t.Fatal("expanded tier dropped while OSD overlaid an open panel")
	}
	island.Advance(osdAt.Add(MorphDuration))
	if island.Tier() != TierExpanded {
		t.Fatal("expanded tier dropped after compact OSD morph settled while panel still open")
	}
	island.Tick(osdAt.Add(OSDHoldDuration))
	if island.Mode() != ModeExpanded {
		t.Fatalf("after OSD expiry mode = %v, want expanded", island.Mode())
	}
	if island.Tier() != TierExpanded {
		t.Fatal("returning from OSD to expanded changed tier")
	}
}

func targetFrame(mode Mode, now time.Time) Frame {
	target := targetPill(mode)
	return Frame{
		Mode:       mode,
		Now:        now,
		PillW:      target.w,
		PillH:      target.h,
		PillRadius: target.r,
	}
}

func TestDrawHitTestingRecordingDotAndExpandedControls(t *testing.T) {
	now := testBase
	clockTarget := targetPillForPanel(ModeClock, PanelNone, 4, true, 0)
	if clockTarget.w != 76 || clockTarget.h != 28 {
		t.Fatalf("recording clock target = %.0fx%.0f, want 76x28", clockTarget.w, clockTarget.h)
	}
	for _, scale := range []int32{1, 2} {
		faces := testFaces(t, scale)
		width, height := CompactWidth*scale, CompactHeight*scale
		stride := width * 4
		pixels := make([]byte, int(stride*height))
		clock := targetFrame(ModeClock, now)
		clock.Recording = true
		clock.RecordingPID = 77
		clock.RecordingStartTicks = 999
		clock.PillW, clock.PillH, clock.PillRadius = clockTarget.w, clockTarget.h, clockTarget.r
		hits := Draw(pixels, width, height, stride, scale, clock, faces)
		if !hits.HasRecording || hits.RecordingPID != 77 || hits.RecordingStartTicks != 999 {
			t.Fatalf("scale %d compact recording hit = %+v", scale, hits)
		}
		pill := hits.Pill
		if pill.Width != int32(clockTarget.w) {
			t.Fatalf("scale %d recording clock pill width = %d, want %d", scale, pill.Width, int32(clockTarget.w))
		}
		centerX := pill.X + pill.Width - theme.IslandCompactRecordingInset
		centerY := pill.Y + pill.Height/2
		half := theme.IslandCompactRecordingHitSize / 2
		want := wl.InputRect{X: centerX - half, Y: centerY - half, Width: theme.IslandCompactRecordingHitSize, Height: theme.IslandCompactRecordingHitSize}
		if hits.Recording != want {
			t.Fatalf("scale %d recording hit = %+v, want %+v", scale, hits.Recording, want)
		}
		if got := hits.TargetAt(centerX, centerY); got != HitRecording {
			t.Fatalf("scale %d dot centre hit = %v, want HitRecording", scale, got)
		}
		if got := hits.TargetAt(pill.X+pill.Width/2, pill.Y+pill.Height/2); got != HitPill {
			t.Fatalf("scale %d clock centre hit = %v, want HitPill", scale, got)
		}
		if got := hits.TargetAt(0, 0); got != HitNone {
			t.Fatalf("scale %d outside point hit = %v, want none", scale, got)
		}
		dotX := int(centerX * scale)
		dotY := int(centerY * scale)
		off := dotY*int(stride) + dotX*4
		dot := theme.RecordingDot
		if pixels[off] != dot.B || pixels[off+1] != dot.G || pixels[off+2] != dot.R || pixels[off+3] != dot.A {
			t.Fatalf("scale %d dot pixel = %v, want BGRA(%d,%d,%d,%d)", scale, pixels[off:off+4], dot.B, dot.G, dot.R, dot.A)
		}
	}

	// Compact dot is painted only on the four compact visual modes.
	for _, mode := range []Mode{ModeClock, ModeMedia, ModeWorkspace, ModeOSD} {
		faces := testFaces(t, 1)
		pixels := make([]byte, int(CompactWidth*CompactHeight*4))
		target := targetPillForPanel(mode, PanelNone, 4, true, 0)
		frame := Frame{
			Mode: mode, Now: now, Recording: true, RecordingPID: 7, RecordingStartTicks: 8,
			OSD:           OSDLevel{Kind: OSDVolume, Percent: 50},
			Media:         MediaInfo{Title: "Track", Artist: "Artist", Playing: true, Visible: true},
			WorkspaceDots: [maxCompactWorkspaces]WorkspaceDot{}, WorkspaceDotCount: 4, WorkspaceSelected: 1,
			PillW: target.w, PillH: target.h, PillRadius: target.r,
		}
		hits := Draw(pixels, CompactWidth, CompactHeight, CompactWidth*4, 1, frame, faces)
		if !hits.HasRecording {
			t.Fatalf("%v compact mode missing recording dot hit", mode)
		}
	}

	// Expanded media has transport/seek hits and no recording hit; pixels and
	// hits are identical with recording on or off.
	faces := testFaces(t, 1)
	expanded := targetFrame(ModeExpanded, now)
	expanded.Media = MediaInfo{Title: "A very long track title that must be ellipsized cleanly", Artist: "Artist", Playing: true, Visible: true}
	expandedPixels := make([]byte, int(ExpandedWidth*ExpandedHeight*4))
	withRecording := expanded
	withRecording.Recording = true
	hits := Draw(expandedPixels, ExpandedWidth, ExpandedHeight, ExpandedWidth*4, 1, withRecording, faces)
	if !hits.HasTransport || !hits.HasSeek || hits.HasRecording {
		t.Fatalf("expanded hit rects transport=%v seek=%v recording=%v", hits.HasTransport, hits.HasSeek, hits.HasRecording)
	}
	for name, check := range map[string]struct {
		rect wl.InputRect
		want HitTarget
	}{
		"prev":      {hits.Prev, HitPrev},
		"playPause": {hits.PlayPause, HitPlayPause},
		"next":      {hits.Next, HitNext},
	} {
		if check.rect.Width <= 0 || check.rect.Height <= 0 {
			t.Fatalf("%s hit rect is empty: %+v", name, check.rect)
		}
		cx := check.rect.X + check.rect.Width/2
		cy := check.rect.Y + check.rect.Height/2
		if got := hits.TargetAt(cx, cy); got != check.want {
			t.Fatalf("%s centre hit = %v, want %v", name, got, check.want)
		}
	}
	gapX := hits.Prev.X + hits.Prev.Width + 2
	gapY := hits.Prev.Y + hits.Prev.Height/2
	if got := hits.TargetAt(gapX, gapY); got != HitPill {
		t.Fatalf("transport gap hit = %v, want pill", got)
	}
	if hits.TargetAt(ExpandedWidth-1, ExpandedHeight-1) != HitNone {
		t.Fatal("expanded surface corner hit a target")
	}
	withoutPixels := make([]byte, len(expandedPixels))
	withoutRecording := expanded
	withoutRecording.Recording = false
	withoutHits := Draw(withoutPixels, ExpandedWidth, ExpandedHeight, ExpandedWidth*4, 1, withoutRecording, faces)
	if hits != withoutHits {
		t.Fatalf("expanded hits changed with recording on/off: %+v vs %+v", hits, withoutHits)
	}
	if !bytes.Equal(expandedPixels, withoutPixels) {
		t.Fatal("expanded pixels changed with recording on/off")
	}
}

func TestCompactRecordingDotClickIdentityReplacementAndNoExtraTimer(t *testing.T) {
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	clock := &fakeClock{now: testBase}
	island.nowFn = clock.Now
	island.faces = testFaces(t, 1)
	island.enabledPanels = PanelMaskAll
	island.setSizeFn = func(int32, int32) error { return nil }
	island.invalidateFn = func() {}
	type stopCall struct {
		pid   int
		ticks uint64
	}
	var calls []stopCall
	island.callbacks = Callbacks{OnStopRecordingInstance: func(pid int, ticks uint64) {
		calls = append(calls, stopCall{pid, ticks})
	}}
	if !island.SetRecording(RecordingState{Active: true, PID: 77, StartTicks: 999}, clock.now) {
		t.Fatal("recording dot did not appear")
	}
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	island.mu.Lock()
	if island.timer != nil {
		island.mu.Unlock()
		t.Fatal("recording dot armed an extra second timer")
	}
	island.mu.Unlock()
	width, height := CompactWidth, CompactHeight
	pixels := make([]byte, int(width*height*4))
	island.draw(pixels, width, height, width*4, 1)
	island.mu.Lock()
	hits := island.hits
	island.mu.Unlock()
	if !hits.HasRecording || hits.RecordingPID != 77 || hits.RecordingStartTicks != 999 {
		t.Fatalf("painted recording hit = %+v", hits)
	}
	cx := hits.Recording.X + hits.Recording.Width/2
	cy := hits.Recording.Y + hits.Recording.Height/2
	island.onPress(cx, cy, wl.BtnLeft, 1)
	if len(calls) != 0 {
		t.Fatalf("dot press stopped before release: %+v", calls)
	}
	if island.Panel() != PanelNone {
		t.Fatalf("dot press expanded panel %v", island.Panel())
	}
	island.onRelease(cx, cy, wl.BtnLeft, 1)
	if len(calls) != 1 || calls[0] != (stopCall{77, 999}) {
		t.Fatalf("dot release calls = %+v, want one targeted request", calls)
	}
	island.onCancel(1)
	island.onRelease(cx, cy, wl.BtnLeft, 1)
	if len(calls) != 1 {
		t.Fatalf("release/cancel repeated dot stop: %+v", calls)
	}

	// Replacement refreshes painted identity; before repaint the old hit is
	// rejected, after repaint the new identity dispatches.
	if !island.SetRecording(RecordingState{Active: true, PID: 88, StartTicks: 1000}, clock.now) {
		t.Fatal("replacement identity did not report a change")
	}
	island.onPress(cx, cy, wl.BtnLeft, 2)
	island.onRelease(cx, cy, wl.BtnLeft, 2)
	if len(calls) != 1 {
		t.Fatalf("stale painted identity dispatched: %+v", calls)
	}
	island.draw(pixels, width, height, width*4, 1)
	island.mu.Lock()
	hits = island.hits
	island.mu.Unlock()
	if hits.RecordingPID != 88 || hits.RecordingStartTicks != 1000 {
		t.Fatalf("repainted hit identity = %+v", hits)
	}
	island.onPress(hits.Recording.X+hits.Recording.Width/2, hits.Recording.Y+hits.Recording.Height/2, wl.BtnLeft, 3)
	island.onRelease(hits.Recording.X+hits.Recording.Width/2, hits.Recording.Y+hits.Recording.Height/2, wl.BtnLeft, 3)
	if len(calls) != 2 || calls[1] != (stopCall{88, 1000}) {
		t.Fatalf("replacement dot press calls = %+v", calls)
	}

	// Unknown identity still paints the dot but never dispatches.
	if !island.SetRecording(RecordingState{Active: true}, clock.now) {
		t.Fatal("unknown identity did not update recording state")
	}
	island.draw(pixels, width, height, width*4, 1)
	island.mu.Lock()
	hits = island.hits
	island.mu.Unlock()
	if !hits.HasRecording {
		t.Fatal("unknown identity hid the recording dot")
	}
	island.onPress(hits.Recording.X+hits.Recording.Width/2, hits.Recording.Y+hits.Recording.Height/2, wl.BtnLeft, 4)
	island.onRelease(hits.Recording.X+hits.Recording.Width/2, hits.Recording.Y+hits.Recording.Height/2, wl.BtnLeft, 4)
	if len(calls) != 2 {
		t.Fatalf("unknown identity dispatched stop: %+v", calls)
	}

	// Expanded panel recording updates do not force a repaint.
	if !island.SetRecording(RecordingState{Active: true, PID: 99, StartTicks: 1001}, clock.now) {
		t.Fatal("setup identity not set")
	}
	island.SetPanel(PanelMedia, clock.now)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	invalidations := 0
	island.invalidateFn = func() { invalidations++ }
	if !island.SetRecording(RecordingState{Active: true, PID: 100, StartTicks: 1002}, clock.now) {
		t.Fatal("expanded recording replacement not recorded")
	}
	if invalidations != 0 {
		t.Fatalf("expanded recording update invalidated %d times", invalidations)
	}
}

func assertPixelsTransparentOutside(t *testing.T, pixels []byte, width, height, stride int32, rect wl.InputRect) {
	t.Helper()
	for y := int32(0); y < height; y++ {
		for x := int32(0); x < width; x++ {
			inside := x >= rect.X && x < rect.X+rect.Width && y >= rect.Y && y < rect.Y+rect.Height
			if inside {
				continue
			}
			off := int(y)*int(stride) + int(x)*4
			if pixels[off] != 0 || pixels[off+1] != 0 || pixels[off+2] != 0 || pixels[off+3] != 0 {
				t.Fatalf("ghost pixel at (%d,%d): %v", x, y, pixels[off:off+4])
			}
		}
	}
}

func TestDrawPixelsPillExteriorAndZeroGhostAfterShrink(t *testing.T) {
	faces := testFaces(t, 1)
	frame := targetFrame(ModeClock, testBase)
	frame.Recording = true
	stride := CompactWidth * 4
	pixels := make([]byte, int(stride*CompactHeight))
	hits := Draw(pixels, CompactWidth, CompactHeight, stride, 1, frame, faces)
	inside := 0
	for y := int32(0); y < CompactHeight; y++ {
		for x := int32(0); x < CompactWidth; x++ {
			alpha := pixels[y*stride+x*4+3]
			if hits.Pill.X <= x && x < hits.Pill.X+hits.Pill.Width && hits.Pill.Y <= y && y < hits.Pill.Y+hits.Pill.Height {
				if alpha != 0 {
					inside++
				}
			}
		}
	}
	if inside == 0 {
		t.Fatal("compact pill drew no non-empty pixels")
	}
	assertPixelsTransparentOutside(t, pixels, CompactWidth, CompactHeight, stride, hits.Pill)
	if pixels[3] != 0 {
		t.Fatal("surface corner pixel is not transparent")
	}

	// Draw an expanded frame, then a compact frame into the same expanded-tier
	// buffer before shrinking: every pixel outside the small pill must be gone.
	expanded := targetFrame(ModeExpanded, testBase)
	expanded.Recording = true
	expanded.Media = MediaInfo{Title: "Track", Artist: "Artist", Playing: true, Visible: true}
	expandedStride := ExpandedWidth * 4
	expandedPixels := make([]byte, int(expandedStride*ExpandedHeight))
	expandedHits := Draw(expandedPixels, ExpandedWidth, ExpandedHeight, expandedStride, 1, expanded, faces)
	assertPixelsTransparentOutside(t, expandedPixels, ExpandedWidth, ExpandedHeight, expandedStride, expandedHits.Pill)

	compactInExpanded := targetFrame(ModeClock, testBase)
	compactInExpanded.Recording = true
	compactHits := Draw(expandedPixels, ExpandedWidth, ExpandedHeight, expandedStride, 1, compactInExpanded, faces)
	if compactHits.Pill.Width != hits.Pill.Width || compactHits.Pill.Height != hits.Pill.Height {
		t.Fatalf("compact pill in expanded buffer = %+v, want size %+v", compactHits.Pill, hits.Pill)
	}
	assertPixelsTransparentOutside(t, expandedPixels, ExpandedWidth, ExpandedHeight, expandedStride, compactHits.Pill)

	// And on the freshly allocated compact tier buffer.
	shrinkPixels := make([]byte, int(stride*CompactHeight))
	shrinkHits := Draw(shrinkPixels, CompactWidth, CompactHeight, stride, 1, compactInExpanded, faces)
	assertPixelsTransparentOutside(t, shrinkPixels, CompactWidth, CompactHeight, stride, shrinkHits.Pill)
}

func TestDraw2xTransparentExteriorAndMidMorphClip(t *testing.T) {
	faces := testFaces(t, 2)
	var geometry Geometry
	geometry.SetMode(ModeClock, testBase)
	geometry.SetMode(ModeExpanded, testBase)
	geometry.StepAt(testBase.Add(MorphDuration / 2))
	frame := Frame{
		Mode:       ModeExpanded,
		Now:        testBase.Add(MorphDuration / 2),
		Recording:  true,
		Media:      MediaInfo{Title: strings.Repeat("Long title ", 6), Artist: "Artist", Playing: true, Visible: true},
		PillW:      geometry.W,
		PillH:      geometry.H,
		PillRadius: geometry.Radius,
	}
	width := ExpandedWidth * 2
	height := ExpandedHeight * 2
	stride := width * 4
	pixels := make([]byte, int(stride*height))
	hits := Draw(pixels, width, height, stride, 2, frame, faces)
	physicalPill := geometry.PillRect(width, height, 2)
	assertPixelsTransparentOutside(t, pixels, width, height, stride, physicalPill)
	if hits.Pill.Width <= 0 || hits.Pill.Height <= 0 {
		t.Fatalf("2x morph hit pill empty: %+v", hits.Pill)
	}
	centerOff := int(physicalPill.Y+physicalPill.Height/2)*int(stride) + int(physicalPill.X+physicalPill.Width/2)*4
	if pixels[centerOff+3] == 0 {
		t.Fatal("2x mid-morph pill has no pixels at its centre")
	}

	// Specifically verify the exterior 2x expanded frame too.
	full := targetFrame(ModeExpanded, testBase)
	full.Media = frame.Media
	full.Recording = true
	fullPixels := make([]byte, int(ExpandedWidth*2*ExpandedHeight*2*4))
	fullHits := Draw(fullPixels, ExpandedWidth*2, ExpandedHeight*2, ExpandedWidth*2*4, 2, full, faces)
	if fullHits.Pill.Width != int32(ExpandedPillWidth) || fullHits.Pill.Height != int32(ExpandedPillHeight) {
		t.Fatalf("2x expanded hit pill = %+v", fullHits.Pill)
	}
	fullPhysical := pillPhysicalRect(ExpandedPillWidth, ExpandedPillHeight, ExpandedWidth*2, ExpandedHeight*2, 2)
	assertPixelsTransparentOutside(t, fullPixels, ExpandedWidth*2, ExpandedHeight*2, ExpandedWidth*2*4, fullPhysical)
}

func TestOSDPalettePreservesMuteAndAmplifiedSemantics(t *testing.T) {
	if fill, fg := osdPalette(OSDLevel{Percent: 50}); fill != theme.AccentForeground || fg != theme.OSDForeground {
		t.Fatalf("normal OSD palette = %v/%v, want accent/normal", fill, fg)
	}
	if fill, fg := osdPalette(OSDLevel{Percent: 50, Muted: true}); fill != theme.OSDForegroundMuted || fg != theme.OSDForegroundMuted {
		t.Fatalf("muted OSD palette = %v/%v, want muted gray", fill, fg)
	}
	if fill, fg := osdPalette(OSDLevel{Percent: 150}); fill != theme.OSDAmplifiedForeground || fg != theme.OSDAmplifiedForeground {
		t.Fatalf("amplified OSD palette = %v/%v, want danger red", fill, fg)
	}
	if fill, fg := osdPalette(OSDLevel{Percent: 150, Muted: true}); fill != theme.OSDForegroundMuted || fg != theme.OSDForegroundMuted {
		t.Fatalf("muted amplified OSD palette = %v/%v, mute must win", fill, fg)
	}
	if theme.RecordingDot != (color.RGBA{R: 0xd8, G: 0x84, B: 0x84, A: 0xff}) {
		t.Fatalf("RecordingDot = %v, want shared danger tone", theme.RecordingDot)
	}
	if osdBrightnessGlyph.r != theme.OSDBrightnessGlyph || osdVolumeGlyph.r != theme.OSDVolumeGlyph || osdMuteGlyph.r != theme.OSDMuteGlyph {
		t.Fatal("island OSD glyph constants drifted from theme glyphs")
	}
}

func TestDrawAllModesNonEmptyAtBothScales(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		faces := testFaces(t, scale)
		frames := []Frame{
			func() Frame {
				f := targetFrame(ModeClock, testBase)
				f.Recording = true
				return f
			}(),
			func() Frame {
				f := targetFrame(ModeWorkspace, testBase)
				f.Workspaces = []Workspace{
					{ID: 1, Idx: 1, Label: "1"},
					{ID: 2, Idx: 2, Label: "2", Focused: true, Active: true},
					{ID: 3, Idx: 3, Label: "3", Urgent: true},
				}
				f.Recording = true
				return f
			}(),
			func() Frame {
				f := targetFrame(ModeMedia, testBase)
				f.Media = MediaInfo{Title: "A long song title that should ellipsize inside the compact media pill", Playing: true, Visible: true}
				f.Recording = true
				return f
			}(),
			func() Frame {
				f := targetFrame(ModeOSD, testBase)
				f.OSD = OSDLevel{Kind: OSDVolume, Percent: 150}
				f.Recording = true
				return f
			}(),
			func() Frame {
				f := targetFrame(ModeExpanded, testBase)
				f.Media = MediaInfo{Title: "Title", Artist: "Artist", Playing: true, Visible: true}
				f.Recording = true
				f.Hover = HitPlayPause
				return f
			}(),
		}
		for _, frame := range frames {
			width := CompactWidth * scale
			height := CompactHeight * scale
			if frame.Mode == ModeExpanded {
				width = ExpandedWidth * scale
				height = ExpandedHeight * scale
			}
			stride := width * 4
			pixels := make([]byte, int(stride*height))
			hits := Draw(pixels, width, height, stride, scale, frame, faces)
			nonEmpty := 0
			for i := 3; i < len(pixels); i += 4 {
				if pixels[i] != 0 {
					nonEmpty++
				}
			}
			if nonEmpty == 0 {
				t.Fatalf("mode %v scale %d drew nothing", frame.Mode, scale)
			}
			physical := pillPhysicalRect(frame.PillW, frame.PillH, width, height, scale)
			assertPixelsTransparentOutside(t, pixels, width, height, stride, physical)
			if hits.Pill.Width <= 0 || hits.Pill.Height <= 0 {
				t.Fatalf("mode %v scale %d hit pill empty: %+v", frame.Mode, scale, hits.Pill)
			}
		}
	}
}

func TestShowOSDOpensImmediatelyAndBaselineDoesNotClobberActiveOSD(t *testing.T) {
	state := NewState()
	state.Tick(testBase)

	// First brightness change from a pre-baselined watcher must open OSD immediately.
	if !state.ShowOSD(OSDLevel{Kind: OSDBrightness, Percent: 72}, testBase.Add(10*time.Millisecond)) {
		t.Fatal("first ShowOSD did not trigger OSD")
	}
	if state.Mode != ModeOSD || state.OSD.Kind != OSDBrightness || state.OSD.Percent != 72 {
		t.Fatalf("state after ShowOSD = (%v, %+v), want brightness 72%%", state.Mode, state.OSD)
	}

	// Seeding audio's silent baseline while brightness OSD is visible must not
	// overwrite the displayed brightness OSD.
	if state.ObserveOSD(OSDLevel{Kind: OSDVolume, Percent: 50}, true, testBase.Add(20*time.Millisecond)) {
		t.Fatal("silent audio baseline unexpectedly triggered OSD")
	}
	if state.Mode != ModeOSD || state.OSD.Kind != OSDBrightness || state.OSD.Percent != 72 {
		t.Fatalf("active OSD clobbered by other source baseline: (%v, %+v)", state.Mode, state.OSD)
	}
}

func TestTierReconciliationRetriesFailedSetSize(t *testing.T) {
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)

	failNext := true
	var calls []wl.InputRect
	island.setSizeFn = func(width, height int32) error {
		calls = append(calls, wl.InputRect{Width: width, Height: height})
		if failNext {
			failNext = false
			return errors.New("transient resize failure")
		}
		return nil
	}
	island.invalidateFn = func() {}

	island.ToggleExpanded(testBase.Add(10 * time.Millisecond))
	if island.Tier() != TierExpanded {
		t.Fatalf("desired tier = %v, want expanded", island.Tier())
	}
	if island.AppliedTier() != TierCompact {
		t.Fatalf("applied tier after failed SetSize = %v, want compact", island.AppliedTier())
	}

	// Next update must retry SetSize and converge appliedTier to TierExpanded.
	island.Advance(testBase.Add(20 * time.Millisecond))
	if island.AppliedTier() != TierExpanded {
		t.Fatalf("applied tier after retry = %v, want expanded", island.AppliedTier())
	}
	if len(calls) != 2 {
		t.Fatalf("SetSize calls = %d (%+v), want 2", len(calls), calls)
	}
}

func TestDrawBlurInputSharePaintedGeometrySnapshot(t *testing.T) {
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	island.faces = testFaces(t, 1)
	island.SetExternalPacing(true)

	// Start a Clock -> OSD morph and advance halfway.
	island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 60}, testBase)
	island.Advance(testBase.Add(MorphDuration / 2))

	width, height := CompactWidth, CompactHeight
	pixels := make([]byte, int(width*height*4))
	island.draw(pixels, width, height, width*4, 1)
	expectedRect := island.paintedGeom.PillRect(width, height, 1)

	// Mutate live geometry after draw() before blurRegion/inputRegion run.
	island.mu.Lock()
	island.geom.SetMode(ModeExpanded, testBase.Add(MorphDuration))
	island.geom.StepAt(testBase.Add(2 * MorphDuration))
	island.mu.Unlock()

	inputRects := island.inputRegion(width, height, 1)
	if len(inputRects) != 1 || inputRects[0] != expectedRect {
		t.Fatalf("inputRegion = %+v, want painted frame rect %+v", inputRects, expectedRect)
	}
	oldOpacity := theme.SurfaceOpacity.Swap(uint32(theme.SurfaceOpacityOpaque - 20))
	defer theme.SurfaceOpacity.Store(oldOpacity)
	blurRects := island.blurRegion(width, height, 1)
	wantBlur := island.paintedGeom.BlurRects(width, height, 1)
	if len(blurRects) != len(wantBlur) {
		t.Fatalf("blurRegion len = %d, want painted frame len %d", len(blurRects), len(wantBlur))
	}
}

func TestAdvanceInvalidatesFinalSettledFrame(t *testing.T) {
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	invalidations := 0
	island.setSizeFn = func(width, height int32) error { return nil }
	island.invalidateFn = func() { invalidations++ }

	island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 60}, testBase)
	invalidations = 0
	// Advance directly past MorphDuration so animating transitions true -> false.
	if island.Advance(testBase.Add(MorphDuration + 10*time.Millisecond)) {
		t.Fatal("Advance reported still animating past MorphDuration")
	}
	if invalidations != 1 {
		t.Fatalf("invalidations on final settled frame = %d, want 1", invalidations)
	}
	// Calling Advance again once already settled should not invalidate.
	island.Advance(testBase.Add(MorphDuration + 20*time.Millisecond))
	if invalidations != 1 {
		t.Fatalf("extra invalidation after already settled: %d", invalidations)
	}
}

func TestClosePreventsTimerRearm(t *testing.T) {
	island := newHeadlessIsland(testBase)
	island.Close()

	island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 75}, testBase.Add(10*time.Millisecond))
	island.ToggleExpanded(testBase.Add(20 * time.Millisecond))
	island.Tick(testBase.Add(30 * time.Millisecond))
	island.Advance(testBase.Add(40 * time.Millisecond))

	island.mu.Lock()
	timer := island.timer
	island.mu.Unlock()
	if timer != nil {
		t.Fatal("mutators after Close() rearmed the hold timer")
	}
}

func newInstrumentedHeadlessIsland(base time.Time) (*Island, *int) {
	island := newHeadlessIsland(base)
	invalidations := 0
	island.setSizeFn = func(width, height int32) error { return nil }
	island.invalidateFn = func() { invalidations++ }
	return island, &invalidations
}

func TestRefreshForcesRepaintOnlyWhenClockVisible(t *testing.T) {
	tests := []struct {
		name string
		mode Mode
		set  func(island *Island, now time.Time)
	}{
		{
			name: "clock",
			mode: ModeClock,
		},
		{
			name: "media",
			mode: ModeMedia,
			set: func(island *Island, now time.Time) {
				island.SetMedia(MediaInfo{Title: "Track", Artist: "Artist", Playing: true, Visible: true}, now)
			},
		},
		{
			name: "osd",
			mode: ModeOSD,
			set: func(island *Island, now time.Time) {
				island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 60}, now)
			},
		},
		{
			name: "workspace",
			mode: ModeWorkspace,
			set: func(island *Island, now time.Time) {
				island.SetWorkspaces([]Workspace{{ID: 1, Idx: 1, Label: "1", Focused: true}}, now)
				island.SetWorkspaces([]Workspace{
					{ID: 1, Idx: 1, Label: "1"},
					{ID: 2, Idx: 2, Label: "2", Focused: true, Active: true},
				}, now.Add(10*time.Millisecond))
			},
		},
		{
			name: "expanded",
			mode: ModeExpanded,
			set: func(island *Island, now time.Time) {
				island.ToggleExpanded(now)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			island, invalidations := newInstrumentedHeadlessIsland(testBase)
			stopHeadlessIsland(t, island)
			if test.set != nil {
				test.set(island, testBase)
			}
			if got := island.Mode(); got != test.mode {
				t.Fatalf("mode = %v, want %v", got, test.mode)
			}
			*invalidations = 0

			island.Refresh(testBase.Add(20 * time.Millisecond))

			want := 0
			if test.mode == ModeClock || test.mode == ModeExpanded {
				want = 1
			}
			if *invalidations != want {
				t.Fatalf("Refresh in %v invalidated %d times, want %d", test.mode, *invalidations, want)
			}
		})
	}
}

func TestSetWorkspacesHiddenSnapsWithoutAnimationOrInvalidate(t *testing.T) {
	tests := []struct {
		name string
		mode Mode
		set  func(island *Island, now time.Time)
	}{
		{
			name: "osd",
			mode: ModeOSD,
			set: func(island *Island, now time.Time) {
				island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 60}, now)
			},
		},
		{
			name: "expanded",
			mode: ModeExpanded,
			set: func(island *Island, now time.Time) {
				island.ToggleExpanded(now)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			island, invalidations := newInstrumentedHeadlessIsland(testBase)
			stopHeadlessIsland(t, island)
			test.set(island, testBase)
			island.Advance(testBase.Add(MorphDuration))
			if island.Mode() != test.mode {
				t.Fatalf("mode = %v, want %v", island.Mode(), test.mode)
			}
			if island.Animating() {
				t.Fatal("setup left the pill animating")
			}

			island.SetWorkspaces([]Workspace{{ID: 1, Idx: 1, Label: "1", Focused: true, Active: true}},
				testBase.Add(MorphDuration+10*time.Millisecond))
			*invalidations = 0

			next := []Workspace{
				{ID: 1, Idx: 1, Label: "1"},
				{ID: 2, Idx: 2, Label: "2", Focused: true, Active: true},
			}
			if !island.SetWorkspaces(next, testBase.Add(MorphDuration+20*time.Millisecond)) {
				t.Fatal("changed workspace snapshot was not reported")
			}
			if island.Mode() != test.mode {
				t.Fatalf("mode after hidden workspace update = %v, want %v", island.Mode(), test.mode)
			}
			if island.Animating() {
				t.Fatal("hidden workspace update started an animation")
			}
			if *invalidations != 0 {
				t.Fatalf("hidden workspace update invalidated %d times", *invalidations)
			}
			island.mu.Lock()
			defer island.mu.Unlock()
			if island.geom.wsAnimating {
				t.Fatal("hidden workspace update left wsAnimating set")
			}
			for index, workspace := range next {
				if got, want := island.geom.WorkspaceDots[index], workspaceDotTarget(workspace); got != want {
					t.Fatalf("dot %d = %+v, want snapped target %+v", index, got, want)
				}
			}
		})
	}
}

func TestCompactMediaCentersTitleAndFallsBackToArtist(t *testing.T) {
	var geometry Geometry
	geometry.SetMode(ModeMedia, testBase)
	m := metricsFor(Frame{
		Mode:       ModeMedia,
		PillW:      geometry.W,
		PillH:      geometry.H,
		PillRadius: geometry.Radius,
	}, CompactWidth, 1)
	layout := layoutCompactMedia(m)
	if !layout.fits || !layout.showTitle || !layout.showEQ || !layout.showArtwork {
		t.Fatalf("compact layout did not fit: %+v", layout)
	}
	if layout.title.x+layout.title.w/2 != m.pillX+110 {
		t.Fatalf("compact title center = %.2f, want %.2f", layout.title.x+layout.title.w/2, m.pillX+110)
	}
	media := MediaInfo{Artist: "Brad Sucks", Playing: true, Visible: true, Title: ""}
	if got := mediaPrimaryLabel(media); got != "Brad Sucks" {
		t.Fatalf("compact playing fallback label = %q", got)
	}
	// Intermediate shell width suppresses compact content until slots fit.
	narrow := m
	narrow.pillW = 150
	if layoutCompactMedia(narrow).fits {
		t.Fatal("compact content claimed to fit in a 150 px shell")
	}

	// Paused playback returns to the resting clock.
	state := NewState()
	state.Tick(testBase)
	state.SetMedia(MediaInfo{Title: "Track", Artist: "Artist", Playing: true, Visible: true}, testBase)
	if state.Mode != ModeMedia {
		t.Fatalf("playing media mode = %v", state.Mode)
	}
	state.SetMedia(MediaInfo{Title: "Track", Artist: "Artist", Paused: true, Visible: true}, testBase)
	if state.Mode != ModeClock {
		t.Fatalf("paused media mode = %v, want resting clock", state.Mode)
	}
}

func TestExpandedMediaDateInfoFallbackAndHits(t *testing.T) {
	faces := testFaces(t, 1)
	frame := targetFrame(ModeExpanded, testBase)
	width, height := ExpandedWidth, ExpandedHeight
	stride := width * 4
	pixels := make([]byte, int(stride*height))

	// Date/Info fallback is identical with recording on or off and exposes no
	// media or recording hits.
	withRecording := frame
	withRecording.Recording = true
	hits := Draw(pixels, width, height, stride, 1, withRecording, faces)
	if hits.HasTransport || hits.HasSeek || hits.HasRecording {
		t.Fatalf("Date/Info fallback hits transport=%v seek=%v recording=%v", hits.HasTransport, hits.HasSeek, hits.HasRecording)
	}
	nonEmpty := 0
	for i := 3; i < len(pixels); i += 4 {
		if pixels[i] != 0 {
			nonEmpty++
		}
	}
	if nonEmpty == 0 {
		t.Fatal("Date/Info fallback drew nothing")
	}
	if hits.TargetAt(hits.Pill.X+hits.Pill.Width/2, hits.Pill.Y+hits.Pill.Height-1) == HitNone {
		t.Fatal("pill background not hit in Date/Info fallback")
	}
	offPixels := make([]byte, len(pixels))
	offHits := Draw(offPixels, width, height, stride, 1, frame, faces)
	if hits != offHits || !bytes.Equal(pixels, offPixels) {
		t.Fatal("Date/Info fallback changed with recording on/off")
	}

	// Visible media keeps transport and seek hit rects non-overlapping and
	// inside the pill, with no recording hit even when recording is active.
	frame.Media = MediaInfo{
		Title: "Track", Artist: "Artist", Album: "Album", Playing: true, Visible: true,
		Length: 4*time.Minute + 56*time.Second, CanControl: true, CanPlay: true, CanPause: true,
		CanGoNext: true, CanGoPrevious: true, CanSeek: true, TrackGeneration: 3,
	}
	frame.MediaPosKnown = true
	frame.MediaPosition = 93 * time.Second
	frame.Recording = true
	hits = Draw(pixels, width, height, stride, 1, frame, faces)
	if !hits.HasTransport || !hits.HasSeek || hits.HasRecording || !hits.SeekEnabled || hits.MediaGeneration != 3 {
		t.Fatalf("media hits = %+v", hits)
	}
	rects := []wl.InputRect{hits.Prev, hits.PlayPause, hits.Next, hits.Seek}
	for i := 0; i < len(rects); i++ {
		rect := rects[i]
		if rect.Width <= 0 || rect.Height <= 0 {
			t.Fatalf("hit rect %d empty: %+v", i, rect)
		}
		if rect.X < hits.Pill.X || rect.Y < hits.Pill.Y ||
			rect.X+rect.Width > hits.Pill.X+hits.Pill.Width || rect.Y+rect.Height > hits.Pill.Y+hits.Pill.Height {
			t.Fatalf("hit rect %d %+v escapes pill %+v", i, rect, hits.Pill)
		}
		for j := i + 1; j < len(rects); j++ {
			if rectsOverlap(rect, rects[j]) {
				t.Fatalf("hit rects overlap: %+v and %+v", rect, rects[j])
			}
		}
	}
	if hits.Seek != (wl.InputRect{
		X: 64 + (ExpandedWidth-int32(theme.IslandMediaWidth))/2, Y: TopMargin + theme.IslandMediaSeekY,
		Width: theme.IslandMediaTrackWidth, Height: theme.IslandMediaSeekHeight,
	}) || hits.Track != (wl.InputRect{
		X: 64 + (ExpandedWidth-int32(theme.IslandMediaWidth))/2, Y: TopMargin + theme.IslandMediaTrackY,
		Width: theme.IslandMediaTrackWidth, Height: theme.IslandMediaTrackHeight,
	}) {
		t.Fatalf("seek/track geometry = %+v / %+v", hits.Seek, hits.Track)
	}
	for _, check := range []struct {
		rect wl.InputRect
		want HitTarget
	}{
		{hits.Prev, HitPrev},
		{hits.PlayPause, HitPlayPause},
		{hits.Next, HitNext},
		{hits.Seek, HitSeek},
	} {
		if got := hits.TargetAt(check.rect.X+check.rect.Width/2, check.rect.Y+check.rect.Height/2); got != check.want {
			t.Fatalf("hit = %v, want %v", got, check.want)
		}
	}
}

func rectsOverlap(a, b wl.InputRect) bool {
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func TestExpandedMediaReducedDurationSlotAndLongDurations(t *testing.T) {
	faces := testFaces(t, 1)
	frame := targetFrame(ModeExpanded, testBase)
	frame.Media = MediaInfo{
		Title: strings.Repeat("非常长的Unicode歌曲标题 ", 8), Artist: "Artist · Album", Album: "Album",
		Playing: true, Visible: true, Length: 12*time.Hour + 34*time.Minute + 56*time.Second,
		CanControl: true, CanPlay: true, CanPause: true, CanSeek: true, TrackGeneration: 1,
	}
	frame.MediaPosKnown = true
	frame.MediaPosition = 11*time.Hour + 22*time.Minute + 33*time.Second
	width, height := ExpandedWidth, ExpandedHeight
	pixels := make([]byte, int(width*height*4))
	hits := Draw(pixels, width, height, width*4, 1, frame, faces)
	if hits.Seek.Width < theme.IslandMediaTrackMinWidth {
		t.Fatalf("long duration track width = %d, want >= %d", hits.Seek.Width, theme.IslandMediaTrackMinWidth)
	}
	if hits.Seek.X+hits.Seek.Width+theme.IslandMediaTimestampGap > hits.Pill.X+hits.Pill.Width-theme.IslandMediaElapsedX {
		t.Fatalf("reduced timeline escaped card: seek=%+v pill=%+v", hits.Seek, hits.Pill)
	}
	// Both surface opacity modes and missing optional faces render safely.
	oldOpacity := theme.SurfaceOpacity.Swap(uint32(theme.SurfaceOpacityDimmed))
	defer theme.SurfaceOpacity.Store(oldOpacity)
	for _, scale := range []int32{1, 2, 3} {
		scaledFaces := testFaces(t, scale)
		scaledFaces.Title = nil
		scaledFaces.Small = nil
		scaledFaces.Large = nil
		scaledFaces.Icon = nil
		w, h := ExpandedWidth*scale, ExpandedHeight*scale
		stride := w * 4
		buf := make([]byte, int(stride*h))
		drawHits := Draw(buf, w, h, stride, scale, frame, scaledFaces)
		physical := pillPhysicalRect(frame.PillW, frame.PillH, w, h, scale)
		assertPixelsTransparentOutside(t, buf, w, h, stride, physical)
		nonEmpty := 0
		for index := 3; index < len(buf); index += 4 {
			if buf[index] != 0 {
				nonEmpty++
			}
		}
		if nonEmpty == 0 {
			t.Fatalf("scale %d expanded media drew nothing", scale)
		}
		// Missing optional faces must still report hits.
		if !drawHits.HasTransport || !drawHits.HasSeek {
			t.Fatalf("scale %d missing optional faces dropped hits: %+v", scale, drawHits)
		}
	}
}

func newScrubIsland(t *testing.T) (*Island, *gestureCounters, *[]struct {
	position   time.Duration
	generation uint64
	seekOpID   uint64
}) {
	t.Helper()
	island, counters := newGestureIsland(t, PanelMaskAll)
	var seeks []struct {
		position   time.Duration
		generation uint64
		seekOpID   uint64
	}
	island.callbacks.OnMediaSeek = func(position time.Duration, generation, seekOpID uint64) bool {
		seeks = append(seeks, struct {
			position   time.Duration
			generation uint64
			seekOpID   uint64
		}{position, generation, seekOpID})
		return true
	}
	island.hits = gestureHits(PanelMedia, true, false)
	island.hits.Pill = wl.InputRect{X: 0, Y: 0, Width: 352, Height: 148}
	island.hits.Seek = wl.InputRect{X: 64, Y: 72, Width: 224, Height: 24}
	island.hits.Track = wl.InputRect{X: 64, Y: 81, Width: 224, Height: 6}
	island.hits.HasSeek = true
	island.hits.SeekEnabled = true
	island.hits.MediaGeneration = 7
	island.hits.Prev = wl.InputRect{X: 100, Y: 102, Width: 40, Height: 36}
	island.hits.PlayPause = wl.InputRect{X: 156, Y: 102, Width: 40, Height: 36}
	island.hits.Next = wl.InputRect{X: 212, Y: 102, Width: 40, Height: 36}
	island.mu.Lock()
	island.state.Media = MediaInfo{
		Title: "Track", Playing: true, Visible: true, Length: 100 * time.Second,
		CanControl: true, CanPlay: true, CanPause: true, CanGoNext: true, CanGoPrevious: true,
		CanSeek: true, TrackGeneration: 7,
	}
	island.mu.Unlock()
	island.SetPanel(PanelMedia, time.Now())
	return island, counters, &seeks
}

func TestSeekScrubEndpointsReleaseOnlyCancelAndIdleRestore(t *testing.T) {
	island, _, seeks := newScrubIsland(t)

	// Left press starts preview only, pauses idle expiry, and arms no seek yet.
	island.onPress(64, 80, wl.BtnLeft, 11)
	if len(*seeks) != 0 {
		t.Fatalf("press submitted seek: %+v", *seeks)
	}
	island.mu.Lock()
	if !island.scrub.active || island.scrub.pressID != 11 || island.scrub.elapsed != 0 {
		island.mu.Unlock()
		t.Fatal("seek press did not begin at track start")
	}
	island.mu.Unlock()
	if _, ok := island.state.NextExpiry(); ok {
		t.Fatal("scrub capture did not pause panel idle expiry")
	}

	// Motion clamps to the right endpoint and back-to-back same preview
	// coordinates do not cause redundant invalidations.
	island.invalidateFn = func() {}
	island.onMotion(64+223, 80, 11)
	island.mu.Lock()
	firstFraction := island.scrub.fraction
	firstElapsed := island.scrub.elapsed
	island.mu.Unlock()
	if firstFraction != 1 || firstElapsed != 100*time.Second {
		t.Fatalf("right endpoint = fraction %.3f elapsed %v, want 1/100s", firstFraction, firstElapsed)
	}
	invalidations := 0
	island.invalidateFn = func() { invalidations++ }
	island.onMotion(64+223, 80, 11)
	if invalidations != 0 {
		t.Fatalf("unchanged preview motion invalidated %d times", invalidations)
	}
	// Stale release press IDs are ignored.
	island.onRelease(64+100, 80, wl.BtnLeft, 99)
	if len(*seeks) != 0 {
		t.Fatalf("stale release submitted seek: %+v", *seeks)
	}

	// Release submits exactly one seek and resumes the eight-second timeout.
	releaseAt := time.Now()
	island.onRelease(64+223, 80, wl.BtnLeft, 11)
	if len(*seeks) != 1 || (*seeks)[0].position != 100*time.Second || (*seeks)[0].generation != 7 {
		t.Fatalf("release seeks = %+v, want one 100s gen7", *seeks)
	}
	if got, ok := island.state.NextExpiry(); !ok || got.Before(releaseAt.Add(ExpandedIdleDuration-time.Second)) {
		t.Fatalf("panel timeout after release = %v (ok=%v), want about %v", got, ok, releaseAt.Add(ExpandedIdleDuration))
	}
	island.mu.Lock()
	if !island.scrub.pending || island.scrub.active {
		island.mu.Unlock()
		t.Fatalf("release scrub state active=%v pending=%v, want false/true", island.scrub.active, island.scrub.pending)
	}
	island.mu.Unlock()
	if !island.CompleteMediaSeek(7, (*seeks)[0].seekOpID, 2, 100*time.Second, true, time.Now(), time.Now()) {
		t.Fatal("successful seek completion rejected")
	}
	island.mu.Lock()
	if island.scrub.pending || !island.position.known || island.position.position != 100*time.Second {
		island.mu.Unlock()
		t.Fatalf("completed seek state scrub=%+v anchor=%+v", island.scrub, island.position)
	}
	island.mu.Unlock()

	// Left press from x=64 maps to exact 0 fraction on release.
	island.onPress(64, 80, wl.BtnLeft, 12)
	island.onRelease(64, 80, wl.BtnLeft, 12)
	if len(*seeks) != 2 || (*seeks)[1].position != 0 {
		t.Fatalf("left endpoint release = %+v, want 0s", *seeks)
	}
	// Failed seek keeps the previously established anchor.
	if resync := island.FailMediaSeek(7, (*seeks)[1].seekOpID, time.Now()); !resync {
		t.Fatal("failed left endpoint seek did not request resync")
	}

	// Cancel discards preview, submits nothing, and restores panel timeout.
	beforeCancel := time.Now()
	island.onPress(64+100, 80, wl.BtnLeft, 13)
	island.onMotion(64+150, 80, 13)
	island.onCancel(13)
	if len(*seeks) != 2 {
		t.Fatalf("cancel submitted a seek: %+v", *seeks)
	}
	island.mu.Lock()
	if island.scrub.active || island.scrub.pending {
		island.mu.Unlock()
		t.Fatal("cancel left scrub capture active")
	}
	island.mu.Unlock()
	if got, ok := island.state.NextExpiry(); !ok || got.Before(beforeCancel.Add(ExpandedIdleDuration-time.Second)) {
		t.Fatalf("panel timeout after cancel = %v (ok=%v)", got, ok)
	}

	// Failure restores the previous anchor and requests one resync when visible.
	island.onPress(64+50, 80, wl.BtnLeft, 14)
	island.onRelease(64+50, 80, wl.BtnLeft, 14)
	if len(*seeks) != 3 {
		t.Fatalf("third seek = %+v", *seeks)
	}
	if resync := island.FailMediaSeek(7, (*seeks)[2].seekOpID, time.Now()); !resync {
		t.Fatal("seek failure did not request resync")
	}
	island.mu.Lock()
	if island.scrub.pending || !island.position.known || island.position.position != 100*time.Second {
		island.mu.Unlock()
		t.Fatalf("failed seek anchor = %+v scrub=%+v, want prior 100s", island.position, island.scrub)
	}
	island.mu.Unlock()
}

func TestDisabledControlsStaleGenerationsAndTrackChangeCancelScrub(t *testing.T) {
	island, counters, seeks := newScrubIsland(t)
	// Disabled transport and seek consume hits without dispatch or collapse.
	island.mu.Lock()
	island.state.Media.CanGoPrevious = false
	island.state.Media.CanSeek = false
	island.hits.SeekEnabled = false
	island.mu.Unlock()
	island.onPress(120, 120, wl.BtnLeft, 1)   // prev disabled
	island.onPress(64+100, 80, wl.BtnLeft, 2) // seek disabled
	if counters.mediaPrev != 0 || len(*seeks) != 0 || island.Panel() != PanelMedia {
		t.Fatalf("disabled controls dispatched or collapsed: prev=%d seeks=%d panel=%v", counters.mediaPrev, len(*seeks), island.Panel())
	}
	island.mu.Lock()
	if island.scrub.active || island.scrub.pending {
		island.mu.Unlock()
		t.Fatal("disabled seek press began scrub capture")
	}
	island.mu.Unlock()

	// Stale painted generation ignores transport presses.
	island.mu.Lock()
	island.state.Media.CanGoPrevious = true
	island.state.Media.CanSeek = true
	island.hits.SeekEnabled = true
	island.hits.MediaGeneration = 6
	island.mu.Unlock()
	island.onPress(120, 120, wl.BtnLeft, 3)
	if counters.mediaPrev != 0 {
		t.Fatal("stale generation transport dispatched")
	}

	// Enabled current-generation transport dispatches with the painted gen.
	island.hits.MediaGeneration = 7
	island.onPress(176, 120, wl.BtnLeft, 4)
	if counters.mediaPlayPause != 1 {
		t.Fatalf("playpause dispatch = %d, want 1", counters.mediaPlayPause)
	}

	// Track change cancels an active capture without submitting a seek.
	island.onPress(64+80, 80, wl.BtnLeft, 5)
	island.mu.Lock()
	active := island.scrub.active
	island.mu.Unlock()
	if !active {
		t.Fatal("scrub capture did not start")
	}
	next := MediaInfo{
		Title: "Next", Playing: true, Visible: true, Length: 100 * time.Second,
		CanControl: true, CanPlay: true, CanPause: true, CanSeek: true, TrackGeneration: 8,
	}
	island.SetMedia(next, time.Now())
	island.mu.Lock()
	if island.scrub.active || island.scrub.pending {
		island.mu.Unlock()
		t.Fatal("track change kept scrub capture")
	}
	island.mu.Unlock()
	if len(*seeks) != 0 {
		t.Fatalf("track change submitted seek: %+v", *seeks)
	}
}

func TestPaintedArtworkDrawsSmallAndLargeViewsAtAllScales(t *testing.T) {
	for _, scale := range []int32{1, 2, 3} {
		faces := testFaces(t, scale)
		largeSide := int(theme.IslandMediaArtSize * scale)
		smallSide := int(theme.IslandCompactArtSize * scale)
		large := makeTestNRGBA(largeSide)
		small := makeTestNRGBA(smallSide)
		art := &Artwork{Large: large, Small: small}

		compact := targetFrame(ModeMedia, testBase)
		compact.Media = MediaInfo{Title: "Track", Playing: true, Visible: true, TrackGeneration: 1}
		compact.Artwork = art
		cw, ch := CompactWidth*scale, CompactHeight*scale
		cpix := make([]byte, int(cw*ch*4))
		Draw(cpix, cw, ch, cw*4, scale, compact, faces)
		assertPixelsTransparentOutside(t, cpix, cw, ch, cw*4, pillPhysicalRect(compact.PillW, compact.PillH, cw, ch, scale))
		// The artwork slot contains non-background pixels from the opaque view.
		artRect := layoutCompactMedia(metricsFor(compact, cw, scale)).art.physical(scale)
		off := int(artRect.Y+artRect.Height/2)*int(cw*4) + int(artRect.X+artRect.Width/2)*4
		if cpix[off+3] == 0 {
			t.Fatalf("scale %d compact artwork centre transparent", scale)
		}

		expanded := targetFrame(ModeExpanded, testBase)
		expanded.Media = MediaInfo{
			Title: "Track", Artist: "Artist", Playing: true, Visible: true,
			Length: 2 * time.Minute, CanControl: true, CanPlay: true, CanPause: true, CanSeek: true,
			TrackGeneration: 1,
		}
		expanded.MediaPosKnown = true
		expanded.MediaPosition = 30 * time.Second
		expanded.Artwork = art
		ew, eh := ExpandedWidth*scale, ExpandedHeight*scale
		epix := make([]byte, int(ew*eh*4))
		Draw(epix, ew, eh, ew*4, scale, expanded, faces)
		assertPixelsTransparentOutside(t, epix, ew, eh, ew*4, pillPhysicalRect(expanded.PillW, expanded.PillH, ew, eh, scale))
		largeRect := mediaCardLayoutFor(faces, expanded, metricsFor(expanded, ew, scale), scale).art.physical(scale)
		off = int(largeRect.Y+largeRect.Height/2)*int(ew*4) + int(largeRect.X+largeRect.Width/2)*4
		if epix[off+3] == 0 {
			t.Fatalf("scale %d expanded artwork centre transparent", scale)
		}
	}
}

func makeTestNRGBA(side int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, side, side))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i] = 0xd4
		img.Pix[i+1] = 0x90
		img.Pix[i+2] = 0x60
		img.Pix[i+3] = 0xff
	}
	return img
}

func TestSetMediaHiddenUnderOSDDefersRepaintUntilExpiry(t *testing.T) {
	island, invalidations := newInstrumentedHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	showAt := testBase
	island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 50}, showAt)
	island.Advance(showAt.Add(MorphDuration))
	if island.Mode() != ModeOSD {
		t.Fatalf("mode = %v, want osd", island.Mode())
	}
	if island.Animating() {
		t.Fatal("setup left the pill animating")
	}
	*invalidations = 0

	media := MediaInfo{Title: "Updated Track", Artist: "Artist", Playing: true, Visible: true}
	updateAt := showAt.Add(MorphDuration + 10*time.Millisecond)
	if !island.SetMedia(media, updateAt) {
		t.Fatal("media change was not reported")
	}
	if island.Mode() != ModeOSD {
		t.Fatalf("mode after hidden media update = %v, want osd", island.Mode())
	}
	if *invalidations != 0 {
		t.Fatalf("hidden media update invalidated %d times", *invalidations)
	}

	island.Tick(showAt.Add(OSDHoldDuration))
	if island.Mode() != ModeMedia {
		t.Fatalf("mode after OSD expiry = %v, want media", island.Mode())
	}
	if *invalidations == 0 {
		t.Fatal("OSD expiry did not repaint the revealed media")
	}
	island.mu.Lock()
	got := island.state.Media
	island.mu.Unlock()
	if got != media {
		t.Fatalf("revealed media = %+v, want %+v", got, media)
	}
}

func TestCompactWorkspacesLeftTrimKeepsFocusedCapsuleVisible(t *testing.T) {
	faces := testFaces(t, 1)
	ws := make([]Workspace, 11)
	for i := range ws {
		ws[i] = Workspace{ID: uint64(i + 1), Idx: i + 1, Focused: i == 10}
	}
	for _, pillW := range []float64{94, 100} {
		frame := Frame{
			Now:        testBase,
			Mode:       ModeWorkspace,
			PillW:      pillW,
			PillH:      CompactPillHeight,
			PillRadius: CompactPillRadius,
			Workspaces: ws,
			Recording:  true,
		}
		buf := make([]byte, int(CompactWidth*CompactHeight*4))
		Draw(buf, CompactWidth, CompactHeight, CompactWidth*4, 1, frame, faces)
		// Count pixels matching theme.AccentForeground (BGRA byte order).
		accentCount := 0
		for off := 0; off+3 < len(buf); off += 4 {
			if buf[off] == theme.AccentForeground.B &&
				buf[off+1] == theme.AccentForeground.G &&
				buf[off+2] == theme.AccentForeground.R &&
				buf[off+3] == theme.AccentForeground.A {
				accentCount++
			}
		}
		if accentCount == 0 {
			t.Fatalf("pillW=%.0f with recording=true and ws 11 focused drew no active accent capsule", pillW)
		}
	}
}

func TestApplyMediaInteractionReconcilesExpiredHold(t *testing.T) {
	island, invalidations := newInstrumentedHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	media := MediaInfo{
		Title: "Track", Artist: "Artist", Playing: true, Visible: true,
		TrackGeneration: 4,
	}
	island.SetMedia(media, testBase)
	island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 60}, testBase.Add(time.Second))
	island.Advance(testBase.Add(time.Second + MorphDuration))
	if island.Mode() != ModeOSD || island.MediaView().Compact {
		t.Fatalf("setup mode=%v mediaCompact=%v, want osd/false", island.Mode(), island.MediaView().Compact)
	}
	*invalidations = 0
	// After OSD expires, ApplyMediaInteraction with no Clock preference returns
	// false but MUST still reconcile geometry and media visibility.
	afterOSD := testBase.Add(time.Second + OSDHoldDuration + time.Millisecond)
	if island.ApplyMediaInteraction(4, testBase, afterOSD) {
		t.Fatal("ApplyMediaInteraction unexpectedly reported preference change without Clock preference")
	}
	if island.Mode() != ModeMedia {
		t.Fatalf("mode after expired OSD = %v, want media", island.Mode())
	}
	if !island.MediaView().Compact {
		t.Fatal("media visibility stayed false after ApplyMediaInteraction observed OSD expiry")
	}
	if *invalidations == 0 {
		t.Fatal("ApplyMediaInteraction did not repaint after observing OSD expiry")
	}
}
