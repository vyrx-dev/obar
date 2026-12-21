package main

import (
	"flag"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/vyrx-dev/obar/internal/timer"
)

// pillCommandHelp is the shared human-readable verb list used by CLI errors,
// flag help and the IPC parser.
const pillCommandHelp = "toggle, expand, collapse, wallpaper, clock, media, player or timer"

// validPillCommand is the single validator shared by the CLI and IPC parser.
func validPillCommand(action string) bool {
	switch action {
	case "toggle", "expand", "collapse", "wallpaper", "clock", "media", "player", "timer":
		return true
	default:
		return false
	}
}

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
	fs.Var(pill, "pill", "control the island pill: "+pillCommandHelp+"; bare --pill toggles")
	return pill
}

// pillCommandFromArgs resolves the flag value plus the words Go's flag package
// leaves as bare arguments. The result is one of toggle, expand, collapse,
// wallpaper, clock, media or player.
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
	if validPillCommand(action) {
		return action, nil
	}
	return "", fmt.Errorf("unknown pill command %q (want %s)", action, pillCommandHelp)
}

// mediaSeekKind distinguishes signed relative seconds from an absolute
// percentage target.
type mediaSeekKind uint8

const (
	mediaSeekSeconds mediaSeekKind = iota
	mediaSeekPercent
)

// mediaSeekSpec is the single parsed seek grammar shared by CLI and IPC.
type mediaSeekSpec struct {
	kind    mediaSeekKind
	seconds time.Duration
	percent int
}

// parseMediaSeek accepts signed base-10 integer seconds with an explicit + or -
// sign, or an unsigned base-10 integer percentage 0..100 with a mandatory %.
func parseMediaSeek(argument string) (mediaSeekSpec, error) {
	arg := strings.TrimSpace(argument)
	if arg == "" {
		return mediaSeekSpec{}, fmt.Errorf("seek needs an offset in seconds (+10, -10) or percentage (0%%..100%%)")
	}
	if strings.HasSuffix(arg, "%") {
		digits := arg[:len(arg)-1]
		if digits == "" {
			return mediaSeekSpec{}, fmt.Errorf("invalid seek percentage %q (want 0%%..100%%)", argument)
		}
		for index := 0; index < len(digits); index++ {
			if digits[index] < '0' || digits[index] > '9' {
				return mediaSeekSpec{}, fmt.Errorf("invalid seek percentage %q (want unsigned integer 0%%..100%%)", argument)
			}
		}
		value, err := strconv.ParseUint(digits, 10, 8)
		if err != nil {
			return mediaSeekSpec{}, fmt.Errorf("seek percentage %q is out of range (want 0%%..100%%)", argument)
		}
		if value > 100 {
			return mediaSeekSpec{}, fmt.Errorf("seek percentage %q is out of range (want 0%%..100%%)", argument)
		}
		return mediaSeekSpec{kind: mediaSeekPercent, percent: int(value)}, nil
	}
	if len(arg) < 2 || (arg[0] != '+' && arg[0] != '-') {
		return mediaSeekSpec{}, fmt.Errorf("invalid seek argument %q (want signed seconds like +10 or -10, or 0%%..100%%)", argument)
	}
	digits := arg[1:]
	for index := 0; index < len(digits); index++ {
		if digits[index] < '0' || digits[index] > '9' {
			return mediaSeekSpec{}, fmt.Errorf("invalid seek argument %q (want signed integer seconds like +10 or -10)", argument)
		}
	}
	magnitude, err := strconv.ParseUint(digits, 10, 64)
	maxSeconds := uint64(math.MaxInt64 / int64(time.Second))
	if err != nil || magnitude > maxSeconds {
		return mediaSeekSpec{}, fmt.Errorf("seek offset %q overflows time.Duration", argument)
	}
	seconds := time.Duration(magnitude) * time.Second
	if arg[0] == '-' {
		seconds = -seconds
	}
	return mediaSeekSpec{kind: mediaSeekSeconds, seconds: seconds}, nil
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
// an alias for `play-pause`. It returns the canonical verb and, for seek, the
// validated wire operand.
func mediaCommandFromArgs(command string, args []string) (verb, arg string, err error) {
	word := strings.ToLower(strings.TrimSpace(command))
	if word == "" && len(args) > 0 {
		word = strings.ToLower(strings.TrimSpace(args[0]))
		args = args[1:]
	}
	if fields := strings.Fields(word); len(fields) > 1 {
		if fields[0] != "seek" {
			return "", "", fmt.Errorf("unexpected argument %q after media", fields[1])
		}
		word = "seek"
		args = append(fields[1:], args...)
	}
	if word == "seek" {
		if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
			return "", "", fmt.Errorf("media seek needs an argument")
		}
		if len(args) > 1 {
			return "", "", fmt.Errorf("unexpected argument %q after media seek", args[1])
		}
		operand := strings.TrimSpace(args[0])
		if _, err := parseMediaSeek(operand); err != nil {
			return "", "", err
		}
		return "seek", operand, nil
	}
	if len(args) > 0 {
		return "", "", fmt.Errorf("unexpected argument %q after media", args[0])
	}
	if word == "" {
		return "", "", fmt.Errorf("media needs play-pause, next, prev or seek")
	}
	verb, ok := canonicalMediaVerb(word)
	if !ok {
		return "", "", fmt.Errorf("unknown media command %q (want play-pause, next, prev or seek)", command)
	}
	return verb, "", nil
}

