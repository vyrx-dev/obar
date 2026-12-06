// Package svgicon rasterises untrusted SVG and bitmap marks into square NRGBA
// sprites. The tray loads foreign application icons through it, and the AI card
// uses it for the embedded Antigravity provider mark.
package svgicon

import (
	"bytes"
	"image"

	xdraw "golang.org/x/image/draw"

	"github.com/srwiley/oksvg"
	"github.com/srwiley/rasterx"
)

// Fit scales src into a size x size transparent square, preserving its aspect
// ratio and centring it. It never mutates src.
func Fit(src image.Image, size int) *image.NRGBA {
	if src == nil || size <= 0 {
		return nil
	}
	bounds := src.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return nil
	}
	scale := float64(size) / float64(bounds.Dx())
	if vertical := float64(size) / float64(bounds.Dy()); vertical < scale {
		scale = vertical
	}
	width := int(float64(bounds.Dx()) * scale)
	height := int(float64(bounds.Dy()) * scale)
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	offsetX := (size - width) / 2
	offsetY := (size - height) / 2
	target := image.Rect(offsetX, offsetY, offsetX+width, offsetY+height)
	xdraw.CatmullRom.Scale(dst, target, src, bounds, xdraw.Over, nil)
	return dst
}

// Rasterize draws the icon at four times its final size and lets Fit shrink it,
// which keeps small bar icons legible. Icons are untrusted input from other
// applications, so a parser panic becomes a nil placeholder instead of taking
// the bar down.
func Rasterize(data []byte, size int) (result *image.NRGBA) {
	defer func() {
		if recover() != nil {
			result = nil
		}
	}()
	if size <= 0 {
		return nil
	}
	target := size * 4
	if target < 48 {
		target = 48
	}
	icon, err := oksvg.ReadIconStream(bytes.NewReader(data), oksvg.IgnoreErrorMode)
	if err != nil || icon == nil {
		return nil
	}
	icon.SetTarget(0, 0, float64(target), float64(target))
	img := image.NewRGBA(image.Rect(0, 0, target, target))
	scanner := rasterx.NewScannerGV(target, target, img, img.Bounds())
	raster := rasterx.NewDasher(target, target, scanner)
	icon.Draw(raster, 1.0)
	return Fit(img, size)
}
