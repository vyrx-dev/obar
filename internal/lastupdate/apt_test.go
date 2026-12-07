package lastupdate

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

const aptUpdateOnly = `Start-Date: 2026-12-05  10:00:00
Commandline: apt update
Requested-By: owner (1000)
End-Date: 2026-12-05  10:00:02

`

const aptInstallOnly = `Start-Date: 2026-12-05  10:01:00
Commandline: apt install foo
Install: foo:amd64 (1.0)
End-Date: 2026-12-05  10:01:03

`

const aptUpgrade = `Start-Date: 2026-12-05  10:20:00
Commandline: apt upgrade
Upgrade: foo:amd64 (1.0, 1.1), bar:amd64 (2.0, 2.1)
End-Date: 2026-12-05  10:20:30

`

func TestParseAPTHistory(t *testing.T) {
	cases := []struct {
		name string
		log  string
		want time.Time
		ok   bool
	}{
		{"apt update", aptUpdateOnly, time.Time{}, false},
		{"install without upgrade", aptInstallOnly, time.Time{}, false},
		{
			name: "upgrade",
			log:  aptUpgrade,
			want: time.Date(2026, 12, 5, 10, 20, 30, 0, time.Local),
			ok:   true,
		},
		{"empty upgrade field", "Start-Date: 2026-12-05  10:20:00\nCommandline: apt upgrade\nUpgrade:\nEnd-Date: 2026-12-05  10:20:30\n\n", time.Time{}, false},
		{"failed upgrade", "Start-Date: 2026-12-05  10:20:00\nCommandline: apt upgrade\nUpgrade: foo:amd64 (1.0, 1.1)\nError: Sub-process /usr/bin/dpkg returned an error code (1)\nEnd-Date: 2026-12-05  10:20:30\n\n", time.Time{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseAPTHistory([]byte(tc.log))
			if ok != tc.ok || !got.Equal(tc.want) {
				t.Fatalf("parseAPTHistory() = %v/%v, want %v/%v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestParseAPTHistoryTakesTheNewestUpgrade(t *testing.T) {
	log := aptUpgrade + `Start-Date: 2026-12-06  09:00:00
Commandline: apt full-upgrade
Upgrade: foo:amd64 (1.1, 1.2)
End-Date: 2026-12-06  09:10:00

`
	got, ok := parseAPTHistory([]byte(log))
	if !ok {
		t.Fatal("upgrade stanzas were not detected")
	}
	want := time.Date(2026, 12, 6, 9, 10, 0, 0, time.Local)
	if !got.Equal(want) {
		t.Fatalf("newest = %v, want %v", got, want)
	}
}

func TestLatestAPTUpgradeUsesRotatedGzipFallback(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "history.log")
	if err := os.WriteFile(current, []byte(aptUpdateOnly), 0o644); err != nil {
		t.Fatal(err)
	}
	compressed, err := os.Create(current + ".1.gz")
	if err != nil {
		t.Fatal(err)
	}
	writer := gzip.NewWriter(compressed)
	if _, err := writer.Write([]byte(aptUpgrade)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}

	got, ok := latestAPTUpgrade(current)
	if !ok {
		t.Fatal("rotated archive upgrade was not detected")
	}
	want := time.Date(2026, 12, 5, 10, 20, 30, 0, time.Local)
	if !got.Equal(want) {
		t.Fatalf("fallback = %v, want %v", got, want)
	}
}

func TestLatestAPTUpgradeStreamsPastTheOldFourMiBCap(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "history.log")
	if err := os.WriteFile(current, []byte(aptUpdateOnly), 0o644); err != nil {
		t.Fatal(err)
	}
	compressed, err := os.Create(current + ".1.gz")
	if err != nil {
		t.Fatal(err)
	}
	writer := gzip.NewWriter(compressed)
	line := "Start-Date: 2026-12-01  10:00:00\nCommandline: apt update\nEnd-Date: 2026-12-01  10:00:01\n\n"
	for written := 0; written < 5<<20; written += len(line) {
		if _, err := writer.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := writer.Write([]byte(aptUpgrade)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := compressed.Close(); err != nil {
		t.Fatal(err)
	}

	got, ok := latestAPTUpgrade(current)
	if !ok {
		t.Fatal("upgrade beyond the old 4 MiB cap was not detected")
	}
	if want := time.Date(2026, 12, 5, 10, 20, 30, 0, time.Local); !got.Equal(want) {
		t.Fatalf("streamed gzip = %v, want %v", got, want)
	}
}

func TestLatestAPTUpgradePrefersTheCurrentLogWhenItHasAnUpgrade(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "history.log")
	if err := os.WriteFile(current, []byte(aptUpgrade), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(current+".1", []byte(aptUpdateOnly), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := latestAPTUpgrade(current); !ok {
		t.Fatal("current history upgrade was not detected")
	}
}

func TestParseAPTHistoryContinuationUpgrade(t *testing.T) {
	log := `Start-Date: 2026-12-05  10:20:00
Commandline: apt upgrade
Upgrade:
 foo:amd64 (1.0, 1.1)
End-Date: 2026-12-05  10:20:30
`
	got, ok := parseAPTHistory([]byte(log))
	if !ok {
		t.Fatal("continuation upgrade was not detected")
	}
	if want := time.Date(2026, 12, 5, 10, 20, 30, 0, time.Local); !got.Equal(want) {
		t.Fatalf("continuation = %v, want %v", got, want)
	}
}
