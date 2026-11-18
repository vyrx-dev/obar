# 0005. Icon/text toggle

| | |
|---|---|
| Status | Superseded in part, 2026-11-12: icons are the default; Phase 14 is now the text toggle |
| Date | 2026-11-09 |
| Phase | 14, after the module layout editor in Phase 13; the final feature |
| Inputs | Owner request (2026-11-09), `docs/research/phase-12-14-references.md`, `AGENTS.md` Layout and Conventions, `docs/decisions/0002-module-layout-editor.md`, `docs/decisions/0004-wallpaper-picker.md` |

## Context

At the time of this record the right-side chain was text: `cpu 11%`, `mem 5.6gb`,
`disk 55%`, `wifi <ssid>`, `vol 70%`, `bat 80%`. The owner wants a compact mode
in which those six modules show an icon instead of their text, without losing
the text mode and without touching any other module. The superseding change
above makes the icon the default and text the toggle state.

The owner made the scope explicit:

- only cpu, memory, disk, wifi, volume and battery may switch;
- middle-click toggles a module between text and its icon;
- a second middle-click returns it to text;
- the feature is the very last one, after the module layout editor.

The feature is designed only. This decision records the six modules, the glyphs,
the trigger, the persistence and the interactions that must not change. No code
exists for it yet.

## Superseding change, 2026-11-12

The owner made the icon labels the default: cpu, memory and disk now draw their
glyph plus their value, and wifi, volume and battery draw only a state glyph
with no number. `internal/modules` is the implementation. Text is no longer the
default; it is the per-module fallback and the Phase 14 toggle state. The state
key becomes `settings.textModules`, default `[]` = icons, listing the modules
that show their text label. Everything else in this record (the six modules,
middle-click on press, the separate hit boxes, no change to left-click,
right-click, wheel or the bar drag, and the failure rules) still applies with
"text" and "icon" swapped. The Wi-Fi/volume/battery codepoint families are
recorded in `AGENTS.md` and `PROGRESS.md`; the earlier fixed-glyph list in this
record is superseded.

## Decision

Add a per-module text mode for exactly six modules whose default is the icon.
Middle-click on press, inside that module's own hit box, swaps the module
between its icon and its existing text label. The state is stored as
`settings.textModules` in the same `layout.json` as the Phase 13 layout, so it
survives a restart and a layout rewrite. Icons are the default.

The mode swaps only the drawn content of that module. Section, order, colour,
font size and module action stay the same.

## The six modules

| Module | Layout id | Text today | Icon | Codepoint |
|---|---|---|---|---|
| CPU | `cpu` | `cpu 11%` | chip / memory chip | `U+F061A` |
| Memory | `memory` | `mem 5.6gb` | memory | `U+F035B` |
| Disk | `disk` | `disk 55%` | database | `U+F1C0` |
| Wi-Fi | `wifi` | `wifi <ssid>` | wifi | `U+F1EB` |
| Volume | `volume` | `vol 70%`, `vol muted` | volume high / mute | `U+F057E` / `U+F075F` |
| Battery | `battery` | `bat 80%` | battery / charging | `U+F244` / `U+F0E7` |

These are Nerd Font private-use codepoints, chosen because the existing
CaskaydiaCove fallback already draws `❄` and the recording glyph. Tide's
`IslandSystemState.qml` uses the same family of glyphs: `U+F035B` for memory,
`U+F061A` for cpu, `U+F1C0` for storage, `U+F244` for battery, `U+F0E7` for
charging, `U+F057E` / `U+F075F` for volume and mute, and `U+F1EB` for wifi.
Noctalia's Tabler alternatives exist, but using them would add a second icon font
or rasterised assets; this feature adds neither.

Charging draws the flash glyph `U+F0E7`, matching Tide's charging symbol; the
battery glyph itself stays `U+F244` whether the battery is charging or not, and
the charging colour continues to follow the existing `#8fa3ad` rule.

Every codepoint must be checked in the installed CaskaydiaCove Nerd Font before
implementation. If a glyph is missing, the phase stops and asks the owner rather
than drawing a blank or substituting a different icon set.

## Drawing

Icons use the same fallback and 12 px size as the Nix glyph. No rasteriser, image
asset, new font, icon package or new Go dependency is added.

- Draw the glyph in the module's normal text colour, except for the existing
  rules: CPU critical `#6b3a3a`, charging `#8fa3ad`.
- Centre the glyph in the module's measured box rather than reusing the text
  origin.
- Recompute the module width from the glyph's measured advance and keep the
  14 px gap between module texts. The right chain may reflow when a module
  changes width; the module order and the 14 px gap do not change.
- Keep the existing 2 px top margin and 2 px / 6 px module padding.
- Do not draw a fallback letter if the glyph is blank; treat a blank glyph as a
  failure and log once.

The text mode stays exactly as it is today, including `wifi <ssid>`, `vol muted`,
`bat --` and the critical colours.

## Trigger

Middle-click on press only, inside the six module boxes. The bar already acts on
press for the battery, volume and recording modules; the icon toggle follows that
rule and needs no release path, no long-press threshold and no timer.

- Add six separate per-module hit boxes. The current `Bar` has one combined module
  box plus the battery, volume, recording and media boxes, so the boxes do not
  exist yet.
- Each box covers only its own module's text or glyph plus the existing padding.
  A middle-click between modules or on empty background must not toggle anything.
