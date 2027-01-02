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

// TestHeaderPrimaryIconButton: a non-switch header draws a 28 px icon button at
// the card's right edge and reports its own action without closing the card.
func TestHeaderPrimaryIconButton(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 240, 320)
	m.header = Header{
		Title:          "notifications",
		Subtitle:       "3",
		ActionID:       "open-center",
		ActionIcon:     testRefreshIcon,
		ActionActive:   true,
		ActionKeepOpen: true,
	}
	m.items = []Item{{ID: "one", Label: "one", Height: 42}}
	m.height = 320
	m.publishDrawStateLocked()

	// 240 - 16 indent - 28 = 196; the header starts at the 1 px border, so the
	// button spans y 7..34.
	item, ok := m.itemAtLocked(210, 21)
	if !ok || item.ID != "open-center" || !item.KeepOpen || item.Disabled {
		t.Fatalf("primary icon button = %+v (ok=%v)", item, ok)
	}
	if got := m.headerHoverAtLocked(210, 21); got != 2 {
		t.Fatalf("primary icon hover = %d, want 2", got)
	}

	m.header.ActionDisabled = true
	m.publishDrawStateLocked()
	item, ok = m.itemAtLocked(210, 21)
	if !ok || item.ID != "open-center" || !item.Disabled {
		t.Fatalf("disabled primary icon button = %+v (ok=%v)", item, ok)
	}
	if got := m.headerHoverAtLocked(210, 21); got != 0 {
		t.Fatalf("disabled primary icon hover = %d, want none", got)
	}
}

// TestHeaderExtraSitsLeftOfThePrimaryIcon: with no switch, the secondary
// button keeps its 6 px gap and shifts left by exactly one button.
func TestHeaderExtraSitsLeftOfThePrimaryIcon(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 240, 320)
	m.header = Header{
		Title:           "notifications",
		ActionID:        "open-center",
		ActionIcon:      testRefreshIcon,
		ExtraActionID:   "clear",
		ExtraActionIcon: testRefreshIcon,
	}
	m.items = []Item{{ID: "one", Label: "one", Height: 42}}
	m.height = 320
	m.publishDrawStateLocked()

	// 196 - 6 gap - 28 = 162..189.
	item, ok := m.itemAtLocked(175, 21)
	if !ok || item.ID != "clear" {
		t.Fatalf("extra icon button = %+v (ok=%v)", item, ok)
	}
	if got := m.headerHoverAtLocked(175, 21); got != 1 {
		t.Fatalf("extra icon hover = %d, want 1", got)
	}
	if item, ok = m.itemAtLocked(210, 21); !ok || item.ID != "open-center" {
		t.Fatalf("primary icon button = %+v (ok=%v)", item, ok)
	}
}

// TestHeaderPrimaryIconButtonPaintsActiveColour: an active primary icon is a
// colour-only state: no permanent pill fill, but the glyph turns warning amber.
func TestHeaderPrimaryIconButtonPaintsActiveColour(t *testing.T) {
	opaqueSurface(t)
	m := slideTestMenu(t, theme.BarBottom, 240, 320)
	large, err := render.LoadFace(theme.NerdFontPattern, 16)
	if err != nil {
		t.Skipf("icon font unavailable: %v", err)
	}
	m.faces.Large = large
	m.header = Header{
		Title:        "notifications",
		ActionID:     "open-center",
		ActionIcon:   testRefreshIcon,
		ActionActive: true,
	}
	m.items = []Item{{ID: "one", Label: "one", Height: 42}}
	m.height = 320
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, 240, 320)

	card := m.cardRectLocked()
	left, top := m.headerPrimaryButton()
	x := card.x + left
	y := card.y + m.contentTopLocked() + top
	if got := redAt(canvas, x+1, y+1); got != theme.MenuBackground.R {
		t.Fatalf("active icon corner red = %#x, want the card background with no pill", got)
	}
	found := false
	for yy := y; yy < y+28; yy++ {
		for xx := x; xx < x+28; xx++ {
			offset := yy*canvas.Stride + xx*4
			r := canvas.Pix[offset+2]
			g := canvas.Pix[offset+1]
			b := canvas.Pix[offset]
			if r == theme.WarningForeground.R && g == theme.WarningForeground.G && b == theme.WarningForeground.B {
				found = true
				break
			}
		}
	}
	if !found {
		t.Fatal("active icon glyph did not draw in WarningForeground")
	}
}

