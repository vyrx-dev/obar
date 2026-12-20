# 0002. Module layout editor

> Status (2026-11-30): implemented as Phase 13 and live. The panel always opens
> centred and right-click toggles it; the 2026-11-30 anchor work added the
> flush monitor edge and the full-third drag highlight. Current visual facts live
> in `AGENTS.md`: 15 modules once GitHub lands, `#121212` cards that are square
> with a 10 px bar-side band, and the Phase 14 text toggle
> (`settings.textModules`) exists. The bar edge and tray mode later joined the
> same `settings` object as `settings.barPosition` and `settings.trayMode`; an
> explicit `-position` still wins for that session. The `MenuBackground #202125`, planned
> `#181818`, 22 px rows, 13 modules
> and "before Phase 14" values below are the 2026-11-09 plan and are kept as
> history.

| | |
|---|---|
| Status | Planned, Phase 13 (no longer the final feature) |
| Date | 2026-11-09 |
| Phase | 13, after the AI usage bar in Phase 11 and the wallpaper picker in Phase 12, before the icon/text toggle in Phase 14 and publish prep in Phase 15 |
| Inputs | Owner request (2026-11-09), `TODO.md`, `AGENTS.md` Layout and Conventions, the drag decision in `PROGRESS.md`, `docs/decisions/0003-ai-usage-bar.md`, `docs/decisions/0004-wallpaper-picker.md`, `docs/decisions/0005-icon-text-toggle.md`, `internal/bar`, `internal/menu`, `internal/theme` |

## Context

Obar's sections are hardcoded: workspaces on the left, MPRIS in the centre, and
a fixed right-side chain (recording, nix, cpu, mem, disk, wifi, vol, bat, clock,
tray). Toggling a module off and choosing what sits where currently means
editing Go and rebuilding the bar.

The owner wants a per-user layout editor. It was originally the last feature;
the owner later moved it to Phase 13, put the wallpaper picker in Phase 12 and
made the icon/text toggle in Phase 14 the final feature.

- right-click on empty bar background opens a panel that lists every module with
  an on/off toggle;
- click-hold a module in that panel and drag it to the left, centre or right
  section, with the three sections visibly highlighted as drop targets while
  the button is held;
- dropping assigns the section and the position within it, including first and
  last in a section and reordering inside the same section;
- the layout is persisted per user, hidden modules keep their position, and a
  new user starts from the current Waybar arrangement.

This is a deliberate exception to the project rule "no config system". The
sidebar/status-bar layout is the one thing the owner changes often enough to
justify a file; nothing else gains one.

The editor is designed only. This decision records the UX, the file format and
the boundaries so the implementation phase has a target. No code exists for it
yet.

## Decision

Add a single layout panel, opened by right-clicking empty bar background. The
panel is an editor with three columns, one per bar section. Each column lists
its modules in order; every row has a checkbox that enables or disables that
module. Dragging a row inside the panel moves it between columns and positions.
The layout is stored in one small JSON file per user and read once at startup.

Everything about the panel happens inside the panel surface, not on the live
bar. Live modules keep acting on press; the top/bottom bar drag keeps its own
gesture. The two drags never share a surface, a button or a threshold beyond
the feel of the gesture.

## UX flow

1. Right-click on empty bar background (the same region that a left-hold drags
   the bar, between the workspace cells and the right-side chain, including
   space in an empty section). A menu card opens against the bar's inner edge,
   above a bottom bar or below a top bar.
2. The card shows three columns headed `left`, `center`, `right`, each listing
   the modules assigned to that section in bar order. Hidden modules stay in
   their column, dimmed, so their position is visible and preserved.
3. Left-click a checkbox to toggle a module. The bar repaints immediately and
   the change is written to disk.
4. Press and hold a row's label (not its checkbox) for 200 ms, or move 4 px
   while holding, to start a rearrange. The target column fills `#333333`
   across its full third of the panel edge-to-edge and the full list height
   from the divider down to the bar-side band, and a 2 px insertion marker
   appears between the rows where the drop would land.
