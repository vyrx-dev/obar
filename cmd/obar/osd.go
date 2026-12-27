package main

import (
	"sort"

	"github.com/vyrx-dev/obar/internal/osd"
)

// outputFallback is the last tier of output resolution when neither the
// focused output nor the last pointer-entered output is available.
type outputFallback int

const (
	// fallbackSoleOutput resolves only when exactly one output exists. The
	// OSD uses it: with several outputs and no answer it draws nothing rather
	// than guessing a screen.
	fallbackSoleOutput outputFallback = iota
	// fallbackFirstOutput resolves the first output in connector order. The
	// wallpaper picker uses it so `obar --wall` always opens somewhere.
	fallbackFirstOutput
)

// resolveOutput picks one output: the focused output, then the last output the
// pointer entered, then the requested final tier. names must be unique.
func resolveOutput(names []string, focused, lastEntered string, fallback outputFallback) (string, bool) {
	if len(names) == 0 {
		return "", false
	}
	has := func(name string) bool {
		for _, candidate := range names {
			if candidate == name {
				return true
			}
		}
		return false
	}
	if focused != "" && has(focused) {
		return focused, true
	}
	if lastEntered != "" && has(lastEntered) {
		return lastEntered, true
	}
	if fallback == fallbackFirstOutput {
		sorted := append([]string(nil), names...)
		sort.Strings(sorted)
		return sorted[0], true
	}
	if len(names) == 1 {
		return names[0], true
	}
	return "", false
}

// selectOSDOutput picks the one output a capsule appears on: the workspace
// backend's focused output, then the last output the pointer entered, then the
// sole output. With several outputs and no answer it returns false; obar never
// draws the OSD on every output.
func selectOSDOutput(names []string, focused, lastEntered string) (string, bool) {
	return resolveOutput(names, focused, lastEntered, fallbackSoleOutput)
}

// osdTargets narrows the available bars to the single resolved target.
func osdTargets(available []osd.Target, focused, lastEntered string) []osd.Target {
	names := make([]string, 0, len(available))
	for _, target := range available {
		if name := target.Info.DisplayName; name != "" {
			names = append(names, name)
		}
	}
	name, ok := selectOSDOutput(names, focused, lastEntered)
	if !ok {
		return nil
	}
	for _, target := range available {
		if target.Info.DisplayName == name {
			return []osd.Target{target}
		}
	}
	return nil
}

// postOSDHide forwards one auto-hide generation to the main loop. The send
// blocks: the timer goroutine has nothing else to do, and dropping the current
// generation would leave the capsule mapped with no timer. A stale generation
// may fill the one-slot buffer first; the main loop drains and ignores it, then
// receives the current one.
func postOSDHide(hides chan<- uint64, sequence uint64) { hides <- sequence }
