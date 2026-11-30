package screenshot

import (
	"errors"
	"fmt"
	"image"

	"github.com/vyrx-dev/obar/internal/wl"
	screencopyproto "github.com/vyrx-dev/obar/internal/wl/proto/screencopy"
)

// CaptureOutput grabs one full frame of out with zwlr_screencopy_manager_v1.
// overlay_cursor is 0, so the pointer is not baked into the image. The returned
// image is in physical pixels; its size is whatever buffer the compositor
// asked for, which is the output size times its scale.
func CaptureOutput(c *wl.Client, out *wl.Output) (*image.RGBA, error) {
	manager := c.Globals.Screencopy
	if manager == nil {
		return nil, fmt.Errorf("screencopy: the compositor does not support wlr-screencopy")
	}
	version := c.Globals.ScreencopyVersion

	c.WlLock()
	frame, err := manager.CaptureOutput(0, out.WL)
	c.WlUnlock()
	if err != nil {
		return nil, fmt.Errorf("screencopy: request frame: %w", err)
	}

	var (
		buffer    *wl.ShmBuffer
		width     int32
		height    int32
		stride    int32
		format    uint32
		yInvert   bool
		haveFrame bool
		copySent  bool
		done      bool
		failed    bool
		failure   error
	)

	requestCopy := func() {
		if copySent || buffer == nil {
			return
		}
		copySent = true
		c.WlLock()
		copyErr := frame.Copy(buffer.Buffer)
		c.WlUnlock()
		if copyErr != nil {
			failure = copyErr
			failed = true
		}
	}

	frame.SetBufferHandler(func(event screencopyproto.ZwlrScreencopyFrameV1BufferEvent) {
		if haveFrame || failed {
			return
		}
		width = int32(event.Width)
		height = int32(event.Height)
		stride = int32(event.Stride)
		format = event.Format

		c.WlLock()
		allocated, allocErr := wl.NewShmBufferFormat(c, width, height, stride, format)
		c.WlUnlock()
		if allocErr != nil {
			failure = allocErr
			failed = true
			return
		}
		buffer = allocated
		haveFrame = true
		// buffer_done only exists from version 3; older compositors expect the
		// copy as soon as the single shm buffer description arrives.
		if version < 3 {
			requestCopy()
		}
	})
	frame.SetBufferDoneHandler(func(screencopyproto.ZwlrScreencopyFrameV1BufferDoneEvent) {
		requestCopy()
	})
	frame.SetFlagsHandler(func(event screencopyproto.ZwlrScreencopyFrameV1FlagsEvent) {
		yInvert = event.Flags&uint32(screencopyproto.ZwlrScreencopyFrameV1FlagsYInvert) != 0
	})
	frame.SetReadyHandler(func(screencopyproto.ZwlrScreencopyFrameV1ReadyEvent) {
		done = true
	})
	frame.SetFailedHandler(func(screencopyproto.ZwlrScreencopyFrameV1FailedEvent) {
		failed = true
	})

	for !done && !failed {
		if dispatchErr := c.Dispatch(); dispatchErr != nil {
			destroyFrame(c, frame)
			if buffer != nil {
				destroyBuffer(c, buffer)
			}
			return nil, dispatchErr
		}
	}

	destroyFrame(c, frame)
	if buffer == nil {
		return nil, fmt.Errorf("screencopy: the compositor sent no shm buffer")
	}
	defer destroyBuffer(c, buffer)

	if failed {
		if failure != nil {
			return nil, fmt.Errorf("screencopy: %w", failure)
		}
		return nil, fmt.Errorf("screencopy: the compositor reported a failed capture")
	}
	return ImageFromShm(buffer.Data, width, height, stride, format, yInvert)
}

func destroyFrame(c *wl.Client, frame *screencopyproto.ZwlrScreencopyFrameV1) {
	c.WlLock()
	_ = frame.Destroy()
	c.WlUnlock()
}

func destroyBuffer(c *wl.Client, buffer *wl.ShmBuffer) {
	c.WlLock()
	buffer.Destroy()
	c.WlUnlock()
}

// CaptureFunc captures one output by connector name.
type CaptureFunc func(name string) (*image.RGBA, error)

// SaveFunc saves one image and returns its path.
type SaveFunc func(name string, img *image.RGBA) (string, error)

// SaveAllResult carries the saved paths and any per-output failure.
type SaveAllResult struct {
	Paths []string
	Err   error
}

// SaveAll captures and saves every output once, returning the paths in order.
// A failure on one output does not stop the others; the joined error is
// reported after every save attempt. Callers pass the real capture path in
// production and fakes in tests.
func SaveAll(names []string, capture CaptureFunc, save SaveFunc) SaveAllResult {
	var result SaveAllResult
	for _, name := range names {
		img, err := capture(name)
		if err != nil {
			result.Err = errors.Join(result.Err, fmt.Errorf("%s: %w", name, err))
			continue
		}
		path, err := save(name, img)
		if err != nil {
			result.Err = errors.Join(result.Err, fmt.Errorf("%s: %w", name, err))
			continue
		}
		result.Paths = append(result.Paths, path)
	}
	return result
}
