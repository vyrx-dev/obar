package lastupdate

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// runDNFHistory asks DNF5 for a machine-readable history. LC_ALL=C keeps the
// status and action spellings stable, and the timeout keeps a slow rpm database
// from blocking the bar's main loop. dnf5 is tried when the dnf shim is absent.
func runDNFHistory(ctx context.Context) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var lastErr error
	attempts := [][]string{
		{"dnf", "history", "list", "--json"},
		{"dnf5", "history", "list", "--json"},
		{"dnf", "history", "list"},
		{"dnf5", "history", "list"},
	}
	for _, attempt := range attempts {
		command := exec.CommandContext(ctx, attempt[0], attempt[1:]...)
		command.Env = append(os.Environ(), "LC_ALL=C")
		output, err := command.Output()
		if err == nil {
			return output, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

// latestFedoraUpgrade compares every Fedora source and returns the newest real
// upgrade timestamp. An old DNF4 log must never mask a newer DNF5 upgrade from
// after an F40 -> F41 migration.
func latestFedoraUpgrade(p paths, run dnfHistoryRunner) (time.Time, bool) {
	var best time.Time
	found := false
	record := func(timestamp time.Time, ok bool) {
		if ok && (!found || timestamp.After(best)) {
			best = timestamp
			found = true
		}
	}

	if data, err := readTail(p.dnfRpmLog, maxLogBytes); err == nil {
		record(parseDNFRpmLog(data))
	}
	if fileExists(p.dnf5DB) && run != nil {
		if output, err := run(context.Background()); err == nil {
			record(parseDNF5History(string(output)))
		}
	}
	if data, err := readTail(p.dnf5Log, maxLogBytes); err == nil {
		record(parseDNF5Log(data))
	}
	return best, found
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

// parseDNF5HistoryJSON reads the array emitted by `dnf history list --json`.
// DNF5 schemas vary between releases, so both the short and long field names
// are accepted.
func parseDNF5HistoryJSON(data []byte) (time.Time, bool) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || data[0] != '[' {
		return time.Time{}, false
	}
	var rows []map[string]any
	if err := json.Unmarshal(data, &rows); err != nil {
		return time.Time{}, false
	}
	var best time.Time
	found := false
	for _, row := range rows {
		if !dnfJSONCompleted(row) {
			continue
		}
		altered, ok := dnfJSONInt(row, "altered", "packages_altered")
		if !ok || altered <= 0 {
			continue
		}
		command, _ := row["command_line"].(string)
		if !dnfUpgradeCommand(command) {
			continue
		}
		timestamp, ok := dnfJSONTime(row, "end_time", "begin_time")
		if !ok {
			continue
		}
		if !found || timestamp.After(best) {
			best = timestamp
			found = true
		}
	}
	return best, found
}

// parseDNF5History accepts either the requested JSON output or the aligned
// text fallback from a dnf build without --json.
func parseDNF5History(output string) (time.Time, bool) {
	if timestamp, ok := parseDNF5HistoryJSON([]byte(output)); ok {
		return timestamp, true
	}
	return parseDNF5HistoryText(output)
}

func dnfJSONCompleted(row map[string]any) bool {
	for _, key := range []string{"status", "state"} {
		value, present := row[key]
		if !present {
			continue
		}
		switch typed := value.(type) {
		case bool:
			return typed
		case float64:
			return typed != 0
		case string:
			state := strings.ToLower(typed)
			for _, bad := range []string{"fail", "error", "abort", "cancel", "progress", "running", "pending"} {
				if strings.Contains(state, bad) {
					return false
				}
			}
			return true
		}
	}
	// A schema without a status field is treated as completed once the other
	// fields prove a real upgrade.
	return true
}

func dnfJSONInt(row map[string]any, keys ...string) (int, bool) {
	best := 0
	found := false
	for _, key := range keys {
		value, present := row[key]
		if !present {
			continue
		}
		parsed, ok := 0, false
		switch typed := value.(type) {
		case float64:
			parsed, ok = int(typed), true
		case json.Number:
			number, err := typed.Int64()
			if err == nil {
				parsed, ok = int(number), true
			}
		case string:
			parsed, ok = leadingInt(strings.TrimSpace(typed))
		case []any:
			parsed, ok = len(typed), len(typed) > 0
		}
		if ok {
			found = true
			if parsed > best {
				best = parsed
			}
		}
	}
	return best, found
}

func dnfJSONTime(row map[string]any, keys ...string) (time.Time, bool) {
	for _, key := range keys {
		value, present := row[key]
		if !present {
			continue
		}
		switch typed := value.(type) {
		case float64:
			if typed > 0 {
				return time.Unix(int64(typed), 0), true
			}
		case json.Number:
			if seconds, err := typed.Int64(); err == nil && seconds > 0 {
				return time.Unix(seconds, 0), true
			}
		case string:
			if seconds, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64); err == nil && seconds > 0 {
				return time.Unix(seconds, 0), true
			}
			for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
				if parsed, err := time.Parse(layout, strings.TrimSpace(typed)); err == nil {
					return parsed, true
				}
			}
		}
	}
	return time.Time{}, false
}

