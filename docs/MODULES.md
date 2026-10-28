# Modules: Waybar to obar mapping

Status: design draft plus current implementation notes. The implemented
widgets are `workspaces` (niri/sway), `network`, `clock`, `cpu`, `temperature`,
`memory`, `disk`, `volume`, and `battery`. This document maps the current
Waybar 0.15.0 configuration in `~/.config/waybar/` to the `obar` widget model.
It is a behavior and data-source specification, not a promise of Waybar
compatibility.

The runnable configuration that accompanies this document is
[`../examples/obar.toml`](../examples/obar.toml). The full target module set is
documented in [`../examples/full.toml`](../examples/full.toml); it is not
accepted until those widgets land.

## 1. Overview

`obar` has one bar surface, one process, one event loop, and one TOML file. The
module set is fixed and explicit: there is no plugin loader and no generic
module graph.

The most important simplification is workspaces. Waybar currently lists both
`sway/workspaces` and `niri/workspaces` in `modules-left`; only the module for
the running compositor renders. `obar` has a single `workspaces` widget with
`backend = "auto"`. It selects niri or sway at startup, owns the appropriate IPC
connection, and presents the same widget to the rest of the bar. Users do not
write separate niri and sway workspace sections.

The tray is the second deliberate simplification. Waybar uses
`group/tray-drawer` plus `custom/expand` to make a chevron that opens a drawer.
`obar` will eventually fold that into the native `tray` widget, but the reduced
v1 implements only icons and left-click activation. The drawer, its chevron,
right-click menus, hover, and tooltips are deferred; there is no
general-purpose group abstraction in v1.

## 2. Mapping table

| Waybar module | obar widget type/name | Data source | Update strategy | Interactions | Notes |
| --- | --- | --- | --- | --- | --- |
| `sway/workspaces` | `workspaces` (`type = "workspaces"`) | sway/i3 IPC: `GET_WORKSPACES`, `GET_TREE`, `workspace` and `window` events | Event-driven; no polling | Left click focuses a workspace; scroll focuses previous/next | Implemented for sway; `backend = "auto"`; each bar shows only its output by default; `show_all_outputs = false`; `format = "{name}"` |
| `niri/workspaces` | `workspaces` (`type = "workspaces"`) | niri event stream over `NIRI_SOCKET`: workspaces, activation, window, urgency events | Event-driven; persistent event and action sockets | Left click focuses a workspace; scroll focuses up/right | Implemented; same widget as sway, with semantic scroll actions mapped to niri actions |
| `mpris` | `media` (`type = "media"`) | sd-bus MPRIS: player list, `Metadata`, `PlaybackStatus`, `PropertiesChanged` | Event-driven signals; no polling | Left play/pause, middle previous, right next | `format = "{artist} • {title}"`; `max_length = 55`; paused opacity 0.4; stopped hidden |
| `custom/screenrecording-indicator` | `screenrecording` (`type = "custom"`) | `~/Scripts/indicator-record` | Interval 2 s and `RTMIN+8` signal | Left click runs `~/Scripts/screenrecord` | JSON `text`/`tooltip`/`class`; `active` class uses the danger color; script stays in v1 |
| `custom/last-updated` | `last-updated` (`type = "custom"`) | `~/Scripts/last-updated-nix` | Interval 1800 s and `RTMIN+8` signal | None in the current config | JSON `text`/`tooltip`/`class`; `ok`/`warning`/`critical` classes; script stays in v1 |
| `cpu` | `cpu` (`type = "cpu"`) | `/proc/stat` through the shared system sampler | Interval 2 s; timers coalesced | Left click runs `foot -e btop` | `critical = 92`; tooltip enabled |
| `temperature` | `temperature` (`type = "temperature"`) | sysfs thermal zone 0 or hwmon | Interval 5 s | None | `critical = 85`; tooltip disabled |
| `memory` | `memory` (`type = "memory"`) | `/proc/meminfo` through the shared sampler | Interval 2 s; coalesced | Left click runs `foot -e btop` | Used/total in GiB; explicit tooltip format |
| `disk` | `disk` (`type = "disk"`) | `statvfs` on `/` | Interval 30 s | Left click runs `foot -e btop` | Used percentage and free/total tooltip |
| `network` | `network` (`type = "network"`) | NetworkManager D-Bus plus `/proc/net/dev` for rates | Interval 3 s plus NetworkManager signals | Left click runs `foot -e wifitui` | Wi-Fi, Ethernet, disconnected formats; bandwidth tooltip |
| `pulseaudio` | `volume` (`type = "volume"`) | libpulse against the PipeWire/PulseAudio server | Sink/server subscriptions with a 500 ms non-blocking mainloop pump; reconnect after failure | Scroll adjusts by the configured step; click actions deferred | Muted format; no tooltip; no per-application mixer |
| `battery` | `battery` (`type = "battery"`) | UPower display device over asynchronous sd-bus | `PropertiesChanged` signals; 5 s fallback timer | Deferred; target is `~/Scripts/power-profile-menu` | Implemented: capacity/power/state, warning 20, critical 10, charging color; no tooltip or click yet |
| `clock` | `clock` (`type = "clock"`) | System local time | Aligned to the next minute; no seconds | None in the current config | `format = "{:%H:%M}"`; `format_alt = "{:%a, %d %b %Y}"`; `tooltip = false` |
| `tray` | `tray` (`type = "tray"`) | StatusNotifierItem over sd-bus; DBusMenu deferred | Event-driven SNI signals | Left click activates; right-click menus, hover, and tooltips deferred | Reduced v1: `icon_size = 12`; `spacing = 4`; `drawer = false` only; ARGB pixmaps or XDG hicolor PNG IconName; Passive items hidden; visible placeholder fallback |
| `custom/expand` + `group/tray-drawer` | Deferred tray drawer | Internal tray drawer state | Deferred | Deferred | No separate `expand` widget and no generic group; drawer and 200 ms transition are later work |

