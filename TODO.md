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
  - 10.2 audio card is merged as PR #29.
- [x] 10.2 Audio card: default output/input levels and mute, device pickers, app playback levels (merged as PR #29)
  - [x] 10.3 Battery popup polish: the power-profile card was audited and kept as is (merged as PR #30); the phase fixed reopened-card keyboard focus and the short-menu scrollbar flash
  - [x] 10.4 Media (optional; owner picks): done on `phase-10.4-media-menu`, PR pending review; a 460x200 `#121212` media card with local cover art, title/artist/album, seek, transport, square bar-side attachment and screen-facing rounded corners
    - [x] left-click opens the card: cover, title/artist/album, 6 px seek track and three-box transport; position reads on open and on the existing 2 s tick
    - [x] right-click runs one MPRIS `PlayPause` and opens no card
    - [x] the media hit box never starts the top/bottom bar drag
    - [x] cover art from `mpris:artUrl` through `internal/artwork` (local file/data only; remote http(s) deferred for its 4.9 MB binary cost)
    - [x] seek on click/drag/release with `SetPosition` and a relative `Seek` fallback; clamp to `mpris:length`
    - [x] one popup, Escape/outside/second-click close, close on player exit or stop, no empty card and no closed-card timer
    - [x] top-right headphones button opens a player page with every showable player, status and the current check; paused players included; Back returns to the card
    - [x] manual selection wins over automatic selection, falls back when that player leaves and returns when it reappears; no playback call on selection
    - [x] `settings.mediaPlayer` in `layout.json`, read at startup and written on a settled choice through a temp file plus rename, preserving unknown keys
  - [x] 10.4b Shared menu design-system pass (design: `docs/decisions/0011-bar-surface-and-transparency.md`, research: `docs/research/bar-colors.md`): one radius/padding/row/hover/motion token set applied to Wi-Fi, audio, battery, tray and media, screenshots of every menu, no per-menu one-offs
    - [x] Media/Tide aesthetic everywhere: the 10.4 media card is the evidence for the hierarchy, spacing rhythm, radius and motion; UI/UX only, so no button, action, row, label, value, order or functionality changed
    - [x] Bar-matched background: the bar and every menu base share one surface token (`#1A1B1E` Graphite), separated only by the 1 px `#33373C` border, with a square, attached bar-side edge and no separate `#181818` card tone
    - [x] Slide-from-bar animation: every menu opens as a full-size card translating from behind the bar (top bar: top-to-bottom) and closes in reverse; frame-synced, no scale-up, no pill growth, no idle timer; the module-anchored horizontal position stays
    - [x] Graphite surface tokens in `internal/theme`: bar/card `#1A1B1E`, elevated `#222428` for the password field and the missing-cover well, border/divider `#33373C`, primary `#D0D0D0`, secondary `#9DA0A4`, hover `#26292D`, selected `#333333`, critical `#B37070` replacing `#6B3A3A` for cpu, nix, `wifi --`, the recording dot and later modules; borders, text and icons stay opaque; no per-menu hex
    - [x] Surface alpha toggle: 0.8 or 1.0, applied to the bar and every card together and never to text or icons, in memory, starting at 1.0; double left-click on empty bar background within 300 ms and 6 px toggles it, detected on release with no timer, cancelled by a drag, a module press, an edge change or Escape; no `layout.json` field
    - [x] niri blur documented (owner-side rules for `^obar$` and `^obar-menu$`); obar never edits the owner's config and 0.8 without a rule shows the wallpaper unblurred
    - [x] Outer/inner corner hierarchy: outer card 14 px (media 18 px) with 8x8-supersampled edges; panes, fields, sliders, rows, hover fills and cover art square, with a 1 px border where a box is needed
    - [x] Equal 12 px top/bottom padding and a 10 px section gap on every card, asserted by `menu.CardHeight` tests for Wi-Fi, the password prompt, audio main and pickers, media main and players, battery and tray pages
    - [x] Icon-only `U+F060` back chevron in a transparent 36 px row on every nested page (audio pickers, media player picker, dbusmenu submenus); the focused prompt keeps `cancel`, no back
    - [x] Wi-Fi password prompt redesigned as a compact content-height sub-card (158 px, 182 px with an error line) with name, square bordered field, lock, eye, cancel/connect and inline error; no list-height panel and no dead space
    - [x] Wi-Fi saved-profile regression fixed: profiles are read with `Settings.Connection.GetSettings` and matched by SSID + key-mgmt, so a saved network activates without a prompt; secret failures reopen the prompt, other failures show `could not connect`
    - [x] Screenshots of every menu at 1.0 and 0.8 and on both edges, corner zooms, and the idle measurement against the 10.3 row
    - [x] Owner follow-ups: compact 24 px back rows, media rows 32/36 (card 188), a flat audio card (256), a 36 px rounded password well, content-sized tray menus with no arbitrary cap, a 190 ms page-size tween with no right-edge ghost, and a confirm-gated `forget this network?` action in the Wi-Fi current block (`Settings.Connection.Delete`, disconnect first when live)
  - [x] 10.5 Tray and dbusmenu: render app menus in the bar, not only the app's own popup; nested pages in one card with an inline Back row, text-only, `ContextMenu` fallback
  - [x] 10.6 CPU menu: a 460 px big card opened by the cpu module only, not a shared system card: a 44 px header with `cpu` and a 24 px percentage on one baseline, a 56 px one-minute graph, and one detail row `load 0.42/0.51/0.60` with `12 threads` and the temperature on a second line
    - [x] hero graph: 30 samples at the shared 2 s tick (one minute) kept in a fixed ring in `internal/system`, seeded from startup, drawn as a 1 px line with a fill that fades from 0.18 to 0, no grid, axis, marker, legend or scrollbar
    - [x] one detail row: the three load averages slash-separated with no spaces, the logical thread count and the package temperature as a small caption
    - [x] `48°C` from the live hwmon sensor (coretemp, then k10temp, then zenpower `temp1_input`, then the `x86_pkg_temp` thermal zone); hidden with one log line when the machine has none; the caption turns critical at 90 °C; the bar label stays temperature-free
    - [x] no per-core bars, heat strip, labelled core list or top-process row; per-core detail would be a later optional expanded page, never the main card
  - [ ] 10.7 Memory menu (separate card, not part of the CPU one): used/total GiB, usage bar, available and cached; existing 2 s sample, no new timer
  - [ ] 10.8 Disk menu (separate card): `/` used/total and a usage bar, optional per-mount rows from the existing 30 s sample
  - [ ] 10.9 Clock calendar popup: month grid, weekday header, today block, previous/next month; no Material look, no notes
  - [ ] 10.10 Remaining owner picks: nix update detail (if wanted), Wi-Fi detail beyond 10.1, clock/timezone; nothing else until the owner names it
  - [ ] 10.11 Workspace active-highlight polish: option 3, label opacity 0.6→1.0 over 120 ms `EaseOutCubic` plus a 1 px horizontal settle on a switch only, with no layout shift and no idle animation; fallback option 1, a static 16→20 px active block if the performance ledger must not move
  - [ ] 10.12 OSD overlay (brightness + volume): Tide-like dark capsule with one thin bar, no text, icon, divider or border; lazy overlay surfaces with an empty input region and no exclusive zone; 1300 ms auto-hide; brightness from a `poll(2)` watch on the internal backlight's `actual_brightness`, volume from the existing `internal/audio` events; focused output first with an all-outputs fallback; no Caps/Num Lock, no external DDC brightness and no new runtime dependency
  - Reference: `docs/research/phase-10-menu-references.md` for the Tide calendar, Noctalia stats/calendar, palette and motion findings behind 10.6-10.9, `docs/research/phase-12-14-references.md` for the workspace-motion facts behind 10.11, `docs/research/bar-colors.md` plus `docs/decisions/0011-bar-surface-and-transparency.md` for the 10.4b palette and transparency, and `docs/research/osd.md` plus `docs/decisions/0007-osd.md` for 10.12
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
the Tide-style menus are an explicit brief requirement. AI usage (11) comes before
the wallpaper picker (12) and the layout editor (13) so the editor can include the
new module and preserve the provider setting. The icon/text toggle (14) is the very
last feature because it changes six module hit boxes and the settings file; publish
prep moves to Phase 15.
