package wl

import (
	"testing"

	"github.com/rajveermalviya/go-wayland/wayland/client"
)

func TestSnapshotAppliesOutputTransform(t *testing.T) {
	tests := []struct {
		name      string
		transform client.OutputTransform
		wantW     int32
		wantH     int32
	}{
		{"normal", client.OutputTransformNormal, 1920, 1080},
		{"90", client.OutputTransform90, 1080, 1920},
		{"180", client.OutputTransform180, 1920, 1080},
		{"270", client.OutputTransform270, 1080, 1920},
		{"flipped", client.OutputTransformFlipped, 1920, 1080},
		{"flipped 90", client.OutputTransformFlipped90, 1080, 1920},
		{"flipped 180", client.OutputTransformFlipped180, 1920, 1080},
		{"flipped 270", client.OutputTransformFlipped270, 1080, 1920},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			output := &Output{
				scale:     1,
				width:     1920,
				height:    1080,
				transform: test.transform,
				ready:     true,
			}
			info := output.Snapshot()
			if info.Width != test.wantW || info.Height != test.wantH {
				t.Fatalf("Snapshot() = %dx%d, want %dx%d", info.Width, info.Height, test.wantW, test.wantH)
			}
			if info.Transform != test.transform {
				t.Fatalf("Snapshot() transform = %v, want %v", info.Transform, test.transform)
			}
		})
	}
}

func TestSnapshotKeepsScaleDivisionAfterTransform(t *testing.T) {
	output := &Output{scale: 2, width: 1920, height: 1080, transform: client.OutputTransform90}
	info := output.Snapshot()
	if info.Width/2 != 540 || info.Height/2 != 960 {
		t.Fatalf("logical size = %dx%d, want 540x960", info.Width/2, info.Height/2)
	}
}

// TestLayerSurfaceFallbackUsesRotatedSize covers the configure fallback every
// surface (bar, catcher, cards, OSD) uses when the compositor sends a 0 size.
func TestLayerSurfaceFallbackUsesRotatedSize(t *testing.T) {
	output := &Output{scale: 1, width: 1920, height: 1080, transform: client.OutputTransform90}
	surface := &LayerSurface{output: output, Scale: 1}
	if got := surface.outputWidthLocked(); got != 1080 {
		t.Fatalf("outputWidthLocked() = %d, want 1080", got)
	}
	if got := surface.outputHeightLocked(); got != 1920 {
		t.Fatalf("outputHeightLocked() = %d, want 1920", got)
	}
}

func TestLiveGeometryChangeEmitsOutputChanged(t *testing.T) {
	output := &Output{scale: 1, width: 1920, height: 1080, transform: client.OutputTransformNormal}
	c := &Client{live: true, outputEvents: make(chan OutputEvent, 4)}

	c.outputDone(output)
	event := <-c.outputEvents
	if event.Kind != OutputReady {
		t.Fatalf("first done = %v, want OutputReady", event.Kind)
	}

	// A repeated done with no visible change must stay quiet.
	c.outputDone(output)
	select {
	case event := <-c.outputEvents:
		t.Fatalf("unchanged done emitted %v", event.Kind)
	default:
	}

	// A live rotation to 90 degrees must rebuild the bar.
	output.mu.Lock()
	output.transform = client.OutputTransform90
	output.mu.Unlock()
	c.outputDone(output)
	select {
	case event := <-c.outputEvents:
		if event.Kind != OutputChanged {
			t.Fatalf("rotation emitted %v, want OutputChanged", event.Kind)
		}
	default:
		t.Fatal("rotation did not emit OutputChanged")
	}
	if info := output.Snapshot(); info.Width != 1080 || info.Height != 1920 {
		t.Fatalf("rotated Snapshot() = %dx%d, want 1080x1920", info.Width, info.Height)
	}
}
