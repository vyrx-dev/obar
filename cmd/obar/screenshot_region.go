package main

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"os/exec"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/screenshot"
	"github.com/vyrx-dev/obar/internal/theme"
	"github.com/vyrx-dev/obar/internal/wl"
)

// captureRegion freezes the focused output, draws one full-output overlay, and
// lets the owner drag a rectangle. Release keeps a large enough rectangle so
// Enter, Ctrl+C or Ctrl+S can act on it; Escape, a second mouse button, a lost
// grab or a too-small drag cancels. canceled means the process should exit
// quietly without a path.
func captureRegion(client *wl.Client, output *wl.Output, directory string, stderr io.Writer) (path string, canceled bool, err error) {
	info := output.Snapshot()
	scale := info.Scale
	if scale < 1 {
		scale = 1
	}
	logicalWidth := info.Width / scale
	logicalHeight := info.Height / scale
	if logicalWidth <= 0 || logicalHeight <= 0 {
		logicalWidth, logicalHeight = info.Width, info.Height
		scale = 1
	}

	frozen, err := screenshot.CaptureOutput(client, output)
	if err != nil {
		return "", false, err
	}

	pointer, err := wl.NewPointer(client)
	if err != nil {
		return "", false, fmt.Errorf("pointer input: %w", err)
	}
	if pointer == nil {
		return "", false, fmt.Errorf("pointer input: no pointer on the seat")
	}
	keyboard, err := wl.NewKeyboard(client)
	if err != nil {
		return "", false, fmt.Errorf("keyboard input: %w", err)
	}

	faces, faceErr := loadRegionBadgeFaces(scale)
	if faceErr != nil {
		fmt.Fprintf(stderr, "obar: screenshot: badge text: %v\n", faceErr)
	}

	gesture := screenshot.NewRegionGesture(logicalWidth, logicalHeight)
	surface, err := wl.NewLayerSurface(client, wl.SurfaceOptions{
		Output:        output,
		Namespace:     "obar-screenshot",
		Anchor:        wl.AnchorTop | wl.AnchorBottom | wl.AnchorLeft | wl.AnchorRight,
		Layer:         wl.LayerOverlay,
		ExclusiveZone: -1,
		// Focus is requested after the first frame, not in the initial commit:
		// the same none -> exclusive order the menus use so niri re-evaluates
		// the keyboard target instead of ignoring a mode it already has.
		Keyboard: wl.KeyboardNone,
		Scale:    scale,
	})
	if err != nil {
		pointer.Close()
		if keyboard != nil {
			keyboard.Close()
		}
		return "", false, fmt.Errorf("screenshot overlay: %w", err)
	}
	wlSurface := surface.Surface()

	surface.Draw = func(pixels []byte, width, height, stride, surfaceScale int32) {
		screenshot.RenderRegion(pixels, width, height, stride, surfaceScale, frozen, gesture.Selection(), logicalWidth, logicalHeight)
		drawRegionBadge(pixels, width, height, stride, surfaceScale, faces, gesture.Selection(), logicalWidth, logicalHeight)
	}

	finished := false
	finish := func() {
		if finished {
			return
		}
		finished = true
		pointer.Forget(wlSurface)
		if keyboard != nil {
			keyboard.Forget(wlSurface)
		}
		// Drop the exclusive keyboard grab before the surface goes away, so
		// focus always returns to the window the owner was typing in.
		surface.SetKeyboardInteractivity(wl.KeyboardNone)
		surface.Destroy()
		pointer.Close()
		if keyboard != nil {
			keyboard.Close()
		}
	}
	defer finish()

	pointer.OnPointer(wlSurface, wl.PointerHandlers{
		Press: func(x, y int32, button uint32, _ uint64) {
			if regionButtonCancels(button) {
				gesture.Cancel()
				surface.Invalidate()
				return
			}
			gesture.Press(x, y)
			surface.Invalidate()
		},
		Motion: func(x, y int32, _ uint64) {
			gesture.Motion(x, y)
			surface.Invalidate()
		},
		Release: func(x, y int32, button uint32, _ uint64) {
			if button != wl.BtnLeft {
				return
			}
			gesture.Release(x, y)
			surface.Invalidate()
		},
		Cancel: func(_ uint64) {
			gesture.Cancel()
			surface.Invalidate()
		},
	})
	if keyboard != nil {
		keyboard.On(wlSurface, func(event wl.KeyEvent) {
			action := regionKeyAction(event)
			if action == screenshot.RegionActionNone {
				return
			}
			if !gesture.Activate(action) {
				return
			}
			surface.Invalidate()
		})
	}

	surface.Realize()
	for gesture.State() == screenshot.RegionSelecting {
		if dispatchErr := client.Dispatch(); dispatchErr != nil {
			return "", false, dispatchErr
		}
		if gesture.State() != screenshot.RegionSelecting {
			break
		}
		// Another surface can take focus while the overlay is open. Retake
		// exclusive focus after the first frame and whenever a leave event
		// drops it, so Escape and the save/copy keys keep working.
		if keyboard != nil && surface.Presented() && !keyboard.Focused(wlSurface) {
			surface.SetKeyboardInteractivity(wl.KeyboardNone)
			surface.SetKeyboardInteractivity(wl.KeyboardExclusive)
		}
	}
	if gesture.State() == screenshot.RegionCanceled {
		return "", true, nil
	}
	if !gesture.HasSelection() || gesture.Action() == screenshot.RegionActionNone {
		return "", true, nil
	}

	// Release the overlay and the keyboard grab before the save/clipboard
	// child can block, so the screen is restored and Escape is not needed
	// during a slow wl-copy.
	finish()
	path, err = finishRegion(frozen, gesture.Selection(), logicalWidth, logicalHeight, gesture.Action(), directory, stderr)
	if err != nil {
		return "", false, err
	}
	if gesture.Action() == screenshot.RegionActionSaveAndCopy {
		fmt.Fprintln(stderr, "obar: screenshot: saved and copied; the annotation toolbar is not built")
	}
	return path, false, nil
}

