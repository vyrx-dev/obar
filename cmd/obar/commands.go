package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/vyrx-dev/obar/internal/deps"
	"github.com/vyrx-dev/obar/internal/settings"
)

// cardAction names the opener a `--menu` entry uses. Keeping it an enum lets
// tests prove every listed card has a dispatch branch without opening one.
type cardAction int

const (
	cardAI cardAction = iota
	cardBattery
	cardBluetooth
	cardCalendar
	cardCPU
	cardDisk
	cardGitHub
	cardLayout
	cardMedia
	cardMemory
	cardNotifications
	cardVolume
	cardWallpaper
	cardWiFi
	cardUpdates
	cardTimer
)

// cardCommand is one in-bar card the CLI can open. Aliases are accepted on the
// command line but never listed as separate cards.
type cardCommand struct {
	action      cardAction
	name        string
	aliases     []string
	description string
}

// cardCommands is the complete set of `obar --menu` names. The tray is not a
// card (it is per item), and a module without a card has no row here.
var cardCommands = []cardCommand{
	{action: cardAI, name: "ai", description: "AI usage accounts"},
	{action: cardBattery, name: "battery", aliases: []string{"power"}, description: "power profiles"},
	{action: cardBluetooth, name: "bluetooth", description: "Bluetooth devices"},
	{action: cardCalendar, name: "calendar", aliases: []string{"clock"}, description: "month calendar"},
	{action: cardCPU, name: "cpu", description: "usage, load, temperature and top processes"},
	{action: cardDisk, name: "disk", description: "root storage and home folders"},
	{action: cardGitHub, name: "github", description: "notifications, followers and stars"},
	{action: cardLayout, name: "layout", description: "module layout editor"},
	{action: cardMedia, name: "media", description: "now playing"},
	{action: cardMemory, name: "memory", aliases: []string{"ram"}, description: "RAM usage"},
	{action: cardNotifications, name: "notifications", aliases: []string{"history"}, description: "notification history"},
	{action: cardTimer, name: "timer", description: "countdown timer"},
	{action: cardUpdates, name: "updates", aliases: []string{"last-update", "nix"}, description: "last package upgrade"},
	{action: cardVolume, name: "volume", aliases: []string{"audio"}, description: "output, input and app levels"},
	{action: cardWallpaper, name: "wallpaper", description: "wallpaper carousel"},
	{action: cardWiFi, name: "wifi", description: "Wi-Fi networks"},
}

func lookupCard(name string) (cardCommand, bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	for _, command := range cardCommands {
		if command.name == name || slices.Contains(command.aliases, name) {
			return command, true
		}
	}
	return cardCommand{}, false
}

func canonicalMenuName(name string) (string, bool) {
	command, ok := lookupCard(name)
	return command.name, ok
}

func cardActionForName(name string) (cardAction, bool) {
	command, ok := lookupCard(name)
	return command.action, ok
}

func menuNames() []string {
	names := make([]string, 0, len(cardCommands))
	for _, command := range cardCommands {
		names = append(names, command.name)
	}
	sort.Strings(names)
	return names
}

// printMenuNames writes the sorted card list, one name and one description per
// line. Aliases stay on the same line so the list remains one row per card.
func printMenuNames(w io.Writer) {
	commands := append([]cardCommand(nil), cardCommands...)
	sort.Slice(commands, func(i, j int) bool { return commands[i].name < commands[j].name })
	for _, command := range commands {
		description := command.description
		if len(command.aliases) > 0 {
			description += " (alias: " + strings.Join(command.aliases, ", ") + ")"
		}
		fmt.Fprintf(w, "  %-10s %s\n", command.name, description)
	}
}

// menuFlag is the `--menu` flag. It is a bool-flag value so a bare --menu
// lists the cards, while --menu=wifi and --menu wifi both parse.
type menuFlag struct {
	set      bool
	explicit bool
	name     string
}

func (m *menuFlag) String() string {
	if m == nil || !m.set {
		return "false"
	}
	if m.name == "" {
		return "list"
	}
	return m.name
}

func (m *menuFlag) IsBoolFlag() bool { return true }

func (m *menuFlag) Set(value string) error {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "false" {
		m.set = false
		m.explicit = false
		m.name = ""
		return nil
	}
	m.set = true
	if value == "" || value == "true" {
		m.explicit = false
		m.name = ""
		return nil
	}
	m.explicit = true
	m.name = value
	return nil
}

