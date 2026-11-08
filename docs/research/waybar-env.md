# Waybar environment (owner's real session)

Facts only. Collected read-only on 2026-11-08 from the live niri session and from the
Nix-store files that Home Manager installs. No recommendations.

## 1. Sources

| Thing | Resolved path |
|---|---|
| `~/.config/waybar/config` | symlink → `/nix/store/1mcz3h8ky0gwz0z3y6krh5j6dz5mzjqs-home-manager-files/.config/waybar/config` → `/nix/store/y1cw0c08m7pw8zam12brh28ank687icy-waybar-config.json` |
| `~/.config/waybar/style.css` | symlink → `/nix/store/1mcz3h8ky0gwz0z3y6krh5j6dz5mzjqs-home-manager-files/.config/waybar/style.css` → `/nix/store/czpdjw5d27gdzrv6fl0jndyq9fv9fis7-waybar-style.css` |
| Config generator | `/etc/nixos/modules/home-manager/waybar.nix` (`programs.waybar.settings.mainBar` + `style = builtins.readFile ./files/waybar/style.css`) |
| Update script | `~/.config/waybar/config` runs `~/Scripts/last-updated-nix` → `…/home-manager-files/Scripts/last-updated-nix` |
| Reference screenshot | `docs/reference/waybar.png`, 1949×45 px |

There is **no `include`** and no second config fragment. The JSON is a one-element array
(one bar object). Waybar is **v0.15.0** (installed, currently not running).

## 2. Typography

| Property | Value |
|---|---|
| Font family | `Inter` (installed: `inter-4.1`, `Inter.ttc`; `fc-match Inter` → `Inter.ttc: "Inter" "Regular"`) |
| Font size | `11px` |
| Font weight, bar text | `600` (set on the module list below) |
| Font weight, workspace buttons | not set → GTK default (`400`) |
| Font weight, tray / expand | `600` |
| GTK theme | `adw-gtk3-dark` (`gsettings get org.gnome.desktop.interface gtk-theme`) |

The nix glyph in the format string is `U+F2DC` (private use area). Inter does not cover it;
fontconfig falls back to a Nerd Font (first match on this machine: `CaskaydiaCove Nerd Font`).
The screenshot confirms the Nix logo shape rendered in the green module.

## 3. Bar geometry and layout

From the config object and `waybar.nix`:

| Property | Value |
|---|---|
| Height | `28` |
| Position | `bottom` |
| Layer | `top` |
| Exclusive zone | `true` (`exclusive: true`) |
| Passthrough | `false` |
| Spacing between modules | `0` |
| Bar margin / padding | none declared at window level |
| Border / radius | none (`* { border: none; border-radius: 0 }`) |
| Outputs | no `output` key → one bar per output |
| Reload on CSS change | `true` |

Measured from `docs/reference/waybar.png` (scale 1, 1920-wide monitor):

- The bar is the bottom **28 rows** of the screen; the 45px crop is 17 rows of desktop + 28 rows of bar.
- The crop is **1949 px wide = 29 px tail of the left monitor + the full 1920 px right monitor**.
  The colourful icon at crop x=15…24 is the left monitor's rightmost tray icon (4 px from that
  monitor's edge, 12 px icon, 4 px padding). Crop x=29 is the monitor boundary.
- Active workspace block: `#333333`, x=30…45 (**16 px wide**), y=17…44 (**28 px, full bar height**), i.e. 1 px from the left edge.
- Workspace labels: `1` active `#a0a0a0` (measured 160,160,160), `2` inactive `#505050` (measured 80,80,80).
- Text sits on rows 27…37 (11 px tall) inside the 28 px bar, because modules carry `margin-top: 2px` + `padding: 2px`.
- Rightmost tray icon ends at x=1944 of 1948 → **4 px from the screen edge**.

## 4. Colours

From `style.css` (authoritative) and confirmed against screenshot pixels:

