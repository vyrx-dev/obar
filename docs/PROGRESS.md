# Progress

This file is the implementation plan and the honest status log for `obar`.
It is for one maintainer working in small, reversible steps. Each step should
leave the tree buildable and verifiable before the next step starts.

Source of truth for scope is [`REQUIREMENTS.md`](REQUIREMENTS.md). If a task
here conflicts with the non-goals there, the task is wrong.

## Status summary

| Phase | Scope | State | Exit gate |
| --- | --- | --- | --- |
| 0 | Research and design | Complete | Requirements, research, architecture, decisions, module map, and draft config are written and reviewed |
| 1 | Scaffolding and dev environment | In progress (1A, 1B, 1C, 1D, 1E, 1F, 1G, fixes done) | Clean build and test run from the Nix dev shell |
| 2 | Vertical slice | In progress (text foundation, niri/sway workspaces + IPC fixes, network label, config/layout, pointer input, clock) | Bar renders on sway and niri with clock; memory/CPU baseline recorded |
| 3 | Config, event loop, hot reload | In progress (TOML load/validation and modules; reload pending) | TOML loads, poll loop idles, reload and shutdown are clean |
| 4 | Modules | In progress (system widgets, volume, battery, media, and reduced tray v1 done; remaining modules pending) | Every required module works on both compositors |
| 5 | Interactions and polish | In progress (per-output bars and workspace filtering done; scale and tray menus pending) | Clicks, scale, multi-monitor, and tray menus pass acceptance checks |
| 6 | Packaging and release | Not started | Tagged release with package, docs, notices, and measurements |

The bar runtime, TOML config loader, and workspaces/network/media module runtime
exist. Do not describe any phase below as done until its checklist and exit
criteria are both satisfied.

## Current status

**COMPLETE (2026-10-29): tray `IconThemePath` icon resolution.** HEAD
`650f1f7` before the step, tests 18/18, tree clean except untracked `omarchy/`.
The live Steam item reports Id `steam`, Status `Active`, IconName
`steam_tray_mono`, IconThemePath
`/home/vyrx/.local/share/Steam/public`, and no IconPixmap. `TrayItem` now
carries `icon_theme_path`, parsed from the `s` property in `GetAll` and
included in `trayItemContentEqual`, so the service revision bumps when it
changes. Icon resolution is generic and ordered: usable `IconPixmap`, then the
item `IconThemePath` (direct `<path>/<icon>.png` and `<path>/<icon>`, then
`<path>/hicolor/<size>x<size>/<context>/...` and
`<path>/<size>x<size>/<context>/...`), then the existing XDG roots. Theme paths
must be absolute, bounded, and free of NULs, backslashes, and `..` components;
size and context searches are fixed lists. The icon cache stays keyed by item
key plus revision and size. Temporary debug logging showed three visible
snapshot items and Steam resolving to
`/home/vyrx/.local/share/Steam/public/steam_tray_mono.png`; the logs were then
removed. The only generic path that removed a still-registered Active item was
a failed item `GetAll`, which erased it from the snapshot; failures now keep the
item and its placeholder slot until the watcher unregisters it. KDE Connect
reported `Active` during the final live check (not `Passive` as in the original
report), so it was correctly visible; the Passive filter remains covered by
tests. No app or icon name is hardcoded.

**COMPLETE (2026-10-29): per-output bars and workspace filtering.** HEAD
`b74e20d` before the step, tests 18/18, tree clean except untracked `omarchy/`.
`WaylandBackend` binds `wl_output` v4 when offered, tracks name/scale/mode/done,
keeps a stable output list, and reports add/remove without treating output
removal as a required-global loss. `Bar` passes the optional `wl_output*` to
the layer surface. `Application` now owns one heap `BarRuntime` per output, each
with its own Bar, EGL renderer, rect/image/text renderers, and BarLayout, while
services stay shared; one refcounted EGL display backs all window surfaces so
removing one output cannot terminate another. Pointer events carry their target
`wl_surface`, all bar surfaces are registered, and hits dispatch to the matching
runtime. `WorkspacesWidget` takes its runtime output name and uses the pure
`visibleWorkspacesForOutput` helper: exact output matches only, empty matches
show none, and an empty output name keeps the startup focused-output fallback.
`show_all_outputs = true` remains show-everything and is now accepted by the
config parser. Headless sway with two outputs logged runtime `HEADLESS-2`
showing `1@HEADLESS-2` and runtime `HEADLESS-1` showing `2@HEADLESS-1`; the
final binary initialized one EGL display and two GLES contexts. `create_output`
added a runtime and `output HEADLESS-2 unplug` removed it while obar stayed
alive; unplugging the last output left obar running with no runtimes, and
`create_output` recreated a bar. SIGTERM exited 0. Multi-surface pointer
injection and niri live testing remain unverified.

**COMPLETE (2026-10-29): volume synchronization/latency.** HEAD `fe09e25`,
tests 17/17, tree clean except untracked `omarchy/`. The 500 ms pump was the
only driver and libpulse-owned fds were not in the app poll, so external
volume/mute/default-sink changes lagged or were missed; subscription handling
only refreshed the tracked index; lookup failures logged on every retry; and
scroll queued a set request without pumping. `VolumeService` now installs a
`pa_mainloop_set_poll_func` wrapper so libpulse fds participate in the main
poll, handles sink CHANGE/NEW/REMOVE plus server events, and falls back to
`pa_context_get_sink_info_list` matched against `default_sink_name` when the
name is missing/stale (keeping a still-present tracked sink, recovering a lone
sink). Lookups retry every 1 s and genuine failures log once per episode.
Scroll flushes the mainloop immediately, then runs 10 ms fast pumps for 250 ms;
the optimistic target is held for at most 300 ms and releases when a matching
authoritative reply arrives. Pure conversion/default-selection helpers and
their tests were added. Live nested-headless-sway evidence with the real
binary: external 60% volume in 15 ms, mute in 13 ms, default switch
USB 55% -> PCI 45% in 18 ms, restore USB 60% in 15 ms, and 55% in 14 ms, with
no volume errors; probe `adjustVolume(+5)` took 16 µs and `pactl` read 60%
immediately. No push; `Tide-Island-New/` untouched and `omarchy/` not
committed.

**COMPLETE (2026-10-29): tray regressions.** HEAD `177efdf`, tests 17/17 after
adding the icon-theme target, tree clean except untracked `omarchy/`. The tray
now publishes only non-Passive SNI items, so the live KDE Connect Passive item
no longer reserves a slot. The filter also runs when item properties are
committed, so a live transition to Passive removes the item and its width in the
same snapshot update. Active, NeedsAttention, and empty/unknown status values
stay visible. IconName-only Active items resolve through a new pure
`tray_icon_theme` helper: `$XDG_DATA_HOME/icons`, each `$XDG_DATA_DIRS/icons`,
`~/.icons`, `/run/current-system/sw/share/icons`, and `/usr/share/icons`,
preferring hicolor PNG sizes nearest to `icon_size` before other themes. libpng
decodes PNGs to straight RGBA for the existing ImageRenderer; IconPixmap still
wins when present. Decoded/failed icons are cached by item key, revision, and
icon size and stale entries are pruned. Unresolved icons draw a clearly visible
neutral placeholder. SVG decoding, the drawer, DBusMenu/right-click, hover, and
tooltips remain deferred. Verified with configure/build, `ctest` 17/17,
clang-format, `git diff --check`, and a 3-second live smoke whose temporary
debug output showed a final 2-item snapshot and blueman resolving to
`/run/current-system/sw/share/icons/hicolor/16x16/status/blueman-tray.png`.

**COMPLETE (2026-10-29): `examples/full.toml` is runnable.** The target config
now loads and runs with the current binary. Active keys are limited to the
implemented schema across workspaces, media, cpu, temperature, memory, disk,
network, volume, battery, clock, and tray. The two custom widgets
(`screenrecording`, `last-updated`) and unsupported target keys remain as
labeled "target-only, deferred" comments: per-widget
`click`/`tooltip`, colors/weights, tooltip formats, volume `device`, paused
opacity, and the tray drawer/DBusMenu/menu keys. The volume widget stays in
`modules_right` with `type`, `format`, `format_muted`, and `scroll_step`. Added
a regression assertion that `examples/full.toml` parses, defers the custom
widgets, and keeps volume and tray active. Verified with build, `ctest` 16/16,
clang-format, `git diff --check`, and a 3-second smoke run that reached
EGL/GLES initialization without an `unknown key` error (exit 124 from the
timeout).

**COMPLETE (2026-10-29): reduced tray v1.** HEAD `86ed664`, tests 16/16 after
adding the tray test, tree clean except untracked `omarchy/`. This step adds an
asynchronous session-bus `TrayService`: host registration with an existing
`org.kde.StatusNotifierWatcher`, item discovery plus registered/unregistered
and property updates, one queued item `GetAll` at a time, and reconnect. It
also adds pure ARGB32 `IconPixmap` parsing/pixmap selection/aspect-fit scaling
with transparent padding, a separate GLES3 `ImageRenderer` for RGBA icons,
`type = "tray"` config (`icon_size` 4..64 default 12, `spacing` 0..64 default
4, `drawer = false` only), a right-section `TrayWidget` with left-click SNI
`Activate`, shared-service application gating, examples, and GL-free tests.
The drawer, DBusMenu/right-click menus, SVG decoding, hover, and tooltips are
deferred. (IconName PNG lookup and Passive filtering were added by the tray
regression fix above.) Missing watcher/items measure zero without log spam.
Verified with build, `ctest` (16/16), clang-format, `git diff --check`, and a
3-second smoke against a real watcher that decoded three items without parse
errors.

**COMPLETE (2026-10-29): media/MPRIS widget v1.** The step adds an
asynchronous user-session sd-bus `MprisService` (player discovery, properties,
`PropertiesChanged`/`NameOwnerChanged`, and a 5-second fallback timer), a
`media` widget with default artist/title formatting, paused 0.4 opacity,
empty stopped state, UTF-8-aware `max_length` truncation, center-section
wiring, example config, and pure tests. The service is created only when a
media widget is referenced, runs entirely from the main poll loop, and is shut
down cleanly. Click actions, album art, a player picker, and title scrolling
remain deferred.

As of 2026-10-27, research and design plus steps 1A, 1B (including their
review-hardening fixes), 1C, 1D, the 1D IPC fixes, 1E (including the 1E
network hardening fixes), 1F (config plus bar layout and its fixes), 1G
(pointer input plus workspace click/scroll), niri workspaces, and the clock are
done.
**Phase 1 remains in progress.** The Nix dev shell, CMake skeleton, protocol
generation, and a Wayland layer-shell bar exist. The bar creates one bottom-anchored 28px
top-layer surface with an exclusive zone, clears `#121212` through EGL/GLES3,
runs a `poll` loop, and exits cleanly on SIGINT/SIGTERM. Text renders at 11px
with Fontconfig/FreeType/HarfBuzz and a glyph atlas. Step 1D added a native sway
IPC backend, defensive yyjson parsing, a solid-rect renderer, and a live
workspace strip with active/occupied/empty/urgent colors. The IPC fixes make
sway command traffic fully non-blocking on both sockets, parse complete frames
incrementally, rediscover the socket on reconnect, count only leaf windows, and
key counts by output. Missing `SWAYSOCK` disables workspaces safely. Step 1E
adds a NetworkManager service over sd-bus and a right-aligned network label:
`wifi <ssid>` with the active access point SSID (connection Id fallback),
`eth <ifname>` (connection Id fallback), or `wifi --`/`eth --` when disconnected
or missing optional text. A 3 s timerfd is integrated into the poll loop; the
widget redraws only when the snapshot changes. Missing NetworkManager, a
missing system bus, or a missing primary connection degrades to the
disconnected label; missing optional properties can keep a connected snapshot
with fallback text. The 1E hardening fixes sanitize arbitrary SSID bytes (trailing
NUL stripping, UTF-8 validation, control-character rejection, Id fallback),
format connected Ethernet without an interface as `eth --`, handle timer-fd
error/hangup without a busy loop, and log a failed method-call timeout setup.
Step 1F adds strict TOML configuration and a config-driven bar layout:
`src/config` owns the bar/widget/config types and loader, `bar/bar.h` includes
`config/config.h` and derives the exclusive zone from `exclusive ? height : 0`,
`src/ui/widget.h` defines the small widget interface, `bar/bar_layout` builds
left/center/right sections from named module lists with configured spacing, and
the application uses configured geometry, colors, font, and network interval.
The runnable `examples/obar.toml` now uses workspaces, cpu, temperature,
memory, disk, network, volume, and clock; the full target module set lives in
`examples/full.toml`, which now also parses and runs. Its unsupported target
fields (custom widgets plus per-widget clicks, tooltips, colors/weights, tooltip
formats, volume `device`, and drawer/menu keys) remain as "target-only,
deferred" comments until those features land.
The 1F fixes add service gating (workspace and network services are
initialized/registered only when a referenced module uses them), the minimum
configured network interval across referenced network widgets,
transparent-background opaque-region clearing when alpha < 255, spacing only
between non-zero-width widgets, and a one-shot narrow-width left/right overlap
policy that hides left and keeps right.
Step 1G adds Wayland seat/pointer handling with surface-filtered input, cursor
theme loading through `libwayland-cursor`, shared bar-layout hit testing, and
workspace left-click activation plus semantic scroll focus. The sway backend
serializes `RUN_COMMAND` requests with one reply outstanding, coalesces scroll
direction, refreshes after commands, and clears queued work on disconnect.
Niri workspaces use `WorkspaceBackend`, `NiriState`, and `niri_ipc`: persistent
event/action sockets, request/reply serialization, coalesced scroll, cached
snapshots, and reconnect backoff. The clock uses Noctalia-derived MIT formatting
logic (dynamically sized `strftime`, `{:<strftime>}` fields, and second-
precision detection), a realtime `timerfd` armed to the next minute or second
boundary, and a config-driven `ClockWidget`. Workspace actions are restricted to
config values (`activate`, `focus-prev`, `focus-next`); arbitrary command
strings, network click, volume click actions, hot reload, tooltips, clock
format-alt click toggling, bandwidth rates, the remaining modules,
fractional scaling, GL clipping/scissor, vertical per-edge padding and margins,
and the settings UI remain deferred. Per-output bars and workspace filtering
are complete (see Current status).

