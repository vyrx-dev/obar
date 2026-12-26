package carousel

import (
	"fmt"
	"math"
	"testing"
	"time"
)

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestMotionEasesAndSettles(t *testing.T) {
	base := time.Unix(100, 0)
	m := Motion{Duration: 180 * time.Millisecond}
	if applied := m.Step(1, base); applied != 1 || !m.Active || m.From != 1 || m.Pending != 0 {
		t.Fatalf("first step = applied %d motion %+v", applied, m)
	}
	if off, active := m.OffsetAt(base); off != 1 || !active {
		t.Fatalf("start offset = %v/%v, want 1/true", off, active)
	}
	mid := base.Add(90 * time.Millisecond)
	off, active := m.OffsetAt(mid)
	if !active || off <= 0 || off >= 1 {
		t.Fatalf("mid offset = %v/%v, want between 0 and 1", off, active)
	}
	if got, want := off, 0.125; math.Abs(got-want) > 1e-9 {
		t.Fatalf("mid offset = %v, want %v", got, want)
	}
	if off, active := m.OffsetAt(base.Add(180 * time.Millisecond)); off != 0 || active {
		t.Fatalf("end offset = %v/%v, want 0/false", off, active)
	}
	// Monotonic clock backwards clamps to the start.
	if off, active := m.OffsetAt(base.Add(-time.Second)); !almostEqual(off, 1) || !active {
		t.Fatalf("before start = %v/%v, want 1/true", off, active)
	}
}

func TestMotionRapidStepsRetargetFromLiveOffset(t *testing.T) {
	base := time.Unix(200, 0)
	m := Motion{Duration: 180 * time.Millisecond}
	m.Step(1, base)
	mid := base.Add(30 * time.Millisecond)
	live, _ := m.OffsetAt(mid)
	if applied := m.Step(1, mid); applied != 1 {
		t.Fatalf("second applied = %d, want 1", applied)
	}
	if !almostEqual(m.From, live+1) || m.Pending != 0 {
		t.Fatalf("retarget = From %.6f Pending %d, want %.6f/0", m.From, m.Pending, live+1)
	}
	// A third step at the 2-slot boundary coalesces into Pending without
	// truncating the already-moving offset.
	before, _ := m.OffsetAt(mid)
	if applied := m.Step(1, mid); applied != 0 {
		t.Fatalf("boundary applied = %d, want 0 with coalescing", applied)
	}
	if m.Pending != 1 || m.From > ActiveLimit {
		t.Fatalf("boundary motion = %+v", m)
	}
	if after, _ := m.OffsetAt(mid); !almostEqual(before, after) {
		t.Fatalf("boundary step moved offset %v -> %v", before, after)
	}
}

func TestMotionPendingDrainsInBoundedLegs(t *testing.T) {
	base := time.Unix(300, 0)
	m := Motion{Duration: 180 * time.Millisecond}
	if applied := m.Step(5, base); applied != 2 {
		t.Fatalf("Step(5) applied = %d, want 2", applied)
	}
	if m.From != 2 || m.Pending != 3 || !m.Active {
		t.Fatalf("Step(5) motion = %+v, want From 2 Pending 3 active", m)
	}
	// Before the leg completes Advance is a no-op.
	if step := m.Advance(base.Add(10 * time.Millisecond)); step != 0 || m.Pending != 3 {
		t.Fatalf("early Advance = %d pending %d", step, m.Pending)
	}
	end := base.Add(180 * time.Millisecond)
	if step := m.Advance(end); step != 2 || m.Pending != 1 || m.From != 2 || !m.Active {
		t.Fatalf("first Advance = %d motion %+v", step, m)
	}
	if step := m.Advance(end.Add(180 * time.Millisecond)); step != 1 || m.Pending != 0 || m.From != 1 || !m.Active {
		t.Fatalf("second Advance = %d motion %+v", step, m)
	}
	late := end.Add(400 * time.Millisecond)
	if off, active := m.OffsetAt(late); off != 0 || active {
		t.Fatalf("final offset = %v/%v", off, active)
	}
	if step := m.Advance(late); step != 0 || m.Active {
		t.Fatalf("final Advance = %d motion %+v", step, m)
	}
}

