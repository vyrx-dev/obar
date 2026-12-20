package lastupdate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const archSyncOnly = `[2026-12-05T10:19:00+0530] [PACMAN] Running 'pacman -Sy'
[2026-12-05T10:19:01+0530] [PACMAN] synchronizing package lists
[2026-12-05T10:19:02+0530] [ALPM] transaction completed
`

const archSingleInstall = `[2026-12-05T10:20:00+0530] [PACMAN] Running 'pacman -S foo'
[2026-12-05T10:20:01+0530] [ALPM] upgraded foo (1.0-1 -> 1.1-1)
[2026-12-05T10:20:02+0530] [ALPM] transaction completed
`

const archFullUpgrade = `[2026-12-05T10:20:30+0530] [PACMAN] Running 'pacman -Syu'
[2026-12-05T10:20:31+0530] [PACMAN] synchronizing package lists
[2026-12-05T10:20:33+0530] [PACMAN] starting full system upgrade
[2026-12-05T10:20:40+0530] [ALPM] upgraded foo (1.0-1 -> 1.1-1)
[2026-12-05T10:20:41+0530] [ALPM] upgraded bar (2.0-1 -> 2.1-1)
[2026-12-05T10:20:42+0530] [ALPM] transaction completed
`

func parsePacmanLog(t *testing.T, data []byte) (time.Time, bool) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "pacman.log")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return parsePacmanBackward(path, 128, 1<<20)
}

func TestParsePacmanLog(t *testing.T) {
	cases := []struct {
		name string
		log  string
		want time.Time
		ok   bool
	}{
		{"sync only", archSyncOnly, time.Time{}, false},
		{"single install", archSingleInstall, time.Time{}, false},
		{
			name: "full upgrade",
			log:  archFullUpgrade,
			want: time.Date(2026, 12, 5, 10, 20, 42, 0, time.FixedZone("", 5*3600+30*60)),
			ok:   true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parsePacmanLog(t, []byte(tc.log))
			if ok != tc.ok || !got.Equal(tc.want) {
				t.Fatalf("parsePacmanLog() = %v/%v, want %v/%v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestParsePacmanLogTakesTheNewestTransaction(t *testing.T) {
	log := archFullUpgrade + `[2026-12-06T09:00:00+0530] [PACMAN] starting full system upgrade
[2026-12-06T09:00:01+0530] [ALPM] upgraded foo (1.0-1 -> 1.1-1)
[2026-12-06T09:00:02+0530] [ALPM] transaction completed
`
	got, ok := parsePacmanLog(t, []byte(log))
	if !ok {
		t.Fatal("newest transaction was not detected")
	}
	want := time.Date(2026, 12, 6, 9, 0, 2, 0, time.FixedZone("", 5*3600+30*60))
	if !got.Equal(want) {
		t.Fatalf("newest = %v, want %v", got, want)
	}
}

func TestParsePacmanLegacyTimestamp(t *testing.T) {
	log := `[2026-12-05 10:20] [PACMAN] Running 'pacman -Syu'
[2026-12-05 10:20] [PACMAN] starting full system upgrade
[2026-12-05 10:21] [ALPM] upgraded foo (1.0-1 -> 1.1-1)
[2026-12-05 10:22] [ALPM] transaction completed
`
	got, ok := parsePacmanLog(t, []byte(log))
	if !ok {
		t.Fatal("legacy timestamp transaction was not detected")
	}
	want := time.Date(2026, 12, 5, 10, 22, 0, 0, time.Local)
	if !got.Equal(want) {
		t.Fatalf("legacy = %v, want %v", got, want)
	}
}

func TestParsePacmanRejectsAnUnfinishedTransaction(t *testing.T) {
	log := `[2026-12-05T10:20:33+0530] [PACMAN] starting full system upgrade
[2026-12-05T10:20:40+0530] [ALPM] upgraded foo (1.0-1 -> 1.1-1)
`
	if timestamp, ok := parsePacmanLog(t, []byte(log)); ok {
		t.Fatalf("unfinished transaction = %v/%v, want missing", timestamp, ok)
	}
}

func TestParsePacmanNoOpUpgradeDoesNotAdoptASingleInstall(t *testing.T) {
	log := `[2026-12-05T10:20:30+0530] [PACMAN] Running 'pacman -Syu'
[2026-12-05T10:20:33+0530] [PACMAN] starting full system upgrade
[2026-12-05T10:20:42+0530] [ALPM] transaction completed
[2026-12-05T10:21:00+0530] [PACMAN] Running 'pacman -S foo'
[2026-12-05T10:21:01+0530] [ALPM] upgraded foo (1.0-1 -> 1.1-1)
[2026-12-05T10:21:02+0530] [ALPM] transaction completed
`
	if timestamp, ok := parsePacmanLog(t, []byte(log)); ok {
		t.Fatalf("single-package install = %v/%v, want missing", timestamp, ok)
	}
}

func TestParsePacmanBackwardIgnoresALaterSingleInstall(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pacman.log")
	if err := os.WriteFile(path, []byte(archFullUpgrade+archSingleInstall), 0o644); err != nil {
		t.Fatal(err)
	}
	got, ok := latestArchUpgrade(path)
	if !ok {
		t.Fatal("older full upgrade was not found behind a later single install")
	}
	want := time.Date(2026, 12, 5, 10, 20, 42, 0, time.FixedZone("", 5*3600+30*60))
	if !got.Equal(want) {
		t.Fatalf("backward scan = %v, want %v", got, want)
	}
}

func TestParsePacmanBackwardScansAcrossChunks(t *testing.T) {
	var log strings.Builder
	for index := 0; index < 2000; index++ {
		log.WriteString("[2026-12-04T09:00:00+0530] [PACMAN] synchronizing package lists\n")
	}
	log.WriteString(archFullUpgrade)
	path := filepath.Join(t.TempDir(), "pacman.log")
	if err := os.WriteFile(path, []byte(log.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	got, ok := parsePacmanBackward(path, 128, 1<<20)
	if !ok {
		t.Fatal("chunked backward scan missed the full upgrade")
	}
	want := time.Date(2026, 12, 5, 10, 20, 42, 0, time.FixedZone("", 5*3600+30*60))
	if !got.Equal(want) {
		t.Fatalf("chunked backward = %v, want %v", got, want)
	}
}
