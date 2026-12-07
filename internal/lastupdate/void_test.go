package lastupdate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const voidPkgDB = `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0">
<dict>
	<key>pkgname</key>
	<string>foo</string>
	<key>install-date</key>
	<string>2026-12-04 10:00 UTC</string>
	<key>pkgname</key>
	<string>bar</string>
	<key>install-date</key>
	<string>2026-12-05 10:20 UTC</string>
	<key>pkgname</key>
	<string>baz</string>
	<key>install-date</key>
	<string>2026-12-03 08:00 +0530</string>
</dict>
</plist>
`

func TestParseVoidPkgDB(t *testing.T) {
	got, ok := parseVoidPkgDB(strings.NewReader(voidPkgDB))
	if !ok {
		t.Fatal("Void install-date was not detected")
	}
	want := time.Date(2026, 12, 5, 10, 20, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("Void install-date = %v, want %v", got, want)
	}
}

func TestParseVoidPkgDBAdjacentKeyAndValueLines(t *testing.T) {
	log := `<key>install-date</key>
<string>2026-12-05 10:20 UTC</string>
`
	got, ok := parseVoidPkgDB(strings.NewReader(log))
	if !ok || !got.Equal(time.Date(2026, 12, 5, 10, 20, 0, 0, time.UTC)) {
		t.Fatalf("adjacent install-date = %v/%v", got, ok)
	}
}

func TestParseVoidPkgDBIgnoresInvalidDates(t *testing.T) {
	log := `<key>install-date</key><string>not a date</string>
<key>install-date</key><string>2026-12-05 10:20 UTC</string>
`
	got, ok := parseVoidPkgDB(strings.NewReader(log))
	if !ok || !got.Equal(time.Date(2026, 12, 5, 10, 20, 0, 0, time.UTC)) {
		t.Fatalf("valid date after invalid = %v/%v", got, ok)
	}
}

func TestLatestVoidUpgradeUsesTheNewestPkgDBAndSkipsRepodata(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "pkgdb-0.38.plist")
	writeFile(t, old, `<key>install-date</key><string>2026-12-03 10:00 UTC</string>`)
	newer := filepath.Join(dir, "pkgdb-0.39.plist")
	writeFile(t, newer, `<key>install-date</key><string>2026-12-05 10:20 UTC</string>`)
	repodata := filepath.Join(dir, "pkgdb-0.40-repodata.plist")
	writeFile(t, repodata, `<key>install-date</key><string>2026-12-06 10:00 UTC</string>`)

	base := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(old, base, base)
	_ = os.Chtimes(newer, base.Add(24*time.Hour), base.Add(24*time.Hour))
	_ = os.Chtimes(repodata, base.Add(48*time.Hour), base.Add(48*time.Hour))

	got, ok := latestVoidUpgrade(dir)
	if !ok {
		t.Fatal("Void pkgdb upgrade was not detected")
	}
	want := time.Date(2026, 12, 5, 10, 20, 0, 0, time.UTC)
	if !got.Equal(want) {
		t.Fatalf("Void newest = %v, want %v", got, want)
	}
}

func TestLatestVoidUpgradeMissing(t *testing.T) {
	if timestamp, ok := latestVoidUpgrade(t.TempDir()); ok {
		t.Fatalf("empty xbps dir = %v/%v, want missing", timestamp, ok)
	}
	if timestamp, ok := latestVoidUpgrade(""); ok {
		t.Fatalf("empty path = %v/%v, want missing", timestamp, ok)
	}
}