| Token / selector | Value | Meaning |
|---|---|---|
| `@waybar-bg` / `window#waybar` | `#121212` | bar background (measured 18,18,18) |
| `@waybar-fg` | `#d0d0d0` | default module text |
| `@waybar-warning` | `#7a8b6e` | muted green |
| `@waybar-danger` | `#6b3a3a` | dark red — **cpu critical**, temperature critical, network disconnected, nix critical, battery critical, recording active |
| `@waybar-charging` | `#8fa3ad` | battery charging |
| `@waybar-workspace-active-bg` | `#333333` | active workspace block |
| `@waybar-workspace-occupied-fg` | `#a0a0a0` | active workspace label |
| `@waybar-workspace-empty-fg` | `#505050` | inactive/empty workspace label |
| `#mpris` | `@waybar-fg` = `#d0d0d0` | media text when playing |
| `#mpris.paused` | `opacity: 0.4` | composites to **#5e5e5e** over `#121212` (measured 94,94,94 in the screenshot) |
| tooltip | bg `#121212`, fg `#d0d0d0`, radius `4px`, padding `6px 10px` | |

Notes:
- The brief's "media `#5e5e5e`" is exactly `#d0d0d0` at 40 % opacity over `#121212`. The
  screenshot was taken with the player paused (`kensuke ushio • in the pool`).
- There is **no** separate muted-volume colour. Muting only changes the text (`vol muted`).
- The Nix module in the screenshot is the `warning` class (8 days → green `#7a8b6e`).
- No CSS rule uses `.muted`; `#workspaces button.focused` and `.active` are styled identically,
  but the niri module only emits the `active` class.

## 5. Module paddings, margins, spacing

| Selector | margin | padding | weight |
|---|---|---|---|
| `*` | — | `0` | — |
| `#custom-screenrecording-indicator, #mpris, #clock, #custom-last-updated, #cpu, #temperature, #memory, #disk, #network, #pulseaudio, #battery` | `2px 2px 0 0` | `2px 6px` | `600` |
| `#cpu` | right `0` | right `3px` | 600 |
| `#temperature` | left `0` | left `3px` | 600 |
| `#tray, #custom-expand` | — | `0 4px` | `600`, `opacity: 1` |
| `#workspaces button` | none declared | none declared | inherited 400 |

Consequences:
- Normal text-to-text gap between two modules = 6 + 2 + 6 = **14 px** (measured 13–15 px in the screenshot).
- `cpu`↔`temperature` gap = 3 + 3 = **6 px** (measured ~7 px), because they are drawn as one visual group.
- Workspace buttons get their 16 px width from the GTK theme (adw-gtk3), not from `style.css`.

## 6. Modules

Config order:

- `modules-left`: `sway/workspaces`, `niri/workspaces`
  (`sway/workspaces` is inert here: `SWAYSOCK` is unset, so only the niri module draws.)
- `modules-center`: `mpris`
- `modules-right`: `custom/screenrecording-indicator`, `custom/last-updated`, `cpu`, `temperature`,
  `memory`, `disk`, `network`, `pulseaudio`, `battery`, `clock`, `tray`

`custom/expand` and `group/tray-drawer` are defined but **not** in any module list (the drawer
group is commented out in `waybar.nix`; `tray` is used directly).

`AGENTS.md` omits `temperature` from the right-hand order; the config and the screenshot both
include it (`79°C`, between `cpu` and `mem`). The brief excludes it, the config does not.

### Intervals and event sources

