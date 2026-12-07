package lastupdate

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const dnfRpmLog = `2026-12-05T10:20:30+0530 SUBDEBUG Upgraded: foo-1.0-1.fc41.x86_64
2026-12-05T10:20:31+0530 SUBDEBUG Upgraded: bar-2.0-1.fc41.x86_64
2026-12-05T10:20:32+0530 SUBDEBUG Upgrade: baz-3.0-1.fc41.x86_64
`

const dnfCacheOnly = `2026-12-05T10:00:00+0530 SUBDEBUG Config time: 0.010
2026-12-05T10:00:01+0530 SUBDEBUG repo: downloading from remote: fedora
`

func TestParseDNFRpmLog(t *testing.T) {
	if _, ok := parseDNFRpmLog([]byte(dnfCacheOnly)); ok {
		t.Fatal("dnf makecache produced an upgrade timestamp")
	}
	got, ok := parseDNFRpmLog([]byte(dnfRpmLog))
	if !ok {
		t.Fatal("DNF4 upgrade log was not detected")
	}
	want := time.Date(2026, 12, 5, 10, 20, 32, 0, time.FixedZone("", 5*3600+30*60))
	if !got.Equal(want) {
		t.Fatalf("DNF4 = %v, want %v", got, want)
	}
}

const dnf5History = `ID     | Login user               | Date and time    | Action(s)      | Altered
--------------------------------------------------------------------------------
    12 | root <root>              | 2026-12-05 10:20 | Upgrade        |    5
    11 | root <root>              | 2026-12-06 11:00 | Install        |    1
    10 | root <root>              | 2026-12-04 09:00 | distro-sync    |    3
     9 | root <root>              | 2026-12-03 08:00 | Upgrade        |    0
`

func TestParseDNF5History(t *testing.T) {
	got, ok := parseDNF5History(dnf5History)
	if !ok {
		t.Fatal("DNF5 history upgrade was not detected")
	}
	want := time.Date(2026, 12, 5, 10, 20, 0, 0, time.Local)
	if !got.Equal(want) {
		t.Fatalf("DNF5 history = %v, want %v", got, want)
	}
}

func TestParseDNF5HistoryIgnoresFreshInstallsAndZeroChanges(t *testing.T) {
	table := `ID | Login user | Date and time | Action(s) | Altered
1 | root | 2026-12-06 11:00 | Install | 1
2 | root | 2026-12-05 10:00 | Upgrade | 0
`
	if got, ok := parseDNF5History(table); ok {
		t.Fatalf("non-upgrade history = %v/%v, want missing", got, ok)
	}
}

const dnf5Log = `2026-12-05T10:20:30+0530 [1234] INFO RPM callback install stop: foo-bar-1.2-0.x86_64
2026-12-05T10:20:31+0530 [1234] INFO RPM callback uninstall stop: foo-bar-1.2-1.x86_64
2026-12-05T10:20:32+0530 [1234] INFO RPM callback install stop: brand-new-1.0-1.x86_64
2026-12-05T10:20:33+0530 [9999] INFO RPM callback install stop: unrelated-1.0-1.x86_64
2026-12-05T10:20:34+0530 [9999] INFO RPM callback uninstall stop: unrelated-1.0-1.x86_64
2026-12-05T10:20:35+0530 [1234] INFO synchronized repo metadata
`

func TestParseDNF5LogPairsInstallAndUninstall(t *testing.T) {
	got, ok := parseDNF5Log([]byte(dnf5Log))
	if !ok {
		t.Fatal("paired DNF5 callback was not detected")
	}
	want := time.Date(2026, 12, 5, 10, 20, 34, 0, time.FixedZone("", 5*3600+30*60))
	if !got.Equal(want) {
		t.Fatalf("DNF5 log = %v, want %v", got, want)
	}
}

func TestParseDNF5LogRequiresBothHalvesInOnePID(t *testing.T) {
	log := `2026-12-05T10:20:30+0530 [1234] INFO RPM callback install stop: foo-1.0-1.x86_64
2026-12-05T10:20:31+0530 [5678] INFO RPM callback uninstall stop: foo-1.0-1.x86_64
`
	if timestamp, ok := parseDNF5Log([]byte(log)); ok {
		t.Fatalf("cross-PID pair = %v/%v, want missing", timestamp, ok)
	}
}

func TestLatestFedoraUpgradeUsesTheHistoryCommand(t *testing.T) {
	p := testPaths(t)
	if err := os.MkdirAll(filepath.Dir(p.dnf5DB), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p.dnf5DB, []byte("sqlite"), 0o644); err != nil {
		t.Fatal(err)
	}
	called := 0
	run := func(context.Context) ([]byte, error) {
		called++
		return []byte(dnf5History), nil
	}
	got, ok := latestFedoraUpgrade(p, run)
	if !ok || called != 1 {
		t.Fatalf("history fallback = %v/%v calls=%d", got, ok, called)
	}
	want := time.Date(2026, 12, 5, 10, 20, 0, 0, time.Local)
	if !got.Equal(want) {
		t.Fatalf("history fallback = %v, want %v", got, want)
	}
}

func TestLatestFedoraUpgradeFallsBackToTheLog(t *testing.T) {
	p := testPaths(t)
	writeFile(t, p.dnf5Log, dnf5Log)
	got, ok := latestFedoraUpgrade(p, func(context.Context) ([]byte, error) {
		t.Fatal("dnf history ran without a sqlite database")
		return nil, nil
	})
	if !ok {
		t.Fatal("DNF5 log fallback was not detected")
	}
	want := time.Date(2026, 12, 5, 10, 20, 34, 0, time.FixedZone("", 5*3600+30*60))
	if !got.Equal(want) {
		t.Fatalf("log fallback = %v, want %v", got, want)
	}
}
