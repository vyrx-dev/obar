package lastupdate

import (
	"context"
	"strings"
	"time"
)

// latestFedoraUpgrade prefers DNF4's rpm log, then DNF5's transaction history,
// then the DNF5 debug log. Every source proves an actual package upgrade: a
// repository refresh or a fresh install never produces an upgrade timestamp.
func latestFedoraUpgrade(p paths, run dnfHistoryRunner) (time.Time, bool) {
	if data, err := readTail(p.dnfRpmLog, maxLogBytes); err == nil {
		if timestamp, ok := parseDNFRpmLog(data); ok {
			return timestamp, true
		}
	}
	if fileExists(p.dnf5DB) && run != nil {
		if output, err := run(context.Background()); err == nil {
			if timestamp, ok := parseDNF5History(string(output)); ok {
				return timestamp, true
			}
		}
	}
	if data, err := readTail(p.dnf5Log, maxLogBytes); err == nil {
		if timestamp, ok := parseDNF5Log(data); ok {
			return timestamp, true
		}
	}
	return time.Time{}, false
}

// parseDNFRpmLog reads `YYYY-MM-DDTHH:MM:SS±HHMM SUBDEBUG Upgraded: ...`
// lines. `dnf makecache` writes no Upgraded:/Upgrade: line, so it never counts.
func parseDNFRpmLog(data []byte) (time.Time, bool) {
	var best time.Time
	found := false
	scanLines(data, func(line string) {
		if !strings.Contains(line, "Upgraded:") && !strings.Contains(line, "Upgrade:") {
			return
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			return
		}
		timestamp, ok := parseDNFDate(fields[0])
		if !ok {
			return
		}
		if !found || timestamp.After(best) {
			best = timestamp
			found = true
		}
	})
	return best, found
}

// parseDNF5History reads the `dnf history list` table. A row counts only when
// its action contains an upgrade spelling and its Altered column is positive.
func parseDNF5History(table string) (time.Time, bool) {
	var best time.Time
	var bestID int
	found := false

	scanLines([]byte(table), func(line string) {
		if !strings.Contains(line, "|") {
			return
		}
		columns := strings.Split(line, "|")
		if len(columns) < 5 {
			return
		}
		id, ok := leadingInt(strings.TrimSpace(columns[0]))
		if !ok {
			return
		}
		action := strings.ToLower(strings.TrimSpace(columns[3]))
		if !(strings.Contains(action, "up") || strings.Contains(action, "distro-sync")) {
			return
		}
		altered, ok := leadingInt(strings.TrimSpace(columns[4]))
		if !ok || altered <= 0 {
			return
		}
		timestamp, ok := parseDNFHistoryDate(strings.TrimSpace(columns[2]))
		if !ok {
			return
		}
		if !found || timestamp.After(best) || (timestamp.Equal(best) && id > bestID) {
			best = timestamp
			bestID = id
			found = true
		}
	})
	return best, found
}

func leadingInt(value string) (int, bool) {
	if value == "" {
		return 0, false
	}
	number := 0
	digits := 0
	for _, char := range value {
		if char < '0' || char > '9' {
			break
		}
		number = number*10 + int(char-'0')
		digits++
	}
	return number, digits > 0
}

func parseDNFHistoryDate(value string) (time.Time, bool) {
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

func parseDNFDate(value string) (time.Time, bool) {
	for _, layout := range []string{
		"2006-01-02T15:04:05-0700",
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02T15:04:05",
	} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

// parseDNF5Log pairs an install stop with an uninstall stop for the same
// package base name inside the same PID. Only that pair proves an upgrade; a
// fresh install has no uninstall partner and a repository sync has neither.
func parseDNF5Log(data []byte) (time.Time, bool) {
	type pairKey struct {
		pid  string
		name string
	}
	installed := make(map[pairKey]time.Time)
	uninstalled := make(map[pairKey]time.Time)
	var best time.Time
	found := false

	record := func(timestamp time.Time) {
		if !found || timestamp.After(best) {
			best = timestamp
			found = true
		}
	}

	scanLines(data, func(line string) {
		timestamp, pid, message, ok := splitDNF5Line(line)
		if !ok {
			return
		}
		var install bool
		var packageName string
		switch {
		case strings.Contains(message, "INFO RPM callback install stop"):
			install = true
			packageName = textAfter(message, "install stop")
		case strings.Contains(message, "INFO RPM callback uninstall stop"):
			packageName = textAfter(message, "uninstall stop")
		default:
			return
		}
		name := rpmBaseName(packageName)
		if name == "" {
			return
		}
		key := pairKey{pid: pid, name: name}
		if install {
			installed[key] = timestamp
			if _, ok := uninstalled[key]; ok {
				record(timestamp)
			}
			return
		}
		uninstalled[key] = timestamp
		if _, ok := installed[key]; ok {
			record(timestamp)
		}
	})
	return best, found
}

// splitDNF5Line extracts the leading ISO timestamp, the [PID] token and the
// rest of a DNF5 log line.
func splitDNF5Line(line string) (time.Time, string, string, bool) {
	line = strings.TrimSpace(line)
	fields := strings.Fields(line)
	if len(fields) < 3 {
		return time.Time{}, "", "", false
	}
	timestamp, ok := parseDNFDate(fields[0])
	if !ok {
		return time.Time{}, "", "", false
	}
	open := strings.IndexByte(line, '[')
	if open < 0 {
		return time.Time{}, "", "", false
	}
	closeIndex := strings.IndexByte(line[open:], ']')
	if closeIndex < 0 {
		return time.Time{}, "", "", false
	}
	pid := line[open+1 : open+closeIndex]
	message := strings.TrimSpace(line[open+closeIndex+1:])
	return timestamp, pid, message, true
}

func textAfter(value, marker string) string {
	index := strings.Index(value, marker)
	if index < 0 {
		return ""
	}
	return strings.TrimLeft(strings.TrimSpace(value[index+len(marker):]), ": ")
}

// rpmBaseName strips the version, release and architecture from an RPM NEVRA
// so the old and new package compare equal during an upgrade.
func rpmBaseName(packageName string) string {
	packageName = strings.TrimSpace(packageName)
	if packageName == "" {
		return ""
	}
	fields := strings.Fields(packageName)
	if len(fields) > 1 {
		packageName = fields[0]
	}
	parts := strings.Split(packageName, "-")
	if len(parts) < 3 {
		return packageName
	}
	last := parts[len(parts)-1]
	if dot := strings.LastIndexByte(last, '.'); dot > 0 {
		last = last[:dot]
	}
	parts[len(parts)-1] = last
	// The final two components are the version and release; everything before
	// them is the package name and may itself contain dashes.
	parts = parts[:len(parts)-2]
	return strings.Join(parts, "-")
}
