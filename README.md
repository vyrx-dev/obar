# obar

A small, native Wayland bar for **niri** and **sway**.

`obar` is meant to be the bar I actually want: the same modules as my Waybar
setup, but with one process, no GTK/Qt, no JavaScript/QML runtime, no plugin
system, and no continuous animation loop when nothing is happening.

**Status: early implementation.** The research and design documents are
complete, and the first vertical slice is under construction.

Currently working:

- A native Wayland layer-shell bar with a configured position, height, layer,
  exclusive zone, spacing, edge padding, font, and colors.
- TOML configuration with strict validation and readable file/line errors.
- Left/center/right bar layout driven by named module lists, with per-widget
  per-edge horizontal padding/right margin and flush-left workspaces.
- FreeType/HarfBuzz text rendering with the configured font and size.
- Live niri and sway workspaces over native IPC, with
  active/occupied/empty/urgent states and automatic reconnect/rediscovery.
  Every workspace keeps a stable slot, so focus changes never move labels; the
  active highlight appears immediately at the full slot size, like Waybar,
  without expanding, easing, or sliding between slots.
- Workspace click and scroll over Wayland pointer input, with a themed cursor
  and semantic `activate`/`focus-prev`/`focus-next` actions.
- Network status from NetworkManager over sd-bus (`wifi <ssid>`,
  `eth <ifname>`, or `wifi --`), refreshed on the configured interval.
- A configurable local clock with `strftime` formats, aligned to the next
  minute or second boundary.
- CPU usage, temperature, memory, and disk usage from `/proc`, hwmon/thermal,
  and `statvfs`, refreshed through one shared system sampler at the minimum
  configured interval.
- Output volume and mute from libpulse, updated through server/sink
  subscriptions with vertical scroll adjustment.
- Battery capacity, charging state, and power rate from UPower over
  asynchronous sd-bus, with warning/critical colors and a fallback interval.
- Media artist/title and playback state from MPRIS over asynchronous sd-bus,
  with paused opacity and UTF-8-aware truncation.
- StatusNotifierItem tray icons from ARGB pixmaps or XDG icon-theme PNG
  `IconName` lookup, with Passive items hidden and left-click activation.
  Unresolved names show a visible neutral placeholder. The drawer, right-click
  DBusMenu menus, SVG decoding, hover, and tooltips are deferred.

Next up: custom commands, then the tray drawer and DBusMenu menus.
Hot reload, volume click actions, tooltips, bandwidth rates, multi-output, and
fractional scaling are still pending. See
[`docs/PROGRESS.md`](docs/PROGRESS.md) for the honest phase-by-phase plan.

## Configuration

`obar` reads `$XDG_CONFIG_HOME/obar/obar.toml` (falling back to
`~/.config/obar/obar.toml`). Use `-c PATH` or `--config=PATH` to load a
different file. If no file exists at the default path, built-in defaults are
used. An explicitly requested file that is missing or invalid is an error and
exits with status 2.

The currently accepted widgets are `workspaces`, `network`, `clock`, `cpu`,
`temperature`, `memory`, `disk`, `volume`, and `battery`. The workspaces
widget accepts `backend = "auto"` (default), `backend = "niri"`, or
`backend = "sway"`; auto prefers `NIRI_SOCKET`, then `SWAYSOCK`, and disables
workspaces when neither is set. It also accepts `click = "activate"`,
`scroll_up = "focus-prev"`, and `scroll_down = "focus-next"`; empty scroll
values disable that direction. The clock accepts `format` and `format_alt`
(bare `strftime` or `{:<strftime>}` fields) and `tooltip = false`.

