# Progress

Current baseline and regression invariants for **OBAR**. See [TODO.md](TODO.md) for active feature work, [check-later.md](check-later.md) for deferred release/packaging/ops tasks, and [docs/decisions/](docs/decisions/) for architectural decision records.

## Current Baseline

- **Release line**: `0.1.0` in `cmd/obar/main.go`, `cmd/opill/main.go`, and `flake.nix` (injectable at release build time via `-ldflags "-X main.version=..."`).
- **Pre-release cleanup (PRs #128–#145) & `v0.1.0` architecture**:
  - Fixed menu modal & snapshot safety (`Menu.confirm` retirement on close/reopen, copy-on-write split-slider snapshots, settled-close memory release, plaintext-free masked prompt draw snapshots, removed obsolete inline prompt).
  - Removed dead code and unused fixtures (`-877` LOC), resolved all `golangci-lint` issues (`0 issues`), unified `closeMenuBatch` and backend demand registration (`-522` LOC), and consolidated catalogues and `saveSequencer[T]`.
  - Optimized idle CPU and memory: deduplicated per-scale 12 px Nerd Font faces, narrowed tray D-Bus `PropertiesChanged` matches, suppressed unchanged volume/niri repaints, switched `/proc` recording scan to cached-PID batched reads, and moved slow consumers to deadline-aware `WakeAt` scheduling.
  - Added cross-distro support: `OBAR_RECORD_CMD` override, native Linux `pidfd`-pinned screen recording stop (`internal/system`), configurable `[wallpaper] dir` defaulting to `<XDG Pictures>/Wallpapers` (`~/Pictures/Wallpapers`) resolved in-process from XDG user-dirs with hot-reload and `-wallpaper-dir` override (scanning only the configured directory), `flake.nix` default package (`12 MB` stripped `obar` + `4.9 MB` stripped `opill`), Linux-only GoReleaser v2 packaging (`.tar.gz`, `.deb`, `.rpm`, Arch `.pkg.tar.zst`, gated AUR `obar-bin`), and `RELEASE_CHECKLIST.md`.
  - Visual & UX polish: adopted monochrome silver interactive accent tokens (`AccentForeground` `#d4d4d4` / `AccentSurface` `#ffffff1a` / `AccentOnStrong` `#141414`) across active controls while keeping color strictly semantic (`ActiveGreen` `#7da680`, `WarningForeground` `#cca86e`, `DangerForeground` `#d88484`), removed 2 px bottom selection rails on Calendar today and segmented controls, and added an `Automatic` row to the media player picker to clear saved pins.
  - Migrated `obar` configuration to commented TOML (`~/.config/obar/config.toml`) with a surgical comment-preserving key patcher for interactive saves and backward-compatible legacy `layout.json` import (ADR 0017), sibling `~/.config/opill/config.toml`, detached `pidfd`-tracked `swaybg` wallpaper management (`internal/wallpaper`) surviving shell switches with zero flicker, and built-in seamless switching (`obar --switch` / `opill --switch` via `internal/shellswitch`).
  - Added decoupled Dynamic Island companion (`cmd/opill` + `internal/island`, zero `internal/bar`/`internal/menu` imports) with tight floating-pill proportions (`76×28` resting clock, dynamic `58–78×28` halo-free workspace capsule with `180 ms` `EaseOutQuint` morph, default `34 px` exclusive zone, OSD, expanded media controls), auto-seeded `~/.config/opill/config.toml`, `Canvas.Clear`/`ClearRect`, frame-coherent `LayerSurface.InputRegion`, and live Wayland idle / 60 Hz / 144 Hz benchmarks (see [docs/research/opill-feasibility.md](docs/research/opill-feasibility.md)).
  - **Phase 0 (`#149`, `231b8e9`)**: Single-pass `settings.LoadAndSeed()`, narrowed `internal/notify` D-Bus `NameOwnerChanged` match rule, zero-polling `wallpaper.PauseGate`, MPRIS capability/seek metadata (`CardUpdates`, `Can*`, `Seeked`), visible-state island refresh gating, `audio.NewWithOptions(DisableDeviceTracking: true)`, bounded async `cmd/opill` media/focus workers + `workspaceStepTracker`, and optional `[island] recording_indicator` (reducing `opill` idle to `12.03–12.38 MiB` PSS).
  - **Phase 1 (`#150`, `98a9df3`)**: `PanelKind` (`PanelNone`/`PanelMedia`/`PanelQuick`/`PanelWallpaper`) + `PanelMask` state machine, 4 surface geometry tiers (`Compact 320×40`, `Expanded 360×124`, `Panel 360×228`, `Wide 600×228`), exact gesture routing (removed right-click `PlayPause`; left→Media, right→Quick, middle→Wallpaper, masked by `EnabledPanels`), stale media transport hit guard, `LayerSurface.SetLayer` overlay elevation with retryable failure tracking, and lazy scale-1 single-buffer transparent outside-click catcher (`opill-catcher`) using `Hide()`/`Show()` reuse (`+0.26 MiB` PSS open, `0` FD/shmem leaks across 11 cycles).
  - **Phases 2–4 (`feat/opill-media-experience`)**: Compact playing media pill (`220×28`, rounded local `file://`/`data:` album art via async `mediaArtCoordinator`, centered title, Wayland frame-callback-paced 15–20 Hz 5-bar synthetic EQ with zero hidden work), expanded media card (`352×148`, seekable timeline & timestamps, capability-aware `⏮ ⏸/▶ ⏭` transport, Date/Info no-player fallback), bounded `mediaWorker` + `mediaPositionSampler` with epoch/timeline-revision freshness guards for ID-less relative seeks, and `opill --media seek <±Ns|N%>`.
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
| **`v0.1.0-rc` (TOML+switch)** | **`obar` warm idle (`60s`)** | `335,470` | **24.16 MiB** | `10,628` / `13,904` / `212 kB` | `29.21 MiB` | **`0.38%`** | `23` | `0` | `2,081` | `21` | `17.24 MB` (`12 MB` stripped) |
| **`v0.1.0-rc` (`opill`)** | **`opill` warm idle (`60s`)** | `101,648` | **14.83 MiB** | `7,544` / `7,586` / `52 kB` | `17.91 MiB` | **`0.27%`** | `16` | `0` | `1,325` | `13` | `7.49 MB` (`4.9 MB` stripped) |
| **`v0.1.0-rc` (`opill`)** | **`opill` active morph `60 Hz` (`10s`, `311/311` CBs, `128.3 µs` avg)** | `90,323` | **13.58 MiB** | `6,208` / `7,650` / `52 kB` | `16.67 MiB` | **`1.10%`** | `11` | `0` | `4,561` | `12` | `7.49 MB` (`4.9 MB` stripped) |
| **`v0.1.0-rc` (`opill`)** | **`opill` active morph `144 Hz` (`10s`, `679/679` CBs, `114.4 µs` avg)** | `104,043` | **13.71 MiB** | `6,332` / `7,650` / `52 kB` | `16.79 MiB` | **`1.90%`** | `19` | `0` | `12,535` | `13` | `7.49 MB` (`4.9 MB` stripped) |
| **`v0.1.0` final RC** | **`obar` warm idle (`60s`, shared IPC+wallpaper)** | `252,600` | **24.06 MiB** | `—` | `—` | `—` | `—` | `0` | `—` | `—` | `12 MB` stripped |
| **`v0.1.0` final RC** | **`opill` warm idle (`60s`, IPC+wall restore)** | `109,900` | **15.66 MiB** | `—` | `—` | **`0.25%`** | `15` | `0` | `—` | `—` | `4.9 MB` stripped |
| **`231b8e9` (Phase 0)** | **`opill` warm idle (`60s`, `recording_indicator=true`)** | `96,200` | **12.38 MiB** | `—` | `—` | **`0.27%`** | `16` | `0` | `—` | `12` | `—` |
| **`231b8e9` (Phase 0)** | **`opill` warm idle (`60s`, `recording_indicator=false`)** | `—` | **12.03 MiB** | `—` | `—` | **`0.00%`** | `0` | `0` | `0` | `12` | `—` |
| **Phase 1 (`98a9df3`)** | **`opill` idle → open w/ catcher → closed after 11 cycles** | `175,018` | **12.31 → 12.57 → 13.20 MiB** | shmem `26 → 176 → 52 kB` | `16.36 → 16.82 → 17.33 MiB` | `—` | `—` | `0` | `—` | `12` (`23→24→23` FDs) | `—` |
| **Phases 2–4 (PR 3)** | **`opill` warm idle (`recording_indicator=false`)** | `—` | **12.61–12.83 MiB** | shmem `52 kB` | `—` | **`0.00%–0.07%`** | `—` | `0` | `—` | `12` | `—` |
| **Phases 2–4 (PR 3)** | **`opill` Date/Info expand/collapse (21 cycles)** | `—` | **10.89 → 11.47 → 12.68 MiB** | `—` | `—` | `—` | `—` | `0` | `—` | `23→24→23` FDs | `—` |
| **Phases 2–4 (PR 3)** | **`opill` active Spotify compact EQ (`15–20 Hz`)** | `—` | **11.91 MiB** | `—` | `—` | **`1.53%`** | `—` | `0` | `—` | `—` | `—` |

*Earlier isolated module-gating check (`0.8.1`, 1 output): all 15 modules enabled averaged `22.22 MiB` PSS / `27.63 MiB` RSS (`29` fds); all disabled averaged `18.35 MiB` PSS / `23.22 MiB` RSS (`21` fds, `0` CPU ticks).*

## Regression-Prevention Invariants

Preserve these behaviors across future changes:

1. **Placement contract**: Only `top` and `bottom` are valid bar edges (`internal/settings/settings.go`, `internal/bar/drag.go`); `left`, `center`, and `right` remain layout columns. Overlay placement (`overlays.notify_position`, `overlays.osd_position`) resolves independently through `theme.OverlayPlacement`: `auto` follows the opposite edge on every move, and an overlay pinned to the bar edge clears the bar height and margin.
2. **Backend demand gating**: `cmd/obar/lifecycle.go` determines backend demand from both enabled layout modules and open IPC cards. Preserve shared audio demand for the volume OSD when the volume module is hidden, keep AI and GitHub request handling separate, and expire deferred media IPC opens cleanly.
3. **Wi-Fi prompt callback capture (`7c97224`)**: The two Wi-Fi password prompt callbacks in `cmd/obar/main.go` must retain their original menu and prompt token source even if the live menu changes.
4. **Menu modal & snapshot safety**: `Menu.confirm` callbacks must retire safely on close/reopen and execute outside `m.mu`; split-slider updates must copy-on-write before publishing snapshots; settled closes must release transient card state and never retain plaintext in masked prompt draw snapshots; all menu self-dismissals must route through `closeMenuBatch`.
5. **Brightness watcher (`0.8.4`)**: `internal/brightness` must continue watching sysfs `actual_brightness` when `poll(2)` reports both `POLLPRI` and `POLLERR`, and support external `obar --osd brightness <pct>` updates without idle timers.
6. **Zero-timer idle & lazy surfaces**: Closed menus, hidden OSDs, empty notification strips, and idle/paused timers must hold zero timers, zero active buffers, and zero background polling goroutines.
7. **Live verification safety**: Never run the recording dot's click handler against a live user script in automated tests, and never mutate `~/.config/obar/{config.toml,layout.json}`, `~/.config/opill/config.toml`, or `/etc/nixos/flake.lock` during benchmarks/tests — always use isolated temporary XDG directories.
