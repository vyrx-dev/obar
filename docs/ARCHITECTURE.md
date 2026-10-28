# Architecture

Status: proposed architecture. It is constrained by
[`REQUIREMENTS.md`](REQUIREMENTS.md) and [`RESEARCH.md`](RESEARCH.md), and it
assumes the decisions recorded in [`DECISIONS.md`](DECISIONS.md). It describes
the implementation we intend to build, not a framework for future products.

## 1. Design principles

- **One process.** No helper daemon, no IPC service, no hidden background
  process. The only extra threads/processes are the single sampler thread and
  short-lived child processes for configured commands.
- **Event-driven.** The main loop blocks in `poll`. Redraws happen on state
  change, input, configuration reload, or a due timer. There is no idle frame
  loop and no animation frame source; workspace focus is immediate.
- **No toolkit.** No GTK, Qt, QML, JavaScript engine, web view, Pango, or Cairo.
  Wayland, EGL/GLES, FreeType/HarfBuzz, and small support libraries are the
  stack.
- **Small dependency set.** Every dependency must earn its place on memory,
  maintenance, or correctness. Optional features stay optional.
- **Explicit widgets.** Each supported widget is a compiled C++ type selected
  by `type` in the configuration. There is no plugin loader, dynamic widget
  registry, or reflection layer.
- **No premature abstraction.** Add an interface when two real implementations
  need it. Do not build a generic scene graph, style engine, or group system for
  imagined use cases.
- **Main-thread ownership.** Wayland, EGL, text, UI state, services, and
  configuration live on the main thread. Cross-thread data is copied into a
  snapshot.
- **Measure first.** The memory and CPU targets in
  [`REQUIREMENTS.md`](REQUIREMENTS.md) are validated with a vertical slice, not
  assumed. Optimizations need a measurement.
- **License discipline.** The project is MIT. Tide Island is GPL-3.0 and is an
  ideas-only reference. Noctalia is MIT and may be reused with attribution.
  See section 15.

## 2. Proposed file tree

This is deliberately close to a single-binary application, not a desktop shell.
`obar_core` is a static library so tests can link the parsers, layout, and
config code without starting Wayland.

```text
obar/
├── CMakeLists.txt
├── CMakePresets.json
├── flake.nix
├── NOTICE
├── protocols/
│   ├── wlr-layer-shell-unstable-v1.xml
│   ├── fractional-scale-v1.xml
│   ├── viewporter.xml
│   └── xdg-shell.xml
├── nix/
│   ├── package.nix
│   └── dev-shell.nix
├── src/
│   ├── main.cpp
│   ├── app/
│   │   ├── application.{h,cpp}
│   │   ├── event_loop.{h,cpp}
│   │   ├── poll_source.h
│   │   └── timer_queue.{h,cpp}
│   ├── platform/
│   │   └── wayland/
│   │       ├── connection.{h,cpp}
│   │       ├── registry.{h,cpp}
│   │       ├── output.{h,cpp}
│   │       ├── layer_surface.{h,cpp}
│   │       ├── popup.{h,cpp}
│   │       ├── seat.{h,cpp}
│   │       └── egl_surface.{h,cpp}
│   ├── render/
│   │   ├── renderer.{h,cpp}
│   │   ├── draw_list.{h,cpp}
│   │   ├── texture_cache.{h,cpp}
│   │   └── shaders/
│   │       ├── rect.vert
│   │       ├── rect.frag
│   │       ├── texture.vert
│   │       └── texture.frag
│   ├── text/
│   │   ├── font_manager.{h,cpp}
│   │   ├── text_layout.{h,cpp}
│   │   └── glyph_atlas.{h,cpp}
│   ├── input/
│   │   └── input.h
│   ├── ui/
│   │   ├── geometry.h
│   │   ├── color.{h,cpp}
│   │   ├── style.h
│   │   ├── widget.{h,cpp}
│   │   ├── label.{h,cpp}
│   │   └── icon.{h,cpp}
│   ├── bar/
│   │   ├── bar_manager.{h,cpp}
│   │   ├── bar_surface.{h,cpp}
│   │   ├── bar_layout.{h,cpp}
│   │   └── tooltip_manager.{h,cpp}
│   ├── widgets/
│   │   ├── widget_factory.{h,cpp}
│   │   ├── workspace_layout.h
│   │   ├── workspaces.{h,cpp}
│   │   ├── clock.{h,cpp}
│   │   ├── system.{h,cpp}   # cpu, temperature, memory, disk
│   │   ├── network.{h,cpp}
│   │   ├── volume.{h,cpp}
│   │   ├── battery.{h,cpp}
│   │   ├── mpris.{h,cpp}
│   │   ├── tray.{h,cpp}
│   │   └── custom_command.{h,cpp}
│   ├── services/
│   │   ├── service.h
│   │   ├── system_monitor.{h,cpp}
│   │   ├── audio/
│   │   │   ├── volume_service.{h,cpp}
│   │   │   └── volume_state.{h,cpp}
│   │   ├── battery/
│   │   │   ├── battery_service.{h,cpp}
│   │   │   └── battery_state.{h,cpp}
│   │   ├── network.{h,cpp}
│   │   ├── mpris.{h,cpp}
│   │   ├── tray.{h,cpp}
│   │   ├── custom_command.{h,cpp}
│   │   └── compositor/
│   │       ├── workspace_backend.h
│   │       ├── niri_backend.{h,cpp}
│   │       ├── niri_ipc.{h,cpp}
│   │       ├── niri_state.{h,cpp}
│   │       └── sway_backend.{h,cpp}
│   ├── config/
│   │   ├── config.{h,cpp}
│   │   ├── schema.h
│   │   ├── load.{h,cpp}
│   │   ├── validate.{h,cpp}
│   │   └── watch.{h,cpp}
│   └── util/
│       ├── log.{h,cpp}
│       ├── fd.{h,cpp}
│       ├── proc.{h,cpp}
│       ├── json.{h,cpp}
│       └── exec.{h,cpp}
├── tests/
│   ├── unit/
│   ├── config/
│   └── fixtures/
├── scripts/
│   └── measure-memory.sh
├── examples/
│   └── obar.toml
└── docs/
```

