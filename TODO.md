# TODO

- [x] 0. Research and stack decision (owner approved pure Go + direct Wayland)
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
- [ ] 9. System tray: SNI host/watcher, icons at the right edge, click activates, right-click asks the app for its menu
- [ ] 10. Tide Island-style menus and animations, one menu at a time (explicit brief requirement)
  - [ ] 10.0 Shared animation, timing and menu foundation: one duration/easing table, reusable row-list card, open/close on outside click and Escape
  - [ ] 10.1 Wi-Fi menu: list networks, mark the current one, connect to known networks, toggle Wi-Fi
  - [ ] 10.2 Volume menu: default-sink slider or step controls, mute, current percentage
  - [ ] 10.3 Battery popup polish: animate and restyle the existing power-profile card; charging state and profile selection stay unchanged
  - [ ] 10.4 Media (optional; owner picks): the Phase 8 label stays display-only until this lands
    - left-click opens a Tide-style media card: track/artist, progress, transport; light, no album-art dependency, reuses the menu card; position refreshes on open or on the existing 2 s tick
    - right-click toggles play/pause over MPRIS `PlayPause` (one call, not a separate pause-only path)
    - the media hit box never starts the top/bottom bar drag
  - [ ] 10.5 Tray and dbusmenu: render app menus in the bar, not only the app's own popup
  - [ ] 10.6 CPU menu: overall percentage, per-core bars, load average; reads the existing 2 s sample, no new timer
  - [ ] 10.7 Memory menu: used/total GiB, usage bar, available and cached; existing 2 s sample, no new timer
  - [ ] 10.8 Disk menu: `/` used/total and a usage bar, optional per-mount rows from the existing 30 s sample
  - [ ] 10.9 Clock calendar popup: month grid, weekday header, today block, previous/next month; no Material look, no notes
  - Reference: `docs/research/phase-10-menu-references.md` for the Tide calendar, Noctalia stats/calendar, palette and motion findings behind 10.6-10.9
  - [ ] 10.10 Remaining owner picks: nix update detail (if wanted), Wi-Fi detail beyond 10.1, clock/timezone; nothing else until the owner names it
- [ ] 11. AI usage bar: in-bar label and a click card with usage and providers tabs
  - [ ] 11.1 Client/JSON: `internal/aiusage` shells out to `ai-usagebar usage --json` and `ai-usagebar vendors --json`; ~30 s timeout, placeholders, no new Go dependency, no HTTP/OAuth
  - [ ] 11.2 Bar label and refresh: `ocg 25%` style label after disk and before wifi, fallback `ai 25%`, critical `#6b3a3a` at >= 92%, placeholder `ai --`; refresh on every 150th 2 s tick (5 min) and once on card open with a 60 s floor
  - [ ] 11.3 Two-tab card: usage rows with percent, `value`/`headline`, local reset time and countdown (countdown reuses the existing 2 s tick while the card is open); provider rows with configured/enabled/failing marks and click-to-select
  - [ ] 11.4 Provider persistence: `settings.aiProvider` in `layout.json`; in-memory and `-ai-provider` fallback when the file is absent
  - [ ] 11.5 Tests: golden JSON fixtures, a fake `ai-usagebar` script on a PATH shim, window classification, percent/remaining, RFC3339/DST resets, countdowns, stale and missing-CLI paths; no network or credentials
  - [ ] 11.6 Docs: finish the decision, research, progress, dependencies and AGENTS entries
- [ ] 12. Module layout editor (last feature): right-click toggle panel; drag modules to left/center/right with drop-zone highlights; persisted per user
- [ ] 13. Publish prep (only if the owner asks)

Phase 10 stays before the AI usage bar and the layout editor because the Tide-style
menus are an explicit brief requirement. AI usage (11) comes before the layout
editor (12) so the editor can include the new module and preserve the provider
setting; the editor remains the last feature the owner requested.