Workspace stabilization and the animation removal are **complete**. Every
visible workspace owns a stable slot (`text width + 12px`) with zero gap and text
at `slot_x + 6px`, so the 12px text-to-text gap and total module width do not
depend on focus. Labels never move. Workspace focus is immediate and static like
Waybar: the active highlight is drawn at the focused workspace's full slot
width x (`line height + 6px`), centered, in the same frame as the focus change.
There is no expansion, easing, animation state, or widget animation hook, and no
active workspace draws no highlight. The one-shot `FrameTimer` and the animation
math were removed, so idle has no frame wakeup. Pure workspace-layout helpers
have unit tests covering static full-slot geometry, the expected height,
centering, containment, and focus-independent slot/text positions. No workspace
names/order/backend changes; no focus/window changes were made during testing.

On 2026-10-28 the user requested four corrections: (1) CPU and temperature
should be visually grouped with Waybar's 3px + 3px inner padding and no
separator dot, (2) volume scroll up should increase instead of decrease,
(3) memory must display GiB instead of MiB-as-GiB, and (4) right-side modules
need the Waybar Semibold weight. The CPU/temperature grouping correction is
**complete**: `WidgetConfig` has `padding_left`/`padding_right`, `padding`
remains a shorthand for both, the parser reads the shorthand first and then the
specific overrides, `BarLayout::Item` carries both edges, and the examples use
CPU 6/3 + margin 0 and temperature 3/6 + margin 2 for a 6px text-to-text gap.
The volume scroll direction correction is also **complete**: the pure
`volumeScrollDirection` helper maps Wayland scroll up to +1 and scroll down to
-1, so scroll up increases volume and scroll down decreases it, with
`scroll_step` and `VolumeService` clamping unchanged.
Research confirmed the Omarchy drag bar lives
in `omarchy/shell/plugins/bar/Bar.qml` (untracked reference) and uses a
full-output transparent panel with strip-only input, drag-time cleared input,
nearest-edge diagonal detection, a ghost preview, and JSON persistence. Reduced
tray v1 **complete**: SNI icons and left-click activation; the drawer/chevron
and DBusMenu/right-click menus are deferred. Media/MPRIS is **complete**; the
Option A in-bar module menu remains unimplemented.
The memory GiB correction is **complete (2026-10-29)**: the old
`kGib = 1024²` in `src/widgets/system.cpp` returned MiB while the format
labeled it `gb`. The conversion now lives in the pure
`gibFromBytes`/`gibFromKib` + `formatGib`/`formatGibFromKib` helper in
`src/services/system/gib_format.{h,cpp}` using `1024³`; `MemoryWidget` converts
`/proc/meminfo` KiB and `DiskWidget` shares the byte path. Focused
`system_stats` tests prove 6.7 GiB renders `6.7` from bytes and KiB, preserve
`0.1f`/`0.2f`/default precision, and guard against the MiB value `6860.7`. The
example `mem {used:0.1f}gb` token is unchanged. The Waybar Semibold weight fix
is **complete (2026-10-29)**: `[bar.main] font_weight` (100..900, default 600)
maps through `FcWeightFromOpenType`, the 11px size is unchanged, and the runnable
example sets 600. The setting is global, so workspaces are also semibold;
per-widget weights remain deferred. The research items remain pending; see the
CONTEXT next-step list.

The volume widget is **complete** for its approved scope. `VolumeService` uses
libpulse against the default output sink, subscribes to sink and server
changes, and drives a 500 ms non-blocking `prepare`/`poll`/`dispatch` pump
because libpulse does not expose its fds through the bar's poll interface. It
shows `--` and retries after context failure, and scroll changes the configured
step immediately. Click actions, tooltips, and input volume remain deferred.

On 2026-10-28 the user reported a transient volume `--` that appears after a
few seconds and then returns to the percentage. This is **complete**. Two
paths caused it: the default unavailable snapshot rendered `--` from launch
until the first sink sample, and `serverInfoCallback` cleared the snapshot to
unavailable when `pa_server_info` transiently reported an empty/null default
sink at startup or during a default-sink change. `VolumeSnapshot` now carries
`status_known`; `formatVolumeText` returns an empty label while it is false,
so the widget draws nothing during the initial libpulse connection. Sink
samples, a failed default-sink lookup, context failure/termination,
pump/initialization failures, and an absent audio server all set
`status_known`. The pure
`volumeSnapshotForServerInfo` helper keeps the current value when a default
sink is present, keeps the last available value and schedules a 1 s retry when
the name is transiently empty, and marks an unsampled empty result unavailable
so `--` still appears when no sink exists. The retry runs only on a ready
context and is cleared by `resetContext()` and `shutdown()`. Format, mute, and
scroll behavior are unchanged. Verified build, `ctest` (13/13, including new
status/empty-server assertions), `clang-format --dry-run --Werror` on the five
changed C++ files, `git diff --check`, and a 3-second `./build/obar -c
examples/obar.toml` smoke (exit 124 from the timeout, no audio-service errors).
Pixel-level label verification was not captured.

The battery widget is **complete** for its approved scope. `BatteryService`
reads the UPower display device through an asynchronous `Properties.GetAll`
call, refreshes on `PropertiesChanged`, and keeps a configurable fallback
`timerfd`. It maps charging, discharging, empty, fully-charged, and pending
states; formats capacity/power/state through a pure helper; applies
warning/critical thresholds and a charging color; and shows `--` when UPower or
a battery is unavailable. Config, widget, application, and layout wiring are
done. The NetworkService remains temporarily synchronous; click actions,
tooltips, and per-battery enumeration are deferred.

The Waybar spacing/layout fix is **complete**. It adds `[bar.main] edge_padding`
(0..64, default 0) and per-widget horizontal `padding`/`margin` (0..64,
defaults 6/2; workspaces 0/0), removes the hardcoded 8px edge inset, and
refactors `BarLayout` so section items carry their padding and right margin.
Visible width includes padding, margin, and spacing; hidden widgets contribute
nothing; hit testing uses the outer padded box and subtracts the padding before
dispatch. Workspaces now start flush left, adjacent right modules have the
Waybar-style text gap, and the last right module sits 8px from the edge. No
settings UI, vertical per-edge spacing, CSS parser, or new styling keys are
part of this step.

The system widgets are **complete**. `src/services/system` provides template
formatting/validation (`formatTemplate`, `validateTemplate`, `formatFixed`, and
`formatPrecision`), `/proc/stat` CPU totals and usage deltas, `/proc/meminfo`
parsing, simplified hwmon/thermal temperature selection, `statvfs` disk stats,
and a non-blocking `timerfd` `SystemMonitorService`. The service samples
immediately, clamps its interval to 1..3600 seconds, deduplicates disk paths,
and reports first-sample CPU usage as 0.0. `src/widgets/system` renders CPU
(`cpu {usage}%`, danger at `critical_threshold`), temperature
(`{temperatureC}°C`, danger at `critical_threshold`, `--` when missing),
memory (`mem {used:0.1f}gb`, base-1024 GiB), and disk
(`disk {percentage_used}%`, configurable path, `--` when unreadable). Config
validates the four widget types, interval/threshold/thermal-zone ranges, format
tokens, and the non-empty disk path. The application shares one sampler at the
minimum configured interval across referenced system widgets, registers it only
when one is used, and shuts it down cleanly.

Done:

- [x] `README.md` describes goals, non-goals, docs map, and license rules.
- [x] [`REQUIREMENTS.md`](REQUIREMENTS.md) defines users, functional and
      non-functional requirements, out-of-scope items, acceptance criteria, and
      open questions.
- [x] [`RESEARCH.md`](RESEARCH.md) records the Waybar baseline, Tide Island and
      Noctalia findings, reuse/avoid decisions, dependency plan, risks, and the
      C++23/Clang/CMake recommendation.
- [x] [`ARCHITECTURE.md`](ARCHITECTURE.md) now exists and defines the process
      model, poll loop, renderer, text stack, widget lifecycle, services, and
      file layout.
- [x] [`DECISIONS.md`](DECISIONS.md) now exists with accepted decisions
      D-001..D-014 and pending decisions P-002..P-009; P-001 was resolved by
      D-013.
- [x] [`MODULES.md`](MODULES.md) now exists with the Waybar-to-obar mapping,
      data sources, tokens, and behavior.
- [x] [`examples/obar.toml`](../examples/obar.toml) now exists as the runnable
      configuration, with the target module set in
      [`examples/full.toml`](../examples/full.toml).
- [x] `examples/full.toml` is runnable (2026-10-29): active keys match the
      current parser, the custom widgets and unsupported per-widget keys are
      preserved as "target-only, deferred" comments, volume stays in
      `modules_right`, and a config assertion covers parsing plus volume/tray.
- [x] [`CONTEXT.md`](CONTEXT.md) now exists as the implementation handoff and
      state file.
- [x] `LICENSE` is MIT (copyright 2026 vyrx-dev).
- [x] License constraints are written down: no Tide GPL source, Noctalia MIT
      reuse only with attribution.
- [x] Step 1A: `flake.nix`/`flake.lock` dev shell with Clang, CMake, Ninja,
      pkg-config, Wayland/protocols, EGL/GLES, text, D-Bus, audio, TOML, JSON,
      and Catch2 dependencies.
- [x] Step 1A: `CMakeLists.txt` with C++23/C11, warnings, protocol generation
      for layer-shell/fractional-scale/viewporter/xdg-shell, and an `obar`
      target.
- [x] Step 1A: `CMakePresets.json` debug/release presets and `.clang-format` /
      `.clang-tidy`.
- [x] Step 1A: minimal `src/app/main.cpp` supporting `--version`, plus CTest smoke
      test and the `scripts/measure-memory.sh` measurement script.
- [x] Step 1B: `WaylandBackend` connects to the display and binds
      `wl_compositor` and `zwlr_layer_shell_v1`.
- [x] Step 1B: one bottom-anchored layer surface, 28px tall, top layer,
      exclusive zone 28, namespace `obar`, width 0 with left/right anchors, and
      an opaque region matching the surface.
- [x] Step 1B: EGL/GLES3 context and window surface created on first configure;
      viewport and clear color updated on configure; `#121212` background
      presented with `eglSwapBuffers` and `wl_surface_commit`.
- [x] Step 1B: `poll` loop over the Wayland fd and a `signalfd` for
      SIGINT/SIGTERM; clean reverse-order teardown.
- [x] Step 1B: `--help` added alongside `--version`.
- [x] Step 1B hardening: bound Wayland global names are tracked; removing
      `wl_compositor` or `zwlr_layer_shell_v1` destroys the proxy, avoids a
      double-destroy on disconnect, and exits gracefully.
- [x] Step 1B hardening: zero-size layer-shell configures use a fallback size
      and always commit a frame after acking.
- [x] Step 1B hardening: the `signalfd` loop handles EINTR/EAGAIN and treats
      read failures as shutdown.
- [x] Step 1B hardening: EGL requires `eglGetPlatformDisplayEXT` with a clear
      error and tolerates `eglSwapInterval` failure.
- [x] Step 1B hardening: the layer-shell generated header is wrapped by a small
      C shim, removing the `namespace` keyword macro; xdg-shell generation is
      documented as reserved.
- [x] Step 1B hardening: docs corrected for the memory script,
      `src/app/main.cpp`, and deferred fractional scaling.
- [x] Step 1B hardening verified: build, `ctest`, and nested headless sway
      (`#121212`, SIGTERM exit 0).
