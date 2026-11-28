# 0009 - Audio card

Status: implemented and merged as PR #29. `AGENTS.md`, `PIPELINE.md` and
`TODO.md` now describe the shipped card.

Superseded (2026-11-28): the `#181818` card below is historical; current cards
are sharp `#121212` with a 10 px bar-side band (`0011`, `0012`, `AGENTS.md`).

## Context

Phase 10.2 started as a default-sink slider. The owner then asked for output and
input device choice and per-application playback levels, and iterated on the
visual result several times: 340 px was too tight, a title-only `audio` header
was decorative, section headings duplicated the rows, permanent `#333333`
selection blocks competed with hover, and check marks/dots were rejected in
favour of order plus a small picker tick. This record is the design that is
actually implemented.

## Card

One flat card, square corners, Phase 10 palette: card `#181818`, border and
dividers `#2a2a2a`, primary `#d0d0d0`, secondary `#8a8a8a`, quiet hover text
`#f0f0f0`. No title header, no tabs, no radius, no blur, no Material.

- Width 440 px, maximum height 640 px; the app list scrolls inside the card.
  The width is re-applied on every open and restored to 440 px whenever the
  page resets, so a 370 px picker width cannot leak into a reopened main page.
- Content padding 17 px on the left and right. An 8 px gap above the first pane,
  8 px between panes and 8 px below the last pane.
- Three TUI panes, each a 1 px `#2a2a2a` border inset 8 px from the card's
  left/right edges, with 6 px vertical padding inside the border:
  1. output pane: 28 px device row + 26 px level row = 66 px;
  2. input pane: the same 66 px;
  3. apps pane: a 28 px `apps` label plus one 52 px block per app (28 px
     name/media line and 24 px level row).
- The output, input and `apps` label are pinned; only the app rows scroll. The
  apps pane's side borders travel with its rows.
- No persistent highlight on the current output or input. The current device is
  identified by its name and position; the picker can additionally show the
  tick described below.
- No title row. The speaker and microphone glyphs identify the card; a future
  title must carry a control, as the Wi-Fi header does with its switch.
- Main rows use one line: `device name · active port/bus`. Device glyphs are
  16 px in a 20 px fixed column, optically centred; app icons are constrained
  to 16×16 in the same column. Slider mute/volume icons are the same 16 px.
- Slider track is 6 px (`#333333` on `#181818`, `#2a2a2a` inside a pane) and the
  percentage is right-aligned at the 17 px content inset.
- App rows: 16 px app icon or a generic speaker glyph, app name primary,
  `media.name` secondary on the same line, a small left dot when the stream is
  unmuted, and a 24 px level row. The app name row is static: no hover
  highlight, brighten or chevron. Only its slider and mute glyph are
  interactive; a slider drag shows `#333333` only while the pointer is held.

### Device picker

- The first row is 42 px and doubles as the heading and the back action:
  `‹  output` or `‹  input`, primary text, followed by an 8 px gap and the
  boxed list. No divider, no second heading.
- The picker card is 370 px wide, so the header and rows do not leave a large
  empty right side. It keeps the same square corners and palette.
- The device list is one 1 px pane with 6 px vertical padding and 8 px insets.
  Rows are 36 px: 16 px glyph in the 20 px column, `name · detail` on one line,
  middle ellipsis for long names.
- The current device is listed first and carries one right-aligned `✓` in
  `#d0d0d0`. There is no dot, tick on the main page, left accent or persistent
  background. Hover only brightens the hovered row's text.
- Clicking a device sets it as the default and returns to the main page.

### Hover

- The audio menu uses the quiet-hover mode: the hovered interactive row's text
  brightens instead of filling the row. Primary `#d0d0d0` becomes `#f0f0f0`;
  secondary `#8a8a8a` becomes `#d0d0d0`.
- Interactive for hover: the output/input device rows, the picker device rows
  and the `‹  output`/`‹  input` header. App name rows and sliders are not
  hovered. A slider has no hover, focus ring or active fill at all; its
  track/fill only reflect the level, including when the wheel over the bar
  changes it. The hover and drag state are cleared when the bar scrolls or a
  sink update repaints the card, so a stale pointer state cannot highlight it.
- Other menus keep their existing `#242424` hover fill.

## Data and actions

- On open, and while the card is open on structural events, `internal/audio`
  runs one-shot `pactl -f json list sinks`, `list sources`, `list sink-inputs`,
  `get-default-sink` and `get-default-source` through the single audio worker.
  Each call has a 2 s timeout and only one runs at a time.
- Devices: `name` is the identity. Sinks use `properties["node.nick"]` as the
  label; sources prefer `description` so a sink and its monitor cannot both read
  `Audiocular Spark` (the source reads `Audiocular Spark Mono`). The detail is
  the active port description, with generic analog/digital entries replaced by
  the bus text (`USB`, `Bluetooth`, `Analog`). Unavailable ports are never
  shown. Monitor sources are filtered and nodes are deduplicated by name.
