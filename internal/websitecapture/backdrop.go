//go:build websitecapture

// Package websitecapture renders the deterministic desktop backdrops and
// composites native offscreen surfaces for the website documentation captures.
// It is excluded from production builds behind the websitecapture tag.
package websitecapture

import (
	"image"
	"math"
	"sync"
)

const (
	// WallpaperVersion identifies the procedural scene and its framing rules.
	WallpaperVersion = "alpine-dusk-v1"
	// MasterLogicalWidth and MasterLogicalHeight define the 1440x900 logical
	// desktop master rendered at the capture scale.
	MasterLogicalWidth  int32 = 1440
	MasterLogicalHeight int32 = 900
	// BlurSigmaLogical is the separable Gaussian sigma applied to the wallpaper
	// only, in logical pixels.
	BlurSigmaLogical = 2.5
	// DimOverlayAlpha is the 12% black overlay applied to the wallpaper only.
	DimOverlayAlpha = 0.12
	// WallpaperSeed seeds the small deterministic ridge variations.
	WallpaperSeed = uint32(0x0b4a2d1f)
)

var (
	backdropMu    sync.Mutex
	backdropCache = map[int32]*image.NRGBA{}
)

// RenderBackdrop builds the original procedural alpine dusk scene at scale.
// The returned opaque NRGBA image has physical dimensions
// MasterLogicalWidth*scale by MasterLogicalHeight*scale.
func RenderBackdrop(scale int32) *image.NRGBA {
	if scale < 1 {
		scale = 1
	}
	backdropMu.Lock()
	if cached := backdropCache[scale]; cached != nil {
		backdropMu.Unlock()
		return cached
	}
	backdropMu.Unlock()

	img := renderBackdropUncached(scale)

	backdropMu.Lock()
	backdropCache[scale] = img
	backdropMu.Unlock()
	return img
}

func renderBackdropUncached(scale int32) *image.NRGBA {
	w := int(MasterLogicalWidth * scale)
	h := int(MasterLogicalHeight * scale)

	// Work in float RGB planes so the separable Gaussian is exact and the
	// result is independent of byte clamping order.
	r := make([]float64, w*h)
	g := make([]float64, w*h)
	b := make([]float64, w*h)

	skyTop := [3]float64{0x52, 0x77, 0x79}
	skyBottom := [3]float64{0xA0, 0xB5, 0xA3}
	sunColour := [3]float64{0xE8, 0xDF, 0xC2}
	distant := [3]float64{0x82, 0x9E, 0x91}
	middle := [3]float64{0x54, 0x7B, 0x73}
	foreground := [3]float64{0x29, 0x4E, 0x4B}

	// Fixed ridge control points across the logical width, expressed as a
	// fraction of the master height. The distant ridge and sun sit inside the
	// upper third so shallow top-edge crops still carry depth.
	distantPoints := []float64{0.214, 0.226, 0.238, 0.228, 0.220, 0.236, 0.252, 0.242, 0.226, 0.210, 0.226, 0.244, 0.252, 0.238, 0.226}
	middlePoints := []float64{0.318, 0.336, 0.352, 0.338, 0.322, 0.340, 0.358, 0.344, 0.326, 0.314, 0.332, 0.350, 0.364, 0.348, 0.330}
	foregroundPoints := []float64{0.468, 0.492, 0.474, 0.508, 0.482, 0.520, 0.498, 0.532, 0.510, 0.486, 0.524, 0.500, 0.534, 0.510, 0.488}

	distantRow := make([]float64, w)
	middleRow := make([]float64, w)
	foregroundRow := make([]float64, w)
	for x := 0; x < w; x++ {
		u := (float64(x) + 0.5) / float64(w)
		distantRow[x] = ridgeHeight(distantPoints, u, 1)
		middleRow[x] = ridgeHeight(middlePoints, u, 2)
		foregroundRow[x] = ridgeHeight(foregroundPoints, u, 3)
	}

	sunX := 0.32 * float64(w)
	sunY := 0.168 * float64(h)
	sunRadius := 0.060 * float64(h)
	glowRadius := 0.30 * float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		skyT := smoothstep(0.0, 0.62, v)
		sky := [3]float64{
			skyTop[0] + (skyBottom[0]-skyTop[0])*skyT,
			skyTop[1] + (skyBottom[1]-skyTop[1])*skyT,
			skyTop[2] + (skyBottom[2]-skyTop[2])*skyT,
		}

		row := y * w
		for x := 0; x < w; x++ {
			colour := sky

			// Soft ivory sun with a restrained halo in the upper third.
			dx := float64(x) + 0.5 - sunX
			dy := float64(y) + 0.5 - sunY
			dist := math.Hypot(dx, dy)
			if dist < glowRadius {
				t := 1 - dist/glowRadius
				glow := t * t * t * 0.20
				blend(&colour, sunColour, glow)
			}
			discCoverage := clamp01((sunRadius-dist)/1.5 + 0.5)
			if discCoverage > 0 {
				blend(&colour, sunColour, discCoverage)
			}

			// Distant ridge, then middle ridge, then foreground.
			distCoverage := clamp01((v-distantRow[x])*float64(h)/1.5 + 0.5)
			if distCoverage > 0 {
				blend(&colour, distant, distCoverage)
			}
			midCoverage := clamp01((v-middleRow[x])*float64(h)/1.5 + 0.5)
			if midCoverage > 0 {
				blend(&colour, middle, midCoverage)
			}
			foreCoverage := clamp01((v-foregroundRow[x])*float64(h)/1.5 + 0.5)
			if foreCoverage > 0 {
				blend(&colour, foreground, foreCoverage)
				// A quiet vertical lift keeps the large foreground plane from
				// reading as a flat cutout.
				shade := 1.0 - 0.05*smoothstep(foregroundRow[x], 1.0, v)
				colour[0] *= shade
				colour[1] *= shade
				colour[2] *= shade
			}

			i := row + x
			r[i], g[i], b[i] = colour[0], colour[1], colour[2]
		}
	}

	// Separable Gaussian blur with sigma 2.5 logical pixels, applied to the
	// wallpaper only before native surfaces are composited over it.
	sigma := BlurSigmaLogical * float64(scale)
	gaussianBlurPlanes(r, g, b, w, h, sigma)

	// Apply the 12% black overlay to the wallpaper only.
	dim := 1 - DimOverlayAlpha
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		off := i * 4
		img.Pix[off+0] = clampByte(r[i] * dim)
		img.Pix[off+1] = clampByte(g[i] * dim)
		img.Pix[off+2] = clampByte(b[i] * dim)
		img.Pix[off+3] = 0xff
	}
	return img
}