func registerMenuFlags(fs *flag.FlagSet) *menuFlag {
	menu := &menuFlag{}
	fs.Var(menu, "menu", "open a card on the focused output; bare --menu or '--menu list' prints the names")
	return menu
}

var menuListWords = map[string]bool{"list": true, "help": true}

// menuCommandFromArgs resolves the flag value plus the word Go's flag package
// leaves as a bare argument. An empty result with list=true is the list form.
func menuCommandFromArgs(menu *menuFlag, args []string) (name string, list bool, err error) {
	if menu != nil && menu.set {
		name = menu.name
		explicit := menu.explicit
		if len(args) > 0 {
			word := strings.ToLower(args[0])
			if menuListWords[word] {
				if explicit {
					return "", false, fmt.Errorf("conflicting menu commands %q and %q", menu.name, word)
				}
				return "", true, nil
			}
			if explicit && menu.name != word {
				return "", false, fmt.Errorf("conflicting menu commands %q and %q", menu.name, word)
			}
			name = word
			args = args[1:]
		}
		if len(args) > 0 {
			return "", false, fmt.Errorf("unexpected argument %q after menu", args[0])
		}
		if name == "" || menuListWords[name] {
			return "", true, nil
		}
		canonical, ok := canonicalMenuName(name)
		if !ok {
			return "", false, fmt.Errorf("unknown menu %q (want %s)", name, strings.Join(menuNames(), ", "))
		}
		return canonical, false, nil
	}
	return "", true, nil
}

// barFlag is the `--bar` flag. A bare --bar toggles, and the three explicit
// actions are validated after parsing so a bad word gets the same one line.
type barFlag struct {
	set      bool
	explicit bool
	action   string
}

func (b *barFlag) String() string {
	if b == nil || !b.set {
		return "false"
	}
	if b.action == "" {
		return "toggle"
	}
	return b.action
}

func (b *barFlag) IsBoolFlag() bool { return true }

func (b *barFlag) Set(value string) error {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "false" {
		b.set = false
		b.explicit = false
		b.action = ""
		return nil
	}
	b.set = true
	if value == "" || value == "true" {
		b.explicit = false
		b.action = "toggle"
		return nil
	}
	b.explicit = true
	b.action = value
	return nil
}

func registerBarFlags(fs *flag.FlagSet) *barFlag {
	bar := &barFlag{}
	fs.Var(bar, "bar", "show, hide or toggle the bar on every output; bare --bar toggles")
	return bar
}

// barCommandFromArgs resolves the flag value plus the bare action word. The
// result is one of toggle, show or hide.
func barCommandFromArgs(bar *barFlag, args []string) (string, error) {
	action := "toggle"
	explicit := false
	if bar != nil && bar.set {
		action = bar.action
		explicit = bar.explicit
	}
	if len(args) > 0 {
		word := strings.ToLower(args[0])
		if explicit && action != word {
			return "", fmt.Errorf("conflicting bar commands %q and %q", action, word)
		}
		action = word
		args = args[1:]
	}
	if len(args) > 0 {
		return "", fmt.Errorf("unexpected argument %q after bar", args[0])
	}
	switch action {
	case "toggle", "show", "hide":
		return action, nil
	default:
		return "", fmt.Errorf("unknown bar command %q (want show, hide or toggle)", action)
	}
}

// barVisibility is the part of a bar `--bar` changes. Keeping it an interface
// lets the hide/show cascade be tested without a Wayland connection.
type barVisibility interface {
	SetVisible(visible bool)
}

// applyBarVisibility hides or shows every bar. Hiding first closes any card and
// cancels a pending drag so nothing is left open behind an unmapped bar.
func applyBarVisibility(hidden bool, bars []barVisibility, closeCards, cancelGesture func()) {
	if hidden {
		if closeCards != nil {
			closeCards()
		}
		if cancelGesture != nil {
			cancelGesture()
		}
	}
	for _, bar := range bars {
		bar.SetVisible(!hidden)
	}
}

// barStateReply is the one-line answer to a bar command.
func barStateReply(hidden bool) string {
	if hidden {
		return "ok hidden"
	}
	return "ok shown"
}

// barHiddenAfter returns the hidden state a verb asks for. hide and show are
// idempotent, and every toggle flips once, so ten toggles from either state
// land back where they started instead of drifting on a dropped request.
func barHiddenAfter(verb string, hidden bool) bool {
	switch verb {
	case "hide":
		return true
	case "show":
		return false
	default:
		return !hidden
	}
}