## 3. Workspaces

### Current Waybar behavior

- `modules-left` contains both `sway/workspaces` and `niri/workspaces`. Only the
  module for the running compositor renders.
- `sway/workspaces`: `all-outputs = false`, `disable-scroll = false`,
  `format = "{name}"`, `on-click = "activate"`.
- `niri/workspaces`: `on-scroll-down = "niri msg action
  focus-column-right-or-first"` and `on-scroll-up = "niri msg action
  focus-window-or-workspace-up"`.
- CSS: workspace buttons use `#505050` by default; focused/active buttons use
  background `#333333` and foreground `#a0a0a0`.

### obar design

- One `workspaces` widget. The current implementation supports
  `backend = "auto"`, `backend = "niri"`, and `backend = "sway"`. Auto prefers
  `NIRI_SOCKET`, then `SWAYSOCK`; with neither socket the widget renders empty
  and the backend stays disabled.
- `format = "{name}"`. With `show_all_outputs = false` (default), each bar
  filters to workspaces whose `output` exactly matches its `wl_output` name;
  an output with no workspaces shows none. If the output name is unavailable
  during startup, the widget falls back to the focused output. Setting
  `show_all_outputs = true` shows every workspace on every bar.
- Click on a workspace focuses it. This is the equivalent of Waybar's
  `on-click = "activate"`. The only accepted `click` value is `"activate"`;
  click is enabled by default.
- Waybar's `disable-scroll = false` is represented by `scroll_up` and
  `scroll_down`. They accept only `focus-prev` and `focus-next`; omitting a key
  or setting it to an empty string disables that scroll direction.
- Scroll uses semantic actions rather than command strings. The sway backend
  maps `focus-prev`/`focus-next` to workspace activation for the previous/next
  workspace on the same output. The niri backend maps them to
  `FocusWorkspaceUp`/`FocusWorkspaceDown` (the `focus-workspace-up` and
  `focus-workspace-down` actions), keeping semantic scrolling consistent across
  compositors. Arbitrary command strings are not accepted.
- Styles are explicit fields rather than CSS selectors:
  `active_background`, `active_color`, `occupied_color`, `empty_color`, and an
  optional `urgent_color`.

### Data sources

niri:

- Persistent sockets at `NIRI_SOCKET`: one event stream and one for actions.
  The backend subscribes with `"EventStream"`.
- Relevant events include workspaces changed, workspace activated, workspace
  urgency changed, window opened/changed, window closed, and active-window
  changes. Windows changed provides the initial window set.
- Reconnect re-reads `NIRI_SOCKET` and keeps the cached snapshot until the
  replacement event stream arrives.
- Track workspace id, name, output, active/focused state, urgency, and whether
  it has windows.

sway:

- i3 IPC socket at `SWAYSOCK`.
- Initial `GET_WORKSPACES` and `GET_TREE`.
- Subscribe to `workspace` and `window` events.
- Track workspace name, output, focused state, and window count.
- Use IPC commands for activation and scrolling; do not shell out per update.
- Serialize `RUN_COMMAND` requests with one reply outstanding, coalesce scroll
  direction, refresh workspaces after each command, and clear queued work on
  disconnect.

### States

- Active: the focused workspace on this output.
- Occupied: a non-focused workspace with at least one window.
- Empty: a workspace with no windows.
- Urgent: optional in v1; use the danger color if the compositor reports it.

## 4. Media

### Current Waybar behavior

