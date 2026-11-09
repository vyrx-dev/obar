# 0001. Stack: Go with a direct Wayland client

| | |
|---|---|
| Status | Accepted, 2026-11-09 (owner approved pure Go) |
| Date | 2026-11-09 |
| Phase | 0, research and stack decision |
| Inputs | `docs/brief.md`, `docs/research/*.md`, `docs/research/phase-0-spikes/REMEASURED.md` and the per-spike notes |

## Context

Obar must reproduce the owner's Waybar exactly (28 px, bottom edge, `#121212`, Inter 11 px weight 600, module order and gaps from `waybar-env.md`) and then add Tide Island-style interactive menus. The stated priorities are low memory and CPU, few dependencies, code a stranger can read, event-driven updates, and incremental delivery of menus. Qt/QML and Rust are excluded by the owner; C++ and Go are open.

Three throwaway spikes were built and measured on the live niri 26.04 session (HDMI-A-1, 1920x1080, scale 1) on 2026-11-08/09. Each drew a 28 px full-width bar with three labels and a 220x140 popup with a 200 ms scale/fade. All numbers below are from `docs/research/phase-0-spikes/REMEASURED.md`, which supersedes the first-build numbers in the spike notes. "Pure Go" here means a Go application with no GTK/Qt toolkit; text is FreeType through cgo.

## Decision

Obar is written in **Go with no UI toolkit**: a direct Wayland client, one `wl_shm` ARGB8888 layer surface per output, `zwlr_layer_shell_v1` generated from the vendored protocol XML, FreeType text with per-rune advances and a fallback face, and `godbus/dbus/v5` for MPRIS, UPower, NetworkManager, power profiles (`powerprofilesctl` or its D-Bus interface) and the StatusNotifierItem host. Popups are second layer surfaces with explicit margins; menus are a small row-list component we draw and hit-test ourselves. The Wayland plumbing starts from wlbar's MIT code (1,465 lines adapted for the spike; wlbar's full Wayland layer is ~4,843 lines) plus the generated layer-shell binding (751 lines), vendored under `internal/` with attribution, rather than from scratch. Measured cost: 8.27 MB idle RSS, 2 process-wide context switches in 60 s, 12 shared libraries, 3.66 MB binary, 5.42 s cold build.

## Shortlist

Kept for the spike: gotk4 + gtk4-layer-shell; pure Go + go-wayland; C++20 + wayland-client + wlr-layer-shell + cairo/Pango.

Eliminated outright:

- Qt/QML (Tide Island's stack): rejected by the owner; the QML runtime and Qt dependency tree are what Obar replaces.
- Rust: excluded by the owner. Not evaluated.
- Toolkits without `wlr-layer-shell`: Fyne; `puregotk` (experimental, no layer-shell in its GIR set); `go-wlroots` (compositor binding, not a client). Without layer-shell there is no bar.
- `lys-ui`: one day old at review, 245,786 lines, requires a Go version not then installed, zero importers. Unproven.
- GNOME is out of scope for every candidate: it has no layer-shell.

The C++ spike deliberately uses a lighter stack than Noctalia: C++20 + wayland-client + layer-shell + cairo/Pango, not Noctalia's C++23 + GLES/EGL custom scene graph. This keeps the comparison to "C++ without a toolkit". Adopting Noctalia's exact shell layer would add tens of thousands of lines (its `src/shell` alone is ~162k lines) and is not a realistic baseline for a bar.

## Measured comparison

| Metric (60 s idle unless stated) | gotk4 + GTK4, cairo | pure Go + go-wayland | C++20 + cairo/Pango |
|---|---|---|---|
| Time to first frame | 85.6-103.0 ms | 13.7 ms | 15.0 ms |
| Idle RSS start / end / peak | 58.5-59.3 MB | 8.27 MB | 23.08 MB |
| Idle CPU | 0.00 % | 0.00 % | 0.00 % |
| Idle context switches (wakeup proxy) | 0 (three runs) | 2 | 0 |
| CPU, five open/close cycles | 60-80 ms (1.2-1.6 %) | 40 ms (0.8 %) | 150 ms (3.0 %) |
| Shared libraries (`ldd`) | 108 | 12 | 44 |
| Binary | 18.8 MB | 3.66 MB | 38,104 B |
| Cold build | 640 s | 5.42 s | 2.00 s |
| Spike source | 194 app lines | 150 app + 102 new plumbing + 1,465 adapted + 751 generated | 149 app lines (generated protocol excluded) |

GTK also runs on its default Vulkan renderer: first frame 1.01 s, idle RSS 144.8 / 145.0 / 145.0 MB, 0.00 % idle CPU, 1 context switch. Cairo is the only defensible GTK mode for this project, so the table uses it.

The GTK cold build was measured in the system `nix-shell` (GTK 4.22.4, Go 1.26.10); the locked flake (GTK 4.24.0, Go 1.27.3) was rebuilt warm. The cost is gotk4 cgo generation, so the 10-minute class is unchanged.

Idle context switches are summed across every thread, not read from `/proc/<pid>/status` alone. Three saved GTK cairo runs all show 0; an earlier unsaved run showed 1,510 while the pointer was active, so the metric is sensitive to pointer/compositor activity. All three are effectively idle; wakeups are not the differentiator, memory and dependencies are.

Sources: `docs/research/phase-0-spikes/measurements/gotk4-cairo-run2.txt`, `docs/research/phase-0-spikes/measurements/gotk4-vulkan-current.txt`, `docs/research/phase-0-spikes/measurements/go-wayland-current.txt`, `docs/research/phase-0-spikes/measurements/cpp-cairo-current.txt`.

| Axis | gotk4 + GTK4 | pure Go | C++ + cairo/Pango |
|---|---|---|---|
| Layer-shell | gtk4-layer-shell 1.3.0 through a Go binding last committed 2024-01-09 (1 star). Spike: 1920x28 at y=1052, exclusive zone 28, namespace `obar-gotk4`. | Generated `zwlr_layer_shell_v1` (751 lines) plus hand-encoded string requests. Spike: 1920x28, exclusive 28, `obar-go`. | `wayland-scanner`-generated protocol, no helper library. Spike: 1920x28, exclusive 28, `obar-cpp`. |
| Animation | `Widget.AddTickCallback` and `gdk.FrameClock`, with `GtkRevealer`/opacity helpers available; five cycles cost 60-80 ms CPU. | `wl_surface.frame` callbacks plus a hand-written cubic ease; five cycles cost 40 ms CPU. Every transition is our code; the spike scales with nearest-neighbour sampling, so the figure is indicative. | Same frame-callback mechanism; five cycles cost 150 ms because the spike re-lays out Pango text each frame. Caching layouts would close most of that gap. |
| Popup positioning | Second layer window at x=12..231, y=912..1051. GTK popovers are advertised by gtk4-layer-shell but were never tested. | Second layer surface at x=107, y=912, margin computed from the clicked label. No compositor flip or clamp; outside click not implemented. | Second layer surface at x=24..243, y=912..1051, kept mapped and transparent when closed (niri remap shortcut). |
| Menus and styling | Widgets, CSS, focus and autohide come from GTK. CSS installed at priority 900 to override the user theme; leakage not visible in screenshots but not a true reset. | Drawn rows plus hit test; colours and sizes are code constants. No CSS; the Waybar stylesheet is translated into drawing values. | Same as pure Go, with cairo paths and Pango layout as the primitives. |
| System integration | `godbus` for MPRIS/UPower/NM/profiles; audio through `pactl subscribe`/`wpctl` events or libpulse; SNI host and dbusmenu parsing hand-written; gdk-pixbuf decodes tray icons. | Same `godbus` clients; audio through `pactl subscribe`/`wpctl` events; SNI host and dbusmenu hand-written; icon decode through `x/image`. | `sdbus-c++` or GDBus; audio can link libpulse/PipeWire directly or use the same event stream; SNI host and dbusmenu hand-written (Noctalia's is ~6,000 lines, full-featured). |
| Dependency footprint | GTK4 + gtk4-layer-shell + gobject-introspection + fontconfig/Inter, 108 libs; gotk4 is MPL-2.0. | Go + FreeType + fontconfig/Inter (+ zlib/png/bz2/brotli), 12 libs; permissive throughout (godbus BSD-2, go-wayland MIT, x/image BSD-3). | libwayland, cairo, Pango/glib/HarfBuzz/FreeType/fontconfig/Inter, 44 libs; LGPL/MPL/MIT. |
| Build and cross-distro | cgo + GTK dev headers + gobject-introspection; Debian trixie ships gtk4-layer-shell 1.0.4 against nixpkgs 1.3.0. Cold build 640 s. | cgo only for FreeType; Go toolchain + `freetype2` pkg-config. Easiest to package and build on a clean machine. | gcc + wayland/cairo/pango dev + wlr-protocols XML; 2 s build; more packages than Go but no toolkit stack. |
| Maintainability | Least code. gotk4 is maintained (`v0.4.1`, 2026-08-09); its layer-shell binding is the weak link (last commit 2024-01-09), and a GTK major change is out of our control. | Largest code, and we own the Wayland/input/render layer on an archived client (last upstream commit 2023-01-30; `PutString` worked around for two requests). | Middle: protocol and text layers are the reference implementations, but bar, menus and input are ours and C++ costs more review attention. |
| Contributors | Highest: widgets and CSS are widely known. | Moderate: module code is plain Go; `internal/wl` needs Wayland protocol knowledge. | Moderate: Waybar/Noctalia precedent, but the domain is niche and the language less forgiving. |

Bluetooth has no bar module in the brief. If a Bluetooth menu is added in Phase 10, all three options use the same BlueZ D-Bus API, so it does not separate them.

Verdicts:

- **GTK.** Best tool for the menu phases and the only option where shaping, font fallback, focus and HiDPI come from a toolkit rather than our code. It loses on the two headline priorities: 58.5-59.3 MB and 108 libraries at the lowest-memory renderer, a 640 s cold build, and a binding untouched since January 2024. Feasible, but it is a GTK application, and the owner's objection to Qt's weight applies in kind.
- **Pure Go.** Lowest memory (8.27 MB), fewest dependencies (12 libraries), fastest clean build (5.42 s) and the cheapest animated cycles (40 ms for five open/close). Idle behaviour is effectively zero (2 context switches in 60 s). It is the only spike whose click path was exercised with a real pointer event. The price is code size and ownership of the Wayland layer.
- **C++.** Smallest artefact (38,104 B), mature protocol and text libraries, 2 s builds, and zero idle context switches. 23.08 MB is 2.8x the Go figure but small in absolute terms; 44 libraries is more than Go's 12 because Pango pulls glib, HarfBuzz and fontconfig. Its five-cycle CPU (150 ms) is ~3.8x the Go figure, which matters when menus animate.

## Custom code for the full bar

Estimates for the two Go options are from `docs/research/go-feasibility.md` §§2.8 and 3.8. The C++ figure is derived from Noctalia's measured 632-line layer-shell wrapper and the 149-line spike, so treat it as a range, not a measurement. All three include the same D-Bus work: MPRIS 250-350 lines, UPower 150-250, NetworkManager 250-400, power profiles 50-100, SNI host plus dbusmenu 600-1,000.

| Option | Full bar estimate | Files | Hand-written |
|---|---|---|---|
| gotk4 + GTK4 | ~3,700-6,300 lines | 22-34 | Bar layout in GTK boxes, CSS, one file per module, D-Bus clients, popover and menu contents, SNI host and dbusmenu rows, theme reset. |
| Pure Go | ~6,600-11,200 lines | 38-56 | Everything GTK supplies: connection/registry/outputs/seat/pointer/keyboard (1,500-2,500), layer-shell and shm buffers (1,000-1,500), text (700-1,200), layout and hit test (1,000-1,800), popups/menus/animation (1,000-2,000), plus D-Bus and SNI. About 2,200 of those lines already exist as adapted or generated plumbing in the spike. |
| C++ + cairo/Pango | ~4,500-7,000 lines | 24-36 | Wayland connection and seat (400-700), layer-shell and shm (700-1,000), cairo/Pango helpers (300-500), layout/modules/hit test (900-1,400), popups/menus/animation (800-1,400), D-Bus (900-1,300), SNI (600-1,000). Shaping and text measurement are free. |

In total lines, the recommended option is roughly 1.6x the C++ estimate and 1.8x the GTK estimate. After subtracting the ~2,200 lines already adapted or generated in the spike, new Go work is ~4,400-9,000 lines: roughly 1.0-1.3x the C++ estimate and 1.2-1.4x the GTK estimate. Production carry-over may grow because the spike adapts only a subset of wlbar's ~4,843-line Wayland layer.

## The Go question

**Text shaping.** The pure Go spike draws with FreeType per glyph and sums advances: no kerning, no shaping. That is correct for `ws 1`, `cpu 11%`, `disk 55%`, `21:27` and `wifi <ssid>`. The Nix glyph `U+F2DC` needs a fallback face, which wlbar's `FaceSet` already provides. It is not correct for arbitrary scripts, and the Phase 8 media title (`artist • title`) can contain them. A correct stack exists: `go-text/typesetting` ships a pure-Go HarfBuzz port (shaping plus fallback splitting) and costs roughly 700-1,000 lines including a glyph atlas. That is reasonable if non-Latin titles matter, and over-engineering for Latin status labels alone. Plan: ship Latin plus fallback in Phases 1-7, add go-text only when a real title needs it.

**Popup placement.** Hand-written in both Go and C++: a second layer surface with margins and no `xdg_positioner`, so no compositor edge-flip. For our case the arithmetic is small (open above the bar, horizontally aligned to the clicked module, clamped to an 8 px screen margin), on the order of 100-200 lines. That is not Noctalia's 3,260-line panel manager, which handles multiple bars, concave corners, shadow bleed and drag. Outside-click dismissal is the fiddly part and is implemented in no spike: it needs an input-region trick or a transparent click-shield surface, which is what Noctalia uses.

**Menus.** Also hand-written in Go and C++, so this is not a Go-specific tax; GTK is the only option where menus are widgets. One row-list component (label, value, hover, click, Escape, close on outside click) is reusable by every menu and is work Phase 3 and Phase 10 require anyway. A few hundred lines once, not per menu.

**Verdict.** Pure Go is not over-engineering for this bar, but only because the plumbing is adapted, not invented: the spike runs a bar, label hit test, popup and 200 ms animation in 150 lines of application code on top of 2,216 lines of adapted and generated code. It would be over-engineering if the owner wanted static Latin labels and no menus; the brief asks for menus, so renderer and input work is required in every non-GTK option.

## Recommendation

Adopt pure Go. It wins the two headline priorities, memory and dependencies: idle memory 8.27 MB against 23.08 MB (C++) and 58.5-59.3 MB (GTK cairo), and 12 shared libraries against 44 and 108. It also has the fastest first frame (13.7 ms against 15.0 and 85.6-103.0 ms), the cheapest animated cycles measured (40 ms for five open/close against 150 and 60-80 ms), and the simplest build and packaging story (5.42 s cold build, no GTK dev stack). All three are effectively idle after startup; the reliable wins are memory, dependencies, first frame and animation cost, not wakeups. The parts a contributor edits - module files, formatting, thresholds - are plain Go; the unfamiliar part is isolated in `internal/wl` and attributed. The cost is the largest codebase and a Wayland layer we own.

**Main risk.** The Wayland/input/render layer sits on an archived client (`go-wayland`, last commit 2023-01-30, with a `PutString` wire bug worked around only for the two requests the spike uses), so any protocol or compositor surprise - fractional scaling, output hotplug, keyboard focus for menus - is ours to fix, and the menu phases carry the schedule risk.

Mitigations:

1. Treat `internal/wl` and `internal/render` as vendored code: wlbar MIT notice, commit hash recorded, no edits without a note, and strip wlbar's River-specific code so only generic Wayland plumbing remains. Never call a generated string-bearing request directly; route every bind through the hand-encoded helpers.
2. Pin the protocol set and generate it once: compositor, shm, seat, output, layer-shell. No xdg-shell, no EGL.
3. Keep the idle contract testable: after every phase, measure process-wide context switches and confirm the bar does not redraw. A timer that `waybar-env.md` does not require is a bug.
4. Build the popup and the row-list menu once in Phase 3 and reuse them; clamp to the output rect there, not in each menu.
5. Add `wp_fractional_scale_v1` and `wp_viewporter`, and test at 1.25 scale, before publish prep in Phase 15. The spike is scale 1 only.
6. Re-check this decision at the Phase 3 gate, the first popup. If the Wayland layer has blocked a phase, moving to C++ + cairo/Pango is still cheap there; after Phase 6 it is not.

## What would change this decision

- The owner judges the archived-library and maintenance risk unacceptable. Then C++ + cairo/Pango: 23.08 MB, 0.00 % idle CPU, 44 libraries, 2.0 s build, Pango shaping included, at the cost of more verbose D-Bus and menu code.
- The owner accepts 58.5-59.3 MB and 108 libraries to get menus, focus, accessibility and CSS sooner. Then gotk4 + GTK4 on the cairo renderer, where the visual spec maps almost directly to CSS.
- Phase 8 shows non-Latin media titles are common in real use: budget the 700-1,000 lines for go-text and an atlas, or revisit C++ where Pango already covers it.
- A maintained Go Wayland client with layer-shell and fractional-scale support appears. The main risk shrinks and this decision gets easier.
- Fractional scaling or multi-output hotplug needs far more than the estimated 1,000-1,500 lines of surface code.

## Limits of the evidence

- Geometry was verified, not fidelity. Each spike placed a 28 px full-width `#121212` bar at y=1052 with `#d0d0d0` Inter 11 px/600 labels and 14 px gaps. None was compared pixel-by-pixel with `docs/reference/waybar.png`, and no test covered more than three labels.
- No real module ran in any spike: no D-Bus, no workspaces, no tray, no MPRIS, no per-output bars. Integration estimates come from the research reports, not working code.
- Animation was checked as "it runs and costs N ms". No frame-time distribution was recorded, so smoothness is inferred from mechanism (GTK tick callback versus `wl_surface.frame`) and CPU, not measured.
- Pointer input was live-tested only in the pure Go spike (`wlrctl`). The GTK gesture and the C++ hit test were compiled but toggled through SIGUSR1.
- GTK popovers, the cheapest menu path, were never run. GTK Vulkan numbers are listed but not treated as a viable mode.
- RSS is `/proc/<pid>/status` `VmRSS` including shared mappings, not PSS; one 60 s sample per spike. Idle CPU at the 0.0x % level is within noise. Context switches are a better idle signal, but pointer motion can inflate them: three saved GTK cairo runs showed 0, while an earlier unsaved run with pointer activity showed 1,510.
- GTK reports first frame on the first frame-clock tick after `Present()`; Go and C++ report it on the first buffer commit. The GTK figure is about one frame later, not a different order of magnitude.
- The pure Go animation uses nearest-neighbour scaling; GTK and cairo use filtered rendering. Its 40 ms cycle figure is indicative, not a like-for-like smoothness verdict.
- The C++ spike keeps its popup mapped and transparent when closed, a workaround for niri refusing a remap without a fresh configure. Its RSS includes that 220x140 buffer; the Go/GTK popups are unmapped until opened. That is not the design we would ship.
- The pure Go spike is single-output, scale 1, with no fractional-scale or viewporter code. It vendors an adapted subset of wlbar, not wlbar's full Wayland layer.
- The GTK spike is 194 lines, 44 over the Step C 150-line target. The overage is CSS, first-frame plumbing and popup setup; it does not change the comparison.

## References

- `docs/brief.md` - owner priorities and constraints
- `docs/research/waybar-env.md` - measured Waybar config, CSS, intervals, module formats
- `docs/research/tide-island.md` - menu inventory and animation ledger
- `docs/research/noctalia.md` - C++ layer-shell, panels, MPRIS, tray, power profiles
- `docs/research/go-feasibility.md` - library API checks and code estimates
- `docs/research/phase-0-spikes/REMEASURED.md` - authoritative numbers; per-spike notes and raw runs in `docs/research/phase-0-spikes/`
