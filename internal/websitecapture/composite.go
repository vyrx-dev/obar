//go:build websitecapture

package websitecapture

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

const (
	// CaptureScale is the physical scale of every documentation capture. The
	// exported PNG is exactly twice the logical CSS dimensions.
	CaptureScale int32 = 2
	// SourceRevision pins the renderer source revision for this capture batch
	// to the implementation baseline.
	SourceRevision = "98a9df3a9c1b1d580e226fd05853d8b9a0b5f64c"
	// FixedNow is the single deterministic session time used by every capture.
	FixedNow = "2026-12-21T10:24:00Z"
)

// SessionTime returns the fixed deterministic capture session time.
func SessionTime() time.Time {
	parsed, err := time.Parse(time.RFC3339, FixedNow)
	if err != nil {
		panic(err)
	}
	return parsed
}

// Scene is the procedural desktop master at one capture scale.
type Scene struct {
	Scale     int32
	Wallpaper *image.NRGBA
}

// NewScene prepares the shared 1440x900 logical desktop master at scale.
func NewScene(scale int32) *Scene {
	if scale < 1 {
		scale = 1
	}
	return &Scene{Scale: scale, Wallpaper: RenderBackdrop(scale)}
}

// Crop returns an opaque top-edge crop of the master at logical x origin and
// logical width/height. The source y coordinate is always 0 so every capture
// shares the same upper-third depth.
func (s *Scene) Crop(x, width, height int32) *image.NRGBA {
	return s.CropAt(x, 0, width, height)
}

// CropAt returns an opaque crop at logical source coordinates.
func (s *Scene) CropAt(x, y, width, height int32) *image.NRGBA {
	scale := s.Scale
	if scale < 1 {
		scale = 1
	}
	px := int(x * scale)
	py := int(y * scale)
	pw := int(width * scale)
	ph := int(height * scale)
	if px < 0 || py < 0 || px+pw > s.Wallpaper.Bounds().Dx() || py+ph > s.Wallpaper.Bounds().Dy() {
		panic(fmt.Sprintf("websitecapture: crop (%d,%d %dx%d) outside %dx%d master",
			x, y, width, height, MasterLogicalWidth, MasterLogicalHeight))
	}
	dst := image.NewNRGBA(image.Rect(0, 0, pw, ph))
	for row := 0; row < ph; row++ {
		srcStart := (py+row)*s.Wallpaper.Stride + px*4
		dstStart := row * dst.Stride
		copy(dst.Pix[dstStart:dstStart+pw*4], s.Wallpaper.Pix[srcStart:srcStart+pw*4])
	}
	return dst
}

// Surface is one offscreen native ARGB8888 buffer drawn with the production
// renderer. Pix is premultiplied BGRA as render.Canvas expects.
type Surface struct {
	Pix                         []byte
	Width, Height               int32 // physical pixels
	LogicalWidth, LogicalHeight int32
	Scale                       int32
}

// NewSurface allocates a transparent native surface at logical size and scale.
func NewSurface(logicalWidth, logicalHeight, scale int32) *Surface {
	if scale < 1 {
		scale = 1
	}
	physW := logicalWidth * scale
	physH := logicalHeight * scale
	return &Surface{
		Pix:           make([]byte, int(physW)*int(physH)*4),
		Width:         physW,
		Height:        physH,
		LogicalWidth:  logicalWidth,
		LogicalHeight: logicalHeight,
		Scale:         scale,
	}
}

// Stride returns the physical row stride in bytes.
func (s *Surface) Stride() int32 { return s.Width * 4 }