// timerCommandFromArgs validates the `--timer` value and accepts the shared
// open/start/pause/resume/cancel verbs.
func timerCommandFromArgs(command string, args []string) (verb, arg string, err error) {
	word := strings.ToLower(strings.TrimSpace(command))
	if word == "" && len(args) > 0 {
		word = strings.ToLower(strings.TrimSpace(args[0]))
		args = args[1:]
	}
	if fields := strings.Fields(word); len(fields) > 1 {
		if fields[0] != "start" {
			return "", "", fmt.Errorf("unexpected argument %q after timer", fields[1])
		}
		word = "start"
		args = append(fields[1:], args...)
	}
	switch word {
	case "open", "pause", "resume", "cancel":
		if len(args) > 0 {
			return "", "", fmt.Errorf("unexpected argument %q after timer %s", args[0], word)
		}
		return word, "", nil
	case "start":
		if len(args) == 0 || strings.TrimSpace(args[0]) == "" {
			return "", "", fmt.Errorf("timer start needs a duration")
		}
		if len(args) > 1 {
			return "", "", fmt.Errorf("unexpected argument %q after timer start", args[1])
		}
		duration := strings.TrimSpace(args[0])
		if _, err := timer.ParseDuration(duration); err != nil {
			return "", "", err
		}
		normalized := strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return -1
			}
			return r
		}, duration)
		return "start", normalized, nil
	case "":
		return "", "", fmt.Errorf("timer needs open, start <duration>, pause, resume or cancel")
	default:
		return "", "", fmt.Errorf("unknown timer command %q (want open, start <duration>, pause, resume or cancel)", command)
	}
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
	fs.Var(wall, "wall", "open the wallpaper carousel or change the wallpaper on every output: open, next, prev, random or set <index>")
	return wall
}

var wallpaperCommandVerbs = map[string]bool{
	"open":   true,
	"next":   true,
	"prev":   true,
	"random": true,
	"set":    true,
}

