package island

import (
	"bytes"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

type fakeBootClock struct {
	now time.Duration
	err error
}

func (c *fakeBootClock) Now() (time.Duration, error) { return c.now, c.err }

func installFakeBootClock(t *testing.T, clock *fakeBootClock) {
	t.Helper()
	old := bootClockNow
	bootClockNow = clock.Now
	t.Cleanup(func() { bootClockNow = old })
}

func newUXIsland(t *testing.T, boot *fakeBootClock) (*Island, *fakeClock, *int) {
	t.Helper()
	island := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, island)
	clock := &fakeClock{now: testBase}
	island.nowFn = clock.Now
	island.faces = testFaces(t, 1)
	island.enabledPanels = PanelMaskAll
	island.setSizeFn = func(int32, int32) error { return nil }
	invalidations := 0
	island.invalidateFn = func() { invalidations++ }
	installFakeBootClock(t, boot)
	return island, clock, &invalidations
}

func workspaceSet(count int) []Workspace {
	workspaces := make([]Workspace, count)
	for i := range workspaces {
		workspaces[i] = Workspace{ID: uint64(1000 + i*13), Idx: i + 1, Label: string(rune('A' + i%26))}
	}
	return workspaces
}

func focusWorkspace(workspaces []Workspace, index int) []Workspace {
	for i := range workspaces {
		workspaces[i].Focused = false
		workspaces[i].Active = false
	}
	if index >= 0 && index < len(workspaces) {
		workspaces[index].Focused = true
		workspaces[index].Active = true
	}
	return workspaces
}

func workspaceFrameFor(g *Geometry, workspaces []Workspace, now time.Time) Frame {
	return Frame{
		Mode:              ModeWorkspace,
		Now:               now,
		Workspaces:        workspaces,
		WorkspaceDots:     g.WorkspaceDots,
		WorkspaceDotCount: g.WorkspaceDotCount,
		WorkspaceSelected: g.WorkspaceSelected,
		WorkspaceWindow:   g.WorkspaceWindow,
		PillW:             g.W,
		PillH:             g.H,
		PillRadius:        g.Radius,
	}
}

func bgBytes() [4]byte {
	bg := theme.WithSurfaceOpacity(theme.OSDCapsuleBackground)
	return [4]byte{bg.B, bg.G, bg.R, bg.A}
}

func isBG(pixels []byte, stride, x, y int32, bg [4]byte) bool {
	off := int(y)*int(stride) + int(x)*4
	return pixels[off] == bg[0] && pixels[off+1] == bg[1] && pixels[off+2] == bg[2] && pixels[off+3] == bg[3]
}

func centerMarkRuns(pixels []byte, stride int32, frame Frame, physPill wl.InputRect, scale int32) (runs int, activeWidth int32, textPixels int) {
	bg := bgBytes()
	centerY := physPill.Y + physPill.Height/2
	startX := physPill.X + 4*scale
	endX := physPill.X + physPill.Width - 4*scale
	if frame.Recording {
		endX = physPill.X + physPill.Width - int32(theme.IslandCompactPrimaryClearance)*scale
	}
	accent := colorBytes(theme.AccentForeground)
	text := colorBytes(theme.AccentOnStrong)
	columnHasMark := func(x int32) (hasAccent bool, marked bool) {
		for y := centerY - 7*scale; y <= centerY+7*scale; y++ {
			if y < physPill.Y+1 || y >= physPill.Y+physPill.Height-1 {
				continue
			}
			off := int(y)*int(stride) + int(x)*4
			if isBG(pixels, stride, x, y, bg) {
				continue
			}
			marked = true
			if pixels[off] == accent[0] && pixels[off+1] == accent[1] && pixels[off+2] == accent[2] && pixels[off+3] == accent[3] {
				hasAccent = true
			}
		}
		return hasAccent, marked
	}
	inRun := false
	runStart := int32(0)
	runAccent := false
	for x := startX; x < endX; x++ {
		hasAccent, marked := columnHasMark(x)
		if marked && !inRun {
			inRun = true
			runStart = x
			runAccent = hasAccent
		} else if marked && inRun {
			runAccent = runAccent || hasAccent
		} else if !marked && inRun {
			runs++
			width := x - runStart
			if runAccent && width > activeWidth {
				activeWidth = width
				textPixels = 0
				if width >= 20*scale {
					for ty := centerY - 6*scale; ty <= centerY+6*scale; ty++ {
						for tx := runStart + 1; tx < x-1; tx++ {
							off := int(ty)*int(stride) + int(tx)*4
							if pixels[off] == text[0] && pixels[off+1] == text[1] && pixels[off+2] == text[2] && pixels[off+3] == text[3] {
								textPixels++
							}
						}
					}
				}
			}
			inRun = false
		}
	}
	if inRun {
		runs++
		width := endX - runStart
		if runAccent && width > activeWidth {
			activeWidth = width
		}
	}
	return runs, activeWidth, textPixels
}

func colorBytes(c color.RGBA) [4]byte {
	return [4]byte{c.B, c.G, c.R, c.A}
}

func TestWorkspaceThirtyRapidScrollNoJumpConstantMarksNumbered(t *testing.T) {
	faces := testFaces(t, 1)
	workspaces := workspaceSet(30)
	geometry := NewGeometry()
	base := testBase
	geometry.SetTargetPanelStatus(ModeWorkspace, PanelNone, 30, CompactStatus{}, base)
	focusWorkspace(workspaces, 0)
	geometry.SetWorkspaces(workspaces, base)
	if geometry.Animating() {
		t.Fatal("initial overflow snapshot animated")
	}

	width, height := CompactWidth, CompactHeight
	stride := width * 4
	render := func(now time.Time) ([]byte, int, int32, int) {
		geometry.StepAt(now)
		frame := workspaceFrameFor(geometry, workspaces, now)
		phys := pillPhysicalRect(frame.PillW, frame.PillH, width, height, 1)
		pixels := make([]byte, int(stride*height))
		Draw(pixels, width, height, stride, 1, frame, faces)
		runs, activeW, textPixels := centerMarkRuns(pixels, stride, frame, phys, 1)
		return pixels, runs, activeW, textPixels
	}

	var previous []byte
	for step := 0; step <= 5; step++ {
		if step > 0 {
			now := base.Add(time.Duration(step*100) * time.Millisecond)
			focusWorkspace(workspaces, step)
			if geometry.SetWorkspaces(workspaces, now) {
				t.Fatalf("step %d overflow update started animation", step)
			}
			if geometry.WorkspaceDotCount != maxCompactWorkspaces || geometry.WorkspaceWindow.Total != 30 {
				t.Fatalf("step %d window = %+v count=%d", step, geometry.WorkspaceWindow, geometry.WorkspaceDotCount)
			}
			if geometry.WorkspaceWindow.SelectedIdx != step+1 {
				t.Fatalf("step %d selected Idx = %d, want %d", step, geometry.WorkspaceWindow.SelectedIdx, step+1)
			}
			geometry.StepAt(now)
		}
		pixels, runs, activeW, text := render(base.Add(time.Duration(step*100) * time.Millisecond))
		if runs != maxCompactWorkspaces {
			t.Fatalf("step %d mark runs = %d, want %d", step, runs, maxCompactWorkspaces)
		}
		if activeW < 30 {
			t.Fatalf("step %d active capsule width = %d, want ~34", step, activeW)
		}
		if text == 0 {
			t.Fatalf("step %d active capsule missing numbered Idx text", step)
		}
		previous = pixels
	}

	// Exact reproduction window: settled frames at t=549/550/551 ms must not
	// shift or change mark count despite float boundary values.
	reference, refRuns, refActive, refText := render(base.Add(549 * time.Millisecond))
	if refRuns != maxCompactWorkspaces || refActive < 30 || refText == 0 {
		t.Fatalf("reference frame runs=%d active=%d text=%d", refRuns, refActive, refText)
	}
	_ = previous
	for _, ms := range []time.Duration{550, 551} {
		pixels, runs, activeW, text := render(base.Add(ms * time.Millisecond))
		if runs != maxCompactWorkspaces || activeW != refActive || text == 0 {
			t.Fatalf("t=%dms runs=%d active=%d text=%d, want %d/%d/nonzero", ms, runs, activeW, text, maxCompactWorkspaces, refActive)
		}
		if !bytes.Equal(pixels, reference) {
			t.Fatalf("frame at t=%dms shifted from t=549ms", ms)
		}
	}
	if geometry.Animating() {
		t.Fatal("rapid overflow replay left animation active")
	}
}

