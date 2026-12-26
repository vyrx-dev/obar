package settings

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/vyrx-dev/obar/internal/wallpaper"
)

type tomlPatch struct {
	section string
	key     string
	value   string
}

func formatTOMLString(s string) string {
	return strconv.Quote(s)
}

func formatTOMLBool(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

func formatTOMLInt(v int) string {
	return strconv.Itoa(v)
}

func formatTOMLStringArray(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	var b strings.Builder
	b.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(strconv.Quote(item))
	}
	b.WriteByte(']')
	return b.String()
}

// DefaultConfigTOML renders a clean, commented config.toml for the shipped
// defaults.
func DefaultConfigTOML() string {
	return renderTOML(defaultValues())
}

func defaultValues() Values {
	radius := 0
	return Values{
		MediaPlayer:    "",
		WallpaperDir:   wallpaper.DefaultConfigDir(),
		TextModules:    nil,
		LabelModules:   nil,
		BarPosition:    BarPositionBottom,
		TrayMode:       TrayModeDrawer,
		SurfaceOpacity: SurfaceOpacityOpaque,
		MediaCompact:   false,
		TimerProgress:  true,
		NotifyPosition: OverlayPositionAuto,
		OSDPosition:    OverlayPositionAuto,
		BorderRadius:   &radius,
		DiskPaths:      defaultDiskPaths(),
		DiskPathsSet:   true,
		WorkspaceStyle: WorkspaceStyleNumbers,
		Modules:        DefaultModules(),
	}
}

func splitModulesForTOML(modules []Module) (left, center, right, hidden []string) {
	normalized := normalizeModules(modules)
	for _, m := range normalized {
		if !m.Enabled {
			if m.Section != defaultSection(m.ID) {
				hidden = append(hidden, string(m.Section)+":"+m.ID)
			}
			continue
		}
		switch m.Section {
		case SectionLeft:
			left = append(left, m.ID)
		case SectionCenter:
			center = append(center, m.ID)
		default:
			right = append(right, m.ID)
		}
	}
	return left, center, right, hidden
}