// wallpaperCommandFromArgs resolves the flag value plus the bare words Go's
// flag package leaves as positional arguments. Bare --wall and --wall open
// both resolve to the idempotent picker open command.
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
			return "", "", fmt.Errorf("unknown wallpaper command %q (want open, next, prev, random, or set <index>)", args[0])
		}
	}
	switch verb {
	case "open", "next", "prev", "random":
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
		return "", "", fmt.Errorf("unknown wallpaper command %q (want open, next, prev, random, or set <index>)", verb)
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

// normalizeMediaSeekArgs rewrites a negative seek operand such as
// `--media seek -10` to `--media seek -- -10` before Go's flag.Parse sees it,
// because flag treats a leading minus as another flag. Positive operands and
// the existing playpause alias need no rewrite. Flag-conflict scanning still
// uses the original argv.
func normalizeMediaSeekArgs(args []string) []string {
	out := make([]string, 0, len(args)+1)
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			out = append(out, args[index:]...)
			return out
		}
		out = append(out, arg)
		mediaSeek := false
		if strings.HasPrefix(arg, "--media=") || strings.HasPrefix(arg, "-media=") {
			equals := strings.IndexByte(arg, '=')
			value := strings.TrimSpace(arg[equals+1:])
			mediaSeek = strings.EqualFold(value, "seek")
		} else if arg == "--media" || arg == "-media" {
			if index+1 < len(args) && strings.EqualFold(strings.TrimSpace(args[index+1]), "seek") {
				index++
				out = append(out, args[index])
				mediaSeek = true
			}
		}
		if mediaSeek && index+1 < len(args) {
			next := args[index+1]
			if len(next) > 1 && next[0] == '-' && next[1] >= '0' && next[1] <= '9' {
				out = append(out, "--")
				out = append(out, args[index+1:]...)
				return out
			}
		}
	}
	return out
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
		"timer":       true,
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
func commandConflict(pill, media, wall, osd, recording, timerCmd, switchCmd, config, opacity, output, benchMorph, benchHz bool) string {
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
		{"--timer", timerCmd},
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
	fmt.Fprint(out, "  opill --pill [")
	fmt.Fprint(out, "toggle|expand|collapse|wallpaper|clock|media|player|timer")
	fmt.Fprintln(out, "]")
	fmt.Fprintln(out, "    Control the pill, open its wallpaper carousel or choose the resting compact view.")
	fmt.Fprintln(out, "    bare --pill toggles; clock/media/timer choose the resting view; player opens the media card")
	fmt.Fprintln(out, "  opill --timer <open|start <duration>|pause|resume|cancel>")
	fmt.Fprintln(out, "    Open the timer control card or control a countdown, e.g. 5m, 90s, 1h30m or 15.")
	fmt.Fprintln(out, "  opill --media <play-pause|next|prev|seek ±seconds|percent>  Control the selected MPRIS player.")
	fmt.Fprintln(out, "    e.g. opill --media seek +10 | opill --media seek -10 | opill --media seek 50%")
	fmt.Fprintln(out, "  opill --wall [open|next|prev|random|set <index>]  Open the wallpaper carousel or change all named outputs.")
	fmt.Fprintln(out, "    Bare --wall opens the carousel.")
	fmt.Fprintln(out, "  opill --osd brightness <0..100>              show the brightness OSD on the running pill")
	fmt.Fprintln(out, "  opill --recording stop                       stop an active screen recording")
	fmt.Fprintln(out, "  opill --switch [toggle|obar|opill]           switch between obar and opill")
	fmt.Fprintln(out, "  opill --version                              print version and exit")
	fmt.Fprint(out, "\nShared commands\n")
	fmt.Fprintln(out, "  --wall and --osd brightness use the running companion when the preferred shell is absent.")
	fmt.Fprint(out, "\nCompositor keybindings (example):\n")
	fmt.Fprintln(out, `  binds {`)
	fmt.Fprintln(out, `    Mod+Shift+Space { spawn "opill" "--pill" "toggle"; }`)
	fmt.Fprintln(out, `    Mod+Shift+W     { spawn "opill" "--wall" "random"; }`)
	fmt.Fprintln(out, `    XF86AudioPlay   { spawn "opill" "--media" "play-pause"; }`)
	fmt.Fprintln(out, `    Mod+Shift+B     { spawn "opill" "--osd" "brightness" "70"; }`)
	fmt.Fprintln(out, `  }`)
}