func TestMotionReverseCancelsPendingFirst(t *testing.T) {
	base := time.Unix(400, 0)
	m := Motion{Duration: 180 * time.Millisecond}
	m.Step(5, base) // From 2, Pending 3
	if m.Pending != 3 {
		t.Fatalf("setup pending = %d", m.Pending)
	}
	// Reverse one: cancels one pending step and leaves the live leg alone.
	if applied := m.Step(-1, base); applied != 0 {
		t.Fatalf("reverse applied = %d, want 0", applied)
	}
	if m.Pending != 2 || m.From != 2 {
		t.Fatalf("reverse motion = %+v, want From 2 Pending 2", m)
	}
	// Reverse three more: cancels the remaining pending and starts a live -1 leg.
	mid := base.Add(20 * time.Millisecond)
	live, _ := m.OffsetAt(mid)
	if applied := m.Step(-3, mid); applied != -1 {
		t.Fatalf("reverse 3 applied = %d, want -1 (one after pending cancellation)", applied)
	}
	if !almostEqual(m.From, live-1) || m.Pending != 0 {
		t.Fatalf("reverse retarget motion = %+v, live-1=%.6f", m, live-1)
	}
	if m.From < -ActiveLimit || m.From > ActiveLimit {
		t.Fatalf("retarget outside [-2,2]: %v", m.From)
	}
}

func TestMotionStepWithinBoundsGrowsImmediately(t *testing.T) {
	base := time.Unix(500, 0)
	m := Motion{Duration: 180 * time.Millisecond}
	m.Step(1, base)
	m.Step(1, base)
	if m.From != 2 || m.Pending != 0 || !m.Active {
		t.Fatalf("two steps = %+v, want From 2", m)
	}
	// A reversal within bounds retargets smoothly from the live offset.
	live, _ := m.OffsetAt(base.Add(50 * time.Millisecond))
	m.Step(-1, base.Add(50*time.Millisecond))
	if !almostEqual(m.From, live-1) || m.Pending != 0 {
		t.Fatalf("reverse within bounds = %+v, want %.6f", m, live-1)
	}
	m.Step(-1, base.Add(50*time.Millisecond))
	live, _ = m.OffsetAt(base.Add(50 * time.Millisecond))
	m.Step(-1, base.Add(50*time.Millisecond))
	if math.Abs(m.From) > ActiveLimit {
		t.Fatalf("From outside bound: %v", m.From)
	}
	_ = live
}

func TestMotionResetClearsPendingAndPreservesDuration(t *testing.T) {
	base := time.Unix(600, 0)
	m := Motion{Duration: 180 * time.Millisecond}
	m.Step(5, base)
	m.Reset()
	if m.Active || m.From != 0 || m.Pending != 0 || m.Duration != 180*time.Millisecond {
		t.Fatalf("Reset motion = %+v", m)
	}
	if off, active := m.OffsetAt(base); off != 0 || active {
		t.Fatalf("Reset offset = %v/%v", off, active)
	}
}

func TestAnchorOffsetKeepsConstantGapInFlight(t *testing.T) {
	metrics := Metrics{FocalW: 272, FocalH: 153, SideW: 144, SideH: 81, FocalR: 10, SideR: 6, Gap: 12}
	sidePitch := metrics.FocalW/2 + metrics.Gap + metrics.SideW/2
	outerPitch := sidePitch + metrics.SideW + metrics.Gap
	if sidePitch != 220 || outerPitch != 376 {
		t.Fatalf("pitches = %v/%v, want 220/376", sidePitch, outerPitch)
	}
	if got := AnchorOffset(0, sidePitch, outerPitch); got != 0 {
		t.Fatalf("origin offset = %v", got)
	}
	if got := AnchorOffset(1, sidePitch, outerPitch); got != sidePitch {
		t.Fatalf("side offset = %v, want %v", got, sidePitch)
	}
	if got := AnchorOffset(2, sidePitch, outerPitch); got != outerPitch {
		t.Fatalf("outer offset = %v, want %v", got, outerPitch)
	}
	if got := AnchorOffset(-0.5, sidePitch, outerPitch); got != -110 {
		t.Fatalf("negative half offset = %v, want -110", got)
	}
	// Check gaps for every pair of adjacent slots across an animated offset.
	for _, offset := range []float64{-2, -1.5, -0.73, 0, 0.31, 0.5, 0.87, 1, 1.4, 2} {
		cards := make([]Rect, 0, 5)
		for slot := -2; slot <= 2; slot++ {
			card := CardAt(metrics, 360, 124.5, float64(slot)+offset)
			cards = append(cards, card.Rect)
		}
		for i := 1; i < len(cards); i++ {
			gap := cards[i].X - (cards[i-1].X + cards[i-1].W)
			if math.Abs(gap-12) > 1e-9 {
				t.Fatalf("offset %v slot %d gap = %v, want 12", offset, i-2, gap)
			}
		}
	}
}