func TestWorkspaceCountsSparseNoFocusAndMultipleActive(t *testing.T) {
	for _, count := range []int{0, 1, 2, 4, 11, 12, 30} {
		for _, focus := range []int{-1, 0, count / 2, count - 1} {
			if focus < -1 || (count == 0 && focus != -1) || (count > 0 && focus >= count) {
				continue
			}
			list := workspaceSet(count)
			if focus < 0 {
				for i := range list {
					list[i].Focused, list[i].Active = false, false
				}
			} else {
				focusWorkspace(list, focus)
			}
			geometry := NewGeometry()
			geometry.SetWorkspacesAnimated(list, false, testBase)
			meta := geometry.WorkspaceWindow
			if meta.Total != count {
				t.Fatalf("count %d focus %d total = %d", count, focus, meta.Total)
			}
			if count == 0 {
				if geometry.WorkspaceDotCount != 0 || meta.Count != 0 || meta.Selected != -1 || meta.SelectedIdx != -1 || meta.Start != 0 {
					t.Fatalf("empty window = %+v dots=%d", meta, geometry.WorkspaceDotCount)
				}
				continue
			}
			wantCount := count
			if wantCount > maxCompactWorkspaces {
				wantCount = maxCompactWorkspaces
			}
			if geometry.WorkspaceDotCount != wantCount || meta.Count != wantCount {
				t.Fatalf("count %d focus %d dots=%d meta=%+v", count, focus, geometry.WorkspaceDotCount, meta)
			}
			if focus < 0 {
				if meta.Selected != -1 || meta.SelectedIdx != -1 {
					t.Fatalf("no-focus meta = %+v", meta)
				}
				continue
			}
			if meta.SelectedIdx != list[focus].Idx || meta.Selected < 0 || meta.Selected >= wantCount {
				t.Fatalf("count %d focus %d meta=%+v want Idx %d", count, focus, meta, list[focus].Idx)
			}
			if count <= maxCompactWorkspaces && meta.Start != 0 {
				t.Fatalf("small count %d start = %d, want 0", count, meta.Start)
			}
			if count > maxCompactWorkspaces && meta.Start < 0 {
				t.Fatalf("overflow start = %d", meta.Start)
			}
		}
	}

	// Sparse IDs preserved, multiple Active flags render only the first active
	// (or Focused) slot.
	sparse := []Workspace{
		{ID: 9001, Idx: 2, Label: "two", Active: true},
		{ID: 17, Idx: 7, Label: "seven", Focused: true, Active: true},
		{ID: 404, Idx: 9, Label: "nine", Active: true},
	}
	info := workspaceWindowInfoFor(sparse)
	if info.Total != 3 || info.Count != 3 || info.Selected != 1 || info.SelectedIdx != 7 {
		t.Fatalf("sparse focused meta = %+v", info)
	}
	activeOnly := []Workspace{
		{ID: 11, Idx: 1, Label: "a"},
		{ID: 22, Idx: 2, Label: "b", Active: true},
		{ID: 33, Idx: 3, Label: "c", Active: true},
	}
	info = workspaceWindowInfoFor(activeOnly)
	if info.Selected != 1 || info.SelectedIdx != 2 {
		t.Fatalf("multiple-active meta = %+v", info)
	}
	noFocus := []Workspace{{ID: 1, Label: "1"}, {ID: 2, Label: "2"}}
	info = workspaceWindowInfoFor(noFocus)
	if info.Selected != -1 || info.SelectedIdx != -1 {
		t.Fatalf("no-focus meta = %+v", info)
	}

	// State clears noise: losing selection clears the pulse, and the next valid
	// baseline seeds silently.
	state := NewState()
	state.Tick(testBase)
	state.SetWorkspaces(sparse, testBase)
	if state.Mode != ModeClock {
		t.Fatalf("baseline mode = %v", state.Mode)
	}
	state.SetWorkspaces(activeOnly[1:], testBase.Add(time.Second))
	if state.Mode != ModeWorkspace {
		t.Fatalf("focus change mode = %v, want workspace pulse", state.Mode)
	}
	state.SetWorkspaces(noFocus, testBase.Add(1100*time.Millisecond))
	if state.Mode != ModeClock || state.workspaceActive {
		t.Fatalf("loss of selection did not clear pulse: mode=%v active=%v", state.Mode, state.workspaceActive)
	}
	state.SetWorkspaces([]Workspace{{ID: 77, Idx: 4, Focused: true}}, testBase.Add(1200*time.Millisecond))
	if state.Mode != ModeClock || state.workspaceActive {
		t.Fatalf("next baseline pulsed spuriously: mode=%v active=%v", state.Mode, state.workspaceActive)
	}
	// Empty snapshot clears the row through Island too.
	emptyIsland := newHeadlessIsland(testBase)
	stopHeadlessIsland(t, emptyIsland)
	emptyIsland.faces = testFaces(t, 1)
	emptyIsland.setSizeFn = func(int32, int32) error { return nil }
	emptyIsland.invalidateFn = func() {}
	emptyIsland.SetWorkspaces(workspaceSet(4), testBase)
	emptyIsland.mu.Lock()
	if emptyIsland.geom.WorkspaceDotCount != 4 {
		emptyIsland.mu.Unlock()
		t.Fatal("setup did not install workspaces")
	}
	emptyIsland.mu.Unlock()
	emptyIsland.SetWorkspaces(nil, testBase.Add(time.Second))
	emptyIsland.mu.Lock()
	dotCount := emptyIsland.geom.WorkspaceDotCount
	stored := len(emptyIsland.state.Workspaces)
	emptyIsland.mu.Unlock()
	if dotCount != 0 || stored != 0 {
		t.Fatalf("empty snapshot left stale workspaces dots=%d stored=%d", dotCount, stored)
	}
}

