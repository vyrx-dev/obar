# Context

Single handoff/state file for a long implementation session. Read this first,
then [`PROGRESS.md`](PROGRESS.md) for the detailed phases and measurement gates.
Update this file and `PROGRESS.md` before starting and after finishing each step.

## 1. Identity and goal

`obar` is one native Wayland bar for **niri** and **sway**. It is C++23 built
with Clang, configured by one TOML file, rendered with direct EGL/GLES3, and
designed for low idle memory. It is MIT-licensed, single-process, and has no
plugins. It reproduces the user's Waybar module set and daily interactions
without GTK/Qt/QML/JavaScript, a CSS engine, or Waybar config compatibility.

Linux + Wayland only. One binary, one config file, explicit compiled widgets.

## 2. Current status

**COMPLETE (2026-10-29): tray `IconThemePath` icon resolution.** HEAD
`650f1f7` before the step, tests 18/18, tree clean except untracked `omarchy/`.
`TrayItem` now stores `icon_theme_path`, parsed from the SNI `GetAll`
`IconThemePath` string property and included in `trayItemContentEqual`, so a
theme-path change bumps the revision. Icon precedence is generic: a usable
`IconPixmap`, then the item's validated `IconThemePath`, then the XDG roots.
The item path accepts a direct `<path>/<icon>.png` or `<path>/<icon>` file and
the common `<path>/hicolor/<size>x<size>/<context>/...` and
`<path>/<size>x<size>/<context>/...` layouts, with a fixed size/context search
bound. Paths must be absolute, bounded, NUL/backslash-free, and traversal-free.
The cache remains keyed by item key with revision and icon size, so theme-path
changes invalidate it. Live debug showed the Steam item registered, published,
and resolved to
`/home/vyrx/.local/share/Steam/public/steam_tray_mono.png`; the final snapshot
had three visible items. The only generic path that removed a still-registered
Active item was a failed item `GetAll`, which previously erased the slot; a
property-reply failure now keeps the last content or registration placeholder
until the watcher unregisters the item. No app or icon name is hardcoded. KDE
Connect reported `Active` during the final live check (not `Passive` as in the
original report), so it correctly remained visible; Passive filtering is still
covered by the GL-free tests. Temporary debug output was removed before commit.
No push; `Tide-Island-New/` untouched and `omarchy/` not committed.

**COMPLETE (2026-10-29): per-output bars and workspace filtering.** HEAD
`b74e20d` before the step, tests 18/18, tree clean except untracked `omarchy/`.
`WaylandBackend` now binds `wl_output` v4 (when offered), tracks name/scale/
mode/done, exposes a stable output list, notifies add/remove, and never marks a
lost output as a required-global failure. `Bar` takes an optional `wl_output*`
and pins the layer surface to it; `output=nullptr` remains the startup fallback.
`Application` now owns heap-allocated `BarRuntime`s (one per output, each with
its own Bar, EGL renderer, rect/image/text renderers, and BarLayout) and shares
only the services. Output hotplug reconciles the runtime vector. EGL display
initialization is shared/refcounted across runtimes so removing one output does
not terminate another output's display. `PointerEvent` carries the target
`wl_surface`, and every bar surface is registered with the backend, so clicks
and scrolls dispatch to the matching runtime. `WorkspacesWidget` receives its
runtime output name; the pure `visibleWorkspacesForOutput` helper filters by
exact output and returns none for an output with no workspaces. Empty output
names keep the startup focused-output fallback. `show_all_outputs = true` is now
accepted and keeps showing every workspace. Nested headless sway with two
outputs showed runtime `HEADLESS-2` with workspaces `1@HEADLESS-2` and runtime
`HEADLESS-1` with `2@HEADLESS-1`; the final binary initialized one shared EGL
display and two GLES contexts (two window surfaces). `create_output` and
`output HEADLESS-2 unplug` added and removed one runtime while obar stayed
alive; unplugging `HEADLESS-1`, the last output, left obar running with no
runtimes, and `create_output` brought a bar back. SIGTERM exited 0. Input
routing across two surfaces was implemented
but not injected in headless sway; niri was not live-tested, though its
`workspace.output` is the same connector name exposed by `wl_output`. No push;
`Tide-Island-New/` untouched and `omarchy/` not committed.

**COMPLETE (2026-10-29): volume synchronization/latency.** HEAD `fe09e25`,
tests 17/17, tree clean except untracked `omarchy/`. Root causes: the libpulse
mainloop was driven only by a 500 ms timer and its own fds were not in the
app poll, so external sink/server events waited for a timer tick; subscription
handling only refreshed the tracked index, so default-sink switches and
NEW/REMOVE were missed; a failed lookup was logged on every 1 s retry; and
scroll queued a set request without pumping it. The service now registers a
`pa_mainloop_set_poll_func` wrapper that exposes libpulse fds through
`PollSource`, handles sink CHANGE/NEW/REMOVE and server events, resolves a
stale/default-less server via `pa_context_get_sink_info_list` matched against
`default_sink_name` (single-sink recovery, retained tracked sink for transient
names), retries lookups every 1 s, and rate-limits genuine failures. Scroll
pumps immediately, runs a 10 ms fast-pump burst for 250 ms, and holds the
optimistic target for at most 300 ms so an older authoritative reply cannot
flicker the UI. Pure `volumePercentFromAverage`, `volumeValueForPercent`, and
`selectDefaultSink` helpers are covered by the GL-free tests. Live evidence in
nested headless sway with the real binary: external volume 60% in 15 ms, mute
in 13 ms, default switch to PCI 45% in 18 ms, restore USB 60% in 15 ms, and
final volume 55% in 14 ms, with no `[service/volume]` errors; the probe measured
`adjustVolume(+5)` in 16 µs with `pactl` already at 60%. Limitation: pointer
scroll cannot be injected into headless sway, so the obar-side measurement used
the same `VolumeService`/poll path; a fullscreen terminal can hide the layer
surface so `eglSwapBuffers` blocks, hence live widget verification used the
nested compositor. No push; `Tide-Island-New/` untouched and `omarchy/` not
committed.

**COMPLETE (2026-10-29): tray regressions.** HEAD `177efdf`, tests 17/17 after
adding the icon-theme target, tree clean except untracked `omarchy/`. The live
watcher exposed three items: Telegram (`:1.66/StatusNotifierItem`, Active,
IconPixmap), blueman (`:1.38/org/blueman/sni`, Active, IconName
`blueman-tray`, no IconPixmap), and KDE Connect (`:1.31/StatusNotifierItem`,
Passive, IconName `kdeconnectindicatordark`, no IconPixmap). The tray now
filters Passive items in the published snapshot and in the property-commit
path, so a live Passive transition removes the item and its width. A new
`tray_icon_theme` helper resolves IconName through XDG icon roots, prefers
hicolor PNG sizes nearest to `icon_size`, falls back to other themes only when
needed, and decodes PNG with libpng into straight RGBA for the existing
ImageRenderer. IconPixmap keeps precedence; decoded/failed icons are cached by
item key, revision, and icon size with stale-entry pruning. Unresolved icons
draw a clearly visible neutral placeholder. SVG decoding, the drawer,
DBusMenu/right-click, hover, and tooltips stay deferred. Verified with
configure/build, `ctest` 17/17, clang-format, `git diff --check`, and a 3-second
live smoke whose temporary debug output showed a final 2-item snapshot and
blueman decoded from the hicolor 16px PNG.

**COMPLETE (2026-10-29): `examples/full.toml` is runnable.** The checked-in
target config now loads and runs with the current binary. Only implemented
widget types and accepted keys are active: workspaces, media, cpu, temperature,
memory, disk, network, volume, battery, clock, and tray. The two custom widgets
(`screenrecording`, `last-updated`), per-widget `click`/`tooltip`, per-widget
colors/weights, tooltip formats, volume `device`, and the tray drawer/menu keys
remain as adjacent "target-only, deferred" comments. The volume widget stays in
`modules_right` with `type`, `format`, `format_muted`, and `scroll_step`; the
tray keeps v1 `type`/`icon_size`/`spacing`/`drawer = false`/`padding`. A config
test now asserts `examples/full.toml` parses and keeps volume and tray active.
Verified with build, `ctest` 16/16, clang-format, `git diff --check`, and a
3-second smoke run that reached EGL/GLES with no `unknown key` error.

As of 2026-10-29: **research and design are complete; steps 1A, 1B, 1C, 1D,
1E, 1F, and 1G plus niri workspaces, the clock, the system widgets, the
volume widget, and the media/MPRIS v1 widget are complete, including the 1B
review-hardening fixes, the 1D IPC fixes, the 1E network hardening fixes, the
1F config/layout fixes, the 1G pointer input plus workspace click/scroll work,
the niri event/action socket backend, the clock format/service/widget, the
CPU/temperature/memory/disk widgets, the libpulse volume service/widget, and the
asynchronous sd-bus MPRIS service/widget with their config and application
wiring. The Waybar spacing/layout fix is complete: it adds
`edge_padding` plus per-widget horizontal `padding`/`margin`, and removes the
hardcoded 8px edge inset. The workspace stabilization step is also complete:
every visible workspace owns a stable padded slot and labels never move on
focus changes. Workspace focus is immediate and static, like Waybar: the active
highlight is drawn at the full slot width x (line height + 6px), centered, in
the same frame as the focus change. There is no expansion, easing, animation
state, widget animation hook, or frame timer. The generic one-shot `FrameTimer`
was removed, so idle has no frame wakeup. The global font-weight fix is also
complete: `[bar.main] font_weight` defaults to 600 and resolves Inter SemiBold
through `FcWeightFromOpenType`, matching Waybar's CSS weight while keeping the
11px size. Per-widget weights remain deferred.**
The Nix dev shell, CMake skeleton, protocol generation, and a Wayland
layer-shell bar now exist. The bar connects to Wayland, creates one
bottom-anchored 28px layer surface on the top layer with an exclusive zone, and
clears a solid `#121212` background through EGL/GLES3. It runs a `poll` loop
with `signalfd` and exits cleanly on SIGINT/SIGTERM. Text renders at 11px
through Fontconfig, FreeType, HarfBuzz, a shelf-packed R8 glyph atlas, and a
textured-quad shader. Step 1D replaced the static `1  2  3` sample with live
sway workspaces: a native i3/sway IPC backend uses `GET_WORKSPACES` and
`GET_TREE`, subscribes to `workspace` and `window` events, parses JSON with
yyjson, and counts Wayland and X11 leaf windows for occupancy. A solid-rect
renderer and text measurement support a left-aligned workspace strip with
active `#333333` background, active/occupied `#a0a0a0` text, empty `#505050`,
and urgent `#6b3a3a`. Missing `SWAYSOCK` disables workspaces without crashing.
Niri workspaces use the same widget through `WorkspaceBackend`, `NiriState`,
and `niri_ipc`, with persistent event/action sockets and reconnect backoff.

The 1D fixes make all command IPC asynchronous: both the command and event
sockets are registered with the poll loop, requests are queued and written with
non-blocking `send(MSG_NOSIGNAL)`, replies are parsed incrementally from
complete frames, and the Wayland thread never waits on a compositor reply.
Reconnect re-reads `SWAYSOCK` and falls back to the newest
`$XDG_RUNTIME_DIR/sway-ipc.*.sock` after a short connect check. Window counts
are keyed by output and name, and only leaf nodes count. Noctalia attribution
and the Tide design-reference note are in `NOTICE`.

