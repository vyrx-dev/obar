package lastupdate

import (
	"compress/gzip"
	"io"
	"os"
	"strings"
	"time"
)

// latestAPTUpgrade reads the current apt history and, when a rotation just
// replaced it without an upgrade stanza, the two previous files.
func latestAPTUpgrade(path string) (time.Time, bool) {
	if data, err := readTail(path, maxLogBytes); err == nil {
		if timestamp, ok := parseAPTHistory(data); ok {
			return timestamp, true
		}
	}
	if data, err := readTail(path+".1", maxLogBytes); err == nil {
		if timestamp, ok := parseAPTHistory(data); ok {
			return timestamp, true
		}
	}
	if data, err := readGzipTail(path+".1.gz", maxLogBytes); err == nil {
		if timestamp, ok := parseAPTHistory(data); ok {
			return timestamp, true
		}
	}
	return time.Time{}, false
}

// readGzipTail decompresses at most limit bytes, so a hostile or corrupt
// history archive cannot exhaust memory.
func readGzipTail(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(io.LimitReader(reader, limit))
}

// parseAPTHistory returns the newest stanza that carries a non-empty Upgrade:
// field. A plain `apt update` and an `apt install` without upgrades are
// ignored even though they write a history entry.
func parseAPTHistory(data []byte) (time.Time, bool) {
	var best time.Time
	found := false

	var startDate, endDate string
	upgrade := false
	inUpgrade := false

	flush := func() {
		if upgrade {
			value := endDate
			if strings.TrimSpace(value) == "" {
				value = startDate
			}
			if timestamp, ok := parseAPTDate(value); ok {
				if !found || timestamp.After(best) {
					best = timestamp
					found = true
				}
			}
		}
		startDate, endDate = "", ""
		upgrade, inUpgrade = false, false
	}

	scanLines(data, func(line string) {
		if strings.TrimSpace(line) == "" {
			flush()
			return
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			// A continuation line completes the previous field. A non-empty
			// Upgrade: continuation still proves a package list.
			if inUpgrade && strings.TrimSpace(line) != "" {
				upgrade = true
			}
			return
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			inUpgrade = false
			return
		}
		value = strings.TrimSpace(value)
		switch key {
		case "Start-Date":
			startDate = value
			inUpgrade = false
		case "End-Date":
			endDate = value
			inUpgrade = false
		case "Upgrade":
			inUpgrade = true
			if value != "" {
				upgrade = true
			}
		default:
			inUpgrade = false
		}
	})
	flush()
	return best, found
}

func parseAPTDate(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{
		"2006-01-02  15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02  15:04",
		"2006-01-02 15:04",
	} {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}
