# Requirements

This file is the source of truth for what `obar` is trying to be. If a change
does not serve these requirements, it belongs in a later phase or not at all.

## 1. User and use case

The primary user is me: a niri/sway user on NixOS with a hand-written Waybar
configuration. I want the same information and interactions at a glance, but I
want the bar to be fast, smooth, small in memory, and easy to keep working over
time.

The project is public so a similar user can drop it in, adjust one TOML file,
and use it without learning a framework. It is not a platform for extensions.

## 2. Current setup being replaced

Measured on this machine (sway session, Waybar 0.15.0):

- Waybar idle: **79.8 MB RSS / 40.7 MB PSS**
- Bar: bottom, height 28, top layer, exclusive zone, spacing 0
- Font: Inter 11px, dark palette (`#121212` background, `#d0d0d0` foreground)
- Left: `sway/workspaces`, `niri/workspaces`
- Center: `mpris`
- Right: `custom/screenrecording-indicator`, `custom/last-updated`, `cpu`,
  `temperature`, `memory`, `disk`, `network`, `pulseaudio`, `battery`, `clock`,
  `tray`
- Tray is wrapped in a `group/tray-drawer` together with `custom/expand`

The detailed behavior of every module is mapped in
[`MODULES.md`](MODULES.md).

## 3. Functional requirements

### Bar surface

- **FR-1** Create one bar per output (and support a selected monitor list).
- **FR-2** Support bottom and top positioning, layer-shell top/bottom layers,
  exclusive zone, margins, height, and padding.
- **FR-3** Reflow on output hotplug, resolution change, and fractional scale
  change.
- **FR-4** Reload configuration without restarting the process.
- **FR-5** Support left, center, and right module groups with fixed spacing.

### Modules

- **FR-6** Workspaces: read niri workspaces/active state and sway workspaces;
  click to focus; scroll to move focus.
- **FR-7** Clock: configurable time format, alternate format, no seconds unless
  requested.
- **FR-8** CPU: usage percent from `/proc/stat`, configurable interval,
  warning/critical thresholds, click action.
- **FR-9** Memory: used/total RAM from `/proc/meminfo`, configurable interval,
  click action.
- **FR-10** Temperature: CPU temperature from hwmon/sysfs, configurable sensor
  and interval, critical threshold.
- **FR-11** Disk: used percentage and free/total from `statvfs`, configurable
  path and interval.
- **FR-12** Network: Wi-Fi SSID, Ethernet interface, disconnected state,
  throughput, configurable interval, click action.
- **FR-13** Volume: default output volume and mute state, scroll step, click and
  right-click actions.
- **FR-14** Battery: percentage, charging/discharging state, power rate,
  warning/critical thresholds, click action.
- **FR-15** Media: active MPRIS player, artist/title, paused state, click
  play-pause, middle previous, right next.
- **FR-16** Tray: StatusNotifierItem icons, left-click activate, optional drawer
  with a chevron. Right-click DBusMenu menus, including submenus, are Phase 5
  work; until then they are an explicit known v1 limitation. The drawer is also
  staged: reduced v1 ships ARGB icons, XDG hicolor PNG `IconName` lookup with a
  visible placeholder fallback, Passive-item filtering, and left-click
  activation, while the drawer/chevron, DBusMenu, and SVG decoding are deferred.
- **FR-17** Custom command widgets: `exec`, `interval`, JSON or plain output,
  `{text}`, tooltip, CSS-like state class, optional signal-triggered refresh.
- **FR-18** Tooltips for modules that request them, including formatted values
  and bandwidth rates.
- **FR-19** Per-module click and scroll actions using commands; no IPC daemon is
  required for the first version.

### Behavior

- **FR-20** No busy loop. Redraw only on state change, input, or an active
  animation.
- **FR-21** Timers are coalesced. A module that is not configured is not polled.
- **FR-22** Failed scripts or missing services degrade to a visible disabled
  state; they do not crash or block the bar.
- **FR-23** Clear log messages with module names and actionable errors.

## 4. Non-functional requirements

- **NFR-1 Memory:** target below **30 MB PSS idle** and below **50 MB RSS idle**
  with the full module set. This is a prototype target and will be revised with
  measurements, not guessed forever.
- **NFR-2 CPU:** target below 0.3% of one core at idle on a normal desktop.
- **NFR-3 Latency:** input feedback within one frame; no visible input lag.
- **NFR-4 Startup:** visible bar within 200 ms on the reference machine.
- **NFR-5 Dependencies:** no GTK, Qt, QML, JavaScript engine, or web view. Keep
  the runtime dependency set small and document it.
- **NFR-6 Maintainability:** one binary, one config file, explicit module types,
  no plugin loader, no hidden background services.
- **NFR-7 Portability:** Wayland clients only. Linux only. niri and sway are the
  supported compositors.
- **NFR-8 Packaging:** buildable with Clang and CMake; Nix flake/dev shell for
  NixOS users.

## 5. Out of scope

- Compositors other than niri and sway (including Hyprland, KDE, dwl, labwc).
- Launcher, control center, notifications, lock screen, wallpaper, dock, OSDs,
  clipboard history, calendar, weather, or desktop widgets.
- A generic plugin system, Luau/Lua runtime, or plugin marketplace.
- A GUI settings application.
- A full CSS parser or Waybar style compatibility.
- Replacing `playerctl`, `btop`, `wiremix`, `wifitui`, or my shell scripts.
  These stay as configured click actions.
- Running arbitrary user code on every frame. Custom commands run on their own
  interval or signal only.

## 6. Acceptance criteria

The first usable release is accepted when:

1. It builds from a clean Nix dev shell with Clang and CMake.
2. It runs on sway and niri without GTK/Qt at runtime.
3. Every module in section 2 renders with the configured values.
4. Workspace click/scroll works on both compositors.
5. The tray shows icons, supports left-click activation and a drawer. Right-click
   DBusMenu menus, including submenus, are Phase 5 work and are explicitly
   documented as a known limitation until then.
6. Multi-monitor and fractional scaling do not overlap or clip content.
7. Idle memory is measured and reported against NFR-1.
8. The configuration is one readable TOML file with inline examples.
9. No Tide GPL source has been copied; Noctalia MIT reuse is attributed.

## 7. Open questions

Resolved in [`DECISIONS.md`](DECISIONS.md): language C++23/Clang (D-001), TOML
configuration (D-002), and v1 tray scope (D-013).

These remain intentionally unresolved until the prototype answers them:

- Is the final project name `obar` or a longer name?
- Do we implement tooltips in v1 or defer them until after the module set works?
- Is the measured memory target realistic with FreeType/HarfBuzz and a GLES
  renderer? The first prototype answers this.
- Does the custom command widget need full Waybar JSON compatibility, or only
  `text`, `tooltip`, and `class`?