5. Release over a column to drop. The module takes that section and insertion
   index; both affected columns renumber. Release outside all three columns, or
   press Escape, cancels and restores the original position.
6. A plain click on a row label (no hold, no movement) does nothing. Only the
   checkbox toggles, so a hesitant click cannot flip a module by accident.
7. Escape, a click outside the card, a right-click on the bar background, or
   any press on a bar module closes the panel. A right-click on the background
   while the panel is open simply closes it; the next one reopens it.

The panel opens instantly. The Phase 10 animation and morphing do not apply to
it, and this feature adds no animation; it reuses the Phase 10 menu card palette
and placement rules.

## The panel

Geometry is fixed, like the existing menu:

- three columns of 116 px each, 8 px card padding, so the card is 364 px wide;
- 22 px rows, 18 px column header, 8 px card padding top and bottom;
- the default 13 modules put at most 11 rows in the right column: about 276 px
  tall, which fits every output the project targets;
- the panel is always centred on the output, `(W - cardWidth) / 2`, clamped to
  x >= 0 on a narrow output; the click only selects the output.

Module cards anchor by their layout section (left and right flush to the actual
monitor edge, centre at the output centre), but the editor has no module and
stays centred wherever it is opened. A right-click on empty bar background toggles the
panel for that output: open when closed, close when open, never both in one
event. A right-click inside the card keeps its existing close behaviour. On a
bottom bar it opens above the bar; on a top bar it opens below it, honouring
`-margin` exactly as the battery card does.

Rows are drawn with the Phase 10 menu palette in `AGENTS.md` (visual spec,
"Menu card"), so the editor matches every other card and adds no colours of its
own. Until the 10.0 foundation lands, `internal/theme` still has the old
`MenuBackground #202125`; it is replaced by the planned `#181818`.

| Element | Value |
|---|---|
| Card background | `theme.MenuBackground` (today `#202125`; planned `#181818`, per `AGENTS.md`) |
| Row text, enabled | primary menu text `#d0d0d0` (`theme.MenuForeground`) |
| Row text, disabled | dim `#5e5e5e` (same dim as paused media) |
| Column header | `#505050` |
| Checkbox border, off | `#505050`, 1 px, 12x12 |
| Checkbox fill, on | `#d0d0d0`, 12x12, 2 px `#202125` inset, no glyph |
| Checkbox hit box | 22x22 (row height), so the target is comfortable |
| Lane highlight while dragging | selected/hover `#333333` (`theme.MenuCurrentBackground`) |
| Hovered lane | `#333333` plus a 1 px `#d0d0d0` border |
| Insertion marker | 2 px `#d0d0d0` line across the lane |

No horizontal scroll, wrapping or truncation is needed: the labels are the
fixed module names (`workspaces`, `mpris`, `recording`, `nix update`, `cpu`,
`memory`, `disk`, `ai usage`, `wifi`, `volume`, `battery`, `clock`, `tray`).
Module content,
such as a long SSID or media title, never appears in the panel.

## Rearranging

A row drag is tracked by the panel surface's pointer handlers. Wayland's
implicit grab keeps sending motion and the release to the panel after the
pointer leaves the card, which is the same mechanism the bar drag relies on, so
the drag does not need a separate grab or a full-output overlay.

State during the gesture:

- `draggedID`: the module being moved;
- `sourceSection`, `sourceIndex`: where it came from;
- `targetSection`: the column under the pointer, or none;
- `targetIndex`: the insertion slot in that column;
- `started`: false until the 200 ms hold expires or 4 px of movement is seen.

The insertion slot comes from the pointer Y inside the target column: the
nearest boundary between rows, including before the first and after the last.
This is what makes "first in the centre", "last in the right" and "reorder
inside a column" the same operation. When the dragged row is already in the
target column, the slot is computed as if the row were removed first, so a
one-slot nudge moves it one place rather than two.