Step 1E adds a NetworkManager service and a right-aligned network label. It
opens the system bus once, reads `PrimaryConnection`, the active connection
`Type`/`Id`/`Devices`, the active access point `Ssid` for Wi-Fi (falling back
to the connection Id), and the device `Interface` for Ethernet (also falling
back to the Id). The bar shows `wifi <ssid>`, `eth <ifname>`, or `wifi --` in
`#d0d0d0`, with disconnected/danger `#6b3a3a`, refreshed every 3 seconds by a
timerfd in the poll loop. A missing NetworkManager, a stopped service, or a
missing primary connection produces the disconnected snapshot. Missing optional
properties (connection `Id`, `Devices`, access point `Ssid`, device
`Interface`) may still produce a connected snapshot with fallback text, such as
`wifi --` or `eth --`; malformed optional data is sanitized rather than treated
as disconnection. A failed NetworkManager call degrades gracefully without
crashing.

The 1E hardening fixes make SSID handling safe for arbitrary D-Bus bytes:
trailing NULs are stripped, UTF-8 is validated, embedded control characters are
rejected, and invalid data falls back to the connection Id. Connected Ethernet
with no interface name now formats as `eth --` instead of drawing `wifi --`
with foreground styling. Timer-fd `POLLERR`/`POLLHUP`/`POLLNVAL` disable the
refresh instead of busy-looping and show the disconnected state, and a failed
`sd_bus_set_method_call_timeout` is logged.

Step 1F adds a strict TOML configuration loader and a config-driven bar
layout. `src/config` owns `BarConfig`, `WidgetConfig`, `Config`,
`ConfigResult`, `loadConfig`, `parseConfig`, `defaultConfig`, and
`defaultConfigPath`; `bar/bar.h` now includes `config/config.h` and derives the
exclusive zone from `exclusive ? height : 0`. The loader accepts only
`workspaces` and `network`, validates bar/color/widget keys and values, rejects
unknown keys and bad format tokens, and reports source path plus line/column.
`src/ui/widget.h` defines the small widget interface; `bar/bar_layout` builds
left/center/right sections from named module lists, measures them, and aligns
left at 8px and right at width-8 with configured spacing. `application` uses
the configured geometry/colors/font and network interval, and renders only the
background if a configure arrives before the layout is ready.

Step 1G adds pointer input and workspace click/scroll. `WaylandBackend` binds
`wl_seat` (version 7), `wl_pointer`, and `wl_shm`, loads a cursor theme through
libwayland-cursor, and accepts pointer events only for the bar surface. A
missing shm global or cursor theme logs once and leaves input working without a
custom cursor. `BarLayout` reuses one geometry/hit-test path for drawing,
clicks, and scrolls; the workspaces widget activates a clicked workspace and
maps vertical scroll to the previous/next workspace on the same output. The
workspace config accepts only `click = "activate"`, `scroll_up =
"focus-prev"`, and `scroll_down = "focus-next"`; empty scroll values disable a
direction and other values are rejected. Sway sends serialized `RUN_COMMAND`
requests with one reply outstanding, coalesces scroll direction, refreshes
after each command, and clears queued work on disconnect. No shelling out and
no arbitrary command strings.

The niri workspaces step is **complete**. `NiriState` handles event/state
tracking and snapshot mapping, `niri_ipc` builds requests and parses replies,
and `niri_backend` owns two persistent non-blocking sockets (event stream and
actions) with reconnect backoff and cached snapshots. The workspaces widget
selects `auto`/`niri`/`sway`, filters to the focused output, and routes click
and scroll through `WorkspaceBackend`; both niri and sway clicks work without
shelling out.

The clock step is **complete**. `clock_format` adapts Noctalia's MIT dynamically
sized `strftime` helper, `{:<strftime>}` field parsing with literal text and
`{{`/`}}` escapes, and `formatShowsSeconds` second-precision detection.
`ClockService` is a realtime `timerfd` armed to the next minute boundary, or
the next second boundary when the format shows seconds, and is registered only
when a clock widget is referenced. `ClockWidget` formats local time with the
configured `format` in the foreground color. Config accepts `format`,
`format_alt`, and `tooltip = false`.

The volume widget is **complete** for its approved scope. `VolumeService` uses
libpulse against the default output sink, subscribes to sink and server
changes, and drives a 500 ms non-blocking `prepare`/`poll`/`dispatch` pump
because libpulse does not expose its fds through the bar's poll interface. It
retries after context failure, renders `--` when unavailable, and adjusts the
configured step immediately on scroll. Config accepts `format`, `format_muted`,
and `scroll_step`; click actions, tooltips, and input volume remain deferred.

The media/MPRIS widget v1 is **complete**. `src/services/mpris` provides an
asynchronous user-session sd-bus `MprisService` that discovers
`org.mpris.MediaPlayer2.*` names through `ListNames`, reads
`PlaybackStatus`/`Metadata` plus root `Identity`, subscribes to
`PropertiesChanged` and `NameOwnerChanged`, and uses a 5-second fallback
`timerfd`. All replies are processed from the main poll loop; a missing bus or
player degrades to an empty widget. Player selection prefers the first Playing
player, then Paused, then the first player with usable metadata. The pure
`mpris_state` layer parses artist arrays/strings, title, album, and length
safely, formats only exact `{artist}`, `{title}`, `{album}`, `{player}`, and
`{status}` tokens, and truncates by Unicode code point with an ellipsis.
`MediaWidget` lives in the center section, uses `format_paused` at 40% of the
foreground alpha while paused, and measures/draws nothing for an empty or
stopped label. One service is shared by all media widgets and is only created
when a media widget is referenced. Click actions, album art, player pickers,
and title scrolling remain deferred.

The battery widget is **complete** for its approved scope. `BatteryService`
uses asynchronous sd-bus (`GetAll` on the UPower display device plus
`PropertiesChanged` refresh), a configurable fallback timerfd, and a pure
battery formatter for capacity/power/state. Warning and critical thresholds,
charging color precedence, config/widget/application wiring, `--` handling for
missing UPower or no battery, and bus-failure recovery are implemented. Click
actions, tooltips, and per-battery enumeration remain deferred. The network
service stays temporarily synchronous.

The system widgets are **complete**. `src/services/system` provides template
formatting/validation (`formatTemplate`, `validateTemplate`, `formatFixed`, and
`formatPrecision`), `/proc/stat` CPU totals and usage deltas, `/proc/meminfo`
parsing, simplified hwmon/thermal temperature selection, `statvfs` disk stats,
and a non-blocking `timerfd` `SystemMonitorService` with optional disk paths,
deduplicated paths, and first-sample CPU usage of 0.0. `src/widgets/system`
adds `CpuWidget` (`cpu {usage}%`, danger at `critical_threshold`),
`TemperatureWidget` (`{temperatureC}°C`, danger at `critical_threshold`, `--`
when missing), `MemoryWidget` (`mem {used:0.1f}gb`, base-1024 GiB), and
`DiskWidget` (`disk {percentage_used}%`, configurable path, `--` when
unreadable). Config validates the four types, interval/threshold/thermal-zone
ranges, format tokens, and the non-empty disk path. The application registers
one shared sampler only when a system widget is referenced, uses the minimum
configured interval, selects the first temperature widget's thermal zone, and
deduplicates disk paths. The Waybar spacing/layout fix adds `[bar.main]
edge_padding` plus per-widget horizontal `padding`/`margin`; workspaces default
to zero so they start at x=0. Per-edge horizontal padding is now implemented:
`padding_left`/`padding_right` override the `padding` shorthand, and CPU plus
temperature use it for Waybar-style grouping (6px inner text gap, no separator
dot). Per-output layer surfaces and workspace filtering are now implemented;
hot reload, tooltips, bandwidth rates, volume click actions, the remaining
modules, fractional-scale handling, GL clipping/scissor, vertical per-edge
padding, network click, the settings UI, and hover styling are still missing.
Phase 1 items such as logging, the single-instance lock, lint targets, and
sanitizer presets remain pending. Inbuilt module settings are a later request
and are chosen as Option A (in-bar module menu) but not implemented.

### Pending corrections and research (2026-10-28)

The user reported these corrections after the workspace expansion commit
`f5380b2`:

- **CPU/temperature grouping:** **complete** (2026-10-28). CPU and temperature
  look like one Waybar-style module. Waybar uses
  `#cpu { margin-right: 0; padding-right: 3px }` and
  `#temperature { margin-left: 0; padding-left: 3px }` on top of the shared
  `padding: 2px 6px; margin: 2px 2px 0 0`, yielding a 6px text-to-text gap
  inside the pair and 6px/2px group edges. ObAr now supports per-edge
  `padding_left`/`padding_right` on every widget, with `padding` as a
  both-sides shorthand and specific keys overriding it regardless of TOML
  order. The examples set CPU `padding_left = 6`, `padding_right = 3`,
  `margin = 0` and temperature `padding_left = 3`, `padding_right = 6`,
  `margin = 2`; the CPU separator dot is removed, so the pair reads
  `cpu N% M°C`.
- **Volume scroll direction:** **complete** (2026-10-28). Scroll up now
  increases volume and scroll down decreases it. `VolumeWidget::handleScroll`
  uses the pure `volumeScrollDirection` helper in
  `services/audio/volume_state`: Wayland negative vertical axis (scroll up for
  this backend) maps to +1 and positive axis (scroll down) maps to -1; zero is
  ignored. `scroll_step` and `VolumeService` clamping are unchanged.
- **Memory units:** **complete** (2026-10-29). Added the pure
  `gibFromBytes`/`gibFromKib` plus `formatGib`/`formatGibFromKib` helper in
  `src/services/system/gib_format.{h,cpp}` with `kBytesPerGib = 1024³`.
  `MemoryWidget` converts `/proc/meminfo` KiB directly, and `DiskWidget` shares
  the byte path, so both render GiB. Focused `system_stats` assertions cover
  6.7 GiB -> `6.7` (bytes and KiB), `0.1f`/`0.2f`/default precision, 1/8 GiB, and
  a guard that the MiB value `6860.7` is never produced. The example token
  `mem {used:0.1f}gb` is unchanged.
- **Brightness/font:** **complete (2026-10-29).** obar resolved Inter Regular
  because `src/text/font.cpp` hardcoded `FC_WEIGHT_REGULAR`; Waybar applies
  `font-weight: 600` to right-side modules. Added global
  `[bar.main] font_weight` (100..900, default 600, strict validation). A
  CSS/OpenType weight now flows through `Font::load` and
  `TextRenderer::initialize`
  (default 400 for compatibility) and is mapped with `FcWeightFromOpenType`
  before setting `FC_WEIGHT`, because raw 600 makes Fontconfig choose Inter
  Black. The resolved family/style is logged, and the runnable example sets
  `font_weight = 600`. The 11px size is unchanged. The setting is global, so
  workspaces also become semibold; per-widget `font_weight` with two text
  renderers remains deferred and is the faithful target for
  `examples/full.toml`.

Research completed on 2026-10-28:

- **Omarchy drag bar:** confirmed implemented in
  `/home/vyrx/testing/obar/omarchy/shell/plugins/bar/Bar.qml` (untracked
  reference checkout). The key mechanism is a full-output transparent
  `PanelWindow` with anchors for the active edge, the visible strip positioned
  at that edge, and the input region normally restricted to the strip; during a
  drag the input region is cleared so pointer motion keeps reaching the
  surface. `CenterGestureArea` starts a drag after 4px or a 200ms hold; the
  nearest edge is chosen by splitting the screen along diagonals; a full-screen
  ghost panel previews the candidate edge; the chosen position is persisted to
  `~/.config/omarchy/shell.json`. ObAr would need `ButtonRelease`, drag state,
  runtime re-anchor/size/exclusive-zone updates, a full-screen transparent
  surface with strip-only input/opaque regions, a config/state writer, and
  vertical `BarLayout`/widget drawing (currently x-only). A narrower v1 could
  support left/right by stacking existing horizontal widgets. Estimated
  ~650–1150 LOC, medium risk. Do not start with the drag handler alone; change
  the surface model first.
