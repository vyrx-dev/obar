# TODO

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
- [ ] 10. Tide Island-style menus and animations, one menu at a time (explicit brief requirement)
  - [x] 10.0 Shared animation, timing and menu foundation: one duration/easing table, reusable row-list card, open/close on outside click and Escape
  - [x] 10.1 Wi-Fi menu: list networks, mark the current one, connect to known networks, toggle Wi-Fi
    - [x] 10.1 follow-up: the current connection and the list are two square `#202020` boxes an 8 px gap apart, both inset 8 px and padded 8 px with the shared 10 px bar-side band; the current box carries the Wi-Fi glyph, SSID (or `wifi off` / `not connected`) and the on/off switch at its top-right, with `IP · band · signal` and the power/forget actions on its second line; the list box owns the `saved`/`available` sections and the scanning row, rows keep lock + percentage in a fixed 48 px right column, and a top bar keeps a 10 px gap below the list box. Saved/open activation, prompt rules, forget confirmation, current no-op, one popup and no timer are unchanged (2026-11-13). Right-clicking a row, or the current connection, expands an inline strip under it in the same list: `connect`/`forget` (or `disconnect`/`forget` when current), one action on open/unsaved rows; the strip is `#181818` with red `#b37070` halves, while the same row, another press or Escape collapses it and no Back row or second page exists (2026-11-18)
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
  - [ ] 10.9 Clock calendar popup: month grid, weekday header, today block, previous/next month; no Material look, no notes
  - [ ] 10.10 Remaining owner picks: nix update detail (if wanted), Wi-Fi detail beyond 10.1, clock/timezone; nothing else until the owner names it
  - [ ] 10.11 Workspace active-highlight polish: option 3, label opacity 0.6→1.0 over 120 ms `EaseOutCubic` plus a 1 px horizontal settle on a switch only, with no layout shift and no idle animation; fallback option 1, a static 16→20 px active block if the performance ledger must not move
  - [ ] 10.12 OSD overlay (brightness + volume): Tide-like dark capsule with one thin bar, no text, icon, divider or border; lazy overlay surfaces with an empty input region and no exclusive zone; 1300 ms auto-hide; brightness from a `poll(2)` watch on the internal backlight's `actual_brightness`, volume from the existing `internal/audio` events; focused output first with an all-outputs fallback; no Caps/Num Lock, no external DDC brightness and no new runtime dependency
  - [ ] 10.13 Bluetooth: stateful glyph module before `wifi` plus one in-bar device card. Runs after 10.9 and after the `bar-icon-labels` branch merges (both touch module drawing and the right-chain gaps); 10.10-10.12 keep their place in the list
    - [ ] 10.13.1 `internal/bluetooth`: BlueZ over the existing `godbus`, one `GetManagedObjects` snapshot, `InterfacesAdded`/`Removed` + `PropertiesChanged` + `NameOwnerChanged`, adapter/device/battery state, connect/disconnect/pair/forget actions with a context deadline; no polling, no new dependency
    - [ ] 10.13.2 Bar glyph: `U+F00B2` off at `#505050`, `U+F00AF` on, `U+F00B1` connected, 13 px CaskaydiaCove; hidden when no adapter; own hit box in the no-drag set; no right-click, wheel or text form
    - [ ] 10.13.3 Card: 460 px, capped 372 px, header switch, scan row, `connected`/`paired`/`available` sections, kind glyphs, battery, RSSI where exposed, row click connect/disconnect/pair, `U+F1F8` forget with `forget this device?`
    - [ ] 10.13.4 Pairing: `org.bluez.Agent1` registered only while the card is open, never `RequestDefaultAgent`, code/PIN confirmation in the compact prompt/confirm, cancel on close
    - [ ] 10.13.5 Tests and docs: fixture decoder/reducer, fake `org.bluez` on a private bus for pair/forget/scan, read-only live check of the three glyph states and the Buds battery; `docs/research/bluetooth.md` and `docs/decisions/0013-bluetooth.md`
  - Reference: `docs/research/phase-10-menu-references.md` for the Tide calendar findings behind 10.9, `docs/research/bluetooth.md` and `docs/decisions/0013-bluetooth.md` for 10.13, `docs/research/phase-12-14-references.md` for the workspace-motion facts behind 10.11, and `docs/research/osd.md` plus `docs/decisions/0007-osd.md` for 10.12
- [ ] 11. AI usage bar: in-bar label and a click card with usage and providers tabs
  - [ ] 11.1 Client/JSON: `internal/aiusage` shells out to `ai-usagebar usage --json` and `ai-usagebar vendors --json`; ~30 s timeout, placeholders, no new Go dependency, no HTTP/OAuth
  - [ ] 11.2 Bar label and refresh: `ocg 25%` style label after disk and before wifi, fallback `ai 25%`, critical `#6b3a3a` at >= 92%, placeholder `ai --`; refresh on every 150th 2 s tick (5 min) and once on card open with a 60 s floor
  - [ ] 11.3 Two-tab card: usage rows with percent, `value`/`headline`, local reset time and countdown (countdown reuses the existing 2 s tick while the card is open); provider rows with configured/enabled/failing marks and click-to-select
  - [ ] 11.4 Provider persistence: `settings.aiProvider` in `layout.json`; in-memory and `-ai-provider` fallback when the file is absent
  - [ ] 11.5 Tests: golden JSON fixtures, a fake `ai-usagebar` script on a PATH shim, window classification, percent/remaining, RFC3339/DST resets, countdowns, stale and missing-CLI paths; no network or credentials
  - [ ] 11.6 Docs: finish the decision, research, progress, dependencies and AGENTS entries