On release:

1. Remove `draggedID` from its section.
2. Insert it at `targetIndex` in `targetSection`.
3. Renumber both sections from 0 in their new order, including disabled rows.
4. If the section and index are unchanged, do nothing: no write, no repaint.
5. Otherwise repaint the bar and write the file once.

Motion repaints the panel only when the hovered column or the insertion index
changes, not on every pointer event. There is no frame loop and no timer.

Same-section reorder is deliberately part of the same gesture. A separate
"move up/down" affordance would duplicate the drag and add two more hit targets
to a small card.

## Toggling

The checkbox hit box is the full row height at the row's left edge. Toggling
changes only `enabled`; `section` and `order` are untouched, so a hidden module
returns to the same place when re-enabled. Disabled modules are skipped when the
bar lays out a section, so the remaining modules close the gap; empty sections
are allowed, including an empty left or right side.

What a toggle does to data sources:

- Drawing and hit testing stop for the disabled module immediately.
- Existing sources stay connected: niri's workspace stream, UPower, the
  NetworkManager signals, the SNI watcher and the MPRIS player stay live, so
  re-enabling is instant and no source is torn down and rebuilt by a toggle.
- The one exception is the recording module: its `/proc` scan step is skipped
  while it is disabled, because the dot is the only consumer of that probe and
  it is the one measurable idle cost. CPU and memory sampling are unaffected.
- Tray icons disappear while the tray is disabled, but the watcher and host
  registration stay up; unregistering the SNI host on a toggle would churn the
  session bus and can make applications re-add or drop icons.

The panel has no "toggle all" and no "reset" control. The owner asked for a
per-module toggle only.

## Persistence

Path: `${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json`. Go's
`os.UserConfigDir()` already applies that rule, so the implementation uses it
rather than reading the variable by hand.

Schema, version 1:

```json
{
  "version": 1,
  "settings": {
    "mediaPlayer": "mpd",
    "textModules": ["cpu", "battery"],
    "barPosition": "top",
    "trayMode": "drawer",
    "surfaceOpacity": "dim",
    "mediaCompact": true
  },
  "modules": [
    { "id": "workspaces", "enabled": true, "section": "left",   "order": 0 },
    { "id": "mpris",      "enabled": true, "section": "center", "order": 0 },
    { "id": "recording",  "enabled": true, "section": "right",  "order": 0 },
    { "id": "nixupdate",  "enabled": true, "section": "right",  "order": 1 },
    { "id": "cpu",        "enabled": true, "section": "right",  "order": 2 },
    { "id": "memory",     "enabled": true, "section": "right",  "order": 3 },
    { "id": "disk",       "enabled": true, "section": "right",  "order": 4 },
    { "id": "aiusage",    "enabled": true, "section": "right",  "order": 5 },
    { "id": "github",     "enabled": true, "section": "right",  "order": 6 },
    { "id": "bluetooth",  "enabled": true, "section": "right",  "order": 7 },
    { "id": "wifi",       "enabled": true, "section": "right",  "order": 8 },
    { "id": "volume",     "enabled": true, "section": "right",  "order": 9 },
    { "id": "battery",    "enabled": true, "section": "right",  "order": 10 },
    { "id": "clock",      "enabled": true, "section": "right",  "order": 11 },
    { "id": "tray",       "enabled": true, "section": "right",  "order": 12 }
  ]
}
```

`order` is a 0-based index within the section and counts disabled modules too.
That is what preserves a hidden module's place. Sections are fixed; only the
`section` string and `order` change.