// regionKeyAction maps the overlay's keys. Ctrl+C and Ctrl+S require Control so
// a plain C or S stays inert; Enter is the save-plus-copy shortcut until the
// annotation toolbar exists.
func regionKeyAction(event wl.KeyEvent) screenshot.RegionAction {
	switch {
	case event.Key == wl.KeyEscape:
		return screenshot.RegionActionCancel
	case event.Key == wl.KeyEnter:
		return screenshot.RegionActionSaveAndCopy
	case event.Ctrl && event.Key == wl.KeyC:
		return screenshot.RegionActionCopy
	case event.Ctrl && event.Key == wl.KeyS:
		return screenshot.RegionActionSave
	default:
		return screenshot.RegionActionNone
	}
}

// regionButtonCancels reports whether a pointer button ends the overlay. Only
// the left button starts a selection.
func regionButtonCancels(button uint32) bool { return button != wl.BtnLeft }

// finishRegion crops and encodes once, then follows the chosen action. A
// save-and-copy failure to reach the clipboard still keeps the file and logs
// once; a copy-only failure is fatal because nothing else was produced.
func finishRegion(frozen *image.RGBA, selection screenshot.Rect, logicalWidth, logicalHeight int32, action screenshot.RegionAction, directory string, stderr io.Writer) (string, error) {
	bounds, ok := screenshot.CropBounds(selection, logicalWidth, logicalHeight, frozen.Bounds().Dx(), frozen.Bounds().Dy())
	if !ok {
		return "", fmt.Errorf("selection is empty")
	}
	png, err := screenshot.EncodePNG(screenshot.CropImage(frozen, bounds))
	if err != nil {
		return "", err
	}
	switch action {
	case screenshot.RegionActionCopy:
		if err := screenshot.CopyToClipboard(exec.LookPath, png); err != nil {
			return "", err
		}
		return "", nil
	case screenshot.RegionActionSave:
		return screenshot.WritePNG(directory, screenshot.FileName(time.Now(), ""), png)
	case screenshot.RegionActionSaveAndCopy:
		path, err := screenshot.WritePNG(directory, screenshot.FileName(time.Now(), ""), png)
		if err != nil {
			return "", err
		}
		if clipboardErr := screenshot.CopyToClipboard(exec.LookPath, png); clipboardErr != nil {
			fmt.Fprintf(stderr, "obar: screenshot: %v; saved to %s\n", clipboardErr, path)
		}
		return path, nil
	default:
		return "", nil
	}
}