// ridgeHeight returns one fixed ridge line at horizontal fraction u with a
// small deterministic variation seeded by WallpaperSeed.
func ridgeHeight(points []float64, u float64, layer int) float64 {
	scaled := u * float64(len(points)-1)
	index := int(math.Floor(scaled))
	if index >= len(points)-1 {
		index = len(points) - 2
	}
	if index < 0 {
		index = 0
	}
	t := scaled - float64(index)
	// Cosine interpolation between adjacent control points.
	smooth := 0.5 - 0.5*math.Cos(t*math.Pi)
	height := points[index] + (points[index+1]-points[index])*smooth
	// Two small deterministic harmonics give the ridge a hand-drawn rhythm
	// without introducing texture noise.
	phase := float64(uint32(layer)*2654435761%1000) / 1000 * math.Pi * 2
	height += 0.0045 * math.Sin(u*math.Pi*2*3.1+phase)
	height += 0.0025 * math.Sin(u*math.Pi*2*7.3+phase*1.7)
	// Seed a tiny fixed shift so the scene is stable across runs and platforms.
	shift := float64((WallpaperSeed>>uint(layer*5))&0xff)/255 - 0.5
	height += shift * 0.002
	return height
}

func gaussianBlurPlanes(r, g, b []float64, w, h int, sigma float64) {
	if sigma <= 0 {
		return
	}
	radius := int(math.Ceil(sigma * 3))
	kernel := make([]float64, radius*2+1)
	total := 0.0
	for i := -radius; i <= radius; i++ {
		value := math.Exp(-float64(i*i) / (2 * sigma * sigma))
		kernel[i+radius] = value
		total += value
	}
	for i := range kernel {
		kernel[i] /= total
	}

	scratchR := make([]float64, len(r))
	scratchG := make([]float64, len(g))
	scratchB := make([]float64, len(b))

	// Horizontal pass.
	for y := 0; y < h; y++ {
		row := y * w
		for x := 0; x < w; x++ {
			var sr, sg, sb float64
			for k := -radius; k <= radius; k++ {
				sx := x + k
				if sx < 0 {
					sx = 0
				} else if sx >= w {
					sx = w - 1
				}
				weight := kernel[k+radius]
				idx := row + sx
				sr += r[idx] * weight
				sg += g[idx] * weight
				sb += b[idx] * weight
			}
			idx := row + x
			scratchR[idx], scratchG[idx], scratchB[idx] = sr, sg, sb
		}
	}

	// Vertical pass.
	for y := 0; y < h; y++ {
		row := y * w
		for x := 0; x < w; x++ {
			var sr, sg, sb float64
			for k := -radius; k <= radius; k++ {
				sy := y + k
				if sy < 0 {
					sy = 0
				} else if sy >= h {
					sy = h - 1
				}
				weight := kernel[k+radius]
				idx := sy*w + x
				sr += scratchR[idx] * weight
				sg += scratchG[idx] * weight
				sb += scratchB[idx] * weight
			}
			idx := row + x
			r[idx], g[idx], b[idx] = sr, sg, sb
		}
	}
}

func smoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		return 0
	}
	t := clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func blend(dst *[3]float64, src [3]float64, amount float64) {
	amount = clamp01(amount)
	for i := range dst {
		dst[i] += (src[i] - dst[i]) * amount
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}
