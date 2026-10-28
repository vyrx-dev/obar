# Decisions

This is the architecture decision log for `obar`. Accepted decisions describe
the current plan; pending decisions are genuinely open and must be resolved by
measurement, a prototype, or a small implementation experiment. The detailed
architecture is in [`ARCHITECTURE.md`](ARCHITECTURE.md).

A decision is not changed by editing history. A new decision supersedes an old
one and states the replacement explicitly.

## Accepted

### D-001: Language is C++23 with Clang

**Context.** The reference implementations (Tide Island and Noctalia) are C++23,
and the stack is C libraries: Wayland, EGL/GLES, FreeType/HarfBuzz/Fontconfig,
and sd-bus. C was considered for size, and Go was considered for tooling.

**Decision.** Implement `obar` in C++23 and build with Clang. Use RAII for
Wayland proxies, EGL resources, font faces, D-Bus objects, and file descriptors.
Use the standard library containers and `std::optional`/`std::expected` for
explicit error handling; do not introduce a general-purpose framework.

**Consequences.** C++ ownership rules must be followed carefully, but the
codebase avoids the manual cleanup burden of C and the cgo/runtime boundary of
Go. There is no GC or toolkit startup cost. The decision can be revisited only
if the prototype becomes unmaintainable in practice.

**Status.** Accepted.

### D-002: Configuration is TOML, without Waybar compatibility

**Context.** The current bar uses Waybar JSON plus CSS. That format exists to
serve GTK styling and hundreds of modules, not this project. The requirements
call for one readable file and explicitly exclude a CSS engine and Waybar
config compatibility.

**Decision.** Use TOML parsed with `toml++`. The final schema has three
top-level table groups: `[bar.main]` for the single bar definition (including
`modules_left`, `modules_center`, and `modules_right`), `[colors]` for the named
color tokens, and named `[widget.<name>]` tables. Keys are snake_case
(underscores), table names are literal, and every widget has an explicit
required `type`. The full schema is documented once in
[`ARCHITECTURE.md`](ARCHITECTURE.md) section 9.
[`../examples/obar.toml`](../examples/obar.toml) is the runnable example for the
currently accepted widgets, and [`../examples/full.toml`](../examples/full.toml)
documents the target module set. There is no CSS parser and no Waybar JSON
importer.

**Consequences.** Existing Waybar configurations must be rewritten by hand.
The schema is smaller and validation can produce precise errors, but it must be
kept stable. Migration is a documentation task, not a compatibility layer.
P-004 now covers only optional bar geometry, remaining per-widget tokens, and
validation details, not table or key naming.

**Status.** Accepted.

### D-003: Rendering uses direct GLES3 and EGL

**Context.** Tide uses OpenGL ES through sokol and demonstrates that a thin
layer-shell client can be small. A direct EGL path avoids another abstraction
layer, while sokol could reduce platform bootstrap work if the direct path
stalls.

**Decision.** Implement direct EGL + GLES3 with two shader families: a
rounded-rect/rect shader and a textured-quad shader. Use one EGL window and
context per output. `sokol_gfx` is an acceptable fallback only if the direct
bootstrap blocks the vertical slice; it is not the default and is not added
preemptively.

**Consequences.** The project owns EGL configuration, context creation, shader
compilation, and buffer management. There is no Vulkan or toolkit renderer.
Switching to sokol later would be a recorded decision and must happen before
widget rendering code depends on the direct path.

**Status.** Accepted; fallback trigger is tracked as P-005.

### D-004: Text uses FreeType, HarfBuzz, and Fontconfig

**Context.** Waybar uses GTK/Pango/Cairo machinery. Noctalia uses Pango and
Cairo. For bar labels, icons, and short values, that stack is heavier than
necessary. Tide shows that FreeType + HarfBuzz + Fontconfig is sufficient for
small text.

**Decision.** Use FreeType for rasterization, HarfBuzz for shaping, and
Fontconfig for family matching and fallback. Maintain a glyph atlas keyed by
font face, pixel size, and render scale, plus cached text layouts keyed by the
same inputs. Do not use Pango or Cairo.

