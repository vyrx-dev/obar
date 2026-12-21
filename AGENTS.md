# OBAR — Agent Guide

OBAR is a lightweight, native Go Wayland status bar (`wl_shm` ARGB8888 + FreeType + `zwlr_layer_shell_v1`). It has zero GTK, Qt, QML, EGL, or web runtime dependencies.

Read [PROGRESS.md](PROGRESS.md) for current status and invariants, [TODO.md](TODO.md) for active `obar` roadmap work, [OPILL_TODO.md](OPILL_TODO.md) for the `opill` companion roadmap and current limitations, and [check-later.md](check-later.md) for deferred release, packaging, and ops items.

## Priorities

1. **Practicality > Readability > Aesthetics** — ship clean, obvious Go code that a stranger can maintain.
2. **Low RSS and CPU** — event-driven by default; zero idle timers, zero unnecessary repaints, zero hidden-surface buffers.
3. **Minimal dependencies** — no UI toolkits, no runtime plugin API, no configuration DSL.

## Repository Layout

| Path | Responsibility |
|---|---|
| `cmd/obar/` | Entry point, CLI flags, IPC server (`--menu`, `--bar`, `--notify`, `--wall`, `--osd`, `--switch`), event loop, module & card wiring |
| `cmd/opill/` | Floating pill / dynamic island companion entry point, flags, and `--switch` handling |
| `internal/island/` | `opill` island state, rendering, pill config loader (`opill/config.toml`), gestures, and shell transitions |
| `internal/ipc/` | Shared Unix socket client/server transport with line bounds and one-shot command delivery |
| `internal/shellswitch/` | Advisory display locks and graceful `obar` ↔ `opill` switching |
| `internal/wl/` | Wayland client, `wl_shm` buffers, `LayerSurface`, seat/pointer/keyboard routing, `RoundedBlurRects` (`ext_background_effect_v1`) |
| `internal/wl/proto/` | Committed generated bindings: `layershell` (`zwlr_layer_shell_v1`) and `backgroundeffect` (`ext_background_effect_v1`) |
| `internal/render/` | ARGB8888 software canvas, FreeType + fontconfig text, supersampled rounded rects/strokes, easing, `Ellipsize` |
| `internal/theme/` | Single source of truth for the neutral obsidian palette, radii, spacing, motion, `SurfaceOpacity`, and `antigravity_mark.svg` |
| `internal/bar/` | Per-output bar surface, 3-section layout, atomic hit boxes, top/bottom drag gesture, double-click opacity toggle |
| `internal/modules/` | One renderer file per bar module (`workspaces`, `media`, `recording`, `tray`, `update`, `cpu`, `memory`, `disk`, `aiusage`, `github`, `bluetooth`, `wifi`, `volume`, `battery`, `clock`) |
| `internal/menu/` | Reusable popup surface, row-list cards, calendar grid, timer card, 3-column layout editor, wallpaper carousel |
| `internal/osd/` | Lazy `obar-osd` overlay capsule (`240×54`, source icon, `130×6` track at `44 px`, percentage readout, muted gray `OSDForegroundMuted`, red `OSDAmplifiedForeground` above `100%` when unmuted) for brightness and volume, burst coalescing, auto-hide timer |
| `internal/notify/` | Built-in `org.freedesktop.Notifications` daemon, bounded toast model, lazy per-output `obar-notify` strips |
| `internal/settings/` | Atomic, size-bounded reader/writer for `${XDG_CONFIG_HOME:-$HOME/.config}/obar/config.toml` with comment-preserving TOML patching, live reload watch, and backward-compatible import from legacy `layout.json` |
| `internal/niri/` | Niri `$NIRI_SOCKET` workspace event stream and one-shot `FocusWorkspace` |
| `internal/clock/` | Minute-boundary timer and `systemd-logind` `PrepareForSleep` resume watch |
| `internal/timer/` | Pure-Go countdown & 25/5 Pomodoro controller (`CLOCK_BOOTTIME` suspend-aware deadlines, zero idle timers) |
| `internal/system/` | Shared 2 s tick for `/proc/stat` CPU (aggregate + per-core), hwmon temp, memory + swap, 30 s disk + custom `disk.paths`, and `/proc` recording scan |
| `internal/lastupdate/` | Universal distro update tracker (NixOS, Arch family, Ubuntu/Debian family, Fedora DNF4/DNF5, Void, openSUSE) with single inotify fd and 30 min day rollover |
| `internal/nixupdate/` | NixOS `/etc/nixos/flake.lock` + running revision + generations backend used by `internal/lastupdate` |
| `internal/network/` | NetworkManager D-Bus primary connection, Wi-Fi scan/connect/forget |
| `internal/bluetooth/` | BlueZ D-Bus adapter/device state and card-scoped `org.bluez.Agent1` |
| `internal/brightness/` | `/sys/class/backlight` `poll(2)` watch (no timer or subprocess) |
| `internal/battery/` | UPower D-Bus battery snapshot and property signals |
| `internal/audio/` | PipeWire/WirePlumber control (`wpctl`/`pactl`), decoupled urgent level vs structural device workers, `pactl subscribe` events, and default-switch notifications |
| `internal/powerprofile/` | `powerprofilesctl` list/get/set wrapper |
| `internal/mpris/` | Session-bus MPRIS player discovery, metadata, and selection |
| `internal/artwork/` | Shared cover art loader (`file://`, `data:`, SSRF-guarded HTTPS + WebP + Spotify CDN via single `guardedDialer` and `request.go`) with 2 MB / 16 MP caps |
| `internal/aiusage/` | `ai-usagebar usage --json` client (schema v1, one call in flight) |
| `internal/github/` | `gh api` notifications and activity client with ETag and rate-limit backoff |
| `internal/tray/` | Hand-written `StatusNotifierItem` watcher/host, `com.canonical.dbusmenu` sessions, bounded icon cache |
| `internal/wallpaper/` | Configured/XDG directory scan, ImageMagick thumbnail cache, startup warm, `swaybg` manager |
| `internal/svgicon/` | Shared `oksvg`/`rasterx` helper for tray SVGs and the Antigravity mark |
| `scripts/measure-idle.sh` | 60 s idle PSS/RSS, CPU ticks (self + children), context switches, threads, and first-frame benchmark (always run after feature additions; keep idle PSS < 25 MiB) |
| `LICENSES/` & `NOTICE` | Verbatim third-party licenses (`wlbar-MIT.txt`) and attribution index |

