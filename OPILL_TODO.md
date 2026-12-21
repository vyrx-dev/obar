# OPILL Roadmap (`OPILL_TODO.md`)

Companion-specific roadmap, IPC contract, visual polish, and architectural decisions for `opill` (`cmd/opill` and `internal/island`).

- Project-wide roadmap, `obar`-specific modules, and shared infrastructure live in [TODO.md](TODO.md).
- Release gates and public launch operations live in [RELEASE_CHECKLIST.md](RELEASE_CHECKLIST.md) and [check-later.md](check-later.md).
- Architecture invariants and live benchmark baselines live in [PROGRESS.md](PROGRESS.md) and [docs/decisions/0017-config-architecture.md](docs/decisions/0017-config-architecture.md).

---

## 1. Release-Blocking for `v0.1.0` (Functional Integration & Reliability)

Everything required so `opill` ships as a stable, independently usable, keyboard-bindable companion alongside `obar` in `v0.1.0`:

- [x] **Core floating pill & exclusive zone**: `28 px` floating pill (`TopMargin = 6`, default `34 px` layer-shell exclusive zone flush with pill bottom), narrow `76×28` resting clock (returns to clock when media is paused), dynamic active-centered workspace pulse (`58–138×28`, up to 11 visible dots with sliding window beyond 11, `180 ms` `EaseOutQuint` dot-to-capsule focus morph), monochrome silver accent (`#E2E2E6`) with semantic recording/warning/amplified colors preserved, and auto-seeded `${XDG_CONFIG_HOME:-~/.config}/opill/config.toml`.
- [x] **Built-in seamless shell switching**: `opill --switch [toggle|obar|opill]` and `obar --switch [toggle|obar|opill]` via `internal/shellswitch` with display-scoped advisory `flock(2)` locks, race-free `pidfd` teardown, and startup readiness acknowledgement.
- [x] **IPC server & consistent one-shot CLI commands** (`$XDG_RUNTIME_DIR/opill-$WAYLAND_DISPLAY.sock` over shared `internal/ipc`):
  - `opill --pill [toggle|expand|collapse|wallpaper|clock|media|player|timer]` (idempotent expand/collapse/clock/media/player/timer/wallpaper verbs preserving any higher-priority active OSD; compacts resting views Media ↔ Clock ↔ Timer via adjacent horizontal flicks).
  - `opill --timer <open|start <duration>|pause|resume|cancel>` (session-local standard countdown controlled by a zero-idle `CLOCK_BOOTTIME` `timerfd`; rejects replacing an active timer and invalid transitions).
  - `opill --media <play-pause|next|prev|seek <±N|N%>>` (e.g. `+10`, `-10`, `50%`; routes to the selected MPRIS player with clear errors when none is active).
  - `opill --wall <open|next|prev|random|set <index>>` (reuses shared `internal/wallpaper` engine across all named outputs without loading thumbnail caches or warmers).
  - `opill --osd brightness <0..100>` (external brightness OSD trigger matching `obar --osd brightness`).
  - `opill --recording stop` (guarded: revalidates live recorder presence before triggering native stop / `OBAR_RECORD_CMD`, single-flight).
  - Clean, discoverable `opill --help` listing all flags, subcommands, and compositor keybinding examples.
- [x] **Startup wallpaper restore & cross-shell keybinding continuity**:
  - Restore the remembered wallpaper from `$XDG_CACHE_HOME/obar/wallpaper.json` after the first interactive frame (skipped in `-bench-morph` mode and skipped per output when detached `swaybg` is already showing the same file).
  - Transparent pre-send fallback between `obar` and `opill` sockets for shared `--wall next|prev|random|set` and `--osd brightness` commands so existing compositor bindings (e.g. `Mod+Shift+W { spawn "obar" "--wall" "random"; }`) keep working seamlessly after `--switch` without duplicate bindings.
- [x] **Scroll-during-OSD accuracy**: Only adjust volume on wheel scroll during `OSDVolume` (not during `OSDBrightness`).
- [x] **Selected-output removal lifecycle**: Watch `client.OutputEvents()` in `cmd/opill` so unplugging the selected monitor exits cleanly with a diagnostic instead of leaving an invisible registered daemon.
- [x] **Documentation & benchmarks**: Documented `opill` config, IPC commands, gestures, and current limitations in `README.md` and `website/`; re-verified isolated 60 s idle benchmarks (`obar` `24.06 MiB` PSS, `opill` `15.66 MiB` PSS / `0.25%` CPU) before tagging `v0.1.0`.

---

## 2. Post-`v0.1.0` — Media Experience & Visual Refinements