- `format = "{artist} • {title}"`.
- `format-paused = "{artist} • {title}"`.
- `format-stopped = ""` so the module disappears when playback is stopped.
- `max-length = 55`.
- Left click: `playerctl play-pause`.
- Middle click: `playerctl previous`.
- Right click: `playerctl next`.
- CSS: `#mpris.paused { opacity: 0.4; }`.

### obar mapping

- Type `media`; data from MPRIS over sd-bus.
- Player selection: prefer a `Playing` player, then a `Paused` player, then the
  most recently active player. Ignore players with no usable metadata.
- Subscribe to `PropertiesChanged` for metadata and playback status, and to
  name-owner changes for the player list. No polling.
- Format tokens: `{artist}`, `{title}`, `{status}`, `{player}`. The documented
  subset is deliberately small.
- `max_length` is a character count; truncate with an ellipsis. The current
  config uses 55.
- Paused opacity is 0.4. Stopped renders nothing when `format_stopped = ""`.
- Clicks run the configured commands exactly as in Waybar; `playerctl` remains
  an external dependency for these actions.
- Album art, title scrolling, and a player picker are later work. Tooltips are
  basic in v1 and are not configured in the current Waybar file.

## 5. Custom command widgets

`obar` does not have a plugin system. A custom widget is a command plus a timer,
a format string, and optional state colors. It is not a persistent process, it
does not run per frame, and it cannot load code into the bar.

### Supported fields

- `exec`: command to run. Execute through a shell so `~` and normal shell
  quoting behave like the current scripts.
- `interval`: seconds between runs. A missing or zero interval means run once at
  startup and then only on signal. The current scripts use 2 s and 1800 s.
- `return_type`: `"json"` or `"plain"`.
  - JSON output accepts `text`, `tooltip`, and `class`.
  - Plain output becomes the text; stderr is logged, not displayed.
  - Unknown JSON keys are ignored.
- `format`: a string containing `{text}`. `{}` is accepted as an alias for
  Waybar familiarity. The current last-updated format is `  {}` in Waybar and
  becomes `  {text}` in the draft.
- `tooltip`: boolean. A JSON `tooltip` takes precedence over `tooltip_format`.
- `class`/state: JSON `class` is split on whitespace; known tokens are `ok`,
  `active`, `warning`, and `critical`. Unknown classes fall back to the normal
  foreground color. The first known state wins.
- `signal`: optional POSIX real-time signal offset. `signal = 8` means
  `RTMIN+8`, matching Waybar's `signal` numbering. A signal triggers an immediate
  refresh and is coalesced with the interval timer.
- `click`, `middle_click`, `right_click`, `scroll_up`, `scroll_down`: commands
  run on input. The custom widget does not interpret them.

### Failure handling

- Non-zero exit, timeout, or invalid JSON produces a visible disabled value
  (`--` or an empty widget), logs the widget name and error, and does not crash
  the bar.
- A command timeout is required so a hung script cannot block the event loop.
  The timeout should be configurable later; a small fixed default is enough for
  v1.

### Screen recording and last-updated scripts

Both stay as scripts in v1. Native replacements are later and optional.

`indicator-record`:

- Checks whether `gpu-screen-recorder` is running.
- Emits `{"text": "󰻂", "tooltip": "Stop recording", "class": "active"}` while
  recording, otherwise `{"text": ""}`.
- `screenrecord` starts/stops `gpu-screen-recorder`, then signals the bar with
  `pkill -RTMIN+8 waybar`. For `obar`, that target must be changed to `obar`, or
  the script should use a configurable signal command.
- The `active` class maps to the danger color.

`last-updated-nix`:

- Reads the mtime of `/etc/nixos/flake.lock`.
- Emits days since the last flake update, a class (`ok` under 7 days, `warning`
  under 14 days, `critical` at 14 days or more), and a tooltip with the date.
- A missing lock file emits `{"text":"?","class":"critical","tooltip":"no
  flake.lock"}`.
- The current format is a Nerd Font snowflake followed by the text; the draft
  keeps that glyph and uses `{text}`.

## 6. Tray (reduced v1)

### Current Waybar behavior

- `group/tray-drawer` contains `custom/expand` and `tray`, is horizontal, and
  uses a 200 ms drawer transition.
- `custom/expand`: `format = "❮"`, `tooltip = false`.
- `tray`: `icon-size = 12`, `spacing = 4`.
- CSS: tray and expand use `padding: 0 4px`, `font-weight: 600`, opacity 1.

### obar reduced v1

- One `tray` widget with `icon_size = 12` (range 4..64) and `spacing = 4`
  (range 0..64). `drawer = false` is accepted for forward compatibility; any
  other value is rejected. Right-click, menu, and drawer keys are rejected.