- [ ] 12. Wallpaper picker: Tide-style in-bar carousel, applied with `swaybg` (owner choice)
  - [ ] 12.1 Scan: resolve `$XDG_PICTURES_DIR/Wallpapers` (env var, then `xdg-user-dir PICTURES` if present, then `~/.config/user-dirs.dirs`, then `~/Pictures`); when it is missing or empty fall back to `$XDG_DATA_HOME/wallpapers`, `~/.local/share/wallpapers`, `/usr/share/wallpapers`, `/usr/share/backgrounds` and the `$XDG_DATA_DIRS` entries ending in `/backgrounds` or `/wallpapers`, keeping existing directories only and deduplicating by real path; a repeatable `-wallpaper-dir` replaces the list; then an incremental, cancellable walk; jpg/jpeg/png/webp/gif/avif/tiff/bmp; regular files only, no symlinks; reject images over 50 MP; no EXIF orientation in v1
  - [ ] 12.2 Thumbnails and cache: lazy decode for the visible page only with Go stdlib plus `x/image/webp` and `x/image/bmp`, scale with `x/image/draw`, store 16:9 q80 JPEG previews under `$XDG_CACHE_HOME/obar/wallpapers/` keyed by path+mtime+size+WxH
  - [ ] 12.3 Carousel: in-bar card against the bar's inner edge, about 600×230, a 5-card horizontal Tide-style layout with 16:9 previews, filename below each card, selected border, wheel/PageUp-PageDown paging, no scrollbar and no search in v1
  - [ ] 12.4 Apply with `swaybg`: kill and restart one `swaybg -o <connector> -i <path> -m fill` process per output; apply to the output the picker was opened on, plus an "all outputs" row; one error row and one log line on failure
  - [ ] 12.5 Multi-output: one swaybg process per connector; the picker records the connector it opened on; the all-outputs row restarts every output
  - [ ] 12.6 Noctalia conflict: verify live whether Noctalia's `noctalia-wallpaper` layer hides or fights swaybg, then stop/disable that layer or document the required Noctalia setting; do not claim it works before the check
  - [ ] 12.7 Tests: temp-directory scan and cache tests with generated images, extension and 50 MP rejection, symlink skip, cache key and eviction; fake `swaybg` on a PATH shim for arguments and per-output restarts; no real wallpaper applied in tests and no automatic cache eviction in v1
- [ ] 13. Module layout editor: right-click toggle panel; drag modules to left/center/right with drop-zone highlights; persisted per user; preserves `settings.aiProvider` and `settings.iconModules`
- [ ] 14. Icon/text toggle (very last feature): middle-click only on cpu, memory, disk, wifi, volume and battery toggles those modules between their existing text and a Nerd Font glyph; middle-click again returns to text; persisted as `settings.iconModules` in `layout.json`
  - [ ] 14.1 Six hit boxes: add separate per-module boxes for cpu, memory, disk, wifi, volume and battery without changing any existing click, wheel, right-click or drag behaviour
  - [ ] 14.2 Glyphs: cpu `U+F061A`, memory `U+F035B`, disk `U+F1C0`, wifi `U+F1EB`, volume `U+F057E` / mute `U+F075F`, battery `U+F244` / charging `U+F0E7`; draw through the CaskaydiaCove Nerd Font fallback at 12 px, centre by measure and recompute the 14 px gap; verify every codepoint exists in the installed font first
  - [ ] 14.3 Trigger: middle-click on press only, inside those six module boxes only, and nowhere else; do not add middle-click to workspaces, media, recording, nix, clock, tray or AI usage
  - [ ] 14.4 Persistence: `settings.iconModules` in the same `layout.json`, default `[]` = text; the layout editor preserves both settings keys; no second config file
  - [ ] 14.5 Tests: hit boxes, six-module isolation, glyph presence, text/icon width and gap, persistence and reload, and no change to left-click, right-click, wheel or bar drag
- [ ] 15. Publish prep (only if the owner asks)

Phase 10 stays before the AI usage bar, wallpaper picker and layout editor because
the Tide-style menus are an explicit brief requirement. Inside Phase 10, 10.9
clock calendar is next, then 10.13 Bluetooth once the `bar-icon-labels` branch is
merged; 10.10-10.12 stay available in any order the owner prefers. AI usage (11)
comes before the wallpaper picker (12) and the layout editor (13) so the editor
can include the new module and preserve the provider setting. The icon/text
toggle (14) is the very last feature because it changes six module hit boxes and
the settings file; publish prep moves to Phase 15.