- **Tray scope:** **reduced v1 complete (2026-10-29).** StatusNotifierHost
  registration with an existing `org.kde.StatusNotifierWatcher`, item discovery,
  async item `GetAll`, ARGB32 `IconPixmap` selection/scaling, XDG-hicolor PNG
  `IconName` lookup, Passive filtering, a visible placeholder for unresolved
  icons, and left-click `Activate` are implemented. The drawer, chevron,
  right-click DBusMenu/submenus, SVG decoding, symbolic recoloring, hover, and
  tooltips remain deferred (D-013). ObAr still has no popup/menu model or drawer
  surface; the media/MPRIS service established the async sd-bus style the tray
  follows.
- **Media:** **complete (2026-10-29).** MPRIS over sd-bus with deterministic
  player selection, artist/title/album/player/status formatting,
  paused/stopped formats, and UTF-8-aware truncation. Click actions, album art,
  a player picker, and title scrolling remain deferred.
- **Settings:** Option A (in-bar module menu on middle/right click, actions
  such as Open config, Reload bar, Hide module) is chosen but not implemented.
  A full Noctalia-style standalone settings window is not chosen.

Documents that exist:

- `README.md` — project summary, goals, non-goals, docs map, license rules.
- `docs/REQUIREMENTS.md` — source of truth for scope (FR-1..FR-23, NFR-1..NFR-8).
- `docs/RESEARCH.md` — Waybar baseline, Tide/Noctalia findings, stack rationale.
- `docs/ARCHITECTURE.md` — proposed process, loop, renderer, text, UI, services.
- `docs/DECISIONS.md` — accepted decisions D-001..D-014, pending P-002..P-009.
- `docs/MODULES.md` — Waybar-to-obar mapping, data sources, tokens, behavior.
- `docs/PROGRESS.md` — ordered phases, gates, status log, next action.
- `examples/obar.toml` — runnable example using the accepted workspaces, media, system, network, volume, battery, and clock widgets.
- `examples/full.toml` — runnable target module-set config; unsupported target widgets and keys are labeled "target-only, deferred" comments.
- `docs/CONTEXT.md` — this handoff/state file.

`PROGRESS.md` is authoritative for phase details and measurement gates. This
file is authoritative for the current handoff state and the immediate next step.

## 3. Accepted architecture

- **Process model:** one process and one main thread own Wayland, EGL/GLES,
  text, widgets, config, and services. One sampler thread reads `/proc`,
  hwmon/sysfs, and `statvfs`; configured commands/actions are short-lived child
  processes. No helper daemon or IPC service.
- **Event loop:** one blocking `poll` loop. Every source exposes an fd:
  Wayland, `timerfd`, `inotify`, sd-bus, niri/sway IPC, `signalfd`, sampler
  `eventfd`, and child pipes. Timers are coalesced; no idle frame loop.
- **Renderer:** direct EGL + GLES3, one context/surface per output, vsync.
  Two pipelines: colored rect/rounded-rect and textured quad. A draw list is
  reused between frames; v1 damages the full surface and redraws only when
  dirty.
- **Scaling:** fractional scaling (`wp_fractional_scale_v1` + `wp_viewporter`)
  is deferred to Phase 5.3 and is not in the current code. Scale changes will
  invalidate layout and text caches when that phase lands.
- **Text:** FreeType + HarfBuzz + Fontconfig. Glyph atlas and cached text
  layouts keyed by font, size, and scale. No Pango/Cairo.
- **Widgets:** explicit compiled C++ types selected by `type`; lifecycle is
  `create` / `measure` / `layout` / `update` / `draw` / `input`. No plugin
  loader, dynamic registry, generic group, or scene graph.
- **Bar layout:** one layer-shell surface per output, configured edge/height/
  exclusive zone, left/center/right sections, fixed spacing. Tooltip, drawer,
  and menu surfaces exist only while visible.
- **Config:** one TOML file parsed with `toml++`, using the final
  `[bar.main]`, `[colors]`, and `[widget.<name>]` tables with snake_case keys
  (schema documented once in `ARCHITECTURE.md` section 9). Typed validation with
  file/line errors, `inotify` reload, and keep-last-good-config on failure.
  Widgets are named and referenced from section lists.
- **Services:** immutable snapshots plus change callbacks. One shared
  `SystemMonitor`; UPower over sd-bus; NetworkManager over sd-bus plus
  `/proc/net/dev` rates; libpulse audio; MPRIS over sd-bus; SNI tray icons and
  activation over sd-bus plus libpng for icon-theme PNGs (drawer and DBusMenu
  deferred); custom commands via fork/exec, pipes, and timeouts.
- **Compositor backends:** `WorkspaceBackend` isolates details, and the
  application selects `auto`/`niri`/`sway` from the first referenced workspaces
  widget. Native niri event/action sockets and native sway/i3 IPC
  (workspace/window subscriptions). Niri and sway requests are queued and
  driven by the main poll loop: non-blocking writes with `MSG_NOSIGNAL`,
  incremental complete-frame reads, bounded buffers, and no synchronous reply
  waits on the Wayland thread. Reconnect rediscovers the socket. No per-update
  shelling out to `niri msg`/`swaymsg`. Missing sockets disable workspaces but
  the bar still renders.
- **Tray:** reduced v1 ships SNI icon rendering and left-click activate. The
  async `TrayService` registers as a StatusNotifierHost, discovers items through
  the watcher, refreshes `Id`/`Title`/`Status`/`IconName`/`IconPixmap`, and
  publishes only non-Passive items. `TrayWidget` draws cached ARGB icons or
  XDG-hicolor PNG `IconName` icons decoded with libpng through a small GLES3
  image renderer, shows a visible neutral placeholder when no icon resolves,
  measures zero width when no watcher or items exist, and maps left clicks to
  SNI `Activate`. The drawer/chevron, right-click DBusMenu menus, SVG decoding,
  hover, and tooltips are deferred and documented as known v1 limitations. No
  generic group.
- **Licensing:** project is MIT. Tide Island is GPL-3.0 and is ideas-only: no
  source, shaders, snippets, or data may be copied. Noctalia is MIT; any code
  reuse keeps its notice and is recorded in `NOTICE`/`CREDITS`. Every dependency
  license is listed before release.
- **Build:** CMake + Ninja + Clang, C++23, warnings enabled. Targets `obar`,
  `obar_core` (static library), `obar_tests`. `wayland-scanner` generates
  protocol code from `protocols/*.xml` at build time. Nix flake provides the
  reproducible dev shell and package.
- **Verification:** unit tests, golden config tests, and a manual niri/sway
  matrix. Measure PSS/RSS/CPU/startup and enforce gates G1..G9 in
  `PROGRESS.md`. Memory targets are validated by measurement, not assumed.
- **Scope:** niri and sway on Linux/Wayland only. No shell features beyond the
  bar; no GTK/Qt/QML/JS, no CSS parser, no Waybar JSON/CSS compatibility.

## 4. Proposed file tree (short)

Full detail and file-level contents are in `ARCHITECTURE.md` section 2.

```text
obar/
├── CMakeLists.txt
├── CMakePresets.json
├── flake.nix
├── flake.lock
├── NOTICE
├── protocols/              # layer-shell, fractional-scale, viewporter, xdg-shell XML
├── nix/                    # package.nix, dev-shell.nix
├── src/
│   ├── app/                # main, application, event_loop, poll_source, timer_queue
│   ├── platform/wayland/   # connection, registry, output, layer_surface,
│   │                       # popup, seat, egl_surface
│   ├── render/             # renderer, draw_list, texture_cache, shaders/
│   ├── text/               # font_manager, text_layout, glyph_atlas
│   ├── input/              # pointer input enums/events
│   ├── ui/                 # geometry, color, style, widget, label, icon
│   ├── bar/                # bar_manager, bar_surface, bar_layout, tooltip_manager
│   ├── widgets/            # widget_factory + workspace_layout, workspaces, clock, cpu, memory,
│   │                       # temperature, disk, network, audio, battery, mpris,
│   │                       # tray, custom_command
│   ├── services/           # service, system_monitor, audio, battery, network,
│   │                       # mpris, tray, custom_command, compositor/
│   ├── config/             # config, schema, load, validate, watch
│   └── util/               # log, fd, proc, json, exec
├── tests/                  # unit/, config/, fixtures/
├── scripts/measure-memory.sh
├── examples/obar.toml
├── examples/full.toml
└── docs/
```

Build targets: `obar` (thin `main.cpp`), `obar_core` (all testable
implementation), `obar_tests`.

## 5. Decisions

Confirmed (see `DECISIONS.md` for context/consequences):

- **D-001** C++23 with Clang.
- **D-002** TOML config with the `[bar.main]` / `[colors]` /
  `[widget.<name>]` snake_case schema (documented in `ARCHITECTURE.md` section
  9); no Waybar compatibility.
- **D-003** Direct EGL/GLES3; sokol only if the direct path stalls.
- **D-004** FreeType + HarfBuzz + Fontconfig; no Pango/Cairo.
- **D-005** One process, one poll loop, one sampler thread.
- **D-006** niri + sway only, with native backends.
- **D-007** No plugin system; custom commands are the only extension point.
- **D-008** The tray drawer will be native to `TrayWidget`; no generic group.
  The reduced v1 does not implement the drawer yet.
- **D-009** MIT; Tide ideas-only; Noctalia attributed reuse.
- **D-010** Dependency set (Wayland/EGL/GLES, FreeType/HarfBuzz/Fontconfig,
  sd-bus, libpulse, toml++, yyjson, libpng, optional librsvg, Catch2).
- **D-011** Unit + golden + manual + measurement verification.
- **D-012** CMake + Nix flake/dev shell.
- **D-013** Tray ships incrementally: reduced v1 covers ARGB icons, XDG-hicolor
  PNG `IconName` lookup, Passive filtering, a visible placeholder, and
  left-click activation. The drawer/chevron, right-click DBusMenu menus
  (including submenus), SVG decoding, hover, and tooltips are deferred and
  documented as known limitations.
- **D-014** Horizontal module spacing follows the Waybar CSS model:
  `edge_padding` (default 0), per-widget `padding` plus
  `padding_left`/`padding_right` and `margin` (defaults 6/6/2, workspaces
  0/0/0), no CSS parser or vertical styling. Per-edge horizontal padding groups
  CPU and temperature like one module.

Pending (provisional positions are in `DECISIONS.md`):

- **P-002** Tooltip scope in v1.
- **P-003** Memory target validation.
- **P-004** Remaining config details (optional bar geometry, per-widget
  tokens, validation).
- **P-005** Renderer fallback to sokol.
- **P-006** Final project name.
- **P-007** Custom-command JSON compatibility.
- **P-008** SVG tray icons.
- **P-009** Network backend fallback.

The config schema is no longer an inconsistency: the final table and key shape
is fixed by D-002 and documented once in `ARCHITECTURE.md` section 9. P-004
covers only remaining per-widget tokens and validation details.

## 6. Current single next step

**COMPLETE (2026-10-29): media/MPRIS widget v1.** Added the asynchronous
`MprisService` on the user/session sd-bus, the `media` widget type with
`format`/`format_paused`/`format_stopped`/`max_length`, center-section wiring,
example config, and pure formatting/selection tests. The service is gated on a
referenced `media` widget, drives discovery and properties from the poll loop,
and never blocks the Wayland thread. Paused text uses the paused format at 0.4
opacity; stopped/empty text measures and draws nothing. Click actions, album
art, a player picker, and title scrolling stay deferred.