## Core Invariants

- **No config DSL or theme file**: `obar` reads `${XDG_CONFIG_HOME:-$HOME/.config}/obar/config.toml` with sections `[bar]` (`position`, `surface_opacity`, `border_radius`, `workspace_style`, `tray_mode`), `[overlays]` (`notify_position`, `osd_position`), `[modules]` (`left`, `center`, `right`, `text`, optional `hidden`), `[media]` (`player`, `compact`), `[timer]` (`progress`), `[disk]` (`paths`), and `[wallpaper]` (`dir`). Legacy `layout.json` is automatically imported once into `config.toml` when `config.toml` is missing, with the legacy file kept intact. `opill` reads `${XDG_CONFIG_HOME:-$HOME/.config}/opill/config.toml` (`[island]` `surface_opacity` / `exclusive_zone` / `output`, `[media]` `player`, `[wallpaper]` `dir`) and requires a restart to apply edits. `wallpaper.dir` defaults to `<XDG Pictures>/Wallpapers` (`~/Pictures/Wallpapers`) and scans only that configured directory (overridden by `-wallpaper-dir`). `timer.progress` defaults to true; setting it to false hides the timer line without disabling alarms. Machine-specific overrides use CLI flags; visual tokens belong in `internal/theme/theme.go`.
- **Placement**: Only top and bottom are valid bar edges. Keep left, center and right as module sections. Resolve notifications and OSD independently through `theme.OverlayPlacement`. Auto follows the opposite edge on every move. A pinned overlay on the bar edge clears its height and margin.
- **Backend demand**: Check `cmd/obar/lifecycle.go` before adding a backend. A hidden module may still have an open IPC card. Preserve shared services such as volume OSD when hiding their module.
- **Theme is the single source of truth**: Never hardcode colors, radii, paddings, or durations in renderers or cards.
- **Wayland thread safety**: Every `go-wayland` request and proxy lookup must hold `Client.WlLock()`; `ReadMsg()` stays outside the lock. FreeType calls serialize on `ftMu`.
- **Event-driven idle contract**: Use D-Bus signals, inotify, `poll(2)`, or compositor events. Never add per-module polling loops or idle timers. Closed cards, hidden OSDs, and empty notification strips must hold zero timers and zero buffers. Unchanged snapshots must skip repaints.
- **Resilience**: A failing backend shows a placeholder (or hides cleanly) and logs once (`sync.Once`/`sync.Map`). Never crash the bar.
- **Security & durability bounds**:
  - IPC sockets (`$XDG_RUNTIME_DIR/obar-$WAYLAND_DISPLAY.sock` and `$XDG_RUNTIME_DIR/opill-$WAYLAND_DISPLAY.sock`): 4096 B max line, max 16 concurrent handlers, read/write deadlines.
  - `config.toml` (`obar` and `opill`): 1 MiB read/write cap; `obar` saves via surgical comment-preserving TOML patch, temp file + `fsync` + rename + parent-dir sync, serialized via `updateMu` and save sequencers; legacy `layout.json` is read-only fallback/import input and is never removed.
  - Subprocesses: always pass `exec.CommandContext` with timeouts/deadlines (never poll via shell-out), validate external URLs (`https://github.com/...`), pass absolute paths to ImageMagick, and bound concurrent image decodes and caches (tray cache cap: 128).
