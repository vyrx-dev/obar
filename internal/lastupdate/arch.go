package lastupdate

import (
	"bytes"
	"io"
	"os"
	"strings"
	"time"
)

// latestArchUpgrade reads the tail of pacman.log and returns the newest
// completed full-system-upgrade transaction that actually upgraded a package.
func latestArchUpgrade(path string) (time.Time, bool) {
	data, err := readTail(path, maxLogBytes)
	if err != nil {
		return time.Time{}, false
	}
	return parsePacmanLog(data)
}

// parsePacmanLog distinguishes a real upgrade from repository synchronisation
// and a single `pacman -S` install. Only a transaction opened by
// `starting full system upgrade` with at least one `[ALPM] upgraded` line
// counts; its timestamp is the `transaction completed` line.
func parsePacmanLog(data []byte) (time.Time, bool) {
	var best time.Time
	var lastUpgraded time.Time
	found := false
	inTransaction := false
	upgradedInTransaction := false

	finish := func(completed time.Time) {
		if upgradedInTransaction {
			// A completed transaction is authoritative; a log read that ends
			// mid-transaction still falls back to its last upgraded line.
			stamp := completed
			if stamp.IsZero() {
				stamp = lastUpgraded
			}
			if !found || stamp.After(best) {
				best = stamp
				found = true
			}
		}
		inTransaction = false
		upgradedInTransaction = false
		lastUpgraded = time.Time{}
	}

	scanLines(data, func(line string) {
		timestamp, message, ok := splitPacmanLine(line)
		if !ok {
			return
		}
		switch {
		case strings.Contains(message, "[PACMAN] starting full system upgrade"):
			if inTransaction {
				finish(time.Time{})
			}
			inTransaction = true
			upgradedInTransaction = false
			lastUpgraded = time.Time{}
		case inTransaction && strings.Contains(message, "[ALPM] upgraded "):
			upgradedInTransaction = true
			lastUpgraded = timestamp
		case inTransaction && strings.Contains(message, "[ALPM] transaction completed"):
			finish(timestamp)
		}
	})
	if inTransaction {
		finish(time.Time{})
	}
	return best, found
}

// splitPacmanLine splits `[timestamp] [SECTION] message`.
func splitPacmanLine(line string) (time.Time, string, bool) {
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, "[") {
		return time.Time{}, "", false
	}
	end := strings.IndexByte(line, ']')
	if end <= 1 {
		return time.Time{}, "", false
	}
	timestamp, ok := parsePacmanTimestamp(line[1:end])
	if !ok {
		return time.Time{}, "", false
	}
	return timestamp, strings.TrimSpace(line[end+1:]), true
}

// parsePacmanTimestamp accepts both modern ISO timestamps with an offset and
// the legacy local `YYYY-MM-DD HH:MM` form.
func parsePacmanTimestamp(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	for _, layout := range []string{
		"2006-01-02T15:04:05-0700",
		"2006-01-02T15:04:05Z07:00",
		"2006-01-02T15:04:05",
	} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, true
		}
	}
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if parsed, err := time.ParseInLocation(layout, value, time.Local); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

// readTail reads at most limit bytes from the end of path, dropping a partial
// first line so a bounded read never invents a broken log entry.
func readTail(path string, limit int64) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	start := int64(0)
	if info.Size() > limit {
		start = info.Size() - limit
	}
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, limit))
	if err != nil {
		return nil, err
	}
	if start > 0 {
		if newline := bytes.IndexByte(data, '\n'); newline >= 0 {
			data = data[newline+1:]
		} else {
			return nil, nil
		}
	}
	return data, nil
}