Build targets:

- `obar` — thin `main.cpp`, terminal/CLI handling, `Application::run()`.
- `obar_core` — all implementation except `main.cpp`; statically linked.
- `obar_tests` — unit and golden-config tests against `obar_core`.

Protocol XML is compiled with `wayland-scanner` at build time. No generated
protocol code or Tide source is committed.

## 3. Process lifecycle and event loop

### 3.1 Startup

1. Parse `--config PATH`, `--validate-config`, `--log-level`, and `--version`.
2. Initialize logging to stderr.
3. Load and validate TOML. A validation failure prints file, line, column, and
   the expected shape, then exits non-zero. `--validate-config` stops here.
4. Connect to Wayland and complete a registry round-trip. Require
   `wl_compositor`, `zwlr_layer_shell_v1`, `wl_seat`/`wl_output`, and the EGL
   platform. Bind `wp_fractional_scale_manager_v1`, `wp_viewporter`, and
   `xdg_wm_base` when advertised.
5. Initialize EGL/GLES, the renderer, text, and the service set.
6. Select the workspace backend from config (`auto`, `niri`, or `sway`), then
   create one bar surface per selected output.
7. Enter the main loop. Run until `SIGINT`/`SIGTERM`.

Startup instrumentation records timestamps for the first mapped/painted frame;
NFR-4 is checked against the reference machine rather than guessed.

### 3.2 The single poll loop

The main thread owns all fds and callbacks. A `PollSource` is a small internal
protocol: expose `pollFd()`, `pollEvents()`, and `dispatch(revents)`. It is not a
plugin API.

| Source | fd | Events | Notes |
| --- | --- | --- | --- |
| Wayland | `wl_display_get_fd()` | `POLLIN` | `wl_display_prepare_read` / flush / poll / read / dispatch |
| Timers | one `timerfd` | `POLLIN` | Earliest deadline; all due timers dispatched in one wake |
| Config watch | `inotify` fd | `POLLIN` | Watch config file and parent directory; debounce reload |
| D-Bus | `sd_bus_get_fd()` | from `sd_bus_get_events()` | `sd_bus_process`; async calls, no blocking method calls |
| Niri IPC | event-stream socket | `POLLIN/HUP/ERR` | Persistent socket; reconnect with backoff |
| Sway IPC | IPC socket | `POLLIN/HUP/ERR` | Subscribe to `workspace` and `window` events |
| Signals | `signalfd` | `POLLIN` | `SIGCHLD`, `SIGINT`, `SIGTERM`; `SIGPIPE` ignored |
| Sampler | `eventfd` | `POLLIN` | New snapshot or sampler control wake |
| Audio | 500 ms `timerfd` | `POLLIN` | Non-blocking libpulse `prepare`/`poll`/`dispatch`; reconnect fallback |
| Custom commands | child pipe fds | `POLLIN/HUP` | Non-blocking reads; SIGCHLD reaps |

`poll` timeout is the minimum of the next timer deadline and any source-specific
deadline. When there is nothing to do it blocks indefinitely. A wake that only
marks state dirty does not render immediately; it schedules a frame through the
bar surface's redraw path.

Timer coalescing is explicit: widgets register deadlines with the timer queue,
which programs a single `timerfd`. Several widgets that need a two-second update
share one wake. A widget that is not configured has no deadline and is never
polled. The audio service is separate from the widget timer queue: libpulse's
mainloop does not expose its descriptors through `PollSource`, so a dedicated
500 ms non-blocking `timerfd` drives the pump and retries failed connections.

There is no animation frame source and no generic frame timer. Workspace focus
changes draw the new active highlight immediately at its final slot size, so
there is nothing to tick between state changes. The bar therefore has no
60 Hz wakeup and no idle frame loop.

### 3.3 Sampler thread

`SystemMonitor` runs one sampler thread for `/proc/stat`, `/proc/meminfo`,
`/proc/net/dev`, hwmon/sysfs, and `statvfs`. It does not touch Wayland, EGL,
text, or UI objects.