- The widget registers as a StatusNotifierHost with an existing
  `org.kde.StatusNotifierWatcher`, reads `RegisteredStatusNotifierItems`, and
  follows registered/unregistered signals and item property changes. If the
  watcher or session bus is missing, the widget measures zero width and a
  timer retries; there is no crash or per-frame log spam.
- Items are read asynchronously through one queued `org.freedesktop.DBus.Properties.GetAll`
  at a time. `Id`, `Title`, `Status`, `IconName`, and `IconPixmap` are used. The
  largest usable `a(iiay)` ARGB32 pixmap is aspect-fit into the configured icon
  size with nearest-neighbour sampling and transparent centered padding.
- `Status = Passive` items are not published to the widget; Active,
  NeedsAttention, and empty/unknown status values stay visible. The filter is
  applied when properties are committed, so a live Passive transition removes
  the item and its width immediately.
- When no usable pixmap exists, `IconName` is resolved through
  `$XDG_DATA_HOME/icons`, each `$XDG_DATA_DIRS/icons`, `~/.icons`,
  `/run/current-system/sw/share/icons`, and `/usr/share/icons`. hicolor PNG
  sizes nearest to `icon_size` (16/22/24/32/48/64/128) are preferred, and other
  themes are only consulted when hicolor has no PNG. PNGs are decoded to
  straight RGBA with libpng.
- Icons are rendered by a small GLES3 textured-quad renderer, and decoded icons
  are cached by item key, revision, and icon size. SVG decoding is not
  implemented; an SVG-only or unresolvable `IconName` draws a visible neutral
  placeholder.
- Left click calls the item's asynchronous SNI `Activate`. The number of items
  determines the width (`n * icon_size + (n - 1) * spacing`); an empty tray
  takes no space.
- No separate `expand` widget and no generic `group` type exist.

### Deferred and explicitly not working yet

- The drawer and its chevron, including `drawer = true`, `drawer_glyph`, and
  the 200 ms transition.
- Right-click DBusMenu menus, including submenus, menu icons, checkboxes,
  keyboard navigation, and lazy menus.
- SVG icons and symbolic recoloring.
- Hover states and tooltips.

### Why this is a deliberate simplification

Waybar's group is a generic container that can hold arbitrary modules and has
its own layout, drawer, and event semantics. `obar` needs exactly one tray.
Splitting the work lets the reduced v1 ship icons and activation while the
drawer and menu surface are designed and tested separately. If a real need for
arbitrary groups appears later, it can be designed then; it should not be a v1
feature.

### DBusMenu complexity and limitations

- StatusNotifierItem tells the bar that an item exists; DBusMenu supplies the
  actual menu. They are separate D-Bus interfaces and both can change at runtime.
- Menus can contain submenus, separators, checkboxes, radio items, icons,
  shortcuts, disabled items, and dynamically changing labels. Some applications
  build menus lazily.
- Menu positioning must account for bar position, monitor bounds, fractional
  scale, and drawer anchoring.
- The reduced v1 does not implement DBusMenu or a drawer. Right-click menus,
  chevrons, and drawer anchoring remain later work and are documented as known
  v1 limitations. Menu icons, keyboard navigation, and hover-expanded submenus
  remain later polish even after menus land.
- If `org.kde.StatusNotifierWatcher` is unavailable, the reduced v1 hides the
  tray, logs the reason once, and retries. If an item registers after the bar
  starts, the watcher signal adds it without a restart.
- SVG tray icons are not decoded in the reduced v1. `IconName` resolves to PNGs
  in XDG icon themes, but an SVG-only item shows a visible neutral placeholder.
  Symbolic recoloring is also deferred.

## 7. System widgets

### CPU

Current Waybar behavior:

- `format = "cpu {usage}%"`.
- `interval = 2`.
- `on-click = "foot -e btop"`.
- `states.critical = 92`.
- `tooltip = true`.
- CSS: `#cpu.critical` uses the danger color.

obar mapping:

- Read aggregate CPU counters from `/proc/stat` in the shared system sampler.
- Usage is `100 * (delta_total - delta_idle) / delta_total`, clamped to 0-100
  and displayed as an integer.
- Poll every 2 s; coalesce with other 2 s widgets into one wakeup.
- At 92% or above, use `critical_color`.
- Left click runs `foot -e btop`.
- The current config does not set a tooltip format, so Waybar's default applies.
  `obar` is not required to match that default. The v1 tooltip shows the overall
  usage in the documented format; per-core tooltips and history are later.

### Temperature

Current Waybar behavior:

- `format = "{temperatureC}°C"`.
- `interval = 5`.
- `thermal-zone = 0`.
- `critical-threshold = 85`.
- `tooltip = false`.
- CSS: `#temperature.critical` uses the danger color.

obar mapping:

- Read `/sys/class/thermal/thermal_zone<zone>/temp` (millidegrees Celsius) or
  the matching hwmon sensor. `-1` selects the hwmon/thermal priority scan; if a
  configured zone is missing, fall back to that scan. If no sensor is readable,
  show `--`.
- Display an integer Celsius value.
- Poll every 5 s.
- At 85°C or above, use `critical_color`.
- No tooltip and no click action in the current configuration.
- CPU and temperature are visually grouped like one Waybar module. The
  examples use CPU `padding_left = 6`, `padding_right = 3`, `margin = 0` and
  temperature `padding_left = 3`, `padding_right = 6`, `margin = 2`: a 6px
  text-to-text gap, 6px on the group's outer left, and 6px + 2px on its outer
  right. There is no separator dot.

### Memory

Current Waybar behavior:

- `format = "mem {used:0.1f}gb"`.
- `interval = 2`.
- `on-click = "foot -e btop"`.
- `tooltip-format = "{used:0.1f}G / {total:0.1f}G"`.

obar mapping:

- Read `MemTotal` and `MemAvailable` from `/proc/meminfo`; used is
  `MemTotal - MemAvailable`.
- Values are GiB (base 1024), displayed with one decimal.
- The lowercase `gb` in the format is a literal label, not a unit conversion.
  Keep it to preserve the current appearance.
- Poll every 2 s; share the sampler with CPU.
- Left click runs `foot -e btop`.
- Tooltip is enabled with the explicit format above. Swap is not shown in v1.

### Disk

Current Waybar behavior:

- `format = "disk {percentage_used}%"`.
- `interval = 30`.
- `on-click = "foot -e btop"`.
- `path = "/"`.
- `tooltip-format = "{used} / {total} ({percentage_free}% free)"`.

obar mapping:

- Use `statvfs` on the configured path.
- `used = total - free`; `percentage_used = 100 * used / total`;
  `percentage_free = 100 * free / total`.
- Display used percentage as an integer.
- Poll every 30 s.
- Left click runs `foot -e btop`.
- Tooltip uses humanized used/total sizes and the free percentage. A single
  mount is enough for v1; a mount list or multiple disk widgets is later.

### Network

Current Waybar behavior:

- `format-wifi = "wifi {essid}"`.
- `format-ethernet = "eth {ifname}"`.
- `format-disconnected = "wifi --"`.
- `interval = 3`.
- `on-click = "foot -e wifitui"`.
- Wi-Fi tooltip: `{essid} ({frequency} GHz)\n⇣{bandwidthDownBytes}
  ⇡{bandwidthUpBytes}`.
- Ethernet tooltip: `⇣{bandwidthDownBytes}  ⇡{bandwidthUpBytes}`.
- Disconnected tooltip: `Disconnected`.
- CSS: `#network.disconnected` uses the danger color.

obar mapping:

- Primary backend: NetworkManager over D-Bus. Track the active connection type,
  Wi-Fi SSID, interface name, and frequency.
- Rates: sample `/proc/net/dev` for the active interface and compute bytes per
  second over the interval. Coalesce with the 3 s timer.
- Frequency: normalize to GHz. If the backend reports MHz, divide by 1000;
  display one decimal.
- Bandwidth: humanize with decimal SI units (`B/s`, `kB/s`, `MB/s`, `GB/s`).
  The token names `{bandwidthDownBytes}` and `{bandwidthUpBytes}` are kept for
  Waybar familiarity, but the rendered value is a rate, not a raw byte count.
- Disconnected state uses `format_disconnected` and the danger color.
- Left click runs `foot -e wifitui`.
- Tooltips use the configured formats. `\n` is a literal newline.
- NetworkManager is the primary source. If it is unavailable, v1 should show a
  clear disconnected/unknown state rather than guessing. A read-only fallback
  via `/sys/class/net` and `iw` is later work.
- VPN, cellular, and per-interface selection are out of scope for v1.

### Volume

Current Waybar behavior:

- `format = "vol {volume}%"`.
- `format-muted = "vol muted"`.
- `on-click = "foot -e wiremix"`.
- `on-click-right = "pamixer -t"`.
- `scroll-step = 5`.
- `tooltip-format = "vol {volume}%"`.

obar mapping:

- Use libpulse against the default output sink. PipeWire's PulseAudio
  compatibility server is the expected backend. Input volume is later work.
- The implemented service subscribes to sink and server changes. Because
  libpulse's mainloop does not expose its descriptors through the bar's poll
  interface, a 500 ms `timerfd` drives a non-blocking
  `prepare`/`poll`/`dispatch` pump. This also acts as a reconnect fallback.
- Display volume as an integer percentage and show `format_muted` when muted.
  Implemented tokens are `{volume}` and `{muted}`; `{muted}` renders `muted`
  or `false`, and `{volume}` renders `--` when the server is unavailable.