func renderTOML(v Values) string {
	pos := v.BarPosition
	if pos != BarPositionTop && pos != BarPositionBottom {
		pos = BarPositionBottom
	}
	opacity := v.SurfaceOpacity
	if opacity != SurfaceOpacityOpaque && opacity != SurfaceOpacityDimmed {
		opacity = SurfaceOpacityOpaque
	}
	radius := 0
	if v.BorderRadius != nil {
		radius = *v.BorderRadius
	}
	wsStyle := v.WorkspaceStyle
	if wsStyle != WorkspaceStyleNumbers && wsStyle != WorkspaceStylePills {
		wsStyle = WorkspaceStyleNumbers
	}
	trayMode := v.TrayMode
	if trayMode != TrayModeNormal && trayMode != TrayModeDrawer {
		trayMode = TrayModeDrawer
	}
	notifyPos := v.NotifyPosition
	if notifyPos != OverlayPositionAuto && notifyPos != OverlayPositionTop && notifyPos != OverlayPositionBottom {
		notifyPos = OverlayPositionAuto
	}
	osdPos := v.OSDPosition
	if osdPos != OverlayPositionAuto && osdPos != OverlayPositionTop && osdPos != OverlayPositionBottom {
		osdPos = OverlayPositionAuto
	}
	wallpaperDir := strings.TrimSpace(v.WallpaperDir)
	if wallpaperDir == "" {
		wallpaperDir = wallpaper.DefaultConfigDir()
	}
	diskPaths := v.DiskPaths
	if !v.DiskPathsSet {
		diskPaths = defaultDiskPaths()
	}
	modules := v.Modules
	if len(modules) == 0 {
		modules = DefaultModules()
	}
	left, center, right, hidden := splitModulesForTOML(modules)
	textMods := canonicalTextModules(v.TextModules)
	labelMods := canonicalLabelModules(v.LabelModules)

	var b strings.Builder
	b.WriteString("# obar configuration\n")
	b.WriteString("# Changes apply automatically when you save this file.\n\n")

	b.WriteString("[bar]\n")
	writeCommentedLine(&b, "position = "+formatTOMLString(pos), `"top" or "bottom"`)
	writeCommentedLine(&b, "surface_opacity = "+formatTOMLString(opacity), `"opaque" or "dim" (translucent)`)
	writeCommentedLine(&b, "border_radius = "+formatTOMLInt(radius), "Menu corners, 0–16 px (0 = square)")
	writeCommentedLine(&b, "workspace_style = "+formatTOMLString(wsStyle), `"numbers" or "pills"`)
	writeCommentedLine(&b, "tray_mode = "+formatTOMLString(trayMode), `"normal" (always visible) or "drawer" (expand on hover)`)
	b.WriteByte('\n')

	b.WriteString("[overlays]\n")
	b.WriteString("# \"auto\" follows the edge opposite the bar. Use \"top\" or \"bottom\" to pin an overlay.\n")
	writeCommentedLine(&b, "notify_position = "+formatTOMLString(notifyPos), "Notifications")
	writeCommentedLine(&b, "osd_position = "+formatTOMLString(osdPos), "Volume and brightness")
	b.WriteByte('\n')

	b.WriteString("[modules]\n")
	b.WriteString("# Add, remove or reorder module IDs in each section.\n")
	b.WriteString("# Available modules:\n")
	b.WriteString("#   workspaces, media, recording, tray, updates, cpu, memory, disk,\n")
	b.WriteString("#   ai, github, bluetooth, wifi, volume, battery, clock\n")
	fmt.Fprintf(&b, "left = %s\n", formatTOMLStringArray(left))
	fmt.Fprintf(&b, "center = %s\n", formatTOMLStringArray(center))
	fmt.Fprintf(&b, "right = %s\n\n", formatTOMLStringArray(right))
	b.WriteString("# Right-click to show a value or name beside an icon.\n")
	b.WriteString("# Supports cpu, memory, disk, ai, updates, github, bluetooth, wifi and battery.\n")
	writeCommentedLine(&b, "labels = "+formatTOMLStringArray(labelMods), `Example: ["cpu", "wifi", "battery"]`)
	b.WriteByte('\n')
	b.WriteString("# Middle-click to replace an icon with text. Also supports volume.\n")
	writeCommentedLine(&b, "text = "+formatTOMLStringArray(textMods), `Example: ["memory", "volume"]`)
	if len(hidden) > 0 {
		fmt.Fprintf(&b, "hidden = %s\n", formatTOMLStringArray(hidden))
	}
	b.WriteByte('\n')

	b.WriteString("[media]\n")
	writeCommentedLine(&b, `player = `+formatTOMLString(v.MediaPlayer), `Empty = automatic, or an MPRIS player such as "spotify"`)
	writeCommentedLine(&b, "compact = "+formatTOMLBool(v.MediaCompact), "true = icon only, false = icon and title")
	b.WriteByte('\n')

	b.WriteString("[timer]\n")
	writeCommentedLine(&b, "progress = "+formatTOMLBool(v.TimerProgress), "true = show progress along the bar, false = hide it")
	b.WriteByte('\n')

	b.WriteString("[disk]\n")
	b.WriteString("# Up to six folders or mount points. Use [] to disable folder scanning.\n")
	fmt.Fprintf(&b, "paths = %s\n\n", formatTOMLStringArray(diskPaths))

	b.WriteString("[wallpaper]\n")
	b.WriteString("# Directory scanned by the wallpaper picker.\n")
	fmt.Fprintf(&b, "dir = %s\n", formatTOMLString(wallpaperDir))

	return b.String()
}

func writeCommentedLine(b *strings.Builder, assignment, comment string) {
	const commentColumn = 28
	b.WriteString(assignment)
	pad := commentColumn - len(assignment)
	if pad < 1 {
		pad = 1
	}
	b.WriteString(strings.Repeat(" ", pad))
	b.WriteString("# ")
	b.WriteString(comment)
	b.WriteByte('\n')
}

// patchTOML surgically updates or inserts section/key entries in TOML text
// while preserving all user comments, blank lines, formatting, and unknown
// sections/keys verbatim.
func patchTOML(content string, patches []tomlPatch) string {
	if len(patches) == 0 {
		return content
	}
	// Normalize CRLF -> LF internally.
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	hadTrailingNL := strings.HasSuffix(normalized, "\n")
	trimmed := strings.TrimSuffix(normalized, "\n")
	var lines []string
	if trimmed != "" {
		lines = strings.Split(trimmed, "\n")
	}

	for _, patch := range patches {
		lines = applyOneTOMLPatch(lines, patch)
	}

	out := strings.Join(lines, "\n")
	if out != "" && (hadTrailingNL || len(lines) > 0) {
		out += "\n"
	}
	return out
}

type multilineQuote uint8

const (
	mlNone multilineQuote = iota
	mlBasic
	mlLiteral
)

