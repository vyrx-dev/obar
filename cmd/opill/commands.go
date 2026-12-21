package main

import (
	"flag"
	"fmt"
	"strconv"
	"strings"
)

// pillFlag is the `--pill` flag. A bare --pill toggles, while the explicit
// actions validate after parsing so `--pill toggle` and `--pill=toggle` agree.
type pillFlag struct {
	set      bool
	explicit bool
	action   string
}

func (p *pillFlag) String() string {
	if p == nil || !p.set {
		return "false"
	}
	if p.action == "" {
		return "toggle"
	}
	return p.action
}

func (p *pillFlag) IsBoolFlag() bool { return true }

func (p *pillFlag) Set(value string) error {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "false" {
		p.set = false
		p.explicit = false
		p.action = ""
		return nil
	}
	p.set = true
	if value == "" || value == "true" {
		p.explicit = false
		p.action = "toggle"
		return nil
	}
	p.explicit = true
	p.action = value
	return nil
}

func registerPillFlags(fs *flag.FlagSet) *pillFlag {
	pill := &pillFlag{}
	fs.Var(pill, "pill", "expand or collapse the island pill: toggle (default), expand or collapse; bare --pill toggles")
	return pill
}

// pillCommandFromArgs resolves the flag value plus the words Go's flag package
// leaves as bare arguments. The result is one of toggle, expand or collapse.
func pillCommandFromArgs(pill *pillFlag, args []string) (string, error) {
	action := "toggle"
	explicit := false
	if pill != nil && pill.set {
		action = pill.action
		if action == "" {
			action = "toggle"
		}
		explicit = pill.explicit
	}
	if len(args) > 0 {
		word := strings.ToLower(strings.TrimSpace(args[0]))
		if explicit && action != word {
			return "", fmt.Errorf("conflicting pill commands %q and %q", action, word)
		}
		action = word
		args = args[1:]
	}
	if len(args) > 0 {
		return "", fmt.Errorf("unexpected argument %q after pill", args[0])
	}
	switch action {
	case "toggle", "expand", "collapse":
		return action, nil
	default:
		return "", fmt.Errorf("unknown pill command %q (want toggle, expand or collapse)", action)
	}
}

// mediaVerbAliases maps the accepted CLI/IPC spellings onto the canonical
// transport verb.
var mediaVerbAliases = map[string]string{
	"play-pause": "play-pause",
	"playpause":  "play-pause",
	"next":       "next",
	"prev":       "prev",
}

func canonicalMediaVerb(value string) (string, bool) {
	verb, ok := mediaVerbAliases[strings.ToLower(strings.TrimSpace(value))]
	return verb, ok
}

// mediaCommandFromArgs validates the `--media` value and accepts `playpause` as
// an alias for `play-pause`.
func mediaCommandFromArgs(command string, args []string) (string, error) {
	word := strings.ToLower(strings.TrimSpace(command))
	if word == "" && len(args) > 0 {
		word = strings.ToLower(strings.TrimSpace(args[0]))
		args = args[1:]
	}
	if len(args) > 0 {
		return "", fmt.Errorf("unexpected argument %q after media", args[0])
	}
	if word == "" {
		return "", fmt.Errorf("media needs play-pause, next or prev")
	}
	verb, ok := canonicalMediaVerb(word)
	if !ok {
		return "", fmt.Errorf("unknown media command %q (want play-pause, next or prev)", command)
	}
	return verb, nil
}

// recordingCommandFromArgs validates the `--recording` value.
func recordingCommandFromArgs(command string, args []string) (string, error) {
	word := strings.ToLower(strings.TrimSpace(command))
	if word == "" && len(args) > 0 {
		word = strings.ToLower(strings.TrimSpace(args[0]))
		args = args[1:]
	}
	if len(args) > 0 {
		return "", fmt.Errorf("unexpected argument %q after recording", args[0])
	}
	if word == "" {
		return "", fmt.Errorf("recording needs stop")
	}
	if word != "stop" {
		return "", fmt.Errorf("unknown recording command %q (want stop)", command)
	}
	return "stop", nil
}

