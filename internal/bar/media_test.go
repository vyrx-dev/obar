package bar

import (
	"os"
	"testing"

	"github.com/vyrx-dev/obar/internal/modules"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/theme"
)

func TestCompactMediaBoxWidthAndDragGate(t *testing.T) {
	faces := barTestFaces(t)
	const full = "kensuke ushio • in the pool"
	const title = "in the pool"

	canvas := &render.Canvas{
		Pix:    make([]byte, 1920*theme.BarHeight*4),
		W:      1920,
		H:      theme.BarHeight,
		Stride: 1920 * 4,
	}
	b := &Bar{scale: 1, faces: faces}
	d := &moduleDraw{
		bar:    b,
		canvas: canvas,
		scale:  1,
		state: moduleSnapshot{
			mediaVisible: true,
			mediaText:    full,
			mediaTitle:   title,
			mediaCompact: true,
		},
		measureCanvas: render.Canvas{H: theme.BarHeight},
	}
	b.drawCenterSection(d, []ModuleID{ModuleMedia}, 0, 1920)

	left, right := unpackBox(b.box(ModuleMedia).Load())
	if right <= left {
		t.Fatalf("compact media box is empty: %d..%d", left, right)
	}
	// The box adds the shared 6 px left and 8 px right padding to the ink.
	// Compact mode is the headphones alone, so the box is just the icon ink.
	label := modules.MediaLabel(faces, canvas.W, 0, 1920, 1, full, title, true)
	wantWidth := modules.MediaTextWidth(faces, 1, label) + 6 + 8
	if width := right - left; width != wantWidth {
		t.Fatalf("compact media box width = %d, want %d", width, wantWidth)
	}

	middle := (left + right) / 2
	if !b.MediaContains(left, 10) || !b.MediaContains(right-1, 27) {
		t.Fatal("compact media box does not cover its own span")
	}
	if b.MediaContains(left-1, 10) || b.MediaContains(right, 10) || b.MediaContains(middle, 28) {
		t.Fatal("compact media box covers a point outside it")
	}
	if b.DragAllowed(middle, 10) {
		t.Fatal("a press on the compact media label would start a bar drag")
	}
}

func TestMediaBoxWidthIncludesTheHeadphonesAndTitle(t *testing.T) {
	faces := barTestFaces(t)
	const full = "kensuke ushio • in the pool"
	const title = "in the pool"

	canvas := &render.Canvas{
		Pix:    make([]byte, 1920*theme.BarHeight*4),
		W:      1920,
		H:      theme.BarHeight,
		Stride: 1920 * 4,
	}
	b := &Bar{scale: 1, faces: faces}
	d := &moduleDraw{
		bar:    b,
		canvas: canvas,
		scale:  1,
		state: moduleSnapshot{
			mediaVisible: true,
			mediaText:    full,
			mediaTitle:   title,
			mediaCompact: false,
		},
		measureCanvas: render.Canvas{H: theme.BarHeight},
	}
	b.drawCenterSection(d, []ModuleID{ModuleMedia}, 0, 1920)

	left, right := unpackBox(b.box(ModuleMedia).Load())
	if right <= left {
		t.Fatalf("normal media box is empty: %d..%d", left, right)
	}
	label := modules.MediaLabel(faces, canvas.W, 0, 1920, 1, full, title, false)
	wantWidth := modules.MediaTextWidth(faces, 1, label) + 6 + 8
	if width := right - left; width != wantWidth {
		t.Fatalf("normal media box width = %d, want %d", width, wantWidth)
	}
}

func TestCenterMediaLeavesRoomForItsSiblings(t *testing.T) {
	faces := barTestFaces(t)
	const full = "a very long title that would fill a narrow centre lane on its own"
	width := int32(360)

	canvas := &render.Canvas{
		Pix:    make([]byte, width*theme.BarHeight*4),
		W:      width,
		H:      theme.BarHeight,
		Stride: width * 4,
	}
	b := &Bar{scale: 1, faces: faces}
	d := &moduleDraw{
		bar:    b,
		canvas: canvas,
		scale:  1,
		state: moduleSnapshot{
			mediaVisible: true,
			mediaText:    full,
			mediaTitle:   full,
		},
		measureCanvas: render.Canvas{H: theme.BarHeight},
	}
	b.drawCenterSection(d, []ModuleID{ModuleMedia, ModuleClock}, 0, width)

	mediaLeft, mediaRight := unpackBox(b.box(ModuleMedia).Load())
	clockLeft, clockRight := unpackBox(b.box(ModuleClock).Load())
	if mediaRight <= mediaLeft || clockRight <= clockLeft {
		t.Fatalf("empty centre boxes: media %d..%d clock %d..%d", mediaLeft, mediaRight, clockLeft, clockRight)
	}
	if mediaRight > clockLeft {
		t.Fatalf("media box %d..%d overlaps the clock box starting at %d", mediaLeft, mediaRight, clockLeft)
	}
	if mediaLeft < 0 || clockRight > width {
		t.Fatalf("centre group %d..%d overflows the %d px bar", mediaLeft, clockRight, width)
	}
}

func TestMediaCompactDefaultsOff(t *testing.T) {
	b := &Bar{scale: 1}
	if b.mediaCompact.Load() {
		t.Fatal("a new bar starts in the compact media label")
	}
	b.SetMediaCompact(true)
	if !b.mediaCompact.Load() {
		t.Fatal("SetMediaCompact did not store the mode")
	}
	b.SetMediaCompact(false)
	if b.mediaCompact.Load() {
		t.Fatal("SetMediaCompact(false) did not return the normal label")
	}
}

func TestCompactMediaWritesNoSettingsFile(t *testing.T) {
	directory := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", directory)

	b := &Bar{scale: 1}
	b.SetMediaCompact(true)
	b.SetMediaCompact(false)
	b.SetMediaCompact(true)

	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatalf("read config directory: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("compact media mode wrote %v, want no config file", entries)
	}
}

func TestMediaBox(t *testing.T) {
	b := &Bar{scale: 1}
	b.box(ModuleMedia).Store(packBox(700, 1000))
	if !b.MediaContains(700, 10) || !b.MediaContains(999, 27) {
		t.Fatal("media hit box does not contain its own edges")
	}
	if b.MediaContains(699, 10) || b.MediaContains(1000, 10) || b.MediaContains(700, 28) {
		t.Fatal("media hit box contains a point outside it")
	}
}

func TestMediaLabelNeverStartsADrag(t *testing.T) {
	b := &Bar{scale: 1}
	b.box(ModuleMedia).Store(packBox(700, 1000))

	if b.DragAllowed(800, 10) {
		t.Fatal("a press on the media label would start a bar drag")
	}
	if !b.DragAllowed(690, 10) {
		t.Fatal("the empty background just before the label lost the drag")
	}
}