- Glyphs are chosen by function, not bus: outputs use speaker, headphones,
  headset or HDMI; inputs use the microphone. USB and Bluetooth remain text in
  the detail. Verified codepoints: speaker `U+F04C3`, headphones `U+F02CB`,
  headset `U+F02CE`, HDMI `U+F0841`, microphone `U+F036C`, mic muted `U+F036D`,
  volume `U+F057E`, volume mute `U+F075F`. USB `U+F0553` and Bluetooth
  `U+F00AF` are no longer used for device rows but remain documented. A missing
  glyph falls back to `spk`/`hp`/`hdmi`/`mic` text.
- Streams: `index` is the identity; a repeated index is dropped. Entries without
  `application.name` and EasyEffects/filter-chain/node-link-group streams are
  skipped. Volume is the channel average; mute comes from the stream. The list
  is replaced as a whole, so a removed stream cannot linger.
- Actions: `pactl set-default-sink NAME`, `set-default-source NAME`,
  `set-sink-input-volume INDEX N%` and `set-sink-input-mute INDEX 0|1`. The sink
  and source levels still use `wpctl set-volume`/`set-mute` on
  `@DEFAULT_AUDIO_SINK@` and `@DEFAULT_AUDIO_SOURCE@`. Slider drags queue only
  the last value per target; the worker drains the queue into one command.
- The existing `pactl subscribe` stream is reused. Source-level `pactl` events
  are ignored while the card is closed, because the bar label only needs the
  sink; while the card is open,
  `sink`, `source`, `card`, `server` and `sink-input` events trigger a
  coalesced refresh; a plain volume change only re-queries levels. Closing the
  card stops the structural work, so a closed card runs no command and owns no
  timer. The card adds no timer at all.
- App icons resolve through the tray icon search and cache (`tray.NamedIcon`)
  from `application.icon_name`, then the binary and application name. The
  search now includes Flatpak exports (`~/.local/share/flatpak/exports/share/icons`,
  `/var/lib/flatpak/exports/share/icons`) and per-app `~/.var/app/*/data/icons`.
  Spotify is the motivating alias: its stream reports `application.name =
  spotify` and binary `.spotify-wrapped`, while the installed icon is
  `spotify-client` at
  `/run/current-system/sw/share/icons/hicolor/16x16/apps/spotify-client.png`.
  A leading dot and a `-wrapped` suffix are stripped, and a small alias map
  covers Spotify/Brave/Chromium/VS Code. An unresolved name logs once and falls
  back to the generic speaker glyph. Lookups are capped at 16 px and cached.
  They run on the main loop before the card opens, not on the Wayland dispatch
  thread; the cache bounds them, but the first open may spend a few milliseconds
  decoding 16 px icons.
- One popup at a time: every open path calls the shared `closeMenus` guard
  (battery, Wi-Fi, tray, volume), and opening any card cancels a pending
  power-profile read so a late result cannot open a second card.
- The volume card always opens on the main page: the page is reset on open, on
  close, on a self-close and on bar teardown. `Open` also resets scroll, so a
  picker/back state cannot survive a reopen.

## Behaviour

- Left-click the volume module opens the card at the module-origin morph; a
  second left-click closes it. Outside click and Escape close it; one card at a
  time. Right-click mute and 5 % wheel over the bar are unchanged.
- The main output/input level rows take click and drag (0-100 %), a wheel notch
  (±5 %, up is louder) and a mute-glyph click. App level rows do the same per
  stream.
- A page swap keeps the same surface, resizes once to the new content (main 440
  px, picker 370 px, both re-anchored to the module's right edge) and fades the
  content in over 140 ms. It does not replay the opening morph.
- A failed `pactl` read shows one `audio unavailable`/`apps unavailable` row and
  logs once; a missing default still lists the devices.

## Final geometry

- Main card with two app streams: 313 px tall (5 px card padding, 8 px top gap,
  two 66 px panes, two 8 px gaps, a 144 px apps pane and an 8 px bottom gap).
- Output/input pane: 66 px each.
- Apps pane: 6 px padding + 28 px label + 52 px per app + 6 px padding.
- Picker with two devices: 147 px tall (5 + 42 px header + 8 px gap + 84 px
  boxed list + 8 px).
- Device picker row: 36 px; picker header/back row: 42 px.
- Pane border: 1 px `#2a2a2a`, 8 px inset from the card's left/right edges, 6 px
  vertical padding, 8 px between panes.

## Deferred

Per-application input/source-output rows, per-app routing, moving existing
streams to a new default, EasyEffects profiles, card profiles and the ports
picker, balance, test sound, Bluetooth pairing, over-100 % overdrive, peak
meters, a global mute-both control and per-stream routing. The active port is
text only.

## Risks

- App icons depend on the installed icon themes and on the application reporting
  a useful name; the generic speaker fallback and the one-time log cover misses.
- `media.name` is often just `Playback` (Brave) or a player-specific string; the
  app name remains the reliable identifier.
- Source labels now use the full description, which can be long; middle
  ellipsis keeps both ends readable.
- The synthetic pointer used for live checks competes with the owner's real
  pointer on this session, so some automated clicks landed on stale
  coordinates. Unit tests cover the hit zones; the screenshots were taken with
  the helper that worked at the time.
- `AGENTS.md` and `PIPELINE.md` still describe the older volume row until the
  owner approves this UI.