- [x] Step 1C: Fontconfig + FreeType + HarfBuzz font loading with Inter ->
      Sans Serif family fallback and an 11px pixel size.
- [x] Step 1C: shelf-packed 1024x1024 GL_R8 glyph atlas keyed by glyph id and
      pixel size with cached metrics and recreate-on-full behavior.
- [x] Step 1C: HarfBuzz shaping of UTF-8 and textured-quad rendering through a
      minimal shader-program helper with top-left pixel-to-NDC mapping.
- [x] Step 1C: the bar clears, draws the static `1  2  3` strip at x=8 with a
      vertically centered baseline, and presents on configure only.
- [x] Step 1C verified: build, `--version`/`--help`, `ctest`, and nested
      headless sway (Inter 11px resolved, 30x8px text at +8+10, no obar EGL/GL
      errors, SIGTERM exit 0).
- [x] Step 1D: native sway IPC backend over `$SWAYSOCK` with separate command
      and event sockets, `GET_WORKSPACES`/`GET_TREE`, `workspace`/`window`
      subscriptions, partial-read handling, bounded command timeouts, and
      reconnect backoff.
- [x] Step 1D: missing `SWAYSOCK` disables workspaces with a clear log instead
      of crashing; a timerfd drives non-blocking reconnect attempts.
- [x] Step 1D: defensive yyjson parsers for workspaces and tree window counts,
      including Wayland leaves with `window: null` plus `app_id`, covered by a
      parser unit test.
- [x] Step 1D: solid-rect renderer, `TextRenderer::lineHeight()`, and a
      left-aligned workspace strip at x=8 with active `#333333` background,
      active/occupied `#a0a0a0`, empty `#505050`, and urgent `#6b3a3a`.
- [x] Step 1D: `PollSource` registration so the compositor event fd joins the
      existing Wayland/signal poll loop; redraw happens only on data change.
- [x] Step 1D verified: build, `ctest` (version + sway parser), `--version`/
      `--help`, and nested headless sway; live workspace switch and window open
      updated without restart, screenshot colors matched, SIGTERM exit 0.
- [x] Step 1D fixes: sway command IPC is poll-driven over both the command and
      event fds. Events queue a refresh; requests use non-blocking
      `send(MSG_NOSIGNAL)` writes, replies are read incrementally, only complete
      frames are parsed, buffers are bounded, and malformed/oversized frames
      reset and reconnect. `SIGPIPE` is ignored process-wide as a second guard.
- [x] Step 1D fixes: reconnect re-reads `SWAYSOCK` and scans
      `$XDG_RUNTIME_DIR/sway-ipc.*.sock` newest-first with a short connect
      check, so a sway restart with a new pid-named socket recovers.
- [x] Step 1D fixes: window tallies count only leaf nodes with a real window
      identity (nested wrappers, non-leaf containers, and floating containers
      are not double counted) and are keyed by output plus workspace name.
- [x] Step 1D fixes: added frame encode/decode, partial-read, malformed, and
      oversized-frame unit tests plus nested-wrapper/floating/non-leaf and
      output-key parser tests. A full nested-sway restart is not feasible
      because it also drops the Wayland connection; rediscovery was checked
      with a local fake IPC peer.
- [x] Step 1D fixes: added `NOTICE` with the Noctalia MIT attribution and the
      Tide Island design-reference statement, linked from `README.md`; updated
      README status and the docs commit rule.
- [x] Step 1D fixes verified: build, `ctest` (version, sway parser, sway IPC),
      nested headless sway workspace updates, IPC socket rediscovery with a
      local fake peer, `git diff --check`, and clean shutdown.
- [x] Step 1E: `NetworkService` opens the system bus once and reads
      NetworkManager `PrimaryConnection`, active connection `Type`/`Id`/
      `Devices`, active access point `Ssid` for Wi-Fi, and device `Interface`
      for Ethernet, with connection-Id fallbacks.
- [x] Step 1E: right-aligned, vertically centered `NetworkWidget` using
      `TextRenderer::measure`, `wifi`/`eth`/`wifi --` formats, `#d0d0d0`
      foreground, and `#6b3a3a` danger when disconnected; colors centralized in
      `src/ui/theme.h`.
- [x] Step 1E: a 3 s `timerfd` joins the multi-fd `PollSource` loop, with one
      startup refresh, redraw only on snapshot change, and clean fd shutdown.
- [x] Step 1E: missing NetworkManager, stopped service, missing properties,
      malformed replies, and an unavailable system bus degrade to `wifi --`
      without crashing.
- [x] Step 1E: `network_format` unit test covers Wi-Fi, Ethernet, disconnected,
      and empty SSID/interface fallbacks without requiring NetworkManager.
- [x] Step 1E fixes: connected Ethernet with no interface name formats as
      `eth --` instead of `wifi --`, and the format test covers it.
- [x] Step 1E fixes: SSID bytes are sanitized by stripping trailing NULs,
      validating UTF-8, and rejecting embedded control characters, falling back
      to the connection Id; unit tests cover valid UTF-8, trailing NUL, invalid
      UTF-8, empty SSID, embedded control, and all-NUL input.
- [x] Step 1E fixes: timer-fd `POLLERR`/`POLLHUP`/`POLLNVAL` disable refresh and
      mark the snapshot disconnected without a busy loop; a failed
      `sd_bus_set_method_call_timeout` is logged instead of ignored.
- [x] Step 1E verified: build, `ctest` (4 tests), `--version`/`--help`, nested
      headless sway showing `wifi Airtel_vish_0449` on the right, workspace
      labels on the left, and a danger-colored `wifi --` fallback with the
      system bus unavailable; SIGTERM exited 0 both times.
- [x] Step 1E caveat: NetworkManager property reads are synchronous with a
      50 ms method-call timeout. Up to six property calls per 3 s refresh give a
      cumulative worst case of roughly 300 ms on the Wayland thread; async or
      worker migration is required before adding more D-Bus services.
- [x] Step 1F: added `src/config/config.{h,cpp}` with `BarPosition`,
      `BarLayer`, `BarConfig`, `WidgetConfig`, `Config`, `ConfigResult`,
      `loadConfig`, `parseConfig`, `defaultConfig`, and `defaultConfigPath`;
      `bar/bar.h` now includes `config/config.h`.
- [x] Step 1F: strict TOML validation for bar geometry/colors/font/module
      lists, unknown keys, supported widget types, workspaces backend/format,
      network formats/interval, color syntax, widget references, and duplicate
      references, with source path plus line/column where available.
- [x] Step 1F: added the `Widget`/`WidgetContext` interface and `BarLayout`
      with left/center/right sections, configured spacing, left at 8px, right
      at width-8, centered center, and center skipped on overlap.
- [x] Step 1F: converted workspaces and network to widgets built from named
      module lists; network has configurable formats and an empty disconnected
      format draws nothing.
- [x] Step 1F: `main.cpp` accepts `-c`/`--config` and `--config=PATH`; the
      application uses configured geometry/colors/font and network interval,
      renders background-only before the layout exists, and destroys the layout
      before services.
- [x] Step 1F: split examples into runnable `examples/obar.toml` and target
      `examples/full.toml`, updated README/docs references, and added config
      tests plus network-format overload tests.
- [x] Step 1F verified: configure/build, `ctest` (5 tests), `--version`/
      `--help`, nested headless sway with the runnable config (workspaces left,
      network right, bottom 28px `#121212`, SIGTERM 0), top height-32
      `#203040` config, built-in defaults with an empty `XDG_CONFIG_HOME`, and
      exit-2 readable errors for missing/invalid explicit configs.
- [x] 1F fixes: the sway/compositor and network services are initialized and
      registered only when a referenced module uses them; shutdown stays
      unconditional and safe for uninitialized services.
- [x] 1F fixes: the network refresh interval is the minimum across all
      referenced network widgets, with the 3 s default retained.
- [x] 1F fixes: backgrounds with alpha < 255 clear the surface opaque region;
      alpha 255 keeps the full-surface opaque region.
- [x] 1F fixes: layout spacing is added only between non-zero-width widgets;
      left is hidden with a one-shot stderr warning when it would overlap right,
      while right still draws; center overlap is still skipped. No GL scissor.
- [x] 1F fixes: removed the unused `WidgetContext::text` member, updated
      `BarLayout` initializers, removed unused `<cstring>` from `main.cpp`, and
      added config tests for missing `[bar.main]`, wrong key type, empty font, a
      TOML parse-error location, and the default config path via a temporary
      `XDG_CONFIG_HOME`.
- [x] 1F fixes verified: build, `ctest` (5 tests), nested headless sway smoke
      with `examples/obar.toml` (SIGTERM 0), `git diff --check`, and clean
      status.
- [x] Step 1G: added Wayland seat/pointer handling for the bar surface only,
      including enter/leave/motion/button/axis/frame events, cursor theme
      loading through `libwayland-cursor`, and non-fatal degradation when
      `wl_shm` or the cursor theme is unavailable.
- [x] Step 1G: added shared bar-layout hit testing and `Widget` click/scroll
      hooks; workspace left click activates the clicked workspace, and vertical
      scroll focuses the previous/next workspace on the same output.
- [x] Step 1G: added workspace config keys `click = "activate"`,
      `scroll_up = "focus-prev"`, and `scroll_down = "focus-next"`; empty
      values disable a scroll direction and other values are rejected.
- [x] Step 1G: added pure command-building/adjacent-workspace helpers with
      tests, plus parser coverage for sway's array-shaped `RUN_COMMAND` reply.
- [x] Step 1G: added a serialized sway `RUN_COMMAND` queue with one reply
      outstanding, refresh-after-command, scroll coalescing, and queue clearing
      on disconnect.
- [x] Step 1G verified: build, `ctest` (6 tests), nested headless sway click
      smoke with a temporary wlr virtual pointer (`2` -> `1`), scroll smoke
      (`1` -> `2` down, `2` -> `1` up), empty-bar and network-area clicks with
      no crash, and SIGTERM exit 0.
- [x] Clock: added `clock_format` with Noctalia-derived MIT dynamic `strftime`,
      bare/`{:<strftime>}` field parsing, literal text and `{{`/`}}` escapes,
      and `formatShowsSeconds` second-precision detection; added unit tests.
- [x] Clock: added a realtime `timerfd` `ClockService` armed to the next
      minute/second boundary, registered only when a clock widget is referenced,
      with clean shutdown and no idle polling.
- [x] Clock: added `ClockWidget`, config `type = "clock"` (`format`,
      `format_alt`, `tooltip = false`), application/layout wiring, a runnable
      example block, and Noctalia attribution in `NOTICE`.
- [x] Clock verified: build, `ctest` (8 tests), and a 3-second live niri smoke
      run that exited 0 with no new errors.
- [x] System core: added `format_template` with `{key}`/`{key:spec}` fields,
      literal text, `{{`/`}}` escapes, missing-value `--`, allowed-key/spec
      validation, and a `formatFixed` helper.
- [x] System core: added `/proc/stat` CPU totals and clamped usage deltas with
      backwards-counter handling, `/proc/meminfo` parsing, simplified
      hwmon/thermal temperature selection, and `statvfs` disk stats.
- [x] System core: added a non-blocking `timerfd` `SystemMonitorService` with
      immediate sampling, clamped intervals, deduplicated disk paths, and no
      threads or application wiring.
- [x] System core: adapted Noctalia MIT parser/sensor logic and recorded the
      files and functions in `NOTICE`.
- [x] System core verified: build, `ctest` (10 tests, including
      `format_template` and `system_stats`), and `clang-format --dry-run
      --Werror` on the new/changed files.
- [x] System widgets: added `CpuWidget`, `TemperatureWidget`, `MemoryWidget`,
      and `DiskWidget`, config `type = "cpu" | "temperature" | "memory" |
      "disk"` with validated keys and defaults, shared-system-sampler
      application wiring at the minimum configured interval, disk-path/
      thermal-zone selection, and layout integration.
- [x] System widgets verified: build, `ctest` (10 tests, including expanded
      config and `formatPrecision` coverage), `clang-format --dry-run --Werror`,
      and a 3-second live niri smoke run of `examples/obar.toml` that exited 0
      with no new errors.
- [x] Waybar spacing/layout: added `[bar.main] edge_padding` and per-widget
      horizontal `padding`/`margin` with validated 0..64 ranges, defaulted
      workspaces to zero, refactored `BarLayout` section items to carry padding
      and right margin, and replaced the hardcoded 8px inset. Updated the
      example and docs.
- [x] Waybar spacing verified: build, `ctest` (12 tests, including defaults,
      custom values, workspaces 0/0, type/range errors, and edge padding),
      `clang-format --dry-run --Werror`, and a 3-second live niri smoke run that
      exited 0 with no overlap warning. A screenshot check showed workspaces
      flush at the surface left edge and the last right text 8px from the right
      edge.
- [x] Workspace stabilization: every visible workspace gets a stable slot of
      `text width + 2 * 6px` with zero gap and text at `slot_x + 6px`. Labels,
      total module width, and hit testing use the stable slots.
