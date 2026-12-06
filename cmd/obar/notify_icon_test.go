package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestNotifyNamedIconResolvesRealAndMissing(t *testing.T) {
	dataHome := t.TempDir()
	iconDir := filepath.Join(dataHome, "icons", "hicolor", "48x48", "apps")
	if err := os.MkdirAll(iconDir, 0o755); err != nil {
		t.Fatal(err)
	}
	source := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			source.Set(x, y, color.RGBA{R: 0x10, G: 0x20, B: 0x30, A: 0xff})
		}
	}
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, source); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iconDir, "obar-test-icon.png"), buffer.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DATA_HOME", dataHome)

	sprite, ok := notifyNamedIcon("obar-test-icon", 16)
	if !ok || sprite == nil {
		t.Fatalf("notifyNamedIcon(real) = (%v, %v), want (sprite, true)", sprite != nil, ok)
	}
	sprite, ok = notifyNamedIcon("obar-no-such-icon-xyz", 16)
	if ok || sprite != nil {
		t.Fatalf("notifyNamedIcon(missing) = (%v, %v), want (nil, false)", sprite != nil, ok)
	}
}