- Scroll changes volume by `scroll_step` percentage points per step (default 5,
  range 1-100).
- Left click, right click, tooltips, `device`, styling, and padding are not
  implemented yet. The target interaction is left click `foot -e wiremix` and
  right click `pamixer -t`; these external tools remain the user's choice.
- If the audio server is unavailable, the widget shows the disabled `--` state,
  logs once, and retries after about 5 seconds. No per-application mixer in v1.

### Battery

Current Waybar behavior:

- `format`, `format-charging`, `format-discharging`, and `format-plugged` are all
  `bat {capacity}%`.
- `interval = 5`.
- `on-click = "~/Scripts/power-profile-menu"`.
- `states.critical = 10`, `states.warning = 20`.
- Charging tooltip: `{power:>1.0f}W↑ {capacity}%`.
- Discharging tooltip: `{power:>1.0f}W↓ {capacity}%`.
- CSS: warning uses `#7a8b6e`, charging uses `#8fa3ad`, critical uses `#6b3a3a`.

obar implementation:

- `BatteryService` reads `/org/freedesktop/UPower/devices/DisplayDevice` with an
  asynchronous `org.freedesktop.DBus.Properties.GetAll` call, then refreshes on
  UPower `PropertiesChanged` signals and a configurable fallback `timerfd`
  (default 5 s). It never blocks the Wayland thread on a property call.
- The service tracks capacity, state, presence, power-supply status, and energy
  rate. Capacity is rounded and clamped to 0-100; `{power}` is absolute watts
  with one decimal by default.
- `format`, `format_charging`, `format_discharging`, and `format_plugged` select
  the text by UPower state. `{state}` renders `charging`, `discharging`,
  `plugged`, or `unknown`; pending states map to the corresponding token.
- Warning and critical thresholds default to 20 and 10. Color precedence is
  critical, warning, charging, then normal.
- If UPower is unavailable or no display device exists, the widget shows `--`
  tokens and logs once. Multiple batteries are not enumerated; the display
  device is the aggregate UPower reports.
- Click actions and tooltips are deferred. The target left click is
  `~/Scripts/power-profile-menu`; the target tooltip uses the configured power
  and capacity formats.

### Clock

Current Waybar behavior:

- `format = "{:%H:%M}"`.
- `format-alt = "{:%a, %d %b %Y}"`.
- `tooltip = false`.
- No explicit click action in the config.

obar mapping (implemented):

- Use the system local time and a documented `strftime` subset. Formats accept
  bare `strftime` (`"%H:%M"`) or Waybar-style fields (`"{:%H:%M}"`) with literal
  text and `{{`/`}}` escaping. No C++20 timezone database and no i18n.
- A realtime `timerfd` wakes at the next minute boundary, or the next second
  boundary when the format renders seconds (`%S`, `%T`, `%X`, `%r`, `%c`, `%s`).
- `format_alt` is parsed and stored but is not bound to a click action yet.
- `tooltip = false`; `tooltip = true` is rejected as not implemented. Per-widget
  color and font weight are not accepted yet; horizontal `padding`,
  `padding_left`, `padding_right`, and `margin` are accepted for every widget
  type. Vertical per-edge padding is not accepted.

## 8. Data normalization and format tokens

`obar` does not aim for exact Waybar format-token compatibility. It defines a
small, documented subset. Unsupported tokens are logged and rendered literally
or replaced with `--`, depending on the widget.

### Format syntax

- Plain tokens: `{name}`, `{usage}`, `{temperatureC}`.
- Numeric precision: `{used:0.1f}`. Only fixed-point precision (`0.Nf`) is
  supported in v1.
- Clock: `{:%H:%M}` with `strftime` tokens such as `%H`, `%M`, `%a`, `%d`,
  `%b`, `%Y`. Not every `strftime` extension is guaranteed.
- Literal text, spaces, arrows, and unit suffixes are preserved.

### Token table

| Widget | Documented tokens | Notes |
| --- | --- | --- |
| `workspaces` | `{name}`, `{id}`, `{index}` | `{name}` is the default; output filtering is not a token |
| `media` | `{artist}`, `{title}`, `{status}`, `{player}` | Missing metadata falls back to empty text or player name |
| `custom` | `{text}`, `{}` | `{}` is an alias for `{text}` |
| `cpu` | `{usage}` | Integer percent |
| `temperature` | `{temperatureC}` | Integer degrees Celsius |
| `memory` | `{used}`, `{total}`, `{percentage_used}`, `{percentage_free}` | GiB values; percentage tokens are integers |
| `disk` | `{used}`, `{total}`, `{percentage_used}`, `{percentage_free}` | GiB values for used/total; percentages are integers |
| `network` | `{essid}`, `{ifname}`, `{frequency}`, `{bandwidthDownBytes}`, `{bandwidthUpBytes}` | Frequency in GHz; bandwidth tokens render a humanized rate |
| `volume` | `{volume}`, `{muted}` | Integer percent (`--` when unavailable); `{muted}` is `muted` or `false` |
| `battery` | `{capacity}`, `{power}`, `{state}` | Capacity percent; power in watts with one decimal |
| `clock` | `strftime` tokens | `{:%H:%M}` style |

