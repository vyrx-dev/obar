package lastupdate

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

const voidLog = `2026-12-05T10:15:22.12345Z daemon.notice: xbps-install: foo-1.2_1: installed successfully.
2026-12-05T10:16:22Z daemon.notice: xbps-install: bar-1.3_1: updated successfully.
2026-12-05T10:17:22Z daemon.notice: xbps-install: old-1.0_1: removed successfully.
`

func TestParseVoidLogFindsOnlyUpdated(t *testing.T) {
	got, ok := parseVoidLog([]byte(voidLog))
	if !ok {
		t.Fatal("Void updated-successfully line was not detected")
	}
	want := time.Date(2026, 12, 5, 10, 16, 22, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("Void update = %v, want %v", got, want)
	}
}

func TestParseVoidLogIgnoresFreshInstallsAndRemovals(t *testing.T) {
	log := `2026-12-05T10:15:22Z daemon.notice: xbps-install: foo-1.2_1: installed successfully.
2026-12-05T10:17:22Z daemon.notice: xbps-install: old-1.0_1: removed successfully.
`
	if timestamp, ok := parseVoidLog([]byte(log)); ok {
		t.Fatalf("non-upgrade xbps lines = %v/%v, want missing", timestamp, ok)
	}
}

func TestParseVoidLogTAI64N(t *testing.T) {
	when := time.Unix(1765100000, 12345)
	label := fmt.Sprintf("@%016x%08x", uint64(when.Unix())+0x400000000000000a, uint32(when.Nanosecond()))
	log := label + ` daemon.notice: xbps-install: foo-1.2_1: updated successfully.`
	got, ok := parseVoidLog([]byte(log))
	if !ok {
		t.Fatal("TAI64N xbps update was not detected")
	}
	if !got.Equal(when) {
		t.Fatalf("TAI64N = %v, want %v", got, when)
	}
}

func TestParseVoidLogSpaceSeparatedTimestamp(t *testing.T) {
	log := `2026-12-05 10:16:22 daemon.notice: xbps-install: bar-1.3_1: updated successfully.`
	got, ok := parseVoidLog([]byte(log))
	if !ok {
		t.Fatal("space-separated xbps timestamp was not detected")
	}
	want := time.Date(2026, 12, 5, 10, 16, 22, 0, time.Local)
	if !got.Equal(want) {
		t.Fatalf("space timestamp = %v, want %v", got, want)
	}
}

func TestParseVoidLogClassicSyslog(t *testing.T) {
	stamp := time.Now().Add(-48 * time.Hour).Format("Jan _2 15:04:05")
	log := stamp + ` host daemon.notice: xbps-install: foo-1.2_1: updated successfully.`
	got, ok := parseVoidLog([]byte(log))
	if !ok {
		t.Fatal("classic syslog xbps update was not detected")
	}
	if got.IsZero() {
		t.Fatal("classic syslog parsed to the zero time")
	}
}

func TestLatestVoidUpgradeReadsCurrentAndRotatedFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "current"), `2026-12-05T10:15:22Z daemon.notice: xbps-install: foo: installed successfully.
`)
	writeFile(t, filepath.Join(dir, "@4000000000000000.s"), `2026-12-05T10:16:22Z daemon.notice: xbps-install: bar: updated successfully.
`)
	writeFile(t, filepath.Join(dir, "@4000000000000000.u"), `2026-12-05T10:17:22Z daemon.notice: xbps-install: baz: updated successfully.
`)

	got, ok := latestVoidUpgrade(dir)
	if !ok {
		t.Fatal("Void rotated update was not detected")
	}
	want := time.Date(2026, 12, 5, 10, 17, 22, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("Void newest = %v, want %v", got, want)
	}
}

func TestLatestVoidUpgradeMissing(t *testing.T) {
	if timestamp, ok := latestVoidUpgrade(t.TempDir()); ok {
		t.Fatalf("empty socklog dir = %v/%v, want missing", timestamp, ok)
	}
	if timestamp, ok := latestVoidUpgrade(""); ok {
		t.Fatalf("empty path = %v/%v, want missing", timestamp, ok)
	}
}