| Module | `interval` | Other keys | Update mechanism (Waybar 0.15.0) |
|---|---|---|---|
| `cpu` | `2` | `states.critical: 92`, `tooltip: true` | poll every 2 s |
| `temperature` | `5` | `thermal-zone: 0`, `critical-threshold: 85`, `tooltip: false` | poll every 5 s |
| `memory` | `2` | `tooltip-format` | poll every 2 s |
| `disk` | `30` | `path: "/"`, `tooltip-format` | poll every 30 s |
| `network` | `3` | formats/tooltips | 3 s timer **plus** netlink events (libnl) |
| `pulseaudio` | none | `scroll-step: 5` | libpulse subscription events |
| `battery` | `5` | `states.warning: 20`, `states.critical: 10` | sysfs + inotify/udev, 5 s fallback |
| `clock` | none | `format-alt`, `tooltip: false` | 60 s, aligned: `sleep_for(interval - now % interval)` |
| `mpris` | none | `max-length: 55` | D-Bus events only (`interval` default 0 → no timer) |
| `tray` | none | `icon-size: 12`, `spacing: 4` | D-Bus StatusNotifierItem events |
| `niri/workspaces` | none | scroll actions | niri IPC events (`WorkspacesChanged`, `WorkspaceActivated`, `WorkspaceActiveWindowChanged`, `WorkspaceUrgencyChanged`) |
| `sway/workspaces` | none | `on-click: activate` | sway IPC (inert: no `SWAYSOCK`) |
| `custom/last-updated` | `1800` | `signal: 8`, `return-type: json` | 30 min timer **plus** `SIGRTMIN+8` |
| `custom/screenrecording-indicator` | `2` | `signal: 8`, `return-type: json` | 2 s timer **plus** `SIGRTMIN+8` |

### Click / scroll actions

| Module | Left click | Middle | Right | Scroll |
|---|---|---|---|---|
| `battery` | `~/Scripts/power-profile-menu` | — | — | — |
| `clock` | — | — | — | — |
| `cpu` | `foot -e btop` | — | — | — |
| `custom/last-updated` | — | — | — | — |
| `custom/screenrecording-indicator` | `~/Scripts/screenrecord` | — | — | — |
| `custom/expand` | — | — | — | — |
| `disk` | `foot -e btop` | — | — | — |
| `memory` | `foot -e btop` | — | — | — |
| `mpris` | `playerctl play-pause` | `playerctl previous` | `playerctl next` | — |
| `network` | `foot -e wifitui` | — | — | — |
| `niri/workspaces` | — | — | — | up: `niri msg action focus-window-or-workspace-up`; down: `niri msg action focus-column-right-or-first` |
| `pulseaudio` | `foot -e wiremix` | — | `pamixer -t` (toggle mute) | built-in volume change, step 5 |
| `sway/workspaces` | `activate` | — | — | scrolling enabled |
| `tray` | default (activate item) | — | default (item menu) | — |
| `temperature` | — | — | — | — |

All the click binaries exist on PATH: `foot`, `btop`, `playerctl`, `fuzzel`, `pamixer`,
`wiremix`, `wifitui`, `grim`, `swaylock`, `swayidle`.

### Formats

| Module | Format strings |
|---|---|
| `battery` | `bat {capacity}%` (identical for charging / discharging / plugged) |
| `clock` | `{:%H:%M}`; alt `{:%a, %d %b %Y}` |
| `cpu` | `cpu {usage}%` |
| `custom/last-updated` | `U+F2DC` + two spaces + `{}` (renders the Nix logo glyph + ` 8d`) |
| `custom/screenrecording-indicator` | script-provided JSON |
| `disk` | `disk {percentage_used}%`; tooltip `{used} / {total} ({percentage_free}% free)` |
| `memory` | `mem {used:0.1f}gb`; tooltip `{used:0.1f}G / {total:0.1f}G` |
| `mpris` | `{artist} • {title}`; paused same; stopped `""` (hidden); max length 55 |
| `network` | wifi `wifi {essid}`, ethernet `eth {ifname}`, disconnected `wifi --` |
| `pulseaudio` | `vol {volume}%`; muted `vol muted` |
| `temperature` | `{temperatureC}°C` |
| `niri/workspaces` | no `format` key → default label is the workspace index (`1`, `2`, …) |

## 7. How cpu, memory and disk are calculated

Source: Waybar 0.15.0 (`src/modules/cpu_usage/{common,linux}.cpp`, `src/modules/memory/{common,linux}.cpp`,
`src/modules/disk.cpp`).

### CPU (`cpu {usage}%`)