### Units

- Memory: base-1024 GiB. The current format's lowercase `gb` is a literal label.
- Disk: base-1024 GiB for used/total; percentages are integers.
- Network: decimal SI for bandwidth (`1 kB/s = 1000 B/s`), not GiB. Frequency is
  GHz with one decimal.
- CPU: integer percent, clamped to 0-100.
- Temperature: integer degrees Celsius.
- Battery power: watts, one decimal, absolute value; the format supplies the
  charging/discharging arrow.
- Volume: integer percent, 0-100 in v1.
- Clock: local time, no seconds unless a format explicitly includes `%S`.

## 9. Styling model

The schema uses a small set of fields, not CSS.

Global colors:

```toml
[colors]
background = "#121212"
foreground = "#d0d0d0"
warning = "#7a8b6e"
danger = "#6b3a3a"
charging = "#8fa3ad"
workspace_active_bg = "#333333"
workspace_occupied = "#a0a0a0"
workspace_empty = "#505050"
```

Per-widget fields:

- `color`, `background`
- `padding`, `padding_left`, `padding_right`, `margin` (horizontal pixels,
  implemented; 0..64). `padding` is a shorthand that sets both sides;
  `padding_left`/`padding_right` override it regardless of TOML key order.
  `margin` is the right margin.
- `font_weight`
- `warning_threshold`, `critical_threshold`
- `warning_color`, `critical_color`, `charging_color`, `active_color`,
  `disconnected_color`
- `paused_opacity`
- Workspace-specific: `active_background`, `active_color`, `occupied_color`,
  `empty_color`

The current CSS gives the grouped text widgets `margin: 2px 2px 0 0`,
`padding: 2px 6px`, and `font-weight: 600`. Horizontal spacing now matches the
CSS model with `padding = 6` and `margin = 2` by default, except workspaces,
which defaults both to 0. Per-edge horizontal padding is modeled: the runnable
and target examples set CPU `padding_left = 6`, `padding_right = 3`, `margin =
0` and temperature `padding_left = 3`, `padding_right = 6`, `margin = 2`, so the
pair reads `cpu N% M°C` with a 6px text-to-text gap and normal 6px/2px outer
edges. Font weight is not implemented yet. The tray accepts the same per-widget
padding fields; the runnable example uses `padding = 4`. Waybar's
`tray`/`custom/expand` use `padding: 0 4px`; the expand widget and drawer are
deferred.

There is no CSS selector engine, gradient engine, or arbitrary style parser in
v1. Tooltip colors come from the global background and foreground. Rounded
corners, vertical per-edge padding, and richer tooltip theming are later work.

## 10. MVP vs later

| Capability | MVP | Later / optional |
| --- | --- | --- |
| Bar surface | Bottom/top, height, exclusive zone, spacing, edge padding, per-widget per-edge horizontal padding/margin, font, left/center/right groups | Animations, auto-hide, vertical per-edge styling, margins UI |
| Multi-monitor and fractional scale | Correct layout and scale-aware text | Per-monitor overrides beyond the basics |
| Workspaces | niri/sway auto-backend widget, events, click/scroll, active/occupied/empty/urgent colors, focused-output filtering | Workspace icons, selectable-output UI, per-output styling |
| Clock | `format`, `format_alt`, no seconds, tooltip off | Seconds, timezones, calendar popup |
| CPU | Usage, 2 s interval, critical 92, click btop, basic tooltip | Per-core tooltip, graphs, history |
| Temperature | Thermal zone 0, 5 s interval, critical 85, no tooltip | Sensor picker UI, multiple sensors |
| Memory | Used/total GiB, 2 s interval, click btop, tooltip | Swap, per-process detail |
| Disk | One path, 30 s interval, percentage, free/total tooltip, click btop | Mount list, multiple disks |
| Network | Wi-Fi/Ethernet/disconnected, SSID/interface, rates, 3 s interval, click wifitui, tooltip | VPN/cellular, backend fallback, interface picker |
| Volume | Output volume/mute, configurable scroll step, muted format, reconnect | Click wiremix, right-click pamixer, tooltips, per-application mixer, input volume |
| Battery | Capacity, state, power rate, thresholds, warning/critical/charging colors | Click power menu, power tooltip, multiple batteries, charge limits |
| Media | Artist/title, paused opacity, stopped hidden, max length 55, click/middle/right actions | Album art, title scrolling, player picker |
| Custom widgets | `exec`, interval, JSON/plain, `{text}`, tooltip, class/state, signal refresh, clicks | Native screen-recording and last-updated widgets |
| Tray | Reduced v1: ARGB or IconName PNG icons, Passive filtering, visible placeholder, left-click activate, zero-width when absent | Drawer and chevron, DBusMenu/right-click menus, SVG, hover, tooltips, pinning |
| Tooltips | Basic tooltips for modules that request them | Rich multi-line/per-core tooltips and hover timing |
| Config | One TOML file, explicit widget types, hot reload | GUI settings, migration tools |
| Styling | Global colors and simple per-widget fields | Gradients, borders, radius engine, CSS compatibility |
| Graphs/history | None | CPU/memory/network graphs |

