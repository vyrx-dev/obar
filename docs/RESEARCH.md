# Research

Research date: 2026-10-26

This file records what exists in the repositories in this directory, what is
worth reusing, what must be avoided, and why the proposed stack looks the way it
does. It is a working document, not a promise that every idea survives the
prototype.

## 1. Method

I read:

- the live Waybar configuration in `~/.config/waybar/`
- the Tide Island source in `Tide-Island-New/`
- the Noctalia source and docs in `noctalia/`
- the license files of both projects
- the running Waybar process and its memory use

The goal was not to find code to copy. The goal was to find the smallest set of
proven ideas that lets us build a bar with the same daily behavior and a much
smaller footprint.

## 2. Summary

| Project | Language / stack | Size | License | What it is | Value to `obar` |
| --- | --- | --- | --- | --- | --- |
| Waybar 0.15.0 | C++ with GTK3/gtkmm, JSON config + CSS | Mature, broad | MIT | General-purpose Waybar | Behavior reference and module checklist |
| Tide Island (new) | C++23, OpenGL ES via sokol, EGL, FreeType/HarfBuzz | ~8.8k LOC (including ~2.7k lyrics code) | GPL-3.0 | Small animated island, not a bar | Wayland/EGL/text-loop reference; ideas only |
| Noctalia | C++23, OpenGL ES, Pango/Cairo, GLib, sdbus-c++ | ~342k LOC full shell | MIT | Full native desktop shell with 33 bar widgets | Widget/service/UX blueprint; MIT reuse possible |

Current machine baseline while Waybar is running on sway:

```text
Waybar 0.15.0
RSS  79,800 kB
PSS  40,683 kB
USS  33,020 kB
```

That is the number to beat, not a theoretical target.

## 3. Waybar

### What it is good at

- Very broad module set and years of edge-case handling.
- The configuration in `~/.config/waybar/config` is a compact description of
  exactly what a real user wants in a bar.
- The module names and options are a useful test checklist.

### What makes it heavy for this use case

- GTK3/gtkmm is a large dependency and is reflected in the idle RSS/PSS above.
- The bar is part of a larger toolkit and theme system.
- A CSS parser and GTK style machinery are more than this bar needs.

### What to keep

- The module list and daily interactions, mapped in [`MODULES.md`](MODULES.md).
- The style intent: dark background, 11px Inter, grouped padding, warning and
  critical colors, workspace active/occupied/empty states.
- The JSON output convention of custom scripts (`text`, `tooltip`, `class`).

### What not to keep

- GTK, gtkmm, CSS, and Waybar config compatibility.
- Generic module machinery that exists to support hundreds of combinations we
  do not need.

## 4. Tide Island (new)

Tide is the closest reference for the rendering and Wayland layer.

### Relevant facts

- Entry point: `Tide-Island-New/src/app/main.cpp`.
- Platform layer: `src/backend/wayland.cpp` owns the layer-shell surface,
  fractional-scale, viewporter, EGL, pointer input, and timerfd integration.
- Rendering: `src/graphics/renderer.cpp` with OpenGL ES 3 through sokol.
- Text: `src/graphics/text.cpp` uses Fontconfig, FreeType, and HarfBuzz, with a
  per-font glyph bitmap cache and an unsupported-codepoint set.
- Event style: `src/app/API.cpp` redraws only when `need_redraw` is set, then
  waits on timers. There is no unconditional render loop.
- Configuration is effectively empty (`src/backend/config.cpp`); the project is
  a clock/lyrics/music island, not a general bar.

### What is worth learning from

- A thin layer-shell + EGL + GLES client can be very small.
- The text stack does not need Pango/Cairo. FreeType + HarfBuzz + Fontconfig is
  enough for bar labels and is a good fit for a low-memory target.
- Cache glyph bitmaps and measure text once, not every frame.
- Use `timerfd` (and the Wayland fd) in a poll loop; redraw on demand.
- Handle fractional scale and viewporter explicitly from the start. Retrofitting
  them is painful.

### What Tide does not provide

- No bar, no sections, no widget model, no config schema, no module system.
- No workspaces, tray, network, audio, battery, MPRIS, or system monitoring.
- No plugin/config/hot-reload story.

### License warning

Tide Island is **GPL-3.0**. Its source cannot be copied into this MIT project.
It can be studied for architecture and behavior. If we ever want to lift code
directly, the whole project would need to become GPL-3.0. That is a deliberate
decision, not something to do by accident.

## 5. Noctalia

Noctalia is the closest reference for the bar modules and the data layer.

### Relevant facts

- Native Wayland + OpenGL ES, no Qt/GTK (`README.md`).
- Poll-based main loop with a `PollSource` interface; Wayland, D-Bus, inotify,
  and timers all expose file descriptors (`ARCHITECTURE.md`).
