# OBAR

OBAR is a lightweight, native Wayland status bar written in Go. It renders directly to `wl_shm` ARGB8888 surfaces using FreeType and `zwlr_layer_shell_v1` with no GTK, Qt, QML, EGL, or web runtime.

It ships as a single binary providing a full-width edge-to-edge bar, interactive in-bar cards, a built-in `org.freedesktop.Notifications` toast daemon, a wallpaper picker carousel, and a brightness/volume OSD.

## Features & Modules

OBAR includes 15 compiled-in bar modules, arranged across three customizable sections (`left`, `center`, `right`):

| Module | Default slot | Summary & interaction |
|---|---|---|
| `workspaces` | Left | Full-height (`28 px`) flush workspace cells with instant compositor-driven switching and four visual states: focused, active on an unfocused monitor, urgent (`2 px` bottom bar), and inactive. Left-click switches workspace; scroll steps to the previous/next workspace on that output. |
| `media` | Center | MPRIS now-playing label (`artist • title`, 55-rune cap) with playing/paused tones. Left-click opens the media card (cover art, seek bar, transport controls, player picker); right-click toggles play/pause; middle-click toggles compact mode (headphones glyph + title, 32-rune cap). |
| `recording` | Right | Appears when `gpu-screen-recorder` is running; left-click invokes `~/Scripts/screenrecord`. |
| `tray` | Right | Native `StatusNotifierItem` host and watcher with in-bar `com.canonical.dbusmenu` cards (including nested submenus) and normal ↔ hover-drawer toggle on middle-click. |
| `nix` | Right | Days since `/etc/nixos/flake.lock` modification (inotify-driven) with ok / warning / critical thresholds. |
| `cpu` | Right | `/proc/stat` usage on a shared 2 s tick, turning danger red at `>= 92%`. |
| `memory` | Right | Used GiB (`MemTotal - MemAvailable`) on the shared 2 s tick. |
| `disk` | Right | Root filesystem (`/`) usage percentage, sampled every 30 s on the shared tick. |
| `ai` | Right | Read-only AI usage via `ai-usagebar usage --json` (warning `>= 75%`, critical `>= 92%`). Left-click opens the multi-account meter card with model-pool headings. |
| `github` | Right | Read-only notifications, followers, and stars via authenticated `gh api` (plus explicit mark-all-read). Left-click opens the tabbed feed card. |
| `bluetooth` | Right | BlueZ adapter/device status over D-Bus. Left-click opens the redesigned device/pairing card with pinned connected hero cards, `paired`/`available` sections, and card-scoped `org.bluez.Agent1`. |
| `wifi` | Right | NetworkManager wireless strength glyph or `eth <ifname>`. Left-click opens the redesigned network card with a pinned connected hero card (band, IP, signal, forget/disconnect), tiered signal icons, `saved` badges, and inline password prompt. |
| `volume` | Right | PipeWire/WirePlumber level and mute state. Left-click opens the output/input/app audio card; right-click toggles mute; scroll adjusts volume. |
| `battery` | Right | UPower charge level and charging/critical states. Left-click opens the compact power popover with a live charge meter and `power-profiles-daemon` selector. |
| `clock` | Right | Minute-boundary local `HH:MM` clock (refreshed on logind resume). Left-click opens the Monday-first calendar (click month/year title to jump back to today); right-click opens the Notification Center; middle-click toggles Do Not Disturb. |

Additional built-in surfaces:
- **Notifications (`obar-notify`) & Notification Center**: Native `org.freedesktop.Notifications` daemon displaying up to 4 simultaneous rounded toasts with a clickable `+N more` overflow pill when more arrive, automatic timeout dismissal, action buttons, and critical accent strip. The right-aligned Notification Center shows newest-first rounded cards (5 visible with smooth scrolling for the rest), a header Do Not Disturb toggle, checkmark clear-all button, and quiet individual dismiss buttons.
- **Wallpaper picker (`obar-menu`)**: Five-preview carousel with instant filename search, disk thumbnail cache, and per-output apply via `swaybg`.
- **Brightness & volume OSD (`obar-osd`)**: Transient `240×48` rounded capsule driven by `/sys/class/backlight` `poll(2)` and PipeWire events, with zero idle timers or buffers while hidden.
- **Layout editor (`obar-menu`)**: Three rounded-lane drag-and-drop panel (`left`, `center`, `right`) to reorder, move, or disable any module.

## Installation & Building

### With Nix (recommended)

The repository provides a complete development shell in [`flake.nix`](flake.nix):

```bash
nix develop
go build -o obar ./cmd/obar
```

### Standard Go build (non-Nix)

OBAR requires **Go 1.27+** with cgo enabled and the following C development libraries:

- `freetype2`
- `fontconfig`
- `libxkbcommon`
- `pkg-config` and a C compiler (`gcc`)

Recommended fonts (resolved through fontconfig):
- **Inter** (weights 400 and 600)
- **CaskaydiaCove Nerd Font** (module glyphs, chevrons, and media controls)