- The thread waits on a timerfd plus a control eventfd. Config or subscription
  changes wake it early.
- Each metric has its own interval, but sampling is coalesced at the shortest
  active deadline. Unused metrics are not read.
- Results are written into a double-buffered snapshot with a generation
  counter. The thread writes an `eventfd` to wake the main loop.
- The main thread drains the snapshot, compares it with the previous
  generation, and notifies only the widgets that consume changed fields.
- History rings, if a widget needs them, are fixed-capacity and allocated at
  startup.

### 3.4 Shutdown

Stop accepting input, close popups/tooltips/drawers, destroy bar surfaces,
destroy the service clients, shut down text and the renderer, destroy the
Wayland connection, flush logs. Child processes from actions or custom commands
receive `SIGTERM` with a bounded wait, then `SIGKILL`; their pipes are closed and
reaped.

### 3.5 Threading rules

- Wayland, EGL, renderer, fonts, widget tree, and configuration are
  main-thread-only.
- D-Bus callbacks are dispatched from `sd_bus_process` on the main thread.
- libpulse is driven by its mainloop preparation/poll/dispatch functions from
  the same loop, not a separate pulse thread. A 500 ms non-blocking `timerfd`
  triggers the pump; callbacks may request a context reset, but the context is
  unref'd only after dispatch returns.
- The sampler thread owns only its snapshot buffers and its fds.
- Custom commands and actions are child processes; they are never run on the
  main thread.

## 4. Wayland layer

### 4.1 Globals and surfaces

The platform layer is protocol transport only. Compositor-specific behavior is
not added here; it belongs in the workspace backend.

- Bind `wl_compositor`, `wl_output`, `wl_seat`, `zwlr_layer_shell_v1`,
  `wp_fractional_scale_manager_v1`, `wp_viewporter`, and `xdg_wm_base` when
  available.
- Create one layer-shell surface per selected output, anchored to the
  configured edge, with the configured height as exclusive zone when
  `exclusive = true`.
- Use layer-shell width `0` with left/right anchors so the compositor gives the
  bar the output width; height is the configured bar height.
- Tooltips, the deferred tray drawer, and tray menus are separate surfaces
  created only when visible and destroyed when closed. They do not exist at idle.
  Reduced tray v1 has no popup/drawer surface.
- There is no `xdg_toplevel`. `xdg_wm_base` is used only for
  `xdg_popup`/`xdg_positioner`; where layer-shell supports associating a popup
  with a layer surface, that path is used. Otherwise a tray menu falls back to
  an anchored layer surface. The fallback is documented in code and logs.

### 4.2 Outputs and fractional scaling

- `wl_registry.global`/`global_remove` and `wl_output` events drive output
  hotplug, connector changes, and scale changes.
- New outputs get a bar surface; removed outputs have their surfaces and
  tooltip/popup children destroyed.
- `wp_fractional_scale_v1` reports the preferred scale. The buffer stays at
  `wl_surface.set_buffer_scale(1)`; render at the fractional scale and set
  `wp_viewport.set_destination()` to the logical size. This keeps text crisp at
  1.25/1.5 scales.
- Without fractional-scale/viewporter, round to the output's integer scale.
- A scale change marks the surface for layout and full damage, recreates or
  resizes the EGL window, and invalidates scale-keyed text caches. It never
  leaves content clipped or offset.
- The bar uses only the output's logical size from the layer-shell configure
  event; it never assumes a fixed pixel size.

### 4.3 Seat and pointer

- Bind `wl_seat`, create `wl_pointer` when the capability appears, and release
  it when it disappears.
- Track enter/leave, motion, button, axis, axis source, and axis discrete. Route
  pointer events through `BarSurface` to widget hit rectangles.
- Pointer input is consumed only inside bar/tooltip/drawer/menu surfaces. There
  is no keyboard grab in v1; the bar is not a text-input client.
- No cursor drawing by the client; the compositor owns the cursor.

### 4.4 Hotplug and reconfiguration

When an output is added, removed, moved, or rescaled, `BarManager` reconciles
the surface set. A configuration reload that changes bar geometry recreates
surfaces; a reload that only changes widget data rebuilds the widget tree in
place. Message ordering is serialized on the main thread, so a configure event
never races a reload.

## 5. Renderer

### 5.1 EGL and GLES

Direct EGL + OpenGL ES 3.0, with no scene-graph framework.

- `eglGetPlatformDisplay(EGL_PLATFORM_WAYLAND_KHR, display, ...)`, an RGBA8
  config with no depth/stencil, a GLES3 context, and a `wl_egl_window` surface.
- One context and one surface per output. Contexts are not shared across
  outputs; the renderer owns its GL objects.
- `eglSwapInterval(display, 1)` for vsync. A swap happens only when the surface
  is dirty.
- Shader compilation failure is fatal at startup with the compiler log. There is
  no silent software fallback.

`sokol_gfx` is acceptable only as a fallback if the direct EGL/GLES bootstrap
stalls the vertical slice. It is not in the default architecture, and switching
would be recorded as a decision before widget work depends on it.