- [x] Workspace static highlight (2026-10-29): removed the 160 ms in-place
      expansion, easing, animation state, and widget animation hooks. The active
      background is drawn immediately at the full slot width x
      `line height + 6px`, centered, with no transition. Stable slots and text
      positions remain, and `highlightGeometry` is now static.
- [x] Frame timer removal: deleted the generic one-shot non-blocking CLOEXEC
      `FrameTimer` `PollSource`, its application wiring, and its CMake entry.
      Widgets no longer expose animation hooks, so idle has no frame wakeup.
- [x] CPU/temperature visual grouping: added per-edge
      `padding_left`/`padding_right` to `WidgetConfig` and `BarLayout::Item`,
      kept `padding` as a both-sides shorthand, removed the example separator
      dot, and set CPU 6/3 + margin 0 and temperature 3/6 + margin 2. Config
      tests cover defaults, shorthand, per-key overrides in reverse TOML order,
      workspaces 0/0/0, example grouping values, and range/type errors;
      `BarLayout` still depends on Wayland services and `TextRenderer`, so
      config coverage is the focused spacing test. Verified configure/build,
      `ctest` (13 tests), `clang-format`, `git diff --check`, and a 3-second
      live niri smoke run of `examples/obar.toml` that exited 0 without
      changing focus/windows.
- [x] CPU/temperature separator (superseded by the grouping item above): the
      runnable example used `format = "cpu {usage}% ·"` and docs noted that
      literal separators are just format text, not a new widget type.
- [x] Workspace static highlight verified (2026-10-29): build, `ctest`
      (13 tests, including stable slots, the 12px text gap, full-slot highlight
      width, padded height, centering, containment, and focus-independent
      slot/text positions), `clang-format` on the changed C++ files,
      `git diff --check`, and a 3-second `./build/obar -c examples/obar.toml`
      smoke that did not change focus/windows. Live workspace switching was not
      exercised because that would change the user's focus/windows.

Not done yet:

- [ ] Phase 1 remainder: `obar_core`/`obar_tests` targets, lint/format targets,
      sanitizer presets, logging, single-instance lock, CI, and build docs.
- [ ] Hot reload/inotify, per-widget colors/tokens beyond the current keys,
      vertical per-edge padding and margins, GL clipping/scissor, and a text
      layout cache/per-codepoint fallback chain are pending.
- [ ] The remaining modules (custom commands and the tray drawer/menus) are
      pending. Reduced tray v1 (icons and left click) is complete.
      Inbuilt module settings are a later request, not designed or implemented
      yet. Tooltips for the system, volume, battery, media, and tray widgets are
      also pending.
- [ ] Arbitrary workspace click/scroll command strings, network click/tooltips,
      bandwidth rates, VPN/cellular handling, the non-NetworkManager fallback,
      and the NetworkService async migration are pending.
- [ ] Multi-output bars and per-output workspace filtering are complete
      (2026-10-29). Fractional scaling (Phase 5.3) remains deferred, along with
      multi-surface pointer injection and niri live verification for hotplug.

## Working rules

1. One small change at a time. A step should be reviewable in one sitting.
2. Every step must compile and have a way to verify it. No "will test later".
3. Never mix a refactor with a feature. Land them as separate steps.
4. Update this file when a step is completed. Record what changed and what was
   measured. If a step is abandoned, say so instead of deleting the history.
5. Benchmark after every major step (end of each phase, plus any change to
   rendering, fonts, polling, or services). Record idle PSS, RSS, CPU, and
   startup time in the measurement log below.
6. Do not copy Tide Island source. It is GPL-3.0. Study ideas, then write the
   implementation clean-room. Review diffs for accidental copied code.
7. Noctalia is MIT. If code is reused, keep the copyright notice and add the
   attribution to `NOTICE`/`CREDITS` in Phase 6.
8. Stay inside the `REQUIREMENTS.md` non-goals. New scope goes to the parking
   lot, not into the current phase.
9. Prefer deleting code over adding a generic abstraction. There is no plugin
   system and no compatibility layer.
10. Keep diagnostics boring: one log format, module names in every message, no
    silent failures.

### Definition of done for each step

A step is done only when all of the following are true:

- [ ] It builds with the documented command in the Nix dev shell.
- [ ] Its tests, if any, pass; manual verification is written down if there are
      no tests.
- [ ] It does not regress an existing acceptance check.
- [ ] Memory/CPU impact is checked when the step touches a hot path or adds a
      service.
- [ ] `PROGRESS.md` is updated.

## Measurement gates

These gates turn NFR-1 and NFR-2 into pass/fail checks. The Waybar 0.15.0
baseline from `RESEARCH.md` is **79.8 MB RSS / 40.7 MB PSS** (USS 33.0 MB) on
sway with the full module set. That is the number to beat.

Measure on the reference machine, with the bar configured for the full module
set, after at least 5 minutes of idle time. Use `smem -P obar` for PSS and
`/proc/PID/status` or `ps` for RSS. Use `pidstat -p PID 60 5` or `/proc/PID/stat`
over 5 minutes for CPU. Report all numbers with the date, compositor, and config
used.

| Gate | When | Pass | Fail action |
| --- | --- | --- | --- |
| G1 Slice memory | End of Phase 2 | PSS <= 20 MB and RSS <= 35 MB for one output with background, text, and clock | Stop adding modules; profile fonts, textures, and renderer |
| G2 Slice idle CPU | End of Phase 2 | < 0.1% of one core over 5 idle minutes | Find the wakeup or redraw source before continuing |
| G3 Slice leaks | End of Phase 2 | 8-hour idle run: PSS growth < 1 MB after the 5-minute mark, fd count stable, no compositor errors | Fix before Phase 3 |
| G4 Full-set memory | End of Phase 4 | PSS < 30 MB and RSS < 50 MB idle with the full module set (NFR-1) | Trim caches, threads, and retained textures; revise target only with data |
| G5 Full-set idle CPU | End of Phase 4 | < 0.3% of one core idle (NFR-2) | Coalesce timers, remove polling, remove idle redraws |
| G6 Input latency | End of Phase 5 | Visible response within one frame at 60 Hz (<= 16.7 ms) | Profile event dispatch and redraw path |
| G7 Startup | End of Phase 5 | Visible bar within 200 ms on the reference machine (NFR-4) | Profile font loading and config parse |
| G8 Compatibility | End of Phase 5 | No GTK/Qt/QML/JS/web view linked or run at runtime (NFR-5) | Remove the dependency or stop the release |
| G9 License | End of Phase 6 | No Tide GPL code; Noctalia reuse attributed; all dependency licenses listed | Do not tag the release |

A failed gate is not a reason to change the target quietly. Either fix the
cause, or record the measured result and an explicit decision to revise NFR-1
or NFR-2 in `DECISIONS.md`.

### Measurement log

| Date | Build/commit | Compositor | Scenario | RSS | PSS | Idle CPU | Startup | Notes |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 2026-10-26 | Waybar 0.15.0 | sway | baseline, full set | 79.8 MB | 40.7 MB | not measured | not measured | USS 33.0 MB, from `RESEARCH.md` |
| 2026-10-26 | 1C text foundation | headless sway (pixman/llvmpipe) | static `1  2  3`, scale 1 | 143.5 MiB (146,948 kB) | 77.8 MiB (79,711 kB) | not measured | not measured | software rendering dominates; not a hardware-GPU baseline |
| 2026-10-26 | 1D sway workspaces | headless sway (pixman/llvmpipe) | live workspaces, scale 1 | 144.2 MiB (147,660 kB) | 78.6 MiB (80,527 kB) | not measured | not measured | software rendering dominates; not a hardware-GPU baseline |

Add a row per major step. Do not overwrite old rows.

## Phase 0: Research and design

Goal: decide what to build and write it down before writing code.

- [x] Read the live Waybar configuration and record the module set.
- [x] Measure the Waybar baseline (RSS/PSS/USS).
- [x] Study Tide Island's Wayland/EGL/text approach and license.
- [x] Study Noctalia's widget/service/event-loop approach and license.
- [x] Decide language and stack: C++23, Clang, CMake, GLES3, FreeType,
      HarfBuzz, Fontconfig, TOML.
- [x] Write `REQUIREMENTS.md` with FR-1 through FR-23, NFR-1 through NFR-8,
      non-goals, and acceptance criteria.
- [x] Write `RESEARCH.md` with reuse/avoid tables, dependency plan, risks, and
      low-memory techniques.
- [x] Write `README.md` project summary and documentation map.
- [x] Record license rules for Tide (GPL, ideas only) and Noctalia (MIT,
      attributed reuse).
- [x] Write `ARCHITECTURE.md`: process model, poll loop, renderer, text stack,
      widget lifecycle, service boundaries, file layout.
- [x] Write `DECISIONS.md`: accepted decisions and pending questions.
- [x] Write `MODULES.md`: Waybar-to-obar mapping, data sources, update
      intervals, click/scroll behavior, fallback states.
- [x] Write `examples/obar.toml`: runnable config for the current widgets, and
      `examples/full.toml`: target config mirroring the current Waybar setup
      (bottom bar, height 28, top layer, exclusive zone, three groups).
- [x] Review the design against the non-goals and remove accidental shell
      scope.
- [x] Write `CONTEXT.md`: single handoff/state file for the implementation
      session, including the immediate next step and working rules.

Exit criteria:

- Requirements, research, architecture, decisions, module mapping, and draft
  config exist and do not contradict each other.
- Every module in `REQUIREMENTS.md` section 2 has a data source and a planned
  update mechanism.
- Every dependency in the plan has a license note.
- The first vertical slice is defined precisely enough to start Phase 1.

## Phase 1: Project scaffolding and dev environment

Goal: a clean, reproducible build and test loop. The current host has **no
clang**, and `pkg-config` cannot currently find `wayland-client`, `egl`,
`glesv2`, `harfbuzz`, or `freetype2`. GCC, Go, CMake, and Ninja are present.
The Nix dev shell is what fixes this; do not build the project against an
unknown global environment.

### 1.1 Nix flake and dev shell

- [x] Add `flake.nix` and `flake.lock` with a dev shell containing Clang,
      CMake, Ninja, pkg-config, wayland, wayland-protocols, EGL/GLES headers,
      FreeType, HarfBuzz, Fontconfig, libsystemd (or elogind), libpulse, toml++,
      yyjson, Catch2, clang-tools, and a formatter.
- [ ] Add `nix develop` instructions to the README or a short `docs/BUILD.md`.
- [x] Verify inside the shell: `clang --version`, `cmake --version`,
      `pkg-config --exists wayland-client egl glesv2 harfbuzz freetype2`.
- [ ] Verify the build fails clearly outside the shell instead of silently
      using the wrong toolchain.
- [x] Pin the flake inputs and record the Nix revision used for measurements.
      (`nixos-unstable` at `3ec636362e1816bc2f0888fa0fa2c69f1bc9e504`; see
      `CONTEXT.md` for why `nixos-26.11` was not usable.)

Verification: `nix develop -c sh -c 'clang --version && pkg-config --modversion wayland-client'` succeeds.

### 1.2 CMake skeleton

- [x] `CMakeLists.txt` with C++23, Clang, `-Wall -Wextra -Wpedantic` (1A does
      not use `-Werror`; CI enforcement is still pending).
- [ ] Separate targets: `obar` binary, `obar_core` library for testable code,
      `obar_tests` test binary.
- [x] Add `CMakePresets.json` for debug and release builds (sanitizer preset
      pending).
- [x] Add a minimal `main.cpp` that parses `--version` (and prints a startup
      line) and exits.
- [x] Add dependency discovery via `pkg-config`/`find_package` with clear
      failure messages.

Verification: configure and build all presets from a clean build directory.

### 1.3 Formatting, static analysis, and warnings

- [x] Add `.clang-format` (format/lint target still pending).
- [x] Add `.clang-tidy` with a small, useful check set; do not enable checks the
      project does not intend to follow.
- [ ] Add a `lint` target that runs formatting check and clang-tidy.
- [x] Confirm the skeleton is warning-clean under `-Wall -Wextra -Wpedantic`.

Verification: `cmake --build build --target lint` passes on an untouched tree.

### 1.4 Sanitizers and test harness

- [ ] Add ASan/UBSan builds (`debug-asan` preset).
- [ ] Add a minimal assertion-based test harness or Catch2; prefer the smallest
      thing that gives clear failures.
- [x] Add `ctest` registration and one passing smoke test.
- [ ] Add a leak-check run using ASan's leak detector on the test binary.
- [ ] Document how to run tests and sanitizers in `docs/BUILD.md`.

Verification: `ctest --test-dir build-debug --output-on-failure` passes;
sanitizer build runs the same tests without reports.

### 1.5 Logging and diagnostics

- [ ] Add a tiny logging layer with levels (error, warn, info, debug), a module
      tag, and timestamps.
