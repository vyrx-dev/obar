package wl

import "testing"

func TestInputRegionOnlyEnabledWhileMapped(t *testing.T) {
	if !(&LayerSurface{}).inputRegionEnabled() {
		t.Error("a mapped surface has an empty input region")
	}
	if (&LayerSurface{hidden: true}).inputRegionEnabled() {
		t.Error("a hidden surface still takes input")
	}
	if (&LayerSurface{inputNone: true}).inputRegionEnabled() {
		t.Error("an InputNone surface still takes input")
	}
}

func TestHiddenSurfaceReservesNoExclusiveZone(t *testing.T) {
	if got := committedExclusiveZoneFor(28, false); got != -1 {
		t.Errorf("hidden 28 px bar commits zone %d, want -1", got)
	}
	if got := committedExclusiveZoneFor(28, true); got != 28 {
		t.Errorf("shown 28 px bar commits zone %d, want 28", got)
	}
	// -1 is the surface's own "reserve nothing" value and stays that way.
	if got := committedExclusiveZoneFor(-1, true); got != -1 {
		t.Errorf("a no-zone surface became %d, want -1", got)
	}
}

func TestSetExclusiveZoneRecordsTheCommittedZone(t *testing.T) {
	surface := &LayerSurface{exclusiveZone: 28}
	surface.setExclusiveZoneLocked(committedExclusiveZoneFor(surface.exclusiveZone, false))
	if surface.committedExclusiveZone != -1 {
		t.Errorf("hidden surface committed zone %d, want -1", surface.committedExclusiveZone)
	}
	surface.setExclusiveZoneLocked(surface.exclusiveZone)
	if surface.committedExclusiveZone != 28 {
		t.Errorf("shown surface committed zone %d, want 28", surface.committedExclusiveZone)
	}
}

func TestOrientationChangeSuppressesPaintUntilMatchingConfigure(t *testing.T) {
	painted := false
	surface := &LayerSurface{
		logicalW:        1920,
		logicalH:        28,
		requestedWidth:  0,
		requestedHeight: 28,
		configured:      true,
		Draw: func([]byte, int32, int32, int32, int32) {
			painted = true
		},
	}

	// Switch from horizontal 0x28 to vertical 36x0.
	surface.requestedWidth, surface.requestedHeight = 36, 0
	if shouldPaint := surface.applyGeometryStateLocked(36, 0); shouldPaint {
		t.Fatal("orientation change requested an immediate paint into old buffers")
	}
	if surface.configured {
		t.Fatal("orientation change left surface.configured true")
	}
	if !surface.waitingResize {
		t.Fatal("orientation change did not set waitingResize")
	}
	// Paint paths must stay suppressed before the matching configure arrives.
	if surface.paintLocked() || painted {
		t.Fatal("paintLocked ran while waiting for new orientation configure")
	}
	// A stale horizontal configure arriving before the new one is ignored.
	if surface.acceptConfigureLocked(1920, 28) {
		t.Fatal("stale horizontal configure was accepted while waiting for 36x0")
	}
	if surface.configured || !surface.waitingResize {
		t.Fatal("stale configure cleared waitingResize or set configured")
	}
	// Matching vertical configure restores configured state.
	if !surface.acceptConfigureLocked(36, 1080) {
		t.Fatal("matching vertical configure was rejected")
	}
	if !surface.configured || surface.waitingResize || surface.logicalW != 36 || surface.logicalH != 1080 {
		t.Fatalf("after matching configure: configured=%v waitingResize=%v size=%dx%d",
			surface.configured, surface.waitingResize, surface.logicalW, surface.logicalH)
	}
}

func TestSameSizeGeometryMoveDetectsDeferredPaint(t *testing.T) {
	surface := &LayerSurface{
		logicalW:        1920,
		logicalH:        28,
		requestedWidth:  0,
		requestedHeight: 28,
		configured:      true,
		Draw:            func([]byte, int32, int32, int32, int32) {},
	}
	// Same-axis move (top <-> bottom) knows its size and tries to paint.
	if shouldPaint := surface.applyGeometryStateLocked(0, 28); !shouldPaint {
		t.Fatal("same-size move did not request an immediate paint")
	}
	if !surface.configured || surface.waitingResize {
		t.Fatal("same-size move unexpectedly unconfigured the surface")
	}
	// When no buffer is available (or a frame callback is pending), paintLocked
	// returns false so SetGeometry falls through to an explicit wlSurface.Commit.
	if surface.paintLocked() {
		t.Fatal("paintLocked claimed a commit without buffers")
	}
}