Based on the visual references saved locally in `docs/research/references/`:

### Compact Playing Media Pill (`opill-compact-media-eq-reference.png`)
- [x] **Rounded album artwork**: Render MPRIS cover art (`internal/artwork`, local `file://`, `data:`, and SSRF-guarded HTTPS/WebP including Spotify CDN) inside a rounded square on the left instead of a generic music note glyph.
- [x] **Centered track title**: Clean centered single-line truncation with balanced left/right visual weight.
- [x] **Animated 5-bar equalizer**: Smooth 30 FPS 5-bar audio visualizer on the right while actively playing, paced strictly through the Wayland frame callback when visible and paused immediately when resting or paused.
- [x] **Paused resting behavior**: Keep returning to the compact resting clock when media is paused (expandable via click or `opill --pill expand`).

### Expanded Media Card (`opill-expanded-media-reference.png`)
- [x] **Header & art**: Larger rounded album artwork, bold title + muted `Artist · Album` subtitle line, and compact animated equalizer on the right (plus Date/Info fallback when no player is active).
- [x] **Seekable progress bar & timestamps**: Elapsed (`1:33`) and total (`4:56`) time readouts flanking a clickable/draggable progress bar backed by MPRIS `Position` / `mpris:length` / `SetPosition` / `Seek` and `Seeked`.
- [x] **Centered transport & capability-aware controls**: Previous, play/pause, and next controls gated by live MPRIS `CanControl`/`CanPlay`/`CanPause`/`CanGoPrevious`/`CanGoNext` capabilities, visually dimming unsupported controls instead of dead clicks.
- [x] **IPC extensions**: `opill --media seek <±seconds|percent>` implemented with generation/owner-safe dispatch and epoch/timeline-revision freshness guards.

---

## 3. Post-`v0.1.0` — Interactions, Wallpaper Carousel & Quick Settings

Features worth bringing over from `obar` without duplicating underlying backends or bloating `opill`'s idle footprint:

- [x] **Click-outside-to-dismiss & panel state machine (Phase 1)**: Mapped a lazy scale-1 transparent click-catcher layer surface (`opill-catcher`) using `Hide()`/`Show()` reuse + `LayerOverlay` elevation (`LayerSurface.SetLayer`) while any panel is open (`+0.26 MiB` PSS open, `0` FD/shmem leaks, destroyed cleanly on `Close()` after dispatch shutdown). Added `PanelKind` + `PanelMask` and 4 geometry tiers (`Compact`, `Expanded`, `Panel`, `Wide`), and finalized gesture routing (left-click → Media, right-click → Quick Panel, middle-click → Wallpaper Carousel; removed right-click `PlayPause`).
- [x] **Expanded wallpaper carousel (`#155`, `05065c6`)**:
  - Reuses `internal/wallpaper` (shared scan, selection, detached `swaybg` manager, and canonical `204×115` disk thumbnail cache — keeping carousel UI state, search query, and animations strictly inside `internal/island`).
  - Top-left search toggle + centered `"Search wallpapers..."` input bar, horizontal 5-card rounded thumbnail strip (`584×216`) with centered highlighted active card and filename caption.
  - Exclusive keyboard focus (`wl.KeyboardExclusive`) acquired **only** while the carousel is open and released back to `wl.KeyboardNone` immediately on close, switch, or shutdown, with immediate arrow/key input during the open morph.
  - Exposed via middle-click, `opill --wall open` (and bare `opill --wall`), and `opill --pill wallpaper`, matching `obar --wall`.
  - Shares canonical `204×115` thumbnail disk cache keys with `obar` and calls `ClearMemory()` on close (`0` FD/shmem leaks across open/close cycles; `12.33–12.59 MiB` cold idle PSS / `0.00%` CPU).
- [x] **Compact pill polish & shared Spotify/HTTPS artwork (`#156`, refined in follow-up UX cleanup)**:
  - Responsive 30 FPS continuous 5-bar equalizer (`Canvas.FillVerticalCapsuleF`, `0 allocs/op` on warmed draws), instant press-to-expand on Clock/Media/Timer, horizontal touchpad scroll (`first` notch per flick: one adjacent step, no wrap: Media → Clock → Timer on right; Timer → Clock and Clock → eligible Media on left) plus `opill --pill clock|media|timer|player` IPC, active-centered 11-dot workspace row (`58–138×28`), compact clickable red recording dot pinned to `(PID, StartTicks)` via pidfd (without expanded-panel clutter), and shared SSRF-guarded Spotify/HTTPS + WebP artwork loading in `internal/artwork` for both `obar` and `opill` (`0` leaked TLS FDs).
  - Timer view: compact `124×28` (`138×28` with recording dot) tabular countdown (`Timer`, `Timer 05:00`, `Paused 05:00`, `Timer done`), expanded `252×108` control card with `5m/15m/25m` presets and `Pause/Resume`/`Cancel`, matched press/release arm safety, consumed background/scroll and 8 s idle expiry, one-shot completion latch with `Timer done` or `18×2` amber cue on Clock/Media, zero-idle `CLOCK_BOOTTIME` `timerfd` wake (visible per-second or hidden completion-only, zero FDs/goroutines when idle/paused/completed/closed), `--timer` IPC verbs, and `0 B/op, 0 allocs/op` warmed timer renders plus 144 Hz Clock ↔ Timer morph.
