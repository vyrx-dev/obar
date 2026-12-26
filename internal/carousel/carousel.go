// Package carousel implements the pure geometry and motion model behind the
// wallpaper picker's five-card strip. It owns no goroutines, locks, timers,
// filesystem state, or Wayland imports; callers pass every time value in.
package carousel

import (
	"math"
	"time"
)

const (
	// DefaultDuration is the 180 ms ease-out used for one carousel leg.
	DefaultDuration = 180 * time.Millisecond
	// ActiveLimit bounds one active leg in card slots.
	ActiveLimit = 2.0
	// MaxSlot is the farthest slot in the fixed draw snapshot (-4..+4).
	MaxSlot = 4
	// SnapshotSlots is the number of fixed draw snapshot slots.
	SnapshotSlots = MaxSlot*2 + 1
	// WindowSize is the settled preview demand window (0, +-1, +-2, +-3).
	WindowSize = 7
	// DemandCapacity is the maximum preview demand in a directional transition.
	DemandCapacity = 8
)

// Metrics are the physical-pixel card dimensions used by the carousel. All
// values are in the same unit; at 1x the desktop picker uses the theme's
// logical pixel values.
type Metrics struct {
	FocalW, FocalH float64
	SideW, SideH   float64
	FocalR, SideR  float64
	Gap            float64
}

// Rect is a floating-point rectangle relative to the card origin.
type Rect struct {
	X, Y, W, H float64
}

// PixelRect is an integer physical-pixel rectangle.
type PixelRect struct {
	X, Y, W, H int32
}

// Slot is one card position in the carousel.
type Slot struct {
	Slot   int
	Index  int
	Pos    float64
	Focus  float64
	Rect   Rect
	Radius float64
}

// Motion is the carousel's continuous slot-space offset. OffsetAt eases From
// toward zero over Duration; Step retargets from the live offset and queues
// excess integer steps in Pending for Advance to drain in bounded legs.
type Motion struct {
	Duration time.Duration
	From     float64
	Started  time.Time
	Pending  int
	Active   bool
}

func (m *Motion) duration() time.Duration {
	if m.Duration <= 0 {
		return DefaultDuration
	}
	return m.Duration
}

// easeOutCubic starts fast and settles gently: 1 - (1-t)^3, clamped to [0,1].
// It is inlined here so the carousel geometry has no renderer dependency.
func easeOutCubic(t float64) float64 {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	remaining := 1 - t
	return 1 - remaining*remaining*remaining
}

// OffsetAt reports the live slot-space offset at now. It returns 0, false when
// the motion is settled or the current leg has reached its duration; a queued
// Pending delta is not applied until Advance is called by the frame driver.
func (m *Motion) OffsetAt(now time.Time) (offset float64, active bool) {
	if m == nil || !m.Active {
		return 0, false
	}
	if m.Started.IsZero() {
		if math.Abs(m.From) < 1e-9 {
			return 0, false
		}
		return m.From, true
	}
	elapsed := now.Sub(m.Started)
	if elapsed < 0 {
		elapsed = 0
	}
	duration := m.duration()
	if elapsed >= duration {
		return 0, false
	}
	t := float64(elapsed) / float64(duration)
	offset = m.From * (1 - easeOutCubic(t))
	if math.Abs(offset) < 1e-9 {
		offset = 0
	}
	active = m.Active && offset != 0
	return offset, active
}

// Step advances the logical selection by delta slots at now. It returns the
// immediate slot delta represented by the new active leg (immediate + pending
// always equals the original delta). Opposite pending steps are cancelled
// first, a desired offset within [-2,2] starts immediately from the live
// offset, and excess steps are coalesced into Pending.
func (m *Motion) Step(delta int, now time.Time) int {
	if m == nil || delta == 0 {
		return 0
	}
	// Reversals cancel opposite pending steps before retargeting the live leg.
	if m.Pending != 0 && ((m.Pending > 0) != (delta > 0)) {
		cancel := delta
		if cancel < 0 {
			cancel = -cancel
		}
		pending := m.Pending
		if pending < 0 {
			pending = -pending
		}
		if cancel > pending {
			cancel = pending
		}
		if m.Pending > 0 {
			m.Pending -= cancel
		} else {
			m.Pending += cancel
		}
		if delta > 0 {
			delta -= cancel
		} else {
			delta += cancel
		}
		if delta == 0 {
			return 0
		}
	}

	live, active := m.OffsetAt(now)
	if !active {
		live = 0
	}
	candidate := live + float64(delta)
	applied := delta
	if candidate > ActiveLimit {
		allowed := int(math.Floor(ActiveLimit - live))
		if allowed < 0 {
			allowed = 0
		}
		if allowed > delta {
			allowed = delta
		}
		applied = allowed
	} else if candidate < -ActiveLimit {
		allowed := int(math.Ceil(-ActiveLimit - live))
		if allowed > 0 {
			allowed = 0
		}
		if allowed < delta {
			allowed = delta
		}
		applied = allowed
	}
	m.Pending += delta - applied

	if applied == 0 {
		// The existing leg continues undisturbed while the queued steps wait.
		return 0
	}
	target := live + float64(applied)
	if math.Abs(target) < 1e-9 {
		m.From = 0
		m.Started = time.Time{}
		m.Active = false
		return applied
	}
	m.From = target
	m.Started = now
	m.Active = true
	return applied
}