The top-level `settings` object is shared by the Phase 10.4 media card, which
owns `settings.mediaPlayer`, the Phase 14 icon/text toggle, which owns
`settings.textModules`, the bar edge, which owns `settings.barPosition`
(`"top"` or `"bottom"`), the tray mode, which owns `settings.trayMode`
(`"normal"` or `"drawer"`), the global surface opacity, which owns
`settings.surfaceOpacity` (`"opaque"` or `"dim"`), and the media label form,
which owns `settings.mediaCompact` (boolean). The Phase 11 AI usage module is
read-only and auto-selects its account, so it adds no settings key. The editor
owns only `modules` and preserves the settings object verbatim on every write,
including those keys and any key it does not understand. A missing `settings`
object, a missing `mediaPlayer`, `textModules`, `barPosition`, `trayMode`,
`surfaceOpacity` or `mediaCompact` is not an error; the media card falls back to
automatic selection, the icon/text modules stay in icon mode, the bar starts at
the bottom with the normal tray row, the surface stays opaque and the media label
stays full. The editor writes no settings of its own. An explicit
`-position top|bottom` flag overrides the stored edge for that session and is not
written back; a settled drag writes the new edge once, a settled tray middle
press writes the new mode once, a settled opacity double click writes the new
alpha once and a settled media middle press writes the new label form once. The
`--bar hide|show` visibility is deliberately not persisted: a hidden bar at
login would be a footgun.

Write rules:

- Only a settled change writes: one write per checkbox click, one per drop.
- Never during motion, never on open or close, never on startup.
- Write a temp file in the same directory, then rename over the target, so a
  crash cannot leave a half-written layout. Ignore and overwrite any stale
  `layout.json.tmp` on the next write.
- Merge the current `settings` object into the file on every write so a layout
  change cannot drop `settings.mediaPlayer`, `settings.textModules`,
  `settings.barPosition`, `settings.trayMode`, `settings.surfaceOpacity` or
  `settings.mediaCompact`.
- Create `obar/` on first write with mode 0755; the file is 0644.
- No watcher on the file: the running bar owns the layout while it runs, and a
  second writer is not a supported case. The file is read once before the first
  frame.

## Defaults and migration

A missing file is not an error. The in-memory default is the current hardcoded
arrangement, and no file is written until the user toggles or drops something.
That means a new user's first run creates nothing on disk. The media card may
create the file first to store `settings.mediaPlayer`, the icon/text toggle may
add `settings.textModules`, a settled drag or tray press may add
`settings.barPosition`/`settings.trayMode`, and a settled opacity or media press
may add `settings.surfaceOpacity`/`settings.mediaCompact`; the AI usage module
adds no key. The editor still treats a missing `modules` array as the default
arrangement.

When reading:

- Missing ids are appended at the end of their default section. This is how a
  module added after the file was written (MPRIS, tray on an older build) lands
  in the right place.
- Unknown ids are ignored for drawing. They are dropped on the next save: the
  module registry is code, and keeping ids for modules this build does not know
  would leave permanent rot in the file.
- Duplicate ids: the first entry wins, later copies are ignored.
- A bad `section` string falls back to that module's default section.
- Missing `settings`: treated as empty; a non-object `settings` is ignored for
  reading with one log line and left untouched for a human or the AI module.
- A missing `modules` array is treated as the default arrangement.
- Out-of-range, negative or duplicate `order` values are fixed by a stable sort
  followed by renumbering. Equal orders keep file order.
- A missing or non-1 `version`, invalid JSON, a non-object root, or wrong field
  types: the whole file is rejected and the defaults are used, with one log
  line. The file is left untouched so a human can look at it; the next
  successful change overwrites it.
- A parse failure never stops the bar: defaults in memory, one log line, the
  bar draws normally.

Section assembly then draws, per section, the enabled modules in ascending
`order`. Existing geometry rules do not change: left starts at x=1, centre is
centred, right is right-aligned, 14 px between module texts. The two outputs
share one layout; there is no per-output file in this feature.

## Why it is separate from the top/bottom bar drag

The bar drag moves the whole 28 px surface between two edges. It is global,
in-memory by decision, and happens on the live bar. The layout editor changes
which modules exist and where they sit. It is per user, persisted, and happens
inside a panel. One gesture cannot do both without becoming ambiguous.

