# Obar pipeline

One phase per session. Start each session with:

> Read AGENTS.md, PROGRESS.md and TODO.md. Then execute Phase N from PIPELINE.md. Stop at the gate.

Start a fresh session (`/new`) per phase. The project files carry the memory, not the chat.

The `@researcher`, `@architect`, `@implementer` and `@reviewer` names in older phase prompts are roles, not project-local agents. Use the harness's `explore` and `general` subagents; if none is available, do the work or the review directly and say so.

## Current order (2026-11-30)

`main` is `4958556` (the blur-region merge): 0.4.0 is tagged on `acf9fe4` with
the layout editor (#50), then workspace click (#51), the layout inset fix (#52),
the AI provider `</>` ink gap (`cf8c54e`), the wallpaper picker (#53),
`obar --wall` (#54), the margin fix (#56), the wallpaper startup warm (#55), the
OSD (PR #57), global opacity, section-based card anchoring, the tray anchor fix
and the blur-region follow-up. The only unmerged code is the GitHub module on
`feature/github-notifications` (2026-12-05, decision 0016). The owner removed Noctalia and
did not restart it: never add it back as a dependency, fallback or live-check
prerequisite, and its notification daemon is unowned.

Order:

0. Separate unnumbered change on `feature/wall-commands` from 0.5.1 (`484edd5`),
   PR pending: `obar --wall next|prev|random|set <index>` over the existing
   socket, a remembered last path in `$XDG_CACHE_HOME/obar/wallpaper.json`, and
   restore after the next first frame (the swaybg children die with the bar).
   No new timer, persistence in `layout.json` or dependency; `swaybg` stays
   optional. The niri binds are owner-side and are not edited here.
0b. Separate unnumbered change on `feature/cli-menus` from 0.5.2 (`13e3f53`), PR
   pending: `obar --menu <name>` opens any card on the focused output (bare,
   `list` and `help` print the sorted names) and `obar --bar show|hide|toggle`
   controls every output over the existing socket. Hidden bars unmap, release
   buffers, take no input and close their cards; disabled modules still open
   their cards; media with no player errors cleanly. `--help` gains a Commands
   section. No keybind is set; the owner's `Mod+Shift+Space` ->
   `obar --bar toggle` bind is a follow-up. No new timer, config key or
   dependency.
0c. Separate unnumbered change on `feature/persist-bar-state` from `481b17b`,
   PR pending: persist the bar edge (`settings.barPosition`), tray mode
   (`settings.trayMode`), surface opacity (`settings.surfaceOpacity`) and media
   label form (`settings.mediaCompact`) in the existing `layout.json`; apply all
   four at startup and write once per settled change through the shared
   sequence-guarded temp+rename writer. An explicit `-position` wins for the
   session and is not written back. `obar --bar hide|show` stays session-only.
   Module placement, `settings.textModules` and `settings.mediaPlayer` are
   preserved. No new timer, dependency or config file.
1. Merge PR #57 (10.12 OSD) after the owner's live check. Done 2026-11-30.
2. Global opacity: implemented on `phase-10.14-opacity` (2026-11-30, decision
   0014), no merge yet. Double click on empty bar background toggles 1.0 <-> 0.85
   for the bar, cards, picker and OSD; text/icons/borders stay opaque; one base
   alpha with no stacked fills; one theme atomic; session-only; no timer.
   Owner-side compositor blur rules with `xray true`/`xray 1` on all three
   namespaces `^obar$`, `^obar-menu$` and `^obar-osd$`; never catcher or
   drag-preview. Noctalia/Omarchy use xray false; obar uses true so only the
   wallpaper shows and windows cannot bleed through. niri 26.04 and Hyprland
   work; stock Sway/labwc/river have no blur and KWin has no xray, so 1.0 stays
   the honest fallback there (SwayFX can blur).
3. Section-based card anchoring (centre centered, left and right flush to the
   actual monitor edge at x=0 and x=W-cardW, vertical attachment unchanged) plus
   an always-centred layout editor panel whose drag highlight fills the full
   panel third; remove the old popup-anchor anchoring code, comments, tests and docs.
   Implemented on `phase-10.15-card-anchors` (2026-11-30, PR #59); the
   empty-background right-click toggles the editor open/closed per output. The
   card bands are unified: the 10 px band stays at the bottom in both bar
   placements and a top bar does not mirror it (the calendar stays 263 px).
   Follow-up fix on `fix/tray-card-anchor` (2026-11-30, PR pending, no merge):
   the tray card is the one exception and settles at the clicked icon's right
   edge, not its section, with the same x across nested pages and Back.
4. 11.5 GitHub notifications: implemented on `feature/github-notifications`
   (2026-12-05, worktree `/tmp/opencode/obar-github`, PR #74, no merge).
   Read-only `gh api` reads plus one explicit mark-all-read PUT, bar module
   after AI usage and before bluetooth (tenth text toggle), a 460x372 card with
   pinned 38 px segmented Notifications/Activity control, 60 px one-event rows and toasts, manual refresh
   and rate-limit backoff, `-github=false` and `--menu github`. Gate:
   gofmt/vet/build/`go test ./...`/`go test -race -count=1 ./...` pass; the
   gated live client read succeeded. The owner's bar was running, so no second
   bar, screenshot or RSS measurement was made.
5. Native in-shell notifications: implemented on `feature/notifications`
   (2026-11-30, PR #66, decision 0015); one godbus daemon owns
   `org.freedesktop.Notifications`, waits for a free name instead of fighting,
   and draws one lazy strip per output (three visible toasts, content-measured
   width, centred history card with per-row delete and DND commands, one deadline timer, actions/icons/urgency,
   no inline reply). Live-checked 2026-11-30 with the screenshot
   `/tmp/opencode/notify-redesign.png`; no merge yet. mako stays only as an interim fallback
   (`services.mako.enable=false`, ~20-30 MB); never swaync/fnott.
6. 15 publish prep, only if the owner asks.

Keep `swaybg` for wallpapers (0 CPU, ~9 MB/output) and one repo/one binary with
flags (no `--remove`, no split repos; extract `obar-notify` only if it outgrows
the bar). Full decisions: `## Current state (2026-11-30)` in `PROGRESS.md`.

## Common gate (every phase ends with this)

1. Build. Run on the real Wayland session from a clean bottom bar; a drag test leaves the bar on the dragged edge, so restart before screenshots or measurement. Stop Waybar first if the bars overlap.
2. Run `nix develop --command go test ./...` and `nix develop --command go test -race ./...`.
3. Measure idle RSS and idle CPU over 60s. Add a row to the performance ledger in `PROGRESS.md`. `scripts/measure-idle.sh` refuses while another obar is live and starts/stops its own bar.
4. Review the diff (use a `general` subagent if one is available; otherwise review it yourself and say so). Fix every blocker and should-fix.
5. Update `PROGRESS.md` (status, decisions), `TODO.md`, and `AGENTS.md` if an architecture fact changed.
6. One commit with a plain message.
7. Reply in 8 lines or fewer: what works, the numbers, open issues. Then stop and wait for "next".

Safety: one niri session only; never start a nested compositor, a second niri, a headless backend or a second Wayland session. Do not toggle or disconnect Wi-Fi while the agent session depends on it, do not change volume or mute during unrelated tests, launch no TUI, and never run `~/Scripts/screenrecord` in an indicator test.

For anything visual, take a screenshot of the bar region (`grim -g ...`, top or bottom coordinates) and save it to `docs/reference/`. If you cannot view images yourself, say so and ask the owner to compare it with `docs/reference/waybar.png`. Do not claim a visual match you could not check.

---

## Separate change: workspace click focus

Workspace click focus is a small standalone change on `feature/workspace-click`,
not a numbered phase. A left press on an inactive workspace cell sends one niri
`FocusWorkspace` action over a short-lived `$NIRI_SOCKET` connection; the active
cell is a no-op and right/middle on a cell stay inert. It adds no timer or
dependency and was merged as PR #51, so it did not move the phase order.

## Separate change: `obar --wall` CLI

`obar --wall` asks an already-running bar to open the
Phase 12 picker instead of starting a second bar. It lives on
`feature/obar-wall-cli`, stacked on `phase-12-wallpaper-picker`, and was merged
as PR #54. `cmd/obar/ipc.go` owns a display-keyed Unix socket
(`$XDG_RUNTIME_DIR/obar-<WAYLAND_DISPLAY>.sock`, 0600), one line per request
(`wallpaper`), a reply written by the connection goroutine, and a 200 ms
startup dial that leaves a second bar legal. Closed, refused or missing
sockets are one-line CLI failures; the picker opens on niri's focused output,
then the last pointer-entered bar, then the first connector. A missing or
refused socket is a one-line failure and exits 1.

## Separate change: media compact label

A small standalone change on `feature/media-compact`, based on `main` and
independent of PR #59, not a numbered phase. Middle-click on the centred media
label toggles `artist • title` and a compact form: the 13 px `U+F025` headphones
glyph from the existing icon face, a 4 px ink gap and the title alone capped at
32 runes before the width ellipsis (the full label keeps its 55-rune cap). Both
forms keep the playing tone and
the paused 0.4 alpha; a track without a title or a missing glyph keeps the full
text label. The mode is session-only in `bar.Bar` as one atomic shared by every
output, with no `layout.json` key, timer or goroutine; one middle press repaints
each output once. Left-click, right-click, the wheel and the media card are
unchanged. `internal/mpris.FormatTitle` supplies the title-only source,
`State.Title` carries it, and `internal/modules` owns the 32-rune cap, icon ink,
gap and ellipsis budget. The glyph and cap follow up on `feature/media-glyph`
for 0.5.1. Unit tests cover the title/cap/fallback, icon ink and gap,
ellipsis budget, paused tint, the bar box/no-drag gate and the session-only
toggle; no live check was made because the owner's bar was in use. PR title:
"Toggle the media label between title and compact".

## Phase 0: Research and stack decision

Goal: a reasoned stack choice backed by numbers. No application code beyond throwaway spikes.

**Step A. Research.** Launch these four `@researcher` tasks in parallel, in one message:

1. `waybar-env`: read `~/.config/waybar/config*` and `style.css`, and `/etc/nixos/modules/home-manager/files/scripts/last-updated-nix`. Extract exact font family and size, bar height and position (top or bottom), padding and margins, colours including the critical-red for cpu, update intervals, click and scroll actions per module, how cpu, mem and disk values are calculated, and the nix script's output format. Also detect: compositor and its workspace IPC, audio stack (PipeWire, `wpctl`, `pactl`), network stack (NetworkManager or iwd), tray protocol availability, and whether `powerprofilesctl` works. Report only facts.
2. `tide-island`: in the local clone, list the interactive menus, how each opens and closes, the animation durations and easing, and the states of each. End with at most eight ideas worth recreating and a list of things to skip, with a reason each.
3. `noctalia`: in the local clone, state the language, UI and rendering approach, how it creates layer-shell surfaces and positions popups, and how it implements MPRIS, power profiles and the tray. Note which parts are custom code and roughly how large they are. Do not summarise features we did not ask for.
4. `go-feasibility`: find out whether a Go bar is practical. For each candidate, give the repo, last commit date, maintained or not, and the exact function names that prove it supports what we need (layer-shell surface, anchoring and exclusive zone, popup placement, drawing text and rounded shapes, animation frames). Candidates to check at least: gotk4 with gtk4-layer-shell, a pure Go Wayland client (go-wayland) with the wlr-layer-shell protocol and a custom renderer. For D-Bus (MPRIS, StatusNotifierItem, dbusmenu, UPower, NetworkManager) check godbus. Also state how text rendering would work in the pure Go case. State what would have to be written by hand.

**Step B. Shortlist.** Read only the four short replies. Write a shortlist of at most 15 lines: viable stacks, and anything that eliminates an option outright. Do not include Rust.

**Step C. Spikes, only if two or more stacks are still viable.** For each, one `@implementer` task, throwaway code in `spikes/<name>/`, at most 150 lines:

- full-width layer-shell bar, bar colour and height from the visual spec, three text labels
- clicking a label opens a popup anchored to it, with a 200ms ease-out grow animation
- measure with the same script for every spike: time to first frame, idle RSS, idle CPU over 60s, CPU during five open/close cycles, `ldd` library count, binary size

Add the dev shell needed to build each spike on NixOS. Delete failed spikes' build artefacts but keep their measurements.

**Step D. Decision.** `@architect` reads the research reports and the spike numbers and writes `docs/decisions/0001-stack.md`. It must compare the options on: memory and CPU, startup and idle, animation smoothness, layer-shell and popup positioning, menus and styling flexibility, system integration (audio, network, Bluetooth, battery, MPRIS, tray), dependency footprint, build complexity and cross-distro use, maintainability, and ease for outside contributors. For each option, it must give the estimated amount of custom code. If Go needs hand-written text shaping, popup placement and menu rendering, it must say so plainly and say whether that is over-engineering. Recommend one stack and the main risk.

**Gate for Phase 0:** stop after the ADR and show the owner the table and recommendation. Do not continue until the owner approves. After approval: fill the Stack and Commands sections of `AGENTS.md` (including the directory layout), fill the visual spec gaps from `waybar-env.md`, update `PROGRESS.md` and `TODO.md`, remove `spikes/` or keep it under `docs/` only if the owner wants it, commit.

---

## Phase 1: Skeleton, bar, workspaces

Scope: project setup, dev shell, one full-width layer-shell surface, workspaces. Nothing else.

- Initialise the repo with the layout decided in the ADR. Add `.gitignore`.
- Bar: anchored full width at the position Waybar uses, exclusive zone so windows do not overlap, colours, font and height from the visual spec and `waybar-env.md`.
- Left side: workspace indicators matching the screenshot. Active workspace is a `#333333` block at full bar height. Data comes from the compositor's event socket, not polling.
- Leave the middle and right empty. No placeholder modules.
- Verify: switch workspaces, create and close one, restart the bar. Compare against `docs/reference/waybar.png`.

Delegate the layer-shell setup to `@implementer` if it is large. Then the common gate.

## Phase 2: Clock

`21:27` format, right side position per the order in `AGENTS.md`. One timer aligned to the minute boundary. No per-second wakeups. Verify the clock changes exactly at the minute and does not drift after suspend and resume. Common gate.

## Phase 3: Battery and power profiles

- Label `bat 80%`, from UPower over D-Bus, updated on property change events, not polled.
- Click opens a small popup listing the power profiles from `powerprofilesctl`, the current one marked, selecting one sets it. Shell out only on open and on select.
- This is the first popup. Build it as simply as it can be: open, close on outside click or Escape, against the bar's inner edge (above a bottom bar, below a top bar). Basic opening animation only if the spike already proved it cheap. Polishing waits for Phase 10.
- Check Noctalia's power-profile popup only through a `@researcher` call with a narrow question.
- Verify with the battery on a laptop at different levels and while charging. If the machine has no battery, say that and test with a fake UPower source or mark it untested.

`@implementer` for the module, then the common gate.

## Phase 4: Volume

`vol 70%` label from the audio stack found in Phase 0, driven by events, not polling. Right-click toggles mute, using the muted display format from the owner's Waybar config. Add scroll or left-click behaviour only if the owner's Waybar config has it. Verify with external changes (keyboard volume keys, another app). Common gate.

## Phase 5: Nix update

Read the owner's `last-updated-nix` script and reproduce its output as `❄ 8d` in `#7a8b6e`. Read the underlying timestamp directly if the script only formats it. Refresh when the source changes (inotify) or at a low fixed interval, and do not run the script in a tight loop. Verify with a changed timestamp. Common gate.

## Phase 6: CPU, RAM, disk

- `cpu 11%` from `/proc/stat`, no temperature. Colour turns red at the critical threshold from the owner's Waybar config. If there is no such value, ask the owner for the threshold and the exact red.
- `mem 5.6gb`, using the same calculation as Waybar (from `waybar-env.md`).
- `disk 55%`, for the same mount Waybar reports.
- One timer shared by these three, at the interval in Waybar's config.
- Verify cpu goes red with `stress-ng` or a busy loop, then returns to normal. Check that these modules do not raise idle CPU noticeably.

Common gate.

## Phase 7: Wi-Fi label

`wifi <ssid>` from the network stack found in Phase 0, event-driven. Define what shows when disconnected or when Wi-Fi is off, matching the Waybar config. Label only. The menu comes in Phase 10. Verify the connected label live. Do not connect, disconnect or toggle Wi-Fi while the agent session depends on the connection; unit-test the disconnected label or ask the owner to test it. Common gate.

Completed extras: the screen-recording dot and the Phase 7.5 top/bottom bar drag are recorded in `PROGRESS.md`; no separate pipeline phase remains for them.

## Phase 8: MPRIS media

Centred in the bar, `artist • title`. Discover players on D-Bus (`org.mpris.MediaPlayer2.*`; decide direct discovery vs Waybar's `playerctld` proxy and record the choice). Show the playing player, otherwise the most recently active; hide when there is none or playback is stopped. Display only: no click, no animation and no timer (MPRIS properties and `NameOwnerChanged` are the events). Cap the text at 55 characters and ellipsise it to the free centre width so the right chain never moves. Playing text `#d0d0d0`; paused `#d0d0d0` at 0.4 opacity over `#121212` (composites to `#5e5e5e`; the reference screenshot is paused). Add the media hit box to `Bar.DragAllowed` so it never starts a bar drag. Verify with Brave and an MPD client, players starting and exiting, and the paused state. Do not toggle Wi-Fi or other session services during the test. Common gate.

## Phase 9: System tray

Implement the StatusNotifierItem host and watcher (or the minimum the stack needs). Show icons at the right edge, `4px` from the screen edge. Left click activates, right click asks the application to show its own menu. Rendering dbusmenu menus ourselves is Phase 10 material, so do not build it here. Verify with at least three real tray apps, including one that exits and restarts. Common gate.

Completed: PR #18 (merge `3e0c1e3`, code commit `ac05ce5`). `internal/tray` is the SNI host and, when the watcher name is free, the watcher too; icons draw at the right edge with 4 px padding, left click activates, and right click delegates `ContextMenu`. dbusmenu rendering landed later in Phase 10.5 (`internal/tray/dbusmenu.go`), with `ContextMenu` kept only as the fallback. Numbers and caveats are in `PROGRESS.md`. The next phase is 10.

## Phase 10: Interactive menus and animations

Do this one menu at a time. The Tide-style menus are an explicit brief
requirement and 10.0-10.13 are done; the remaining order is in "Current order
(2026-11-30)" above and in `TODO.md`. 10.9 shipped as a plain read-only month
grid, 10.10 is closed as defaults kept, 10.11 kept the original block, 10.12 is
merged as PR #57 (the OSD: brightness and volume, one 240×48 capsule, live
checked), 10.13 is merged, and 10.14 global opacity is implemented on
`phase-10.14-opacity`. The wallpaper picker (12) and layout editor (13)
are merged; GitHub notifications (11.5) now lands already placeable, and the
native notifications work follows the anchoring change.

10.0 and 10.1 are complete: the shared card palette, module-origin morph and Wi-Fi card are live.  `@researcher` re-reads `docs/research/tide-island.md` and proposes the menu list, one line each; the owner confirms or reorders. Put animation durations and easing in one place so every menu feels the same, and reuse the existing row-list card.
2. **10.1 Wi-Fi.** List networks, mark the current one, connect to known networks, toggle Wi-Fi.
10.5 tray/dbusmenu is complete and merged as PR #27 (merge `6e580f7`); 10.2 audio card is complete and merged as PR #29; 10.3 battery polish is complete and merged as PR #30; 10.4 media is merged as PR #32 (merge `e59f115`); 10.13 Bluetooth is complete on `phase-10.13-bluetooth` with its PR opened after the gate. The 10.4b shared menu design pass (PR #33) was reverted on 2026-11-12, and CPU, memory and disk menus are not planned. The icon labels are merged as PR #37; Wi-Fi PR #39 was closed unmerged, so main keeps the last-merged Wi-Fi card. 10.11 workspace active-highlight was explored and closed as kept: the owner reviewed the fade, hairline tick, pill and stretchy travel blob renders, rejected them all (the blob smeared two numerals), and kept the original full-height 16×28 `#333333` block with no motion, so no workspace code or ledger row was added. The Phase 14 text toggle is done (nine modules after AI, 2026-11-27/28), and 10.9 clock calendar shipped as a plain read-only month grid on 2026-11-27: 340×262 (263 on a bottom bar) square card, lowercase month + year, 28 px prev/next chevrons, 11 px mon–sun row, Monday-first 6×7 44×32 grid, current-month numbers only, today on a full-cell `#333333` block, inert day clicks, short-output cell shrink, left-click only, no timer and no config. It has no events, Google/CalDAV sync, dots or notifications; event dots are deferred until Noctalia is removed, and 10.10 is closed as defaults kept (24-hour local clock with no date/tz flag, no nix absolute-date card). AI usage shipped on 2026-11-28; next is **13 module layout editor**.

Completed: `internal/tray/dbusmenu.go` reads an item's `com.canonical.dbusmenu` over a short-lived, sender-scoped connection, decodes a bounded tree and patches it from `LayoutUpdated`/`ItemsPropertiesUpdated`; the shared card renders separators, toggles, a chevron and an inline `‹ Back` row, and a missing/failed/empty menu falls back to one `ContextMenu`. Docs: `docs/decisions/0008-tray-dbusmenu.md` and `docs/research/dbusmenu.md`. Numbers and caveats are in `PROGRESS.md`.
3. **10.2 Audio card.** Done: a 440 px main page with two equal square output/input device boxes side by side, the separate full-width square app box below with a 10 px bar-side inset after it, output/input device pickers, per-app playback levels and mute, one popup at a time and no timer. The same 10 px bar-side band now applies to every card; the shared rule is in AGENTS.md. See `docs/decisions/0009-volume-menu.md`.
4. **10.3 Battery/power popup polish.** Done: the power-profile card was audited live on the bottom and top edges and kept as it is (180 px, three 34 px glyph rows, current profile on `#333333`, zero gap, morph out of the module), because the owner said to keep the battery card as is after the audio redesign. The phase fixed two real gaps in the shared card instead: a reopened menu kept `KeyboardNone` and could no longer be dismissed with Escape, and every short card flashed a 2 px scrollbar while it morphed open. See `PROGRESS.md`; PR #30.
5. **10.4 Media.** Done and merged as PR #32: a 460x200 media card with local cover art (96 px), title/artist/optional album, a working 6 px seek track with `SetPosition`/relative `Seek`, and a centred three-box transport; `#121212`, 18 px screen-facing corners, square and borderless on the bar side, centred on the output and flush with the bar. Right-click runs one `PlayPause`. One popup, no drag, no closed-card timer, HTTP art deferred. A top-right headphones button opens a player page; a manual choice is stored as `settings.mediaPlayer` in `layout.json`, wins while that player is showable and falls back to automatic selection when it leaves. See `docs/decisions/0010-media-menu.md`.
   The 10.4b shared menu design pass (PR #33) was tried and reverted on 2026-11-12: the menus keep the 10.4-era layouts and palette, and the design work stays archived in `docs/decisions/0011-bar-surface-and-transparency.md` and the `archive/menu-design-10.4b` tag. Do not re-apply it without a new owner request.
6. **10.5 Tray/dbusmenu.** Done: app menus render in the bar, with nested pages and the fallback described above.
7. **10.13 Bluetooth.** Done on `phase-10.13-bluetooth`: the glyph module, the flat card, the scan ownership and the card-scoped agent are described in the Phase 10.13 section below, with the final card in `AGENTS.md` and the numbers in `PROGRESS.md`.
8. **10.9 Clock calendar.** Done on 2026-11-27 on `phase-10.9-clock-calendar`: an in-bar card opened from the module, a plain read-only month grid at 340×262 (263 on a bottom bar), lowercase month + year title, 28 px prev/next chevrons (`U+F053`/`U+F054`, 16 px, 6 px gap), an 11 px mon–sun row and a Monday-first 6×7 44×32 grid. Current-month numbers only, today on a full-cell `#333333` block, other days 12 px `#d0d0d0`, day clicks inert, prev/next repaints in place, a 20 px cell floor on short outputs and a 1080 px output unchanged. Clock left-click only; a second clock click, Escape or an outside click closes it; one popup, the clock's own no-drag hit box, the clicked output, no timer while closed and no config. It keeps the shared `#121212` card, 10 px bar-side band, 1 px screen-facing border and header divider; no notes, no Material look. Like Omarchy, it has no events, no Google/CalDAV sync, no dots and no notifications. Event dots are deferred, not scheduled, until Noctalia is removed: Noctalia owns Google sync, up to three event dots and reminders on this machine, a second path would duplicate its notifications and add a CLI, and `gcalcli`, `khal` and `vdirsyncer` are not installed. The optional future design is one 5 px dot per event day, fetched on card open with `gcalcli`, no token in obar and no obar notification; see `docs/research/calendar-events.md`. Reference: `docs/research/phase-10-menu-references.md`. CPU, memory and disk menus are not planned; the bar values are enough.
9. **10.10 Remaining owner picks (closed as defaults kept on 2026-11-28).** The owner kept the clock as 24-hour local `HH:MM` with no date or timezone flag and declined the nix-update absolute-date card, because the bar already shows the relative day count and the module is actionless; calendar event dots stay deferred until Noctalia is removed. The phase still carries the completed 2026-11-18 Wi-Fi card work: the Wi-Fi card is flat after the Bluetooth card (no pinned block or second line, 42 px rows, header refresh, current-row power/trash), `WiFiSnapshot.Scanning` follows NetworkManager's `LastScan` with a 5 s fallback and no closed-card timer, and `internal/wl/surface.go` `Hide` clears `configured` on unmap so a snapshot between Show and the fresh configure cannot attach a buffer early, fixing the fatal `must ack the initial configure before attaching buffer` after repeated card cycles. Wi-Fi detail is therefore done, and the phase closed as defaults kept on 2026-11-28: the clock keeps 24-hour local `HH:MM` with no date or timezone flag, the nix-update absolute-date card is declined because the bar already shows the relative day count and the module is actionless, and calendar event dots stay deferred until Noctalia is removed.
10. **10.11 Workspace active-highlight polish (completed, kept).** Explored against `docs/decisions/0006-workspace-highlight-motion.md`. The owner reviewed the fade, the hairline tick, the 14×18 pill and the stretchy travel blob, rejected all four, and kept the original look: a full-height 16×28 `#333333` active block with an `#a0a0a0` label and `#505050` inactive labels. The blob smeared two numerals, and the static block is the better resting look. No motion ships; no workspace code or ledger row was added. PR #44 is closed unmerged. 10.10 is closed as defaults kept, so **next: the 13 module layout editor.**
11. For each menu: implement, then measure CPU while it animates against the spike baseline, then the common gate.
12. Keep the idle cost unchanged. An open menu is allowed to cost CPU, a closed one is not.

## Phase 10.13: Bluetooth

Read `docs/research/bluetooth.md` and `docs/decisions/0013-bluetooth.md` first.
This phase starts after the icon labels are merged (PR #37); it shares module
drawing and the right-chain gaps with them. The owner wanted it before 10.9
clock calendar; it does not change the order of 10.12 or the later phases.

Completed on 2026-11-18 on `phase-10.13-bluetooth`; the PR opens after the gate.
The shipped card supersedes this prompt where they differ: the owner asked for a
cleaner names-first layout after the first live card. The final card is 460 px,
capped at 372 px, with the 10 px bar-side band, a header `bluetooth` + glyph with
a 28 px refresh button and the 36x20 switch, flat one-line 42 px rows with names
only (connected first with a tick, right-aligned battery, forget on known rows),
and nameless devices collapsed behind `show N unnamed devices`. The refresh
button starts/stops discovery without closing the card and spins a 270° arc only
while BlueZ reports `Discovering`; the switch keeps the card open. The agent is
its own connection registered only while the card is open, and closing stops
obar's scan and calls `CancelPairing`. Implementation, evidence and the agent
caveats are in `docs/decisions/0013-bluetooth.md` and `PROGRESS.md`.

Facts the phase was built against (verified read-only on this machine on 2026-11-13):

- BlueZ 5.87 is running with one adapter `hci0` `50:5A:65:C8:AE:80` (`nixos-btw`):
  powered, pairable, discoverable no, discovering no. `rfkill` lists `hci0` and
  `asus-bluetooth`, both unblocked.
- The OnePlus Buds 4 (`88:92:CC:F3:C4:EA`) is paired, trusted, connected and
  exposes `org.bluez.Battery1.Percentage = 30`; PipeWire already made it the
  default A2DP sink. An unpaired Xbox gamepad is also in the object tree, so
  "paired" must mean `Paired || Bonded`, not presence.
- Noctalia runs as BlueZ's default agent (`RegisterAgent` +
  `RequestDefaultAgent`, `bluetooth_agent.cpp:228-232`). Do not call
  `RequestDefaultAgent`, do not unregister its agent, and do not take pairing
  from it.
- `org.freedesktop.DBus.ObjectManager` is at `/`; `/org/bluez/hci0` has
  `Adapter1`; devices have `Device1`, optional `Battery1` and `MediaControl1`.
  `AgentManager1` is at `/org/bluez`.
- `Discovering` is adapter-global: track whether obar started the scan and never
  stop a scan it does not own.

Build:

1. `internal/bluetooth`: a godbus client with one system-bus connection, one
   `GetManagedObjects` at start, `InterfacesAdded`/`InterfacesRemoved`,
   `PropertiesChanged` scoped to `/org/bluez` and `NameOwnerChanged` for
   `org.bluez`. Coalesced updates, no timer. Adapter state (present, powered,
   discovering, discoverable, pairable, name, address) and devices (path,
   address, alias/name, icon, class, paired, bonded, trusted, connected, rssi,
   battery, local operation). Actions with context deadlines: 30 s pair/connect,
   10 s disconnect/remove, 5 s property writes; one operation per device; one log
   line per distinct failure.
2. Bar glyph in `internal/modules/bluetooth.go`: `U+F00B2` off `#505050`,
   `U+F00AF` on `#d0d0d0`, `U+F00B1` connected `#d0d0d0`, 13 px CaskaydiaCove;
   hidden when no adapter; own hit box in the no-drag set. Place it immediately
   before `wifi`.
3. Card in `cmd/obar/bluetooth.go` on the shared menu: 460 px, capped 372 px,
   header `bluetooth` + `U+F00AF` with the Wi-Fi-style switch, a scan row
   (`scan for devices` / `scanning for devices…`), sections `connected` /
   `paired` / `available`, 42 px rows with the kind glyph, battery and state, a
   trailing tick on connected rows, and `U+F1F8` forget with
   `forget this device?`. Row click disconnects, connects or pairs. No pinned
   block: a connected device is already the first row. (Superseded by the
   names-first card in the Completed note above.)
4. Pairing agent: export `org.bluez.Agent1` at `/org/obar/BluetoothAgent`
   (capability `KeyboardDisplay`), `RegisterAgent` on card open,
   `UnregisterAgent` on close, never `RequestDefaultAgent`. Map
   `RequestConfirmation`/`RequestAuthorization` to `pair with <name>?` with the
   code, PIN/passkey to the unmasked numeric prompt, `DisplayPinCode`/
   `DisplayPasskey` to a code line, `AuthorizeService` to
   `allow <service>?` with a small audio/HID name map, and `Release`/`Cancel` to
   clearing the request. Reject any pending request with
   `org.bluez.Error.Canceled` on close, call `CancelPairing`, and stop discovery
   only when obar owns it.
5. Failures and scope: no BlueZ or no adapter hides the module and logs once; a
   failed action shows one critical row and logs once; a device with no
   `Battery1` omits the percentage. No OBEX, tethering, codec/profile UI,
   rename, auto-connect pass, notifications, discoverable toggle, UPower battery
   fallback, audio-sink switch or rfkill persistence; no `layout.json` field.
6. Tests: fixture maps for the decoder and section/action mapping; a fake
   `org.bluez` on a private `dbus-daemon` for pair, forget, scan ownership and
   the agent request/reply paths; glyph-state and card-mapping tests. Live check
   read-only: the three icon states from the real adapter and Buds, the open
   card, the connected row and `30%`. Do not pair, forget, scan or toggle the
   radio on the owner's adapter without explicit consent.
7. Docs after the gate: update `AGENTS.md` (glyph states, card, layout slot,
   agent rule), `PROGRESS.md` (status, decision log, ledger row, known issues),
   `DEPENDENCIES.md` (BlueZ optional) and the research/decision files.

Guardrails: one popup at a time through `closeMenus`; every output draws the same
glyph; the card opens on the clicked output; the agent exists only while the
card is open; no new dependency and no `bluetoothctl`; never claim a pairing or
a scan that was not observed live. Common gate.

## Phase 10.14: Global surface opacity

Implemented on `phase-10.14-opacity` on 2026-11-30, based on `main` `939c02b`.
The design record is `docs/decisions/0014-global-surface-opacity.md`; it
supersedes 0011's opacity idea only, not the palette.

What shipped:

- One session-only `theme.SurfaceOpacity` atomic (255 = 1.0 default, 217 = 0.85)
  and `theme.WithSurfaceOpacity`. No `layout.json` key, flag or setting. Every
  surface reads it at paint time, so a card/OSD/picker opened after a toggle
  inherits it.
- Trigger: a double left click on empty bar background only (the drag-armed
  region). `bar.DoubleClick` records the first plain release and toggles on the
  second within 350 ms and 6 px Manhattan, with no timer. Module, workspace,
  tray, media and clock presses, right-click, middle-click, a press that became
  a drag, an edge change, a bar teardown and Escape cancel the record.
- Paint: only the base fill takes the alpha: the bar plate, the menu/card base
  shared by the wallpaper picker, and the OSD capsule. Text, icons, the 1 px
  border, dividers, hover/selected bands and content panels stay opaque; the
  drag ghost, catcher and transparent OSD surround never fade. The menu border
  is drawn as separate opaque edge strips, so a translucent base never stacks
  with an overpainted border. Base-only was chosen over a whole background pass
  because the brief keeps content opaque.
- Repaint on toggle: every bar (`Invalidate`), every created card
  (`Menu.Invalidate`) and a visible OSD (`Group.Repaint`). A hidden OSD stays
  hidden and keeps no buffer, commit or frame callback.
- Tests: double-click state machine (toggle, slow, far, other bar, cancel),
  click predicate rejects, atomic default/helper, bar/menu/OSD base alpha at
  1.0/0.85, opaque border/selected band/bar-side edge, card and picker opened
  after the toggle, `Group.Repaint` skipping hidden surfaces, and `layout.json`
  unchanged. `go test ./...` and `go test -race -count=1 ./...` pass.
- Live: HDMI-A-1 bottom bar, synthetic double click via `dotool`, screenshots
  `docs/reference/phase10.14-opacity-{bar,card,picker,osd}-{1.0,0.85}.png`.
  Text stayed readable; the shots were taken with no compositor rule, so they
  show the no-blur fallback and the window composites directly. Volume was
  restored to 0.70.
- Idle: 25,412 kB (24.82 MB), 0.35 % CPU, 21 ticks, 3,058 context switches, 18
  threads, a 12,915,024 B binary and a 196.148 ms first frame. No new timer,
  goroutine or idle redraw.
- Owner-side blur (documented, never edited by obar): all three namespaces use
  xray true. niri `layer-rule { match namespace="^obar$" background-effect {
  blur true; xray true } }` and the same for `^obar-menu$`/`^obar-osd$`;
  Hyprland `layerrule = blur, ^obar$`, `layerrule = xray 1, ^obar$`,
  `layerrule = ignorealpha, 0.1, ^obar$` and the same for the other two. Never
  the catcher or drag preview. Noctalia/Omarchy use xray false (they blur
  windows); obar uses true so only the wallpaper shows. Without a rule, 0.85
  composites straight over whatever is behind as the documented fallback, so
  stock Sway/labwc/river (no blur) and KWin (no xray) keep 1.0 as the honest
  choice.

## Phase 11: AI usage bar

Complete on 2026-11-28 on `phase-11-ai-usage`; the owner's review gate and the
commit/PR were still pending when this was written. The final card screenshot is
`docs/reference/phase11-ai-usage.png`. The shipped design supersedes the two-tab
prompt that preceded it and is recorded in
`docs/decisions/0003-ai-usage-bar.md`, with the updated CLI facts in
`docs/research/ai-usage-bar.md`.

What shipped:

- `internal/aiusage` shells out to `ai-usagebar usage --json` only (schema v1,
  CLI 1.53.0, 36 vendors), with about a 30 s timeout, one call in flight and no
  Go HTTP/OAuth dependency, credential read or `vendors --json` call. A missing
  CLI shows `ai --` and logs once.
- Bar: the Omarchy `md-robot_excited` glyph `U+F16A3` at 13 px plus the
  auto-active account's shortest-window percent after `disk` and before bluetooth;
  the number is always `#d0d0d0` and only the glyph takes the account's
  long-horizon zone (highest-percent metric with no positive `window_secs`),
  warning `#7a8b6e` at >= 75 % and < 92 %, critical `#d08a8a` at >= 92 %, none
  when every metric has a real window. Text fallback `ai 4%` zones only the `ai`
  token; `ai --` before the first read or without the CLI. Left-click only and
  its own hit box in the no-drag set; middle-click toggles `ai 4%` / `ai --`.
- Auto-active: the ready account with the highest shortest positive-window
  percent (rolling 5 h even when monthly is higher), ties keeping report order. No manual selection, no tabs, no providers page, no
  `settings.aiProvider` and no `-ai-provider`.
- Card: 460 px, capped at 640 px, one `#121212` surface, no header, the 10 px
  bar-side band, one square `#202020` 1 px `#2a2a2a` box per ready account
  (12 px inset, 12 px apart, 14 px above the footer; 70 + 34n px tall, 104/138/172
  px, text at 26/434 px, 13 px inside the box border; 16 top/14 bottom padding), a single
  6 px `#7a8b6e` active dot, an informative-only plan subtitle, 34 px metric rows
  (16 px line: 12/400 label, 11/400 `#8a8a8a` bare countdown text, 8 px gap, 13/600 percent at 434; 8 px gap, 6 px meter, 4 px below),
  where a reset is `3h 15m`, `Mon 15:04` beyond a day or local `15:04` once
  passed. The `updated … · stale` footer at 12/400 `#a0a0a0`, middle-ellipsised (stale only
  when true), with a
  14 px refresh glyph in a 28 px hit box that becomes
  the shared 270° arc while a read is in flight, and `no accounts ready` /
  `ai-usagebar unavailable` empty states. Type: account 13/600, plan 11/400,
  label 12/400 `#a0a0a0`, percent 13/600, countdown 11/400, footer 12/400; every
  metric row, including the Monthly/long-window row, zones by its own percent:
  warning `#7a8b6e` at >= 75 % and < 92 % (percent and meter fill); critical
  card text `#d08a8a` and fill `#a85a5a` at >= 92 %, while the bar glyph keeps
  the readable `#d08a8a` rather than `#6b3a3a`.
- Live geometry: `docs/reference/phase11-ai-usage.png` is 460x387, at x=1259
  y=28 with the top bar; the label read 4 % (rolling 5 h) when it was taken.
- Refresh: startup, card open past the 60 s floor, the existing 150th 2 s tick
  (5 min), logind resume and the footer button, with one read in flight and no
  new timer or watch. The CLI cache TTL is 60 s and the vendor poll floor 300 s,
  so faster polling is not used. No graph is drawn: schema v1 carries metrics
  only. An account that reuses two or more model-pool labels across its
  windows (Antigravity's `Gemini` and `Claude & GPT OSS`) gets one quiet 20 px
  heading per pool at the box text edge (11/400 `#8a8a8a`, first-appearance
  order) and normal window rows under it, with no per-row pool prefix; the box
  is 70 + 34n + 20h px and the 640 px card scrolls. A label used once per
  window (Codex) or a single-pool/generic account keeps its current rows, and
  the bar glyph/value are untouched.
- An account header can carry a raster provider mark: Antigravity uses its
  official flat IDE SVG, embedded under `internal/theme`, recoloured `#d0d0d0`
  and rasterised once per output scale (13 px) by the shared `internal/svgicon`
  helper moved out of `internal/tray`. The name starts 6 px after the image;
  other brands keep their runes and a failed rasterisation falls back to the
  robot with one log. The bar and the pool headings are unchanged; the mark is
  © Google LLC and not covered by Obar's MIT licence (`NOTICE`).
- Tests pass with `go test ./...` and `go test -race ./...`. The final card
  screenshot is `docs/reference/phase11-ai-usage.png`; the latest idle sample
  measured 22,112 → 22,664 kB (22.13 MB) / 0.32 % / 19 ticks / 1,884 switches /
  16 threads / 11,764,016 B / 146.7 ms warm first frame; the final layout-only
  footer change adds no timer or CLI read.

Guardrails held: no `detect`, `auth`, `login` or `[ui] primary` mutation, no
credential files, no faster poll, no CLI call on the dispatch path, and no
provider number claimed beyond a live report.

## Phase 11.5: GitHub notifications

Add an optional GitHub module (read-only reads plus explicit mark-all-read) after the AI usage bar in the right
chain. The owner asked for it beside Noctalia's badge, but Noctalia was removed
on 2026-11-30, so obar's module is the only badge. The live facts below are
checked (`gh` calls, endpoints, rate limit; the Noctalia plugin facts are
historical); the research file `docs/research/github-notifications.md` is still
to be written in Phase 11.5, and no code exists yet.

Facts to build against:

- Noctalia has `hy4ri/github-notifications` 0.3.1 installed, enabled and placed in
  its bar end. It polls `gh api "notifications?all=false&per_page=50"` every 120 s,
  marks read/hidden on click, opens links with `xdg-open` and keeps a local JSON
  cache. It does not fetch followers or stars, and it uses `gh`'s own auth
  (`~/.config/gh/hosts.yml`); the plugin makes no HTTP call and stores no token.
- `gh` 2.105.0 is installed and authenticated as `vyrx-dev` (repo, gist,
  read:org, admin:public_key). The notifications endpoint works with 5 unread;
  156 followers, 37 following and 24 public repos (51 with owner affiliation);
  starred repos include omarchy-aamis-theme 86, dotfiles 45 and nvim-config 9;
  recent followers and dotfiles stargazers are readable. Rate limit is 5000/h.
- Needed endpoints: `notifications` (`id`, `unread`, `reason`, `updated_at`,
  `subject.title/type/url`, `repository.full_name/html_url`), `user`,
  `user/followers?per_page=100`, `user/repos?per_page=100&affiliation=owner`,
  and `repos/{o}/{r}/stargazers?per_page=30` with
  `Accept: application/vnd.github.star+json`. `gh api` supports `--cache`,
  `--paginate`, `--jq` and `-H`; a conditional GET with `If-None-Match` returns
  exit 1 with `HTTP 304` (free quota) unless `-i` is passed.

Build:

1. `internal/github`: shell out to `gh api` with `exec.CommandContext`, mirroring
   `internal/audio`'s one-shot command pattern. 30 s timeout for a poll, 15 s for
   follower/star reads, one in-flight poll at a time. No HTTP client, OAuth, Go
   dependency or token handling; never read, pass or log the token.
2. Bar module in `internal/modules/github.go`: GitHub glyph at 13 px (verify the
   codepoint in CaskaydiaCove 3.5.0; proposed `U+F09B`) plus the unread count,
   in the right chain after AI usage and before bluetooth. Dim glyph at zero,
   `gh --` only before the first read, hidden when `gh` is missing or
   unauthenticated. Left-click opens the card; no right-click or wheel; own hit
   box in `Bar.DragAllowed`'s no-drag set; `-github` off flag (default on when
   `gh` is authenticated).
3. Card in `cmd/obar/github.go` on the shared menu: 460 px, capped 372 px, the
   10 px bar-side band. Sections `notifications` (repo, reason, title, relative
   time; click opens the strict `https://github.com/...` URL with `xdg-open`, no
   mutation), `followers` (recent logins plus the total) and `stars` (per-repo
   total and recent stargazer logins). Read-only reads plus one explicit mark-all-read PUT; no per-thread mark-read, PATCH,
   DELETE or notifications from obar.
4. Refresh: reuse the shared 2 s tick every 60th tick (120 s) for notifications
   only while the module exists, plus one read on card open with a 60 s floor.
   Followers and stars load lazily on card open and at most every 30 min.
   `ETag`/`Last-Modified` on notifications. No new timer; the only closed-card
   work is the 120 s notifications poll.
5. Failure: keep the last snapshot, log once per distinct failure, classify
   `rate limit`, auth/401, 403/scope and timeout, and show one critical row.
   Never log titles, bodies, tokens or raw JSON.
6. Conflict: Noctalia used to poll the same endpoint every 120 s and draw its
   own badge, and the owner removed it on 2026-11-30, so obar's module is the
   only badge. It still adds no desktop notification, and the `-github` flag
   turns the module off. The layout editor (13) already includes the GitHub slot,
   so 11.5 adds no `layout.json` field.
7. Tests: a fake `gh` shell script on a PATH shim with golden JSON, URL
   derivation from `subject.url`, `ETag`/304 unchanged, `per_page`/pagination,
   relative time, error classification, hidden/placeholder states and the card
   builder. No network, no credentials and no real `gh` calls.

Guardrails: read-only GETs plus one explicit mark-all-read PUT, one command at a time, no new timer and no
faster poll than 120 s, and never claim a count, follower or stargazer that was
not read live. Common gate.

## Phase 12: Wallpaper picker

Implemented on `phase-12-wallpaper-picker` on 2026-11-28 and merged as PR #53. Follow `docs/decisions/0004-wallpaper-picker.md` and the verified
citations in `docs/research/phase-12-14-references.md`; the shipped card is the
owner-requested 960 px five-preview Tide carousel described below.

Dependencies: optional ImageMagick 7 (`magick`, `convert` fallback) renders the
204×115 previews out of process (the bar decodes only the small JPEG; without it
only sources up to 8 MP decode in-process, larger files skipped), optional
`swaybg` applies the chosen wallpaper, and `x/image/webp`, `bmp` and `tiff` are
compiled into the binary with no external tool. Both binaries are in `flake.nix`
for local builds and tests; the picker still runs without either.

Add an in-bar wallpaper picker opened by middle-click on empty bar background.
Use the Tide-style selector layout, reimplemented from the published behaviour
only: Tide is GPL-3.0, so do not copy its QML. The card sits against the bar's
inner edge, is 960 px wide (clamped to the output width minus 24 px), and shows
five visible previews in one row on a 187 px pitch: a 204×115 centre and
159×90 sides at 0.78 scale and 0.65 opacity, the filename 4 px under each card
(centre 11/600, sides 10/400), a 2 px `#d0d0d0` centre border with a 1 px inner
gap, and wheel/PageUp-PageDown=3 and ←/→=1 paging with wrap. A borderless 34 px
search row sits 8 px above the carousel: a 14 px magnifier at x≈26, a centred
placeholder `search wallpapers...`, auto-typed case-insensitive filename
filtering, Backspace editing and an Escape that clears the query before it
closes. Each open starts on a uniformly random file, held keys continue one
snap from the live offset, and the picker stays open until the apply result. No
scrollbar and no tags, favourites or sorting in v1.

Build:

1. Resolve the scan list from `$XDG_PICTURES_DIR/Wallpapers`, not a hardcoded
   home path. Resolve `XDG_PICTURES_DIR` from the environment variable, then
   `xdg-user-dir PICTURES` when that binary exists, then the
   `~/.config/user-dirs.dirs` assignment, then `~/Pictures`. If the primary
   directory is missing or empty, fall back to `$XDG_DATA_HOME/wallpapers`
   (default `~/.local/share/wallpapers`), `~/.local/share/wallpapers`,
   `/usr/share/wallpapers`, `/usr/share/backgrounds`, then the `$XDG_DATA_DIRS`
   entries ending in `/backgrounds` or `/wallpapers`; keep only existing
   directories, deduplicate by real path, do not recurse. A repeatable
   `-wallpaper-dir <path>` replaces the whole list; no second config file. On
   this machine the primary resolves to `/home/vyrx/Pictures/Wallpapers`
   (446 files, 1.9 GB) and no `xdg-user-dirs` package is required.
2. Scan incrementally and cancellably over that list (jpg, jpeg, png, webp, gif,
   avif, tiff, bmp). Skip non-regular files and symlinks, reject images over
   24 MP; EXIF orientation is applied by ImageMagick's `-auto-orient` when the preview tool is present.
3. Render previews with one optional ImageMagick child at a time (`magick`, then
   `convert`) using `-define jpeg:size=408x230` before the source,
   `-thumbnail 204x115^ -extent 204x115` and `-limit memory 128MiB -limit map
   256MiB`; decode only the small JPEG in the bar, cache it on disk and scale the
   159×90 side cards from it. Without the tool only sources up to 8 MP decode
   in-process. Cache 16:9 q80 JPEGs at `$XDG_CACHE_HOME/obar/wallpapers/`, keyed
   by path+mtime+size+WxH; keep the in-memory set to a 12-entry LRU and destroy
   the picker menu, surface buffers and state, then call `debug.FreeOSMemory()`
   once when the card closes. A bounded startup warm may fill the disk cache
   once (owner request, 2026-11-29): started 5 s after the first frame, it fills
   one entry per distinct live bar scale (the same scaled `theme.WallpaperPreview*`
   size the picker requests, so keys match on every output), skips cached sizes
   and sources over 24 MP, runs one child at a time through a ctx-aware
   single-child slot shared with the picker at `nice -n 10` with a ~120 ms gap
   after any child that ran (failures included), writes the child's bytes
   without decoding them in the bar, pauses while a picker is open and stops
   when the pass ends, so it adds no idle timer and no startup burst. It is
   silent when the preview tool is missing (the picker already logs that once),
   logs once for a missing directory, never decodes the whole directory
   in-process and never runs alongside a visible-card render.
4. Apply with `swaybg`, which is the owner's explicit choice over Noctalia or
   `swww`. swaybg has no IPC: keep one child per output and, on apply, kill and
   restart `swaybg -o <connector> -i <path> -m fill`. The picker applies to the
   every output connector obar knows; call the manager first, close the card
   only on success and keep one error row on failure. Never block the Wayland
   dispatch on the
   restart, and log one line on failure.
5. The Noctalia wallpaper conflict is moot as of 2026-11-30: the owner removed
   Noctalia, so no `noctalia-wallpaper` layer is drawn. swaybg visibility has not
   been re-checked live since the removal; verify it live before claiming a
   visible wallpaper.
6. Failure: a missing primary directory, an empty final list, a scan, decode,
   cache or swaybg error shows one error row and logs once; it never takes the
   bar down. The picker adds no timer and does no work while closed.

Tests: generated images in a temp directory, scan/extension/24 MP/symlink skip,
the XDG resolution order and fallback-only-when-primary-empty rule, the repeatable
`-wallpaper-dir` override, cache key and 12-entry LRU, one-worker generation
drops, the ImageMagick argument form and fake-child/cache path, the 8 MP
in-process fallback, and a fake `swaybg` on a PATH shim checking the per-output
arguments and restart sequence. Do not apply a real wallpaper in tests. Shipped wiring:
`internal/wallpaper` (resolve/scan/thumbnail/cache/apply),
`internal/menu/wallpaper.go` (the five-preview carousel and borderless search
page), `cmd/obar/wallpaper.go` (flag, scan, worker and apply result) and the
picker hooks in `cmd/obar/main.go`. The warm pass is `internal/wallpaper/warm.go`
with `Cache.Warm` and `PreviewTool.RenderJPEG`, started by
`startWallpaperWarm` from a one-shot 5 s `AfterFunc` armed by `onFirstFrame`
(which reads the live bars' scales on the main loop) and cancelled in
`shutdown`; its tests use a fake `magick` shim for cache skips, new writes at
scale 1 and scale 2, pause/resume, ctx cancel, the gap after a failed child,
failure/skip counts, the one-line summary, the no-decode write, two children
never overlapping and a cancelled slot wait returning promptly. The menu tests cover five-card geometry,
random start, search filter/Backspace/Escape-clears-first, repeat-from-live-
offset, the filtered empty row, apply-failure row and close-time state drop. The
remaining gate step is the live check: open the card on both bar edges, type a
query, hold an arrow, change pages, apply one wallpaper successfully and once
with swaybg missing, then confirm swaybg is actually visible now that Noctalia
is removed.

## Phase 13: Module layout editor

Merged as PR #50 in 0.4.0 (2026-11-28), with the screen-edge inset fix as
PR #52. The 2026-11-30 research changes only its placement: the panel always
opens centred and the click only selects the output. The foundation, panel and
wiring are implemented: `internal/settings` owns the layout model, `internal/bar`
draws an immutable per-section `Layout`, `internal/menu/layout.go` is the
three-column custom card page, and `cmd/obar` loads/applies the layout and writes
it through the existing sequencer. The panel is a right-click card; the
2026-11-30 research makes it always centred with the click only selecting the
output. It is 460 px wide, 12 px column inset, three 140 px columns with 8 px gaps
and 28 px rows, a quiet 11/400 column-label band with a 6 px breath and a 1 px horizontal
divider only, the lanes kept apart by their 8 px gaps, a 22 px checkbox
hit box with a 12 px mark, 12/600 labels and a 16 px grip; labels and rows only,
with no title, action row, reset, done or footer. Press/release verifies a
checkbox; a label or grip starts a drag after 200 ms or 4 px, highlights the
target lane, draws a 2 px nearest-slot marker and autoscrolls one row per frame
at the edge with no idle timer. Same-slot and cancelled drops write nothing, an
empty lane shows `drop here`, and disabled rows keep their slot. Every
settled toggle/drop applies the new order to every bar and writes once; opening,
closing, cancelling and motion never write. All 15 ids are draggable; the
workspaces renderer now draws in every section, while GitHub stays a schema-only
row until 11.5 and visibly draws nothing (reported exception). Tests cover the
panel, drag, cancel, write and right-click gate, and `go test` plus the race run
pass. The live gate measured 24,716 kB / 24.14 MB at 60 s, 0.32 % idle CPU,
19 ticks, 2,267 context switches, 16 threads, an 11,963,976 B binary and a
194.7 ms first frame; +0.8 MB RSS and +173 kB binary against the 0.3.0 ledger,
with no timer. Screenshots and the final gate review remain.

Follow `docs/decisions/0002-module-layout-editor.md`. Right-click on empty bar
background opens the checkbox and three-column layout panel; drag rows between
`left`, `center` and `right`; persist to
`${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json`. This phase now runs before
the Phase 12 wallpaper picker, 10.12 OSD and 11.5 GitHub notifications, so it
includes the existing modules plus a GitHub slot in the
panel and the default right chain and the module lands already placeable and
needs no second editor pass. It lands after the text toggle, so it must
preserve the Phase 10.4 `settings.mediaPlayer` field and the Phase 14
`settings.textModules` field from the start. The AI and GitHub modules add no
settings key. Do not change the existing press-only module actions or the bar
drag. Common gate.

## Phase 14: Text toggle (done 2026-11-27)

Completed on `phase-14-text-toggle` on 2026-11-27; AI became the ninth module on
2026-11-28. The final scope is nine modules, wider than this prompt's original
six: cpu, memory, disk, ai, bluetooth, wifi, volume, battery and nix. Icons
remain the default (the eight icon modules plus the nix `❄` glyph), and
`docs/decisions/0005-icon-text-toggle.md` carries the implementation notes that
record the widened scope.

Trigger and routing: middle-click on press only inside those nine module boxes
returns that module to its text label, and a second middle-click returns the
icon. No other module gains middle-click; workspaces, media, recording, clock
and tray are unchanged, the AI card still opens on left-click, and the empty
background keeps its Phase 12 wallpaper trigger. cpu, memory, disk, ai,
bluetooth and nix gained the separate hit boxes they did not have; all nine sit
inside the no-drag chain. Bluetooth left-click still opens its card, nix left
and right stay actionless, and left-click, right-click, wheel, the volume 5 %
step and the bar drag keep their existing behaviour. Every output shares the
text state.

Labels: `cpu 11%`, `mem 5.6gb`, `disk 55%`, `ai 4%` / `ai --` (only the `ai`
token takes the active account's long-horizon zone: warning
`#7a8b6e` at >= 75 % and < 92 %, critical `#d08a8a` at >= 92 %; the value stays
`#d0d0d0`), `wifi <ssid>` / `eth <ifname>` /
`wifi --`, `vol 85%` / `vol muted` / `vol --`, `bat 79%` / `bat --`,
`bt <kind>` (`bt buds`, `bt phones`, `bt speaker`, `bt pad`, `bt kb`,
`bt mouse`, `bt phone`, `bt pc`, plain `bt` when off, none or unknown, `bt N` for multiple
connected) and `nix 8d` / `nix ?` with the existing ok/warning/critical colours.
Bluetooth full names and battery stay card-only. Icon mode and the missing-glyph
fallback are unchanged.

Persistence: `settings.textModules` in the same `layout.json` in canonical order
(cpu, memory, disk, ai, wifi, volume, battery, bluetooth, nix); absent or `[]` =
icons, unknown ids dropped, and `settings.mediaPlayer` and unknown keys
preserved. A package-level settings mutex prevents lost updates between the media
and text writers, and writes are temp+rename off the dispatch with a sequence
guard so a rapid double-click cannot leave an older state on disk. No second
config file.

Live: all nine modules toggled and restored, the Bluetooth card still opened and
closed, and `layout.json` kept `mediaPlayer` and wrote the nine canonical ids;
screenshot `docs/reference/phase14-text-all.png`. `go test ./...` and
`go test -race ./...` pass. Idle: 23,308 → 23,744 kB (23.19 MB), 0.30 % CPU, 18
ticks, 1,446 context switches, 15 threads, an 11,674,568 B binary and a 166.9 ms
first frame (two earlier samples 23.1-23.4 MB, 0.33-0.42 %, 20-25 ticks on a busy
machine). Next: **13 module layout editor**.

## Phase 10.12: OSD overlay (implemented 2026-11-29)

Implemented on `phase-10.12-osd` on 2026-11-29; the live check, a real
brightness/volume change and the idle sample remain for the gate. The design
record is `docs/decisions/0007-osd.md`.

Brightness and volume only, no Caps/Num Lock and no external DDC. One 300×62
near-black capsule (`A=0xBA`) with a 220×4 `#333333` track inset 40 px and a
`#d0d0d0` fill of width `round(220*level/100)`, square right end, 0.4-alpha
fill at the current level when muted; no text, icon, border, divider, thumb,
shadow or animation. It sits at the bar scale (600×124 at 2x), horizontally
centred with a 16 px edge floor, 16 px beyond the bar's inner edge on either
placement. One focused output only: niri `FocusedOutput`, then the last
pointer-entered output, then the sole output; no all-outputs fallback.

`internal/brightness` scans `/sys/class/backlight`, keeps the largest positive
`max_brightness`, prefers `actual_brightness` over `brightness`, seeds and
drains the first value, then blocks in `poll(2)` with `POLLPRI` and emits changed
rounded percentages. It is started after the first frame, uses one goroutine and
one poll thread, and logs once then disables brightness on a missing or dead
device. Volume rides the existing `internal/audio` `Updates()` and `Snapshot()`,
suppressing the first valid snapshot, `ok=false` and unchanged percent/mute and
coalescing a burst over 40 ms. The capsule's overlay layer has exclusive zone 0,
an empty input region, no keyboard focus and no pointer registration. One shared
1300 ms `time.AfterFunc`, reset by every change, posts to the main select and
hides every capsule, freeing its buffer; a hidden OSD keeps no buffer, commit or
frame callback, and there is no startup OSD or idle timer. A bar edge change or
output removal recreates or drops the surfaces. No new dependency, config key or
flag.

Tests: `internal/brightness/brightness_test.go` (selection, fallback, rounding,
baseline/drain, missing and unreadable fixtures), `internal/osd/osd_test.go`
(fill width, placement/margins, draw and mute, first/same suppression, burst
coalesce, timer reset, hide/destroy, output removal, placement recreation) and
`cmd/obar/osd_test.go` (focused/pointer/sole output). `go test ./...` and
`go test -race -count=1 ./...` pass. Files: `internal/brightness/brightness.go`,
`internal/brightness/brightness_test.go`, `internal/osd/osd.go`,
`internal/osd/group.go`, `internal/osd/layer.go`, `internal/osd/osd_test.go`,
`cmd/obar/osd.go`, `cmd/obar/osd_test.go`, `cmd/obar/main.go`,
`internal/theme/theme.go`.

## Phase 15: Publish prep (only if the owner asks)

README with screenshot, install and build instructions, dependency list, a short
CONTRIBUTING, and the licensing section. The licence is settled: the repo-root
`LICENSE` is obar's own MIT (`Copyright (c) 2026 vyrx-dev`).

Licensing audit, done before the final measurement because it moves file paths:

- Move `internal/wl/LICENSE.wlbar` to `LICENSES/wlbar-MIT.txt` (wlbar, MIT,
  `(c) 2026 Daniel Vigh`, adapted in `internal/wl` and `internal/render`), and
  update the `NOTICE` index and every adapted-file header comment that names the
  old path.
- Add `LICENSES/noctalia-MIT.txt` (`(c) 2026 noctalia-dev`) with the
  `NOTICE`/README credit if any future port adapts Noctalia code; the same
  rule applies to any later port.
- Audit every adapted project, the generated
  `internal/wl/proto/layershell/layer_shell.go` protocol notice, and the
  third-party Go module licences in `go.mod`, then write the CREDITS/README
  licensing section.

Final idle and memory comparison against the owner's Waybar. Check the dev shell and build on a clean checkout.