- Middle-click on empty background is the Phase 12 wallpaper trigger. Middle-click
  on workspaces, media, recording, nix update, clock, tray or AI usage does
  nothing.
- Left-click, right-click and wheel keep their current meanings. In particular,
  right-click on volume still toggles mute, wheel still changes volume by 5 %,
  left-click still opens the planned module card, and the bar drag is still
  left-button only.
- A middle-click that opens or closes another popup follows the existing
  one-popup-at-a-time rule. This feature adds no new popup.

There is no double-click, no keyboard shortcut and no modifier in this feature.

## Persistence

Store the text state as `settings.textModules` in
`${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json`:

```json
{
  "version": 1,
  "settings": {
    "aiProvider": "opencode-go",
    "textModules": ["cpu", "battery"]
  },
  "modules": []
}
```

- The value is an array of module ids, not positions, so a layout reorder does
  not change which modules show text.
- Missing, empty or absent means icon mode for all six modules.
- Unknown ids are ignored on read and dropped on the next write.
- Duplicate ids collapse to one.
- A non-array value is ignored with one log line; the bar stays in icon mode.
- The Phase 13 layout editor writes the file on a settled layout change and must
  preserve `settings.textModules` along with `settings.aiProvider`.
- Write the field on the toggle that changes it, using the same temp-file plus
  rename rule as the layout editor. Do not add a second config file.
- A failed write keeps the in-memory state for the session and logs once; the
  next successful write persists it.

The three AI usage, wallpaper and icon features share this one file. Wallpaper
selection is not persisted in v1, so it adds no settings key.

## Interaction with existing behaviour

| Input | Unchanged behaviour |
|---|---|
| Left-click on cpu / memory / disk | no module action today; the Phase 10 card, when present, still opens |
| Left-click on wifi | no action today; the Phase 10.1 menu, when present, still opens |
| Left-click on volume | reserved for the Phase 10.2 volume card; still not an icon toggle |
| Left-click on battery | opens the power-profile popup |
| Right-click on volume | toggles mute |
| Wheel on volume | 5 % per notch, wheel up louder |
| Left-hold on empty background | drags the bar top/bottom |
| Right-click on empty background | opens the Phase 13 layout editor |
| Middle-click on empty background | opens the Phase 12 wallpaper picker |
| Middle-click on any other module | does nothing |

The six icon hit boxes are not part of `Bar.DragAllowed`; like the rest of the
right-side chain they never start a bar drag.

## Failure and recovery

| Failure | Behaviour |
|---|---|
| Glyph absent from the installed font | One error row/log; that module stays in text mode. |
| `settings.textModules` missing | All six stay in icon mode. |
| Unknown id | Ignored; dropped on the next write. |
| `settings` not an object | Treated as empty with one log line; icon mode. |
| Write fails | Keep in-memory state, log once, retry on the next toggle. |
| Module hidden by the layout editor | Its id may stay in the file; see open questions. |

The feature never stops the bar and never changes a module's data source. CPU,
memory, disk, wifi, volume and battery keep sampling or listening exactly as
before; only the drawn representation changes.

## Scope boundary

In scope: six module hit boxes, a middle-click toggle, one Nerd Font glyph per
module state, `settings.textModules`, and preservation of the state by the layout
editor.

Out of scope, deliberately:

- icons for workspaces, media, recording, nix update, clock, tray or AI usage;
- custom icon packs, user-chosen codepoints, colour or size controls;
- replacing the text in `wifi <ssid>` with a shorter label, or changing any
  module's text format;
- a global "all icons" toggle or a keyboard shortcut;
- animation, morphing or a cross-fade between text and icon;
- a second config file, per-output state or per-workspace state;
- a rasteriser or image assets.

## Open questions

- **Codepoint availability:** every glyph above must be present in the installed
  CaskaydiaCove Nerd Font. Verify with `fc-match`/FreeType before implementation;
  if one is missing, ask the owner for a replacement rather than silently
  substituting.
- **Hidden and re-enabled modules:** if a module is in text mode and the Phase 13
  editor hides it, should it return as text when re-enabled, or as an icon?
  Proposed: keep the id in `settings.textModules`, so it returns as text. The
  editor preserves the key either way.
- **Mixed widths:** the right chain reflows when a module changes width, because
  the icon is not the same advance as the text. The 14 px gap stays constant.
  Should a module reserve its text width to keep the chain perfectly still? That
  would leave a visible gap around a narrow glyph, so it is not proposed.
- **Wi-Fi label:** the icon replaces the whole `wifi <ssid>` label, including the
  SSID. Is that the owner's intent, or should the SSID remain visible next to the
  icon? The request says icon instead of text, so the proposed default is icon
  only.
- **Muted volume:** the mute glyph `U+F075F` is the icon-mode mute state; text
  mode keeps `vol muted`. No separate muted colour is added.

## References

- `docs/research/phase-12-14-references.md` - glyph table, Tide and Noctalia
  sources, and the current `Bar` hit-box facts
- `docs/decisions/0002-module-layout-editor.md` - Phase 13, which owns the file
  and must preserve both settings keys
- `docs/decisions/0004-wallpaper-picker.md` - Phase 12, which owns the
  empty-background middle-click
- `AGENTS.md` - layout, gestures, font and one-config rules
- `PROGRESS.md` - decision log and known issues