### 5.2 Shaders and batching

Two pipelines cover v1:

1. **Rect/rounded-rect** — colored triangles with per-vertex color and a
   radius uniform. The fragment shader uses an analytic rounded-box coverage
   test (or SDF-equivalent) with premultiplied alpha. Per-corner radii can be
   added only if a real widget needs them.
2. **Textured quad** — one texture sample multiplied by a tint color, used for
   glyph atlas quads, tray icons, and album art. Alpha is premultiplied.

A frame builds a `DrawList` of rect and textured-quad commands in logical
coordinates. Rectangles are batched into one dynamic vertex buffer; textured
quads bind their texture (or atlas) and draw in order. Scratch storage is reused
between frames; per-frame heap allocation is avoided in steady state.

### 5.3 Textures and glyph atlas

- `TextureCache` owns icon and album-art textures, keyed by source identity,
  modification time, and size. Entries have an LRU bound and are released when
  the source disappears.
- Decoding uses `stb_image` for PNG/JPEG and SNI ARGB pixmaps directly. SVG is
  optional and only through `librsvg` (see D-010 and P-008).
- The glyph atlas lives in `text/` and is keyed by font face, pixel size, and
  render scale. It uses a shelf allocator in an R8 texture for grayscale glyphs;
  color glyphs use an RGBA atlas only if needed.
- Glyph rasterization is cached. Text measurement and shaping are cached per
  layout key; neither happens during `draw`.

### 5.4 Damage, redraw, and frame callbacks

- Each bar surface has a dirty flag. Data changes, input, config reload, and
  scale changes set dirty.
- v1 damages the full surface and clears it before painting. Dirty-rectangle
  unions are a later optimization, accepted only after profiling.
- On a dirty frame: acquire the EGL context, render the draw list, damage the
  buffer, commit, then swap. Static changes commit once and stop.
- No animation frame is requested. Workspace focus changes are drawn once at
  their final static geometry. There is no unconditional
  `while (running) { render(); }` and no idle 60 Hz timer.
- Tooltip/drawer/menu surfaces have independent dirty tracking and are not
  rendered when hidden.

## 6. Text

FreeType + HarfBuzz + Fontconfig, with no Pango or Cairo.

- `FontManager` resolves a family/size/weight/slant through Fontconfig, opens a
  FreeType face, and creates a HarfBuzz font. Fontconfig and FreeType objects
  are scoped; no match objects escape a lookup.
- `TextLayout` shapes a UTF-8 string with HarfBuzz, caches glyph positions and
  advances, and handles missing codepoints by walking the configured fallback
  list. Latin text, kerning, combining marks, and basic shaping are supported.
  Complex-script and full bidirectional guarantees are not claimed in v1.
- Layout keys include text, font identity, pixel size, render scale, and
  features. A scale or font-generation change invalidates only affected
  entries.
- The glyph atlas is keyed by face index, glyph id, raster size, and scale.
  Bitmaps are uploaded once; color/bitmap modes that cannot be represented are
  logged and skipped, not drawn incorrectly.
- Vertical placement uses the font's cap height for bar labels, not the line
  box. Text positions stay fractional; the renderer snaps the final quad to the
  pixel grid.

## 7. UI and widget model

### 7.1 Lifecycle

The model is a simplified version of Noctalia's explicit lifecycle, without its
scene graph or generic control layer.

| Phase | Responsibility |
| --- | --- |
| `create` | Build the widget's child primitives from its config once |
| `measure` | Return desired logical size for the current content |
| `layout` | Assign rectangles inside the section slot |
| `update` | Consume a service snapshot; mark dirty only on change |
| `draw` | Append rects/quads/text to the draw list |
| `input` | Hit-test and handle click/scroll; return handled |

Rules:

- No layout, service polling, or structural mutation in `draw`.
- `update` never blocks on I/O. Service snapshots arrive through callbacks.
- `measure` and layout run only when content, style, scale, or bar geometry
  changes.
- Widgets are created by an explicit `switch` on the configured `type` in
  `widget_factory.cpp`; unknown types are a validation error.

### 7.2 Bar layout

- The bar has a fixed configured height, `[bar.main] edge_padding` (default 0),
  inter-widget `spacing`, and per-widget horizontal `padding`,
  `padding_left`/`padding_right`, and `margin`.
- Three sections: left, center, right. Left and right are anchored at
  `edge_padding` from their edges. The center is centered in the space between
  them. The default edge padding is 0, so left content starts at x=0.
- A widget's outer width is its measured text width plus its `padding_left`
  and `padding_right`. `padding` is a shorthand that sets both sides; the
  specific keys override it regardless of TOML order. Visible section width
  includes that outer width, the widget's right `margin`, and configured
  `spacing` between widgets. Hidden widgets (zero text width) contribute no
  padding, margin, or spacing.
- Widget defaults are `padding_left = 6`, `padding_right = 6`, and `margin = 2`;
  the workspaces widget defaults all three to 0 so the first workspace starts
  flush left. Values are horizontal only, integers in 0..64. Per-edge
  horizontal padding is supported; there is no vertical styling.