**1F and its fixes, 1G pointer input and workspace click/scroll, niri
workspaces, the clock, the CPU/temperature/memory/disk system widgets, the
volume widget, the battery widget, the media/MPRIS widget, the Waybar
spacing/layout fix, the workspace stabilization fix, and the workspace
animation removal are complete.** The immediate user-reported corrections are
complete:

- CPU/temperature are grouped with per-edge padding and no separator dot.
- Volume scroll up increases and scroll down decreases.
- Memory/disk use the corrected 1024³ GiB conversion and rounded formatting.
- `[bar.main] font_weight` defaults to 600 and resolves Inter SemiBold through
  `FcWeightFromOpenType`; `font_size` stays at the Waybar CSS value of 11px.
- The workspace highlight is static and immediate; there is no animation,
  easing, or frame timer.

Next, in order:

1. Implement the Omarchy-style drag bar v1.
2. Implement the Option A in-bar module menu.
3. Design the deferred tray drawer/chevron and DBusMenu/right-click support.

Use separate subagents for each task and commit each completed step. Do not
start the drag bar with only a pointer handler: first adopt the full-screen
transparent strip/input-region model and runtime re-anchor. Future work must
not assume hot reload, bandwidth rates, tooltips, GL clipping/scissor,
fractional scaling, vertical per-edge padding, vertical bars, the tray drawer,
the drag bar, or the settings menu already exist. Per-output bars and workspace
filtering do exist. Reduced tray v1 icons and left-click activation do exist.

Steps 1A, 1B, the 1B hardening fixes, 1C (text foundation), 1D (sway
workspaces plus the 1D IPC fixes), 1E (network/WiFi plus the 1E hardening
fixes), 1F (TOML config plus bar layout plus the 1F fixes), 1G (pointer
input plus workspace click/scroll), niri workspaces, the clock, the system
module core, the system widgets, the volume widget, the battery widget, the
media/MPRIS widget, reduced tray v1 (icons + left click), and generic tray
`IconThemePath` resolution are complete.
The clock was verified with configure/build, `ctest` (8 tests), and a 3-second
live niri smoke run that exited 0. The system widgets were verified with
configure/build, `ctest` (10 tests: `format_template` and `system_stats` plus
expanded config and `formatPrecision` coverage), `clang-format --dry-run
--Werror` on the changed files, and a 3-second live niri smoke run of
`examples/obar.toml` that exited 0 with no new errors. The volume and battery
widgets were verified with configure/build, `ctest` (12 tests, including
battery format and config coverage), `clang-format --dry-run --Werror` on the
changed files, and a 3-second live niri smoke run that exited 0. A temporary
battery debug snapshot confirmed available/present, 97% capacity,
fully-charged state, and 0 W power. Unplug/plug transitions and a live UPower
restart were not exercised. The remaining 1E caveat is the synchronous
`NetworkService`: up to six property calls per 3-second refresh can
cumulatively stall the Wayland thread for roughly 300 ms, so it must be
migrated before adding more synchronous D-Bus work. The battery service is
already asynchronous and processes replies only from the main poll loop.
Verified commands (inside the dev shell):

```sh
nix develop --command cmake --preset debug
nix develop --command cmake --build --preset debug
./build/obar --version          # prints "obar 0.1.0-dev"
./build/obar --help
nix develop --command ctest --preset debug
```

1C text smoke test (nested headless sway, isolated runtime directory):

```sh
XDG_RUNTIME_DIR=/tmp/obar-smoke-runtime WLR_BACKENDS=headless \
  WLR_LIBINPUT_NO_DEVICES=1 WLR_RENDERER=pixman sway -c /dev/null &
XDG_RUNTIME_DIR=/tmp/obar-smoke-runtime WAYLAND_DISPLAY=wayland-1 ./build/obar
# Observed: process stayed alive; Fontconfig resolved "Inter" at 11px; the
# screenshot's bottom 28px contained the "1  2  3" strip with a 30x8px
# foreground bounding box at +8+10; SIGTERM exited 0. Mesa/llvmpipe logged
# environment warnings only (no obar EGL/GL errors).
```

Memory baseline from that headless llvmpipe run at scale 1: RSS ~143.5 MiB
(146,948 kB), PSS ~77.8 MiB (79,711 kB). Software rendering dominates this
number; it is not a hardware-GPU or full-config baseline.

1C deferrals: no config, workspaces, multi-output, or fractional scaling;
Latin-only shaping with family-level fallback (no per-codepoint fallback chain);
no text layout cache (shaping runs at draw time); the glyph atlas is keyed only
by glyph id and pixel size.

1D workspace smoke test (nested headless sway, isolated runtime directory):

```sh
# Sway was started as in 1C; SWAYSOCK was taken from the generated
# /tmp/.../sway-ipc.*.sock and passed to obar together with WAYLAND_DISPLAY.
swaymsg workspace 2
swaymsg exec foot
# Observed: obar stayed alive across both changes and rendered without a
# restart. The bottom-strip screenshot showed active workspace background
# #333333, active and occupied labels near #a0a0a0, and empty workspace text
# near #505050. A second headless output was used to exercise the empty state.
# Fontconfig resolved Inter at 11px. No obar IPC errors; SIGTERM exited 0.
```

1D baseline from the same headless llvmpipe setup at scale 1: RSS ~144.2 MiB
(147,660 kB), PSS ~78.6 MiB (80,527 kB). Software rendering dominates this
number; it is not a hardware-GPU or full-config baseline.

1D fixes design: the sway backend is poll-driven on both command and event
fds. Events only queue a refresh; `GET_WORKSPACES` and `GET_TREE` are sent with
non-blocking writes and replies are consumed incrementally. Any malformed,
oversized, or unexpected frame closes the sockets, resets IPC state, and retries
with bounded backoff. Reconnect re-reads `SWAYSOCK` and scans
`$XDG_RUNTIME_DIR/sway-ipc.*.sock` newest-first with a 50ms connect check, so a
sway restart that creates a new pid-named socket can recover. Window counts now
require a leaf node and key by `output + name`; multi-output display filtering
is still deferred, but same-named workspaces are no longer merged. `NOTICE`
records the Noctalia MIT-derived parser logic and states that Tide Island was a
design reference only.

1D deferrals: no click/scroll actions, no niri backend, no config, no
multi-output filtering/display, and no fractional scaling. Urgent color is
implemented but was not triggered during the smoke test. A full nested sway
restart is not a feasible recovery test because it also drops the Wayland
connection and the bar exits by design; socket rediscovery was instead checked
with a local fake IPC peer on a new pid-named socket. Frame/parser edge cases
are covered by unit tests.

1E network backend: `NetworkService` owns one system-bus connection and one
3-second `timerfd`. It refreshes once at startup and on every timer expiry,
compares the snapshot, and only then marks the bar dirty. NetworkManager calls
are synchronous with a 50 ms method-call timeout. This is a deliberate
temporary simplification: the calls are short and the fd is integrated into the
poll loop, but they can still stall the main thread for up to the timeout per
property read. The refresh path can make up to six synchronous property calls
per 3-second cycle (primary path, type, Id, Devices, active access point, and
Ssid or Interface), so the cumulative worst case is roughly 300 ms on the
Wayland thread per refresh. Async/worker migration is required before adding
more D-Bus services; it remains deferred for this step. Missing NetworkManager,
a stopped service, or a missing primary connection resolves to the disconnected
snapshot. Missing optional properties may still produce a connected snapshot
with fallback text (`wifi --` or `eth --`), not necessarily a disconnected one.
The widget is right-aligned with 8 px padding and vertically centered. Colors
live in `src/ui/theme.h`; disconnected uses `danger` `#6b3a3a`.

1E smoke test (nested headless sway, isolated runtime directory):

```sh
# Sway was started as in 1D with WAYLAND_DISPLAY and SWAYSOCK passed to obar.
# Host NetworkManager was left untouched.
swaymsg workspace 2
grim /tmp/obar-smoke.png
# Observed: "wifi Airtel_vish_0449" on the right of the 28px bar in #d0d0d0,
# workspace "2" on the left, process stayed alive, SIGTERM exited 0.
# A second run with DBUS_SYSTEM_BUS_ADDRESS pointing at a nonexistent socket
# showed "wifi --" in the danger color and exited 0; no NetworkManager was
# modified.
```

1E deferrals: no click action (`foot -e wifitui`), no tooltips, no bandwidth
rates from `/proc/net/dev`, no VPN/cellular handling, and no
non-NetworkManager fallback. The network formats are config-driven as of 1F:
`format_wifi`, `format_ethernet`, and `format_disconnected` default to
`wifi {essid}`, `eth {ifname}`, and `wifi --`.

1F config + layout: `loadConfig` reads an explicit `-c`/`--config` path or
`$XDG_CONFIG_HOME/obar/obar.toml` / `~/.config/obar/obar.toml`. A missing
default file returns built-in defaults (`workspaces` left, `network` right,
current visuals) with a short log line; a missing explicit file or an existing
invalid default file is an error. `parseConfig` and the loader share the same
strict validation: unknown keys, unsupported widget types, niri, non-`{name}`
workspace formats, bad colors, bad format tokens, bad intervals, missing widget
references, and duplicate module references are all rejected with source path
plus line/column where toml++ provides it. Bar
spacing/font/font size and colors come from `[bar.main]` and `[colors]`; the
exclusive zone is derived from `exclusive ? height : 0`. `BarLayout` owns
left/center/right widget vectors, uses configured spacing, draws left at 8px,
right at `width - 8`, centers the center section, and skips center on overlap.
`NetworkService::initialize` takes the configured interval (default 3 s).

The 1F fixes tighten services and layout. The sway/compositor and network
services are initialized and registered with the poll loop only when a
`workspaces` or `network` module is actually referenced by
`modules_left/center/right`; shutdown remains unconditional and safe for
services that were never initialized. When multiple network widgets are
referenced, the network refresh uses the minimum configured interval, with the
3 s default retained. A background with alpha < 255 now clears the layer
surface opaque region (`wl_surface_set_opaque_region(surface, nullptr)`) so
8-digit background alpha is honored; alpha 255 keeps the full-surface opaque
region. In the layout, spacing is added only between non-zero-width widgets.
If left and right would overlap, including spacing and edge padding, the left
section is hidden and the condition is logged once to stderr while the right
section still draws; the existing center-overlap skip remains. There is no GL
scissor or larger clipping system.

1F smoke test (nested headless sway, isolated runtime, system bus pointed at a
missing socket): `examples/obar.toml` rendered workspaces left, `wifi --` right,
`#121212` in the bottom 28px, stayed alive, and exited 0 on SIGTERM. A top
config with height 32 and `#203040` showed content in the top strip at the
expected left/right positions and black below. With
`XDG_CONFIG_HOME=/tmp/obar-empty-config` and no file, the bar logged
`using built-in defaults` and rendered the default bottom layout. A missing
`--config` path and an invalid temp config both exited 2 with readable errors.
`ctest` passes 5 tests, including `examples/obar.toml` parsing.

1F deferrals: no hot reload/inotify, per-widget colors/tokens beyond the current
keys, clicks, tooltips, niri, other modules, bandwidth rates, multi-output,
fractional scaling, GL clipping/scissor, or per-widget padding/margins.

