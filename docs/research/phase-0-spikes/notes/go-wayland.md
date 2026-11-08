# go-wayland spike notes

> **Archived after Phase 0.** The spike source and dev shell were removed after the
> decision. Build commands and source line counts below are historical; the
> measurements are in `../measurements/` and the summary is `../REMEASURED.md`.


> **Superseded build note.** The top-level `spikes/flake.nix` was fixed after this
> spike was first built. The binary was rebuilt with
> `path:$PWD/spikes#go-wayland` (Go 1.27.3) and re-measured; use
> `../REMEASURED.md` and `../measurements/go-wayland-current.txt` as the authoritative numbers. The
> local `flake.nix`/`flake.lock` in this directory were only a workaround for the
> broken shared shell and are not needed.

Phase 0, Step C. Throwaway pure-Go Wayland bar: hand-written layer-shell surface,
custom shm renderer, FreeType text, clickable labels and an animated second layer
surface. Built and measured on the live niri session (HDMI-A-1, 1920x1080, scale 1).

## Build

The shared flake initially failed because its `shellHook` referenced
`${wlr-protocols}` instead of `${pkgs.wlr-protocols}`. That was fixed. The
working build command is now:

```sh
cd /home/vyrx/testing/obar
nix develop --extra-experimental-features 'nix-command flakes' \
  "path:$PWD/spikes#go-wayland" \
  --command bash -c 'cd spikes/go-wayland && go build -o spike .'
```