- A widget may return zero size to hide itself. The center section is
  ellipsized and then hidden if left/right would collide with it; the bar never
  draws overlapping content.
- Each widget owns its outer hit rectangle, which includes its horizontal
  padding. Pointer local coordinates subtract the left padding before dispatch,
  so existing widget click/scroll behavior stays unchanged. The bar maps pointer
  events to the topmost widget and to its configured actions.
- Workspaces use a stable slot per visible workspace: `slot width = text width
  + 2 * 6px`, adjacent slots are flush (gap 0), and text starts at `slot_x +
  6px`. This keeps every label fixed on focus changes and yields the existing
  12px text-to-text gap. The first slot starts at x=0, so the module is flush
  left. Total width reserves padding for every workspace, including inactive
  ones, and hit testing uses the full slot bounds.
- The active workspace background is static and immediate. It is drawn at the
  focused workspace's full slot geometry: slot `x`/width, height = label line
  height plus `2 * 3px`, vertically centered. It never slides, expands, or
  eases between slots, matching Waybar's instant focus feedback. A focus change
  draws the new highlight at full size in the same frame; with no active
  workspace, no highlight is drawn. Text positions and total module width never
  depend on the highlight.

### 7.3 Style, state tokens, and tooltips

- Per-widget fields: font family/size/weight, foreground/background, padding,
  margin, minimum width, corner radius, and tooltip enablement.
- Colors come from the `[colors]` table (`background`, `foreground`, `warning`,
  `danger`, `charging`, `workspace_active_bg`, `workspace_occupied`,
  `workspace_empty`) and per-widget `*_color` fields, plus literal
  `#rrggbb`/`#rrggbbaa` values. Widgets map state names to these values; there
  is no CSS engine.
- Tooltips are owned by `TooltipManager`. Hovering a widget with tooltip text
  starts the configured delay; the manager creates one tooltip surface on
  demand, lays out cached text, and destroys it on leave, click, reload, or
  output removal. Tooltips never block input and never spawn a process.

### 7.4 What is intentionally not abstracted

- No generic group/container abstraction. The Waybar `group/tray-drawer` will
  map to `TrayWidget` with a native drawer and chevron; the drawer, its
  animation, and its item row belong to the tray widget. The drawer is deferred;
  reduced v1 renders inline icons and activation.
- No plugin/loader layer. `CustomCommandWidget` is the only extension
  mechanism.
- No reusable theme engine. Theme resolution is a small token table.

## 8. Services

Services own asynchronous data acquisition. Widgets consume snapshots and
never poll in `draw`.

| Service | Mechanism | Output |
| --- | --- | --- |
| `SystemMonitor` | Sampler thread: `/proc/stat`, `/proc/meminfo`, `/proc/net/dev`, hwmon, `statvfs` | CPU %, RAM, swap, temperature, network rates, disk usage |
| `Battery` | Async `sd-bus` `GetAll` on the UPower display device plus `PropertiesChanged`; fallback `timerfd` | Battery percentage, state, power rate |
| `Audio` | `libpulse` mainloop driven by a 500 ms non-blocking `timerfd` pump | Default sink volume, mute, reconnect |
| `Network` | NetworkManager D-Bus + `/proc/net/dev` rates | SSID/interface/disconnected, throughput |
| `MPRIS` | `sd-bus` player discovery and properties | Active player, artist/title, playback state |
| `Tray` | StatusNotifierHost/Watcher and Item `Properties.GetAll` over async `sd-bus`; XDG hicolor PNG `IconName` lookup | Reduced v1: ARGB or IconName PNG icons, Passive filtering, and activate; SVG, drawer, and DBusMenu deferred |
| `CustomCommand` | `fork`/`exec`, pipes, `signalfd` | `text`, `tooltip`, `class` or plain text |
| `WorkspaceBackend` | Native Niri IPC or Sway IPC | Workspaces, output filtering, activate/scroll actions |

Data flow rules:

- Each service publishes an immutable snapshot struct plus a change callback.
  Callbacks run on the main thread and only mark widgets dirty.
- The system sampler publishes one snapshot for all system widgets. There is no
  per-widget timer, thread, or `/proc` read.
- D-Bus calls are asynchronous. The main loop never waits for a well-known name
  or a property read; missing services start in a disabled state and recover on
  name-owner changes. The battery service follows this rule; `NetworkService`
  remains temporarily synchronous and is the known exception until migrated.
- The battery service processes bus traffic from `sd_bus_process` only when the
  bus fd is ready, so callbacks and snapshots stay on the Wayland thread.
- NetworkManager is the primary network source; `/proc/net/dev` is used only
  for counters. A disconnected or unavailable backend is a visible state, not a
  crash.

### 8.1 Compositor backends

`WorkspaceBackend` is the only place that knows compositor details. The
application selects one implementation from the first referenced workspaces
widget: explicit `backend = "niri"` or `"sway"`, otherwise `auto`, which prefers
`NIRI_SOCKET` and then `SWAYSOCK`. With neither socket and no explicit backend,
workspaces are disabled while the bar still renders.

