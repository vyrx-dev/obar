# Screenshot tool research

Read-only findings for the planned `obar --screenshot` mode, gathered on
2026-11-28. Nothing here is implemented yet.

## What the owner uses today

Three niri binds in `~/.config/niri/config.kdl` call an external shell's
screenshot actions, not grim or slurp: `Mod+P` for fullscreen, `Mod+Shift+P`
for region, and `Mod+Alt+P` for annotate.

That shell captures and annotates in its own process. There is no standalone
screenshot binary and no grim/slurp/`wl-copy` step in the owner's path;
`screenshot-path null` in niri is unrelated to it.

## Owner decision

Take the in-process approach: capture, freeze, select a region, draw
annotations, then copy or save, all in one fast in-bar-equivalent flow. Ship it
as `obar --screenshot [region|output|all|annotate]`, a mode entered before the
bar starts, so the three existing binds can eventually point at obar.

Rejected alternative: compose the existing CLI stack (`grim` + `slurp` +
`satty`). All three are installed, but `satty` is GTK4 and its Nix closure is
**885 MiB** (`nix path-info -S`, 2026-11-28), and a GTK app cold-starts slower
than an in-process overlay. The owner rejected it on both counts. It also adds
an external dependency contract and a second palette, which the project's
stack decision avoids.

## Reference capture architecture

Source observations from a C++ screenshot/annotation implementation (83 commits
past its installed release at the time of research).

- C++23, no Qt and no Quickshell.
- `src/capture/` is ~11.8k LOC (15 `.cpp`, 17 `.h`): 11,785 `.cpp` lines,
  13,278 with headers.
  - `screenshot_service.cpp` 2,520 lines - orchestration, targets, save/copy.
  - `annotation_overlay.cpp` 3,610 lines - the annotate UI and tool state.
  - `screenshot_region_overlay.cpp` 1,326 lines - region drag plus badge.
  - `color_picker_overlay.cpp` 883 lines - screen colour picker (IPC
    `color-pick`, copies the hex value); optional for the port.
  - `annotation_document.cpp` 472 + `annotation_raster.cpp` 811 = the document
    model and rasteriser (the rest is small helpers: screencopy, cursor
    capture, backdrop, image, thumbnails).
  - `screenshot_region_gesture.cpp` 140 + `screenshot_geometry.h` 67 - drag
    geometry and the Space move/resize modifier for a selected region.
- Annotation tools are 12: move, brush, highlighter, line, arrow, rectangle,
  circle, text, numbering, blur, eraser, crop.
- Capture: `zwlr_screencopy_manager_v1` (protocol XML vendored under
  `protocols/wlr-screencopy-unstable-v1.xml`) with an `ext_image_copy_capture`
  path also present in `src/shell/wayland/capture_globals.cpp`.
- Drawing: cairo for the annotation raster and overlay geometry, Pango for text;
  optional `libwebp` and `libjxl` encoders, `stb_image_write` for PNG.
- CLI commands: `screenshot-fullscreen`, `screenshot-region`,
  `screenshot-annotate`, plus `color-pick`.

**Not separable.** The reference capture code does not stand alone: it is wired
into its shell's `WaylandConnection`, `RenderContext`, `PanelManager` and
clipboard. Extracting files would mean re-implementing those interfaces, so the
port is of behaviour and structure, not a lift-and-paste.

## What obar already has

- `internal/wl`: layer-shell (layer `overlay` = 3 is already defined),
  `KeyboardExclusive` / `KeyboardNone` interactivity, an input region that can be
  empty, and a per-output surface per layer.
- `internal/menu`: a proven keyboard-exclusive popup that takes focus and
  dismisses on Escape, outside click and a second module click. That is the same
  focus trap a screenshot overlay needs, already tested.
- `internal/render` canvas: `FillRect`, `FillRoundRect`, `FillCircle`,
  `DrawImage`, `DrawString`, `DrawStringBold`, clipping. It has **no line, arrow
  or stroked-shape primitive**, so brush/highlighter/line/arrow/rect-outline/
  circle-outline all need new stroked drawing (anti-aliased segments plus a
  width-aware signature), or a stroke-to-fill conversion.
- No clipboard code: `internal/wl` has no `wl_data_device` binding. `wl-copy`
  (wl-clipboard) is installed, so v1 can pipe the PNG to it as a one-shot
  process, or add the data-device binding later if the in-process copy is worth
  it.

## Capture protocol and build inputs

- niri 26.04 (`niri 26.04 (Nixpkgs)`) exposes `wlr-screencopy`; that is the one
  protocol the generated binding must cover. `ext-image-copy-capture` XML is
  present in wayland-protocols 1.50 staging but is optional and not needed for
  niri.
- `wayland-scanner` and `wlr-protocols` are already in `flake.nix` (lines 15-21),
  so the binding can be generated the same way `internal/wl/proto` already
  generates layer-shell.

## Port scope

1. Generated `wlr-screencopy` binding in `internal/wl/proto` (or a new
   `internal/wl/screencopy`), one frame per output.
2. One overlay layer surface per output, keyboard-exclusive, empty input region
   until the overlay is ready; frozen frame drawn as the base image.
3. Region selection: drag a rectangle, badge with the size, confirm on release
   or Enter, cancel on Escape or right click; Space toggles move/resize on a
   selected region (optional for v1).
4. Toolbar and annotation primitives: move, brush, highlighter, line, arrow,
   rectangle, circle, text, numbering, blur, eraser, crop.
5. Undo (stroke/document stack).
6. Output: save PNG to the configured directory and copy to the clipboard.
7. `--screenshot [region|output|all|annotate]` parsed in `cmd/obar/main.go`
   before the bar starts; `region` opens the selector, `output`/`all` capture
   directly, `annotate` captures then opens the overlay.
8. Optional: a `--color-pick` mode that samples one pixel and copies its hex,
   matching the reference `color-pick` command.

Rough size: **2-3k LOC**, split across the capture binding, the overlay, the
document model and the toolbar; the colour picker is optional and adds little.
Most of the risk is not in the drawing.

## Risks

- **Memory and damage while open.** A frozen full-output ARGB buffer per output
  is 1920x1080x4 = ~8.3 MB (two outputs ~16.6 MB), plus the annotation surface.
  The overlay must free the buffer on close and must not add a timer or frame
  loop while closed, matching the closed-card rule.
- **Keyboard focus trap.** A keyboard-exclusive overlay that fails to restore
  focus leaves the session unable to type. Reuse the proven `internal/menu`
  focus-retake path, and always restore `KeyboardNone` on close.
- **HiDPI and multi-output.** Capture and overlay coordinates differ per output
  scale; the region must be captured per output and composited, not assumed to
  be one screen.
- **One live session.** Testing must stay on the single niri session; never
  start a nested compositor or a second Wayland session for the overlay.

## Decision

The screenshot tool is the **second-last phase**, after GitHub notifications
(11.5) and before publish prep (15). `obar --screenshot` replaces the three
existing binds once it ships. No Qt, Quickshell, capture daemon or new clipboard
library is added in v1; `wl-copy` is the only optional external process.
