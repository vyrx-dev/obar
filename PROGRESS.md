# Progress

Current baseline and regression invariants for **OBAR**. See [TODO.md](TODO.md) for active feature work, [check-later.md](check-later.md) for deferred release/packaging/ops tasks, and [docs/decisions/](docs/decisions/) for architectural decision records.

## Current Baseline

- **Release line**: `0.1.0` in `cmd/obar/main.go` and `flake.nix` (injectable at release build time via `-ldflags "-X main.version=..."`).
- **Pre-release cleanup (PRs #128–#145) & `v0.1.0` architecture**:
  - Fixed menu modal & snapshot safety (`Menu.confirm` retirement on close/reopen, copy-on-write split-slider snapshots, settled-close memory release, plaintext-free masked prompt draw snapshots, removed obsolete inline prompt).
  - Removed dead code and unused fixtures (`-877` LOC), resolved all `golangci-lint` issues (`0 issues`), unified `closeMenuBatch` and backend demand registration (`-522` LOC), and consolidated catalogues and `saveSequencer[T]`.
  - Optimized idle CPU and memory: deduplicated per-scale 12 px Nerd Font faces, narrowed tray D-Bus `PropertiesChanged` matches, suppressed unchanged volume/niri repaints, switched `/proc` recording scan to cached-PID batched reads, and moved slow consumers to deadline-aware `WakeAt` scheduling.
  - Added cross-distro support: `OBAR_RECORD_CMD` override, native Linux `pidfd`-pinned screen recording stop (`internal/system`), configurable `[wallpaper] dir` defaulting to `<XDG Pictures>/Wallpapers` (`~/Pictures/Wallpapers`) resolved in-process from XDG user-dirs with hot-reload and `-wallpaper-dir` override (scanning only the configured directory), `flake.nix` default package (`12 MB` stripped `obar`), Linux-only GoReleaser v2 packaging (`.tar.gz`, `.deb`, `.rpm`, Arch `.pkg.tar.zst`, gated AUR `obar-bin`), and `RELEASE_CHECKLIST.md`.
  - Visual & UX polish: adopted monochrome silver interactive accent tokens (`AccentForeground` `#d4d4d4` / `AccentSurface` `#ffffff1a` / `AccentOnStrong` `#141414`) across active controls while keeping color strictly semantic (`ActiveGreen` `#7da680`, `WarningForeground` `#cca86e`, `DangerForeground` `#d88484`), removed 2 px bottom selection rails on Calendar today and segmented controls, and added an `Automatic` row to the media player picker to clear saved pins.
  - Migrated `obar` configuration to commented TOML (`~/.config/obar/config.toml`) with a surgical comment-preserving key patcher for interactive saves and backward-compatible legacy `layout.json` import (ADR 0017), and detached `pidfd`-tracked `swaybg` wallpaper management (`internal/wallpaper`) with restart-safe state and zero-flicker restoration.
  - **Phase 0 (`#149`, `231b8e9`)**: Single-pass `settings.LoadAndSeed()`, narrowed `internal/notify` D-Bus `NameOwnerChanged` match rule, and zero-polling `wallpaper.PauseGate`.
  - **Website v2 (`#154`, `be1a1ae`)**: Restored original narrated walkthrough video/poster/captions verbatim from `14803d7~1`, restored obsidian `#000000` default + sage green active sidebar highlight, removed Newsreader in favor of system sans/mono typography, placed all 15 blurred `dim` PNG captures across 11 canonical pages, added click-only human Sponsor dialog, and hardened `website/tools/check.py` + `website/tools/export_docs.py`.
  - **Wallpaper & artwork (`#155`, `05065c6`; `#156`, `d094b35`; `#157`, `cf88e58`)**: canonical `204×115` disk thumbnail cache with memory LRU and startup warm in `internal/wallpaper`; SSRF-guarded HTTPS + WebP + Spotify CDN (`open.spotify.com` → `i.scdn.co`) artwork loader in `internal/artwork` (`cmd/obar/media_art.go`, `guardedDialer` + `request.go`) with `DisableKeepAlives: true`, `0` leaked TLS FDs, and generation-keyed request rejection for stale artwork; and `pidfd`-pinned recording stop (`internal/system`).
  - Removed obsolete dev docs/screenshots and scrubbed third-party shell references and personal hardware identifiers from tracked files.
- **Cumulative cleanup impact**: **`-1,168` net Go LOC** (pre-release cleanup), `0` `golangci-lint` issues, full `-race` test suite green, `website/tools/check.py` green, `nix build .#default` green.

## Idle Performance & Memory Benchmark Ledger

**Target**: OBAR Idle PSS **< 25 MiB** (`scripts/measure-idle.sh`, `OBAR_BENCH_SETTLE=12`, `OBAR_BENCH_INTERVAL=60`, quiet host, isolated read-only copies of user `XDG_CONFIG_HOME` and `XDG_CACHE_HOME`).

| Revision | Binary / Mode | `first_frame_us` | **PSS** | `Pss_Anon` / `File` / `Shmem` | `VmRSS` | CPU % | Ticks | Child Ticks | Ctx Sw | Threads | Binary Size |
|---|---|---:|---:|---|---:|---:|---:|---:|---:|---:|---:|
| `1351a05` (pre-cleanup) | `obar` warm idle (`60s`) | `261,189` | **22.79 MiB** | `9,420` / `13,490` / `424 kB` | `27.84 MiB` | `0.32%` | `19` | `—` | `1,526` | `16` | `16.63 MB` |
| `efb3f73` (post-deadcode) | `obar` warm idle (`60s`) | `360,766` | **22.89 MiB** | `9,236` / `13,781` / `424 kB` | `28.11 MiB` | `0.52%` | `31` | `0` | `2,776` | `16` | `16.63 MB` |
| `3f7c7a5` (post-perf) | `obar` warm idle (`60s`) | `381,078` | **23.57 MiB** | `10,292` / `13,416` / `424 kB` | `29.27 MiB` | `0.60%` | `36` | `0` | `3,379` | `19` | `16.70 MB` (`12 MB` stripped) |
| `f9aae41` | `obar` warm idle (`60s`) | `599,414` | **22.09 MiB** | `9,240` / `13,167` / `212 kB` | `27.00 MiB` | `0.72%` | `43` | `0` | `2,275` | `17` | `16.70 MB` (`12 MB` stripped) |
| `2dc7d1b` (WS1+WS2) | `obar` warm idle (`60s`) | `389,280` | **22.46 MiB** | `9,492` / `13,292` / `212 kB` | `27.26 MiB` | `0.27%` | `16` | `0` | `833` | `18` | `16.87 MB` |
| **`v0.1.0-rc` (TOML baseline)** | **`obar` warm idle (`60s`)** | `335,470` | **24.16 MiB** | `10,628` / `13,904` / `212 kB` | `29.21 MiB` | **`0.38%`** | `23` | `0` | `2,081` | `21` | `17.24 MB` (`12 MB` stripped) |
| **`v0.1.0` final RC** | **`obar` warm idle (`60s`, IPC+wallpaper)** | `252,600` | **24.06 MiB** | `—` | `—` | `—` | `—` | `0` | `—` | `—` | `12 MB` stripped |
| **2026-12-22 (`cmd=80ee5403e193`, `internal=2be6d3ff257e`)** | **`obar` standalone idle (`60s`, isolated headless Sway `1920x1080@144Hz`)** | `227,905` | **21.74 MiB** | `8,144` / `14,013` / `106 kB` | `27.46 MiB` | **`0.07%`** | `4` | `47` | `1,229` | `15 -> 16` | `20.40 MB` unstripped |

*Post-split measurement note (2026-12-22, `AMD Ryzen 5 5600H`, Go `1.27.3`, `linux/amd64`, 32 local production packages; measured on source trees `cmd=80ee5403e193`, `internal=2be6d3ff257e` with only two doc-comment-only edits afterward): executed via `scripts/measure-idle.sh` (`12s` settle, `60s` interval) in an isolated PID namespace (`unshare`) against headless Sway (`HEADLESS-1 1920x1080@144Hz`, scale `1`), private `dbus-run-session`, isolated XDG directories with empty `[wallpaper] dir`, and read-only PipeWire/Pulse socket reachability. The `47` child CPU ticks came from the default `aiusage` module invoking the local quota CLI child process during the `60s` window (which also attempted `org.freedesktop.secrets` activation on the private session bus); `obar` itself consumed `4` ticks (`0.07%` CPU).*

*Earlier isolated module-gating check (`0.8.1`, 1 output): all 15 modules enabled averaged `22.22 MiB` PSS / `27.63 MiB` RSS (`29` fds); all disabled averaged `18.35 MiB` PSS / `23.22 MiB` RSS (`21` fds, `0` CPU ticks).*

## Regression-Prevention Invariants

Preserve these behaviors across future changes:

1. **Placement contract**: Only `top` and `bottom` are valid bar edges (`internal/settings/settings.go`, `internal/bar/drag.go`); `left`, `center`, and `right` remain layout columns. Overlay placement (`overlays.notify_position`, `overlays.osd_position`) resolves independently through `theme.OverlayPlacement`: `auto` follows the opposite edge on every move, and an overlay pinned to the bar edge clears the bar height and margin.
2. **Backend demand gating**: `cmd/obar/lifecycle.go` determines backend demand from both enabled layout modules and open IPC cards. Preserve shared audio demand for the volume OSD when the volume module is hidden, keep AI and GitHub request handling separate, and expire deferred media IPC opens cleanly.
3. **Wi-Fi prompt callback capture (`7c97224`)**: The two Wi-Fi password prompt callbacks in `cmd/obar/main.go` must retain their original menu and prompt token source even if the live menu changes.
4. **Menu modal & snapshot safety**: `Menu.confirm` callbacks must retire safely on close/reopen and execute outside `m.mu`; split-slider updates must copy-on-write before publishing snapshots; settled closes must release transient card state and never retain plaintext in masked prompt draw snapshots; all menu self-dismissals must route through `closeMenuBatch`.
5. **Brightness watcher (`0.8.4`)**: `internal/brightness` must continue watching sysfs `actual_brightness` when `poll(2)` reports both `POLLPRI` and `POLLERR`, and support external `obar --osd brightness <pct>` updates without idle timers.
6. **Zero-timer idle & lazy surfaces**: Closed menus, hidden OSDs, empty notification strips, and idle/paused timers must hold zero timers, zero active buffers, and zero background polling goroutines.
7. **Live verification safety**: Never run the recording stop handler against a live user script in automated tests, and never mutate `~/.config/obar/{config.toml,layout.json}` or `/etc/nixos/flake.lock` during benchmarks/tests — always use isolated temporary XDG directories.