func applyOneTOMLPatch(lines []string, patch tomlPatch) []string {
	sectionStart := -1
	sectionEnd := len(lines)
	currentSection := ""
	ml := mlNone

	for i := 0; i < len(lines); i++ {
		if ml != mlNone {
			ml = advanceMultilineState(lines[i], ml)
			continue
		}
		if sec, ok := parseTOMLSectionHeader(lines[i]); ok {
			if sectionStart >= 0 && currentSection == patch.section {
				sectionEnd = i
				break
			}
			currentSection = sec
			if sec == patch.section && sectionStart < 0 {
				sectionStart = i
			}
			continue
		}
		ml = advanceMultilineState(lines[i], mlNone)
	}

	if sectionStart < 0 {
		if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
			lines = append(lines, "")
		}
		lines = append(lines, "["+patch.section+"]", patch.key+" = "+patch.value)
		return lines
	}

	// Scan inside [sectionStart+1, sectionEnd) for the target key, skipping
	// any continuation lines belonging to multiline strings or arrays.
	ml = mlNone
	for i := sectionStart + 1; i < sectionEnd; i++ {
		if ml != mlNone {
			ml = advanceMultilineState(lines[i], ml)
			continue
		}
		indent, rawKey, key, rest, ok := parseTOMLKeyLine(lines[i])
		if !ok {
			ml = advanceMultilineState(lines[i], mlNone)
			continue
		}
		endLine, comment := scanTOMLValueEnd(lines, i, sectionEnd, rest)
		if key == patch.key {
			replacement := indent + rawKey + " = " + patch.value + comment
			out := make([]string, 0, len(lines)-(endLine-i))
			out = append(out, lines[:i]...)
			out = append(out, replacement)
			out = append(out, lines[endLine+1:]...)
			return out
		}
		i = endLine
	}

	// Key not found in section: insert right after the last non-blank line
	// belonging to this section (so trailing blank lines before the next
	// section stay intact).
	insertAt := sectionStart + 1
	for i := sectionEnd - 1; i > sectionStart; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			insertAt = i + 1
			break
		}
	}
	newLine := patch.key + " = " + patch.value
	out := make([]string, 0, len(lines)+1)
	out = append(out, lines[:insertAt]...)
	out = append(out, newLine)
	out = append(out, lines[insertAt:]...)
	return out
}

func unquoteTOMLKeyToken(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	if strings.HasPrefix(raw, "\"") && strings.HasSuffix(raw, "\"") && len(raw) >= 2 {
		unq, err := strconv.Unquote(raw)
		if err != nil {
			return "", false
		}
		return unq, true
	}
	if strings.HasPrefix(raw, "'") && strings.HasSuffix(raw, "'") && len(raw) >= 2 {
		inner := raw[1 : len(raw)-1]
		if strings.ContainsRune(inner, '\'') {
			return "", false
		}
		return inner, true
	}
	if strings.ContainsAny(raw, " \t#\"'") {
		return "", false
	}
	return raw, true
}

func parseTOMLSectionHeader(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "[") {
		return "", false
	}
	if strings.HasPrefix(trimmed, "[[") {
		// Array-of-tables header still terminates any preceding [section].
		return "", true
	}
	// Scan for closing ']' outside quotes so quoted table names work.
	inBasic, inLiteral, escaped := false, false, false
	closeIdx := -1
	for i := 1; i < len(trimmed); i++ {
		ch := trimmed[i]
		if inBasic {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inBasic = false
			}
			continue
		}
		if inLiteral {
			if ch == '\'' {
				inLiteral = false
			}
			continue
		}
		switch ch {
		case '"':
			inBasic = true
		case '\'':
			inLiteral = true
		case ']':
			closeIdx = i
		}
		if closeIdx >= 0 {
			break
		}
	}
	if closeIdx < 0 {
		return "", false
	}
	after := strings.TrimSpace(trimmed[closeIdx+1:])
	if after != "" && !strings.HasPrefix(after, "#") {
		return "", false
	}
	name, ok := unquoteTOMLKeyToken(trimmed[1:closeIdx])
	if !ok {
		return "", false
	}
	return name, true
}

func parseTOMLKeyLine(line string) (indent, rawKey, key, rest string, ok bool) {
	trimmedLeft := strings.TrimLeft(line, " \t")
	if trimmedLeft == "" || strings.HasPrefix(trimmedLeft, "#") || strings.HasPrefix(trimmedLeft, "[") {
		return "", "", "", "", false
	}
	indent = line[:len(line)-len(trimmedLeft)]

	// Find '=' outside quotes so quoted keys containing '=' or spaces match.
	inBasic, inLiteral, escaped := false, false, false
	eq := -1
	for i := 0; i < len(trimmedLeft); i++ {
		ch := trimmedLeft[i]
		if inBasic {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inBasic = false
			}
			continue
		}
		if inLiteral {
			if ch == '\'' {
				inLiteral = false
			}
			continue
		}
		switch ch {
		case '"':
			inBasic = true
		case '\'':
			inLiteral = true
		case '#':
			return "", "", "", "", false
		case '=':
			eq = i
		}
		if eq >= 0 {
			break
		}
	}
	if eq <= 0 {
		return "", "", "", "", false
	}
	rawKey = strings.TrimSpace(trimmedLeft[:eq])
	key, ok = unquoteTOMLKeyToken(rawKey)
	if !ok {
		return "", "", "", "", false
	}
	return indent, rawKey, key, trimmedLeft[eq+1:], true
}

