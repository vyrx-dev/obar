# 0003. AI usage bar

| | |
|---|---|
| Status | Implemented, Phase 11 (2026-11-28) |
| Date | 2026-11-09, rewritten 2026-11-28 |
| Phase | 11, after the Phase 10 menus and 10.9, before the GitHub module (11.5), the OSD (10.12), the wallpaper picker (12) and the layout editor (13) |
| Inputs | Owner request (2026-11-09), `docs/research/ai-usage-bar.md`, live `ai-usagebar` CLI 1.53.0, `AGENTS.md` Menu card palette, `docs/decisions/0002-module-layout-editor.md` |

## Context

The owner wants AI provider usage in the bar and one click card. The installed
Noctalia setup already runs the `ai-usagebar` CLI, so obar can show the same
numbers without reimplementing provider authentication or vendor APIs.

The first design proposed a two-tab card (usage and providers), a manual
provider picker and `settings.aiProvider` in `layout.json`. After the first live
card the owner replaced that with a read-only, auto-selecting design: the bar
follows the ready account whose shortest-window percentage is highest, and the card
shows every ready account with no tabs, no provider picker and no config key.
This document records the shipped design and keeps the earlier plan only as the
reason it was superseded.

## Decision

Add a read-only AI usage module to the right chain, after `disk` and before
bluetooth (the planned GitHub module goes between AI usage and bluetooth). It
shells out to the existing `ai-usagebar` CLI, shows the auto-active account's
highest shortest-window percentage in the bar, and opens one in-bar card on
left-click.

There is no manual selection and no persisted AI setting. `internal/aiusage`
reads only `ai-usagebar usage --json`; `vendors --json` is no longer called and
the provider list is not a UI concept.

The module is optional. If the CLI is missing, the bar draws `ai --` and the
card shows a short unavailable state. Neither the module nor its tests read
provider credentials, call a vendor endpoint, or mutate the CLI's configuration.

## UX

### Bar label

- Placement: right chain after `disk`, before bluetooth/GitHub.
- Glyph: the Omarchy `md-robot_excited` glyph `U+F16A3` at the shared 13 px
  CaskaydiaCove icon face, verified in the installed 3.5.0 font.
- Text: the glyph plus the auto-active account's shortest positive-window
  percent, for example `4%` (rolling 5 h even when monthly is 65 %; the first
  metric when no positive `window_secs` exists). The value is 12 px and always
  `#d0d0d0`. Only the glyph takes the account's long-horizon zone, from its
  highest-percent metric with no positive `window_secs`: warning `#7a8b6e` at
  >= 75 % and < 92 %, critical `#d08a8a` at >= 92 %, normal `#d0d0d0` below that
  or when no such metric exists. The number never takes the zone tone, so the
  colour is not read as describing the 5 h value beside it.
- Fallback: `ai 4%` when the glyph is missing, with the same zone on the `ai`
  token only; `ai --` before the first successful read or without the CLI
  (plain text, no glyph).
- No provider name, no number beyond the percent and no second value.
- Left-click opens the card. Middle and right do nothing and the module gains no
  text toggle. Its hit box is part of the no-drag set.

### Auto-active account

The active account is computed from the report on each read:

- only entries with status `ready` and at least one metric are eligible;
- the account's displayed percentage is its shortest positive `window_secs`
  metric percent, clamped to 0-100; when no metric has a positive window, the
  first metric is used;
- the highest of those percentages wins; a tie keeps the earlier account in
  report order;
- the bar therefore never shows a monthly figure that is higher than the
  account's rolling 5 h figure;
- the bar glyph's zone comes from the account's long-horizon metric: the
  highest-percent metric with no positive `window_secs` (the live monthly shape),
  or no zone when every metric has a real window. This keeps the colour off the
  number it sits beside.

This follows the Omarchy reference: its agents bar widget draws one glyph with no
percentage and lights that glyph when the fullest limit window is at or above
90 %, so the bar state is a single long-horizon alarm rather than a recolour of
a displayed number. obar keeps two zones (75 % warning, 92 % critical) and
applies them to the glyph only.

