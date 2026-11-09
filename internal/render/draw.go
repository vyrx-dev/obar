package render

// Adapted from wlbar (MIT, Copyright (c) 2026 Daniel Vigh).
// See ../wl/LICENSE.wlbar.

import (
	"image"
	"image/color"
)

// Canvas is a view over the raw ARGB8888 shm buffer bytes.
type Canvas struct {
	Pix    []byte
	W, H   int32
	Stride int32
}

// Fill paints the whole canvas with a solid colour.
func (c *Canvas) Fill(col color.RGBA) {
	pix := packARGB(col)
	stride := int(c.Stride)
	width := int(c.W)
	row := make([]byte, width*4)
	for x := 0; x < width; x++ {
		row[x*4+0] = byte(pix)
		row[x*4+1] = byte(pix >> 8)
		row[x*4+2] = byte(pix >> 16)
		row[x*4+3] = byte(pix >> 24)
	}
	for y := 0; y < int(c.H); y++ {
		copy(c.Pix[y*stride:y*stride+width*4], row)
	}
}

// FillRect paints a rectangular region, clipped to the canvas. Opaque colours
// overwrite; translucent ones are alpha-composited over what is there.
func (c *Canvas) FillRect(x, y, w, h int32, col color.RGBA) {
	x0 := clampInt32(x, 0, c.W)
	y0 := clampInt32(y, 0, c.H)
	x1 := clampInt32(x+w, 0, c.W)
	y1 := clampInt32(y+h, 0, c.H)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	stride := int(c.Stride)
	sa := uint32(col.A)
	if sa == 0xff {
		pix := packARGB(col)
		b0 := byte(pix)
		b1 := byte(pix >> 8)
		b2 := byte(pix >> 16)
		b3 := byte(pix >> 24)
		for yy := int(y0); yy < int(y1); yy++ {
			base := yy * stride
			for xx := int(x0); xx < int(x1); xx++ {
				off := base + xx*4
				c.Pix[off+0] = b0
				c.Pix[off+1] = b1
				c.Pix[off+2] = b2
				c.Pix[off+3] = b3
			}
		}
		return
	}
	sb := uint32(col.B) * sa / 255
	sg := uint32(col.G) * sa / 255
	sr := uint32(col.R) * sa / 255
	inv := 255 - sa
	for yy := int(y0); yy < int(y1); yy++ {
		base := yy * stride
		for xx := int(x0); xx < int(x1); xx++ {
			off := base + xx*4
			c.Pix[off+0] = byte(sb + uint32(c.Pix[off+0])*inv/255)
			c.Pix[off+1] = byte(sg + uint32(c.Pix[off+1])*inv/255)
			c.Pix[off+2] = byte(sr + uint32(c.Pix[off+2])*inv/255)
			c.Pix[off+3] = byte(sa + uint32(c.Pix[off+3])*inv/255)
		}
	}
}

// DrawImage alpha-composites a straight-alpha NRGBA image at x, y, clipped to
// the canvas. Tray icons are pre-scaled and already at physical pixel size.
func (c *Canvas) DrawImage(img *image.NRGBA, x, y int32) {
	if img == nil {
		return
	}
	bounds := img.Bounds()
	width, height := int32(bounds.Dx()), int32(bounds.Dy())
	x0 := clampInt32(x, 0, c.W)
	y0 := clampInt32(y, 0, c.H)
	x1 := clampInt32(x+width, 0, c.W)
	y1 := clampInt32(y+height, 0, c.H)
	if x0 >= x1 || y0 >= y1 {
		return
	}
	stride := int(c.Stride)
	srcStride := bounds.Dx() * 4
	for dy := int(y0); dy < int(y1); dy++ {
		srcRow := img.Pix[(dy-int(y))*srcStride:]
		dstRow := c.Pix[dy*stride:]
		for dx := int(x0); dx < int(x1); dx++ {
			src := srcRow[(dx-int(x))*4:]
			alpha := uint32(src[3])
			if alpha == 0 {
				continue
			}
			offset := dx * 4
			inverse := 255 - alpha
			dstRow[offset+0] = byte((uint32(src[2])*alpha + uint32(dstRow[offset+0])*inverse) / 255)
			dstRow[offset+1] = byte((uint32(src[1])*alpha + uint32(dstRow[offset+1])*inverse) / 255)
			dstRow[offset+2] = byte((uint32(src[0])*alpha + uint32(dstRow[offset+2])*inverse) / 255)
			dstRow[offset+3] = byte(alpha + uint32(dstRow[offset+3])*inverse/255)
		}
	}
}

