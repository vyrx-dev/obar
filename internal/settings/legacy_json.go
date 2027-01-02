package settings

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
)

// readLegacyJSON reads a legacy layout.json file and decodes it into Values so
// existing users migrate seamlessly to config.toml on startup or first save.
func readLegacyJSON(path string) (Values, error) {
	file, err := os.Open(path)
	if err != nil {
		return Values{TimerProgress: true}, err
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, maxConfigFileBytes+1))
	if err != nil {
		return Values{TimerProgress: true}, err
	}
	if len(data) > maxConfigFileBytes {
		return Values{TimerProgress: true}, fmt.Errorf("settings: layout file is too large")
	}
	var document map[string]any
	if err := json.Unmarshal(data, &document); err != nil {
		return Values{TimerProgress: true}, fmt.Errorf("settings: parse legacy layout.json: %w", err)
	}
	if document == nil {
		return valuesFromLegacyDocument(map[string]any{}), nil
	}
	return valuesFromLegacyDocument(document), nil
}

func valuesFromLegacyDocument(document map[string]any) Values {
	settingsObj, _ := document["settings"].(map[string]any)
	str := func(key string) string {
		if settingsObj == nil {
			return ""
		}
		v, _ := settingsObj[key].(string)
		return v
	}
	boolVal := func(key string, fallback bool) bool {
		if settingsObj == nil {
			return fallback
		}
		v, ok := settingsObj[key].(bool)
		if !ok {
			return fallback
		}
		return v
	}

	barPos := str("barPosition")
	if barPos != BarPositionTop && barPos != BarPositionBottom {
		barPos = ""
	}
	trayMode := str("trayMode")
	if trayMode != TrayModeNormal && trayMode != TrayModeDrawer {
		trayMode = ""
	}
	opacity := str("surfaceOpacity")
	if opacity != SurfaceOpacityOpaque && opacity != SurfaceOpacityDimmed {
		opacity = SurfaceOpacityDimmed
	}
	wsStyle := str("workspaceStyle")
	if wsStyle != WorkspaceStyleNumbers && wsStyle != WorkspaceStylePills {
		wsStyle = WorkspaceStylePills
	}
	overlayPos := func(key string) string {
		v := str(key)
		if v == OverlayPositionAuto || v == OverlayPositionTop || v == OverlayPositionBottom {
			return v
		}
		return ""
	}

	var radius *int
	if settingsObj != nil {
		if raw, ok := settingsObj["borderRadius"].(float64); ok && !math.IsNaN(raw) && !math.IsInf(raw, 0) && raw >= 0 && math.Trunc(raw) == raw {
			r := int(raw)
			if r > BorderRadiusMax {
				r = BorderRadiusMax
			}
			radius = &r
		}
	}

	var textModules []string
	if settingsObj != nil {
		if list, ok := settingsObj["textModules"].([]any); ok {
			ids := make([]string, 0, len(list))
			for _, item := range list {
				if s, ok := item.(string); ok {
					ids = append(ids, s)
				}
			}
			textModules = canonicalTextModules(ids)
		}
	}

	diskPaths, diskPathsSet := defaultDiskPaths(), false
	if settingsObj != nil {
		if list, ok := settingsObj["diskPaths"].([]any); ok {
			paths := make([]string, 0, len(list))
			for _, item := range list {
				if s, ok := item.(string); ok {
					paths = append(paths, s)
				}
			}
			diskPaths, diskPathsSet = canonicalDiskPaths(paths), true
		}
	}

	modules := normalizeModules(nil)
	if list, ok := document["modules"].([]any); ok {
		parsed := make([]Module, 0, len(list))
		for _, entry := range list {
			obj, ok := entry.(map[string]any)
			if !ok {
				continue
			}
			id, _ := obj["id"].(string)
			id = migrateModuleID(id)
			if !ValidModule(id) {
				continue
			}
			enabled := true
			if b, ok := obj["enabled"].(bool); ok {
				enabled = b
			}
			sec, _ := obj["section"].(string)
			order := 0
			if f, ok := obj["order"].(float64); ok {
				order = int(f)
			}
			parsed = append(parsed, Module{
				ID:      id,
				Enabled: enabled,
				Section: Section(sec),
				Order:   order,
			})
		}
		modules = normalizeModules(parsed)
	}

	return Values{
		MediaPlayer:    str("mediaPlayer"),
		WallpaperDir:   strings.TrimSpace(str("wallpaperDir")),
		TextModules:    textModules,
		BarPosition:    barPos,
		TrayMode:       trayMode,
		SurfaceOpacity: opacity,
		MediaCompact:   boolVal("mediaCompact", false),
		TimerProgress:  boolVal("timerProgress", true),
		NotifyPosition: overlayPos("notifyPosition"),
		OSDPosition:    overlayPos("osdPosition"),
		BorderRadius:   radius,
		DiskPaths:      diskPaths,
		DiskPathsSet:   diskPathsSet,
		WorkspaceStyle: wsStyle,
		Modules:        modules,
	}
}