**Consequences.** The project owns glyph caching, fallback traversal, and
baseline placement. Latin text and basic shaping (kerning, combining marks,
ligatures) are supported; complex-script and full bidirectional guarantees are
not claimed for v1. Memory and dependencies stay smaller than a Pango stack.

**Status.** Accepted.

### D-005: One process, one poll loop, one sampler thread

**Context.** The requirements forbid a busy loop and per-widget polling. The
state sources are file descriptors: Wayland, timers, inotify, sd-bus, compositor
IPC, signals, and child processes. System statistics come from blocking file
reads that should not run on the UI thread.

**Decision.** Run one main process with one `poll`-based event loop. Every event
source exposes an fd, and a single timerfd handles all deadlines. A single
sampler thread reads `/proc`, hwmon/sysfs, and `statvfs`, then wakes the main
loop through an `eventfd`. There are no per-widget threads. Custom commands and
actions are short-lived child processes.

**Consequences.** All UI, Wayland, EGL, D-Bus, and text work stays on the main
thread. Snapshot copies and wakeups must be cheap. Blocking calls are forbidden
in the loop. The sampler must not touch renderer or widget state. This model
makes idle behavior predictable and keeps memory bounded.

**Status.** Accepted.

### D-006: Compositor scope is niri and sway, with native backends

**Context.** The supported desktop is niri and sway. Shelling out to
`niri msg` or `swaymsg` for every update is slow, noisy, and hard to make
reliable. Noctalia isolates compositor behavior behind a platform interface.

**Decision.** Support niri and sway only. `WorkspaceBackend` abstracts a native
backend selected by the application from config (`auto`, `niri`, or `sway`):
persistent niri event-stream and action sockets with request/reply for actions,
or the sway/i3 IPC with workspace/window subscriptions. Workspace data and
actions never leak compositor protocol details into widgets.

**Consequences.** Other compositors are unsupported. Niri IPC changes are
contained in one backend. Backend failures degrade to a disabled workspace
widget rather than a crash. Adding another compositor is a new backend, not a
change to widgets.

**Status.** Accepted.

### D-007: No plugin system; custom commands are the extension mechanism

**Context.** The project exists to be small and understandable. A plugin API
brings loading, ABI, sandboxing, configuration, and security obligations. The
requirements explicitly exclude plugins, Lua/Luau, and a scripting runtime.

**Decision.** All widgets are compiled C++ types selected by explicit `type` in
TOML. `CustomCommandWidget` is the only extension point: it runs a configured
command on an interval or signal and parses text or limited JSON output. There
is no plugin loader, dynamic library interface, or embedded runtime.

**Consequences.** Users cannot add a new compiled widget without rebuilding
`obar`. They can still integrate arbitrary data by writing a small command that
emits text/tooltip/class. The configuration is trusted user code and commands
run with the user's privileges; this must be documented.

**Status.** Accepted.

### D-008: The tray drawer is native to the tray widget

**Context.** The Waybar setup wraps the tray in `group/tray-drawer`. A generic
group abstraction would be needed to reproduce that literally, but this project
has no other use for groups.

**Decision.** When the drawer is implemented, `TrayWidget` will own it and its
chevron, including the drawer surface, item row, and open/close state. There is
no generic group, container, or accordion abstraction. The configuration will
expose only tray options such as drawer enablement and item spacing. Reduced v1
implements the tray icons and activation but not the drawer.

**Consequences.** The code is simpler and the drawer can be tuned to tray
behavior. A second drawer-like feature would need its own implementation or a
future refactor; it should not motivate a generic group framework now. The
drawer itself is deferred; reduced v1 implements only the inline tray icons.

**Status.** Accepted; drawer deferred, reduced v1 without it implemented
2026-10-29.

### D-009: Project license is MIT; Tide is ideas-only; Noctalia is attributed