func TestWorkspaceAdjacentMorphSnapsOnJumpsAndReversals(t *testing.T) {
	four := workspaceSet(4)
	geometry := NewGeometry()
	geometry.SetTargetPanelStatus(ModeWorkspace, PanelNone, 4, CompactStatus{}, testBase)
	geometry.SetWorkspaces(focusWorkspace(four, 0), testBase)
	if geometry.SetWorkspaces(focusWorkspace(four, 1), testBase.Add(time.Second)) != true {
		t.Fatal("adjacent settled focus move did not morph")
	}
	if geometry.WorkspaceDots[0].Color != workspaceInactiveDotColor || geometry.WorkspaceDots[1].Color != theme.AccentForeground {
		t.Fatalf("incoming/outgoing colors not applied immediately: %+v %+v", geometry.WorkspaceDots[0], geometry.WorkspaceDots[1])
	}
	// Reverse after settled morphs normally.
	if geometry.StepAt(testBase.Add(time.Second + WorkspaceMorphDuration)) {
		t.Fatal("adjacent morph did not settle")
	}
	if !geometry.SetWorkspaces(focusWorkspace(four, 0), testBase.Add(2*time.Second)) {
		t.Fatal("settled reverse move did not morph")
	}
	// Interrupted move snaps immediately.
	if geometry.SetWorkspaces(focusWorkspace(four, 2), testBase.Add(2*time.Second+20*time.Millisecond)) {
		t.Fatal("interrupted move animated")
	}
	if geometry.Animating() || geometry.WorkspaceDots[0].W != wsInactiveDiameter || geometry.WorkspaceDots[2].W != wsActiveWidth {
		t.Fatalf("interrupted snap dots = %+v anim=%v", geometry.WorkspaceDots, geometry.Animating())
	}

	// Disjoint jump 6 -> 29 in a 30-workspace overflow row snaps.
	thirty := workspaceSet(30)
	overflow := NewGeometry()
	overflow.SetTargetPanelStatus(ModeWorkspace, PanelNone, 30, CompactStatus{}, testBase)
	overflow.SetWorkspaces(focusWorkspace(thirty, 5), testBase)
	if overflow.SetWorkspaces(focusWorkspace(thirty, 28), testBase.Add(100*time.Millisecond)) {
		t.Fatal("disjoint jump animated")
	}
	if overflow.WorkspaceWindow.SelectedIdx != 29 || overflow.WorkspaceDots[overflow.WorkspaceSelected].W != wsOverflowActiveW {
		t.Fatalf("disjoint jump meta=%+v selected=%d", overflow.WorkspaceWindow, overflow.WorkspaceSelected)
	}

	// Add/remove membership snaps without animating.
	added := append(append([]Workspace(nil), four...), Workspace{ID: 999, Idx: 9})
	if geometry.SetWorkspaces(focusWorkspace(added, 2), testBase.Add(3*time.Second)) {
		t.Fatal("membership add animated")
	}
	removed := focusWorkspace(four[:3], 2)
	if geometry.SetWorkspaces(removed, testBase.Add(4*time.Second)) {
		t.Fatal("membership remove animated")
	}
}

func TestWorkspaceNarrowEntryPlainCapsuleThenOverflow(t *testing.T) {
	faces := testFaces(t, 1)
	workspaces := focusWorkspace(workspaceSet(30), 20)
	geometry := NewGeometry()
	geometry.SetTargetPanelStatus(ModeWorkspace, PanelNone, 30, CompactStatus{Recording: true}, testBase)
	geometry.SetWorkspaces(workspaces, testBase)

	render := func(width float64) ([]byte, wl.InputRect, Frame, int32, int32, int) {
		frame := workspaceFrameFor(geometry, workspaces, testBase)
		frame.Recording = true
		frame.RecordingPID = 7
		frame.RecordingStartTicks = 8
		frame.PillW = width
		stride := int32(CompactWidth * 4)
		pixels := make([]byte, int(stride*CompactHeight))
		Draw(pixels, CompactWidth, CompactHeight, stride, 1, frame, faces)
		phys := pillPhysicalRect(frame.PillW, frame.PillH, CompactWidth, CompactHeight, 1)
		runs, activeW, text := centerMarkRuns(pixels, stride, frame, phys, 1)
		return pixels, phys, frame, int32(runs), activeW, text
	}

	// 64 px shell leaves too little padded interior for 34 px: plain 14x6
	// active capsule alone.
	_, _, _, runs, activeW, text := render(64)
	if runs != 1 || text != 0 || activeW < wsInactiveDiameter {
		t.Fatalf("narrow entry runs=%d active=%d text=%d, want single plain capsule without text", runs, activeW, text)
	}
	// Pathological width reduces padding and shrinks the active mark rather
	// than vanishing or escaping the painted interior.
	_, phys, _, runs, activeW, _ := render(36)
	if runs < 1 || activeW <= 0 || activeW > phys.Width {
		t.Fatalf("pathological width runs=%d active=%d pillWidth=%d", runs, activeW, phys.Width)
	}
	// Once 34 px fits the numbered full row appears.
	_, _, _, runs, activeW, text = render(148)
	if runs != maxCompactWorkspaces || activeW < 33 || text == 0 {
		t.Fatalf("full overflow row runs=%d active=%d text=%d", runs, activeW, text)
	}
}

func measureRecordingGap(t *testing.T, faces *render.FaceSet, frame Frame, scale int32) int32 {
	t.Helper()
	width := CompactWidth * scale
	height := CompactHeight * scale
	stride := width * 4
	pixels := make([]byte, int(stride*height))
	Draw(pixels, width, height, stride, scale, frame, faces)
	phys := pillPhysicalRect(frame.PillW, frame.PillH, width, height, scale)
	pillXLogical := (float64(width)/float64(scale) - frame.PillW) / 2
	cx := px(pillXLogical+frame.PillW-float64(theme.IslandCompactRecordingInset), scale)
	cy := px(float64(TopMargin)+frame.PillH/2, scale)
	radius := int32(math.Round(float64(theme.IslandCompactRecordingDotRadius) * float64(scale)))
	if radius < 1 {
		radius = 1
	}
	dotLeft := cx - radius
	// The red dot center must actually be painted.
	dot := theme.RecordingDot
	off := int(cy)*int(stride) + int(cx)*4
	if pixels[off] != dot.B || pixels[off+1] != dot.G || pixels[off+2] != dot.R {
		t.Fatalf("scale %d dot center missing at %d,%d: %v", scale, cx, cy, pixels[off:off+4])
	}
	bg := bgBytes()
	rightmost := int32(-1)
	y0 := cy - 8*scale
	y1 := cy + 8*scale
	if y0 < phys.Y+2 {
		y0 = phys.Y + 2
	}
	if y1 > phys.Y+phys.Height-3 {
		y1 = phys.Y + phys.Height - 3
	}
	for y := y0; y <= y1; y++ {
		for x := phys.X + 2; x < dotLeft; x++ {
			if !isBG(pixels, stride, x, y, bg) {
				if x > rightmost {
					rightmost = x
				}
			}
		}
	}
	if rightmost < 0 {
		t.Fatalf("scale %d found no primary ink", scale)
	}
	return dotLeft - (rightmost + 1)
}

