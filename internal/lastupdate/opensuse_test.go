package lastupdate

import (
	"testing"
	"time"
)

func TestParseZyppHistoryUpgrade(t *testing.T) {
	log := `2026-12-05 10:19:00|command|root@host|'/usr/bin/zypper' 'ref'
2026-12-05 10:20:00|command|root@host|'/usr/bin/zypper' 'dup'
2026-12-05 10:20:10|install|foo|1.0-1|x86_64|repo|checksum
2026-12-05 10:20:20|install|bar|2.0-1|x86_64|repo|checksum
2026-12-05 10:21:00|command|root@host|'/usr/bin/zypper' 'ref'
`
	got, ok := parseZyppHistory([]byte(log))
	if !ok {
		t.Fatal("zypper dup transaction was not detected")
	}
	want := time.Date(2026, 12, 5, 10, 20, 20, 0, time.Local)
	if !got.Equal(want) {
		t.Fatalf("zypp dup = %v, want %v", got, want)
	}
}

func TestParseZyppHistoryIgnoresRefreshAndPlainInstall(t *testing.T) {
	cases := []string{
		`2026-12-05 10:20:00|command|root@host|'/usr/bin/zypper' 'ref'
2026-12-05 10:20:10|install|foo|1.0-1|x86_64|repo|checksum
`,
		`2026-12-05 10:20:00|command|root@host|'/usr/bin/zypper' 'refresh'
2026-12-05 10:20:10|install|foo|1.0-1|x86_64|repo|checksum
`,
		`2026-12-05 10:20:00|command|root@host|'/usr/bin/zypper' 'install' 'foo'
2026-12-05 10:20:10|install|foo|1.0-1|x86_64|repo|checksum
`,
		`2026-12-05 10:20:00|command|root@host|'/usr/bin/zypper' 'dup'
`,
	}
	for index, log := range cases {
		if timestamp, ok := parseZyppHistory([]byte(log)); ok {
			t.Fatalf("case %d = %v/%v, want missing", index, timestamp, ok)
		}
	}
}

func TestParseZyppHistoryUpgradeCommands(t *testing.T) {
	commands := []string{
		"'zypper' up",
		"zypper update",
		"zypper dist-upgrade",
		"zypper patch",
		"sudo zypper dup",
	}
	for _, command := range commands {
		log := "2026-12-05 10:20:00|command|root@host|'/usr/bin/zypper' " + command + "\n" +
			"2026-12-05 10:20:10|install|foo|1.0-1|x86_64|repo|checksum\n"
		if _, ok := parseZyppHistory([]byte(log)); !ok {
			t.Errorf("%q was not treated as an upgrade", command)
		}
	}
}

func TestParseZyppHistoryTakesTheNewestTransaction(t *testing.T) {
	log := `2026-12-05 10:20:00|command|root@host|'/usr/bin/zypper' 'dup'
2026-12-05 10:20:10|install|foo|1.0-1|x86_64|repo|checksum
2026-12-06 09:00:00|command|root@host|'/usr/bin/zypper' 'update'
2026-12-06 09:00:10|install|bar|2.0-1|x86_64|repo|checksum
`
	got, ok := parseZyppHistory([]byte(log))
	if !ok {
		t.Fatal("newest zypper transaction was not detected")
	}
	want := time.Date(2026, 12, 6, 9, 0, 10, 0, time.Local)
	if !got.Equal(want) {
		t.Fatalf("newest = %v, want %v", got, want)
	}
}
