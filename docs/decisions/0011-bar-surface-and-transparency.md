# 0011 - Bar surface and transparency

Status: implemented in Phase 10.4b. `internal/theme` carries the Graphite
tokens, `internal/menu` draws every card on that surface and slides it out of
the bar, and `internal/bar` holds the one 0.8/1.0 plate alpha with its
double-click. `AGENTS.md` describes the live values. Two deliberate departures
from the design text below are recorded at the end ("What shipped"): every card
keeps one 4 px outer radius (media included) with a square bar side and square
inner elements, and the prompt's compact card is content-height rather than a
fixed panel.

## Context

`#121212` is an 18.7:1 edge against a bright wallpaper, so the bar reads as a
black slab laid over the desktop rather than part of the session. The cards have
the opposite problem: the card is 1.06:1 from the bar, hover is 1.14:1 from the
card, the border 1.24:1 and the selected fill 1.36:1, so a card has no visible
structure and the critical `#6B3A3A` sits at 2.0:1, which is decoration rather
than a warning. The measurements and the four candidate palettes are in
`docs/research/bar-colors.md`.

Phase 10.4b is the shared design-system pass over Wi-Fi, audio, battery, tray and
media. It is the right place to change the surface once for every card instead of
styling each menu again.

## Decision 1: Graphite is the bar, menu and card base

Adopt the Graphite palette for the bar plate, the menu and every card:

| Role | Existing token(s) | Value |
|---|---|---|
| Bar plate | `BarBackground` | `#1A1B1E` |
| Card surface | `MenuBackground` | `#1A1B1E`, the same value as the plate |
| Border and divider | `MenuDivider`, which also draws the 1 px card edge | `#33373C` |
| Primary text | `MenuForeground`, `ModuleForeground`, `ClockForeground`, `BatteryForeground`, `VolumeForeground`, `MediaForeground` | `#D0D0D0` |
| Secondary text | `MenuSecondaryForeground` | `#9DA0A4` |
| Hover fill | `MenuHoverBackground` | `#26292D` |
| Selected fill | `MenuSelectedBackground`, `WorkspaceActiveBackground` | `#333333` |
| Critical text | `CPUCriticalForeground`, `NetworkDisconnectedForeground`, `NixUpdateCriticalForeground`, `MenuCriticalForeground`, `RecordingForeground` | `#B37070` |
| Elevated surface | new token, only if a control needs it | `#222428` |

- `MenuBackground` becomes exactly the bar value. The card is separated from the
  bar by its 1 px `#33373C` border, not by a different fill, which is what makes
  the bar and its cards read as one surface.
- Text, tray icons and the 1 px borders keep full opacity. The card border is a
  full-opacity token; a translucent border over a bright wallpaper collapses to
  the same smudge the border exists to remove.
- The critical token is used by cpu at >= 92 %, nix at 14d+, `wifi --` and the
  recording dot, and by any later module such as the planned AI usage label.
  Those all draw `#6B3A3A` today; folding them into one 4.5:1 token is the point
  of the pass. If the owner wants the recording dot to stay dark, that is a
  recorded exception for that one use, not a second palette.
- No per-menu hex. A card that needs a colour the token set does not have gets a
  new named role, once, in `internal/theme`.
- `MenuScrollThumb` is not one of the eight roles: `#505050` is about a 2:1 step
  on the new plate, and whether it stays or moves to a neutral such as `#4A4F55`
  is decided from the 10.4b screenshots rather than guessed here.
- Selected `#333333` stays the active-workspace value, so the workspace block
  does not change and the palette keeps one selected value everywhere.
- The pass is presentation only. No button, action, row, label, key, value,
  order or behaviour changes; the Wi-Fi pinned block, the audio panes and the
  battery's 180 px three-row layout stay exactly as they are.

## Decision 2: Two surface tones, 0.8 and 1.0

The bar and the menus share one surface alpha. It is either `1.0` (opaque) or
`0.8` (alpha 204 of 255); there is no slider and no third step in v1.

- Applies to the bar plate and to every menu/card surface **together**, never to
  one of them alone. Text, icons, borders and dividers stay at full opacity.
- It is in memory only. It starts at `1.0` on every launch, because a machine
  without the niri rules (or with a bright wallpaper and no blur) looks worse at
  0.8 than at 1.0, and the toggle is one gesture per session. There is no
  `layout.json` setting in v1: the file belongs to the Phase 13 editor, and
  adding a field now would ship a setting before the file exists. If the owner
  wants it to stick, Phase 13 adds `settings.surfaceAlpha` next to
  `settings.aiProvider` and `settings.iconModules`.