There is no manual selection, no tab strip, no providers page, no
`settings.aiProvider` and no `-ai-provider` flag. The card marks the active
account with one dot; it draws no `on bar` label and no animation.

### Card

The card opens against the bar's inner edge, above a bottom bar or below a top
bar, using the Phase 10 placement, slide and outside-click/Escape rules. One
popup is open at a time.

- Width 460 px, capped at 640 px. One `#121212` surface, square, 1 px `#2a2a2a`
  border on the screen-facing edges only, and the shared 10 px bar-side band.
- No card header, no title and no tabs.
- One square `#202020` box per ready account, with a 1 px `#2a2a2a` border,
  inset 12 px from the card edges, 12 px between boxes and 14 px above the
  footer. Inside a box: 16 px top padding, a 28 px account line, a 12 px gap,
  34 px per metric and 14 px bottom padding, so the box is 70 + 34n px tall
  (104 px for one metric, 138 px for two, 172 px for three), with the 12 px box inset plus its 1 px border putting text
  13 px inside the border, 26-434 px from the card edge. The interior is `#202020`, not the card surface, and
  there is no divider row.
- Account line, 28 px: the resolved name at 13 px semibold `#d0d0d0`; an
  optional plan subtitle at 11 px regular `#8a8a8a` after a 6 px gap. The plan is
  drawn only when it adds information, using general normalised comparison (case,
  punctuation and spacing ignored; an equal plan, a plan contained in the name,
  a name contained in the plan, or the same words reordered are all dropped).
  No provider-specific branch exists.
- A leading provider mark sits at the text edge with the name 6 px after its
  advance. Antigravity uses its official flat IDE mark, embedded as an SVG,
  recoloured to `#d0d0d0` and rasterised once per output scale at the 13 px icon
  size; every other brand keeps the rune glyph (`U+EC81`, `U+EC82`, `U+F121`,
  robot `U+F16A3`). A failed rasterisation falls back to the robot and logs
  once. The mark is © Google LLC, used only to identify the provider and not
  covered by Obar's MIT licence (see `NOTICE`).
