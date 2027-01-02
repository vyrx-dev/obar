# A Wayland bar for minimalists.

**obar** is a standalone Wayland status bar written in Go. It draws directly to Wayland with FreeType, without GTK, Qt or a web runtime.

**Early alpha · 0.1.2** Configuration, commands and IPC may change. There’s no guarantee of backward compatibility before 1.0. [See testing status](https://vyrx-dev.github.io/obar/index.html#planned).

[Explore modules](https://vyrx-dev.github.io/obar/modules.html#anatomy)

[Watch the obar walkthrough](https://vyrx-dev.github.io/obar/assets/obar.mp4)

One native Wayland binary with a [built-in layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor), live system readings and AI usage cards. Save new folder paths in `config.toml` to update the open Disk card. Right-click the clock to revisit notifications.

## What stays running?

Hide CPU, memory and disk, then close their menus. obar stops those checks until you need them again. The volume indicator still works when you hide the speaker icon.

In separate idle tests, obar used **24.06 MiB** of proportional memory with the full bar on Niri, and under **20 MiB** on headless Sway with the minimal default layout. Memory use varies with your display, settings and workload.

[See the measurements](https://vyrx-dev.github.io/obar/contributing.html#benchmarks)

## Alpha testing

Niri and Sway have been tested hands-on on real desktops. All other compositors are untested on real desktops. Checks mark hands-on desktop tests with the current source.

### Compositors

- [x] Niri

- [x] Sway

- [ ] Hyprland

- [ ] MangoWC

- [ ] labwc

- [ ] COSMIC

- [ ] River

- [ ] Wayfire

- [ ] Umbriel

### Displays

- [x] 1080p (1920 × 1080) at 100%

- [ ] 1440p (2K / QHD, 2560 × 1440)

- [ ] 4K (3840 × 2160)

- [ ] Fractional scaling at 125% and 150%

- [ ] Mixed scales across two displays

- [ ] Rotated displays and hotplug

If a menu opens in the wrong place or a workspace doesn’t update, [report the issue](https://vyrx-dev.github.io/obar/troubleshooting.html#report) with your compositor version, resolution and scale. If you’ve found a fix, please [open a pull request](https://vyrx-dev.github.io/obar/contributing.html#workflow).

### Project scope

No new features are planned. We’re making the existing bar more reliable and keeping memory and CPU use low. If something important is missing, start a discussion in [Ideas](https://github.com/vyrx-dev/obar/discussions/categories/ideas) or upvote an existing one. We may revisit popular ideas that fit a lightweight bar.

## Support obar

If something feels confusing, slow or broken, I’d love to hear about it. A bug report, a small fix or a clearer explanation in the wiki all help.

[Report a bug](https://github.com/vyrx-dev/obar/issues) · [Improve the docs](https://vyrx-dev.github.io/obar/contributing.html#documentation)

Thanks for giving obar a little space on your desktop. :)

# Installation

Build `obar` from a checkout with Go or Nix, start it with your compositor, and learn the first gestures.

## Requirements

Use a Linux Wayland compositor with `zwlr_layer_shell_v1`. All builds include subsets of Inter and CaskaydiaCove Nerd Font for text and icons. Full system fonts take priority. Building from source needs Go 1.27+ with cgo enabled, a C compiler, `pkg-config`, and development headers for FreeType, fontconfig and libxkbcommon.

Workspaces auto-detect Niri through `$NIRI_SOCKET`, Sway through `$SWAYSOCK`, and compositors that expose Wayland's `ext_workspace_manager_v1` protocol with activation enabled. On compositors without a workspace backend, the workspace row stays hidden while the rest of the bar runs; on multi-display setups, OSD placement then follows the last hovered bar. Niri and Sway have been tested hands-on on real desktops; see the [alpha testing matrix](https://vyrx-dev.github.io/obar/index.html#planned).

## Package availability

Checked items are ready today; unchecked packaging channels are planned and tracked as releases roll out.

### Available

- [x] GitHub Releases (`.tar.gz`, `.deb`, `.rpm`, `.pkg.tar.zst`)

- [x] Nix flake (`github:vyrx-dev/obar`)

- [x] Go (`go install`)

- [x] Build from source (Linux)

- [x] Arch AUR (`obar-bin`)

### Planned repositories

- [ ] Nixpkgs

- [ ] Fedora COPR

- [ ] Debian / Ubuntu APT repository

## Prebuilt packages & AUR

Download prebuilt Linux binaries and packages (`.tar.gz`, `.deb`, `.rpm`, `.pkg.tar.zst`) with SHA-256 checksums from [GitHub Releases](https://github.com/vyrx-dev/obar/releases).

```bash
yay -S obar-bin
```

```bash
CGO_ENABLED=1 go install github.com/vyrx-dev/obar/cmd/obar@latest
```

## Install with Go or build from source

Install the native C development headers for your distribution first, along with Go matching `go.mod` (1.27+):

```bash
sudo pacman -S --needed go base-devel pkgconf freetype2 fontconfig libxkbcommon
```

```bash
sudo apt install build-essential pkg-config libfreetype-dev libfontconfig-dev fontconfig libxkbcommon-dev
```

If your distribution packages an older Go release, install Go 1.27+ from [go.dev/dl](https://go.dev/dl/).

```bash
sudo dnf install golang gcc pkgconf-pkg-config freetype-devel fontconfig-devel fontconfig libxkbcommon-devel
```

```bash
sudo zypper install go gcc pkg-config freetype2-devel fontconfig-devel fontconfig libxkbcommon-devel
```

Install directly onto your `GOBIN` / `~/go/bin` with `go install`:

```bash
CGO_ENABLED=1 go install github.com/vyrx-dev/obar/cmd/obar@latest
```

Or clone the repository, compile with cgo enabled and install the binary onto your `PATH`:

```bash
git clone https://github.com/vyrx-dev/obar
cd obar
CGO_ENABLED=1 go build -o obar ./cmd/obar
install -Dm755 obar ~/.local/bin/obar
```

Verify the binary with `obar -version`, then wire compositor autostart under [Launch obar](https://vyrx-dev.github.io/obar/installation.html#launching).

## Install or build with Nix

On NixOS or any x86-64 Linux with Nix flakes enabled, the repository flake packages `obar` with the pinned Go toolchain, native libraries and `fc-match`.

```bash
nix profile install github:vyrx-dev/obar
# or build from a local checkout:
nix build
```

A local `nix build` writes `./result/bin/obar`. To work on the code with the pinned development tools instead, enter the development shell:

```bash
nix develop
CGO_ENABLED=1 go build -o obar ./cmd/obar
```

## Check dependencies

Run `obar --setup` to check enabled modules, fonts, wallpaper tools and links. Use `obar --setup --all` to include disabled modules such as AI and GitHub. Run the suggested fixes yourself. The report works before launch, leaves your config untouched and exits 0 even when tools are missing.

On first launch, obar can show one dismissible reminder for missing dependencies of enabled modules if it owns notifications. It records the check in `${XDG_STATE_HOME:-~/.local/state}/obar/setup-notified`. Run `obar --wiki services` for [service requirements](https://vyrx-dev.github.io/obar/installation.html#services).

## Launch obar

Start `obar` from your compositor's autostart path so it inherits `WAYLAND_DISPLAY`, `XDG_RUNTIME_DIR` and `DBUS_SESSION_BUS_ADDRESS` (and `NIRI_SOCKET` or `SWAYSOCK` when applicable).

Start the bar from the checkout:

```bash
./obar
```

### Niri

Add one line to your Niri config. `spawn-at-startup` runs the process after the compositor is ready.

```kdl
spawn-at-startup "obar"
```

### Hyprland and Sway

Use the equivalent autostart hook in your compositor config. Hyprland 0.55 and later uses Lua in `~/.config/hypr/hyprland.lua`; Sway uses `exec`.

```lua
hl.on("hyprland.start", function()
    hl.exec_cmd("obar")
end)
```

Hyprland earlier than 0.55 reads `hyprland.conf` instead and uses `exec-once = obar`.

```bash
exec obar
```

## First interactions

1. Click the clock for the calendar, middle-click it for the timer, or right-click it for the Notification Center.

2. Right-click an empty space on the bar to open the [layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor) and enable extra modules. Middle-click empty space to open the wallpaper picker.

3. Right-click a supported icon module to show a value beside its icon, or middle-click it for text-only mode. Scroll vertically or horizontally over the workspace row to step, double-click empty space to toggle between translucent and opaque surfaces, or drag empty space between the top and bottom edges.

Bind a command such as `obar --menu wifi` to a key in your compositor; run `obar --menu` for all card names, or see [Commands](https://vyrx-dev.github.io/obar/commands.html#ipc) for every one-shot command.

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
| AI usage | Run `ai-usagebar detect` to find accounts and verify them with `ai-usagebar usage --json`. |
| Recording | One of `gpu-screen-recorder`, `wf-recorder` or `wl-screenrec`. obar detects it and stops it natively on click; set `OBAR_RECORD_CMD` to override the click action. |
| Links | `xdg-open` from `xdg-utils` opens documentation and support links. |

**NixOS:** enable services such as `services.upower.enable` and `networking.networkmanager.enable` in your system configuration, and add command line tools to `environment.systemPackages` or your user profile.

To let obar own notifications, stop any other notification daemon. Only one process can own `org.freedesktop.Notifications` at a time; see [Notifications & OSD](https://vyrx-dev.github.io/obar/notifications-osd.html#daemon).

# Configuration

Edit `${XDG_CONFIG_HOME:-$HOME/.config}/obar/config.toml` and save to apply changes live. Right-click empty space on the bar to move, enable and hide modules without editing the file.

## A working configuration

TOML tables group settings by surface. Save the file and obar applies the valid configuration immediately; remove a non-layout key to restore its default (to restore the default module layout, remove `modules.left`, `modules.center`, `modules.right` and `modules.hidden` together). A small working example:

```toml
[bar]
position = "top"
surface_opacity = "dim"
border_radius = 14

[modules]
left = ["updates", "workspaces"]
center = ["media"]
right = ["recording", "tray", "bluetooth", "wifi", "volume", "battery", "clock"]
labels = ["battery"]

[overlays]
notify_position = "auto"
osd_position = "top"
```

## Arrange modules in the bar

Right-click empty bar space or run `obar --menu layout`. Drag a module within a column to reorder it, drag it across columns to move it, and check or uncheck it to enable or hide it without losing its place. obar saves each settled drop or toggle and preserves your comments and unrelated keys.

![Native layout editor card with left, center and right columns of module rows.](assets/screenshots/menu-layout.png)

- **Left:** Start of the bar. Last update and workspaces sit here by default.
- **Center:** Centered group. Media sits here by default.
- **Right:** Right chain. Uncheck a row to hide it without losing its place.

Native layout editor at 1:1 scale, border_radius = 14, with dim surfaces.

### Module columns

```toml
[modules]
left = ["updates", "workspaces"]
center = ["media"]
right = ["tray", "cpu", "memory", "bluetooth", "wifi", "volume", "battery", "clock"]
labels = ["cpu", "battery"]
text = ["volume"]
hidden = ["left:disk"]
```

Enabled modules live in `modules.left`, `modules.center` and `modules.right`, in left-to-right order. Fresh installs start minimal with `updates` then `workspaces` on the left, `media` in the center, and `recording`, `tray`, `bluetooth`, `wifi`, `volume`, `battery` and `clock` on the right; the remaining five right-column modules (`cpu`, `memory`, `disk`, `ai` and `github`) are off by default and ready to enable in the layout editor or config file. `updates` starts icon-only because `modules.text` and `modules.labels` are empty. Unchecking Disk in its default right section removes `"disk"` from `modules.right`; obar remembers it as disabled in its default section. To remember a hidden module that you moved outside its default section, list it as `section:id` in the optional `modules.hidden` array, as in the example above.

Use the IDs from the [module index](https://vyrx-dev.github.io/obar/modules.html#reference). List label-capable IDs in `modules.labels` (or right-click them on the bar) to show a value or name beside the icon: `cpu`, `memory`, `disk`, `ai`, `updates`, `github`, `bluetooth`, `wifi` and `battery`. List text-capable IDs in `modules.text` (or middle-click them) to show text instead of an icon: the same nine modules plus `volume`. If a module appears in both lists, `modules.text` wins until you toggle it off or right-click to switch back to icon plus value. At startup, a known ID missing from all three enabled arrays is disabled, unknown IDs are dropped, the first duplicate wins, and legacy `nix` migrates to `updates`. On live reload, an unknown module ID in `modules.left`, `modules.center` or `modules.right` rejects the edit and keeps the last working configuration.

## Mouse shortcuts

| Gesture | Action |
| --- | --- |
| Right-click empty bar | Open or close the layout editor. |
| Middle-click empty bar | Open the wallpaper picker. |
| Hold and drag empty bar | Move the bar between the bottom and top edges. A settled drop saves `bar.position`. |
| Double-click empty bar | Toggle base surface opacity between opaque and dim. |
| Right-click a supported icon module | Toggle icon plus value or name beside it, saved in `modules.labels` (`cpu`, `memory`, `disk`, `ai`, `updates`, `github`, `bluetooth`, `wifi` and `battery`). |
| Middle-click an icon module | Switch that module between its icon and its text-only label, saved in `modules.text` (supports the nine label modules plus `volume`). |
| Middle-click media | Toggle between the headphones and title label and the headphones alone. |
| Middle-click tray | Toggle between the hover drawer and the normal icon row. |
| Middle-click workspaces | Switch between numbered and pill styles. |
| Left-click an inactive workspace | Switch to it when the backend supports activation (on `ext_workspace_manager_v1`, requires the workspace `Activate` capability). Scroll with a mouse wheel or two-finger touchpad gesture over the row to step through workspaces on that output. |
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
| `bar.surface_opacity` | `opaque`, `dim` | `dim` | Dim is the default and lowers base surface alpha to 217/255 (about 0.85). Opaque is solid. Double-click empty space to toggle between them. See [transparency and blur](https://vyrx-dev.github.io/obar/configuration.html#translucency). |
| `bar.border_radius` | integer 0 to 16 | `0` | Round menu card and OSD corners in logical pixels. The bar itself stays square. |
| `bar.workspace_style` | `numbers`, `pills` | `pills` | Workspace row form. Middle-click the row to switch. Works on Niri, Sway and compositors advertising `ext_workspace_manager_v1`. |
| `bar.tray_mode` | `drawer`, `normal` | `drawer` | Keep tray icons behind a hover drawer, or show all tray icons directly on the bar. |
| `overlays.notify_position` | `auto`, `top`, `bottom` | `auto` | Notification strip edge. `auto` sits opposite the bar. See [overlay placement](https://vyrx-dev.github.io/obar/configuration.html#placement). |
| `overlays.osd_position` | `auto`, `top`, `bottom` | `auto` | Brightness and volume capsule edge, independent of notifications. |

### Modules and labels

| Key | Values | Default | Effect |
| --- | --- | --- | --- |
| `modules.left`, `modules.center`, `modules.right` | arrays of module IDs | `["updates", "workspaces"]`, `["media"]`, `["recording", "tray", "bluetooth", "wifi", "volume", "battery", "clock"]` | Enabled modules per column, ordered left to right. Omit an ID to disable that module; the remaining five right-column modules start off. |
| `modules.labels` | array of module IDs | `[]` | Draw a value or name beside the icon. Supported IDs: `cpu`, `memory`, `disk`, `ai`, `github`, `wifi`, `battery`, `bluetooth`, `updates`. |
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

Left, or top in the narrow diagram: a top bar puts automatic overlays at the bottom. Right, or bottom when narrow: a bottom bar puts them at the top.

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

`bar.surface_opacity = "dim"` is the default. It lowers the base fill of the bar, menu cards, OSD capsule and notification toasts to `217/255` alpha, while text, icons, strokes and inner panels stay opaque. Setting `"opaque"` makes those base surfaces solid; double-click empty bar space to toggle between translucent and opaque. Compositor blur uses `ext_background_effect_v1` only when the compositor advertises the blur capability bit; compositors without layer blur still draw the translucent surface cleanly.

The full explanation, blur-region rules and compositor snippets live in [Blur & transparency](https://vyrx-dev.github.io/obar/blur.html#dim-mode). These references are linked here for old bookmarks:

- [Layer namespaces](https://vyrx-dev.github.io/obar/blur.html#namespaces): blur only `obar`, `obar-menu`, `obar-osd` and `obar-notify`; never `obar-menu-catcher` or `obar-drag-preview`.

- [Niri rules](https://vyrx-dev.github.io/obar/blur.html#niri): verified `layer-rule` KDL with `blur true` and `xray true`.

- [Hyprland rules](https://vyrx-dev.github.io/obar/blur.html#hyprland): `hl.layer_rule` examples for Hyprland 0.55+ `hyprland.lua` layer blur, not locally tested; adjust to your version if the syntax moved.

- [Translucency diagram](https://vyrx-dev.github.io/obar/blur.html#translucency-diagram): three flat layers showing the compositor blur region behind the bar and why native text stays sharp.

## Reload, reset and migration

obar creates `config.toml` on first launch and seeds missing defaults back into the file on startup. A directory watch applies valid external saves immediately, and interactive saves use a surgical TOML patch that updates the relevant group of settings while preserving unrelated keys, comments, blank lines and formatting. Configuration reads and writes are capped at 1 MiB.

If `config.toml` is missing and a legacy `layout.json` exists in the same directory, obar imports the legacy values into a fresh `config.toml` and leaves `layout.json` intact. Once `config.toml` exists, it is the only settings file obar reads and writes.

Invalid TOML, or an invalid known setting such as `border_radius = 20` outside `0..16`, stops the whole edit from loading and obar keeps the last working configuration. Check the log for `obar: settings reload:`, fix the value and save again. To reset without restarting, save an empty file or remove the non-layout tables and keys you want defaulted; to restore the default module layout, remove all four of `modules.left`, `modules.center`, `modules.right` and `modules.hidden` together (removing only one column disables its modules instead of restoring defaults). Back up the file first. If a legacy `layout.json` is still present, deleting only `config.toml` re-imports it on the next start, so remove or update it too for factory defaults.

There are no `transparent`, `opacity` or `blur` TOML keys, and no public `--reload` or `--quit` commands. Use `surface_opacity = "opaque" | "dim"` and save; valid edits to `obar` reload live.

## Complete default configuration

The generated file contains commented sections for every supported setting and the default minimal module columns. TOML supports `#` comments, and obar preserves them across layout edits. The `wallpaper.dir` value below shows a typical home layout; obar resolves your XDG Pictures directory on first run.

**Complete default file**

```toml
# obar configuration
# Changes apply automatically when you save this file.

[bar]
position = "bottom"         # "top" or "bottom"
surface_opacity = "dim"     # "opaque" or "dim" (translucent)
border_radius = 0           # Menu corners, 0-16 px (0 = square)
workspace_style = "pills"   # "numbers" or "pills"
tray_mode = "drawer"        # "normal" (always visible) or "drawer" (expand on hover)

[overlays]
# "auto" follows the edge opposite the bar. Use "top" or "bottom" to pin an overlay.
notify_position = "auto"    # Notifications
osd_position = "auto"       # Volume and brightness

[modules]
# Add, remove or reorder module IDs in each section.
# Available modules:
#   workspaces, media, recording, tray, updates, cpu, memory, disk,
#   ai, github, bluetooth, wifi, volume, battery, clock
left = ["updates", "workspaces"]
center = ["media"]
right = ["recording", "tray", "bluetooth", "wifi", "volume", "battery", "clock"]

# Right-click to show a value or name beside an icon.
# Supports cpu, memory, disk, ai, updates, github, bluetooth, wifi and battery.
labels = []                 # Example: ["cpu", "wifi", "battery"]

# Middle-click to replace an icon with text. Also supports volume.
text = []                   # Example: ["memory", "volume"]

[media]
player = ""                 # Empty = automatic, or an MPRIS player such as "spotify"
compact = false             # true = icon only, false = icon and title

[timer]
progress = true             # true = show progress along the bar, false = hide it

[disk]
# Up to six folders or mount points. Use [] to disable folder scanning.
paths = ["~/Downloads", "~/Desktop", "~/Music", "~/Pictures", "~/Videos"]

[wallpaper]
# Directory scanned by the wallpaper picker.
dir = "~/Pictures/Wallpapers"
```

See [startup options](https://vyrx-dev.github.io/obar/commands.html#flags) or [commands for a running bar](https://vyrx-dev.github.io/obar/commands.html#ipc).

# Modules

obar ships fifteen bar modules and a built-in wallpaper picker. Each module appears only when its feature is enabled and its backend is available; a missing service hides the module or shows a placeholder instead of crashing the bar.

## Bar anatomy

The bar is organised into three sections: left-aligned modules, an optional centered group and a right-aligned chain, with an 8 px outer edge inset (`theme.ModuleEdgeInset`; workspaces sit flush when first on the left) and a 14 px ink-to-ink gap between modules (`theme.ModuleTextGap`). Click a module to open its card, right-click supported icon modules to show a value or name beside the icon, middle-click supported modules to switch to text-only labels, and right-click empty space to open the [layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor).

![obar top bar with four workspaces on the left, the playing track Night Drive in the center, and Bluetooth, Wi-Fi, volume, battery and clock on the right, over a blurred alpine wallpaper.](assets/screenshots/bar.png)

- **Workspaces:** Click to focus or scroll to step through the row.
- **Media:** Click for player controls; right-click to play or pause.
- **System:** Bluetooth, Wi-Fi, volume, battery and the clock.

Native bar at 1:1 scale, border_radius = 14, with dim surfaces. Workspaces auto-detect Niri, Sway and Wayland `ext_workspace_manager_v1`.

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

Workspaces auto-detect the active compositor backend in order: Niri via `$NIRI_SOCKET`, Sway via `$SWAYSOCK`, and then generic Wayland `ext_workspace_manager_v1` on compositors whose version advertises the protocol (for example Sway 1.12+, COSMIC, Labwc, MangoWC and protocol-capable River, Wayfire or Hyprland builds). Left-click an inactive workspace or scroll with a mouse wheel or two-finger touchpad gesture over the row to step through workspaces on that output when the backend supports activation; on `ext_workspace_manager_v1`, switching requires the compositor to advertise the workspace `Activate` capability. On Niri and Sway, pill style uses a bright capsule for the focused workspace and a quieter capsule for the active workspace on another monitor, with a red dot for urgency. Because `ext_workspace_manager_v1` does not expose a distinct focused-workspace flag, the generic backend draws active workspaces in the active state without the bright focused capsule and reports a focused output only on single-output setups. Middle-click the row to switch between numbered and pill styles (pills are the default); the choice persists as `bar.workspace_style` in `config.toml`. When no workspace backend is available the row is absent and the rest of the bar is unchanged.

### `media` center by default

Media reads MPRIS over the session bus and shows the headphones glyph plus the track title, capped at 32 runes. Left-click opens the compact 360×149 card with 64 px cover art, a seekable progress bar, transport controls and a player picker; right-click the bar label toggles play or pause, and middle-click hides the title while keeping the headphones icon, persisted as `media.compact`. A check marks the saved player selection; choosing Automatic clears the pin, and a disconnected pin falls back to the active player until it returns.

Cover art accepts local `file://` and `data:` URLs, public HTTPS images including WebP and legacy `open.spotify.com/image/...` URLs rewritten to Spotify's public CDN, capped at 2 MB. Local/data images are capped at 16 megapixels, while remote HTTPS images are capped at 4 megapixels and 4096 px per side; HTTPS only, with private/loopback/link-local destinations blocked at dial time. Remote failures cool down without retry timers, and unavailable art falls back to a neutral placeholder. A player must publish artist or title to appear. The label hides when no eligible player is present; opening the card with `obar --menu media` shows `no player`, and an already-open media card closes if playback disappears.

![Native media menu showing Night Drive by Violet Arc with 64 px cover art, progress bar and transport controls.](assets/screenshots/menu-media.png)

Native media menu at 1:1 scale, border_radius = 14, with dim surfaces.

## Recording and tray

### `recording` right column, enabled by default

Recording is enabled on fresh installs and shows a red dot only while a supported recorder owned by your user is running: `gpu-screen-recorder`, `wf-recorder` or `wl-screenrec`. Detection scans `/proc` on the shared two-second system tick when the module is demanded. Left-click sends `SIGINT` to every matching owned recorder, waits up to 5 seconds for each to finalize, then escalates to `SIGKILL` only for those still running. Set `OBAR_RECORD_CMD` to run a custom command instead; the module never starts a recorder by itself.

### `tray` right by default

Tray uses StatusNotifierItem and `com.canonical.dbusmenu` over the session bus. obar registers with an existing StatusNotifierWatcher, or acquires the watcher name itself and acts as host. Fresh installs start in hover drawer mode (`bar.tray_mode = "drawer"`) to keep the bar calm; middle-click toggles between the hover drawer and the normal always-visible icon row. Left-click activates an icon or opens its menu when the item sets `ItemIsMenu`; right-click opens the context menu. Passive items stay hidden unless launched with `-tray-show-passive`; a missing icon draws a dim placeholder instead of a hole in the chain.

## System and usage

### `updates` left column, enabled by default, labelled last update

Fresh installs show the distribution icon alone at the far left. Updates shows whole days since the last real package upgrade and labels itself last update; right-click shows the age beside the distribution icon (`modules.labels`) and middle-click switches to text mode such as `update 8d` (`modules.text`). It auto-detects the distribution upgrade log and draws a Nerd Font distribution logo with a family and generic fallback chain: NixOS generations and `flake.lock`; Arch family `pacman.log`; Ubuntu and Debian family APT `history.log`; Fedora family DNF4/DNF5 history; Void `xbps` logs; and openSUSE `zypp/history`. Repository synchronisation never counts as an upgrade.

On NixOS it shows the age of the running nixpkgs revision with `flake.lock` fallback, and the card labels the date source as `nixpkgs revision`, `locked nixpkgs` or `flake.lock modified`, plus kept numbered generation dates. `rebuild pending` means the locked canonical nixpkgs revision differs from the running revision, not necessarily that it is newer. The CLI aliases are `last-update` and `nix`, and legacy config ID `nix` migrates to `updates`.

Thresholds are ok below 7 days, warning at 7 to 13 days and critical at 14 days or more. One inotify descriptor covers the family sources and the day count rolls over without disk reads; if inotify is unavailable, a 30-minute tick still refreshes. Unknown or unreadable sources show `--` in the critical tone.

### `cpu` right column, off by default

CPU refreshes from `/proc/stat` on the shared two-second tick while the module is enabled or its card is open; hiding the module and closing its card stops those probes. Left-click opens the read-only CPU card (`obar --menu cpu`): a total usage meter, a compact per-core vertical bar strip with up to 32 columns and max-bucketing beyond that, the 1/5/15-minute load averages, sysfs hwmon package temperature when present, and the top five processes. At 92% or above the label stays the same while the glyph and value take the danger tone. Right-click toggles the percentage beside the icon (`modules.labels`) and middle-click switches to text mode (`modules.text`); missing metrics show `--` or `cpu --`.

### `memory` right column, off by default

Memory uses `MemTotal - MemAvailable` from `/proc/meminfo` on the shared tick and shows one decimal GiB; the bar has no colour threshold. Left-click opens the read-only Memory card (`obar --menu memory` or `ram`): a RAM meter, a swap bar whenever swap is configured, and the top five memory processes. Right-click toggles the GiB value beside the icon (`modules.labels`) and middle-click switches to text mode (`modules.text`). Unreadable memory shows `--` or `mem --`, and the card says `memory unavailable`.

### `disk` right column, off by default

Disk samples the root filesystem `/` every 30 seconds on the shared tick, not every 2 seconds. Left-click opens the read-only Disk card (`obar --menu disk`), right-click toggles the used percentage beside the icon (`modules.labels`), and middle-click switches to text mode (`modules.text`). A header reads `used / total` with available space on the right above a segmented `/` meter: one calm tone per root-pool folder, a neutral other-used slice and a dark remaining track, with an amber or red override when space runs low. Sizes use binary units from `K` to `T` with one decimal below 100. `available` is the space writable by unprivileged users (statfs `Bavail`), not raw unused blocks.

`disk.paths` is the single folder list, seeded with `~/Downloads`, `~/Desktop`, `~/Music`, `~/Pictures` and `~/Videos` and accepting up to six configured paths. Entries are sorted largest first; a folder on another filesystem still gets a row without joining the root pool. Btrfs subvolumes of one pool are grouped by backing device, nested paths are counted once, and `disk.paths = []` hides the folder section and skips the scan.

### `ai` right column, off by default

AI usage is a read-only client for `ai-usagebar usage --json`, schema v1, and requires `ai-usagebar` on `PATH` with configured accounts. The bar shows the automatic account's shortest positive window as a percentage when labels are enabled (right-click, `modules.labels`), falling back to the first metric. The glyph, not the number, takes the tone of the account's long-horizon metric, so a monthly limit at 92% reads as critical even when the five-hour window is low. Thresholds are warning at 75% or above and critical at 92% or above; middle-click text mode draws the label without the glyph.

AI usage refreshes when the module starts or first gains demand, on a five-minute tick, after system resume, when you open the card, and from the footer refresh control, with one read in flight. Card-open and resume reads share a 60-second floor measured from the last successful read; keeping the card open does not independently trigger a 60-second refresh, and a failed attempt waits for the five-minute tick. obar never reads credentials or calls providers; `ai-usagebar` handles accounts and network requests. Missing CLI shows `ai --` and a card message; failed reads keep stale numbers.

### `github` right column, off by default

GitHub uses authenticated `gh api` and requires `gh` on `PATH` signed in with notification access. It runs one `gh api` command at a time: notifications poll at a minimum interval of 120 seconds (adopting a longer GitHub `X-Poll-Interval` when advertised), and Activity refreshes every 30 minutes. Each subprocess is bounded by a 30-second timeout for notifications and 15 seconds for profile and activity reads. obar never reads, passes or logs the token. Right-click toggles the unread notification count beside the icon (`modules.labels`) and middle-click switches to text mode (`modules.text`). Zero dims the glyph and number without hiding the slot; a missing CLI, failed `gh auth status` or `-github=false` hides the module. A rate-limit response backs off instead of retrying in a loop.

The card has three independent tabs: Notifications, PRs & Issues, and Social. Notifications lists threads with per-thread mark-read checks and a mark-all-read control; mark-all-read sends a PUT request, while per-thread mark-read sends PATCH requests so threads are marked read on the account. PRs & Issues and Social clear only their visible feed locally until new events or newer updates arrive, and clearing one tab never touches another. Activity groups pull requests and issues and then stars and followers using one GraphQL query with a 15-second timeout. Clicking a notification row opens one client-validated `https://github.com/...` URL through `xdg-open` with a ten-second timeout.

## Connectivity and audio

### `bluetooth` right by default

Bluetooth reads BlueZ over the system D-Bus and requires `bluetoothd` and an adapter. Left-click opens the card to switch Bluetooth on or off, pair a device or manage saved devices; right-click toggles the connected device name beside the icon (`modules.labels`), and middle-click switches to text mode (`modules.text`). A check marks each connected device, and an unnamed devices row expands nearby devices that report no name. obar handles its own card-scoped pairing prompts and leaves the system's default pairing agent in place; keep the card open while pairing. Scanning refreshes up to every 15 seconds, skipping a refresh when connected audio is active or during a 30-second cooldown. Without BlueZ or an adapter the glyph hides, logs one line, and returns on `NameOwnerChanged` when BlueZ comes back.

### `wifi` right by default

Wi-Fi reads NetworkManager over D-Bus and requires NetworkManager plus `libxkbcommon` for its inline WPA, WPA2 and WPA3 password prompt. Wireless strength uses five glyph steps: full at 60% and above, then 50, 40 and 15. A portal or limited connection uses the restricted glyph; disconnected or radio-off uses the off glyph. Right-click toggles the network SSID beside the icon (`modules.labels`) and middle-click switches to text mode (`modules.text`); Ethernet always keeps a text label, `eth <ifname>`. Unsaved WEP and enterprise networks are not configured from the card.

Left-click opens the network card. The header carries the radio switch and a rescan button with a spinner while a scan runs. A connected network gets a pinned row with a silver check after the name, a quiet band, IP and signal line, and disconnect and forget actions. Available networks show a saved badge and signal strength; open and saved networks activate directly. Opening the card never changes radio state.

![Native Wi-Fi menu card showing the connected network Maple-5G and four available networks.](assets/screenshots/menu-wifi.png)

Native Wi-Fi menu at 1:1 scale, border_radius = 14, with dim surfaces.

### `volume` right by default

Volume uses PipeWire and WirePlumber through `wpctl` and `pactl`, and shares its backend with the OSD and device-switch toasts, so the OSD still works when the module is hidden. The default glyph uses three level ranges (below 33%, 33 to 65%, and 66% or above) plus an independent dedicated mute glyph; middle-click text mode shows `vol 42%`. Scrolling over the module steps the output level and raises the volume OSD; right-click toggles mute rather than a value label.

Left-click opens the card: one output box and one input box side by side, each with a level, mute control, device name and picker page, over a full-width applications box listing active playback streams with per-app level and mute. The current default device carries a silver check after its name with no selection band. Only app rows scroll, and opening the card reads cached snapshots without running a state-changing command.

When the default sink or source switches, obar posts an event-driven native replacement toast named `Audio output` or `Audio input`. This covers switches made outside the bar through `wpctl`, `pactl` or Bluetooth. Missing audio shows `vol --` or `audio unavailable`.

![Native Volume menu card with output and input device boxes and an applications box listing two streams.](assets/screenshots/menu-volume.png)

- **Output / Input:** **Output**: speaker or headphone level. **Input**: microphone level.
- **Applications:** Per-stream volume and mute.

Native Volume menu at 1:1 scale, border_radius = 14, with dim surfaces.

## Battery and clock

### `battery` right by default

Battery subscribes to UPower `PropertiesChanged` on the battery device and re-reads only the displayed values: `Percentage`, `State`, `NativePath` and the charge-threshold properties. There is no polling loop. The glyph uses a ten-step array from 0 to 90% plus a full glyph and a charging array; the `Charging` state takes sage green, while pending charge stays on the normal glyph and foreground, and at 10% or below the danger red wins even while plugged in. Right-click toggles the charge percentage beside the icon (`modules.labels`) and middle-click switches to text mode such as `bat 76%` (`modules.text`). A desktop with no battery has no reading and no charge-limit control. Left-click opens the Battery card.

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

Wallpaper is a built-in picker outside the fifteen-module count. Middle-click empty bar space or run `obar --wall` to open the 920×199 five-preview carousel: a borderless full-width search bar above a 208×117 centered focal card flanked by 160×90 side previews. Change wallpapers directly with `obar --wall open|next|prev|random|set <index>`. Put images in `~/Pictures/Wallpapers` or launch with `obar -wallpaper-dir /path/to/images`. Type to filter, scroll with a mouse wheel or a vertical or horizontal two-finger touchpad gesture, click a side preview to center it, then click the center image or press Enter to apply. You can browse without `swaybg`; install it on `PATH` to apply and restore wallpapers with `swaybg -o <connector> -i <path> -m fill`.

Without ImageMagick the built-in decoder handles sources up to 8 megapixels, while larger sources are skipped. The scanner reads only direct regular files and skips symlinks, subdirectories and images over 24 megapixels.

**Where obar looks for wallpapers**

Wallpaper discovery is resolved in-process and scans only the directories it resolves; there is no system-wide wallpaper scan. Precedence:

- **CLI:** repeatable `-wallpaper-dir PATH` overrides configuration and the default for that session. Each non-empty path is expanded (`~` supported) and only existing directories are kept.

- **Configuration:** otherwise a non-empty `wallpaper.dir` is the single directory that is scanned.

- **Default:** otherwise `<Pictures>/Wallpapers`, where Pictures resolves from a non-empty `$XDG_PICTURES_DIR`, then the `XDG_PICTURES_DIR` assignment in `${XDG_CONFIG_HOME:-$HOME/.config}/user-dirs.dirs`, then `~/Pictures`. A value that resolves to your home directory disables that Pictures setting and falls through.

Only existing resolved directories are scanned; missing paths are skipped and symlinked duplicates are collapsed.

Every module is compiled in and wired through four packages. There is no runtime plugin API; the step-by-step path is in [Extending obar](https://vyrx-dev.github.io/obar/extending.html#why). Right-click a label-capable module to show a value beside its icon (`modules.labels`) or middle-click any text-capable module to switch to text-only labels (`modules.text`) in [Configuration](https://vyrx-dev.github.io/obar/configuration.html#module-settings).

# Commands

Open cards from compositor bindings, control a running bar, manage notifications, switch wallpapers and raise the brightness OSD. Run `obar --help` for the installed version's options.

## Obar options

Startup flags override saved configuration for one session. One-shot commands such as `--menu`, `--bar`, `--notify`, `--wall` and `--osd` talk to a running bar and cannot be combined with each other.

| Flag | Default | Description |
| --- | --- | --- |
| `-version` | `false` | Print the version and exit. |
| `--setup [--all]` | Enabled modules | Print a [dependency report](https://vyrx-dev.github.io/obar/installation.html#setup) without changing configuration. Add `--all` or `all` for every module. Reports exit 0, invalid arguments exit 2. |
| `--wiki [section]` | Wiki home | Open the documentation in your browser. Sections are `setup`, `services`, `fonts`, `ai` and `github`. |
| `--support` | `false` | Open the Ko-fi support page in your default browser and exit. |
| `-position` | `bottom` | Override `bar.position` for this session with `top` or `bottom`. |
| `-opacity` | `config value` | Override `bar.surface_opacity` for this session with `opaque` or `dim`. Cannot be combined with one-shot commands. |
| `-margin` | `0` | Gap in logical pixels between obar and its screen edge, for coexisting with another bar. Separate from the exclusive zone. |
| `-tray-show-passive` | `false` | Show tray items whose StatusNotifierItem status is `Passive`. |
| `-github` | `true` | Use `-github=false` to hide the GitHub module. |
| `-wallpaper-dir` | `wallpaper.dir` | Directory to scan for wallpapers. Repeatable; overrides configuration and the XDG default for this session. |

## Commands for a running bar

These are one-shot IPC requests sent over `$XDG_RUNTIME_DIR/obar-$WAYLAND_DISPLAY.sock`. The socket enforces a 4096-byte line cap, at most 16 concurrent handlers and read/write deadlines. Opening a card works even when its module is hidden, and closing the card releases backends used only by that card. The browser shortcuts `--wiki` and `--support` work without a running bar.

Only `--osd brightness` exists; there is no `--osd volume` command.

### Open a bar menu

Run `obar --menu` to list card names, or pass one name to open it on the focused output. Left-clicking a tray icon activates it (or opens its menu when the item sets `ItemIsMenu`); right-clicking opens its context menu.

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

`obar --wall [open|next|prev|random|set <index>]` opens the five-preview wallpaper carousel or changes the wallpaper directly across all outputs; bare `--wall` opens the picker.

### OSD

```bash
obar --osd brightness 75
```

`--osd brightness <0..100>` accepts an integer from 0 through 100 and does not change monitor brightness. It displays the supplied reading on the focused output: the active workspace backend's focused output, then the last output the pointer entered, then the sole output when only one output exists. With several outputs and neither a focused nor a last-entered output, obar draws no OSD. It is the only OSD command; there is no `--osd volume`. The volume OSD is raised by scrolling the volume module or scrolling a visible volume OSD. See [external monitor brightness](https://vyrx-dev.github.io/obar/notifications-osd.html#external-brightness).

## Compositor keybindings

Bind one-shot commands directly in your compositor. These examples open menus, pick a random wallpaper, open notification history, show a brightness reading and toggle the bar.

```kdl
binds {
    Mod+Shift+M { spawn "obar" "--menu" "media"; }
    Mod+Shift+N { spawn "obar" "--notify" "history"; }
    Mod+Shift+W { spawn "obar" "--wall" "random"; }
    Mod+Shift+B { spawn "obar" "--osd" "brightness" "70"; }
    Mod+Shift+H { spawn "obar" "--bar" "toggle"; }
}
```

The same commands on Hyprland 0.55 and later, in `~/.config/hypr/hyprland.lua`:

```lua
hl.bind("SUPER + SHIFT + M", hl.dsp.exec_cmd("obar --menu media"))
hl.bind("SUPER + SHIFT + N", hl.dsp.exec_cmd("obar --notify history"))
hl.bind("SUPER + SHIFT + W", hl.dsp.exec_cmd("obar --wall random"))
hl.bind("SUPER + SHIFT + B", hl.dsp.exec_cmd("obar --osd brightness 70"))
hl.bind("SUPER + SHIFT + H", hl.dsp.exec_cmd("obar --bar toggle"))
```

And on Sway:

```plain
bindsym $mod+Shift+m exec obar --menu media
bindsym $mod+Shift+n exec obar --notify history
bindsym $mod+Shift+w exec obar --wall random
bindsym $mod+Shift+b exec obar --osd brightness 70
bindsym $mod+Shift+h exec obar --bar toggle
```

# Blur & transparency

Double-click empty bar space to switch between opaque and translucent surfaces. obar lowers the base plane and leaves text sharp; your compositor controls blur behind it.

## Translucent mode

Double-click an empty part of the bar. The base surface alpha switches between `1.0` and `0.85` (stored as `217` out of `255`). `bar.surface_opacity = "dim"` is the default; set `"opaque"` for a solid surface.

```toml
[bar]
surface_opacity = "dim"
```

Dim mode lowers only the base fill of the bar, menu cards, the OSD capsule and notification toasts to 217/255. Text, icons, borders, dividers and inner panels stay opaque, so the clock remains readable and the hairlines do not disappear. obar lowers the plane, not the ink.

The compositor blurs the wallpaper inside a rounded region behind the bar and cards. obar draws its native foreground afterwards, so text, icons and strokes stay sharp.

Why lowering a whole window with compositor opacity softens text, while obar lowers only the base surface.

## Per-shape blur regions

obar binds `ext_background_effect_manager_v1` when the compositor advertises it, checks the capabilities event for the blur capability bit, and tracks global removal. When blur is actively advertised, obar submits per-shape blur regions derived from the same geometry it paints, including inward rounding so HiDPI edges and animations never leak into transparent corners. On compositors that do not advertise blur support, obar still renders the 217/255 translucent surface when dimmed without sending unsupported blur requests.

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

Restart or reload Niri after editing the config. Dim mode is the default; double-click the bar to toggle between translucent and opaque. The bar strip, open cards and visible toasts should pick up the wallpaper behind them.

## Hyprland

Hyprland 0.55 and later uses Lua at `~/.config/hypr/hyprland.lua`. Documented for compositors with layer blur rules. This snippet is not locally tested by the project; adjust it to your Hyprland version if the syntax has moved.

```lua
for _, ns in ipairs({ "^obar$", "^obar-menu$", "^obar-osd$", "^obar-notify$" }) do
    hl.layer_rule({
        match = { namespace = ns },
        blur = true,
        xray = true,
        ignore_alpha = 0.1,
    })
end
```

Hyprland 0.53 and 0.54 read `hyprland.conf` instead; there the equivalent rules use `layerrule = blur on, match:namespace ^obar$`, plus `xray` and `ignore_alpha 0.1` for each exact namespace (Hyprland 0.52 and earlier used the older positional `layerrule` and `ignorealpha` syntax).

## Do not set compositor opacity

**Do not fade the layer with compositor opacity.** A rule such as `opacity 0.85` on `obar` fades text, icons, borders and inner panels along with the background and ignores obar's per-shape regions. Use `bar.surface_opacity` or the double-click gesture instead.

While opaque, obar submits an empty blur region, so a halo that remains while opaque means a catch-all compositor rule is blurring the surface anyway. The diagnostic commands are in [Troubleshooting](https://vyrx-dev.github.io/obar/troubleshooting.html#blur-halo).

## Checklist

1. **Switch between translucent and opaque:** dim is the default. Double-click empty bar space or set `bar.surface_opacity` to `"dim"` or `"opaque"`. The dim base surface is 0.85; text stays opaque.

2. **Add exact layer rules:** blur `obar`, `obar-menu`, `obar-osd` and `obar-notify`. Never blur the catcher or drag preview.

3. **Leave compositor opacity alone:** obar controls its own base alpha and submits matching rounded regions.

4. **Return to opaque whenever you like:** another double-click returns to 1.0 and submits an empty region, so the compositor pays no blur cost and draws no corner halo.

# Notifications & OSD

obar owns desktop notifications in-process and shows brightness and volume as one transient capsule. Right-click the clock for history or Do Not Disturb.

## The notification daemon

obar implements the freedesktop notification server in-process as `org.freedesktop.Notifications`. There is no separate daemon to install and no `notify-send` dependency. Browsers, scripts and command line clients talk to the same session bus name.

Only one process can own `org.freedesktop.Notifications` at a time. If another notification server already owns the name, obar waits without queueing notifications rather than taking the name by force. Stop the other daemon to hand ownership to obar.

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

The on-screen display shows brightness or volume on the focused output, then hides automatically. It is one 240 by 54 logical pixel capsule with a source icon, a 130 by 6 track starting at 44 px, and a percentage readout. Volume can reach 200%. Only one OSD appears at a time.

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

The glyph uses a ten-step array from 0 to 90% plus a dedicated full glyph and a charging array. Only UPower's `Charging` state selects the charging array and sage green; pending charge stays on the normal glyph and foreground. Discharging uses the normal foreground matching the charge step. At or below 10% the danger red wins even while plugged in. Right-click shows the percentage beside the icon; middle-click switches to text mode (`bat 76%`). The bar module and card are described in [Modules: battery](https://vyrx-dev.github.io/obar/modules.html#module-battery).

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

Fresh installs start with a minimal layout: `updates` then `workspaces` on the left, `media` in the center, and `recording`, `tray`, `bluetooth`, `wifi`, `volume`, `battery` and `clock` on the right. The other five right-column modules (`cpu`, `memory`, `disk`, `ai` and `github`) start off and can be turned on in the [layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor) or listed in `modules.left`, `modules.center` or `modules.right` in `config.toml`. Confirm the binary and session environment, and stop any other status bar; obar does not share a reserved strip with it. If the bar is not visible at all, inspect your compositor's layer list for a surface named `obar`.

```bash
obar -version
echo "$WAYLAND_DISPLAY"
echo "$DBUS_SESSION_BUS_ADDRESS"
niri msg layers
```

A hidden module can still open its card over IPC, and closing that card releases any backend used only by the card. `workspaces`, `recording` and `tray` do not open standalone cards; `tray` opens a per-item menu instead, while modules such as `disk` open their own card with `obar --menu disk`. If a card is missing content, check that the module is enabled in config and that its backend or configured paths are available.

## Boxes instead of glyphs, or text looks wrong

Run `obar --setup` to see the font source. The bundled subsets cover Latin UI text and built-in icons. Install full fonts for additional characters in titles or notifications.

```bash
fc-match "Inter"
fc-match "CaskaydiaCove Nerd Font"
fc-list | grep -i "CaskaydiaCove Nerd Font" | head
fc-list | grep -i "Inter" | head
```

obar rejects substitutions such as DejaVu Sans for Inter or CaskaydiaCove Nerd Font. To use specific files, set `OBAR_INTER_FONT_DIR` or `OBAR_NERD_FONT_DIR` to their directory before launch.

## Workspaces are missing

The workspace module auto-detects the active backend in order: Niri via `$NIRI_SOCKET`, Sway via `$SWAYSOCK`, and then generic Wayland `ext_workspace_manager_v1` on compositors whose version advertises the protocol (for example Sway 1.12+, COSMIC, Labwc, MangoWC and protocol-capable River, Wayfire or Hyprland builds). If none of those is present, the row is simply absent and the rest of the bar is unchanged.

```bash
echo "NIRI_SOCKET=$NIRI_SOCKET"
echo "SWAYSOCK=$SWAYSOCK"
niri msg workspaces 2>/dev/null || swaymsg -t get_workspaces 2>/dev/null
wayland-info 2>/dev/null | grep -F ext_workspace_manager_v1
```

On Niri or Sway, if the socket variable is empty, obar probably started outside the compositor environment. Launch obar from your compositor startup config (`spawn-at-startup` in Niri, `exec obar` in Sway) or export the variable before launching. On other compositors, confirm that your compositor version advertises `ext_workspace_manager_v1` in its Wayland registry. Note that `ext_workspace_manager_v1` only allows click or scroll switching when the compositor advertises the workspace `Activate` capability, renders active workspaces without a separate focused-workspace state, and reports a focused output only on single-output setups.

## Notifications do not appear

obar owns `org.freedesktop.Notifications`. If another daemon already owns the name, obar waits without queueing rather than stealing the name or duplicating notifications. Check who owns the name and stop the other daemon.

```bash
busctl --user status org.freedesktop.Notifications
busctl --user list | grep -F org.freedesktop.Notifications
systemctl --user list-units --type=service --state=running
```

Stop the other daemon and restart obar, or remove it from session autostart, then test with a generic client:

```bash
notify-send "obar" "notification path is working"
obar --notify history
```

If notifications arrive but stay hidden, check Do Not Disturb in the Notification Center bell or run `obar --notify dnd`.

## Blur halo, blurry menus, or a frosted full screen

This is almost always a layer rule that is too broad, or compositor-level opacity. Blur only `obar`, `obar-menu`, `obar-osd` and `obar-notify`. A pattern such as `^obar` also matches `obar-menu-catcher`, the invisible full-screen click catcher, and `obar-drag-preview`, the drag ghost.

```bash
niri msg layers
grep -n "layer-rule\|namespace\|blur\|xray" ~/.config/niri/config.kdl
```

Compare your rule with the exact KDL in [Blur & transparency: Niri](https://vyrx-dev.github.io/obar/blur.html#niri) and anchor each namespace with `$`. Remove any compositor `opacity` rule on the bar; it fades text, icons and borders, ignores obar's per-shape regions and can reintroduce a corner halo. Use the dim surface setting (the default) or the double-click toggle instead. In opaque mode obar submits an empty blur region, so a halo that remains while opaque means a catch-all rule is blurring the layer. See the full [Blur & transparency](https://vyrx-dev.github.io/obar/blur.html) guide.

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

Check `obar --setup --all` for the install command. Run `gh auth login` if you are signed out.

The module appears only when `gh` is installed, authenticated and able to read notifications. It is hidden, not shown as zero, when the CLI is missing or `gh auth status` fails.

```bash
command -v gh
gh auth status
gh auth refresh -h github.com -s notifications
gh api rate_limit
```

The notifications endpoint needs the `notifications` scope. Re-authenticate with it if `gh auth status` lists a token without that scope, and check that the bar did not start with `-github=false`. A zero count dims the module but keeps it visible, which is normal. When GitHub returns a rate-limit response obar backs off instead of retrying in a loop; wait for the reset shown by `gh api rate_limit` and reopen the card. obar runs one `gh api` command at a time and never reads, passes or logs the token. In the card, mark-all-read sends a PUT request and per-thread mark-read sends PATCH; clearing the work or social feed operates locally until new events arrive.

## AI usage module is hidden

Run `obar --setup --all` for installation instructions. If no accounts are configured, run `ai-usagebar detect` and check `ai-usagebar vendors`.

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

## Multiple outputs

`obar` draws one bar on every connected output, handles hot-plug and unplug automatically, and opens cards on the output you click. Menu and notification-history IPC commands (`obar --menu` and `obar --notify history`) target the focused output reported by the active workspace backend, falling back to the last output the pointer entered and then the first connected output alphabetically. `obar --osd brightness` checks workspace focus and pointer history in the same order, and falls back only when a single output is connected. On multi-monitor setups without workspace focus reporting, move the pointer over an obar bar once so obar knows which output is active. Wallpaper changes always apply across all outputs.

## Reset the configuration

Delete the config file and restart the bar. At startup obar creates a fresh commented `config.toml` with the default minimal module columns and supported settings. A running bar keeps its live state when the file is deleted until it restarts.

```bash
cfg="${XDG_CONFIG_HOME:-$HOME/.config}/obar"
rm "$cfg/config.toml"
pkill -x obar
obar &
```

If a legacy `$cfg/layout.json` is still present, removing only `config.toml` re-imports that legacy file into the new `config.toml` on the next start, while keeping the legacy file intact. For factory defaults remove or move both files. To reset without restarting, save an empty `config.toml` or remove specific non-layout tables and keys: external edits reload automatically and defaults apply to the live bar. To restore the default module layout, remove all four of `modules.left`, `modules.center`, `modules.right` and `modules.hidden` together (removing only one column disables its modules instead of restoring defaults). Missing defaults are seeded on startup. Interactive saves patch the relevant group of settings while preserving unrelated keys and comments, so back up the file first if you want to keep edits.

If an external edit does not apply, check the TOML and the log line starting `obar: settings reload:`. Malformed TOML or an invalid known setting such as `border_radius = 20` is rejected and the previous live state is kept until the file is corrected; there is no `--reload` or `--quit` command. A `-position` flag also keeps overriding `bar.position` on screen for that session.

## Reporting an issue

If none of the above fits, collect these outputs for a bug report. They provide session context without exposing notification contents or tokens.

```bash
obar -version
echo "$WAYLAND_DISPLAY"
echo "$XDG_RUNTIME_DIR"
echo "$DBUS_SESSION_BUS_ADDRESS"
echo "$NIRI_SOCKET"
echo "$SWAYSOCK"
niri msg layers 2>/dev/null || swaymsg -t get_outputs 2>/dev/null
upower --version
powerprofilesctl get 2>/dev/null
fc-match Inter
fc-match "CaskaydiaCove Nerd Font"
```

Include the compositor and version, whether the issue survives an opaque and dim toggle, and which module is affected. Do not paste `gh` tokens, notification bodies or `~/.config/gh/hosts.yml`. Open an issue at [github.com/vyrx-dev/obar/issues](https://github.com/vyrx-dev/obar/issues).

# Extending obar

Modules are compiled into obar. Add a Go renderer, register the module, wire the bar, route input and cards, then rebuild. A `weather` module appears below only as a hypothetical illustration.

To rearrange modules, use the [layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor). For local experiments, follow the [checklist](https://vyrx-dev.github.io/obar/extending.html#checklist) below.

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
// DrawWeather draws a short weather readout in icon, icon+value or text-only mode.
// It returns the drawn ink's left and right edges in physical pixels.
func DrawWeather(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32,
    celsius int, ok bool, mode Mode) (int32, int32) {
    value := "--"
    if ok {
        value = fmt.Sprintf("%d°", celsius)
    }
    return drawModule(canvas, faces, scale, nextLeft, mode,
        '\uf2c9', value, "wx "+value, theme.ModuleForeground)
}
```

Measure gaps from ink using `theme.ModuleTextGap` (14 px), never a fixed box, and leave outer edge alignment to `theme.ModuleEdgeInset` (8 px; workspaces sit flush when first on the left). If the module supports icon+value labels or text-only mode, accept `modules.Mode` and route through `drawModule` (or honor `ModeIcon`, `ModeIconText` and `ModeText` directly). If it draws an icon, use the existing 13 px icon face so the optical size matches the rest of the chain. Never hardcode colours, radii, paddings or durations; tokens come from `internal/theme`.

## 2. Register the schema

Add the lowercase ID in three places in `internal/settings/settings.go`: `ModuleIDs` to establish canonical enum and catalogue order, `DefaultModules()` for its minimal default layout placement and enabled state, and `defaultSection(id)` for a file that names no valid section. Add the ID to `TextModuleIDs` in canonical bar order when it supports text-only and icon+value display modes (`ValidLabelModule` automatically covers every `TextModuleIDs` entry except `volume`).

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

Do not add a new config file or an unnecessary table or key. If a value can be derived from the backend, derive it. If it must persist, add it to the one `config.toml` schema under `internal/settings` and update `SaveViewState`, `SaveModuleDisplay` or a focused save function. Machine-specific overrides belong in CLI flags.

## 3. Wire the bar

In `internal/bar/bar.go`, add the enum constant to `ModuleID` in the same order as `settings.ModuleIDs`, before `NumModules`. `ModuleID.String()` already returns `settings.ModuleIDs[id]` and `moduleID(name)` resolves through the same settings list, so do not maintain a separate string catalogue in `internal/bar/bar.go`.

Add the backend client or getter closure to `bar.Clients` and `Bar`. Sample the module once per frame in `Bar.snapshot(scale, enabled)` into `moduleSnapshot`, so measurement and drawing see identical state. Then draw it in `moduleDraw.drawAtNextLeft`, or special-case the left, center and right section functions only for non-standard placement such as workspaces, media, tray or clock.

Every frame updates a hit box per module in `Bar.boxes[id]`, an `atomic.Int64` packed by `packBox` and unpacked by `unpackBox`. That keeps a click on the module from also starting an empty-bar drag. Expose a hit helper such as `WeatherContains(x, y int32) bool`; `Bar.DragAllowed` already iterates every module box plus the section strip boxes and `TrayContains`, so do not re-implement that check in the input handler.

```go
func (b *Bar) WeatherContains(x, y int32) bool {
    return containsBox(b.box(ModuleWeather).Load(), x, y, b.scale)
}
```

## 4. Route input and cards

In `cmd/obar/`:

- Add the target to `clickTarget` in `text_toggle.go` and resolve it from the hit helper.

- If the module supports icon+value labels or text-only mode, add a case to `displayTargetModule(target)` in `text_toggle.go`. `moduleDisplayTarget(target, button)` then maps `wl.BtnMiddle` to `ValidTextModule` (`modules.text`) and `wl.BtnRight` to `ValidLabelModule` (`modules.labels`) and persists via `SaveModuleDisplay`; never hijack empty-background middle-click (wallpaper picker) or right-click (layout editor).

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

1. **Renderer:** one file, shared right-aligned helpers, `(0, 0)` when hidden, optional `ModeIconText` and `ModeText`.

2. **Schema:** `ModuleIDs`, `DefaultModules`, `defaultSection`, optional `TextModuleIDs`.

3. **Bar:** enum in the same order as `settings.ModuleIDs`, no separate string list because `ModuleID.String()` reads settings, snapshot once per frame, draw, hit box and `Contains` helper.

4. **Input and catalogue:** `clickTarget`, `displayTargetModule` and `moduleDisplayTarget`, pointer and wheel routing, `cardAction` enum plus `cardCommands` entry and `openMenuByName` dispatch branch.

5. **Card and lifecycle:** anchor, `destroyBarMenus`, card demand in `cardDemand` and `moduleLifecycle.plan`, scoped resource release.

6. **Proof:** race tests, settings and layout tests, and an idle benchmark if anything new can wake up.

The verification gates, engineering invariants and testing rules live in [Contributing](https://vyrx-dev.github.io/obar/contributing.html).

# Contributing

Report a bug, test obar on your desktop or help us reduce memory and CPU use.

## Ways to contribute

We’re focusing on fixes, compatibility and resource use. No new features are planned. Share proposals in [Ideas](https://github.com/vyrx-dev/obar/discussions/categories/ideas) before writing code.

- Report a bug with the compositor, version, affected module and whether it survives an opaque and dim toggle. See [Reporting an issue](https://vyrx-dev.github.io/obar/troubleshooting.html#report).

- Improve this documentation or the wiki so the next reader has an easier time.

- Review a pull request for hidden timers, unbounded work, theme drift or missing cleanup.

- Fix a bug, add a regression test or measure idle use before and after an optimization.

## Improve the documentation

The website is plain semantic HTML5, one stylesheet and one small vanilla script under `website/`. There is no framework, build step or third-party request. Update the canonical page you are changing, keep configuration examples aligned with the real defaults in `internal/settings`, then regenerate the Markdown export and run the website checks.

```bash
python3 website/tools/export_docs.py
python3 website/tools/export_docs.py --check
python3 website/tools/check.py
node --check website/assets/site.js
git diff --check
```

See `website/README.md` for the page structure, native screenshots and validation steps.

## When work happens

A visible module or open card creates backend demand on one shared backend. Only changed snapshots repaint; an unchanged snapshot skips the repaint, and a closed card holds zero timers and buffers.

Demand-driven module lifecycle. The volume OSD shares the audio backend, so hiding the volume module keeps audio demand alive for the OSD.

Backend demand comes from both visible layout modules and open cards. A closed menu releases its card-scoped backend, and an unchanged snapshot skips the Wayland commit entirely. The shared audio backend keeps answering the volume OSD even when the volume module is hidden, because the OSD is still a visible consumer.

## Package map

| Path | Responsibility |
| --- | --- |
| `cmd/obar/` | Entry point, CLI flags, IPC server, event loop, module and card wiring. |
| `internal/ipc/` | Unix socket transport with bounded lines, deadlines and one-shot commands. |
| `internal/wl/` | Wayland client, `wl_shm` buffers, `LayerSurface`, seat and pointer routing, `RoundedBlurRects`, blur capability gating and `ext_workspace_manager_v1` tracking. |
| `internal/wl/proto/` | Committed generated bindings for `zwlr_layer_shell_v1`, `ext_background_effect_v1` and `ext_workspace_v1`. |
| `internal/render/` | Canvas, FreeType and fontconfig text, supersampled rounded rects and strokes, easing, ellipsis. |
| `internal/theme/` | Palette, radii, spacing, motion and surface opacity. |
| `internal/bar/` | Per-output bar surface, three-section layout, atomic hit boxes, drag and double-click gestures. |
| `internal/modules/` | One renderer file per bar module. |
| `internal/menu/` | Popup surface, row-list cards, calendar, layout editor and wallpaper carousel. |
| `internal/carousel/` | Shared wallpaper carousel motion, geometry and slot selection (filename filtering lives in `internal/menu/wallpaper.go`). |
| `internal/timer/` | Suspend-aware countdown timer state and duration parser. |
| `internal/osd/` | Lazy brightness and volume capsule, burst coalescing, auto-hide and blur regions. |
| `internal/notify/` | `org.freedesktop.Notifications` daemon, bounded toast model and per-output strips. |
| `internal/settings/` | Atomic, size-bounded reader and writer for `config.toml` with comment-preserving TOML patches, inotify reload and legacy `layout.json` import. |
| `internal/workspaces/` and `internal/workspaces/auto/` | Shared multi-compositor workspace snapshot interface and auto-detection across Niri, Sway and `ext_workspace_manager_v1`. |
| `internal/niri/` and `internal/sway/` | Niri `$NIRI_SOCKET` JSON event stream and Sway `$SWAYSOCK` i3-IPC binary client. |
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

Never hardcode colours, radii, paddings or durations in renderers, cards or modules. Tokens live in `internal/theme/theme.go`. The only runtime configuration overrides for chrome are `bar.border_radius` and `bar.surface_opacity` in `config.toml`. There is no theme file and no configuration DSL; adding one would be a design change, not a feature patch.

### Event-driven idle

Use D-Bus signals, inotify, `poll(2)` or compositor events. Never add a per-module polling loop or an idle timer. If periodic sampling is unavoidable, ride the shared two-second tick in `internal/system`. Closed cards, hidden OSDs and empty notification strips must hold zero timers and zero buffers. An unchanged snapshot must skip the Wayland commit entirely; hidden modules release optional backends unless another visible consumer or open card still needs them.

### Wayland thread safety

`go-wayland`'s client context is not goroutine-safe. Hold `Client.WlLock()` around every request, proxy lookup and buffer-state mutation. Keep `ReadMsg()` outside the lock so a blocking socket read cannot deadlock a handler or the main loop. FreeType calls serialize on `ftMu`.

### Fail quietly, once

A missing optional service hides the module or draws a placeholder and logs once through `sync.Once` or `sync.Map`. A failing backend must never crash the bar. A service that returns later is picked up through its normal event, for example BlueZ through `NameOwnerChanged`.

### Bounds and subprocesses

| Surface | Bound |
| --- | --- |
| IPC socket | `obar-$WAYLAND_DISPLAY.sock`: 4096-byte line cap, at most 16 concurrent handlers, read and write deadlines. |
| `config.toml` | 1 MiB read and write cap, surgical comment-preserving TOML patches, temp file plus `fsync`, rename and parent-directory sync, serialized by `updateMu`. |
| Legacy `layout.json` | 1 MiB read cap during one-time import when `config.toml` is missing; the legacy file is left intact. |
| Subprocesses | Always `exec.CommandContext` with a timeout or deadline; never poll through a shell. |
| External URLs | Only validated `https://github.com/...` URLs, the fixed documentation URL `https://vyrx-dev.github.io/obar/` and the fixed Ko-fi URL `https://ko-fi.com/vyrxx` reach `xdg-open` through one bounded helper. CLI browser flags take no URL argument. |
| Image tools | Absolute paths to ImageMagick, bounded concurrent decodes, tray icon cache capped at 128. |

## Build and test locally

Install the native build packages for your distribution (Go 1.27+ with cgo, a C compiler, `pkg-config`, FreeType, fontconfig and `libxkbcommon` headers) listed on the [Installation](https://vyrx-dev.github.io/obar/installation.html#go) page. Running the full test suite also uses `dbus-daemon` for private session-bus tests, optional `golangci-lint` v2 for linting, and `python3` plus `node` for the website checks.

```bash
git clone https://github.com/vyrx-dev/obar
cd obar
CGO_ENABLED=1 go build -o obar ./cmd/obar
./obar -version
CGO_ENABLED=1 go test -race -count=1 ./...
```

If your environment uses a deep `TMPDIR` path, prefix `TMPDIR=/tmp` so Unix socket fixtures stay within Linux's 108-byte socket path limit. On NixOS or Linux with Nix flakes, enter `nix develop` instead to get the pinned Go 1.27 toolchain, C headers, Wayland protocol tools and fonts (`dbus-daemon` and `golangci-lint` still come from your environment).

## Development guides

Keep changes small, match the surrounding code and follow the package map and invariants above. Run the verification gates below before opening a pull request.

## Verification gates

Run these before opening a pull request. On standard Linux, run them directly once the dependencies above are installed; on Nix, enter `nix develop` or prefix each command with `nix develop --command`.

```bash
gofmt -l cmd internal
CGO_ENABLED=1 go vet ./...
CGO_ENABLED=1 go vet -tags websitecapture ./...
CGO_ENABLED=1 go build ./...
CGO_ENABLED=1 go build -tags websitecapture ./...
TMPDIR=/tmp CGO_ENABLED=1 go test -race -count=1 ./...
golangci-lint run ./...
golangci-lint run --build-tags websitecapture ./...

python3 website/tools/export_docs.py --check
python3 website/tools/check.py
node --check website/assets/site.js
```

To verify real idle memory and CPU usage on your own desktop, stop any running `obar` and run the single self-contained benchmark script. It compiles into a temporary directory, isolates `XDG_CONFIG_HOME`/`XDG_CACHE_HOME`/`XDG_DATA_HOME` so your config is untouched, runs the settle and 60-second idle window, and cleans up automatically:

```bash
./scripts/measure-idle.sh
```

Pass `--bin /path/to/obar` to measure an already-installed binary without compiling (or run inside `nix develop` on NixOS). The script reports first-frame latency, PSS and RSS, process-wide CPU ticks and percent, context switches, thread count, file descriptors and binary size. Idle ticks must not repaint when displayed state is unchanged, including disabled system modules; opening and closing a card ten times must leave RSS flat after the one-time buffer floor with no leaked descriptors or lingering layer surfaces; a hidden OSD and an empty notification strip must hold zero buffers and zero timers.

## Measured resource evidence

These numbers come from separate measured runs on a quiet host with isolated XDG config and cache directories. Treat rows as context for one revision and workload, not as a controlled head-to-head benchmark; do not combine rows from unrelated runs.

| Recorded run | Condition | Idle PSS | CPU | Notes |
| --- | --- | --- | --- | --- |
| `v0.1.0-rc` | `obar` warm idle 60 s (full bar on Niri) | 24.16 MiB | 0.38% | 23 ticks, 21 threads, 17.24 MB binary (12 MB stripped); earlier historical row |
| `v0.1.0` final RC | `obar` warm idle 60 s, IPC and wallpaper restore (Niri) | 24.06 MiB | not recorded | 12 MB stripped |
| Workspace tests | `obar` headless Sway 1.12, native Sway IPC (minimal default layout) | 19.72 MiB | not recorded | isolated headless smoke with active workspace switching |
| Workspace tests | `obar` headless Sway 1.12, `ext_workspace_manager_v1` (minimal default layout) | 19.63 MiB | not recorded | isolated headless smoke with `SWAYSOCK` unset |

The target is under 25 MiB idle PSS for `obar`. The headless Sway tests used the minimal default layout. Your desktop may use more memory.

## Testing rules

- **No host side effects.** Tests never talk to the real session or system bus, the real `gh`, the real `ai-usagebar`, a real screen recorder, or apply wallpapers through `swaybg`.

- **Private D-Bus.** The `internal/mpris`, `internal/bluetooth`, `internal/tray` and `internal/notify` packages spin up an isolated `dbus-daemon` per test and set `DBUS_SESSION_BUS_ADDRESS`. Reuse that pattern.

- **Fake CLI shims.** For `internal/github`, `internal/aiusage` and `internal/wallpaper`, write an executable script into `t.TempDir()`, prepend it to `PATH` and feed golden JSON or image fixtures.

- **Short socket paths.** Linux `sun_path` is capped at 108 bytes. Use `testutil.ShortTempDir(t)` from `internal/testutil` for IPC, `$NIRI_SOCKET`, `$SWAYSOCK` and private D-Bus sockets.

- **Deterministic rendering.** Test the canvas, `wl.RoundedBlurRects`, OSD, notifications and menu directly on in-memory `[]byte` buffers. Assert both opaque and dimmed regions at scale 1 and 2.

- **Race safety.** Tests run under `-race`. Guard shared fake state with atomics or a mutex and stop every timer and goroutine in `t.Cleanup`.

For live visual checks use the live session only. Never launch a nested compositor or a second Niri instance, do not overwrite the running binary or the user's `config.toml`, and use a temporary `XDG_CONFIG_HOME`. Capture crops into `/tmp`, not the repository, and restore the original bar process in a trap if you stopped it.

## Licensing and attribution

obar is MIT licensed. The root `LICENSE` carries obar's own notice: `Copyright (c) 2026 vyrx-dev`.

- Adapted third-party code keeps its own verbatim license under `LICENSES/` and is indexed in `NOTICE`. Never fold an upstream notice into the root `LICENSE`.

- The low-level Wayland plumbing (`internal/wl`) and canvas and FreeType plumbing (`internal/render`) are adapted from **wlbar** v1.5.1, MIT, Copyright (c) 2026 Daniel Vigh: `LICENSES/wlbar-MIT.txt`.

- The generated layer-shell binding retains the `wlr-layer-shell-unstable-v1` permission notice: `LICENSES/wlr-layer-shell-unstable-v1.txt`.

- The generated background-effect binding retains the `ext-background-effect-v1` MIT notice: `LICENSES/ext-background-effect-v1-MIT.txt`.

- The generated workspace binding retains the `ext-workspace-v1` permission notice: `LICENSES/ext-workspace-v1.txt`.

- The vendored `xdg-output-unstable-v1` XML and generated binding retain the permission notice in `LICENSES/xdg-output-unstable-v1.txt`.

- The documentation website ships no bundled fonts; it uses the installed system sans and mono stacks.

- Third-party Go modules are listed in `go.mod` and their own licenses apply to their packages.

- Never copy GPL-3.0 code into the repository. GPL-3.0 projects may be read as architectural references only.

If a change adds a runtime tool or Go module, update `DEPENDENCIES.md` as well. If it adapts code, add the license text and a `NOTICE` entry in the same change.

## Pull request workflow

AI assistance is welcome. If you used it, name the tool and model when known, explain what it helped with and say how you tested the result. Otherwise, write “None” in the disclosure. Review every change and be ready to explain it.

1. **Work on a feature or fix branch.** Keep the change focused and use plain imperative commit messages without generated-by or co-author trailers.

2. **Update the record.** Keep `DEPENDENCIES.md` current, add or update tests next to the code, and update the README or documentation when user-visible behavior changes.

3. **Run the gates.** Run formatting, vet, build, race tests and lint, plus the website checks for documentation edits, and measure idle if the change can wake the process.

4. **Open a pull request.** Describe the user-visible behavior and the invariant it respects, and link the issue if there is one. Reviewers look for hidden timers, unbounded work and theme drift before style.

Documentation corrections, real-desktop compositor reports, hermetic tests for existing backends, missing-glyph fallbacks and small card accessibility fixes are welcome. New feature proposals belong in [Ideas](https://github.com/vyrx-dev/obar/discussions/categories/ideas) before opening a pull request.