// TestHeaderSubtitleDrawsAfterTitle: the quiet suffix starts 8 px past the bold
// title in the secondary tone.
func TestHeaderSubtitleDrawsAfterTitle(t *testing.T) {
	m := slideTestMenu(t, theme.BarBottom, 240, 320)
	m.header = Header{Title: "notifications", Subtitle: "12"}
	m.items = []Item{{ID: "one", Label: "one", Height: 42}}
	m.height = 320
	m.publishDrawStateLocked()
	canvas := drawSlideTest(m, 240, 320)

	card := m.cardRectLocked()
	subtitleX := card.x + theme.MenuTextIndent + int32(m.faces.MeasureStringBold("notifications")) + 8
	found := false
	for y := card.y + m.contentTopLocked(); y < card.y+m.contentTopLocked()+theme.MenuTitleHeight; y++ {
		for x := subtitleX; x < subtitleX+30; x++ {
			if redAt(canvas, x, y) == theme.MenuSecondaryForeground.R {
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		t.Fatal("the header subtitle drew no secondary-tone text")
	}
}

// TestSpinningHeaderPaintsOnlyTheButton: the spinning header paints the ring
// inside the 28 px button and leaves the rest of the card identical to the
// idle glyph frame.
func TestSpinningHeaderPaintsOnlyTheButton(t *testing.T) {
	m := headerTestMenu(t)
	idle := drawSlideTest(m, 240, 320)

	m.spinOn.Store(true)
	m.header.ExtraActionSpin = true
	m.publishDrawStateLocked()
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

// TestHeaderSwitchUsesSageAccentWhenOn: an enabled header switch paints a
// solid sage track with a dark obsidian knob; the off state keeps the neutral
// divider track and secondary knob.
func TestHeaderSwitchUsesSageAccentWhenOn(t *testing.T) {
	m := headerTestMenu(t)
	canvas := drawSlideTest(m, 240, 320)
	card := m.cardRectLocked()
	top := card.y + m.contentTopLocked()
	switchX := card.x + card.w - theme.MenuTextIndent - theme.MenuSwitchWidth
	switchY := top + (theme.MenuTitleHeight-theme.MenuSwitchHeight)/2
	if got := canvasPixel(canvas, switchX+2, switchY+theme.MenuSwitchHeight/2); got != theme.AccentForeground {
		t.Fatalf("on switch track = %+v, want AccentForeground %+v", got, theme.AccentForeground)
	}
	knobX := switchX + theme.MenuSwitchWidth - theme.MenuSwitchKnobInset - theme.MenuSwitchKnobSize/2
	if got := canvasPixel(canvas, knobX, switchY+theme.MenuSwitchHeight/2); got != theme.AccentOnStrong {
		t.Fatalf("on switch knob = %+v, want AccentOnStrong %+v", got, theme.AccentOnStrong)
	}

	m.header.SwitchOn = false
	m.publishDrawStateLocked()
	canvas = drawSlideTest(m, 240, 320)
	if got := canvasPixel(canvas, switchX+2, switchY+theme.MenuSwitchHeight/2); got != theme.MenuDivider {
		t.Fatalf("off switch track = %+v, want MenuDivider %+v", got, theme.MenuDivider)
	}
	offKnobX := switchX + theme.MenuSwitchKnobInset + theme.MenuSwitchKnobSize/2
	if got := canvasPixel(canvas, offKnobX, switchY+theme.MenuSwitchHeight/2); got != theme.MenuSecondaryForeground {
		t.Fatalf("off switch knob = %+v, want MenuSecondaryForeground %+v", got, theme.MenuSecondaryForeground)
	}
}