// wallpaperFlag is the `--wall` flag. It is a bool-flag value so --wall=next
// and --wall next both parse, leaving validation to wallpaperCommandFromArgs.
type wallpaperFlag struct {
	set      bool
	explicit bool
	verb     string
}

func (w *wallpaperFlag) String() string {
	if w == nil || !w.set {
		return "false"
	}
	return w.verb
}

func (w *wallpaperFlag) IsBoolFlag() bool { return true }

func (w *wallpaperFlag) Set(value string) error {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "false" {
		w.set = false
		w.explicit = false
		w.verb = ""
		return nil
	}
	w.set = true
	if value == "" || value == "true" {
		w.explicit = false
		w.verb = "open"
		return nil
	}
	w.explicit = true
	w.verb = value
	return nil
}

func registerWallpaperFlags(fs *flag.FlagSet) *wallpaperFlag {
	wall := &wallpaperFlag{}
	fs.Var(wall, "wall", "change the wallpaper on every output: next, prev, random or set <index>")
	return wall
}

var wallpaperCommandVerbs = map[string]bool{
	"next":   true,
	"prev":   true,
	"random": true,
	"set":    true,
}

// wallpaperCommandFromArgs resolves the flag value plus the bare words Go's
// flag package leaves as positional arguments. opill intentionally supports
// only change verbs; the picker (`open`) remains an obar feature.
func wallpaperCommandFromArgs(wall *wallpaperFlag, args []string) (verb, arg string, err error) {
	verb = "open"
	explicit := false
	if wall != nil && wall.set {
		verb = wall.verb
		explicit = wall.explicit
	}
	if len(args) > 0 {
		candidate := strings.ToLower(strings.TrimSpace(args[0]))
		if wallpaperCommandVerbs[candidate] {
			if explicit && wall.verb != candidate {
				return "", "", fmt.Errorf("conflicting wallpaper commands %q and %q", wall.verb, candidate)
			}
			verb = candidate
			args = args[1:]
		} else if !explicit {
			return "", "", fmt.Errorf("unknown wallpaper command %q (want next, prev, random, or set <index>)", args[0])
		}
	}
	switch verb {
	case "next", "prev", "random":
		if len(args) > 0 {
			return "", "", fmt.Errorf("unexpected argument %q after %s", args[0], verb)
		}
		return verb, "", nil
	case "set":
		if len(args) != 1 {
			return "", "", fmt.Errorf("set needs one index")
		}
		index, err := strconv.Atoi(args[0])
		if err != nil || index < 0 {
			return "", "", fmt.Errorf("set needs a non-negative index, got %q", args[0])
		}
		return "set", strconv.Itoa(index), nil
	default:
		return "", "", fmt.Errorf("unknown wallpaper command %q (want next, prev, random, or set <index>)", verb)
	}
}

// osdCommandFromArgs parses the display-only `brightness <percent>` command
// shared by the CLI and the IPC parser.
func osdCommandFromArgs(args []string) (int, error) {
	if len(args) == 0 || args[0] == "" {
		return 0, fmt.Errorf("osd needs a command (want brightness)")
	}
	if args[0] != "brightness" {
		return 0, fmt.Errorf("unknown osd command %q (want brightness)", args[0])
	}
	if len(args) < 2 {
		return 0, fmt.Errorf("brightness needs a percentage")
	}
	if len(args) > 2 {
		return 0, fmt.Errorf("unexpected argument %q after brightness", args[2])
	}
	percent, err := strconv.ParseUint(args[1], 10, 8)
	if err != nil || percent > 100 {
		return 0, fmt.Errorf("brightness percentage must be a decimal integer from 0 to 100")
	}
	return int(percent), nil
}

