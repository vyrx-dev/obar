# A Wayland bar for minimalists.

**obar** is a standalone Wayland status bar written in Go. It draws directly to Wayland with FreeType, without GTK, Qt or a web runtime.

**Early alpha · 0.1.2** Configuration, commands and IPC may change before 1.0. [Testing status](https://vyrx-dev.github.io/obar/index.html#planned).

[Explore modules](https://vyrx-dev.github.io/obar/modules.html#anatomy)

[Watch the obar walkthrough](https://vyrx-dev.github.io/obar/assets/obar.mp4)

One native Wayland binary with a [built-in layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor), interactive cards, notifications and OSD.

## What stays running?

- **Single binary:** bar, cards, layout editor, wallpaper picker, notification daemon and OSD in one Go executable.

- **Event-driven:** hide CPU, memory and disk and close their menus, and obar stops those checks until you open them again. The volume OSD still works when the speaker icon is hidden ([backend architecture](https://vyrx-dev.github.io/obar/contributing.html#architecture)).

- **Hot-reload TOML:** edit `${XDG_CONFIG_HOME:-$HOME/.config}/obar/config.toml` or arrange modules in the built-in layout editor.

- **Low memory:** measured at **24.06 MiB** warm idle PSS on Niri (`v0.1.0` final RC) and under **20 MiB** on headless Sway with the minimal default layout ([measurements](https://vyrx-dev.github.io/obar/contributing.html#benchmarks)).

## Alpha testing

Niri and Sway have been tested hands-on on real desktops. Other compositors and display scales are still being verified.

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

No new features are planned. Focus is on reliability and low resource use; share suggestions in [Ideas](https://github.com/vyrx-dev/obar/discussions/categories/ideas).

Sponsored by

[Your brand here This slot is open · Contact me](mailto:theamit.969@gmail.com?subject=Sponsoring%20obar)

[Your brand here This slot is open · Contact me](mailto:theamit.969@gmail.com?subject=Sponsoring%20obar)

[Your brand here This slot is open · Contact me](mailto:theamit.969@gmail.com?subject=Sponsoring%20obar)

[Your brand here This slot is open · Contact me](mailto:theamit.969@gmail.com?subject=Sponsoring%20obar)

## Support obar

One of the best ways to support me is simply to use OBAR, share your experience, and tag me!

[Report a bug](https://github.com/vyrx-dev/obar/issues) · [Improve the docs](https://vyrx-dev.github.io/obar/contributing.html#documentation)

Thanks for giving obar a little space on your desktop. :)

# Installation

Install a prebuilt package or build from source, check optional services, then launch `obar` from your compositor.

## Requirements

Any Linux Wayland compositor with `zwlr_layer_shell_v1`. Workspaces auto-detect Niri (`$NIRI_SOCKET`), Sway (`$SWAYSOCK`) and `ext_workspace_manager_v1`. Fallback subsets of Inter and CaskaydiaCove Nerd Font are bundled; system fonts take priority when installed.

## Package availability

### Available

- [x] Nix flake (`github:vyrx-dev/obar`)

- [x] Go (`go install`)

- [x] Build from source (Linux)

- [x] Arch AUR (`obar-bin`)

### Planned repositories

- [ ] Nixpkgs

- [ ] Fedora COPR

- [ ] Debian / Ubuntu APT repository

## Quick install

Download `.tar.gz`, `.deb`, `.rpm` or `.pkg.tar.zst` from [GitHub Releases](https://github.com/vyrx-dev/obar/releases), or install via AUR or Nix:

```bash
yay -S obar-bin
```

### Nix flake

```bash
nix profile install github:vyrx-dev/obar
```

## Build from source

Needs Go 1.27+ with cgo, a C compiler, `pkg-config`, FreeType, fontconfig and `libxkbcommon` headers.

```bash
sudo pacman -S --needed go base-devel pkgconf freetype2 fontconfig libxkbcommon
```

```bash
sudo apt install build-essential pkg-config libfreetype-dev libfontconfig-dev fontconfig libxkbcommon-dev
```

Install Go 1.27+ from [go.dev/dl](https://go.dev/dl/) if your distribution ships an older Go.

```bash
sudo dnf install golang gcc pkgconf-pkg-config freetype-devel fontconfig-devel fontconfig libxkbcommon-devel
```

```bash
sudo zypper install go gcc pkg-config freetype2-devel fontconfig-devel fontconfig libxkbcommon-devel
```

```bash
CGO_ENABLED=1 go install github.com/vyrx-dev/obar/cmd/obar@latest
```

Ensure `GOBIN` (or `~/go/bin`) is on your compositor's `PATH`.

## Check dependencies

Run `obar --setup` (or `obar --setup --all` for disabled modules) to check fonts and optional tools without changing your config.

## Launch obar

Start `obar` from your compositor so it inherits your Wayland and D-Bus session.

### Niri

```kdl
spawn-at-startup "obar"
```

### Hyprland and Sway

```lua
hl.on("hyprland.start", function()
    hl.exec_cmd("obar")
end)
```

On Hyprland before 0.55, use `exec-once = obar` in `hyprland.conf`.

```bash
exec obar
```

## First steps

- Right-click empty bar space to open the [layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor); middle-click empty space for the wallpaper picker.

- Double-click empty bar space to switch between translucent and opaque; drag empty space between the top and bottom edges.

- Click the clock for the calendar, middle-click for the timer, or right-click for Notification Center.

## Optional runtime tools

Install only what you use. Missing tools hide their module or show a placeholder.

| Feature | Requires |
| --- | --- |
| Audio & OSD | PipeWire + WirePlumber (`wpctl`, `pactl`) |
| Media & tray | Session D-Bus, any MPRIS player, StatusNotifierItem apps |
| Wi-Fi & Bluetooth | NetworkManager, BlueZ |
| Battery & power | UPower; optional `powerprofilesctl` for power modes |
| Wallpapers | `swaybg` to apply; optional ImageMagick for faster thumbnails |
| Recording | `gpu-screen-recorder`, `wf-recorder` or `wl-screenrec` |
| GitHub & AI | `gh` (`gh auth login` with `notifications` scope), `ai-usagebar` (`ai-usagebar detect`) |
| Links | `xdg-open` (`xdg-utils`) |

# Configuration

Edit `${XDG_CONFIG_HOME:-$HOME/.config}/obar/config.toml` and save to apply live. Invalid edits keep the previous config running.

## Example config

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

## Layout editor

Right-click empty bar space or run `obar --menu layout` to drag modules across columns or toggle them on and off. Changes save straight to `config.toml` while keeping your comments intact.

![Layout editor card with Left, Center and Right columns of modules.](assets/screenshots/menu-layout.png)

### Module lists

Place enabled IDs from the [module list](https://vyrx-dev.github.io/obar/modules.html#reference) in `modules.left`, `modules.center` or `modules.right`. Omit an ID to hide it. Use `modules.labels` (or right-click) to show values beside icons, and `modules.text` (or middle-click) for text-only labels.

## Mouse shortcuts

| Gesture | Action |
| --- | --- |
| Right-click empty bar | Open layout editor |
| Middle-click empty bar | Open wallpaper picker |
| Drag empty bar | Move between top and bottom edge |
| Double-click empty bar | Toggle translucent / opaque |
| Right-click icon module | Show value beside icon (`modules.labels`) |
| Middle-click icon module | Switch to text-only (`modules.text`) |
| Middle-click workspaces / tray / media | Toggle pills/numbers, tray drawer, or compact media |
| Left / middle / right-click clock | Calendar / timer / Notification Center |
| Right-click media or volume | Play/pause or mute |

## Settings

### Bar and overlays

| Key | Values | Default |
| --- | --- | --- |
| `bar.position` | `"bottom"`, `"top"` | `"bottom"` |
| `bar.surface_opacity` | `"dim"`, `"opaque"` | `"dim"` |
| `bar.border_radius` | `0`..`16` | `0` |
| `bar.workspace_style` | `"pills"`, `"numbers"` | `"pills"` |
| `bar.tray_mode` | `"drawer"`, `"normal"` | `"drawer"` |
| `overlays.notify_position` | `"auto"`, `"top"`, `"bottom"` | `"auto"` |
| `overlays.osd_position` | `"auto"`, `"top"`, `"bottom"` | `"auto"` |

### Modules

| Key | Default | Notes |
| --- | --- | --- |
| `modules.left` | `["updates", "workspaces"]` | Left-aligned modules |
| `modules.center` | `["media"]` | Centered modules |
| `modules.right` | `["recording", "tray", "bluetooth", "wifi", "volume", "battery", "clock"]` | Right-aligned modules |
| `modules.labels` | `[]` | Icon + value: `cpu`, `memory`, `disk`, `ai`, `github`, `wifi`, `battery`, `bluetooth`, `updates` |
| `modules.text` | `[]` | Text-only: same nine plus `volume` |
| `modules.hidden` | omitted | Optional `"section:id"` memory for hidden moved modules |

### Media, timer, disk and wallpaper

| Key | Default | Notes |
| --- | --- | --- |
| `media.player` | `""` | Preferred MPRIS player (empty = automatic) |
| `media.compact` | `false` | Show headphones icon without track title |
| `timer.progress` | `true` | Show countdown line along the bar edge |
| `disk.paths` | `~/Downloads`, `~/Desktop`, `~/Music`, `~/Pictures`, `~/Videos` | Up to 6 paths; `[]` skips folder scan |
| `wallpaper.dir` | `<XDG Pictures>/Wallpapers` | Scanned directory; override with `-wallpaper-dir` |

## Overlay placement

`"auto"` places notifications and the OSD on the edge opposite the bar. Pinning either one to the bar's edge automatically clears the bar height and margin.

## Transparency and blur

`bar.surface_opacity = "dim"` lowers only the base fill to 0.85 while keeping text and icons crisp. Compositor blur rules and the [render pipeline diagram](https://vyrx-dev.github.io/obar/blur.html#render-pipeline) live in [Blur & transparency](https://vyrx-dev.github.io/obar/blur.html) ([namespaces](https://vyrx-dev.github.io/obar/blur.html#namespaces), [Niri](https://vyrx-dev.github.io/obar/blur.html#niri), [Hyprland](https://vyrx-dev.github.io/obar/blur.html#hyprland)).

## Reload and defaults

Saving `config.toml` reloads immediately via `inotify` ([backend architecture](https://vyrx-dev.github.io/obar/contributing.html#architecture)). There are no `transparent`, `opacity` or `blur` TOML keys, and no public `--reload` or `--quit` commands. To reset to defaults, back up and remove `config.toml` (plus any legacy `layout.json` so it is not re-imported), then restart obar from your compositor.

## Default config.toml

**Show complete default file**

```toml
[bar]
position = "bottom"
surface_opacity = "dim"
border_radius = 0
workspace_style = "pills"
tray_mode = "drawer"

[overlays]
notify_position = "auto"
osd_position = "auto"

[modules]
left = ["updates", "workspaces"]
center = ["media"]
right = ["recording", "tray", "bluetooth", "wifi", "volume", "battery", "clock"]
labels = []
text = []

[media]
player = ""
compact = false

[timer]
progress = true

[disk]
paths = ["~/Downloads", "~/Desktop", "~/Music", "~/Pictures", "~/Videos"]

[wallpaper]
dir = "~/Pictures/Wallpapers" # resolved from XDG Pictures by default
```

See [flags](https://vyrx-dev.github.io/obar/commands.html#flags) and [IPC commands](https://vyrx-dev.github.io/obar/commands.html#ipc).

# Modules

Enable or move any module in `config.toml` or by right-clicking empty bar space to open the [layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor).

## The bar

![obar top bar with workspaces on the left, playing media in the center and system controls on the right.](assets/screenshots/bar.png)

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

- [`wallpaper`](https://vyrx-dev.github.io/obar/modules.html#module-wallpaper)

## Workspaces and media

### `workspaces`

Click or scroll to switch workspaces (on `ext_workspace_manager_v1`, requires the compositor's `Activate` capability). Middle-click to switch between `"pills"` and `"numbers"`, or set `bar.workspace_style` in `config.toml`.

**Requires:** Niri (`$NIRI_SOCKET`), Sway (`$SWAYSOCK`) or a compositor advertising `ext_workspace_manager_v1`.

### `media`

Click for player controls and cover art, right-click to play/pause, or middle-click for icon-only mode (`media.compact = true`). Pin a player in the card or via `media.player`.

**Requires:** session D-Bus and any MPRIS player (Spotify, browsers, `mpd-mpris`, `mpv-mpris`).

![Media card showing cover art, track progress and transport controls.](assets/screenshots/menu-media.png)

## Recording and tray

### `recording`

Appears while a supported screen recorder is running; click the red dot to stop it cleanly, or set `OBAR_RECORD_CMD` to override the stop action while recording is active.

**Requires:** `gpu-screen-recorder`, `wf-recorder` or `wl-screenrec`.

### `tray`

Set `bar.tray_mode` to `"drawer"` (expand on hover) or `"normal"` (always visible), or middle-click the tray to toggle. Pass `-tray-show-passive` to include passive icons.

**Requires:** session D-Bus (StatusNotifierItem + dbusmenu).

## System and usage

### `updates`

Shows your distro icon and tracks days since the last system upgrade. Right-click to show the age beside the icon (`modules.labels`) or middle-click for text mode (`modules.text`).

**Requires:** no external tools; reads native NixOS, Arch, Debian/Ubuntu, Fedora, Void or openSUSE upgrade logs.

![Updates card showing NixOS revision date and recent generations.](assets/screenshots/menu-updates.png)

### `cpu`

Add `"cpu"` in `config.toml` or toggle it in the layout editor. Right-click for icon + percentage (`modules.labels`), middle-click for text-only (`modules.text`).

**Requires:** no external tools (reads `/proc` and sysfs hwmon).

![CPU card showing total load, per-core bars, temperature and top processes.](assets/screenshots/menu-cpu.png)

### `memory`

Add `"memory"` in `config.toml` or toggle it in the layout editor. Right-click for icon + GiB (`modules.labels`), middle-click for text-only (`modules.text`).

**Requires:** no external tools (reads `/proc/meminfo`).

![Memory card showing RAM, swap and top memory processes.](assets/screenshots/menu-memory.png)

### `disk`

Add `"disk"` in `config.toml` or toggle it in the layout editor. Configure up to six folders in `disk.paths` (or set `disk.paths = []` to skip folder scanning).

**Requires:** no external tools.

![Disk card showing root usage meter and top configured folders.](assets/screenshots/menu-disk.png)

### `ai`

Add `"ai"` in `config.toml` or toggle it in the layout editor. Right-click for icon + percentage, middle-click for text-only.

**Requires:** `ai-usagebar` on `PATH` with accounts set up via `ai-usagebar detect`.

![AI usage card showing Codex, Antigravity and OpenCode Go quota bars across rolling, weekly and monthly windows.](assets/screenshots/menu-ai.png)

### `github`

Add `"github"` in `config.toml` or toggle it in the layout editor. Right-click for unread count beside the icon; pass `-github=false` to disable for a session.

**Requires:** `gh` signed in with the `notifications` scope (`gh auth login`) and `xdg-open` to open links.

![GitHub card showing Notifications, PRs and Issues and Social tabs.](assets/screenshots/menu-github.png)

## Connectivity and audio

### `bluetooth`

Click to toggle power, pair or connect devices. Right-click to show the connected device name beside the icon (`modules.labels`).

**Requires:** BlueZ (`bluetoothd`) on the system D-Bus.

![Bluetooth card showing connected earbuds and available devices.](assets/screenshots/menu-bluetooth.png)

### `wifi`

Click to scan, connect, enter WPA passwords or forget networks. Right-click to show the SSID beside the icon (`modules.labels`).

**Requires:** NetworkManager on the system D-Bus.

![Wi-Fi card showing connected and available networks.](assets/screenshots/menu-wifi.png)

### `volume`

Click for output, input and per-app controls, scroll to adjust volume, right-click to mute, or middle-click for text mode (`modules.text`).

**Requires:** PipeWire + WirePlumber (`wpctl` and `pactl`).

![Volume card with output, input and per-application sliders.](assets/screenshots/menu-volume.png)

## Battery and clock

### `battery`

Click for charge level, power profiles and charge limits. Right-click for icon + percentage (`modules.labels`), middle-click for text mode. See [Battery & power](https://vyrx-dev.github.io/obar/battery-power.html) for [profiles](https://vyrx-dev.github.io/obar/battery-power.html#profiles), [charge thresholds](https://vyrx-dev.github.io/obar/battery-power.html#threshold), [udev rules](https://vyrx-dev.github.io/obar/battery-power.html#udev) and [verification](https://vyrx-dev.github.io/obar/battery-power.html#verify).

**Requires:** UPower; optional `powerprofilesctl` for power modes.

![Battery menu showing 78% charge, Balanced power mode and 80% charge limit.](assets/screenshots/menu-battery.png)

### `clock`

Left-click for the calendar, middle-click for the countdown timer (set `timer.progress = false` to hide the progress line), or right-click for the Notification Center.

**Requires:** no external tools.

![Monthly calendar card.](assets/screenshots/menu-calendar.png)

![Countdown timer card with pause and cancel controls.](assets/screenshots/menu-timer.png)

## Wallpaper picker

### `wallpaper`

Middle-click empty bar space or run `obar --wall` to search and apply images from `wallpaper.dir` (resolves `<XDG Pictures>/Wallpapers`; override with `-wallpaper-dir`).

**Requires:** `swaybg` to apply wallpapers; optional ImageMagick for faster thumbnails.

# Commands

Session flags and one-shot IPC commands for compositor keybinds.

## Flags

| Flag | Effect |
| --- | --- |
| `-version` | Print version and exit |
| `--setup [--all]` | Check optional tools and exit without changing config |
| `--wiki [section]` | Open docs (`setup`, `services`, `fonts`, `ai`, `github`) |
| `--support` | Open Ko-fi support page |
| `-position top\|bottom` | Override bar edge for this session |
| `-opacity opaque\|dim` | Override surface opacity for this session |
| `-margin N` | Edge gap in logical pixels |
| `-tray-show-passive` | Show passive tray items |
| `-github=false` | Hide the GitHub module |
| `-wallpaper-dir PATH` | Override scanned wallpaper directory (repeatable) |

## IPC commands

Sent over `$XDG_RUNTIME_DIR/obar-$WAYLAND_DISPLAY.sock` to the running bar ([backend architecture](https://vyrx-dev.github.io/obar/contributing.html#architecture)). Cards open even when their bar module is hidden. There is no `--osd volume` command.

### Menus

```bash
obar --menu
obar --menu wifi
obar --menu layout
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

`workspaces`, `recording` and `tray` do not have standalone cards.

### Bar, notifications, wallpaper and OSD

```bash
obar --bar toggle          # show | hide | toggle
obar --notify history      # open Notification Center
obar --notify dismiss-all  # close active toasts
obar --notify restore      # restore newest retained history entry
obar --notify dnd toggle   # on | off | toggle
```

```bash
obar --wall open           # open | next | prev | random | set <index>
obar --wall next
obar --osd brightness 75   # display brightness reading (0..100)
```

## Keybindings

```kdl
binds {
    Mod+Shift+M { spawn "obar" "--menu" "media"; }
    Mod+Shift+N { spawn "obar" "--notify" "history"; }
    Mod+Shift+W { spawn "obar" "--wall" "random"; }
    Mod+Shift+H { spawn "obar" "--bar" "toggle"; }
}
```

```lua
hl.bind("SUPER + SHIFT + M", hl.dsp.exec_cmd("obar --menu media"))
hl.bind("SUPER + SHIFT + N", hl.dsp.exec_cmd("obar --notify history"))
hl.bind("SUPER + SHIFT + W", hl.dsp.exec_cmd("obar --wall random"))
hl.bind("SUPER + SHIFT + H", hl.dsp.exec_cmd("obar --bar toggle"))
```

```plain
bindsym $mod+Shift+m exec obar --menu media
bindsym $mod+Shift+n exec obar --notify history
bindsym $mod+Shift+w exec obar --wall random
bindsym $mod+Shift+h exec obar --bar toggle
```

# Blur & transparency

Double-click empty bar space to toggle between translucent (`dim`) and solid (`opaque`). Your compositor handles the blur behind it.

## Translucent mode

`dim` is the default and lowers only the base fill to 0.85 while keeping text, icons and borders opaque. When a compositor advertises `ext_background_effect_v1` blur, obar submits rounded per-shape blur regions so corners never halo.

```toml
[bar]
surface_opacity = "dim" # or "opaque"
```

## Render & Wayland surfaces

obar paints directly to shared memory with zero GTK, Qt, QML or EGL dependencies. Click the diagram to inspect the rendering, locking and blur path full-size (see [backend architecture](https://vyrx-dev.github.io/obar/contributing.html#architecture) for how events trigger repaints).

![Hand-drawn architecture diagram of the OBAR rendering pipeline: Surface painters and FreeType (ftMu) draw onto an ARGB8888 canvas, which writes pixels into wl_shm buffers inside a dashed WlLock() boundary alongside zwlr_layer_shell_v1 and Rounded blur; those commit to the Wayland compositor, which returns events through ReadMsg() outside WlLock() back to Surface painters as frame and input callbacks.](assets/diagrams/render-pipeline.webp)

- **Surface painters & FreeType (ftMu):** Each visible surface (`obar` bar, `obar-menu`, `obar-osd`, `obar-notify`) paints only when invalidated. All FreeType calls serialize on `ftMu` using cached font faces loaded lazily per scale.
- **ARGB8888 canvas:** `internal/render` writes premultiplied BGRA pixels directly over the mapped shared-memory buffer with 4x4 supersampled rounded corners and strokes, avoiding per-pixel heap allocations.
- **WlLock() boundary:** Every `go-wayland` request and proxy lookup holds `Client.WlLock()`: picking a free double-buffered `memfd_create` `wl_shm` slot, updating `zwlr_layer_shell_v1` anchors/margins/exclusive zones and attaching optional `ext_background_effect_v1` rounded blur regions.
- **ReadMsg() return path:** The Wayland dispatch goroutine keeps blocking `ReadMsg()` outside `WlLock()`, routing compositor frame/release callbacks and pointer/keyboard input back to the surfaces and main loop without stalling requests.

## Layer namespaces

Blur only these four exact namespaces (never a broad `^obar` prefix, which also blurs the invisible click catcher `obar-menu-catcher` and `obar-drag-preview`):

- `^obar$`, `^obar-menu$`, `^obar-osd$`, `^obar-notify$`

## Niri

Verified on Niri 26.04+:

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

## Hyprland

Hyprland 0.55+ uses Lua in `~/.config/hypr/hyprland.lua` (untested locally):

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

On Hyprland 0.53 and 0.54 (`hyprland.conf`), use `layerrule = blur on, match:namespace ^obar$` with `xray` and `ignore_alpha 0.1` for each exact namespace.

## Avoid compositor opacity

**Do not set compositor opacity on obar.** It fades text and borders and ignores obar's rounded blur regions. Use `bar.surface_opacity` or double-click empty bar space instead.

# Notifications & OSD

Built-in `org.freedesktop.Notifications` daemon plus a transient brightness and volume OSD.

## Notifications

Stop any other notification daemon so obar can own `org.freedesktop.Notifications`. Holds up to 4 visible toasts, 20 active entries and 30 history entries (hover pauses expiry; critical toasts stay until dismissed by default unless a client sets a positive timeout).

![Two settled notifications.](assets/screenshots/notification-strip.png)

- **Notification Center & DND:** right-click the clock (or run `obar --notify history`) to view recent history, clear all or toggle Do Not Disturb.

- **Native toasts:** audio device switches, power-profile changes, wallpaper applies, GitHub activity and finished timer alarms post automatically (timer alarms bypass DND).

## Brightness and volume OSD

Shows automatically when laptop backlight (`/sys/class/backlight`) or PipeWire volume changes, even if the volume module is hidden ([backend architecture](https://vyrx-dev.github.io/obar/contributing.html#architecture), [surface pipeline](https://vyrx-dev.github.io/obar/blur.html#render-pipeline)). Volume supports amplification up to 200%.

![Five OSD capsule states: volume 60%, brightness 60%, muted 60%, volume 0% and amplified 200%.](assets/screenshots/osd-states.png)

### External monitors

For DDC/CI monitors controlled by `ddcutil`, pass the new percentage to `obar --osd brightness`:

```bash
ddcutil setvcp 10 + 10 &&
  ddcutil -t getvcp 10 |
  awk '$1 == "VCP" && $2 == "10" && $3 == "C" && $5 > 0 {print int(100 * $4 / $5 + 0.5)}' |
  xargs -r obar --osd brightness
```

## Placement and commands

```toml
[overlays]
notify_position = "auto" # "auto", "top" or "bottom"
osd_position = "top"
```

```bash
obar --notify history
obar --notify dismiss-all
obar --notify restore
obar --notify dnd toggle
```

# Battery & power

Event-driven UPower monitoring, optional power profiles and hardware charge limits.

## Overview

Battery state comes from UPower D-Bus signals with no polling loop. Left-click the battery module to view charge, switch power profiles (optional `powerprofilesctl`) and set a charge limit on supported laptops.

![Battery menu showing 78% charge, Balanced power mode and 80% charge limit.](assets/screenshots/menu-battery.png)

## Power profiles

Uses `power-profiles-daemon` (`powerprofilesctl`). If absent, the profile section hides and the rest of the card still works.

## Charge limits

obar prefers a writable `/sys/class/power_supply/BAT*/charge_control_end_threshold` file (offering `60%`, `80%` and `100%`) and falls back to UPower 1.90.5+ `EnableChargeThreshold(bool)`.

| Backend | Control shown |
| --- | --- |
| Writable sysfs threshold | 60%, 80%, 100% |
| UPower with a known hardware limit | Hardware limit and 100% |
| UPower with an unknown hardware limit | `limit` and `full` |
| Readable threshold without a writable backend | Read-only status |
| Unsupported hardware | Hidden |

### Allow writing sysfs with udev

If your laptop exposes `charge_control_end_threshold` owned by `root`, grant your group write access (replace `wheel` with your group if different). This udev rule changes permissions only and does not set a fixed boot charge limit.

**udev rule (standard Linux and NixOS)**

```udev
SUBSYSTEM=="power_supply", KERNEL=="BAT*", ACTION=="add|change", \
  ATTR{charge_control_end_threshold}=="*", \
  RUN+="/bin/chgrp wheel /sys/class/power_supply/%k/charge_control_end_threshold", \
  RUN+="/bin/chmod g+w /sys/class/power_supply/%k/charge_control_end_threshold"
```

```bash
sudo udevadm control --reload-rules
sudo udevadm trigger --action=add --subsystem-match=power_supply --sysname-match='BAT*'
```

```nix
services.udev.extraRules = ''
  SUBSYSTEM=="power_supply", KERNEL=="BAT*", ACTION=="add|change", \
    ATTR{charge_control_end_threshold}=="*", \
    RUN+="${pkgs.coreutils}/bin/chgrp wheel /sys/class/power_supply/%k/charge_control_end_threshold", \
    RUN+="${pkgs.coreutils}/bin/chmod g+w /sys/class/power_supply/%k/charge_control_end_threshold"
'';
```

## Check your machine

```bash
upower --version
ls -l /sys/class/power_supply/BAT0/charge_control_end_threshold
powerprofilesctl list
```

# Troubleshooting

Start with `obar --setup --all` to check fonts, D-Bus services and optional tools.

## Bar or module missing

Fresh installs keep `cpu`, `memory`, `disk`, `ai` and `github` off by default. Right-click empty bar space to turn them on in the [layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor). Stop any other bar occupying the same edge.

## Missing glyphs or wrong fonts

obar embeds subsets of Inter and CaskaydiaCove Nerd Font. Install full system fonts for extra scripts, or set `OBAR_INTER_FONT_DIR` / `OBAR_NERD_FONT_DIR` before launch.

```bash
obar --setup
fc-match "Inter"
fc-match "CaskaydiaCove Nerd Font"
```

## Workspaces missing

Launch obar from your compositor so it inherits `$NIRI_SOCKET` or `$SWAYSOCK`. On other compositors, check that `ext_workspace_manager_v1` is advertised:

```bash
echo "NIRI_SOCKET=$NIRI_SOCKET SWAYSOCK=$SWAYSOCK"
wayland-info 2>/dev/null | grep -F ext_workspace_manager_v1
```

## Notifications do not appear

Only one process can own `org.freedesktop.Notifications`. Stop any other notification daemon (such as `mako`, `dunst` or `swaync`) and restart obar, or check Do Not Disturb with `obar --notify dnd`.

```bash
busctl --user status org.freedesktop.Notifications
```

## Blur halo or frosted full screen

Anchor your compositor blur rules to the four exact namespaces (`^obar$`, `^obar-menu$`, `^obar-osd$`, `^obar-notify$`) so `obar-menu-catcher` is never blurred, and remove any compositor `opacity` rule. See [Blur & transparency](https://vyrx-dev.github.io/obar/blur.html).

## Charge limit permission denied

Writable sysfs gives `60% | 80% | 100%`; UPower 1.90.5+ gives a two-choice control (hardware limit and `100%`, or `limit` and `full`) via `EnableChargeThreshold(bool)`. Add the udev rule in [Battery & power](https://vyrx-dev.github.io/obar/battery-power.html#udev) if sysfs is not group-writable, or verify your active session and PolicyKit agent if UPower denies the change.

## GitHub module hidden

Requires an authenticated `gh` CLI with the `notifications` scope (and not started with `-github=false`):

```bash
gh auth status
gh auth refresh -h github.com -s notifications
```

## AI usage unavailable

Requires `ai-usagebar` on the compositor session's `PATH` with configured accounts:

```bash
ai-usagebar detect
ai-usagebar usage --json | head -c 400
```

## Tray icons missing

Passive tray items are hidden by default; start with `-tray-show-passive` to include them. Check active items with `busctl --user list | grep StatusNotifier`.

## Multiple outputs

Menu and notification-history commands target the focused output reported by the workspace backend, falling back to the last output your pointer entered. `obar --bar` applies across all outputs, and wallpaper changes apply across all outputs.

## Reset configuration

Back up and remove `config.toml` (and any legacy `layout.json` so it is not re-imported), then restart obar from your compositor:

```bash
cfg="${XDG_CONFIG_HOME:-$HOME/.config}/obar"
rm -f "$cfg/config.toml" "$cfg/layout.json"
```

## Report a bug

Include `obar -version`, your compositor version, display resolution/scale and `obar --setup` output when filing an issue on [GitHub](https://github.com/vyrx-dev/obar/issues).

# Extending obar

Modules are compiled into obar in Go; there is no runtime plugin API so the event loop, idle memory and failure boundaries stay predictable.

## Where a module lives

| Layer | Path | Role |
| --- | --- | --- |
| Renderer | `internal/modules/<name>.go` | Draw icon/text and return ink bounds, or `(0, 0)` when hidden. |
| Schema | `internal/settings/settings.go` | Register ID in `ModuleIDs`, `DefaultModules()`, `defaultSection` and optional `TextModuleIDs`. |
| Bar | `internal/bar/bar.go` | Add enum matching `settings.ModuleIDs` (`ModuleID.String()` reads it directly; do not maintain a separate string catalogue), snapshot, draw and hit box. |
| Input & cards | `cmd/obar/` | Wire click target, `cardAction` / `cardCommands` / `cardActionForName` / `openMenuByName`, and demand in `cardDemand()` + `moduleLifecycle.plan`. |
| Backend | `internal/<name>/` | Optional event-driven D-Bus, inotify, `poll(2)` or bounded CLI client. |

## Hypothetical example

A hypothetical `weather` renderer using the shared helpers in `internal/modules/text.go`:

```go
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

## Checklist

1. Add the ID to `settings.ModuleIDs`, `DefaultModules()`, `defaultSection` and optional `TextModuleIDs`.

2. Add the matching enum, snapshot, draw call and hit-box helper in `internal/bar/bar.go`.

3. Wire clicks, `cardAction`, `cardCommands`, `cardActionForName`, `openMenuByName`, `cardDemand()` and `moduleLifecycle.plan` in `cmd/obar/`.

4. Keep backends event-driven (or on the shared `internal/system` tick), skip unchanged repaints and release closed-card resources.

5. Add hermetic `-race` tests (private `dbus-daemon` or fake CLI shims, never host services) and check idle PSS with `scripts/measure-idle.sh`.

See [Backend architecture](https://vyrx-dev.github.io/obar/contributing.html#architecture), [Render & Wayland surfaces](https://vyrx-dev.github.io/obar/blur.html#render-pipeline) and [Contributing](https://vyrx-dev.github.io/obar/contributing.html) for invariants and verification commands.

# Contributing

Bug fixes, compositor reports, docs improvements and resource optimizations are welcome. Discuss new features in [Ideas](https://github.com/vyrx-dev/obar/discussions/categories/ideas) first.

## Core invariants

- **Single theme source:** keep colours, radii, spacing and durations in `internal/theme/theme.go`.

- **Event-driven idle:** use D-Bus signals, inotify, `poll(2)` or compositor events. No per-module polling loops; closed cards, hidden OSDs and empty notification strips hold zero timers and zero buffers; unchanged snapshots skip repaints.

- **Wayland thread safety:** hold `Client.WlLock()` around Wayland requests and proxy lookups; keep `ReadMsg()` outside the lock; serialize FreeType calls on `ftMu` ([render pipeline diagram](https://vyrx-dev.github.io/obar/blur.html#render-pipeline)).

- **Fail quietly:** a missing optional service hides its module or shows a placeholder and logs once.

- **Bounded I/O:** pass `exec.CommandContext` timeouts on subprocesses, cap `config.toml` at 1 MiB and IPC lines at 4096 bytes.

## Backend architecture

Every backend is event-driven or rides the shared `internal/system` worker, and optional clients run only while demanded by a visible module or an open IPC card. Click the diagram to inspect it full-size.

![Hand-drawn architecture diagram of the OBAR backend: Wayland + IPC and config.toml (via inotify) feed the Main select loop, which drives the Demand planner (layout + cards) to start or stop Event-driven backends (D-Bus signals, inotify + poll, Shared /proc tick) while keeping Shared services always on; updates pass through the Snapshot gate and wake the Main select loop only when state changed.](assets/diagrams/backend-lifecycle.webp)

- **Wayland + IPC:** Startup takes a display-scoped `flock` on `obar-$WAYLAND_DISPLAY.sock.instance`, opens the Unix IPC socket (`--menu`, `--bar`, `--notify`, `--wall`, `--osd`) and receives Wayland output, pointer and keyboard events.
- **config.toml (inotify):** `internal/settings` watches the config directory with `inotify` (60 ms debounce) before the first read and writes interactive edits via an atomic comment-preserving TOML patch.
- **Main select loop:** Single owner of bar state, open menus and overlay timers in `cmd/obar/main.go`. Off-loop workers send wakeups or result channels back into this loop rather than mutating UI state directly.
- **Demand planner:** `cmd/obar/lifecycle.go` unions visible bar modules with open IPC cards (`cardDemand()`) and diffs against running backends via `moduleLifecycle.plan`. Reordering modules starts or stops nothing.
- **Event-driven backends:** Optional clients start and stop on demand: D-Bus signals (UPower, NetworkManager, BlueZ, MPRIS, StatusNotifierItem), kernel watches (`inotify` update tracker, `/sys/class/backlight` `poll(2)`) and the shared `/proc` tick (2 s CPU/memory/recording, 30 s disk) plus bounded CLI adapters (`gh`, `ai-usagebar`, `powerprofilesctl`, detached `swaybg`).
- **Shared services:** Stay active regardless of bar layout: PipeWire audio (for the volume OSD and device-switch toasts), workspace backend (`$NIRI_SOCKET`, `$SWAYSOCK` or `ext_workspace_manager_v1`), built-in `org.freedesktop.Notifications` daemon and `systemd-logind` resume watch.
- **Snapshot gate:** Coalesced updates are diffed against the last rendered snapshot; unchanged state skips repainting, and changed surfaces enter the [render and Wayland surface pipeline](https://vyrx-dev.github.io/obar/blur.html#render-pipeline).

See [Extending obar](https://vyrx-dev.github.io/obar/extending.html) for module wiring ([anatomy](https://vyrx-dev.github.io/obar/extending.html#anatomy), [renderer](https://vyrx-dev.github.io/obar/extending.html#renderer), [schema](https://vyrx-dev.github.io/obar/extending.html#schema), [bar](https://vyrx-dev.github.io/obar/extending.html#bar), [input](https://vyrx-dev.github.io/obar/extending.html#input), [backend](https://vyrx-dev.github.io/obar/extending.html#backend), [tests](https://vyrx-dev.github.io/obar/extending.html#tests), [checklist](https://vyrx-dev.github.io/obar/extending.html#checklist)).

## Build and verify

```bash
gofmt -l cmd internal
CGO_ENABLED=1 go vet ./...
CGO_ENABLED=1 go vet -tags nethttpomithttp2 ./...
CGO_ENABLED=1 go build ./...
CGO_ENABLED=1 go build -tags nethttpomithttp2 ./...
TMPDIR=/tmp CGO_ENABLED=1 go test -race -count=1 ./...
golangci-lint run ./...
```

Tests must be hermetic (private `dbus-daemon` or fake CLI shims in `t.TempDir()`, never host services). On NixOS, run inside `nix develop`. Run `./scripts/measure-idle.sh` after rendering or background changes (target under 25 MiB idle PSS).

## Website checks

The docs under `website/` are plain HTML, CSS and vanilla JS. After editing any page, regenerate `docs.md` and run the checks:

```bash
python3 website/tools/export_docs.py
python3 website/tools/export_docs.py --check
python3 website/tools/check.py
node --check website/assets/site.js
git diff --check
```

## Measurements

| Run | Condition | Idle PSS |
| --- | --- | --- |
| `v0.1.0` final RC | Warm idle 60 s, IPC & wallpaper restore (Niri) | 24.06 MiB |
| Headless Sway 1.12 | Minimal default layout, native Sway IPC | 19.72 MiB |
| Headless Sway 1.12 | Minimal default layout, `ext_workspace_manager_v1` | 19.63 MiB |

## Licensing and PRs

obar is MIT licensed; third-party notices live in `LICENSES/` and `NOTICE` (never copy GPL-3.0 code). Work on a feature branch, use plain imperative commits and include an `## AI assistance` section naming the tool, model, what it helped with and how you verified it (or write “None”).