func TestRecordingCompactSpacingWidthsAndRollover(t *testing.T) {
	for _, scale := range []int32{1, 2} {
		faces := testFaces(t, scale)
		clockDot := Frame{Mode: ModeClock, Now: testBase, Recording: true, RecordingPID: 7, RecordingStartTicks: 8}
		dotTarget := targetPillForPanelStatus(ModeClock, PanelNone, 0, CompactStatus{Recording: true}, 0)
		if dotTarget.w != 76 {
			t.Fatalf("dot-only clock target = %.0f, want 76", dotTarget.w)
		}
		clockDot.PillW, clockDot.PillH, clockDot.PillRadius = dotTarget.w, dotTarget.h, dotTarget.r

		elapsedTarget := targetPillForPanelStatus(ModeClock, PanelNone, 0, CompactStatus{Recording: true, ElapsedKnown: true}, 0)
		if elapsedTarget.w != 128 {
			t.Fatalf("elapsed clock target = %.0f, want 128", elapsedTarget.w)
		}
		clockElapsed := Frame{
			Mode: ModeClock, Now: testBase, Recording: true, RecordingPID: 7, RecordingStartTicks: 8,
			RecordingElapsedKnown: true, RecordingElapsed: 59*time.Minute + 59*time.Second,
			PillW: elapsedTarget.w, PillH: elapsedTarget.h, PillRadius: elapsedTarget.r,
		}
		hourTarget := targetPillForPanelStatus(ModeClock, PanelNone, 0, CompactStatus{Recording: true, ElapsedKnown: true, ElapsedHour: true}, 0)
		if hourTarget.w != 152 {
			t.Fatalf("hour elapsed clock target = %.0f, want 152", hourTarget.w)
		}
		clockHour := Frame{
			Mode: ModeClock, Now: testBase, Recording: true, RecordingPID: 7, RecordingStartTicks: 8,
			RecordingElapsedKnown: true, RecordingElapsed: time.Hour,
			PillW: hourTarget.w, PillH: hourTarget.h, PillRadius: hourTarget.r,
		}
		clock100 := clockHour
		clock100.RecordingElapsed = 100*time.Hour + 30*time.Minute

		mediaTarget := targetPillForPanelStatus(ModeMedia, PanelNone, 0, CompactStatus{Recording: true}, 0)
		if mediaTarget.w != 234 {
			t.Fatalf("recording media target = %.0f, want 234", mediaTarget.w)
		}
		media := Frame{
			Mode: ModeMedia, Now: testBase, Recording: true, RecordingPID: 7, RecordingStartTicks: 8,
			PillW: mediaTarget.w, PillH: mediaTarget.h, PillRadius: mediaTarget.r,
			Media:     MediaInfo{Title: "Track", Artist: "Artist", Playing: true, Visible: true},
			EQElapsed: 3 * theme.IslandEQInterval,
		}

		workspaces := focusWorkspace(workspaceSet(4), 1)
		wsTarget := targetPillForPanelStatus(ModeWorkspace, PanelNone, 4, CompactStatus{Recording: true}, 0)
		if wsTarget.w > 148 || wsTarget.w != 78 {
			t.Fatalf("recording workspace target = %.0f, want 78 (<=148)", wsTarget.w)
		}
		wsFrame := Frame{
			Mode: ModeWorkspace, Now: testBase, Recording: true, RecordingPID: 7, RecordingStartTicks: 8,
			Workspaces: workspaces,
			PillW:      wsTarget.w, PillH: wsTarget.h, PillRadius: wsTarget.r,
		}
		overflowTarget := targetPillForPanelStatus(ModeWorkspace, PanelNone, 30, CompactStatus{Recording: true}, 0)
		if overflowTarget.w != 148 {
			t.Fatalf("recording overflow workspace target = %.0f, want 148", overflowTarget.w)
		}
		overflowWS := Frame{
			Mode: ModeWorkspace, Now: testBase, Recording: true, RecordingPID: 7, RecordingStartTicks: 8,
			Workspaces: focusWorkspace(workspaceSet(30), 20),
			PillW:      overflowTarget.w, PillH: overflowTarget.h, PillRadius: overflowTarget.r,
		}

		osdTarget := targetPillForPanelStatus(ModeOSD, PanelNone, 0, CompactStatus{Recording: true}, 0)
		if osdTarget.w != 242 {
			t.Fatalf("recording OSD target = %.0f, want 242", osdTarget.w)
		}
		osd := Frame{
			Mode: ModeOSD, Now: testBase, Recording: true, RecordingPID: 7, RecordingStartTicks: 8,
			OSD:   OSDLevel{Kind: OSDVolume, Percent: 200},
			PillW: osdTarget.w, PillH: osdTarget.h, PillRadius: osdTarget.r,
		}

		cases := []struct {
			name  string
			frame Frame
		}{
			{"clock-dot-only", clockDot},
			{"clock-mmss", clockElapsed},
			{"clock-hmmss", clockHour},
			{"clock-100h", clock100},
			{"media", media},
			{"workspace", wsFrame},
			{"workspace-overflow", overflowWS},
			{"osd", osd},
		}
		for _, tc := range cases {
			gap := measureRecordingGap(t, faces, tc.frame, scale)
			if gap < 7*scale {
				t.Fatalf("scale %d %s clear gap = %d px, want >= %d px", scale, tc.name, gap, 7*scale)
			}
		}
	}

	if got := formatRecordingElapsed(59*time.Minute + 59*time.Second); got != "59:59" {
		t.Fatalf("59:59 format = %q", got)
	}
	if got := formatRecordingElapsed(time.Hour); got != "1:00:00" {
		t.Fatalf("rollover format = %q, want 1:00:00", got)
	}
	if got := formatRecordingElapsed(100*time.Hour + 30*time.Minute); got != "100h" {
		t.Fatalf("100h format = %q, want 100h", got)
	}
	if got := formatRecordingElapsed(101*time.Hour + 59*time.Minute); got != "101h" {
		t.Fatalf("101h format = %q, want 101h", got)
	}
	if got := formatRecordingElapsed(59 * time.Minute); got != "59:00" {
		t.Fatalf("59:00 format = %q", got)
	}
}

func TestRecordingIsPassiveAndExpandedSilent(t *testing.T) {
	t.Run("media", func(t *testing.T) {
		boot := &fakeBootClock{now: 100 * time.Second}
		island, clock, _ := newUXIsland(t, boot)
		island.SetMedia(MediaInfo{Title: "Track", Artist: "Artist", Playing: true, Visible: true}, clock.now)
		if island.Mode() != ModeMedia {
			t.Fatalf("mode = %v, want Media", island.Mode())
		}
		info := RecordingState{Active: true, PID: 42, StartTicks: 9, StartBoot: 40 * time.Second, StartKnown: true}
		island.SetRecording(info, clock.now)
		if island.Mode() != ModeMedia {
			t.Fatalf("recording start switched mode to %v", island.Mode())
		}
		clock.now = clock.now.Add(MorphDuration)
		island.Advance(clock.now)
		island.mu.Lock()
		w := island.geom.W
		island.mu.Unlock()
		if w != 234 {
			t.Fatalf("recording media width = %.0f, want 234", w)
		}
		island.SetRecording(RecordingState{}, clock.now)
		if island.Mode() != ModeMedia {
			t.Fatalf("recording stop switched mode to %v", island.Mode())
		}
	})

	t.Run("workspace", func(t *testing.T) {
		boot := &fakeBootClock{now: 100 * time.Second}
		island, clock, _ := newUXIsland(t, boot)
		base := workspaceSet(4)
		island.SetWorkspaces(focusWorkspace(base, 0), clock.now)
		next := clock.now.Add(time.Second)
		island.SetWorkspaces(focusWorkspace(base, 1), next)
		if island.Mode() != ModeWorkspace {
			t.Fatalf("mode = %v, want Workspace pulse", island.Mode())
		}
		info := RecordingState{Active: true, PID: 42, StartTicks: 9, StartBoot: 40 * time.Second, StartKnown: true}
		island.SetRecording(info, next.Add(10*time.Millisecond))
		if island.Mode() != ModeWorkspace {
			t.Fatalf("recording start switched workspace mode to %v", island.Mode())
		}
		island.SetRecording(RecordingState{}, next.Add(20*time.Millisecond))
		if island.Mode() != ModeWorkspace {
			t.Fatalf("recording stop switched workspace mode to %v", island.Mode())
		}
	})

	t.Run("expanded-silent", func(t *testing.T) {
		boot := &fakeBootClock{now: 100 * time.Second}
		island, clock, invalidations := newUXIsland(t, boot)
		island.ToggleExpanded(clock.now)
		clock.now = clock.now.Add(MorphDuration)
		island.Advance(clock.now)
		island.mu.Lock()
		width := island.geom.W
		deadline := island.state.NextExpiry
		_ = deadline
		panelDeadline := island.state.panelUntil
		island.mu.Unlock()
		if island.Mode() != ModeExpanded || width != ExpandedPillWidth {
			t.Fatalf("expanded setup mode=%v width=%.0f", island.Mode(), width)
		}
		*invalidations = 0
		info := RecordingState{Active: true, PID: 42, StartTicks: 9, StartBoot: 40 * time.Second, StartKnown: true}
		if !island.SetRecording(info, clock.now) {
			t.Fatal("expanded recording update not recorded")
		}
		if *invalidations != 0 {
			t.Fatalf("expanded recording start invalidated %d times", *invalidations)
		}
		island.SetRecording(RecordingState{Active: true, PID: 43, StartTicks: 10, StartBoot: 41 * time.Second, StartKnown: true}, clock.now)
		if *invalidations != 0 {
			t.Fatalf("expanded recording replacement invalidated %d times", *invalidations)
		}
		island.mu.Lock()
		gotWidth := island.geom.W
		gotDeadline := island.state.panelUntil
		island.mu.Unlock()
		if gotWidth != ExpandedPillWidth || !gotDeadline.Equal(panelDeadline) {
			t.Fatalf("expanded recording changed geometry/deadline width=%.0f deadline=%v want %v", gotWidth, gotDeadline, panelDeadline)
		}
		island.SetRecording(RecordingState{}, clock.now)
		if island.Mode() != ModeExpanded {
			t.Fatalf("recording stop changed expanded mode to %v", island.Mode())
		}
	})

	t.Run("osd", func(t *testing.T) {
		boot := &fakeBootClock{now: 100 * time.Second}
		island, clock, _ := newUXIsland(t, boot)
		island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 50}, clock.now)
		if island.Mode() != ModeOSD {
			t.Fatalf("mode = %v, want OSD", island.Mode())
		}
		info := RecordingState{Active: true, PID: 42, StartTicks: 9, StartBoot: 40 * time.Second, StartKnown: true}
		island.SetRecording(info, clock.now)
		if island.Mode() != ModeOSD {
			t.Fatalf("recording start switched OSD mode to %v", island.Mode())
		}
		island.SetRecording(RecordingState{}, clock.now)
		if island.Mode() != ModeOSD {
			t.Fatalf("recording stop switched OSD mode to %v", island.Mode())
		}
	})
}