- **Niri:** two persistent non-blocking Unix sockets, one for the event stream
  and one for actions. The stream is subscribed with `"EventStream"\n`;
  workspace/window events update a cached snapshot. Actions use request/reply
  with one outstanding request, coalesced up/down scroll while one is pending,
  and queued clicks. Reconnect uses bounded 1s..30s backoff, re-reads
  `NIRI_SOCKET`, and keeps the cached snapshot until replacement. Workspace
  details stay inside `niri_state.cpp`; wiring stays in `niri_backend.cpp`.
- **Sway:** native i3/sway IPC, subscribing to `workspace` and `window` events.
  Commands use the IPC `run` request, not a shell process.
- Workspace activation and scroll are built-in widget actions backed by this
  interface. They are not implemented by shelling out to `niri msg` or `swaymsg`
  on every click.
- Widgets receive workspace snapshots filtered to the focused output when
  `show_all_outputs = false`; they never include compositor headers.

### 8.2 Custom commands

- Each configured `exec` runs on its interval or when its configured refresh
  signal arrives (delivered through `signalfd`).
- stdout is read through a non-blocking pipe with a size cap; stderr is logged.
  A timeout terminates the process group.
- JSON output is parsed with `yyjson`. `text`, `tooltip`, and `class` are
  supported; plain output becomes `text`. Invalid JSON logs a rate-limited
  error and shows the widget's disabled state.
- Widget-provided data is never interpolated into a shell command.

### 8.3 Tray

- Implements StatusNotifierWatcher registration and StatusNotifierItem property
  reads/signals.
- `Status = Passive` items are not published to the widget. Active,
  NeedsAttention, and empty/unknown status values remain visible.
- Icon pixmaps are preferred. When no usable pixmap exists, `IconName` resolves
  through XDG icon roots, preferring hicolor PNG sizes closest to `icon_size`
  before falling back to other themes. SVG is not decoded; unresolved names draw
  a visible neutral placeholder. Failures from non-standard tray applications
  are non-fatal and logged with the item name.
- Reduced v1 ships ARGB or IconName PNG icons, Passive filtering, and left-click
  activation. The native drawer/chevron, right-click DBusMenu menus (including
  submenus), SVG decoding, hover, and tooltips are deferred and documented as
  known limitations. When added, menu loading is async and never blocks a frame;
  the menu surface is destroyed when closed and cached menu data is bounded.
- When the drawer lands, `drawer = true` will make the tray widget show a
  chevron and own an on-demand drawer surface containing its items. No generic
  group object exists.

## 9. Configuration model

TOML, one file, default `$XDG_CONFIG_HOME/obar/obar.toml` (falling back to
`~/.config/obar/obar.toml`). There is no Waybar JSON/CSS compatibility.

The final schema is derived from [`../examples/obar.toml`](../examples/obar.toml)
(the runnable subset) and [`../examples/full.toml`](../examples/full.toml) (the
target module set), and is documented here once; other documents refer to this
section. It has three top-level table groups:

- `[bar.main]` is the single bar definition applied to the selected outputs.
  Its keys are `position`, `layer`, `height`, `exclusive`, `spacing`,
  `edge_padding`, `font`, `font_size`, `font_weight`, `modules_left`,
  `modules_center`, and `modules_right`. The three module lists reference widget
  names. v1 does not
  support multiple distinct bar definitions; per-output behavior comes from the
  selected monitor set, not from extra bar tables. `edge_padding` is the
  horizontal inset for left and right sections (0..64, default 0).
  `font_weight` is a CSS/OpenType weight (100..900, default 600) mapped through
  `FcWeightFromOpenType`; it is global and per-widget weights remain deferred.
  Remaining
  bar geometry keys for margins and monitor selection are added under
  `[bar.main]` with snake_case names; P-004 tracks those additions.
- `[colors]` holds the named color tokens `background`, `foreground`, `warning`,
  `danger`, `charging`, `workspace_active_bg`, `workspace_occupied`, and
  `workspace_empty`.
- `[widget.<name>]` holds one table per widget, with a required `type` and the
  fields for that widget. Names may contain lowercase letters, digits,
  underscores, and hyphens; the example's `last-updated` and `screenrecording`
  names are valid TOML bare keys. Every widget type accepts optional horizontal
  `padding`, `padding_left`, `padding_right`, and `margin` integers (0..64).
  `padding` sets both sides; `padding_left`/`padding_right` override it
  regardless of TOML order, and `margin` is applied on the right. Defaults are
  6/6 and 2, except workspaces, which defaults all three to 0.

Keys are consistently snake_case (underscores), and table names are literal
(`bar.main`, `colors`, `widget.<name>`); there are no hyphenated keys. Widgets
are explicit: `type = "cpu"` selects `CpuWidget`; `type = "tray"` selects
`TrayWidget`. Validation lists valid types on error. Format strings use a
documented subset of tokens for each widget; unsupported tokens are a validation
error, not a silent empty value. State names from custom commands are validated
against the token set; there is no CSS selector or class engine.