- Bar model: `src/shell/bar/bar.h`, `widget.h`, `widget_factory.cpp`.
- Each widget has an explicit `create()`, `layout()`, and `update()` lifecycle.
- 33 documented bar widgets under `docs/user/bar/widgets/`.
- Systems we care about already exist:
  - `src/system/system_monitor_service.h`: CPU, RAM, swap, temperature, GPU,
    network, disk, load average, with a sampling thread and history ring.
  - `src/compositors/niri/niri_runtime.*` and `niri_workspace_backend.*`:
    persistent niri event-stream socket, workspaces, windows.
  - `src/compositors/sway/sway_workspace_backend.cpp`: i3/sway IPC, workspaces,
    tree, window counts.
  - `src/dbus/upower/upower_service.h`: battery state and charge limits.
  - `src/dbus/network/*`: NetworkManager/iwd/wpa_supplicant backends.
  - `src/pipewire/pipewire_service.h`: PipeWire volume, mute, devices, streams.
  - `src/dbus/mpris/mpris_service.h`: MPRIS players, metadata, controls.
  - `src/dbus/tray/tray_service.h`: StatusNotifierItem and DBusMenu.
- Uses Pango/Cairo for text and GLib/sdbus-c++ for services. That is fine for a
  full shell, but it is more machinery than a bar needs.

### What is worth learning from

- The explicit widget lifecycle and the separation of services from widgets.
- A single system-monitor sampler shared by all widgets, with history.
- Native compositor backends instead of shelling out for every update.
- The tray drawer pattern (`drawer`, `pinned`, `hide_passive`) as a direct
  replacement for Waybar's `group/tray-drawer`.
- TOML with named widgets and per-widget settings, instead of JSON + CSS.
- Poll-source discipline: every event source has an fd, and the loop blocks.

### What not to bring over

- The full shell scope: launcher, control center, notifications, lock screen,
  wallpaper, calendar, weather, clipboard, desktop widgets, plugins.
- The Luau/plugin runtime and plugin API.
- Pango/Cairo/GLib unless the prototype proves they are needed. They add memory
  and dependency weight.
- The settings GUI and its override/state files.
- The large 342k-LOC architecture. We want the ideas, not the tree.

### License

Noctalia is **MIT**. Reusing small pieces is possible if the copyright notice is
kept and attribution is added. Extracting a widget usually drags in
`ConfigService`, `Renderer`, UI controls, and service initialization, so the
default should still be "rewrite the small part, borrow the design".

## 6. Reuse / tweak / avoid