// Advance starts the next bounded leg from Pending after the current leg has
// completed. It returns the slot delta applied to the new leg; 0 means the
// current leg is still moving or nothing was queued.
func (m *Motion) Advance(now time.Time) int {
	if m == nil {
		return 0
	}
	if m.Pending == 0 {
		if m.Active {
			if _, active := m.OffsetAt(now); !active {
				m.From = 0
				m.Started = time.Time{}
				m.Active = false
			}
		}
		return 0
	}
	if m.Active {
		if _, active := m.OffsetAt(now); active {
			return 0
		}
	}
	step := m.Pending
	if step > int(ActiveLimit) {
		step = int(ActiveLimit)
	} else if step < -int(ActiveLimit) {
		step = -int(ActiveLimit)
	}
	m.Pending -= step
	m.From = float64(step)
	m.Started = now
	m.Active = step != 0
	if !m.Active {
		m.From = 0
	}
	return step
}

// Reset settles the carousel immediately. Multi-step page jumps and filter
// changes use it; Duration is preserved.
func (m *Motion) Reset() {
	if m == nil {
		return
	}
	m.From = 0
	m.Started = time.Time{}
	m.Pending = 0
	m.Active = false
}

// AnchorOffset returns the signed distance of a card at position pos from the
// focal centre. sidePitch and outerPitch are the focal-to-side and side-to-
// outer-neighbour centre pitches. The piecewise-linear spacing keeps every
// adjacent edge exactly Gap apart throughout fractional motion.
func AnchorOffset(pos, sidePitch, outerPitch float64) float64 {
	distance := sidePitch*math.Min(math.Abs(pos), 1) + (outerPitch-sidePitch)*math.Max(math.Abs(pos)-1, 0)
	if pos < 0 {
		return -distance
	}
	return distance
}

func sidePitch(metrics Metrics) float64 {
	return metrics.FocalW/2 + metrics.Gap + metrics.SideW/2
}

func outerPitch(metrics Metrics) float64 {
	return sidePitch(metrics) + metrics.SideW + metrics.Gap
}

// CardAt interpolates one card's rectangle, prominence and radius for pos
// (slot + live offset) around the card centre.
func CardAt(metrics Metrics, centerX, centerY, pos float64) Slot {
	focus := 1 - math.Abs(pos)
	if focus < 0 {
		focus = 0
	} else if focus > 1 {
		focus = 1
	}
	width := metrics.SideW + (metrics.FocalW-metrics.SideW)*focus
	height := metrics.SideH + (metrics.FocalH-metrics.SideH)*focus
	radius := metrics.SideR + (metrics.FocalR-metrics.SideR)*focus
	center := centerX + AnchorOffset(pos, sidePitch(metrics), outerPitch(metrics))
	return Slot{
		Pos:    pos,
		Focus:  focus,
		Rect:   Rect{X: center - width/2, Y: centerY - height/2, W: width, H: height},
		Radius: radius,
	}
}

// RoundPhysical rounds the four physical edges independently so fractional
// origin/width steps never jitter a rounded integer size. originX/originY are
// the card origin in logical pixels and r is card-local in logical pixels.
func RoundPhysical(originX, originY float64, r Rect, scale int32) PixelRect {
	if scale < 1 {
		scale = 1
	}
	s := float64(scale)
	left := int32(math.Round((originX + r.X) * s))
	right := int32(math.Round((originX + r.X + r.W) * s))
	top := int32(math.Round((originY + r.Y) * s))
	bottom := int32(math.Round((originY + r.Y + r.H) * s))
	return PixelRect{X: left, Y: top, W: right - left, H: bottom - top}
}

// WrapIndex wraps index+delta into [0, count). A non-positive count yields 0.
func WrapIndex(index, delta, count int) int {
	if count <= 0 {
		return 0
	}
	index = (index + delta) % count
	if index < 0 {
		index += count
	}
	return index
}

// SettledSlots is the fixed priority order of the seven settled preview paths.
var SettledSlots = [WindowSize]int{0, -1, 1, -2, 2, -3, 3}