```bash
CGO_ENABLED=1 go build -o obar ./cmd/obar
```

See [`DEPENDENCIES.md`](DEPENDENCIES.md) for the complete breakdown of required runtime services (D-Bus, UPower, NetworkManager, PipeWire/WirePlumber, `power-profiles-daemon`) and optional tools (`swaybg`, `imagemagick`, `gh`, `ai-usagebar`, `xdg-open`, `gpu-screen-recorder`) along with what degrades cleanly when an optional tool is absent.

## CLI Flags & IPC Commands

### Startup flags

```text
obar [flags]
```

| Flag | Default | Description |
|---|---|---|
| `-version` | `false` | Print version and exit. |
| `-position` | `bottom` | Screen edge for the bar: `bottom` or `top`. An explicit flag wins for the session and is not written back to `layout.json`. |
| `-margin` | `0` | Gap in logical pixels between OBAR and its screen edge (for coexisting with another reserved strip). |
| `-tray-show-passive` | `false` | Show `StatusNotifierItem` icons whose status is `Passive`. |
| `-github` | `true` | Enable the read-only GitHub module when authenticated `gh` is available (`-github=false` disables it). |
| `-wallpaper-dir` | *(XDG list)* | Directory to scan for wallpapers. Repeatable; replaces the default XDG directory search list. |

### Runtime IPC commands

A running OBAR instance listens on `$XDG_RUNTIME_DIR/obar-$WAYLAND_DISPLAY.sock`. One-shot commands talk to the active bar and exit without starting a second instance (mutually exclusive):

```bash
# Open a card on the focused output (bare --menu or --menu list prints all names)
obar --menu wifi
obar --menu bluetooth
obar --menu volume        # alias: audio
obar --menu media
obar --menu calendar      # alias: clock
obar --menu ai
obar --menu github
obar --menu battery       # alias: power
obar --menu notifications # alias: history
obar --menu layout
obar --menu wallpaper

# Show, hide, or toggle the bar on every output (session-only; bare --bar toggles)
obar --bar [toggle|show|hide]

# Control the built-in notification daemon (bare --notify prints commands)
obar --notify dismiss-all
obar --notify restore
obar --notify history
obar --notify dnd [toggle|on|off]   # bare dnd prints on|off

# Open the wallpaper picker or switch wallpapers directly (bare --wall opens picker)
obar --wall [open|next|prev|random|set <index>]
```

## Interactive Controls & Persistence

- **Left-click a module**: Open its interactive card (or switch workspace / toggle recording).
- **Scroll over workspaces**: Step to the previous/next workspace on that output.
- **Right-click clock**: Open the Notification Center.
- **Middle-click clock**: Toggle Do Not Disturb.
- **Click calendar month/year title**: Jump back to the current month.
- **Right-click empty bar**: Toggle the 3-column drag-and-drop layout editor.
- **Middle-click empty bar**: Open the wallpaper picker carousel.
- **Left-click, hold & drag empty bar**: Move the bar between the bottom and top screen edges.
- **Double-click empty bar**: Toggle base surface opacity between `1.0` (opaque) and `0.85` (translucent / blurred). Text, icons, borders, and inner panels remain opaque.
- **Middle-click an icon module** (`cpu`, `memory`, `disk`, `ai`, `github`, `bluetooth`, `wifi`, `volume`, `battery`, `nix`): Toggle between icon and text label.
- **Middle-click media**: Toggle between full `artist • title` and compact headphones + title mode.
- **Middle-click tray**: Toggle between normal icon row and hover-expanded chevron drawer.

### Persistence

All user state persists in a single JSON file:

```text
${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json
```

It stores module ordering/visibility (`modules`) and view preferences (`settings.barPosition`, `settings.trayMode`, `settings.surfaceOpacity`, `settings.mediaCompact`, `settings.mediaPlayer`, `settings.textModules`) plus the optional `settings.borderRadius`. Deleting `layout.json` (or its `modules` key) restores the defaults.

Notification popups and OSDs also support independent placement overrides under `settings` via `notifyPosition` and `osdPosition` (`"auto"`, `"top"`, or `"bottom"`). Both default to `"auto"` (opposite the bar edge); setting `"top"` or `"bottom"` pins either overlay independently and clears the bar automatically when sharing an edge.

`settings.borderRadius` is an optional integer from `0` to `16` (values above `16` are clamped). When omitted, menus, panels and Notification Center cards stay crisp sharp at `0 px` while floating notification popups and OSDs stay softly rounded at `8 px`. Set it to round every menu surface; for example `4` gives `4 px` outer cards with `2 px` inner panels, and `8` gives `8 px` cards with `6 px` inner panels.

OBAR intentionally has **no theme file or configuration DSL**. Colors, typography, and geometry tokens are compiled-in constants in [`internal/theme/theme.go`](internal/theme/theme.go); only the optional `settings.borderRadius` overrides menu radii at runtime.

## Compositor Compatibility & Blur