- Reads `/proc/stat` lines `cpu` + `cpuN`.
- `idle = fields[3] + fields[4]` (idle + iowait), `total = sum(all fields)`.
- Usage is a delta against the previous read: `usage = 100 * (1 - Δidle / Δtotal)`, integer 0…100.
- The first read takes a second sample 100 ms later; afterwards the delta spans the 2 s interval.
- `states.critical: 92` → class `critical` → `#6b3a3a`. No `format-critical`, so the text stays `cpu 92%`.
- Tooltip enabled → total + per-core percentages (not used in the label).

### Memory (`mem {used:0.1f}gb`)

- Reads `/proc/meminfo`.
- `available = MemAvailable` (plus ZFS ARC size if `/proc/spl/kstat/zfs/arcstats` exists).
- `used_kB = MemTotal - available`.
- Internal value is GiB rounded to 2 decimals: `0.01 * round(used_kB / 10485.76)` (10485.76 = 1048576/100).
- Displayed with `{used:0.1f}` → one decimal. Unit label is literally `gb` but the maths is GiB.
- `total` = `0.01 * round(MemTotal / 10485.76)`; tooltip `{used:0.1f}G / {total:0.1f}G`.
- Live check at collection time: MemTotal 15 755 208 kB, MemAvailable 10 083 460 kB → **5.4gb**;
  total → **15.03 GiB**. Screenshot earlier showed `mem 5.6gb`.

### Disk (`disk {percentage_used}%`, `path: "/"`)

- `statvfs("/")`; `used = (f_blocks - f_bfree) * f_frsize`;
  `percentage_used = (f_blocks - f_bfree) * 100 / f_blocks` (integer division, floor).
- Tooltip `{used}` and `{total}` come from `pow_format(bytes, "B", binary=true)` → binary units
  (`GiB`, one decimal, e.g. `256.7GiB`).
- `percentage_free = f_bavail * 100 / f_blocks` (integer) — uses **available to non-root**, so
  `percentage_used + percentage_free < 100`.
- Live check: 459.4 GiB total, 256.7 GiB used, `percentage_used = 55`, `percentage_free = 43`
  (the screenshot also shows `disk 55%`; `df` reports 57 % because it uses `f_bavail`).

## 8. `last-updated-nix`

Script content (from the Nix store):

```bash
lock="/etc/nixos/flake.lock"
ts=$(stat -c %Y "$lock" 2>/dev/null)
# missing file → {"text":"?","class":"critical","tooltip":"no flake.lock"}
now=$(date +%s)
days=$(((now - ts) / 86400))
# days < 7  → class ok
# days < 14 → class warning
# else      → class critical
printf '{"text":"%sd","class":"%s","tooltip":"last flake update: %s (%sd ago)"}\n' ...
```

| Fact | Value |
|---|---|
| Timestamp source | **mtime of `/etc/nixos/flake.lock`**, epoch seconds via `stat -c %Y` |
| Meaning | time of the last `nix flake update` (not rebuild, not input dates) |
| Output | JSON: `text` = `"<days>d"`, `class` = `ok` / `warning` / `critical`, `tooltip` |
| Thresholds | `<7` days ok, `7…13` warning, `>=14` critical; missing file → text `?`, class critical |
| Current output | `{"text":"8d","class":"warning","tooltip":"last flake update: Sat 31 Oct 2026 19:14 (8d ago)"}` |
| Current mtime | 2026-10-31 19:14:59 +0530 (epoch 1793454299) |
| Rendered by Waybar | `format` = `U+F2DC` + two spaces + text → glyph + `  8d`, coloured by class (`warning` = `#7a8b6e`) |
| Refresh | `interval: 1800` (30 min) and `signal: 8` (SIGRTMIN+8) |
| File to watch | `/etc/nixos/flake.lock` (mtime); `/etc/nixos` is root-owned but world-readable |

An older variant in the store (`hm_.configwaybarscriptslastnixupdate.sh`) computes the same
`${days}d` text and thresholds, but exits silently (no output) when `flake.lock` is missing instead
of emitting the `?`/`critical` JSON. The current script is the source of truth.

## 9. Live stack (detected on this machine)