- Construction is one alpha per surface, applied once: compose the background
  (plate, fills, borders) at full opacity, scale every background pixel by 0.8
  in premultiplied ARGB8888, then draw text and icons opaque. Fills must not be
  drawn as separate translucent rectangles over an already translucent plate;
  that stacks to an effective alpha near 0.96 and leaves a selected row looking
  like an opaque patch on a see-through card.
- Toggling repaints every bar and any open card immediately, so an open card
  never sits at the old alpha.

### The gesture

Double left-click on empty bar background toggles between 0.8 and 1.0.

- Only the regions that already arm the bar drag can toggle: empty background
  between the workspace cells, the media label and the right-side chain. The
  workspace cells, the whole right-side chain, the media hit box and the
  battery, volume and recording boxes never toggle, exactly as they never drag.
- Detection is on release, for a plain click only: press and release with no
  drag started and no module press consumed.
- The first plain click records a timestamp and a point per bar. The next plain
  click within 300 ms and within 6 px (Manhattan) of that point toggles and
  clears the record; any other click replaces it. Expiry is evaluated at the
  next click, so **no timer is armed at all** and an idle bar gains no wakeup.
- Cancelled by anything that makes the second click something other than a plain
  click: a drag starting (200 ms hold or 4 px of movement), a module press, an
  edge change, bar teardown, and Escape while a drag owns the keyboard. A
  slow double-click whose second press becomes a drag therefore toggles
  nothing, which is the safe failure.
- The gesture changes no hit box, no module press, no drag arm and no menu
  behaviour. A single click on empty background still does nothing.

Graphite is chosen with this in mind: at 1.0 the bar is a lighter neutral strip,
at 0.8 the wallpaper passes under it. `#121212` at 0.8 would be a grey wash with
no edge.

## Decision 3: niri blurs the surfaces, by rule

Obar has no `ext-background-effect` client and adds none in 10.4b, so the
compositor must be told to blur. niri 26.04 supports `background-effect` inside
`layer-rule` (since 26.04); the owner's global `blur { passes 3; offset 2.0;
noise 0.03; saturation 1.0 }` already applies to any effect niri is asked to
draw.

Required rules in the owner's `~/.config/niri/config.kdl`:

```kdl
layer-rule {
    match namespace="^obar$"
    background-effect {
        blur true
        xray true
    }
}

layer-rule {
    match namespace="^obar-menu$"
    background-effect {
        blur true
        xray false
    }
}
```

- The namespaces are the ones the code already uses: `obar` for the bar and
  `obar-menu` for the popup. The outside-click catcher is a full-output
  transparent surface named `obar-menu-catcher`; it must never match a blur
  rule, which is why both matches are anchored. An unanchored `obar` match or an
  `obar-menu` prefix match would blur the whole output while a card is open.
- `xray true` on the bar blurs the wallpaper only: niri computes it once and
  reuses it, so a window scrolling under the bar costs no blur work. This is the
  efficient path and the correct one for a bar that sits over windows.
- `xray false` on the menu blurs everything behind the card, which is what the
  card is for. It is the experimental path in niri 26.04: non-xray effects can
  disappear during window open/close animations and while dragging a window, and
  they cost more because niri recomputes them when what is underneath changes.
- Never use the `layer-rule` `opacity` property for this. It applies to the
  whole surface, so it fades text and icons along with the plate, and it stacks
  on top of the client-side alpha, which double-fades the bar.
- These are compositor settings, not obar settings. Obar does not read, write or
  validate the owner's niri config, and a machine without the rules still runs
  the bar.

**Without a rule**, 0.8 alpha composites straight over the wallpaper with no
blur: readable over a dark image, a milky low-contrast wash over a bright one.
That is the documented behaviour, not a bug. The toggle defaults to 1.0, so a
machine without the rules sees exactly today's opaque bar until someone
double-clicks it.

## Decision 4: menus slide out of the bar

Every menu opens as a full-size card that translates out from behind the bar,
and closes by reversing the same path. This replaces the Phase 10.0 module-origin
grow for every menu.

- Direction is the bar-normal axis: a bottom bar's card rises from behind the bar
  into place, a top bar's card drops in from above. The clicked module still
  anchors the card horizontally; only the vertical travel changes.
- The card is always its final size. There is no 4 px-sliver start, no scale-up,
  no pill growth and no width or height animation.
- Implementation shape: the popup surface keeps its final size and position, the
  card rect is drawn at an offset of up to its own height on the seam axis and
  translated to zero, and the surface edge at the bar does the clipping, so the
  card is revealed from the seam outward. A 1 px sliver stays visible on the
  first frame so a fully transparent buffer cannot be culled, which is the bug
  10.1 hit when the card froze invisible.
- Keep the existing frame-callback scheduling: 240 ms `EaseOutQuint` open,
  160 ms `EaseInOutQuad` close, and the 50 ms/140 ms content fade. Drop the
  content fade only if the screenshots show it fighting the slide. A closed menu
  still owns no frame callback and no timer.
- The battery card, the Wi-Fi pinned current block and the audio panes keep their
  layout and paddings; only the entrance changes, so the slide cannot become a
  layout change by accident.

## Risks

- **Bright wallpaper lowers contrast at 0.8.** Secondary falls to 4.3:1 over a
  near-white region (4.7:1 over a light or mid wallpaper, 6.5:1 opaque) and
  critical falls to 2.4:1 (3.5:1 over mid-grey, 4.5:1 opaque). Primary stays
  above 5.8:1. The fallback is 0.85 alpha, which puts secondary at or above
  4.9:1 on every wallpaper measured; it is a one-constant change if the owner
  finds 0.8 too soft. Critical remains the weakest role under alpha at any
  setting above 1.0, and it is a rare state.
- **Active and selected fills composite near opaque at 0.8.** If fills are drawn
  as translucent rectangles over a translucent plate, `#333333` and the hover
  fill land at an effective alpha near 0.96 and read as opaque patches on a
  see-through card. The one-alpha construction above avoids it; the 10.4b
  screenshots must confirm that a selected row and a hover row still read as
  part of the plate, and a selected row keeps a second cue (primary text or a
  tick) either way.