Canonical shape:

```toml
[bar.main]
position = "bottom"
layer = "top"
height = 28
exclusive = true
spacing = 0
edge_padding = 0
font = "Inter"
font_size = 11
font_weight = 600
modules_left = ["workspaces"]
modules_center = ["media"]
modules_right = ["cpu", "memory", "temperature", "disk", "network", "volume", "battery", "clock", "tray"]

[colors]
background = "#121212"
foreground = "#d0d0d0"
warning = "#7a8b6e"
danger = "#6b3a3a"

[widget.workspaces]
type = "workspaces"
# padding = 0 and margin = 0 are the workspaces defaults.

[widget.clock]
type = "clock"
format = "{:%H:%M}"
format_alt = "{:%a, %d %b %Y}"
# Optional horizontal spacing, defaults shown:
# padding = 6
# padding_left = 6
# padding_right = 6
# margin = 2
```

Validation and reload:

- Parse with `toml++`, validate against typed schema structs, then build a new
  immutable config object.
- Errors include file, line, column, widget name, and the expected key/type.
  Unknown keys are errors with a suggestion where practical.
- `inotify` watches the file and its directory (atomic replacement is common).
  Reload is debounced, validated, then swapped atomically.
- A failed reload logs the error and keeps the last good configuration. The bar
  does not exit.
- Geometry changes recreate surfaces; data-only changes rebuild the widget
  tree. A reload never leaves a half-updated bar.

## 10. Actions

- Click and scroll bindings are static command strings in widget config:
  `click`, `middle_click`, `right_click`, `scroll_up`, `scroll_down`.
- Commands run through `/bin/sh -c` in a child process with the session
  environment. They are fire-and-forget; `SIGCHLD` reaps them without blocking
  the loop.
- Workspace activation and tray item activation are built-in actions handled by
  their widgets/backends. They do not require a shell command.
- There is no IPC daemon or control socket in v1. Changing state means editing
  the config or using the configured commands.
- Security and robustness: the config is trusted user code with the user's
  privileges. Do not accept commands from D-Bus, tray items, or command output;
  never interpolate widget data into a command string. Cap command output, apply
  timeouts to custom commands, and log spawn failures with the widget name.
- Actions that fail do not crash or freeze the bar; the failure is logged and
  the widget remains usable.

## 11. Error handling and logging

- Logging goes to stderr with level, timestamp, and component context, for
  example `[widget/cpu]`, `[service/tray]`, `[wayland]`. Repeated failures are
  rate-limited.
- Errors are values (`std::optional`, `std::expected`, or small result structs);
  exceptions are not used for normal control flow.
- Startup requirements are fatal with an actionable message: no Wayland
  connection, no layer-shell, no EGL/GLES3, or invalid configuration.
- Optional capabilities degrade:
  - Missing fractional-scale/viewporter: integer scaling.
  - Missing UPower or no battery: battery widget shows `--` and logs once.
  - Missing sensor or disk path: that widget shows disabled and logs once.
  - Tray item failures: skip the item, keep the bar running.
  - Compositor IPC disconnect: reconnect with backoff, keep cached workspace
    state until replaced.
  - Font family missing: Fontconfig fallback, warning once.
- A failed config reload keeps the previous config and does not tear down the
  bar.
- Wayland protocol errors are logged with the interface and object; the process
  exits cleanly rather than continuing with a corrupt surface.

## 12. Testing and verification

### Unit tests

- `/proc/stat` delta math, `/proc/meminfo`, hwmon parsing, `statvfs`, and
  network byte-rate deltas.
- Format-token expansion for clock, CPU, memory, temperature, disk, network,
  audio, battery, MPRIS, and custom commands.
- TOML validation: valid configs, each invalid type/key/color, and error
  locations.
- Custom-command JSON parsing, size limits, and malformed input.
- Text layout keys, glyph cache invalidation, and measurement stability.
- Bar layout: section spacing, center collision, hidden widgets, scale changes.
- Workspace layout and highlight math: stable slot widths, the 12px
  text-to-text gap, full-slot static highlight geometry, a centered highlight,
  and slot/text positions that do not depend on focus. These helpers do not
  require EGL/Wayland.
- Compositor event parsing using recorded JSON/IPC fixtures, including niri
  workspace/window events, snapshot mapping, and request/reply strings.

### Golden configuration tests

`tests/config/` parses the example config and a small matrix of valid and
invalid configs, then compares resolved schema output and diagnostic text. The
example config is also checked for every documented widget type.

### Manual verification matrix

- niri and sway, one and two outputs.
- Scales 1.0, 1.25, 1.5, and 2.0 with the bar at top and bottom.
- Output hotplug, resolution change, and scale change.
- Workspace click/scroll on both compositors.
- Tray: ARGB and IconName PNG icons, Passive filtering, activation, and missing
  tray host in reduced v1; SVG, drawer, and DBusMenu menus deferred.
- Config reload: valid edit, invalid edit, geometry change, atomic replace.
- Suspend/resume and compositor restart for IPC reconnect.

### Memory and performance measurement

