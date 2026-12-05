# 0005. Icon/text toggle

| | |
|---|---|
| Status | Implemented 2026-11-27, AI added 2026-11-28, GitHub added 2026-12-05 on PR #74: icons are the default and ten modules toggle to text |
| Date | 2026-11-09 |
| Phase | 14, implemented 2026-11-27 before 10.9 and the Phase 13 layout editor |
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

The shipped scope widened to eight modules on 2026-11-27, to nine when AI
usage gained the toggle on 2026-11-28, and to ten when GitHub joined on PR #74
(2026-12-05); the phase landed before 10.9 and the layout editor.

The feature was designed only at this point. This section records the 2026-11-09
proposal; the implementation note below and the Decision section carry the
shipped scope.

## Superseding change, 2026-11-12

The owner made the icon labels the default: cpu, memory and disk now draw their
glyph plus their value, and wifi, volume and battery draw only a state glyph
with no number. `internal/modules` is the implementation. Text is no longer the
default; it is the per-module fallback and the Phase 14 toggle state. The state
key becomes `settings.textModules`, default `[]` = icons, listing the modules
that show their text label. Everything else in this record (the original six
modules, the intermediate six-module scope, middle-click on press, the separate
hit boxes, no change to left-click, right-click, wheel or the bar drag, and the
failure rules) still applies with "text" and "icon" swapped. The 2026-11-27 note
widens the scope to eight modules on 2026-11-27, nine on 2026-11-28 and ten when
GitHub joined on PR #74. The
Wi-Fi/volume/battery codepoint families are recorded in `AGENTS.md` and
`PROGRESS.md`; the earlier fixed-glyph list in this record is superseded.

## Implementation note, 2026-11-27, AI added 2026-11-28

Phase 14 landed on `phase-14-text-toggle`. The final scope is ten modules, not
the six in this record: cpu, memory, disk, ai, github, bluetooth, wifi, volume,
battery and nix. GitHub joined on PR #74 (2026-12-05) as the tenth. Bluetooth and nix already had short text labels as their missing-glyph
fallback, so they were included rather than left as the only modules with a
text form and no toggle; AI joined once it had a stable short label.

Labels: `cpu 11%`, `mem 5.6gb`, `disk 55%`, `ai 4%` / `ai --` (only the `ai`
token takes the long-horizon zone: warning `#7a8b6e` at >= 75 % and < 92 %,
critical `#d08a8a` at >= 92 %, value `#d0d0d0`), `gh 6` / `gh 0` (dim, same as
the icon) / `gh --`, `wifi <ssid>` / `eth <ifname>` /
`wifi --`, `vol 85%` / `vol muted` / `vol --`, `bat 79%` / `bat --`,
`bt <kind>` (`bt buds`, `bt phones`, `bt speaker`, `bt pad`, `bt kb`,
`bt mouse`, `bt phone`, `bt pc`, plain `bt` when off, none or unknown, `bt N` for multiple
connected) and `nix 8d` / `nix ?` in the existing ok/warning/critical colours.
Bluetooth full names and battery stay card-only. Icons remain the default for the
eight icon modules (cpu, memory, disk, ai, wifi, volume, battery, bluetooth) and
nix keeps its `❄` glyph; the missing-glyph fallback is unchanged.

Persistence is `settings.textModules` in the same `layout.json`, in canonical
order (cpu, memory, disk, ai, wifi, volume, battery, bluetooth, nix). Absent or `[]`
means icons, unknown ids are dropped, and `settings.mediaPlayer` and unknown keys
are preserved. One package-level settings mutex prevents lost updates between the
media and text writers, and writes are temp+rename off the dispatch with a
sequence guard so a rapid double-click cannot leave an older list on disk. The
empty list is omitted from the file; absent and `[]` read the same.

Middle-click on press only, inside those ten boxes and nowhere else: workspaces,
media, recording and clock gain no middle-click; the tray group has its own
middle-click normal/drawer mode toggle, the AI card still opens on
left-click, and the empty background keeps the Phase 12 wallpaper trigger.
Bluetooth left-click still opens its card and nix left/right stay actionless;
left-click, right-click, wheel and the bar drag keep their existing behaviour.
Every output shares the state.

This resolves the open questions above: every codepoint was verified, a hidden
module keeps its id, the chain reflows when a label changes width, the Wi-Fi icon
replaces the SSID while text mode restores `wifi <ssid>`, and muted text stays
`vol muted` with no separate colour.

## Decision

Add a per-module text mode for the toggle modules (six in the original decision,
ten shipped: cpu, memory, disk, ai, github, bluetooth, wifi, volume, battery and
nix)
whose default is the icon. Middle-click on press, inside that module's own hit box,
swaps the module between its icon and its existing text label. The state is
stored as `settings.textModules` in the same `layout.json` as the Phase 13
layout, so it survives a restart and a layout rewrite. Icons are the default.

The mode swaps only the drawn content of that module. Section, order, colour,
font size and module action stay the same.

