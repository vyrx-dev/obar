package lastupdate

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// latestVoidUpgrade scans the newest xbps package database and returns the
// maximum install-date. Repodata files are never considered.
func latestVoidUpgrade(dir string) (time.Time, bool) {
	if dir == "" {
		return time.Time{}, false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return time.Time{}, false
	}

	type candidate struct {
		path    string
		modTime time.Time
	}
	var files []candidate
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, "pkgdb-") ||
			!strings.HasSuffix(name, ".plist") || strings.Contains(name, "-repodata") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, candidate{path: filepath.Join(dir, name), modTime: info.ModTime()})
	}
	if len(files) == 0 {
		return time.Time{}, false
	}
	sort.SliceStable(files, func(i, j int) bool {
		if files[i].modTime.Equal(files[j].modTime) {
			return files[i].path > files[j].path
		}
		return files[i].modTime.After(files[j].modTime)
	})

	file, err := os.Open(files[0].path)
	if err != nil {
		return time.Time{}, false
	}
	defer file.Close()
	return parseVoidPkgDB(file)
}

// parseVoidPkgDB streams the XML plist and returns the newest install-date.
// The key and its string value may sit on the same line or on adjacent lines.
func parseVoidPkgDB(reader io.Reader) (time.Time, bool) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	var best time.Time
	found := false
	expectValue := false
	pending := ""

	scan := func(line string) {
		if strings.Contains(line, "<key>install-date</key>") {
			expectValue = true
			pending = ""
		}
		if !expectValue {
			return
		}
		if start := strings.Index(line, "<string>"); start >= 0 {
			pending += line[start+len("<string>"):]
		}
		if pending == "" {
			return
		}
		end := strings.Index(pending, "</string>")
		if end < 0 {
			return
		}
		value := pending[:end]
		expectValue = false
		pending = ""
		timestamp, ok := parseVoidDate(value)
		if !ok {
			return
		}
		if !found || timestamp.After(best) {
			best = timestamp
			found = true
		}
	}

	for scanner.Scan() {
		scan(scanner.Text())
	}
	return best, found
}

func parseVoidDate(value string) (time.Time, bool) {
	value = strings.TrimSpace(value)
	layouts := []struct {
		layout   string
		location *time.Location
	}{
		{"2006-01-02 15:04:05 MST", time.UTC},
		{"2006-01-02 15:04 MST", time.UTC},
		{"2006-01-02 15:04:05 -0700", time.UTC},
		{"2006-01-02 15:04 -0700", time.UTC},
		{"2006-01-02 15:04:05", time.Local},
		{"2006-01-02 15:04", time.Local},
	}
	for _, candidate := range layouts {
		if parsed, err := time.ParseInLocation(candidate.layout, value, candidate.location); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}