Three concrete constraints keep them apart:

- **Live modules act on press.** Battery, volume, recording and the workspace
  cells handle the press, not the release. A click-hold on a live module to
  start a rearrange would have to delay or steal that action, or move every
  module's activation to release. The existing drag avoided exactly that change.
- **Painting the bar under a held pointer is the known hazard.** The bar drag
  pauses painting at gesture start because a commit can make the compositor
  re-pick the pointer target while the button is down. A drag over the live bar
  would need to commit the bar to draw section highlights, reintroducing the
  hazard the bar drag was designed around.
- **Different persistence rules.** Both now persist: the bar edge writes
  `settings.barPosition` on a settled drag, while the layout writes `modules`.
  They still stay separate so one gesture cannot mean two things.

Keeping the editor in a catcher-covered panel also means the panel can own
exclusive keyboard focus for Escape and the keyboard fallback without touching
the bar's normal `KeyboardNone` state.

## Interaction with existing input

- Right-click on empty bar background opens the panel. Before this feature the
  right button did nothing there; left press-hold still drags the bar and is not
  changed.
- Right-click on a module keeps its module action (volume mute, for example)
  and does not open the panel. The panel is empty background only, the same
  region as `Bar.DragAllowed`.
- Module clicks stay press actions. Opening a module menu while the panel is
  open closes the panel first: only one popup is open at a time, as with the
  existing battery card.
- The catcher leaves the bar strip out of its input region, as the existing
  menu catcher does. Clicks on the bar therefore still reach the bar while the
  panel is open: a press on a module closes the panel and performs the module
  action; a press on empty background closes the panel and does not start a bar
  drag. One press, one effect.
- The panel itself follows the bar's current edge and is destroyed and recreated
  when the edge changes, like the other menus. An open panel closes on an edge
  change and is reopened by the next right-click; it does not try to migrate a
  half-finished drag.
- Escape closes the panel. While it is open the panel has `KeyboardExclusive`,
  so keys go to obar; that is the same trade-off as an open module menu.

## Failure and recovery

| Failure | Behaviour |
|---|---|
| Config directory missing | Created on the first write. |
| File missing on first run | In-memory defaults, no write. |
| Invalid JSON or wrong types | Defaults, one log line, file left alone. |
| Unknown module id | Ignored for drawing, dropped on the next save. |
| Known id missing from file | Appended at the end of its default section. |
| Duplicate id | First entry wins. |
| Bad section or order | Per-entry fallback, then stable renumber. |
| `version` other than 1 | Defaults and one log line, as for a parse failure. |
| Missing `settings`, `mediaPlayer`, `textModules`, `barPosition`, `trayMode`, `surfaceOpacity` or `mediaCompact` | Treated as empty; the editor preserves what exists, the media card falls back to automatic selection, those modules stay in icon mode, and the bar starts at the bottom with the normal tray row, opaque surface and full media label. |
| `settings` is not an object | Ignored for the editor, one log line; the editor writes only `modules` and leaves the field for a human or the AI module to repair. |
| Write fails (read-only home, disk full) | One log line, keep the in-memory layout for the session, try again on the next change. No timer, no retry loop. |
| `layout.json` is a directory or unreadable | Read fails, defaults are used, one log line; writes fail and log once. The path is never deleted or replaced with a directory. |

A corrupt layout can always be recovered by deleting the file and restarting;
the defaults are the current Waybar arrangement. The panel has no reset button,
so deleting the file is the documented recovery path. A failed module is not
affected by the editor: each module's own placeholder and log-once behaviour
stays as it is.

## Accessibility and keyboard fallback

The bar is a custom-drawn layer surface, so there is no AT-SPI tree and no
screen-reader support. Keyboard operation is the accessibility path, and it
covers the whole feature without a pointer:

- `Tab` / `Shift+Tab` move a visible focus ring through the rows, column by
  column and top to bottom.