func TestCardAtDesktopAndFractionalGeometry(t *testing.T) {
	metrics := Metrics{FocalW: 272, FocalH: 153, SideW: 144, SideH: 81, FocalR: 10, SideR: 6, Gap: 12}
	want := map[int]Rect{
		0:  {224, 48, 272, 153},
		-1: {68, 84, 144, 81},
		1:  {508, 84, 144, 81},
		-2: {-88, 84, 144, 81},
		2:  {664, 84, 144, 81},
	}
	for slot, rect := range want {
		card := CardAt(metrics, 360, 124.5, float64(slot))
		if card.Rect != rect {
			t.Fatalf("slot %d rect = %+v, want %+v", slot, card.Rect, rect)
		}
	}
	focal := CardAt(metrics, 360, 124.5, 0)
	if focal.Focus != 1 || focal.Radius != 10 || focal.Pos != 0 {
		t.Fatalf("focal card = %+v", focal)
	}
	side := CardAt(metrics, 360, 124.5, 1)
	if side.Focus != 0 || side.Radius != 6 {
		t.Fatalf("side card = %+v", side)
	}
	mid := CardAt(metrics, 360, 124.5, 0.5)
	if mid.Focus != 0.5 {
		t.Fatalf("mid focus = %v, want 0.5", mid.Focus)
	}
	if mid.Rect.W != (272+144)/2.0 || mid.Rect.H != (153+81)/2.0 || mid.Radius != 8 {
		t.Fatalf("mid card = %+v", mid)
	}
	if mid.Rect.X+mid.Rect.W/2 != 360+110 {
		t.Fatalf("mid center x = %v, want 470", mid.Rect.X+mid.Rect.W/2)
	}
}

func TestRoundPhysicalIndependentEdges(t *testing.T) {
	r := Rect{X: 10.3, Y: 4.6, W: 100.4, H: 50.2}
	for _, tc := range []struct {
		scale  int32
		left   int32
		right  int32
		top    int32
		bottom int32
	}{
		{1, 10, 111, 5, 55},
		{2, 21, 221, 9, 110},
		{3, 31, 332, 14, 164},
	} {
		got := RoundPhysical(0, 0, r, tc.scale)
		if got.X != tc.left || got.Y != tc.top || got.X+got.W != tc.right || got.Y+got.H != tc.bottom {
			t.Fatalf("scale %d = %+v, want edges %d..%d, %d..%d", tc.scale, got, tc.left, tc.right, tc.top, tc.bottom)
		}
		if got.W < 0 || got.H < 0 {
			t.Fatalf("negative pixel size: %+v", got)
		}
	}
	odd := RoundPhysical(12.5, 3.25, r, 1)
	if odd.X != 23 || odd.Y != 8 {
		t.Fatalf("origin rounding = %+v", odd)
	}
}

func TestWrapAndShortListDeduplication(t *testing.T) {
	if WrapIndex(4, 1, 5) != 0 || WrapIndex(0, -1, 5) != 4 || WrapIndex(-1, 1, 0) != 0 {
		t.Fatal("wrap mismatch")
	}
	cases := []struct {
		count int
		want  map[int]int
	}{
		{1, map[int]int{0: 0}},
		{2, map[int]int{0: 0, 1: 1}},
		{3, map[int]int{0: 0, 1: 1, -1: 2}},
		{4, map[int]int{0: 0, 1: 1, -1: 3, 2: 2}},
	}
	for _, tc := range cases {
		for slot := -MaxSlot; slot <= MaxSlot; slot++ {
			got, ok := SlotIndex(0, slot, tc.count)
			want, present := tc.want[slot]
			if ok != present || (ok && got != want) {
				t.Fatalf("count %d slot %d = %d/%v, want %d/%v", tc.count, slot, got, ok, want, present)
			}
		}
	}
	// Every short list (< SnapshotSlots) assigns each distinct card once.
	for count := 1; count < SnapshotSlots; count++ {
		seen := map[int]bool{}
		for slot := -MaxSlot; slot <= MaxSlot; slot++ {
			if got, ok := SlotIndex(0, slot, count); ok {
				if seen[got] {
					t.Fatalf("count %d duplicated index %d", count, got)
				}
				seen[got] = true
			}
		}
		if len(seen) != count {
			t.Fatalf("count %d present = %d, want all distinct", count, len(seen))
		}
	}
	// Lists of SnapshotSlots or more wrap every slot.
	for _, count := range []int{SnapshotSlots, 10} {
		for slot := -MaxSlot; slot <= MaxSlot; slot++ {
			got, ok := SlotIndex(1, slot, count)
			if !ok || got != WrapIndex(1, slot, count) {
				t.Fatalf("count %d slot %d = %d/%v", count, slot, got, ok)
			}
		}
	}
}

