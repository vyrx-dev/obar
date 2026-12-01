package bar

import (
	"testing"

	"github.com/vyrx-dev/obar/internal/theme"
)

// fakePreview stands in for a drag-preview strip so a hide can be checked
// without a Wayland connection.
type fakePreview struct {
	shown     int
	hidden    int
	destroyed int
}

func (f *fakePreview) Show()    { f.shown++ }
func (f *fakePreview) Hide()    { f.hidden++ }
func (f *fakePreview) Destroy() { f.destroyed++ }

func TestSetVisibleTracksTheMappedState(t *testing.T) {
	b := &Bar{}
	if !b.Visible() {
		t.Fatal("a new bar is hidden")
	}

	b.SetVisible(false)
	if b.Visible() {
		t.Fatal("SetVisible(false) left the bar visible")
	}
	b.SetVisible(false)
	if b.Visible() {
		t.Fatal("a repeated hide changed the state")
	}

	b.SetVisible(true)
	if !b.Visible() {
		t.Fatal("SetVisible(true) did not map the bar again")
	}
	b.SetVisible(true)
	if !b.Visible() {
		t.Fatal("a repeated show changed the state")
	}
}

func TestHideDestroysDragPreviews(t *testing.T) {
	top, bottom := &fakePreview{}, &fakePreview{}
	b := &Bar{dragPreviews: map[theme.BarPosition]previewSurface{
		theme.BarTop:    top,
		theme.BarBottom: bottom,
	}}

	b.SetVisible(false)
	if b.dragPreviews != nil {
		t.Fatal("hide kept the preview map")
	}
	for i, preview := range []*fakePreview{top, bottom} {
		if preview.destroyed != 1 {
			t.Errorf("preview %d destroyed %d times, want 1", i, preview.destroyed)
		}
		if preview.shown != 0 || preview.hidden != 0 {
			t.Errorf("preview %d shown %d hidden %d, want neither", i, preview.shown, preview.hidden)
		}
	}

	// Showing again owns no preview until a drag asks for one.
	b.SetVisible(true)
	if b.dragPreviews != nil {
		t.Fatal("show created a preview without a drag")
	}
	if top.destroyed != 1 || bottom.destroyed != 1 {
		t.Fatal("show destroyed an already freed preview")
	}
}