| Area | Decision | Source |
| --- | --- | --- |
| Layer-shell + EGL setup | Model on Tide | Tide, idea only |
| Fractional-scale + viewporter | Implement from day one | Tide/Noctalia |
| Text rendering | FreeType + HarfBuzz + Fontconfig, glyph atlas | Tide idea |
| Pango/Cairo | Avoid for v1 | Noctalia uses it, but it is not needed |
| Renderer | Minimal GLES3, rect + textured quad shaders | Tide idea, direct implementation |
| Event loop | `poll` over Wayland/timerfd/inotify/D-Bus/IPC fds | Noctalia pattern |
| Widget lifecycle | `create` / `measure` / `layout` / `update` / `draw` | Noctalia pattern, simplified |
| Config | TOML with named widgets | Noctalia pattern |
| Workspaces | Niri event stream + sway IPC | Noctalia backends as reference |
| System stats | One sampler, `/proc`, hwmon, statvfs | Noctalia service shape |
| Battery | UPower over sd-bus | Noctalia/Waybar behavior |
| Audio | libpulse (works with PipeWire's pulse server) | Simpler than native PipeWire |
| Network | NetworkManager D-Bus + `/proc/net/dev` | Lean read-only path |
| MPRIS | sd-bus MPRIS client | Noctalia/Waybar behavior |
| Tray | StatusNotifierItem + DBusMenu; drawer | Noctalia drawer pattern |
| Custom scripts | `exec` + interval + JSON | Waybar behavior, no plugin runtime |
| GTK/Qt/QML/JS | Avoid | All three projects show why |

## 7. Language decision

The user asked for C/Clang first, with Go considered if it can match the
performance and memory profile.

### Recommendation: C++23 compiled with Clang

Reasons:

1. **The reference implementations are C++23.** Tide and Noctalia both use
   C++23. The Wayland, EGL, FreeType/HarfBuzz, and D-Bus code we study is C++.
   Translating ideas is cheaper than translating an entire ecosystem.
2. **RAII is a real maintainability win** for Wayland proxies, EGL resources,
   font faces, D-Bus objects, and file descriptors. A hand-written C bar would
   spend most of its code on ownership and cleanup.
3. **No runtime tax.** A C++ bar does not start a GC, a JS engine, or a toolkit
   event loop. Memory is mostly the renderer, fonts, textures, and our own
   buffers.
4. **The standard library is enough.** We do not need a framework. `std::string`,
   `std::vector`, `std::optional`, `std::variant`, and `std::span` cover the
   data model. We can avoid exceptions in hot paths and keep error handling
   explicit.

### Why not C

C would be smaller in theory, but the ownership work for Wayland protocol
objects, EGL, D-Bus, font caches, and dynamic arrays would dominate the codebase.
It is not more maintainable for this project.

### Why not Go (for v1)

Go is viable: `godbus` can handle D-Bus cleanly, JSON/TOML are easy, and the
runtime's baseline memory is modest. The problem is the rest of the stack:

- Wayland, EGL/GLES, FreeType, HarfBuzz, and Fontconfig are C libraries. Go
  needs cgo for all of them, which reintroduces C ownership rules and makes the
  event loop cross the Go/C boundary.
- A Go runtime adds GC and background goroutines. That does not automatically
  mean higher memory, but it removes the direct "pay only for what you use"
  property we want.
- There is no Go equivalent of Tide/Noctalia to study for this exact stack.
  We would be translating twice: C++ design to Go, then cgo to the libraries.
- The likely result is similar latency and slightly higher memory, not a clear
  win for this use case.

Go would be a reasonable choice for a prototype or for a contributor who wants
to own the whole thing in Go. It is not the recommended first implementation.
This decision can be revisited if the C++ prototype becomes unpleasant.

## 8. Dependency and license plan

Proposed runtime/build dependencies:

| Need | Choice | Notes |
| --- | --- | --- |
| Wayland | `wayland-client`, `wayland-egl` | Layer shell, fractional-scale, viewporter, xdg-shell protocol XML |
| GPU | EGL + GLES3 | No Vulkan, no GTK |
| Text | FreeType, HarfBuzz, Fontconfig | Lighter than Pango/Cairo |
| D-Bus | `sd-bus` from libsystemd (or elogind) | UPower, MPRIS, NetworkManager, tray |
| Audio | `libpulse` | Works with PipeWire's PulseAudio compatibility |
| Config | `toml++` (MIT) | Header-only, same family Noctalia uses |
| Custom JSON | `yyjson` (MIT) or a tiny validated parser | Only for `custom` module output |
| Images | `stb_image` (public domain/MIT) | PNG/JPEG/icon data |
| SVG icons | optional `librsvg` | Defer if the tray works with PNG/ARGB |
| Build | CMake + Clang | C++23, `-Wall -Wextra`, sanitizers in CI |
| Tests | Catch2 or a tiny assertion harness | Unit tests for parsers and format tokens |
| Packaging | Nix flake + dev shell | Current host has no Clang or Wayland dev libs in the default shell |

License rules:

- Project license stays MIT.
- No Tide GPL code, snippets, or copied data files.
- Noctalia MIT reuse must keep its copyright notice and be recorded in a
  `NOTICE`/`CREDITS` file.
- Every third-party dependency's license must be listed before release.

## 9. Low-memory and smoothness techniques

These are the concrete things that make the target plausible:

- One process, one event loop, one renderer.
- No GTK, Qt, QML, JavaScript, or web view.
- One bar surface per output; tooltips, drawers, and menus are created only when
  visible and destroyed when closed.
- One shared system sampler, not one timer/thread per widget.
- Glyph atlas and cached text layouts keyed by font, size, color, and scale.
- Ring buffers for graphs/history with fixed capacity.
- Redraw only when state or animations change. No idle frame loop.
- `timerfd` deadlines are coalesced so multiple 2-second widgets wake once.
- Custom commands run on their configured interval or signal, never per frame.
- Release icon and album-art textures when the source disappears.
- Do not keep decoded wallpapers, album art, or tray menus that are not shown.
- Prefer small fixed data structures over per-frame heap allocation.
- Measure PSS, not just RSS, and record it in CI/manual reports.

## 10. Risks

| Risk | Impact | Mitigation |
| --- | --- | --- |
| Tray/DBusMenu is complex | High | Ship icons + activate first; add menus as a separate phase |
| Tray SVG icons | Medium | PNG/ARGB first, optional librsvg later |
| Network state varies by backend | Medium | NetworkManager D-Bus as primary, `/proc/net/dev` for rates, explicit fallback |
| Niri IPC changes | Medium | Keep all niri details in one backend; no leaks into widgets |
| Fractional scaling / text crispness | Medium | Implement scale-aware text and viewporter from the start |
| Waybar format token expectations | Low | Define a documented subset; do not chase full compatibility |
| GPL contamination from Tide | High | Clean-room implementation; review diffs for copied code |
| Scope creep into a shell | High | Enforce non-goals in [`REQUIREMENTS.md`](REQUIREMENTS.md) |
| Memory target missed | Medium | Build a vertical slice and measure before adding all modules |
| Dev environment missing Clang/Wayland libs | Low | Add a Nix flake/dev shell in phase 1 |

## 11. Recommendation

Proceed with:

- **C++23 + Clang + CMake**
- **TOML configuration**, not Waybar JSON/CSS
- **Direct GLES3 renderer** with FreeType/HarfBuzz text
- **One process, one poll loop, one system sampler**
- **Native niri and sway backends**
- **A vertical slice first**: layer surface + clock + workspaces + one system
  stat, measured before adding the rest

Use Tide as the rendering/Wayland reference (ideas only) and Noctalia as the
module/service/UX reference (MIT, attributed reuse where sensible). Keep the
scope at one bar with the requested module set, not a desktop shell.