- **Decoupled `opill` UX & interaction invariants**:
  - `cmd/opill` and `internal/island` must never import `internal/bar` or `internal/menu`.
  - **Instant press-to-expand**: Left-clicking compact Clock/Media/Timer expands immediately on `BtnLeft` press (Timer opens `PanelTimer`; Clock/Media open `PanelMedia`/Date/Info); do not add release-deferred pointer click-and-drag gestures on the 28 px pill.
  - **Single-flick horizontal scroll**: Compact Media ↔ Clock ↔ Timer switching uses `OnHorizontalScroll` (`first bool`, finger `axis_stop` rearm, non-finger `180 ms` idle rearm) with one adjacent step and no wrap: positive X moves Media → Clock → Timer (Timer stays), negative X moves Timer → Clock and Clock → Media only when eligible playing labeled media exists (Media stays). It requires matching painted compact hits and is exposed via IPC (`--pill clock`, `--pill media`, `--pill timer`, `--pill player`). Keep every user-facing pill action IPC-accessible.
  - **Timer**: Compact `124×28` (`138×28` with recording dot, text clears through `x=116` before the dot at `W-12`) shows `Timer`, `Timer 05:00`, `Paused 05:00`, or `Timer done` with tabular digits; expanded `PanelTimer` is `252×108` (`r28`) reusing `TierExpanded`, with `y=30` header, `y=56` `34 px` buttons (`5m/15m/25m` presets or `Pause/Resume` + `Cancel`), interior clip, matched press/release arm safety, consumed background/scroll, no exclusive keyboard focus, and 8 s idle expiry refreshed only by explicit pointer interaction. Completion latches once: `Timer done` on compact Timer or an `18×2` amber cue on Clock/Media, deferred under covers; opening `PanelTimer` acknowledges a prior latch, while a latch occurring while open shows `Done` until acknowledged/closed/restarted. Explicit Timer selection sits below OSD/panel/Workspace and above Clock/Media, cleared only by explicit Clock or accepted Media. `cmd/opill/timer.go` wraps one standard `internal/timer.Controller` and one absolute `CLOCK_BOOTTIME` `timerfd`: next visible second boundary when visible, completion-only when hidden, zero timerfds/reader goroutines when idle/paused/completed/closed, serialized IPC/pointer intents, rollback on arm failure, and session-local state (`--timer open|start <duration>|pause|resume|cancel`).
  - **Recording indicator**: Compact red dot (`7 px` clearance) plus passive Clock elapsed time (`HH:MM | mm:ss ●`, `128×28` / `152×28` at `≥1h` / `Nh` at `≥100h`, dot-only `76×28` fallback when boot timing is invalid, never auto-switching views, no expanded Stop button); settled press on the dot arms stop and matching release inside the unchanged dot commits with `(PID, StartTicks)` pidfd identity verification.
  - **Workspace dots**: 11-slot active-centered sliding window (`58..138 px`, `≤148 px` with recording dot) using physical-pixel capacity fitting, with a `34×16` numbered active capsule and `2×2` overflow edge cues above 11 workspaces so the active capsule never flickers or disappears.
  - **30 FPS EQ**: Lively continuous 5-bar harmonic EQ (`0.50 s` primary / `0.67–1.03 s` per-bar secondary, `3.5/1.5 px` amplitudes) maintaining `0 B/op`, `0 allocs/op` on warmed renders.