1G pointer input design: pointer events are accepted only on the bar's
`wl_surface`; enter sets the themed `left_ptr` cursor when `wl_shm` and a cursor
theme are available, and leave clears the inside state. Frame-delimited axis
events use `axis_discrete` when present (seat v5+), otherwise accumulate the
vertical axis and use a 200 ms direction debounce for compositors without
frames. Horizontal axes are ignored. `BarLayout` shares measurement and
hit-test geometry across drawing, click, and scroll dispatch, skips hidden
sections, and tests center/right/left in that order. Workspace clicks send
`workspace --no-auto-back-and-forth "<name>"` with backslashes and quotes
escaped; empty, newline, and carriage-return names are rejected. The sway
command socket carries the raw RUN_COMMAND payload with one request outstanding,
refreshes workspaces after each command, and coalesces pending scroll direction.

1G smoke test (nested headless sway, isolated runtime directory, system bus
pointed at a missing socket): `WLR_LIBINPUT_NO_DEVICES=1` leaves the sway seat
without pointer capability, so a temporary client using
`zwlr_virtual_pointer_manager_v1` injected absolute motion, button, and axis
events. With workspaces 1 and 2 kept alive by `foot` windows, a left click at
x=10 on the bar (y=height-14) changed focus from 2 to 1; scroll down changed 1
to 2 and scroll up changed 2 back to 1. Clicks on empty bar space and the
network area caused no crash, and SIGTERM exited 0. The run logged only Mesa
environment warnings and the expected missing-system-bus network fallback.
`ctest` passes 6 tests.

1G deferrals: no arbitrary click/scroll command strings, network click, hover
styling, tooltips, hot reload, niri backend, new modules, multi-output,
fractional scaling, GL clipping/scissor, or per-widget padding/margins. Cursor
theme/size changes after startup are not watched.

Environment caveats recorded during 1A/1B/1C/1D/1E/1F:

- `github:NixOS/nixpkgs/nixos-26.11` does not exist upstream (only
  `nixos-26.05` and `nixos-unstable` as of this date). The flake uses
  `nixos-unstable`, pinned by `flake.lock` to revision
  `3ec636362e1816bc2f0888fa0fa2c69f1bc9e504` (2026-10-23).
- `pkg_check_modules(wayland-client ...)` prints cosmetic libffi `.pc` warnings
  even though all required modules resolve. Builds and tests pass.
- `pkg_check_modules(harfbuzz ...)` similarly prints cosmetic `glib-2.0` `.pc`
  warnings; core HarfBuzz resolves and links. These are dependency metadata
  warnings, not build failures.
- Clang-format 21.1.8 rejects `Standard: c++23`; `.clang-format` uses
  `Standard: Latest` for the same effect.
- Clang 21.1.8, CMake 4.4.4, and Wayland 1.26.0 are provided by the dev shell.
  Do not build outside `nix develop`.
- `wayland-scanner` emits `namespace` as a parameter name in the layer-shell
  header, which is a C++ keyword. A small C wrapper
  (`platform/wayland/layer_shell_protocol.c`) includes the generated header and
  exposes a C++-safe subset through `layer_shell_protocol.h`; no keyword macro
  is used.
- The headless pixman smoke test logs Mesa warnings about no DRM device; these
  are environment noise, not obar EGL failures.
- `sd_bus_get_property` requires an explicit expected signature; passing `NULL`
  returns `org.freedesktop.DBus.Error.InvalidArgs`. The network helpers pass
  `"o"`, `"ao"`, and `"ay"` for object paths, device arrays, and SSID bytes.

Then stop and update state before adding other modules.

The session's fine-grained build order is intentionally incremental:
scaffolding → plain bar surface → workspaces → network/WiFi → config/layout →
remaining modules.
Each feature step includes only the loop/config support it needs. These step
numbers are not the coarse phase numbers in `PROGRESS.md`; the phases remain the
authoritative detailed plan and are not renumbered here.

## 7. Working rules for this session

1. Use subagents for work where a task can be delegated or parallelized.
2. Update `docs/CONTEXT.md` and `docs/PROGRESS.md` before starting and after
   finishing each step. Record what actually changed; do not mark future work
   done.
3. One small change at a time. Keep each step reviewable and reversible.
4. Every step must compile. Do not leave the tree unbuildable between steps.
5. Run the existing tests/checks for each step; add a focused check when the
   step introduces testable logic.
6. Measure memory (PSS/RSS) and idle CPU at the gates in `PROGRESS.md`, not by
   guesswork. Record date, compositor, scale, and config.
7. Never copy Tide island GPL source, shaders, snippets, or data. Study ideas,
   then implement clean-room. Review diffs for accidental copying.
8. Noctalia is MIT; if any code is reused, keep the copyright notice and record
   attribution in `NOTICE`/`CREDITS`.
9. No scope creep. New ideas go to the parking lot in `PROGRESS.md`, not into
   the current step.
10. Do not commit unless the user explicitly asks. When committing a step,
    include its `CONTEXT.md`/`PROGRESS.md` updates in the same commit. The rule
    against mixing changes applies to unrelated refactors or features, not to
    documenting the step being committed.
11. Keep docs consistent. If implementation teaches something that changes the
    plan, update the docs and the decision log rather than silently diverging.

## 8. Do not do yet

- **Network extras:** clicks, tooltips, bandwidth rates, VPN/cellular, and
  non-NetworkManager fallbacks are later work after the core module set.
- **Tray drawer, menus, and tooltips:** reduced tray v1 icons (ARGB or
  IconName PNG) and left-click activation are implemented. The drawer/chevron,
  right-click DBusMenu menus (including submenus), SVG decoding, hover, and
  tooltips are later. Tooltips for other modules are also later.
- **Config system / hot reload / remaining modules:** not part of the first
  scaffolding or the first plain bar surface unless the step explicitly says so.
- **No launcher, control center, notifications, lock screen, OSDs, dock,
  calendar, weather, clipboard, or GUI settings.**
- **No plugin system, Lua/Luau runtime, scripting layer, or plugin API.**
- **No extra compositors:** no Hyprland, KDE, dwl, labwc, or generic Wayland
  shell support.

## Session log

- 2026-10-29 — Tray `IconThemePath` resolution — status: complete. HEAD
  `650f1f7` before this step, tests 18/18, tree clean except untracked
  `omarchy/`. Added `TrayItem::icon_theme_path`, parsed `IconThemePath` from
  item `GetAll`, and included it in `trayItemContentEqual`. Icon precedence is
  usable `IconPixmap`, then the item theme path, then XDG roots. The item path
  handles direct `<path>/<icon>.png` and `<path>/<icon>` files plus common
  hicolor and plain size/context layouts; paths must be absolute, bounded, and
  free of NULs, backslashes, and `..` components, and the size/context search
  uses fixed lists. Cache keys remain item key plus revision and size. A failed
  item `GetAll` now keeps the registered item and placeholder slot instead of
  erasing it. Live temporary debug logging showed three visible snapshot items
  and Steam resolving to
  `/home/vyrx/.local/share/Steam/public/steam_tray_mono.png`; blueman still
  resolved from its XDG hicolor PNG. KDE Connect reported `Active` during the
  final check, not `Passive`, so it was correctly visible; the Passive filter
  remains unit-tested. Temporary logging was removed. No app or icon name is
  hardcoded. No push; `Tide-Island-New/` untouched and `omarchy/` not committed.

- 2026-10-29 — Per-output bars and workspace filtering — status: complete.
  HEAD `b74e20d` before this step, tests 18/18, tree clean except untracked
  `omarchy/`. Added `wl_output` v4 tracking (name/scale/mode/done) with a stable
  output list and add/remove notifications; output removal no longer sets
  `required_global_lost_`. `Bar` accepts an optional `wl_output*` for
  layer-surface output pinning. Replaced the application's single bar/EGL/
  renderer/layout set with heap-owned `BarRuntime`s (one per output, each with
  its own Bar, EGL renderer, rect/image/text renderers, and BarLayout) and a
  refcounted shared EGL display so hot-unplugging one output cannot terminate
  another output's EGL. Pointer events now carry the entered `wl_surface` and
  dispatch to that runtime; all bar surfaces are registered with the backend.
  Added the pure `visibleWorkspacesForOutput` helper and an `output_name`
  constructor parameter for `WorkspacesWidget`; exact output matches are
  authoritative and an empty match shows no workspaces. `show_all_outputs =
  true` is accepted and keeps the existing show-everything behavior; an empty
  bar output name keeps the startup focused-output fallback. Recorded the
  Noctalia reference for per-output workspace selection in `NOTICE`. Headless
  sway with `WLR_HEADLESS_OUTPUTS=2` reported runtime `HEADLESS-2` with
  `1@HEADLESS-2` and runtime `HEADLESS-1` with `2@HEADLESS-1`; final logs
  showed one EGL display initialization and two GLES contexts. `create_output`
  added a runtime and `output HEADLESS-2 unplug` removed it without stopping
  obar; unplugging the last output (`HEADLESS-1`) left obar running with no
  runtimes, and `create_output` recreated a bar. SIGTERM then exited 0.
  Limitations: multi-surface pointer injection and niri live testing were not
  performed. No push.

- 2026-10-29 — Tray Passive/IconName regression fix — status: complete. HEAD
  `177efdf` before this step, tests 17/17, tree clean except untracked
  `omarchy/`. Added the pure `isTrayItemVisible` filter and applied it in
  `publishItems`, including the item-property commit path, so Active ->
  Passive removes the slot immediately; Active, NeedsAttention, and
  empty/unknown status stay visible. Added
  `src/services/tray/tray_icon_theme.{h,cpp}` for XDG root discovery
  (`$XDG_DATA_HOME/icons`, `$XDG_DATA_DIRS/icons`, `~/.icons`,
  `/run/current-system/sw/share/icons`, `/usr/share/icons`), hicolor PNG size
  preference 16/22/24/32/48/64/128 across roots, other-theme fallback, libpng
  PNG decoding to straight RGBA, and a key/revision/icon-size cache with
  `retain` pruning and negative-result caching. `TrayWidget` delegates icon
  preparation to that helper and draws a neutral gray alpha-190 placeholder
  when nothing resolves. IconPixmap still wins over IconName. Added libpng to
  `flake.nix` and CMake. Live `busctl --user` showed Telegram Active with
  IconPixmap, blueman Active with IconName `blueman-tray`, and KDE Connect
  Passive; a 3-second smoke with temporary debug logging ended with 2 items
  and decoded `/run/current-system/sw/share/icons/hicolor/16x16/status/
  blueman-tray.png` (16x16). Removed the debug logging, then verified build,
  `ctest` 17/17, clang-format, `git diff --check`, and the final smoke. SVG
  decoding, drawer, DBusMenu/right-click, hover, and tooltips remain deferred.
  No push.

- 2026-10-29 — Runnable `examples/full.toml` — status: complete. HEAD
  `d7a130e` before this step, tests 16/16, tree clean except untracked
  `omarchy/`. Rewrote the target config so it parses with the current binary:
  removed the `screenrecording`/`last-updated` module references and converted
  both `[widget.*]` blocks, plus every unsupported per-widget key, into clearly
  labeled "target-only, deferred" comments. Active keys are now limited to the
  accepted schema: workspaces keeps `click`/`scroll_*`; media keeps formats and
  `max_length`; cpu/temperature keep thresholds and per-edge padding; network
  keeps the three formats; volume keeps `format`/`format_muted`/`scroll_step`
  and stays in `modules_right`; battery keeps formats/thresholds; clock keeps
  `format`/`format_alt`/`tooltip = false`; tray keeps
  `icon_size`/`spacing`/`drawer = false`. Added a `full.toml` check to the config
  test (still one `config` CTest target) asserting it parses, defers the custom
  widgets, and keeps the volume and tray widgets active. Verified configure/
  build, `ctest` 16/16, clang-format on the changed test, `git diff --check`,
  and a 3-second `./build/obar -c examples/full.toml` run that printed EGL/GLES
  initialization and exited 124 only from the timeout; no `unknown key` line.
  Deferred keys remain documented in the file: custom widget
  `type`/`exec`/`interval`/`return_type`/`signal`/`format`/`tooltip`/`click`/
  colors/weights; workspaces per-widget colors; media click/opacity/color/
  weight; cpu/temperature critical color, click, tooltip, color, weight;
  memory/disk/network tooltip formats, click, color, weight; volume `device`,
  click/right-click, tooltip format, color, weight; battery warning/critical/
  charging colors, tooltip formats, click, color, weight; clock color/weight;
  tray drawer/menu/hide-passive/right-click keys. No push.