`scripts/measure-memory.sh` reads `/proc/<pid>/smaps_rollup` after a fixed idle
settle interval and reports PSS, RSS, and USS. CPU idle is measured from
`/proc/<pid>/stat` over a fixed window. Results are recorded against NFR-1/NFR-2
rather than asserted from guesswork. Startup is measured from process start to
first mapped frame using log timestamps.

### CI

- Clang with `-Wall -Wextra` and C++23.
- Unit and golden-config tests.
- AddressSanitizer and UndefinedBehaviorSanitizer jobs; ThreadSanitizer is
  optional and targets the sampler/snapshot boundary if it is cheap to run.
- Wayland/EGL integration is verified manually or in a nested compositor; CI
  does not claim a real desktop session it cannot provide.

## 13. Build and packaging

- Clang + CMake + Ninja, C++23, warnings enabled. `obar_core` is built first;
  `obar` and `obar_tests` link it.
- Dependencies are found through CMake/pkg-config: `wayland-client`,
  `wayland-egl`, EGL, GLES3, FreeType, HarfBuzz, Fontconfig, `sd-bus` (libsystemd
  or elogind), `libpulse`, `toml++`, `yyjson`, and `stb_image`. `librsvg` is
  optional.
- `wayland-scanner` generates headers and private code from `protocols/*.xml`.
- Release builds do not enable sanitizers. Debug presets enable them.
- Install layout:
  - `$out/bin/obar`
  - `$out/share/obar/examples/obar.toml`
  - `$out/share/obar/examples/full.toml`
  - `$out/share/licenses/obar/LICENSE`
  - `NOTICE`/`CREDITS` as applicable
- Nix:
  - `flake.nix` exposes `packages.<system>.obar` and a `devShell`.
  - The dev shell provides Clang, CMake, Ninja, Wayland/Wayland protocols, EGL
    headers, FreeType, HarfBuzz, Fontconfig, libsystemd/elogind, libpulse,
    toml++, yyjson, and test dependencies.
  - The current host does not have Clang or the Wayland development libraries in
    its default shell; builds are expected to happen inside the flake dev shell.
- No NixOS module or Home Manager module is required for v1; packaging is a
  binary plus example config. A module can be added later without changing the
  runtime architecture.

## 14. Memory and performance budget

Targets from [`REQUIREMENTS.md`](REQUIREMENTS.md):

| Metric | Target |
| --- | --- |
| Idle PSS | below 30 MB |
| Idle RSS | below 50 MB |
| Idle CPU | below 0.3% of one core |
| Input latency | within one frame |
| Startup | visible bar within 200 ms |

Reference baseline from [`RESEARCH.md`](RESEARCH.md): Waybar 0.15.0 at
79.8 MB RSS / 40.7 MB PSS / 33.0 MB USS. The target is a prototype target and
will be revised only with measurements.

Techniques used to reach it:

- One process, one main loop, one renderer, one sampler thread.
- No toolkit, JavaScript engine, web view, or plugin runtime.
- One bar surface per output; tooltip, drawer, and menu surfaces only while
  visible.
- Shared system snapshots; no per-widget timers or threads.
- Glyph atlas and layout cache keyed by font, size, and scale.
- Fixed-capacity ring buffers where history is needed.
- On-demand redraw, full-surface damage in v1, no idle frame callbacks.
- Coalesced `timerfd` deadlines so equal intervals wake once.
- Cached textures with LRU release; drop album art, tray icons, and menus when
  their source disappears.
- Reused draw-list and vertex buffers; no steady-state per-frame heap churn.
- Small fixed data structures and `std::string_view` in hot paths.

## 15. Licensing and NOTICE rules

- `obar` is MIT-licensed under [`../LICENSE`](../LICENSE). New source files
  should carry an SPDX MIT identifier where the project adopts headers.
- **Tide Island is GPL-3.0.** It is an ideas-only reference for layer-shell,
  fractional scale, EGL, text caching, and event-loop structure. No Tide source
  code, snippets, shader code, or data files may be copied into this MIT
  project. Contributions that appear derived from Tide must be rewritten or
  rejected.
- **Noctalia is MIT.** Design ideas are borrowed freely. If any Noctalia source
  is actually copied, its copyright notice must be retained and the reuse
  recorded in `NOTICE`/`CREDITS`. The default remains "borrow the design,
  rewrite the small part".
- Every third-party dependency's license must be listed before release.
  `librsvg` remains optional so the default build does not require SVG support.
- `NOTICE` records attribution and third-party licenses; `CREDITS` records
  design references. Neither file may contain code copied from a GPL project.

## 16. Boundaries

This architecture intentionally excludes:

- GTK/Qt/QML/JS, Pango/Cairo, CSS, and Waybar config compatibility.
- A plugin system, Lua/Luau, or runtime widget loading.
- A generic group/container framework or scene graph.
- Per-widget threads, polling in draw, and an idle render loop.
- An IPC daemon, GUI settings application, or shell features beyond the bar.

Open questions that can change details without changing this shape are tracked
in [`DECISIONS.md`](DECISIONS.md).
