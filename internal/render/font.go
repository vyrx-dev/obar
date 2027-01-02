package render

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See ../../LICENSES/wlbar-MIT.txt.

/*
#cgo pkg-config: freetype2
#include <stdlib.h>
#include <ft2build.h>
#include FT_FREETYPE_H

// Autohinting with the normal target snaps stems to the pixel grid, matching
// the full-coverage glyphs GTK/Pango produces for the reference bar. Light
// hinting left 11 px workspace digits at partial coverage and visibly dimmer.
static int rb_load_flags(void) { return FT_LOAD_RENDER | FT_LOAD_TARGET_NORMAL | FT_LOAD_FORCE_AUTOHINT; }
*/
import "C"

import (
	"fmt"
	"image"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/image/math/fixed"
)

type glyph struct {
	bounds  image.Rectangle
	mask    *image.Alpha
	advance fixed.Int26_6
	ok      bool
}

// FreeType is not safe for concurrent use, so every FT_* call is serialised.
var (
	ftOnce sync.Once
	ftLib  C.FT_Library
	ftErr  error
	ftMu   sync.Mutex
)

func ftInit() {
	ftOnce.Do(func() {
		if e := C.FT_Init_FreeType(&ftLib); e != 0 {
			ftErr = fmt.Errorf("FT_Init_FreeType: error %d", int(e))
		}
	})
}

// Face is one FreeType face opened at a fixed pixel size.
type Face struct {
	face   C.FT_Face
	mem    unsafe.Pointer // C-allocated font buffer owned until FT_Done_Face
	memLen int
	cache  map[rune]*glyph
}

// FaceSource identifies a resolved font file or embedded fallback so extra
// pixel sizes of the same family can open directly in-process without spawning
// fc-match again on interactive paths.
type FaceSource struct {
	pattern string
	path    string
	index   int
	bundled string
}

// ResolveFaceSource resolves a fontconfig pattern or path once and records
// either the matched on-disk face or the embedded fallback subset.
func ResolveFaceSource(pattern string, sizePx float64) (FaceSource, error) {
	resolved, index, err := ResolveFacePath(pattern, sizePx)
	if err == nil {
		return FaceSource{pattern: pattern, path: resolved, index: index}, nil
	}
	if data := bundledFont(pattern); data != "" {
		return FaceSource{pattern: pattern, bundled: data}, nil
	}
	return FaceSource{}, err
}

// OpenFaceSource opens an already-resolved font source at sizePx physical
// pixels without spawning fc-match. If opening an on-disk face fails, it falls
// back to the embedded subset when one exists for the pattern.
func OpenFaceSource(src FaceSource, sizePx float64) (*Face, error) {
	if src.path != "" {
		f, err := openFace(src.path, src.index, sizePx, "")
		if err == nil {
			return f, nil
		}
		if data := bundledFont(src.pattern); data != "" {
			return openFace(src.pattern, 0, sizePx, data)
		}
		return nil, err
	}
	if src.bundled != "" {
		return openFace(src.pattern, 0, sizePx, src.bundled)
	}
	return nil, fmt.Errorf("empty font source for %q", src.pattern)
}

// LoadFace opens a font path or a fontconfig pattern (resolved through
// fc-match once) at sizePx physical pixels. For a collection, the matched face
// index is preserved instead of always opening face 0.
func LoadFace(path string, sizePx float64) (*Face, error) {
	src, err := ResolveFaceSource(path, sizePx)
	if err != nil {
		return nil, err
	}
	return OpenFaceSource(src, sizePx)
}

func openFace(path string, index int, sizePx float64, data string) (*Face, error) {
	ftInit()
	if ftErr != nil {
		return nil, ftErr
	}

	ftMu.Lock()
	defer ftMu.Unlock()

	var face C.FT_Face
	var mem unsafe.Pointer
	var memLen int
	if data != "" {
		// Copy into C-owned memory so FreeType never retains a Go pointer
		// across cgo calls; freed immediately after FT_Done_Face.
		mem = C.CBytes([]byte(data))
		memLen = len(data)
		if e := C.FT_New_Memory_Face(ftLib, (*C.FT_Byte)(mem), C.FT_Long(memLen), 0, &face); e != 0 {
			C.free(mem)
			return nil, fmt.Errorf("FT_New_Memory_Face %s: error %d", path, int(e))
		}
	} else {
		cpath := C.CString(path)
		defer C.free(unsafe.Pointer(cpath))
		if e := C.FT_New_Face(ftLib, cpath, C.FT_Long(index), &face); e != 0 {
			return nil, fmt.Errorf("FT_New_Face %s (index %d): error %d", path, index, int(e))
		}
	}
	sz := C.FT_F26Dot6(sizePx*64 + 0.5)
	if sz < 1 {
		sz = 1
	}
	if e := C.FT_Set_Char_Size(face, 0, sz, 72, 72); e != 0 {
		C.FT_Done_Face(face)
		if mem != nil {
			C.free(mem)
		}
		return nil, fmt.Errorf("FT_Set_Char_Size %s (%.1fpx): error %d", path, sizePx, int(e))
	}

	f := &Face{
		face:   face,
		mem:    mem,
		memLen: memLen,
		cache:  make(map[rune]*glyph),
	}
	runtime.SetFinalizer(f, func(fc *Face) {
		ftMu.Lock()
		C.FT_Done_Face(fc.face)
		if fc.mem != nil {
			C.free(fc.mem)
		}
		ftMu.Unlock()
	})
	return f, nil
}