- [ ] Write logs to stderr by default; support a debug flag or `OBAR_LOG`.
- [ ] Ensure errors include the module name and the failed operation.
- [ ] Avoid logging in per-frame paths unless debug is enabled.

Verification: a deliberate test failure produces one actionable error line, and
the normal run is quiet.

### 1.6 Single-instance lock

- [ ] Acquire an exclusive lock (flock on a runtime-dir lock file, or a lock
      socket) before creating Wayland objects.
- [ ] Exit cleanly with a clear message when another instance is running.
- [ ] Release the lock on normal exit and on signals; stale files are harmless.
- [ ] Add a test or scripted check that a second launch is rejected.

Verification: start one instance, start a second, confirm the second exits
non-zero with a clear message and the first keeps running.

### 1.7 CI and local check

- [ ] Add a CI job that runs the Nix dev shell, build, tests, format check, and
      sanitizer tests.
- [ ] Cache the Nix store where the CI provider supports it.
- [ ] Add a `justfile`/`Makefile` or scripts for `build`, `test`, `lint`,
      `bench`, and `run` so the commands are short and consistent.
- [ ] Record the exact commands in the README/docs.

Verification: CI is green from a fresh checkout.

Exit criteria:

- A new contributor can run one command to enter the dev shell and one command
  to build and test.
- The test harness runs under ASan/UBSan.
- The binary opens and exits cleanly with `--help`/`--version`.
- The second-instance check works.
- No build depends on the host's missing Clang or system pkg-config paths.

## Phase 2: Vertical slice

Goal: prove the hardest parts early, measure them, and only then add modules.
The slice is: one layer-shell surface, an EGL/GLES renderer that clears a
background, FreeType/HarfBuzz text, and a static clock. No config system, no
compositor IPC, no modules yet.

### 2.1 Wayland surface

- [x] Connect to the Wayland display and handle registry globals.
- [x] Bind `wl_compositor` and `zwlr_layer_shell_v1`. (`wl_shm` is unused with
      EGL; `wl_output`, `wp_fractional_scale_v1`, `wp_viewporter`, and
      `xdg_wm_base` are deferred with their features.)
- [x] Create one bottom layer surface for the focused output with hard-coded
      height 28, exclusive zone 28, and left/right/bottom anchors.
- [x] Handle configure events and surface destruction.
- [ ] Handle output scale (deferred to Phase 5.3).
- [x] Add a clean teardown path.

Verification: `WAYLAND_DEBUG=1` shows a valid layer surface on sway and niri;
the surface appears in the right place.

### 2.2 EGL and GLES renderer

- [x] Create an EGL display/context from the Wayland display and an
      EGLSurface from the `wl_egl_window` on first configure.
- [x] Choose GLES 3 and log the EGL/GL version and renderer.
- [ ] Add a minimal rect shader/pipeline (the textured-quad shader is done).
- [x] Add a minimal shader-program helper and textured-quad shader with
      top-left pixel-to-NDC mapping.
- [x] Clear to the configured background color and present one solid-color bar
      surface.
- [x] Render only on configure; no swapchain loop.
- [ ] Handle buffer scale and fractional-scale viewport setup (deferred to
      Phase 5.3).

Verification: background color matches the draft config; no GL errors;
sway/niri both present the surface.

### 2.3 Text with FreeType/HarfBuzz

- [x] Load a font through Fontconfig by family and size (Inter 11px expected).
- [x] Shape a string with HarfBuzz and rasterize glyphs with FreeType.
- [x] Build a glyph atlas keyed by glyph id and pixel size (face/scale keying is
      deferred with fractional scaling).
- [ ] Measure and lay out text once; cache the result. (Deferred: shaping runs
      at draw time; there is no text layout cache yet.)
- [x] Render cached text as textured quads.
- [x] Handle missing glyphs without crashing; unsupported bitmap formats are
      skipped and cached so they are logged once.

Verification: the static `1  2  3` sample renders crisply at scale 1; fractional
scale remains deferred to Phase 5.3. Glyph cache is stable on repeated redraws.

### 2.4 Static clock

- [ ] Render a static `HH:MM` clock in the center group with hard-coded
      position and color.
- [ ] Draw left/right placeholder rects to exercise the three-group layout.
- [ ] Keep the clock value fixed for this phase; no timer yet.

Verification: the bar shows a stable clock and placeholder groups on both
compositors.

### 2.5 Measure and record

- [ ] Run for 5 minutes idle; record RSS, PSS, idle CPU, and startup time.
- [ ] Run an 8-hour idle soak; record PSS growth and fd count.
- [ ] Check for Wayland/EGL/GL errors and leaked threads.
- [ ] Fill in the measurement log and compare against G1, G2, and G3.

Exit criteria:

- The bar shows on sway and niri.
- Background, text, and clock render at scale 1 and at a fractional scale.
- No leaks in the 8-hour soak (G3).
- Idle CPU near zero and below the G2 threshold.
- Memory passes G1, or the failure is recorded and the next step is adjusted
  before adding features.

## Phase 3: Config, event loop, and hot reload

Goal: replace hard-coded behavior with one readable TOML file, a blocking poll
loop, and clean reload/shutdown.

### 3.1 TOML parser and schema

- [x] Add `toml++` and parse `examples/obar.toml`. (1F; the runnable example
      uses only the accepted widgets, now including the system widgets.)
- [x] Define the C++ config structs for bar, modules, and style. (1F; groups
      and actions are not part of the current subset.)
- [x] Validate required fields, unknown module types, invalid enum values, and
      bad intervals; report file/line where possible. (1F)
- [x] Apply defaults for omitted optional fields. (1F; colors and widget
      defaults apply, built-in defaults handle a missing default config file.)
- [x] Add unit tests with valid, minimal, and invalid fixtures. (1F)
- [x] Never run custom commands or contact services during parse validation.
      (1F)

Verification: unit tests cover each validation error; a bad config produces a
single actionable error and does not crash.

### 3.2 Poll loop

- [ ] Add a poll loop over the Wayland fd, `timerfd`, `inotify`, `signalfd`,
      and sd-bus fds.
- [ ] Dispatch Wayland events and flush the display at the right points.
- [ ] Coalesce timer deadlines so one wakeup serves multiple modules.
- [ ] Register only configured modules; do not poll unused data sources.
- [ ] Add a max-wait guard only as a safety net; normal idle must block.
- [ ] Add a debug counter for wakeups per minute.

Verification: idle with no modules due produces zero wakeups or only the
expected timer wakeups; strace shows the process blocked in `poll`.

### 3.3 Timers and redraw-on-damage

- [ ] Implement per-module next-deadline scheduling with a shared timerfd.
- [ ] Mark regions/widgets dirty; redraw only dirty content where practical.
- [ ] Redraw immediately on state change, input, and due timers only.
- [ ] Do not redraw when the computed text and style are unchanged.
- [ ] Add tests for deadline coalescing and dirty propagation.

Verification: a clock ticking once per minute causes one wakeup and one redraw
per minute, not a continuous loop.

### 3.4 Hot reload

- [ ] Watch the config file and its directory with `inotify`.
- [ ] On change, debounce, re-parse, validate, and swap.
- [ ] Keep the old config if the new one is invalid; log the reason.
- [ ] Recreate only what changed; preserve the surface and process.
- [ ] Re-subscribe services and timers based on the new config.
- [ ] Add a manual reload signal as a fallback.

Verification: editing the clock format updates the bar without restarting;
writing an invalid file keeps the last good config and logs the error.

### 3.5 Signals and shutdown

- [ ] Handle `SIGINT`/`SIGTERM` with `signalfd`.
- [ ] Destroy surfaces, EGL resources, caches, and services in a defined order.
- [ ] Flush the Wayland connection and release the single-instance lock.
- [ ] Exit with zero on normal termination and non-zero on fatal errors.
- [ ] Add a test for clean shutdown during an active redraw.

Verification: repeated start/stop cycles do not leave sockets, lock files, or
zombie services behind.

Exit criteria:

- TOML loads, validates, and applies; invalid config never crashes the bar.
- The process blocks idle and has no busy loop (FR-20, FR-21).
- Timer wakeups are coalesced.
- Hot reload works without a restart (FR-4).
- Shutdown is clean and repeatable.

## Phase 4: Modules in dependency order

Goal: add the required module set in an order where each module can be tested
on its own. Keep the system sampler shared. Keep compositor details inside
their backends.

### 4.1 System monitor: CPU, memory, temperature, disk

- [x] One shared sampler with a configurable interval (no history ring yet).
- [x] CPU from `/proc/stat`; handle the first sample and counter wraparound.
- [x] Memory from `/proc/meminfo`; present used/total consistently with Waybar.
- [x] Temperature from hwmon/sysfs; configurable sensor and critical threshold.
- [x] Disk from `statvfs`; configurable path and interval.
- [x] Warning/critical states map to the configured danger color for CPU and
      temperature.
- [ ] Tooltips with percent, used/total, and sensor/path details.
- [x] Unit tests for parsers using fixture data.

Verification: values are plausible on the reference machine; an unreadable
sensor degrades to a disabled state, not a crash.

### 4.2 Workspaces: sway IPC, then niri event stream

- [x] Backend interface: snapshot, subscribe, focus, scroll.
- [x] Sway backend over the i3/sway IPC socket: workspaces, active, urgent,
      output, and leaf window counts, with poll-driven non-blocking command IPC
      and socket rediscovery on reconnect.
- [x] Niri backend over the event stream: workspaces, active workspace, focus
      and scroll commands. Uses two persistent sockets, cached snapshots, and
      bounded reconnect backoff.
- [x] Render active/occupied/empty/urgent states.
- [x] Click to focus, scroll to move focus.
- [x] Handle compositor restart and missing socket gracefully. (Missing
      `NIRI_SOCKET`/`SWAYSOCK` disables workspaces; IPC disconnects retry with
      bounded backoff. A full compositor restart also drops Wayland, so the bar
      exits by design.)

Verification: 1D verified live workspace/window updates and missing-socket
behavior on nested headless sway. 1E/1G verified sway click and scroll. The
niri socket backend was smoke-run against live niri for 3 seconds with exit 0;
live niri click/scroll was intentionally not exercised to avoid changing the
user's focus or windows.

### 4.3 Custom command

- [ ] `exec` on a configured interval, with a timeout and no blocking of the
      event loop.
- [ ] Parse plain text and the Waybar-compatible subset `{text}`, `{tooltip}`,
      `{class}`.
- [ ] Support optional JSON output with `text`, `tooltip`, and `class`.
- [ ] Show a disabled/failed state on non-zero exit or invalid JSON.
- [ ] Signal-triggered refresh if cheap to support; otherwise document a
      follow-up.
- [ ] Never run on every frame.

Verification: the screen-recording indicator and last-updated scripts work from
the draft config; a hanging script is killed by the timeout.

### 4.4 Clock polish

- [ ] Configurable primary and alternate formats.
- [ ] No seconds unless requested; use the shared timer.
- [ ] Click action (for example, toggle alternate format or open a calendar).
- [ ] Locale-aware time formatting without pulling in a heavy locale library.
- [ ] Unit tests for format tokens and the no-seconds default.

Verification: format changes take effect on reload; the clock ticks only when
needed.

### 4.5 Volume

- [x] libpulse client for the default sink: volume, mute, and server state.
- [x] Subscribe to sink/server changes, with a 500 ms non-blocking mainloop
      pump as the poll-interface fallback.
- [x] Scroll changes the configured step; left/right click actions are pending.
- [x] Disabled `--` state and one-time log when PulseAudio/PipeWire is
      unavailable.
- [x] Reconnect after context failure with a 5-second retry.
- [x] Pure format helper and config validation for `{volume}`/`{muted}`.

Verification: build and `ctest` pass (11 tests); `examples/obar.toml` includes
volume and parses; a 3-second live niri smoke run exited 0 without new errors.
External volume changes and scroll adjustment should still be checked manually
during interaction testing.

### 4.6 Battery

- [x] UPower display device over asynchronous sd-bus: percentage, state, and
      power rate, with `PropertiesChanged` refresh and a fallback timerfd.
- [x] Warning/critical thresholds and charging/critical/warning colors.
- [ ] Click action.
- [x] Handle no battery or missing UPower with `--` tokens and one log entry.
- [ ] Multiple batteries and charge limits; v1 uses the UPower display-device
      aggregate.
- [x] Recover on bus failure and retry periodically after UPower restarts.

Verification: build and `ctest` pass (12 tests, including battery format and
config coverage); clang-format is clean; a 3-second live niri smoke run of
`examples/obar.toml` exited 0. A temporary debug snapshot confirmed
available/present, 97% capacity, fully-charged state, and 0 W power. Unplug/plug
transitions and a live UPower restart were not exercised.

### 4.7 Network

- [x] NetworkManager over sd-bus for primary connection and Wi-Fi SSID.
      Ethernet interface and connection-Id fallbacks are included; formats are
      config-driven as of 1F.
