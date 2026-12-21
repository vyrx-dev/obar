//go:build websitecapture

package websitecapture

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestBackdropSceneAndCropContract(t *testing.T) {
	scene := NewScene(1)
	if got := scene.Wallpaper.Bounds().Dx(); got != int(MasterLogicalWidth) {
		t.Fatalf("backdrop width = %d, want %d", got, MasterLogicalWidth)
	}
	if got := scene.Wallpaper.Bounds().Dy(); got != int(MasterLogicalHeight) {
		t.Fatalf("backdrop height = %d, want %d", got, MasterLogicalHeight)
	}
	// Every wallpaper pixel is opaque and dimmed.
	img := scene.Wallpaper
	for i := 3; i < len(img.Pix); i += 4 {
		if img.Pix[i] != 0xff {
			t.Fatalf("wallpaper pixel alpha = %d, want opaque", img.Pix[i])
		}
	}
	crop := scene.Crop(120, 288, 120)
	if crop.Bounds().Dx() != 288 || crop.Bounds().Dy() != 120 {
		t.Fatalf("crop bounds = %v, want 288x120", crop.Bounds())
	}
	// Two crops at the same fixed origin are byte-identical and preserve y=0.
	if !bytes.Equal(crop.Pix, scene.Crop(120, 288, 120).Pix) {
		t.Fatal("identical crops are not byte-identical")
	}
	// The top edge is preserved: the crop's first row matches the master.
	for x := 0; x < 288; x++ {
		for c := 0; c < 4; c++ {
			if crop.Pix[x*4+c] != img.Pix[(x+120)*4+c] {
				t.Fatalf("crop top row differs from master at x=%d", x)
			}
		}
	}
}

func TestBackdropIsDeterministicAtCaptureScale(t *testing.T) {
	a := renderBackdropUncached(1)
	b := renderBackdropUncached(1)
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatal("backdrop rendering is not deterministic")
	}
}

func TestSurfaceCompositeAndManifest(t *testing.T) {
	scene := NewScene(1)
	base := scene.Crop(0, 8, 8)
	before := append([]byte(nil), base.Pix...)
	surface := NewSurface(4, 2, 1)
	// Opaque red pixel and a 50% white pixel using premultiplied BGRA bytes.
	surface.Pix[0], surface.Pix[1], surface.Pix[2], surface.Pix[3] = 0, 0, 255, 255
	surface.Pix[4], surface.Pix[5], surface.Pix[6], surface.Pix[7] = 128, 128, 128, 128
	surface.Composite(base, 1, 2)
	if bytes.Equal(base.Pix, before) {
		t.Fatal("composite did not touch the target")
	}
	red := base.Pix[2*base.Stride+1*4:]
	if red[0] != 255 || red[1] != 0 || red[2] != 0 || red[3] != 255 {
		t.Fatalf("opaque composite = %v, want red", red[:4])
	}
	blend := base.Pix[2*base.Stride+2*4:]
	if blend[0] < 120 || blend[1] < 120 || blend[2] < 120 {
		t.Fatalf("translucent composite = %v, want lifted channels", blend[:4])
	}

	dir := t.TempDir()
	pngPath := filepath.Join(dir, "shot.png")
	if err := WritePNG(pngPath, base); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	sum, err := FileSHA256(pngPath)
	if err != nil || len(sum) != 64 {
		t.Fatalf("FileSHA256 = %q, %v", sum, err)
	}
	manifest := Manifest{
		WallpaperVersion: WallpaperVersion,
		SourceRevision:   SourceRevision,
		CaptureScale:     int(CaptureScale),
		Images: []ManifestImage{
			{File: "z.png", LogicalWidth: 8, LogicalHeight: 8, PhysicalWidth: 16, PhysicalHeight: 16,
				CaptureScale: 2, Fixture: "z", CropOrigin: [2]int{0, 0}, Annotations: []Anchor{{ID: "a", Label: "A", X: 0.5, Y: 0.5}},
				SourceRevision: SourceRevision, WallpaperVersion: WallpaperVersion, SHA256: sum},
			{File: "a.png", SourceRevision: SourceRevision, WallpaperVersion: WallpaperVersion, SHA256: sum},
		},
	}
	manifestPath := filepath.Join(dir, "manifest.json")
	if err := WriteManifest(manifestPath, manifest); err != nil {
		t.Fatalf("WriteManifest: %v", err)
	}
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var decoded Manifest
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if len(decoded.Images) != 2 || decoded.Images[0].File != "a.png" || decoded.Images[1].File != "z.png" {
		t.Fatalf("manifest order = %+v, want sorted a.png then z.png", decoded.Images)
	}
	if decoded.Images[0].Annotations == nil {
		t.Fatal("empty annotations should serialize as []")
	}
}
