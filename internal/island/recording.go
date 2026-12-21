package island

import (
	"image/color"
	"strconv"
	"time"

	"golang.org/x/sys/unix"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

const compactRecordingWidth = float64(theme.IslandCompactRecordingWidth)

// currentBootDuration reads CLOCK_BOOTTIME as a duration since boot. It never
// mixes wall-clock time into recorder elapsed arithmetic.
func currentBootDuration() (time.Duration, bool) {
	var ts unix.Timespec
	if err := unix.ClockGettime(unix.CLOCK_BOOTTIME, &ts); err != nil {
		return 0, false
	}
	return time.Duration(ts.Sec)*time.Second + time.Duration(ts.Nsec), true
}

func recordingElapsedAtBoot(info RecordingState, bootNow time.Duration) (time.Duration, bool) {
	if !info.Active || !info.StartKnown {
		return 0, false
	}
	if bootNow <= info.StartBoot {
		return 0, true
	}
	return bootNow - info.StartBoot, true
}

// nextRecordingDeadline aligns the next update to the recorder's own elapsed
// whole-second boundary so late callbacks resynchronize directly without drift.
func nextRecordingDeadline(now time.Time, startBoot, bootNow time.Duration) time.Time {
	elapsed := bootNow - startBoot
	if elapsed < 0 {
		elapsed = 0
	}
	remaining := time.Second - elapsed%time.Second
	if remaining <= 0 {
		remaining = time.Second
	}
	return now.Add(remaining)
}

// recordingTimeVisible reports whether the effective visible shell presents
// the recording elapsed status. Wallpaper, Quick and Notifications own their
// full panel layouts and never show recording controls.
func recordingTimeVisible(s *State) bool {
	if s == nil || !s.Recording {
		return false
	}
	switch s.Mode {
	case ModeClock, ModeMedia, ModeWorkspace, ModeOSD:
		return true
	case ModeExpanded:
		return s.Panel() == PanelMedia
	default:
		return false
	}
}

func compactBasePillWidth(frame Frame) float64 {
	if frame.Mode == ModeExpanded {
		return frame.PillW
	}
	return targetPillForPanel(frame.Mode, effectivePanel(frame), len(frame.Workspaces), false, 0).w
}

// compactPrimaryMetrics returns the metrics for compact primary content with
// the trailing 80 px recording section reserved while recording.
func compactPrimaryMetrics(m pillMetrics, recording bool) pillMetrics {
	if recording {
		m.pillW -= compactRecordingWidth
		if m.pillW < 0 {
			m.pillW = 0
		}
	}
	return m
}

// compactRecordingReserve derives the width the recording section actually
// occupies from the current morphing pill width, clamped to [0, 80].
func compactRecordingReserve(m pillMetrics, frame Frame) float64 {
	if !frame.Recording || frame.Mode == ModeExpanded {
		return 0
	}
	reserve := m.pillW - compactBasePillWidth(frame)
	if reserve < 0 {
		return 0
	}
	if reserve > compactRecordingWidth {
		return compactRecordingWidth
	}
	return reserve
}

func boundedRecordingTime(elapsed time.Duration) string {
	if elapsed < 0 {
		elapsed = 0
	}
	totalMinutes := int64(elapsed / time.Minute)
	hours := totalMinutes / 60
	minutes := totalMinutes % 60
	var buf [32]byte
	out := strconv.AppendInt(buf[:0], hours, 10)
	out = append(out, 'h')
	if minutes < 10 {
		out = append(out, '0')
	}
	out = strconv.AppendInt(out, minutes, 10)
	out = append(out, 'm')
	return string(out)
}

var durationDigitStrings = [...]string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}

func durationDigitWidth(set *render.FaceSet) int32 {
	digitWidth := int32(0)
	for _, digit := range durationDigitStrings {
		if w := int32(set.MeasureString(digit)); w > digitWidth {
			digitWidth = w
		}
	}
	return digitWidth
}

func drawFixedDurationRight(canvas *render.Canvas, set *render.FaceSet, scale, rightX, baseline int32, text string, fg color.RGBA) {
	if set == nil || text == "" {
		return
	}
	digitWidth := durationDigitWidth(set)
	if digitWidth <= 0 {
		canvas.DrawString(set, rightX-int32(set.MeasureString(text)), baseline, text, fg)
		return
	}
	total := int32(0)
	for i := 0; i < len(text); i++ {
		c := text[i]
		w := digitWidth
		if c < '0' || c > '9' {
			w = int32(set.MeasureString(text[i : i+1]))
		}
		total += w
	}
	x := rightX - total
	for i := 0; i < len(text); i++ {
		c := text[i]
		s := text[i : i+1]
		pw := int32(set.MeasureString(s))
		w := digitWidth
		if c < '0' || c > '9' {
			w = pw
		}
		canvas.DrawString(set, x+(w-pw)/2, baseline, s, fg)
		x += w
	}
	_ = scale
}

