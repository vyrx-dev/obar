# OBAR

OBAR is a lightweight, native Wayland desktop shell written in Go, built from this repository as two focused executables:

- **`obar`** is the full status bar: an edge-to-edge bar with 15 built-in modules, interactive in-bar cards, a built-in `org.freedesktop.Notifications` toast daemon and Notification Center, a wallpaper picker carousel, a drag-and-drop layout editor, and a brightness/volume OSD.
- **`opill`** is its lightweight floating pill / dynamic island companion: a compact `28 px` floating clock, media and countdown timer pill with an exclusive zone, media controls, timer control card, wallpaper switching, OSD, and seamless shell switching alongside `obar`.

Both render directly to `wl_shm` ARGB8888 surfaces using FreeType and `zwlr_layer_shell_v1` with no GTK, Qt, QML, EGL, or web runtime. Existing `layout.json` settings import automatically into `config.toml`, and `obar --switch` / `opill --switch` move between the two shells without leaving dead compositor keybindings.

## Documentation

Full guides and references are published at [vyrx-dev.github.io/obar](https://vyrx-dev.github.io/obar/) and live in [`website/`](website/index.html) (preview locally with `python3 -m http.server -d website 8080`):

- [Overview](website/index.html)
- [Installation](website/installation.html) (and [`DEPENDENCIES.md`](DEPENDENCIES.md))
- [Configuration](website/configuration.html) (TOML, layout editor, gestures, placement, translucency and `opill`)
- [Modules](website/modules.html) (bar anatomy, all modules)
- [Commands](website/commands.html) (flags, IPC, shell switching, media seek, benchmarks and bindings)
- [Blur & transparency](website/blur.html) (dim mode, per-shape blur regions, namespaces and compositor rules)
- [Notifications & OSD](website/notifications-osd.html) (notification daemon, center, DND, toasts and external brightness)
- [Battery & power](website/battery-power.html) (profiles, sysfs and UPower charge limits, udev permissions and degradation)
- [Troubleshooting](website/troubleshooting.html) (symptom-first diagnostics, output and `opill` limits, reset, issue report checklist)
- [Extending obar](website/extending.html) (compiled-in module walkthrough, command catalogue wiring and checklist)
- [Contributing](website/contributing.html) (contributing, architecture, package map, invariants, verification, benchmarks and licensing)
- [Markdown export](website/docs.md) (generated from the canonical pages)

## Highlights

- **15 built-in modules**: `workspaces` (Niri IPC + scroll-step), `media` (MPRIS), `recording`, `tray` (StatusNotifierItem + dbusmenu; drawer reveals the icon group to the right of the moving chevron), `updates` (universal **last update** across NixOS, Arch/CachyOS/EndeavourOS/Manjaro/Garuda/Artix/Archcraft, Ubuntu/Debian/Pop!_OS/Mint/Kali/Zorin/elementary, Fedora/Nobara/AlmaLinux/Rocky, Void, and openSUSE with native Nerd Font distro logos), `cpu`, `memory`, `disk`, `ai`, `github`, `bluetooth`, `wifi`, `volume` (PipeWire/WirePlumber), `battery`, and `clock`.
- **Interactive cards**: Frosted-glass obsidian surfaces with sharp `0 px` corners by default (configurable via `bar.border_radius` in `config.toml`), including Wi-Fi and Bluetooth cards, a three-tab GitHub card (`Notifications`, `PRs & Issues`, `Social`) with per-tab clear, and a compact `280 px` Battery card with a flat charge state and percentage meter, `power mode` icon segments (leaf, scale, gauge) that switch to checked stacked full-label rows when the daemon reports a profile outside those three, and native UPower/sysfs `60% | 80% | 100%` charge-limit controls; selected segments use a quiet neutral silver surface with no bottom rail and active checks use the neutral silver accent, while the calendar marks today with the same clean neutral silver cell wash.
- **Timer card**: Middle-click the clock or run `obar --menu timer`. Enter a duration such as `15` (minutes), `1h30m` or `05:00` and press Enter or Start. Reset clears the field. A thin warm amber line along the desktop-facing edge of the bar shrinks toward the left as time runs out. Reopen the card for the exact time or to pause, resume or cancel. A paused timer freezes the line in gray. Suspend time counts, and the completion alert stays visible until dismissed, even during DND. Set `timer.progress = false` to hide the line; the timer menu and alarms still work.
- **Detailed system cards**: CPU (per-core vertical bar strip, clean load averages, temperature, top 5 processes), Memory (RAM and swap progress bars, top 5 processes), Disk (segmented `/` storage bar over up to six `disk.paths` folders sorted by size, plus mount meters and a one-line `used / total` header with available space), and Last Update (detailed NixOS card with separate revision and generation dates, or compact non-NixOS card). CPU, memory, disk and recording share one system tick that stops when nothing needs it; a disk-only layout ticks every 30 s.
- **Notifications & OSD**: Native `org.freedesktop.Notifications` daemon (up to 4 simultaneous sharp toasts + `+N more` overflow pill, plus event-driven native replacement toasts on audio output/input switches, power-profile changes, and wallpaper changes), Notification Center with amber-only DND toggle, and a `240×54` transient brightness/volume OSD with a source icon, a `130×6` track at `44 px`, a percentage readout, a monochrome silver track at normal levels with neutral icon and percentage, muted gray `OSDForegroundMuted` for icon, track and percentage while muted, and red `OSDAmplifiedForeground` for track, icon and percentage above `100%` when unmuted. Muting always takes precedence over amplification. Independent `overlays.notify_position` and `overlays.osd_position` settings (`auto`, `top`, `bottom`). The volume OSD shares the audio backend with the volume module and card, so it still works when that bar slot is hidden.
- **Wallpaper picker & layout editor**: Built-in 5-preview `swaybg` wallpaper carousel with filename search, plus a 3-lane drag-and-drop module editor.
- **Compositor-agnostic blur**: Double-click empty bar space to toggle `1.0` opaque ↔ `0.85` translucent mode with `ext_background_effect_v1` blur regions.

## Quick Start

### Go

Requires **Go 1.27+** with cgo enabled, `pkg-config`, a C compiler, and development headers for `freetype2`, `fontconfig`, and `libxkbcommon`. Recommended fonts: **Inter** (400/600) and **CaskaydiaCove Nerd Font**.

```bash
CGO_ENABLED=1 go build -o obar ./cmd/obar
CGO_ENABLED=1 go build -o opill ./cmd/opill
./obar    # or ./opill
```

### Nix

```bash
# Build the packaged binaries directly (./result/bin/obar and ./result/bin/opill)
nix build
./result/bin/obar    # or ./result/bin/opill

# Or build inside the development shell
nix develop --command go build -o obar ./cmd/obar
nix develop --command go build -o opill ./cmd/opill
./obar    # or ./opill
```

### AUR (planned)

```bash
yay -S obar # planned, not yet released
```

See [`DEPENDENCIES.md`](DEPENDENCIES.md) and [Installation](website/installation.html) for runtime services and optional tools.

## Common Flags & IPC

```bash
obar [-position bottom|top] [-margin N] [-github=false] [-tray-show-passive] [-wallpaper-dir DIR]
obar --switch [toggle|obar|opill]
obar --version
obar --wiki
obar --support

# Control a running instance over $XDG_RUNTIME_DIR/obar-$WAYLAND_DISPLAY.sock
obar --menu <ai|battery|bluetooth|calendar|cpu|disk|github|layout|media|memory|notifications|timer|updates|volume|wallpaper|wifi>
obar --bar [toggle|show|hide]
obar --notify <dismiss-all|restore|history|dnd [toggle|on|off]>
obar --wall [open|next|prev|random|set <index>]
obar --osd brightness <0..100>

# Companion pill: launch, switch, and control over $XDG_RUNTIME_DIR/opill-$WAYLAND_DISPLAY.sock
opill [-config PATH] [-opacity opaque|dim] [-output NAME]
opill --switch [toggle|obar|opill]
opill --pill [toggle|expand|collapse|wallpaper|clock|media|player|timer]
opill --timer <open|start <duration>|pause|resume|cancel>
opill --media <play-pause|next|prev>
opill --media seek <±seconds|percent>
opill --wall [open|next|prev|random|set <index>]
opill --osd brightness <0..100>
opill --recording stop
opill --version
opill --help
```

`obar --switch [toggle|obar|opill]` and `opill --switch [toggle|obar|opill]` gracefully hand the desktop shell between the bar and the companion pill. Bare `--switch` or `toggle` switches to the other shell.

Shared keybinding continuity: `--wall [open|next|prev|random|set <index>]` and `--osd brightness <0..100>` transparently route to whichever of `obar` or `opill` is running. Bind one command such as `obar --wall random` or `obar --osd brightness 75` and it keeps working after `--switch` without duplicate compositor bindings.

`obar --wiki` opens the [documentation](https://vyrx-dev.github.io/obar/). `obar --support` opens [Ko-fi](https://ko-fi.com/vyrxx). Both use your default browser through `xdg-open` and work even when the bar is closed. `opill --pill`, `--timer`, `--media`, and `--recording stop` require a running pill on its IPC socket; `--wall` (including bare `opill --wall` / `--wall open`) and `--osd brightness` route to whichever shell is running. Middle-click a resting or expanded pill to open the wallpaper carousel, or middle-click again to close it.

`opill --media seek` accepts signed whole seconds (`+10`, `-10`) or an absolute percentage (`0%`–`100%`), e.g. `opill --media seek +10`, `opill --media seek -10`, or `opill --media seek 50%`. Negative operands work without a `--` separator.

`opill --pill clock`, `opill --pill media`, and `opill --pill timer` choose the resting compact view and reply `ok clock`, `ok media`, `ok timer`, or `error no playing media`; `opill --pill player` opens the media card directly, including the Date/Info fallback, and replies `ok expanded`. On the compact pill a left press expands immediately on press (including over Clock text, the divider, and elapsed digits; compact Timer opens the timer card). One horizontal scroll flick moves one adjacent step with no wrap: Media right to Clock (left stays), Clock right to Timer and left to Media when eligible playing media exists, and Timer left to Clock (right stays). `opill --timer open` opens the `252×108` timer card with `5m`, `15m`, and `25m` presets; `opill --timer start <duration>` accepts values such as `5m`, `90s`, `1h30m`, or `15` (bare minutes), and `pause`, `resume`, and `cancel` control the active countdown while rejecting invalid transitions or replacing a live timer. Compact Timer shows `Timer`, `Timer 05:00`, `Paused 05:00`, or `Timer done` (`124×28`, or `138×28` with the recording dot); a finished countdown latches once, shows `Timer done` on Timer, and draws an amber `18×2` cue above the bottom edge on Clock or Media until acknowledged. The running timer uses one absolute `CLOCK_BOOTTIME` `timerfd` for the next visible second (or only completion when hidden) and holds zero timer FDs or goroutines when idle, paused, completed, or closed. The compact workspace row shows up to 11 indicators; above 11 workspaces the active mark is a numbered `34×16` capsule with `2×2` overflow dots when entries are hidden, fitted in physical pixels so rapid scrolling never shifts the row. A single red dot marks an active recording on compact views. When boot timing is valid, Clock also shows passive `HH:MM | mm:ss` elapsed time measuring recorder process age including suspend (`h:mm:ss` from an hour, whole hours from `100h`); recording start and stop never switch views. A settled left press on the dot arms a stop and only a matching left release inside the unchanged dot commits the targeted stop of the displayed recorder instance after identity revalidation (or runs `OBAR_RECORD_CMD`), with no expanded Stop button.

`updates` also answers to `last-update` and `nix`; `memory` also answers to `ram`.

IPC commands are one-shot requests to the running bar. Cards work even when their modules are hidden. Closing a card releases any backend used only by that card.

Key bar gestures: right-click empty bar for the layout editor, middle-click empty bar for wallpapers, hold-drag empty bar to move between top/bottom edges, double-click empty bar to toggle translucency, scroll over workspaces to step, middle-click workspaces to switch between the numbered and pill styles, right-click clock for Notification Center, and middle-click clock for the timer card. Do Not Disturb lives in the Notification Center and `obar --notify dnd`.

## Configuration

OBAR creates `${XDG_CONFIG_HOME:-$HOME/.config}/obar/config.toml` at startup with a commented default for all supported settings (including `wallpaper.dir`, defaulting to `<XDG Pictures>/Wallpapers`, e.g. `~/Pictures/Wallpapers`) and the default module layout. Save changes to apply them live; `obar` watches the file and hot-reloads comments-preserving edits. Remove a setting to restore its default. If an edit is invalid, OBAR logs the error and keeps the last working configuration. If `config.toml` is missing but a legacy `layout.json` exists, OBAR automatically imports it into a new `config.toml` while keeping the legacy file intact. Only the configured wallpaper directory is scanned (overridden per session by `-wallpaper-dir`). The recording indicator detects and natively stops `gpu-screen-recorder`, `wf-recorder`, and `wl-screenrec`; set `OBAR_RECORD_CMD` to override the click action. See the [configuration reference](https://vyrx-dev.github.io/obar/configuration.html#view-settings) for allowed values and the full TOML schema.

The companion pill creates `${XDG_CONFIG_HOME:-$HOME/.config}/opill/config.toml` on first run and currently reads `[island]` (`surface_opacity`, `exclusive_zone`, `output`, `recording_indicator`), `[media]` (`player`), and `[wallpaper]` (`dir`). Restart `opill` to apply config edits. `opill` renders on one selected output while wallpaper changes apply across all outputs; its expanded media panel, timer control card, and middle-click wallpaper carousel (with exclusive keyboard focus while open) are enabled, and it does not include a built-in notification daemon yet. The timer is session-local to `opill` and does not persist across shell switches. See [`OPILL_TODO.md`](OPILL_TODO.md) for the companion roadmap and current limitations.

OBAR intentionally has no theme file or configuration DSL — colors and geometry tokens live in [`internal/theme/theme.go`](internal/theme/theme.go). Core surfaces run on any `zwlr_layer_shell_v1` compositor; Niri's `$NIRI_SOCKET` supplies workspace events and focused-output hints only, with other modules independent of the compositor (multi-compositor workspace backends are tracked in [`TODO.md`](TODO.md)).

## Development

OBAR has no runtime plugin API; new modules are compiled Go packages wired through `internal/modules`, `internal/bar`, `internal/settings`, and `cmd/obar`. See [`AGENTS.md`](AGENTS.md) and [`agents/skills/`](agents/skills/) for invariants and guides.

```bash
gofmt -l cmd internal
nix develop --command go vet ./...
nix develop --command go build ./...
nix develop --command go test -race -count=1 ./...
nix develop --command golangci-lint run ./...
nix develop --command scripts/measure-idle.sh
```

## Licensing & Attribution

- OBAR is licensed under the **MIT License** — see [`LICENSE`](LICENSE) (`Copyright (c) 2026 vyrx-dev`).
- All third-party license and permission notices live under [`LICENSES/`](LICENSES/) and are indexed in [`NOTICE`](NOTICE):
  - Low-level Wayland (`internal/wl`) and canvas/FreeType (`internal/render`) plumbing adapted from **wlbar** (MIT, Copyright (c) 2026 Daniel Vigh) — [`LICENSES/wlbar-MIT.txt`](LICENSES/wlbar-MIT.txt).
  - `wlr-layer-shell-unstable-v1` protocol notice — [`LICENSES/wlr-layer-shell-unstable-v1.txt`](LICENSES/wlr-layer-shell-unstable-v1.txt).
  - `ext-background-effect-v1` protocol notice — [`LICENSES/ext-background-effect-v1-MIT.txt`](LICENSES/ext-background-effect-v1-MIT.txt).
- [`internal/theme/antigravity_mark.svg`](internal/theme/antigravity_mark.svg) is the official Antigravity IDE flat mark (Copyright Google LLC), used solely to identify that provider in the AI usage card and explicitly excluded from OBAR's MIT license (see [`NOTICE`](NOTICE)).
