# Progress

Current baseline and regression invariants for **OBAR**. See [TODO.md](TODO.md) for active feature work, [check-later.md](check-later.md) for deferred release/packaging/ops tasks, and [docs/decisions/](docs/decisions/) for architectural decision records.

## Current Baseline

- **Release line**: `0.8.4` in `cmd/obar/main.go` (injectable at release build time via `-ldflags "-X main.version=..."`).
- **Pre-release cleanup (PRs #128–#145)**:
  - Fixed menu modal & snapshot safety (`Menu.confirm` retirement on close/reopen, copy-on-write split-slider snapshots, settled-close memory release, plaintext-free masked prompt draw snapshots, removed obsolete inline prompt).
  - Removed dead code and unused fixtures (`-877` LOC), resolved all `golangci-lint` issues (`0 issues`), unified `closeMenuBatch` and backend demand registration (`-522` LOC), and consolidated catalogues and `saveSequencer[T]`.
  - Optimized idle CPU and memory: deduplicated per-scale 12 px Nerd Font faces, narrowed tray D-Bus `PropertiesChanged` matches, suppressed unchanged volume/niri repaints, switched `/proc` recording scan to cached-PID batched reads, and moved slow consumers to deadline-aware `WakeAt` scheduling.
  - Added cross-distro support: `OBAR_RECORD_CMD` override, native Linux `pidfd`-pinned screen recording stop (`internal/system`), configurable `settings.wallpaperDir` defaulting to `<XDG Pictures>/Wallpapers` (`~/Pictures/Wallpapers`) resolved in-process from XDG user-dirs with hot-reload and `-wallpaper-dir` override (scanning only the configured directory), `flake.nix` default package (`12 MB` stripped binary), Linux-only GoReleaser v2 packaging (`.tar.gz`, `.deb`, `.rpm`, Arch `.pkg.tar.zst`, gated AUR `obar-bin`), and `RELEASE_CHECKLIST.md`.
  - Visual & UX polish: adopted monochrome silver interactive accent tokens (`AccentForeground` `#d4d4d4` / `AccentSurface` `#ffffff1a` / `AccentOnStrong` `#141414`) across active controls while keeping color strictly semantic (`ActiveGreen` `#7da680`, `WarningForeground` `#cca86e`, `DangerForeground` `#d88484`), removed 2 px bottom selection rails on Calendar today and segmented controls, and added an `Automatic` row to the media player picker to clear saved pins.
  - Added decoupled Dynamic Island companion (`cmd/opill` + `internal/island`, zero `internal/bar`/`internal/menu` imports) with tight floating-pill proportions (`76×28` resting clock, dynamic `58–78×28` halo-free workspace capsule, OSD, expanded media controls), auto-seeded `~/.config/opill/config.toml`, `Canvas.Clear`/`ClearRect`, frame-coherent `LayerSurface.InputRegion`, and live Wayland idle / 60 Hz / 144 Hz benchmarks (see [docs/research/opill-feasibility.md](docs/research/opill-feasibility.md)).
  - Removed obsolete dev docs/screenshots and scrubbed third-party shell references and personal hardware identifiers from tracked files.
- **Cumulative cleanup impact**: **`-1,168` net Go LOC** (pre-release cleanup), `0` `golangci-lint` issues, full `-race` test suite green, `website/tools/check.py` green.

## Idle Performance & Memory Benchmark Ledger

**Target**: OBAR Idle PSS **< 25 MiB** (`scripts/measure-idle.sh`, `OBAR_BENCH_SETTLE=12`, `OBAR_BENCH_INTERVAL=60`, quiet host, isolated read-only copies of user `XDG_CONFIG_HOME` and `XDG_CACHE_HOME`).

| Revision | Binary / Mode | `first_frame_us` | **PSS** | `Pss_Anon` / `File` / `Shmem` | `VmRSS` | CPU % | Ticks | Child Ticks | Ctx Sw | Threads | Binary Size |
|---|---|---:|---:|---|---:|---:|---:|---:|---:|---:|---:|
| `1351a05` (pre-cleanup) | `obar` warm idle (`60s`) | `261,189` | **22.79 MiB** | `9,420` / `13,490` / `424 kB` | `27.84 MiB` | `0.32%` | `19` | `—` | `1,526` | `16` | `16.63 MB` |
| `efb3f73` (post-deadcode) | `obar` warm idle (`60s`) | `360,766` | **22.89 MiB** | `9,236` / `13,781` / `424 kB` | `28.11 MiB` | `0.52%` | `31` | `0` | `2,776` | `16` | `16.63 MB` |
| `3f7c7a5` (post-perf) | `obar` warm idle (`60s`) | `381,078` | **23.57 MiB** | `10,292` / `13,416` / `424 kB` | `29.27 MiB` | `0.60%` | `36` | `0` | `3,379` | `19` | `16.70 MB` (`12 MB` stripped) |
| `f9aae41` | `obar` warm idle (`60s`) | `599,414` | **22.09 MiB** | `9,240` / `13,167` / `212 kB` | `27.00 MiB` | `0.72%` | `43` | `0` | `2,275` | `17` | `16.70 MB` (`12 MB` stripped) |
| **`2dc7d1b` (WS1+WS2)** | **`obar` warm idle (`60s`)** | `389,280` | **22.46 MiB** | `9,492` / `13,292` / `212 kB` | `27.26 MiB` | **`0.27%`** | `16` | `0` | `833` | `18` | `16.87 MB` |
| `2ded936` (`opill`) | `opill` warm idle (`60s`) | `244,463` | **13.60 MiB** | `7,556` / `6,314` / `56 kB` | `17.80 MiB` | **`0.25%`** | `15` | `0` | `941` | `14` | `7.17 MB` (`4.90 MB` stripped) |
| `2ded936` (`opill`) | `opill` active morph `60 Hz` (`10s`, `267` drawn / `268` frame CBs, `154.3 µs` avg) | `102,895` | **12.19 MiB** | `6,112` / `6,314` / `56 kB` | `16.39 MiB` | **`1.20%`** | `12` | `0` | `4,447` | `13` | `7.17 MB` (`4.90 MB` stripped) |
| `2ded936` (`opill`) | `opill` active morph `144 Hz` (`10s`, `577` drawn / `578` frame CBs, `143.5 µs` avg) | `97,171` | **9.82 MiB** | `6,056` / `6,314` / `56 kB` | `16.33 MiB` | **`1.90%`** | `19` | `0` | `10,903` | `16` | `7.17 MB` (`4.90 MB` stripped) |
| `opill-notch` | `opill -style notch` active morph `144 Hz` (`10s`, `575` drawn / `575` frame CBs, `174.2 µs` avg) | `105,377` | **12.22 MiB** | `6,024` / `6,437` / `56 kB` | `16.36 MiB` | **`2.70%`** | `27` | `0` | `10,254` | `13` | `7.43 MB` |

*Earlier isolated module-gating check (`0.8.1`, 1 output): all 15 modules enabled averaged `22.22 MiB` PSS / `27.63 MiB` RSS (`29` fds); all disabled averaged `18.35 MiB` PSS / `23.22 MiB` RSS (`21` fds, `0` CPU ticks).*

## Regression-Prevention Invariants

Preserve these behaviors across future changes:

1. **Placement contract**: Only `top` and `bottom` are valid bar edges (`internal/settings/settings.go`, `internal/bar/drag.go`); `left`, `center`, and `right` remain layout columns. Overlay placement (`settings.notifyPosition`, `settings.osdPosition`) resolves independently through `theme.OverlayPlacement`: `auto` follows the opposite edge on every move, and an overlay pinned to the bar edge clears the bar height and margin.
2. **Backend demand gating**: `cmd/obar/lifecycle.go` determines backend demand from both enabled layout modules and open IPC cards. Preserve shared audio demand for the volume OSD when the volume module is hidden, keep AI and GitHub request handling separate, and expire deferred media IPC opens cleanly.
3. **Wi-Fi prompt callback capture (`7c97224`)**: The two Wi-Fi password prompt callbacks in `cmd/obar/main.go` must retain their original menu and prompt token source even if the live menu changes.
4. **Menu modal & snapshot safety**: `Menu.confirm` callbacks must retire safely on close/reopen and execute outside `m.mu`; split-slider updates must copy-on-write before publishing snapshots; settled closes must release transient card state and never retain plaintext in masked prompt draw snapshots; all menu self-dismissals must route through `closeMenuBatch`.
5. **Brightness watcher (`0.8.4`)**: `internal/brightness` must continue watching sysfs `actual_brightness` when `poll(2)` reports both `POLLPRI` and `POLLERR`, and support external `obar --osd brightness <pct>` updates without idle timers.
6. **Zero-timer idle & lazy surfaces**: Closed menus, hidden OSDs, empty notification strips, and idle/paused timers must hold zero timers, zero active buffers, and zero background polling goroutines.
7. **Live verification safety**: Never run the recording dot's click handler against a live user script in automated tests, and never mutate `~/.config/obar/layout.json` or `/etc/nixos/flake.lock` during benchmarks/tests — always use isolated temporary XDG directories.