## The ten modules

| Module | Layout id | Text today | Icon | Codepoint |
|---|---|---|---|---|
| CPU | `cpu` | `cpu 11%` | chip / memory chip | `U+F061A` |
| Memory | `memory` | `mem 5.6gb` | memory | `U+F035B` |
| Disk | `disk` | `disk 55%` | database | `U+F01BC` |
| AI usage | `ai` | `ai 4%`, `ai --` | robot | `U+F16A3` |
| GitHub | `github` | `gh 6`, `gh 0`, `gh --` | GitHub mark | `U+F09B` |
| Wi-Fi | `wifi` | `wifi <ssid>`, `eth <ifname>`, `wifi --` | five-step strength array / restricted / off | `U+F092F` / `U+F091F` / `U+F0922` / `U+F0925` / `U+F0928` / `U+F0929` / `U+F092E` |
| Volume | `volume` | `vol 85%`, `vol muted`, `vol --` | low / medium / high / mute | `U+F026` / `U+F027` / `U+F028` / `U+F075F` |
| Battery | `battery` | `bat 79%`, `bat --` | ten-step vertical array / charging | `U+F007A`-`U+F0082` / `U+F0079` / `U+F0085` / charging array |
| Bluetooth | `bluetooth` | `bt <kind>` | off / on / connected | `U+F00B2` / `U+F00AF` / `U+F00B1` |
| Nix update | `nix` | `nix 8d`, `nix ?` | Nix logo | `U+F2DC` |

These are Nerd Font private-use codepoints, chosen because the existing
CaskaydiaCove fallback already draws `❄` and the recording glyph. Tide's
`IslandSystemState.qml` uses the same family of glyphs; the table above is the
live set, and the earlier `U+F1C0`/`U+F1EB`/`U+F057E`/`U+F244` values are
superseded. Noctalia's Tabler alternatives exist, but using them would add a
second icon font or rasterised assets; this feature adds neither.

Charging uses the charging array and keeps the existing `#8fa3ad` rule; the
ten-step vertical array covers the resting levels, so there is no separate flash
glyph.

Every codepoint must be checked in the installed CaskaydiaCove Nerd Font before
implementation. If a glyph is missing, the phase stops and asks the owner rather
than drawing a blank or substituting a different icon set.

## Drawing

Icons use the same fallback and 12 px size as the Nix glyph. No rasteriser, image
asset, new font, icon package or new Go dependency is added.

- Draw the glyph in the module's normal text colour, except for the existing
  rules: CPU critical `#d08a8a` (the readable danger tone, later shared with
  every critical state), charging `#8fa3ad`.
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

Middle-click on press only, inside the ten module boxes. The bar already acts on
press for the battery, volume and recording modules; the icon toggle follows that
rule and needs no release path, no long-press threshold and no timer.

- Add ten separate per-module hit boxes. The current `Bar` has one combined module
  box plus the battery, volume, recording and media boxes, so the boxes do not
  exist yet.
- Each box covers only its own module's text or glyph plus the existing padding.
  A middle-click between modules or on empty background must not toggle anything.
- Middle-click on empty background is the Phase 12 wallpaper trigger. Middle-click
  on workspaces, media, recording, clock or the tray group's mode toggle does
  nothing to a module label; the AI module
  toggles its text label and its card still opens on left-click.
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
    "mediaPlayer": "mpd",
    "textModules": ["cpu", "battery"]
  },
  "modules": []
}
```

- The value is an array of module ids, not positions, so a layout reorder does
  not change which modules show text.
- Missing, empty or absent means icon mode for all ten modules.
- Unknown ids are ignored on read and dropped on the next write.
- Duplicate ids collapse to one.
- A non-array value is ignored with one log line; the bar stays in icon mode.
- The Phase 13 layout editor writes the file on a settled layout change and must
  preserve `settings.textModules` along with `settings.mediaPlayer`. The AI usage
  module is read-only and adds no settings key.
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

The ten icon hit boxes are not part of `Bar.DragAllowed`; like the rest of the
right-side chain they never start a bar drag.

## Failure and recovery

| Failure | Behaviour |
|---|---|
| Glyph absent from the installed font | One error row/log; that module stays in text mode. |
| `settings.textModules` missing | All ten stay in icon mode. |
| Unknown id | Ignored; dropped on the next write. |
| `settings` not an object | Treated as empty with one log line; icon mode. |
| Write fails | Keep in-memory state, log once, retry on the next toggle. |
| Module hidden by the layout editor | Its id may stay in the file; see open questions. |

The feature never stops the bar and never changes a module's data source. CPU,
memory, disk, wifi, volume and battery keep sampling or listening exactly as
before; only the drawn representation changes.

## Scope boundary

In scope: ten module hit boxes, a middle-click toggle, one Nerd Font glyph per
module state, `settings.textModules`, and preservation of the state by the layout
editor.

Out of scope, deliberately:

- icons for workspaces, media, recording, clock or tray;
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