- [ ] `/proc/net/dev` for throughput, sampled on the configured interval.
- [x] Disconnected state with clear text (`wifi --`, connected Ethernet without
      an interface `eth --`) and the danger/foreground colors as appropriate.
- [ ] Click action.
- [x] Fallback behavior when NetworkManager is absent (show `wifi --` and log
      once; no alternate backend yet).
- [x] Arbitrary SSID bytes are stripped of trailing NULs, UTF-8 validated, and
      rejected on embedded control characters, falling back to the connection
      Id.

Verification (1E): live host Wi-Fi showed `wifi Airtel_vish_0449`; an
unavailable system bus showed `wifi --` in danger color. Rates are still
pending, so they are not computed at all yet. Property reads are synchronous
with a 50 ms timeout until async sd-bus lands; up to six calls per 3 s refresh
give a cumulative worst case of roughly 300 ms on the Wayland thread.

### 4.8 MPRIS

- [x] sd-bus MPRIS client; pick the playing player deterministically, then
      paused, then the first player with usable metadata.
- [x] Metadata: artist, title, album, player identity, playback status, and
      length parsing.
- [x] Paused state styling at 0.4 opacity and player disappearance clearing the
      widget.
- [x] Asynchronous discovery plus `PropertiesChanged`/`NameOwnerChanged`
      updates and a 5-second fallback timer; the Wayland thread never waits on a
      D-Bus reply.
- [ ] Click play/pause, middle previous, right next (deferred).
- [ ] Artwork is out of scope for v1; no textures are retained.

Verification: pure `media_format` tests cover selection, formatting, missing
metadata, status selection, and ASCII/UTF-8/invalid-byte truncation. A private
D-Bus mock verified discovery, metadata parsing, identity refresh, live
pause/title changes, and clean shutdown. A nested headless sway run rendered
playing text at full foreground and paused text at 40% opacity and exited 0.
Click controls remain deferred.

### 4.9 Tray icons

- [x] StatusNotifierWatcher registration and item discovery over sd-bus.
- [x] Render icons from ARGB32 pixmaps first.
- [x] Resolve `IconName` through the item `IconThemePath` first, then XDG icon
      roots, preferring hicolor PNG sizes nearest to `icon_size`; decode PNG
      with libpng and keep IconPixmap precedence.
- [x] Accept direct item-theme PNGs and common hicolor/size/context layouts,
      validating absolute traversal-free paths and bounding the search.
- [x] Hide `Status = Passive` items in the snapshot and in the item-property
      commit path; keep Active, NeedsAttention, and empty/unknown status.
- [x] Unresolved IconName or SVG-only items show a visible neutral placeholder,
      and a failed property reply keeps a registered item's placeholder slot.
- [x] Cache icons by item key, revision, and icon size; prune stale entries.
- [x] Left-click activate; right-click menu deferred to Phase 5.
- [x] Handle item add/remove and icon changes.
- [x] Keep icon textures only for visible items; release on removal.

Verification: `ctest` (18/18) covers Passive filtering, empty/unknown status
retention, ARGB parsing, pixmap selection, RGBA aspect-fit scaling, XDG root
ordering/deduplication, hicolor size preference across roots, fallback-theme
behavior, PNG decoding, IconThemePath precedence, direct PNG and extensionless
paths, hicolor/plain theme layouts, path traversal rejection, standard XDG
fallback, and cache invalidation on revision, size, and theme-path change plus
retain pruning. Temporary live debug logging showed one Active Steam item
(`Id` `steam`, IconName `steam_tray_mono`, IconThemePath
`/home/vyrx/.local/share/Steam/public`, no IconPixmap) in a three-item visible
snapshot, resolving to
`/home/vyrx/.local/share/Steam/public/steam_tray_mono.png`; blueman still
resolved from `/run/current-system/sw/share/icons/hicolor/16x16/status/
blueman-tray.png`. KDE Connect reported `Active` on the live bus during the
final check rather than `Passive`, so it correctly occupied a slot; the Passive
filter remains covered by unit tests. The debug logging was removed before
commit.

Reduced v1: the drawer/chevron, right-click DBusMenu menus, SVG decoding,
symbolic recoloring, hover, and tooltips are deferred and documented in
`MODULES.md`.

### 4.10 Tray drawer

- [ ] Drawer group with a chevron, matching the Waybar `group/tray-drawer`
      behavior.
- [ ] Pinned and passive item handling.
- [ ] Expand/collapse without reconnecting to the watcher.
- [ ] Persist expanded state only if it is a documented config option.
- [ ] Measure memory with the drawer open and closed.

Verification: the drawer matches the current daily workflow; collapsing it
releases or hides textures without leaking.

Exit criteria:

- Every module in `REQUIREMENTS.md` section 2 renders with configured values.
- Each module degrades visibly when its data source is missing (FR-22).
- Logs identify the failing module (FR-23).
- G4 and G5 pass, or the deviation is recorded and accepted explicitly.
- Every module is tested on both sway and niri where applicable.

## Phase 5: Interactions and polish

Goal: make the bar feel finished without expanding scope.

### 5.1 Clicks and scroll actions

- [ ] Pointer hit-testing per widget, including overlapping groups.
- [ ] Map button and scroll events to configured commands.
- [ ] Prevent action storms from rapid scroll; coalesce if needed.
- [ ] Ensure actions never block the poll loop.
- [ ] Test with left, middle, right, and horizontal/vertical scroll.

Verification: every configured action fires exactly once per event on both
compositors.

### 5.2 Tooltips

- [ ] Create tooltip surfaces on demand; destroy them when hidden.
- [ ] Support plain and formatted values, including bandwidth rates.
- [ ] Position relative to the widget and keep them on-screen.
- [ ] Do not allocate a tooltip surface per module up front.
- [ ] Test scale and multi-monitor placement.

Verification: tooltips appear and disappear cleanly; no tooltip surface or
texture remains after hiding.

### 5.3 Fractional scaling

- [ ] Use `wp_fractional_scale_v1` and `wp_viewporter` end to end.
- [ ] Scale fonts, caches, padding, and icons by the effective scale.
- [ ] Re-layout and clear cached layouts on scale change.
- [ ] Test at 1.0, 1.25, 1.5, and 2.0.
- [ ] Confirm no blurry text or clipped content.

Verification: text is sharp and layout is correct at each tested scale (FR-3).

### 5.4 Multi-monitor and hotplug

- [x] One surface per output, with a `nullptr` output fallback when no
      `wl_output` exists.
- [x] Handle output added/removed, including unplugging the last output while
      keeping the process alive for a later hotplug. Layer configure events
      drive size changes.
- [x] Set exclusive zone and anchors for every output surface.
- [x] Keep services, timers, and workspace data shared; only per-surface
      rendering and layout are duplicated.
- [ ] Test a live resolution/mode change (hotplug add and unplug are verified).

Verification: no overlap, clipping, or duplicate timers; removing an output
destroys only its surface (FR-1, FR-3).

### 5.5 Warning and critical states

- [ ] Consistent style classes across CPU, memory, temperature, battery, and
      disk.
- [ ] Thresholds configurable per module; sane defaults.
- [ ] Urgent workspace styling.
- [ ] Test the boundary values, not just the middle.

Verification: each module can be forced into warning and critical states and
the visual result matches the theme.

### 5.6 Style and theme

- [ ] Define the dark palette from the requirements (`#121212` background,
      `#d0d0d0` foreground) with named colors.
- [ ] Module padding, group spacing, border radius, and font settings.
- [ ] Warning/critical/disabled colors.
- [ ] No CSS parser; keep the style schema small and documented.
- [ ] Test readability at 11px and at fractional scale.

Verification: the bar visually matches the current setup closely enough to use
daily; no style value requires a restart-only path.

### 5.7 Tray menus and DBusMenu

- [ ] Create a menu surface only when a tray item requests it.
- [ ] Fetch and render DBusMenu items, including submenus (Phase 5 scope).
- [ ] Keyboard/pointer navigation and dismissal on outside click or Escape.
- [ ] Until this phase lands, ship icons + left-click activate (reduced tray v1)
      and document the missing drawer and right-click menus in README and
      `MODULES.md` as known v1 limitations.
- [ ] Test with at least one real tray application with a menu.

Verification: menus work for a real app, including at least one submenu; the
pre-Phase-5 limitation was explicit in the release docs.

Exit criteria:

- All Phase 5 checks pass on sway and niri.
- G6, G7, and G8 pass.
- No new dependency outside the approved plan without a recorded decision.
- The bar can be used daily without falling back to Waybar.

## Phase 6: Packaging and release

Goal: make the project installable and publishable without surprises.

- [ ] Add a Nix package (flake `packages.obar` and an overlay or module snippet).
- [ ] Add install and uninstall documentation, including the runtime
      dependencies and supported compositors.
- [x] Finalize `examples/obar.toml` as the runnable documented default with
      comments, and keep the target module set in `examples/full.toml`. (1F)
- [ ] Add migration notes from Waybar: module mapping, options that do not
      exist, and click-action differences.
- [ ] Add screenshots of the bar on sway and niri, at scale 1 and fractional.
- [ ] Add `NOTICE`/`CREDITS` with Noctalia MIT attribution if any code was
      reused, and a full third-party license list.
- [ ] Write the memory/CPU report with the final measurements and the Waybar
      baseline comparison.
- [ ] Run the acceptance criteria in `REQUIREMENTS.md` section 6 one by one and
      record the result.
- [ ] Tag the release and write release notes with known limitations.
- [ ] Do a final GPL/Tide review of the diff and history.

Exit criteria:

- A fresh NixOS user can install and start the bar from the documented steps.
- Acceptance criteria 1-9 are met or explicitly documented as limitations.
- G9 passes.
- The release notes are honest about what is missing.

## Next action

**Tray `IconThemePath` resolution is complete.** The item-provided theme path
is parsed, validated, resolved before XDG roots, cached with revision/size
invalidation, and covered by GL-free tests for direct paths, theme layouts,
precedence, standard fallback, and cache invalidation. A failed item `GetAll`
no longer drops a still-registered item's placeholder slot.

**1F and its fixes, 1G pointer input and workspace click/scroll, niri
workspaces, the clock, the CPU/temperature/memory/disk system widgets, the
volume widget, the battery widget, the media/MPRIS widget, reduced tray v1
(icons + left click), the tray Passive/IconName regression fix, the Waybar
spacing/layout fix, the CPU/temperature grouping correction, the memory GiB
conversion, and the global Waybar Semibold weight are complete. The next module
step is custom commands, then the tray drawer/chevron and DBusMenu/right-click
menus; per-widget font weights, hot reload, volume/battery/media click actions,
and tooltips remain pending.**
Steps 1A, 1B (including the hardening fixes), 1C, 1D (including the IPC fixes),
1E (including the network hardening fixes), 1F (TOML config plus bar layout
plus the 1F fixes), 1G (pointer input plus workspace click/scroll), niri
workspaces, the clock, the system core, the system widgets, the volume widget,
the battery widget, the media/MPRIS widget, reduced tray v1, the tray
Passive/IconName regression fix, the spacing/layout fix, the workspace
stabilization and animation removal, and the CPU/temperature grouping
correction are complete.

Niri workspaces verified: configure/build, `ctest` (7 tests), and a 3-second
live niri smoke run that exited 0. Focus/window-changing niri actions were not
exercised to avoid disturbing the active session.

Clock verified: configure/build, `ctest` (8 tests), and a 3-second live niri
smoke run with `examples/obar.toml` that exited 0 with no new errors. Format-alt
click toggling, tooltips, seconds by default, timezone database, i18n, and the
inbuilt settings UI were not implemented.

System widgets verified: configure/build, `ctest` (10 tests, including the new
`format_template` and `system_stats` targets plus expanded config and
`formatPrecision` coverage), `clang-format --dry-run --Werror` on the changed
files, and a 3-second live niri smoke run of `examples/obar.toml` that exited 0
with no new errors. The widgets show `--` when their data source is missing;
tooltips and click actions are not implemented.

1G verified: configure/build, `ctest` (6 tests), nested headless sway with a
temporary wlr virtual pointer because `WLR_LIBINPUT_NO_DEVICES=1` leaves the
seat without pointer capability. A left click on the first workspace changed
focus from `2` to `1`; vertical scroll down changed `1` to `2` and scroll up
changed `2` back to `1`; clicks on empty bar space and the network area did not
crash; SIGTERM exited 0. Steps 1A-1F verified build, tests, help/version,
nested headless sway rendering, and clean shutdown in their own steps.

Spacing verified: configure/build, `ctest` (12 tests), and
`clang-format --dry-run --Werror` passed. A 3-second live niri smoke run of
`examples/obar.toml` exited 0 with no overlap warning; a screenshot check showed
workspaces flush at the left surface edge and the last right module's text 8px
from the right edge. No separate layout unit test was added because `BarLayout`
still depends on Wayland services and `TextRenderer`; the config tests cover
the new keys and defaults.