func drawFixedDurationLeft(canvas *render.Canvas, set *render.FaceSet, scale int32, leftX, baseline int32, text string, fg color.RGBA) int32 {
	if set == nil || text == "" {
		return 0
	}
	digitWidth := durationDigitWidth(set)
	if digitWidth <= 0 {
		w := int32(set.MeasureString(text))
		canvas.DrawString(set, leftX, baseline, text, fg)
		return w
	}
	x := leftX
	for i := 0; i < len(text); i++ {
		c := text[i]
		s := text[i : i+1]
		pw := int32(set.MeasureString(s))
		w := digitWidth
		if c < '0' || c > '9' {
			w = pw
		}
		canvas.DrawString(set, x+(w-pw)/2, baseline, s, fg)
		x += w
	}
	_ = scale
	return x - leftX
}

func drawFixedDurationCentered(canvas *render.Canvas, set *render.FaceSet, scale int32, left, width, baseline int32, text string, fg color.RGBA) {
	total := fixedDurationWidth(set, text)
	if total > width {
		ellipsized := ellipsizeFace(set, text, width)
		if ellipsized == "" {
			return
		}
		total = fixedDurationWidth(set, ellipsized)
		text = ellipsized
	}
	x := left + (width-total)/2
	drawFixedDurationLeft(canvas, set, scale, x, baseline, text, fg)
}

func fixedDurationWidth(set *render.FaceSet, text string) int32 {
	if set == nil || text == "" {
		return 0
	}
	digitWidth := durationDigitWidth(set)
	if digitWidth <= 0 {
		return int32(set.MeasureString(text))
	}
	total := int32(0)
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c >= '0' && c <= '9' {
			total += digitWidth
		} else {
			total += int32(set.MeasureString(text[i : i+1]))
		}
	}
	return total
}

func drawCompactRecording(canvas *render.Canvas, faces *render.FaceSet, scale int32, m pillMetrics, frame Frame) {
	if !frame.Recording || frame.Mode == ModeExpanded {
		return
	}
	extra := m.pillW - compactBasePillWidth(frame)
	if extra < compactRecordingWidth-0.01 {
		return
	}
	sectionX := m.pillX + m.pillW - compactRecordingWidth
	divider := floatRect{
		x: sectionX + float64(theme.IslandCompactRecordingDividerX),
		y: m.pillY + float64(theme.IslandCompactRecordingDividerY),
		w: float64(theme.IslandCompactRecordingDividerW),
		h: float64(theme.IslandCompactRecordingDividerH),
	}.physical(scale)
	canvas.FillRect(divider.X, divider.Y, divider.Width, divider.Height, theme.MenuDivider)

	set := smallFaceSet(faces)
	if set == nil || set.Primary == nil {
		return
	}
	top := px(m.pillY, scale)
	height := px(m.pillH, scale)
	if !frame.RecordingKnown {
		recX := px(sectionX+float64(theme.IslandCompactRecordingLabelX), scale)
		baseline := centeredBaselineSet(set, top, height, "REC")
		canvas.DrawString(set, recX, baseline, "REC", theme.RecordingForeground)
		return
	}
	elapsed := frame.RecordingElapsed
	if elapsed < 0 {
		elapsed = 0
	}
	duration := frame.PreparedRecordingText
	if duration == "" {
		duration = formatMediaTime(elapsed)
	}
	labelSlot := px(float64(theme.IslandCompactRecordingElapsedW), scale)
	durationWidth := int32(set.MeasureString(duration))
	labelX := px(sectionX+float64(theme.IslandCompactRecordingLabelX), scale)
	elapsedRight := px(sectionX+float64(theme.IslandCompactRecordingElapsedX+theme.IslandCompactRecordingElapsedW), scale)
	baseline := centeredBaselineSet(set, top, height, "0:00")
	if durationWidth <= labelSlot {
		canvas.DrawString(set, labelX, centeredBaselineSet(set, top, height, "REC"), "REC", theme.RecordingForeground)
		drawFixedDurationRight(canvas, set, scale, elapsedRight, baseline, duration, theme.ModuleForeground)
		return
	}
	// The full duration does not fit beside REC: collapse REC and center the
	// complete duration in the remaining 64 px area with the danger tone.
	fullWidth := px(compactRecordingWidth-float64(theme.IslandCompactRecordingInset*2), scale)
	fullLeft := px(sectionX+float64(theme.IslandCompactRecordingInset), scale)
	if durationWidth <= fullWidth {
		drawFixedDurationCentered(canvas, set, scale, fullLeft, fullWidth, baseline, duration, theme.RecordingForeground)
		return
	}
	bounded := frame.PreparedRecordingBounded
	if bounded == "" {
		bounded = boundedRecordingTime(elapsed)
	}
	drawFixedDurationCentered(canvas, set, scale, fullLeft, fullWidth, baseline, bounded, theme.RecordingForeground)
}