Cold build (empty `GOCACHE`, equivalent to `go clean -cache` but without wiping
other agents' shared cache): **5.42 s**. Earlier final-code run: 5.20 s. cgo
compiles FreeType use; the rest is pure Go.

## Size

| Item | Lines |
|---|---|
| New application code (`main.go`) | **150** |
| New plumbing written for the spike (`internal/wl/loop.go`, `internal/render/util.go`) | 102 |
| Adapted from wlbar (`internal/wl/*`, `internal/render/*`) | 1,465 |
| Generated layer-shell binding | 751 |
| **Total Go in spike** | **2,468** |

MIT attribution and the exact file mapping are in `NOTICE` / `LICENSE.wlbar`.
`main.go` is 129 non-blank lines.

## Dependencies

- `github.com/rajveermalviya/go-wayland/wayland` v0.0.0-20230130181619 (MIT,
  archived; used with hand-encoded `bind` / `get_layer_surface`)
- `golang.org/x/sys` v0.49.0 (BSD-3)
- `golang.org/x/image` v0.47.0 (BSD-3; only `font.Fixed` types)
- system FreeType 2.14.3 via cgo, `pkg-config`
- build shell: Go 1.27.3, gcc, pkg-config, freetype, wayland-tools from nixpkgs

Runtime `ldd`: **12** entries (freetype, zlib, bzip2, libpng, brotli, glibc, libm).
No GTK, no Qt, no fontconfig library (one `fc-match` shell-out at startup).

## What works

- One full-width bottom surface: 28 px, `#121212`, exclusive zone 28, layer top,
  anchors bottom+left+right, `set_size(0,28)`, namespace `obar-go`, ARGB8888 shm,
  double-buffered with `wl_buffer.release`.
- Three labels `ws 1`, `cpu 11%`, `21:27` in `#d0d0d0`, Inter SemiBold 11 px
  (fontconfig resolves `Inter:style=SemiBold` to `Inter.ttc` face index 12), 12 px
  left padding, 14 px gaps, per-rune advances (no shaping).
- Layer-surface configure/ack, buffer allocation and repaint on configure.
- Pointer click → label hit test. Verified on eDP-1 with `wlrctl` virtual pointer:
  click on label 0 opened the popup; a second click on the same label closed it.
- Popup: second surface, anchors bottom+left, exclusive zone -1, margin bottom 28
  and left = label x, fixed 220x140, `#202125`, radius 12, one `obar` label,
  namespace `obar-go-popup`, empty input region (click-through), keyboard
  interactivity exclusive only while mapped.
- 200 ms ease-out cubic animation (scale 0.92→1.0, opacity 0→1) driven by
  `wl_surface.frame` callbacks. Content is rendered once to an offscreen buffer
  and scale-blitted into the fixed surface.
- Escape closes (evdev keycode 1); SIGUSR1 toggles through a self-pipe polled with
  the Wayland fd; SIGTERM/SIGINT exit cleanly and destroy surfaces.
- `first-frame-us=<N>` printed exactly once, after the first buffer commit.
- Pointer/keyboard setup failures and popup creation failures log and do not kill
  the bar.

## What does not / caveats

- **One output, scale 1 only.** No `wp_fractional_scale_v1`/`wp_viewporter`; at
  1.25/1.5 scale text would be resampled. eDP-1 and HDMI-A-1 are both 1x here.
- **No shaping or kerning.** wlbar's renderer sums per-rune advances. Fine for
  `ws 1` / `cpu 11%`; not for Arabic/Indic or media titles needing fallback.
- **Animation scale is nearest-neighbour**, not bilinear; acceptable at 0.92→1.0
  for 200 ms, slightly shimmery if paused mid-animation.
- **Popup is recreated per open**, so the first animated frame waits for one
  configure round trip. No `xdg_popup`/positioner, so no compositor-side
  placement or grab.
- **Build flake bug** described above. Local `flake.nix`/`flake.lock` added
  because the shared one cannot be edited from this spike.
- **`Client.Fd` uses reflection + unsafe** to reach go-wayland's unexported
  `net.UnixConn`; the library exposes no fd accessor. Single ugly corner, marked
  in `internal/wl/client.go`.
- **Archived upstream library.** The `PutString` bug is patched only for the two
  string requests used here. Any new string-bearing request must use `wire.go` or
  the connection will be dropped by strict servers (niri).
- Static values only: no D-Bus, no real CPU/clock, no tray, no workspaces, no
  multi-output/hotplug.
- SIGUSR1 arriving before `Client.Run` installs the handler would take the
  default action (terminate). `measure.sh` only signals after `first-frame-us`.
- Idle CPU is below the 1-second sampling resolution; `idle_wakeups_60s=0` is the
  meaningful idle result.

## Geometry / visual check

`niri msg layers` on the live session:

```text
Output "HDMI-A-1":
  Top layer:
    Namespace: "obar-go"          Keyboard interactivity: none
    Namespace: "obar-go-popup"    Keyboard interactivity: exclusive
```

Screenshot pixel checks (1920x1080, scale 1):

- bar top edge at `y=1052` → height 28 px; `#121212` at `x=0` and `x=1919`.
- popup bounding box exactly **220x140** at `x=107`, `y=912` → 28 px above the
  screen bottom, left edge at the clock label's x.

Screenshots:

- `screenshot-edp.png` (and `crop-edp.png`): clean isolated shot on eDP-1.
- `screenshot.png` (and `crop.png`): HDMI-A-1 while a concurrently running sibling
  gotk4 spike was also drawing on that output; both bars/popups are visible, so
  it is not a clean record of this spike alone.

## Metrics

The authoritative post-fix numbers are in `../REMEASURED.md`; `../measurements/go-wayland-current.txt`
is the current run. The figures below are the earlier run and are kept only as a
record of the first build.

### Earlier run (`../measurements/go-wayland-pre-wakeup-fix.txt`)

```text
first_frame_us=18735
idle_rss_start_kb=8224
idle_rss_end_kb=8788
idle_rss_peak_kb=9012
idle_cpu_percent=0.07
idle_wakeups_60s=0
five_cycles_wall_ms=5053
five_cycles_cpu_ms=50
five_cycles_cpu_percent=1.0
shared_libraries=12
binary_bytes=3660248
```

Five open/close cycles via SIGUSR1 cost 50 ms CPU total (~10 ms per open, mostly
the 200 ms animation at 100 Hz). Idle is event-loop-blocked with no timers.