**Context.** `obar` is MIT. Tide Island is GPL-3.0 and cannot be copied into an
MIT project without changing the project license. Noctalia is MIT and allows
reuse with its notice.

**Decision.** Keep `obar` MIT. Treat Tide as an ideas-only reference; do not
copy its source, shaders, snippets, or data files. If Noctalia source is copied,
retain its copyright notice and record the reuse in `NOTICE`/`CREDITS`; design
ideas are credited in `CREDITS`. Record third-party licenses before release.

**Consequences.** Clean-room review of contributions is required. Direct code
reuse from Tide is prohibited. Any future GPL reuse would require a deliberate
project-wide relicense decision; it is not planned. Attribution files become
part of the release checklist.

**Status.** Accepted.

### D-010: Dependency set and alternatives

**Context.** The runtime dependency set must stay small, while covering
Wayland, GPU, text, D-Bus, audio, configuration, icons, and tests. The host
currently lacks Clang and Wayland development libraries in its default shell.

**Decision.** Use:

- `wayland-client`, `wayland-egl`, `wayland-scanner` for protocol transport and
  code generation.
- EGL + GLES3 for rendering.
- FreeType, HarfBuzz, and Fontconfig for text.
- `sd-bus` from libsystemd (or elogind) for UPower, NetworkManager, MPRIS, and
  tray D-Bus.
- `libpulse` for audio; it works with PipeWire's PulseAudio compatibility.
- `toml++` for configuration.
- `yyjson` or a tiny validated JSON parser only for custom-command output.
- `stb_image` for PNG/JPEG decoding.
- Optional `librsvg` for SVG tray icons only; the default build does not
  require it.
- Catch2 or a small assertion harness for tests.
- CMake + Clang + Ninja for the build.

No GTK, Qt, QML, JavaScript, Pango, Cairo, or GLib application framework.

**Consequences.** Packagers need the listed development libraries. sd-bus may
come from libsystemd or elogind depending on the distribution. librsvg can be
enabled later without making SVG mandatory. Every optional dependency must not
become a hard runtime requirement.

**Status.** Accepted; SVG support remains P-008.

### D-011: Verification combines unit, golden, manual, and measurement tests

**Context.** The project has parsers, formatters, config validation, layout,
and compositor protocol handling that can be tested without a desktop. The
visual and memory behavior still needs a real Wayland session.

**Decision.** Add unit tests for parsers/formatters and config validation,
golden tests for example and invalid configurations, and a documented manual
matrix for niri/sway, multi-monitor, fractional scaling, hotplug, tray, and
reload. Measure idle memory from `/proc/<pid>/smaps_rollup` (with a script) and
CPU from `/proc/<pid>/stat`. Run Clang builds and unit tests in CI with
AddressSanitizer and UndefinedBehaviorSanitizer; use ThreadSanitizer only where
it adds value at the sampler boundary.

**Consequences.** CI cannot fully replace a compositor session; manual
verification is an explicit release step. Memory and CPU numbers are reported
against NFR-1/NFR-2 rather than assumed. Tests must stay fast enough to run on
every change.

**Status.** Accepted.

### D-012: Build with CMake and package with Nix

**Context.** The project must build from a clean Nix dev shell with Clang and
CMake. The current host has no Clang or Wayland development libraries in its
default shell, so the build environment must be reproducible.

**Decision.** Use CMake with Ninja and C++23, producing `obar`, `obar_core`, and
`obar_tests`. Provide a Nix flake with a package and a dev shell containing the
compiler, CMake, protocol scanner, and all dependencies. Install the binary,
example configuration, license, and notices. Do not require a NixOS module or
Home Manager module for v1.

**Consequences.** Nix users get reproducibility and a known-good toolchain.
The flake must be maintained as dependencies change. Non-Nix users still need a
documented dependency list. The default host shell is not assumed to be usable.

**Status.** Accepted.

### D-013: Reduced v1 tray scope is ARGB icons and left-click activation

**Context.** FR-16 originally asked for a right-click tray menu, while the
acceptance criteria allowed documenting missing menu support. The drawer and
DBusMenu are both substantially larger than SNI activation, so the tray ships
in stages to keep the first step reviewable.