// commandGate keeps one menu or bar request in flight. The dispatch is
// synchronous, so a second request that arrives before the first has answered
// gets a busy reply instead of queueing behind it.
type commandGate struct {
	busy atomic.Bool
}

func (g *commandGate) begin() bool { return g.busy.CompareAndSwap(false, true) }
func (g *commandGate) finish()     { g.busy.Store(false) }

// commandConflict rejects combining two one-shot CLI commands in one call.
func commandConflict(menu, bar, wallpaper, notifications, wiki, support, osd, setup bool) string {
	var first string
	for _, command := range []struct {
		name string
		set  bool
	}{
		{"--wiki", wiki},
		{"--support", support},
		{"--notify", notifications},
		{"--menu", menu},
		{"--bar", bar},
		{"--wall", wallpaper},
		{"--osd", osd},
		{"--setup", setup},
	} {
		if !command.set {
			continue
		}
		if first != "" {
			return "cannot combine " + first + " and " + command.name
		}
		first = command.name
	}
	return ""
}

// parseOpacityFlag validates the -opacity session override. An empty value
// means no override; otherwise the result is the normalized settings string.
func parseOpacityFlag(raw string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", nil
	}
	if value != settings.SurfaceOpacityOpaque && value != settings.SurfaceOpacityDimmed {
		return "", fmt.Errorf("invalid -opacity %q (want \"opaque\" or \"dim\")", raw)
	}
	return value, nil
}

// opacityConflict rejects combining the session-only -opacity override with a
// one-shot IPC command, which talks to a running bar and never reads startup
// bar state.
func opacityConflict(opacity, menu, bar, wallpaper, notifications, osd bool) string {
	if !opacity {
		return ""
	}
	for _, command := range []struct {
		name string
		set  bool
	}{
		{"--menu", menu},
		{"--bar", bar},
		{"--wall", wallpaper},
		{"--notify", notifications},
		{"--osd", osd},
	} {
		if command.set {
			return "cannot combine --opacity and " + command.name
		}
	}
	return ""
}

const (
	wikiURL    = "https://vyrx-dev.github.io/obar/"
	supportURL = "https://ko-fi.com/vyrxx"
)

// Callers supply a fixed project link or a page validated by internal/github.
func openExternalURL(target string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "xdg-open", target).Run()
}

// writeUsage is the custom flag usage: the usual flag list plus the one-shot
// commands the owner can bind. `--menu` stays self-documenting through the
// card list at the bottom.
func writeUsage() {
	out := flag.CommandLine.Output()
	fmt.Fprint(out, "Usage: obar [flags]\n\nFlags:\n")
	flag.CommandLine.PrintDefaults()
	fmt.Fprint(out, "\nSession overrides:\n")
	fmt.Fprintln(out, "  -position top|bottom                  override bar.position for this run without changing config.toml")
	fmt.Fprintln(out, "  -opacity opaque|dim                   override bar.surface_opacity for this run without changing config.toml")
	fmt.Fprint(out, "\nCommands:\n")
	fmt.Fprintln(out, "  obar --setup [--all]                  check enabled modules or all modules and exit")
	fmt.Fprintln(out, "  obar --wiki [section]                 open the documentation wiki (setup, services, fonts, ai, github)")
	fmt.Fprintln(out, "  obar --support                        open the Ko-fi support page (ko-fi.com/vyrxx) in your browser and exit")
	fmt.Fprintln(out, "  obar --menu [name]                    open a card on the focused output; bare --menu or `list` prints the names")
	fmt.Fprintln(out, "  obar --bar [toggle|show|hide]         show, hide or toggle the bar on every output; bare --bar toggles")
	fmt.Fprintln(out, "  obar --notify [dismiss-all|restore|history|dnd [toggle|on|off]]  control the notification daemon")
	fmt.Fprintln(out, "  obar --wall [open|next|prev|random|set <index>]  open or change the wallpaper")
	fmt.Fprintln(out, "  obar --osd brightness <percent>       show the brightness OSD on the running bar (0..100)")
	fmt.Fprint(out, "\nCards:\n")
	printMenuNames(out)
}

// menuReply is the acknowledgement for an opened card, carrying the canonical
// name so an alias resolves visibly.
func menuReply(name string) string {
	return "ok " + name
}

// notifyFlag is the `--notify` flag. Bare --notify or `list` prints the
// commands; the rest are one-shot requests to the running bar. It is a
// bool-flag value so `--notify dnd on` and `--notify=dnd` both parse.
type notifyFlag struct {
	set      bool
	explicit bool
	command  string
	arg      string
}

