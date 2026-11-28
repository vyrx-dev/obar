# Phase 10 menu references: Tide calendar, stats panels and palette

Design reference for TODO items 10.6-10.9 (CPU, memory, disk, clock calendar).
It records what the two reference projects actually do so the findings survive a
context reset. Recommendations are marked as such and are not decisions.

Sources are the read-only local clones at `Tide-island/` and `noctalia/` in the
repository root. Line numbers are from those clones. Tide is a Dynamic Island,
not a bar, so its geometry is evidence of proportion and motion, not something
to copy literally.

## Calendar

### Tide

- The card is **420x340, radius 28**, matching the other island panels
  (`Tide-island/DynamicIslandWindow.qml:2175,2207,2233`). Content sits on
  16 px margins with 8 px between blocks (`CalendarLayer.qml:351-354`).
- Header is 28 px high: a 15 px calendar glyph, then `November 2026` at 15 px
  DemiBold with -0.2 letter spacing (`CalendarLayer.qml:383-391`). A 24 px
  `Today` pill (radius 12) uses white 6% normally and 13% on hover
  (`:396-424`). Two 14 px arrows scale to 0.85 on press and 1.08 on hover over
  100 ms (`:436-438`).
- A 1 px divider at white 9% separates header from grid (`:500-504`).
- Weekday row is 18 px high at 11 px DemiBold; only Saturday and Sunday are
  dimmer (`:507-540`).
- The grid is a fixed **6x7** so the card height never changes between months:
  4 px column gap, 3 px row spacing, cells radius 7, hover white 6%
  (`:543-584`).
- The day mark is a 30 px circle (`:586-618`):
  - today: solid `#f1f1f3`, text `#111216`, DemiBold;
  - selected: white 14% fill plus a 1 px white 20% outline;
  - adjacent month: `#b5b7bf` text;
  - a 5 px `#f5f5f5` dot at the top-right when that date has a note.
- No week-number column. The footer reads like `Today · W46` at 10 px in
  `#b5b7bf` (`:663-669`).
- Clicking a date opens a **separate 304x304 note card**, not an inline editor
  (`:324-342`; `CalendarNoteShell.qml:34-35,60-66`). The note card animates
  240 ms in / 160 ms out with OutCubic and a 0.96 -> 1 scale.
- Calendar fade: 240 ms InOutQuad (`CalendarLayer.qml:83-91`).

### Noctalia

- Calendar is a tab of the control centre, not a standalone popup; the clock
  widget opens `panel-toggle control-center calendar`
  (`noctalia/src/shell/bar/widget_gesture_defaults.cpp:41`).
- Locale first weekday, 13 px weekday row, day as a ghost button with radius 6.
  Selected day is a Primary fill; today is a Primary label; adjacent-month text
  is 0.75 alpha. Event dots are 5 px. Week numbers are optional: 0.55 day width
  plus a 1 px divider. Month changes slide over 100 ms EaseOutCubic
  (`noctalia/src/shell/calendar/calendar_view.cpp:212-330`;
  `noctalia/src/shell/control_center/tabs/calendar_tab.cpp:438,493-575`).

### Takeaway

Tide's calendar is a complete, self-contained month view whose height is fixed
by the 6-row grid. Noctalia's calendar is embedded in a much larger panel and
carries event data. Obar wants Tide's compact shell without its note feature,
week numbers or Material behaviour.

## Stats

### Tide

- **There is no CPU, memory or disk menu.** The inventory in
  `docs/research/tide-island.md` confirms it.
- The control centre's battery view has a single inline readout:
  `batteryCapacity + "%"` at 13 px DemiBold beside a 28x14 outline battery,
  2 px inset, radius 2, coloured success/warning/danger, with a 300 ms OutCubic
  width animation (`Tide-island/qml/controlcenter/ControlCenterLayer.qml:1568-1606`).
- CPU/RAM/storage appear only as swipe chips: icon plus `"{:.0F}%"` or rounded
  percent (`Tide-island/qml/island/IslandSystemState.qml:232-262`), sampled
  every 3 s, storage every 10 s (`Tide-island/backend/SystemStats.cpp:14-15`).
  No graphs.