func TestRecordingElapsedInvalidZeroFutureFailClosed(t *testing.T) {
	cases := []struct {
		name  string
		boot  fakeBootClock
		info  RecordingState
		known bool
	}{
		{"zero-start", fakeBootClock{now: 100 * time.Second}, RecordingState{Active: true, StartKnown: true, StartBoot: 0}, false},
		{"future-start", fakeBootClock{now: 100 * time.Second}, RecordingState{Active: true, StartKnown: true, StartBoot: 200 * time.Second}, true},
		{"clock-error", fakeBootClock{now: 100 * time.Second, err: errTestBoot}, RecordingState{Active: true, StartKnown: true, StartBoot: 40 * time.Second}, true},
		{"valid", fakeBootClock{now: 100 * time.Second}, RecordingState{Active: true, StartKnown: true, StartBoot: 40 * time.Second}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			boot := tc.boot
			island, clock, _ := newUXIsland(t, &boot)
			island.faces = testFaces(t, 1)
			island.SetRecording(tc.info, clock.now)
			clock.now = clock.now.Add(MorphDuration)
			island.Advance(clock.now)
			island.mu.Lock()
			known := island.recordingElapsedKnown
			w := island.geom.W
			timer := island.timer
			island.mu.Unlock()
			if tc.info.StartKnown && tc.boot.err == nil && tc.boot.now >= tc.info.StartBoot && tc.info.StartBoot > 0 {
				if !known || w != 128 {
					t.Fatalf("valid elapsed known=%v width=%.0f, want 128", known, w)
				}
				if timer == nil {
					t.Fatal("visible elapsed did not arm wake timer")
				}
				return
			}
			if known || w != 76 {
				t.Fatalf("invalid elapsed known=%v width=%.0f, want dot-only 76", known, w)
			}
			if timer != nil {
				t.Fatal("dot-only fallback armed a wake timer")
			}
		})
	}
}

var errTestBoot = bootTestError{}

type bootTestError struct{}

func (bootTestError) Error() string { return "boom" }

func islandDraw(t *testing.T, island *Island, scale int32) ([]byte, HitRects, wl.InputRect) {
	t.Helper()
	width, height := CompactWidth*scale, CompactHeight*scale
	stride := width * 4
	pixels := make([]byte, int(stride*height))
	island.mu.Lock()
	island.paintScale = scale
	island.mu.Unlock()
	island.draw(pixels, width, height, stride, scale)
	island.mu.Lock()
	hits := island.hits
	geom := island.paintedGeom
	island.mu.Unlock()
	return pixels, hits, geom.PillRect(width, height, scale)
}

func TestRecordingClickStopSafetyAndTextExpandsOnPress(t *testing.T) {
	type stopCall struct {
		pid   int
		ticks uint64
	}
	boot := &fakeBootClock{now: 100 * time.Second}
	island, clock, _ := newUXIsland(t, boot)
	var calls []stopCall
	island.callbacks = Callbacks{OnStopRecordingInstance: func(pid int, ticks uint64) {
		calls = append(calls, stopCall{pid, ticks})
	}}
	info := RecordingState{Active: true, PID: 77, StartTicks: 999, StartBoot: 40 * time.Second, StartKnown: true}
	island.SetRecording(info, clock.now)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)

	// Clicking elapsed digits, divider and clock text expands Media on press.
	_, hits, _ := islandDraw(t, island, 1)
	points := [][2]int32{
		{hits.Pill.X + 20, hits.Pill.Y + hits.Pill.Height/2},
		{hits.Pill.X + 59, hits.Pill.Y + hits.Pill.Height/2},
		{hits.Pill.X + 86, hits.Pill.Y + hits.Pill.Height/2},
	}
	for index, point := range points {
		if hits.TargetAt(point[0], point[1]) != HitPill {
			t.Fatalf("point %d target = %v, want HitPill", index, hits.TargetAt(point[0], point[1]))
		}
		island.onPress(point[0], point[1], wl.BtnLeft, uint64(100+index))
		if island.Panel() != PanelMedia {
			t.Fatalf("point %d press did not expand on press: panel=%v", index, island.Panel())
		}
		island.onRelease(point[0], point[1], wl.BtnLeft, uint64(100+index))
		island.SetPanel(PanelNone, clock.now)
	}
	_, hits, _ = islandDraw(t, island, 1)
	dotX := hits.Recording.X + hits.Recording.Width/2
	dotY := hits.Recording.Y + hits.Recording.Height/2

	// Press alone does not stop; matching release commits exactly once.
	island.onPress(dotX, dotY, wl.BtnLeft, 1)
	if len(calls) != 0 {
		t.Fatalf("press committed stop: %+v", calls)
	}
	island.onRelease(dotX, dotY, wl.BtnLeft, 1)
	if len(calls) != 1 || calls[0] != (stopCall{77, 999}) {
		t.Fatalf("release calls = %+v", calls)
	}

	// Release outside dot consumes without committing.
	island.onPress(dotX, dotY, wl.BtnLeft, 2)
	island.onRelease(hits.Pill.X+10, dotY, wl.BtnLeft, 2)
	if len(calls) != 1 {
		t.Fatalf("outside release committed: %+v", calls)
	}
	// Pointer leave/cancel cancels.
	island.onPress(dotX, dotY, wl.BtnLeft, 3)
	island.onHover(0, 0, false)
	island.onRelease(dotX, dotY, wl.BtnLeft, 3)
	if len(calls) != 1 {
		t.Fatalf("left-dot release committed: %+v", calls)
	}
	island.onPress(dotX, dotY, wl.BtnLeft, 4)
	island.onMotion(hits.Pill.X+10, dotY, 4)
	island.onRelease(dotX, dotY, wl.BtnLeft, 4)
	if len(calls) != 1 {
		t.Fatalf("drag-off release committed: %+v", calls)
	}
	island.onPress(dotX, dotY, wl.BtnLeft, 5)
	island.onCancel(5)
	island.onRelease(dotX, dotY, wl.BtnLeft, 5)
	if len(calls) != 1 {
		t.Fatalf("cancel release committed: %+v", calls)
	}
	// Cover cancels.
	island.onPress(dotX, dotY, wl.BtnLeft, 6)
	island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 60}, clock.now)
	island.onRelease(dotX, dotY, wl.BtnLeft, 6)
	if len(calls) != 1 {
		t.Fatalf("covered release committed: %+v", calls)
	}
	island.Tick(clock.now.Add(OSDHoldDuration))
	_, hits, _ = islandDraw(t, island, 1)
	dotX = hits.Recording.X + hits.Recording.Width/2
	dotY = hits.Recording.Y + hits.Recording.Height/2

	// Identity replacement cancels.
	island.onPress(dotX, dotY, wl.BtnLeft, 7)
	island.SetRecording(RecordingState{Active: true, PID: 88, StartTicks: 1000, StartBoot: 40 * time.Second, StartKnown: true}, clock.now)
	island.onRelease(dotX, dotY, wl.BtnLeft, 7)
	if len(calls) != 1 {
		t.Fatalf("stale identity release committed: %+v", calls)
	}
	// Repaint and settle, then resize (hour rollover widens shell) cancels.
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	_, hits, _ = islandDraw(t, island, 1)
	dotX = hits.Recording.X + hits.Recording.Width/2
	dotY = hits.Recording.Y + hits.Recording.Height/2
	island.onPress(dotX, dotY, wl.BtnLeft, 8)
	boot.now += time.Hour
	clock.now = clock.now.Add(time.Second)
	island.Tick(clock.now)
	island.onRelease(dotX, dotY, wl.BtnLeft, 8)
	if len(calls) != 1 {
		t.Fatalf("resized release committed: %+v", calls)
	}
	// Settled new identity commits after repaint.
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	_, hits, _ = islandDraw(t, island, 1)
	dotX = hits.Recording.X + hits.Recording.Width/2
	dotY = hits.Recording.Y + hits.Recording.Height/2
	island.onPress(dotX, dotY, wl.BtnLeft, 9)
	island.onRelease(dotX, dotY, wl.BtnLeft, 9)
	if len(calls) != 2 || calls[1] != (stopCall{88, 1000}) {
		t.Fatalf("post-resize commit calls = %+v, want second identity", calls)
	}

	// Stale painted identity press is consumed without expanding.
	island.SetRecording(RecordingState{Active: true, PID: 99, StartTicks: 1001, StartBoot: 40 * time.Second, StartKnown: true}, clock.now)
	island.onPress(dotX, dotY, wl.BtnLeft, 10)
	if island.Panel() != PanelNone {
		t.Fatalf("stale recording press expanded panel %v", island.Panel())
	}
	island.onRelease(dotX, dotY, wl.BtnLeft, 10)
	if len(calls) != 2 {
		t.Fatalf("stale painted press committed: %+v", calls)
	}

	// OSD over an open panel paints the dot but disables its stop hit.
	island.SetPanel(PanelMedia, clock.now)
	island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 50}, clock.now)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	_, hits, _ = islandDraw(t, island, 1)
	if hits.HasRecording {
		t.Fatalf("OSD over panel kept recording stop hit: %+v", hits.Recording)
	}
	if hits.TargetAt(dotX, dotY) == HitRecording {
		t.Fatal("OSD over panel resolved dot point to HitRecording")
	}
}

