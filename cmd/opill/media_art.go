package main

import (
	"image"
	"strings"
	"sync"
	"time"

	xdraw "golang.org/x/image/draw"

	"github.com/vyrx-dev/obar/internal/artwork"
	"github.com/vyrx-dev/obar/internal/island"
	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/theme"
)

type mediaArtResult struct {
	token   uint64
	key     artwork.RequestKey
	artwork *island.Artwork
	ok      bool
}

// mediaArtCoordinator is a small main-loop-owned coordinator around
// artwork.Loader. Worker callbacks only publish into one locked latest-result
// slot and wake the main loop; they never capture or call Island/Wayland.
type mediaArtCoordinator struct {
	loader *artwork.Loader
	scale  int32

	mu      sync.Mutex
	key     artwork.RequestKey
	hasKey  bool
	visible bool
	token   uint64
	pending bool
	current *island.Artwork
	failed  bool
	retryAt time.Time
	closed  bool
	latest  *mediaArtResult
	wake    chan struct{}
}

func newMediaArtCoordinator(scale int32) *mediaArtCoordinator {
	if scale < 1 {
		scale = 1
	}
	return &mediaArtCoordinator{
		loader: artwork.NewLoader(),
		scale:  scale,
		wake:   make(chan struct{}, 1),
	}
}

func wakeMediaArtChan(wake chan struct{}) {
	select {
	case wake <- struct{}{}:
	default:
	}
}

// Sync reconciles the selected track's normalized artwork key with effective
// visibility. It returns true when the rendered key changed and the main loop
// should clear the island cover immediately; a prepared same-remote cover is
// republished for the new track generation. A paused track resting on the
// clock never starts a decode; an already prepared current-track cover is
// retained across pause, collapse and temporary OSD/workspace coverage.
func (c *mediaArtCoordinator) Sync(trackGeneration uint64, rawURI string, visible bool) (clear bool) {
	if c == nil {
		return false
	}
	key := artwork.NewRequestKey(trackGeneration, rawURI, int(theme.IslandMediaArtSize), int(c.scale))
	now := time.Now()
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	wasVisible := c.visible
	c.visible = visible
	if !c.hasKey || c.key != key {
		oldKey := c.key
		hadKey := c.hasKey
		wasPending := c.pending
		sameRemote := hadKey && oldKey.SameRemote(key)
		retained := c.current
		if retained == nil && c.latest != nil && c.latest.ok && c.latest.artwork != nil &&
			(c.latest.key == key || c.latest.key.SameRemote(key)) {
			retained = c.latest.artwork
		}
		c.key = key
		c.hasKey = true
		c.token++
		token := c.token
		c.latest = nil
		c.pending = false
		c.failed = false
		c.retryAt = time.Time{}
		if !key.Valid() {
			c.current = nil
			c.failed = true
			c.mu.Unlock()
			if wasPending || hadKey {
				c.loader.Cancel()
			}
			return true
		}
		if sameRemote && retained != nil {
			c.current = retained
			if !visible {
				c.mu.Unlock()
				if wasPending {
					c.loader.Cancel()
				}
				return true
			}
			c.latest = &mediaArtResult{token: token, key: key, artwork: retained, ok: true}
			wake := c.wake
			c.mu.Unlock()
			if wasPending {
				c.loader.Cancel()
			}
			wakeMediaArtChan(wake)
			return true
		}
		c.current = nil
		if !visible {
			c.mu.Unlock()
			if strings.HasPrefix(key.URI, "file://") {
				c.loader.Release()
			} else if wasPending {
				c.loader.Cancel()
			}
			return true
		}
		c.pending = true
		c.mu.Unlock()
		c.beginRequest(key, token)
		return true
	}

	if !visible {
		if c.latest != nil && c.latest.token == c.token && c.latest.key == c.key {
			if c.latest.ok && c.latest.artwork != nil {
				c.current = c.latest.artwork
				c.failed = false
				c.retryAt = time.Time{}
			} else {
				c.current = nil
				c.failed = true
				if c.key.Remote() {
					c.retryAt = c.loader.RetryAt(c.key.URI, c.key.Size)
				} else {
					c.retryAt = time.Time{}
				}
			}
		}
		c.latest = nil
		wasPending := c.pending
		if wasPending {
			c.token++
			c.pending = false
		}
		c.mu.Unlock()
		if wasPending {
			c.loader.Cancel()
		}
		return false
	}

	if c.pending {
		c.mu.Unlock()
		return false
	}
	if c.current != nil {
		if !wasVisible {
			c.latest = &mediaArtResult{token: c.token, key: c.key, artwork: c.current, ok: true}
			wake := c.wake
			c.mu.Unlock()
			wakeMediaArtChan(wake)
			return false
		}
		c.mu.Unlock()
		return false
	}
	if c.failed {
		if !c.key.Remote() || (!c.retryAt.IsZero() && now.Before(c.retryAt)) {
			c.mu.Unlock()
			return false
		}
		c.failed = false
		c.retryAt = time.Time{}
	}
	c.token++
	token := c.token
	c.pending = true
	c.latest = nil
	key = c.key
	c.mu.Unlock()
	c.beginRequest(key, token)
	return false
}

