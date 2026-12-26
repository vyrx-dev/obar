package settings

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// watchDebounce coalesces a burst of directory events into one reload signal.
const watchDebounce = 60 * time.Millisecond

// Watch observes the config directory containing config.toml and reports
// completed replaces or writes to that one basename. A missing config
// directory is created first so the inotify watch can be installed before the
// caller performs its startup load and seed.
func Watch() (<-chan struct{}, func(), error) {
	path, err := Path()
	if err != nil {
		return nil, nil, err
	}
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return nil, nil, fmt.Errorf("settings: create config directory for watch: %w", err)
	}

	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	if err != nil {
		return nil, nil, fmt.Errorf("settings: inotify init: %w", err)
	}
	descriptor, err := unix.InotifyAddWatch(fd, directory, unix.IN_CLOSE_WRITE|unix.IN_MOVED_TO)
	if err != nil {
		_ = unix.Close(fd)
		return nil, nil, fmt.Errorf("settings: watch config directory: %w", err)
	}
	file := os.NewFile(uintptr(fd), "obar-settings-watch")
	if file == nil {
		_ = unix.Close(fd)
		return nil, nil, fmt.Errorf("settings: wrap watch descriptor")
	}

	base := filepath.Base(path)
	updates := make(chan struct{}, 1)
	var wait sync.WaitGroup
	wait.Add(1)
	go func() {
		defer wait.Done()
		buffer := make([]byte, 4096)
		for {
			n, err := file.Read(buffer)
			if errors.Is(err, os.ErrDeadlineExceeded) {
				_ = file.SetReadDeadline(time.Time{})
				select {
				case updates <- struct{}{}:
				default:
				}
				continue
			}
			if err != nil || n <= 0 {
				return
			}
			if inotifyConfigEvent(buffer[:n], descriptor, base) {
				_ = file.SetReadDeadline(time.Now().Add(watchDebounce))
			}
		}
	}()

	var closeOnce sync.Once
	closeWatch := func() {
		closeOnce.Do(func() {
			_ = file.Close()
			wait.Wait()
		})
	}
	return updates, closeWatch, nil
}

func inotifyConfigEvent(buffer []byte, descriptor int, base string) bool {
	const header = unix.SizeofInotifyEvent
	for offset := 0; offset+header <= len(buffer); {
		wd := int(int32(binary.NativeEndian.Uint32(buffer[offset : offset+4])))
		mask := binary.NativeEndian.Uint32(buffer[offset+4 : offset+8])
		length := int(binary.NativeEndian.Uint32(buffer[offset+12 : offset+16]))
		nameStart := offset + header
		nameEnd := nameStart + length
		if length < 0 || nameEnd > len(buffer) {
			return false
		}
		name := strings.TrimRight(string(buffer[nameStart:nameEnd]), "\x00")
		offset = nameEnd

		if mask&unix.IN_Q_OVERFLOW != 0 {
			return true
		}
		if wd != descriptor {
			continue
		}
		if mask&(unix.IN_CLOSE_WRITE|unix.IN_MOVED_TO) == 0 {
			continue
		}
		if name == base {
			return true
		}
	}
	return false
}

// LoadReload reads config.toml for a live reload. A missing or malformed file
// is an error so the caller keeps its last good values. Known settings and
// module lists are validated strictly; unknown keys and sections are tolerated.
func LoadReload() (Values, error) {
	updateMu.Lock()
	defer updateMu.Unlock()

	path, err := Path()
	if err != nil {
		return Values{TimerProgress: true}, err
	}
	raw, err := readRawFile(path)
	if err != nil {
		return Values{TimerProgress: true}, err
	}
	doc, err := parseTOMLMap(raw)
	if err != nil {
		return Values{TimerProgress: true}, err
	}
	if err := validateReloadTOML(doc); err != nil {
		return Values{TimerProgress: true}, err
	}
	return valuesFromTOML(doc), nil
}