- 2026-10-29 — Reduced tray v1 — status: complete. HEAD `86ed664`, tests
  16/16 after adding the tray test, tree clean except untracked `omarchy/`.
  Added an async user-session sd-bus `TrayService` (register as
  StatusNotifierHost with an existing `org.kde.StatusNotifierWatcher`, read
  `RegisteredStatusNotifierItems`, subscribe to item registered/unregistered
  and property changes, reconnect, one queued item `GetAll` at a time), a pure
  `tray_state` layer for ARGB32 parsing/pixmap selection/aspect-fit scaling and
  centered padding, and a separate GLES3 `ImageRenderer` for RGBA icons.
  Added `type = "tray"` with `icon_size` (4..64, default 12), `spacing`
  (0..64, default 4), and `drawer = false` only, a right-section `TrayWidget`
  with left-click SNI `Activate`, shared-service application gating,
  `examples/obar.toml`/`examples/full.toml` updates, and GL-free tests.
  Verified with configure/build, `ctest` (16/16), `clang-format --dry-run
  --Werror` on changed files, `git diff --check`, and a 3-second
  `./build/obar -c examples/obar.toml` smoke run that stayed alive and decoded
  real watcher items without parse errors or log spam. The drawer, DBusMenu/
  right-click, SVG/icon-theme lookup, hover, and tooltips are deferred and
  documented; no item/icon-name is invented. Missing watcher/items measure zero
  and stay quiet. This is a reduced tray v1: icons + left-click only.
  Fixed real-SNI parsing by entering `IconPixmap` struct containers with the
  inner signature `iiay` (sd-bus struct contents exclude the parentheses).

- 2026-10-29 — Media/MPRIS widget v1 — status: complete. Added
  `src/services/mpris/mpris_state.{h,cpp}` for pure player selection, snapshot
  conversion, exact-token formatting, and Unicode-aware truncation, and
  `src/services/mpris/mpris_service.{h,cpp}` for asynchronous user-session
  sd-bus discovery (`ListNames`), `GetAll` of player/root properties,
  `PropertiesChanged`/`NameOwnerChanged` subscriptions, a 5-second fallback
  timerfd, queued queries, and reconnect. Parsing accepts `xesam:artist` as an
  array or string plus title, album, and `mpris:length`; odd or missing values
  are ignored and album art is not retained. Added `WidgetType::Media`
  (`type = "media"`) with `format`, `format_paused`, `format_stopped`, and
  `max_length` (0..256, 0 = unlimited), rejecting unknown tokens and click
  actions. `MediaWidget` is center-section only, shares one service across
  widgets, renders `format_paused` at 40% of the foreground alpha, and draws
  nothing for stopped/empty text. The service is created only when a media
  widget is referenced and is shut down with the application. Both examples
  were updated; `examples/full.toml` keeps click/opacity/tooltip/color/weight
  keys target-only. Added focused `media_format` tests and media config
  coverage. Clean-room implementation; no Noctalia source was reused, so
  `NOTICE`/`CREDITS` are unchanged. Verified configure/build, `ctest` (15/15),
  clang-format `--dry-run --Werror` on the changed C++ files,
  `git diff --check`, a private-D-Bus mock probe (discovery, metadata,
  identity, live pause/title update), a nested headless sway screenshot with
  playing text at full foreground and paused text at reduced opacity, and a
  3-second `./build/obar -c examples/obar.toml` smoke that stayed alive until
  the timeout. Click actions, album art, a player picker, and title scrolling
  remain deferred. No push.

- 2026-10-29 — Waybar font weight — status: complete. Root cause:
  `Font::resolve` hardcoded `FC_WEIGHT_REGULAR`; Waybar's right-side modules use
  CSS `font-weight: 600`. `fc-match 'Inter:weight=600'` selects Inter Black, so
  the raw CSS number cannot be passed as `FC_WEIGHT`. Added global
  `[bar.main] font_weight` (100..900, default 600) with strict
  integer/range validation,
  passed it through `Font::load` and `TextRenderer::initialize` (default 400 for
  compatibility), and mapped it with `FcWeightFromOpenType` before setting
  `FC_WEIGHT`. The font log now includes the resolved family/style plus the
  requested and Fontconfig weights. `application.cpp` passes
  `config_.bar.font_weight`; `examples/obar.toml` and `examples/full.toml` set
  `font_weight = 600`; `examples/full.toml` stays target-only. Font size stays
  11px. Config tests cover the default 600, explicit 600/400, out-of-range
  99/901, and string rejection. A GL-free `font_weight` test checks 400 ->
  `FC_WEIGHT_REGULAR`, 600 -> `FC_WEIGHT_SEMIBOLD` (180, equal to
  `FcWeightFromOpenType(600)` and not `FC_WEIGHT_BLACK` or raw 600), 700 ->
  `FC_WEIGHT_BOLD`, 900 -> `FC_WEIGHT_BLACK`, and the invalid-weight fallback.
  Verified configure/build, `ctest` (14/14), clang-format `--dry-run --Werror`
  on the changed C++ files, `git diff --check`, and a 3-second
  `./build/obar -c examples/obar.toml` smoke that stayed alive until the
  timeout (124). Stderr showed
  `obar: text font resolved: Inter (SemiBold) at 11px; requested weight 600,
  fontconfig weight 180`. The setting is global, so workspaces are also
  semibold; per-widget weights remain deferred. No push.

- 2026-10-29 — Memory GiB conversion — status: complete. Root cause confirmed:
  `src/widgets/system.cpp` defined `kGib = 1024²` (MiB) while `formatGib` was
  fed bytes and labeled `gb`, so a ~6.7 GiB use rendered `6795.6gb`. Added the
  pure `gibFromBytes`/`gibFromKib` and `formatGib`/`formatGibFromKib` helper in
  `src/services/system/gib_format.{h,cpp}` using
  `kBytesPerGib = 1024³`; `MemoryWidget` now converts `/proc/meminfo` KiB via
  `formatGibFromKib`, and `DiskWidget` shares `formatGib` for bytes. Format
  tokens and precision semantics are unchanged, including
  `mem {used:0.1f}gb`. Focused `system_stats` assertions prove 6.7 GiB formats
  as `6.7` from both bytes (`7194070221`) and KiB (`7025459`), that `0.2f` still
  yields `6.70`, and that the MiB value `6860.7` is never produced. Verified
  configure/build, `ctest` (13/13 including `system_stats`), clang-format
  `--dry-run --Werror` on the four changed files, `git diff --check`, and a
  3-second `./build/obar -c examples/obar.toml` smoke (alive after 3 s, clean
  SIGTERM exit 0, no service errors). On this host `used_kb 5026932` moved from
  `4909.1gb` (old formula) to `4.8gb`. No push.

- 2026-10-29 — Workspace animation removal — status: complete. Removed the
  160 ms in-place highlight expansion and the one-shot `FrameTimer` after the
  user asked for Waybar-like immediacy. The active background is now drawn
  immediately at the full slot geometry (slot x/width, height = line height +
  2 * 3px, vertically centered), with no animation state, easing, progress
  helpers, or widget animation hooks. Stable slot widths and text positions
  remain. Removed `WorkspacesWidget::{animating_, animation_start_, active_key_,
  has_layout_, syncAnimation, animationActive, tickAnimation}`,
  `Widget::{animationActive, tickAnimation}`, `BarLayout` animation forwarding,
  and `src/app/frame_timer.{h,cpp}` plus its CMake/application wiring.
  `highlightGeometry` is now static, and `identity`, `easeOutCubic`,
  `animationProgress`, and `interpolate` were removed as unused. Updated tests
  to assert full-slot width, expected height, centering, containment, and
  focus-independent slot/text positions. Updated CONTEXT, PROGRESS,
  ARCHITECTURE, and README to remove the animation claims. Verified
  configure/build, `ctest` (13/13), clang-format on the changed C++ files,
  `git diff --check`, and a 3-second `./build/obar -c examples/obar.toml` smoke
  without changing focus/windows. No push.

- 2026-10-28 — Transient volume `--` — status: complete. The label flashed
  `--` from two sources: `VolumeSnapshot` defaulted to unavailable, so the
  widget rendered `--` from launch until the first sink sample; and
  `serverInfoCallback` reset the snapshot to unavailable whenever
  `pa_server_info` reported an empty or null default sink, which happens
  transiently at startup and during default-sink changes, before the next sink
  sample restored the percentage. Added `VolumeSnapshot::status_known`, which
  stays false only while initially connecting; `formatVolumeText` then returns
  an empty label so the widget measures/draws nothing instead of `--`. Every
  definitive path sets it: the first sink sample, a failed default-sink lookup,
  context failure/termination, pump failure, initialization failure, and a
  genuinely absent audio server.
  The pure `volumeSnapshotForServerInfo` helper keeps the current snapshot when
  a default sink is present, keeps the last available snapshot and schedules a
  1 s server-info retry when the name is transiently empty, and marks an
  unsampled empty result as known-unavailable so `--` still appears when there
  is truly no sink. `pump()` only issues the retry for a `PA_CONTEXT_READY`
  context, and `resetContext()`/`shutdown()` clear the timer. Verified build,
  `ctest` (13/13, including new status/empty-server assertions in
  `volume_format`), `clang-format --dry-run --Werror` on the five changed C++
  files, `git diff --check`, and a 3-second `./build/obar -c
  examples/obar.toml` smoke that exited only on the timeout (124) with no
  audio-service errors. Pixel-level verification of the label was not captured.

- 2026-10-28 — Volume scroll direction — status: complete. Added the pure
  `volumeScrollDirection` helper in `services/audio/volume_state` and used it
  from `VolumeWidget::handleScroll`. Scroll up (Wayland negative vertical axis
  for this backend) now returns +1 and increases volume; scroll down (positive
  axis) returns -1 and decreases it; zero returns 0 and is ignored.
  `scroll_step` behavior and `VolumeService` clamping are unchanged. The
  existing `volume_format` test target now asserts +1/-1/0 for whole and
  fractional deltas. Verified configure/build, `ctest` (13/13, including
  `volume_format`), `clang-format --dry-run --Werror` on the changed files,
  `git diff --check`, and a 3-second live niri smoke run of
  `examples/obar.toml` that exited 0 without changing focus/windows. No
  workspace scroll, formatting, or other widget changes.

- 2026-10-28 — CPU/temperature visual grouping — status: complete. Added
  per-edge `padding_left`/`padding_right` to `WidgetConfig` (defaults 6/6)
  while keeping `padding` as a shorthand for both and `margin` as the right
  margin. The parser reads `padding` first and lets the specific keys override
  it regardless of TOML order, validates all three at 0..64, and accepts the
  new keys on every widget type; workspaces still default to 0/0/0.
  `BarLayout::Item` carries separate left/right padding, so outer width, text
  draw offset, total measurement, and hit testing use the correct edge. Both
  examples now use CPU `padding_left = 6`, `padding_right = 3`, `margin = 0`
  and temperature `padding_left = 3`, `padding_right = 6`, `margin = 2`; the
  CPU separator dot is gone. Config tests cover defaults, the `padding`
  shorthand, per-key overrides in reverse TOML order, workspaces 0/0/0,
  example grouping values, and range/type errors for the new keys. No
  EGL-dependent layout test was added because `BarLayout` still depends on
  Wayland services and `TextRenderer`; config coverage is the focused spacing
  test. Verified configure/build, `ctest` (13/13), `clang-format` on the
  changed C++ files, `git diff --check`, and a 3-second live niri smoke run of
  `examples/obar.toml` that exited 0 with no new errors and no focus/window
  changes. A pixel-level screenshot check was not taken.