// explicitFlags scans raw argv for flag names, continuing past positional
// values that make Go's flag package stop parsing. This lets conflict
// validation see a trailing daemon or one-shot flag even after a separated
// command word such as `--pill toggle` or `--osd brightness 50`.
func explicitFlags(args []string) map[string]bool {
	valueFlags := map[string]bool{
		"media":       true,
		"osd":         true,
		"recording":   true,
		"config":      true,
		"opacity":     true,
		"output":      true,
		"bench-morph": true,
		"bench-hz":    true,
	}
	set := make(map[string]bool)
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			break
		}
		if len(arg) < 2 || arg[0] != '-' {
			continue
		}
		name := arg[1:]
		name = strings.TrimPrefix(name, "-")
		if name == "" || strings.HasPrefix(name, "-") {
			continue
		}
		hasValue := false
		rawValue := ""
		if equals := strings.IndexByte(name, '='); equals >= 0 {
			rawValue = name[equals+1:]
			name = name[:equals]
			hasValue = true
		}
		if name == "" {
			continue
		}
		if (name == "pill" || name == "wall") && hasValue && strings.EqualFold(strings.TrimSpace(rawValue), "false") {
			continue
		}
		set[name] = true
		if !hasValue && valueFlags[name] && index+1 < len(args) {
			index++
		}
	}
	return set
}

// commandConflict rejects combining one-shot commands with each other or with
// daemon flags. Daemon flags may combine freely with each other.
func commandConflict(pill, media, wall, osd, recording, switchCmd, config, opacity, output, benchMorph, benchHz bool) string {
	first := ""
	for _, command := range []struct {
		name string
		set  bool
	}{
		{"--pill", pill},
		{"--media", media},
		{"--wall", wall},
		{"--osd", osd},
		{"--recording", recording},
		{"--switch", switchCmd},
	} {
		if !command.set {
			continue
		}
		if first != "" {
			return "cannot combine " + first + " and " + command.name
		}
		first = command.name
	}
	if first == "" {
		return ""
	}
	for _, daemon := range []struct {
		name string
		set  bool
	}{
		{"--config", config},
		{"--opacity", opacity},
		{"--output", output},
		{"--bench-morph", benchMorph},
		{"--bench-hz", benchHz},
	} {
		if daemon.set {
			return "cannot combine " + first + " and " + daemon.name
		}
	}
	return ""
}

// writeUsage lists daemon flags, one-shot IPC commands and concise compositor
// keybinding examples for `opill --help`.
func writeUsage() {
	out := flag.CommandLine.Output()
	fmt.Fprint(out, "Usage: opill [flags]\n\nFlags:\n")
	flag.CommandLine.PrintDefaults()
	fmt.Fprint(out, "\nCommands:\n")
	fmt.Fprintln(out, "  opill --pill [toggle|expand|collapse]        expand or collapse the pill; bare --pill toggles")
	fmt.Fprintln(out, "  opill --media <play-pause|next|prev>         control the selected MPRIS player")
	fmt.Fprintln(out, "  opill --wall <next|prev|random|set <index>>  change the wallpaper on every output")
	fmt.Fprintln(out, "  opill --osd brightness <0..100>              show the brightness OSD on the running pill")
	fmt.Fprintln(out, "  opill --recording stop                       stop an active screen recording")
	fmt.Fprintln(out, "  opill --switch [toggle|obar|opill]           switch between obar and opill")
	fmt.Fprintln(out, "  opill --version                              print version and exit")
	fmt.Fprint(out, "\nShared with obar:\n")
	fmt.Fprintln(out, "  --wall and --osd fall back to a running obar when opill is not running.")
	fmt.Fprint(out, "\nCompositor keybindings (example):\n")
	fmt.Fprintln(out, `  binds {`)
	fmt.Fprintln(out, `    Mod+Shift+Space { spawn "opill" "--pill" "toggle"; }`)
	fmt.Fprintln(out, `    Mod+Shift+W     { spawn "opill" "--wall" "random"; }`)
	fmt.Fprintln(out, `    XF86AudioPlay   { spawn "opill" "--media" "play-pause"; }`)
	fmt.Fprintln(out, `    Mod+Shift+B     { spawn "opill" "--osd" "brightness" "70"; }`)
	fmt.Fprintln(out, `  }`)
}
