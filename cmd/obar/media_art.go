package main

import (
	"image"
	"strings"
	"sync"
	"time"

	"github.com/vyrx-dev/obar/internal/artwork"
	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/theme"
)

// mediaArtCompletion carries the token and request key that produced it so
// obsolete completions are rejected before publication and on acceptance.
type mediaArtCompletion struct {
	token uint64
	key   artwork.RequestKey
	cover *image.NRGBA
	ok    bool
}

// mediaArtState owns obar's media-card cover request state around the shared
// artwork loader. Worker callbacks publish into one locked latest-result slot
// and wake the main loop with a capacity-one signal; presentation stays owned
// by the main loop.
type mediaArtState struct {
	loader *artwork.Loader

	mu      sync.Mutex
	token   uint64
	key     artwork.RequestKey
	hasKey  bool
	pending bool
	art     *image.NRGBA
	failed  bool
	retryAt time.Time
	latest  *mediaArtCompletion
	wake    chan struct{}
}

func newMediaArtState(loader *artwork.Loader) *mediaArtState {
	if loader == nil {
		loader = artwork.NewLoader()
	}
	return &mediaArtState{loader: loader, wake: make(chan struct{}, 1)}
}

func (s *mediaArtState) Art() *image.NRGBA {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.art
}

func (s *mediaArtState) Wake() <-chan struct{} { return s.wake }

func (s *mediaArtState) Take() (mediaArtCompletion, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.latest == nil {
		return mediaArtCompletion{}, false
	}
	result := *s.latest
	s.latest = nil
	return result, true
}

func (s *mediaArtState) publishResult(token uint64, key artwork.RequestKey, cover *image.NRGBA, ok bool) {
	s.mu.Lock()
	if token != s.token || !s.hasKey || s.key != key {
		s.mu.Unlock()
		return
	}
	s.latest = &mediaArtCompletion{token: token, key: key, cover: cover, ok: ok}
	wake := s.wake
	s.mu.Unlock()
	select {
	case wake <- struct{}{}:
	default:
	}
}

func (s *mediaArtState) resetLocked() {
	s.token++
	s.hasKey = false
	s.key = artwork.RequestKey{}
	s.pending = false
	s.art = nil
	s.failed = false
	s.retryAt = time.Time{}
	s.latest = nil
}

// Dismiss clears the current cover for a card close while keeping a remote
// thumbnail and cooldown cached for a fast reopen. Local files drop the
// loader's retained cache so stale content is never served.
func (s *mediaArtState) Dismiss() {
	if s == nil {
		return
	}
	s.mu.Lock()
	keepCache := s.hasKey && s.key.Remote()
	s.resetLocked()
	s.mu.Unlock()
	if s.loader == nil {
		return
	}
	if keepCache {
		s.loader.CancelKeepRemote()
	} else {
		s.loader.Release()
	}
}

// Release cancels outstanding work, invalidates queued completions and drops
// the current cover for card teardown, output removal or a failed open.
func (s *mediaArtState) Release() {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.resetLocked()
	s.mu.Unlock()
	if s.loader != nil {
		s.loader.Release()
	}
}

func (s *mediaArtState) beginRequest(key artwork.RequestKey, token uint64) {
	if strings.HasPrefix(key.URI, "file://") && s.loader != nil {
		s.loader.Release()
	}
	if s.loader == nil {
		s.publishResult(token, key, nil, false)
		return
	}
	s.loader.Request(key.URI, key.Size, func(uri string, cover *image.NRGBA, ok bool) {
		s.publishResult(token, key, cover, ok)
	})
}