func TestResolvedSlotsFollowLiveVisualCenter(t *testing.T) {
	// Two cards stepping right: base=1, offset=+1 keeps old item 0 at visual
	// position 0 (slot -1) instead of teleporting it to slot +2.
	slots := ResolvedSlots(1, 2, 1, nil)
	if got := slots[-1+MaxSlot]; got != 0 {
		t.Fatalf("slot -1 item = %d, want 0", got)
	}
	if got := slots[0+MaxSlot]; got != 1 {
		t.Fatalf("slot 0 item = %d, want 1", got)
	}
	// Deterministic default tie prefers the right-hand occurrence at rest.
	rest := ResolvedSlots(0, 2, 0, nil)
	if got := rest[1+MaxSlot]; got != 1 {
		t.Fatalf("settled two-card right slot = %d, want 1", got)
	}
	// Preferred visual positions resolve an exact tie in the other direction.
	preferred := []float64{0, -1}
	prefSlots := ResolvedSlots(0, 2, 0, preferred)
	if got := prefSlots[-1+MaxSlot]; got != 1 {
		t.Fatalf("preferred left slot = %d, want 1", got)
	}
	if prefSlots[1+MaxSlot] != -1 {
		t.Fatalf("preferred right slot = %d, want absent", prefSlots[1+MaxSlot])
	}
}

func TestResolvedSlotsSameDirectionRetargetingIsRightContinuous(t *testing.T) {
	for _, count := range []int{2, 3, 4} {
		for _, direction := range []int{1, -1} {
			name := fmt.Sprintf("count%d_dir%+d", count, direction)
			t.Run(name, func(t *testing.T) {
				sign := float64(direction)
				// Settled start, then two same-direction steps. After the
				// retarget the logical base is two slots ahead of the start
				// and the live leg starts near +-1.422 easing to zero.
				base := WrapIndex(0, 2*direction, count)
				offsets := []float64{1.422 * sign, 1.0 * sign, 0.5 * sign}
				var prevPos [SnapshotSlots]float64
				for _, offset := range offsets {
					resolved := ResolvedSlots(base, count, offset, nil)
					seen := map[int]bool{}
					for slot := -MaxSlot; slot <= MaxSlot; slot++ {
						item := resolved[slot+MaxSlot]
						if item < 0 {
							continue
						}
						if seen[item] {
							t.Fatalf("offset %v duplicated item %d", offset, item)
						}
						seen[item] = true
						prevPos[item] = float64(slot) + offset
					}
					if len(seen) != count {
						t.Fatalf("offset %v present %d, want %d", offset, len(seen), count)
					}
					// Tie at +-1 must match the assignment just inside it so
					// the shift is right-continuous as the carousel eases.
					if offset == 1.0*sign {
						inside := ResolvedSlots(base, count, offset-0.001*sign, nil)
						if resolved != inside {
							t.Fatalf("offset %v assignment %v not right-continuous with %v", offset, resolved, inside)
						}
					}
				}
				// A tiny offset just before settlement keeps the same slots;
				// settling at zero with preferred visual positions must not flip.
				epsilon := 0.001 * sign
				near := ResolvedSlots(base, count, epsilon, nil)
				settledSlots := map[int]float64{}
				for slot := -MaxSlot; slot <= MaxSlot; slot++ {
					if item := near[slot+MaxSlot]; item >= 0 {
						prevPos[item] = float64(slot) + epsilon
						settledSlots[item] = float64(slot)
					}
				}
				if len(settledSlots) != count {
					t.Fatalf("near-settled items = %d, want %d", len(settledSlots), count)
				}
				settled := ResolvedSlots(base, count, 0, prevPos[:count])
				for item, want := range settledSlots {
					found := false
					for slot := -MaxSlot; slot <= MaxSlot; slot++ {
						if settled[slot+MaxSlot] != item {
							continue
						}
						found = true
						if !almostEqual(float64(slot), want) {
							t.Fatalf("settlement jumped item %d slot %v -> %v", item, want, float64(slot))
						}
					}
					if !found {
						t.Fatalf("settlement dropped item %d", item)
					}
				}
			})
		}
	}
}

