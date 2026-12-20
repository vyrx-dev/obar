# 0012 - Revert the shared menu design pass

Status: implemented 2026-11-12. This record supersedes the live parts of
`0011-bar-surface-and-transparency.md`; that design is kept as archived context
only and is not planned.

## Context

Phase 10.4b (PR #33, commits `8cd6080`, `a2625fc`, `76749a1`) restyled every
menu as a card inspired by a horizontal slide-in design: one Graphite surface (`#1A1B1E`), a shared 4 px
outer radius, 12 px padding and 36 px rows, a slide-from-behind-the-bar
entrance, a 0.8 surface alpha toggle, a Wi-Fi forget action, and an `#B37070`
critical colour. After living with it the owner asked for the pre-10.4b menus
back: the volume/audio card's boxed TUI panes, square Wi-Fi, battery and tray
cards, and the 10.4 media card with its 18 px screen-facing corners.

The owner also decided the bar values for CPU, memory and disk are enough, so
those three menus are not planned.

## Decision

Revert the three 10.4b commits on `main` so the menu tree matches `aefe801`
(merge `e59f115`, after the 10.4 media card). No part of 10.4b is kept as live
behaviour:

- palette back to the 10.0/10.4 values: bar `#121212`, card `#181818`, border
  and divider `#2a2a2a`, secondary `#8a8a8a`, critical `#6b3a3a` (every danger
  tone later moved to the readable `#d08a8a` on 2026-11-28)
- every card square and `#181818` except the media card, which keeps its 10.4
  `#121212` surface and 18 px screen-facing radius
- menu cards grow out of the module again (240 ms open / 160 ms close morph)
  instead of sliding in from behind the bar
- volume/audio keeps its boxed output/input/apps panes and 440 px card, Wi-Fi
  its 460 px list and focused password prompt, battery its three glyph rows,
  and the tray its `‹ Back` row
- no surface alpha toggle, no niri blur requirement, no 10.4b design tokens
- no CPU, memory or disk menu; the module labels stay as they are

The media card, Wi-Fi, audio, battery, tray, dbusmenu, password prompt and all
existing actions stay. No timer is added.

## Consequences

- PR #34 (corner-radius follow-up) and PR #35 (CPU menu) are closed as
  obsolete; the `phase-10.4b-menu-design` branch and tag `archive/menu-design-10.4b`
  keep the design work for reference.
- The reverted commits also carried non-visual 10.4b additions; these went with
  the revert and are not planned: the Wi-Fi `forget` action and its confirmation,
  the `GetSettings`-based saved-profile detection fix, the 0.8/1.0 surface alpha
  toggle, the 10.4b scroll-indicator sizing rules, and the `#B37070` critical
  replacement. The bar returned to the pre-10.4b `#6b3a3a` critical colour;
  that tone was later replaced by the readable `#d08a8a` on 2026-11-28.
- `AGENTS.md`, `TODO.md` and `PIPELINE.md` no longer list 10.4b or the
  CPU/memory/disk menus; the next planned menu is the 10.9 clock calendar.
