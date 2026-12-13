package lastupdate

import (
	"strings"
	"time"
)

// latestOpenSUSEUpgrade reads /var/log/zypp/history and returns the newest
// zypper upgrade transaction that actually installed something. Repository
// refreshes (`zypper ref` and `zypper refresh`) never count.
func latestOpenSUSEUpgrade(path string) (time.Time, bool) {
	data, err := readTail(path, maxLogBytes)
	if err != nil {
		return time.Time{}, false
	}
	return parseZyppHistory(data)
}

// parseZyppHistory understands the pipe-separated zypper history:
//
//	2026-12-05 10:20:30|command|root@host|'/usr/bin/zypper' 'dup'
//	2026-12-05 10:20:36|install|foo|1.2-3|x86_64|repo|checksum
//
// libzypp writes the requester in column 2 and the command string in column 3,
// so the zypper command must be read from fields[3]. A transaction is a
// command line naming zypper and an upgrade subcommand, followed by at least
// one install line.
func parseZyppHistory(data []byte) (time.Time, bool) {
	var best time.Time
	found := false
	inTransaction := false
	var lastInstall time.Time

	finish := func() {
		if inTransaction && !lastInstall.IsZero() {
			if !found || lastInstall.After(best) {
				best = lastInstall
				found = true
			}
		}
		inTransaction = false
		lastInstall = time.Time{}
	}

	scanLines(data, func(line string) {
		fields := strings.Split(line, "|")
		if len(fields) < 4 {
			return
		}
		timestamp, ok := parseZyppDate(strings.TrimSpace(fields[0]))
		if !ok {
			return
		}
		switch strings.TrimSpace(fields[1]) {
		case "command":
			finish()
			if zypperUpgradeCommand(fields[3]) {
				inTransaction = true
			}
		case "install":
			if inTransaction {
				lastInstall = timestamp
			}
		}
	})
	finish()
	return best, found
}

func parseZyppDate(value string) (time.Time, bool) {
	for _, layout := range []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
	} {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

// zypperUpgradeCommand reports whether a history command line is one of the
// zypper upgrade forms. `ref` and `refresh` are deliberately absent.
func zypperUpgradeCommand(command string) bool {
	cleaned := strings.ToLower(strings.ReplaceAll(command, "'", ""))
	tokens := strings.Fields(cleaned)
	hasZypper := false
	upgrade := false
	for _, token := range tokens {
		switch token {
		case "dup", "up", "update", "dist-upgrade", "patch":
			upgrade = true
		default:
			if token == "zypper" || strings.HasSuffix(token, "/zypper") {
				hasZypper = true
			}
		}
	}
	return hasZypper && upgrade
}
