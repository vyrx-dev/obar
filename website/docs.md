# A quieter Wayland bar.

Switch workspaces, control your music and adjust your desktop without leaving the bar.

[Install](https://vyrx-dev.github.io/obar/installation.html)

![Obar top bar across a softly blurred alpine dusk wallpaper with the Battery menu open showing 78 percent charge, Balanced power mode and an 80 percent charge limit.](assets/screenshots/hero-battery.png)

## Make it yours.

Right-click an empty space to rearrange the bar.

![Native layout editor card with left, center and right columns of module rows.](assets/screenshots/menu-layout.png)

## Your music, one click away.

Click the track to open your player's controls.

![Native media menu showing Night Drive by Violet Arc with cover art, a progress bar and transport controls.](assets/screenshots/menu-media.png)

Enjoying Obar? You can support its development on [Ko-fi](https://ko-fi.com/vyrxx).

# Installation

Build Obar from a checkout with Go or Nix, start one shell with your compositor, and learn the first few gestures. Every method builds both `obar` and its floating pill companion `opill`.

## Requirements

Use a Linux Wayland compositor with `zwlr_layer_shell_v1`, plus Inter (regular and semibold) and CaskaydiaCove Nerd Font. Building from source needs Go 1.27+ with cgo enabled, a C compiler, `pkg-config`, and development headers for FreeType, fontconfig and libxkbcommon.

Workspaces currently require Niri through `$NIRI_SOCKET`. The rest of the bar runs on any layer-shell compositor.

## Build with Go

From an available checkout, build both binaries directly. The same commands work with `go install` when the checkout is not needed.

```bash
git clone https://github.com/vyrx-dev/obar
cd obar
CGO_ENABLED=1 go build -o obar ./cmd/obar
CGO_ENABLED=1 go build -o opill ./cmd/opill
./obar
```

Replace `./obar` with `./opill` to start the floating pill instead. Put both binaries somewhere on your `PATH`, such as `~/.local/bin`, before wiring compositor autostart.

## Build with Nix

On x86-64 Linux, the repository flake packages both binaries with the pinned Go toolchain and native libraries.

```bash
git clone https://github.com/vyrx-dev/obar
cd obar
nix build
./result/bin/obar
./result/bin/opill
```

To hack on the code instead, enter the development shell and build into the checkout:

```bash
nix develop
CGO_ENABLED=1 go build -o obar ./cmd/obar
CGO_ENABLED=1 go build -o opill ./cmd/opill
```

## Release packages

Tagged releases are published on the [GitHub Releases page](https://github.com/vyrx-dev/obar/releases). Each release carries a `.tar.gz` archive containing both executables, plus `.deb`, `.rpm` and Arch packages when GoReleaser publishes them. Download the package that matches your distribution from that page and install it with your package manager. An `obar-bin` AUR package is configured in the release workflow; only use it when it appears in the AUR.

## Launch one shell

Run either `obar` or `opill`, not both at once. Start it from your compositor's autostart path so it inherits `WAYLAND_DISPLAY`, `XDG_RUNTIME_DIR` and `DBUS_SESSION_BUS_ADDRESS`. To change shells later, switch in place with `obar --switch opill` and return with `opill --switch obar`; see [shell switching](https://vyrx-dev.github.io/obar/commands.html#shell-switch).

### Niri

Add one line to your Niri config. `spawn-at-startup` runs the process after the compositor is ready.

```kdl
spawn-at-startup "obar"
```

### Hyprland and Sway

Use the equivalent autostart hook in your compositor config. Hyprland uses `exec-once`; Sway uses `exec`.

```ini
exec-once = obar
```

```bash
exec obar
```

## First interactions

1. Click the clock for the calendar, middle-click it for the timer, or right-click it for the Notification Center.

2. Right-click an empty space on the bar to open the [layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor). Middle-click empty space to open the wallpaper picker.

3. Scroll over the workspace row to step, double-click empty space to toggle dim surfaces, or drag empty space between the top and bottom edges.

Bind a command such as `obar --menu wifi` to a key in your compositor; run `obar --menu` for all card names. Pill commands and shell switching are listed in [Commands](https://vyrx-dev.github.io/obar/commands.html#ipc).

## Runtime tools by feature

Install only what you use. A missing optional service hides its module or shows a placeholder instead of crashing the bar.

| Feature | What it needs |
| --- | --- |
| Audio and OSD | PipeWire and WirePlumber. `wpctl` controls levels; `pactl` and PipeWire's PulseAudio service provide devices, app streams and change events. |
| Media and tray | A session bus and an MPRIS player. Tray applications must support StatusNotifierItem and dbusmenu. |
| Network and Bluetooth | NetworkManager for networking and BlueZ for Bluetooth. |
| Power and battery | UPower for charge state, `powerprofilesctl` for power modes. Charge limits depend on hardware; see [Battery](https://vyrx-dev.github.io/obar/modules.html#module-battery). |
| Wallpapers | Put images in `~/Pictures/Wallpapers`. ImageMagick speeds up previews; install `swaybg` to apply wallpapers. |
| GitHub | Install `gh` and run `gh auth login` with notification access. |
| AI usage | Configure your accounts in `ai-usagebar` and verify them with `ai-usagebar usage --json`. |
| Recording | One of `gpu-screen-recorder`, `wf-recorder` or `wl-screenrec`. Obar detects it and stops it natively on click; set `OBAR_RECORD_CMD` to override the click action. |
| Links | `xdg-open` from `xdg-utils` opens documentation and support links. |

**NixOS:** enable services such as `services.upower.enable` and `networking.networkmanager.enable` in your system configuration, and add command line tools to `environment.systemPackages` or your user profile.

To let Obar own notifications, stop any other notification daemon such as `mako` or `dunst`. Only one process can own `org.freedesktop.Notifications` at a time; see [Notifications & OSD](https://vyrx-dev.github.io/obar/notifications-osd.html#daemon).

# Configuration

Edit `${XDG_CONFIG_HOME:-$HOME/.config}/obar/config.toml` and save to apply changes live. Right-click empty space on the bar to move and hide modules without editing the file. The companion pill uses a separate [`opill/config.toml`](https://vyrx-dev.github.io/obar/configuration.html#opill-config).

## A working config

TOML tables group settings by surface. Save the file and Obar applies the valid configuration immediately; remove a key to restore its default. A small working example:

```toml
[bar]
position = "top"
surface_opacity = "dim"
border_radius = 14

[modules]
left = ["workspaces"]
center = ["media"]
right = ["bluetooth", "wifi", "volume", "battery", "clock"]

[overlays]
notify_position = "auto"
osd_position = "top"
```

### Bar, popups and overlays

| Key | Values | Default | Effect |
| --- | --- | --- | --- |
| `bar.position` | `bottom`, `top` | `bottom` | Screen edge for the bar. Drag the bar to either edge; the `-position` flag overrides this for one session. |
| `bar.surface_opacity` | `opaque`, `dim` | `opaque` | Dim lowers base surface alpha to 217/255 (about 0.85). Double-click empty space to toggle it. See [translucency](https://vyrx-dev.github.io/obar/configuration.html#translucency). |
| `bar.border_radius` | integer 0 to 16 | `0` | Round menu card and OSD corners in logical pixels. The bar itself stays square. |
| `overlays.notify_position` | `auto`, `top`, `bottom` | `auto` | Notification strip edge. `auto` sits opposite the bar. See [placement](https://vyrx-dev.github.io/obar/configuration.html#placement). |
| `overlays.osd_position` | `auto`, `top`, `bottom` | `auto` | Brightness and volume capsule edge, independent of notifications. |

### Workspaces, tray, modules and labels

| Key | Values | Default | Effect |
| --- | --- | --- | --- |
| `bar.workspace_style` | `numbers`, `pills` | `numbers` | Workspace row form. Middle-click the row to switch. Requires Niri. |
| `bar.tray_mode` | `normal`, `drawer` | `normal` | Show all tray icons, or keep them behind a hover drawer. |
| `modules.left`, `modules.center`, `modules.right` | arrays of module IDs | workspaces, media, full right chain | Enabled modules per column, ordered left to right. Omit an ID to disable that module. |
| `modules.text` | array of module IDs | `[]` | Draw text labels instead of icons. Supported IDs: `cpu`, `memory`, `disk`, `ai`, `github`, `wifi`, `volume`, `battery`, `bluetooth`, `updates`. |
| `modules.hidden` | array of `section:id` | omitted | Optional memory for a hidden module placed outside its default section, such as `'left:disk'`. |

### Media, timer, storage and wallpapers

| Key | Values | Default | Effect |
| --- | --- | --- | --- |
| `media.player` | player key or bus name | `""` | Preferred MPRIS player. Pick a player in the media menu; an empty value restores automatic selection. |
| `media.compact` | `false`, `true` | `false` | Show only the headphones icon instead of icon and title. |
| `timer.progress` | `true`, `false` | `true` | Set to `false` to hide the countdown line. Timer alarms still work. |
| `disk.paths` | 0 to 6 paths | `~/Downloads`, `~/Desktop`, `~/Music`, `~/Pictures`, `~/Videos` | Folders scanned for the Disk card. Use `[]` to skip the folder scan. |
| `wallpaper.dir` | directory path | `~/Pictures/Wallpapers` | Directory scanned by the wallpaper picker. The `-wallpaper-dir` flag overrides it for one session. |

## Arrange modules in the bar

Right-click empty bar space or run `obar --menu layout`. Drag a module within a column to reorder it, drag it across columns to move it, and uncheck it to hide it without losing its place. Obar saves each settled drop or toggle and preserves your comments and unrelated keys.

![Native layout editor card with left, center and right columns of module rows.](assets/screenshots/menu-layout.png)

- **Left:** Start of the bar. Workspaces sits here by default.
- **Center:** Centered group. Media sits here by default.
- **Right:** Right chain. Uncheck a row to hide it without losing its place.

Native layout editor at 1:1 scale, border_radius = 14, with dim surfaces.

### Module columns

To hide Disk by hand, remove `"disk"` from `modules.right`; Obar remembers it as disabled in its default section. To remember a hidden module placed outside its default section, list it as `section:id` in optional `modules.hidden`.

```toml
[modules]
left = ["workspaces"]
center = ["media"]
right = ["recording", "tray", "updates", "cpu", "memory", "ai", "github", "bluetooth", "wifi", "volume", "battery", "clock"]
text = []
hidden = ["left:disk"]
```

Use the IDs from the [module reference](https://vyrx-dev.github.io/obar/modules.html#reference). Each array is ordered left to right inside its column. At startup, a known ID missing from all three enabled arrays is disabled, unknown IDs are dropped, the first duplicate wins, and legacy `nix` migrates to `updates`. On live reload, an unknown module ID in `modules.left`, `modules.center` or `modules.right` rejects the edit and keeps the last working configuration.

### Mouse shortcuts

| Gesture | Action |
| --- | --- |
| Right-click empty bar | Open or close the layout editor. |
| Middle-click empty bar | Open the wallpaper picker. |
| Hold and drag empty bar | Move the bar between the bottom and top edges. A settled drop saves `bar.position`. |
| Double-click empty bar | Toggle base surface opacity between opaque and dim. |
| Middle-click an icon module | Switch that module between its glyph and its text label. |
| Middle-click media | Toggle between the headphones and title label and the headphones alone. |
| Middle-click tray | Toggle the normal icon row and the hover drawer. |
| Middle-click workspaces | Switch between numbered and pill styles. |
| Left-click an inactive workspace | Focus it. Scroll over the row to step through workspaces on that output. |
| Left-click the clock | Open the month calendar. Click the month or year title to return to today. |
| Middle-click the clock | Open the countdown timer card. |
| Right-click the clock | Open the Notification Center; Do Not Disturb lives in its bell. |
| Right-click media | Toggle play or pause. |
| Right-click volume; scroll on it | Toggle mute; scroll to step the output level and raise the OSD. |

## Where overlays appear

Left, or top in the narrow diagram: a top bar puts automatic overlays at the bottom. Right, or bottom when narrow: a bottom bar puts automatic overlays at the top.

How `notify_position = "auto"` and `osd_position = "auto"` resolve against each bar edge.

```toml
[bar]
position = "top"

[overlays]
notify_position = "top"
osd_position = "auto"
```

A pinned overlay that shares the bar's edge clears the bar height and margin with the native gap. The bar's exclusive zone and its external margin stay independent: the zone reserves the bar height, while `-margin` moves the bar inward from the edge.

## What gets blurred

The compositor blurs the wallpaper inside a rounded region behind the bar and cards. Obar draws its native foreground afterwards, so text, icons and strokes stay sharp.

Why lowering a whole window with compositor opacity softens text, while Obar lowers only the base surface.

Double-click empty bar space, or set the dim surface level directly:

```toml
[bar]
surface_opacity = "dim"
```

Dim mode lowers only the base fill of the bar, menu cards, the OSD capsule and notification toasts to 217/255. Text, icons, borders, dividers and inner panels stay opaque. Obar binds `ext_background_effect_v1` when the compositor advertises it and submits per-shape blur regions derived from the same geometry it paints, including inward rounding so HiDPI edges and animations never leak into transparent corners. In opaque mode it submits an explicit empty region, never a null region, so a compositor with no opacity effect pays nothing and draws no corner halo. Compositors without layer blur still render the 217/255 translucent surface without the backdrop blur; only the blur behind it depends on compositor support.

### Layer namespaces

Blur only the four visible surfaces. Never blur the full-screen click catcher or the drag preview; a broad expression such as `^obar` matches both.

| Namespace | Role | Blur? |
| --- | --- | --- |
| `obar` | Bar strip on the top layer. | Yes |
| `obar-menu` | Popup cards, prompts and pickers. | Yes |
| `obar-osd` | Brightness and volume capsule. | Yes |
| `obar-notify` | Notification strip, one rounded region per toast. | Yes |
| `obar-menu-catcher` | Transparent full-screen outside-click catcher. | Never |
| `obar-drag-preview` | Temporary drag ghost strip. | Never |

### Niri

Verified against Niri 26.04 and later. Match each full namespace exactly and enable background blur with `xray`.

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

### Hyprland

Documented for compositors with layer blur rules. The snippet is not locally tested by the project; adjust it to your Hyprland version if the syntax has moved.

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

Do not set compositor `opacity` on the layer: it fades text and icons along with the background and ignores Obar's per-shape regions. Use `bar.surface_opacity` or the double-click gesture and let the compositor blur the background behind the surface. While opaque, Obar submits an empty blur region, so a remaining halo means a catch-all compositor rule is blurring the surface anyway.

## Reload, reset and migration

Obar creates `config.toml` on first launch. A directory watch applies external saves immediately, and interactive changes use a surgical TOML patch that keeps comments, blank lines, formatting and unknown keys. Obar fills missing defaults on startup or the next save.

If `config.toml` is missing and a legacy `layout.json` exists in the same directory, Obar imports the legacy values into a fresh `config.toml` and leaves `layout.json` intact. Once `config.toml` exists, it is the only settings file Obar reads and writes.

Invalid TOML, or an invalid known setting such as `border_radius = 20` outside `0..16`, stops the whole edit from loading and Obar keeps the last working configuration. Check the log for `obar: settings reload:`, fix the value and save again. To reset without restarting, save an empty file or remove tables and keys; defaults apply on reload. Back up the file first. If a legacy `layout.json` is still present, deleting only `config.toml` re-imports it on the next start, so remove or update it too for factory defaults.

### Default config.toml

The generated file contains commented sections for every supported setting and the default module columns. TOML supports `#` comments, and Obar preserves them across layout edits. The `wallpaper.dir` value below shows a typical home layout; Obar resolves your XDG Pictures directory on first run.

**Complete default file**

```toml
# obar configuration
# Edit values below; obar hot-reloads changes automatically.

[bar]
# Bar screen edge: "top" or "bottom"
position = "bottom"
# Surface transparency: "opaque" or "dim" (compositor blur where supported)
surface_opacity = "opaque"
# Menu corner radius: 0..16 (0 = sharp architectural planes)
border_radius = 0
# Workspace indicator style: "numbers" or "pills"
workspace_style = "numbers"
# System tray layout: "normal" or "drawer"
tray_mode = "normal"

[overlays]
# Notification popup edge: "auto" (opposite bar), "top", or "bottom"
notify_position = "auto"
# Volume/brightness OSD edge: "auto" (opposite bar), "top", or "bottom"
osd_position = "auto"

[modules]
# Enabled modules per column, ordered left to right.
# Remove a module name to disable it.
left = ["workspaces"]
center = ["media"]
right = ["recording", "tray", "updates", "cpu", "memory", "disk", "ai", "github", "bluetooth", "wifi", "volume", "battery", "clock"]
# Modules rendered with text labels instead of icons
text = []

[media]
# Preferred MPRIS player key or bus name (empty = automatic)
player = ""
# Show only the headphones icon (true or false)
compact = false

[timer]
# Show countdown progress bar along the bar edge (true or false)
progress = true

[disk]
# Up to 6 directories or mount points shown in the Disk card
paths = ["~/Downloads", "~/Desktop", "~/Music", "~/Pictures", "~/Videos"]

[wallpaper]
# Directory scanned by the wallpaper picker (default: XDG Pictures/Wallpapers)
dir = "~/Pictures/Wallpapers"
```

## Companion pill config

`opill` seeds `${XDG_CONFIG_HOME:-$HOME/.config}/opill/config.toml` on first run. Edit the file and restart `opill` to apply changes; it does not hot-reload its config in this build. The `-config`, `-opacity` and `-output` flags override the file for that run. A working example:

```toml
[island]
surface_opacity = "dim"
exclusive_zone = true
output = "eDP-1"
recording_indicator = true

[media]
player = ""

[wallpaper]
dir = ""
```

![Compact floating pill showing headphones and the title Night Drive on a softly blurred alpine dusk wallpaper.](assets/screenshots/pill-media.png)

Native compact playing media pill at 1:1 scale.

![Expanded floating island showing the clock 10:24, Night Drive by Violet Arc, and previous, pause and next controls on a softly blurred wallpaper.](assets/screenshots/pill-expanded.png)

Native expanded media controls at 1:1 scale.

The expanded media panel is the only enabled panel in this build. `exclusive_zone = true` reserves 34 px at the top (6 px top margin plus the 28 px compact pill) so tiled windows never sit under the pill. With `exclusive_zone = false`, windows may extend beneath the floating pill. Set `island.output` to a connector name such as `eDP-1`; an empty value targets the focused or primary output. `recording_indicator` shows a red dot while a supported recorder runs, and clicking the dot sends the native stop action or runs `OBAR_RECORD_CMD`. Wallpaper changes apply across all outputs, while the pill renders on one selected output, and `opill` does not include a built-in `org.freedesktop.Notifications` daemon yet.

| Pill gesture | Action |
| --- | --- |
| Left-click the compact pill | Open the expanded media controls. |
| Left-click the expanded pill or outside it | Collapse back to the compact pill. |
| Left-click previous, play or pause, next | Send the transport command to the selected MPRIS player. |
| Scroll on the compact pill | Step to the previous or next workspace through Niri. |
| Scroll in the expanded media controls | Step the volume level. |
| Scroll while a volume OSD is visible | Step the volume level. The brightness OSD is display-only in this build; scrolling it does not step a level. |
| Left-click the recording dot | Stop the active recording through the native stop path or `OBAR_RECORD_CMD`. |

Commands for the pill live in [Commands](https://vyrx-dev.github.io/obar/commands.html#opill). See [OPILL_TODO.md](https://github.com/vyrx-dev/obar/blob/main/OPILL_TODO.md) for the companion roadmap and current limitations.

See [startup options](https://vyrx-dev.github.io/obar/commands.html#flags) or [commands for a running shell](https://vyrx-dev.github.io/obar/commands.html#ipc).

# Modules

Obar ships fifteen bar modules and a built-in wallpaper picker. Each module appears only when its feature is enabled and its backend is available; a missing service hides the module or shows a placeholder instead of crashing the bar.

## Bar anatomy

The bar is organised into three sections: left-aligned modules, an optional centered group and a right-aligned chain. Click a module to open its card, middle-click supported modules to switch between icons and text labels, and right-click empty space to open the [layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor).

![Obar top bar with four workspaces on the left, the playing track Night Drive in the center, and Bluetooth, Wi-Fi, volume, battery and clock on the right, over a blurred alpine wallpaper.](assets/screenshots/bar.png)

- **Workspaces:** Click to focus or scroll to step through the row.
- **Media:** Click for player controls; right-click to play or pause.
- **System:** Bluetooth, Wi-Fi, volume, battery and the clock.

Native bar at 1:1 scale, border_radius = 14, with dim surfaces. Workspaces read Niri's event stream from `$NIRI_SOCKET`.

## Module index

- [`workspaces`](https://vyrx-dev.github.io/obar/modules.html#module-workspaces)

- [`media`](https://vyrx-dev.github.io/obar/modules.html#module-media)

- [`recording`](https://vyrx-dev.github.io/obar/modules.html#module-recording)

- [`tray`](https://vyrx-dev.github.io/obar/modules.html#module-tray)

- [`updates`](https://vyrx-dev.github.io/obar/modules.html#module-updates)

- [`cpu`](https://vyrx-dev.github.io/obar/modules.html#module-cpu)

- [`memory`](https://vyrx-dev.github.io/obar/modules.html#module-memory)

- [`disk`](https://vyrx-dev.github.io/obar/modules.html#module-disk)

- [`ai`](https://vyrx-dev.github.io/obar/modules.html#module-ai)

- [`github`](https://vyrx-dev.github.io/obar/modules.html#module-github)

- [`bluetooth`](https://vyrx-dev.github.io/obar/modules.html#module-bluetooth)

- [`wifi`](https://vyrx-dev.github.io/obar/modules.html#module-wifi)

- [`volume`](https://vyrx-dev.github.io/obar/modules.html#module-volume)

- [`battery`](https://vyrx-dev.github.io/obar/modules.html#module-battery)

- [`clock`](https://vyrx-dev.github.io/obar/modules.html#module-clock)

- [`wallpaper`](https://vyrx-dev.github.io/obar/modules.html#module-wallpaper) (picker)

### `workspaces` left by default

- **source:** Niri `$NIRI_SOCKET` JSON event stream
- **requires:** Niri with `$NIRI_SOCKET` in the session environment
- **states:** focused, active elsewhere, urgent, inactive
- **actions:** left-click focus, scroll to step, middle-click style

Left-click an inactive workspace to focus it, or scroll over the row to step through workspaces on that output. Middle-click switches between numbered and pill styles; the choice persists as `bar.workspace_style` in `config.toml`. In pill style a bright capsule marks the focused workspace, a quieter capsule marks the active workspace on another monitor, and a red dot signals urgency. Without `$NIRI_SOCKET` the row is absent and the rest of the bar is unchanged.

### `media` center by default

- **source:** MPRIS over the session D-Bus
- **requires:** Session bus and an MPRIS player publishing artist or title
- **label:** headphones plus title, capped at 32 runes
- **actions:** left card, right play or pause, middle compact label

Left-click opens the card to seek, change tracks, play or pause, or pin a player. A check marks the saved selection; choosing Automatic clears the pin, and a disconnected pin falls back to the active player until it returns. Right-click the bar label toggles play or pause. Middle-click hides the title and keeps the headphones icon, persisted as `media.compact`.

Cover art accepts local `file://` and `data:` URLs only, capped at 2 MB and 16 megapixels; remote art falls back to a neutral placeholder. The label hides when no eligible player is present, and the card says `no media`.

![Native media menu showing Night Drive by Violet Arc with cover art, progress bar and transport controls.](assets/screenshots/menu-media.png)

Native media menu at 1:1 scale, border_radius = 14, with dim surfaces.

### `recording` right by default

- **source:** `/proc` scan for `gpu-screen-recorder`, `wf-recorder` and `wl-screenrec`
- **state:** red dot while recording, hidden otherwise
- **action:** left-click stops matching owned recorders or runs `OBAR_RECORD_CMD`
- **cadence:** shared two-second system tick; no dedicated timer

The dot appears only while a supported recorder owned by your user is running. By default clicking it sends `SIGINT` to every matching owned recorder, waits up to 5 seconds for each to finalize, then escalates to `SIGKILL` only for those still running. Set `OBAR_RECORD_CMD` to run a custom command instead. The module never starts a recorder by itself.

### `tray` right by default

- **source:** StatusNotifierItem and `com.canonical.dbusmenu`
- **requires:** Session bus and StatusNotifierItem applications
- **modes:** `normal` icon row or `drawer`
- **actions:** left activate, right context menu, middle toggle mode

Obar registers with an existing StatusNotifierWatcher, or acquires the watcher name itself and acts as host. Left-click activates an icon or opens its menu when the item sets `ItemIsMenu`; right-click opens the context menu. Middle-click toggles between the normal icon row and a hover drawer, persisted as `bar.tray_mode`. Passive items stay hidden unless launched with `-tray-show-passive`; a missing icon draws a dim placeholder instead of a hole in the chain.

### `updates` right by default, labelled last update

- **source:** auto-detected distribution upgrade log, or NixOS revision and generations
- **thresholds:** ok below 7 days, warning 7 to 13 days, critical 14 days or more
- **text mode:** yes, for example `update 8d`
- **aliases:** CLI menu names `last-update` and `nix`; legacy config ID `nix` migrates to `updates`

The module shows whole days since the last real package upgrade and draws a Nerd Font distribution logo with a family and generic fallback chain. Repository synchronisation never counts as an upgrade. Detection reads `/etc/os-release` and one family source: NixOS generations and `flake.lock`; Arch family `pacman.log`; Ubuntu and Debian family APT `history.log`; Fedora family DNF4/DNF5 history; Void `xbps` logs; openSUSE `zypp/history`. On NixOS it shows the age of the running nixpkgs revision with `flake.lock` fallback, and the card labels the date source as `nixpkgs revision`, `locked nixpkgs` or `flake.lock modified`, plus kept numbered generation dates. `rebuild pending` means the locked canonical nixpkgs revision differs from the running revision, not necessarily that it is newer.

One inotify descriptor covers the family sources and the day count rolls over without disk reads; if inotify is unavailable, a 30-minute tick still refreshes. Unknown or unreadable sources show `--` in the critical tone.

### `cpu` right by default

- **source:** `/proc/stat` on the shared two-second tick
- **threshold:** danger at 92% or above
- **card:** total meter, per-core strip, load, temperature, top five processes
- **actions:** left card, middle text mode

CPU, memory and recording refresh every 2 seconds; disk refreshes every 30 seconds. Hiding a module stops its probes unless that module's card is open. At 92% or above the label stays the same while the glyph and value take the danger tone. Left-click opens the read-only CPU card (`obar --menu cpu`): a total usage meter, a compact per-core vertical bar strip with up to 32 columns and max-bucketing beyond that, the 1/5/15-minute load averages, the sysfs hwmon package temperature when present, and the top five processes. Missing metrics show `--` or `cpu --`.

### `memory` right by default

- **source:** `MemTotal - MemAvailable` from `/proc/meminfo`
- **format:** one decimal GiB
- **card:** RAM and configured swap meters, top five processes
- **actions:** left card, middle text mode

Used memory is derived from `/proc/meminfo` on the shared tick and rounded to one decimal GiB. The bar has no colour threshold. Left-click opens the read-only Memory card (`obar --menu memory` or `ram`): a RAM meter, a swap bar whenever swap is configured, and the top five memory processes. Unreadable memory shows `--` or `mem --`, and the card says `memory unavailable`.

### `disk` right by default

- **source:** root filesystem `/` usage
- **cadence:** sampled every 30 seconds on the shared tick
- **card:** segmented root meter, folder slices, mount meters
- **actions:** left card, middle text mode

The root percentage refreshes every 30 seconds, not every 2. Left-click opens the read-only Disk card (`obar --menu disk`). A header reads `used / total` with available space on the right above a segmented `/` meter: one calm tone per root-pool folder, a neutral other-used slice and a dark remaining track, with an amber or red override when space runs low. Sizes use binary units from `K` to `T` with one decimal below 100. `available` is the space writable by unprivileged users (statfs `Bavail`), not raw unused blocks.

`disk.paths` is the single folder list, seeded with `~/Downloads`, `~/Desktop`, `~/Music`, `~/Pictures` and `~/Videos`. Up to six entries are scanned, sorted largest first; a folder on another filesystem still gets a row without joining the root pool. Btrfs subvolumes of one pool are grouped by backing device, and nested paths are counted once. Set `disk.paths = []` to hide the folder section and skip the scan.

### `ai` right by default

- **source:** `ai-usagebar usage --json`, schema v1
- **requires:** `ai-usagebar` on `PATH` with configured accounts
- **thresholds:** warning 75% or above, critical 92% or above
- **refresh:** startup, card open past 60 s, 5-minute tick, resume, footer refresh

The bar shows the automatic account's shortest positive window as a percentage, falling back to the first metric. The glyph, not the number, takes the tone of the account's long-horizon metric, so a monthly limit at 92% reads as critical even when the five-hour window is low. Text mode draws the label without the glyph. Obar never reads credentials or calls providers; `ai-usagebar` handles accounts and network requests, with one read in flight. Missing CLI shows `ai --` and a card message; failed reads keep stale numbers.

### `github` right by default

- **source:** authenticated `gh api`
- **requires:** `gh` on `PATH`, signed in with notification access
- **cadence:** one `gh api` at a time: notifications 30 s, activity 15 s
- **views:** Notifications, PRs & Issues, Social

The module shows the unread notification count. Zero dims the glyph and number without hiding the slot; a missing CLI, failed `gh auth status` or `-github=false` hides the module. A rate-limit response backs off instead of retrying in a loop. Obar runs one `gh api` command at a time and never reads, passes or logs the token.

The card has three independent tabs. **Notifications** lists threads with per-thread mark-read checks and a mark-all-read control. **PRs & Issues** lists pull requests and issues; **Social** lists stars and followers. PR and issue rows share one GraphQL activity query with a 15-second timeout. Marking notifications read sends PUT or PATCH requests to GitHub so the threads are marked read on the account. On the work or social tab, the header checkmark clears only that visible feed locally until new events or newer PR or issue updates arrive; clearing one tab never touches another. Clicking a notification row opens one client-validated `https://github.com/...` URL through `xdg-open` with a ten-second timeout.

### `bluetooth` right by default

- **source:** BlueZ over the system D-Bus
- **requires:** `bluetoothd` and a Bluetooth adapter
- **scan:** refresh up to 15 s; skips connected audio or a 30 s cooldown
- **actions:** left card, middle text mode

Left-click opens the card to switch Bluetooth on or off, pair a device or manage saved devices. A check marks each connected device, and an unnamed devices row expands nearby devices that report no name. Obar handles its own card-scoped pairing prompts and leaves the system's default pairing agent in place. Keep the card open while pairing. The glyph hides without BlueZ or an adapter, logs one line, and returns on `NameOwnerChanged` when BlueZ comes back.

### `wifi` right by default

- **source:** NetworkManager over D-Bus
- **requires:** NetworkManager and `libxkbcommon` for the password prompt
- **prompt:** inline WPA, WPA2 and WPA3 password prompt
- **actions:** left card, middle text mode

Wireless strength uses five glyph steps: full at 60% and above, then 50, 40 and 15. A portal or limited connection uses the restricted glyph; disconnected or radio-off uses the off glyph. Ethernet always keeps a text label, `eth <ifname>`. Unsaved WEP and enterprise networks are not configured from the card.

Left-click opens the network card. The header carries the radio switch and a rescan button with a spinner while a scan runs. A connected network gets a pinned row with a silver check after the name, a quiet band, IP and signal line, and disconnect and forget actions. Available networks show a saved badge and signal strength; open and saved networks activate directly. Opening the card never changes radio state.

![Native Wi-Fi menu card showing the connected network Maple-5G and four available networks.](assets/screenshots/menu-wifi.png)

Native Wi-Fi menu at 1:1 scale, border_radius = 14, with dim surfaces.

### `volume` right by default

- **source:** PipeWire and WirePlumber through `wpctl` and `pactl`
- **states:** 0 to 32, 33 to 65, 66 to 100, mute
- **shared:** backend shared with the OSD and device-switch toasts; the OSD works with the module hidden
- **actions:** left card, right mute, scroll to step level

The default glyph follows four equal steps including a dedicated mute glyph. Text mode shows `vol 42%`. Scrolling over the module steps the output level and raises the volume OSD; right-click toggles mute. The card is one output box and one input box side by side, each with a level, mute control, device name and picker page, over a full-width application box listing active playback streams with per-app level and mute. The current default device carries a silver check after its name and no selection band. Only app rows scroll, and opening the card reads cached snapshots without running a state-changing command.

When the default sink or source switches, Obar posts an event-driven native replacement toast named `Audio output` or `Audio input`. This also covers switches made outside the bar through `wpctl`, `pactl` or Bluetooth. Missing audio shows `vol --` or `audio unavailable`.

![Native Volume menu card with output and input device boxes and an applications box listing two streams.](assets/screenshots/menu-volume.png)

- **Output:** Speaker or headphone level.
- **Input:** Microphone level.
- **Applications:** Per-stream volume and mute.

Native Volume menu at 1:1 scale, border_radius = 14, with dim surfaces.

### `battery` right by default

- **source:** UPower D-Bus properties and signals
- **controls:** `powerprofilesctl` for power modes; writable sysfs or UPower for charge limit
- **states:** charging, discharging, full, critical at 10% or below
- **actions:** left card, middle text mode

Obar subscribes to UPower `PropertiesChanged` on the battery device and re-reads only the displayed values: `Percentage`, `State`, `NativePath` and the charge-threshold properties. There is no polling loop. The glyph uses a ten-step array from 0 to 90% plus a full glyph and a charging array; charging takes sage green, and at 10% or below the danger red wins even while plugged in. Text mode shows `bat 76%`. A desktop with no battery has no reading and no charge-limit control.

![Native Battery menu card showing on battery at 78 percent, Balanced power mode and an 80 percent charge limit.](assets/screenshots/menu-battery.png)

- **Charge:** Shows the current battery level.
- **Power mode:** Choose an available power profile.
- **Charge limit:** Set a cap on supported hardware.

Native Battery menu at 1:1 scale, border_radius = 14, with dim surfaces.

#### Power profiles

Profiles come from `power-profiles-daemon`; only profiles available on the machine are shown. Select leaf for power saver, scales for balanced or gauge for performance; an unexpected profile appears as a labelled row. Verify the daemon with `powerprofilesctl get` and `powerprofilesctl list`. Obar does not store the profile in `config.toml`; it asks the daemon each time the card opens. A successful switch posts a 3-second replacement toast; failures post nothing. Without the daemon the section is absent and the rest of the card still works.

#### Charge threshold

A charge limit is a hardware or firmware feature that stops charging at a chosen percentage. Obar exposes it only when it can change it: a writable sysfs attribute is preferred, with UPower as fallback. Many laptops expose `/sys/class/power_supply/BAT*/charge_control_end_threshold`. When the file exists and is writable, Obar offers three segments: `60%` max lifespan, `80%` balanced and `100%` full charge. After a choice Obar re-reads the attribute and shows the hardware value; a custom cap such as 75% appears in the heading with no preset active. Detection stats the file, reads one integer read-only and tests writability with `access(2)`; the attribute is written only when a segment is chosen and only while the card is open or an action runs.

Without writable sysfs, Obar falls back to UPower 1.90.5 or later: `ChargeThresholdSupported`, `ChargeThresholdEnabled`, `ChargeEndThreshold` and `EnableChargeThreshold(bool)`. It calls `EnableChargeThreshold(false)` for full charge and `EnableChargeThreshold(true)` to enable the limit over the system bus, subject to the active-session PolicyKit policy. A reported positive end threshold such as 80 shows `80%` and `100%` segments; with no percentage it shows `limit` and `full` under an `on` or `off` heading. Obar accepts limits only between 20% and 100% and never writes from a background loop.

Available controls degrade quietly: a desktop with no battery hides the charge row and limit; hardware without threshold support hides the limit section; readable but non-writable sysfs without a UPower method shows heading-only status with a quiet `read-only` suffix; a denied PolicyKit call shows one critical row, `charge limit needs permission`; and no UPower at all leaves the rest of the bar unchanged.

**Grant sysfs write access with udev**

On a stock system the threshold file is usually owned by `root` with mode `0644`. If the attribute exists but your user cannot write it, grant the `wheel` group write access. Replace `wheel` with whichever group your user belongs to.

```udev
# Allow the wheel group to write the battery charge limit.
SUBSYSTEM=="power_supply", KERNEL=="BAT*", ACTION=="add|change", \
  ATTR{charge_control_end_threshold}=="*", \
  RUN+="/bin/chgrp wheel /sys/class/power_supply/%k/charge_control_end_threshold", \
  RUN+="/bin/chmod g+w /sys/class/power_supply/%k/charge_control_end_threshold"
```

Reload the rules and trigger an add event for the battery. Then confirm your user is in the group.

```bash
sudo udevadm control --reload-rules
sudo udevadm trigger --action=add --subsystem-match=power_supply --sysname-match='BAT*'
sudo udevadm settle
ls -l /sys/class/power_supply/BAT0/charge_control_end_threshold
id -nG | tr ' ' '\n' | grep -x wheel
```

On NixOS, put the same rule in `services.udev.extraRules` and use the store path to coreutils rather than `/bin/chgrp`.

```nix
services.udev.extraRules = ''
  SUBSYSTEM=="power_supply", KERNEL=="BAT*", ACTION=="add|change", \
    ATTR{charge_control_end_threshold}=="*", \
    RUN+="${pkgs.coreutils}/bin/chgrp wheel /sys/class/power_supply/%k/charge_control_end_threshold", \
    RUN+="${pkgs.coreutils}/bin/chmod g+w /sys/class/power_supply/%k/charge_control_end_threshold"
'';
```

The rule changes permissions only. Most embedded controllers retain the selected limit across a normal reboot. If firmware resets the value after full power loss and you want a fixed boot cap, add a separate rule that writes the attribute on `ACTION=="add"`, for example `ATTR{charge_control_end_threshold}="80"`; leave it out to keep the last chosen value.

Verify the hardware path with `upower --version`, `upower -d | grep -E 'percentage|state|native-path|charge'`, `cat /sys/class/power_supply/BAT0/charge_control_end_threshold` and `busctl introspect org.freedesktop.UPower /org/freedesktop/UPower/devices/battery_BAT0 org.freedesktop.UPower.Device | grep -i charge`. If UPower is older than 1.90.5, expect the sysfs path or a read-only status.

### `clock` right by default

- **source:** local time at the minute boundary, plus optional systemd-logind resume watch
- **left-click:** Monday-first month calendar
- **right and middle:** Notification Center and timer card
- **timer:** countdown up to 24 hours; suspend-aware `CLOCK_BOOTTIME` deadline

The clock wakes at minute boundaries and after `systemd-logind` reports a resume, so a late timer still paints the current minute. Left-click opens the calendar: a Monday-first grid with month chevrons where today is a quiet neutral cell with no bottom rail and bright foreground text. Clicking the month or year title jumps back to today. Right-click opens the Notification Center. Because the calendar and Notification Center share one card surface, only one is open at a time; Do Not Disturb stays in the center's bell and in `obar --notify dnd`.

Middle-click the clock or run `obar --menu timer`. Type a duration up to 24 hours and press Enter or Start: a bare number is minutes, and you can also enter values such as `1h30m` or `05:00` for minutes and seconds. Reset clears the field and any error. A warm amber 2 px line shrinks toward the left along the edge facing the desktop, at the top of a bottom bar or the bottom of a top bar. Middle-click the clock again to see the exact time, pause, resume or cancel. Pausing freezes the line in gray, suspend time counts toward the deadline, and the completion alert stays visible until dismissed even during Do Not Disturb. Set `timer.progress = false` to hide the line while alarms still work.

### `wallpaper` built-in picker, not a bar module

- **open:** `obar --wall` or middle-click empty bar space
- **paths:** configured `wallpaper.dir`, repeatable `-wallpaper-dir`, or XDG fallbacks
- **apply:** `swaybg -o <connector> -i <path> -m fill`
- **commands:** `obar --wall open|next|prev|random|set <index>`

Put images in `~/Pictures/Wallpapers` or launch with `obar -wallpaper-dir /path/to/images`. Middle-click empty bar space, type to filter, click a side preview to center it, then click the center image or press Enter to apply. You can browse without `swaybg`; install it on `PATH` to apply and restore wallpapers. Without ImageMagick, the built-in decoder handles sources up to 8 megapixels, while larger sources are skipped. The scanner reads only direct regular files and skips symlinks, subdirectories and images over 24 megapixels.

**Where Obar looks for wallpapers**

Without `-wallpaper-dir` or a configured `wallpaper.dir`, Obar resolves the Pictures directory from `$XDG_PICTURES_DIR`, the optional `xdg-user-dir PICTURES` helper, `~/.config/user-dirs.dirs`, then `~/Pictures`. `<Pictures>/Wallpapers` wins when it holds a supported regular file. Otherwise the scan uses `$XDG_DATA_HOME/wallpapers` (default `~/.local/share/wallpapers`), `~/.local/share/wallpapers`, `/usr/share/wallpapers`, `/usr/share/backgrounds` and `$XDG_DATA_DIRS` entries ending in `/wallpapers` or `/backgrounds`.

Every module is compiled in and wired through four packages. There is no runtime plugin API; the step-by-step path is in [Contributing: extending Obar](https://vyrx-dev.github.io/obar/contributing.html#extending). Middle-click any text-capable module to switch icons and labels; set `modules.text` in [Configuration](https://vyrx-dev.github.io/obar/configuration.html#module-settings) to make it persistent.

# Commands

Open cards from compositor bindings, control a running shell, switch between `obar` and `opill`, and route shared wallpaper and brightness actions. Run `obar --help` or `opill --help` for the installed version's options.

## Obar options

Startup flags override saved configuration for one session. One-shot commands such as `--menu`, `--bar`, `--notify`, `--wall` and `--osd` talk to a running bar and cannot be combined with each other.

| Flag | Default | Description |
| --- | --- | --- |
| `-version` | `false` | Print the version and exit. |
| `--wiki` | `false` | Open the Obar documentation in your default browser and exit. |
| `--support` | `false` | Open the Ko-fi support page in your default browser and exit. |
| `--switch [toggle\|obar\|opill]` | `toggle` | Switch between `obar` and `opill` and exit. Bare `--switch` toggles. |
| `-position` | `bottom` | Override `bar.position` for this session with `top` or `bottom`. |
| `-margin` | `0` | Gap in logical pixels between Obar and its screen edge, for coexisting with another bar. Separate from the exclusive zone. |
| `-tray-show-passive` | `false` | Show tray items whose StatusNotifierItem status is `Passive`. |
| `-github` | `true` | Use `-github=false` to hide the GitHub module. |
| `-wallpaper-dir` | `wallpaper.dir` | Directory to scan for wallpapers. Repeatable; overrides configuration and the XDG default for this session. |

## Opill options

`opill` reads its own [`opill/config.toml`](https://vyrx-dev.github.io/obar/configuration.html#opill-config). These flags override the file for one run.

| Flag | Default | Description |
| --- | --- | --- |
| `--switch [toggle\|obar\|opill]` | `toggle` | Switch between `opill` and `obar` and exit. Bare `--switch` toggles. |
| `-config PATH` | XDG config | Path to `opill/config.toml`. |
| `-opacity opaque\|dim` | config value | Override `island.surface_opacity` for this run. |
| `-output NAME` | focused or primary | Override `island.output` with a connector name such as `eDP-1`. |
| `--version` | `false` | Print the version and exit. |
| `--help` | `false` | Print flags, commands and compositor binding examples, then exit. |

## Commands for a running shell

These are one-shot IPC requests. `obar` listens on `$XDG_RUNTIME_DIR/obar-$WAYLAND_DISPLAY.sock` and `opill` listens on `$XDG_RUNTIME_DIR/opill-$WAYLAND_DISPLAY.sock`. Opening a card works even when its module is hidden, and closing the card releases backends used only by that card. The browser shortcuts `--wiki` and `--support` work without a running bar.

### Switch between obar and opill

Both binaries share one switch command. It stops the active shell gracefully, starts the requested shell, waits for it to acknowledge readiness, and exits; bare `--switch` or `toggle` switches to the other shell. Advisory locks prevent two shells from racing for the same display.

```bash
obar --switch opill
opill --switch obar
obar --switch toggle
```

Switching preserves shared wallpaper and OSD actions. Bind `obar --wall next|prev|random|set <index>` or `obar --osd brightness <0..100>` once; while `opill` is running those commands route to the pill socket. The reverse fallback works for `opill --wall` and `opill --osd brightness` while `obar` is running.

### Open a bar menu

Run `obar --menu` to list card names, or pass one name to open it on the focused output. Clicking a tray icon opens that item's own menu.

```bash
obar --menu
obar --menu wifi
obar --menu layout
obar --menu media
obar --menu timer
```

| Card names | Aliases |
| --- | --- |
| `ai`; `battery`; `bluetooth`; `cpu`; `disk`; `github` | `power` for battery |
| `calendar`; `timer`; `notifications` | `clock` for calendar; `history` for notifications |
| `wifi`; `media`; `volume` | `audio` for volume |
| `memory`; `updates` | `ram` for memory; `last-update` or `nix` for updates |
| `layout`; `wallpaper` | None |

### Bar, notifications, OSD and wallpaper

```bash
obar --bar toggle
obar --notify dnd on
obar --notify history
obar --osd brightness 75
obar --wall next
obar --wall set 3
```

| Command | Effect |
| --- | --- |
| `obar --bar [toggle\|show\|hide]` | Show, hide or toggle the bar on every output. Bare `--bar` toggles. Session-only; the choice is not persisted. |
| `obar --notify dismiss-all` | Close the current toasts. |
| `obar --notify restore` | Restore the newest retained history entry to the toast strip. Each invocation restores one notification. |
| `obar --notify history` | Open the Notification Center. |
| `obar --notify dnd [toggle\|on\|off]` | Toggle or set Do Not Disturb. Bare `dnd` prints `on` or `off`. |
| `obar --osd brightness 75` | Show a brightness percentage from 0 to 100 on the focused output. See [external monitor brightness](https://vyrx-dev.github.io/obar/notifications-osd.html#external-brightness). |
| `obar --wall [open\|next\|prev\|random\|set <index>]` | Open the picker or change the wallpaper directly. Bare `--wall` opens the picker. |

### Companion pill commands

These commands control a running pill over its IPC socket. `--wall` and `--osd` also fall back to a running `obar`, and the same commands from `obar` fall back to a running `opill`.

```bash
opill --pill toggle
opill --media next
opill --wall random
opill --osd brightness 70
opill --recording stop
```

| Command | Effect |
| --- | --- |
| `opill --pill [toggle\|expand\|collapse]` | Toggle, expand or collapse the pill. Expand and collapse are idempotent and preserve any higher-priority active OSD. |
| `opill --media <play-pause\|next\|prev>` | Send transport control to the selected MPRIS player. `playpause` is accepted as an alias. Reports a clear error when no player is active. |
| `opill --wall <next\|prev\|random\|set <index>>` | Change the shared wallpaper across outputs without opening thumbnail caches. |
| `opill --osd brightness <0..100>` | Show the brightness OSD on the running pill, matching `obar --osd brightness`. It displays the level without changing monitor brightness. |
| `opill --recording stop` | Stop an active screen recording through the native stop path or `OBAR_RECORD_CMD`. Only acts when a recording is active and is single-flight. |

Set `OBAR_RECORD_CMD` to override the recording module's click action and `opill --recording stop` with a custom command. Without it, both use the native stop helper for `gpu-screen-recorder`, `wf-recorder` and `wl-screenrec`.

## Compositor keybindings

Bind one-shot commands directly in your compositor. This Niri example expands to switching the pill, changing the wallpaper, controlling media and showing a brightness level.

```kdl
binds {
    Mod+Shift+Space { spawn "opill" "--pill" "toggle"; }
    Mod+Shift+W     { spawn "obar" "--wall" "random"; }
    XF86AudioPlay   { spawn "opill" "--media" "play-pause"; }
    Mod+Shift+B     { spawn "obar" "--osd" "brightness" "70"; }
}
```

The same commands on Hyprland:

```ini
bind = SUPER SHIFT, Space, exec, opill --pill toggle
bind = SUPER SHIFT, W, exec, obar --wall random
bindl = , XF86AudioPlay, exec, opill --media play-pause
bind = SUPER SHIFT, B, exec, obar --osd brightness 70
```

# Notifications & OSD

Obar owns desktop notifications in-process and shows brightness and volume as one transient capsule. Right-click the clock for history or Do Not Disturb.

![Two settled native notifications below the top bar: Documentation bundle ready and Added to queue.](assets/screenshots/notification-strip.png)

Two settled native notifications at 1:1 scale, border_radius = 14, with dim surfaces.

## The notification daemon

Obar implements the freedesktop notification server in-process as `org.freedesktop.Notifications`. There is no separate daemon to install and no `notify-send` dependency. Browsers, scripts and command line clients talk to the same session bus name.

Only one process can own `org.freedesktop.Notifications` at a time. If `dunst`, `mako`, `swaync` or another server already owns the name, Obar waits without queueing notifications rather than taking the name by force. Stop the other daemon to hand ownership to Obar. The companion pill in this build does not own the name yet; run `obar` or a standalone notification daemon if you need notifications alongside `opill`.

### Toast behavior

| Behavior | Detail |
| --- | --- |
| Simultaneous toasts | At most four. Further arrivals are counted behind a clickable `+N more` pill; clicking it opens the Notification Center to reveal the rest. |
| Width and image | Content-measured between 200 and 340 px, right-aligned. A 28 px image column appears only when the client sends an image. |
| Timeout | Low urgency is dismissed after 3 s; the default is 5 s. Client timeouts are clamped to 100 ms to 30 s. A toast with no expiry stays until dismissed. |
| Hover | Hovering a toast pauses its deadline; leaving resumes the remaining time. Hover also highlights action buttons. |
| Actions | Action buttons are drawn when the client sends them, with a per-action hit box and hover treatment. |
| Critical | A critical toast carries a 2 px danger-red accent strip on its left edge. Low and normal urgencies have no accent. |
| Replace in place | A repeated state change can update its existing toast instead of stacking another. Obar uses this for audio output and input switches, power-profile changes and wallpaper changes. |
| Motion | Toasts slide in from the right over 240 ms and close over 160 ms, matching the card motion table. Only the visible strip is buffered. |

## The Notification Center

Open it by right-clicking the clock, running `obar --menu notifications`, or running `obar --notify history`. The center is a card, not a second notification list: only one card is open at a time.

- **Newest first.** Every active toast and retained history entry is listed newest first. Active notifications appear in addition to up to thirty retained history entries; five rows are visible at once and the rest scroll smoothly.

- **Do Not Disturb.** The right-side bell toggles DND. While DND is on the bell becomes a slash and takes the warm amber tone; new toasts are suppressed but still recorded in history. A finished timer alarm still surfaces.

- **Clear all.** The header checkmark dismisses every entry and is disabled when the inbox is empty.

- **Dismiss one and row actions.** Each row has its own quiet close control that removes it without keeping a copy. Clicking an active row invokes its default action when it has one, otherwise dismisses it; clicking a history row restores that toast.

- **Critical rows.** A critical entry keeps its red accent inside the center so urgency is not lost when the toast is gone.

When the center is empty and DND is off it reads `no notifications`; with DND on it reads `do not disturb is on`. Closing the card releases its surface and leaves no timer behind.

## Native state changes

Obar uses its own daemon for a few state changes so the bar can confirm an action without a second notification service:

- **Audio output and input.** When the default sink or source switches, the bar posts a 3-second `Audio output` or `Audio input` toast naming the new device. It is event-driven, so external `wpctl`, `pactl` and Bluetooth switches appear too.

- **Power profile.** A successful switch between `power-saver`, `balanced` and `performance` posts a 3-second toast naming the new profile. Failures and no-op clicks post nothing.

- **Wallpaper.** A successful apply from the picker or `obar --wall` posts a 3-second toast with the selected file.

- **Timer.** A finished countdown posts a persistent critical toast naming the timer. It bypasses DND, never auto-expires and stays until dismissed.

Output and input toasts replace independently. A later matching device switch, profile switch or wallpaper change replaces the active toast while it is still visible instead of stacking another card. These toasts still follow the DND and placement rules and appear in the Notification Center like any other notification.

## Brightness and volume OSD

The on-screen display shows the brightness or volume on the focused output, then hides automatically. It is one 240 by 54 logical pixel capsule with a source icon, a 130 by 6 track starting at 44 px, and a percentage readout. Volume can reach 200%.

![Five native 240 by 54 OSD capsules stacked below the top bar: volume 60 percent, brightness 60 percent, muted volume 60 percent, unmuted volume 0 percent and amplified volume 200 percent.](assets/screenshots/osd-states.png)

- **Volume 60%:** Pinned under the bar. Silver track, neutral readout.
- **Brightness 60%:** Sun glyph and the same silver track.
- **Muted volume 60%:** Crossed speaker and muted gray tones.
- **Volume 0%:** Empty track while unmuted.
- **Amplified volume 200%:** Full track and red above 100%.

Native 240 by 54 OSD capsules at 1:1 scale, border_radius = 14, with dim surfaces. The first capsule sits at its real pinned position under the bar; the four below compare the remaining states and are not simultaneous overlays.

The normal state uses a monochrome silver track while the icon and percentage stay neutral. Above 100% the track stays full and the track, icon and percentage take the danger red; the readout shows the real amplified value. Muting always wins over amplification and uses muted gray for the icon, track and percentage. A sun marks brightness, a speaker marks volume and a dimmed crossed speaker means the output is muted even if its level is above zero. While hidden, the overlay releases its drawing buffers and stops its timer.

### Where the values come from

| Source | Reading |
| --- | --- |
| Brightness | Obar watches `actual_brightness` in `/sys/class/backlight` and shows the requested level from `brightness` when available, so the percentage matches `brightnessctl` even on nonlinear panels. |
| Volume | The shared PipeWire and WirePlumber path: `pactl subscribe` events and `wpctl` or `pactl` values. A decoupled audio level worker answers immediately, so the capsule never waits on slower device reads and no second audio client is added. |

### External monitor brightness

Laptop backlight changes appear automatically. External monitors controlled by `ddcutil` usually bypass the kernel backlight interface. Run `obar --osd brightness 75` to display a level without changing the monitor, or use this shell command in a brightness-up shortcut and change `+ 10` to `- 10` for brightness down. The OSD follows focus and Obar never polls the monitor.

```bash
ddcutil setvcp 10 + 10 &&
  ddcutil -t getvcp 10 |
  awk '$1 == "VCP" && $2 == "10" && $3 == "C" && $5 > 0 {print int(100 * $4 / $5 + 0.5)}' |
  xargs -r obar --osd brightness
```

For multiple monitors, pass the same `--display` number to both `ddcutil` commands.

## Placement

By default both overlays appear opposite the bar. Pin either one independently so it stays on a given edge; when a pinned overlay shares the bar's edge it clears the bar height and gap automatically. See [overlay placement](https://vyrx-dev.github.io/obar/configuration.html#placement) for the diagram.

```toml
[overlays]
notify_position = "auto"
osd_position = "top"
```

## Commands

The running bar answers on `$XDG_RUNTIME_DIR/obar-$WAYLAND_DISPLAY.sock`. `--notify` is one of the one-shot command families.

```bash
obar --notify                  # print the available commands
obar --notify dismiss-all      # dismiss the current toasts
obar --notify restore          # restore the newest retained notification to the toast strip
obar --notify history          # open the Notification Center
obar --notify dnd              # print on or off
obar --notify dnd toggle
obar --notify dnd on
obar --notify dnd off
```

| Command | Effect |
| --- | --- |
| `obar --notify` | Print the local command list. |
| `obar --notify dismiss-all` | Close every active toast. |
| `obar --notify restore` | Restore the newest retained history entry to the toast strip. Each invocation restores one notification. |
| `obar --notify history` | Open the Notification Center on the focused output. |
| `obar --notify dnd` | Print `on` or `off`. |
| `obar --notify dnd toggle\|on\|off` | Toggle or set Do Not Disturb. |

`obar --menu notifications` and `obar --notify history` open the same center. Right-clicking the clock is the pointer shortcut; DND lives in its bell and in `obar --notify dnd`, and all of these are safe to bind in your compositor.

# Troubleshooting

Start with the symptom that matches, run the diagnostic command and apply the concrete fix. If the bar is missing entirely, first confirm the binary and session and check that another bar is not already occupying the edge.

## The bar or a module is missing

Confirm the binary and session environment, then check that the module is enabled in the [layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor) or listed in `modules.left`, `modules.center` or `modules.right` in `config.toml`. Stop any other bar such as Waybar; Obar does not share a reserved strip with it. If the bar is not visible at all, inspect your compositor's layer list for a surface named `obar`.

```bash
obar -version
echo "$WAYLAND_DISPLAY"
echo "$DBUS_SESSION_BUS_ADDRESS"
niri msg layers
```

A hidden module can still open its card over IPC, and closing that card releases any backend used only by the card. `workspaces`, `recording` and `tray` do not open standalone cards; `tray` opens a per-item menu instead, while modules such as `disk` open their own card with `obar --menu disk`. If a card is missing content, check that the module is enabled in config and that its backend or configured paths are available.

## Boxes instead of glyphs, or text looks wrong

Body text uses Inter; module glyphs use CaskaydiaCove Nerd Font. A missing font does not crash the bar, but missing Nerd Font codepoints fall back to a text label or a blank. Check both families and weights with fontconfig.

```bash
fc-match "Inter"
fc-match "CaskaydiaCove Nerd Font"
fc-list | grep -i "CaskaydiaCove Nerd Font" | head
fc-list | grep -i "Inter" | head
```

Both `fc-match` commands should name the requested family, not a generic fallback such as DejaVu Sans. Inter needs weights 400 and 600 because module values request semibold. On Nix, the flake provides `inter` and `nerd-fonts.caskaydia-cove`. On another distribution install those packages and run `fc-cache -f`. If only a few glyphs are boxes, the font is present but lacks a codepoint; Obar logs the missing codepoint once and falls back. Middle-clicking a text-capable module switches it to a label as an immediate workaround.

## Workspaces are missing

The workspace module reads Niri's JSON event stream from `$NIRI_SOCKET`. If the variable is unset, or you run Hyprland, Sway, River, dwl or another compositor, the row is simply absent and the rest of the bar is unchanged.

```bash
echo "$NIRI_SOCKET"
ls -l "$NIRI_SOCKET"
niri msg workspaces
```

If `$NIRI_SOCKET` is empty, Obar probably started outside the Niri environment. Start it from `spawn-at-startup` inside the Niri config, or export the variable before launching. Multi-compositor workspace support is not implemented yet.

## Notifications do not appear

Obar owns `org.freedesktop.Notifications`. If another daemon already owns the name, Obar waits without queueing rather than stealing the name or duplicating notifications. Check who owns the name and stop the other daemon.

```bash
busctl --user status org.freedesktop.Notifications
busctl --user list | grep -F org.freedesktop.Notifications
systemctl --user status dunst.service 2>/dev/null
systemctl --user status mako.service 2>/dev/null
```

Stop the other daemon and restart Obar, or remove it from session autostart, then test with a generic client:

```bash
notify-send "Obar" "notification path is working"
obar --notify history
```

If notifications arrive but stay hidden, check Do Not Disturb in the Notification Center bell or run `obar --notify dnd`. The companion pill does not own the notification name in this build; run `obar` for notifications.

## Blur halo, blurry menus, or a frosted full screen

This is almost always a layer rule that is too broad, or compositor-level opacity. Blur only `obar`, `obar-menu`, `obar-osd` and `obar-notify`. A pattern such as `^obar` also matches `obar-menu-catcher`, the invisible full-screen click catcher, and `obar-drag-preview`, the drag ghost.

```bash
niri msg layers
grep -n "layer-rule\|namespace\|blur\|xray" ~/.config/niri/config.kdl
```

Compare your rule with the exact KDL in [Configuration: Niri](https://vyrx-dev.github.io/obar/configuration.html#niri) and anchor each namespace with `$`. Remove any compositor `opacity` rule on the bar; it fades text, icons and borders, ignores Obar's per-shape regions and can reintroduce a corner halo. Use the dim surface setting or double-click toggle instead. In opaque mode Obar submits an empty blur region, so a halo that remains while opaque means a catch-all rule is blurring the layer.

## Charge limit only shows 80% and 100%, or says permission denied

There are two different controls and they look different on purpose. Only 80% and 100% means the UPower path is active: `EnableChargeThreshold(bool)` is an on or off switch and the hardware owns the cap. To get the three presets (60% max lifespan, 80% balanced, 100% full charge), your user needs write access to the sysfs attribute.

```bash
upower --version
cat /sys/class/power_supply/BAT0/charge_control_end_threshold
ls -l /sys/class/power_supply/BAT0/charge_control_end_threshold
test -w /sys/class/power_supply/BAT0/charge_control_end_threshold && echo writable
```

If the file is not writable, apply the udev rule in [Battery: udev](https://vyrx-dev.github.io/obar/modules.html#battery-udev) and trigger the device again. If the file does not exist, the laptop does not expose a software threshold and UPower's method is the only available control, or none at all. A `charge limit needs permission` row means the UPower call reached PolicyKit and was denied, or the sysfs write failed with a permission error; check that you are in the active local session, that a polkit agent is running and that your user is in the owning group. Below UPower 1.90.5 the boolean method is unavailable and sysfs is the only path. See [graceful degradation](https://vyrx-dev.github.io/obar/modules.html#battery-degradation) for the full table.

## GitHub module is empty or rate-limited

The module appears only when `gh` is installed, authenticated and able to read notifications. It is hidden, not shown as zero, when the CLI is missing or `gh auth status` fails.

```bash
command -v gh
gh auth status
gh auth refresh -h github.com -s notifications
gh api rate_limit
```

The notifications endpoint needs the `notifications` scope. Re-authenticate with it if `gh auth status` lists a token without that scope, and check that the bar did not start with `-github=false`. A zero count dims the module but keeps it visible, which is normal. When GitHub returns a rate-limit response Obar backs off instead of retrying in a tight loop; wait for the reset shown by `gh api rate_limit` and reopen the card. Obar runs one `gh api` command at a time and never reads, passes or logs the token.

## AI usage module is hidden

The module is a read-only client for `ai-usagebar usage --json`. If the binary is not on the `PATH` of the bar's process, the module shows `ai --` or is hidden and the card says the CLI is unavailable. Obar itself reads no credentials.

```bash
command -v ai-usagebar
ai-usagebar usage --json | head -c 400
```

If the command works in your shell but not in the bar, the autostart environment is the problem. A compositor launched from a display manager may not see a user-local `~/.local/bin`; use an absolute path or extend `PATH` in the session. The CLI owns provider credentials and network access. Its 60-second cache and 300-second vendor poll floor set the refresh guardrails, so opening the card and pressing refresh cannot force a faster upstream read.

## Tray icons are missing or passive

Obar is a StatusNotifierItem host and watcher. If no watcher exists it acquires the name and acts as host; if another watcher exists it registers with that one and acts only as host. With neither role working, no icons appear and the rest of the bar is unchanged.

```bash
busctl --user list | grep -F StatusNotifierWatcher
busctl --user list | grep -F StatusNotifierItem
niri msg layers
```

Passive tray items are hidden by default; restart Obar with `-tray-show-passive` to show them. If two watchers fight over the name, stop the other one; Obar does not try to take a name that is already owned. A tray item that supplies only an SVG is rasterised in-process, so missing `rsvg-convert` is not the cause; a missing image still draws a dim placeholder rather than disappearing.

## Output selection and opill limits

`obar` draws one bar on every connected output and its cards open on the output you click. `opill` renders on one selected output: set `island.output` in `opill/config.toml` to a connector name such as `eDP-1`, or pass `-output` for one run. An empty value follows the focused or primary output. Wallpaper changes still apply across all outputs. Restart `opill` after editing its config; it does not hot-reload. The media panel is the only enabled panel in this build, and the pill does not own `org.freedesktop.Notifications` yet. If `exclusive_zone = true` leaves too much space above windows, set it to `false`; windows can then extend beneath the floating pill.

## Reset the configuration

Delete the config file and restart the bar. At startup Obar creates a fresh commented `config.toml` with the default module columns and supported settings. A running bar keeps its live state when the file is deleted until it restarts.

```bash
cfg="${XDG_CONFIG_HOME:-$HOME/.config}/obar"
rm "$cfg/config.toml"
pkill -x obar
obar &
```

If a legacy `$cfg/layout.json` is still present, removing only `config.toml` re-imports that legacy file into the new `config.toml` on the next start, while keeping the legacy file intact. For factory defaults remove or move both files. To reset without restarting, save an empty `config.toml` or remove specific tables and keys: external edits reload automatically and defaults apply to the live bar. The next save fills absent defaults back into the file, so back it up first to keep changes.

If an external edit does not apply, check the TOML and the log line starting `obar: settings reload:`. Malformed TOML or an invalid known setting such as `border_radius = 20` is rejected and the previous live state is kept until the file is corrected; there is no `--reload` command. A `-position` flag also keeps overriding `bar.position` on screen for that session. The companion pill has its own file: delete `${XDG_CONFIG_HOME:-$HOME/.config}/opill/config.toml` and restart `opill` to restore its defaults.

## Reporting an issue

If none of the above fits, collect these outputs for a bug report. They provide session context without exposing notification contents or tokens.

```bash
obar -version
echo "$WAYLAND_DISPLAY"
echo "$XDG_RUNTIME_DIR"
echo "$DBUS_SESSION_BUS_ADDRESS"
echo "$NIRI_SOCKET"
niri msg layers
upower --version
powerprofilesctl get 2>/dev/null
fc-match Inter
fc-match "CaskaydiaCove Nerd Font"
```

Include the compositor and version, whether the issue survives an opaque and dim toggle, and which module is affected. Do not paste `gh` tokens, notification bodies or `~/.config/gh/hosts.yml`. Open an issue at [github.com/vyrx-dev/obar/issues](https://github.com/vyrx-dev/obar/issues).

# Contributing

Understand how Obar decides when to do work, find the package that owns a behavior, run the checks, and add a compiled-in module without adding runtime dependencies.

## When work happens

A visible module or open card creates backend demand on one shared backend. An unchanged snapshot skips the repaint, and a closed card holds zero timers and buffers.

Demand-driven module lifecycle. The volume OSD shares the audio backend, so hiding the volume module keeps audio demand alive for the OSD.

- Visible module or open card leads to backend demand.

- Unchanged snapshot skips the repaint.

- Closed card holds zero timers and buffers.

### Package map

| Path | Responsibility |
| --- | --- |
| `cmd/obar/` | Entry point, CLI flags, IPC server, event loop, module and card wiring. |
| `cmd/opill/` | Floating pill entry point, flags, shell switching and IPC commands. |
| `internal/island/` | Pill state, rendering, `opill/config.toml` loader, gestures and transitions. |
| `internal/ipc/` | Shared Unix socket transport with bounded lines, deadlines and one-shot commands. |
| `internal/shellswitch/` | Advisory display locks and graceful `obar` and `opill` switching. |
| `internal/wl/` | Wayland client, `wl_shm` buffers, `LayerSurface`, seat and pointer routing, `RoundedBlurRects`. |
| `internal/wl/proto/` | Committed generated bindings for `zwlr_layer_shell_v1` and `ext_background_effect_v1`. |
| `internal/render/` | Canvas, FreeType and fontconfig text, supersampled rounded rects and strokes, easing, ellipsis. |
| `internal/theme/` | Palette, radii, spacing, motion, surface opacity and the Antigravity provider mark. |
| `internal/bar/` | Per-output bar surface, three-section layout, atomic hit boxes, drag and double-click gestures. |
| `internal/modules/` | One renderer file per bar module. |
| `internal/menu/` | Popup surface, row-list cards, calendar, layout editor and wallpaper carousel. |
| `internal/osd/` | Lazy brightness and volume capsule, burst coalescing, auto-hide and blur regions. |
| `internal/notify/` | `org.freedesktop.Notifications` daemon, bounded toast model and per-output strips. |
| `internal/settings/` | Atomic, size-bounded reader and writer for `config.toml` with comment-preserving TOML patches, inotify reload and legacy `layout.json` import. |
| `internal/niri/` | Niri `$NIRI_SOCKET` event stream and one-shot workspace focus. |
| `internal/clock/` | Minute-boundary timer and logind resume watch. |
| `internal/system/` | Shared two-second tick for `/proc/stat`, memory, thirty-second disk and the recording scan. |
| `internal/lastupdate/` and `internal/nixupdate/` | Universal last-upgrade age across tracked distributions, plus NixOS flake lock and system profile tracking. |
| `internal/network/` and `internal/bluetooth/` | NetworkManager Wi-Fi scan, connect and forget; BlueZ adapter and device state with a card-scoped pairing agent. |
| `internal/brightness/`, `internal/battery/`, `internal/audio/`, `internal/powerprofile/` | Sysfs backlight watch, UPower and charge thresholds, PipeWire control and events, power profile CLI wrapper. |
| `internal/mpris/`, `internal/artwork/`, `internal/github/`, `internal/aiusage/` | Player discovery and metadata, local cover decoding, `gh api` client with ETag and backoff, `ai-usagebar` client. |
| `internal/tray/`, `internal/wallpaper/`, `internal/svgicon/` | StatusNotifierItem watcher and host, wallpaper scan and `swaybg` manager, shared SVG rasteriser. |
| `scripts/measure-idle.sh` and `scripts/render-website.sh` | Idle resource measurement and deterministic website capture generation. |

## Extending Obar

There is no runtime plugin API. A scripting host would add a parser, sandbox, runtime and second failure surface to a process that is built to idle quietly, and would make it easy to add a per-module polling loop. Compiled modules share one event loop, one render pass and one set of lifecycle rules, and a distribution can audit its module set at build time. To rearrange existing modules use the layout editor or `config.toml`; to add a data source, visual state or card, follow the path below. The scoped checklist lives in `agents/skills/adding-modules/SKILL.md`.

### Anatomy of a module

| Layer | File | Responsibility |
| --- | --- | --- |
| Renderer | `internal/modules/<name>.go` | Draw the glyph or text and return the ink bounds. One file per module. |
| Schema | `internal/settings/settings.go` | Register the ID, default section, default order and optional text-mode support. |
| Layout | `internal/bar/bar.go` | Enum, draw placement, per-frame snapshot, hit box and visibility. |
| Input and cards | `cmd/obar/` | Click routing, text toggle, card anchor, teardown and `--menu` registration. |
| Backend | `internal/<backend>/` | D-Bus, inotify, `poll(2)` or CLI client that produces a snapshot. Optional. |

### 1. Write the renderer

Follow the shared right-aligned contract: accept the canvas, face set, output scale, the next module's left edge in physical canvas pixels, the module data and its icon or text mode, then return the left and right edges of the drawn ink in those same physical pixels. Return `(0, 0)` when hidden so the section closes the gap cleanly. Use the helpers in `internal/modules/text.go`: `drawRightAlignedModule` for text, `drawRightAlignedIconModule` and `drawRightAlignedIconModuleColours` for a 13 px glyph, 4 px gap and 12 px value. `hasModuleIcon` checks coverage, logs once per missing codepoint and falls back to text.

```go
// DrawWeather draws a short weather label to the left of the last update module.
// It returns the text's left and right edges in physical pixels.
func DrawWeather(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32,
    celsius int, ok bool, mode Mode) (int32, int32) {
    label := "wx --"
    if ok {
        label = fmt.Sprintf("wx %d°", celsius)
    }
    return drawRightAlignedModule(canvas, faces, scale, nextLeft, label,
        theme.ModuleForeground)
}
```

Measure gaps from ink using `theme.ModuleTextGap` (14 px), never a fixed box. If the module supports middle-click text mode, accept `modules.Mode` and honor `ModeText`. If it draws an icon, use the existing 13 px icon face so the optical size matches the rest of the chain.

### 2. Register the schema

Add the lowercase ID in three places in `internal/settings/settings.go`: `ModuleIDs` in the order the default right chain draws, `DefaultModules()` for its default layout, and `defaultSection(id)` for a file that names no valid section. Add the ID to `TextModuleIDs` in canonical bar order when it supports icon and text modes.

`normalizeModules` then migrates every existing `config.toml`: legacy `nix` becomes `updates`, unknown IDs are dropped, the first duplicate wins, and each section is renumbered stably while existing order is preserved. An ID omitted from `modules.left`, `modules.center` and `modules.right` is disabled in its default section; a hidden module in another section is remembered as `section:id` in `modules.hidden`. Legacy `layout.json` imports through the same normalization when `config.toml` does not exist yet. Do not add a new config file or key: derive what the backend can report, and put anything that must persist in the one `config.toml` schema.

### 3. Wire the bar

In `internal/bar/bar.go`, add the enum constant to `ModuleID` and the matching string to the module ID list in the same order as `settings.ModuleIDs`, before `NumModules`. Add the backend client or getter closure to `bar.Clients` and `Bar`. Sample the module once per frame in `Bar.snapshot(scale, enabled)` into `moduleSnapshot` so measurement and drawing see identical state, then draw it in `moduleDraw.drawAtNextLeft` or special-case the left, center and right section functions only for non-standard placement such as workspaces, media, tray or clock.

Every frame updates a hit box per module in `Bar.boxes[id]`, an `atomic.Int64` packed by `packBox` and `unpackBox`. That keeps a click on the module from also starting an empty-bar drag. Expose a hit helper such as `WeatherContains(x, y int32) bool`; `Bar.DragAllowed` already iterates every module box plus the module strip and `TrayContains`, so do not re-implement that check in the input handler.

### 4. Route input and cards

- Add the target to `clickTarget` in `text_toggle.go` and resolve it from the hit helper.

- If middle-click toggles icon and text, add a case to `textToggleTarget(target, button)`. Only `wl.BtnMiddle` may trigger text mode; never hijack empty-background middle-click, which belongs to the wallpaper picker.

- Wire pointer press and wheel handlers in `main.go`.

- If the module opens a card, anchor it with `moduleCardAnchor` or `cardAnchor`. Cards follow their layout section; the tray anchors to the clicked icon, the layout editor and wallpaper carousel are centred, and the Notification Center anchors to the clock's layout section.

- Register the card pointer in `destroyBarMenus` so output removal and teardown release it.

- Add the action to `cardAction`, `cardActionForName` and `cardCommands` so `obar --menu weather` works.

Only one card is open at a time. Closing must release card-scoped resources: a BlueZ agent, a NetworkManager scan session, a decoded cover image or a wallpaper preview set. A card that holds a timer or a buffer while closed violates the idle contract.

### 5. Respect the event contract

| Rule | How |
| --- | --- |
| No per-module polling | Use D-Bus signals, inotify, `poll(2)` or compositor events. If sampling is unavoidable, ride the shared two-second tick in `internal/system` as CPU, memory and disk do. |
| Skip unchanged repaints | Compare the display state before calling `invalidateAll()`. An idle tick that changes nothing produces zero Wayland commits. |
| Fail quietly | Hide the module or draw a placeholder (`--`, `?`) and log once through `sync.Once` or `sync.Map`. Never crash the bar for a missing daemon. |
| Bound subprocesses | Always use `exec.CommandContext` with a timeout or deadline. Validate external URLs, pass absolute paths to image tools, and cap concurrency and caches. |
| No new config format | Persist only in `config.toml` through `internal/settings`. Machine-specific overrides belong in CLI flags. |

### 6. Test it

- Update `internal/settings/settings_test.go` and `internal/bar/layout_test.go` whenever `ModuleIDs` or `TextModuleIDs` changes.

- Unit-test the renderer on an in-memory `[]byte` buffer. Assert returned ink bounds and the hidden `(0, 0)` case at scale 1 and 2.

- For D-Bus backends, start a private `dbus-daemon` and set `DBUS_SESSION_BUS_ADDRESS`. Never touch the real session or system bus.

- For CLI backends, write an executable fake into `t.TempDir()`, prepend it to `PATH` and feed golden JSON. Never run the real `gh` or stop a live recorder process.

- Use `testutil.ShortTempDir(t)` for Unix sockets because `sun_path` is capped at 108 bytes.

- Run under `-race`, stop every goroutine and timer in `t.Cleanup`, and run `scripts/measure-idle.sh` if the change adds rendering, ticks, buffers, surfaces or background work.

### Short checklist

1. **Renderer:** one file, shared right-aligned helpers, `(0, 0)` when hidden, optional text mode.

2. **Schema:** `ModuleIDs`, `DefaultModules`, `defaultSection`, optional `TextModuleIDs`.

3. **Bar:** enum and string in the same order, snapshot once per frame, draw, hit box and `Contains` helper.

4. **Input:** `clickTarget`, `textToggleTarget`, pointer and wheel routing.

5. **Card:** anchor, `destroyBarMenus`, `cardAction`, `cardCommands` and scoped resource release.

6. **Proof:** race tests, settings and layout tests, and an idle benchmark if anything new can wake up.

## Engineering invariants

### The theme is the only visual source

Never hardcode colours, radii, paddings or durations in renderers, cards or modules. Tokens live in `internal/theme/theme.go`. The only runtime configuration override for chrome is `bar.border_radius` in `config.toml`. There is no theme file and no configuration DSL; adding one would be a design change, not a feature patch.

### Event-driven idle

Use D-Bus signals, inotify, `poll(2)` or compositor events. Never add a per-module polling loop or an idle timer. If periodic sampling is unavoidable, ride the shared two-second tick in `internal/system`. Closed cards, hidden OSDs and empty notification strips must hold zero timers and zero buffers. An unchanged snapshot must skip the Wayland commit entirely; hidden modules release optional backends unless another visible consumer or open card still needs them.

### Wayland thread safety

`go-wayland`'s client context is not goroutine-safe. Hold `Client.WlLock()` around every request, proxy lookup and buffer-state mutation. Keep `ReadMsg()` outside the lock so a blocking socket read cannot deadlock a handler or the main loop. FreeType calls serialize on `ftMu`.

### Fail quietly, once

A missing optional service hides the module or draws a placeholder and logs once through `sync.Once` or `sync.Map`. A failing backend must never crash the bar. A service that returns later is picked up through its normal event, for example BlueZ through `NameOwnerChanged`.

### Bounds and subprocesses

| Surface | Bound |
| --- | --- |
| IPC sockets | `obar-$WAYLAND_DISPLAY.sock` and `opill-$WAYLAND_DISPLAY.sock`: 4096-byte line cap, at most 16 concurrent handlers, read and write deadlines. |
| `config.toml` | 1 MiB read and write cap, surgical comment-preserving TOML patches, temp file plus `fsync`, rename and parent-directory sync, serialized by `updateMu`. `opill` applies the same 1 MiB cap and validates on load. |
| Legacy `layout.json` | 1 MiB read cap during one-time import when `config.toml` is missing; the legacy file is left intact. |
| Subprocesses | Always `exec.CommandContext` with a timeout or deadline; never poll through a shell. |
| External URLs | Only validated `https://github.com/...` URLs, the fixed documentation URL `https://vyrx-dev.github.io/obar/` and the fixed Ko-fi URL `https://ko-fi.com/vyrxx` reach `xdg-open` through one bounded helper. CLI browser flags take no URL argument. |
| Image tools | Absolute paths to ImageMagick, bounded concurrent decodes, tray icon cache capped at 128. |

## Build from source

For a regular installation use [Installation](https://vyrx-dev.github.io/obar/installation.html). To work on Obar, clone the repository and use the Go toolchain or enter `nix develop` from the checkout on x86-64 Linux.

```bash
git clone https://github.com/vyrx-dev/obar
cd obar
CGO_ENABLED=1 go build -o obar ./cmd/obar
CGO_ENABLED=1 go build -o opill ./cmd/opill
./obar --version
./opill --version
```

## Development guides

See `AGENTS.md` for the repository rules and the scoped guides under `agents/skills/`: `adding-modules`, `ui-cards-theme`, `wayland-rendering-blur`, `testing-and-performance` and `website-and-docs`.

## Verification gates

Run these before finishing a code change. On Nix, enter `nix develop` or prefix each command with `nix develop --command`.

```bash
gofmt -l cmd internal
go vet ./...
go vet -tags websitecapture ./...
go build ./...
go build -tags websitecapture ./...
go test -race -count=1 ./...
golangci-lint run ./...
golangci-lint run --build-tags websitecapture ./...

python3 website/tools/export_docs.py --check
python3 website/tools/check.py
node --check website/assets/site.js
```

When a change touches rendering, ticks, buffers, surfaces or background goroutines, also measure idle behavior with Obar stopped on a quiet machine and isolated config and cache directories:

```bash
tmp=$(mktemp -d)
go build -o "$tmp/obar" ./cmd/obar
XDG_CONFIG_HOME="$tmp/cfg" XDG_CACHE_HOME="$tmp/cache" \
  env -C "$tmp" "$PWD/scripts/measure-idle.sh"
```

The script waits for startup to settle, then measures a sixty-second idle window: first-frame latency, PSS and RSS, process-wide CPU ticks and percent, context switches, thread count and binary size. It refuses to run if another `obar` is live. Idle ticks must not repaint when displayed state is unchanged, including disabled system modules; opening and closing a card ten times must leave RSS flat after the one-time buffer floor with no leaked descriptors or lingering layer surfaces; a hidden OSD and an empty notification strip must hold zero buffers and zero timers.

### Measured resource evidence

These numbers come from separate measured runs on a quiet host with `scripts/measure-idle.sh` (`OBAR_BENCH_SETTLE=12`, 60-second idle window) and isolated read-only XDG config and cache directories. Treat them as context for one revision and workload, not as universal measurements; do not combine rows from unrelated runs.

| Run | Binary and window | PSS | CPU | Notes |
| --- | --- | --- | --- | --- |
| `v0.1.0-rc` | `obar` warm idle 60 s | 24.16 MiB | 0.38% | 23 ticks, 21 threads, 17.24 MB binary (12 MB stripped) |
| `v0.1.0` final RC | `obar` warm idle 60 s | 24.06 MiB | not recorded | Shared IPC and wallpaper restore, 12 MB stripped |
| `231b8e9` Phase 0 | `opill` warm idle 60 s, `recording_indicator = true` | 12.38 MiB | 0.27% | 16 ticks, 12 threads |
| `231b8e9` Phase 0 | `opill` warm idle 60 s, `recording_indicator = false` | 12.03 MiB | 0.00% | 0 ticks, 12 threads |

The target is under 25 MiB idle PSS for `obar`.

## Testing rules

- **No host side effects.** Tests never talk to the real session or system bus, the real `gh`, the real `ai-usagebar`, a real screen recorder, or apply wallpapers through `swaybg`.

- **Private D-Bus.** The `internal/mpris`, `internal/bluetooth`, `internal/tray` and `internal/notify` packages spin up an isolated `dbus-daemon` per test and set `DBUS_SESSION_BUS_ADDRESS`. Reuse that pattern.

- **Fake CLI shims.** For `internal/github`, `internal/aiusage` and `internal/wallpaper`, write an executable script into `t.TempDir()`, prepend it to `PATH` and feed golden JSON or image fixtures.

- **Short socket paths.** Linux `sun_path` is capped at 108 bytes. Use `testutil.ShortTempDir(t)` from `internal/testutil` for IPC, `$NIRI_SOCKET` and private D-Bus sockets.

- **Deterministic rendering.** Test the canvas, `wl.RoundedBlurRects`, OSD, notifications and menu directly on in-memory `[]byte` buffers. Assert both opaque and dimmed regions at scale 1 and 2.

- **Race safety.** Tests run under `-race`. Guard shared fake state with atomics or a mutex and stop every timer and goroutine in `t.Cleanup`.

For live visual checks use the live session only. Never launch a nested compositor or a second Niri instance, do not overwrite the running binary or the user's `config.toml`, and use a temporary `XDG_CONFIG_HOME`. Capture crops into `/tmp`, not the repository, and restore the original bar process in a trap if you stopped it.

## Licensing and attribution

Obar is MIT licensed. The root `LICENSE` carries Obar's own notice: `Copyright (c) 2026 vyrx-dev`.

- Adapted third-party code keeps its own verbatim license under `LICENSES/` and is indexed in `NOTICE`. Never fold an upstream notice into the root `LICENSE`.

- The low-level Wayland plumbing (`internal/wl`) and canvas and FreeType plumbing (`internal/render`) are adapted from **wlbar** v1.5.1, MIT, Copyright (c) 2026 Daniel Vigh: `LICENSES/wlbar-MIT.txt`.

- The generated layer-shell binding retains the `wlr-layer-shell-unstable-v1` permission notice: `LICENSES/wlr-layer-shell-unstable-v1.txt`.

- The generated background-effect binding retains the `ext-background-effect-v1` MIT notice: `LICENSES/ext-background-effect-v1-MIT.txt`.

- `internal/theme/antigravity_mark.svg` is the official Antigravity IDE flat mark, Copyright Google LLC. It identifies that provider only and is explicitly excluded from Obar's MIT license.

- The website self-hosts Newsreader Regular 400 (Latin subset, WOFF2) for headings under the SIL Open Font License 1.1; the license and attribution live in `website/assets/fonts/OFL.txt`.

- Third-party Go modules are listed in `go.mod` and their own licenses apply to their packages.

- Never copy GPL-3.0 code into the repository. GPL-3.0 projects may be read as architectural references only.

If a change adds a runtime tool or Go module, update `DEPENDENCIES.md` as well. If it adapts code, add the license text and a `NOTICE` entry in the same change.

## Workflow

1. **Work on a feature or fix branch.** Keep the change focused and use plain imperative commit messages without generated-by or co-author trailers.

2. **Update the record.** Keep `DEPENDENCIES.md` current, add or update tests next to the code, and update the README or documentation when user-visible behavior changes.

3. **Run the gates.** Run formatting, vet, build, race tests and lint, plus the website checks for documentation edits, and measure idle if the change can wake the process.

4. **Open a pull request.** Describe the user-visible behavior and the invariant it respects, and link the issue if there is one. Reviewers look for hidden timers, unbounded work and theme drift before style.

Documentation corrections, hermetic tests for existing backends, missing glyph fallbacks and small card accessibility fixes are welcome. New modules are welcome too after reading the extending path above; the four-package wiring is the review surface.
