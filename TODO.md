# TODO

## 0.8.1


See [PROGRESS.md](PROGRESS.md) for the 0.8.1 changes and the Later / Post-release roadmap below for the backlog.

## Released baseline (0.8.0)

**Changes for 0.8.0** (version `0.8.0` in `cmd/obar/main.go`):
- **Menu consistency**: connected Wi-Fi/Bluetooth rows, the current media player and the default audio device use a neutral check after the name with no selection band; active segments and calendar today keep the original faint translucent neutral accents with a 2 px neutral bottom line and no hover fill or selection rails.
- **Timer**: blank duration field with `Reset` and `Start`, no presets. The optional 2 px amber line sits inside the bar on the edge facing the desktop (top for a bottom bar, bottom for a top bar), shrinks toward the left, and is gray while paused. `settings.timerProgress` defaults to `true`, is seeded at startup for an existing valid layout and on first save for new files; `false` hides the line and its fast cadence while preserving the timer card and completion alarms.
- **Battery card**: `280 px`, flat 34 px charge state row with meter, 20 px headings, 32 px segments, 6 px group gap, summary-aligned controls, icon-only known power modes and neutral-check stacked rows for unknown profiles; no selection slide.
- **Workspaces and tray**: pill geometry (`14×6` focused / `10×6` unfocused, `5 px`/`6 px` dots) and the left edge stay fixed; focus morph is a `140 ms` quadratic ease-out on compositor frames. The per-output tray drawer moves its chevron left to reveal stationary right-anchored icons, makes only settled icons clickable, and runs `150 ms` open / `110 ms` close on compositor frames with no timers or moving hit boxes.
- **Disk and NixOS**: Disk shows statfs `Bavail` available space in binary units; the NixOS card separates the revision date from generation dates and reads the running version and lock file once per snapshot.