func TestRecordingElapsedWakeSchedulingAndDisarming(t *testing.T) {
	boot := &fakeBootClock{now: 60 * time.Second}
	island, clock, _ := newUXIsland(t, boot)
	info := RecordingState{Active: true, PID: 77, StartTicks: 999, StartBoot: 0, StartKnown: true}
	// Zero StartBoot fails closed; use a positive anchor exactly on a second
	// boundary first.
	boot.now = 60*time.Second + 250*time.Millisecond
	info.StartBoot = 40 * time.Second // elapsed 20.25 s -> next boundary in 750 ms
	island.SetRecording(info, clock.now)
	island.mu.Lock()
	timer := island.timer
	deadline := island.timerDeadline
	island.mu.Unlock()
	if timer == nil || !deadline.Equal(clock.now.Add(750*time.Millisecond)) {
		t.Fatalf("initial recording timer = %v deadline %v, want +750ms", timer, deadline)
	}
	// Recompute at a wake/update keeps the absolute boundary.
	clock.now = clock.now.Add(250 * time.Millisecond)
	boot.now += 250 * time.Millisecond
	island.Tick(clock.now)
	island.mu.Lock()
	deadline = island.timerDeadline
	island.mu.Unlock()
	if !deadline.Equal(testBase.Add(750 * time.Millisecond)) {
		t.Fatalf("recomputed boundary deadline = %v, want %v", deadline, testBase.Add(750*time.Millisecond))
	}
	// Covering OSD disarms the recording wake and uses only the OSD hold.
	island.ShowOSD(OSDLevel{Kind: OSDVolume, Percent: 50}, clock.now)
	island.mu.Lock()
	coveredDeadline := island.timerDeadline
	coveredTimer := island.timer
	island.mu.Unlock()
	if coveredTimer == nil || !coveredDeadline.Equal(clock.now.Add(OSDHoldDuration)) {
		t.Fatalf("covered timer deadline = %v want %v", coveredDeadline, clock.now.Add(OSDHoldDuration))
	}
	// Expiry reveals Clock and recomputes the next visible boot-clock boundary.
	osdEnd := clock.now.Add(OSDHoldDuration)
	bootRetarget := boot.now + (osdEnd.Sub(clock.now))
	boot.now = bootRetarget
	clock.now = osdEnd
	island.Tick(clock.now)
	island.mu.Lock()
	revealedDeadline := island.timerDeadline
	revealedTimer := island.timer
	elapsed := island.recordingElapsed
	island.mu.Unlock()
	if revealedTimer == nil {
		t.Fatal("revealing Clock did not schedule elapsed wake")
	}
	wantDelay := time.Second - elapsed%time.Second
	if elapsed%time.Second == 0 {
		wantDelay = time.Second
	}
	wantDeadline := clock.now.Add(wantDelay)
	if !revealedDeadline.Equal(wantDeadline) {
		t.Fatalf("revealed deadline = %v, want %v (elapsed %v)", revealedDeadline, wantDeadline, elapsed)
	}
	// Stopping disarms the wake entirely once no holds remain.
	island.SetRecording(RecordingState{}, clock.now)
	island.mu.Lock()
	if island.timer != nil {
		island.mu.Unlock()
		t.Fatal("stopping recording left wake timer armed")
	}
	island.mu.Unlock()
	// Close disarms an active elapsed timer.
	clock.now = clock.now.Add(100 * time.Millisecond)
	boot.now += 100 * time.Millisecond
	island.SetRecording(info, clock.now)
	island.mu.Lock()
	if island.timer == nil {
		island.mu.Unlock()
		t.Fatal("expected active timer before Close")
	}
	island.mu.Unlock()
	island.Close()
	island.mu.Lock()
	if island.timer != nil {
		island.mu.Unlock()
		t.Fatal("Close left recording wake timer armed")
	}
	island.mu.Unlock()
}