- **Licensing policy**: Root `LICENSE` is OBAR's own MIT (`Copyright (c) 2026 vyrx-dev`). Adapted third-party code gets its own verbatim `LICENSES/<project>-<license>.txt` indexed in `NOTICE`; never fold upstream notices into `LICENSE`. Never copy GPL-3.0 code — architectural reference only.

## Skill Dispatch Table

Load the matching focused skill before making changes in that area:

| Task trigger | Skill file |
|---|---|
| Adding or modifying bar modules, hit boxes, layout slots, or icon/text toggles | `agents/skills/adding-modules/SKILL.md` |
| Changing `internal/wl`, `internal/render`, `wl_shm`, blur regions (`ext_background_effect_v1`), OSD, or notification strips | `agents/skills/wayland-rendering-blur/SKILL.md` |
| Visual styling, `internal/theme` tokens, `internal/menu` cards, workspace/OSD/toast visual states | `agents/skills/ui-cards-theme/SKILL.md` |
| Writing tests, running `scripts/measure-idle.sh`, or doing live Wayland visual verification | `agents/skills/testing-and-performance/SKILL.md` |
| Editing the documentation site, typography/spacing, mobile navigation, sponsorship UI, or `website/tools/check.py` | `agents/skills/website-and-docs/SKILL.md` |

## Verification Gates

Run all six before finishing any code change:

```bash
gofmt -l cmd internal
nix develop --command go vet ./...
nix develop --command go build ./...
nix develop --command go test -race -count=1 ./...
nix develop --command golangci-lint run ./...
nix develop --command ./scripts/measure-idle.sh  # after feature/perf changes (target < 25 MiB PSS)
```

`scripts/measure-idle.sh` reports `pss_mb` (from `/proc/<pid>/smaps_rollup`), `rss_mb`, `cpu_ticks_60s`, `child_cpu_ticks_60s`, `context_switches_60s`, `threads_start`/`threads`, and defaults to `OBAR_BENCH_SETTLE=12` so startup wallpaper cache warming settles before the 60 s window. See the testing skill for config/cache isolation and live-session restoration.

## Git & PR Conventions

- Use a feature/fix branch and PR for code changes; plain imperative commit messages without generated-by or co-author trailers.
- Keep `DEPENDENCIES.md` updated if any runtime tool or Go module changes.
