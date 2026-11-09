# 0006. Workspace active-highlight motion

| | |
|---|---|
| Status | Planned, Phase 10.11 |
| Date | 2026-11-09 |
| Phase | 10.11, the last item in the Phase 10 menu and animation work |
| Inputs | Owner request (2026-11-09), `docs/research/phase-12-14-references.md`, `PROGRESS.md` performance ledger, `internal/modules/workspaces.go`, `internal/render`, `internal/theme` |

## Context

The active workspace is a fixed 16 px wide, full-height `#333333` block with the
label in `#a0a0a0`; inactive labels are `#505050` with no background. The block
does not move and has no transition.

The owner asked for a small, tasteful active-workspace highlight animation or a
slightly wider active block, still minimal and matching the bar. It is a later
polish item inside Phase 10, after the per-module menus.

The relevant precedents:

- Noctalia animates a workspace pill's width and opacity over 200 ms
  `EaseOutCubic` on a structural change, with an active width about 2.2× the
  inactive width.
- Tide slides a workspace label over 300 ms `InOutQuad`.
- Obar has no easing helper in `internal/render` today. niri coalesces workspace
  bursts in `internal/niri/niri.go`, so a burst must not become an animation
  storm.

The feature is designed only. This decision records the options, the chosen
motion and the performance rule. No code exists for it yet.

## Options

### Option 1: static wider active block

Grow the active block from 16 px to 20 px, with no animation. The label stays
centred by measurement and the neighbouring cells shift by the width change.

- Cost: zero animation cost, no timer and no frame loop.
- Risk: the right of the workspace section moves by 4 px, and the centred media
  label is recomputed from the new `workspaceRight`.
- This is the safest option and the fallback if the performance ledger must not
  move.

### Option 2: animated width plus label opacity

Animate the active block from 16 px to 20 px and the label opacity over 140 ms
`EaseOutCubic`, but only when the active workspace changes.

- Cost: a short frame loop while switching, no idle cost.
- Risk: the width change shifts the neighbouring cells and the media centre on
  every switch. That is visible movement in a bar whose right chain is otherwise
  pinned.
- Not chosen.

### Option 3: opacity plus a 1 px horizontal settle

On a switch only, fade the active label from 0.6 to 1.0 over 120 ms
`EaseOutCubic` and add a 1 px horizontal settle. The 16 px cell width and the
full-height block do not change, so the layout does not move.

- Cost: a short 120 ms repaint burst while switching, no idle cost.
- Risk: low. The 1 px settle is small enough to read as a nudge, not a layout
  change.
- Chosen as the default.

## Decision

The Phase 10.11 default is option 3: a 120 ms `EaseOutCubic` opacity fade from
0.6 to 1.0 on the active label, plus a 1 px horizontal settle, triggered only by
an actual active-workspace change. The 16 px cell and the full-height `#333333`
block stay as they are.

Option 1, a static 16→20 px block, is the fallback if measurement shows the
120 ms animation moves the performance ledger or if the owner prefers a wider
block with no motion. Option 2 is rejected because it shifts the neighbouring
cells and the media centre on every switch.

## Trigger and timing

- Start only when niri reports a different active workspace. A repaint of the same
  workspace, a window open/close or an unrelated niri event does not animate.
- Coalesce bursts: niri already coalesces workspace events, and the animation
  must not queue one run per event. A newer switch takes over the current run.
- The active block moves to the new cell immediately; only the label's opacity and
  1 px settle animate. There is no sliding block between cells.
- Duration 120 ms, easing `EaseOutCubic`. These values belong in the Phase 10
  shared duration/easing table, not in a second constants block.
- On an edge change or output recreate, draw the settled state; do not replay the
  animation.
- No animation on startup, on resume, while idle or on every niri burst.

## Performance rule

The idle contract does not change: a settled bar has no animation timer, no frame
loop and no redraw. The 120 ms loop runs only while a switch is being drawn and
then stops.

After implementation, measure idle RSS and idle CPU as usual and add a ledger row.
The relevant comparison is not only idle cost but a workspace-switch burst: the
animation must not leave a timer armed or keep repainting after the settle. If the
measurement or the owner's preference says the ledger must not move at all, take
option 1 (no animation) instead of adding a lower-cost variant.

Option 3 is chosen specifically because it does not change the cell width. Option
2, and to a lesser extent option 1, move `workspaceRight` and therefore the media
centre; the known issue is recorded in `PROGRESS.md`.

## Scope boundary

In scope: one active-label fade, one 1 px settle, one switch trigger, timing in the
shared Phase 10 table, and a ledger row.

Out of scope:

- sliding blocks, morphing pills, spring physics or a moving highlight between
  cells;
- width animation or a 2.2× active pill (the Noctalia model);
- per-window or per-output workspace animations;
- a persistent animation setting or config key;
- animation while idle, on startup, on resume or on unrelated niri events;
- changing the workspace cell height, colours or font.

## Open questions

- Does the 1 px settle read as intentional at 1x scale, or should it be 0 px with
  the opacity fade alone? Test live before keeping it.
- Should the inactive labels also fade slightly when the active cell changes, or
  only the active label? The proposed default is active label only, to keep the
  repaint surface small.
- If the owner later wants a wider active block, is the 20 px option 1 width the
  right step, or should it match Noctalia's 2.2× ratio? This decision keeps 16 px
  in option 3 and uses 20 px only in fallback option 1.

## References

- `docs/research/phase-12-14-references.md` - Noctalia and Tide citations and the
  current workspace code facts
- `docs/research/phase-10-menu-references.md` - Phase 10 palette and motion
- `docs/decisions/0001-stack.md` - low-cost, no-toolkit constraints
- `internal/modules/workspaces.go` - current fixed-width drawing
- `internal/render` - where the easing helper would live
- `PROGRESS.md` - performance ledger and known issues