- `Space` or `Enter` toggles the focused row.
- `Ctrl+Left` / `Ctrl+Right` move the focused row to the previous or next
  section, appending at the end.
- `Ctrl+Up` / `Ctrl+Down` move the focused row one slot up or down inside its
  section.
- `Escape` closes the panel.

The focus ring is a 1 px `#d0d0d0` outline around the row, drawn in the same
buffer as the rest of the panel. Every keyboard move is persisted with the same
write-on-settle rule as the pointer. The keyboard path is a fallback, not a
second full editor; it needs no drag, no ghost and no timing.

## Cost

The editor adds no idle work: no timer, no polling, no inotify watch on its own
file, and no redraw while closed. Startup gains one small file read before the
first frame. The panel allocates one buffer when opened and frees it on close,
like the existing menus. Dragging repaints only when the target column or slot
changes. When the phase is implemented, the ledger gets a line and the
measurement script runs as usual; until then this document records a design,
not a measurement.

## Scope boundary

In scope: module on/off, section assignment, order within a section, one
per-user file, mouse and keyboard paths.

Out of scope, deliberately:

- themes, colours, fonts, size or spacing controls;
- a plugin or module API, user-defined modules or arbitrary module ids;
- per-output or per-workspace layouts (the layout is per user, same on every
  output);
- free x/y positioning of modules, gaps, margins or bar-height settings;
- module-specific settings (volume step, CPU threshold, media length, tray icon
  size) - those stay constants in `internal/theme` and the module files;
- drag-reordering live modules on the bar;
- animations, morphing or slide/spring transitions in the editor;
- a config file for anything other than this layout.

This feature is no longer the last one. It is Phase 13; the icon/text toggle in
Phase 14 is the final feature, and Phase 15 stays publishing prep, only if the
owner asks. The AI usage bar is Phase 11 and the wallpaper picker is Phase 12, so
the editor includes the AI module, preserves `settings.mediaPlayer` and
`settings.textModules`, and does not disturb the wallpaper trigger. The AI module
adds no settings key and GitHub notifications (11.5) adds none either.

## Open questions

- Should the panel get a "reset to defaults" row? It would make recovery a
  click instead of deleting a file, at the cost of a fourth kind of control in
  a toggle-only panel. Not included.
- Should modules not yet implemented in a build appear greyed out, or not at
  all? Proposed: not at all. The registry is code, so the panel only shows what
  the bar can draw; the default layout already reserves the right places for
  MPRIS, AI usage and the tray.
- The panel assumes its rows fit the output (about 276 px for the default 13).
  If later modules or a very short output break that, per-column wheel scrolling
  is the next step; it is not in this design.
- Should a hidden module stay draggable? Proposed yes: it keeps its place
  visible, and moving it while off is harmless because it returns where the
  user put it.
- Should the whole layout be writable from the panel's keyboard path only?
  Proposed yes, as above; the drag is a shortcut, not the only way.
- The centre section already has to define what happens when MPRIS and a wide
  title collide with the right chain. The editor can put several modules in the
  centre, making overflow more likely. Truncation or a width rule belongs to
  Phase 8/Phase 10, not here.
- Does the owner want the panel on the bar's empty background only, or also a
  keybind/tray entry point? The request says right-click empty background;
  nothing else is added.

## References

- `docs/brief.md` - owner priorities
- `docs/decisions/0001-stack.md` - no-toolkit, low-cost constraints
- `docs/decisions/0003-ai-usage-bar.md` - Phase 11 read-only module that adds no settings key
- `docs/decisions/0004-wallpaper-picker.md` - Phase 12, which adds the empty-background middle-click
- `docs/decisions/0005-icon-text-toggle.md` - Phase 14, which adds `settings.textModules`
- `PROGRESS.md` - bar-drag decisions this feature must not disturb
- `internal/bar` - section assembly and hit testing
- `internal/menu` - reusable card, catcher and input routing the panel builds on
- `internal/theme` - palette, sizes, `MenuBackground` and the module box
