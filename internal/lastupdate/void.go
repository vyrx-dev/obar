package lastupdate

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// latestVoidUpgrade reads the xbps service log and returns the newest line that
// proves an actual upgrade. A pkgdb install-date cannot tell a fresh install
// from an upgrade, so it is never used.
func latestVoidUpgrade(dir string) (time.Time, bool) {
	if dir == "" {
		return time.Time{}, false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return time.Time{}, false
	}

	var best time.Time
	found := false
	record := func(timestamp time.Time, ok bool) {
		if ok && (!found || timestamp.After(best)) {
			best = timestamp
			found = true
		}
	}

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !voidLogName(name) {
			continue
		}
		path := filepath.Join(dir, name)
		data, err := readTail(path, maxLogBytes)
		if err != nil {
			continue
		}
		record(parseVoidLog(data))
	}
	return best, found
}

func voidLogName(name string) bool {
	if name == "current" {
		return true
	}
	return strings.HasPrefix(name, "@") &&
		(strings.HasSuffix(name, ".s") || strings.HasSuffix(name, ".u"))
}

// parseVoidLog finds `updated successfully` lines and parses their leading
// timestamp. `installed successfully` and `removed successfully` never count.
func parseVoidLog(data []byte) (time.Time, bool) {
	var best time.Time
	found := false
	scanLines(data, func(line string) {
		if !strings.Contains(line, "updated successfully") {
			return
		}
		timestamp, ok := parseVoidLogTimestamp(line)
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

// parseVoidLogTimestamp accepts TAI64N, RFC3339 and classic syslog stamps. It
// never guesses a timezone from a three-letter abbreviation.
func parseVoidLogTimestamp(line string) (time.Time, bool) {
	line = strings.TrimSpace(line)
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return time.Time{}, false
	}
	first := fields[0]

	if strings.HasPrefix(first, "@") {
		if parsed, ok := parseTAI64N(first); ok {
			return parsed, true
		}
	}
	if parsed, err := time.Parse(time.RFC3339Nano, first); err == nil {
		return parsed, true
	}
	for _, layout := range []string{
		"2006-01-02T15:04:05.999999999Z07:00",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04:05.999999999",
	} {
		if parsed, err := time.ParseInLocation(layout, first, time.Local); err == nil {
			return parsed, true
		}
	}
	if len(fields) >= 2 {
		stamp := fields[0] + " " + fields[1]
		for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04:05.999999999"} {
			if parsed, err := time.ParseInLocation(layout, stamp, time.Local); err == nil {
				return parsed, true
			}
		}
	}
	if len(fields) >= 3 {
		// Classic syslog has no year. The current year is used unless that
		// would place the entry more than a day in the future, in which case
		// the entry belongs to the previous year.
		stamp := strings.Join(fields[:3], " ")
		if parsed, err := time.ParseInLocation("Jan _2 15:04:05", stamp, time.Local); err == nil {
			now := time.Now()
			parsed = parsed.AddDate(now.Year(), 0, 0)
			if parsed.After(now.Add(24 * time.Hour)) {
				parsed = parsed.AddDate(-1, 0, 0)
			}
			return parsed, true
		}
	}
	return time.Time{}, false
}

// parseTAI64N converts the 12-byte TAI64N label used by socklog. The Unix
// offset is the TAI64 epoch plus the original ten-second TAI-UTC offset.
func parseTAI64N(value string) (time.Time, bool) {
	value = strings.TrimPrefix(strings.TrimSpace(value), "@")
	if len(value) != 16 && len(value) != 24 {
		return time.Time{}, false
	}
	decoded, err := hex.DecodeString(value)
	if err != nil || len(decoded) != 8 && len(decoded) != 12 {
		return time.Time{}, false
	}
	var seconds uint64
	for index := 0; index < 8; index++ {
		seconds = seconds<<8 | uint64(decoded[index])
	}
	const tai64Base = uint64(0x400000000000000a)
	if seconds < tai64Base {
		return time.Time{}, false
	}
	var nanoseconds int64
	if len(decoded) == 12 {
		for index := 8; index < 12; index++ {
			nanoseconds = nanoseconds<<8 | int64(decoded[index])
		}
	}
	return time.Unix(int64(seconds-tai64Base), nanoseconds), true
}
