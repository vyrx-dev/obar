// Package deps performs one-shot, read-only checks for obar's optional tools.
package deps

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/vyrx-dev/obar/internal/aiusage"
	"github.com/vyrx-dev/obar/internal/github"
	"github.com/vyrx-dev/obar/internal/lastupdate"
	"github.com/vyrx-dev/obar/internal/render"
	"github.com/vyrx-dev/obar/internal/settings"
	"github.com/vyrx-dev/obar/internal/theme"
)

type Row struct {
	Name, Module, Status, Fix string
}

type Report []Row

func (r Report) Print(out io.Writer) error {
	header := Row{"dependency", "module", "status", "fix"}
	nameWidth, moduleWidth, width := len(header.Name), len(header.Module), len(header.Status)
	for _, row := range r {
		nameWidth = max(nameWidth, len(row.Name))
		moduleWidth = max(moduleWidth, len(row.Module))
		width = max(width, len(row.Status))
	}
	for _, row := range append(Report{header}, r...) {
		line := fmt.Sprintf("%-*s  %-*s  %-*s  %s", nameWidth, row.Name, moduleWidth, row.Module, width, row.Status, row.Fix)
		if _, err := fmt.Fprintln(out, strings.TrimRight(line, " ")); err != nil {
			return err
		}
	}
	return nil
}

func available(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func tool(f lastupdate.Family, name, module string) Row {
	if available(name) {
		return Row{name, module, "ok", ""}
	}
	return Row{name, module, "missing", install(f, name)}
}

func optionalTool(f lastupdate.Family, name, module string) Row {
	if available(name) {
		return Row{name, module, "ok", ""}
	}
	return Row{name, module, "missing (optional)", install(f, name)}
}

func font(name string, patterns ...string) Row {
	bundled := false
	for _, p := range patterns {
		f, err := render.LoadFace(p, 12)
		if err != nil {
			return Row{name, "fonts", "unavailable", setupURL}
		}
		if f.Bundled() {
			bundled = true
		}
	}
	if bundled {
		return Row{name, "fonts", "ok (bundled fallback)", ""}
	}
	return Row{name, "fonts", "ok (system)", ""}
}

// Clients lets a running bar reuse its existing CLI clients so diagnostics
// share serialization with live refreshes. Zero fields construct default clients.
type Clients struct {
	AI     *aiusage.Client
	GitHub *github.Client
}

// Check includes shared tools even with an empty layout.
func Check(modules []settings.Module, all bool) Report {
	f := lastupdate.DetectDistro().Family
	rows := Report{font("Inter", theme.WorkspaceFontPattern, theme.ModuleFontPattern), font("CaskaydiaCove Nerd Font", theme.NerdFontPattern)}
	rows = append(rows, checkModules(modules, all, f, Clients{})...)
	thumb := Row{"ImageMagick", "wallpaper", "ok", ""}
	if !available("magick") && !available("convert") {
		thumb.Status, thumb.Fix = "missing (optional)", install(f, thumb.Name)
	}
	return append(rows, tool(f, "swaybg", "wallpaper"), thumb, tool(f, "xdg-open", "links"))
}

// Missing counts actionable problems for enabled modules only. Shared tools
// and inconclusive probes (for example a slow account server) never nag.
func Missing(modules []settings.Module) int {
	return MissingWithClients(modules, Clients{})
}

// MissingWithClients counts actionable problems for enabled modules using the
// provided clients when non-nil.
func MissingWithClients(modules []settings.Module, clients Clients) int {
	n := 0
	for _, row := range checkModules(modules, false, lastupdate.DetectDistro().Family, clients) {
		if row.Fix != "" && row.Status != "check failed" && row.Status != "missing (optional)" {
			n++
		}
	}
	return n
}

func checkModules(modules []settings.Module, all bool, f lastupdate.Family, clients Clients) Report {
	want := func(id string) bool {
		return all || slices.ContainsFunc(modules, func(m settings.Module) bool { return m.ID == id && m.Enabled })
	}
	var rows Report
	if want("volume") {
		rows = append(rows, tool(f, "wpctl", "volume"), tool(f, "pactl", "volume"))
	}
	if want("wifi") || want("bluetooth") || want("battery") {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		conn, err := dbus.ConnectSystemBus(dbus.WithContext(ctx))
		var activatable []string
		if err == nil {
			_ = conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.ListActivatableNames", 0).Store(&activatable)
		}
		for _, s := range []struct {
			name, module, bus string
			activatableOK     bool
		}{
			{"NetworkManager", "wifi", "org.freedesktop.NetworkManager", false},
			{"BlueZ", "bluetooth", "org.bluez", false},
			{"UPower", "battery", "org.freedesktop.UPower", true},
		} {
			if !want(s.module) {
				continue
			}
			var owned bool
			row := Row{s.name, s.module, "ok", ""}
			if err != nil || conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, s.bus).Store(&owned) != nil {
				row.Status, row.Fix = "system bus unavailable", setupURL
			} else if !owned && (!s.activatableOK || !slices.Contains(activatable, s.bus)) {
				row.Status, row.Fix = "service inactive", serviceFix(f, s.name)
			}
			rows = append(rows, row)
		}
		if conn != nil {
			conn.Close()
		}
		cancel()
	}
	if want("battery") {
		rows = append(rows, optionalTool(f, "powerprofilesctl", "battery"))
	}
	if want("media") {
		rows = append(rows, media())
	}
	if want("ai") {
		rows = append(rows, account(f, "ai-usagebar", "ai", clients))
	}
	if want("github") {
		rows = append(rows, account(f, "gh", "github", clients))
	}
	return rows
}

func media() Row {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	row := Row{"MPRIS", "media", "session bus unavailable", setupURL}
	conn, err := dbus.SessionBusPrivateNoAutoStartup(dbus.WithContext(ctx))
	if err != nil {
		return row
	}
	defer conn.Close()
	var names []string
	if conn.Auth(nil) != nil || conn.Hello() != nil || conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.ListNames", 0).Store(&names) != nil {
		return row
	}
	row.Status, row.Fix = "ok (no player running)", ""
	for _, name := range names {
		if strings.HasPrefix(name, "org.mpris.MediaPlayer2.") {
			row.Status = "ok"
			break
		}
	}
	return row
}

func account(f lastupdate.Family, name, module string, clients Clients) Row {
	row := tool(f, name, module)
	if row.Fix != "" {
		return row
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if name == "gh" {
		gh := clients.GitHub
		if gh == nil {
			gh = github.New()
		}
		if !gh.Authenticated(ctx) {
			row.Status, row.Fix = "not authenticated", "gh auth login"
			if ctx.Err() != nil {
				row.Status, row.Fix = "check failed", "gh auth status"
			}
		}
		return row
	}
	ai := clients.AI
	if ai == nil {
		ai = aiusage.New()
	}
	configured, err := ai.Configured(ctx)
	if err != nil {
		row.Status, row.Fix = "check failed", "ai-usagebar vendors"
	} else if !configured {
		row.Status, row.Fix = "no accounts", "ai-usagebar detect"
	}
	return row
}
