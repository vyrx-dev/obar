package main

import (
	"fmt"
	"io"
	"os/exec"
	"time"

	"github.com/vyrx-dev/obar/internal/screenshot"
	"github.com/vyrx-dev/obar/internal/wl"
)

// captureRegion freezes the focused output, draws one full-output overlay, and
// lets the owner drag a rectangle. Release or Enter confirms, Escape, a second
// mouse button or a lost grab cancels, and a drag under 2x2 logical pixels is
// treated as a click and cancels. canceled means the process should exit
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

	gesture := screenshot.NewRegionGesture(logicalWidth, logicalHeight)
	surface, err := wl.NewLayerSurface(client, wl.SurfaceOptions{
		Output:        output,
		Namespace:     "obar-screenshot",
		Anchor:        wl.AnchorTop | wl.AnchorBottom | wl.AnchorLeft | wl.AnchorRight,
		Layer:         wl.LayerOverlay,
		ExclusiveZone: -1,
		Keyboard:      wl.KeyboardExclusive,
		Scale:         scale,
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
	}

	finish := func() {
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
			if button != wl.BtnLeft {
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
			switch event.Key {
			case wl.KeyEscape:
				gesture.Cancel()
			case wl.KeyEnter:
				gesture.ConfirmByKey()
			default:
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
	}
	if gesture.State() == screenshot.RegionCanceled {
		return "", true, nil
	}

	bounds, ok := screenshot.CropBounds(gesture.Selection(), logicalWidth, logicalHeight, frozen.Bounds().Dx(), frozen.Bounds().Dy())
	if !ok {
		return "", true, nil
	}
	crop := screenshot.CropImage(frozen, bounds)
	png, err := screenshot.EncodePNG(crop)
	if err != nil {
		return "", false, err
	}
	path, err = screenshot.WritePNG(directory, screenshot.FileName(time.Now(), ""), png)
	if err != nil {
		return "", false, err
	}
	if clipboardErr := screenshot.CopyToClipboard(exec.LookPath, png); clipboardErr != nil {
		fmt.Fprintf(stderr, "obar: screenshot: %v; saved to %s\n", clipboardErr, path)
	}
	return path, false, nil
}
