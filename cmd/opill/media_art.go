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

type mediaArtKey struct {
	trackGeneration uint64
	uri             string
	scale           int32
}

type mediaArtResult struct {
	requestGeneration uint64
	trackGeneration   uint64
	key               mediaArtKey
	artwork           *island.Artwork
	ok                bool
}

// mediaArtCoordinator is a small main-loop-owned coordinator around
// artwork.Loader. Worker callbacks only publish into a bounded latest-result
// slot and wake the main loop; they never capture or call Island/Wayland.
type mediaArtCoordinator struct {
	loader *artwork.Loader
	scale  int32

	mu                sync.Mutex
	key               mediaArtKey
	hasKey            bool
	requestGeneration uint64
	requesting        bool
	loaded            bool
	failed            bool
	retryAt           time.Time
	current           *island.Artwork
	closed            bool
	result            *mediaArtResult
	wake              chan struct{}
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

func isRemoteArtwork(uri string) bool {
	return strings.HasPrefix(uri, "https://")
}

// Sync reconciles the selected track's normalized artwork key with effective
// visibility. It returns true when the rendered key changed and the main loop
// should clear the island cover immediately; a prepared same-album cover is
// republished for the new track generation. A paused track resting on the
// clock never starts a decode; an already prepared current-track cover is
// retained across pause, collapse and temporary OSD/workspace coverage.
func (c *mediaArtCoordinator) Sync(trackGeneration uint64, rawURI string, visible bool) (clear bool) {
	uri, valid := artwork.NormalizeURI(rawURI)
	if !valid {
		uri = ""
	}
	key := mediaArtKey{trackGeneration: trackGeneration, uri: uri, scale: c.scale}
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return false
	}
	if !c.hasKey || c.key != key {
		oldKey := c.key
		oldHasKey := c.hasKey
		sameRemote := oldHasKey && oldKey.scale == key.scale &&
			oldKey.uri == key.uri && key.uri != "" && isRemoteArtwork(key.uri)
		retained := c.current
		if retained == nil && c.result != nil && c.result.ok && c.result.artwork != nil &&
			c.result.requestGeneration == c.requestGeneration {
			retained = c.result.artwork
		}
		if sameRemote && retained != nil {
			// Same album artwork on a new track generation: reuse the prepared
			// cover without touching the loader cache or starting a fetch.
			c.current = retained
			c.key = key
			c.hasKey = true
			c.requestGeneration++
			c.requesting = false
			c.failed = false
			c.retryAt = time.Time{}
			if !visible {
				// Hidden updates defer presentation until visibility returns but
				// retain the already-completed prepared artwork.
				c.loaded = false
				c.result = nil
				c.mu.Unlock()
				return true
			}
			c.loaded = true
			c.result = &mediaArtResult{
				requestGeneration: c.requestGeneration,
				trackGeneration:   key.trackGeneration,
				key:               key,
				artwork:           c.current,
				ok:                true,
			}
			wake := c.wake
			c.mu.Unlock()
			select {
			case wake <- struct{}{}:
			default:
			}
			return true
		}
		if sameRemote && c.requesting {
			// Rebind the in-flight same-URL fetch to the new track generation
			// instead of cancelling and starting a second network request.
			c.key = key
			c.hasKey = true
			c.requestGeneration++
			c.requesting = false
			c.loaded = false
			c.failed = false
			c.retryAt = time.Time{}
			c.result = nil
			if !visible {
				// Hidden: cancel obsolete work and defer the request until the
				// view is visible again, keeping any completed prepared cover.
				c.mu.Unlock()
				c.loader.Cancel()
				return true
			}
			generation := c.requestGeneration
			c.mu.Unlock()
			c.beginVisible(key, generation)
			return true
		}
		if !isRemoteArtwork(uri) {
			// Local and data sources release so a reused local temp path is
			// reread on a track change; clearing also cancels obsolete work.
			c.loader.Release()
		}
		c.key = key
		c.hasKey = true
		c.requestGeneration++
		c.requesting = false
		c.loaded = false
		c.failed = false
		c.retryAt = time.Time{}
		c.result = nil
		c.current = nil
		generation := c.requestGeneration
		c.mu.Unlock()
		if isRemoteArtwork(uri) {
			if visible {
				c.beginVisible(key, generation)
			} else {
				// Hidden view: cancel the superseded fetch but keep completed
				// cache entries for a later return to the same album.
				c.loader.Cancel()
			}
		} else if visible {
			c.beginVisible(key, generation)
		}
		return true
	}
	if !visible {
		// Visibility loss cancels in-flight loader work, invalidates its
		// callback generation and drops pending results, while retaining any
		// already-completed prepared cover for the next visible reconciliation.
		needCancel := c.requesting
		if c.result != nil {
			result := c.result
			c.result = nil
			c.requesting = false
			if result.ok && result.artwork != nil {
				c.current = result.artwork
				c.loaded = false
				c.failed = false
				c.retryAt = time.Time{}
			} else {
				c.loaded = false
				c.failed = true
				if isRemoteArtwork(key.uri) {
					size := int(theme.IslandMediaArtSize) * int(c.scale)
					c.retryAt = c.loader.RetryAt(key.uri, size)
				}
			}
		} else if c.requesting {
			c.requesting = false
			c.loaded = false
			c.failed = false
			c.retryAt = time.Time{}
		}
		if needCancel {
			c.requestGeneration++
		}
		c.mu.Unlock()
		if needCancel {
			c.loader.Cancel()
		}
		return false
	}
	// Same key: a remote failure becomes eligible again once its bounded
	// cooldown deadline passes. No retry timers are created.
	if c.failed && !c.retryAt.IsZero() && !time.Now().Before(c.retryAt) {
		c.failed = false
		c.loaded = false
		c.requesting = false
		c.retryAt = time.Time{}
	}
	failed := c.failed
	requesting := c.requesting
	loaded := c.loaded
	generation := c.requestGeneration
	if !failed && !requesting && !loaded && c.current != nil {
		// A completed cover retained across a hidden interval is delivered on
		// the next visible reconciliation without touching the network.
		c.result = &mediaArtResult{
			requestGeneration: generation,
			trackGeneration:   key.trackGeneration,
			key:               key,
			artwork:           c.current,
			ok:                true,
		}
		wake := c.wake
		c.mu.Unlock()
		select {
		case wake <- struct{}{}:
		default:
		}
		return false
	}
	c.mu.Unlock()
	if failed || requesting || loaded {
		return false
	}
	c.beginVisible(key, generation)
	return false
}