// Composite blends the premultiplied surface onto dst at logical x,y. dst is
// opaque wallpaper; native alpha therefore blends against the backdrop without
// blurring or altering any foreground glyph, icon or stroke.
func (s *Surface) Composite(dst *image.NRGBA, x, y int32) {
	scale := s.Scale
	if scale < 1 {
		scale = 1
	}
	offsetX := int(x * scale)
	offsetY := int(y * scale)
	dstW, dstH := dst.Bounds().Dx(), dst.Bounds().Dy()
	for row := int32(0); row < s.Height; row++ {
		dy := offsetY + int(row)
		if dy < 0 || dy >= dstH {
			continue
		}
		srcRow := int(row) * int(s.Width*4)
		dstRow := dy * dst.Stride
		for col := int32(0); col < s.Width; col++ {
			dx := offsetX + int(col)
			if dx < 0 || dx >= dstW {
				continue
			}
			so := srcRow + int(col)*4
			a := uint32(s.Pix[so+3])
			if a == 0 {
				continue
			}
			do := dstRow + dx*4
			inv := 255 - a
			if a == 255 {
				dst.Pix[do+0] = s.Pix[so+2]
				dst.Pix[do+1] = s.Pix[so+1]
				dst.Pix[do+2] = s.Pix[so+0]
				dst.Pix[do+3] = 0xff
				continue
			}
			// Native buffers hold premultiplied channels; dst is opaque, so
			// source-over is simply src_premul + dst * (1 - src_alpha).
			dst.Pix[do+0] = uint8(minInt(int(uint32(s.Pix[so+2])+(uint32(dst.Pix[do+0])*inv+127)/255), 255))
			dst.Pix[do+1] = uint8(minInt(int(uint32(s.Pix[so+1])+(uint32(dst.Pix[do+1])*inv+127)/255), 255))
			dst.Pix[do+2] = uint8(minInt(int(uint32(s.Pix[so+0])+(uint32(dst.Pix[do+2])*inv+127)/255), 255))
			dst.Pix[do+3] = 0xff
		}
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// verifyCaptureFonts confirms the actual Inter and CaskaydiaCove Nerd Font
// files resolve before any capture surface is allocated, so a missing or
// substituted face fails the batch instead of silently changing glyph metrics.
func verifyCaptureFonts() error {
	checks := []struct {
		pattern string
		token   string
	}{
		{theme.WorkspaceFontPattern, "inter"},
		{theme.ModuleFontPattern, "inter"},
		{theme.NerdFontPattern, "caskaydiacove"},
	}
	for _, check := range checks {
		path, _, err := render.ResolveFacePath(check.pattern, 0)
		if err != nil {
			return fmt.Errorf("websitecapture: resolve %q: %w", check.pattern, err)
		}
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("websitecapture: stat font %s: %w", path, err)
		}
		if info.IsDir() {
			return fmt.Errorf("websitecapture: font %q resolved to directory %s", check.pattern, path)
		}
		if !strings.Contains(strings.ToLower(filepath.Base(path)), check.token) {
			return fmt.Errorf("websitecapture: font %q resolved to %s, want a %s font file", check.pattern, path, check.token)
		}
	}
	return nil
}

// LoadFaces loads every text and icon face the production renderers expect at
// the capture scale.
func LoadFaces(scale int32) (*render.FaceSet, error) {
	if err := verifyCaptureFonts(); err != nil {
		return nil, err
	}
	if scale < 1 {
		scale = 1
	}
	s := float64(scale)
	load := func(pattern string, size float64) (*render.Face, error) {
		return render.LoadFace(pattern, size)
	}
	faces := &render.FaceSet{}
	var err error
	if faces.Primary, err = load(theme.WorkspaceFontPattern, float64(theme.FontSize)*s); err != nil {
		return nil, err
	}
	if faces.Bold, err = load(theme.ModuleFontPattern, float64(theme.FontSize)*s); err != nil {
		return nil, err
	}
	if faces.Fallback, err = load(theme.NerdFontPattern, float64(theme.FontSize)*s); err != nil {
		return nil, err
	}
	if faces.Large, err = load(theme.NerdFontPattern, 16*s); err != nil {
		return nil, err
	}
	if faces.Icon, err = load(theme.NerdFontPattern, float64(theme.ModuleIconSize)*s); err != nil {
		return nil, err
	}
	if faces.Title, err = load(theme.ModuleFontPattern, 13*s); err != nil {
		return nil, err
	}
	if faces.TitleRegular, err = load(theme.WorkspaceFontPattern, 13*s); err != nil {
		return nil, err
	}
	if faces.Small, err = load(theme.WorkspaceFontPattern, 11*s); err != nil {
		return nil, err
	}
	if faces.SmallBold, err = load(theme.ModuleFontPattern, 11*s); err != nil {
		return nil, err
	}
	if faces.Tiny, err = load(theme.WorkspaceFontPattern, 10*s); err != nil {
		return nil, err
	}
	if faces.Action, err = load(theme.NerdFontPattern, 14*s); err != nil {
		return nil, err
	}
	if faces.EventIcon, err = load(theme.NerdFontPattern, 12*s); err != nil {
		return nil, err
	}
	if faces.Chevron, err = load(theme.NerdFontPattern, float64(theme.TrayChevronSize)*s); err != nil {
		return nil, err
	}
	if faces.Placeholder, err = load(theme.NerdFontPattern, 24*s); err != nil {
		return nil, err
	}
	return faces, nil
}

// Anchor is one normalized annotation point on a capture.
type Anchor struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

// ManifestImage describes one committed screenshot.
type ManifestImage struct {
	File             string   `json:"file"`
	LogicalWidth     int      `json:"logical_width"`
	LogicalHeight    int      `json:"logical_height"`
	PhysicalWidth    int      `json:"physical_width"`
	PhysicalHeight   int      `json:"physical_height"`
	CaptureScale     int      `json:"capture_scale"`
	Fixture          string   `json:"fixture"`
	CropOrigin       [2]int   `json:"crop_origin"`
	Annotations      []Anchor `json:"annotations"`
	SourceRevision   string   `json:"source_revision"`
	WallpaperVersion string   `json:"wallpaper_version"`
	SHA256           string   `json:"sha256"`
}

// Manifest is the sorted capture manifest written to manifest.json.
type Manifest struct {
	WallpaperVersion string          `json:"wallpaper_version"`
	SourceRevision   string          `json:"source_revision"`
	CaptureScale     int             `json:"capture_scale"`
	Images           []ManifestImage `json:"images"`
}

// WritePNG encodes img as a deterministic lossless PNG at path.
func WritePNG(path string, img image.Image) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	encodeErr := png.Encode(file, img)
	closeErr := file.Close()
	if encodeErr != nil {
		return encodeErr
	}
	return closeErr
}

// FileSHA256 returns the lowercase hex SHA-256 of the file at path.
func FileSHA256(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// WriteManifest sorts images by filename and writes deterministic JSON.
func WriteManifest(path string, manifest Manifest) error {
	sort.Slice(manifest.Images, func(i, j int) bool {
		return manifest.Images[i].File < manifest.Images[j].File
	})
	for i := range manifest.Images {
		if manifest.Images[i].Annotations == nil {
			manifest.Images[i].Annotations = []Anchor{}
		}
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
