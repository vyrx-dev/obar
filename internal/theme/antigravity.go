package theme

import (
	_ "embed"
	"image"
	"sync"

	"github.com/vyrx-dev/obar/internal/svgicon"
)

// antigravityMarkSVG is the official Antigravity IDE flat mark (112x112, one
// cubic path), recoloured from #202124 to the card foreground #e0e2e8. Source:
// antigravity-ide/resources/app/out/media/jetski-logo-black.svg. The mark is
// Copyright Google LLC, used only to identify the provider, and is not covered
// by Obar's MIT licence; see NOTICE.
//
//go:embed antigravity_mark.svg
var antigravityMarkSVG []byte

var antigravityMarks sync.Map // map[int]*image.NRGBA

// AntigravityMark returns the cached, square Antigravity provider mark at the
// requested physical pixel size, or nil when rasterisation fails. Rasterising
// happens once per size; every later card paint reuses the image.
func AntigravityMark(size int) *image.NRGBA {
	if size <= 0 {
		return nil
	}
	if cached, ok := antigravityMarks.Load(size); ok {
		return cached.(*image.NRGBA)
	}
	mark := svgicon.Rasterize(antigravityMarkSVG, size)
	if mark == nil {
		return nil
	}
	actual, _ := antigravityMarks.LoadOrStore(size, mark)
	return actual.(*image.NRGBA)
}