func (n *notifyFlag) String() string {
	if n == nil || !n.set {
		return "false"
	}
	if n.command == "" {
		return "list"
	}
	if n.arg != "" {
		return n.command + " " + n.arg
	}
	return n.command
}

func (n *notifyFlag) IsBoolFlag() bool { return true }

func (n *notifyFlag) Set(value string) error {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "false" {
		n.set = false
		n.explicit = false
		n.command = ""
		n.arg = ""
		return nil
	}
	n.set = true
	if value == "" || value == "true" {
		n.explicit = false
		n.command = ""
		return nil
	}
	n.explicit = true
	n.command = value
	return nil
}

func registerNotifyFlags(fs *flag.FlagSet) *notifyFlag {
	notify := &notifyFlag{}
	fs.Var(notify, "notify", "dismiss-all, restore or dnd [toggle|on|off] on the running bar; bare --notify prints the commands")
	return notify
}

var notifyListWords = map[string]bool{"list": true, "help": true}

// notifyCommandFromArgs resolves the flag value plus the words Go's flag
// package leaves as bare arguments. list=true is the local command list.
func notifyCommandFromArgs(notify *notifyFlag, args []string) (command, arg string, list bool, err error) {
	command = ""
	if notify != nil && notify.set {
		command = notify.command
	}
	if command == "" {
		// A bare --notify may be followed by the command word.
		if len(args) == 0 {
			return "", "", true, nil
		}
		command = strings.ToLower(args[0])
		args = args[1:]
	}
	if notifyListWords[command] {
		if len(args) > 0 {
			return "", "", false, fmt.Errorf("unexpected argument %q after notify", args[0])
		}
		return "", "", true, nil
	}
	if len(args) > 0 {
		arg = strings.ToLower(args[0])
		args = args[1:]
	}
	if len(args) > 0 {
		return "", "", false, fmt.Errorf("unexpected argument %q after notify", args[0])
	}
	switch command {
	case "dismiss-all":
		if arg != "" {
			return "", "", false, fmt.Errorf("dismiss-all takes no argument")
		}
		return "dismiss-all", "", false, nil
	case "restore":
		if arg != "" {
			return "", "", false, fmt.Errorf("restore takes no argument")
		}
		return "restore", "", false, nil
	case "history":
		if arg != "" {
			return "", "", false, fmt.Errorf("history takes no argument")
		}
		return "history", "", false, nil
	case "dnd":
		switch arg {
		case "", "toggle", "on", "off":
			return "dnd", arg, false, nil
		default:
			return "", "", false, fmt.Errorf("unknown dnd command %q (want toggle, on or off)", arg)
		}
	default:
		return "", "", false, fmt.Errorf("unknown notify command %q (want dismiss-all, restore, dnd or list)", command)
	}
}

// printNotifyCommands writes the local `obar --notify` command list.
func printNotifyCommands(w io.Writer) {
	fmt.Fprintln(w, "notifications:")
	fmt.Fprintln(w, "  dismiss-all      close every toast")
	fmt.Fprintln(w, "  restore          show the newest toast from history")
	fmt.Fprintln(w, "  history          open the notification history card")
	fmt.Fprintln(w, "  dnd [toggle|on|off]  do not draw new toasts; bare dnd prints on|off")
}

// The CLI and the socket accept the same display-only command.
func osdCommandFromArgs(args []string) (int, error) {
	if len(args) == 0 || args[0] == "" {
		return 0, fmt.Errorf("osd needs a command (want brightness)")
	}
	if args[0] != ipcOSDBrightness {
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

func wikiSection(name string) (string, bool) {
	name = strings.ToLower(name)
	switch name {
	case "setup", "services":
		return "installation.html#" + name, true
	case "ai", "github", "fonts":
		return "troubleshooting.html#" + name, true
	}
	return "", false
}

func setupModules(modules []settings.Module, github bool) []settings.Module {
	result := slices.Clone(modules)
	for i, m := range result {
		if m.ID == "github" && !github {
			result[i].Enabled = false
		}
	}
	return result
}

func setupCommand(w io.Writer, args []string, all, github bool) error {
	if len(args) > 0 {
		if all || len(args) != 1 || !strings.EqualFold(args[0], "all") {
			return fmt.Errorf("unexpected argument %q (want --setup [--all])", strings.Join(args, " "))
		}
		all = true
	}
	values, err := settings.Load()
	if err != nil {
		values.Modules = settings.DefaultModules()
	}
	return deps.Check(setupModules(values.Modules, github), all).Print(w)
}
