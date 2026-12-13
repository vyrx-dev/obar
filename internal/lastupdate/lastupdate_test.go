package lastupdate

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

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

func TestReadStatusRejectsFutureTimestamps(t *testing.T) {
	p := testPaths(t)
	writeFile(t, p.pacmanLog, archTransaction(time.Now().Add(time.Hour)))
	client := &Client{distro: Distro{ID: "arch", Family: FamilyArch}, scanner: scanner{paths: p}}
	status := client.readStatus(time.Now())
	if !status.Missing || !status.LastUpdate.IsZero() {
		t.Fatalf("future log = %+v, want Missing with no timestamp", status)
	}
}

func TestDetailRejectsFutureCachedTimestamp(t *testing.T) {
	client := &Client{status: Status{
		Days:       0,
		LastUpdate: time.Now().Add(time.Hour),
		Distro:     Distro{ID: "arch", Family: FamilyArch},
	}}
	detail := client.Detail(time.Now())
	if !detail.Status.Missing || !detail.Status.LastUpdate.IsZero() {
		t.Fatalf("future cached status = %+v, want Missing", detail.Status)
	}
}

func TestMissingStatusIsCriticalAndHasNoGuessedDate(t *testing.T) {
	status := Status{Missing: true, Distro: Distro{ID: "arch", Family: FamilyArch, DisplayName: "Arch Linux"}}
	if status.Class() != ClassCritical {
		t.Fatalf("missing class = %v, want critical", status.Class())
	}
	if !status.LastUpdate.IsZero() {
		t.Fatalf("missing last update = %v, want zero", status.LastUpdate)
	}
}

func TestFedoraWatchesNeverTriggerOnDNF5Log(t *testing.T) {
	targets := watchTargetsFor(defaultPaths(), Distro{ID: "fedora", Family: FamilyFedora})
	sawRPM, sawSQLite := false, false
	for _, target := range targets {
		if target.match("dnf5.log") {
			t.Fatal("dnf5.log watch would self-trigger a history command")
		}
		sawRPM = sawRPM || target.match("dnf.rpm.log")
		sawSQLite = sawSQLite || target.match("transaction_history.sqlite") ||
			target.match("transaction_history.sqlite-wal") ||
			target.match("transaction_history.sqlite-journal")
	}
	if !sawRPM || !sawSQLite {
		t.Fatalf("Fedora watches = %+v, want rpm log and sqlite", targets)
	}
}

func TestVoidWatchesCurrentAndRotatedSocklog(t *testing.T) {
	targets := watchTargetsFor(defaultPaths(), Distro{ID: "void", Family: FamilyVoid})
	if len(targets) != 1 {
		t.Fatalf("Void watches = %+v, want one directory", targets)
	}
	for _, name := range []string{"current", "@4000000000000000.s", "@4000000000000000.u"} {
		if !targets[0].match(name) {
			t.Fatalf("Void watch ignored %q", name)
		}
	}
	if targets[0].match("pkgdb-0.38.plist") {
		t.Fatal("Void watch still follows the pkgdb install-date file")
	}
}

func TestClientDetectsArchAndRefreshesFromTheLog(t *testing.T) {
	p := testPaths(t)
	writeFile(t, p.osRelease, "ID=arch\nNAME=\"Arch Linux\"\n")
	old := time.Now().Add(-2 * 24 * time.Hour)
	writeFile(t, p.pacmanLog, archTransaction(old))

	c := newClient(p)
	defer c.Close()

	snapshot := c.Snapshot()
	if snapshot.Missing || snapshot.Distro.Family != FamilyArch || snapshot.Days != 2 {
		t.Fatalf("initial snapshot = %+v", snapshot)
	}
	if snapshot.LastUpdate.IsZero() {
		t.Fatal("initial snapshot lost the exact update timestamp")
	}
	drainUpdates(c)

	writeFile(t, p.pacmanLog, archTransaction(time.Now()))
	select {
	case <-c.Updates():
	case <-time.After(3 * time.Second):
		t.Fatal("pacman.log write did not refresh the status")
	}
	if got := c.Snapshot(); got.Missing || got.Days != 0 {
		t.Fatalf("refreshed snapshot = %+v, want today", got)
	}
}

func TestDetailRecomputesDaysFromTheStoredTimestamp(t *testing.T) {
	p := testPaths(t)
	writeFile(t, p.osRelease, "ID=arch\nNAME=\"Arch Linux\"\n")
	last := time.Now().Add(-3 * 24 * time.Hour)
	writeFile(t, p.pacmanLog, archTransaction(last))

	c := newClient(p)
	defer c.Close()
	drainUpdates(c)

	detail := c.Detail(time.Now().Add(5 * 24 * time.Hour))
	if detail.Status.Days != 8 {
		t.Fatalf("detail days = %d, want 8 after five more days", detail.Status.Days)
	}
	if detail.Nix != nil {
		t.Fatal("non-NixOS detail carried a Nix snapshot")
	}
}

func TestClientDelegatesNixOS(t *testing.T) {
	p := testPaths(t)
	writeFile(t, p.osRelease, "ID=nixos\nNAME=\"NixOS\"\n")
	lockTime := time.Now().Add(-2 * 24 * time.Hour)
	lock := fmt.Sprintf(`{"root":"root","nodes":{"root":{"inputs":{"nixpkgs":"nixpkgs"}},"nixpkgs":{"locked":{"lastModified":%d,"rev":"2786a2aabcdef"}}}}`, lockTime.Unix())
	writeFile(t, p.flakeLock, lock)
	writeFile(t, p.nixVersion, "26.11.20261121.2786a2a\n")

	c := newClient(p)
	defer c.Close()

	snapshot := c.Snapshot()
	if snapshot.Missing || snapshot.Distro.Family != FamilyNixOS || snapshot.Days != 2 {
		t.Fatalf("NixOS snapshot = %+v", snapshot)
	}
	detail := c.Detail(time.Now())
	if detail.Nix == nil {
		t.Fatal("NixOS detail lost the delegated snapshot")
	}
	if detail.Nix.Release != "26.11" || detail.Nix.RunningRev != "2786a2a" {
		t.Fatalf("NixOS detail = %+v", detail.Nix)
	}
	if detail.Status.LastUpdate.IsZero() {
		t.Fatal("NixOS status lost the exact update timestamp")
	}
}

func TestClientUnknownHasNoWatcherAndCloses(t *testing.T) {
	p := testPaths(t)
	writeFile(t, p.osRelease, "ID=mystery\nNAME=\"Mystery Linux\"\n")
	c := newClient(p)
	if got := c.Snapshot(); !got.Missing || got.Distro.Family != FamilyUnknown {
		t.Fatalf("unknown snapshot = %+v", got)
	}
	c.Close()
}

func archTransaction(when time.Time) string {
	stamp := when.Format("2006-01-02T15:04:05-0700")
	return fmt.Sprintf(`[%s] [PACMAN] Running 'pacman -Syu'
[%s] [PACMAN] starting full system upgrade
[%s] [ALPM] upgraded foo (1.0-1 -> 1.1-1)
[%s] [ALPM] transaction completed
`, stamp, stamp, stamp, stamp)
}

func drainUpdates(c *Client) {
	for {
		select {
		case <-c.Updates():
		default:
			return
		}
	}
}

func TestReadTailDropsPartialFirstLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	if err := os.WriteFile(path, []byte("first line\nsecond line\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	data, err := readTail(path, 15)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "second line\n" {
		t.Fatalf("tail = %q, want the complete second line", data)
	}
}