func TestRecordingStopCancelsOnSurfaceResizeAndSurvivesHiddenWorkspaceUpdates(t *testing.T) {
	type stopCall struct {
		pid   int
		ticks uint64
	}
	boot := &fakeBootClock{now: 100 * time.Second}
	island, clock, _ := newUXIsland(t, boot)
	var calls []stopCall
	island.callbacks = Callbacks{OnStopRecordingInstance: func(pid int, ticks uint64) {
		calls = append(calls, stopCall{pid, ticks})
	}}
	info := RecordingState{Active: true, PID: 77, StartTicks: 999, StartBoot: 40 * time.Second, StartKnown: true}
	island.SetRecording(info, clock.now)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)

	drawAt := func(w, h, scale int32) HitRects {
		pixels := make([]byte, int(w*h*4))
		island.draw(pixels, w, h, w*4, scale)
		island.mu.Lock()
		defer island.mu.Unlock()
		return island.hits
	}

	// Surface resize (320 -> 328 px) shifts the recording dot by 4 px between
	// press and release and must disarm the stop.
	hits := drawAt(CompactWidth, CompactHeight, 1)
	dotX := hits.Recording.X + hits.Recording.Width/2
	dotY := hits.Recording.Y + hits.Recording.Height/2
	island.onPress(dotX, dotY, wl.BtnLeft, 1)
	resizedHits := drawAt(CompactWidth+8, CompactHeight, 1)
	if resizedHits.Recording.X == hits.Recording.X {
		t.Fatalf("expected surface resize to move recording hit: before=%+v after=%+v", hits.Recording, resizedHits.Recording)
	}
	island.onRelease(dotX, dotY, wl.BtnLeft, 1)
	if len(calls) != 0 {
		t.Fatalf("surface resize allowed stop to commit: %+v", calls)
	}

	// Scale change (1 -> 2) between press and release must also disarm the stop.
	hits = drawAt(CompactWidth, CompactHeight, 1)
	dotX = hits.Recording.X + hits.Recording.Width/2
	dotY = hits.Recording.Y + hits.Recording.Height/2
	island.onPress(dotX, dotY, wl.BtnLeft, 2)
	drawAt(CompactWidth*2, CompactHeight*2, 2)
	island.onRelease(dotX, dotY, wl.BtnLeft, 2)
	if len(calls) != 0 {
		t.Fatalf("scale change allowed stop to commit: %+v", calls)
	}

	// Unrelated hidden workspace updates + repaint while on Clock must NOT
	// cancel a valid Clock-dot click when the pill shell and dot hit are unchanged.
	hits = drawAt(CompactWidth, CompactHeight, 1)
	dotX = hits.Recording.X + hits.Recording.Width/2
	dotY = hits.Recording.Y + hits.Recording.Height/2
	island.onPress(dotX, dotY, wl.BtnLeft, 3)
	ws := focusWorkspace(workspaceSet(5), 0)
	island.mu.Lock()
	island.geom.SetWorkspacesAnimated(ws, false, clock.now)
	island.mu.Unlock()
	boot.now += time.Second
	clock.now = clock.now.Add(time.Second)
	drawAt(CompactWidth, CompactHeight, 1)
	island.onRelease(dotX, dotY, wl.BtnLeft, 3)
	if len(calls) != 1 || calls[0] != (stopCall{77, 999}) {
		t.Fatalf("hidden workspace update cancelled valid Clock-dot stop: calls=%+v", calls)
	}
}

func TestNarrowMorphClockAndOSDStayUnclippedAndNonOverlapping(t *testing.T) {
	for _, scale := range []int32{1, 2, 3} {
		faces := testFaces(t, scale)
		width, height := CompactWidth*scale, CompactHeight*scale
		stride := width * 4
		pixels := make([]byte, int(stride*height))

		// At 58 px recording width, primary clip ends at 36 px. Clock text must
		// omit cleanly rather than clip digits mid-glyph.
		clockFrame := Frame{
			Mode:                  ModeClock,
			Now:                   testBase,
			Recording:             true,
			RecordingElapsedKnown: true,
			RecordingElapsed:      12*time.Minute + 34*time.Second,
			PillW:                 58,
			PillH:                 CompactPillHeight,
			PillRadius:            CompactPillRadius,
		}
		Draw(pixels, width, height, stride, scale, clockFrame, faces)
		pill := pillPhysicalRect(clockFrame.PillW, clockFrame.PillH, width, height, scale)
		clipX := pill.X + (58-theme.IslandCompactPrimaryClearance)*scale
		// Check the boundary column immediately inside the primary clip: no
		// bright ClockForeground pixels should be cut right at the clip edge.
		for y := pill.Y + 4*scale; y < pill.Y+pill.Height-4*scale; y++ {
			offset := int(y*stride + (clipX-1)*4)
			b, g, r := pixels[offset], pixels[offset+1], pixels[offset+2]
			if r > 180 && g > 180 && b > 180 {
				t.Fatalf("scale %dx: 58 px recording Clock clipped text at primary boundary x=%d y=%d rgb=(%d,%d,%d)",
					scale, clipX-1, y, r, g, b)
			}
		}

		// At 76 px OSD width with "200%", percentage text and track must be
		// omitted so nothing overlaps the volume icon. Compare the entire
		// primary interior byte-for-byte against a reference pill + icon draw.
		osdFrame := Frame{
			Mode:       ModeOSD,
			Now:        testBase,
			Recording:  true,
			OSD:        OSDLevel{Kind: OSDVolume, Percent: 200},
			PillW:      76,
			PillH:      CompactPillHeight,
			PillRadius: CompactPillRadius,
		}
		Draw(pixels, width, height, stride, scale, osdFrame, faces)
		ref := make([]byte, len(pixels))
		refCanvas := &render.Canvas{Pix: ref, W: width, H: height, Stride: stride}
		osdPill := pillPhysicalRect(osdFrame.PillW, osdFrame.PillH, width, height, scale)
		osdM := metricsFor(osdFrame, width, scale)
		radius := int32(math.Round(osdM.pillR * float64(scale)))
		bg := theme.WithSurfaceOpacity(theme.OSDCapsuleBackground)
		refCanvas.FillAndStrokeRoundRect(osdPill.X, osdPill.Y, osdPill.Width, osdPill.Height,
			radius, radius, radius, radius, scale, bg, theme.MenuDivider)
		refCanvas.SetClip(osdPill.X, osdPill.Y, osdPill.Width-int32(theme.IslandCompactPrimaryClearance)*scale, osdPill.Height)
		bounds, ok := faces.IconBounds(osdVolumeGlyph.r)
		if !ok {
			t.Fatalf("scale %dx: missing volume icon bounds", scale)
		}
		_, fg := osdPalette(osdFrame.OSD.clamped())
		iconX := px(osdM.pillX+float64(theme.OSDTrackInset), scale) - int32(bounds.Min.X)
		iconY := px(osdM.pillY+osdM.pillH/2, scale) - int32(bounds.Min.Y+bounds.Max.Y)/2
		refCanvas.DrawStringIcon(faces, iconX, iconY, osdVolumeGlyph.s, fg)
		primaryEnd := osdPill.X + osdPill.Width - int32(theme.IslandCompactPrimaryClearance)*scale
		for y := osdPill.Y; y < osdPill.Y+osdPill.Height; y++ {
			rowStart := int(y*stride + osdPill.X*4)
			rowEnd := int(y*stride + primaryEnd*4)
			if !bytes.Equal(pixels[rowStart:rowEnd], ref[rowStart:rowEnd]) {
				t.Fatalf("scale %dx: 76 px OSD primary area differed from icon-only reference at y=%d (overlapping label or track)", scale, y)
			}
		}
	}
}