Included since 0.7.0 (PRs #102–#106):
- **PR #102** serialized Bluetooth discovery ownership with retryable stop ownership; **PR #105** added unboxed `46 px` Wi-Fi/Bluetooth active rows, bounded card-scoped Bluetooth discovery (`15 s` one-shot timer while open, `30 s` cooldown, audio-connection guard, retained rows, inline Refresh errors), and serialized scan start/stop with resync.
- **PR #103** made inactive-monitor workspace pills solid and menu hover foreground-only; added the compact separator-free battery card and compact Timer/Pomodoro controls.
- **PR #104** added selective `/proc` sampling, hidden-module snapshot skips, deterministic battery `Close` and a `100 ms` CPU warm-up guard with near-immediate first CPU value; **PR #106** gated optional backends on layout/card demand with lifecycle start/stop and instant resume, canceled shared GitHub contexts, and expired deferred media IPC opens cleanly.
- **PR #111** (`01ecc2d`) reverted #107–#110 (vertical bars), restoring top/bottom placement and opposite-edge auto overlays.

The previous release is `0.7.0` (`d30d60a`) covering PRs #89–#101. Handoff notes in [PROGRESS.md](PROGRESS.md).

Recently shipped (PRs #89–#101):
- **PR #101**: `0.7.0` release prep: version bump to `0.7.0`, synced `README.md`/website/`AGENTS.md`/`TODO.md`, and clarified historical notes.
- **PR #100**: UX consistency polish. `settings.diskPaths` is the single folder source, seeded with five defaults (`~/Downloads`, `~/Desktop`, `~/Music`, `~/Pictures`, `~/Videos`), capped at six, with an explicit `[]` that hides the folders section and skips scanning, six categorical meter tones and a one-pixel floor per slice. The battery card is `216 px` with the human profile name on its heading and stacked rows for unknown profiles. The timer card is one inline field plus `Start` and `Pomodoro · 25/5`, with a muted danger `Cancel` and `Start` submitting the typed value like Enter. The NixOS card caps at `280 px` with its header pinned. Selection, hover, segmented active cells and the Calendar today rail are monochrome neutral; green stays reserved for live operational status.
- **PR #99**: Pill/dot workspace style toggled via middle-click on workspaces (`settings.workspaceStyle`), `140 ms` `EaseOutCubic` `OnFrame` per-cell transitions with zero idle timers/callbacks at rest, visibility gating, and single-transaction `SaveViewState`.
- **PR #98**: GitHub 3-tab separation (`Notifications` | `PRs & Issues` | `Social`) with per-group 12-event caps and per-tab clear/dismissal budgets; redesigned NixOS card (exact `nixpkgs` date, conditional `rebuild pending`, scrollable symlink-validated generation list) and shared compact non-NixOS distro update card without relative-age duplication.
- **PR #97**: Native Timer & 25/5 Pomodoro card (middle-click clock or `obar --menu timer`) with one inline duration input (presets removed in #100), `CLOCK_BOOTTIME` suspend-aware deadlines, fixed-width clock countdown, zero idle timers when idle/paused, and persistent critical completion alarms with narrow DND bypass.
- **PR #96**: Disk Btrfs subvolume pool matching + simplified one-line `34 px` root summary (`used / total` + `<avail> free`), CPU load-line truncation fix (`0.47  0.56  0.55`), AI card 3-provider padding fit (`632 px <= 640 px`), and neutral active frosted surfaces (`MenuBoxActiveFill`) replacing green box left rails.
- **PR #95**: Synced `README.md`, `website/` (`check.py` clean), and `TODO.md` roadmap.
- **PR #94**: Configurable `settings.diskPaths` in `layout.json` for arbitrary custom directories and mount points (batched `ReadDir(256)` walk hardened with `O_DIRECTORY|O_NOFOLLOW|O_NONBLOCK|O_CLOEXEC` + `Fstat`/`Fstatat`, symlink-resolved nested ancestry).
- **PR #93**: Multi-monitor tray drawer sync fix (`PointerRouter.enter` + `Bar.SetTrayDrawer`), decoupled urgent vs structural audio workers for immediate volume OSD, and `240×54` OSD with percentage readout up to `200%` and unmuted amber amplification tone.
- **PR #92**: Universal **Last Update** (`updates`) module across NixOS, Arch/CachyOS/derivatives, Ubuntu/Debian/derivatives, Fedora (DNF4+DNF5), Void, and openSUSE with native Nerd Font logos, automatic legacy `nix` migration, detailed NixOS card, and compact non-NixOS card.
- **PR #91**: Event-driven audio output/input switch replacement toasts (`pactl subscribe`, zero polling) + Media bar default `🎧 Title` with middle-click icon-only toggle.
- **PR #90**: CPU hwmon symlink temp fix, compact per-core vertical bar strip (up to 32 columns), Memory borderless swap bar, and top 5 processes on both CPU and Memory cards.
- **PR #89**: Disk segmented `/` storage bar (reusing cached folder scan data) + `~/Games` default folder *(superseded by PR #100's 5 seeded `settings.diskPaths` defaults)*.

Previously shipped on `release/final-cleanup-polish`:
- **Visual neutral obsidian refresh**: pure neutral `#141414` graphite palette
  (`R == G == B`) with semantic `#d88484` danger, `#cca86e` warning, and `#7da680`
  active-green tokens in `internal/theme/theme.go`; crisp sharp `0 px` bar-attached
  menus with translucent frosted-glass inner panels (`rgba(255,255,255,0.04)`, `r=0`)
  so the `0.85` blur mode flows through, 6 px pill tracks (`r=3`), and rounded `r=8`
  hairline-bordered floating notification popups and OSD capsule. An optional
  `settings.borderRadius` (`0`–`16`) rounds every menu surface while leaving those
  floating overlays at their own defaults when omitted.
- **GitHub Notifications redesign**: inset frosted-glass notification cards with a
  subject-type Octicon, humanized reason, unread accent, right-aligned relative time,
  per-card `✓` mark-read, a `6 px` top spacer, unread count in the tab label, and
  hidden/disabled Mark-All-Read outside the Notifications tab.
- **Compositor-agnostic rounded blur (`ext_background_effect_v1`)**: `wl.RoundedBlurRects`
  shapes translucent (`0.85`) blur regions for `obar`, `obar-menu`, `obar-osd`, and
  `obar-notify` in logical coordinates and clears them completely when opaque (`1.0`).
- **Instant full-height workspace states**: full `28 px` flush workspace cells with
  focused (`#2e323d` / semibold `#e8eaf0`), unfocused-monitor-active (`#1c1e24` /
  `#a6acba`), urgent (`#d88484` + `2 px` bottom bar), and inactive (`#606573`) states.
- **Security, durability, and idle perf hardening**: bounded IPC lines (4 KiB) and
  concurrency (16 handlers) with write deadlines, 1 MiB settings read cap with fsync +
  parent-dir sync, bounded tray caches (128 entries), notification decode slot gating,
  unchanged system-tick repaint gating, and consolidated menu teardown.
- **Notification Center, 4-toast overflow popups, & overlay positioning**: up to 4
  simultaneous rounded toasts with a clickable `+N more` pill revealing the Notification
  Center, preserving auto-dismissal and timeout behaviour; redesigned Notification Center
  with header DND toggle, checkmark (`✓`) clear-all button, quiet per-card dismiss (`×`),
  5 visible cards with smooth scrolling (no static `+N more` footer), newest-first
  ordering, and live refresh while open; independent `settings.notifyPosition` and
  `settings.osdPosition` (`auto`, `top`, `bottom`) in `layout.json`.
- **Menu redesigns & power-user gestures**: pinned connected hero cards in Wi-Fi (band,
  IP, signal, forget/disconnect, tiered signal icons, `saved` badges) and Bluetooth
  (`paired`/`available` sections), compact Battery power popover with live charge meter
  (now `216 px` as of PR #100), three rounded-lane Layout Editor cards, click-to-today on
  the Calendar month header, right-click Clock → Notification Center, middle-click Clock
  → Timer (originally DND, moved to Notification Center + `--notify dnd` in PR #97), and
  scroll over Workspaces → step prev/next workspace.
- **Licensing & documentation**: consolidated third-party license and protocol notices
  under `LICENSES/` (keeping OBAR's own `LICENSE` at repo root), aligned `NOTICE`, added
  public `README.md`, `.github/PULL_REQUEST_TEMPLATE.md`, and refactored `AGENTS.md` with
  four focused skills under `agents/skills/`.

## 0.8.0 decisions

- **Phase 1 — Visual & Interaction Polish** (#102, #103 and #105): solid inactive-monitor workspace pills, foreground-only menu hover, compact battery card, unboxed Wi-Fi/Bluetooth active rows with bounded card-scoped Bluetooth discovery, compact Timer/Pomodoro card.
- **Phase 2 — Disabled-Module Resource Gating** (#104 and #106): selective system sampling, hidden-module snapshot skip, explicit layout/card backend demand with lifecycle start/stop and instant resume.
- **Rollback**: #111 (`01ecc2d`) reverted #107–#110; the bar remains top/bottom only, and OSD/notifications default opposite the bar with independent `settings.osdPosition` and `settings.notifyPosition` overrides.
- **0.8.0 refinements** are listed in the current state above.
- Remaining work is tracked in the Later / Post-release roadmap below.

## Implemented follow-ups

- [x] Persist every bar view choice: `settings.barPosition`, `settings.trayMode`,
  `settings.surfaceOpacity` and `settings.mediaCompact` in the existing
  `layout.json`, applied before the first frame and written once per settled
  change through the shared sequence-guarded temp+rename writer. `-position`
  still wins for the session and is not written back; `obar --bar hide|show`
  stays session-only so a hidden bar cannot greet the owner at login. Implemented
  on `feature/persist-bar-state` and merged as PR #76; module layout,
  `settings.textModules` and `settings.mediaPlayer` are preserved and covered by
  the tests.

- [x] Card and bar CLI: `obar --menu <name>` opens any card on the focused
  output (wifi, bluetooth, volume/audio, media, calendar/clock, ai,
  battery/power, layout, wallpaper; bare/list/help prints the sorted list), and
  `obar --bar show|hide|toggle` controls every output. Implemented on
  `feature/cli-menus` and merged as PR #67: one display-scoped socket, a
  main-loop dispatch, a `commandGate` for one request in flight, `bar.SetVisible`
  with buffer release and an empty input region, and a Commands section in
  `--help`. Disabled modules still open their cards; media with no player errors
  cleanly. No keybind is set: `Mod+Shift+Space` -> `obar --bar toggle` is the
  owner's follow-up bind.
- [x] Media middle-click compact label: swap `artist • title` for the 13 px
  `U+F025` headphones glyph, a 4 px ink gap and the title alone capped at 32
  runes; persisted as `settings.mediaCompact`, no timer, every output repainted
  once, left/right/wheel and the media card unchanged. Implemented on
  `feature/media-compact` and merged as PR #61; the glyph and the 32-rune
  compact cap followed on `feature/media-glyph` as PR #64. Unit tests cover the
  title/cap/fallback, icon ink and gap, ellipsis budget, paused tint, the bar
  box/no-drag gate and the persisted toggle. The compact form itself was not
  separately checked live.
- [x] Global opacity: double-click on empty bar background toggles 1.0 <-> 0.85
  for the bar, cards, picker and OSD; text stays opaque; one base alpha, no
  stacked fills; one theme atomic; persisted as `settings.surfaceOpacity`.
  Implemented on `phase-10.14-opacity` and merged as PR #58:
  `theme.SurfaceOpacity`, `bar.DoubleClick`, `Menu.Invalidate`,
  `osd.Group.Repaint`, decision 0014 and the `phase10.14-opacity-*` screenshots. The owner sets compositor blur rules
  with xray true on `^obar$`, `^obar-menu$` and `^obar-osd$`, never on the catcher
  or drag-preview; Noctalia/Omarchy use xray false (they blur windows), obar uses
  true so only the wallpaper shows. Works on niri 26.04 and Hyprland; stock
  Sway/labwc/river have no blur and KWin has no xray, so 1.0 stays the honest
  fallback there (SwayFX can blur).
- [x] Section-based card anchoring: centre-section cards centered, left and
  right cards flush to the actual monitor edge (x=0 and x=W-cardW), and the
  vertical bar attachment unchanged. The layout editor panel always opens
  centred, its drag highlight fills the full third of the panel, and the click
  only selects the output; a right-click on empty background toggles it
  open/closed per output. Implemented on `phase-10.15-card-anchors` (2026-11-30,
  PR #59): the shared 10 px band sits at the bottom of every card in both
  placements, so a top bar no longer mirrors it and the calendar stays 263 px.
  The old popup-anchor anchoring code, comments, tests and docs are removed.
- [x] Tray card anchor: the tray is the one exception to section anchoring.
  Opening a dbusmenu from an icon places the card's right edge on that icon
  (`x = clamp(iconRight - cardWidth, 0, W - cardWidth)`), extending left over
  the group; `SetPage` keeps the x for nested pages and the inline Back row,
  the surface pads on the right and both side borders stay unless x is 0/W.
  Implemented on `fix/tray-card-anchor` and merged as PR #63; the opener uses
  the per-icon `tray.Hit`, never `SectionOf`, so moving the tray
  in the editor does not move the card. Preview:
  `/tmp/opencode/tray-anchor-preview.png`.
- [x] Wallpaper commands and restore: `obar --wall next|prev|random|set <index>`
  over the existing socket (`ok <path>`), a sorted-list index that wraps,
  random excluding the current file, and `$XDG_CACHE_HOME/obar/wallpaper.json`
  holding the last applied path. The picker saves it too, and the bar
  re-applies it after the next first frame because the swaybg children die with
  the bar; a gone file, outside-root path or missing swaybg logs once and
  continues. Implemented on `feature/wall-commands` and merged as PR #65. No
  new timer, goroutine at idle, config key or dependency; `swaybg` stays
  optional. The niri binds are owner-side and
  unchanged by this branch.
- [x] Native notifications: one godbus daemon owning
  `org.freedesktop.Notifications`, implemented on `feature/notifications` and
  merged as PR #66:
  `internal/notify` owns the name with AllowReplacement+DoNotQueue and waits on
  `NameOwnerChanged` instead of queueing; losing the name clears toasts, history
  and queued signals. It models up to 20 toasts (three visible, oldest dropped)
  with one deadline timer, keeps a 10-entry in-memory history and DND, and draws
  one lazy overlay strip per output opposite the bar. Toasts are content-measured
  between 200 and 340 px, square, with no app-name line, a 13/600 title, up
  to three 12/400 body lines, a 28 px image only when sent, a critical-only 2 px
  red left accent, an action row (no close X), 10 px gaps, and a 240 ms
  EaseOutQuint slide from the right edge / 160 ms close, inside a right-flush
  strip of 16 px + the widest toast. Images decode off the bus at `40*scale`; the Notify reply no
  longer waits. CLI on the shared socket: `--notify`/`list`, `dismiss-all`,
  `restore` (10-entry history), `dnd [toggle|on|off]` (bare prints `on|off`);
  one request in flight; `--notify history`/`--menu notifications` opens the
  centred five-row two-line history card with click-to-restore, a right-edge delete box and `… N more`. Shows body/actions/icon-static only, caps text, strips
  markup, honours timeout/urgency/resident/transient/replaces (low 3 s, normal 5 s,
critical sticky, explicit 0 never, explicit positive clamped 100 ms-30 s,
restore re-times), and emits
  NotificationClosed/ActionInvoked from the main loop. No sound, inline reply,
  settings key or new dependency; `-margin` does not move it. Gate: gofmt, vet,
  build, `go test ./...`, `go test -race -count=1 ./...`, including the private
  `dbus-daemon` harness, slow-decode reply test and `notify-send`. Live on
  2026-11-30: screenshot `/tmp/opencode/notify-redesign.png`, 7-8 ms Notify
  replies for text/128x128/1280x720, and dismiss-all/restore/dnd worked; the main
  bar was restored and the name freed. Design:
  `docs/decisions/0015-notifications.md`.

- [x] GitHub notifications: read-only `gh api` module after AI usage and before bluetooth, with a 460x396 card for notifications, followers and stars; hidden without an authenticated `gh`, `-github=false` to disable, `--menu github` to open. Implemented on `feature/github-notifications`, merged as PR #74 and released in 0.6.0; the gated live client read returned 6 unread notifications, 160 followers and 3 starred repos, and the clear-all PUT was verified live against GitHub.

[x] 0. Research and stack decision (owner approved pure Go + direct Wayland)

- [x] 1. Project skeleton, full-width bar matching Waybar, workspaces
- [x] 2. Clock
- [x] 3. Battery, with power-profile popup (first popup)
- [x] 4. Volume, right-click mute
- [x] 5. Nix update
- [x] 6. CPU (red at critical), RAM, disk
- [x] Extra: screen recording dot (left of nix, click runs `~/Scripts/screenrecord`)
- [x] 7. Wi-Fi label
- [x] 7.5 Bar drag top/bottom (requested; research done)
- [x] 8. MPRIS media: centre, display-only, playing/paused colour, 55-character ellipsis, hide when none, no timer, no bar drag
- [x] 9. System tray: SNI host/watcher, icons at the right edge, click activates, right-click asks the app for its menu
- [ ] 10. Tide Island-style menus and animations, one menu at a time (explicit brief requirement; only the OSD merge in PR #57 remains)
  - [x] 10.0 Shared animation, timing and menu foundation: one duration/easing table, reusable row-list card, open/close on outside click and Escape
  - [x] 10.1 Wi-Fi menu: list networks, mark the current one, connect to known networks, toggle Wi-Fi
  - Wi-Fi PR #39 (inline toggle and simplified prompt) is abandoned and closed unmerged; `main` keeps the last-merged Wi-Fi card from 10.1 and the archived head is tag `archive/wifi-pr39`. Do not merge it.
  - 10.2 audio card is merged as PR #29.
- [x] 10.2 Audio card: default output/input levels and mute, device pickers, app playback levels (merged as PR #29)
  - [x] 10.2 follow-up: output/input side by side in two equal square boxes, a separate full-width app box below with a 10 px bar-side inset after it, and the same 10 px bar-side band on every card (PR #38)
  - [x] 10.3 Battery popup polish: the power-profile card was audited and kept as is (merged as PR #30); the phase fixed reopened-card keyboard focus and the short-menu scrollbar flash
  - [x] 10.4 Media (optional; owner picks): merged as PR #32; a 460x200 `#121212` media card with local cover art, title/artist/album, seek, transport, square bar-side attachment and screen-facing rounded corners. The 10.4b shared menu design pass was tried and reverted; menus keep the 10.4-era layout and palette (`docs/decisions/0012-menu-revert.md`)
    - [x] left-click opens the card: cover, title/artist/album, 6 px seek track and three-box transport; position reads on open and on the existing 2 s tick
    - [x] right-click runs one MPRIS `PlayPause` and opens no card
    - [x] the media hit box never starts the top/bottom bar drag
    - [x] cover art from `mpris:artUrl` through `internal/artwork` (local file/data only; remote http(s) deferred for its 4.9 MB binary cost)
    - [x] seek on click/drag/release with `SetPosition` and a relative `Seek` fallback; clamp to `mpris:length`
    - [x] one popup, Escape/outside/second-click close, close on player exit or stop, no empty card and no closed-card timer
    - [x] top-right headphones button opens a player page with every showable player, status and the current check; paused players included; Back returns to the card
    - [x] manual selection wins over automatic selection, falls back when that player leaves and returns when it reappears; no playback call on selection
    - [x] `settings.mediaPlayer` in `layout.json`, read at startup and written on a settled choice through a temp file plus rename, preserving unknown keys
  - [x] 10.5 Tray and dbusmenu: render app menus in the bar, not only the app's own popup; nested pages in one card with an inline Back row, text-only, `ContextMenu` fallback
  - CPU, memory and disk menus: not planned. The bar values are enough; there is no in-bar card for these three modules and no owner request for one.
  - [x] 10.9 Clock calendar popup (done 2026-11-27 on `phase-10.9-clock-calendar`): a plain read-only month grid, like Omarchy, with no events, no Google/CalDAV sync, no dots and no notifications. Clock left-click opens a 340×262 (263 on a bottom bar) square `#121212` card with the shared 10 px bar-side band, a lowercase month + year title, 28 px `U+F053`/`U+F054` prev/next chevrons 6 px apart, an 11 px mon–sun row and a Monday-first 6×7 44×32 grid; current-month numbers only, today on a full-cell `#333333` block, day clicks inert, prev/next repaints in place, short outputs clamp and shrink cells to a 20 px floor. Second clock click, Escape and outside click close it; one popup, clock's own no-drag hit box, left-click only, opens on the clicked output, no timer while closed and no config. Event dots stayed deferred until Noctalia's removal; Noctalia is now removed but they remain unscheduled (see 10.10). Files: `internal/menu/calendar.go`, `internal/menu/calendar_test.go`, `internal/modules/clock_test.go`, `internal/menu/menu.go`, `internal/theme/theme.go`, `internal/modules/clock.go`, `internal/bar/bar.go`, `cmd/obar/main.go`; screenshot `docs/reference/phase10.9-calendar.png`. Research: `docs/research/calendar-events.md`.
  - [x] 10.10 Closed as defaults kept (2026-11-28): no code change. The clock stays 24-hour local `HH:MM` with its minute-boundary timer and no date or timezone flag; the nix-update absolute-date card is declined because the bar already shows the relative day count and the module is actionless; calendar event dots were deferred until Noctalia's removal, which has now happened, and they remain unscheduled.
    - Calendar event dots stay unscheduled even though Noctalia is removed: via `gcalcli`. One 5 px `#8a8a8a` dot at the cell's top-right per day with an event, fetched on card open only, no token in obar and no obar notification. Not scheduled because it adds a CLI, `gcalcli`, `khal` and `vdirsyncer` are not installed, and the native notification work comes first. Research: `docs/research/calendar-events.md`.
    - [x] 10.10.1 Wi-Fi flat card and header refresh: the pinned current block, spacer and second line are gone; flat 42 px rows with the current network first (tick, lock, right-aligned `NN%`, power + trash) and the header refresh that spins on NetworkManager's real `LastScan`; the switch keeps the card open. On `feature/wifi-flat-card-refresh`
  - [x] 10.11 Workspace active-highlight polish (done, kept): explored; the owner kept the original full-height 16×28 `#333333` block with `#a0a0a0` active and `#505050` inactive labels. The fade, hairline tick, pill and travel blob were rejected; no motion ships
  - [x] 10.12 OSD overlay (brightness + volume): implemented on `phase-10.12-osd` merged as PR #57 (`131430b`) on 2026-11-30 after the owner's live check. One 240x48 (480x96 at 2x) opaque black `#000000` capsule, r6, 184x4 `#333333` track inset 28 px, `#d0d0d0` fill, muted at 0.4 alpha; no text, icon, border, thumb, shadow or animation; overlay layer, exclusive zone -1, empty input region, no keyboard focus, never in the pointer router; centred with a 16 px floor, 16 px beyond the bar's inner edge; 1300 ms shared auto-hide; brightness from a `poll(2)` watch on the internal backlight's `actual_brightness`, volume from the existing `internal/audio` events; 16 ms burst coalesce, in-place updates on two 46,080 B buffers; focused output, then last pointer-entered, then sole output; no Caps/Num Lock, no external DDC brightness and no new runtime dependency. Measured 24.58 MB / 0.28 % / 17 ticks / 1,906 ctx / 18 threads / 12,903,560 B / 186.3 ms and 34/38 ms main-loop latency (46-49 ms to frame); screenshots `phase10.12-osd.png` and `phase10.12-osd-muted.png`; audit PASS after low fixes. The PR body's 300x62/40 ms is stale.
  - [x] 10.13 Bluetooth (done): stateful glyph module before `wifi` plus one in-bar device card, implemented on `phase-10.13-bluetooth` with its PR after the gate; the flat card supersedes the original sectioned design. It ran before 10.9; 10.10-10.12 keep their place in the list
    - [x] 10.13.1 `internal/bluetooth`: BlueZ over the existing `godbus`, one `GetManagedObjects` snapshot, `InterfacesAdded`/`Removed` + `PropertiesChanged` + `NameOwnerChanged`, adapter/device/battery state, connect/disconnect/pair/forget actions with a context deadline; no polling, no new dependency
    - [x] 10.13.2 Bar glyph: `U+F00B2` off at `#505050`, `U+F00AF` on, `U+F00B1` connected, 13 px CaskaydiaCove; hidden when no adapter; own hit box in the no-drag set; no right-click or wheel; middle-click toggles the `bt <kind>` text label (Phase 14)
    - [x] 10.13.3 Card: 460 px, capped 372 px, header `bluetooth` + glyph with the refresh arc and the power switch, flat names-only 42 px rows, connected first with a tick, right-aligned battery, both forget and connect/disconnect/pair on the row, and the unnamed-device collapse
    - [x] 10.13.4 Pairing: `org.bluez.Agent1` on a separate connection, registered only while the card is open, never `RequestDefaultAgent`, code/PIN confirmation in the compact prompt/confirm, cancel on close
    - [x] 10.13.5 Tests and docs: fixture decoder/reducer, fake `org.bluez` on a private bus for pair/forget/scan/agent, read-only live check of the three glyph states and the Buds battery; `docs/research/bluetooth.md` and `docs/decisions/0013-bluetooth.md` updated
  - Reference: `docs/research/phase-10-menu-references.md` for the Tide calendar findings behind 10.9, `docs/research/bluetooth.md` and `docs/decisions/0013-bluetooth.md` for 10.13, `docs/research/phase-12-14-references.md` for the workspace-motion facts behind 10.11, and `docs/research/osd.md` plus `docs/decisions/0007-osd.md` for 10.12
- [x] 11. AI usage bar (done 2026-11-28 on `phase-11-ai-usage`, merged as PR #47; screenshot `docs/reference/phase11-ai-usage.png`): read-only module and one auto-active card, no tabs, no providers page and no settings key
  - [x] 11.1 Client/JSON: `internal/aiusage` shells out to `ai-usagebar usage --json` only, schema v1, ~30 s timeout, one call in flight, placeholders, no new Go dependency, no HTTP/OAuth and no credential read
  - [x] 11.2 Bar label and refresh: 13 px `md-robot_excited` `U+F16A3` plus the auto-active account's shortest positive-window percent after disk and before bluetooth (rolling 5 h beats monthly); the value is always `#d0d0d0` and only the glyph takes the long-horizon zone (highest-percent metric with no positive `window_secs`): warning `#7a8b6e` at >= 75% and < 92%, critical `#d08a8a` (readable on `#121212`) at >= 92%, none when every metric has a window; text mode `ai 4%` zones only the `ai` token, placeholder `ai --`; refresh at startup, on card open past 60 s, on every 150th 2 s tick (5 min), on logind resume and on the footer button, one in flight
  - [x] 11.3 Card: 460 px capped at 640 px, one `#121212` surface, no header, 10 px bar-side band, one square `#202020` 1 px `#2a2a2a` box per ready account (12 px inset, 12 px apart, 14 px above the footer, 70 + 34n px tall, text at 26-434 px), 6 px `#7a8b6e` active dot, leading provider glyph at the text edge with the name 6 px after its advance (cod-openai/cod-claude/`</>`/robot fallback from `brand`, CLI `icon` ignored), informative-only plan subtitle, 34 px metric rows (16 px line: 12/400 `#a0a0a0` label, 11/400 `#8a8a8a` bare countdown, 8 px gap, 13/600 percent at 434; 8 px gap, 6 px meter, 4 px below), footer `updated … · stale` plus a refresh glyph, `no accounts ready` / `ai-usagebar unavailable`; account 13/600, plan 11/400, label 12/400 `#a0a0a0`, percent 13/600, countdown 11/400, footer 12/400; the reset is `3h 15m`, `Mon 15:04` beyond a day or local `15:04` once passed, with nothing when absent; every metric row, including the long-window row, zones by its own percent: warning `#7a8b6e` at >= 75% and < 92%, critical card text `#d08a8a` and fill `#a85a5a` at >= 92%
  - [x] 11.4 Auto selection: the ready account with the highest shortest-window percent wins, ties keep report order; no manual selection, no tabs, no providers page, no `settings.aiProvider` and no `-ai-provider`; `vendors --json` is not called
  - [x] 11.6 Tests: golden JSON fixtures, a fake `ai-usagebar` on PATH, schema/decode/timeout/one-in-flight, window labels, percent clamping, reset formatting, plan dedupe, auto selection and ties, long-window detection and bar colour source, text-mode `ai` token tone, monthly warning/critical, no-window fallback, 34 px row/box geometry, countdown-before-percent, missing/past reset, brand decode and provider-glyph map/fallback, header icon without moving the dot or metric rows, frozen card order, footer/empty states, bar box and popup anchor; settings preserve `mediaPlayer`/`textModules` with no `aiProvider`; `go test ./...` and `go test -race ./...` pass
  - [x] 11.7 Docs: decision 0003 rewritten to the final design, research updated, DEPENDENCIES, AGENTS, TODO, PIPELINE and PROGRESS
  - [x] 11.8 Model-pool headings (2026-12-06): Antigravity's `Gemini` and `Claude & GPT OSS` pools each get one quiet 20 px heading (11/400 `#8a8a8a`) at the box text edge, in first-appearance order, with the normal window rows under it and no per-row pool prefix; a label used once per window (Codex) and single-pool/generic accounts are unchanged, the box is 70 + 34n + 20h px, the 640 px card scrolls, and the bar glyph/value/auto-active choice do not change. Tests cover the four-metric fixture, Codex's one-per-window labels, no-heading accounts, heading/box height, the cap and the bar
  - [x] 11.9 Antigravity provider mark (2026-12-06): the official flat Antigravity IDE SVG is embedded under `internal/theme`, recoloured `#d0d0d0` and rasterised once per scale through the shared `internal/svgicon` helper (moved from `internal/tray`). The Antigravity header draws it at the text edge with the name 6 px after its advance; other brands keep their runes and a failed rasterisation falls back to the robot with one log. The bar glyph/value and pool geometry are unchanged; © Google LLC, see `NOTICE`
- [x] Phase 11.5 GitHub notifications: GET reads plus explicit mark-all-read and per-thread mark-read writes, unread count in the bar, and a tabbed card for notifications, followers and stars. Noctalia is removed, so there is no badge to sit beside; obar still adds no desktop notification. Implemented on `feature/github-notifications`, merged as PR #74 and released in 0.6.0; research `docs/research/github-notifications.md`, decision 0016. The gated read-only client check passed; the review pass added the attached compact tab header, 68 px frosted notification cards and 60 px activity cards, the tenth text toggle, manual refresh, rate-limit backoff, the repaint fix and new-activity toasts. Previews: `/tmp/opencode/github-tabs-v8.png` and `/tmp/opencode/github-live-card-v8.png`
  - [x] 11.5.1 Client: `internal/github` shells out to `gh api` through `exec.CommandContext`, mirroring `internal/audio`'s one-shot command pattern; 30 s timeout for a poll, 15 s for follower/star reads, one in-flight poll at a time; no HTTP, OAuth or Go dependency, and the token is never read, passed or logged
  - [x] 11.5.2 Bar module: GitHub glyph (verify the codepoint in CaskaydiaCove 3.5.0, proposed `U+F09B`) plus the unread notification count, in the right chain after AI usage and before bluetooth; dim glyph at zero, `gh --` only before the first read, hidden when `gh` is missing or unauthenticated; left-click opens the card, no right-click or wheel, own hit box in the no-drag set, `-github` off flag
  - [x] 11.5.3 Card: 460 px, capped 396 px, shared card style, pinned 38 px attached Notifications/Activity tab strip with compact left-aligned chips and the refresh + clear-all on the same row (clear-all only on Notifications), 68 px frosted one-event notification cards (unread accent, subject glyph, repo/reason/title, right-aligned relative time; click opens the strict `https://github.com/...` URL with `xdg-open`), Activity as one icon-tagged list of three recent followers then six newest stars with a quiet follower-total footer, plus in-shell new-activity toasts after a silent baseline. Reads are GETs plus explicit `PUT notifications` mark-all-read and per-thread `PATCH notifications/threads/:id` mark-read; no DELETE or desktop notification
  - [x] 11.5.4 Refresh: every 60th 2 s tick (120 s), card open with a 60 s floor, and a manual header refresh of the current tab with its own 60 s floor and spinner; followers/stars lazily on Activity at most every 30 min; `ETag`/`Last-Modified` (a 304 does not start the manual floor) and `X-RateLimit-Reset` backoff resumed by the same tick; no new timer
  - [x] 11.5.5 Failure and conflict: keep the last snapshot, log once per distinct failure, classify `rate limit`, auth/401, 403/scope and timeout, one critical row. Noctalia used to poll the same endpoint and draw its own badge and is now removed, so obar's module is the only badge; it still adds no desktop notification and logs no titles, bodies, tokens or raw JSON
  - [x] 11.5.6 Tests: fake `gh` shell script on a PATH shim plus golden JSON, URL derivation from `subject.url`, `ETag`/`If-Modified-Since`/304 unchanged, `per_page`/pagination, relative time, error classification, hidden/placeholder states, attached compact tabs / 68 px notification cards, mark-all-read and per-thread PATCH writes, rate-limit backoff, follower partial total, opacity repaint inclusion and the card builder; no network, no credentials and no real `gh` calls. The layout editor (13) already includes the GitHub slot, so 11.5 adds no `layout.json` field
- [x] 12. Wallpaper picker: Tide-style in-bar carousel, applied with `swaybg` (owner choice), implemented on `phase-12-wallpaper-picker` on 2026-11-28 and merged as PR #53
  - [x] 12.1 Scan: resolve `$XDG_PICTURES_DIR/Wallpapers` (env var, then `xdg-user-dir PICTURES` if present, then `~/.config/user-dirs.dirs`, then `~/Pictures`); when it is missing or empty fall back to `$XDG_DATA_HOME/wallpapers`, `~/.local/share/wallpapers`, `/usr/share/wallpapers`, `/usr/share/backgrounds` and the `$XDG_DATA_DIRS` entries ending in `/backgrounds` or `/wallpapers`, keeping existing directories only and deduplicating by real path; a repeatable `-wallpaper-dir` replaces the list; then an incremental, cancellable walk; jpg/jpeg/png/webp/gif/avif/tiff/bmp; regular files only, no symlinks; reject images over 24 MP (skipped count logged); EXIF orientation is applied by ImageMagick's `-auto-orient` when the preview tool exists
  - [x] 12.2 Thumbnails and cache: one optional generation-guarded ImageMagick child at a time renders a 204×115 JPEG (limited memory/map, DCT-scaled); the bar decodes only that JPEG, scales the 159×90 sides from it, caches q80 JPEGs on disk and keeps a 12-entry memory LRU; without the tool only sources up to 8 MP decode in-process; closing destroys the picker menu/surfaces/state and calls `debug.FreeOSMemory()` once
  - [x] 12.3 Carousel and search: in-bar 960 px card (clamped to output width − 24) against the bar's inner edge with its own 12/10 px bands, a five-preview Tide layout (204×115 centre, 159×90 sides at 0.65 opacity, 187 px pitch), filenames 4 px under each preview (centre 11/600, sides 10/400), a 2 px `#d0d0d0` centre border with a 1 px inner gap, wheel/PageUp-PageDown=3 and ←/→=1 with wrap, a 200 ms frame-driven recentre snap that starts from the live offset for repeats, a uniformly random initial centre, centre-click/Enter apply that waits for the result, one static empty/error row and no scrollbar; a borderless 34 px search row 8 px above the carousel with a 14 px magnifier at x≈26, centred placeholder `search wallpapers...`, auto-typed case-insensitive filename filtering, Backspace, and Escape clearing before closing
  - [x] 12.4 Apply with `swaybg`: kill and restart one `swaybg -o <connector> -i <path> -m fill` process for every output connector obar knows; the card stays open until the apply result, closes only on success and shows one error row and one log on failure
  - [x] 12.5 Multi-output: one swaybg process per connector, owned by `wallpaper.Manager`; the picker records the connector it opened on and one picker opens per output
  - [x] 12.6 Noctalia conflict: moot as of 2026-11-30 because the owner removed Noctalia, so no `noctalia-wallpaper` layer is drawn. swaybg visibility has not been re-checked live since the removal; do not claim a visible wallpaper without that check
  - [x] 12.7 Tests: temp-directory scan and cache tests with generated images, extension and 24 MP rejection, symlink skip, cache key and playback; ImageMagick args and fake-child/cache path, 8 MP fallback, menu geometry, paging wrap, recentre snap, centre-click/Enter apply, empty/error, wheel/keys, one-preview side scaling and lazy visible-five requests; wiring middle-only-on-empty-background, dismissal/no-drag and apply serialisation; no real wallpaper applied in tests and no automatic cache eviction in v1
  - [x] 12.8 Startup cache warm: `wallpaper.Warm` walks the same resolved directories 5 s after the first frame, skips already-cached keys and sources over 24 MP, fills one entry per distinct live bar scale (the same scaled `theme.WallpaperPreview*` size the picker requests), runs one `magick`/`convert` child at a time through a ctx-aware single-child slot shared with the picker at `nice -n 10` with a 120 ms gap after any child that ran (failures included), writes the child bytes to disk without decoding them in the bar, pauses while a picker is open, logs one summary and stops (no timer after the pass); a missing directory logs once and a missing preview tool is silent because the picker already logged it
- [x] 13. Module layout editor (merged as PR #50, in 0.4.0): right-click panel; drag modules to left/center/right with drop-zone highlights; persisted per user; includes every existing module plus the GitHub slot, and preserves `settings.mediaPlayer` and `settings.textModules` (the AI and GitHub modules add no key). The panel inset fix followed as PR #52; the 2026-11-30 research changes its placement to always centred (item below)
  - [x] 13.0 Foundation: `internal/settings` layout model/load/save, `internal/bar` immutable `Layout`/`SetLayout`/indexed boxes and layout-driven sections, module media/tray helpers, and `cmd/obar` startup load/apply with a sequencer-guarded writer (2026-11-28)
  - [x] 13.1 Panel: `internal/menu/layout.go` custom card page, 460 px wide, 12 px column inset, three 140 px columns with 8 px gaps, 28 px rows, a quiet 11/400 column-label band with a 6 px breath and a 1 px horizontal divider only, the lanes kept apart by their 8 px gaps, 22 px checkbox hit box with a 12 px mark, 12/600 label and 16 px grip; labels and rows only, no title, action row, `reset`, `done` or footer; disabled rows dim to `#5e5e5e` and stay draggable (2026-11-28)
  - [x] 13.2 Interaction: checkbox press/release verification, 200 ms hold or 4 px drag threshold, lane highlight, nearest-slot 2 px marker, one-row-per-frame edge autoscroll with no idle timer, same-slot/no-drop/no-write, empty-lane drop row, and outside/Escape/right-click close (2026-11-28)
  - [x] 13.6 Recovery: deleting the top-level `modules` array or `layout.json` restores the shipped defaults; there is no reset button (2026-11-28)
  - [x] 13.3 Wiring: right-click on empty bar background opens one panel per output and closes other cards; each settled toggle/drop applies the layout to every bar and writes once through the existing sequencer, with no write on open/close/cancel/motion; a dismissing left press never arms the bar drag (2026-11-28)
  - [x] 13.4 Renderer exception: workspaces now draw in the centre and right sections too; GitHub is draggable and placeable like every other module and draws in its slot since 0.6.0
  - [x] 13.5 Tests and docs: panel geometry/columns/rows, checkbox hit and label no-op, drag threshold, marker index, cross-column renumber, disabled slot, empty lane, Escape/cancel, one callback per settle, live re-layout, right-click entry gate, unchanged bar drag, no watchdog, missing-`modules`-key defaults; screenshots and the live panel check remain for the phase gate (2026-11-28)
- [x] 14. Text toggle (done 2026-11-27 on `phase-14-text-toggle`; AI added 2026-11-28, GitHub added 2026-12-05 on PR #74): icons remain the default (PR #37); middle-click only on cpu, memory, disk, ai, github, bluetooth, wifi, volume, battery and nix returns that module to its text label, and a second middle-click returns the icon; persisted as `settings.textModules` in `layout.json`, default absent/`[]` = icons
  - [x] 14.0 Icon labels: merged as PR #37; the icon modules draw a 13 px glyph (cpu/memory/disk/ai with their value) or a state array, with the text label as the missing-glyph fallback
  - [x] 14.1 Ten hit boxes: separate per-module boxes for cpu, memory, disk, ai, bluetooth, wifi, volume, battery and nix, all inside the no-drag chain; cpu/memory/disk/ai and bluetooth/nix gained boxes they did not have. No existing click, wheel, right-click or drag behaviour changed (2026-11-27; AI added 2026-11-28)
  - [x] 14.2 Glyphs: already drawn through the CaskaydiaCove icon face at 13 px: cpu `U+F061A`, memory `U+F035B`, disk `U+F01BC`, ai `U+F16A3`; wifi `U+F092F`/`U+F091F`/`U+F0922`/`U+F0925`/`U+F0928`, restricted `U+F0929`, off `U+F092E`; volume `U+F026`/`U+F027`/`U+F028`, mute `U+F075F`; battery ten-step `U+F007A`-`U+F0082`/`U+F0079` plus charging array; Bluetooth off/on/connected; nix `U+F2DC`. Icon mode and the missing-glyph fallback are unchanged (2026-11-27; AI added 2026-11-28)
  - [x] 14.3 Trigger: middle-click on press only, inside those ten module boxes and nowhere else; workspaces, media, recording and clock gain no middle-click; the tray group gained its own normal/drawer mode toggle (2026-11-28, not a text mode); the AI card still opens on left-click. Bluetooth left still opens the card, nix left/right stay actionless, and the empty-background middle-click keeps the Phase 12 wallpaper trigger (2026-11-27; AI added 2026-11-28)
  - [x] 14.4 Persistence: `settings.textModules` in the same `layout.json` in canonical order (cpu, memory, disk, ai, github, wifi, volume, battery, bluetooth, nix); absent or `[]` = icons, unknown ids dropped, `settings.mediaPlayer` and unknown keys preserved; a package-level settings mutex prevents lost updates and writes are temp+rename off the dispatch with a sequence guard; the layout editor preserves both settings keys; no second config file (2026-11-27; AI added 2026-11-28)
  - [x] 14.5 Tests: hit boxes, ten-module isolation, glyph presence, text/icon width and gap, persistence and reload, canonical order, unknown-id dropping, `mediaPlayer` preservation and no change to left-click, right-click, wheel or bar drag; `go test ./...` and `go test -race ./...` pass. Live: all nine toggled/restored, the Bluetooth card still opened/closed, `layout.json` kept `mediaPlayer` and wrote the nine ids; the GitHub tenth is merged and test-covered; screenshot `docs/reference/phase14-text-all.png` (2026-11-27; AI added 2026-11-28, GitHub added 2026-12-05)
- [x] 15. Publish prep
  - [x] 15.0 Licensing audit: moved wlbar's license to `LICENSES/wlbar-MIT.txt` and updated adapted file headers in `internal/wl` and `internal/render`; aligned `NOTICE` with `LICENSE` (`Copyright (c) 2026 vyrx-dev`); verified protocol notices (`layer_shell.go`, `background_effect.go`), `antigravity_mark.svg` exclusion, and added the Licensing & Attribution section to `README.md`.
  - [x] 15.1 Public documentation & contributor setup: created `README.md` (modules, build/install, flags/IPC, controls, compositor blur rules, architecture, licensing), `.github/PULL_REQUEST_TEMPLATE.md`, and refactored `AGENTS.md` into a concise entrypoint with four scoped skills under `agents/skills/`.
  - [x] 15.2 Tag and publish the GitHub release: `0.7.0` tagged on `main` (`d30d60a`, PR #101) and the GitHub release published.

## Known issues

- Menu memory gate: the first card open pays a one-time retained buffer floor. The 2026-11-09 check (baseline VmRSS 23,608 kB, 22,288 kB after 10 Wi-Fi + battery open/close cycles, RssAnon +24 kB, RssShmem 2,192 → 848 kB) found no leak. Any menu change must re-measure it and must leave no timer, connection or buffer while the card is closed.
- eDP is live again (eDP-1 1920x1080, checked with the 2026-11-18 Wi-Fi card); the older icon-label and Bluetooth screenshots are HDMI-A-1 only because eDP was disabled then.
- The default bar edge is bottom. A top check is `./obar -position top`; `-margin N` still moves the bar in by N px for any other reserved strip.

## Later / Post-release roadmap

- [x] **Configurable wallpaper directory (`settings.wallpaperDir`)**: Shipped in PR #142 (`f9aae41`). Seeded in `layout.json` defaulting to `<XDG Pictures>/Wallpapers` (`~/Pictures/Wallpapers`), hot-reloaded on save, overridden by `-wallpaper-dir`, and scans **only** the configured directory (no multi-directory fallback bloat).
- [ ] **Configurable wallpaper provider & single config filename**:
  - Keep `swaybg` as the default wallpaper provider (avoiding unnecessary fallback chains), and allow users to explicitly select their preferred provider in config (e.g. `swaybg`, `awww`/`swww`, `hyprpaper`, `wpaperd`, `mpvpaper`, `wbg`).
  - Evaluate consolidating the single config file name from `layout.json` to `config.json` (strictly keeping **one** config file total, never splitting into multiple files, with clean backward-compatible migration for existing `layout.json`).
- [ ] **Umbriel workspace support**: Add native workspace integration for the Umbriel compositor (as part of or alongside the multi-compositor workspace backend).
- [ ] **Right-click text visibility toggle for icon+text modules**: Allow right-clicking modules that render both an icon and text (e.g. `cpu`, `memory`, `disk`, `ai`, `github`, `updates`) to toggle their text value visibility on/off cleanly without interfering with existing middle-click icon↔text-label toggling or modules that already bind right-click actions.
- [ ] **Multi-compositor workspace backend support**: Replace the Niri-only workspace client (`internal/niri`) with a pluggable compositor backend interface (producing normalized workspace snapshots with focused, unfocused-monitor-active, urgent, and inactive states plus a `FocusWorkspace` action) supporting:
  - Standard Wayland `ext_workspace_v1` (`ext-workspace-v1`) as the compositor-agnostic default
  - Compositor-specific IPC backends where richer metadata or activation is needed: Niri (`$NIRI_SOCKET`), Umbriel, Hyprland (`$HYPRLAND_INSTANCE_SIGNATURE`), Sway/i3 IPC (`$SWAYSOCK`), River (`zriver_status_manager_v1`), and dwl/MangoWC
  - Useful protocol-handling references: Noctalia (`noctalia/src/compositors/`, MIT) and Tide (`CompositorBackend.cpp` — architectural reference only, GPL-3.0, never copy code).
- [ ] **Native OBAR screenshot**: Built-in screenshot trigger/card workflow native to OBAR (region/window/output capture, clipboard + file save, and native toast feedback) without heavy background daemons.
- [ ] **Showcase video**: Record a concise showcase video demonstrating OBAR's bar, interactive cards, layout editor, wallpaper picker, notifications, and OSD.
- [ ] Compositors without xray: keep 1.0; a client-side wallpaper-snapshot
  backdrop is out of scope unless asked, because it is heavy and
  duplicates the compositor. xray is niri 26.04/Hyprland only; stock
  Sway/labwc/river have no blur and KWin has blur but no xray.