- 2026-10-28 — Pending corrections + research handoff — status: documented,
  implementation pending. Recorded the user's post-`f5380b2` corrections:
  CPU/temperature should be visually grouped with the Waybar 3px+3px inner
  padding and no separator dot; volume scroll up must increase volume; memory
  must show GiB (`kGib` currently 1024²); right-side modules need Waybar's
  Semibold 600 weight (hardcoded Regular now). Documented research: Omarchy's
  drag bar is real in `omarchy/shell/plugins/bar/Bar.qml` and uses a
  full-output transparent panel with strip-only input and drag-time cleared
  input, nearest-edge diagonal detection, ghost preview, and JSON persistence;
  obar needs `ButtonRelease`, runtime re-anchor, full-screen surface changes,
  vertical layout, and a persistence path. Tray v1 is SNI icons + left click +
  drawer, with DBusMenu deferred; media/MPRIS v1 is complete. Settings
  Option A is chosen but unimplemented. No code changed in this documentation
  step; HEAD remains `f5380b2`, tests 13/13, tree only has untracked `omarchy/`.

- 2026-10-27 — Workspace highlight expansion — status: complete (superseded by
  the 2026-10-29 animation removal; focus is now static). Corrected the
  previous animation: the active highlight no longer slides horizontally
  between slots. It now expands in place from a label-sized highlight (text
  width x line height, centered on its slot) to the full slot highlight (slot
  width x line height + 2 * 3px) over 160 ms with ease-out cubic. The old
  highlight disappears immediately on a focus change and is never interpolated
  toward the new slot. Stable slot widths, fixed text positions, hit boxes, and
  total module width are unchanged. First layout is immediate at full size,
  mid-animation focus changes restart the new slot at the small size, and the
  one-shot frame timer still runs only while animating. Added a pure
  `highlightGeometry` helper, removed the cross-slot `from_x`/`to_x` animation
  state, and updated the pure layout tests to assert expansion endpoints, a
  fixed center/x within each slot, and unchanged slot positions. The example
  CPU/temp dot stays. Verified configure/build, `ctest` (13 tests),
  `clang-format --dry-run --Werror` on the changed files, and a 3-second live
  niri smoke run of `examples/obar.toml` that exited 0 with no new errors and no
  focus/window changes. Live visual smoothness was not exercised because the
  user's focus/windows were left untouched; the expansion math is covered by
  unit tests.

- 2026-10-27 — Workspace stabilization + highlight animation — status:
  complete (superseded by the expansion correction and later animation
  removal; the static slots remain). Every visible
  workspace now owns a stable slot (`text width + 12px`)
  with no gap and text at `slot_x + 6px`, so the 12px text-to-text gap and the
  module width no longer depend on focus. Text positions are fixed; only the
  active background slides and resizes. Focus changes animate it over 160 ms
  with ease-out cubic from the old slot to the new one, retargeting from the
  current interpolated position if focus changes mid-animation. The first layout
  is immediate, and a missing active workspace animates out to zero width.
  Added `workspace_layout` pure helpers and tests, `Widget::animationActive` /
  `tickAnimation` hooks forwarded by `BarLayout`, and a generic
  `src/app/frame_timer.{h,cpp}` one-shot non-blocking CLOEXEC timerfd
  `PollSource`. `Application` registers it, requests a frame after a render only
  while an animation is active, and disarms/stops it during shutdown. The
  runnable example appends a literal `·` to the CPU format so it appears between
  CPU and temperature; docs explain that separators are just format text. No
  workspace names/order/backend behavior changed. Verified configure/build,
  `ctest` (13 tests, including the new `workspace_layout` math test),
  `clang-format --dry-run --Werror` on changed files, and a 3-second live niri
  smoke run of `examples/obar.toml` that exited 0 with no new errors. A
  live-idle check showed the frame timerfd disarmed (`it_value 0`, interval 0)
  and zero CPU ticks over four idle seconds. Live workspace switching and the
  animation's visual smoothness were not exercised because that would change
  the user's focus/windows; the layout and interpolation math is covered by
  unit tests instead.

- 2026-10-27 — Waybar module spacing — status: complete. Added
  `[bar.main] edge_padding` (0..64, default 0) and per-widget horizontal
  `padding`/`margin` (0..64, defaults 6/2, workspaces 0/0), removed the
  hardcoded 8px inset, and refactored `BarLayout` so each section item owns its
  padding and right margin. Visible width includes padding, margin, and spacing;
  hidden widgets contribute nothing; hit testing uses the outer padded box and
  subtracts padding before dispatch. Config tests cover defaults, custom values,
  workspaces 0/0, type/range errors, and edge padding. Build and `ctest`
  (12 tests) pass; clang-format is clean; a 3-second live niri smoke run exited
  0 with no overlap warning, and a screenshot check showed workspaces flush at
  the left surface edge and the last right text 8px from the right edge. No
  settings UI, vertical per-edge spacing, CSS parser, or new styling keys.

- 2026-10-27 — Battery widget — status: complete. Added `BatteryService` over
  asynchronous sd-bus: `Properties.GetAll` on the UPower display device,
  `PropertiesChanged` refresh, reconnect on bus-failure events, a configurable
  fallback timerfd, and `--` snapshots when UPower or a battery is unavailable.
  Added a pure battery state/format helper, `BatteryWidget` with warning,
  critical, and charging colors, config `type = "battery"` with four formats,
  interval, and thresholds, plus application/layout wiring and examples.
  Build and `ctest` pass (12 tests); clang-format is clean; a 3-second live niri
  smoke run exited 0; a debug snapshot confirmed the 97% fully-charged display
  device. No click action, tooltip, settings UI, multiple-battery enumeration,
  or network async migration in this step.

- 2026-10-27 — Volume widget — status: complete. Added libpulse default-output
  sink support with mute/volume snapshots, server/sink subscriptions, a 500 ms
  non-blocking mainloop pump fallback, and retry after context failure. Added a
  pure format helper and test target, config `type = "volume"` with `format`,
  `format_muted`, and `scroll_step`, a scroll widget, application/layout wiring,
  runnable and target examples, and documentation. Build and `ctest` pass
  (11 tests); clang-format is clean; a 3-second live niri smoke run exited 0.
  Click actions, tooltips, input volume, and settings UI remain deferred.

- 2026-10-27 — System widgets — status: complete. Added `src/widgets/system`
  with CPU, temperature, memory, and disk widgets and `formatPrecision`
  support. Added config `type = "cpu" | "temperature" | "memory" | "disk"` with
  validated formats, intervals, critical thresholds, thermal zone, and disk
  path plus defaults. Wired one shared `SystemMonitorService` into
  `Application` and `BarLayout` at the minimum configured interval, with
  referenced-widget gating, first-temperature-widget thermal-zone selection,
  deduplicated disk paths, dirty rendering, and clean shutdown. Updated
  `examples/obar.toml` and `examples/full.toml` for the now-runnable system
  widgets, expanded config and format-template tests, and updated README,
  ARCHITECTURE, PROGRESS, and CONTEXT. Build and `ctest` pass (10 tests);
  clang-format is clean; a 3-second live niri smoke run exited 0. Tooltips,
  click actions, and the remaining modules are still pending.

- 2026-10-27 — System modules (core) — status: complete. Added
  `src/services/system`: `format_template` (tokens, specs, escapes,
  validation, fixed-point helper), `cpu_stat` (`/proc/stat` totals and usage
  deltas), `memory_info` (`/proc/meminfo`), `temp_sensor` (simplified
  hwmon/thermal selection), `disk_stats` (`statvfs`), and a non-blocking
  `timerfd` `SystemMonitorService` with immediate sampling, deduplicated disk
  paths, and no threads. Adapted Noctalia MIT logic for the parsers and sensor
  priority; Tide was not used. Added `format_template` and `system_stats`
  tests and updated `NOTICE`; no widgets, config keys, or application wiring
  yet. Build and `ctest` pass (10 tests) and clang-format is clean. Next: CPU,
  memory, temperature, and disk widgets plus config/wiring.

- 2026-10-27 — Clock widget — status: complete. Adapted Noctalia's MIT
  dynamically sized `strftime` helper, `{:<strftime>}` field parsing, and
  `formatShowsSeconds` into `clock_format`, with literal text and `{{`/`}}`
  escaping. Added a realtime `timerfd` `ClockService` armed to the next
  second/minute boundary, a `ClockWidget`, config `type = "clock"` with
  `format`, `format_alt`, and `tooltip = false`, and application/layout/event
  loop wiring. Added clock format and config tests, updated the example, README,
  MODULES, and `NOTICE`. Build and `ctest` pass (8 tests); a 3-second live niri
  smoke run exited 0. Deferrals: tooltips, format-alt click toggle, C++20
  timezone database, i18n, and inbuilt settings UI.

- 2026-10-27 — Niri workspaces — status: complete. Added `Workspace::id` and
  equality, `NiriState` event/state handling, `niri_ipc` requests/replies,
  `WorkspaceBackend`, and `NiriBackend` with two persistent sockets, reconnect
  backoff, cached snapshots, and serialized/coalesced actions. Wired config
  `backend = "auto" | "niri" | "sway"`, application selection, and focused-output
  widget filtering. Build and `ctest` pass (7 tests); a live niri smoke run
  exited 0. Inbuilt module settings remain a later request.

- 2026-10-26 — 1G pointer input + workspace click/scroll — status: complete.
  Added Wayland seat/pointer/shm/cursor handling with surface-filtered pointer
  events; cursor theme loading is non-fatal when shm/theme/left_ptr is missing.
  Added shared bar-layout hit testing and `Widget` click/scroll hooks. Workspace
  left click sends a safe activation command; vertical scroll focuses the
  previous/next workspace on the same output, with empty config values disabling
  a direction. Added pure action helpers, tests, and sway array-shaped
  `RUN_COMMAND` reply parsing. The sway backend now serializes RUN_COMMAND with
  one reply outstanding, coalesces scroll direction, refreshes after commands,
  and clears queued work on disconnect. Verified build, `ctest` (6 tests), and
  nested headless sway with a temporary wlr virtual pointer: click focus 2->1,
  scroll down 1->2, scroll up 2->1, empty/network-area clicks safe, SIGTERM 0.
  No arbitrary command actions, network click, hover styling, hot reload, niri,
  new modules, tooltips, multi-output, fractional scaling, or GL clipping.
  Next: niri workspace backend.

- 2026-10-26 — 1F fixes — status: complete. Gated sway/compositor and network
  initialization/registration on referenced widget types, took the minimum
  configured interval across referenced network widgets, cleared the opaque
  region when the background alpha is below 255, added spacing only between
  non-zero-width widgets, hid the left section with a one-shot stderr warning
  when it would overlap right while still drawing right, removed unused
  `WidgetContext::text` and `<cstring>`, and extended config tests (missing
  `[bar.main]`, wrong key type, empty font, TOML parse-error location, default
  path with a temporary `XDG_CONFIG_HOME`). Corrected the 1E hardcoded-format
  note and recorded the new service/layout behavior. Verified build, `ctest`
  (5 tests), nested headless sway with `examples/obar.toml` (SIGTERM 0), plus a
  workspaces-only transparent-background smoke that did not initialize the
  network service. No GL clipping/scissor or per-widget padding/margins. Next:
  1G: pointer input and workspace click/scroll.