func drawTextCenteredInBand(canvas *render.Canvas, set *render.FaceSet, top, height, left, width int32, text string, fg color.RGBA, baseline int32) {
	textWidth := int32(set.MeasureString(text))
	canvas.DrawString(set, left+(width-textWidth)/2, baseline, text, fg)
}

func drawExpandedRecordingInfo(canvas *render.Canvas, faces *render.FaceSet, scale int32, layout mediaCardLayout, frame Frame) {
	if !frame.Recording {
		return
	}
	set := smallFaceSet(faces)
	if set == nil || set.Primary == nil {
		return
	}
	box := layout.recording
	top := px(box.y, scale)
	height := px(box.h, scale)
	if !frame.RecordingKnown {
		drawTextCenteredInBand(canvas, set, top, height, px(box.x, scale), px(box.w, scale), "REC", theme.RecordingForeground, centeredBaselineSet(set, top, height, "REC"))
		return
	}
	elapsed := frame.RecordingElapsed
	if elapsed < 0 {
		elapsed = 0
	}
	duration := frame.PreparedRecordingText
	if duration == "" {
		duration = formatMediaTime(elapsed)
	}
	recWidth := int32(set.MeasureString("REC"))
	gap := px(4, scale)
	durWidth := fixedDurationWidth(set, duration)
	total := recWidth + gap + durWidth
	boxWidth := px(box.w, scale)
	boxLeft := px(box.x, scale)
	baseline := centeredBaselineSet(set, top, height, "REC 0:00")
	if total <= boxWidth {
		start := boxLeft + (boxWidth-total)/2
		canvas.DrawString(set, start, baseline, "REC", theme.RecordingForeground)
		drawFixedDurationLeft(canvas, set, scale, start+recWidth+gap, baseline, duration, theme.ModuleForeground)
		return
	}
	// Two centered lines inside the same 76x36 area.
	half := height / 2
	recBaseline := centeredBaselineSet(set, top, half, "REC")
	drawTextCenteredInBand(canvas, set, top, half, boxLeft, boxWidth, "REC", theme.RecordingForeground, recBaseline)
	durBaseline := centeredBaselineSet(set, top+half, height-half, "0:00")
	drawFixedDurationCentered(canvas, set, scale, boxLeft, boxWidth, durBaseline, duration, theme.ModuleForeground)
}

func recordingStopEnabled(frame Frame) bool {
	return frame.Recording && frame.RecordingKnown &&
		frame.RecordingPID > 0 && frame.RecordingStartTicks > 0 &&
		!frame.RecordingBusy
}

type recordingStopPress struct {
	active     bool
	pressID    uint64
	pid        int
	startTicks uint64
	panel      PanelKind
	rect       wl.InputRect
}

func (i *Island) recordingBootNow() (time.Duration, bool) {
	if i.bootNowFn != nil {
		return i.bootNowFn()
	}
	return currentBootDuration()
}

func (i *Island) recordingFrameValuesLocked() (time.Duration, bool) {
	if i.state == nil || !i.state.Recording {
		return 0, false
	}
	info := i.state.RecordingInfo
	if !info.Active || !info.StartKnown {
		return 0, false
	}
	bootNow, ok := i.recordingBootNow()
	if !ok {
		return 0, false
	}
	elapsed, known := recordingElapsedAtBoot(info, bootNow)
	if !known {
		return 0, false
	}
	return elapsed, true
}

func (i *Island) recordingDisplayFitsLocked() bool {
	if i.state == nil || !i.state.Recording || i.geom == nil {
		return false
	}
	if i.state.Mode == ModeExpanded {
		return i.state.Panel() == PanelMedia &&
			i.geom.W+0.01 >= float64(theme.IslandMediaWidth) &&
			i.geom.H+0.01 >= float64(theme.IslandMediaHeight)
	}
	base := targetPillForPanel(i.state.Mode, i.state.Panel(), len(i.state.Workspaces), false, 0).w
	return i.geom.W+0.01 >= base+compactRecordingWidth
}

func (i *Island) recordingDeadlineEligibleLocked() bool {
	if i == nil || i.closed || i.externalPacing.Load() || i.state == nil {
		return false
	}
	if !recordingTimeVisible(i.state) {
		return false
	}
	info := i.state.RecordingInfo
	if !info.Active || !info.StartKnown {
		return false
	}
	return i.recordingDisplayFitsLocked()
}

func (i *Island) cancelInvalidStopPressLocked() {
	if !i.stopPress.active {
		return
	}
	press := i.stopPress
	info := RecordingState{}
	if i.state != nil {
		info = i.state.RecordingInfo
	}
	if i.state == nil || i.state.Panel() != press.panel ||
		!i.state.Recording || !info.Active || !info.StartKnown ||
		info.PID != press.pid || info.StartTicks != press.startTicks ||
		!i.hits.HasRecording || !i.hits.RecordingStopEnabled ||
		i.hits.RecordingPID != press.pid || i.hits.RecordingStartTicks != press.startTicks {
		i.stopPress = recordingStopPress{}
	}
}