// ResolvedSlots assigns every draw slot (-4..+4) to a card index, or -1 for an
// absent slot. Lists of SnapshotSlots or more wrap every slot circularly.
// Short lists resolve each distinct card to the occurrence nearest the live
// visual centre (minimising |slot+offset|). On an equal-distance tie while
// moving, the occurrence moving inward toward the centre wins so assignment
// stays right-continuous in time. At rest, preferred (indexed by card index
// and holding each item's previous visual position) chooses the closer
// trajectory; on an exact tie, and when preferred is absent, the
// positive/right-hand occurrence wins.
func ResolvedSlots(index, count int, offset float64, preferred []float64) [SnapshotSlots]int {
	var out [SnapshotSlots]int
	for i := range out {
		out[i] = -1
	}
	if count <= 0 {
		return out
	}
	if count >= SnapshotSlots {
		for slot := -MaxSlot; slot <= MaxSlot; slot++ {
			out[slot+MaxSlot] = WrapIndex(index, slot, count)
		}
		return out
	}
	moving := math.Abs(offset) > 1e-9
	for item := 0; item < count; item++ {
		bestSlot, bestSet := 0, false
		bestDist, bestPos := 0.0, 0.0
		for slot := -MaxSlot; slot <= MaxSlot; slot++ {
			if WrapIndex(index, slot, count) != item {
				continue
			}
			pos := float64(slot) + offset
			dist := math.Abs(pos)
			better := !bestSet || dist < bestDist-1e-9
			if !better && math.Abs(dist-bestDist) <= 1e-9 {
				switch {
				case moving:
					posIn, bestIn := pos*offset > 0, bestPos*offset > 0
					better = posIn && !bestIn || posIn == bestIn && pos > bestPos
				case preferred != nil && item < len(preferred):
					curDiff := math.Abs(pos - preferred[item])
					bestDiff := math.Abs(bestPos - preferred[item])
					better = curDiff < bestDiff-1e-9 ||
						math.Abs(curDiff-bestDiff) <= 1e-9 && pos > bestPos
				default:
					better = pos > bestPos
				}
			}
			if better {
				bestSlot, bestSet, bestDist, bestPos = slot, true, dist, pos
			}
		}
		if bestSet {
			out[bestSlot+MaxSlot] = item
		}
	}
	return out
}

// SlotIndexAt maps a relative slot (-4..+4) around index to an item index at a
// live fractional offset. Lists with at least SnapshotSlots cards wrap
// circularly; short lists assign each distinct card to its nearest occurrence.
func SlotIndexAt(index, slot, count int, offset float64) (int, bool) {
	if slot < -MaxSlot || slot > MaxSlot {
		return 0, false
	}
	resolved := ResolvedSlots(index, count, offset, nil)
	item := resolved[slot+MaxSlot]
	return item, item >= 0
}

// SlotIndex maps a relative slot (-4..+4) around index at rest (offset 0).
func SlotIndex(index, slot, count int) (int, bool) {
	return SlotIndexAt(index, slot, count, 0)
}

// OrderedSlots returns the nine draw slots (-4..+4) farthest-to-nearest around
// the live offset, so the focal card always paints last.
func OrderedSlots(offset float64) [SnapshotSlots]int {
	var order [SnapshotSlots]int
	count := 0
	for slot := -MaxSlot; slot <= MaxSlot; slot++ {
		pos := count
		for pos > 0 && slotBefore(slot, order[pos-1], offset) {
			order[pos] = order[pos-1]
			pos--
		}
		order[pos] = slot
		count++
	}
	return order
}

func slotBefore(a, b int, offset float64) bool {
	distanceA := math.Abs(float64(a) + offset)
	distanceB := math.Abs(float64(b) + offset)
	if math.Abs(distanceA-distanceB) > 1e-9 {
		return distanceA > distanceB
	}
	absA, absB := a, b
	if absA < 0 {
		absA = -absA
	}
	if absB < 0 {
		absB = -absB
	}
	if absA != absB {
		return absA > absB
	}
	return a < b
}

// PreviewSlots returns the ordered preview demand slots: the seven settled
// slots 0,-1,1,-2,2,-3,3 plus one directional outer slot when the live leg
// spans more than one slot. The returned count is capped at DemandCapacity.
func PreviewSlots(motion Motion, now time.Time) ([DemandCapacity]int, int) {
	var slots [DemandCapacity]int
	count := copy(slots[:], SettledSlots[:])
	if _, active := motion.OffsetAt(now); active {
		switch {
		case motion.From > 1:
			slots[count] = -4
			count++
		case motion.From < -1:
			slots[count] = 4
			count++
		}
	}
	return slots, count
}
