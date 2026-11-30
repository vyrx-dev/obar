package bar

import "testing"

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
}