- [ ] **Quick settings overview (`pond-annotated-diagram-inspiration.png`, `344×216`, right-click)**:
  - Priority-ordered compact quick-controls panel reusing existing `internal/network`, `internal/bluetooth`, `internal/audio`, `internal/brightness` (adding `Snapshot`/`SetPercent`/`Step`), `internal/battery`, `internal/aiusage` (mandatory AI Usage row via shared helpers extracted from `cmd/obar/aiusage.go`), and `internal/system` (single-line `CPU · RAM · Disk` telemetry via demand mask only while open — zero idle polling/RSS growth).
  - Expose via `opill --menu <settings|wallpaper|media>` or `opill --pill <settings|wallpaper>` consistently with `obar --menu`.
- [ ] **Notification preview morph**: Optional compact toast morph reusing `internal/notify` cleanly when `obar` is not running (must cleanly release `org.freedesktop.Notifications` on `--switch` handoff).

---

## 4. Post-`v0.1.0` — Presentation, Placement & Multi-Output

- [ ] **Attached top-edge notch style**: Opt-in `[island] style = "notch"` attached flush to the top screen edge with smooth concave outer corners (dropped from `v0.1.0` to ship a refined floating pill first).
- [ ] **Multi-output & hot-plug policy**: Decide and implement follow-focused-output vs. mirror-all-outputs behavior, seamless hot-plug recovery, and live output scale changes (`1×`, `1.5×`, `2×`, `3×`).
- [ ] **Rounded corner input regions**: Trim `wl_surface` input region closer to pill corners so clicks just outside the pill arc pass through to underlying windows.
- [ ] **Event-driven config hot-reload**: Watch `${XDG_CONFIG_HOME:-~/.config}/opill/config.toml` (preserving CLI flag overrides `-opacity`/`-output`) and add `opill --reload` once live reload exists.
- [ ] **Cross-resolution & refresh-rate validation matrix**: Verify PSS/RSS, CPU, and draw-time headroom across `1080p 1×`, `1440p 1×/1.5×`, `4K 2×`, `3×`, ultrawide, and `60/120/144/240 Hz`.

---

## 5. Architectural Decisions & Deferred Ideas

- **Wallpaper architecture (shared engine, independent UI)**: Keep `internal/wallpaper` as the single shared engine (directory resolution, scan/select, `$XDG_CACHE_HOME/obar/wallpaper.json`, display-scoped `$XDG_RUNTIME_DIR/obar-swaybg-<display>.json`, and detached process ownership) while keeping config (`[wallpaper].dir`) and picker UI strictly per-shell. Do **not** split into separate wallpaper daemons/states (causes switch-back overwrite conflicts and orphaned processes), and defer a multi-provider interface (`swww`/`awww`, `hyprpaper`, `mpvpaper`, `wpaperd`, `wbg`) until implementing the second provider in `internal/wallpaper`.
- **IPC architecture (shared transport, per-shell verbs)**: Share Unix socket framing, locking, bounds, and pre-send fallback in `internal/ipc`; keep command vocabularies per-shell (`cmd/obar`, `cmd/opill`). Never retry a command after sending (pre-send fallback on `ErrNotRunning` only).
- **Deferred IPC commands**:
  - `--osd volume` (automatic PipeWire/WirePlumber observation already drives volume OSD; add manual injection only when needed).
  - `--workspace next|prev|pulse` (compositors like Niri already provide workspace bindings).
  - `--reload` (deferred until live `config.toml` reload is implemented).
- **Known current limitations (documented for `v0.1.0`)**:
  - `opill` config edits require restarting `opill` (unlike `obar`'s live reload).
  - `opill` renders on one selected output (defaulting to the focused/primary output); wallpaper changes still apply across all named outputs.
  - Workspace stepping clamps at the first and last workspace without wrapping.
  - `opill` does not own `org.freedesktop.Notifications` yet; use `obar` or a standalone daemon while running `opill`.