- **Menu/bar seam.** The card is flush with the bar's inner edge, so the two
  translucent surfaces meet with only a 1 px opaque border between them, and the
  bar's blur (wallpaper only) is not the card's blur (everything behind). If the
  join shows a brightness step, the fallback is `xray true` on `obar-menu` so
  both surfaces sample the same blurred wallpaper.
- **Blur follows the surface rect, not the drawn card.** The popup surface stays
  at the card's final size while the card is still sliding in, so the blurred
  rectangle can be visible from the first frame, up to 240 ms before the card
  covers it. Accept it if it reads as a soft edge, set `xray true` on
  `obar-menu` so the block is blurred wallpaper rather than blurred content, or
  revisit it later with `ext-background-effect` and a shaped region.
- **Non-xray is experimental.** niri can drop the menu's blur during window
  open/close animations and window drags. The card stays readable because it is
  still 0.8 over the wall, but the look is not guaranteed frame for frame.
- **A slow double-click can become a drag.** Two clicks 400 ms apart are two
  first clicks, and a second press held past 200 ms is a drag; neither toggles.
  The failure mode is a gesture that does nothing, never a bar that jumps edges
  and changes alpha at once.
- **The gesture is undiscoverable.** A double-click on empty background is not
  visible anywhere. It is acceptable for an in-memory 0.1.x toggle, and the
  Phase 13 editor is where it would become discoverable and persistent.

## Application: Phase 10.4b

After 10.4 (media card) lands, in one pass:

1. Add the Graphite tokens to `internal/theme`, point `MenuBackground` at the bar
   value, and delete every per-menu hex that duplicates a role.
2. Replace the module-origin grow with the slide in the shared card: full-size
   card, seam-axis translation, clipping at the bar edge, same durations and
   frame callbacks, no new timer.
3. Add the one-alpha surface construction and the 0.8/1.0 toggle in the bar's
   empty-background click path, reusing the existing press/release and drag-arm
   state instead of adding a second gesture recogniser.
