package main

import (
	"sort"

	"github.com/vyrx-dev/obar/internal/osd"
)

// selectOSDOutput picks the one output a capsule appears on: niri's focused
// output, then the last output the pointer entered, then the sole output. With
// several outputs and no answer it returns false; obar never draws the OSD on
// every output.
func selectOSDOutput(names []string, focused, lastEntered string) (string, bool) {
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
	if len(names) == 1 {
		return names[0], true
	}
	return "", false
}

// osdTargets narrows the available bars to the single focused target.
func osdTargets(available []osd.Target, focused, lastEntered string) []osd.Target {
	names := make([]string, 0, len(available))
	byName := make(map[string]osd.Target, len(available))
	for _, target := range available {
		name := target.Info.DisplayName
		if name == "" {
			continue
		}
		names = append(names, name)
		byName[name] = target
	}
	sort.Strings(names)
	name, ok := selectOSDOutput(names, focused, lastEntered)
	if !ok {
		return nil
	}
	return []osd.Target{byName[name]}
}
