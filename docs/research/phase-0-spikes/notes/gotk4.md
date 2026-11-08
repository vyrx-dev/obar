# gotk4 spike (Phase 0, Step C)

> **Archived after Phase 0.** The spike source and dev shell were removed after the
> decision. Build commands and source line counts below are historical; the
> measurements are in `../measurements/` and the summary is `../REMEASURED.md`.


> **Superseded build note.** The top-level `spikes/flake.nix` was fixed after this
> spike was first built. The binary was rebuilt with
> `path:$PWD/spikes#gotk4` (Go 1.27.3, GTK 4.24.0) and re-measured; use
> `../REMEASURED.md` and `../measurements/gotk4-cairo-run2.txt` / `../measurements/gotk4-vulkan-current.txt` as the
> authoritative numbers. The system-shell paragraph below explains the first
> build only.

Throwaway spike: Go + gotk4 + gtk4-layer-shell. One full-width bottom bar and one
animated popup. Source is `main.go` (194 lines, 179 non-blank; 44 lines over the
150-line target).

## Build

Intended command (from `spikes/README.md`):

```sh
cd /home/vyrx/testing/obar
nix develop --extra-experimental-features 'nix-command flakes' \
  "path:$PWD/spikes#gotk4" --command bash -c 'cd spikes/gotk4 && go build -o spike .'
```

That command works after the shared flake shellHook fix. The first build used
the equivalent environment from the research report, which explains the version
difference in the historical notes:

```sh
cd /home/vyrx/testing/obar
nix-shell -p go gcc pkg-config gtk4 gtk4-layer-shell gtk4-layer-shell.dev \
  gobject-introspection --run 'cd spikes/gotk4 && go build -o spike .'
```

Versions in that shell: Go 1.26.10, GTK 4.22.4, gtk4-layer-shell 1.3.0,
gobject-introspection 1.86.0, Pango 1.57.1, cairo 1.18.4, gdk-pixbuf 2.44.8,
GCC 16.2.0. The flake intends Go 1.27.3 / GTK 4.24.0; these numbers are from the
older nixpkgs channel, which is what builds today.

Run it: `GSK_RENDERER=cairo ./spike` (cairo is the realistic low-memory renderer).

### Cold build

`go clean -cache` then `go build`: **640.3 s real, 748.4 s user, 41.5 s sys**
(10 min 40 s; the research report measured 9m52s for a bare 30-line window, so
this includes roughly the same GTK/gotk4 cgo work). The machine was busy with
the other spikes, so treat it as an upper bound. Warm rebuild: ~4 s. The build prints cgo warnings about `free` being a builtin;
they are harmless and come from gotk4's generated wrappers.

## Dependencies

Go modules (all fetched from the proxy, no vendoring):

| Module | Version | Licence |
|---|---|---|
| `github.com/diamondburned/gotk4/pkg` | `v0.4.1` | MPL-2.0 |
| `github.com/diamondburned/gotk4-layer-shell/pkg` | `v0.0.0-20240109211357-6efa9f6dc438` | MPL-2.0 |
| `golang.org/x/sync` (indirect) | `v0.0.0-20210220032951-036812b2e83c` | BSD-3-Clause |

C libraries pulled in by cgo: GTK4, GLib/GObject/Gio, gtk4-layer-shell,
gobject-introspection, Pango/Pangocairo, cairo, gdk-pixbuf, HarfBuzz, fontconfig,
FreeType, and their transitive Wayland/X11/DRM/Vulkan loaders.

Binary: 18,115,816 bytes, **108 `ldd` entries**.

## What works

Verified by screenshot pixel measurement on niri 26.04 (`HDMI-A-1`, 1920x1080)
and `niri msg layers`.

- Bar surface: 1920x28 at y=1052..1079, `#121212`, exclusive zone 28, layer
  `top`, anchors bottom/left/right, undecorated, namespace `obar-gotk4`,
  keyboard interactivity `none`.
