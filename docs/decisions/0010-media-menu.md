# 0010 - Media card

Status: implemented on the `phase-10.4-media-menu` branch, merged as PR #32.

Superseded (2026-11-28): `0011`/`0012` and the sharp-card pass removed the 18 px
screen-facing media corners below; current cards are sharp `#121212` with a 10 px
bar-side band (`AGENTS.md`).

## Context

Phase 8 made the centred media label display-only on purpose. The optional Phase
10.4 menu turns that label into the last missing Phase 10 module interaction:
left-click opens a card and right-click is a one-shot play/pause. The owner
asked for a Tide-like card in Obar's palette, including cover art, a working
seek slider and a transport row, while the rest of the bar keeps its flat square
menus.

## Decision

### Attachment and shape

The media card is a 460 px, 200 px card that settles horizontally centred on
the output (`(outputWidth - cardWidth) / 2`) and attaches to the bar's inner
edge with no gap. The module-origin morph still starts at the media
label and ends at the centred position, so it reads as the label growing into
a panel.

The card is the one deliberate rounded surface in Obar, at an 18 px radius.
Its background is the bar's `#121212`, not the other cards' `#181818`, so the
attached side is visually continuous with the bar. The 1 px `#2a2a2a` border is
drawn on the screen-facing edges only. The owner approved leading this colour
change here as a temporary lead; the separate 10.4b design
(`docs/decisions/0011-bar-surface-and-transparency.md`) will revisit the shared
card surface and may replace it.
Other menus keep `MenuCornerRadius = 0`. The owner approved this single
exception to the "one shell, no one-off radius" design-consistency rule.

The bar side is square and carries no divider or outer border line:

- bottom bar: top corners rounded, bottom corners square, the bottom border is
  painted over with the card background so the card merges into the bar;
- top bar: bottom corners rounded, top corners square, same border treatment.

This uses `render.Canvas.FillRoundRectCorners`, a per-corner extension of the
existing `FillRoundRect`, plus `Menu.SetBackground` for the `#121212` fill, so no
connector tab, shadow or notch is needed. Edge pixels are 4x4 supersampled against
the exact rounded-rect geometry, so the 18 px curve is smooth at 1x instead of
stepping one integer row at a time; the same function paints the 1 px border and
the inner card. Row backgrounds (hover, selected, current) go through
`FillRoundRectSegment`, which clips the row to the card's inner rounded rect, so a
first or last row can never paint square pixels into a corner. The card's cover
sits 15-16 px inside the rounded edge and is therefore fully inside the kept
area.

### Layout

Measured size is 460x200 px:

- 15 px top spacer (16 including the border), 96 px square cover top-left
  aligned, 16 px gap, text column vertically centred against the cover:
  13 px semibold title (`#d0d0d0`), 12 px artist (`#8a8a8a`), optional 11 px
  album in the same secondary colour;
- 12 px below the cover block: elapsed and total times in 10 px
  (`#8a8a8a`) at the card's text edges and a 6 px square track
  (`#2a2a2a`) filled with `#d0d0d0`; no thumb and no rounding;
- 12 px below the progress: a centred transport cluster of three 32 px boxes
  with 22 px gaps, 16 px Nerd Font glyphs, previous/next in `#8a8a8a`,
  play/pause in `#d0d0d0`; hover fills the box with `#333333` and brightens
  the glyph to `#f0f0f0`, a press dims it to `#a0a0a0` and fires on release;
- 6 px bottom spacer plus the shared 5 px menu padding, about 11 px below the
  transport boxes.

No album-art dependency, visualizer, heart, shuffle/repeat, source menu,
visualizer, blur, shadow, gradient or Material surface is added. Long title,
artist and album lines ellipsise to the text column; nothing shrinks below the
11 px album size.

Missing or undecodable art draws a 96 px `#242424` block with a centred 24 px
music glyph (`U+F001`, loaded through the Nerd Font at 24 px) in `#505050`; the
text column never moves.

