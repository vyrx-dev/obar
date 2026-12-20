package settings

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// watchDebounce coalesces a burst of directory events into one reload signal.
const watchDebounce = 60 * time.Millisecond

// Watch observes the config directory containing layout.json and reports
// completed replaces or writes to that one basename. A missing config
// directory is created first so the inotify watch can be installed before the
// caller performs its startup load and seed. The returned channel is buffered
// to one wakeup and never blocks the watcher; close is idempotent and waits
// for the watcher goroutine to exit.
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
			if inotifyLayoutEvent(buffer[:n], descriptor, base) {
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

// inotifyLayoutEvent reports whether one read buffer contains a completed write
// or rename of the watched basename, or an inotify queue overflow.
func inotifyLayoutEvent(buffer []byte, descriptor int, base string) bool {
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

// LoadReload reads the current settings file for a live reload. Unlike Load, a
// missing or malformed file is an error so the caller keeps its last good
// values. Known settings and module rows are validated strictly; unknown keys
// are tolerated and omitted known keys use their defaults. Configuration writes
// are serialized through the same updateMu as saves so a read never observes a
// half-finished in-place update from this process.
func LoadReload() (Values, error) {
	updateMu.Lock()
	defer updateMu.Unlock()

	path, err := Path()
	if err != nil {
		return Values{TimerProgress: true}, err
	}
	document, err := read(path)
	if err != nil {
		return Values{TimerProgress: true}, err
	}
	if err := validateReloadDocument(document); err != nil {
		return Values{TimerProgress: true}, err
	}
	return valuesFromDocument(document), nil
}

func validateReloadDocument(document map[string]any) error {
	if document == nil {
		return fmt.Errorf("settings: layout must be a JSON object")
	}
	for key, raw := range document {
		switch key {
		case "settings":
			settings, ok := raw.(map[string]any)
			if !ok {
				return fmt.Errorf("settings: settings is not an object")
			}
			if err := validateReloadSettings(settings); err != nil {
				return err
			}
		case "modules":
			list, ok := raw.([]any)
			if !ok {
				return fmt.Errorf("settings: modules is not an array")
			}
			if err := validateReloadModules(list); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateReloadSettings(settings map[string]any) error {
	document := map[string]any{"settings": settings}
	for key, raw := range settings {
		switch key {
		case "mediaPlayer", "wallpaperDir":
			if _, ok := raw.(string); !ok {
				return fmt.Errorf("settings: settings.%s is not a string", key)
			}
		case "textModules":
			if _, err := validateReloadStringArray(key, raw); err != nil {
				return err
			}
		case "barPosition":
			if err := validateReloadEnum(key, raw, barPositionSetting(document)); err != nil {
				return err
			}
		case "trayMode":
			if err := validateReloadEnum(key, raw, trayModeSetting(document)); err != nil {
				return err
			}
		case "surfaceOpacity":
			if err := validateReloadEnum(key, raw, surfaceOpacitySetting(document)); err != nil {
				return err
			}
		case "workspaceStyle":
			if err := validateReloadEnum(key, raw, workspaceStyleSetting(document)); err != nil {
				return err
			}
		case "notifyPosition", "osdPosition":
			if err := validateReloadEnum(key, raw, overlayPositionSetting(document, key)); err != nil {
				return err
			}
		case "mediaCompact", "timerProgress":
			if _, ok := raw.(bool); !ok {
				return fmt.Errorf("settings: settings.%s is not a boolean", key)
			}
		case "borderRadius":
			if err := validateReloadBorderRadius(raw); err != nil {
				return err
			}
		case "diskPaths":
			list, err := validateReloadStringArray(key, raw)
			if err != nil {
				return err
			}
			if len(list) > MaxDiskPaths {
				return fmt.Errorf("settings: settings.diskPaths has more than %d entries", MaxDiskPaths)
			}
		}
	}
	return nil
}

func validateReloadEnum(key string, raw any, allowed string) error {
	value, ok := raw.(string)
	if !ok {
		return fmt.Errorf("settings: settings.%s is not a string", key)
	}
	if allowed == "" || value != allowed {
		return fmt.Errorf("settings: settings.%s has an invalid value", key)
	}
	return nil
}

func validateReloadStringArray(key string, raw any) ([]any, error) {
	list, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("settings: settings.%s is not an array", key)
	}
	for index, entry := range list {
		if _, ok := entry.(string); !ok {
			return nil, fmt.Errorf("settings: settings.%s[%d] is not a string", key, index)
		}
	}
	return list, nil
}

func validateReloadBorderRadius(raw any) error {
	value, ok := raw.(float64)
	if !ok {
		return fmt.Errorf("settings: settings.borderRadius is not a number")
	}
	if math.IsNaN(value) || math.IsInf(value, 0) || math.Trunc(value) != value {
		return fmt.Errorf("settings: settings.borderRadius is not an integer")
	}
	if value < 0 || value > float64(BorderRadiusMax) {
		return fmt.Errorf("settings: settings.borderRadius is out of range 0..%d", BorderRadiusMax)
	}
	return nil
}

func validateReloadModules(list []any) error {
	for index, entry := range list {
		row, ok := entry.(map[string]any)
		if !ok {
			return fmt.Errorf("settings: modules[%d] is not an object", index)
		}
		rawID, present := row["id"]
		if !present {
			return fmt.Errorf("settings: modules[%d].id is missing", index)
		}
		id, ok := rawID.(string)
		if !ok || id == "" {
			return fmt.Errorf("settings: modules[%d].id is not a non-empty string", index)
		}
		if !ValidModule(migrateModuleID(id)) {
			return fmt.Errorf("settings: modules[%d].id is unknown", index)
		}
		for key, raw := range row {
			switch key {
			case "enabled":
				if _, ok := raw.(bool); !ok {
					return fmt.Errorf("settings: modules[%d].enabled is not a boolean", index)
				}
			case "section":
				section, ok := raw.(string)
				if !ok {
					return fmt.Errorf("settings: modules[%d].section is not a string", index)
				}
				if !validSection(Section(section)) {
					return fmt.Errorf("settings: modules[%d].section has an invalid value", index)
				}
			case "order":
				order, ok := raw.(float64)
				if !ok {
					return fmt.Errorf("settings: modules[%d].order is not a number", index)
				}
				if math.IsNaN(order) || math.IsInf(order, 0) || math.Trunc(order) != order {
					return fmt.Errorf("settings: modules[%d].order is not an integer", index)
				}
				if order < 0 || order > math.MaxInt32 {
					return fmt.Errorf("settings: modules[%d].order is out of range", index)
				}
			}
		}
	}
	return nil
}