// Bundled reports whether this face was opened from the embedded fallback font.
func (f *Face) Bundled() bool { return f != nil && f.mem != nil }

// Metrics returns ascent/descent/line-height in pixels.
func (f *Face) Metrics() (ascent, descent, height int) {
	ftMu.Lock()
	m := f.face.size.metrics
	ftMu.Unlock()
	return ceil26_6(int64(m.ascender)), ceil26_6(int64(-m.descender)), ceil26_6(int64(m.height))
}

func (f *Face) Advance(r rune) int {
	g := f.lookup(r)
	if g == nil || !g.ok {
		return 0
	}
	return g.advance.Ceil()
}

func (f *Face) MeasureString(s string) int {
	w := 0
	for _, r := range s {
		w += f.Advance(r)
	}
	return w
}

func (f *Face) lookup(r rune) *glyph {
	ftMu.Lock()
	defer ftMu.Unlock()
	if g, ok := f.cache[r]; ok {
		return g
	}
	g := f.renderLocked(r)
	f.cache[r] = g
	return g
}

func (f *Face) renderLocked(r rune) *glyph {
	idx := C.FT_Get_Char_Index(f.face, C.FT_ULong(r))
	if idx == 0 {
		return &glyph{ok: false}
	}
	if e := C.FT_Load_Glyph(f.face, idx, C.rb_load_flags()); e != 0 {
		return &glyph{ok: false}
	}
	slot := f.face.glyph
	adv := fixed.Int26_6(int32(slot.advance.x))

	bm := slot.bitmap
	w, h := int(bm.width), int(bm.rows)
	left, top := int(slot.bitmap_left), int(slot.bitmap_top)
	if w <= 0 || h <= 0 {
		return &glyph{ok: true, advance: adv}
	}

	mask := image.NewAlpha(image.Rect(0, 0, w, h))
	pitch := int(bm.pitch)
	if pitch < 0 {
		pitch = -pitch
	}
	src := unsafe.Slice((*byte)(unsafe.Pointer(bm.buffer)), pitch*h)
	switch int(bm.pixel_mode) {
	case int(C.FT_PIXEL_MODE_GRAY):
		for y := 0; y < h; y++ {
			copy(mask.Pix[y*w:y*w+w], src[y*pitch:y*pitch+w])
		}
	case int(C.FT_PIXEL_MODE_MONO):
		for y := 0; y < h; y++ {
			row := src[y*pitch:]
			drow := mask.Pix[y*w : y*w+w]
			for x := 0; x < w; x++ {
				if row[x/8]&(0x80>>uint(x%8)) != 0 {
					drow[x] = 0xff
				}
			}
		}
	default:
		for y := 0; y < h; y++ {
			drow := mask.Pix[y*w : y*w+w]
			for x := 0; x < w; x++ {
				if src[y*pitch+x] != 0 {
					drow[x] = 0xff
				}
			}
		}
	}

	return &glyph{
		bounds:  image.Rect(left, -top, left+w, -top+h),
		mask:    mask,
		advance: adv,
		ok:      true,
	}
}

func ceil26_6(v int64) int { return int((v + 63) >> 6) }

// FaceSet bundles a primary face with an optional fallback and bold face.
type FaceSet struct {
	Primary  *Face
	Fallback *Face
	Bold     *Face
	// Icon is the Nerd Font face at 13 px for the six module glyphs. Values
	// stay on Bold at 12 px.
	Icon *Face
	// Large is the same family at 16 px, used for the Wi-Fi disconnect icon,
	// the audio card's device and mute glyphs and the media transport.
	Large *Face
	// Title is Inter semibold at 13 px, the media card's track title. Small is
	// Inter regular at 11 px (album) and Tiny is Inter regular at 10 px (the
	// card's elapsed and total times).
	Title        *Face
	TitleRegular *Face
	Small        *Face
	Tiny         *Face
	// Action is the Nerd Font at 14 px for a card's footer refresh glyph.
	Action *Face
	// EventIcon is the Nerd Font at 12 px for small activity glyphs.
	EventIcon *Face
	// Chevron is the Nerd Font at 18 px for the tray drawer's MDI chevron.
	Chevron *Face
	// Placeholder is the Nerd Font face at 24 px for the media card's
	// missing-cover glyph.
	Placeholder *Face
}