### Noctalia

- The system tab lives inside the 700 px control centre
  (`noctalia/src/config/config_types.h:1886`).
- Each stat gets a card: CPU, memory, GPU, network. Cards have a 16 px Bold
  title, a sparkline (0.75 px line, 0.15 fill, 30 samples) and a centred
  icon/value legend (`noctalia/src/shell/control_center/tabs/system_tab.cpp:220-300,98-104`;
  `noctalia/src/shell/bar/widgets/sysmon_widget.h:144`).
- A Resources card holds named rows with right-aligned values: load, RAM, swap,
  then up to four disks with path plus usage at 11 px OnSurfaceVariant
  (`system_tab.cpp:345-395`). Values are `"{:.0F}%"`; RAM reads
  `"5.2gb · 34%"` (`:828-914`).
- The layout is graph-heavy because it has room; Obar's 220 px card does not.

### Takeaway

There is no Tide stats card to transplant. Noctalia supplies the information
hierarchy: title, prominent value, bar, secondary rows. Drop the sparkline,
GPU/network discovery and the large panel.

## Palette

### Tide (hardcoded)

From `Tide-island/backend/StyleTokensBackend.cpp:34-78`:

| Token | Value |
|---|---|
| panel | `#202125` |
| module | `#303136` |
| moduleHover | `#3a3b40` |
| track | `#242529` |
| textPrimary | `#f5f5f7` |
| textSecondary | `#b6b6bf` |
| textMuted | `#acadb6` |
| textDim | `#b5b7bf` |
| accent | `#0a84ff` |
| success | `#34c759` |
| warning | `#ffcc00` |
| danger | `#ff3b30` |
| border | `#26ffffff` |

Hovers and selection are white alpha 6%/14%; dividers are 9%. The panel colour
is exactly the `#202125` the owner rejected, and the blue accent drives the
iOS-glass feel.

### Noctalia

Material 3 roles generated from the wallpaper. Example only (Ayu dark):
surface `#0B0E14`, surface container `#1e222a`, onSurface `#D1D1C7`,
onSurfaceVariant `#8E959E`, outline variant `#565B66`, primary `#E6B450`,
hover `#39BAE6` (`noctalia/src/theme/builtin_palettes.cpp:29-43`; role list in
`noctalia/src/theme/tokens.h:11-60`). This is the Material look Obar avoids.

### Obar target

Neither reference has Obar's neutral palette. The planned palette is the
`AGENTS.md` "Menu card" row: card `#181818`, divider/border `#2a2a2a`,
selected/hover `#333333`, primary text `#d0d0d0`, secondary `#8a8a8a`,
critical `#d08a8a` (the readable danger tone adopted 2026-11-28); flat, dark
neutral, no blue tint, no Material elevation, ripple or tonal surfaces.

Note: `internal/theme/theme.go:56` still defines `MenuBackground` as `#202125`
(the rejected Tide panel). Phase 10.0 must replace it with `#181818` when the
foundation lands.

## Motion

### Tide

- Duration tokens: 120/130/140/240 ms (`StyleTokensBackend.cpp:84-87`).
- Capsule morph 280 ms OutQuint; colour 280 ms InOutQuad
  (`Tide-island/DynamicIslandWindow.qml:2276-2292`).
- Control centre opens with a 0.97 -> 1 scale over 240 ms and closes over
  160 ms, OutCubic (`Tide-island/qml/controlcenter/ControlCenterLayer.qml:28-35`).
- Calendar uses 240 ms InOutQuad; its note card uses 240/160 ms OutCubic.
- Battery bar width animates 300 ms OutCubic.

### Noctalia

- Tokens: 100/200/400 ms (`noctalia/lib/ui/style.h:9-11`).
- Panel open 200 ms OutCubic; close 200 ms EaseInQuad
  (`noctalia/src/shell/panel/panel_manager.cpp:2371,1552`).
- Month slide 100 ms EaseOutCubic.

### Obar

`internal/render` has no easing helpers yet. Phase 10.0 must add one small
duration/easing table rather than repeating constants per menu.

