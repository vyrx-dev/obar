# 0014 - Global surface opacity

Status: implemented on `phase-10.14-opacity` (2026-11-30), then made persistent
on `feature/persist-bar-state` (2026-12-05) as `settings.surfaceOpacity`
(`"opaque"` default, `"dim"` = 0.85): the settled double click writes it once and
startup restores it. It supersedes the
opacity idea in `0011-bar-surface-and-transparency.md` but not that document's
palette discussion, which was never applied. The shipped bar and card palette
stays the current `#121212` / `#2a2a2a` / `#333333` set from the 10.4-era menus;
this decision changes only the base-surface alpha and how it is toggled.

## Context

The bar and every card were fully opaque. The owner wants one gesture that makes
the whole product feel part of the desktop without fading any text: a double
left click on empty bar background toggles the base surface between 1.0 and 0.85
for the bar, every card, the wallpaper picker and the OSD. It works whether or
not the compositor blurs the surfaces. The choice is persisted as
`settings.surfaceOpacity` and restored on the next start.

The hard rule is no stacked translucency. If the bar plate and a selected row
were each drawn at 0.85 over the wallpaper, the row would composite near 0.98
and read as an opaque patch. Only the base fill takes the alpha; text, icons,
borders, dividers, hover/selected bands and content panels stay opaque.

## Decision

### One atomic, read at paint time

`theme.SurfaceOpacity` is one package-level `atomic.Uint32` holding 0-255; the
allowed values are `SurfaceOpacityOpaque` 255 and `SurfaceOpacityDimmed` 217
(0.85). `cmd/obar` applies the stored `settings.surfaceOpacity` at startup and
the settled double click writes it once; there is no flag. `theme.WithSurfaceOpacity` scales a fill's alpha by it. Every
surface calls that helper in its paint path, so a card, OSD or picker opened
after a toggle inherits the current value with no extra wiring.

The helper is applied to exactly four base fills:

- the bar plate in `internal/bar` (`BarBackground`), not the drag preview;
- the menu/card base in `internal/menu`, which every card and the wallpaper
  picker share;
- the OSD capsule in `internal/osd` (`OSDCapsuleBackground`);
- nothing else. Borders are drawn as separate opaque edge strips, never as a
  full-card fill that is later overpainted with a translucent base. The drag
  ghost, the click catcher and the transparent OSD surround never fade.

The compact password prompt and confirmation use the same card path, so their
`#181818` base also takes the alpha while their text and fields stay opaque.

### The gesture

Double left click on empty bar background only: the same region that arms the
bar drag (`Bar.DragAllowed` plus `drag.Press`). A module, workspace, media, tray
or clock press, a right press (layout editor), a middle press (wallpaper
picker), and any press that becomes a drag are rejected. A press consumed by
closing a card never counts.

`bar.DoubleClick` records the first plain release. The next plain release within
`SurfaceOpacityClickWindow` (350 ms) and `SurfaceOpacityClickDistance` (6 px,
Manhattan) toggles and clears the record. It arms no timer: the window is
evaluated when the next click arrives, so an idle bar gains no wakeup. Escape, a
drag start, a lost pointer grab, a bar teardown and an edge change cancel the
record. Toggling repaints every bar, every card the session has created
(`Menu.Invalidate`) and a visible OSD (`Group.Repaint`); a hidden OSD stays
hidden and keeps no buffer or timer.

### One alpha, not per-element alpha

`Canvas.Fill` and `FillRect` already premultiply before writing ARGB8888, so the
base is correct in shm. Content drawn after it is opaque and cannot stack with
the base. A selected row on a 0.85 card is still an opaque `#333333` band; the
card base around it is the only see-through area. The wallpaper preview's inner
selected gap stays the opaque card tone because it sits on an opaque preview
panel, not on the base.

### Compositor blur, owner-side only

Obar does not read, write or validate the compositor config. niri 26.04 and
Hyprland can blur the surfaces; stock Sway, labwc and river have no blur and KWin
has no xray (SwayFX can blur). The owner's rules must match the whole namespace
and never the catcher or the drag preview:

niri (`~/.config/niri/config.kdl`), all three with `xray true`:

```kdl
layer-rule { match namespace="^obar$" background-effect { blur true; xray true } }
layer-rule { match namespace="^obar-menu$" background-effect { blur true; xray true } }
layer-rule { match namespace="^obar-osd$" background-effect { blur true; xray true } }
```

Hyprland (`~/.config/hypr/hyprland.conf`), the same three with `xray 1`:

```ini
layerrule = blur, ^obar$
layerrule = xray 1, ^obar$
layerrule = ignorealpha, 0.1, ^obar$
layerrule = blur, ^obar-menu$
layerrule = xray 1, ^obar-menu$
layerrule = ignorealpha, 0.1, ^obar-menu$
layerrule = blur, ^obar-osd$
layerrule = xray 1, ^obar-osd$
layerrule = ignorealpha, 0.1, ^obar-osd$
```

`xray true`/`xray 1` on all three means obar's translucent base shows and blurs
the wallpaper only, never the windows behind it; terminal or window text cannot
bleed through the 0.85 surface. Noctalia and Omarchy deliberately use `xray
false` because they want to blur windows; obar rejects that. `xray true` also
lets the compositor blur the wallpaper once and reuse it. Do not use the
layer-rule `opacity` property: it fades text and icons too and stacks with the
client-side alpha.

Without a rule, 0.85 composites straight over whatever is behind with no blur,
so windows show through. That is the documented no-blur fallback, not a bug:
readable over a dark image, a milky low-contrast wash over a bright one. On
stock Sway, labwc and river (no blur) and KWin (no xray), 1.0 remains the honest
fallback because those compositors cannot show only the blurred wallpaper.
Because the default is 1.0, a machine with no rule looks exactly as before until
someone double-clicks it.

### Compatibility

Wallpaper-only blur (`xray`) is available on **niri 26.04 and Hyprland only**.
Stock **Sway, labwc and river have no blur**, and **KWin has blur but no xray**.
obar cannot emulate xray client-side: the client only controls its own alpha, and
the compositor decides what that alpha composites over. On those compositors the
honest fallback is to stay at **1.0 opaque**; 0.85 would show sharp windows
behind the bar, cards, picker and OSD. No wallpaper-snapshot or backdrop hack is
implemented, and none is planned unless the owner asks.

## Evidence

- `go test ./...` and `go test -race -count=1 ./...` pass. New tests cover the
  double-click state machine (toggle, slow, far, other bar, cancel), the click
  predicate (module/workspace/tray/media/clock, right, middle, non-empty), the
  atomic default and helper, the bar base alpha at 1.0/0.85, the menu base alpha
  with opaque border/selected band/bar-side edge, a card and wallpaper picker
  opened after the toggle, the OSD capsule alpha with opaque track/fill,
  `Group.Repaint` skipping hidden surfaces, and (at the time) `layout.json`
  staying byte-identical after a toggle. The 2026-12-05 persistence change
  supersedes that last point: the settled double click now writes
  `settings.surfaceOpacity` once and startup restores it.
- Live check on HDMI-A-1 (bottom bar): a synthetic double click toggles the bar
  from `#121212` (18,18,18) to the 0.85 blend (19,19,19 over the dark terminal
  window). Screenshots: `docs/reference/phase10.14-opacity-bar-1.0.png` and
  `...-bar-0.85.png`; the calendar card at both values (`...-card-*.png`); the
  wallpaper picker at both values (`...-picker-*.png`); the OSD capsule at both
  values (`...-osd-*.png`). The screenshots were taken with no compositor rule,
  so they show the documented no-blur fallback where the dark window composites
  directly; with the xray rules above the same alpha samples and blurs only the
  wallpaper, so window text cannot appear through the base. Card text stayed
  opaque and readable in every shot.
- Idle 60 s sample: 25,412 kB (24.82 MB), 0.35 % CPU, 21 ticks, 3,058 context
  switches, 18 threads, a 12,915,024 B binary and a 196.148 ms first frame. The
  gesture and repaint add no goroutine, timer or idle redraw; the thread count
  matches the OSD build.
