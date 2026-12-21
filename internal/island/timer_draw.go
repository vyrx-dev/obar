package island

import (
	"image/color"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func timerTextColor(phase TimerPhase, done bool) color.RGBA {
	if done {
		return theme.IslandTimerDoneForeground
	}
	switch phase {
	case TimerRunning:
		return theme.IslandTimerRunningForeground
	case TimerPaused:
		return theme.IslandTimerPausedForeground
	default:
		return theme.IslandTimerIdleForeground
	}
}

func timerPauseBarsWidth(scale int32) int32 {
	barW := px(float64(theme.IslandTimerPauseBarWidth), scale)
	if barW < 1 {
		barW = 1
	}
	gap := px(float64(theme.IslandTimerPauseBarGap), scale)
	return 2*barW + gap
}

func drawTimerPauseBars(canvas *render.Canvas, scale int32, left, centerY int32, fg color.RGBA) {
	barW := px(float64(theme.IslandTimerPauseBarWidth), scale)
	if barW < 1 {
		barW = 1
	}
	gap := px(float64(theme.IslandTimerPauseBarGap), scale)
	barH := px(float64(theme.IslandTimerPauseBarHeight), scale)
	if barH < 1 {
		barH = 1
	}
	radius := px(float64(theme.IslandTimerPauseBarRadius), scale)
	if radius < 1 {
		radius = 1
	}
	y := centerY - barH/2
	canvas.FillRoundRect(left, y, barW, barH, radius, fg)
	canvas.FillRoundRect(left+barW+gap, y, barW, barH, radius, fg)
}

func compactTimerBounds(m pillMetrics, layout compactLayout, scale int32) (leftLimit, rightLimit int32) {
	inset := px(float64(theme.IslandTimerTextInsetX), scale)
	leftLimit = px(m.pillX, scale) + inset
	rightLimit = px(m.pillX+layout.primaryWidth, scale) - inset
	return leftLimit, rightLimit
}

func drawCompactTimer(canvas *render.Canvas, faces *render.FaceSet, scale int32, m pillMetrics, layout compactLayout, frame Frame) {
	if frame.PreparedTimerTextLen == 0 && !frame.PreparedTimerPauseBars {
		return
	}
	top := px(m.pillY, scale)
	height := px(m.pillH, scale)
	baseline := clockBaseline(faces, top, height)
	cell := tabularDigitCell(faces)
	text := frame.PreparedTimerTextBuf[:frame.PreparedTimerTextLen]
	textW := tabularBytesWidth(faces, text, cell)
	fg := timerTextColor(frame.Timer.Phase, frame.TimerDone)
	leftLimit, rightLimit := compactTimerBounds(m, layout, scale)
	avail := rightLimit - leftLimit
	if avail <= 0 {
		return
	}
	centerX := px(m.pillX+layout.primaryWidth/2, scale)
	centerY := px(m.pillY+m.pillH/2, scale)
	if frame.PreparedTimerPauseBars {
		barsW := timerPauseBarsWidth(scale)
		if frame.PreparedTimerTextLen > 0 {
			gap := px(float64(theme.IslandTimerPauseTextGap), scale)
			total := barsW + gap + textW
			if total <= avail {
				x := centerX - total/2
				if x < leftLimit {
					x = leftLimit
				}
				if x+total > rightLimit {
					x = rightLimit - total
				}
				drawTimerPauseBars(canvas, scale, x, centerY, fg)
				drawTabularBoldBytes(canvas, faces, x+barsW+gap, baseline, text, fg, cell)
				return
			}
		} else if barsW <= avail {
			x := centerX - barsW/2
			if x < leftLimit {
				x = leftLimit
			}
			if x+barsW > rightLimit {
				x = rightLimit - barsW
			}
			drawTimerPauseBars(canvas, scale, x, centerY, fg)
			return
		}
	}
	if frame.PreparedTimerTextLen > 0 && textW <= avail {
		x := centerX - textW/2
		if x < leftLimit {
			x = leftLimit
		}
		if x+textW > rightLimit {
			x = rightLimit - textW
		}
		drawTabularBoldBytes(canvas, faces, x, baseline, text, fg, cell)
		return
	}
	if frame.Timer.Phase == TimerPaused {
		barsW := timerPauseBarsWidth(scale)
		if barsW <= avail {
			x := centerX - barsW/2
			if x < leftLimit {
				x = leftLimit
			}
			if x+barsW > rightLimit {
				x = rightLimit - barsW
			}
			drawTimerPauseBars(canvas, scale, x, centerY, fg)
			return
		}
	}
	dotSize := px(4, scale)
	if dotSize < 2 {
		dotSize = 2
	}
	if dotSize <= avail {
		x := centerX - dotSize/2
		if x < leftLimit {
			x = leftLimit
		}
		if x+dotSize > rightLimit {
			x = rightLimit - dotSize
		}
		radius := dotSize / 2
		if radius < 1 {
			radius = 1
		}
		canvas.FillRoundRect(x, centerY-dotSize/2, dotSize, dotSize, radius, fg)
	}
}

func drawTimerDoneCue(canvas *render.Canvas, scale int32, m pillMetrics) {
	width := px(float64(theme.IslandTimerDoneCueWidth), scale)
	height := px(float64(theme.IslandTimerDoneCueHeight), scale)
	if width <= 0 || height <= 0 {
		return
	}
	centerX := px(m.pillX+m.pillW/2, scale)
	x := centerX - width/2
	y := px(m.pillY+m.pillH-float64(theme.IslandTimerDoneCueBottom), scale)
	radius := px(float64(theme.IslandTimerDoneCueRadius), scale)
	if radius < 1 {
		radius = 1
	}
	if radius > height/2 {
		radius = height / 2
	}
	if radius > width/2 {
		radius = width / 2
	}
	canvas.FillRoundRect(x, y, width, height, radius, theme.IslandTimerDoneForeground)
}

func drawTimerPanel(canvas *render.Canvas, faces *render.FaceSet, scale int32, m pillMetrics, frame Frame, width, height int32) {
	if scale < 1 {
		scale = 1
	}
	surfaceLogical := float64(width) / float64(scale)
	originX, originY := timerPanelTargetOrigin(surfaceLogical)
	layout := layoutTimerCard(frame.Timer, frame.TimerDone)
	interior, ok := wallpaperInteriorClip(frame, m, width, height, scale)
	if !ok {
		return
	}
	content := *canvas
	content.SetClip(interior.X, interior.Y, interior.Width, interior.Height)
	if interior.Width <= 0 || interior.Height <= 0 {
		return
	}

	if faces != nil && faces.Primary != nil {
		fg := timerTextColor(frame.Timer.Phase, frame.TimerDone)
		cell := tabularDigitCell(faces)
		headerCenterX := px(originX+TimerCardWidth/2, scale)
		headerCenterY := px(originY+float64(theme.IslandTimerHeaderCenterY), scale)
		headerTop := px(originY+float64(theme.IslandTimerHeaderCenterY-theme.IslandTimerHeaderHeight/2), scale)
		headerHeight := px(float64(theme.IslandTimerHeaderHeight), scale)
		baseline := clockBaseline(faces, headerTop, headerHeight)
		inset := px(float64(theme.IslandTimerButtonMarginX), scale)
		leftLimit := px(originX, scale) + inset
		rightLimit := px(originX+TimerCardWidth, scale) - inset
		if frame.PreparedTimerTextLen > 0 {
			text := frame.PreparedTimerTextBuf[:frame.PreparedTimerTextLen]
			textW := tabularBytesWidth(faces, text, cell)
			if frame.PreparedTimerPauseBars {
				barsW := timerPauseBarsWidth(scale)
				gap := px(float64(theme.IslandTimerPauseTextGap), scale)
				total := barsW + gap + textW
				if total <= rightLimit-leftLimit {
					x := headerCenterX - total/2
					if x < leftLimit {
						x = leftLimit
					}
					if x+total <= rightLimit {
						drawTimerPauseBars(&content, scale, x, headerCenterY, fg)
						drawTabularBoldBytes(&content, faces, x+barsW+gap, baseline, text, fg, cell)
					}
				}
			} else if textW <= rightLimit-leftLimit {
				x := headerCenterX - textW/2
				if x < leftLimit {
					x = leftLimit
				}
				if x+textW <= rightLimit {
					drawTabularBoldBytes(&content, faces, x, baseline, text, fg, cell)
				}
			}
		}
	}

	for index := 0; index < layout.count; index++ {
		action := layout.actions[index]
		box := wallpaperPhysicalRect(layout.buttons[index], originX, originY, scale)
		if box.Width <= 0 || box.Height <= 0 {
			continue
		}
		radius := px(float64(theme.IslandTimerButtonRadius), scale)
		if radius > box.Height/2 {
			radius = box.Height / 2
		}
		fill := theme.IslandTimerButtonFill
		textColor := theme.IslandTimerButtonForeground
		if frame.Hover == action.hitTarget() {
			fill = theme.IslandTimerButtonHoverFill
			textColor = theme.IslandTimerButtonHoverText
		}
		content.FillRoundRect(box.X, box.Y, box.Width, box.Height, radius, fill)
		if faces == nil || faces.Primary == nil {
			continue
		}
		label := action.label()
		if label == "" {
			continue
		}
		textW := int32(faces.MeasureStringBold(label))
		baseline := centeredBaseline(faces, box.Y, box.Height, label)
		content.DrawStringBold(faces, box.X+(box.Width-textW)/2, baseline, label, textColor)
	}
}