Spacing follows the reference Waybar model: `[bar.main] edge_padding` (default
0) insets the left and right sections, `spacing` is the gap between modules, and
each widget accepts horizontal `padding` (both sides), `padding_left`/
`padding_right` overrides, and `margin` (right side). Format strings are plain
text plus the documented tokens. Literal separators such as `·` or `|` are not a
separate widget type; put them in the format text of an adjacent module. The
runnable example groups CPU and temperature with per-edge padding instead of a
separator: CPU 6/3 + margin 0, temperature 3/6 + margin 2, so the pair reads
`cpu N% M°C` with a 6px text-to-text gap.

Defaults are `padding_left = 6`, `padding_right = 6`, and `margin = 2`, except
workspaces, which defaults all three to 0. Values are integers from 0 to 64.
Vertical per-edge styling, a CSS parser, and the settings UI are not
implemented.

The system widgets accept `format` and `interval` (1-3600 seconds). CPU adds
`critical_threshold` (default 92) and shows `cpu {usage}%`; temperature adds
`thermal_zone` (-1 for auto) and `critical_threshold` (default 85) and shows
`{temperatureC}°C`; memory shows `mem {used:0.1f}gb`; disk adds `path`
(default `/`) and shows `disk {percentage_used}%`. The volume widget targets
the default output sink and accepts `format` (default `vol {volume}%`),
`format_muted` (default `vol muted`), and `scroll_step` (default 5, range
1-100); click actions and tooltips are not implemented yet. The battery widget
reads the UPower display device and accepts `format`, `format_charging`,
`format_discharging`, `format_plugged` (all default `bat {capacity}%`),
`interval` (default 5), `warning_threshold` (default 20), and
`critical_threshold` (default 10); battery click actions and tooltips are not
implemented yet. The runnable example is
[`examples/obar.toml`](examples/obar.toml);
[`examples/full.toml`](examples/full.toml) documents the full target module set,
is runnable with the current binary, and keeps unsupported target fields as
"target-only, deferred" comments.

## Goals

- Reproduce the module set and daily behavior of my Waybar configuration.
- Run on niri and sway only.
- Stay responsive and smooth while using less memory than a GTK-based bar.
- Be small enough that one person can understand and maintain it.
- Be publishable as a straightforward MIT-licensed setup for people with a
  similar niri/sway desktop.

## Non-goals

- A full desktop shell, launcher, notification daemon, lock screen, or dock.
- Hyprland, KDE, dwl, or every other compositor.
- A plugin API, Lua/Luau runtime, or general-purpose scripting layer.
- 1:1 compatibility with Waybar's JSON/CSS configuration.
- GTK, Qt, QML, JavaScript, web views, or a CSS engine.

## Documentation

| File | Purpose |
| --- | --- |
| [`docs/REQUIREMENTS.md`](docs/REQUIREMENTS.md) | What the bar must do, for whom, and what it must not do |
| [`docs/RESEARCH.md`](docs/RESEARCH.md) | What Waybar, Tide Island, and Noctalia do; what to reuse, avoid, and license |
| [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) | Proposed process, event loop, renderer, UI, services, and file layout |
| [`docs/MODULES.md`](docs/MODULES.md) | Waybar-to-obar module mapping, data sources, and example config |
| [`docs/DECISIONS.md`](docs/DECISIONS.md) | Accepted and pending architecture decisions |
| [`docs/PROGRESS.md`](docs/PROGRESS.md) | Small, ordered implementation steps and current status |
| [`docs/CONTEXT.md`](docs/CONTEXT.md) | Handoff/state file and immediate next step |
| [`examples/obar.toml`](examples/obar.toml) | Runnable example using the currently accepted workspaces, system, network, volume, battery, and clock widgets |
| [`examples/full.toml`](examples/full.toml) | Runnable target module-set configuration; unsupported target widgets and keys are labeled deferred comments |

## License

MIT. See [`LICENSE`](LICENSE) and [`NOTICE`](NOTICE) for third-party
attribution.

Tide Island is GPL-3.0, so it is used as a design reference only. No Tide source
code may be copied into this MIT project. Noctalia is MIT; derived workspace
parser logic is attributed in [`NOTICE`](NOTICE).
