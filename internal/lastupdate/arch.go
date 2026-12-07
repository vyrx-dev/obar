package lastupdate

import (
	"bytes"
	"io"
	"os"
	"strings"
	"time"
)

const (
	archChunkSize = 256 * 1024
	archMaxScan   = 32 * 1024 * 1024
)

// latestArchUpgrade scans pacman.log backwards in bounded chunks until the
// newest complete full-upgrade transaction is found. This keeps memory at one
// chunk while still finding a transaction header larger than a blind tail read.
func latestArchUpgrade(path string) (time.Time, bool) {
	return parsePacmanBackward(path, archChunkSize, archMaxScan)
}

func parsePacmanBackward(path string, chunkSize, maxScan int64) (time.Time, bool) {
	var best time.Time
	found := false
	var completed time.Time
	sawCompleted := false
	sawUpgraded := false

	reset := func() {
		completed = time.Time{}
		sawCompleted = false
		sawUpgraded = false
	}

	_ = scanBackwardLines(path, chunkSize, maxScan, func(line string) bool {
		timestamp, message, ok := splitPacmanLine(line)
		if !ok {
			return true
		}
		switch {
		case strings.Contains(message, "[ALPM] transaction completed"):
			completed = timestamp
			sawCompleted = true
			sawUpgraded = false
		case !sawCompleted:
			// Upgraded lines from an unfinished newer transaction must not be
			// attributed to an older completed transaction.
		case strings.Contains(message, "[ALPM] upgraded "):
			sawUpgraded = true
		case strings.Contains(message, "[PACMAN] starting full system upgrade"):
			if sawUpgraded {
				best = completed
				found = true
				return false
			}
			reset()
		case strings.Contains(message, "[PACMAN] Running "):
			// A command boundary means the completed transaction's start was
			// not a full upgrade. Never attribute a later -S install to it.
			reset()
		}
		return true
	})
	return best, found
}

// parsePacmanLog is the forward parser used by the unit tests and by callers
// that already have a bounded buffer. Only a transaction opened by
// `starting full system upgrade` and closed by `transaction completed` counts.
func parsePacmanLog(data []byte) (time.Time, bool) {
	var best time.Time
	found := false
	inTransaction := false
	upgradedInTransaction := false

	scanLines(data, func(line string) {
		timestamp, message, ok := splitPacmanLine(line)
		if !ok {
			return
		}
		switch {
		case strings.Contains(message, "[PACMAN] Running "):
			inTransaction = false
			upgradedInTransaction = false
		case strings.Contains(message, "[PACMAN] starting full system upgrade"):
			inTransaction = true
			upgradedInTransaction = false
		case inTransaction && strings.Contains(message, "[ALPM] upgraded "):
			upgradedInTransaction = true
		case inTransaction && strings.Contains(message, "[ALPM] transaction completed"):
			if upgradedInTransaction {
				best = timestamp
				found = true
			}
			inTransaction = false
			upgradedInTransaction = false
		}
	})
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

// scanBackwardLines visits complete lines from the end of path towards the
// start. Memory stays proportional to one chunk plus the current line.
func scanBackwardLines(path string, chunkSize, maxScan int64, visit func(string) bool) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	position := info.Size()
	if position == 0 {
		return nil
	}
	if chunkSize <= 0 {
		chunkSize = archChunkSize
	}
	if maxScan <= 0 {
		maxScan = position
	}

	scanned := int64(0)
	var carry []byte
	for position > 0 && scanned < maxScan {
		readSize := chunkSize
		if readSize > position {
			readSize = position
		}
		if remaining := maxScan - scanned; readSize > remaining {
			readSize = remaining
		}
		if readSize <= 0 {
			break
		}
		start := position - readSize
		chunk := make([]byte, readSize)
		if _, err := file.ReadAt(chunk, start); err != nil && err != io.EOF {
			return err
		}

		combined := make([]byte, 0, len(chunk)+len(carry))
		combined = append(combined, chunk...)
		combined = append(combined, carry...)

		lastProcessed := len(combined)
		for index := len(combined) - 1; index >= 0; index-- {
			if combined[index] != '\n' {
				continue
			}
			line := combined[index+1 : lastProcessed]
			if len(line) > 0 && !visit(string(line)) {
				return nil
			}
			lastProcessed = index
		}
		carry = append(carry[:0], combined[:lastProcessed]...)
		if maxCarry := int(chunkSize); len(carry) > maxCarry {
			// An absurdly long line must not grow the carry beyond one chunk.
			carry = carry[len(carry)-maxCarry:]
		}
		scanned += readSize
		position = start
	}
	if position == 0 && len(carry) > 0 {
		visit(string(carry))
	}
	return nil
}