| Area | Fact |
|---|---|
| Session | `XDG_CURRENT_DESKTOP=niri`, `WAYLAND_DISPLAY=wayland-1`, logind session type `wayland` |
| Compositor | **niri 26.04** (Nixpkgs), running as `niri --session`, CLI matching |
| Outputs | `eDP-1` 1920×1080@144.003 at 0,0 scale 1; `HDMI-A-1` 1920×1080@100 at 1920,0 scale 1; focused output HDMI-A-1 |
| niri IPC | `niri msg` works; socket `$NIRI_SOCKET=/run/user/1000/niri.wayland-1.2204.sock`; `niri msg --json event-stream` streams JSON (`WorkspacesChanged`, `WindowsChanged`, `KeyboardLayoutsChanged`, `OverviewOpenedOrClosed`, `ConfigLoaded`, …) |
| Workspaces now | eDP-1: 1, 2(\*active), 3; HDMI-A-1: 1(\*active), 2 — 3 slots per output |
| Layer rules | niri `layer-rule` blocks matching `namespace="waybar"` exist but are **commented out** (no blur, no radius, no shadow, opacity 1) |
| Audio | PipeWire **1.6.9** + WirePlumber **0.5.18** + `pipewire-pulse`; `pactl info` → “PulseAudio (on PipeWire 1.6.9)”, protocol 35 |
| Audio tools | `wpctl`, `pactl`, `pamixer`, `wiremix`, `pw-cli` all present; default sink 70 %, unmuted |
| Audio events | `pactl subscribe` works (prints `Event 'change' on sink …`) |
| Network | **NetworkManager** active (`NetworkManager.service`, nmcli 1.58.1, D-Bus `org.freedesktop.NetworkManager`); **iwd not installed / inactive** (`/var/lib/iwd` absent) |
| Wi-Fi now | `wlp2s0` connected to `Airtel_vish_0449` (signal 97); `lo`, `docker0`, `br-ebbfc416b556` also up |
| Network module backend | Waybar's `network` uses **libnl / nl80211** directly, not NetworkManager |
| Tray | `org.kde.StatusNotifierWatcher` owned by **Noctalia 5.4.0** (pid 2315); one item registered: `org.freedesktop.StatusNotifierItem-3008-1` (electron, Vesktop/Discord). No snixembed |
| Power profiles | `powerprofilesctl get` → **`performance`**; list: performance (current), balanced, power-saver; `power-profiles-daemon.service` on D-Bus (`net.hadess.PowerProfiles`, `org.freedesktop.UPower.PowerProfiles`) |
| Battery | `BAT0` present (ASUS), `AC0` present; UPower 1.91.5 (`org.freedesktop.UPower`), 79 %, state `pending-charge`, charge threshold enabled, energy-rate 0 W |
| MPRIS | `playerctld` running; players: `brave.instance9283` and `mpd` (`mpd-mpris`). Waybar's mpris module defaults to the `playerctld` proxy |
| Live bar | **Noctalia 5.4.0**, not Waybar: layer surfaces `noctalia-bar-default` (top layer) and `noctalia-wallpaper` (background) on both outputs; `spawn-at-startup "waybar"` is commented out in niri config; `~/Scripts/toggle-waybar` exists for manual start |
| Waybar binary | v0.15.0, “Waybar v0.15.0”; GTK theme adw-gtk3-dark |

Screenshot state to compare against: workspace 1 active block on the right monitor,
nix `8d`, `cpu 11%`, `79°C`, `mem 5.6gb`, `disk 55%`, `wifi Airtel_vish_0449`,
`vol 70%`, `bat 80%`, `21:27`, one tray icon, media `kensuke ushio • in the pool`.

## 10. Not determinable / caveats

- Waybar was not running during collection, so its live layer-surface geometry could not be
  measured; height/position above come from config, and the screenshot is consistent (28 px, bottom).
- The exact source of the 16 px workspace-button width is the GTK theme (adw-gtk3); `style.css`
  declares no padding/margin for `#workspaces button`. Not verified by reading the theme CSS.