// advanceMultilineState scans one line starting from ml and returns the
// multiline string state at the end of that line.
func advanceMultilineState(s string, ml multilineQuote) multilineQuote {
	inBasic := false
	inLiteral := false
	escaped := false

	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ml == mlBasic {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' && i+2 < len(s) && s[i+1] == '"' && s[i+2] == '"' {
				// Consume up to 2 extra trailing quotes allowed inside """...""".
				run := 3
				for i+run < len(s) && s[i+run] == '"' {
					run++
				}
				i += run - 1
				ml = mlNone
			}
			continue
		}
		if ml == mlLiteral {
			if ch == '\'' && i+2 < len(s) && s[i+1] == '\'' && s[i+2] == '\'' {
				run := 3
				for i+run < len(s) && s[i+run] == '\'' {
					run++
				}
				i += run - 1
				ml = mlNone
			}
			continue
		}
		if inBasic {
			if escaped {
				escaped = false
				continue
			}
			if ch == '\\' {
				escaped = true
				continue
			}
			if ch == '"' {
				inBasic = false
			}
			continue
		}
		if inLiteral {
			if ch == '\'' {
				inLiteral = false
			}
			continue
		}
		switch ch {
		case '"':
			if i+2 < len(s) && s[i+1] == '"' && s[i+2] == '"' {
				ml = mlBasic
				i += 2
			} else {
				inBasic = true
			}
		case '\'':
			if i+2 < len(s) && s[i+1] == '\'' && s[i+2] == '\'' {
				ml = mlLiteral
				i += 2
			} else {
				inLiteral = true
			}
		case '#':
			return mlNone
		}
	}
	return ml
}

// scanTOMLValueEnd finds the last line of a TOML value starting on startLine
// (supporting multi-line [...] arrays, {...} inline tables, and """/”'
// multiline strings) and extracts any trailing inline comment (including its
// leading whitespace) on the final line of the value.
func scanTOMLValueEnd(lines []string, startLine, limit int, firstRest string) (endLine int, trailingComment string) {
	bracketDepth := 0
	braceDepth := 0
	ml := mlNone
	inBasic := false
	inLiteral := false
	escaped := false

	scanChunk := func(s string) (comment string) {
		for i := 0; i < len(s); i++ {
			ch := s[i]
			if ml == mlBasic {
				if escaped {
					escaped = false
					continue
				}
				if ch == '\\' {
					escaped = true
					continue
				}
				if ch == '"' && i+2 < len(s) && s[i+1] == '"' && s[i+2] == '"' {
					run := 3
					for i+run < len(s) && s[i+run] == '"' {
						run++
					}
					i += run - 1
					ml = mlNone
				}
				continue
			}
			if ml == mlLiteral {
				if ch == '\'' && i+2 < len(s) && s[i+1] == '\'' && s[i+2] == '\'' {
					run := 3
					for i+run < len(s) && s[i+run] == '\'' {
						run++
					}
					i += run - 1
					ml = mlNone
				}
				continue
			}
			if inBasic {
				if escaped {
					escaped = false
					continue
				}
				if ch == '\\' {
					escaped = true
					continue
				}
				if ch == '"' {
					inBasic = false
				}
				continue
			}
			if inLiteral {
				if ch == '\'' {
					inLiteral = false
				}
				continue
			}
			switch ch {
			case '"':
				if i+2 < len(s) && s[i+1] == '"' && s[i+2] == '"' {
					ml = mlBasic
					i += 2
				} else {
					inBasic = true
				}
			case '\'':
				if i+2 < len(s) && s[i+1] == '\'' && s[i+2] == '\'' {
					ml = mlLiteral
					i += 2
				} else {
					inLiteral = true
				}
			case '[':
				bracketDepth++
			case ']':
				if bracketDepth > 0 {
					bracketDepth--
				}
			case '{':
				braceDepth++
			case '}':
				if braceDepth > 0 {
					braceDepth--
				}
			case '#':
				if bracketDepth == 0 && braceDepth == 0 {
					wsStart := i
					for wsStart > 0 && (s[wsStart-1] == ' ' || s[wsStart-1] == '\t') {
						wsStart--
					}
					return s[wsStart:]
				}
				return ""
			}
		}
		return ""
	}

	comment := scanChunk(firstRest)
	endLine = startLine
	for (bracketDepth > 0 || braceDepth > 0 || ml != mlNone) && endLine+1 < limit {
		endLine++
		inBasic = false
		inLiteral = false
		escaped = false
		comment = scanChunk(lines[endLine])
	}
	return endLine, comment
}
