# Tastefully designed shells for minimalists.

**obar** is a full Wayland status bar. **opill** is its floating pill companion. Both are written in Go and draw directly to Wayland with FreeType, without GTK, Qt or a web runtime.

[Install obar](https://vyrx-dev.github.io/obar/installation.html)

[Explore modules](https://vyrx-dev.github.io/obar/modules.html#anatomy)

[Watch the obar walkthrough](https://vyrx-dev.github.io/obar/assets/obar.mp4)

A 2 minute 24 second tour of obar. The web editor shown near the end has since been replaced by the [native layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor).

## What stays running?

Hide CPU, memory and disk, then close their menus. obar stops those checks until you need them again. The volume indicator still works when you hide the speaker icon.

In separate idle tests, obar used **24.06 MiB** of proportional memory. opill used **12.38 MiB** with recording detection enabled. Memory use varies with your display, settings and workload.

[See the measurements](https://vyrx-dev.github.io/obar/contributing.html#benchmarks)

Want a smaller desktop? Run `obar --switch opill`. Use `opill --switch obar` to bring the full bar back. Your wallpaper stays in place.

## Planned

A few things I’d like to bring to obar and opill.

- Workspace support beyond Niri.

- Fractional display scaling.

- Quick settings and a wallpaper picker for opill.

- Native screenshot and annotation tools.

[Follow the obar roadmap](https://github.com/vyrx-dev/obar/blob/main/TODO.md) or [see what’s planned for opill](https://github.com/vyrx-dev/obar/blob/main/OPILL_TODO.md).

## Support obar

If something feels confusing, slow or broken, I’d love to hear about it. A bug report, a small fix or a clearer explanation in the wiki all help.

[Report a bug](https://github.com/vyrx-dev/obar/issues) · [Improve the docs](https://vyrx-dev.github.io/obar/contributing.html#documentation)

Thanks for giving obar a little space on your desktop. :)

# Installation

Build `obar` and its floating pill companion `opill` from a checkout with Go or Nix, start one shell with your compositor, and learn the first gestures.

## Requirements

Use a Linux Wayland compositor with `zwlr_layer_shell_v1`. The native applications need Inter (regular 400 and semibold 600) and CaskaydiaCove Nerd Font. The website itself uses your installed system sans and mono fonts. Building from source needs Go 1.27+ with cgo enabled, a C compiler, `pkg-config`, and development headers for FreeType, fontconfig and libxkbcommon.

Workspaces currently require Niri through `$NIRI_SOCKET`. The rest of the bar and pill run on any layer-shell compositor.

## Build with Go

From an available checkout, build both binaries directly:

```bash
git clone https://github.com/vyrx-dev/obar
cd obar
CGO_ENABLED=1 go build -o obar ./cmd/obar
CGO_ENABLED=1 go build -o opill ./cmd/opill
```

Put both binaries somewhere on your `PATH`, such as `~/.local/bin`, before wiring compositor autostart. Launch only one of them at a time; see [Launch one shell](https://vyrx-dev.github.io/obar/installation.html#launching).

## Build with Nix

On x86-64 Linux, the repository flake packages both binaries with the pinned Go toolchain and native libraries.

```bash
git clone https://github.com/vyrx-dev/obar
cd obar
nix build
```

The build writes `./result/bin/obar` and `./result/bin/opill`. To hack on the code instead, enter the development shell and build into the checkout:

```bash
nix develop
CGO_ENABLED=1 go build -o obar ./cmd/obar
CGO_ENABLED=1 go build -o opill ./cmd/opill
```

## Release packages

Tagged releases are published on the [GitHub Releases page](https://github.com/vyrx-dev/obar/releases). Each release carries a `.tar.gz` archive containing both executables, plus `.deb`, `.rpm` and Arch packages when GoReleaser publishes them. Download the package that matches your distribution from that page and install it with your package manager. An `obar-bin` AUR package is configured in the release workflow; only use it when it appears in the AUR.

## Launch one shell

Run either `obar` or `opill`, not both at once. Start it from your compositor's autostart path so it inherits `WAYLAND_DISPLAY`, `XDG_RUNTIME_DIR` and `DBUS_SESSION_BUS_ADDRESS`. To change shells later, switch in place with `obar --switch opill` and return with `opill --switch obar`; see [shell switching](https://vyrx-dev.github.io/obar/commands.html#shell-switch).

Start the full bar from the checkout:

```bash
./obar
```

Or, to use the floating pill companion instead:

```bash
./opill
```

### Niri

Add one line to your Niri config. `spawn-at-startup` runs the process after the compositor is ready. Replace `"obar"` with `"opill"` to start the pill instead.

```kdl
spawn-at-startup "obar"
```

### Hyprland and Sway

Use the equivalent autostart hook in your compositor config. Hyprland uses `exec-once`; Sway uses `exec`. Replace `obar` with `opill` to start the pill.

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
| Power and battery | UPower for charge state and `powerprofilesctl` for power modes. Charge limits depend on hardware; see [Battery & power](https://vyrx-dev.github.io/obar/battery-power.html). |
| Wallpapers | Put images in `~/Pictures/Wallpapers`. ImageMagick speeds up previews; install `swaybg` to apply wallpapers. |
| GitHub | Install `gh` and run `gh auth login` with notification access. |
| AI usage | Configure your accounts in `ai-usagebar` and verify them with `ai-usagebar usage --json`. |
| Recording | One of `gpu-screen-recorder`, `wf-recorder` or `wl-screenrec`. obar detects it and stops it natively on click; set `OBAR_RECORD_CMD` to override the click action. |
| Links | `xdg-open` from `xdg-utils` opens documentation and support links. |

**NixOS:** enable services such as `services.upower.enable` and `networking.networkmanager.enable` in your system configuration, and add command line tools to `environment.systemPackages` or your user profile.

To let obar own notifications, stop any other notification daemon such as `mako` or `dunst`. Only one process can own `org.freedesktop.Notifications` at a time; see [Notifications & OSD](https://vyrx-dev.github.io/obar/notifications-osd.html#daemon).

# Configuration

Edit `${XDG_CONFIG_HOME:-$HOME/.config}/obar/config.toml` and save to apply changes live. Right-click empty space on the bar to move and hide modules without editing the file. The companion pill uses a separate [`opill/config.toml`](https://vyrx-dev.github.io/obar/configuration.html#opill-config).

## A working configuration

TOML tables group settings by surface. Save the file and obar applies the valid configuration immediately; remove a key to restore its default. A small working example:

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

## Arrange modules in the bar

Right-click empty bar space or run `obar --menu layout`. Drag a module within a column to reorder it, drag it across columns to move it, and uncheck it to hide it without losing its place. obar saves each settled drop or toggle and preserves your comments and unrelated keys.

![Native layout editor card with left, center and right columns of module rows.](assets/screenshots/menu-layout.png)

- **Left:** Start of the bar. Workspaces sits here by default.
- **Center:** Centered group. Media sits here by default.
- **Right:** Right chain. Uncheck a row to hide it without losing its place.

Native layout editor at 1:1 scale, border_radius = 14, with dim surfaces.

### Module columns

```toml
[modules]
left = ["workspaces"]
center = ["media"]
right = ["recording", "tray", "updates", "cpu", "memory", "ai", "github", "bluetooth", "wifi", "volume", "battery", "clock"]
text = []
hidden = ["left:disk"]
```

Enabled modules live in `modules.left`, `modules.center` and `modules.right`, in left-to-right order. Unchecking Disk in its default right section removes `"disk"` from `modules.right`; obar remembers it as disabled in its default section. To remember a hidden module that you moved outside its default section, list it as `section:id` in the optional `modules.hidden` array, as in the example above.

Use the IDs from the [module index](https://vyrx-dev.github.io/obar/modules.html#reference) and list text-capable IDs in `modules.text` to show labels instead of icons: `cpu`, `memory`, `disk`, `ai`, `github`, `wifi`, `volume`, `battery`, `bluetooth` and `updates`. At startup, a known ID missing from all three enabled arrays is disabled, unknown IDs are dropped, the first duplicate wins, and legacy `nix` migrates to `updates`. On live reload, an unknown module ID in `modules.left`, `modules.center` or `modules.right` rejects the edit and keeps the last working configuration.

## Mouse shortcuts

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

## Settings reference

### Bar, popups and overlays

| Key | Values | Default | Effect |
| --- | --- | --- | --- |
| `bar.position` | `bottom`, `top` | `bottom` | Screen edge for the bar. Only top and bottom are valid. Drag the bar to either edge; the `-position` flag overrides this for one session. |
| `bar.surface_opacity` | `opaque`, `dim` | `opaque` | Dim lowers base surface alpha to 217/255 (about 0.85). Double-click empty space to toggle it. See [transparency and blur](https://vyrx-dev.github.io/obar/configuration.html#translucency). |
| `bar.border_radius` | integer 0 to 16 | `0` | Round menu card and OSD corners in logical pixels. The bar itself stays square. |
| `bar.workspace_style` | `numbers`, `pills` | `numbers` | Workspace row form. Middle-click the row to switch. Requires Niri. |
| `bar.tray_mode` | `normal`, `drawer` | `normal` | Show all tray icons, or keep them behind a hover drawer. |
| `overlays.notify_position` | `auto`, `top`, `bottom` | `auto` | Notification strip edge. `auto` sits opposite the bar. See [overlay placement](https://vyrx-dev.github.io/obar/configuration.html#placement). |
| `overlays.osd_position` | `auto`, `top`, `bottom` | `auto` | Brightness and volume capsule edge, independent of notifications. |

### Modules and labels

| Key | Values | Default | Effect |
| --- | --- | --- | --- |
| `modules.left`, `modules.center`, `modules.right` | arrays of module IDs | `["workspaces"]`, `["media"]`, remaining thirteen modules | Enabled modules per column, ordered left to right. Omit an ID to disable that module. |
| `modules.text` | array of module IDs | `[]` | Draw text labels instead of icons. Supported IDs: `cpu`, `memory`, `disk`, `ai`, `github`, `wifi`, `volume`, `battery`, `bluetooth`, `updates`. |
| `modules.hidden` | array of `section:id` | omitted | Optional memory for a hidden module placed outside its default section, such as `"left:disk"`. |

### Media, timer, storage and wallpapers

| Key | Values | Default | Effect |
| --- | --- | --- | --- |
| `media.player` | player key or bus name | `""` | Preferred MPRIS player. Pick a player in the media menu; an empty value restores automatic selection. |
| `media.compact` | `false`, `true` | `false` | Show only the headphones icon instead of icon and title. |
| `timer.progress` | `true`, `false` | `true` | Set to `false` to hide the countdown line. Timer alarms still work. |
| `disk.paths` | 0 to 6 paths | `~/Downloads`, `~/Desktop`, `~/Music`, `~/Pictures`, `~/Videos` | Folders scanned for the Disk card. Use `[]` to skip the folder scan. |
| `wallpaper.dir` | directory path | Resolved XDG Pictures directory plus `/Wallpapers` | Directory scanned by the wallpaper picker. The `-wallpaper-dir` flag overrides it for one session. |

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

Automatic overlays follow the opposite bar edge on every move. A pinned overlay that shares the bar's edge clears the bar height and margin with the native gap. The bar's exclusive zone and its external margin stay independent: the zone reserves the bar height, while `-margin` moves the bar inward from the edge.

## Transparency and blur summary

`bar.surface_opacity = "opaque"` is the default. Setting `"dim"` lowers the base fill of the bar, menu cards, OSD capsule and notification toasts to `217/255` alpha, while text, icons, strokes and inner panels stay opaque. Compositor blur uses `ext_background_effect_v1` where supported; compositors without layer blur still draw the translucent surface.

The full explanation, blur-region rules and compositor snippets live in [Blur & transparency](https://vyrx-dev.github.io/obar/blur.html#dim-mode). These references are linked here for old bookmarks:

- [Layer namespaces](https://vyrx-dev.github.io/obar/blur.html#namespaces): blur only `obar`, `obar-menu`, `obar-osd` and `obar-notify`; never `obar-menu-catcher` or `obar-drag-preview`.

- [Niri rules](https://vyrx-dev.github.io/obar/blur.html#niri): verified `layer-rule` KDL with `blur true` and `xray true`.

- [Hyprland rules](https://vyrx-dev.github.io/obar/blur.html#hyprland): `layerrule` examples for compositors with layer blur, not locally tested; adjust to your version if the syntax moved.

- [Translucency diagram](https://vyrx-dev.github.io/obar/blur.html#translucency-diagram): three flat layers showing the compositor blur region behind the bar and why native text stays sharp.

## Reload, reset and migration

obar creates `config.toml` on first launch. A directory watch applies valid external saves immediately, and interactive changes use a surgical TOML patch that keeps comments, blank lines, formatting and unknown keys. obar fills missing defaults on startup or the next save. Both `obar` and `opill` configurations are capped at 1 MiB.

If `config.toml` is missing and a legacy `layout.json` exists in the same directory, obar imports the legacy values into a fresh `config.toml` and leaves `layout.json` intact. Once `config.toml` exists, it is the only settings file obar reads and writes.

Invalid TOML, or an invalid known setting such as `border_radius = 20` outside `0..16`, stops the whole edit from loading and obar keeps the last working configuration. Check the log for `obar: settings reload:`, fix the value and save again. To reset without restarting, save an empty file or remove tables and keys; defaults apply on reload. Back up the file first. If a legacy `layout.json` is still present, deleting only `config.toml` re-imports it on the next start, so remove or update it too for factory defaults.

There are no `transparent`, `opacity` or `blur` TOML keys, and no public `--reload` or `--quit` commands. Use `surface_opacity = "opaque" | "dim"` and save; valid edits to `obar` reload live.

## Complete default configuration

The generated file contains commented sections for every supported setting and the default module columns. TOML supports `#` comments, and obar preserves them across layout edits. The `wallpaper.dir` value below shows a typical home layout; obar resolves your XDG Pictures directory on first run.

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

## Companion pill configuration

`opill` seeds `${XDG_CONFIG_HOME:-$HOME/.config}/opill/config.toml` on first run. Edit the file and restart `opill` to apply changes; it does not hot-reload its config. The `-config`, `-opacity` and `-output` flags override the file for that run. A working example:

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

Shipped defaults are `island.surface_opacity = "opaque"`, `island.exclusive_zone = true`, `island.output = ""`, `island.recording_indicator = true`, `media.player = ""` and `wallpaper.dir = ""`, which resolves to your XDG wallpaper directory. The example above shows a dim pill limited to `eDP-1`.

**Earlier compact and expanded pill views**

These captures show the earlier media controls. The current pill also supports local album artwork, an animated equalizer and seeking when the player allows it. It also supports public HTTPS and WebP artwork, smooth 30 FPS equalizer motion, immediate press-to-expand and one-flick horizontal scroll view switching.

![Earlier compact floating pill showing headphones and the title Night Drive on a softly blurred alpine dusk wallpaper.](assets/screenshots/pill-media.png)

Earlier compact media pill capture at 1:1 scale.

![Earlier expanded floating island showing the clock 10:24, Night Drive by Violet Arc, and previous, pause and next controls on a softly blurred wallpaper.](assets/screenshots/pill-expanded.png)

Earlier expanded media panel capture at 1:1 scale.

The compact pill reserves 34 logical pixels by default: a 6 px top margin plus the 28 px pill, with `exclusive_zone = true` so tiled windows never sit under it. With `exclusive_zone = false`, windows may extend beneath the floating pill. Set `island.output` to a connector name such as `eDP-1`; an empty value targets the focused or primary output. The pill renders on one selected output, uses `output` at startup rather than following focus continuously, exits cleanly if that selected output disappears, and does not own a built-in `org.freedesktop.Notifications` daemon.

Current compact playing media includes local or guarded public HTTPS album artwork (including Spotify image URLs rewritten to `i.scdn.co` and WebP covers), the track title and a five-bar continuous synthetic equalizer paced at up to 30 FPS; paused media returns to the compact clock. A left press on the compact pill opens the media panel immediately on Clock or Media (including presses over Clock text, the divider and elapsed digits), or opens the `252×108` timer control card on Timer. One horizontal scroll gesture moves one adjacent resting step with no wrap from its first completed notch across `Media ↔ Clock ↔ Timer`: scrolling right moves Media to Clock or Clock to Timer, scrolling left moves Timer to Clock or Clock back to eligible playing Media, boundary or ineligible steps are no-ops, and later notches in the same gesture are ignored. The Clock preference persists until playback or track changes, or until a fresh successful previous/next/seek interaction restores Media; an explicit Timer view stays selected until Clock or eligible Media is chosen. The compact workspace row shows up to 11 indicators centered on the active workspace, fits marks in physical pixels during narrow morphs so the active capsule stays visible, and above 11 workspaces shows a numbered `34×16` active capsule with `2×2` overflow dots for hidden entries. The expanded media panel includes a seekable timeline with timestamps, capability-aware transport controls and a Date/Info fallback when no player is present. The timer card offers `5m`, `15m`, and `25m` presets, `Pause`/`Resume` and `Cancel` controls with an 8 s pointer-only idle expiry, and completion latches as `Timer done` on compact Timer or an `18×2` amber cue on Clock and Media. Middle-click opens the five-preview wallpaper carousel in a wide tier with exclusive keyboard focus while open, lazy thumbnail previews and filename search. `recording_indicator` shows a single red dot on compact Clock, Media, Timer, Workspace and OSD views while a supported recorder is active, keeping at least a 7 px clear gap before the dot. When boot timing is valid, Clock also shows passive `HH:MM | mm:ss` elapsed time (`h:mm:ss` from an hour, whole hours from `100h`) and widens to fit; recording start and stop never switch the active view. Only a settled left press on the dot arms a stop, and only a matching left release inside the unchanged dot commits the targeted stop of the displayed recorder instance after identity revalidation (or runs `OBAR_RECORD_CMD`). Expanded Media, Timer and Date/Info cards stay identical with recording on or off; `opill --recording stop` keeps its global stop behavior. Wallpaper changes apply across all outputs.

| Pill gesture | Current action |
| --- | --- |
| Left-press the compact pill | Open the media panel immediately on Clock or Media, or the timer control card on Timer (no release wait or drag gesture). |
| First horizontal scroll notch on the compact pill | Move one adjacent step with no wrap across `Media ↔ Clock ↔ Timer`: scrolling right moves Media to Clock or Clock to Timer; scrolling left moves Timer to Clock or Clock to eligible playing Media. Later notches in the same gesture and horizontal scroll while covered or in another mode are ignored. |
| Middle-click the compact or expanded pill | Open the wallpaper carousel; middle-click again to close it. Outside clicks close, and left-clicks on the carousel background are consumed. |
| Left-click an empty expanded media area or outside it | Collapse the panel. On the timer card, clicks on empty card background refresh the 8 s idle timer (and acknowledge `Done`); clicks outside collapse the card. |
| Scroll on the compact pill | Step Niri workspaces. |
| Scroll in the expanded media panel | Adjust volume. |
| Arrow keys, wheel, Page Up/Down, Home/End in the wallpaper carousel | Move between previews; Enter or clicking the centred card applies it. Type to filter, Backspace edits, Ctrl+U clears, and Escape clears or closes. |
| Scroll while the volume OSD is visible | Adjust volume. |
| Scroll while the brightness OSD is visible | No adjustment. The brightness OSD is display-only. |
| Click an enabled playback control | Dispatch the corresponding MPRIS command to the selected player. |
| Click or drag an enabled timeline | Seek in the selected player. |
| Click a timer card control | A settled left press and matching release starts a preset (`5m`, `15m`, `25m`), pauses/resumes, or cancels the active countdown. |
| Click the compact red recording dot | A settled left press arms a targeted stop and a matching left release inside the unchanged dot requests it after identity revalidation (or runs `OBAR_RECORD_CMD`). The dot appears only on compact Clock, Media, Timer, Workspace and OSD views; Clock may also show passive elapsed time when boot timing is valid. There is no expanded Stop button; `opill --recording stop` keeps its global stop behavior. |
| Right-click | No enabled Quick Settings panel yet. |

Commands for the pill live in [Commands](https://vyrx-dev.github.io/obar/commands.html#opill). See [OPILL_TODO.md](https://github.com/vyrx-dev/obar/blob/main/OPILL_TODO.md) for the companion roadmap and current limitations.

See [startup options](https://vyrx-dev.github.io/obar/commands.html#flags) or [commands for a running shell](https://vyrx-dev.github.io/obar/commands.html#ipc).

# Modules

obar ships fifteen bar modules and a built-in wallpaper picker. Each module appears only when its feature is enabled and its backend is available; a missing service hides the module or shows a placeholder instead of crashing the bar.

## Bar anatomy

The bar is organised into three sections: left-aligned modules, an optional centered group and a right-aligned chain. Click a module to open its card, middle-click supported modules to switch between icons and text labels, and right-click empty space to open the [layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor).

![obar top bar with four workspaces on the left, the playing track Night Drive in the center, and Bluetooth, Wi-Fi, volume, battery and clock on the right, over a blurred alpine wallpaper.](assets/screenshots/bar.png)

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

## Workspaces and media

### `workspaces` left by default

Workspaces read Niri's JSON event stream from `$NIRI_SOCKET`, so workspace integration currently requires Niri. Left-click an inactive workspace to focus it, or scroll over the row to step through workspaces on that output. In pill style a bright capsule marks the focused workspace, a quieter capsule marks the active workspace on another monitor, and a red dot signals urgency. Middle-click the row to switch between numbered and pill styles; the choice persists as `bar.workspace_style` in `config.toml`. Without `$NIRI_SOCKET` the row is absent and the rest of the bar is unchanged.

### `media` center by default

Media reads MPRIS over the session bus and shows the headphones glyph plus the track title, capped at 32 runes. Left-click opens the card to seek, change tracks, play or pause, or pin a player; right-click the bar label toggles play or pause, and middle-click hides the title while keeping the headphones icon, persisted as `media.compact`. A check marks the saved player selection; choosing Automatic clears the pin, and a disconnected pin falls back to the active player until it returns.

Cover art accepts local `file://` and `data:` URLs, public HTTPS images including WebP and legacy `open.spotify.com/image/...` URLs rewritten to Spotify's public CDN, capped at 2 MB. Local/data images are capped at 16 megapixels, while remote HTTPS images are capped at 4 megapixels and 4096 px per side; HTTPS only, with private/loopback/link-local destinations blocked at dial time. Remote failures cool down without retry timers, and unavailable art falls back to a neutral placeholder. A player must publish artist or title to appear. The label hides when no eligible player is present, and the card says `no media`.

![Native media menu showing Night Drive by Violet Arc with cover art, progress bar and transport controls.](assets/screenshots/menu-media.png)

Native media menu at 1:1 scale, border_radius = 14, with dim surfaces.

## Recording and tray

### `recording` right by default

Recording shows a red dot only while a supported recorder owned by your user is running: `gpu-screen-recorder`, `wf-recorder` or `wl-screenrec`. Detection scans `/proc` on the shared two-second system tick when the module is demanded. Left-click sends `SIGINT` to every matching owned recorder, waits up to 5 seconds for each to finalize, then escalates to `SIGKILL` only for those still running. Set `OBAR_RECORD_CMD` to run a custom command instead; the module never starts a recorder by itself.

### `tray` right by default

Tray uses StatusNotifierItem and `com.canonical.dbusmenu` over the session bus. obar registers with an existing StatusNotifierWatcher, or acquires the watcher name itself and acts as host. Left-click activates an icon or opens its menu when the item sets `ItemIsMenu`; right-click opens the context menu, and middle-click toggles between the normal icon row and a hover drawer saved as `bar.tray_mode`. Passive items stay hidden unless launched with `-tray-show-passive`; a missing icon draws a dim placeholder instead of a hole in the chain.

## System and usage

### `updates` right by default, labelled last update

Updates shows whole days since the last real package upgrade and labels itself last update; in text mode it draws values such as `update 8d`. It auto-detects the distribution upgrade log and draws a Nerd Font distribution logo with a family and generic fallback chain: NixOS generations and `flake.lock`; Arch family `pacman.log`; Ubuntu and Debian family APT `history.log`; Fedora family DNF4/DNF5 history; Void `xbps` logs; and openSUSE `zypp/history`. Repository synchronisation never counts as an upgrade.

On NixOS it shows the age of the running nixpkgs revision with `flake.lock` fallback, and the card labels the date source as `nixpkgs revision`, `locked nixpkgs` or `flake.lock modified`, plus kept numbered generation dates. `rebuild pending` means the locked canonical nixpkgs revision differs from the running revision, not necessarily that it is newer. The CLI aliases are `last-update` and `nix`, and legacy config ID `nix` migrates to `updates`.

Thresholds are ok below 7 days, warning at 7 to 13 days and critical at 14 days or more. One inotify descriptor covers the family sources and the day count rolls over without disk reads; if inotify is unavailable, a 30-minute tick still refreshes. Unknown or unreadable sources show `--` in the critical tone.

### `cpu` right by default

CPU refreshes from `/proc/stat` on the shared two-second tick while the module is enabled or its card is open; hiding the module and closing its card stops those probes. Left-click opens the read-only CPU card (`obar --menu cpu`): a total usage meter, a compact per-core vertical bar strip with up to 32 columns and max-bucketing beyond that, the 1/5/15-minute load averages, sysfs hwmon package temperature when present, and the top five processes. At 92% or above the label stays the same while the glyph and value take the danger tone. Middle-click switches to text mode; missing metrics show `--` or `cpu --`.

### `memory` right by default

Memory uses `MemTotal - MemAvailable` from `/proc/meminfo` on the shared tick and shows one decimal GiB; the bar has no colour threshold. Left-click opens the read-only Memory card (`obar --menu memory` or `ram`): a RAM meter, a swap bar whenever swap is configured, and the top five memory processes. Middle-click switches to text mode. Unreadable memory shows `--` or `mem --`, and the card says `memory unavailable`.

### `disk` right by default

Disk samples the root filesystem `/` every 30 seconds on the shared tick, not every 2 seconds. Left-click opens the read-only Disk card (`obar --menu disk`). A header reads `used / total` with available space on the right above a segmented `/` meter: one calm tone per root-pool folder, a neutral other-used slice and a dark remaining track, with an amber or red override when space runs low. Sizes use binary units from `K` to `T` with one decimal below 100. `available` is the space writable by unprivileged users (statfs `Bavail`), not raw unused blocks.

`disk.paths` is the single folder list, seeded with `~/Downloads`, `~/Desktop`, `~/Music`, `~/Pictures` and `~/Videos` and accepting up to six configured paths. Entries are sorted largest first; a folder on another filesystem still gets a row without joining the root pool. Btrfs subvolumes of one pool are grouped by backing device, nested paths are counted once, and `disk.paths = []` hides the folder section and skips the scan.

### `ai` right by default

AI usage is a read-only client for `ai-usagebar usage --json`, schema v1, and requires `ai-usagebar` on `PATH` with configured accounts. The bar shows the automatic account's shortest positive window as a percentage, falling back to the first metric. The glyph, not the number, takes the tone of the account's long-horizon metric, so a monthly limit at 92% reads as critical even when the five-hour window is low. Thresholds are warning at 75% or above and critical at 92% or above; text mode draws the label without the glyph.

AI usage refreshes when the module starts or first gains demand, on a five-minute tick, after system resume, when you open the card, and from the footer refresh control, with one read in flight. Card-open and resume reads share a 60-second floor measured from the last successful read; keeping the card open does not independently trigger a 60-second refresh, and a failed attempt waits for the five-minute tick. obar never reads credentials or calls providers; `ai-usagebar` handles accounts and network requests. Missing CLI shows `ai --` and a card message; failed reads keep stale numbers.

### `github` right by default

GitHub uses authenticated `gh api` and requires `gh` on `PATH` signed in with notification access. It runs one `gh api` command at a time: notifications poll at a minimum interval of 120 seconds (adopting a longer GitHub `X-Poll-Interval` when advertised), and Activity refreshes every 30 minutes. Each subprocess is bounded by a 30-second timeout for notifications and 15 seconds for profile and activity reads. obar never reads, passes or logs the token. The module shows the unread notification count. Zero dims the glyph and number without hiding the slot; a missing CLI, failed `gh auth status` or `-github=false` hides the module. A rate-limit response backs off instead of retrying in a loop.

The card has three independent tabs: Notifications, PRs & Issues, and Social. Notifications lists threads with per-thread mark-read checks and a mark-all-read control; mark-all-read sends a PUT request, while per-thread mark-read sends PATCH requests so threads are marked read on the account. PRs & Issues and Social clear only their visible feed locally until new events or newer updates arrive, and clearing one tab never touches another. Activity groups pull requests and issues and then stars and followers using one GraphQL query with a 15-second timeout. Clicking a notification row opens one client-validated `https://github.com/...` URL through `xdg-open` with a ten-second timeout.

## Connectivity and audio

### `bluetooth` right by default

Bluetooth reads BlueZ over the system D-Bus and requires `bluetoothd` and an adapter. Left-click opens the card to switch Bluetooth on or off, pair a device or manage saved devices; middle-click switches to text mode. A check marks each connected device, and an unnamed devices row expands nearby devices that report no name. obar handles its own card-scoped pairing prompts and leaves the system's default pairing agent in place; keep the card open while pairing. Scanning refreshes up to every 15 seconds, skipping a refresh when connected audio is active or during a 30-second cooldown. Without BlueZ or an adapter the glyph hides, logs one line, and returns on `NameOwnerChanged` when BlueZ comes back.

### `wifi` right by default

Wi-Fi reads NetworkManager over D-Bus and requires NetworkManager plus `libxkbcommon` for its inline WPA, WPA2 and WPA3 password prompt. Wireless strength uses five glyph steps: full at 60% and above, then 50, 40 and 15. A portal or limited connection uses the restricted glyph; disconnected or radio-off uses the off glyph. Ethernet always keeps a text label, `eth <ifname>`. Unsaved WEP and enterprise networks are not configured from the card.

Left-click opens the network card. The header carries the radio switch and a rescan button with a spinner while a scan runs. A connected network gets a pinned row with a silver check after the name, a quiet band, IP and signal line, and disconnect and forget actions. Available networks show a saved badge and signal strength; open and saved networks activate directly. Opening the card never changes radio state.

![Native Wi-Fi menu card showing the connected network Maple-5G and four available networks.](assets/screenshots/menu-wifi.png)

Native Wi-Fi menu at 1:1 scale, border_radius = 14, with dim surfaces.

### `volume` right by default

Volume uses PipeWire and WirePlumber through `wpctl` and `pactl`, and shares its backend with the OSD and device-switch toasts, so the OSD still works when the module is hidden. The default glyph uses three level ranges (below 33%, 33 to 65%, and 66% or above) plus an independent dedicated mute glyph; text mode shows `vol 42%`. Scrolling over the module steps the output level and raises the volume OSD; right-click toggles mute.

Left-click opens the card: one output box and one input box side by side, each with a level, mute control, device name and picker page, over a full-width applications box listing active playback streams with per-app level and mute. The current default device carries a silver check after its name with no selection band. Only app rows scroll, and opening the card reads cached snapshots without running a state-changing command.

When the default sink or source switches, obar posts an event-driven native replacement toast named `Audio output` or `Audio input`. This covers switches made outside the bar through `wpctl`, `pactl` or Bluetooth. Missing audio shows `vol --` or `audio unavailable`.

![Native Volume menu card with output and input device boxes and an applications box listing two streams.](assets/screenshots/menu-volume.png)

- **Output / Input:** **Output**: speaker or headphone level. **Input**: microphone level.
- **Applications:** Per-stream volume and mute.

Native Volume menu at 1:1 scale, border_radius = 14, with dim surfaces.

## Battery and clock

### `battery` right by default

Battery subscribes to UPower `PropertiesChanged` on the battery device and re-reads only the displayed values: `Percentage`, `State`, `NativePath` and the charge-threshold properties. There is no polling loop. The glyph uses a ten-step array from 0 to 90% plus a full glyph and a charging array; the `Charging` state takes sage green, while pending charge stays on the normal glyph and foreground, and at 10% or below the danger red wins even while plugged in. Text mode shows `bat 76%`. A desktop with no battery has no reading and no charge-limit control. Left-click opens the Battery card; middle-click toggles text mode.

![obar along the top of a blurred alpine dusk wallpaper with the Battery menu open showing 78 percent charge, Balanced power mode and an 80 percent charge limit.](assets/screenshots/hero-battery.png)

Native Battery menu in context at 1:1 scale, border_radius = 14, with dim surfaces.

Charge thresholds, power profiles, udev permissions, boot persistence and exact degradation behavior depend on your hardware and live in [Battery & power](https://vyrx-dev.github.io/obar/battery-power.html). Those dedicated sections replace the earlier summaries on this page:

- [Power profiles](https://vyrx-dev.github.io/obar/battery-power.html#profiles): `powerprofilesctl` modes available on this machine.

- [Charge threshold](https://vyrx-dev.github.io/obar/battery-power.html#threshold): writable sysfs presets or the UPower fallback.

- [udev permissions](https://vyrx-dev.github.io/obar/battery-power.html#udev): grant write access to the threshold attribute.

- [Graceful degradation](https://vyrx-dev.github.io/obar/battery-power.html#degradation): what the card shows when hardware or services are missing.

- [Verification](https://vyrx-dev.github.io/obar/battery-power.html#verify): commands to inspect sysfs, UPower and PolicyKit on your machine.

### `clock` right by default

Clock wakes at minute boundaries and after `systemd-logind` reports a resume, so a late timer still paints the current minute. Left-click opens the month calendar: a Monday-first grid where today is a quiet neutral cell with no bottom rail and bright foreground text. Clicking the month or year title jumps back to today. Right-click opens the Notification Center, and Do Not Disturb lives in the bell and in `obar --notify dnd`. Because the calendar and Notification Center share one card surface, only one is open at a time.

Middle-click the clock or run `obar --menu timer` to open the timer card. Type a duration up to 24 hours and press Enter or Start: a bare number is minutes, and you can enter values such as `1h30m` or `05:00` for minutes and seconds. Reset clears the field and any error. A warm amber 2 px line shrinks toward the left along the edge facing the desktop, at the top of a bottom bar or the bottom of a top bar. Middle-click the clock again to see the exact time, pause, resume or cancel. Deadlines are suspend-aware on `CLOCK_BOOTTIME`; pausing freezes the line in gray, suspend time counts toward the deadline, and the completion alert stays visible until dismissed even during Do Not Disturb. Set `timer.progress = false` to hide the line while alarms still work.

## Wallpaper picker

### `wallpaper` built-in picker, not a bar module

Wallpaper is a built-in picker outside the fifteen-module count. Middle-click empty bar space or run `obar --wall` to open it; change wallpapers with `obar --wall open|next|prev|random|set <index>`. Put images in `~/Pictures/Wallpapers` or launch with `obar -wallpaper-dir /path/to/images`. Type to filter, click a side preview to center it, then click the center image or press Enter to apply. You can browse without `swaybg`; install it on `PATH` to apply and restore wallpapers with `swaybg -o <connector> -i <path> -m fill`.

Without ImageMagick the built-in decoder handles sources up to 8 megapixels, while larger sources are skipped. The scanner reads only direct regular files and skips symlinks, subdirectories and images over 24 megapixels.

**Where obar looks for wallpapers**

Wallpaper discovery is resolved in-process and scans only the directories it resolves; there is no system-wide wallpaper scan. Precedence:

- **CLI:** repeatable `-wallpaper-dir PATH` overrides configuration and the default for that session. Each non-empty path is expanded (`~` supported) and only existing directories are kept.

- **Configuration:** otherwise a non-empty `wallpaper.dir` is the single directory that is scanned.

- **Default:** otherwise `<Pictures>/Wallpapers`, where Pictures resolves from a non-empty `$XDG_PICTURES_DIR`, then the `XDG_PICTURES_DIR` assignment in `${XDG_CONFIG_HOME:-$HOME/.config}/user-dirs.dirs`, then `~/Pictures`. A value that resolves to your home directory disables that Pictures setting and falls through.

Only existing resolved directories are scanned; missing paths are skipped and symlinked duplicates are collapsed.

Every module is compiled in and wired through four packages. There is no runtime plugin API; the step-by-step path is in [Extending obar](https://vyrx-dev.github.io/obar/extending.html#why). Middle-click any text-capable module to switch icons and labels; set `modules.text` in [Configuration](https://vyrx-dev.github.io/obar/configuration.html#module-settings) to make it persistent.

# Commands

Open cards from compositor bindings, control a running shell, switch between `obar` and `opill`, and route shared wallpaper and brightness actions. Run `obar --help` or `opill --help` for the installed version's options.

## Obar options

Startup flags override saved configuration for one session. One-shot commands such as `--menu`, `--bar`, `--notify`, `--wall` and `--osd` talk to a running bar and cannot be combined with each other.

| Flag | Default | Description |
| --- | --- | --- |
| `-version` | `false` | Print the version and exit. |
| `--wiki` | `false` | Open the obar documentation in your default browser and exit. |
| `--support` | `false` | Open the Ko-fi support page in your default browser and exit. |
| `--switch [toggle\|obar\|opill]` | `toggle` | Switch between `obar` and `opill` and exit. Bare `--switch` toggles. |
| `-position` | `bottom` | Override `bar.position` for this session with `top` or `bottom`. |
| `-margin` | `0` | Gap in logical pixels between obar and its screen edge, for coexisting with another bar. Separate from the exclusive zone. |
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
| `-bench-morph` | `0` | Developer benchmark: drive synthetic morph cycles for this duration; `0` runs the interactive daemon. |
| `-bench-hz` | `60` | Developer benchmark: pacing rate in Hz for `-bench-morph`, from 30 to 360. |

## Commands for a running shell

These are one-shot IPC requests. `obar` listens on `$XDG_RUNTIME_DIR/obar-$WAYLAND_DISPLAY.sock` and `opill` listens on `$XDG_RUNTIME_DIR/opill-$WAYLAND_DISPLAY.sock`. Each socket enforces a 4096-byte line cap, at most 16 concurrent handlers and read/write deadlines. Opening a card works even when its module is hidden, and closing the card releases backends used only by that card. The browser shortcuts `--wiki` and `--support` work without a running bar.

Only `--osd brightness` exists; there is no `--osd volume` command. `--menu`, `--bar`, `--notify`, `--wiki` and `--support` belong to `obar`. `--pill`, `--timer`, `--media` and `--recording stop` belong to `opill`. Shell switching, the shared wallpaper change verbs (`next`, `prev`, `random`, `set <index>`) and `--osd brightness` work with either shell.

### Switch between obar and opill

Both binaries share one switch command. It stops the active shell gracefully, starts the requested shell, waits for it to acknowledge readiness and exits; bare `--switch` or `toggle` switches to the other shell. Advisory locks prevent two shells from racing for the same display, and switching to the only running target is an idempotent no-op.

```bash
obar --switch opill
opill --switch obar
obar --switch toggle
```

Switching preserves shared wallpaper and OSD actions. Bind `obar --wall next|prev|random|set <index>` or `obar --osd brightness <0..100>` once; while `opill` is running those commands route to the pill socket. The reverse fallback works for `opill --wall` and `opill --osd brightness` while `obar` is running. Fallback happens only when the primary shell is unavailable before delivery; a command is never replayed after delivery.

### Open a bar menu

Run `obar --menu` to list card names, or pass one name to open it on the focused output. Clicking a tray icon opens that item's own menu.

```bash
obar --menu
obar --menu wifi
obar --menu layout
obar --menu media
obar --menu timer
```

| Card | Aliases |
| --- | --- |
| `ai` |  |
| `battery` | `power` |
| `bluetooth` |  |
| `calendar` | `clock` |
| `cpu` |  |
| `disk` |  |
| `github` |  |
| `layout` |  |
| `media` |  |
| `memory` | `ram` |
| `notifications` | `history` |
| `timer` |  |
| `updates` | `last-update`, `nix` |
| `volume` | `audio` |
| `wallpaper` |  |
| `wifi` |  |

`workspaces`, `recording` and `tray` do not have standalone cards; tray actions operate on individual items. A hidden module can still have its card open through IPC, and backend demand is determined by enabled modules plus open cards.

### Bar controls

```bash
obar --bar toggle
obar --bar show
obar --bar hide
```

| Command | Effect |
| --- | --- |
| `obar --bar [toggle\|show\|hide]` | Show, hide or toggle the bar on every output. Bare `--bar` toggles. Session-only; the choice is not persisted. |

### Notifications

The running bar also owns `org.freedesktop.Notifications`; these commands control its toast strip, retained history and Do Not Disturb state.

```bash
obar --notify
obar --notify dismiss-all
obar --notify restore
obar --notify history
obar --notify dnd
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
| `obar --notify dnd [toggle\|on\|off]` | Toggle or set Do Not Disturb; bare `dnd` prints `on` or `off`. |

See [Notifications & OSD](https://vyrx-dev.github.io/obar/notifications-osd.html) for toast limits, history retention, native replacement toasts and the OSD.

### Wallpaper

```bash
obar --wall
obar --wall open
obar --wall next
obar --wall prev
obar --wall random
obar --wall set 3
```

`obar --wall [open|next|prev|random|set <index>]` opens the picker or changes the wallpaper directly; bare `--wall` opens the picker. The change verbs shared with `opill --wall` are `next`, `prev`, `random` and `set <index>`. Changes apply across outputs and survive shell switching. Only `obar` has the `open` picker command.

### OSD

```bash
obar --osd brightness 75
opill --osd brightness 70
```

`--osd brightness <0..100>` accepts an integer from 0 through 100 and does not change monitor brightness. With `obar`, it displays the supplied reading on the focused output: Niri's focused output, then the last output the pointer entered, then the sole output when only one output exists. With several outputs and neither a focused nor a last-entered output, obar draws no OSD. With `opill`, it displays on the pill's single selected startup output. It is the only OSD command; there is no `--osd volume`. The volume OSD is raised by scrolling the volume module, scrolling the expanded pill media panel or scrolling a visible volume OSD. See [external monitor brightness](https://vyrx-dev.github.io/obar/notifications-osd.html#external-brightness).

### Companion pill commands

These commands control a running pill over its IPC socket. `opill --wall [open|next|prev|random|set <index>]` and `opill --osd brightness <0..100>` are shared with `obar` and fall back only when the primary shell is unavailable before delivery. `--pill`, `--timer`, `--media` and `--recording stop` are pill-only.

```bash
opill --pill toggle
opill --pill expand
opill --pill collapse
opill --pill wallpaper
opill --pill clock
opill --pill media
opill --pill player
opill --pill timer
opill --timer open
opill --timer start 5m
opill --timer pause
opill --timer resume
opill --timer cancel
opill --media play-pause
opill --media next
opill --media prev
opill --media seek +10
opill --media seek -10
opill --media seek 50%
opill --wall open
opill --wall random
opill --osd brightness 70
opill --recording stop
```

#### Media and seek

`opill --media seek` accepts either a signed base-10 integer number of seconds with an explicit `+` or `-` sign and no trailing `s`, such as `+10` or `-10`, or an unsigned integer percentage from `0%` through `100%` with a mandatory `%` suffix, such as `50%`. A bare number, a fractional value, a signed percentage or a value above 100% is rejected. Negative operands work without a `--` separator. `playpause` is accepted as an alias for `play-pause`.

#### Timer

`opill --timer start <duration>` uses the shared countdown grammar: a bare minute count such as `15`, Go durations such as `5m`, `90s`, or `1h30m`, or `MM:SS`. Starting selects the compact Timer view beneath any active OSD, workspace pulse or panel and rejects replacing an already running or paused timer with `error timer already active`. `pause` requires a running timer, `resume` requires a paused timer, and `cancel` stops a running or paused timer or clears a latched completion; idle cancel replies `error timer idle`. The timer is session-local to `opill`. Its compact pill is `124×28` (`138×28` with the recording dot) and shows `Timer`, `Timer 05:00`, `Paused 05:00`, or `Timer done`. One horizontal flick moves one adjacent step with no wrap: Media to Clock, Clock to Timer, and Clock back to eligible playing Media, or Timer back to Clock. The timer card is `252×108` with `5m`, `15m`, and `25m` presets, `Pause`/`Resume` and `Cancel` controls, and an 8 s idle expiry refreshed only by explicit pointer interaction. Completion latches once: `Timer done` appears on compact Timer, or an `18×2` amber cue above the bottom edge on Clock or Media. Opening the timer card acknowledges a prior latch; if the card is already open when the countdown finishes it shows `Done` above the presets until acknowledged, closed, or restarted.

| Command | Effect |
| --- | --- |
| `opill --pill [toggle\|expand\|collapse\|wallpaper]` | Toggle, expand or collapse the pill, or idempotently open its wallpaper carousel. Bare `--pill` toggles. Expand and collapse are idempotent and preserve any higher-priority active OSD; expanding while resting on Timer opens the timer card instead of Media. |
| `opill --pill clock`, `opill --pill media`, `opill --pill timer` | Choose the resting compact Clock, Media, or Timer view and reply `ok clock`, `ok media`, or `ok timer`. Choosing Clock while nothing plays succeeds without pinning future tracks; choosing Media requires visible playing media with a label and otherwise replies `error no playing media`. A covering panel, OSD or workspace pulse stays visible until it ends, then reveals the chosen view. Only explicit Clock or accepted Media clears an explicitly selected Timer. |
| `opill --pill player` | Open the media card directly and reply `ok expanded`, including the Date/Info fallback when no player is present. Use `--pill media` to choose the compact Media resting view instead. |
| `opill --timer open` | Open the timer control card and reply `ok open`. Opening after a finished countdown acknowledges its latched cue and shows the presets. |
| `opill --timer start <duration>` | Start a standard countdown (`5m`, `90s`, `1h30m`, `15`, or `MM:SS`), select compact Timer beneath covers, and reply `ok start`. Rejects replacing an active timer. |
| `opill --timer pause`, `resume`, `cancel` | Pause a running timer, resume a paused timer, or cancel an active timer or latched completion, replying `ok pause`, `ok resume`, or `ok cancel`; invalid transitions reply with a clear error. |
| `opill --media <play-pause\|next\|prev>` | Send transport control to the selected MPRIS player. `playpause` is accepted as an alias. Reports a clear error when no player is active. |
| `opill --media seek <±seconds\|percent>` | Seek relative to the current position by signed whole seconds or jump to an absolute percentage from 0% to 100% when the player allows it. |
| `opill --wall [open\|next\|prev\|random\|set <index>]` | Open the wallpaper carousel or change the shared wallpaper across outputs. Bare `--wall` and `--wall open` both idempotently open; `next`, `prev`, `random` and `set` apply without creating thumbnail caches or workers. |
| `opill --osd brightness <0..100>` | Show the brightness OSD on the pill's single selected startup output, matching `obar --osd brightness`. It displays the level without changing monitor brightness. |
| `opill --recording stop` | Stop an active screen recording through the native stop path or `OBAR_RECORD_CMD`. Only acts when a recording is active and is single-flight. |

Set `OBAR_RECORD_CMD` to override the recording module's click action, the compact pill dot's targeted stop and `opill --recording stop` with a custom command. Without it, they use the native stop helper for `gpu-screen-recorder`, `wf-recorder` and `wl-screenrec`; the compact dot targets only the displayed recorder instance after identity revalidation and requires a matching release inside the unchanged dot after a settled press, while the bar click and `--recording stop` stop matching owned recorders globally.

### Developer benchmarking

These two `opill` flags drive synthetic morph cycles in a standalone benchmark run. They are real runtime flags, not shipped features, and cannot be combined with one-shot commands.

| Flag | Default | Behaviour |
| --- | --- | --- |
| `-bench-morph DURATION` | `0` | Run synthetic morph cycles for a Go duration such as `10s`; `0` runs the interactive daemon. Negative values are rejected. |
| `-bench-hz N` | `60` | Pacing rate in Hz for `-bench-morph`, from 30 through 360. Supplying a non-default value without `-bench-morph` prints usage and exits. |

```bash
opill -bench-morph 10s -bench-hz 144
```

## Compositor keybindings

Bind one-shot commands directly in your compositor. This Niri example switches the pill, changes the wallpaper, controls media, seeks, shows a brightness level and toggles the bar.

```kdl
binds {
    Mod+Shift+Space { spawn "opill" "--pill" "toggle"; }
    Mod+Shift+W     { spawn "obar" "--wall" "random"; }
    XF86AudioPlay   { spawn "opill" "--media" "play-pause"; }
    Mod+Shift+Right { spawn "opill" "--media" "seek" "+10"; }
    Mod+Shift+B     { spawn "obar" "--osd" "brightness" "70"; }
    Mod+Shift+H     { spawn "obar" "--bar" "toggle"; }
}
```

The same commands on Hyprland:

```ini
bind = SUPER SHIFT, Space, exec, opill --pill toggle
bind = SUPER SHIFT, W, exec, obar --wall random
bindl = , XF86AudioPlay, exec, opill --media play-pause
bind = SUPER SHIFT, Right, exec, opill --media seek +10
bind = SUPER SHIFT, B, exec, obar --osd brightness 70
bind = SUPER SHIFT, H, exec, obar --bar toggle
```

# Blur & transparency

Double-click empty bar space to switch between opaque and translucent surfaces. obar lowers the base plane and leaves text sharp; your compositor controls blur behind it.

## Translucent mode

Double-click an empty part of the bar. The base surface alpha switches between `1.0` and `0.85` (stored as `217` out of `255`). The same choice can be written directly; `bar.surface_opacity = "opaque"` is the default.

```toml
[bar]
surface_opacity = "dim"
```

Dim mode lowers only the base fill of the bar, menu cards, the OSD capsule and notification toasts to 217/255. Text, icons, borders, dividers and inner panels stay opaque, so the clock remains readable and the hairlines do not disappear. obar lowers the plane, not the ink.

The compositor blurs the wallpaper inside a rounded region behind the bar and cards. obar draws its native foreground afterwards, so text, icons and strokes stay sharp.

Why lowering a whole window with compositor opacity softens text, while obar lowers only the base surface.

## Per-shape blur regions

obar binds `ext_background_effect_v1` when the compositor advertises it and submits per-shape blur regions derived from the same geometry it paints, including inward rounding so HiDPI edges and animations never leak into transparent corners. Compositor support determines whether the backdrop is actually blurred; compositors without layer blur still render the 217/255 translucent surface, and only the blur behind it depends on compositor support.

| Surface | Region |
| --- | --- |
| `obar` | The full bar strip while dimmed; an explicit empty region while opaque. |
| `obar-menu` | The animated card or prompt plate, clipped to the card rect and its per-corner radii. |
| `obar-osd` | The capsule shape, not its bounding box. |
| `obar-notify` | One rounded region per toast, clipped square at the sliding right edge so empty strip padding is never frosted. |

In opaque mode or while hidden, obar submits an explicit empty region, never a null region, so a compositor with no opacity effect pays nothing and draws no corner halo.

## Layer namespaces

Layer namespaces are the contract between the client and compositor rules. Blur only these four visible namespaces:

| Namespace | Role | Blur? |
| --- | --- | --- |
| `obar` | Bar strip on the top layer. | Yes |
| `obar-menu` | Popup cards, prompts and pickers. | Yes |
| `obar-osd` | Brightness and volume capsule. | Yes |
| `obar-notify` | Notification strip, one rounded region per toast. | Yes |
| `obar-menu-catcher` | Transparent full-screen outside-click catcher. | Never |
| `obar-drag-preview` | Temporary drag ghost strip. | Never |

A broad expression such as `^obar` matches both `obar-menu-catcher` and `obar-drag-preview`. Anchor each pattern with `$` or list the four exact names.

## Niri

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

Restart or reload Niri after editing the config, then double-click the bar to enter translucent mode. The bar strip, open cards and visible toasts should pick up the wallpaper behind them.

## Hyprland

Documented for compositors with layer blur rules. This snippet is not locally tested by the project; adjust it to your Hyprland version if the syntax has moved.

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

## Do not set compositor opacity

**Do not fade the layer with compositor opacity.** A rule such as `opacity 0.85` on `obar` fades text, icons, borders and inner panels along with the background and ignores obar's per-shape regions. Use `bar.surface_opacity` or the double-click gesture instead.

While opaque, obar submits an empty blur region, so a halo that remains while opaque means a catch-all compositor rule is blurring the surface anyway. The diagnostic commands are in [Troubleshooting](https://vyrx-dev.github.io/obar/troubleshooting.html#blur-halo).

## Checklist

1. **Switch to translucent mode:** double-click empty bar space or set `bar.surface_opacity = "dim"`. The base surface becomes 0.85; text stays opaque.

2. **Add exact layer rules:** blur `obar`, `obar-menu`, `obar-osd` and `obar-notify`. Never blur the catcher or drag preview.

3. **Leave compositor opacity alone:** obar controls its own base alpha and submits matching rounded regions.

4. **Return to opaque whenever you like:** another double-click returns to 1.0 and submits an empty region, so the compositor pays no blur cost and draws no corner halo.

# Notifications & OSD

obar owns desktop notifications in-process and shows brightness and volume as one transient capsule. Right-click the clock for history or Do Not Disturb.

## The notification daemon

obar implements the freedesktop notification server in-process as `org.freedesktop.Notifications`. There is no separate daemon to install and no `notify-send` dependency. Browsers, scripts and command line clients talk to the same session bus name.

Only one process can own `org.freedesktop.Notifications` at a time. If `dunst`, `mako`, `swaync` or another server already owns the name, obar waits without queueing notifications rather than taking the name by force. Stop the other daemon to hand ownership to obar. The companion pill does not own the name; run `obar` or a standalone notification daemon if you need notifications alongside `opill`.

### Toast behavior

Toasts appear in a lazy strip on the opposite edge by default. The model allows at most four visible toasts, twenty active entries and thirty retained history entries, and only the visible strip is buffered.

![Two settled native notifications below the top bar: Documentation bundle ready and Added to queue.](assets/screenshots/notification-strip.png)

Two settled native notifications at 1:1 scale, border_radius = 14, with dim surfaces.

| Behavior | Detail |
| --- | --- |
| Simultaneous toasts | At most four. Further arrivals are counted behind a clickable `+N more` pill; clicking it opens the Notification Center to reveal the rest. The model holds at most twenty active entries. |
| Width and image | Content-measured between 200 and 340 px, right-aligned. A 28 px image column appears only when the client sends an image. |
| Timeout | Low urgency is dismissed after 3 seconds by default; normal urgency after 5 seconds. Critical notifications are sticky by default. Explicit positive client timeouts are handled separately and clamped to 100 ms through 30 seconds; a toast with no expiry stays until dismissed. |
| Hover | Hovering a toast pauses its deadline; leaving resumes the remaining time. Hover also highlights action buttons. |
| Actions | Action buttons are drawn when the client sends them, with a per-action hit box and hover treatment. |
| Critical | A critical toast carries a 2 px danger-red accent strip on its left edge. Low and normal urgencies have no accent. |
| Replace in place | A repeated state change can update its existing toast instead of stacking another. obar uses this for audio output and input switches, power-profile changes and wallpaper changes. |
| Motion | Toasts slide in from the right over 240 ms and close over 160 ms, matching the card motion table. Only the visible strip is buffered. |

## The Notification Center

Open it by right-clicking the clock, running `obar --menu notifications`, or running `obar --notify history`. The center is a card, not a second notification list: only one card is open at a time. It retains up to thirty history entries in addition to active notifications, with five history rows visible at once.

- **Newest first.** Every active toast and retained history entry is listed newest first. The rest scroll smoothly beyond the five visible rows.

- **Do Not Disturb.** The right-side bell toggles DND. While DND is on the bell becomes a slash and takes the warm amber tone; new toasts are suppressed but still recorded in history. A finished timer alarm still surfaces.

- **Clear all.** The header checkmark dismisses every entry and is disabled when the inbox is empty.

- **Dismiss one and row actions.** Each row has its own quiet close control that removes it without keeping a copy. Clicking an active row invokes its default action when it has one, otherwise dismisses it; clicking a history row restores that toast.

- **Critical rows.** A critical entry keeps its red accent inside the center so urgency is not lost when the toast is gone.

When the center is empty and DND is off it reads `no notifications`; with DND on it reads `do not disturb is on`. Closing the card releases its surface and leaves no timer behind.

## Native state changes

obar uses its own daemon for a few state changes so the bar can confirm an action without a second notification service:

- **Audio output and input.** When the default sink or source switches, the bar posts a 3-second `Audio output` or `Audio input` toast naming the new device. It is event-driven, so external `wpctl`, `pactl` and Bluetooth switches appear too.

- **Power profile.** A successful switch between `power-saver`, `balanced` and `performance` posts a 3-second toast naming the new profile. Failures and no-op clicks post nothing.

- **Wallpaper.** A successful apply from the picker or `obar --wall` posts a 3-second toast with the selected file.

- **Timer.** A finished countdown posts a persistent critical toast naming the timer. It bypasses DND, never auto-expires and stays until dismissed even during Do Not Disturb.

Output and input toasts replace independently. A later matching device switch, profile switch or wallpaper change replaces the active toast while it is still visible instead of stacking another card. These toasts still follow the DND and placement rules and appear in the Notification Center like any other notification.

## Brightness and volume OSD

On `obar`, the on-screen display shows the brightness or volume on the focused output; on `opill` it shows on the pill's selected startup output. It then hides automatically. It is one 240 by 54 logical pixel capsule with a source icon, a 130 by 6 track starting at 44 px, and a percentage readout. Volume can reach 200%. Only one OSD appears at a time.

![Five native 240 by 54 OSD capsules stacked below the top bar: volume 60 percent, brightness 60 percent, muted volume 60 percent, unmuted volume 0 percent and amplified volume 200 percent.](assets/screenshots/osd-states.png)

- **Volume 60%:** Pinned under the bar. Silver track, neutral readout.
- **Brightness 60%:** Sun glyph and the same silver track.
- **Muted volume 60%:** Crossed speaker and muted gray tones.
- **Volume 0%:** Empty track while unmuted.
- **Amplified volume 200%:** Full red track and red readout above 100%.

Five comparison states of the native 240 by 54 OSD capsules at 1:1 scale, border_radius = 14, with dim surfaces. Only one OSD appears at a time; the first capsule sits at its real pinned position under the bar and the four below compare the remaining states.

The normal state uses a monochrome silver track while the icon and percentage stay neutral. Above 100% the track stays full and the track, icon and percentage take the danger red; the readout shows the real amplified value. Muting always takes precedence over amplification and uses muted gray for the icon, track and percentage. A sun marks brightness, a speaker marks volume and a dimmed crossed speaker means the output is muted even if its level is above zero. While hidden, the overlay releases its drawing buffers and stops its timer.

### Where the values come from

| Source | Reading |
| --- | --- |
| Brightness | obar watches `actual_brightness` in `/sys/class/backlight` and shows the requested level from `brightness` when available, so the percentage matches `brightnessctl` even on nonlinear panels. |
| Volume | The shared PipeWire and WirePlumber path: `pactl subscribe` events and `wpctl` or `pactl` values. A decoupled audio level worker answers immediately, so the capsule never waits on slower device reads and no second audio client is added. |

### External monitor brightness

Laptop backlight changes appear automatically. External monitors controlled by `ddcutil` usually bypass the kernel backlight interface. Run `obar --osd brightness 75` to display a level without changing the monitor, or use this shell command in a brightness-up shortcut and change `+ 10` to `- 10` for brightness down. The OSD follows focus and obar never polls the monitor.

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

The running bar answers on `$XDG_RUNTIME_DIR/obar-$WAYLAND_DISPLAY.sock`. Notification-specific examples:

```bash
obar --notify history
obar --notify dismiss-all
obar --notify restore
obar --notify dnd on
obar --notify dnd toggle
```

`obar --notify history` opens the Notification Center, `dismiss-all` closes active toasts, `restore` returns one retained entry to the strip, and `dnd` toggles or reports Do Not Disturb. `obar --menu notifications` opens the same center. The complete command catalogue lives in [Commands: Notifications](https://vyrx-dev.github.io/obar/commands.html#notifications).

# Battery & power

Understand exactly which battery and power controls your machine supports, from UPower monitoring and power profiles to writable sysfs limits, the UPower fallback and graceful degradation.

## Event-driven monitoring

obar subscribes to UPower `PropertiesChanged` on the battery device and re-reads only the values it displays: `Percentage`, `State`, `NativePath` and the charge-threshold properties. There is no polling loop and no timer. A desktop with no battery simply has no reading; nothing wakes up to discover that.

The glyph uses a ten-step array from 0 to 90% plus a dedicated full glyph and a charging array. Only UPower's `Charging` state selects the charging array and sage green; pending charge stays on the normal glyph and foreground. Discharging uses the normal foreground matching the charge step. At or below 10% the danger red wins even while plugged in. Text mode shows `bat 76%`. The bar module and card are described in [Modules: battery](https://vyrx-dev.github.io/obar/modules.html#module-battery).

| UPower state | Bar treatment |
| --- | --- |
| Charging | Charging array glyph, sage green. |
| Pending charge | Normal battery glyph and foreground; pending charge does not activate the charging glyph. |
| Discharging | Normal battery glyph and foreground, matching the charge step. |
| Full | Full charger glyph, normal foreground. |
| Empty | Normal battery glyph; danger red applies at 10% or below. |
| No battery or no UPower | No UPower charge reading. Sysfs threshold detection still checks the default `BAT0` attribute independently; the charge-limit control hides only when neither UPower nor sysfs supports it. |

## The Battery card and available backends

Left-click the battery module to see charge, power mode and, when the hardware supports it, a charge limit. Writable hardware offers 60%, 80% and 100% segments; UPower may instead offer a hardware limit and 100%, or neutral `limit` and `full` labels. Selected segments use a quiet neutral silver surface with no bottom rail.

![Native Battery menu card showing on battery at 78 percent, Balanced power mode and an 80 percent charge limit.](assets/screenshots/menu-battery.png)

- **Charge:** Shows the current battery level.
- **Power mode:** Choose an available power profile.
- **Charge limit:** Set a cap on supported hardware.

Native Battery menu at 1:1 scale, border_radius = 14, with dim surfaces.

What the card offers depends on the available backend:

| Available backend | Control shown |
| --- | --- |
| Writable sysfs threshold | 60%, 80%, 100% |
| UPower with a known hardware limit | Hardware limit and 100% |
| UPower with an unknown hardware limit | `limit` and `full` |
| Readable threshold without a writable backend | Read-only status where available |
| Unsupported hardware | No adjustable charge-limit control |

## Power profiles

Profiles come from `power-profiles-daemon`; only profiles available on your machine are shown. Select the leaf for power saver, scales for balanced or gauge for performance. An unexpected profile appears as a labelled row. Verify the daemon with `powerprofilesctl get` and `powerprofilesctl list`.

```bash
powerprofilesctl get
powerprofilesctl list
```

obar does not store the profile in `config.toml`; it asks the daemon each time the card opens. A successful switch posts a 3-second replacement toast naming the new profile; failures and no-op clicks post nothing. Without the daemon the profile section is absent and the rest of the card still works.

## Charge threshold

A charge limit is a hardware or firmware feature that stops charging at a chosen percentage. obar exposes it only when it can actually change it: a writable sysfs attribute is preferred, with UPower as the fallback. obar accepts limits only between 20% and 100% and never writes a threshold from a background loop; writes happen only while the card is open or an action runs.

### Writable sysfs presets

Many laptops expose `/sys/class/power_supply/BAT*/charge_control_end_threshold`. When that file exists and your user can write to it, obar offers three segments:

| Segment | Label | Use |
| --- | --- | --- |
| `60%` | max lifespan | Predominantly plugged in for desk or AC use. |
| `80%` | balanced | Daily compromise between capacity and longevity. |
| `100%` | full charge | Disables the limit for travel or a full day away. |

After a segment is chosen, obar re-reads the attribute and shows the hardware value. If the hardware returns a custom cap such as `75%`, the heading shows `75%` and no preset segment is active. Detection stats the file, reads a single integer read-only and tests writability with `access(2)`; the attribute is written only when a segment is chosen.

### UPower fallback

When no writable sysfs attribute is available, obar falls back to UPower 1.90.5 or later, which exposes the charge-threshold properties and method:

```plain
ChargeThresholdSupported   -> bool
ChargeThresholdEnabled     -> bool
ChargeEndThreshold         -> uint32
EnableChargeThreshold(bool) -> method
```

When `ChargeThresholdSupported` is true, obar calls `EnableChargeThreshold(false)` for a full charge and `EnableChargeThreshold(true)` to enable the limit. The call goes over the system bus and is subject to the active-session PolicyKit policy. If UPower reports a positive end threshold such as 80, the card shows the hardware limit and 100% segments; when no percentage is reported it uses `limit` and `full` with an `on` or `off` heading. Every variant toggles the same boolean, so the labels never promise a percentage the hardware did not report.

### Granting write access with udev

On a stock system the threshold file is usually owned by `root` with mode `0644`. If the attribute exists but your user cannot write to it, grant the `wheel` group write access with a udev rule. Replace `wheel` with whichever group your user belongs to. This keeps the sysfs path usable when UPower's boolean method is absent or older than 1.90.5.

**Add the udev permission rule**

```udev
# Allow the wheel group to write the battery charge limit.
SUBSYSTEM=="power_supply", KERNEL=="BAT*", ACTION=="add|change", \
  ATTR{charge_control_end_threshold}=="*", \
  RUN+="/bin/chgrp wheel /sys/class/power_supply/%k/charge_control_end_threshold", \
  RUN+="/bin/chmod g+w /sys/class/power_supply/%k/charge_control_end_threshold"
```

Reload the rules and trigger an add event for the battery. A bare `udevadm trigger` sends `change` events, which an add-only rule would miss; the explicit action below also works with the `add|change` matcher above.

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

The udev permission rule alone changes file permissions only. It does not set a fixed boot charge limit; the limit value is applied by obar when you select a segment.

### Boot persistence

Most embedded controllers retain the selected limit across a normal reboot. If firmware resets the value after full power loss and you want a fixed cap at every boot, add a separate rule that writes the attribute on `ACTION=="add"`. Leave it out to keep the last chosen value. The permission rule above does not set a fixed boot charge limit by itself.

**Optional fixed boot charge limit**

```udev
# Re-apply 80% at every boot. Remove if you prefer the last chosen value.
SUBSYSTEM=="power_supply", KERNEL=="BAT*", ACTION=="add", \
  ATTR{charge_control_end_threshold}=="*", \
  ATTR{charge_control_end_threshold}="80"
```

This rule overrides whatever the firmware or embedded controller stored. Keep it separate and clearly commented, or skip it and let the firmware retain the last limit.

### Graceful degradation

| Situation | What the card shows |
| --- | --- |
| Desktop, no battery | No charge row. Power modes still appear if the daemon is present. The charge limit is hidden unless a threshold attribute or UPower support is present. |
| Laptop without threshold support | The charge-limit section is hidden; profiles and the meter remain. |
| Readable but not writable sysfs, no UPower method | Heading-only status with the current threshold and a quiet `read-only` suffix; no buttons. |
| UPower-only control | Segments for the reported hardware limit and 100%, or `limit` and `full` with an `on` or `off` heading. The method is called with a boolean. |
| PolicyKit denies the change | One critical row: `charge limit needs permission`. |
| No UPower at all | The battery module has no UPower charge reading; sysfs threshold detection still works independently when the `BAT0` attribute exists, and the rest of the bar is unchanged. |

**Limits stay bounded.** obar accepts charge limits only between 20% and 100%. It never writes a threshold from a background loop, and a failed action leaves the last known state untouched.

## Verifying on your machine

```bash
upower --version
upower -d | grep -E 'percentage|state|native-path|charge'

cat /sys/class/power_supply/BAT0/charge_control_end_threshold
ls -l /sys/class/power_supply/BAT0/charge_control_end_threshold

busctl introspect org.freedesktop.UPower \
  /org/freedesktop/UPower/devices/battery_BAT0 \
  org.freedesktop.UPower.Device | grep -i charge
```

If `upower --version` is below 1.90.5, expect the sysfs path or a read-only status. If the file exists but `ls -l` shows no group write permission, apply the udev rule and trigger the device again.

# Troubleshooting

Start with the symptom that matches, run the diagnostic command and apply the concrete fix. If the bar is missing entirely, first confirm the binary and session and check that another bar is not already occupying the edge.

## The bar or a module is missing

Confirm the binary and session environment, then check that the module is enabled in the [layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor) or listed in `modules.left`, `modules.center` or `modules.right` in `config.toml`. Stop any other bar such as Waybar; obar does not share a reserved strip with it. If the bar is not visible at all, inspect your compositor's layer list for a surface named `obar`.

```bash
obar -version
echo "$WAYLAND_DISPLAY"
echo "$DBUS_SESSION_BUS_ADDRESS"
niri msg layers
```

A hidden module can still open its card over IPC, and closing that card releases any backend used only by the card. `workspaces`, `recording` and `tray` do not open standalone cards; `tray` opens a per-item menu instead, while modules such as `disk` open their own card with `obar --menu disk`. If a card is missing content, check that the module is enabled in config and that its backend or configured paths are available.

## Boxes instead of glyphs, or text looks wrong

Application body text uses Inter; module glyphs use CaskaydiaCove Nerd Font. A missing font does not crash the bar, but missing Nerd Font codepoints fall back to a text label or a blank. Check both families and weights with fontconfig. The documentation website uses the installed system sans and mono stack and does not download fonts.

```bash
fc-match "Inter"
fc-match "CaskaydiaCove Nerd Font"
fc-list | grep -i "CaskaydiaCove Nerd Font" | head
fc-list | grep -i "Inter" | head
```

Both `fc-match` commands should name the requested family, not a generic fallback such as DejaVu Sans. Inter needs weights 400 and 600 because module values request semibold. On Nix, the flake provides `inter` and `nerd-fonts.caskaydia-cove`. On another distribution install those packages and run `fc-cache -f`. If only a few glyphs are boxes, the font is present but lacks a codepoint; obar logs the missing codepoint once and falls back. Middle-clicking a text-capable module switches it to a label as an immediate workaround.

## Workspaces are missing

The workspace module reads Niri's JSON event stream from `$NIRI_SOCKET`. If the variable is unset, or you run Hyprland, Sway, River, dwl or another compositor, the row is simply absent and the rest of the bar is unchanged.

```bash
echo "$NIRI_SOCKET"
ls -l "$NIRI_SOCKET"
niri msg workspaces
```

If `$NIRI_SOCKET` is empty, obar probably started outside the Niri environment. Start it from `spawn-at-startup` inside the Niri config, or export the variable before launching. Multi-compositor workspace support is not implemented yet.

## Notifications do not appear

obar owns `org.freedesktop.Notifications`. If another daemon already owns the name, obar waits without queueing rather than stealing the name or duplicating notifications. Check who owns the name and stop the other daemon.

```bash
busctl --user status org.freedesktop.Notifications
busctl --user list | grep -F org.freedesktop.Notifications
systemctl --user status dunst.service 2>/dev/null
systemctl --user status mako.service 2>/dev/null
```

Stop the other daemon and restart obar, or remove it from session autostart, then test with a generic client:

```bash
notify-send "obar" "notification path is working"
obar --notify history
```

If notifications arrive but stay hidden, check Do Not Disturb in the Notification Center bell or run `obar --notify dnd`. The companion pill does not own the notification name; run `obar` for notifications.

## Blur halo, blurry menus, or a frosted full screen

This is almost always a layer rule that is too broad, or compositor-level opacity. Blur only `obar`, `obar-menu`, `obar-osd` and `obar-notify`. A pattern such as `^obar` also matches `obar-menu-catcher`, the invisible full-screen click catcher, and `obar-drag-preview`, the drag ghost.

```bash
niri msg layers
grep -n "layer-rule\|namespace\|blur\|xray" ~/.config/niri/config.kdl
```

Compare your rule with the exact KDL in [Blur & transparency: Niri](https://vyrx-dev.github.io/obar/blur.html#niri) and anchor each namespace with `$`. Remove any compositor `opacity` rule on the bar; it fades text, icons and borders, ignores obar's per-shape regions and can reintroduce a corner halo. Use the dim surface setting or double-click toggle instead. In opaque mode obar submits an empty blur region, so a halo that remains while opaque means a catch-all rule is blurring the layer. See the full [Blur & transparency](https://vyrx-dev.github.io/obar/blur.html) guide.

## Charge limit shows two choices, or says permission denied

There are two different controls and they look different on purpose. A two-choice control means the UPower path is active: `EnableChargeThreshold(bool)` is an on or off switch and the hardware owns the cap. The actual hardware limit is hardware-dependent; a known reported limit such as 80% is shown alongside 100%, and an unreported limit uses the neutral `limit` and `full` labels. It is not always 80% and 100%. To get the three sysfs presets (60% max lifespan, 80% balanced, 100% full charge), your user needs write access to the sysfs attribute.

```bash
upower --version
cat /sys/class/power_supply/BAT0/charge_control_end_threshold
ls -l /sys/class/power_supply/BAT0/charge_control_end_threshold
test -w /sys/class/power_supply/BAT0/charge_control_end_threshold && echo writable
```

If the file is not writable, apply the udev rule in [Battery & power: udev permissions](https://vyrx-dev.github.io/obar/battery-power.html#udev) and trigger the device again. If the file does not exist, the laptop does not expose a software threshold and UPower's method is the only available control, or none at all. A `charge limit needs permission` row means the UPower call reached PolicyKit and was denied, or the sysfs write failed with a permission error; check that you are in the active local session, that a polkit agent is running and that your user is in the owning group. Below UPower 1.90.5 the boolean method is unavailable and sysfs is the only path. See [graceful degradation](https://vyrx-dev.github.io/obar/battery-power.html#degradation) for the full table and [charge threshold](https://vyrx-dev.github.io/obar/battery-power.html#threshold) for both backends.

## GitHub module is empty or rate-limited

The module appears only when `gh` is installed, authenticated and able to read notifications. It is hidden, not shown as zero, when the CLI is missing or `gh auth status` fails.

```bash
command -v gh
gh auth status
gh auth refresh -h github.com -s notifications
gh api rate_limit
```

The notifications endpoint needs the `notifications` scope. Re-authenticate with it if `gh auth status` lists a token without that scope, and check that the bar did not start with `-github=false`. A zero count dims the module but keeps it visible, which is normal. When GitHub returns a rate-limit response obar backs off instead of retrying in a tight loop; wait for the reset shown by `gh api rate_limit` and reopen the card. obar runs one `gh api` command at a time and never reads, passes or logs the token. In the card, mark-all-read sends a PUT request and per-thread mark-read sends PATCH; clearing the work or social feed operates locally until new events arrive.

## AI usage module is hidden

The module is a read-only client for `ai-usagebar usage --json`. If the binary is not on the `PATH` of the bar's process, the module shows `ai --` or is hidden and the card says the CLI is unavailable. obar itself reads no credentials.

```bash
command -v ai-usagebar
ai-usagebar usage --json | head -c 400
```

If the command works in your shell but not in the bar, the autostart environment is the problem. A compositor launched from a display manager may not see a user-local `~/.local/bin`; use an absolute path or extend `PATH` in the session. The CLI owns provider credentials and network access. Its 60-second cache and 300-second vendor poll floor set the refresh guardrails, so opening the card and pressing refresh cannot force a faster upstream read.

## Tray icons are missing or passive

obar is a StatusNotifierItem host and watcher. If no watcher exists it acquires the name and acts as host; if another watcher exists it registers with that one and acts only as host. With neither role working, no icons appear and the rest of the bar is unchanged.

```bash
busctl --user list | grep -F StatusNotifierWatcher
busctl --user list | grep -F StatusNotifierItem
niri msg layers
```

Passive tray items are hidden by default; restart obar with `-tray-show-passive` to show them. If two watchers fight over the name, stop the other one; obar does not try to take a name that is already owned. A tray item that supplies only an SVG is rasterised in-process, so missing `rsvg-convert` is not the cause; a missing image still draws a dim placeholder rather than disappearing.

## Output selection and opill limits

`obar` draws one bar on every connected output and its cards open on the output you click. `opill` selects one output on startup: set `island.output` in `opill/config.toml` to a connector name such as `eDP-1`, or pass `-output` for one run. An empty value picks the focused or primary output once at startup. `opill` does not continuously follow focus, and it exits cleanly if that selected output disappears; it does not automatically recover onto another output. Wallpaper changes still apply across all outputs. Restart `opill` after editing its config; it does not hot-reload. The compact pill opens the media panel on left-click and the wallpaper carousel on middle-click; right-click has no enabled Quick Settings panel yet. The pill does not own `org.freedesktop.Notifications`. If `exclusive_zone = true` leaves too much space above windows, set it to `false`; windows can then extend beneath the floating pill.

## Reset the configuration

Delete the config file and restart the bar. At startup obar creates a fresh commented `config.toml` with the default module columns and supported settings. A running bar keeps its live state when the file is deleted until it restarts.

```bash
cfg="${XDG_CONFIG_HOME:-$HOME/.config}/obar"
rm "$cfg/config.toml"
pkill -x obar
obar &
```

If a legacy `$cfg/layout.json` is still present, removing only `config.toml` re-imports that legacy file into the new `config.toml` on the next start, while keeping the legacy file intact. For factory defaults remove or move both files. To reset without restarting, save an empty `config.toml` or remove specific tables and keys: external edits reload automatically and defaults apply to the live bar. The next save fills absent defaults back into the file, so back it up first to keep changes.

If an external edit does not apply, check the TOML and the log line starting `obar: settings reload:`. Malformed TOML or an invalid known setting such as `border_radius = 20` is rejected and the previous live state is kept until the file is corrected; there is no `--reload` or `--quit` command. A `-position` flag also keeps overriding `bar.position` on screen for that session. The companion pill has its own file: delete `${XDG_CONFIG_HOME:-$HOME/.config}/opill/config.toml` and restart `opill` to restore its defaults.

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

# Extending obar

Modules are compiled into obar. Add a Go renderer, register the module, wire the bar, route input and cards, then rebuild. A `weather` module appears below only as a hypothetical illustration.

If you want to rearrange existing modules, use the layout editor or edit `config.toml`; you do not need to touch Go. If you want a new data source, visual state or card, the path below is the supported one. The scoped guide in `agents/skills/adding-modules/SKILL.md` is the canonical checklist; every `weather` example here is illustrative and never appears in the shipped module or command reference.

## Why there is no plugin API

A scripting host would add a parser, a sandbox, a language runtime and a second failure surface to a process that is supposed to idle quietly. It would also make it easy to add a per-module polling loop that quietly wakes the bar every second. obar's modules share one event loop, one render pass and one set of lifecycle rules. Compiling a module makes those rules explicit.

If you are packaging obar for a distribution, this also means your module set is auditable at build time: no user-supplied code is loaded at runtime.

## Anatomy of a module

A module is wired through four packages, plus an optional backend package for its data source:

| Layer | File | Responsibility |
| --- | --- | --- |
| Renderer | `internal/modules/<name>.go` | Draw the glyph or text and return the ink bounds. One file per module. |
| Schema | `internal/settings/settings.go` | Register the ID, default section, default order and optional text-mode support. |
| Layout | `internal/bar/bar.go` | Enum, draw placement, per-frame snapshot, hit box and visibility. |
| Input and cards | `cmd/obar/` | Click routing, text toggle, card catalogue and dispatch, lifecycle demand and teardown. |
| Backend | `internal/<backend>/` | D-Bus, inotify, `poll(2)` or CLI client that produces a snapshot. Optional. |

## 1. Write the renderer

Follow the shared right-aligned contract: accept the canvas, face set, output scale, the next module's left edge in physical canvas pixels, the module data and its icon or text mode, then return the left and right edges of the drawn ink in those same physical pixels. Return `(0, 0)` when hidden so the section closes the gap cleanly.

Use the helpers in `internal/modules/text.go`: `drawRightAlignedModule` for text, and `drawRightAlignedIconModule` or `drawRightAlignedIconModuleColours` for a 13 px glyph, 4 px gap and 12 px value. `hasModuleIcon` checks coverage, logs once per missing codepoint and falls back to text.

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

Measure gaps from ink using `theme.ModuleTextGap` (14 px), never a fixed box. If the module supports middle-click text mode, accept `modules.Mode` and honor `ModeText`. If it draws an icon, use the existing 13 px icon face so the optical size matches the rest of the chain. Never hardcode colours, radii, paddings or durations; tokens come from `internal/theme`.

## 2. Register the schema

Add the lowercase ID in three places in `internal/settings/settings.go`: `ModuleIDs` in the order the default right chain draws, `DefaultModules()` for its default layout, and `defaultSection(id)` for a file that names no valid section. Add the ID to `TextModuleIDs` in canonical bar order when it supports icon and text modes.

```go
var ModuleIDs = [...]string{
    "workspaces", "media", "recording", "tray", "updates",
    "cpu", "memory", "disk", "ai", "github",
    "bluetooth", "wifi", "volume", "battery", "clock",
    "weather", // hypothetical; appended, older files migrate on load
}

// If weather has a text mode, keep this list in bar order.
var TextModuleIDs = [...]string{
    "cpu", "memory", "disk", "ai", "github",
    "wifi", "volume", "battery", "bluetooth", "updates", "weather",
}
```

`normalizeModules` then migrates every existing `config.toml` automatically: legacy `nix` becomes `updates`, unknown IDs are dropped, the first duplicate wins, and each section is renumbered stably while existing user ordering is preserved. An ID omitted from `modules.left`, `modules.center` and `modules.right` is disabled in its default section; a hidden module in another section is remembered as `section:id` in `modules.hidden`. Legacy `layout.json` files import through the same normalization when `config.toml` does not exist yet.

Do not add a new config file or an unnecessary table or key. If a value can be derived from the backend, derive it. If it must persist, add it to the one `config.toml` schema under `internal/settings` and update `SaveViewState` or a focused save function. Machine-specific overrides belong in CLI flags.

## 3. Wire the bar

In `internal/bar/bar.go`, add the enum constant to `ModuleID` in the same order as `settings.ModuleIDs`, before `NumModules`. `ModuleID.String()` already returns `settings.ModuleIDs[id]` and `moduleID(name)` resolves through the same settings list, so do not maintain a separate string catalogue in `internal/bar/bar.go`.

Add the backend client or getter closure to `bar.Clients` and `Bar`. Sample the module once per frame in `Bar.snapshot(scale, enabled)` into `moduleSnapshot`, so measurement and drawing see identical state. Then draw it in `moduleDraw.drawAtNextLeft`, or special-case the left, center and right section functions only for non-standard placement such as workspaces, media, tray or clock.

Every frame updates a hit box per module in `Bar.boxes[id]`, an `atomic.Int64` packed by `packBox` and unpacked by `unpackBox`. That keeps a click on the module from also starting an empty-bar drag. Expose a hit helper such as `WeatherContains(x, y int32) bool`; `Bar.DragAllowed` already iterates every module box plus the module strip and `TrayContains`, so do not re-implement that check in the input handler.

```go
func (b *Bar) WeatherContains(x, y int32) bool {
    return containsBox(b.box(ModuleWeather).Load(), x, y, b.scale)
}
```

## 4. Route input and cards

In `cmd/obar/`:

- Add the target to `clickTarget` in `text_toggle.go` and resolve it from the hit helper.

- If middle-click toggles icon and text, add a case to `textToggleTarget(target, button)`. Only `wl.BtnMiddle` may trigger text mode; never hijack empty-background middle-click, which belongs to the wallpaper picker.

- Wire pointer press and wheel handlers in `main.go`.

- If the module opens a card, anchor it with `moduleCardAnchor` or `cardAnchor`. Cards follow their layout section; the tray anchors to the clicked icon, the layout editor and wallpaper carousel are centred, and the Notification Center anchors to the clock's layout section.

- Register the card pointer in `destroyBarMenus` so output removal and teardown release it.

- Add an enum constant to `cardAction` in `cmd/obar/commands.go` and add one `cardCommand` entry to `cardCommands` with its action, canonical name, optional aliases and description. `cardActionForName` and `lookupCard` already resolve through this catalogue; do not add a separate action-to-name switch.

- Add the matching dispatch branch to the `switch action` inside `openMenuByName` in `cmd/obar/main.go` so `obar --menu weather` opens the card.

- Wire lifecycle demand: an open card must be recorded by `cardDemand()` in `cmd/obar/main.go` and reach `moduleDemand.wants` and `moduleLifecycle.plan` in `cmd/obar/lifecycle.go`, so a hidden module still has backend demand while its card is open and releases it when closed. Add any periodic sampling to `systemSamplingFor` rather than creating a new loop.

```go
const (
    cardAI cardAction = iota
    cardBattery
    // ...
    cardWeather
)

var cardCommands = []cardCommand{
    // ...
    {action: cardWeather, name: "weather", description: "short forecast"},
}

// openMenuByName in main.go dispatches the resolved enum.
switch action {
case cardWeather:
    openWeatherMenu(b)
}
```

Only one card is open at a time. Closing must release card-scoped resources: a BlueZ agent, a NetworkManager scan session, a decoded cover image or a wallpaper preview set. A card that holds a timer or a buffer while closed violates the idle contract.

## 5. Respect the event contract

| Rule | How |
| --- | --- |
| No per-module polling | Use D-Bus signals, inotify, `poll(2)` or compositor events. If sampling is unavoidable, ride the shared two-second tick in `internal/system` as CPU, memory, disk and recording do. |
| Skip unchanged repaints | Compare the display state before calling `invalidateAll()`. An idle tick that changes nothing must produce zero Wayland commits. |
| Fail quietly | Hide the module or draw a placeholder (`--`, `?`) and log once with `sync.Once` or `sync.Map`. Never crash the bar for a missing daemon. |
| Bound subprocesses | Always use `exec.CommandContext` with a timeout or deadline. Validate external URLs; pass absolute paths to image tools; cap concurrency and cache sizes. |
| No new config format | Persist only in `config.toml` through `internal/settings`. Machine-specific overrides belong in CLI flags. |
| Demand-driven lifecycle | Backend demand comes from enabled modules and open cards. A hidden module releases optional backends unless another visible consumer or open card still needs them; shared audio demand stays alive for the volume OSD. |

## 6. Test it

- Update `internal/settings/settings_test.go` and `internal/bar/layout_test.go` whenever `ModuleIDs` or `TextModuleIDs` changes.

- Unit-test the renderer on an in-memory `[]byte` buffer. Assert returned ink bounds and the hidden `(0, 0)` case at scale 1 and 2.

- For D-Bus backends, start a private `dbus-daemon` and set `DBUS_SESSION_BUS_ADDRESS`. Never touch the real session or system bus.

- For CLI backends, write an executable fake into `t.TempDir()`, prepend it to `PATH` and feed golden JSON. Never run the real `gh` or stop a live recorder process.

- Use `testutil.ShortTempDir(t)` for Unix sockets because `sun_path` is capped at 108 bytes.

- Run under `-race`, stop every goroutine and timer in `t.Cleanup`, and run `scripts/measure-idle.sh` if the change adds rendering, ticks, buffers, surfaces or background work.

## Short checklist

1. **Renderer:** one file, shared right-aligned helpers, `(0, 0)` when hidden, optional text mode.

2. **Schema:** `ModuleIDs`, `DefaultModules`, `defaultSection`, optional `TextModuleIDs`.

3. **Bar:** enum in the same order as `settings.ModuleIDs`, no separate string list because `ModuleID.String()` reads settings, snapshot once per frame, draw, hit box and `Contains` helper.

4. **Input and catalogue:** `clickTarget`, `textToggleTarget`, pointer and wheel routing, `cardAction` enum plus `cardCommands` entry and `openMenuByName` dispatch branch.

5. **Card and lifecycle:** anchor, `destroyBarMenus`, card demand in `cardDemand` and `moduleLifecycle.plan`, scoped resource release.

6. **Proof:** race tests, settings and layout tests, and an idle benchmark if anything new can wake up.

The verification gates, engineering invariants and testing rules live in [Contributing](https://vyrx-dev.github.io/obar/contributing.html).

# Contributing

Help keep obar small, calm and truthful. Report bugs, improve the documentation, test fixes, or write code that respects the same demand-driven lifecycle.

## Ways to contribute

You do not need to write Go to make a difference. A clear bug report, a small documentation fix, a reproduction on your compositor or a check that a card still respects the idle contract all help. If you want to add a module, read the dedicated [Extending obar](https://vyrx-dev.github.io/obar/extending.html) walkthrough.

- Report a bug with the compositor, version, affected module and whether it survives an opaque and dim toggle. See [Reporting an issue](https://vyrx-dev.github.io/obar/troubleshooting.html#report).

- Improve this documentation or the wiki so the next reader has an easier time.

- Review a pull request for hidden timers, unbounded work, theme drift or missing cleanup.

- Fix a bug or add a compiled-in module with hermetic tests and a measured idle check.

## Improve the documentation

The website is plain semantic HTML5, one stylesheet and one small vanilla script under `website/`. There is no framework, build step or third-party request. Update the canonical page you are changing, keep configuration examples aligned with the real defaults in `internal/settings` and `internal/island/config.go`, then regenerate the Markdown export and run the website checks.

```bash
python3 website/tools/export_docs.py
python3 website/tools/export_docs.py --check
python3 website/tools/check.py
node --check website/assets/site.js
git diff --check
```

Keep verified native captures and their manifest intact, keep prose free of em-dashes, and avoid adding unsolicited prompts or automatic media playback. See `website/README.md` and `agents/skills/website-and-docs/SKILL.md` for the maintenance rules.

## When work happens

A visible module or open card creates backend demand on one shared backend. Only changed snapshots repaint; an unchanged snapshot skips the repaint, and a closed card holds zero timers and buffers.

Demand-driven module lifecycle. The volume OSD shares the audio backend, so hiding the volume module keeps audio demand alive for the OSD.

Backend demand comes from both visible layout modules and open cards. A closed menu releases its card-scoped backend, and an unchanged snapshot skips the Wayland commit entirely. The shared audio backend keeps answering the volume OSD even when the volume module is hidden, because the OSD is still a visible consumer.

## Package map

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
| `internal/mpris/`, `internal/artwork/`, `internal/github/`, `internal/aiusage/` | Player discovery and metadata, shared local/data/secure-HTTPS cover decoding with WebP and bounded caches, `gh api` client with ETag and backoff, `ai-usagebar` client. |
| `internal/tray/`, `internal/wallpaper/`, `internal/svgicon/` | StatusNotifierItem watcher and host, wallpaper scan and `swaybg` manager, shared SVG rasteriser. |
| `scripts/measure-idle.sh` and `scripts/render-website.sh` | Idle resource measurement and deterministic website capture generation. |

The compiled-in module walkthrough now lives on its own page: [Extending obar](https://vyrx-dev.github.io/obar/extending.html#why). Old section anchors from this page resolve to the matching sections there:

- [Anatomy of a module](https://vyrx-dev.github.io/obar/extending.html#anatomy)

- [1. Renderer](https://vyrx-dev.github.io/obar/extending.html#renderer)

- [2. Schema](https://vyrx-dev.github.io/obar/extending.html#schema)

- [3. Bar wiring](https://vyrx-dev.github.io/obar/extending.html#bar)

- [4. Input and cards](https://vyrx-dev.github.io/obar/extending.html#input)

- [5. Event contract](https://vyrx-dev.github.io/obar/extending.html#backend)

- [6. Tests](https://vyrx-dev.github.io/obar/extending.html#tests)

- [Short checklist](https://vyrx-dev.github.io/obar/extending.html#checklist)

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

For a regular installation use [Installation](https://vyrx-dev.github.io/obar/installation.html). To work on obar, clone the repository and use the Go toolchain or enter `nix develop` from the checkout on x86-64 Linux.

```bash
git clone https://github.com/vyrx-dev/obar
cd obar
CGO_ENABLED=1 go build -o obar ./cmd/obar
CGO_ENABLED=1 go build -o opill ./cmd/opill
./obar --version
./opill --version
```

## Development guides

See `AGENTS.md` for repository rules and the scoped guides under `agents/skills/`: `adding-modules`, `ui-cards-theme`, `wayland-rendering-blur`, `testing-and-performance` and `website-and-docs`.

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

When a change touches rendering, ticks, buffers, surfaces or background goroutines, also measure idle behavior with obar stopped on a quiet machine and isolated config and cache directories:

```bash
tmp=$(mktemp -d)
go build -o "$tmp/obar" ./cmd/obar
XDG_CONFIG_HOME="$tmp/cfg" XDG_CACHE_HOME="$tmp/cache" \
  env -C "$tmp" "$PWD/scripts/measure-idle.sh"
```

The script waits for startup to settle, then measures a sixty-second idle window: first-frame latency, PSS and RSS, process-wide CPU ticks and percent, context switches, thread count and binary size. It launches `./obar`. It refuses to run if another `obar` is live. Idle ticks must not repaint when displayed state is unchanged, including disabled system modules; opening and closing a card ten times must leave RSS flat after the one-time buffer floor with no leaked descriptors or lingering layer surfaces; a hidden OSD and an empty notification strip must hold zero buffers and zero timers.

## Measured resource evidence

These numbers come from separate measured runs on a quiet host with isolated read-only XDG config and cache directories. `scripts/measure-idle.sh` explicitly launches `./obar`; the companion `opill` measurements below were recorded separately with an `opill` binary and the stated `recording_indicator` setting. Treat rows as context for one revision and workload, not as a controlled head-to-head benchmark; do not combine rows from unrelated runs.

| Recorded run | Condition | Idle PSS | CPU | Notes |
| --- | --- | --- | --- | --- |
| `v0.1.0-rc` | `obar` warm idle 60 s | 24.16 MiB | 0.38% | 23 ticks, 21 threads, 17.24 MB binary (12 MB stripped); earlier historical row |
| `v0.1.0` final RC | `obar` warm idle 60 s, shared IPC and wallpaper restore | 24.06 MiB | not recorded | 12 MB stripped |
| `v0.1.0` final RC | `opill` warm idle 60 s, IPC and wallpaper restore | 15.66 MiB | 0.25% | 15 ticks, 4.9 MB stripped |
| `231b8e9` Phase 0 | `opill` warm idle 60 s, `recording_indicator = true` | 12.38 MiB | 0.27% | 16 ticks, 12 threads |
| `231b8e9` Phase 0 | `opill` warm idle 60 s, `recording_indicator = false` | 12.03 MiB | 0.00% | 0 ticks, 12 threads |
| Media phases 2–4 | `opill` warm idle, `recording_indicator = false` (media-enabled) | 12.61–12.83 MiB | 0.00%–0.07% | 12 threads, 52 kB shmem |

The media-enabled Phases 2–4 runs measured `opill` with `recording_indicator = false`; `opill` ships with `recording_indicator = true` by default, so the earlier 12.03 MiB disabled result is not the shipped default. The target is under 25 MiB idle PSS for `obar`.

## Testing rules

- **No host side effects.** Tests never talk to the real session or system bus, the real `gh`, the real `ai-usagebar`, a real screen recorder, or apply wallpapers through `swaybg`.

- **Private D-Bus.** The `internal/mpris`, `internal/bluetooth`, `internal/tray` and `internal/notify` packages spin up an isolated `dbus-daemon` per test and set `DBUS_SESSION_BUS_ADDRESS`. Reuse that pattern.

- **Fake CLI shims.** For `internal/github`, `internal/aiusage` and `internal/wallpaper`, write an executable script into `t.TempDir()`, prepend it to `PATH` and feed golden JSON or image fixtures.

- **Short socket paths.** Linux `sun_path` is capped at 108 bytes. Use `testutil.ShortTempDir(t)` from `internal/testutil` for IPC, `$NIRI_SOCKET` and private D-Bus sockets.

- **Deterministic rendering.** Test the canvas, `wl.RoundedBlurRects`, OSD, notifications and menu directly on in-memory `[]byte` buffers. Assert both opaque and dimmed regions at scale 1 and 2.

- **Race safety.** Tests run under `-race`. Guard shared fake state with atomics or a mutex and stop every timer and goroutine in `t.Cleanup`.

For live visual checks use the live session only. Never launch a nested compositor or a second Niri instance, do not overwrite the running binary or the user's `config.toml`, and use a temporary `XDG_CONFIG_HOME`. Capture crops into `/tmp`, not the repository, and restore the original bar process in a trap if you stopped it.

## Licensing and attribution

obar is MIT licensed. The root `LICENSE` carries obar's own notice: `Copyright (c) 2026 vyrx-dev`.

- Adapted third-party code keeps its own verbatim license under `LICENSES/` and is indexed in `NOTICE`. Never fold an upstream notice into the root `LICENSE`.

- The low-level Wayland plumbing (`internal/wl`) and canvas and FreeType plumbing (`internal/render`) are adapted from **wlbar** v1.5.1, MIT, Copyright (c) 2026 Daniel Vigh: `LICENSES/wlbar-MIT.txt`.

- The generated layer-shell binding retains the `wlr-layer-shell-unstable-v1` permission notice: `LICENSES/wlr-layer-shell-unstable-v1.txt`.

- The generated background-effect binding retains the `ext-background-effect-v1` MIT notice: `LICENSES/ext-background-effect-v1-MIT.txt`.

- `internal/theme/antigravity_mark.svg` is the official Antigravity IDE flat mark, Copyright Google LLC. It identifies that provider only and is explicitly excluded from obar's MIT license.

- The documentation website ships no bundled fonts; it uses the installed system sans and mono stacks.

- Third-party Go modules are listed in `go.mod` and their own licenses apply to their packages.

- Never copy GPL-3.0 code into the repository. GPL-3.0 projects may be read as architectural references only.

If a change adds a runtime tool or Go module, update `DEPENDENCIES.md` as well. If it adapts code, add the license text and a `NOTICE` entry in the same change.

## Pull request workflow

1. **Work on a feature or fix branch.** Keep the change focused and use plain imperative commit messages without generated-by or co-author trailers.

2. **Update the record.** Keep `DEPENDENCIES.md` current, add or update tests next to the code, and update the README or documentation when user-visible behavior changes.

3. **Run the gates.** Run formatting, vet, build, race tests and lint, plus the website checks for documentation edits, and measure idle if the change can wake the process.

4. **Open a pull request.** Describe the user-visible behavior and the invariant it respects, and link the issue if there is one. Reviewers look for hidden timers, unbounded work and theme drift before style.

Documentation corrections, hermetic tests for existing backends, missing-glyph fallbacks and small card accessibility fixes are welcome. New modules are welcome too after reading the [Extending obar](https://vyrx-dev.github.io/obar/extending.html) walkthrough; the four-package wiring is the review surface.