func dnfUpgradeCommand(command string) bool {
	cleaned := strings.ToLower(strings.ReplaceAll(command, "'", ""))
	for _, token := range strings.Fields(cleaned) {
		token = strings.Trim(token, `"'`)
		switch token {
		case "upgrade", "update", "up", "distro-sync", "dsync", "offline-upgrade":
			return true
		}
	}
	return false
}

// parseDNF5HistoryText is the fallback for a dnf build without --json. It
// reads aligned whitespace columns, not pipe-delimited output.
func parseDNF5HistoryText(table string) (time.Time, bool) {
	var best time.Time
	var bestID int
	found := false

	scanLines([]byte(table), func(line string) {
		raw := strings.Fields(line)
		fields := raw[:0]
		for _, field := range raw {
			if field != "|" {
				fields = append(fields, field)
			}
		}
		if len(fields) < 4 {
			return
		}
		id, ok := leadingInt(fields[0])
		if !ok {
			return
		}
		altered, ok := leadingInt(fields[len(fields)-1])
		if !ok || altered <= 0 {
			return
		}
		action := fields[len(fields)-2]
		if !dnfUpgradeCommand(action) {
			return
		}
		timestamp, ok := dnfTextDate(fields[1 : len(fields)-2])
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

// dnfTextDate finds the date and time pair among a row's middle columns so a
// login name containing spaces does not shift the parse.
func dnfTextDate(fields []string) (time.Time, bool) {
	for index := 0; index+1 < len(fields); index++ {
		candidate := fields[index]
		if len(candidate) != len("2006-01-02") || candidate[4] != '-' || candidate[7] != '-' {
			continue
		}
		if parsed, ok := parseDNFHistoryDate(candidate + " " + fields[index+1]); ok {
			return parsed, true
		}
	}
	return time.Time{}, false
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
// package name and architecture inside one DNF5 process. The EVR must differ,
// which rejects same-version reinstalls; a fresh install has no partner.
func parseDNF5Log(data []byte) (time.Time, bool) {
	type packageKey struct {
		pid  string
		name string
		arch string
	}
	type callback struct {
		timestamp time.Time
		evr       string
	}
	installed := make(map[packageKey]callback)
	uninstalled := make(map[packageKey]callback)
	var best time.Time
	found := false
	lastPID := ""
	var lastSeen time.Time

	record := func(timestamp time.Time) {
		if !found || timestamp.After(best) {
			best = timestamp
			found = true
		}
	}
	reset := func() {
		installed = make(map[packageKey]callback)
		uninstalled = make(map[packageKey]callback)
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
			packageName = quotedAfter(message, "install stop")
		case strings.Contains(message, "INFO RPM callback uninstall stop"):
			packageName = quotedAfter(message, "uninstall stop")
		default:
			return
		}
		name, evr, arch, ok := parseRPMNEVRA(packageName)
		if !ok {
			return
		}

		if lastPID != "" && pid != lastPID {
			reset()
		}
		if !lastSeen.IsZero() {
			gap := timestamp.Sub(lastSeen)
			if gap > 10*time.Minute || gap < -10*time.Minute {
				reset()
			}
		}
		lastPID, lastSeen = pid, timestamp

		key := packageKey{pid: pid, name: name, arch: arch}
		if install {
			if previous, present := uninstalled[key]; present && previous.evr != evr {
				record(later(previous.timestamp, timestamp))
				delete(installed, key)
				delete(uninstalled, key)
			}
			installed[key] = callback{timestamp: timestamp, evr: evr}
			return
		}
		if previous, present := installed[key]; present && previous.evr != evr {
			record(later(previous.timestamp, timestamp))
			delete(installed, key)
			delete(uninstalled, key)
		}
		uninstalled[key] = callback{timestamp: timestamp, evr: evr}
	})
	return best, found
}

func later(left, right time.Time) time.Time {
	if right.After(left) {
		return right
	}
	return left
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

// quotedAfter returns the NEVRA inside the quotes following marker, falling
// back to the next whitespace token for older log formats.
func quotedAfter(value, marker string) string {
	index := strings.Index(value, marker)
	if index < 0 {
		return ""
	}
	rest := strings.TrimSpace(strings.TrimLeft(value[index+len(marker):], ": "))
	if open := strings.IndexByte(rest, '"'); open >= 0 {
		rest = rest[open+1:]
		if closeIndex := strings.IndexByte(rest, '"'); closeIndex >= 0 {
			return rest[:closeIndex]
		}
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return ""
	}
	return strings.Trim(fields[0], `"`)
}

// parseRPMNEVRA splits name-epoch:version-release.arch into the package name,
// the full EVR and the architecture. The name may contain dashes.
func parseRPMNEVRA(value string) (name, evr, arch string, ok bool) {
	value = strings.TrimSpace(strings.Trim(value, `"`))
	dot := strings.LastIndexByte(value, '.')
	if dot <= 0 || dot == len(value)-1 {
		return "", "", "", false
	}
	arch = value[dot+1:]
	rest := value[:dot]
	releaseDash := strings.LastIndexByte(rest, '-')
	if releaseDash <= 0 {
		return "", "", "", false
	}
	versionDash := strings.LastIndexByte(rest[:releaseDash], '-')
	if versionDash <= 0 {
		return "", "", "", false
	}
	name = rest[:versionDash]
	evr = rest[versionDash+1:]
	if name == "" || evr == "" || arch == "" {
		return "", "", "", false
	}
	return name, evr, arch, true
}