// Request reconciles artwork for the visible main media page. Identical track
// generation, canonical URI and physical size keep the existing request; local
// file keys reload on a key change while remote keys keep the shared loader's
// positive cache and failure cooldown. Hidden views cancel in-flight work and
// retain completed art for reveal.
func (s *mediaArtState) Request(track mpris.NowPlaying, scale int32, visible bool) bool {
	if s == nil {
		return false
	}
	key := artwork.NewRequestKey(track.TrackGeneration, track.ArtURL, int(theme.MediaArtSize), int(scale))
	now := time.Now()
	s.mu.Lock()
	wasPending := s.pending
	if !s.hasKey || s.key != key {
		oldKey := s.key
		hadKey := s.hasKey
		sameRemote := hadKey && oldKey.SameRemote(key)
		if sameRemote && s.art != nil {
			s.key = key
			s.hasKey = true
			s.token++
			s.pending = false
			s.failed = false
			s.retryAt = time.Time{}
			s.latest = nil
			s.mu.Unlock()
			if wasPending && s.loader != nil {
				s.loader.Cancel()
			}
			return false
		}
		s.key = key
		s.hasKey = true
		s.token++
		token := s.token
		s.pending = false
		s.failed = false
		s.retryAt = time.Time{}
		s.latest = nil
		s.art = nil
		if !key.Valid() {
			s.failed = true
			s.mu.Unlock()
			if wasPending || hadKey {
				if s.loader != nil {
					s.loader.Cancel()
				}
			}
			return true
		}
		if !visible {
			s.mu.Unlock()
			if s.loader != nil {
				if strings.HasPrefix(key.URI, "file://") {
					s.loader.Release()
				} else if wasPending {
					s.loader.Cancel()
				}
			}
			return true
		}
		s.pending = true
		s.mu.Unlock()
		s.beginRequest(key, token)
		return true
	}

	if !visible {
		if s.latest != nil && s.latest.token == s.token && s.latest.key == s.key {
			if s.latest.ok && s.latest.cover != nil {
				s.art = s.latest.cover
				s.failed = false
				s.retryAt = time.Time{}
			} else {
				s.art = nil
				s.failed = true
				if s.key.Remote() && s.loader != nil {
					s.retryAt = s.loader.RetryAt(s.key.URI, s.key.Size)
				} else {
					s.retryAt = time.Time{}
				}
			}
		}
		s.latest = nil
		if s.pending {
			s.token++
			s.pending = false
		}
		s.mu.Unlock()
		if wasPending && s.loader != nil {
			s.loader.Cancel()
		}
		return false
	}

	if s.pending {
		s.mu.Unlock()
		return false
	}
	if s.art != nil {
		s.mu.Unlock()
		return false
	}
	if s.failed {
		if !s.key.Remote() || (!s.retryAt.IsZero() && now.Before(s.retryAt)) {
			s.mu.Unlock()
			return false
		}
		s.failed = false
		s.retryAt = time.Time{}
	}
	s.token++
	token := s.token
	s.pending = true
	s.latest = nil
	key = s.key
	s.mu.Unlock()
	s.beginRequest(key, token)
	return false
}

// Accept installs a completion only when its token, request key, current track
// generation, physical scale and visibility still match. It reports whether
// the result was accepted and whether the displayed cover actually changed.
func (s *mediaArtState) Accept(result mediaArtCompletion, trackGeneration uint64, scale int32, visible bool) (accepted, changed bool) {
	if s == nil || !visible {
		return false, false
	}
	expectedSize := artwork.NormalizeSize(int(theme.MediaArtSize), int(scale))
	s.mu.Lock()
	defer s.mu.Unlock()
	if result.token != s.token || !s.hasKey || result.key != s.key ||
		result.key.TrackGeneration != trackGeneration || result.key.Size != expectedSize {
		return false, false
	}
	s.pending = false
	oldArt := s.art
	if result.ok && result.cover != nil {
		s.art = result.cover
		s.failed = false
		s.retryAt = time.Time{}
	} else {
		s.art = nil
		s.failed = true
		if result.key.Remote() && s.loader != nil {
			s.retryAt = s.loader.RetryAt(result.key.URI, result.key.Size)
		} else {
			s.retryAt = time.Time{}
		}
	}
	return true, s.art != oldArt
}