CPU/temperature grouping verified: configure/build, `ctest` (13 tests,
including defaults, the `padding` shorthand, per-key overrides in reverse TOML
order, workspaces 0/0/0, example grouping values, and range/type errors for
`padding_left`/`padding_right`), `clang-format` on the changed C++ files,
`git diff --check`, and a 3-second live niri smoke run of `examples/obar.toml`
that exited 0 with no new errors and no focus/window changes. No screenshot
pixel measurement was taken, so the exact 6px gap is verified by the config and
layout math plus the smoke run, not by a live visual capture.

Workspace static highlight verified (2026-10-29): configure/build, `ctest`
(13 tests, including full-slot highlight geometry, the padded height, a fixed
center, containment, and unchanged slot/text positions), `clang-format` on the
changed C++ files, `git diff --check`, and a 3-second
`./build/obar -c examples/obar.toml` smoke that did not change focus/windows.
Live workspace switching was not exercised because the user's session was left
untouched; the static geometry is covered by unit tests. The earlier 160 ms
expansion was removed at the user's request.

Font weight verified (2026-10-29): configure/build, `ctest` (14/14, including
the new GL-free `font_weight` mapping target and config coverage for default
600, explicit 600/400, range errors, and a string type error),
`clang-format --dry-run --Werror` on the changed C++ files, `git diff --check`,
and a 3-second `./build/obar -c examples/obar.toml` smoke that stayed alive
until the timeout (124). Stderr reported
`obar: text font resolved: Inter (SemiBold) at 11px; requested weight 600,
fontconfig weight 180`. Font size remains 11px. Because the setting is global,
workspaces are also semibold; per-widget weights are deferred.

Arbitrary workspace command strings, network click/tooltips/bandwidth/fallbacks,
hot reload, the remaining modules, the tray drawer/menus, multi-output,
fractional scaling, GL clipping/scissor, vertical per-edge padding and margins,
and the settings UI remain deferred. Inbuilt module settings are a later request
and are not designed yet. No later step has started yet.

## Blocked / open questions

These are pending in `docs/DECISIONS.md` (now present). Keep them visible until
they are decided; do not silently pick one in code.

- [ ] **P-006** Project name: `obar` or a longer name? Blocks packaging names,
      binary name, and config path.
- [ ] **P-004** Remaining config details: the `[bar.main]`, `[colors]`, and
      `[widget.<name>]` shape with snake_case keys is frozen in D-002 and
      `ARCHITECTURE.md` section 9. Optional bar geometry keys, per-widget format
      tokens, color value syntax, state-token vocabulary, and validation
      messages are still open.
- [ ] **P-002** Tooltips in v1 or deferred until after the module set works?
      Blocks Phase 5.2 scheduling.
- [ ] **P-003** Is the NFR-1 target (PSS < 30 MB, RSS < 50 MB) realistic with
      FreeType/HarfBuzz and GLES? The Phase 2 slice answers this; record the
      result.
- [ ] **P-007** Custom command compatibility: only `text`, `tooltip`, and
      `class`, or the broader Waybar JSON shape? Blocks Phase 4.3 and
      migration docs.
- [ ] **P-005/P-008/P-009** Renderer fallback to sokol, SVG tray icons, and the
      network backend fallback remain provisional; do not change the default
      stack without a recorded decision.
- [ ] Environment: the current host has no Clang, and pkg-config cannot find
      `wayland-client`, `egl`, `glesv2`, `harfbuzz`, or `freetype2`. Expected
      to be resolved by Phase 1.1; if not, the dev shell is incomplete.
- [x] Missing documents: `ARCHITECTURE.md`, `DECISIONS.md`, `MODULES.md`, and
      `examples/obar.toml` now exist and are reflected in Phase 0 above.

## Parking lot

Tempting, explicitly out of scope. Revisit only after a release and a deliberate
requirements change.

- Application launcher, control center, or overview.
- Notification daemon or notification center.
- Lock screen, wallpaper daemon, dock, OSDs.
- Calendar, weather, clipboard history, desktop widgets.
- Plugin API, Lua/Luau runtime, plugin marketplace.
- Extra compositors: Hyprland, KDE, dwl, labwc.
- GUI settings application or a web-based config editor.
- Full CSS parser or Waybar JSON/CSS compatibility.
- Generic theme marketplace or dynamic theme service.
- Running arbitrary user code every frame.
- Full shell state, settings overrides, and per-widget process isolation.

## Changelog of this file

- 2026-10-29: Completed generic tray `IconThemePath` resolution. Added
  `TrayItem::icon_theme_path`, parsed the SNI `IconThemePath` `s` property from
  `GetAll`, and included it in `trayItemContentEqual` so revisions invalidate
  cached icons. Icon precedence is now usable IconPixmap, then the item theme
  path, then XDG roots. The item path accepts direct `<path>/<icon>.png` and
  `<path>/<icon>` files plus common hicolor and plain size/context layouts;
  paths must be absolute, bounded, NUL/backslash-free, and traversal-free, and
  the size/context search is fixed. A failed item `GetAll` no longer erases a
  still-registered item's slot; it keeps the last content or registration
  placeholder until the watcher unregisters it. Added GL-free tests for
  precedence, direct PNG and extensionless paths, theme layouts, standard XDG
  fallback, path rejection, and cache invalidation on theme-path revision.
  Verified configure/build, `ctest` 18/18, clang-format
  `--dry-run --Werror`, `git diff --check`, and live temporary debug logging
  showing three visible snapshot items with Steam resolving to
  `/home/vyrx/.local/share/Steam/public/steam_tray_mono.png`; the logging was
  removed. KDE Connect reported Active during the final live check, so it stayed
  visible; Passive filtering remains unit-tested. No app or icon name is
  hardcoded. No push.

- 2026-10-29: Fixed tray Passive/IconName regressions. Added the pure
  `isTrayItemVisible` filter (exact `Passive` only; Active, NeedsAttention, and
  empty/unknown stay visible) and applied it in `publishItems`, including the
  item-property commit path, so Passive transitions update the snapshot and
  widget width. Added `tray_icon_theme` with XDG root discovery, hicolor PNG
  size preference (16/22/24/32/48/64/128), other-theme fallback, libpng decode
  to straight RGBA, and a cache keyed by item key/revision/icon size with
  `retain` pruning and negative-result caching. IconPixmap still wins over
  IconName. `TrayWidget` now delegates icon preparation to the helper and draws
  a neutral gray alpha-190 placeholder when nothing resolves. Added `libpng` to
  the flake and CMake, plus GL-free tests for Passive filtering, root ordering,
  size/theme preference, PNG decode, IconPixmap precedence, and cache
  invalidation. Verified configure/build, `ctest` 17/17, clang-format
  `--dry-run --Werror`, `git diff --check`, and a 3-second live smoke with
  temporary debug output showing a 2-item final snapshot and blueman decoded
  from the hicolor 16px PNG; the debug output was removed. SVG decoding, the
  drawer, DBusMenu/right-click, hover, and tooltips remain deferred. No push.

- 2026-10-29: Completed reduced tray v1. Added an asynchronous user-session
  sd-bus `TrayService` (StatusNotifierHost registration with an existing
  `org.kde.StatusNotifierWatcher`, `RegisteredStatusNotifierItems` discovery,
  registered/unregistered and property/item signal handling, one queued item
  `GetAll` at a time, left-click `Activate`, and timer-driven reconnect). Added
  pure `tray_state` helpers for ARGB32 parsing, largest-usable-pixmap selection,
  aspect-fit nearest-neighbour scaling, and centered transparent padding; a
  GLES3 `ImageRenderer`; `type = "tray"` config with `icon_size` 4..64 (default
  12), `spacing` 0..64 (default 4), and `drawer = false` only; and a
  right-section `TrayWidget` with icon caching, a neutral IconName-only
  placeholder, zero width when absent, and left-click activation. Wired service
  gating/dirty rendering/shutdown through `Application` and updated both
  examples. Added GL-free `tray_icon` tests plus config defaults/ranges/token/
  unknown-key coverage. Fixed real-SNI `IconPixmap` parsing by entering struct
  containers with the inner signature `iiay`. Verified build, `ctest` (16/16),
  clang-format `--dry-run --Werror`, `git diff --check`, and a 3-second smoke
  against a real watcher with three items; properties and ARGB payloads decoded
  without parse errors or log spam. The drawer/chevron, DBusMenu/right-click
  menus, icon-theme/SVG lookup, hover, and tooltips stay deferred and
  documented. No push.

- 2026-10-29: Completed the media/MPRIS widget v1. Added the pure
  `mpris_state` layer (deterministic Playing > Paused > metadata > first
  selection, snapshot conversion, exact-token formatting, Unicode-aware
  truncation) and the asynchronous user-session sd-bus `MprisService`
  (`ListNames`, `GetAll` for player/root properties, `PropertiesChanged` and
  `NameOwnerChanged` subscriptions, a 5-second fallback timerfd, queued
  queries, and reconnect). `WidgetType::Media` accepts `format`,
  `format_paused`, `format_stopped`, and `max_length` (0..256); unknown tokens
  and click actions are rejected. `MediaWidget` is center-section only, shares
  one service, uses the paused format at 40% foreground alpha, and draws
  nothing when stopped or empty. Both examples were updated, with target-only
  media keys commented out in `examples/full.toml`. Added `media_format` tests
  plus config/default/error coverage. Verified build, `ctest` (15/15),
  clang-format `--dry-run --Werror`, `git diff --check`, a private-D-Bus mock
  probe (discovery, metadata, identity, live pause/title update), nested
  headless sway screenshots showing playing and 40%-opacity paused text, and a
  3-second `./build/obar -c examples/obar.toml` smoke. Click actions, album
  art, a player picker, and title scrolling stay deferred. No push.

- 2026-10-29: Completed the Waybar Semibold weight fix. `Font::resolve`
  previously hardcoded `FC_WEIGHT_REGULAR`, while Waybar's modules use CSS
  `font-weight: 600`. Added global `[bar.main] font_weight` (100..900, default
  600) with strict validation, threaded it through `Font::load` and
  `TextRenderer::initialize` (default 400 for compatibility), and mapped it
  with `FcWeightFromOpenType` because raw 600 matches Inter Black. The log now
  reports the resolved family/style and both weights; `application.cpp` passes
  the config value; both examples set 600. The size stays 11px. Config tests
  cover default 600, explicit 600/400, range errors 99/901, and a string type
  error. A GL-free `font_weight` test covers 400 -> `FC_WEIGHT_REGULAR`, 600 ->
  `FC_WEIGHT_SEMIBOLD`/`FcWeightFromOpenType(600)` and not Black/raw 600, 700 ->
  Bold, 900 -> Black, and the invalid fallback. Verified build, `ctest` (14/14),
  clang-format `--dry-run --Werror`, `git diff --check`, and a 3-second smoke
  that stayed alive until timeout (124); stderr showed
  `Inter (SemiBold) at 11px; requested weight 600, fontconfig weight 180`.
  Global weight makes workspaces semibold too; per-widget weights stay
  deferred. No push.
- 2026-10-29: Waybar font weight IN PROGRESS. HEAD `95f3b9b`, tests 13/13,
  clean tree except untracked `omarchy/`. Plan: add `[bar.main] font_weight`
  (100..900, default 600), thread a CSS/OpenType weight through `Font::load`
  and `TextRenderer::initialize` (default 400), map with
  `FcWeightFromOpenType` because raw `Inter:weight=600` matches Inter Black,
  log the resolved family/style, set 600 in `examples/obar.toml`, and add config
  plus weight-mapping tests. Size stays 11px; the setting is global, so
  workspaces also become semibold. Per-widget weights remain deferred.
- 2026-10-29: Completed the memory GiB conversion fix. The old `kGib = 1024²`
  in `src/widgets/system.cpp` made memory and disk render MiB while labeled
  `gb`. Added pure `gibFromBytes`/`gibFromKib` and
  `formatGib`/`formatGibFromKib` helpers in `src/services/system/gib_format`
  using `kBytesPerGib = 1024³`; memory now converts KiB via
  `formatGibFromKib` and disk uses `formatGib` for bytes. Format tokens and
  precision are unchanged (`mem {used:0.1f}gb`). Focused `system_stats`
  assertions prove 6.7 GiB -> `6.7` from bytes `7194070221` and KiB `7025459`,
  preserve 0.1f/0.2f/default precision, and reject the MiB value `6860.7`.
  Verified build, `ctest` (13/13), clang-format, `git diff --check`, and a
  3-second smoke with a clean SIGTERM exit 0. Host `used_kb 5026932` changed
  from `4909.1gb` to `4.8gb`. No push.