func TestWorkspaceReentrySnapsInterruptedAnimationAndClearsSnapNext(t *testing.T) {
	now := testBase
	g := NewGeometry()
	ws1 := focusWorkspace(workspaceSet(5), 0)
	ws2 := focusWorkspace(workspaceSet(5), 1)
	ws3 := focusWorkspace(workspaceSet(5), 2)

	g.SetTargetPanelStatus(ModeWorkspace, PanelNone, len(ws1), CompactStatus{}, now)
	g.SetWorkspaces(ws1, now)
	now = now.Add(MorphDuration)
	g.StepAt(now)

	// Start a settled adjacent move 0 -> 1 and advance partway so dot 1 is mid-morph.
	if !g.SetWorkspaces(ws2, now) {
		t.Fatal("expected settled adjacent workspace morph to start")
	}
	now = now.Add(30 * time.Millisecond)
	g.StepAt(now)
	if !g.wsAnimating || g.WorkspaceDots[1].W >= wsActiveWidth-0.5 {
		t.Fatalf("expected mid-morph dot before interrupt: animating=%v w=%.2f", g.wsAnimating, g.WorkspaceDots[1].W)
	}

	// Open a panel (hidden workspace update with identical snapshot): must snap
	// the interrupted animation immediately rather than freezing it.
	g.SetTargetPanelStatus(ModeExpanded, PanelMedia, len(ws2), CompactStatus{}, now)
	g.SetWorkspacesAnimated(ws2, false, now)
	if g.wsAnimating {
		t.Fatal("hidden workspace update left interrupted animation active")
	}
	if g.WorkspaceDots[1].W != wsActiveWidth || g.WorkspaceDots[0].W != wsInactiveDiameter {
		t.Fatalf("hidden interrupt did not snap dots: dot0=%.2f dot1=%.2f", g.WorkspaceDots[0].W, g.WorkspaceDots[1].W)
	}

	// Re-enter ModeWorkspace with the identical snapshot: must stay snapped AND
	// consume wsSnapNext so the next settled adjacent move morphs cleanly.
	g.SetTargetPanelStatus(ModeWorkspace, PanelNone, len(ws2), CompactStatus{}, now)
	g.SetWorkspaces(ws2, now)
	if g.wsAnimating || g.wsSnapNext {
		t.Fatalf("re-entry with identical snapshot left animating=%v snapNext=%v", g.wsAnimating, g.wsSnapNext)
	}
	now = now.Add(MorphDuration)
	g.StepAt(now)
	if !g.SetWorkspaces(ws3, now) {
		t.Fatal("settled adjacent move after re-entry failed to animate (wsSnapNext leaked)")
	}
}

func TestRecordingHourRolloverInsideDrawRetargetsWidth(t *testing.T) {
	boot := &fakeBootClock{now: 100*time.Second + 59*time.Minute + 59*time.Second}
	island, clock, _ := newUXIsland(t, boot)
	info := RecordingState{Active: true, PID: 77, StartTicks: 999, StartBoot: 100 * time.Second, StartKnown: true}
	island.SetRecording(info, clock.now)
	clock.now = clock.now.Add(MorphDuration)
	island.Advance(clock.now)
	_, _, pill := islandDraw(t, island, 1)
	if pill.Width != int32(theme.IslandCompactElapsedWidth) {
		t.Fatalf("pre-rollover pill width = %d, want %d", pill.Width, theme.IslandCompactElapsedWidth)
	}

	// Cross 59:59 -> 1:00:00 and invoke draw() directly without HandleExpiry/Tick.
	boot.now += 2 * time.Second
	clock.now = clock.now.Add(2 * time.Second)
	islandDraw(t, island, 1)
	island.mu.Lock()
	targetW := island.geom.to.w
	animating := island.geom.Animating()
	island.mu.Unlock()
	if targetW != float64(theme.IslandCompactElapsedHourWidth) || !animating {
		t.Fatalf("draw() rollover did not retarget width: to.w=%.0f animating=%v", targetW, animating)
	}

	// Settling via onFrame reaches 152 px and paints the hour elapsed text.
	clock.now = clock.now.Add(MorphDuration)
	island.onFrame()
	pixels, _, settledPill := islandDraw(t, island, 1)
	if settledPill.Width != int32(theme.IslandCompactElapsedHourWidth) {
		t.Fatalf("post-rollover settled pill width = %d, want %d", settledPill.Width, theme.IslandCompactElapsedHourWidth)
	}
	// Verify elapsed text region (x in [pill.X+64, pill.X+130]) has lit text pixels.
	lit := 0
	stride := CompactWidth * 4
	for y := settledPill.Y + 6; y < settledPill.Y+settledPill.Height-6; y++ {
		for x := settledPill.X + 64; x < settledPill.X+130; x++ {
			offset := int(y*stride + x*4)
			if pixels[offset] > 100 || pixels[offset+1] > 100 || pixels[offset+2] > 100 {
				lit++
			}
		}
	}
	if lit == 0 {
		t.Fatal("post-rollover 152 px Clock left elapsed text blank")
	}
}

func TestRecordingElapsed100HoursSchedulesHourlyWake(t *testing.T) {
	boot := &fakeBootClock{now: 100*time.Hour + 250*time.Millisecond + 40*time.Second}
	island, clock, _ := newUXIsland(t, boot)
	info := RecordingState{Active: true, PID: 77, StartTicks: 999, StartBoot: 40 * time.Second, StartKnown: true}
	island.SetRecording(info, clock.now)

	island.mu.Lock()
	deadline := island.timerDeadline
	island.mu.Unlock()
	wantDeadline := clock.now.Add(time.Hour - 250*time.Millisecond)
	if !deadline.Equal(wantDeadline) {
		t.Fatalf("100h+ timer deadline = %v, want hourly %v", deadline, wantDeadline)
	}

	// Advancing by 1 second inside the 100h bucket must not report a display change.
	boot.now += time.Second
	island.mu.Lock()
	changed := island.updateRecordingElapsedLocked()
	island.mu.Unlock()
	if changed {
		t.Fatal("100h+ 1-second tick falsely reported an elapsed display change")
	}

	// Crossing into 101h must report a change.
	boot.now += time.Hour
	island.mu.Lock()
	changed = island.updateRecordingElapsedLocked()
	island.mu.Unlock()
	if !changed {
		t.Fatal("100h -> 101h hour boundary did not report an elapsed display change")
	}

	// Straddling 99:59:59 -> 100h between sampling and timer scheduling must
	// schedule an immediate wake (delay 0) instead of sleeping an hour.
	boot.now = 99*time.Hour + 59*time.Minute + 59*time.Second + 999*time.Millisecond + 40*time.Second
	island.mu.Lock()
	island.updateRecordingElapsedLocked()
	boot.now = 100*time.Hour + 1*time.Millisecond + 40*time.Second
	island.scheduleTimerLocked(clock.now)
	straddleDeadline := island.timerDeadline
	island.mu.Unlock()
	if !straddleDeadline.Equal(clock.now) {
		t.Fatalf("99:59:59 -> 100h straddle deadline = %v, want immediate %v", straddleDeadline, clock.now)
	}
}

func TestNarrowOverflowRawFrameWithoutSelectionDrawsNoActiveCapsule(t *testing.T) {
	faces := testFaces(t, 1)
	width, height := CompactWidth, CompactHeight
	stride := width * 4
	pixels := make([]byte, int(stride*height))
	workspaces := make([]Workspace, 15)
	for i := range workspaces {
		workspaces[i] = Workspace{ID: uint64(i + 1), Idx: i + 1}
	}
	frame := Frame{
		Mode:       ModeWorkspace,
		Now:        testBase,
		Workspaces: workspaces,
		PillW:      58,
		PillH:      CompactPillHeight,
		PillRadius: CompactPillRadius,
	}
	Draw(pixels, width, height, stride, 1, frame, faces)
	pill := pillPhysicalRect(frame.PillW, frame.PillH, width, height, 1)
	for y := pill.Y; y < pill.Y+pill.Height; y++ {
		for x := pill.X; x < pill.X+pill.Width; x++ {
			offset := int(y*stride + x*4)
			b, g, r, a := pixels[offset], pixels[offset+1], pixels[offset+2], pixels[offset+3]
			if a == 255 && r == theme.AccentForeground.R && g == theme.AccentForeground.G && b == theme.AccentForeground.B {
				t.Fatalf("narrow unselected overflow raw frame painted false active accent pixel at (%d,%d)", x, y)
			}
		}
	}
}