- Media text colour while *playing* was not observed; only the paused `#5e5e5e` appears in the
  screenshot. CSS gives `#d0d0d0` at full opacity.
- CPU critical red and battery warning/critical states were not triggered during collection.
- The reference crop's top bar row is a 1 px blend of wallpaper and bar; the remaining 27 rows are
  exactly `#121212`.

---

## Raw config (`/nix/store/y1cw0c08m7pw8zam12brh28ank687icy-waybar-config.json`)

```json
[
  {
    "battery": {
      "format": "bat {capacity}%",
      "format-charging": "bat {capacity}%",
      "format-discharging": "bat {capacity}%",
      "format-plugged": "bat {capacity}%",
      "interval": 5,
      "on-click": "~/Scripts/power-profile-menu",
      "states": {
        "critical": 10,
        "warning": 20
      },
      "tooltip-format-charging": "{power:>1.0f}W↑ {capacity}%",
      "tooltip-format-discharging": "{power:>1.0f}W↓ {capacity}%"
    },
    "clock": {
      "format": "{:%H:%M}",
      "format-alt": "{:%a, %d %b %Y}",
      "tooltip": false
    },
    "cpu": {
      "format": "cpu {usage}%",
      "interval": 2,
      "on-click": "foot -e btop",
      "states": {
        "critical": 92
      },
      "tooltip": true
    },
    "custom/expand": {
      "format": "❮",
      "tooltip": false
    },
    "custom/last-updated": {
      "exec": "~/Scripts/last-updated-nix",
      "format": "  {}",
      "interval": 1800,
      "return-type": "json",
      "signal": 8,
      "tooltip": true
    },
    "custom/screenrecording-indicator": {
      "exec": "~/Scripts/indicator-record",
      "interval": 2,
      "on-click": "~/Scripts/screenrecord",
      "return-type": "json",
      "signal": 8
    },
    "disk": {
      "format": "disk {percentage_used}%",
      "interval": 30,
      "on-click": "foot -e btop",
      "path": "/",
      "tooltip-format": "{used} / {total} ({percentage_free}% free)"
    },
    "exclusive": true,
    "group/tray-drawer": {
      "drawer": {
        "transition-duration": 200
      },
      "modules": [
        "custom/expand",
        "tray"
      ],
      "orientation": "horizontal"
    },
    "height": 28,
    "layer": "top",
    "memory": {
      "format": "mem {used:0.1f}gb",
      "interval": 2,
      "on-click": "foot -e btop",
      "tooltip-format": "{used:0.1f}G / {total:0.1f}G"
    },
    "modules-center": [
      "mpris"
    ],
    "modules-left": [
      "sway/workspaces",
      "niri/workspaces"
    ],
    "modules-right": [
      "custom/screenrecording-indicator",
      "custom/last-updated",
      "cpu",
      "temperature",
      "memory",
      "disk",
      "network",
      "pulseaudio",
      "battery",
      "clock",
      "tray"
    ],
    "mpris": {
      "format": "{artist} • {title}",
      "format-paused": "{artist} • {title}",
      "format-stopped": "",
      "max-length": 55,
      "on-click": "playerctl play-pause",
      "on-click-middle": "playerctl previous",
      "on-click-right": "playerctl next"
    },
    "network": {
      "format-disconnected": "wifi --",
      "format-ethernet": "eth {ifname}",
      "format-wifi": "wifi {essid}",
      "interval": 3,
      "on-click": "foot -e wifitui",
      "tooltip-format-disconnected": "Disconnected",
      "tooltip-format-ethernet": "⇣{bandwidthDownBytes}  ⇡{bandwidthUpBytes}",
      "tooltip-format-wifi": "{essid} ({frequency} GHz)\n⇣{bandwidthDownBytes}  ⇡{bandwidthUpBytes}"
    },
    "niri/workspaces": {
      "on-scroll-down": "niri msg action focus-column-right-or-first",
      "on-scroll-up": "niri msg action focus-window-or-workspace-up"
    },
    "passthrough": false,
    "position": "bottom",
    "pulseaudio": {
      "format": "vol {volume}%",
      "format-muted": "vol muted",
      "on-click": "foot -e wiremix",
      "on-click-right": "pamixer -t",
      "scroll-step": 5,
      "tooltip-format": "vol {volume}%"
    },
    "reload_style_on_change": true,
    "spacing": 0,
    "sway/workspaces": {
      "all-outputs": false,
      "disable-scroll": false,
      "format": "{name}",
      "on-click": "activate"
    },
    "temperature": {
      "critical-threshold": 85,
      "format": "{temperatureC}°C",
      "interval": 5,
      "thermal-zone": 0,
      "tooltip": false
    },
    "tray": {
      "icon-size": 12,
      "spacing": 4
    }
  }
]
```

