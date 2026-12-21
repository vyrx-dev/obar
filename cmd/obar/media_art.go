package main

import (
	"image"
	"strings"

	"github.com/vyrx-dev/obar/internal/artwork"
	"github.com/vyrx-dev/obar/internal/mpris"
	"github.com/vyrx-dev/obar/internal/theme"
)

// mediaArtRequestKey identifies one artwork request generation plus the
// displayed track identity, normalized URI and physical thumbnail size.
type mediaArtRequestKey struct {
	trackGeneration uint64
	uri             string
	scale           int32
}

// mediaArtCompletion carries the identity of the request that produced it so
// obsolete card sessions, track generations and output scales are rejected.
type mediaArtCompletion struct {
	requestGeneration uint64
	key               mediaArtRequestKey
	cover             *image.NRGBA
	ok                bool
}

// mediaArtState owns obar's current media-card cover request state around the
// shared artwork loader.
type mediaArtState struct {
	loader            *artwork.Loader
	requestGeneration uint64
	key               mediaArtRequestKey
	hasKey            bool
	art               *image.NRGBA
}

func newMediaArtState(loader *artwork.Loader) *mediaArtState {
	if loader == nil {
		loader = artwork.NewLoader()
	}
	return &mediaArtState{loader: loader}
}

func (s *mediaArtState) Art() *image.NRGBA {
	if s == nil {
		return nil
	}
	return s.art
}

// Release cancels outstanding work, invalidates any queued completion and
// drops the current cover for card teardown or output removal.
func (s *mediaArtState) Release() {
	if s == nil {
		return
	}
	s.requestGeneration++
	s.hasKey = false
	s.key = mediaArtRequestKey{}
	s.art = nil
	if s.loader != nil {
		s.loader.Release()
	}
}

// Request reconciles artwork for the open card. Identical track generation,
// normalized URI and scale keep the existing request. Local file/data keys
// release the loader on a key change so overwritten temp files reload, while
// remote key changes keep the shared positive cache and let Request supersede
// stale work. Hidden views start no new request.
func (s *mediaArtState) Request(track mpris.NowPlaying, scale int32, visible bool, publish func(mediaArtCompletion)) bool {
	if s == nil || !visible {
		return false
	}
	if scale < 1 {
		scale = 1
	}
	normalized, valid := artwork.NormalizeURI(track.ArtURL)
	if !valid {
		normalized = ""
	}
	key := mediaArtRequestKey{trackGeneration: track.TrackGeneration, uri: normalized, scale: scale}
	if s.hasKey && s.key == key {
		return false
	}
	remote := strings.HasPrefix(normalized, "https://")
	sameRemote := s.hasKey && s.key.uri == normalized && s.key.uri != "" &&
		s.key.scale == scale && remote
	oldKey := s.key
	hadKey := s.hasKey
	s.key = key
	s.hasKey = true
	s.requestGeneration++
	requestGeneration := s.requestGeneration
	if !sameRemote {
		s.art = nil
	}
	if normalized == "" {
		s.art = nil
		oldRemote := hadKey && strings.HasPrefix(oldKey.uri, "https://")
		if strings.TrimSpace(track.ArtURL) == "" || !oldRemote {
			s.loader.Release()
		} else {
			s.loader.Cancel()
		}
		return true
	}
	if !remote {
		// Local file:// (and immutable data:) sources release on a key change
		// so reused temp paths are reread and obsolete work is cancelled.
		s.loader.Release()
	}
	size := int(theme.MediaArtSize * scale)
	s.loader.Request(track.ArtURL, size, func(_ string, cover *image.NRGBA, ok bool) {
		if publish != nil {
			publish(mediaArtCompletion{
				requestGeneration: requestGeneration,
				key:               key,
				cover:             cover,
				ok:                ok,
			})
		}
	})
	return true
}

// Accept installs a completion only when its request generation, track
// generation, URI, scale and card visibility still match the current state.
func (s *mediaArtState) Accept(completion mediaArtCompletion, track mpris.NowPlaying, scale int32, visible bool) bool {
	if s == nil || !visible || !s.hasKey {
		return false
	}
	if scale < 1 {
		scale = 1
	}
	normalized, valid := artwork.NormalizeURI(track.ArtURL)
	if !valid {
		normalized = ""
	}
	key := mediaArtRequestKey{trackGeneration: track.TrackGeneration, uri: normalized, scale: scale}
	if completion.requestGeneration != s.requestGeneration ||
		completion.key != s.key || completion.key != key {
		return false
	}
	if completion.ok && completion.cover != nil {
		s.art = completion.cover
	} else {
		s.art = nil
	}
	return true
}