- 2026-10-29: Memory GiB conversion IN PROGRESS. Confirmed `kGib = 1024²` in
  `src/widgets/system.cpp` makes memory (`used_kb * 1024`) and disk bytes render
  as MiB while labeled `gb` (observed report `6795.6gb`). Plan: pure
  `gibFromBytes`/`formatGib` helper with `1024³`, shared by memory and disk,
  focused tests for 6.7 GiB -> `6.7` and a MiB-vs-GiB guard, unchanged format
  tokens/precision. HEAD `7273fe3`, tests 13/13.
- 2026-10-29: Completed the workspace animation removal. Deleted the 160 ms
  in-place highlight expansion, animation state and widget hooks, animation math
  (`easeOutCubic`, `animationProgress`, `interpolate`, and the unused
  `identity`), and the generic `FrameTimer` plus its CMake/application wiring.
  The active background is now static at the full slot geometry (slot x/width,
  `line height + 6px`, centered); stable slot widths and text positions stay.
  Tests now assert full-slot width, height, centering, containment, and
  focus-independent slot/text positions. Verified build, `ctest` (13/13),
  `clang-format`, `git diff --check`, and a 3-second smoke without changing
  focus/windows. No push.
- 2026-10-28: Completed volume scroll direction inversion. Added the pure
  `volumeScrollDirection` helper in `services/audio/volume_state` (Wayland
  negative vertical axis = scroll up -> +1, positive axis = scroll down -> -1,
  zero -> 0) and used it from `VolumeWidget::handleScroll`, so scroll up now
  increases volume and scroll down decreases it. `scroll_step` and
  `VolumeService` clamping are unchanged. The `volume_format` test target now
  asserts +1/-1/0 for whole and fractional deltas. Verified configure/build,
  `ctest` (13/13, including `volume_format`), `clang-format --dry-run
  --Werror` on the changed files, `git diff --check`, and a 3-second live niri
  smoke run of `examples/obar.toml` that exited 0 without changing
  focus/windows. No workspace scroll, formatting, or other widget changes.
- 2026-10-28: Completed CPU/temperature visual grouping. Added per-edge
  `padding_left`/`padding_right` while keeping `padding` as a both-sides
  shorthand, carried both edges through `BarLayout`, removed the example
  separator dot, and set CPU 6/3 + margin 0 with temperature 3/6 + margin 2.
  Config tests cover defaults, shorthand, per-key overrides in reverse TOML
  order, workspaces 0/0/0, example grouping values, and range/type errors;
  config coverage is the focused spacing test because `BarLayout` is not a pure
  surface. Verified build, `ctest` (13 tests), `clang-format`, `git diff
  --check`, and a 3-second live niri smoke run that exited 0. No push.
- 2026-10-28: Recorded pending user corrections and research handoff. CPU and
  temperature should use the Waybar grouping (3px + 3px inner padding, no
  separator dot); volume scroll up should increase; memory GiB conversion is
  wrong (`kGib` is 1024²); right-side modules need Semibold 600. Documented the
  Omarchy drag-bar mechanism (full-output transparent panel, strip-only input,
  cleared input while dragging, nearest-edge detection, ghost preview, JSON
  persistence), tray v1 scope, and the chosen Option A in-bar menu. No code
  changed in this documentation step; HEAD `f5380b2`, tests 13/13.
- 2026-10-27: Completed the workspace highlight expansion correction
  (superseded by the 2026-10-29 animation removal; focus is now static). The
  active highlight no longer slides horizontally between slots. It expanded in
  place from the label text width x line height (centered) to the full slot
  width x (line height + 6px) over 160 ms with ease-out cubic. Old highlights
  disappear immediately; stable slot widths, text positions, hit boxes, and
  total module width are unchanged. First layout remains immediate,
  mid-animation focus changes restart the new slot at the small size, and the
  one-shot frame timer remains idle-disarmed. Added a pure `highlightGeometry`
  helper, removed the cross-slot interpolation state, and updated tests to
  assert expansion endpoints, a fixed center, and unchanged slot x positions.
  Verified build, `ctest` (13 tests), `clang-format --dry-run --Werror`, and a
  3-second live niri smoke run that exited 0 without changing focus/windows.
  Live visual smoothness was not exercised; the expansion math is unit-tested.
- 2026-10-27: Completed the volume widget. Added libpulse default-output sink
  support with mute/volume snapshots, server/sink subscriptions, a 500 ms
  non-blocking mainloop pump fallback with reconnect retry, a pure format
  helper and test target, config `type = "volume"` (`format`, `format_muted`,
  `scroll_step`), a scroll widget, application/layout wiring, runnable and
  target examples, and docs. Verified build, `ctest` (11 tests),
  `clang-format --dry-run --Werror`, and a 3-second live niri smoke run with
  SIGTERM exit 0. Click actions, tooltips, input volume, and settings UI are
  deferred.
- 2026-10-27: Completed the clock widget. Adapted Noctalia's MIT dynamic
  `strftime` helper, `{:<strftime>}` field parsing, and `formatShowsSeconds`
  into `clock_format`; added a realtime `timerfd` `ClockService`, a
  `ClockWidget`, config `type = "clock"` (`format`, `format_alt`,
  `tooltip = false`), application/layout wiring, clock format and config tests,
  a runnable example block, docs, and `NOTICE` attribution. Verified build,
  `ctest` (8 tests), and a 3-second live niri smoke run with SIGTERM exit 0.
  Deferrals: tooltips, format-alt click toggle, C++20 timezone database, i18n,
  and the inbuilt settings UI.
- 2026-10-27: Completed niri workspaces. Added `Workspace::id` plus defaulted
  equality, `NiriState` event/state handling with snapshot mapping, `niri_ipc`
  request/reply helpers, `WorkspaceBackend`, and `NiriBackend` with persistent
  event/action sockets, reconnect backoff, cached snapshots, and
  serialized/coalesced actions. Added config `backend = "auto" | "niri" |
  "sway"`, application backend selection, and focused-output widget filtering.
  Verified build, `ctest` (7 tests), and a 3-second live niri smoke run with
  SIGTERM exit 0. Inbuilt module settings are a later request and are not
  designed yet.
- 2026-10-26: Completed 1G pointer input and workspace click/scroll: Wayland
  seat/pointer/cursor handling for the bar surface, shared layout hit testing,
  workspace activation and semantic scroll actions, config keys
  `click`/`scroll_up`/`scroll_down`, a serialized sway `RUN_COMMAND` queue, and
  parser/helper tests. Verified build, `ctest` (6 tests), nested headless sway
  click and scroll with a temporary wlr virtual pointer, empty/network-area
  clicks, and SIGTERM exit 0. Arbitrary command strings, network click, niri,
  hot reload, tooltips, and other modules remain deferred. Next action is the
  niri workspace backend.
- 2026-10-26: Completed the 1F config/layout fixes: initialize/register the
  compositor and network services only when referenced by
  `modules_left/center/right`; use the minimum network interval across
  referenced network widgets; clear the surface opaque region when the
  background alpha is less than 255; add layout spacing only between non-zero
  widgets and hide the left section with a one-shot warning on left/right
  overlap while still drawing right; remove unused `WidgetContext::text` and
  `<cstring>`; and add config tests for missing `[bar.main]`, wrong key type,
  empty font, parse-error location, and the default path. Deferrals now include
  no GL clipping/scissor and no per-widget padding/margins. Next action is 1G:
  pointer input and workspace click/scroll.
- 2026-10-26: Completed the 1E network hardening fixes: connected Ethernet with
  no interface formats as `eth --`; SSID bytes strip trailing NULs, validate
  UTF-8, reject embedded control characters, and fall back to the connection Id;
  timer-fd error/hangup disables refresh and reports disconnected without a busy
  loop; a failed method-call timeout setup is logged. Added sanitization/format
  tests, corrected optional-property versus missing-primary-connection docs, and
  recorded the cumulative synchronous sd-bus caveat (up to six 50 ms calls per
  3 s cycle, worst case ~300 ms on the Wayland thread). Verified build, `ctest`
  (4 tests), and nested headless sway rendering with SIGTERM exit 0. Next action
  remains 1F config + bar layout.
- 2026-10-26: Completed step 1F config + bar layout (strict TOML loader and
  validation in `src/config`, config-driven bar geometry/colors/font, `Widget`
  interface and `BarLayout` left/center/right sections, workspaces/network
  widgets built from named module lists, `-c`/`--config` with exit 2 on
  explicit config errors, runnable `examples/obar.toml`, target
  `examples/full.toml`, and config/network-format tests). Verified build,
  `ctest` (5 tests), `--version`/`--help`, nested headless sway with the
  runnable config (workspaces left, network right, bottom 28px `#121212`,
  SIGTERM 0), a top height-32 `#203040` config, built-in defaults with an empty
  `XDG_CONFIG_HOME`, and exit-2 errors for missing/invalid explicit configs.
  Deferrals: hot reload/inotify, per-widget tokens beyond the current keys,
  clicks, tooltips, niri, other modules, bandwidth rates, multi-output,
  fractional scaling. No later step started.
- 2026-10-26: Completed step 1E network/WiFi (NetworkManager system-bus service,
  Wi-Fi SSID via the active access point with connection-Id fallback, Ethernet
  interface with Id fallback, disconnected `wifi --`, right-aligned widget,
  3 s timerfd in the poll loop, snapshot-change-only redraw, centralized theme
  colors, and a format-selection unit test). Verified build, `ctest` (4 tests),
  nested headless sway with the live host Wi-Fi label, and a danger-colored
  disconnected fallback with the system bus unavailable. Temporary caveat:
  synchronous sd-bus reads with a 50 ms timeout. Deferrals: click, tooltips,
  bandwidth rates, VPN/cellular, non-NM fallback, config formats, niri,
  fractional scaling. Next action is 1F config + bar layout.
- 2026-10-26: Completed the 1D IPC fixes (poll-driven non-blocking command and
  event sockets, incremental frame parsing with bounded buffers, socket
  rediscovery on reconnect, leaf-only output-keyed window counts, framing and
  parser tests, and Noctalia/Tide `NOTICE` attribution). Verified build,
  `ctest` (version, sway parser, sway IPC), nested headless sway workspace
  updates, and IPC socket rediscovery with a local fake peer. A full nested
  sway restart drops the Wayland connection, so it is not a valid recovery
  test for the bar process. Next action is 1E network/WiFi.
- 2026-10-26: Completed step 1D sway workspaces (native sway IPC backend with
  workspace/window subscription and reconnect, defensive yyjson parsers, solid
  rect renderer, text measurement, PollSource integration, live
  active/occupied/empty/urgent workspace strip, missing-SWAYSOCK safe state,
  parser unit test). Verified build, `ctest`, `--version`/`--help`, and nested
  headless sway; recorded an llvmpipe RSS/PSS baseline. Deferrals: click/scroll,
  niri, config, multi-output filtering, fractional scaling. Next action is 1E.
- 2026-10-26: Completed step 1C text foundation (Fontconfig/FreeType/HarfBuzz
  loading with Inter fallback, shelf-packed GL_R8 glyph atlas, HarfBuzz shaping,
  shader-program helper, textured-quad renderer, static `1  2  3` strip).
  Verified build, `--version`/`--help`, `ctest`, and nested headless sway
  (Inter 11px, text at +8+10). Recorded an llvmpipe RSS/PSS baseline. Deferrals:
  config, workspaces, multi-output, fractional scaling, layout cache, and
  per-codepoint fallback. Next action is 1D sway workspaces.
- 2026-10-26: Completed 1B review hardening (global removal lifecycle,
  zero-size configure fallback and commit, `signalfd` EINTR/read errors, EGL
  platform-display and swap-interval handling, C layer-shell wrapper, CMake
  xdg-shell note, and docs fixes). Verified with build, `ctest`, and nested
  headless sway. Next action is the text foundation, then workspaces.
- 2026-10-26: Completed step 1B (bare layer-shell bar: Wayland backend, 28px
  bottom top-layer surface with exclusive zone, EGL/GLES3 `#121212` background,
  configure-driven redraw, `poll`/`signalfd` loop, clean SIGINT/SIGTERM exit,
  `--help`). Verified with build, `--version`/`--help`, `ctest`, and nested
  headless sway; niri untested. Text, clock, workspaces, config parsing,
  multi-output, and fractional scaling remain pending. Next action is 1C.
- 2026-10-26: Completed step 1A (Nix dev shell/lock, CMake skeleton, protocol
  generation, minimal `--version` binary, CTest smoke test, clang-format/tidy,
  memory measurement script). Phase 1 is in progress; next action is 1B minimal
  layer-shell bar surface. No Wayland connection or bar code yet.
- 2026-10-26: Marked Phase 0 complete: architecture, decisions, module map,
  example config, and the CONTEXT handoff file now exist. Status is Phase 1 not
  started. Next action is Phase 1 scaffolding (Nix dev shell + CMake + protocol
  generation + buildable empty binary), followed by the minimal layer-shell bar.
  No runtime code.
- 2026-10-26: Initial progress plan. Phase 0 partially complete (requirements,
  research, license). Architecture, decisions, module map, and example config
  still pending. No runtime code.