### Cover art

`internal/artwork` loads one cover per URL and thumbnail size and caches it in
memory; the cache is released when the card closes or the track changes.

- `file://` and `data:` URIs decode with the Go standard library. A base64 data
  URI's encoded length is checked against the 2 MB source cap before any decode,
  and a local file is read through the same capped reader.
- `http(s)` is deferred in v1. Linking `net/http` plus the TLS stack measured
  4,925,968 B of extra binary at the time of the experiment (16,121,360 B
  with HTTP against 11,195,328 B without; the final local build is 11,273,880 B) and left idle RSS about 3.5 MB higher, which is not "cheap" for the
  bar's performance contract. Remote art therefore falls back to the neutral
  placeholder; no request is made and nothing is logged. The two live players
  on this host publish a local `file://` temp file, so cover art still works.
- One decode runs at a time; a newer URL bumps a generation, and a queued or
  in-flight load whose generation was superseded returns without caching.
  `Release` bumps the generation too, so a load started before close cannot
  repopulate the one-slot cache. A source is centre-cropped to a square and
  scaled with `x/image/draw` (`CatmullRom`) to 96 logical px times the output
  scale.
- Nothing logs the URL or the image data.
- A failure is reported as "no art" to the card and is not retried until the
  track or card changes.

The media card asks for art only while it is open, on open and on a track
change, off the Wayland dispatch path. A closed card performs no read and no
fetch.

### Position and seeking

The card reads `Position` on open and on the existing 2 s system tick while it
is open; there is no new timer. A paused or stopped player's position is frozen
because nothing advances it locally: `mediaPosition.elapsed` only adds elapsed
time while `Playing`.

Clicking or dragging the track previews the fill immediately. Release makes one
MPRIS call:

- `SetPosition(trackId, targetMicroseconds)` when `mpris:trackid` exists;
- `Seek(target - currentMicroseconds)` otherwise, but only after a successful
  `Position` read; with no sample the seek is a no-op rather than an invented
  forward jump from zero.

The target is clamped to `[0, mpris:length]`; a missing length disables the seek
target and draws elapsed time only. The card keeps the released fill until the
next item refresh, so it cannot snap back while the player seeks.

The transport row runs `Previous`, `PlayPause` and `Next` on release inside the
same 32 px box; a press dragged off the box cancels like a normal button. The bar's
right-click on the media label runs a single `PlayPause` without opening the
card. Every D-Bus call runs on a worker goroutine; the pointer callback only
posts a command.

### Player picker

A 16 px headphones glyph (`U+F02CB`) in a 28 px box at the card's top-right opens
a player page in the same card. The button is the only hover target on the track
row: hover fills its box with `#333333` and brightens the glyph, and the title
column reserves its width.

The picker page has no heading: an icon-only back chevron (`U+F060`, 16 px) in a
36 px row whose whole width is the hit box comes first, then one 36 px row per
showable player with the identity (or its bus-name key), `playing`/`paused` and
the same leading tick used by the device pickers on the row the bar shows. This
is the first icon-only back; the 10.4b pass brings it to the audio device
pickers. Players are listed regardless of who is playing, so a paused player can
be chosen. `no players` is the only row when none is showable. Selecting a row
only changes what the card and label display; no playback method is called.

Selection precedence is manual-first: a stored choice wins whenever that player
exists, has a track and is playing or paused. If it is gone or stopped, the
existing automatic rule takes over, the stored key stays, and the choice returns
when the player reappears. The stable key is the bus name without its
per-process `.instanceNNNN` suffix, so a restarted browser matches again; an
exact bus name also matches.

The choice is stored as `settings.mediaPlayer` in
`${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json`, the same approved file the
Phase 13 editor will own. The media card reads it once at startup and writes on a
settled selection through a temporary file plus rename, preserving unknown
top-level keys, unknown settings keys and the module list. A file that does not
parse is left untouched and the bar keeps the in-memory choice; a failed write
logs once and the session keeps the choice. Unlike the layout editor, the picker
does not add a second config file or a config format.