**Decision.** Reduced v1 ships StatusNotifierItem `IconPixmap` icons,
XDG-hicolor PNG `IconName` lookup, Passive-item filtering, and left-click
activation. `IconPixmap` keeps precedence; unresolved names draw a visible
neutral placeholder. The native tray drawer/chevron, right-click DBusMenu menus
(including submenus), SVG decoding, hover, and tooltips are deferred and
explicitly documented as known v1 limitations. The service boundaries and
configuration must stay asynchronous and optional so those features can be
added without changing the bar model.

**Consequences.** Some tray applications are only partially usable in v1, and
items that expose only SVG or an unresolvable icon name show a placeholder. The
tray widget, service boundaries, and configuration do not need to change when
the drawer and DBusMenu support land; the drawer surface, menu surface, and SVG
decoder are added separately.

**Status.** Accepted; reduced v1 implemented 2026-10-29, including PNG
`IconName` lookup and Passive filtering.

### D-014: Horizontal module spacing follows the Waybar CSS model

**Context.** The reference Waybar uses `spacing = 0`, no window edge padding,
`margin: 2px 2px 0 0` and `padding: 2px 6px` on right-side text modules, and no
padding or margin on workspaces. The first obar layout hardcoded an 8px edge
inset and drew widget text directly against adjacent text, so it did not match
the real bar.

**Decision.** Add `[bar.main] edge_padding` (integer 0..64, default 0) and
optional per-widget horizontal `padding`, `padding_left`, `padding_right`, and
`margin` keys (integer 0..64). Defaults are `padding_left = 6`,
`padding_right = 6`, and `margin = 2`, except workspaces, which defaults all
three to 0. `padding` is a shorthand for both sides; the specific keys override
it regardless of TOML order. Margin applies to the right side. Section width includes padding, margin, and `spacing`; hidden
widgets contribute nothing. Left and right sections are inset by
`edge_padding`; the center stays centered. Hit testing uses the outer padded
box and subtracts the padding before dispatching to the widget. This is a small
layout/config model, not a CSS parser: there is no vertical padding, border, or
arbitrary style support yet.

**Consequences.** With the defaults and `spacing = 0`, workspaces start at x=0,
adjacent right-side text modules are about 14px apart, and the last right module
is about 8px from the right edge (6px padding + 2px margin). Existing configs
without the new keys keep these defaults. Per-edge overrides group CPU and
temperature like one module (CPU 6/3 + margin 0, temperature 3/6 + margin 2, a
6px text-to-text gap). The settings UI and richer CSS-like
styling remain deferred.

**Status.** Accepted.

## Pending

Pending decisions use the same fields, with a provisional position so
implementation can proceed without silently inventing a final answer.

P-001 (tray menu depth) was resolved by D-013 and is no longer pending.

### P-002: Tooltip scope in v1

**Context.** FR-18 requires tooltips for modules that request them, but the
requirements also list tooltip scope as an open question. Tooltips add surfaces,
hover timing, and text wrapping that must not compromise the idle path.

**Decision (provisional).** Implement one simple text tooltip surface for
widgets that enable it, with a configured hover delay and no rich markup,
images, or interactive content. Defer advanced layout and tooltip-only actions.

**Consequences.** Tooltips can be added without a toolkit or per-widget
surfaces. If the prototype shows that tooltips are the main source of
complexity or idle wakeups, they can be deferred until after the module set
works.

**Status.** Pending.

### P-003: Memory target validation

**Context.** NFR-1 targets below 30 MB PSS and 50 MB RSS idle with the full
module set. These are prototype targets, not measured results for this stack.

**Decision (provisional).** Keep the targets. Build a vertical slice, measure
with `smaps_rollup`, then revise the target only with data and record the
measurement. Do not trade correctness or text quality for an unvalidated number.

**Consequences.** The first prototype may fail the target and require
optimization or a revised requirement. The measurement method and environment
must be reported with the result.