## Raw stylesheet (`/nix/store/czpdjw5d27gdzrv6fl0jndyq9fv9fis7-waybar-style.css`)

```css
@define-color waybar-bg #121212;
@define-color waybar-fg #d0d0d0;

@define-color waybar-warning #7a8b6e;
@define-color waybar-danger #6b3a3a;
@define-color waybar-charging #8fa3ad;

@define-color waybar-workspace-active-bg #333333;
@define-color waybar-workspace-occupied-fg #a0a0a0;
@define-color waybar-workspace-empty-fg #505050;

* {
  border: none;
  border-radius: 0;
  min-height: 0;
  font-family: "Inter";
  font-size: 11px;
  padding: 0;
}

window#waybar {
  background: @waybar-bg;
  color: @waybar-fg;
}

tooltip {
  background-color: @waybar-bg;
  color: @waybar-fg;
  border-radius: 4px;
  padding: 6px 10px;
}

#mpris.paused {
  opacity: 0.4;
}

#workspaces button {
  color: @waybar-workspace-empty-fg;
}

#workspaces button.focused,
#workspaces button.active {
  background-color: @waybar-workspace-active-bg;
  color: @waybar-workspace-occupied-fg;
}

#custom-screenrecording-indicator,
#mpris,
#clock,
#custom-last-updated,
#cpu,
#temperature,
#memory,
#disk,
#network,
#pulseaudio,
#battery {
  margin: 2px 2px 0px 0px;
  padding: 2px 6px;
  color: @waybar-fg;
  font-weight: 600;
}

/* cpu + temperature grouped */
#cpu {
  margin-right: 0;
  padding-right: 3px;
}

#temperature {
  margin-left: 0;
  padding-left: 3px;
}

#tray,
#custom-expand {
  padding: 0 4px;
  font-weight: 600;
  opacity: 1;
}


#battery.warning {
  color: @waybar-warning;
}

#cpu.critical,
#temperature.critical,
#network.disconnected,
#custom-last-updated.critical {
  color: @waybar-danger;
}

#custom-last-updated.warning {
  color: @waybar-warning;
}

#battery.charging {
  color: @waybar-charging;
}

#battery.critical {
  color: @waybar-danger;
}

#custom-screenrecording-indicator.active {
  color: @waybar-danger;
}
```

## Raw `last-updated-nix` script

```bash
#!/usr/bin/env bash
# Days since the last `nix flake update`. Reads the mtime of flake.lock, which
# is rewritten only by update commands, not by rebuilds.

lock="/etc/nixos/flake.lock"

ts=$(stat -c %Y "$lock" 2>/dev/null)

if [ -z "$ts" ]; then
	printf '{"text":"?","class":"critical","tooltip":"no flake.lock"}\n'
	exit 0
fi

now=$(date +%s)
days=$(((now - ts) / 86400))

if [ "$days" -lt 7 ]; then
	class="ok"
elif [ "$days" -lt 14 ]; then
	class="warning"
else
	class="critical"
fi

printf '{"text":"%sd","class":"%s","tooltip":"last flake update: %s (%sd ago)"}\n' \
	"$days" "$class" "$(date -d @"$ts" '+%a %d %b %Y %H:%M')" "$days"
```
