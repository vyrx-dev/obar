# Bar colours and surfaces

Verified on 2026-11-12 from the live `internal/theme` token values, WCAG 2.x
relative-luminance arithmetic on those hexes, the niri 26.04 wiki shipped in
`/run/current-system/sw/share/doc/niri/wiki/`, and the owner's
`~/.config/niri/config.kdl`. No code changed, no bar was started or stopped, and
no screenshot was taken for this record: every ratio below is computed, not
sampled. Applying the palette and taking the live screenshots belongs to Phase
10.4b.

Resolved 2026-11-28: every danger tone now uses the readable `#D08A8A`
(6.86:1 on `#121212`) on the bar and in every card. The `#6B3A3A` rows and
ratios below are the historical 2026-11-12 measurement that motivated the move.

Scope is the bar plate, the menu/card surface and the tokens they share. Text
colours, font size, module spacing and the workspace block are not being
redesigned; only the values that make the plate, the card and their states read
as one surface.

## 1. What is wrong today

| Role | Hex | Used by |
|---|---|---|
| Bar background | `#121212` | every bar |
| Menu/card background | `#181818` | every card (10.0 palette) |
| Border/divider | `#2A2A2A` | card border, pane borders, dividers |
| Hover fill | `#242424` | card rows |
| Selected fill | `#333333` | active workspace, current profile |
| Primary text | `#D0D0D0` | labels, row titles |
| Secondary text | `#8A8A8A` | details, subtitles |
| Critical text | `#6B3A3A` | cpu critical, nix 14d+, `wifi --` |

Measured contrast of those pairs as drawn:

| Pair | Ratio |
|---|---|
| Card `#181818` on bar `#121212` | 1.06:1 |
| Hover `#242424` on card | 1.14:1 |
| Border `#2A2A2A` on card | 1.24:1 |
| Selected `#333333` on card | 1.36:1 |
| Primary `#D0D0D0` on bar | 12.1:1 |
| Secondary `#8A8A8A` on card | 5.1:1 |
| Critical `#6B3A3A` on bar | 2.0:1 |

Two separate problems, and they need different fixes.

1. **The plate is a black slab.** `#121212` against a bright wallpaper is an
   18.7:1 hard edge in the middle of the screen. Nothing in the bar softens it:
   there is no border, no radius and no gap, so the eye reads a black rectangle
   laid over the picture rather than part of the session. Raising the value to a
   neutral `#1A1B1E` and offering 0.8 alpha with niri blur turns the edge into a
   surface the wallpaper can pass under.
2. **The card has almost no internal structure.** The card is 1.06:1 from the
   bar it attaches to, and hover, border and selected sit at 1.14/1.24/1.36:1
   from the card. Those are all below the level where a fill reads as a state:
   a full-width hover rect at 1.14:1 is a smudge, and a polite border at 1.24:1
   disappears at a glance. Worse, critical text at 2.0:1 is decoration, not a
   warning; `#6B3A3A` only reads as red because the shape of the label implies
   it.

The fix is a palette with real steps between roles, not a tint. Every surface in
the menu system is dark and neutral; adding hue warmth would only create a new
style to maintain.

## 2. Contrast facts that constrain the answer

Ratios use WCAG 2.x relative luminance. Bar text is 12 px semibold, so it is
normal-size text and 4.5:1 is the target; the large-text 3:1 allowance does not
apply. Borders and fills are neither text nor control boundaries, so the 3:1
non-text rule does not apply to them either: the requirement there is only that
the steps stay visible and in order (hover below selected, border above both),
not that any step clears a fixed threshold.

- **Primary is already fine.** `#D0D0D0` on a `#1A1B1E` plate is 11.2:1, and it
  stays above 5.8:1 even at 0.8 alpha over a near-white wallpaper. Primary never
  needs to change for contrast; it changes only if the plate's hue would tint it.
- **Secondary is the one that moves.** `#9DA0A4` on `#1A1B1E` is 6.5:1 opaque,
  a step above the old `#8A8A8A` at 5.1:1, which buys a little headroom for 0.8
  alpha. Under alpha it is the fill that is composited, not the glyph, so
  the ratio falls to 4.3:1 over a near-white wallpaper, 4.7:1 over a light or
  mid wallpaper and 4.6:1 over near-black (a darker backdrop makes the
  composited plate darker but the composited glyph darker too). In other words
  0.8 alpha cannot promise 4.5:1 for secondary on every wallpaper; 0.85 can.
