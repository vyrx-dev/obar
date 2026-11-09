package nixupdate

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDaysSince(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	tests := []struct {
		name     string
		modified time.Time
		want     int
	}{
		{"just updated", now, 0},
		{"one second short of a day", now.Add(-86400*time.Second + time.Second), 0},
		{"exactly a day", now.Add(-86400 * time.Second), 1},
		{"eight days", now.Add(-8 * 24 * time.Hour), 8},
		{"thirteen days", now.Add(-13 * 24 * time.Hour), 13},
		{"fourteen days", now.Add(-14 * 24 * time.Hour), 14},
		{"future mtime truncates towards zero", now.Add(24 * time.Hour), -1},
	}
	for _, tt := range tests {
		if got := daysSince(now, tt.modified); got != tt.want {
			t.Errorf("%s: daysSince() = %d, want %d", tt.name, got, tt.want)
		}
	}
}

func TestClass(t *testing.T) {
	tests := []struct {
		name   string
		status Status
		want   Class
	}{
		{"zero", Status{Days: 0}, ClassOK},
		{"six days", Status{Days: 6}, ClassOK},
		{"seven days", Status{Days: 7}, ClassWarning},
		{"thirteen days", Status{Days: 13}, ClassWarning},
		{"fourteen days", Status{Days: 14}, ClassCritical},
		{"missing", Status{Missing: true}, ClassCritical},
	}
	for _, tt := range tests {
		if got := tt.status.Class(); got != tt.want {
			t.Errorf("%s: Class() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flake.lock")
	c := New(path)
	defer c.Close()

	if got := c.Snapshot(); !got.Missing {
		t.Fatalf("Snapshot() = %+v, want Missing", got)
	}
	if got := c.Snapshot().Class(); got != ClassCritical {
		t.Fatalf("Class() = %v, want ClassCritical", got)
	}
}

func TestWatchPicksUpNewFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flake.lock")
	c := New(path)
	defer c.Close()

	modified := time.Now().Add(-8*24*time.Hour - time.Hour)
	writeLock(t, path, modified)

	want := Status{Days: daysSince(time.Now(), modified)}
	waitForStatus(t, c, want)
}

func TestWatchPicksUpMtimeChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flake.lock")
	modified := time.Now().Add(-3 * 24 * time.Hour)
	writeLock(t, path, modified)

	c := New(path)
	defer c.Close()
	waitForStatus(t, c, Status{Days: daysSince(time.Now(), modified)})

	// utimes is how `nix flake update` is simulated here: the content does not
	// change, only the timestamp.
	updated := time.Now().Add(-14*24*time.Hour - time.Hour)
	if err := os.Chtimes(path, updated, updated); err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, c, Status{Days: daysSince(time.Now(), updated)})
}

func TestSameDayMtimeChangeDoesNotSignal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flake.lock")
	modified := time.Now().Add(-8*24*time.Hour - time.Hour)
	writeLock(t, path, modified)

	c := New(path)
	defer c.Close()
	waitForStatus(t, c, Status{Days: daysSince(time.Now(), modified)})
	drain(c)
	// waitForStatus may return just before the convergence signal is queued.
	time.Sleep(20 * time.Millisecond)
	drain(c)

	sameDay := modified.Add(-time.Hour)
	if got, want := daysSince(time.Now(), sameDay), daysSince(time.Now(), modified); got != want {
		t.Fatalf("test timestamps straddle a day boundary: %d != %d", got, want)
	}
	if err := os.Chtimes(path, sameDay, sameDay); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.Updates():
		t.Fatal("same-day mtime change repainted the bar")
	case <-time.After(250 * time.Millisecond):
	}
}

func TestWatchPicksUpRename(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flake.lock")
	c := New(path)
	defer c.Close()

	replacement := filepath.Join(dir, "flake.lock.tmp")
	modified := time.Now().Add(-10*24*time.Hour - time.Hour)
	writeLock(t, replacement, modified)
	if err := os.Rename(replacement, path); err != nil {
		t.Fatal(err)
	}

	want := Status{Days: daysSince(time.Now(), modified)}
	waitForStatus(t, c, want)
}

func TestWatchIgnoresOtherFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "flake.lock")
	modified := time.Now().Add(-8 * 24 * time.Hour)
	writeLock(t, path, modified)

	c := New(path)
	defer c.Close()
	waitForStatus(t, c, Status{Days: daysSince(time.Now(), modified)})
	drain(c)

	if err := os.WriteFile(filepath.Join(dir, "flake.nix"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.Updates():
		t.Fatal("update signalled for an unrelated file")
	case <-time.After(250 * time.Millisecond):
	}
}

func TestWatchRecoversAfterDirectoryReplacement(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "nixos")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "flake.lock")
	initial := time.Now().Add(-3 * 24 * time.Hour)
	writeLock(t, path, initial)

	c := New(path)
	defer c.Close()
	waitForStatus(t, c, Status{Days: daysSince(time.Now(), initial)})

	// The kernel keeps the watch on the renamed directory, so the client has to
	// notice and watch the new one at the same path.
	if err := os.Rename(dir, filepath.Join(parent, "nixos.old")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	replaced := time.Now().Add(-9*24*time.Hour - time.Hour)
	writeLock(t, path, replaced)

	waitForStatus(t, c, Status{Days: daysSince(time.Now(), replaced)})
}

func TestWatchArmsAfterDirectoryAppears(t *testing.T) {
	parent := t.TempDir()
	dir := filepath.Join(parent, "nixos")
	path := filepath.Join(dir, "flake.lock")
	c := New(path)
	defer c.Close()

	// The initial watch had no directory to attach to; the short first tick has
	// to arm it instead of waiting the full refresh interval.
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	modified := time.Now().Add(-5*24*time.Hour - time.Hour)
	writeLock(t, path, modified)

	waitForStatus(t, c, Status{Days: daysSince(time.Now(), modified)})
}

func TestCloseIsIdempotent(t *testing.T) {
	c := New(filepath.Join(t.TempDir(), "flake.lock"))
	c.Close()
	c.Close()

	select {
	case <-c.Updates():
		t.Fatal("update arrived after Close")
	default:
	}
}

func writeLock(t *testing.T, path string, modified time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
}

func waitForStatus(t *testing.T, c *Client, want Status) {
	t.Helper()
	deadline := time.Now().Add(6 * time.Second)
	for {
		if got := c.Snapshot(); got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("Snapshot() = %+v, want %+v", c.Snapshot(), want)
		}
		select {
		case <-c.Updates():
		case <-time.After(20 * time.Millisecond):
		}
	}
}

func drain(c *Client) {
	for {
		select {
		case <-c.Updates():
		default:
			return
		}
	}
}