## Recommended Obar adaptation

**Recommendation, not decided.** These follow the existing
`theme.MenuWidth = 220`, `MenuRowHeight = 28`, `MenuPadding = 8` and the
`AGENTS.md` palette, not Tide geometry.

### CPU / memory / disk card

- 220 px wide card, 8 px padding, 28 px rows.
- Title row: module name left, prominent value right
  (`cpu 11%`, `mem 5.9gb`, `disk 64%`).
- One 4 px usage bar: `#2a2a2a` track, fill in the normal text colour, critical
  fill `#d08a8a` at the module's existing threshold.
- Two or three secondary rows at `#8a8a8a`: CPU load average and core count;
  memory available/cached; disk used/total and maybe one extra mount.
- Read the existing 2 s or 30 s sample, or refresh on open. No new timer while
  closed. No sparkline, graph or per-core strip in the first pass.
- Card height follows content: roughly header + bar + 2-3 rows, not a fixed
  300 px.

### Calendar

- 7x6 grid, roughly 26 px cells, inside the `#181818` card.
- Header: month and year at 12 px weight 600, small previous/next arrows, no
  separate `Today` pill (the clock module already means today).
- Weekday row at 11 px, secondary `#8a8a8a`; weekends may be dimmer.
- Selected day: `#333333` block, full cell, label `#d0d0d0`.
- Today: bold `#d0d0d0` label plus a 1 px `#2a2a2a` outline when not selected.
- Adjacent-month days: `#505050`, no fill.
- No notes, no event dots, no week-number column, no month slide (instant
  change or a 100 ms fade at most).
- Size the card to the grid. Header plus six rows needs at least 240-250 px
  tall; do not force Tide's 340 px and do not let it exceed the output height.

### Shared

- Reuse the Phase 10.0 row-list card and the single duration/easing table.
- Menu opens against the bar's inner edge, closes on outside click or Escape.
- A closed menu adds no timer and no redraw.

### Deliberately omitted

Graphs, GPU/network discovery, note editor, week numbers, Material 3 role
generation, elevation, ripple, tonal surfaces, iOS-glass translucency, and
blue accent colours.

## Risks

- **Copying Tide wholesale** reproduces the rejected `#202125` panel, the blue
  `#0a84ff` accent and the iOS-glass look. Take layout and motion proportions
  only; use the Obar palette.
- **Date -> note double surface.** Tide opens a second 304x304 card on date
  click. Obar explicitly has no notes, so date clicks must either do nothing or
  stay inside the calendar card; do not inherit the second surface.
- **Calendar height overflow.** Six 26 px rows plus header, weekday row,
  padding and gaps is about 240-260 px. On a short output this can collide with
  the bar margin or the screen edge; measure the available height and shrink
  cells before forcing a fixed card height.
- **Current theme mismatch.** `internal/theme` still has the rejected
  `MenuBackground #202125`; shipping any Phase 10 card before replacing it would
  visually contradict the approved palette.

## Files read

- `Tide-island/qml/island/CalendarLayer.qml`
- `Tide-island/qml/island/CalendarNoteShell.qml`
- `Tide-island/qml/island/IslandSystemState.qml`
- `Tide-island/qml/controlcenter/ControlCenterLayer.qml`
- `Tide-island/DynamicIslandWindow.qml`
- `Tide-island/backend/StyleTokensBackend.cpp`
- `Tide-island/backend/SystemStats.cpp`
- `noctalia/src/shell/control_center/tabs/system_tab.cpp`
- `noctalia/src/shell/control_center/tabs/calendar_tab.cpp`
- `noctalia/src/shell/calendar/calendar_view.cpp`
- `noctalia/src/shell/bar/widgets/sysmon_widget.h`
- `noctalia/src/shell/bar/widget_gesture_defaults.cpp`
- `noctalia/src/shell/panel/panel_manager.cpp`
- `noctalia/src/config/config_types.h`
- `noctalia/src/theme/builtin_palettes.cpp`
- `noctalia/src/theme/tokens.h`
- `noctalia/lib/ui/style.h`
