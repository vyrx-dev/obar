package lastupdate

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"strings"
	"time"
)

// aptGzipLimit bounds one decompressed rotated history archive.
const aptGzipLimit = 32 << 20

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
	if file, err := os.Open(path + ".1.gz"); err == nil {
		defer file.Close()
		if reader, err := gzip.NewReader(file); err == nil {
			defer reader.Close()
			if timestamp, ok := parseAPTHistoryReader(io.LimitReader(reader, aptGzipLimit)); ok {
				return timestamp, true
			}
		}
	}
	return time.Time{}, false
}

// parseAPTHistory returns the newest stanza that carries a non-empty Upgrade:
// field and no Error: field.
func parseAPTHistory(data []byte) (time.Time, bool) {
	return parseAPTHistoryReader(bytes.NewReader(data))
}

// parseAPTHistoryReader streams stanzas so a rotated archive is parsed in O(1)
// memory rather than being truncated to the first few MiB.
func parseAPTHistoryReader(reader io.Reader) (time.Time, bool) {
	var best time.Time
	found := false

	var startDate, endDate string
	upgrade := false
	failed := false
	inUpgrade := false

	flush := func() {
		if upgrade && !failed {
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
		upgrade, failed, inUpgrade = false, false, false
	}

	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			// A continuation line completes the previous field. A non-empty
			// Upgrade: continuation still proves a package list.
			if inUpgrade && strings.TrimSpace(line) != "" {
				upgrade = true
			}
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			inUpgrade = false
			continue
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
		case "Error":
			failed = true
			inUpgrade = false
		default:
			inUpgrade = false
		}
	}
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