4. Document the two niri layer rules for the owner and verify them live (the
   agent must not edit the owner's niri config).
5. Screenshot every affected menu at both tones and both edges: Wi-Fi (list,
   current block, prompt), audio (main, output picker, input picker, slider), the
   battery power-profile card, the tray menu (root and a nested page) and the
   media card, plus mid-slide frames on both edges. Look for the seam, the fill
   patches, the border disappearing at 0.8, the critical colour at 0.8 and the
   blurred block ahead of the card.
6. Run the idle measurement and compare it with the 10.3 ledger. The toggle and
   the slide add no timer, so a change there means a bug.
7. Update `AGENTS.md` from "points at this design" to the live values, then
   `PROGRESS.md`, `TODO.md` and `PIPELINE.md`.

## Alternatives considered

- `#121212` unchanged plus blur only. Rejected: the card/border/hover steps stay
  at 1.06-1.36:1, so the menus remain flat, and 0.8 over `#121212` is a grey
  wash rather than a surface.
- Soft black. Rejected: 3 % brighter than today, so it does not address the
  slab, and it gains the least from the pass.
- Warm charcoal and cool slate. Kept as documented alternates; both tie the bar
  to a wallpaper temperature and tint the existing charging and nix colours.
- A niri `layer-rule` `opacity` for the translucency. Rejected: it fades text
  and icons and stacks with client alpha.
- An `ext-background-effect` client in obar. Rejected for now: it is a new
  protocol binding and dependency to do what one owner-side rule already does,
  and it only helps on niri 26.04+.
- A `layout.json` setting for the alpha. Rejected in v1: the file is the Phase 13
  editor's, and the toggle is deliberately cheap and in memory.

## Out of scope

Rounded corners, shadows, glass or noise inside obar, per-module transparency,
an opacity slider, accent-keyed themes, `settings.surfaceAlpha` before Phase 13,
and any change to module hit boxes, module press order, rows, actions or the drag
gesture. The motion timings stay as they are; only the open/close geometry
changes, in Decision 4.

## What shipped

- **Palette.** `BarBackground` and `MenuBackground` are both `#1A1B1E`; the old
  `#181818`, `#2A2A2A`, `#242424`, `#8A8A8A` and `#6B3A3A` are gone.
  `MenuElevatedSurface #222428` is live as the password field and the missing
  cover well. `MenuScrollThumb` stayed `#505050`: on the new plate it reads as a
  thumb without competing with the border.
- **Corners.** Every card, media included, uses one small 4 px radius on the
  screen-facing corners and stays square and borderless on the bar side. Inner
  elements are square by owner direction: rows, panes, the password field and
  the cover art carry 0 radius and at most a 1 px `#33373C` border. The outer
  card draws its edge with analytic 8x8 coverage and a one-pixel sampled band;
  the corner ink area is within 1 % of the analytic rounded rectangle and the
  corner tests reject a hard 0→255 step.
- **Highlights.** One rule for every menu: a row fills only on hover. The
  selected/current row is marked by the shared check/tick, never by a
  persistent band; the Wi-Fi current connection therefore keeps its inline
  check, details and power/trash actions on the card surface, and the battery
  current profile carries the same inline check. The audio level is the simple
  6 px track and fill with no thumb.
- **Motion.** The module-origin grow is gone. The card is its final size and
  translates by its own height along the bar-normal axis; the surface edge at
  the bar clips it, so a bottom bar's card rises into place and a top bar's card
  drops in. 240 ms `EaseOutQuint` open, 160 ms `EaseInOutQuad` close, frame
  callbacks only. The content fade was dropped for the slide; a page swap still
  fades its content in over 140 ms.
- **Alpha.** One premultiplied alpha per surface, written once by
  `render.Canvas.FillSurface*`; a row fill replaces the card pixel instead of
  blending over it, so a selected row cannot stack to a near-opaque patch. The
  double-click is `bar.SurfaceClick`: plain releases only, 300 ms and 6 px
  (Manhattan) per bar, expiry at the next click, no timer, cancelled by a drag,
  a module press, an edge change and Escape. It starts at 1.0 and is not
  persisted. At 0.8 without the niri rules the wallpaper shows through
  unblurred, as documented above.
- **Layout.** Every card uses 12 px top and bottom padding, a 12 px content
  indent, a 10 px section gap, 32 px rows (46 px detail, 44 px header, 36 px
  picker/back, 34 px battery) and a 20 px icon column. `menu.CardHeight` is
  `2*MenuPadding + rows`, and a test asserts that for every card builder, so no
  card can ship with a blank band at one edge.
- **Nested pages.** Every picker and submenu starts with an icon-only
  `U+F060` back chevron in a transparent 32 px row; the tray's `‹ Back` text
  row and the audio pickers' `‹ output`/`‹ input` labels were removed. The
  focused password prompt has `cancel` instead of a back control.
- **Wi-Fi prompt.** The focused prompt is a compact sub-card at the seam, 140 px
  without an error line and 164 px with it, drawn instead of the list rather
  than over it: 14 px inset, the network name, a 36 px square 1 px bordered field
  with lock, masked text and a 24 px eye button, then `cancel`/`connect` text
  actions and the inline error. Behaviour is unchanged: keyboard focus,
  Enter/Escape, reveal, connecting state and error text.
- **Wi-Fi saved profiles (regression fix).** `savedWiFiProfiles` read the
  profile settings with `Settings.Connection.GetAll`, which only returns
  `Unsaved`/`Flags`/`Filename`/`VersionId`, so no profile was ever recognized
  and every secured network prompted. It now calls
  `Settings.Connection.GetSettings`, keeps every profile per SSID and picks the
  one whose key management matches the access point. A saved profile or an open
  network activates directly; a click on the connected network is a no-op; a
  secret failure reopens the compact prompt with its error, and any other
  failure shows `could not connect`.