// DrawString rasterises s at the given baseline and returns the final pen X.
func (c *Canvas) DrawString(set *FaceSet, penX, baselineY int32, s string, fg color.RGBA) int32 {
	return c.drawString(set.Lookup, penX, baselineY, s, fg)
}

// DrawStringBold rasterises s with the bold face when one is loaded, falling
// back to the regular face otherwise.
func (c *Canvas) DrawStringBold(set *FaceSet, penX, baselineY int32, s string, fg color.RGBA) int32 {
	return c.drawString(set.LookupBold, penX, baselineY, s, fg)
}

func (c *Canvas) drawString(lookup func(rune) *glyph, penX, baselineY int32, s string, fg color.RGBA) int32 {
	dotX := penX
	for _, r := range s {
		g := lookup(r)
		if g == nil {
			continue
		}
		if g.mask != nil {
			c.blitGlyph(g, dotX, baselineY, fg)
		}
		dotX += int32(g.advance.Ceil())
	}
	return dotX
}

func (c *Canvas) blitGlyph(g *glyph, penX, baselineY int32, fg color.RGBA) {
	dstX0 := penX + int32(g.bounds.Min.X)
	dstY0 := baselineY + int32(g.bounds.Min.Y)
	dstX1 := penX + int32(g.bounds.Max.X)
	dstY1 := baselineY + int32(g.bounds.Max.Y)

	srcOriginX := int32(g.maskOff.X)
	srcOriginY := int32(g.maskOff.Y)

	cx0 := clampInt32(dstX0, 0, c.W)
	cy0 := clampInt32(dstY0, 0, c.H)
	cx1 := clampInt32(dstX1, 0, c.W)
	cy1 := clampInt32(dstY1, 0, c.H)
	if cx0 >= cx1 || cy0 >= cy1 {
		return
	}
	sx0 := srcOriginX + (cx0 - dstX0)
	sy0 := srcOriginY + (cy0 - dstY0)

	mask := g.mask
	mStride := mask.Stride

	fgR := uint32(fg.R)
	fgG := uint32(fg.G)
	fgB := uint32(fg.B)
	fgA := uint32(fg.A)

	stride := int(c.Stride)
	for dy := cy0; dy < cy1; dy++ {
		sy := sy0 + (dy - cy0)
		mRow := mask.Pix[(int(sy)-mask.Rect.Min.Y)*mStride:]
		dRow := c.Pix[int(dy)*stride:]
		for dx := cx0; dx < cx1; dx++ {
			sx := sx0 + (dx - cx0)
			cov := uint32(mRow[int(sx)-mask.Rect.Min.X])
			if cov == 0 {
				continue
			}
			off := int(dx) * 4
			sa := fgA * cov / 255
			invA := 255 - sa
			// Combine the two terms before dividing: flooring each separately
			// loses the carry and turns 0.4 x #d0d0d0 over #121212 into #5d5d5d
			// instead of the #5e5e5e the reference bar shows.
			dRow[off+0] = byte((fgB*sa + uint32(dRow[off+0])*invA) / 255)
			dRow[off+1] = byte((fgG*sa + uint32(dRow[off+1])*invA) / 255)
			dRow[off+2] = byte((fgR*sa + uint32(dRow[off+2])*invA) / 255)
			dRow[off+3] = byte(sa + uint32(dRow[off+3])*invA/255)
		}
	}
}

func packARGB(c color.RGBA) uint32 {
	a := uint32(c.A)
	r := uint32(c.R) * a / 255
	g := uint32(c.G) * a / 255
	b := uint32(c.B) * a / 255
	return a<<24 | r<<16 | g<<8 | b
}

func clampInt32(v, lo, hi int32) int32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