- Labels `ws 1`, `cpu 11%`, `21:27`: `#d0d0d0`, Inter 11 px weight 600
  (Inter.ttc is installed; CSS falls back to sans-serif), 14 px spacing, text
  starts 13 px from the left edge (12 px padding + bearing).
- Popup: second layer surface, anchors bottom/left, exclusive zone -1, margin
  bottom 28, margin left = clicked label x, 220x140 at x=12..231 /
  y=912..1051, `#202125`, 12 px radius, one centred label, namespace
  `obar-gotk4-popup`, keyboard interactivity `on-demand`.
- Animation: 200 ms ease-out cubic (scale 0.92 -> 1.0, opacity 0 -> 1) inside the
  fixed surface. Uses `gtk.Fixed.SetChildTransform` with a `gsk.Transform`
  scale about the card centre plus `Widget.SetOpacity`, driven by
  `Widget.AddTickCallback` / `gdk.FrameClock.FrameTime` (vsync, 60 fps here).
  Checked with a temporarily slowed build: at 0.92 the card rendered 202x128
  centred, i.e. the transform is a real geometric scale, not a resize.
- Escape closes the popup (verified with `wtype -k Escape`); SIGUSR1 toggles it
  via `os/signal` + `glib.IdleAdd` (verified over ten toggles by `measure.sh`).
- First frame prints `first-frame-us=<N>` exactly once, on the first frame-clock
  tick after `Present()`.
- A non-critical failure logs one line and keeps running (layer-shell support
  check, label-bounds fallback).

## What does not work / caveats

- **Pointer clicks are untested.** No pointer-injection tool (`ydotool`/`dotool`)
  is installed. The click path calls the same `toggle()` used by SIGUSR1, which
  is tested, but the `GtkGestureClick` wiring itself is not exercised.
- **`kmsgs`/theme isolation is CSS-level only.** The provider is installed at
  priority 900 (above the user's `gtk.css` at 800) and resets window background,
  border, shadow, padding, margins and label font/colour/padding. No theme
  leakage was visible in the screenshots, but this is not a true theme reset.
- **Single-instance app id.** `dev.obar.gotk4spike` is a GApplication id: starting
  a second binary re-activates the running instance instead of launching a new
  bar (and duplicates its windows). Kill the old process before starting a new
  one when iterating.
- One screenshot taken immediately after the popup mapped showed an extra 28 px
  black band above the bar. It did not reproduce in steady state (all measured
  frames are exact: 28 px bar, 220x140 popup). Most likely a compositor frame
  captured during map/relayout, not a steady-state defect.
- The popup is a plain `gtk.Window` rather than `GtkApplicationWindow`; a second
  layer surface does not need to be an application window, and this keeps it out
  of GtkApplication's window bookkeeping.
- Popup is a fresh surface on every show, no reuse/pool; fine for a spike.

## Metrics

The authoritative post-fix numbers are in `../REMEASURED.md`. On the locked flake
binary, `../measurements/gotk4-cairo-run2.txt` is the cairo run and `../measurements/gotk4-vulkan-current.txt` is the
default renderer. The `*-pre-wakeup-fix.txt` and `measurements-system-*` files are
historical runs with the earlier (thread-leader-only) wakeup metric.

Cairo is the realistic low-memory mode. The default Vulkan renderer costs about
86 MB more and spends roughly a second in GPU/device setup before the first frame.

## Files

- `main.go` - the whole spike
- `spike` - binary
- `screenshot.png` - full screen, bar at the bottom, popup open at the left label
- `../measurements/gotk4-cairo-run2.txt`, `../measurements/gotk4-vulkan-current.txt`, `../measurements/gotk4-pre-wakeup-fix.txt`,
  `../measurements/gotk4-vulkan-pre-wakeup-fix.txt`, `../measurements/gotk4-system-cairo.txt`,
  `../measurements/gotk4-system-vulkan.txt`