func (s *FaceSet) Lookup(r rune) *glyph {
	if s.Primary != nil {
		if g := s.Primary.lookup(r); g != nil && g.ok {
			return g
		}
	}
	if s.Fallback != nil {
		if g := s.Fallback.lookup(r); g != nil && g.ok {
			return g
		}
	}
	return nil
}

func (s *FaceSet) Metrics() (ascent, descent, height int) {
	return s.Primary.Metrics()
}

// InkExtent returns the vertical ink bounds across sample, relative to the
// baseline. It lets callers centre text by its actual pixels.
func (s *FaceSet) InkExtent(sample string) (minY, maxY int, ok bool) {
	for _, r := range sample {
		g := s.Primary.lookup(r)
		if g == nil || !g.ok || g.mask == nil {
			continue
		}
		if !ok {
			minY, maxY, ok = g.bounds.Min.Y, g.bounds.Max.Y, true
			continue
		}
		if g.bounds.Min.Y < minY {
			minY = g.bounds.Min.Y
		}
		if g.bounds.Max.Y > maxY {
			maxY = g.bounds.Max.Y
		}
	}
	return minY, maxY, ok
}

func (s *FaceSet) LookupBold(r rune) *glyph {
	if s.Bold != nil {
		if g := s.Bold.lookup(r); g != nil && g.ok {
			return g
		}
	}
	return s.Lookup(r)
}

func (s *FaceSet) MeasureString(str string) int {
	return measureString(s.Lookup, str)
}

// InkBounds returns r's ink rectangle relative to the pen origin in the primary
// face order. A blank or absent glyph reports false. It lets a caller centre a
// glyph by its actual pixels instead of its advance, so swapping between two
// glyphs with different bearings never shifts the visible mark.
func (s *FaceSet) InkBounds(r rune) (image.Rectangle, bool) {
	g := s.Lookup(r)
	if g == nil || !g.ok || g.mask == nil {
		return image.Rectangle{}, false
	}
	return g.bounds, true
}

// HasRune reports whether the font set has a real glyph for r, so a caller can
// fall back to text instead of drawing a blank cell.
func (s *FaceSet) HasRune(r rune) bool {
	g := s.Lookup(r)
	return g != nil && g.ok
}

// LookupIcon prefers the 13 px icon face and falls back to the normal
// primary/fallback order when it is unavailable.
func (s *FaceSet) LookupIcon(r rune) *glyph {
	if s.Icon != nil {
		if g := s.Icon.lookup(r); g != nil && g.ok {
			return g
		}
	}
	return s.LookupBold(r)
}

// HasIcon reports whether the icon face can draw r.
func (s *FaceSet) HasIcon(r rune) bool {
	g := s.LookupIcon(r)
	return g != nil && g.ok
}

// InkRight returns r's right ink edge relative to the pen origin in the face
// order DrawString uses. It can exceed the advance when a glyph's ink overhangs
// its advance, as some Nerd Font marks do.
func (s *FaceSet) InkRight(r rune) (int, bool) {
	g := s.Lookup(r)
	if g == nil || !g.ok || g.mask == nil {
		return 0, false
	}
	return g.bounds.Max.X, true
}

// IconBounds returns r's ink rectangle relative to the pen origin in the icon
// face. A blank or absent glyph reports false.
func (s *FaceSet) IconBounds(r rune) (image.Rectangle, bool) {
	g := s.LookupIcon(r)
	if g == nil || !g.ok || g.mask == nil {
		return image.Rectangle{}, false
	}
	return g.bounds, true
}

// HasChevronIcon reports whether the 18 px chevron face can draw r.
func (s *FaceSet) HasChevronIcon(r rune) bool {
	if s.Chevron == nil {
		return false
	}
	g := s.Chevron.lookup(r)
	return g != nil && g.ok
}

// ChevronBounds returns r's ink rectangle in the 18 px chevron face.
func (s *FaceSet) ChevronBounds(r rune) (image.Rectangle, bool) {
	if s.Chevron == nil {
		return image.Rectangle{}, false
	}
	g := s.Chevron.lookup(r)
	if g == nil || !g.ok || g.mask == nil {
		return image.Rectangle{}, false
	}
	return g.bounds, true
}

// MeasureStringBold measures with the semibold 12 px face used for module
// values.
func (s *FaceSet) MeasureStringBold(str string) int {
	return measureString(s.LookupBold, str)
}

func measureString(lookup func(rune) *glyph, str string) int {
	w := 0
	for _, r := range str {
		if g := lookup(r); g != nil {
			w += g.advance.Ceil()
		}
	}
	return w
}