### Interactions

- Clicking the label opens the card; a second click on the label, outside click
  or Escape closes it. The picker's back chevron returns to the main page; Escape while the picker is
  open closes the whole card.
- Opening any card closes the others; the media card participates in the shared
  one-popup guard.
- The media hit box stays in `Bar.DragAllowed`, so it never starts the bar drag.
- A player that exits or stops while the card is open closes it; clicks with no
  player do nothing and open no empty card.

## Consequences

- The media card is the first Obar surface with a rounded outline. The shared
  square policy is unchanged for every other menu, and the radius lives in
  the shared `theme.MenuCornerRadius` (18 px, every card) rather than a magic number in the card.
- Cover art needs no network, no credentials and no new Go dependency. Remote
  http(s) art is the one deferred part; enabling it later must weigh the
  measured 4.9 MB TLS/HTTP binary cost, or use a one-shot optional helper.
- Seeking needs a track id for an absolute position. Players without one get a
  relative `Seek`, which is still correct but depends on the last read position.
- The owner's live playback is not disturbed by tests: transport and seek
  arguments are proven on a private `dbus-daemon` fake player.

## Tests

- `internal/artwork/artwork_test.go`: file and data decode, empty/broken/missing
  art, the pixel and byte caps (including the encoded data-URI and local-file
  caps), deferred http(s) art, cache hit and release, and centre crop.
- `internal/mpris/integration_test.go`: album, art URL and track id parsing,
  `NowPlaying`, `Position`, paused position reads, `PlayPause`, `Previous`,
  `Next`, `SetPosition` and `Seek` on a private bus, `ErrNoPlayer`, the player
  list and statuses, manual selection over a playing player, the no-call rule,
  fallback when the chosen player exits and its return. `internal/mpris/select_test.go`
  also covers manual precedence, a missing preference and a stopped preference.
- `internal/menu/media_test.go`: transport 32 px boxes and gaps, progress
  press/drag/release preview and single seek call, lengthless rows, centring.
- `internal/render/draw_test.go`: per-corner radius, square bar-side corners for
  both bar edges, 4x4 antialiased corner coverage and a top row whose background
  is clipped to the rounded card.
- `internal/bar/media_test.go`: media hit box, popup anchor and no drag.
- `internal/settings/settings_test.go`: missing file, create, temp-file/rename,
  unknown-key preservation, malformed-file refusal and clearing the choice.
- `cmd/obar/media_test.go`: card rows, the picker button, player rows and status,
  the selected check and the empty picker, no calls on open, play/pause glyph,
  duration/progress formatting, paused no-advance, absolute and relative seek,
  the no-sample relative-seek refusal, clamping and `errNoMediaLength`.
- `internal/menu/media_test.go`: the top-right button's hit box and hover box,
  plus the transport boxes (including a release outside the pressed box), the
  progress seek preview and centring.

## Evidence

- `docs/reference/phase10.4-media-bottom.png`: bottom bar, card 460x200 at
  x=730..1189, bottom row y=1051 against the bar at y=1052, square bottom
  corners, `#121212` fill and no bottom border.
- `docs/reference/phase10.4-media-top.png`: top bar with `-margin 30`, card
  y=58..257 below the bar at y=57, square top corners and no top border.
- `docs/reference/phase10.4-media-junction.png`: close-up of the bottom
  junction, no border line or notch.
- `docs/reference/phase10.4-media-corner.png`: 10x zoom of the top-left corner,
  showing the blended edge pixels rather than stair steps.
- `docs/reference/phase10.4-media-players.png`: the heading-free player page with
  the icon-only back chevron, the current tick, `playing`/`paused` statuses and
  the paused players included.
- `docs/reference/phase10.4-media-selected.png`: a manual MPD selection showing
  its paused track, album line and cover while the bar label follows it.
