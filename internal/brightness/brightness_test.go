package brightness

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"golang.org/x/sys/unix"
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

func TestReadPercentUsesRequestedLevelOnNonlinearPanel(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "actual_brightness")
	writeFile(t, path, "20303")
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	for _, tc := range []struct {
		level string
		want  int
	}{{"32774", 50}, {"34740", 53}, {"0", 0}, {"invalid", 31}, {"65536", 31}} {
		writeFile(t, filepath.Join(dir, "brightness"), tc.level)
		if got, err := readPercent(file, 65535); err != nil || got != tc.want {
			t.Errorf("level %q: got %d, %v, want %d", tc.level, got, err, tc.want)
		}
	}
}

func TestPollReadyTreatsSysfsNotifyWithPollerrAsReady(t *testing.T) {
	// kernfs_generic_poll reports a moved event counter as POLLERR|POLLPRI,
	// which is a notification, not an unplugged attribute.
	cases := []struct {
		name      string
		revents   int16
		wantReady bool
		wantGone  bool
	}{
		{"sysfs notify", unix.POLLPRI | unix.POLLERR, true, false},
		{"hangup with priority", unix.POLLHUP | unix.POLLPRI, false, true},
		{"pollpri alone", unix.POLLPRI, true, false},
		{"pollerr alone", unix.POLLERR, false, true},
		{"pollhup alone", unix.POLLHUP, false, true},
		{"pollnval alone", unix.POLLNVAL, false, true},
		{"nothing", 0, false, false},
	}
	for _, tc := range cases {
		ready, gone := pollReady(tc.revents)
		if ready != tc.wantReady || gone != tc.wantGone {
			t.Errorf("%s: pollReady(%#x) = (%v, %v), want (%v, %v)",
				tc.name, tc.revents, ready, gone, tc.wantReady, tc.wantGone)
		}
	}
}

func TestCloseAfterRunClosedPipeDoesNotWrite(t *testing.T) {
	var pipe [2]int
	if err := unix.Pipe2(pipe[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
		t.Skipf("pipe: %v", err)
	}
	c := &Client{
		stopRead:  pipe[0],
		stopWrite: pipe[1],
		stop:      make(chan struct{}),
		done:      make(chan struct{}),
	}
	oldWrite := c.stopWrite
	// Simulate run returning on a poll error: it owns and closes the pipe
	// before done, so the descriptors cannot be reused under a later Close.
	c.closeStopPipe()
	if c.stopRead != -1 || c.stopWrite != -1 {
		t.Fatalf("pipe after close = (%d, %d), want (-1, -1)", c.stopRead, c.stopWrite)
	}

	// Reuse the two freed descriptors. The second file should take the old
	// write end; if Close still wrote to the stale number it would grow.
	first, err := os.CreateTemp(t.TempDir(), "fd-reuse-1")
	if err != nil {
		t.Fatalf("first temp: %v", err)
	}
	defer first.Close()
	second, err := os.CreateTemp(t.TempDir(), "fd-reuse-2")
	if err != nil {
		t.Fatalf("second temp: %v", err)
	}
	defer second.Close()
	c.Close()
	if int(second.Fd()) == oldWrite {
		info, err := second.Stat()
		if err != nil {
			t.Fatalf("stat reused fd: %v", err)
		}
		if info.Size() != 0 {
			t.Fatalf("Close wrote %d bytes to a recycled stop fd", info.Size())
		}
	}
	c.Close()
}

func TestCloseAndPipeCloseRace(t *testing.T) {
	for i := 0; i < 64; i++ {
		var pipe [2]int
		if err := unix.Pipe2(pipe[:], unix.O_CLOEXEC|unix.O_NONBLOCK); err != nil {
			t.Skipf("pipe: %v", err)
		}
		c := &Client{
			stopRead:  pipe[0],
			stopWrite: pipe[1],
			stop:      make(chan struct{}),
			done:      make(chan struct{}),
		}
		done := make(chan struct{})
		go func() {
			c.closeStopPipe()
			close(done)
		}()
		c.Close()
		<-done
	}
}