func validateReloadTOML(doc map[string]any) error {
	if raw, ok := doc["bar"]; ok {
		tbl, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("settings: [bar] must be a table")
		}
		for key, val := range tbl {
			switch key {
			case "position":
				if err := validateReloadChoice("bar.position", val, BarPositionTop, BarPositionBottom); err != nil {
					return err
				}
			case "surface_opacity":
				if err := validateReloadChoice("bar.surface_opacity", val, SurfaceOpacityOpaque, SurfaceOpacityDimmed); err != nil {
					return err
				}
			case "workspace_style":
				if err := validateReloadChoice("bar.workspace_style", val, WorkspaceStyleNumbers, WorkspaceStylePills); err != nil {
					return err
				}
			case "tray_mode":
				if err := validateReloadChoice("bar.tray_mode", val, TrayModeNormal, TrayModeDrawer); err != nil {
					return err
				}
			case "border_radius":
				v, ok := val.(int64)
				if !ok {
					return fmt.Errorf("settings: bar.border_radius must be an integer")
				}
				if v < 0 || v > int64(BorderRadiusMax) {
					return fmt.Errorf("settings: bar.border_radius is out of range 0..%d", BorderRadiusMax)
				}
			}
		}
	}

	if raw, ok := doc["overlays"]; ok {
		tbl, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("settings: [overlays] must be a table")
		}
		for _, key := range []string{"notify_position", "osd_position"} {
			if val, present := tbl[key]; present {
				if err := validateReloadChoice("overlays."+key, val, OverlayPositionAuto, OverlayPositionTop, OverlayPositionBottom); err != nil {
					return err
				}
			}
		}
	}

	if raw, ok := doc["modules"]; ok {
		tbl, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("settings: [modules] must be a table")
		}
		for _, col := range []string{"left", "center", "right"} {
			if val, present := tbl[col]; present {
				list, err := validateReloadStrings("modules."+col, val)
				if err != nil {
					return err
				}
				for idx, id := range list {
					if !ValidModule(migrateModuleID(id)) {
						return fmt.Errorf("settings: modules.%s[%d] %q is unknown", col, idx, id)
					}
				}
			}
		}
		if val, present := tbl["text"]; present {
			if _, err := validateReloadStrings("modules.text", val); err != nil {
				return err
			}
		}
		if val, present := tbl["labels"]; present {
			if _, err := validateReloadStrings("modules.labels", val); err != nil {
				return err
			}
		}
		if val, present := tbl["hidden"]; present {
			if _, err := validateReloadStrings("modules.hidden", val); err != nil {
				return err
			}
		}
	}

	if raw, ok := doc["media"]; ok {
		tbl, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("settings: [media] must be a table")
		}
		if val, present := tbl["player"]; present {
			if _, ok := val.(string); !ok {
				return fmt.Errorf("settings: media.player must be a string")
			}
		}
		if val, present := tbl["compact"]; present {
			if _, ok := val.(bool); !ok {
				return fmt.Errorf("settings: media.compact must be a boolean")
			}
		}
	}

	if raw, ok := doc["timer"]; ok {
		tbl, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("settings: [timer] must be a table")
		}
		if val, present := tbl["progress"]; present {
			if _, ok := val.(bool); !ok {
				return fmt.Errorf("settings: timer.progress must be a boolean")
			}
		}
	}

	if raw, ok := doc["disk"]; ok {
		tbl, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("settings: [disk] must be a table")
		}
		if val, present := tbl["paths"]; present {
			list, err := validateReloadStrings("disk.paths", val)
			if err != nil {
				return err
			}
			if len(list) > MaxDiskPaths {
				return fmt.Errorf("settings: disk.paths has more than %d entries", MaxDiskPaths)
			}
		}
	}

	if raw, ok := doc["wallpaper"]; ok {
		tbl, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("settings: [wallpaper] must be a table")
		}
		if val, present := tbl["dir"]; present {
			if _, ok := val.(string); !ok {
				return fmt.Errorf("settings: wallpaper.dir must be a string")
			}
		}
	}

	return nil
}

func validateReloadChoice(field string, raw any, allowed ...string) error {
	s, ok := raw.(string)
	if !ok {
		return fmt.Errorf("settings: %s must be a string", field)
	}
	for _, option := range allowed {
		if s == option {
			return nil
		}
	}
	return fmt.Errorf("settings: %s has invalid value %q", field, s)
}

func validateReloadStrings(field string, raw any) ([]string, error) {
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("settings: %s must be an array", field)
	}
	out := make([]string, 0, len(list))
	for idx, item := range list {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("settings: %s[%d] must be a string", field, idx)
		}
		out = append(out, s)
	}
	return out, nil
}