- **Core bar, cards, OSD, and notifications** work on any Wayland compositor implementing `zwlr_layer_shell_v1` and `wl_shm`.
- **Workspaces** currently connect to Niri's `$NIRI_SOCKET` IPC stream (if unset, the bar runs cleanly without workspace cells). Multi-compositor workspace backend support (`ext_workspace_v1`, Hyprland, Sway, River, dwl/MangoWC) is planned post-release; see [`TODO.md`](TODO.md).

### Translucent mode & `ext_background_effect_v1` blur

When toggled to translucent mode (`0.85`, double-click on empty bar), OBAR advertises compositor-agnostic blur regions via `ext_background_effect_v1` matching the exact rounded shapes of `obar`, `obar-menu`, `obar-osd`, and `obar-notify`. When switched back to opaque (`1.0`), OBAR submits an empty blur region so the compositor pays zero blur cost and draws no corner halo.

Pair this with compositor layer blur rules targeting only those four namespaces (never apply blur to `obar-menu-catcher` or `obar-drag-preview`, and never set compositor-level `opacity`, which would fade text and icons):

**Niri 26.04+** *(verified)*:

```kdl
layer-rule {
    match namespace="^obar$"
    match namespace="^obar-menu$"
    match namespace="^obar-osd$"
    match namespace="^obar-notify$"
    background-effect {
        blur true
        xray true
    }
}
```

**Hyprland** *(documented for compositors with layer blur rules; not locally tested)*:

```ini
layerrule = blur, ^obar$
layerrule = xray 1, ^obar$
layerrule = ignorealpha 0.1, ^obar$

layerrule = blur, ^obar-menu$
layerrule = xray 1, ^obar-menu$
layerrule = ignorealpha 0.1, ^obar-menu$

layerrule = blur, ^obar-osd$
layerrule = xray 1, ^obar-osd$
layerrule = ignorealpha 0.1, ^obar-osd$

layerrule = blur, ^obar-notify$
layerrule = xray 1, ^obar-notify$
layerrule = ignorealpha 0.1, ^obar-notify$
```

Compositors without layer blur or `xray` stay crisp in the default `1.0` opaque mode.

## Architecture & Contributing

```text
cmd/obar/             entry point, CLI flags, IPC server, card/module wiring
internal/wl/          Wayland client, layer-shell, wl_shm, seat input, blur regions
internal/render/      ARGB8888 software canvas, FreeType text, supersampled shapes, easing
internal/theme/       neutral obsidian palette, radii, spacing, motion, and opacity tokens
internal/bar/         per-output bar surface, 3-section layout, hit boxes, drag/double-click
internal/modules/     one renderer file per bar module
internal/menu/        popup surface, reusable row-list cards, calendar, layout editor, wallpaper carousel
internal/osd/         lazy overlay capsule for brightness and volume
internal/notify/      org.freedesktop.Notifications daemon, toast model, animated strips
internal/settings/    atomic layout.json loader/writer
internal/{niri,clock,nixupdate,system,network,bluetooth,brightness,battery,audio,powerprofile,mpris,artwork,aiusage,github,tray,wallpaper,svgicon}/
                      focused backend clients and helpers
```

OBAR does not have a runtime plugin API. Adding a new module or card means writing a compiled Go package/file and wiring it through `internal/modules`, `internal/bar`, `internal/settings`, and `cmd/obar`.

For codebase invariants and task-specific guides, see [`AGENTS.md`](AGENTS.md) and the scoped skills under [`agents/skills/`](agents/skills/).

### Development verification

```bash
gofmt -l cmd internal
nix develop --command go vet ./...
nix develop --command go test -race -count=1 ./...
nix develop --command scripts/measure-idle.sh   # idle RSS, CPU ticks, context switches, first-frame latency
```

## Licensing & Attribution

- OBAR is licensed under the **MIT License** — see [`LICENSE`](LICENSE) (`Copyright (c) 2026 vyrx-dev`).
- All third-party license and permission notices live under [`LICENSES/`](LICENSES/) and are indexed in [`NOTICE`](NOTICE):
  - Low-level Wayland (`internal/wl`) and canvas/FreeType (`internal/render`) plumbing adapted from **wlbar** (MIT, Copyright (c) 2026 Daniel Vigh) — [`LICENSES/wlbar-MIT.txt`](LICENSES/wlbar-MIT.txt).
  - `wlr-layer-shell-unstable-v1` protocol notice — [`LICENSES/wlr-layer-shell-unstable-v1.txt`](LICENSES/wlr-layer-shell-unstable-v1.txt).
  - `ext-background-effect-v1` protocol notice — [`LICENSES/ext-background-effect-v1-MIT.txt`](LICENSES/ext-background-effect-v1-MIT.txt).
- [`internal/theme/antigravity_mark.svg`](internal/theme/antigravity_mark.svg) is the official Antigravity IDE flat mark (Copyright Google LLC), used solely to identify that provider in the AI usage card and explicitly excluded from OBAR's MIT license (see [`NOTICE`](NOTICE)).
