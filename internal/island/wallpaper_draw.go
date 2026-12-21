package island

import (
	"image/color"
	"math"
	"unicode/utf8"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// wallpaperLayout is the pure logical layout for the resolved final pill
// width, in pill-local coordinates (origin at the target pill's top-left).
type wallpaperLayout struct {
	pillWidth    float64
	searchToggle floatRect
	searchField  floatRect
	clearHit     floatRect
	carouselClip floatRect
	sidePitch    float64
	outerPitch   float64
	focalW       float64
	focalH       float64
	focalR       float64
	hideSides    bool
}

type wallpaperCardGeom struct {
	rect   floatRect
	focus  float64
	radius float64
}

var wallpaperDrawOrder = [5]int{-2, 2, -1, 1, 0}

// wallpaperOrderedSlots returns all transition candidate slots from farthest
// to nearest around the live offset, so focal cards paint last and ±3/±4
// neighbours participate while moving.
func wallpaperOrderedSlots(offset float64) [wallpaperSlotRange*2 + 1]int {
	var order [wallpaperSlotRange*2 + 1]int
	count := 0
	for slot := -wallpaperSlotRange; slot <= wallpaperSlotRange; slot++ {
		index := count
		for index > 0 && wallpaperSlotBefore(slot, order[index-1], offset) {
			order[index] = order[index-1]
			index--
		}
		order[index] = slot
		count++
	}
	return order
}

func wallpaperSlotBefore(a, b int, offset float64) bool {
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

func layoutWallpaperPill(pillWidth float64) wallpaperLayout {
	if pillWidth < 1 {
		pillWidth = 1
	}
	fieldW := math.Min(float64(theme.IslandWallpaperSearchFieldMaxWidth), pillWidth-float64(theme.IslandWallpaperSearchHorizontalReserve))
	if fieldW < 0 {
		fieldW = 0
	}
	fieldX := (pillWidth - fieldW) / 2
	clearX := fieldX + fieldW - float64(theme.IslandWallpaperClearHitInsetRight) - float64(theme.IslandWallpaperClearHitSize)
	clipW := pillWidth - 2*float64(theme.IslandWallpaperCarouselInsetX)
	if clipW < 0 {
		clipW = 0
	}
	focalW := float64(theme.IslandWallpaperFocalWidth)
	focalH := float64(theme.IslandWallpaperFocalHeight)
	focalR := float64(theme.IslandWallpaperFocalRadius)
	if clipW < focalW {
		scale := 1.0
		if focalW > 0 {
			scale = clipW / focalW
		}
		focalW = clipW
		focalH = float64(theme.IslandWallpaperFocalHeight) * scale
		focalR = float64(theme.IslandWallpaperFocalRadius) * scale
	}
	sideW := float64(theme.IslandWallpaperSideWidth)
	gap := 12.0
	sidePitch := focalW/2 + gap + sideW/2
	outerPitch := sidePitch + sideW + gap
	hideSides := clipW <= focalW+gap
	return wallpaperLayout{
		pillWidth: pillWidth,
		searchToggle: floatRect{
			x: float64(theme.IslandWallpaperSearchToggleX),
			y: float64(theme.IslandWallpaperSearchToggleY),
			w: float64(theme.IslandWallpaperSearchToggleSize),
			h: float64(theme.IslandWallpaperSearchToggleSize),
		},
		searchField: floatRect{
			x: float64(theme.IslandWallpaperSearchFieldMaxWidth)*0 + fieldX,
			y: float64(theme.IslandWallpaperSearchToggleY),
			w: fieldW,
			h: float64(theme.IslandWallpaperSearchFieldHeight),
		},
		clearHit: floatRect{
			x: clearX,
			y: float64(theme.IslandWallpaperSearchToggleY + theme.IslandWallpaperClearHitInsetY),
			w: float64(theme.IslandWallpaperClearHitSize),
			h: float64(theme.IslandWallpaperClearHitSize),
		},
		carouselClip: floatRect{
			x: float64(theme.IslandWallpaperCarouselInsetX),
			y: float64(theme.IslandWallpaperCarouselTop),
			w: clipW,
			h: float64(theme.IslandWallpaperCarouselHeight),
		},
		sidePitch:  sidePitch,
		outerPitch: outerPitch,
		focalW:     focalW,
		focalH:     focalH,
		focalR:     focalR,
		hideSides:  hideSides,
	}
}

func wallpaperAnchorOffset(pos, sidePitch, outerPitch float64) float64 {
	sign := 1.0
	if pos < 0 {
		sign = -1
		pos = -pos
	}
	var offset float64
	switch {
	case pos <= 1:
		offset = pos * sidePitch
	case pos <= 2:
		offset = sidePitch + (pos-1)*(outerPitch-sidePitch)
	default:
		offset = outerPitch + (pos-2)*sidePitch
	}
	return sign * offset
}

// wallpaperCardAt computes one interpolated card geometry for slot at offset.
func wallpaperCardAt(layout wallpaperLayout, slot int, offset float64) wallpaperCardGeom {
	pos := float64(slot) + offset
	focus := 1 - math.Abs(pos)
	if focus < 0 {
		focus = 0
	}
	if focus > 1 {
		focus = 1
	}
	sideW := float64(theme.IslandWallpaperSideWidth)
	sideH := float64(theme.IslandWallpaperSideHeight)
	sideR := float64(theme.IslandWallpaperSideRadius)
	width := sideW + (layout.focalW-sideW)*focus
	height := sideH + (layout.focalH-sideH)*focus
	radius := sideR + (layout.focalR-sideR)*focus
	centerX := layout.pillWidth/2 + wallpaperAnchorOffset(pos, layout.sidePitch, layout.outerPitch)
	centerY := float64(theme.IslandWallpaperCardCenterY)
	return wallpaperCardGeom{
		rect: floatRect{
			x: centerX - width/2,
			y: centerY - height/2,
			w: width,
			h: height,
		},
		focus:  focus,
		radius: radius,
	}
}

func wallpaperSettledCard(layout wallpaperLayout, slot int) wallpaperCardGeom {
	return wallpaperCardAt(layout, slot, 0)
}

func wallpaperCaptionHeight(focus float64) float64 {
	if focus >= 0.5 {
		return float64(theme.IslandWallpaperFocalCaptionHeight)
	}
	return float64(theme.IslandWallpaperSideCaptionHeight)
}

func wallpaperPhysicalRect(local floatRect, originX, originY float64, scale int32) wl.InputRect {
	if scale < 1 {
		scale = 1
	}
	x := math.Round((originX + local.x) * float64(scale))
	y := math.Round((originY + local.y) * float64(scale))
	w := math.Round(local.w * float64(scale))
	h := math.Round(local.h * float64(scale))
	return wl.InputRect{
		X:      int32(x),
		Y:      int32(y),
		Width:  maxInt32(int32(w), 0),
		Height: maxInt32(int32(h), 0),
	}
}

func wallpaperLogicalRect(local floatRect, originX, originY float64) wl.InputRect {
	return wl.InputRect{
		X:      int32(math.Round(originX + local.x)),
		Y:      int32(math.Round(originY + local.y)),
		Width:  maxInt32(int32(math.Round(local.w)), 0),
		Height: maxInt32(int32(math.Round(local.h)), 0),
	}
}

func intersectInputRect(a, b wl.InputRect) (wl.InputRect, bool) {
	x0 := a.X
	if b.X > x0 {
		x0 = b.X
	}
	y0 := a.Y
	if b.Y > y0 {
		y0 = b.Y
	}
	x1 := a.X + a.Width
	if b.X+b.Width < x1 {
		x1 = b.X + b.Width
	}
	y1 := a.Y + a.Height
	if b.Y+b.Height < y1 {
		y1 = b.Y + b.Height
	}
	if x1 <= x0 || y1 <= y0 {
		return wl.InputRect{}, false
	}
	return wl.InputRect{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}, true
}

func rectsIntersect(a, b wl.InputRect) bool {
	if a.Width <= 0 || a.Height <= 0 || b.Width <= 0 || b.Height <= 0 {
		return false
	}
	return a.X < b.X+b.Width && b.X < a.X+a.Width && a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

// wallpaperTargetOrigin resolves the resolved final pill origin inside the
// logical surface (the animated shell never defines the layout width).
func wallpaperTargetOrigin(surfaceLogicalWidth float64) (originX, originY, pillWidth float64) {
	pillWidth = wallpaperTargetWidth(surfaceLogicalWidth)
	originX = (surfaceLogicalWidth - pillWidth) / 2
	originY = float64(TopMargin)
	return originX, originY, pillWidth
}

func wallpaperInteriorClip(frame Frame, m pillMetrics, width, height, scale int32) (wl.InputRect, bool) {
	physicalPill := pillPhysicalRect(m.pillW, m.pillH, width, height, scale)
	if physicalPill.Width <= 0 || physicalPill.Height <= 0 {
		return wl.InputRect{}, false
	}
	if scale < 1 {
		scale = 1
	}
	radiusPhysical := m.pillR * float64(scale)
	inset := int32(math.Ceil(radiusPhysical*0.293)) + 1
	x := physicalPill.X + inset
	y := physicalPill.Y + inset
	w := physicalPill.Width - 2*inset
	h := physicalPill.Height - 2*inset
	if w <= 0 || h <= 0 {
		return wl.InputRect{}, false
	}
	return wl.InputRect{X: x, Y: y, Width: w, Height: h}, true
}

func wallpaperFocalCaptionSet(faces *render.FaceSet) *render.FaceSet {
	if faces == nil {
		return nil
	}
	primary := faces.Bold
	if primary == nil {
		primary = faces.Primary
	}
	return &render.FaceSet{Primary: primary, Fallback: faces.Fallback}
}

func wallpaperSideCaptionSet(faces *render.FaceSet) *render.FaceSet {
	if faces == nil {
		return nil
	}
	primary := faces.Small
	if primary == nil {
		primary = faces.Primary
	}
	return &render.FaceSet{Primary: primary, Fallback: faces.Fallback}
}

func drawGlyphInRect(canvas *render.Canvas, faces *render.FaceSet, box wl.InputRect, glyph rune, fg color.RGBA) {
	if faces == nil || faces.Primary == nil {
		return
	}
	set := &render.FaceSet{Primary: faces.Icon, Fallback: faces.Fallback}
	if set.Primary == nil {
		set.Primary = faces.Primary
	}
	bounds, ok := set.InkBounds(glyph)
	if !ok {
		return
	}
	penX := box.X + (box.Width-int32(bounds.Dx()))/2 - int32(bounds.Min.X)
	penY := box.Y + (box.Height-int32(bounds.Dy()))/2 - int32(bounds.Min.Y)
	canvas.DrawString(set, penX, penY, string(glyph), fg)
}

func drawWallpaperPanel(canvas *render.Canvas, faces *render.FaceSet, scale int32, m pillMetrics, frame Frame, width, height int32) {
	if !frame.Wallpaper.Visible {
		return
	}
	if scale < 1 {
		scale = 1
	}
	surfaceLogical := float64(width) / float64(scale)
	originX, originY, pillWidth := wallpaperTargetOrigin(surfaceLogical)
	layout := layoutWallpaperPill(pillWidth)
	offset := frame.Wallpaper.Offset

	interior, ok := wallpaperInteriorClip(frame, m, width, height, scale)
	if !ok {
		return
	}
	content := *canvas
	content.SetClip(interior.X, interior.Y, interior.Width, interior.Height)
	if interior.Width <= 0 || interior.Height <= 0 {
		return
	}

	drawWallpaperSearch(&content, faces, scale, layout, originX, originY, interior, frame.Wallpaper)

	carouselRect := wallpaperPhysicalRect(layout.carouselClip, originX, originY, scale)
	cards := content
	cards.SetClip(carouselRect.X, carouselRect.Y, carouselRect.Width, carouselRect.Height)
	if carouselRect.Width <= 0 || carouselRect.Height <= 0 {
		return
	}

	wall := frame.Wallpaper
	if wall.Loading {
		for _, slot := range wallpaperDrawOrder {
			geom := wallpaperSettledCard(layout, slot)
			rect := wallpaperPhysicalRect(geom.rect, originX, originY, scale)
			if !rectsIntersect(rect, carouselRect) {
				continue
			}
			radius := px(geom.radius, scale)
			cards.FillRoundRect(rect.X, rect.Y, rect.Width, rect.Height, radius, theme.MenuArtPlaceholder)
		}
		drawWallpaperMessage(&cards, faces, scale, layout, originX, originY, carouselRect, wallpaperLoadingText, theme.MenuSecondaryForeground)
		return
	}
	if wall.ErrorText != "" && !wall.HasMatch {
		drawWallpaperError(&cards, faces, scale, layout, originX, originY, carouselRect, wall.ErrorText, theme.DangerForeground)
		return
	}
	if !wall.HasMatch {
		text := wallpaperEmptyText
		if wall.Query != "" {
			text = wallpaperNoMatchesText
		}
		drawWallpaperMessage(&cards, faces, scale, layout, originX, originY, carouselRect, text, theme.MenuSecondaryForeground)
		return
	}

	order := wallpaperOrderedSlots(offset)
	for _, slot := range order {
		index := slot + wallpaperSlotRange
		if index < 0 || index >= len(wall.Slots) {
			continue
		}
		view := wall.Slots[index]
		if !view.Present {
			continue
		}
		if slot != 0 && layout.hideSides {
			continue
		}
		geom := wallpaperCardAt(layout, slot, offset)
		card := wallpaperPhysicalRect(geom.rect, originX, originY, scale)
		if card.Width <= 0 || card.Height <= 0 || !rectsIntersect(card, carouselRect) {
			continue
		}
		drawWallpaperCard(&cards, faces, scale, view, geom, card, originX, originY, layout, carouselRect)
	}
	if wall.ErrorText != "" {
		drawWallpaperError(&cards, faces, scale, layout, originX, originY, carouselRect, wall.ErrorText, theme.DangerForeground)
	}
}

func drawWallpaperSearch(canvas *render.Canvas, faces *render.FaceSet, scale int32, layout wallpaperLayout, originX, originY float64, interior wl.InputRect, wall wallpaperFrame) {
	if faces == nil || faces.Primary == nil {
		return
	}
	toggle := wallpaperPhysicalRect(layout.searchToggle, originX, originY, scale)
	toggleRadius := px(float64(theme.IslandWallpaperSearchToggleRadius), scale)
	canvas.FillRoundRect(toggle.X, toggle.Y, toggle.Width, toggle.Height, toggleRadius, theme.MenuPanelBackground)
	drawGlyphInRect(canvas, faces, toggle, wallpaperSearchGlyph, theme.IslandWallpaperAccent)

	field := wallpaperPhysicalRect(layout.searchField, originX, originY, scale)
	fieldRadius := px(float64(theme.IslandWallpaperSearchFieldRadius), scale)
	if wall.Searching {
		canvas.FillAndStrokeRoundRect(field.X, field.Y, field.Width, field.Height,
			fieldRadius, fieldRadius, fieldRadius, fieldRadius, maxInt32(scale, 1),
			theme.MenuPanelBackground, theme.IslandWallpaperAccent)
	} else {
		canvas.FillRoundRect(field.X, field.Y, field.Width, field.Height, fieldRadius, theme.MenuPanelBackground)
	}

	primary := &render.FaceSet{Primary: faces.Primary, Fallback: faces.Fallback}
	textLeft := field.X + px(12, scale)
	clearReserve := px(float64(theme.IslandWallpaperClearHitSize+theme.IslandWallpaperClearHitInsetRight+6), scale)
	textRight := field.X + field.Width - clearReserve
	if textRight < textLeft {
		textRight = field.X + field.Width - px(8, scale)
	}
	textTop := field.Y
	textHeight := field.Height
	// Earliest compact-height frames have a tiny interior clip; keep the
	// search text vertically centred there until the normal header fits.
	if interior.Y+interior.Height < field.Y+field.Height || interior.Y > field.Y {
		textTop = interior.Y
		textHeight = interior.Height
	}
	baseline := centeredBaselineSet(primary, textTop, textHeight, "Search")
	caretX := textLeft
	if wall.Query == "" {
		placeholder := wallpaperPlaceholderText
		if !wall.Searching {
			placeholder = "Search wallpapers…"
		}
		width := int32(primary.MeasureString(placeholder))
		centerX := field.X + (field.Width-width)/2
		canvas.DrawString(primary, centerX, baseline, placeholder, theme.MenuSecondaryForeground)
	} else {
		maxWidth := textRight - textLeft
		if maxWidth < 0 {
			maxWidth = 0
		}
		measure := func(r rune) int32 { return int32(faces.Primary.Advance(r)) }
		fitted := fitWallpaperQueryText(measure, wall.Query, maxWidth, wall.Searching)
		canvas.DrawString(primary, textLeft, baseline, fitted, theme.MenuForeground)
		caretX = textLeft + int32(primary.MeasureString(fitted)) + maxInt32(scale, 1)
		if caretX > textRight {
			caretX = textRight
		}
	}
	if wall.Searching && wall.Keyboard {
		caretTop := textTop + px(8, scale)
		caretHeight := textHeight - px(16, scale)
		if caretHeight < maxInt32(scale, 1) {
			caretHeight = maxInt32(scale, 1)
		}
		canvas.FillRect(caretX, caretTop, maxInt32(scale, 1), caretHeight, theme.IslandWallpaperAccent)
	}
	if wall.Query != "" {
		clear := wallpaperPhysicalRect(layout.clearHit, originX, originY, scale)
		drawGlyphInRect(canvas, faces, clear, wallpaperClearGlyph, theme.MenuSecondaryForeground)
	}
}

// fitWallpaperQueryText fits a potentially long search query into maxWidth.
// While editing, an overflowing query keeps its visible suffix (the recently
// typed characters) with a leading ellipsis; inactive fields keep the start.
func fitWallpaperQueryText(measure func(rune) int32, text string, maxWidth int32, showSuffix bool) string {
	if text == "" || maxWidth <= 0 {
		return ""
	}
	total := int64(0)
	for _, r := range text {
		total += int64(measure(r))
	}
	if total <= int64(maxWidth) {
		return text
	}
	if !showSuffix {
		return render.Ellipsize(measure, text, maxWidth)
	}
	const ellipsis = '…'
	ellipsisWidth := int64(measure(ellipsis))
	if ellipsisWidth > int64(maxWidth) {
		return ""
	}
	budget := int64(maxWidth) - ellipsisWidth
	tailWidth := int64(0)
	start := len(text)
	for start > 0 {
		r, size := utf8.DecodeLastRuneInString(text[:start])
		width := int64(measure(r))
		if tailWidth+width > budget {
			break
		}
		tailWidth += width
		start -= size
	}
	if start == 0 {
		return text
	}
	return string(ellipsis) + text[start:]
}

func fitWallpaperErrorMessage(measure func(rune) int32, text string, maxWidth int32) (string, int32) {
	if text == "" || maxWidth <= 0 {
		return "", 0
	}
	fitted := render.Ellipsize(measure, text, maxWidth)
	if fitted == "" {
		return "", 0
	}
	width := int32(0)
	for _, r := range fitted {
		width += measure(r)
	}
	return fitted, width
}

// drawWallpaperError paints an error inside a bounded contrasting pill fitted
// to the carousel width so arbitrary wallpaper pixels never hide the message.
func drawWallpaperError(canvas *render.Canvas, faces *render.FaceSet, scale int32, layout wallpaperLayout, originX, originY float64, clipRect wl.InputRect, text string, fg color.RGBA) {
	if text == "" || faces == nil || faces.Primary == nil || clipRect.Width <= 0 || clipRect.Height <= 0 {
		return
	}
	set := &render.FaceSet{Primary: faces.Primary, Fallback: faces.Fallback}
	edge := px(float64(theme.IslandWallpaperErrorClipInset), scale)
	pillPadding := px(float64(theme.IslandWallpaperErrorTextInset), scale)
	maxPillWidth := clipRect.Width - 2*edge
	if maxPillWidth <= 0 {
		maxPillWidth = clipRect.Width
	}
	maxTextWidth := maxPillWidth - 2*pillPadding
	if maxTextWidth <= 0 {
		return
	}
	measure := func(r rune) int32 { return int32(set.Primary.Advance(r)) }
	fitted, textWidth := fitWallpaperErrorMessage(measure, text, maxTextWidth)
	if fitted == "" {
		return
	}
	pillWidth := textWidth + 2*pillPadding
	if pillWidth > clipRect.Width {
		pillWidth = clipRect.Width
	}
	if pillWidth < 2*pillPadding {
		pillWidth = 2 * pillPadding
	}
	pillHeight := px(float64(theme.IslandWallpaperErrorPillHeight), scale)
	if pillHeight > clipRect.Height {
		pillHeight = clipRect.Height
	}
	pillX := clipRect.X + (clipRect.Width-pillWidth)/2
	pillY := clipRect.Y + clipRect.Height - pillHeight - edge
	if pillY < clipRect.Y {
		pillY = clipRect.Y
	}
	canvas.FillRoundRect(pillX, pillY, pillWidth, pillHeight,
		px(float64(theme.IslandWallpaperErrorPillRadius), scale), theme.MenuBackground)
	textX := pillX + (pillWidth-textWidth)/2
	if textX < pillX+pillPadding {
		textX = pillX + pillPadding
	}
	baseline := centeredBaselineSet(set, pillY, pillHeight, fitted)
	canvas.DrawString(set, textX, baseline, fitted, fg)
}

func drawWallpaperMessage(canvas *render.Canvas, faces *render.FaceSet, scale int32, layout wallpaperLayout, originX, originY float64, clipRect wl.InputRect, text string, fg color.RGBA) {
	if text == "" || faces == nil || faces.Primary == nil {
		return
	}
	set := &render.FaceSet{Primary: faces.Primary, Fallback: faces.Fallback}
	width := int32(set.MeasureString(text))
	centerX := px(originX+layout.pillWidth/2, scale) - width/2
	baseline := centeredBaselineSet(set, clipRect.Y, clipRect.Height, text)
	canvas.DrawString(set, centerX, baseline, text, fg)
}

func drawWallpaperCard(canvas *render.Canvas, faces *render.FaceSet, scale int32, view wallpaperSlotView, geom wallpaperCardGeom, card wl.InputRect, originX, originY float64, layout wallpaperLayout, carouselClip wl.InputRect) {
	radius := px(geom.radius, scale)
	loaded := view.Loaded && (view.Large != nil || view.Small != nil)
	if loaded {
		switch {
		case geom.focus <= 0.001 && view.Small != nil:
			canvas.DrawImage(view.Small, card.X, card.Y)
		case view.Large != nil:
			if geom.focus >= 0.999 && card.Width == int32(view.Large.Bounds().Dx()) && card.Height == int32(view.Large.Bounds().Dy()) {
				canvas.DrawImage(view.Large, card.X, card.Y)
			} else {
				canvas.DrawImageScaled(view.Large, card.X, card.Y, card.Width, card.Height)
			}
		default:
			canvas.DrawImageScaled(view.Small, card.X, card.Y, card.Width, card.Height)
		}
	} else {
		canvas.FillRoundRect(card.X, card.Y, card.Width, card.Height, radius, theme.MenuArtPlaceholder)
		if view.Failed {
			drawGlyphInRect(canvas, faces, card, wallpaperImageGlyph, theme.MenuArtGlyph)
		}
	}
	// Interpolate the side dim wash with prominence.
	if loaded && geom.focus < 0.999 {
		alpha := uint8(math.Round(float64(theme.WallpaperDimOverlay.A) * (1 - geom.focus)))
		if alpha > 0 {
			dim := theme.WallpaperDimOverlay
			dim.A = alpha
			canvas.FillRoundRect(card.X, card.Y, card.Width, card.Height, radius, dim)
		}
	}
	if view.Active {
		badgeSize := int32(math.Round(float64(theme.IslandWallpaperAppliedBadgeSize) * float64(scale)))
		inset := int32(math.Round(float64(theme.IslandWallpaperAppliedBadgeInset) * float64(scale)))
		radiusPx := badgeSize / 2
		cx := card.X + card.Width - inset - radiusPx
		cy := card.Y + inset + radiusPx
		canvas.FillCircle(cx, cy, radiusPx, theme.MenuBackground)
		drawGlyphInRect(canvas, faces, wl.InputRect{X: cx - radiusPx, Y: cy - radiusPx, Width: badgeSize, Height: badgeSize},
			wallpaperCheckGlyph, theme.IslandWallpaperAccent)
	}
	if view.Hover && geom.focus < 0.5 {
		outline := int32(math.Round(float64(theme.IslandWallpaperHoverOutline) * float64(scale)))
		if outline < 1 {
			outline = 1
		}
		expand := outline
		canvas.StrokeRoundRectCorners(card.X-expand, card.Y-expand, card.Width+2*expand, card.Height+2*expand,
			radius+expand, radius+expand, radius+expand, radius+expand, outline, theme.MenuSecondaryForeground)
	}
	if view.Slot == 0 {
		// 2 px silver focus outline with a 1 px dark separation.
		sep := int32(math.Round(float64(theme.IslandWallpaperFocusSeparation) * float64(scale)))
		outline := int32(math.Round(float64(theme.IslandWallpaperFocusOutline) * float64(scale)))
		if sep < 1 {
			sep = 1
		}
		if outline < 1 {
			outline = 1
		}
		expand := sep + outline
		darkRect := wl.InputRect{X: card.X - sep, Y: card.Y - sep, Width: card.Width + 2*sep, Height: card.Height + 2*sep}
		canvas.StrokeRoundRectCorners(darkRect.X, darkRect.Y, darkRect.Width, darkRect.Height,
			radius+sep, radius+sep, radius+sep, radius+sep, sep, theme.MenuBackground)
		silverRect := wl.InputRect{X: card.X - expand, Y: card.Y - expand, Width: card.Width + 2*expand, Height: card.Height + 2*expand}
		canvas.StrokeRoundRectCorners(silverRect.X, silverRect.Y, silverRect.Width, silverRect.Height,
			radius+expand, radius+expand, radius+expand, radius+expand, outline, theme.IslandWallpaperAccent)
	}

	// Caption follows the card and clips with it inside the carousel clip.
	captionGap := px(float64(theme.IslandWallpaperCaptionGap), scale)
	captionHeight := px(wallpaperCaptionHeight(geom.focus), scale)
	captionY := card.Y + card.Height + captionGap
	if captionY >= carouselClip.Y+carouselClip.Height {
		return
	}
	text := view.SideText
	set := wallpaperSideCaptionSet(faces)
	fg := theme.MenuReadForeground
	if geom.focus >= 0.5 {
		text = view.FocalText
		set = wallpaperFocalCaptionSet(faces)
		fg = theme.MenuHoverForeground
	} else if view.Hover {
		fg = theme.MenuHoverForeground
	}
	if text == "" {
		if len(view.Name) > 0 {
			maxWidth := card.Width
			if maxWidth > 0 {
				if set != nil && set.Primary != nil {
					text = render.EllipsizeMiddle(func(r rune) int32 { return int32(set.Primary.Advance(r)) }, view.Name, maxWidth)
				}
			}
		}
	}
	if text == "" || set == nil || set.Primary == nil {
		return
	}
	capCanvas := *canvas
	capCanvas.SetClip(card.X, carouselClip.Y, card.Width, carouselClip.Height)
	width := int32(set.MeasureString(text))
	centerX := card.X + (card.Width-width)/2
	baseline := centeredBaselineSet(set, captionY, captionHeight, text)
	capCanvas.DrawString(set, centerX, baseline, text, fg)
}

// computeWallpaperHits fills the wallpaper portion of HitRects only when the
// shell geometry is settled and no carousel snap is active. All card hits are
// intersected with the visible carousel clip, and only present distinct
// entries produce a card target.
func computeWallpaperHits(hits *HitRects, frame Frame, surfaceLogicalWidth float64, scale int32) {
	wall := frame.Wallpaper
	if !wall.Visible {
		return
	}
	hits.WallpaperMode = true
	hits.WallpaperSession = wall.Session
	hits.WallpaperRevision = wall.Revision
	if !wallpaperGeometrySettled(frame, surfaceLogicalWidth) {
		return
	}
	if wall.Animating || math.Abs(wall.Offset) > 1e-6 {
		return
	}
	originX, originY, pillWidth := wallpaperTargetOrigin(surfaceLogicalWidth)
	layout := layoutWallpaperPill(pillWidth)
	hits.HasWallpaperSearch = true
	hits.WallpaperToggle = wallpaperLogicalRect(layout.searchToggle, originX, originY)
	hits.WallpaperField = wallpaperLogicalRect(layout.searchField, originX, originY)
	hits.WallpaperClear = wallpaperLogicalRect(layout.clearHit, originX, originY)

	clipRect := wallpaperLogicalRect(layout.carouselClip, originX, originY)
	for slotIndex, slot := range wallpaperDrawOrder {
		_ = slotIndex
		viewIndex := slot + wallpaperSlotRange
		if viewIndex < 0 || viewIndex >= len(wall.Slots) {
			continue
		}
		view := wall.Slots[viewIndex]
		if !view.Present {
			continue
		}
		if slot != 0 && layout.hideSides {
			continue
		}
		geom := wallpaperSettledCard(layout, slot)
		card := wallpaperLogicalRect(geom.rect, originX, originY)
		captionH := wallpaperCaptionHeight(geom.focus)
		hit := wl.InputRect{
			X:      card.X,
			Y:      card.Y,
			Width:  card.Width,
			Height: card.Height + int32(math.Round((float64(theme.IslandWallpaperCaptionGap) + captionH))),
		}
		clipped, ok := intersectInputRect(hit, clipRect)
		if !ok {
			continue
		}
		slotPos := slot + 2 // -2..2 -> 0..4
		hits.WallpaperCards[slotPos] = clipped
		hits.WallpaperPaths[slotPos] = view.Path
	}
}

func (h HitRects) WallpaperCardAt(x, y int32) int {
	for index := range h.WallpaperCards {
		if containsPoint(h.WallpaperCards[index], x, y) {
			return index
		}
	}
	return -1
}
