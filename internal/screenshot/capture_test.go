package screenshot

import (
	"errors"
	"image"
	"testing"
)

func TestSaveAllCapturesOncePerOutput(t *testing.T) {
	names := []string{"eDP-1", "HDMI-A-1"}
	captured := make(map[string]int)
	saved := make(map[string]int)
	result := SaveAll(
		names,
		func(name string) (*image.RGBA, error) {
			captured[name]++
			return image.NewRGBA(image.Rect(0, 0, 2, 2)), nil
		},
		func(name string, _ *image.RGBA) (string, error) {
			saved[name]++
			return "/shots/" + name + ".png", nil
		},
	)
	if result.Err != nil {
		t.Fatal(result.Err)
	}
	if len(result.Paths) != 2 || result.Paths[0] != "/shots/eDP-1.png" || result.Paths[1] != "/shots/HDMI-A-1.png" {
		t.Errorf("paths = %v", result.Paths)
	}
	for _, name := range names {
		if captured[name] != 1 || saved[name] != 1 {
			t.Errorf("%s: captured %d, saved %d; want 1 each", name, captured[name], saved[name])
		}
	}
}

func TestSaveAllContinuesAfterOneFailure(t *testing.T) {
	result := SaveAll(
		[]string{"bad", "good"},
		func(name string) (*image.RGBA, error) {
			if name == "bad" {
				return nil, errors.New("capture failed")
			}
			return image.NewRGBA(image.Rect(0, 0, 1, 1)), nil
		},
		func(name string, _ *image.RGBA) (string, error) {
			return "/shots/" + name + ".png", nil
		},
	)
	if result.Err == nil {
		t.Fatal("expected the first output's error")
	}
	if len(result.Paths) != 1 || result.Paths[0] != "/shots/good.png" {
		t.Errorf("paths = %v, want the good output saved", result.Paths)
	}
}