// beginRequest starts one loader request without holding the coordinator lock
// so a synchronous cache hit can publish safely.
func (c *mediaArtCoordinator) beginRequest(key artwork.RequestKey, token uint64) {
	if strings.HasPrefix(key.URI, "file://") {
		c.loader.Release()
	}
	c.loader.Request(key.URI, key.Size, func(uri string, cover *image.NRGBA, ok bool) {
		var prepared *island.Artwork
		if ok && cover != nil {
			prepared, ok = prepareArtwork(cover, c.scale)
		}
		c.publishResult(token, key, prepared, ok)
	})
}

func (c *mediaArtCoordinator) publishResult(token uint64, key artwork.RequestKey, art *island.Artwork, ok bool) {
	c.mu.Lock()
	if c.closed || token != c.token || !c.hasKey || c.key != key {
		c.mu.Unlock()
		return
	}
	c.latest = &mediaArtResult{token: token, key: key, artwork: art, ok: ok}
	wake := c.wake
	c.mu.Unlock()
	wakeMediaArtChan(wake)
}

// Wake coalesces completion notifications for the main loop.
func (c *mediaArtCoordinator) Wake() <-chan struct{} { return c.wake }

// Accept consumes the latest prepared result only when its token and key still
// match. The shared loader keeps its one-entry positive cache (same-album
// reuse) and bounded remote failure cooldown; the immutable prepared island
// views are retained here.
func (c *mediaArtCoordinator) Accept(trackGeneration uint64) (art *island.Artwork, accepted, ok bool) {
	c.mu.Lock()
	if c.closed || c.latest == nil {
		c.mu.Unlock()
		return nil, false, false
	}
	result := c.latest
	if result.token != c.token || !c.hasKey || result.key != c.key {
		c.latest = nil
		c.mu.Unlock()
		return nil, false, false
	}
	if result.key.TrackGeneration != trackGeneration {
		c.mu.Unlock()
		return nil, false, false
	}
	c.latest = nil
	c.pending = false
	if result.ok && result.artwork != nil {
		c.failed = false
		c.retryAt = time.Time{}
		c.current = result.artwork
	} else {
		c.failed = true
		c.current = nil
		if result.key.Remote() {
			c.retryAt = c.loader.RetryAt(result.key.URI, result.key.Size)
		} else {
			c.retryAt = time.Time{}
		}
	}
	c.mu.Unlock()
	return result.artwork, true, result.ok && result.artwork != nil
}

func (c *mediaArtCoordinator) resetLocked() {
	c.token++
	c.hasKey = false
	c.key = artwork.RequestKey{}
	c.visible = false
	c.pending = false
	c.current = nil
	c.failed = false
	c.retryAt = time.Time{}
	c.latest = nil
}

// Reset invalidates in-flight work, releases the loader and drops pending
// results and cover references for a cleared track, vanished player or
// shutdown.
func (c *mediaArtCoordinator) Reset() {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.resetLocked()
	c.mu.Unlock()
	c.loader.Release()
}

// Close permanently invalidates the coordinator, drops any pending result and
// cached key state, and releases loader state.
func (c *mediaArtCoordinator) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.resetLocked()
	c.mu.Unlock()
	c.loader.Release()
}

// syncMediaArtwork reconciles artwork for the current track and effective media
// visibility. It is shared by media updates and media-view wakeups so a paused
// track expanded into the card, or a track changed under OSD/workspace cover,
// begins decoding as soon as any artwork view becomes visible.
func syncMediaArtwork(coordinator *mediaArtCoordinator, nowPlaying mpris.NowPlaying, ok bool, view island.MediaView, now time.Time, apply func(*island.Artwork, time.Time) bool) {
	if coordinator == nil {
		return
	}
	if !ok {
		coordinator.Reset()
		if apply != nil {
			apply(nil, now)
		}
		return
	}
	if coordinator.Sync(nowPlaying.TrackGeneration, nowPlaying.ArtURL, view.Compact || view.Card) {
		if apply != nil {
			apply(nil, now)
		}
	}
}