- The auto-active account carries one 6 px `#7a8b6e` dot at the right text edge.
- Metric rows, 34 px each: a 16 px label/countdown/percent line, an 8 px gap,
  a 6 px meter and 4 px below.
  - label 12 px regular `#a0a0a0`: `Rolling (5h)`, `Weekly (7d)`, `Monthly`, or
    the provider's own label when the window does not match. When an account
    reports two or more model-pool labels reused across its windows
    (Antigravity's `Gemini` and `Claude & GPT OSS`, each on the 5 h and weekly
    metrics), each pool gets one quiet 20 px heading at the box's text edge in
    11 px regular `#8a8a8a`, in first-appearance order, and its rows keep the
    normal window labels. A single-pool or generic account grows no heading, a
    label used once per window (Codex's `Codex 5h` / `Codex weekly`) is not a
    pool, and a metric with no window keeps its own label;
  - percent 13 px semibold at the right: `#d0d0d0` normal, `#7a8b6e` at >= 75 %
    and < 92 %, `#d08a8a` at >= 92 %;
  - on the same 16 px line, immediately before the percent, the countdown text at
    11 px regular `#8a8a8a`, with no icon or marker (`3h 15m`; `Mon 15:04` beyond a
    day, local `15:04` once passed). No icon, dot, `resets` prefix or extra
    burn-rate text is drawn, and an absent reset draws nothing.

  - a 6 px meter: track `#333333`, fill `#d0d0d0` normal, `#7a8b6e` at >= 75 %
    and < 92 %, `#a85a5a` at >= 92 %, with 3 px rounded ends;
  - at >= 92 % the card's percent turns `#d08a8a`; the countdown stays
    `#8a8a8a`, and the bar glyph uses `#d08a8a` too while its value stays
    `#d0d0d0`.
- Footer, 28 px: 12 px regular `#a0a0a0` text `updated … · stale`,
  middle-ellipsised; `stale` appears only when true. It also carries
  a 14 px `U+F0450` refresh glyph in its own 28 px hover box. While an
  `ai-usagebar` read is actually in flight the glyph is replaced by the shared
  270° arc (7.5 px radius, 1.8 px stroke, one turn per 850 ms, frame-driven, no
  fake minimum, no timer), resetting on the result or on close; clicking still
  starts one in-flight read.
- No 10 px text and no `#505050` appears in the card.
- Empty state: `no accounts ready` with the quiet detail
  `ai-usagebar returned no ready accounts`. Missing CLI: `ai-usagebar
  unavailable` with `check the CLI.`
- No graph, token count, daily series, model breakdown, projection, provider
  logo or album art is drawn. Schema v1 carries metrics only, so inventing a
  graph would mean deriving numbers the CLI did not report.

### Palette

The card uses the Phase 10 menu palette as the single source: `#121212` surface,
`#202020` account box, `#2a2a2a` divider/border, primary `#d0d0d0`, secondary
`#8a8a8a`, metric label `#a0a0a0`, meter track `#333333`, and the status dot
`#7a8b6e`. Every metric row, including the long-window row, applies the same
two zones to its own percent and meter fill: warning at >= 75 % and < 92 %
(`#7a8b6e`), critical at >= 92 % (`#d08a8a` text, `#a85a5a` fill), with the
countdown text staying `#8a8a8a` in every zone. The bar's
critical glyph uses the same readable `#d08a8a` (6.86:1 on `#121212`) that
every danger tone now shares; the old `#6b3a3a` sat at 2.04:1. The thresholds
are the theme constants `AIUsageWarningUsage=75` and `AIUsageCriticalUsage=92`.
Flat and dark neutral: no blue tint, no Material elevation, ripple or tonal
surfaces, no shadows.

## Data source and CLI contract

obar is a client of the `ai-usagebar` CLI, not a provider implementation.

- `ai-usagebar usage --json` returns the current report.
- One call gets a timeout of about 30 s, runs off the Wayland dispatch path, and
  is never made while another call is in flight.
- The CLI reads the user's existing credentials locally and talks to the vendor
  endpoints. obar does not read credential files, does not perform OAuth and
  makes no HTTP requests of its own.
- obar never calls `vendors`, `detect`, `auth` or `login`, and never writes the
  CLI's `[ui] primary`.

Report fields used by the bar and card (schema version 1, CLI 1.53.0 with 36
vendors on this machine):

```text
schema_version
entries[]:
  id, display_name, name, plan, status, stale, fetched_at,
  metrics[]:
    label, percent, reset_at, window_secs
```

Only numeric and label fields are drawn. Raw report JSON, raw CLI stderr and
credential paths are never rendered, logged or kept.

## Reset and percent semantics

- `reset_at` is an absolute timestamp; the card converts it to the local
  timezone and draws one compact bare countdown value:
  (`3h 15m`), `Mon 15:04` beyond 24 h, or the local time once the reset has
  passed. An absent reset draws nothing. While the card is open the value
  refreshes on the existing 2 s tick; a closed card adds no timer.
- No burn-rate comparison is derived: the row carries the provider's percent, the reset value
  and the meter only, as the Noctalia reference does.
- `window_secs` classifies the label: `<= 86400` is rolling/session/hour,
  `604800` is weekly, `2419200`-`2678400` is monthly; otherwise the provider's
  own label is used, or `Usage` when it has none. The active account uses the
  shortest positive window for its value, falling back to the first metric; the
  long-horizon zone uses the highest-percent metric with no positive
  `window_secs`, so a monthly metric that does carry a 30-day window stays a
  normal card row and does not tint the bar.
- Percent is the provider's integer quota, clamped to 0-100 for display. obar
  does not derive a used/limit pair, invent a limit or average several windows;
  each metric is its own row.
- `primary`, `short_name`, `brand`, `value`, `headline`, `severity` and
  `detail` are not decoded: the card's fixed 34 px rows keep the number, reset
  and meter, and the CLI's own amount strings would duplicate or crowd them.
  Keeping them out of the struct makes that guarantee structural.

## Refresh

No new timer and no new watch. Reuse the existing shared 2 s ticker:

- one read at startup;
- one read when the card opens, if the last successful read is at least 60 s
  old; a newer failed attempt does not make a broken CLI spawn on every open,
  the 5-minute tick owns the retry;
- every 150th tick (5 minutes);
- once on logind `PrepareForSleep(false)` after resume;
- once on the footer refresh button, which intentionally bypasses the 60 s open
  floor but not the one-in-flight guard.

The CLI's own cache TTL is 60 s and the recommended vendor poll floor is 300 s,
so 5 minutes is the safe cadence and nothing polls faster. A failed refresh
keeps the last report marked stale and retries at the normal cadence. The
refresh runs in the background, so a slow or unavailable CLI cannot stall a
repaint.

## Failure behaviour

| Failure | Behaviour |
|---|---|
| CLI not installed | `ai --` in the bar, `ai-usagebar unavailable` in the card, one log line |
| CLI exits non-zero | keep the last report marked stale and the last bar numbers; one log line per distinct failure |
| Invalid or unexpected JSON | keep the last report marked stale; one log line; never panic |
| No ready entries | `ai --`; the card shows `no accounts ready` and the footer still reports counts |
| Account stale | draw its last numbers; the footer adds `stale` |
| Vendor rate limit or network error | keep the last report, retry at 5 minutes, no tighter loop |
| Report exceeds the card cap | the shared scrollable card caps at 640 px and scrolls |

Calls are read-only, but they still count against vendor rate limits. The
5-minute cadence, the 60 s open floor and the one-in-flight guard are the
guardrails.

## Scope boundary

In scope: one optional read-only bar label, one auto-selected account, one
account/metric card, local reset display and a manual footer refresh.

Out of scope, deliberately, and removed from the earlier plan:

- two tabs, a providers page and any `vendors --json` read;
- manual provider selection, `settings.aiProvider` and `-ai-provider`;
- authentication, login, account switching or provider setup from obar;
- `detect`, `auth` or `login`, or any mutation of the CLI's configuration;
- reading credential files or making vendor HTTP/OAuth calls in Go;
- a second config file, per-provider settings or a usage database;
- historical graphs, notifications, alerts or usage history;
- a TUI, external launcher or browser hand-off;
- album art, provider logos, glyph-heavy rows or Material styling;
- polling faster than the 5-minute tick, or a timer while the card is closed;
- adding providers that the installed CLI does not report.

## Consequences

- The layout editor (Phase 13) includes an AI usage row and preserves only
  `settings.mediaPlayer` and `settings.textModules`; the AI module has no
  settings key to preserve.
- The GitHub module (11.5) sits between AI usage and bluetooth and adds no
  conflict with this module.
- The bar stays honest when the CLI is absent or a read fails: `ai --` before
  the first read, stale numbers afterwards, never a blank slot.
- The bar shows the immediate window but colours only the glyph with the
  long-horizon state, so the number and the colour never claim the same thing;
  the card keeps each metric's own zone for the detail.
- Because there is no manual choice, the bar can move to another account when
  that account's shortest-window percentage becomes the highest. This is the
  owner's chosen behaviour: the bar follows the rolling 5 h limit rather than a
  monthly figure that may be far higher, and the card shows every ready account
  with the active dot.

## References

- `docs/research/ai-usage-bar.md` - installed plugin, CLI, schema, cache,
  refresh and privacy findings
- `docs/decisions/0002-module-layout-editor.md` - the layout file this module
  does not write
- `AGENTS.md` - visual spec, Menu card palette and layout order
- `DEPENDENCIES.md` - the optional `ai-usagebar` CLI
- `PROGRESS.md` - phase order, performance ledger and decision log
- `docs/reference/phase11-ai-usage.png` - final card screenshot (460x387,
  2026-11-28): OpenCode Go active with 11/13/66 %, Codex `ChatGPT Plus` at 0/0 %,
  footer `updated 1m ago`; live geometry x=1259
  y=28 and the bar label read 4 % (rolling 5 h)