- **Critical is broken today and must move.** `#6B3A3A` is 2.0:1, which is not
  readable text. `#B37070` is 4.5:1 on the new plate and still reads as a muted
  red rather than a bright alarm. Under 0.8 alpha it falls to 2.4:1 over a
  near-white wallpaper and 3.5:1 over mid-grey, so critical states are the one
  thing that alpha genuinely costs. 0.85 alpha lifts that to 2.8:1 and 3.7:1.
- **Card borders must stay opaque.** A border drawn at 0.8 alpha over a bright
  wallpaper collapses towards the wallpaper: `#33373C` at 1.44:1 against the
  card becomes roughly 1.1:1, which is the smudge the border exists to remove.
  The border, and every divider, is a full-opacity token; only the fill behind
  it follows the surface alpha.
- **Alpha does not preserve relative steps.** A fill drawn over an
  already-translucent plate composites twice inside the buffer: `#333333` at 0.8
  over a 0.8 plate ends at an effective alpha near 0.96, so a selected row looks
  like an opaque patch on a see-through card. A single alpha per surface, with
  every background pixel carrying it exactly once, is the only correct
  construction.
- **The 28 px bar height sets the scale.** A 1 px border is 3.6 % of it, so the
  edge reads as a line rather than a gradient and no radius or shadow is needed
  to separate the plate from a card.

### Alpha reference table (Graphite)

Composited over the wallpaper under the surface, text and icons at 1.0:

| Role | 1.0 (opaque) | 0.8 over near-white | 0.8 over mid-grey | 0.8 over near-black |
|---|---|---|---|---|
| Primary `#D0D0D0` | 11.2:1 | 5.8:1 | 8.7:1 | 11.7:1 |
| Secondary `#9DA0A4` | 6.5:1 | 4.3:1 | 4.7:1 | 4.6:1 |
| Critical `#B37070` | 4.5:1 | 2.4:1 | 3.5:1 | 4.7:1 |

At 0.85 alpha the worst case (near-white) becomes 7.0:1 primary, 4.9:1
secondary and 2.8:1 critical; the mid-grey case becomes 9.3:1, 5.2:1 and 3.7:1.

## 3. Four palettes

All four carry the same eight roles, keep primary, secondary and critical
within about 0.7:1 of each other, and stay neutral rather than tinted. The
choice is about the temperature of the neutral, not about legibility.

| Role | Graphite | Warm charcoal | Cool slate | Soft black |
|---|---|---|---|---|
| Bar and card surface | `#1A1B1E` | `#1C1A18` | `#181B1D` | `#151517` |
| Elevated surface (field, switch track, icon well) | `#222428` | `#242120` | `#22262A` | `#1D1D20` |
| Border and divider | `#33373C` | `#37332E` | `#32383C` | `#2B2B2E` |
| Primary text | `#D0D0D0` | `#D0D0D0` | `#D0D0D0` | `#D0D0D0` |
| Secondary text | `#9DA0A4` | `#A49C92` | `#9DA7AC` | `#99999D` |
| Hover fill | `#26292D` | `#2A2724` | `#262C30` | `#232326` |
| Selected fill | `#333333` | `#37332F` | `#323A3F` | `#303033` |
| Critical text | `#B37070` | `#B87368` | `#B47474` | `#B27272` |

Measured on its own surface:

| Palette | Primary | Secondary | Critical | Border:card | Hover:card | Selected:card |
|---|---|---|---|---|---|---|
| Graphite | 11.2:1 | 6.5:1 | 4.5:1 | 1.44:1 | 1.18:1 | 1.36:1 |
| Warm charcoal | 11.3:1 | 6.4:1 | 4.7:1 | 1.38:1 | 1.17:1 | 1.39:1 |
| Cool slate | 11.2:1 | 7.1:1 | 4.7:1 | 1.46:1 | 1.22:1 | 1.49:1 |
| Soft black | 11.8:1 | 6.4:1 | 4.8:1 | 1.29:1 | 1.16:1 | 1.39:1 |

The first three raise the plate about 8 % in luminance against `#121212`; soft
black is only 3 % brighter, which is why it barely changes the slab. What
changes the slab read is the alpha and the blur; the palette only decides which
neutral the plate is.

### Graphite (recommended)

`#1A1B1E` plate, `#222428` elevated, `#33373C` border, `#D0D0D0` primary,
`#9DA0A4` secondary, `#26292D` hover, `#333333` selected, `#B37070` critical.

A true neutral with a slight cool cast (hue about 225°, well under 10 %
saturation). It reads grey rather than blue on an IPS panel, it does not fight a
warm or a cool wallpaper, it keeps the existing `#D0D0D0` text and `#333333`
active workspace unchanged so the workspace column does not shift, and it is the
one of the four most likely to sit over both a warm and a cool wallpaper without
looking like it belongs to the other one.