- 2026-10-26 — 1F fixes — in progress. Scope: initialize/register the sway and
  network services only when a referenced module uses them, use the minimum
  configured interval across referenced network widgets, honor transparent
  backgrounds by clearing the surface opaque region, skip spacing around
  zero-width widgets and hide the left section with a one-shot warning when it
  would overlap right, remove the unused `WidgetContext::text` member and
  `<cstring>` include, add config tests, and correct the stale 1E network-format
  docs. No pointer input, clicks, hot reload, niri, new widgets, tooltips, GL
  clipping, or per-widget padding/margins.

- 2026-10-26 14:37 UTC — Step 1F config + bar layout — status: complete. Added
  strict TOML config (`src/config`), moved `BarPosition`/`BarLayer`/`BarConfig`
  into it, added `Widget`/`WidgetContext` and `BarLayout`, converted workspaces
  and network to widgets built from named module lists, made the application
  use configured geometry/colors/font/network interval, added `-c`/`--config`
  with exit 2 on explicit config errors, and split examples into runnable
  `obar.toml` and target `full.toml`. Added config and network-format tests.
  Verified configure/build, `ctest` (5 tests), `--version`/`--help`, nested
  headless sway with the runnable config (workspaces left, network right,
  bottom 28px `#121212`, SIGTERM 0), a top height-32 `#203040` config, built-in
  defaults with an empty `XDG_CONFIG_HOME`, and exit-2 errors for missing and
  invalid explicit configs. Deferrals: hot reload/inotify, per-widget tokens
  beyond the current keys, clicks, tooltips, niri, other modules, bandwidth
  rates, multi-output, fractional scaling. No later step started.

- 2026-10-26 14:28 UTC — Step 1F config + bar layout — status: in progress.
  Scope: TOML config loader/validation, config-driven bar geometry/colors/font,
  a generic widget interface, BarLayout with left/center/right sections,
  workspaces/network widgets built from named module lists, examples split into
  runnable `obar.toml` and target `full.toml`, config/format tests, and docs.
  No pointer input, clicks, tooltips, hot reload, niri, other modules, bandwidth
  rates, or fractional scaling.

- 2026-10-26 15:45 UTC — Step 1E fixes — status: complete. Connected Ethernet
  without an interface now formats as `eth --` with foreground styling. SSIDs
  are sanitized (trailing NULs stripped, UTF-8 validated, embedded controls
  rejected) and fall back to the connection Id; tests cover valid UTF-8, trailing
  NUL, invalid UTF-8, empty SSID, embedded control, and all-NUL input. Timer-fd
  error/hangup disables refresh and marks the snapshot disconnected without a
  busy loop, and failed `sd_bus_set_method_call_timeout` setup is logged.
  Corrected the docs to distinguish a missing primary connection (disconnected)
  from missing optional properties (connected with fallback text), and recorded
  the cumulative synchronous sd-bus risk: up to six 50 ms property calls per 3 s
  refresh, worst case ~300 ms on the Wayland thread; async/worker migration is
  required before adding more D-Bus services. Verified build, `ctest` (4 tests),
  nested headless sway rendering with the network text present, SIGTERM exit 0,
  `git diff --check`, and no leftover processes. Next: 1F config + bar layout.

- 2026-10-26 15:30 UTC — Step 1E fixes — status: in progress. Scope: Ethernet
  missing-interface format, SSID sanitization (trailing NULs, UTF-8 validation,
  embedded control rejection, connection-Id fallback), poll error/hangup
  handling, timeout-set logging, tests, and docs accuracy for optional
  properties plus the cumulative synchronous sd-bus risk.

- 2026-10-26 15:24 UTC — Step 1E network widget — status: complete. Added
  `NetworkService` (one system bus, 3 s timerfd, short synchronous sd-bus
  reads), `NetworkSnapshot`, testable format selection, a right-aligned
  vertically centered `NetworkWidget`, and centralized `src/ui/theme.h` colors.
  It shows `wifi Airtel_vish_0449` on the host, `wifi --` in danger color with
  the system bus unavailable, and integrates into the existing multi-fd
  `PollSource` loop. Build, ctest (4 tests), nested headless sway, fallback
  screenshot, and SIGTERM exit 0 passed. Temporary caveat: synchronous property
  reads use a 50 ms timeout, so they can briefly stall the main thread; async
  sd-bus is deferred. Other deferrals: clicks, tooltips, bandwidth rates,
  VPN/cellular, non-NM fallback, config formats, niri, fractional scaling.
  Next: 1F config + bar layout (move hardcoded workspaces/network into
  TOML-driven modules).

- 2026-10-26 15:05 UTC — Step 1E network widget — status: in progress. Scope:
  NetworkManager over sd-bus for the primary connection, Wi-Fi SSID (active
  access point fallback to connection Id), Ethernet interface (fallback to
  connection Id), a right-aligned `wifi`/`eth`/`wifi --` label, and a 3 s
  timerfd in the poll loop. No config, clicks, tooltips, bandwidth rate, niri,
  or fractional scaling yet.

- 2026-10-26 14:11 UTC — Step 1D fixes — status: complete. Made sway command
  IPC fully poll-driven and non-blocking on both command and event fds:
  events queue a refresh, requests use `send(MSG_NOSIGNAL)`, replies are read
  incrementally and parsed only as complete frames, buffers are bounded, and
  malformed/oversized frames reset and reconnect with bounded backoff.
  `SIGPIPE` is ignored process-wide as a second guard. Reconnect re-reads
  `SWAYSOCK` and scans `$XDG_RUNTIME_DIR/sway-ipc.*.sock` newest-first with a
  50ms connect check and an 8-candidate cap. Window counts require a leaf and
  key by output+name; nested wrappers, non-leaf containers, and floating
  wrappers no longer double count. Added `sway_ipc` encode/decode/partial/
  malformed/oversized tests and expanded parser tests. Added `NOTICE` with the
  Noctalia MIT attribution and Tide design-reference statement, linked from the
  README; updated README status and the docs-commit rule. Verified build,
  `ctest` (version, sway parser, sway IPC), nested headless sway rendering and
  `swaymsg workspace` updates (`#121212` bar, `#333333` active, text shades,
  changed frame), and IPC rediscovery with a local fake peer on a new
  pid-named socket after the old peer closed (no SIGPIPE death, clean exit 0).
  A full nested sway restart is not a valid recovery test because it also drops
  the Wayland connection, so the bar exits by design. No processes left
  running. Deferrals: click/scroll, niri, config, multi-output filtering,
  fractional scaling. Next: 1E network/WiFi module (requested order bar ->
  workspaces -> WiFi).

- 2026-10-26 13:53 UTC — Step 1D sway workspaces — status: complete. Added a
  native sway IPC backend (`GET_WORKSPACES`, `GET_TREE`, `workspace`/`window`
  subscription) with non-blocking sockets, partial-read handling, bounded
  command timeouts, and reconnect backoff; missing `SWAYSOCK` disables
  workspaces safely. Added defensive yyjson workspace/tree parsers, a solid
  rect renderer, text measurement, a `PollSource` registration path, and a
  left-aligned workspace strip with active/occupied/empty/urgent colors. A
  Wayland-window count fix handles sway leaves with `window: null` plus
  `app_id`. Verified build, `ctest` (version + new parser test),
  `--version`/`--help`, and nested headless sway: active `#333333`, occupied
  and active text near `#a0a0a0`, empty text near `#505050`, live update on
  workspace switch and window open, no obar IPC errors, SIGTERM exit 0.
  Fontconfig resolved Inter at 11px. RSS ~144.2 MiB / PSS ~78.6 MiB under
  llvmpipe. Deferrals: click/scroll, niri, config, multi-output filtering,
  fractional scaling. Next: 1E pointer input + niri workspace backend.
- 2026-10-26 13:44 UTC — Step 1D sway workspaces — status: in progress.
  Scope: native sway IPC backend (GET_WORKSPACES/GET_TREE + workspace/window
  events), yyjson parsing, solid-rect renderer, text measurement, and a
  poll-loop workspace source. No click/scroll, niri, config, or scaling yet.
- 2026-10-26 13:38 UTC — Step 1C text foundation — status: complete. Added
  Fontconfig/FreeType/HarfBuzz font loading with Inter -> Sans Serif family
  fallback, a shelf-packed GL_R8 glyph atlas keyed by glyph id and pixel size,
  HarfBuzz shaping, a minimal shader-program helper, and a textured-quad text
  renderer. The bar now clears, draws the static `1  2  3` strip at x=8 with a
  vertically centered baseline, and presents only on configure. Fontconfig
  resolved Inter at 11px. Verified build, `--version`/`--help`, `ctest`, and
  nested headless sway: text bounding box 30x8px at +8+10, no obar EGL/GL
  errors, SIGTERM exit 0. Baseline RSS 143.5 MiB / PSS 77.8 MiB under llvmpipe
  (software rendering; not a hardware baseline). Deferrals: config, workspaces,
  multi-output, fractional scaling, per-codepoint fallback, text layout cache.
  Next: 1D sway workspaces (real labels, click/scroll).
- 2026-10-26 13:34 UTC — Step 1C text foundation — status: in progress.
- 2026-10-26 13:30 UTC — Step 1B fixes — status: complete. Tracked bound global
  names, removed and nulled matching proxies on registry removal, and exit
  cleanly when `wl_compositor` or `zwlr_layer_shell_v1` disappears. Zero-size
  configures now use a fallback size and always commit a frame. `signalfd` reads
  handle EINTR/EAGAIN and treat other read failures as shutdown. EGL now
  requires `eglGetPlatformDisplayEXT` with a clear error and tolerates
  `eglSwapInterval` failure. Replaced the keyword-macro layer-shell include with
  a small C wrapper, documented the reserved xdg-shell generation, and fixed
  docs accuracy. Verified with build, `ctest`, and nested headless sway
  (`#121212`, SIGTERM exit 0). Next: text foundation, then workspaces.
- 2026-10-26 13:28 UTC — Step 1B fixes — status: in progress.
- 2026-10-26 13:22 UTC — Step 1B minimal bar — status: complete. Added the
  Wayland backend, a bottom-anchored 28px top-layer surface with an exclusive
  zone and opaque region, EGL/GLES3 clear to `#121212` on configure, and a
  `poll` loop over the Wayland fd and `signalfd`. Verified build,
  `--version`/`--help`, `ctest`, and nested headless sway: the process stayed
  alive, the screenshot showed `#121212` in the bottom 28px, and SIGTERM/SIGINT
  both exited 0. niri was not tested. Intentional deferrals: config parsing,
  text/widgets, multi-output, fractional scaling. Next: 1C workspaces (sway IPC
  first, niri event stream second).
- 2026-10-26 13:14 UTC — Step 1B minimal bar — status: in progress.
- 2026-10-26 13:07 UTC — Step 1A scaffold — status: in progress.
- 2026-10-26 13:07 UTC — Step 1A scaffold — status: complete. Added flake
  dev shell/lock, CMake skeleton with protocol generation, clang-format/tidy
  config, minimal `--version` binary, and `scripts/measure-memory.sh`. Verified
  configure, build, `./build/obar --version`, normal startup, and `ctest`.
  Caveat: nixpkgs branch `nixos-26.11` is not published; pinned
  `nixos-unstable` instead. Next: 1B minimal layer-shell bar surface.