func TestShortListItemPositionsStayContinuousThroughFirstFrame(t *testing.T) {
	// At the first frame of a right step, base shifts by +1 and offset starts
	// at +1, so nearest-occurrence resolution must preserve every visual
	// position from the settled canonical layout for lists of 2, 3 and 4.
	for _, count := range []int{2, 3, 4} {
		before := ResolvedSlots(0, count, 0, nil)
		after := ResolvedSlots(1, count, 1, nil)
		posBefore := map[int]float64{}
		posAfter := map[int]float64{}
		for slot := -MaxSlot; slot <= MaxSlot; slot++ {
			if item := before[slot+MaxSlot]; item >= 0 {
				posBefore[item] = float64(slot)
			}
			if item := after[slot+MaxSlot]; item >= 0 {
				posAfter[item] = float64(slot) + 1
			}
		}
		for item := 0; item < count; item++ {
			if !almostEqual(posBefore[item], posAfter[item]) {
				t.Fatalf("count %d item %d moved on first frame %v -> %v", count, item, posBefore[item], posAfter[item])
			}
		}
	}
}

func TestOrderedSlotsPaintFocalLast(t *testing.T) {
	for _, offset := range []float64{-2, -0.37, 0, 0.5, 1.25, 2} {
		order := OrderedSlots(offset)
		seen := map[int]bool{}
		prevDistance := math.Inf(1)
		for _, slot := range order {
			if slot < -MaxSlot || slot > MaxSlot || seen[slot] {
				t.Fatalf("offset %v bad order %v", offset, order)
			}
			seen[slot] = true
			distance := math.Abs(float64(slot) + offset)
			if distance > prevDistance+1e-9 {
				t.Fatalf("offset %v order %v not farthest-first at slot %d", offset, order, slot)
			}
			prevDistance = distance
		}
		// Focal (nearest to pos 0) must paint last.
		last := order[len(order)-1]
		lastDistance := math.Abs(float64(last) + offset)
		for slot := -MaxSlot; slot <= MaxSlot; slot++ {
			if d := math.Abs(float64(slot) + offset); d < lastDistance-1e-9 {
				t.Fatalf("offset %v slot %d nearer than last %d", offset, slot, last)
			}
		}
	}
}

func TestPreviewSlotsDemandOrderAndTransitionCap(t *testing.T) {
	base := time.Unix(700, 0)
	settled := Motion{}
	slots, count := PreviewSlots(settled, base)
	want := [WindowSize]int{0, -1, 1, -2, 2, -3, 3}
	if count != WindowSize {
		t.Fatalf("settled count = %d, want %d", count, WindowSize)
	}
	for i := range want {
		if slots[i] != want[i] {
			t.Fatalf("settled order = %v, want %v", slots[:count], want)
		}
	}
	right := Motion{Duration: 180 * time.Millisecond}
	right.Step(2, base)
	slots, count = PreviewSlots(right, base)
	if count != DemandCapacity || slots[WindowSize] != -4 {
		t.Fatalf("right transition = %d %v, want 8 with -4", count, slots[:count])
	}
	left := Motion{Duration: 180 * time.Millisecond}
	left.Step(-2, base)
	slots, count = PreviewSlots(left, base)
	if count != DemandCapacity || slots[WindowSize] != 4 {
		t.Fatalf("left transition = %d %v, want 8 with +4", count, slots[:count])
	}
	// A single-slot transition stays at the seven settled paths.
	one := Motion{Duration: 180 * time.Millisecond}
	one.Step(1, base)
	if _, count := PreviewSlots(one, base); count != WindowSize {
		t.Fatalf("single transition count = %d, want 7", count)
	}
	// After settling only the seven remained.
	if _, count := PreviewSlots(right, base.Add(180*time.Millisecond)); count != WindowSize {
		t.Fatalf("settled after transition count = %d, want 7", count)
	}
}