## 11. Known gaps and risks

| Gap or risk | Impact | Draft handling |
| --- | --- | --- |
| Exact Waybar format-token compatibility | Medium | Not a goal. Documented subset in section 8; unsupported tokens are logged or rendered literally. |
| Network backend differences | Medium | NetworkManager is primary. iwd, wpa_supplicant, VPN, and cellular behavior may differ or be absent; fallback is later. |
| Frequency availability | Low | Some backends do not report frequency. Omit the parenthetical or show unknown; do not fabricate a value. |
| UPower availability | Medium | No battery or no UPower shows `--` tokens and logs once; multiple batteries are aggregated by the UPower display device. |
| Audio server availability | Medium | No PulseAudio/PipeWire shows a disabled state and logs it. |
| Tray DBusMenu complexity | High | Reduced v1 ships icons and activation only. Drawer/chevron and right-click DBusMenu menus including submenus are deferred and documented as known v1 limitations. |
| Tray SVG and icon-theme icons | Medium | ARGB32 `IconPixmap` and XDG hicolor PNG `IconName` data are decoded in v1; SVG-only or unresolvable names show a visible placeholder. SVG and symbolic recoloring are deferred. |
| Custom script JSON compatibility | Medium | Only `text`, `tooltip`, and `class` are interpreted. Extra keys are ignored. |
| Custom script signal target | Medium | Current scripts signal `waybar`; they must signal `obar` or use a configurable command. Documented in section 5. |
| Niri IPC changes | Medium | Keep all niri details in one backend; widgets see a normalized workspace model. |
| Sway IPC differences | Low | Keep all sway details in one backend; use semantic actions where possible. |
| Thermal zone numbering | Medium | `thermal_zone = 0` is explicit. Missing sensors show a disabled value; hwmon fallback is later. |
| Glyph and font availability | Medium | Nerd Font glyphs in the current config may be missing. The bar should fall back visibly, not render boxes silently. |
| Multiple batteries / desktops | Low | v1 uses the UPower display-device aggregate; per-battery widgets and charge limits are later. |
| Per-edge CSS layout | Low | Horizontal per-edge padding/right margin are implemented, including CPU/temperature grouping. Vertical per-edge padding and tooltip padding are later. |
| Memory target | Medium | Measure the vertical slice before adding all modules; do not assume the target is met. |
| License contamination | High | No Tide GPL code or text is used. Noctalia is an MIT design reference only where noted. |

## 12. Example configuration

The runnable example in [`../examples/obar.toml`](../examples/obar.toml) uses
the currently accepted workspaces, cpu, temperature, memory, disk, network,
volume, battery, clock, and tray widgets. The full target configuration is in
[`../examples/full.toml`](../examples/full.toml) and is not accepted until the
remaining widgets land. Both use the final `[bar.main]`,
`[colors]`, and `[widget.<name>]` schema documented in
[`ARCHITECTURE.md`](ARCHITECTURE.md) section 9; remaining per-widget token
details are tracked by P-004. For the full target config in particular:

- Workspace scroll actions are semantic (`focus-prev`/`focus-next`) rather than
  the current explicit niri commands, so one widget can serve both compositors.
- Custom formats use `{text}`; `{}` remains an accepted alias.
- Clock `format_alt` is present but not bound to a click action, matching the
  absence of an explicit `on-click` in the current Waybar config.
- The tray is a reduced v1: ARGB `IconPixmap` or XDG hicolor PNG `IconName`
  icons, Passive filtering, and left-click activation. The drawer, chevron,
  right-click DBusMenu menus, SVG decoding, hover, and tooltips are deferred.
  There is no `expand` widget.
- Vertical per-edge padding is not modeled; CPU/temperature grouping uses the
  implemented horizontal per-edge `padding_left`/`padding_right` keys.
