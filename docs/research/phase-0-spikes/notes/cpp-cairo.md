# cpp-cairo spike (throwaway) — Phase 0 Step C

> **Archived after Phase 0.** The spike source and dev shell were removed after the
> decision. Build commands and source line counts below are historical; the
> measurements are in `../measurements/` and the summary is `../REMEASURED.md`.


> **Superseded build note.** The top-level `spikes/flake.nix` was fixed after this
> spike was first built. The binary was rebuilt with
> `path:$PWD/spikes#cpp-cairo` and re-measured; use `../REMEASURED.md` and
> `../measurements/cpp-cairo-current.txt` as the authoritative numbers. The `/tmp` copy mentioned
> below is no longer needed.

C++20 + wayland-client + wlr-layer-shell + cairo/Pango on shm. One bar surface,
one popup layer surface, pointer hit testing, 200 ms open animation, SIGUSR1
toggle, Escape, SIGTERM cleanup.

## Build

The shared flake initially failed because its `shellHook` referenced
`${wlr-protocols}` / `${wayland-protocols}` without `pkgs.`. That was fixed.
The working build command is now:

```sh
cd /home/vyrx/testing/obar
nix develop --extra-experimental-features 'nix-command flakes' \
  "path:$PWD/spikes#cpp-cairo" \
  --command bash -c 'cd spikes/cpp-cairo && make'
```

`wayland-scanner` generates the layer-shell client header and private code at
build time. The generated header uses `namespace` as a parameter name, which is a
C++ keyword, so the Makefile renames it to `ns` (a common issue with the
generated header).
Generated files are excluded from the line count.

Cold build (`make clean` then `make`, in the dev shell): **2.003 s**.

## Size

- `main.cpp`: 136 lines
- `Makefile`: 13 lines
- **New source total: 149 lines** (within the 150-line cap)
- Binary: 38,104 bytes, 44 shared libraries per `ldd`

## Dependencies

- Build: gcc/g++, pkg-config, wayland-scanner 1.26.0, wlr-protocols XML,
  wayland-client dev headers, cairo dev, pango/pangocairo dev (pulls glib,
  harfbuzz, freetype, fontconfig transitively).
- Runtime: wayland-client, cairo, pangocairo/pango, glib/gobject, harfbuzz,
  freetype, fontconfig (44 libs total).
- No xkbcommon (Escape is matched on evdev keycode `KEY_ESC`), no D-Bus,
  no EGL/GLES, no layer-shell helper library.

## What works

- Bottom layer-shell bar on `HDMI-A-1`: namespace `obar-cpp`, layer top, anchors
  bottom+left+right, `set_size(0, 28)`, exclusive zone 28, `#121212`, full width,
  28 px tall.
- Double-buffered ARGB8888 shm (`memfd_create` + `ftruncate` + `mmap`), one cairo
  image surface per buffer; `wl_buffer.release` marks buffers free.
- Three labels `ws 1`, `cpu 11%`, `21:27`, `#d0d0d0`, Pango
  `"Inter SemiBold 11px"` with `#d0d0d0`; 12 px left padding, 14 px gap.
- `wl_seat`/`wl_pointer` enter/leave/motion/button; click x is hit-tested against
  the three label rectangles.
- Popup layer surface: namespace `obar-cpp-popup`, layer top, anchors bottom+left,
  exclusive zone -1, margin bottom 28, margin left = clicked label x, fixed
  220x140, `#202125`, radius 12, one label.
- 200 ms ease-out-cubic animation (scale 0.92→1, opacity 0→1) inside the fixed
  surface, driven by `wl_surface.frame` callbacks. On the 100 Hz output the
  callbacks arrived about every 10 ms; animation stops requesting frames at t=1.
- `first-frame-us=<N>` printed exactly once after the first bar commit.
- SIGUSR1 toggles open/close; SIGTERM/SIGINT exit the poll loop and flush/disconnect.
- Configure/ack for both surfaces; non-critical shm failure logs once and the
  process stays alive (paint simply skips).
- Survived 20 rapid SIGUSR1 toggles (50 ms apart) plus slower cycles without a
  protocol error.
- `niri msg layers` on `HDMI-A-1`, top layer: `obar-cpp` and `obar-cpp-popup`,
  both keyboard interactivity `on-demand`.
- Geometry checked by screenshot pixels: popup interior `#202125` spans
  x=24..243 and y=912..1051 (220x140, 28 px above the bottom edge) with the
  bottom bar `#121212` beneath it.

## What does not / caveats

- Click-to-open and Escape were not exercised end-to-end: the session has no
  pointer-injection tool (`ydotool`/`wlrctl` absent), and on-demand keyboard
  focus only arrives after a click. The hit-test and Escape handlers are
  implemented and compile-checked, but the SIGUSR1 path is what was measured.
- The popup is kept mapped after the first open. Closing attaches a preallocated
  fully transparent shm buffer and sets an empty input region instead of
  unmapping. Reason: niri/Smithay rejects a remap of a layer surface with
  `must ack the initial configure before attaching buffer` (and size-0 errors)
  unless a fresh configure handshake is performed; keeping it mapped also keeps
  the animation inside the fixed surface. Consequence: `niri msg layers` lists
  `obar-cpp-popup` even while visually closed.
- Only the first configure is used for bar width; later width changes/output
  hotplug are not handled.
- SIGTERM cleanup flushes and disconnects; it does not explicitly destroy every
  proxy, buffer or mmap (process exits immediately afterwards).
- If the pointer moves over the bar, the process wakes for pointer events. A
  first measurement saw 205 wakeups/60 s while the cursor was over the bar; the
  clean recorded run saw 1. An idle bar with no pointer activity is 0.00 % CPU.
- The shared measurement session has other spikes' bars stacked on the same
  edge, so exclusive-zone stacking can lift this bar off the very bottom during
  captures. In a single-bar session it sits on the bottom edge.
- `xdg_popup_interface` is stubbed in `main.cpp` because the generated
  layer-shell code references it; xdg popups are never used.

## Deviations from the brief

- Output is selected by name (`HDMI-A-1`) because a layer surface with a null
  output landed on the focused `eDP-1`. This needs two startup roundtrips (one
  for output names, one for the layer configures).
- Popup close uses a transparent buffer + empty input region, not unmap (see
  above).
- The generated protocol header is post-processed to avoid the C++ `namespace`
  keyword.

## Metrics (`spikes/cpp-cairo/measurements.txt`)

The authoritative post-fix numbers are in `../REMEASURED.md`; `../measurements/cpp-cairo-current.txt`
is the current run. The earlier run is `../measurements/cpp-cairo-pre-wakeup-fix.txt`.

Current run: first frame 15.0 ms, idle RSS 23.08 MB, 0.00 % idle CPU, 0
process-wide context switches in 60 s, five cycles 150 ms (3.0 %), 44 shared
libraries, 38,104 B binary, 2.00 s cold build, 149 source lines.

## Measurement command

`measure.sh` needs the dev-shell library path, so it was run inside the same
shell:

```sh
cd /home/vyrx/testing/obar
nix develop --extra-experimental-features 'nix-command flakes' \
  "path:$PWD/spikes#cpp-cairo" \
  --command bash -c 'spikes/measure.sh cpp-cairo spikes/cpp-cairo/spike'
```

## Screenshots

- `screenshot.png`: full HDMI-A-1 frame with the popup open.
- `screenshot-crop.png`: bottom-left 420x220 crop showing the bar, labels and
  popup. Captured after briefly switching the focused output to workspace 3 and
  back to workspace 2, because a fullscreen video on workspace 2 makes niri hide
  layer surfaces.