// loadRegionBadgeFaces opens the two small Inter faces the overlay readout
// uses. A failure is logged once and leaves the overlay without text; the
// selection still works.
func loadRegionBadgeFaces(scale int32) (*render.FaceSet, error) {
	if scale < 1 {
		scale = 1
	}
	primary, err := render.LoadFace(theme.WorkspaceFontPattern, float64(11*scale))
	if err != nil {
		return nil, err
	}
	bold, err := render.LoadFace(theme.ModuleFontPattern, float64(12*scale))
	if err != nil {
		bold = nil
	}
	return &render.FaceSet{Primary: primary, Bold: bold}, nil
}

// drawRegionBadge paints the selection size and the short key hints into the
// overlay buffer. It is drawn after RenderRegion so it stays readable over both
// the dimmed and the full-brightness parts of the frozen frame.
func drawRegionBadge(pixels []byte, width, height, stride, scale int32, faces *render.FaceSet, selection screenshot.Rect, logicalWidth, logicalHeight int32) {
	if faces == nil || faces.Primary == nil || width <= 0 || height <= 0 || scale < 1 {
		return
	}
	sizeText, hintText := screenshot.RegionBadgeText(selection)
	sizeAscent, sizeDescent := regionLineMetrics(faces.Bold, faces.Primary)
	hintAscent, hintDescent := regionLineMetrics(faces.Primary, nil)
	if hintAscent+hintDescent <= 0 {
		return
	}
	sizeWidth := faces.MeasureStringBold(sizeText)
	hintWidth := faces.MeasureString(hintText)
	contentWidth := hintWidth
	if sizeWidth > contentWidth {
		contentWidth = sizeWidth
	}
	padding := screenshot.RegionBadgePadding * scale
	gap := screenshot.RegionBadgeGap * scale
	lineHeight := hintAscent + hintDescent
	if sizeText != "" {
		lineHeight += sizeAscent + sizeDescent + int(gap)
	}
	badgeWidth := int32(contentWidth) + 2*padding
	badgeHeight := int32(lineHeight) + 2*padding
	if badgeWidth <= 0 || badgeHeight <= 0 {
		return
	}

	logicalWidthWanted := (badgeWidth + scale - 1) / scale
	logicalHeightWanted := (badgeHeight + scale - 1) / scale
	rect := screenshot.PlaceRegionBadge(selection, logicalWidth, logicalHeight, logicalWidthWanted, logicalHeightWanted)
	if rect.Width == 0 || rect.Height == 0 {
		return
	}
	x, y := rect.X*scale, rect.Y*scale
	if x+badgeWidth > width {
		x = width - badgeWidth
	}
	if y+badgeHeight > height {
		y = height - badgeHeight
	}
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}

	canvas := &render.Canvas{Pix: pixels, W: width, H: height, Stride: stride}
	radius := 6 * scale
	canvas.FillRoundRect(x, y, badgeWidth, badgeHeight, radius, color.RGBA{R: 0x2a, G: 0x2a, B: 0x2a, A: 0xff})
	innerRadius := radius - scale
	if innerRadius < 0 {
		innerRadius = 0
	}
	canvas.FillRoundRect(x+scale, y+scale, badgeWidth-2*scale, badgeHeight-2*scale, innerRadius, color.RGBA{R: 0x12, G: 0x12, B: 0x12, A: 0xff})

	textX := x + padding
	if sizeText != "" {
		baseline := y + padding + int32(sizeAscent)
		canvas.DrawStringBold(faces, textX, baseline, sizeText, color.RGBA{R: 0xd0, G: 0xd0, B: 0xd0, A: 0xff})
		baseline += int32(sizeDescent) + gap + int32(hintAscent)
		canvas.DrawString(faces, textX, baseline, hintText, color.RGBA{R: 0x8a, G: 0x8a, B: 0x8a, A: 0xff})
		return
	}
	baseline := y + padding + int32(hintAscent)
	canvas.DrawString(faces, textX, baseline, hintText, color.RGBA{R: 0x8a, G: 0x8a, B: 0x8a, A: 0xff})
}

func regionLineMetrics(face, fallback *render.Face) (ascent, descent int) {
	if face == nil {
		face = fallback
	}
	if face == nil {
		return 0, 0
	}
	ascent, descent, _ = face.Metrics()
	return ascent, descent
}
