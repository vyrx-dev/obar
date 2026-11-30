package niri

import "testing"

func TestFocusedOutputNameReadsOneShotReply(t *testing.T) {
	socket, received := serveAction(t, `{"Ok":{"FocusedOutput":{"name":"eDP-1"}}}`+"\n")
	t.Setenv("NIRI_SOCKET", socket)

	name, ok := FocusedOutputName()
	if !ok || name != "eDP-1" {
		t.Errorf("FocusedOutputName() = %q, %v; want eDP-1", name, ok)
	}
	if line := <-received; line != "\"FocusedOutput\"\n" {
		t.Errorf("request = %q", line)
	}
}

func TestFocusedOutputNameReportsFailure(t *testing.T) {
	socket, _ := serveAction(t, `{"Err":"no focused output"}`+"\n")
	t.Setenv("NIRI_SOCKET", socket)
	if name, ok := FocusedOutputName(); ok || name != "" {
		t.Errorf("FocusedOutputName() = %q, %v; want false", name, ok)
	}
}

func TestFocusedOutputNameWithoutSocket(t *testing.T) {
	t.Setenv("NIRI_SOCKET", "")
	if name, ok := FocusedOutputName(); ok || name != "" {
		t.Errorf("FocusedOutputName() = %q, %v; want false", name, ok)
	}
}
