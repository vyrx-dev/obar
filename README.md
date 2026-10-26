# obar

A small, native Wayland bar for **niri** and **sway**.

`obar` is meant to be the bar I actually want: the same modules as my Waybar
setup, but with one process, no GTK/Qt, no JavaScript/QML runtime, no plugin
system, and no continuous animation loop when nothing is happening.

**Status: early implementation.** The research and design documents are
complete, and the first vertical slice is under construction.

Currently working:

- A native Wayland layer-shell bar with a solid background.
- FreeType/HarfBuzz text rendering at 11px.
- Live sway workspaces over native IPC, with active/occupied/empty/urgent
  states and automatic reconnect/rediscovery.
- Network status from NetworkManager over sd-bus (`wifi <ssid>`,
  `eth <ifname>`, or `wifi --`), refreshed every 3 seconds.

Next up: config + bar layout (moving the hardcoded workspaces and network into
TOML-driven modules), then workspace pointer input and the niri backend. The
remaining modules, multi-output, and fractional scaling are still pending. See
[`docs/PROGRESS.md`](docs/PROGRESS.md) for the honest phase-by-phase plan.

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
| [`examples/obar.toml`](examples/obar.toml) | Example configuration that mirrors the current Waybar setup |

## License

MIT. See [`LICENSE`](LICENSE) and [`NOTICE`](NOTICE) for third-party
attribution.

Tide Island is GPL-3.0, so it is used as a design reference only. No Tide source
code may be copied into this MIT project. Noctalia is MIT; derived workspace
parser logic is attributed in [`NOTICE`](NOTICE).
