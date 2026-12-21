package wallpaper

import (
	"errors"
	"image"
	_ "image/gif"
	_ "image/png"
	"os"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
)

var (
	errBadSize                = errors.New("wallpaper: thumbnail size must be positive")
	ErrPreviewToolUnavailable = errors.New("wallpaper: preview tool unavailable")
	ErrSourceTooLarge         = errors.New("wallpaper: source over the in-process fallback cap")
	ErrCacheUnavailable       = errors.New("wallpaper: disk cache unavailable")
)

// Thumbnail decodes path, centre-crops it to 16:9 and scales it to width by
// height logical pixels.
func Thumbnail(path string, width, height int) (*image.RGBA, error) {
	if width <= 0 || height <= 0 {
		return nil, errBadSize
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	config, _, err := image.DecodeConfig(file)
	if err != nil {
		file.Close()
		return nil, err
	}
	if int64(config.Width)*int64(config.Height) > MaxSourcePixels {
		file.Close()
		return nil, errors.New("wallpaper: image over the size cap")
	}
	if _, err := file.Seek(0, 0); err != nil {
		file.Close()
		return nil, err
	}
	source, _, err := image.Decode(file)
	file.Close()
	if err != nil {
		return nil, err
	}

	crop := centreCrop(source.Bounds())
	target := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.ApproxBiLinear.Scale(target, target.Bounds(), source, crop, draw.Src, nil)
	return target, nil
}

// ResizePreview scales one canonical RGBA preview into an in-memory physical
// size view without touching the disk cache key.
func ResizePreview(source *image.RGBA, width, height int) *image.RGBA {
	if source == nil {
		return nil
	}
	if width <= 0 || height <= 0 {
		return nil
	}
	bounds := source.Bounds()
	target := image.NewRGBA(image.Rect(0, 0, width, height))
	if bounds.Dx() == width && bounds.Dy() == height {
		for y := 0; y < height; y++ {
			copy(target.Pix[y*target.Stride:y*target.Stride+width*4],
				source.Pix[(bounds.Min.Y+y)*source.Stride+bounds.Min.X*4:])
		}
		return target
	}
	draw.ApproxBiLinear.Scale(target, target.Bounds(), source, bounds, draw.Src, nil)
	return target
}

func centreCrop(bounds image.Rectangle) image.Rectangle {
	width, height := bounds.Dx(), bounds.Dy()
	cropWidth, cropHeight := width, height
	if width*9 >= height*16 {
		cropWidth = height * 16 / 9
	} else {
		cropHeight = width * 9 / 16
	}
	if cropWidth < 1 {
		cropWidth = 1
	}
	if cropHeight < 1 {
		cropHeight = 1
	}
	left := bounds.Min.X + (width-cropWidth)/2
	top := bounds.Min.Y + (height-cropHeight)/2
	return image.Rect(left, top, left+cropWidth, top+cropHeight)
}