### Warm charcoal

`#1C1A18` plate, `#242120` elevated, `#37332E` border, `#D0D0D0` primary,
`#A49C92` secondary, `#2A2724` hover, `#37332F` selected, `#B87368` critical.

Pleasant over warm wallpapers and wood tones, and the critical reads slightly
warmer. Two costs: it clashes with a cool or blue wallpaper, which is common in
the owner's collection, and a warm neutral next to the `#8FA3AD` charging colour
and the `#7A8B6E` nix warning makes those two look like the odd ones out. Its
border `#37332E` and selected fill `#37332F` are also effectively the same value,
so a selected row and the card's own edge cannot be told apart by brightness.
Keep it as the documented alternative rather than the default.

### Cool slate

`#181B1D` plate, `#22262A` elevated, `#32383C` border, `#D0D0D0` primary,
`#9DA7AC` secondary, `#262C30` hover, `#323A3F` selected, `#B47474` critical.

The bluest of the four and the closest to a night-sky wallpaper. It also has the
best secondary contrast (7.1:1), because the secondary carries more blue. The
risk is the same as the warm palette in reverse: over an ochre or sunset
wallpaper the whole bar reads cold and disconnected, and the blue is visible
enough on an OLED to look like a theme.

### Soft black

`#151517` plate, `#1D1D20` elevated, `#2B2B2E` border, `#D0D0D0` primary,
`#99999D` secondary, `#232326` hover, `#303033` selected, `#B27272` critical.

The safest, most conservative option: barely off the current `#121212`, so the
bar looks like today's bar with better structure. That is also its weakness. At
`#151517` it is still a black slab over a bright wallpaper, and it gains the
least from the whole exercise; it only makes sense if the owner rejects the
lighter plate itself.

## 4. What to avoid

- **Pure black** (`#000000`). Maximum slab effect, maximum banding in the blur,
  and no room left for a hover or border step below the surface.
- **Heavy blue, purple or brown.** They read as a theme rather than a neutral,
  they clash with half the wallpapers, and they tint the existing `#D0D0D0` text
  and the `#8FA3AD`/`#7A8B6E` states.
- **Accent-keyed themes.** Deriving the bar from the accent colour means the bar
  changes personality when the accent changes, every new accent needs a checked
  palette, and the critical red starts competing with the accent.
- **Gray-on-gray.** Equal-value surfaces with 1.0-1.1:1 steps, which is what the
  current card/bar/hover set already is; the fix is steps, not a different grey.
- **Palettes that need a dark wallpaper.** Anything that only looks right over a
  dark image breaks the moment the owner picks a bright one, which is exactly
  the case this pass exists for. A palette must survive both extremes at 1.0 and
  stay readable at 0.8.
- **Per-menu colours.** A card that invents its own surface value is a bug even
  if it looks fine alone; the bar and every card share one token set.

## 5. Recommendation

Adopt **Graphite** as the 0.1.x default and keep **warm charcoal** documented as
the one alternative. Graphite is the neutral that survives both wallpaper
temperatures, keeps `#D0D0D0`/`#333333` untouched, gives secondary 6.5:1 and
critical 4.5:1 opaque, and leaves the useful border and hover steps at
1.44:1/1.18:1 instead of today's 1.24:1/1.14:1. It is close enough to the
current look that the change reads as a refinement rather than a reskin, which
is what a 0.1.x fix should be.

The palette alone does not fix the slab. Pair it with the 0.8/1.0 alpha toggle
and the niri blur rules in
`docs/decisions/0011-bar-surface-and-transparency.md`; at 1.0 the bar is a
lighter neutral strip, at 0.8 the wallpaper passes under it.

## 6. Open questions for Phase 10.4b

- Whether `#222428` elevated is actually needed. Nothing in the current cards
  uses a raised surface, so it may end up as an unused token; keep it only if
  the password field, the Wi-Fi switch track or a picker well uses it.
- Whether hover should stay a fill or become a text brighten for device rows;
  the audio card already brightens text instead of filling, and 1.18:1 is a very
  small fill.
- Whether the selected fill keeps any meaning at 0.8. If it composites to a
  near-opaque patch, the selected row needs a second cue (primary-coloured text
  or a tick) and the fill becomes decoration.
- Whether the 0.8 tone survives the owner's actual wallpaper set. The maths says
  secondary lands at 4.3-4.7:1, which is readable but not generous; the fallback
  is 0.85, which keeps it at or above 4.9:1 everywhere.