**Status.** Pending.

### P-004: Remaining configuration token and validation details

**Context.** D-002 fixes the table and key schema, and
[`ARCHITECTURE.md`](ARCHITECTURE.md) section 9 documents it once. The remaining
open details are optional bar geometry keys, per-widget format tokens, color
value syntax, state-token vocabulary, and validation messages.

**Decision (provisional).** Keep the frozen `[bar.main]`, `[colors]`, and
`[widget.<name>]` shape with snake_case keys. Add tokens or fields only when a
real widget needs them; keep required fields explicit, reject unknown keys, and
document tokens per widget. Do not add a fallback CSS or Waybar importer.

**Consequences.** New per-widget fields may be added as widgets are implemented,
but the table and key naming does not change. Early configs may still need small
token migrations. The schema stays smaller and clearer than a
compatibility-driven one.

**Status.** Pending.

### P-005: Renderer fallback to sokol

**Context.** D-003 chooses direct EGL/GLES3. The fallback exists only for the
case where direct platform bootstrap becomes a time sink or cannot be made
reliable on the target systems.

**Decision (provisional).** Use direct EGL/GLES3 unless the vertical slice
cannot map a surface and paint within the initial implementation phase. Decide
before widget rendering depends on renderer internals. A fallback must preserve
the same draw-list and text-atlas interfaces.

**Consequences.** Indecision would create duplicate renderer work. If taken,
the fallback adds a dependency and must be recorded as a superseding decision.

**Status.** Pending.

### P-006: Final project name

**Context.** The requirements list the final name as an open question. All
current documentation uses `obar`, and the repository is named `obar`.

**Decision (provisional).** Continue with `obar` for code, config paths, and
documentation. Revisit only before the first public release; renaming after
packaging would be costly.

**Consequences.** A late rename would touch the binary name, config directory,
Nix package, and docs. The current name is therefore the default unless there is
a strong reason to change it.

**Status.** Pending.

### P-007: Custom-command JSON compatibility

**Context.** Waybar custom modules accept JSON with `text`, `tooltip`, and
`class`. FR-17 requires JSON or plain output, `{text}`, tooltip, and a CSS-like
state class. Full Waybar JSON compatibility is not required.

**Decision (provisional).** Support plain text and a small JSON object with
`text`, `tooltip`, and `class`. Treat `class` as a validated state token, not a
CSS class. Do not implement the full Waybar custom-module schema.

**Consequences.** Existing scripts that only emit these fields work unchanged.
Scripts relying on other Waybar fields need adjustment. Invalid output degrades
to the disabled state with a rate-limited error.

**Status.** Pending.

### P-008: SVG tray icons

**Context.** RESEARCH proposes PNG/ARGB first and optional `librsvg` for SVG.
Tray applications vary in which icon formats they publish. ARGB `IconPixmap`
and XDG theme PNG `IconName` lookup are now implemented with libpng.

**Decision (provisional).** Keep PNG/ARGB first. Add `librsvg` only if real tray
items in the target session require SVG. Keep SVG out of the default dependency
set.

**Consequences.** Icon-name-only items resolve to a PNG when their theme
provides one; an SVG-only icon falls back to a visible neutral placeholder. The
optional SVG dependency must not change the default build's license or package
requirements.

**Status.** Pending (PNG icon-theme lookup implemented 2026-10-29).

### P-009: Network backend fallback

**Context.** The lean path is NetworkManager D-Bus for SSID/interface/state and
`/proc/net/dev` for throughput. RESEARCH notes that network state varies by
backend and asks for an explicit fallback.

**Decision (provisional).** Use NetworkManager as the primary source. If it is
unavailable, show a documented disconnected/unavailable state rather than
silently reading a different daemon. Consider an iwd or wpa_supplicant fallback
only if the target machines require it.

**Consequences.** Systems without NetworkManager lose Wi-Fi details in v1.
Adding a fallback later should stay inside the network service and not leak into
widgets.

**Status.** Pending.