func (c *mediaArtCoordinator) beginVisible(key mediaArtKey, requestGeneration uint64) {
	if key.uri == "" {
		c.mu.Lock()
		if !c.closed && c.requestGeneration == requestGeneration {
			c.requesting = false
			c.loaded = true
			c.failed = true
			c.retryAt = time.Time{}
			c.current = nil
		}
		c.mu.Unlock()
		return
	}
	size := int(theme.IslandMediaArtSize) * int(c.scale)
	c.mu.Lock()
	if c.closed || c.requestGeneration != requestGeneration || c.requesting || c.loaded || c.failed {
		c.mu.Unlock()
		return
	}
	c.requesting = true
	c.mu.Unlock()
	c.loader.Request(key.uri, size, func(uri string, cover *image.NRGBA, ok bool) {
		var prepared *island.Artwork
		if ok && cover != nil {
			prepared, ok = prepareArtwork(cover, c.scale)
		}
		c.publishResult(requestGeneration, key, prepared, ok)
	})
}

func (c *mediaArtCoordinator) publishResult(requestGeneration uint64, key mediaArtKey, art *island.Artwork, ok bool) {
	c.mu.Lock()
	if c.closed || requestGeneration != c.requestGeneration {
		c.mu.Unlock()
		return
	}
	if c.result != nil && c.result.requestGeneration > requestGeneration {
		c.mu.Unlock()
		return
	}
	c.result = &mediaArtResult{
		requestGeneration: requestGeneration,
		trackGeneration:   key.trackGeneration,
		key:               key,
		artwork:           art,
		ok:                ok,
	}
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// Wake coalesces completion notifications for the main loop.
func (c *mediaArtCoordinator) Wake() <-chan struct{} { return c.wake }

// Accept consumes the latest prepared result only when its request and track
// generations still match. The shared loader keeps its one-entry positive
// cache (same-album reuse) and bounded remote failure cooldown; the immutable
// prepared island views are retained here.
func (c *mediaArtCoordinator) Accept(trackGeneration uint64) (art *island.Artwork, accepted, ok bool) {
	c.mu.Lock()
	if c.closed || c.result == nil {
		c.mu.Unlock()
		return nil, false, false
	}
	result := c.result
	if result.requestGeneration != c.requestGeneration {
		c.result = nil
		c.mu.Unlock()
		return nil, false, false
	}
	if result.trackGeneration != trackGeneration {
		// Keep a newer result in the slot for its own track generation.
		c.mu.Unlock()
		return nil, false, false
	}
	c.result = nil
	c.requesting = false
	c.loaded = true
	if result.ok && result.artwork != nil {
		c.failed = false
		c.retryAt = time.Time{}
		c.current = result.artwork
	} else {
		c.failed = true
		c.current = nil
		if isRemoteArtwork(result.key.uri) {
			size := int(theme.IslandMediaArtSize) * int(c.scale)
			c.retryAt = c.loader.RetryAt(result.key.uri, size)
		} else {
			c.retryAt = time.Time{}
		}
	}
	c.mu.Unlock()
	return result.artwork, true, result.ok && result.artwork != nil
}

// Reset invalidates in-flight work, releases the loader and drops pending
// results and cover references for a cleared track, vanished player or
// shutdown.
func (c *mediaArtCoordinator) Reset() {
	c.mu.Lock()
	c.requestGeneration++
	c.hasKey = false
	c.key = mediaArtKey{}
	c.requesting = false
	c.loaded = false
	c.failed = false
	c.retryAt = time.Time{}
	c.current = nil
	c.result = nil
	c.mu.Unlock()
	c.loader.Release()
}

// Close permanently invalidates the coordinator, drops any pending result and
// cached key state, and releases loader state.
func (c *mediaArtCoordinator) Close() {
	c.mu.Lock()
	c.closed = true
	c.requestGeneration++
	c.hasKey = false
	c.key = mediaArtKey{}
	c.requesting = false
	c.loaded = false
	c.failed = false
	c.retryAt = time.Time{}
	c.current = nil
	c.result = nil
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
