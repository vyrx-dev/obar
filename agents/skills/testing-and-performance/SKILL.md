---
name: testing-and-performance
description: Guide for running OBAR's test suite, writing hermetic unit/integration tests, benchmarking idle RSS/CPU with scripts/measure-idle.sh, and performing safe live Wayland visual checks.
---

# Testing, Benchmarks & Live Verification

## Mandatory Verification Gates

Run all checks inside `nix develop` before completing any code change:

```bash
gofmt -l cmd internal
nix develop --command go vet ./...
nix develop --command go build ./...
nix develop --command go test -race -count=1 ./...
nix develop --command golangci-lint run ./...
```

## Writing Hermetic Tests

- **No host side effects**: Unit and integration tests must never talk to the user's real D-Bus session/system bus, real `gh`, real `ai-usagebar`, stop a real screen recorder, or apply real wallpapers via `swaybg`.
- **Private D-Bus harness**: Packages `internal/mpris`, `internal/bluetooth`, `internal/tray`, and `internal/notify` spin up an isolated `dbus-daemon` per test (`DBUS_SESSION_BUS_ADDRESS`). Reuse that pattern for any D-Bus feature.
- **Fake CLI shims**: For subprocess clients (`internal/github`, `internal/aiusage`, `internal/wallpaper`), write executable shell scripts into `t.TempDir()`, prepend it to `PATH`, and feed golden JSON/image fixtures.
- **Unix socket path limit**: Linux `sun_path` is capped at 108 bytes. For Unix socket tests (IPC, `$NIRI_SOCKET`, private D-Bus), use `testutil.ShortTempDir(t)` from `internal/testutil`.
- **Deterministic rendering & blur tests**: Test `render.Canvas`, `wl.RoundedBlurRects`, `osd.Draw`, `notify.Draw`, and `menu` directly on in-memory `[]byte` buffers — no Wayland display required. Always assert both `SurfaceOpacityOpaque` (empty blur region) and `SurfaceOpacityDimmed` (rounded blur region inside the curve, never leaking into corner cutouts) at scale `1` and `2`.
- **Race safety**: Tests run under `-race`. Guard shared fake state with atomics or mutexes and always stop timers/goroutines in `t.Cleanup`.

## Idle Performance & Memory Benchmark

Run `scripts/measure-idle.sh` on a quiet machine (no concurrent builds or background agents) whenever changing rendering, ticks, buffers, surfaces, or background goroutines. Isolate `XDG_CONFIG_HOME` and `XDG_CACHE_HOME` in a temp directory seeded with copies of `~/.config/obar/layout.json` and `~/.cache/obar` so benchmarks never modify the user's real config, match the user's real layout/edge, and measure warm steady-state idle:

```bash
tmp=$(mktemp -d)
mkdir -p "$tmp/cfg/obar" "$tmp/cache"
cp ~/.config/obar/layout.json "$tmp/cfg/obar/layout.json"
[ -d ~/.cache/obar ] && cp -a ~/.cache/obar "$tmp/cache/obar"
nix develop --command go build -o "$tmp/obar" ./cmd/obar
pkill -x obar || true
XDG_CONFIG_HOME="$tmp/cfg" XDG_CACHE_HOME="$tmp/cache" OBAR_BENCH_SETTLE=12 \
  nix develop --command env -C "$tmp" "$PWD/scripts/measure-idle.sh"
```

What it measures (after `OBAR_BENCH_SETTLE=12` s settle + 60 s idle window; refuses if another `obar` is live):
- `first_frame_us` — startup latency to first committed bar frame
- `pss_kb` / `pss_mb` + `pss_anon_kb` / `pss_file_kb` / `pss_shmem_kb` — proportional set size from `/proc/<pid>/smaps_rollup` (target `< 25 MiB`)
- `rss_kb_start` / `rss_kb` / `rss_mb` — `VmRSS` before and after 60 s idle
- `cpu_percent` / `cpu_ticks_60s` / `child_cpu_ticks_60s` — process-wide and waited-child CPU usage from `/proc/<pid>/stat`
- `context_switches_60s` — voluntary + non-voluntary switches across `/proc/<pid>/task/*`
- `threads_start` / `threads`, `binary_bytes`, and `wallpaper_warm_logged`

Performance invariants to verify on changes:
- Idle ticks (`internal/system` 2 s) must not repaint when `systemDisplayFrom` is unchanged (including disabled system modules).
- Opening and closing a card 10 times must leave RSS flat after the one-time first-open buffer floor, with zero leaked fds, zero lingering surfaces in `niri msg layers`, and zero idle timers.
- Hidden OSD (`obar-osd`) and empty notification strips (`obar-notify`) must hold zero shm buffers and zero active timers.

## Safe Live Wayland Verification

When a UI, layout, or blur change requires visual inspection on the live compositor:

- **Single live session only**: Never launch a nested compositor, a second Niri instance, or a headless Wayland backend. Use the live `$WAYLAND_DISPLAY` and `$NIRI_SOCKET` read-only.
- **Do not disrupt the user's desktop**:
  - Do not overwrite the user's running binary or touch `~/.config/obar/layout.json` (use a temp `XDG_CONFIG_HOME` for experimental runs).
  - Do not toggle or disconnect Wi-Fi, change system volume/mute, or move windows/workspaces unasked.
  - Never stop a live recorder or use a real host recording command during tests; inject an isolated fake stop hook instead.
  - Ensure Waybar is not running while inspecting OBAR.
- **Useful inspection commands**:
  - Check active layer surfaces: `niri msg layers`
  - Capture a single output or bar/card crop with `grim -o` / `grim -g` into `/tmp/` (never leave untracked PNGs in the repo):
    ```bash
    grim -o HDMI-A-1 /tmp/obar-output.png
    grim -g "0,1052 1920x28" /tmp/obar-check.png
    ```
  - Open specific cards via IPC without clicking: `./obar --menu <name>` (or `--notify history`, `--wall`).
  - Always restore the user's original bar process in a `trap EXIT` if you stopped it for a benchmark or visual check.
