package brightness

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func writeFile(t *testing.T, path, value string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(value+"\n"), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// writeDevice creates one backlight fixture. An empty actual name skips that
// attribute; the same for brightness.
func writeDevice(t *testing.T, root, name string, max int64, actual, brightness string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	writeFile(t, filepath.Join(dir, "max_brightness"), strconv.FormatInt(max, 10))
	if actual != "" {
		writeFile(t, filepath.Join(dir, "actual_brightness"), actual)
	}
	if brightness != "" {
		writeFile(t, filepath.Join(dir, "brightness"), brightness)
	}
	return dir
}

func TestDiscoverPicksLargestMax(t *testing.T) {
	root := t.TempDir()
	writeDevice(t, root, "small", 100, "50", "")
	selected := writeDevice(t, root, "large", 65535, "63576", "")
	writeDevice(t, root, "off", 0, "0", "")

	device, err := Discover(root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if device.Dir != selected {
		t.Fatalf("selected %q, want %q", device.Dir, selected)
	}
	if got, want := filepath.Base(device.ValuePath), "actual_brightness"; got != want {
		t.Fatalf("watched %q, want %q", got, want)
	}
	if device.Max != 65535 {
		t.Fatalf("max = %d, want 65535", device.Max)
	}
}

func TestDiscoverFallsBackToBrightness(t *testing.T) {
	root := t.TempDir()
	dir := writeDevice(t, root, "panel", 1024, "", "512")

	device, err := Discover(root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if got, want := device.ValuePath, filepath.Join(dir, "brightness"); got != want {
		t.Fatalf("watched %q, want %q", got, want)
	}
}

func TestDiscoverSkipsUnreadableValue(t *testing.T) {
	root := t.TempDir()
	dir := writeDevice(t, root, "broken", 4096, "", "")
	// A directory in place of actual_brightness cannot be read; brightness is
	// the only usable value.
	if err := os.Mkdir(filepath.Join(dir, "actual_brightness"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	writeFile(t, filepath.Join(dir, "brightness"), "1024")

	device, err := Discover(root)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if got, want := device.ValuePath, filepath.Join(dir, "brightness"); got != want {
		t.Fatalf("watched %q, want %q", got, want)
	}

	// With neither value readable the device is skipped entirely.
	if err := os.Remove(filepath.Join(dir, "brightness")); err != nil {
		t.Fatalf("remove: %v", err)
	}
	if _, err := Discover(root); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Discover error = %v, want ErrUnavailable", err)
	}
}

func TestDiscoverMissingRoot(t *testing.T) {
	if _, err := Discover(filepath.Join(t.TempDir(), "absent")); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Discover error = %v, want ErrUnavailable", err)
	}
}

func TestPercentRoundingAndClamping(t *testing.T) {
	cases := []struct {
		actual, max int64
		want        int
	}{
		{0, 65535, 0},
		{63576, 65535, 97},
		{32767, 65535, 50},
		{32768, 65535, 50},
		{1, 3, 33},
		{2, 3, 67},
		{65535, 65535, 100},
		{70000, 65535, 100},
		{-1, 100, 0},
		{50, 0, 0},
	}
	for _, tc := range cases {
		if got := Percent(tc.actual, tc.max); got != tc.want {
			t.Errorf("Percent(%d, %d) = %d, want %d", tc.actual, tc.max, got, tc.want)
		}
	}
}

func TestReadPercentSeedsBaselineThenReadsChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "actual_brightness")
	writeFile(t, path, "63576")
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer file.Close()

	baseline, err := readPercent(file, 65535)
	if err != nil {
		t.Fatalf("baseline: %v", err)
	}
	if baseline != 97 {
		t.Fatalf("baseline = %d, want 97", baseline)
	}

	// The baseline read also drains the initial readiness. A later read sees the
	// new value without reopening the attribute.
	writeFile(t, path, "32768")
	next, err := readPercent(file, 65535)
	if err != nil {
		t.Fatalf("second read: %v", err)
	}
	if next != 50 {
		t.Fatalf("second read = %d, want 50", next)
	}
}

func TestReadPercentEmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "actual_brightness")
	writeFile(t, path, "")
	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer file.Close()
	if _, err := readPercent(file, 100); err == nil {
		t.Fatal("readPercent accepted an empty attribute")
	}
}
