package main

import (
	"fmt"
	"log"
	"sync"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

// faceKey identifies a loaded face by its fontconfig pattern and physical
// pixel size, so output scales that resolve to the same physical face share it.
type faceKey struct {
	pattern string
	pixels  int32
}

type faceEntry struct {
	face   *render.Face
	err    error
	logged bool
}

type sourceEntry struct {
	source render.FaceSource
	err    error
}

// fontLoader resolves each font pattern once and caches FreeType faces by
// (pattern, pixels), including failed lookups, building immutable FaceSets on
// demand. Resolving each pattern once at startup keeps lazy card and
// notification face opens strictly in-process with zero fc-match subprocesses
// on interactive or IPC paths.
type fontLoader struct {
	resolve func(pattern string, sizePx float64) (render.FaceSource, error)
	open    func(src render.FaceSource, sizePx float64) (*render.Face, error)
	load    func(pattern string, sizePx float64) (*render.Face, error)
	logf    func(format string, args ...any)

	mu      sync.Mutex
	sources map[string]*sourceEntry
	entries map[faceKey]*faceEntry
	bars    map[int32]*render.FaceSet
	notify  map[int32]*render.FaceSet
	cards   map[int32]*render.FaceSet
}

func newSystemFontLoader() *fontLoader {
	return newSourceFontLoader(render.ResolveFaceSource, render.OpenFaceSource)
}

func newSourceFontLoader(
	resolve func(pattern string, sizePx float64) (render.FaceSource, error),
	open func(src render.FaceSource, sizePx float64) (*render.Face, error),
) *fontLoader {
	return &fontLoader{
		resolve: resolve,
		open:    open,
		logf:    log.Printf,
		sources: make(map[string]*sourceEntry),
		entries: make(map[faceKey]*faceEntry),
		bars:    make(map[int32]*render.FaceSet),
		notify:  make(map[int32]*render.FaceSet),
		cards:   make(map[int32]*render.FaceSet),
	}
}

func newFontLoader(load func(pattern string, sizePx float64) (*render.Face, error)) *fontLoader {
	return &fontLoader{
		load:    load,
		logf:    log.Printf,
		sources: make(map[string]*sourceEntry),
		entries: make(map[faceKey]*faceEntry),
		bars:    make(map[int32]*render.FaceSet),
		notify:  make(map[int32]*render.FaceSet),
		cards:   make(map[int32]*render.FaceSet),
	}
}

func normalizeFontScale(scale int32) int32 {
	if scale < 1 {
		return 1
	}
	return scale
}

func (l *fontLoader) source(pattern string, pixels int32) *sourceEntry {
	if s, ok := l.sources[pattern]; ok {
		return s
	}
	src, err := l.resolve(pattern, float64(pixels))
	s := &sourceEntry{source: src, err: err}
	l.sources[pattern] = s
	return s
}

func (l *fontLoader) entry(pattern string, pixels int32) *faceEntry {
	key := faceKey{pattern: pattern, pixels: pixels}
	if e, ok := l.entries[key]; ok {
		return e
	}
	var (
		face *render.Face
		err  error
	)
	if l.resolve != nil && l.open != nil {
		s := l.source(pattern, pixels)
		if s.err != nil {
			err = s.err
		} else {
			face, err = l.open(s.source, float64(pixels))
		}
	} else {
		face, err = l.load(pattern, float64(pixels))
	}
	if err != nil {
		face = nil
	}
	e := &faceEntry{face: face, err: err}
	l.entries[key] = e
	return e
}

func (l *fontLoader) required(pattern string, pixels int32) (*render.Face, error) {
	e := l.entry(pattern, pixels)
	return e.face, e.err
}

// optional returns a cached face, logging the first load failure once and
// returning nil so callers fall back to another face in the set.
func (l *fontLoader) optional(pattern string, pixels int32, format string) *render.Face {
	e := l.entry(pattern, pixels)
	if e.err == nil {
		return e.face
	}
	if !e.logged {
		e.logged = true
		l.logf(format, e.err)
	}
	return nil
}

// facesFor returns the bar FaceSet for scale. Startup loads only the faces the
// bar, modules and OSD draw: Primary, Bold, Fallback/EventIcon, Icon and
// Chevron. Card and notification faces stay nil until their sets are built.
func (l *fontLoader) facesFor(scale int32) (*render.FaceSet, error) {
	scale = normalizeFontScale(scale)
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.facesForLocked(scale)
}

func (l *fontLoader) facesForLocked(scale int32) (*render.FaceSet, error) {
	scale = normalizeFontScale(scale)
	if faces, ok := l.bars[scale]; ok {
		return faces, nil
	}
	primary, err := l.required(theme.WorkspaceFontPattern, theme.FontSize*scale)
	if err != nil {
		return nil, fmt.Errorf("load workspace font: %w", err)
	}
	faces := &render.FaceSet{Primary: primary}
	faces.Bold = l.optional(theme.ModuleFontPattern, theme.FontSize*scale,
		"obar: clock font: %v (using regular weight)")
	fallback := l.optional(theme.NerdFontPattern, theme.FontSize*scale,
		"obar: nerd font fallback: %v (the update glyph will be blank)")
	faces.Fallback = fallback
	// The 12 px event glyphs use the exact same face as the fallback.
	faces.EventIcon = fallback
	faces.Icon = l.optional(theme.NerdFontPattern, theme.ModuleIconSize*scale,
		"obar: module icon font: %v (using the 12 px fallback)")
	faces.Chevron = l.optional(theme.NerdFontPattern, theme.TrayChevronSize*scale,
		"obar: tray chevron font: %v (using 13 px)")
	l.bars[scale] = faces
	return faces, nil
}

// notifyFacesFor returns an immutable FaceSet for notification strips. It
// shares the bar's faces and lazily adds only the 13 px title face, falling
// back to the 12 px bold or primary face if the 13 px title fails to open.
func (l *fontLoader) notifyFacesFor(scale int32) *render.FaceSet {
	scale = normalizeFontScale(scale)
	l.mu.Lock()
	defer l.mu.Unlock()
	if faces, ok := l.notify[scale]; ok {
		return faces
	}
	base, err := l.facesForLocked(scale)
	if err != nil {
		l.logf("obar: notification fonts: %v", err)
		return nil
	}
	faces := *base
	title := l.optional(theme.ModuleFontPattern, 13*scale,
		"obar: notification title font: %v (using 12 px)")
	if title == nil {
		if base.Bold != nil {
			title = base.Bold
		} else {
			title = base.Primary
		}
	}
	faces.Title = title
	l.notify[scale] = &faces
	return &faces
}

// cardFacesFor returns an immutable FaceSet for cards and menus. It shares the
// bar's faces and any face already loaded for notifications, and lazily adds
// the remaining card-only sizes.
func (l *fontLoader) cardFacesFor(scale int32) *render.FaceSet {
	scale = normalizeFontScale(scale)
	l.mu.Lock()
	defer l.mu.Unlock()
	if faces, ok := l.cards[scale]; ok {
		return faces
	}
	base, err := l.facesForLocked(scale)
	if err != nil {
		l.logf("obar: card fonts: %v", err)
		return nil
	}
	faces := *base
	faces.Title = l.optional(theme.ModuleFontPattern, 13*scale,
		"obar: media title font: %v (using 12 px)")
	faces.TitleRegular = l.optional(theme.WorkspaceFontPattern, 13*scale,
		"obar: 13 px regular font: %v (using 12 px)")
	faces.Small = l.optional(theme.WorkspaceFontPattern, 11*scale,
		"obar: media album font: %v (using 12 px)")
	faces.Tiny = l.optional(theme.WorkspaceFontPattern, 10*scale,
		"obar: media time font: %v (using 12 px)")
	faces.Large = l.optional(theme.NerdFontPattern, 16*scale,
		"obar: large icon font: %v (using 13 px)")
	faces.Action = l.optional(theme.NerdFontPattern, 14*scale,
		"obar: card action font: %v (using 13 px)")
	faces.Placeholder = l.optional(theme.NerdFontPattern, 24*scale,
		"obar: media placeholder font: %v (using 16 px)")
	l.cards[scale] = &faces
	return &faces
}