// prepareArtwork builds one immutable backing allocation containing tightly
// packed 52s x 52s and 18s x 18s NRGBA views. The compact view is derived from
// the unmasked larger thumbnail, then each view gets its own 4x4 supersampled
// rounded alpha mask.
func prepareArtwork(source *image.NRGBA, scale int32) (*island.Artwork, bool) {
	if source == nil {
		return nil, false
	}
	if scale < 1 {
		scale = 1
	}
	largeSide := int(theme.IslandMediaArtSize) * int(scale)
	smallSide := int(theme.IslandCompactArtSize) * int(scale)
	if largeSide <= 0 || smallSide <= 0 {
		return nil, false
	}
	largeBytes := largeSide * largeSide * 4
	smallBytes := smallSide * smallSide * 4
	backing := make([]byte, largeBytes+smallBytes)
	large := &image.NRGBA{
		Pix:    backing[:largeBytes],
		Stride: largeSide * 4,
		Rect:   image.Rect(0, 0, largeSide, largeSide),
	}
	small := &image.NRGBA{
		Pix:    backing[largeBytes:],
		Stride: smallSide * 4,
		Rect:   image.Rect(0, 0, smallSide, smallSide),
	}

	bounds := source.Bounds()
	if bounds.Dx() == largeSide && bounds.Dy() == largeSide {
		srcStride := source.Stride
		if srcStride <= 0 {
			srcStride = bounds.Dx() * 4
		}
		for y := 0; y < largeSide; y++ {
			srcRow := source.Pix[(bounds.Min.Y+y)*srcStride+bounds.Min.X*4:]
			dstRow := large.Pix[y*large.Stride : y*large.Stride+largeSide*4]
			copy(dstRow, srcRow[:largeSide*4])
		}
	} else {
		xdraw.CatmullRom.Scale(large, large.Bounds(), source, bounds, xdraw.Src, nil)
	}
	// Derive the compact view from the unmasked larger thumbnail before the
	// large view receives its rounded mask.
	xdraw.CatmullRom.Scale(small, small.Bounds(), source, bounds, xdraw.Src, nil)

	applyRoundedMask(large.Pix, largeSide, int(theme.IslandMediaArtRadius)*int(scale))
	applyRoundedMask(small.Pix, smallSide, int(theme.IslandCompactArtRadius)*int(scale))
	return &island.Artwork{Large: large, Small: small}, true
}

// applyRoundedMask applies a rounded-square alpha mask with 4x4 edge
// supersampling in place on a tightly packed NRGBA buffer.
func applyRoundedMask(pix []byte, side, radius int) {
	applyRoundedRectMask(pix, side, side, radius)
}

// applyRoundedRectMask applies a rounded-rectangle alpha mask with 4x4 edge
// supersampling in place on a tightly packed NRGBA buffer. Shared by media
// artwork and the wallpaper picker's prepared preview views.
func applyRoundedRectMask(pix []byte, width, height, radius int) {
	if width <= 0 || height <= 0 || len(pix) < width*height*4 {
		return
	}
	if radius < 0 {
		radius = 0
	}
	limit := width / 2
	if height/2 < limit {
		limit = height / 2
	}
	if radius > limit {
		radius = limit
	}
	if radius == 0 {
		return
	}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			coverage := 0
			for sy := 0; sy < 4; sy++ {
				fy := float64(y) + (float64(sy)+0.5)/4
				for sx := 0; sx < 4; sx++ {
					fx := float64(x) + (float64(sx)+0.5)/4
					if insideRoundedRect(fx, fy, float64(width), float64(height), float64(radius)) {
						coverage++
					}
				}
			}
			if coverage == 16 {
				continue
			}
			offset := (y*width + x) * 4
			if coverage == 0 {
				pix[offset+3] = 0
				continue
			}
			pix[offset+3] = byte((uint32(pix[offset+3])*uint32(coverage) + 8) / 16)
		}
	}
}

func insideRoundedRect(fx, fy, width, height, radius float64) bool {
	if fx < 0 || fy < 0 || fx > width || fy > height {
		return false
	}
	cx := fx
	if cx < radius {
		cx = radius
	} else if cx > width-radius {
		cx = width - radius
	}
	cy := fy
	if cy < radius {
		cy = radius
	} else if cy > height-radius {
		cy = height - radius
	}
	dx, dy := fx-cx, fy-cy
	return dx*dx+dy*dy <= radius*radius
}
