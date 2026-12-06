package menu

import (
	"math"
	"testing"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

const testRefreshIcon rune = '\U000F0450'

func headerTestMenu(t *testing.T) *Menu {
	t.Helper()
	m := slideTestMenu(t, theme.BarBottom, 240, 320)
	m.header = Header{
		Title:           "bluetooth",
		ActionID:        "toggle",
		Switch:          true,
		SwitchOn:        true,
		SwitchKeepOpen:  true,
		ExtraActionID:   "refresh",
		ExtraActionIcon: testRefreshIcon,
	}
	m.items = []Item{{ID: "one", Label: "one", Height: 42}}
	m.height = 320
	m.publishDrawStateLocked()
	return m
}

func headerAngle(m *Menu) float64 {
	return math.Float64frombits(m.spinAngle.Load())
}

// TestHeaderExtraButtonHitBox: the 28 px refresh square sits 6 px left of the
// switch and reports its own ID without closing the card. The switch keeps the
// card open too, so a Bluetooth toggle no longer dismisses the list.
func TestHeaderExtraButtonHitBox(t *testing.T) {
	m := headerTestMenu(t)

	// 240 - 16 indent - 36 switch = 188; 188 - 6 gap - 28 button = 154.
	// Header top is the 1 px border; (40 - 28) / 2 = 6, so y is 7..35.
	item, ok := m.itemAtLocked(168, 21)
	if !ok || item.ID != "refresh" || !item.KeepOpen || item.Disabled {
		t.Fatalf("refresh button = %+v (ok=%v)", item, ok)
	}

	m.header.ExtraActionDisabled = true
	item, ok = m.itemAtLocked(168, 21)
	if !ok || item.ID != "refresh" || !item.Disabled {
		t.Fatalf("disabled refresh button = %+v (ok=%v)", item, ok)
	}
	if item, ok = m.itemAtLocked(150, 21); ok && item.ID == "refresh" {
		t.Fatalf("the gap left of the button reported the refresh action: %+v", item)
	}

	// The switch keeps its old box; the Bluetooth header asks it to keep the
	// card open.
	item, ok = m.itemAtLocked(206, 21)
	if !ok || item.ID != "toggle" || !item.KeepOpen {
		t.Fatalf("header switch = %+v (ok=%v)", item, ok)
	}
}

// TestHeaderSwitchKeepOpenFollowsTheFlag: only the module that asks for it keeps
// the card up; a Wi-Fi-style toggle still dismisses the list.
func TestHeaderSwitchKeepOpenFollowsTheFlag(t *testing.T) {
	m := headerTestMenu(t)
	closing := m.header
	closing.SwitchKeepOpen = false
	m.SetItems(closing, m.items)

	cardY := m.cardRectLocked().y
	item, ok := m.itemAtLocked(206, cardY+21)
	if !ok || item.ID != "toggle" || item.KeepOpen {
		t.Fatalf("closing header switch = %+v (ok=%v), want no KeepOpen", item, ok)
	}

	// The disabled flag still rides along with the hit.
	closing.ActionDisabled = true
	m.SetItems(closing, m.items)
	item, ok = m.itemAtLocked(206, m.cardRectLocked().y+21)
	if !ok || item.ID != "toggle" || !item.Disabled || item.KeepOpen {
		t.Fatalf("disabled closing switch = %+v (ok=%v)", item, ok)
	}
}

// TestSpinFollowsTheHeaderFlag: SetItems starts and stops the rotation, and a
// closed card never spins.
func TestSpinFollowsTheHeaderFlag(t *testing.T) {
	m := headerTestMenu(t)
	items := m.items
	idle := m.header
	spinning := idle
	spinning.ExtraActionSpin = true

	m.SetItems(spinning, items)
	m.animMu.Lock()
	active := m.spinActive
	m.animMu.Unlock()
	if !active || !m.spinOn.Load() {
		t.Fatal("a discovering header did not start the spinner")
	}

	m.SetItems(idle, items)
	m.animMu.Lock()
	active = m.spinActive
	m.animMu.Unlock()
	if active || m.spinOn.Load() {
		t.Fatal("a finished scan kept the spinner running")
	}
	if angle := headerAngle(m); angle != 0 {
		t.Fatalf("the stopped spinner kept angle %v, want 0", angle)
	}

	// Reopening with the flag still on starts it again, and closing stops it.
	m.SetItems(spinning, items)
	m.Close()
	m.animMu.Lock()
	active = m.spinActive
	m.animMu.Unlock()
	if active || m.spinOn.Load() {
		t.Fatal("the spinner survived the card closing")
	}
	m.SetItems(spinning, items)
	m.animMu.Lock()
	active = m.spinActive
	m.animMu.Unlock()
	if active {
		t.Fatal("a closed card started spinning on SetItems")
	}
}

// TestSpinAngleAdvancesSmoothly: a frame 425 ms into the scan paints a half
// turn, and a stopped card stops advancing it.
func TestSpinAngleAdvancesSmoothly(t *testing.T) {
	m := headerTestMenu(t)
	m.animMu.Lock()
	m.spinActive = true
	m.spinStart = time.Now().Add(-spinTurnDuration / 2)
	m.animMu.Unlock()
	m.spinOn.Store(true)
	m.frameStep()
	if angle := headerAngle(m); math.Abs(angle-math.Pi) > 0.05 {
		t.Fatalf("spin angle after half a turn = %v, want pi", angle)
	}

	// A closed or settled menu with no animation does not request frames.
	m.stopSpinLocked()
	before := headerAngle(m)
	m.frameStep()
	if headerAngle(m) != before {
		t.Fatal("a stopped card kept advancing the spinner")
	}
}

// TestSpinRingIsAnAntiAliasedArc: the ring paints a bounded set of pixels at
// the secondary foreground colour, leaves the 90° gap empty, and moves with
// the angle.
func TestSpinRingIsAnAntiAliasedArc(t *testing.T) {
	drawRing := func(angle float64) *render.Canvas {
		canvas := &render.Canvas{Pix: make([]byte, 40*40*4), W: 40, H: 40, Stride: 40 * 4}
		drawSpinRing(canvas, 20, 20, 1, angle, theme.MenuSecondaryForeground)
		return canvas
	}
	coverage := func(canvas *render.Canvas, x, y int32) byte {
		return canvas.Pix[y*canvas.Stride+x*4+3]
	}

	upright := drawRing(0)
	painted := 0
	for y := int32(0); y < 40; y++ {
		for x := int32(0); x < 40; x++ {
			alpha := coverage(upright, x, y)
			if alpha == 0 {
				continue
			}
			painted++
			dx, dy := float64(x)+0.5-20, float64(y)+0.5-20
			if distance := math.Hypot(dx, dy); distance < 5.5 || distance > 9.5 {
				t.Fatalf("ring pixel (%d,%d) at distance %.2f, outside the stroke", x, y, distance)
			}
			if red := upright.Pix[y*upright.Stride+x*4+2]; red > theme.MenuSecondaryForeground.R {
				t.Fatalf("ring pixel red = %#x, want at most the foreground red", red)
			}
		}
	}
	if painted < 25 || painted > 160 {
		t.Fatalf("ring painted %d pixels, want a small bounded annulus", painted)
	}

	// A gap sample 7.5 px from the centre at 315° clockwise from 12 o'clock
	// (upper left) is empty at angle 0 and painted after a quarter turn.
	const gapX, gapY = int32(14), int32(14)
	if alpha := coverage(upright, gapX, gapY); alpha != 0 {
		t.Fatalf("the 90° gap pixel alpha = %d at angle 0, want 0", alpha)
	}
	if alpha := coverage(drawRing(math.Pi/2), gapX, gapY); alpha == 0 {
		t.Fatal("the gap pixel stayed empty after a quarter turn")
	}
}

// TestSpinningHeaderPaintsOnlyTheButton: the spinning header paints the ring
// inside the 28 px button and leaves the rest of the card identical to the
// idle glyph frame.
func TestSpinningHeaderPaintsOnlyTheButton(t *testing.T) {
	m := headerTestMenu(t)
	idle := drawSlideTest(m, 240, 320)

	m.spinOn.Store(true)
	m.spinAngle.Store(math.Float64bits(math.Pi / 4))
	spinning := drawSlideTest(m, 240, 320)

	// The header button is x 154..181, y 7..34 at scale 1.
	changedInside, changedOutside := 0, 0
	for y := int32(0); y < 320; y++ {
		for x := int32(0); x < 240; x++ {
			offset := y*idle.Stride + x*4
			same := true
			for channel := int32(0); channel < 4; channel++ {
				if idle.Pix[offset+channel] != spinning.Pix[offset+channel] {
					same = false
					break
				}
			}
			if same {
				continue
			}
			if x >= 154 && x < 182 && y >= 7 && y < 35 {
				changedInside++
			} else {
				changedOutside++
			}
		}
	}
	if changedInside == 0 {
		t.Fatal("the spinning header painted nothing inside the 28 px button")
	}
	if changedOutside != 0 {
		t.Fatalf("%d pixels outside the button changed between the idle and spinning header", changedOutside)
	}
}
