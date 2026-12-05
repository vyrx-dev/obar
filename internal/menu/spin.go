package menu

import (
	"image/color"
	"math"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
)

// The refresh ring makes one full turn per spinTurnDuration while a scan or a
// usage read runs, so the motion is smooth instead of the four fixed quarter
// turns it used to have.
const spinTurnDuration = 850 * time.Millisecond

// The ring is a 270° arc with a 90° gap, sized to sit inside the header's
// 28 px button at any scale.
const (
	spinRingRadius     float64 = 7.5
	spinRingStroke     float64 = 1.8
	spinRingSweep      float64 = 3 * math.Pi / 2
	spinRingSampleGrid         = 3
)

// syncSpinLocked starts or stops the header spinner to match the current
// header and open state. The caller repaints; a start while the card is open
// also kicks one frame so the frame loop can pick the spin up.
func (m *Menu) syncSpinLocked() {
	inlineSpin := false
	for _, item := range m.items {
		if item.Footer && item.FooterSpin && item.ActionIcon != 0 {
			inlineSpin = true
			break
		}
		if (len(item.Tabs) > 0 || item.ActionRow) && item.ActionSpin && item.ActionIcon != 0 {
			inlineSpin = true
			break
		}
	}
	want := m.open && ((m.header.ExtraActionSpin && m.header.ExtraActionIcon != 0) || inlineSpin)
	m.animMu.Lock()
	was := m.spinActive
	switch {
	case want && !was:
		m.spinActive = true
		m.spinStart = time.Now()
	case !want && was:
		m.spinActive = false
	}
	m.animMu.Unlock()
	if want && !was {
		m.spinAngle.Store(math.Float64bits(0))
		m.spinOn.Store(true)
	}
	if !want && was {
		// One final upright frame; its callback finds nothing left to drive.
		m.spinOn.Store(false)
		m.spinAngle.Store(math.Float64bits(0))
		if m.popup != nil {
			m.popup.Invalidate()
		}
	}
	if want && !was && m.popup != nil {
		m.popup.Invalidate()
	}
}

// stopSpinLocked ends the rotation when the card closes or is destroyed.
func (m *Menu) stopSpinLocked() {
	m.animMu.Lock()
	m.spinActive = false
	m.animMu.Unlock()
	m.spinOn.Store(false)
	m.spinAngle.Store(math.Float64bits(0))
}

// drawSpinRing paints the refresh indicator: a flat 270° ring with a
// 90° gap, rotated clockwise by angle. The stroke is anti-aliased with
// subpixel samples and blended one pixel at a time, so the ring stays smooth
// at any scale without a cached raster or a rotation buffer.
func drawSpinRing(canvas *render.Canvas, centreX, centreY, scale, angle float64, col color.RGBA) {
	radius := spinRingRadius * scale
	halfStroke := spinRingStroke * scale / 2
	outer := radius + halfStroke
	left := int32(math.Floor(centreX - outer - 1))
	top := int32(math.Floor(centreY - outer - 1))
	right := int32(math.Ceil(centreX + outer + 1))
	bottom := int32(math.Ceil(centreY + outer + 1))
	for y := top; y <= bottom; y++ {
		for x := left; x <= right; x++ {
			if spinRingPixelSkips(x, y, centreX, centreY, radius, halfStroke) {
				continue
			}
			coverage := spinRingCoverage(float64(x), float64(y), centreX, centreY, radius, halfStroke, angle)
			if coverage <= 0 {
				continue
			}
			pixel := col
			pixel.A = uint8(math.Round(float64(col.A) * coverage))
			canvas.FillRect(x, y, 1, 1, pixel)
		}
	}
}

// spinRingPixelSkips rejects a whole pixel that lies entirely inside the
// inner disc or entirely outside the stroke band, so only the annulus pays for
// the per-subsample angle test.
func spinRingPixelSkips(x, y int32, centreX, centreY, radius, halfStroke float64) bool {
	inner := radius - halfStroke
	outer := radius + halfStroke
	left, top := float64(x), float64(y)
	right, bottom := left+1, top+1
	nearX := math.Min(math.Max(centreX, left), right)
	nearY := math.Min(math.Max(centreY, top), bottom)
	minDistanceSquared := (nearX-centreX)*(nearX-centreX) + (nearY-centreY)*(nearY-centreY)
	if minDistanceSquared >= outer*outer {
		return true
	}
	maxDistanceSquared := 0.0
	for _, cornerX := range [2]float64{left, right} {
		for _, cornerY := range [2]float64{top, bottom} {
			dx, dy := cornerX-centreX, cornerY-centreY
			if distanceSquared := dx*dx + dy*dy; distanceSquared > maxDistanceSquared {
				maxDistanceSquared = distanceSquared
			}
		}
	}
	return maxDistanceSquared <= inner*inner
}

// spinRingCoverage samples the annulus and the swept sector inside one
// destination pixel. The angle is measured clockwise from 12 o'clock, and the
// gap trails the start of the arc.
func spinRingCoverage(x, y, centreX, centreY, radius, halfStroke, angle float64) float64 {
	innerSquared := (radius - halfStroke) * (radius - halfStroke)
	outerSquared := (radius + halfStroke) * (radius + halfStroke)
	inside := 0
	for sampleY := 0; sampleY < spinRingSampleGrid; sampleY++ {
		for sampleX := 0; sampleX < spinRingSampleGrid; sampleX++ {
			dx := x + (float64(sampleX)+0.5)/spinRingSampleGrid - centreX
			dy := y + (float64(sampleY)+0.5)/spinRingSampleGrid - centreY
			distanceSquared := dx*dx + dy*dy
			if distanceSquared < innerSquared || distanceSquared > outerSquared {
				continue
			}
			offset := math.Mod(math.Atan2(dx, -dy)-angle, 2*math.Pi)
			if offset < 0 {
				offset += 2 * math.Pi
			}
			if offset > spinRingSweep {
				continue
			}
			inside++
		}
	}
	samples := spinRingSampleGrid * spinRingSampleGrid
	return float64(inside) / float64(samples)
}
