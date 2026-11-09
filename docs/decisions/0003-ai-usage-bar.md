# 0003. AI usage bar

| | |
|---|---|
| Status | Planned, Phase 11 |
| Date | 2026-11-09 |
| Phase | 11, after the Phase 10 menus and before the wallpaper picker in Phase 12 and the module layout editor in Phase 13 |
| Inputs | Owner request (2026-11-09), `docs/research/ai-usage-bar.md`, installed Noctalia plugin `felipeartur/ai-usagebar` v2.13.1, `ai-usagebar` CLI 1.47.0, `AGENTS.md` Menu card palette, `docs/decisions/0002-module-layout-editor.md` |

## Context

The owner wants AI provider usage in the bar and a click card with two tabs: a
usage view and a provider picker. The installed Noctalia setup already has an
`ai-usagebar` plugin and its CLI, so obar can show the same numbers without
reimplementing provider authentication or vendor HTTP APIs.

The bar itself must stay lightweight and readable: one short label in the right
chain, one in-bar card, no TUI, no external launcher and no new timer. The
provider choice has to survive a restart without adding a second config file.
The only approved config file is the module layout file that Phase 13 owns; Phase
11 creates it to store `settings.aiProvider`.

This decision records the UX, the data contract, the reset and refresh rules, the
persistence shape and the privacy boundaries. Implementation starts only after
Phase 10 is complete. No code exists yet.

## Decision

Add an optional AI usage module to the right chain, after `disk` and before
`wifi`. It shells out to the existing `ai-usagebar` CLI, shows the selected
provider's primary percentage in the bar, and opens a two-tab in-bar card on
left-click:

- **usage**: the selected provider's metrics, their windows and local reset
  countdowns;
- **providers**: every vendor the CLI knows, with the configured, enabled and
  failing state, and a click that selects and persists a provider.

The chosen provider is stored as `settings.aiProvider` in
`${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json`, the same file the Phase 13
layout editor owns. Phase 11 creates the field; Phase 13 preserves it.

The module is optional. If the CLI is missing, the bar draws `ai --` and the card
shows a short unavailable state. Neither the module nor its tests read provider
credentials, call a vendor endpoint, or mutate the CLI's configuration.

## UX

### Bar label

- Placement: right chain after `disk`, before `wifi`. The Phase 13 layout editor
  can move it like any other module.
- Text: the selected provider's lowercased `short_name` plus the primary metric
  percent, for example `ocg 25%`. If no provider short name is available, use
  `ai 25%`. Before the first successful read or without the CLI, draw `ai --`.
- Colour: normal `#d0d0d0`; critical `#6b3a3a` at >= 92 %. The critical rule is
  the same threshold the owner's CPU module uses.
- The label is display-only until clicked. Left-click opens the card; there is
  no scroll action and no right-click action.
- The module's hit box never starts the top/bottom bar drag, like the other
  right-chain modules.

The label is intentionally terse because it competes with `cpu`, `mem`, `disk`,
`wifi`, `vol`, `bat` and the clock. A raw provider name or a long quota string
would move the chain.

### Card

The card opens against the bar's inner edge, above a bottom bar or below a top
bar, using the Phase 10 placement and outside-click/Escape rules. One popup is
open at a time.

It has two tabs, switched by clicking the tab labels:

1. **usage** - the selected provider's report. One row per metric or window:
   - window label (`session`, `hour`, `week`, `month`, or the provider's own
     label when none of the known windows fit);
   - the provider's integer percent, and a small usage bar;
   - the provider's `value` and `headline` strings when present;
   - the reset time in local time plus a countdown, when `reset_at` exists; the
     countdown is recomputed on the existing 2 s tick while the card is open, so
     it adds no timer, and a closed card stops repainting it;
   - a stale marker and the last update time when the report is old.

   The primary metric is the first row. A provider with several windows shows
   all of them; a provider with one window shows one row. There is no invented
   limit, no `used / limit` arithmetic beyond what the CLI supplies, and no
   reset estimate when the report omits `reset_at`.

2. **providers** - one row per vendor from `vendors --json`, joined with the
   last usage report where an id matches:
   - display name and id;
   - marks for configured, enabled and failing/error state;
   - the selected row in `#333333`;
   - a click selects the provider, closes the card or refreshes the usage tab,
     and persists the choice.

   The tab is a picker, not an account editor: it never runs `auth`, `login` or
   `detect`, never edits the CLI's config and never opens a browser.

No album art, no provider logos, no decorative glyphs. The card is text, rules
and simple filled bars only.

### Palette

Use the Phase 10 menu card palette from `AGENTS.md` as the single source:

| Element | Value |
|---|---|
| Card background | `#181818` |
| 1 px divider / border | `#2a2a2a` |
| Selected row / hover | `#333333` |
| Primary text | `#d0d0d0` |
| Secondary text | `#8a8a8a` |
| Critical / error accent | `#6b3a3a` |
| Usage bar track | `#2a2a2a` |
| Usage bar fill | `#d0d0d0`; `#6b3a3a` at critical |

Flat and dark neutral: no blue tint, no Material elevation, ripple or tonal
surfaces. Until the Phase 10.0 foundation lands, the existing card still uses
`internal/theme` `MenuBackground #202125`; this module lands after Phase 10 and
uses the new palette directly.

## Data source and CLI contract

obar is a client of the `ai-usagebar` CLI, not a provider implementation.

- `ai-usagebar usage --json` returns the current report.
- `ai-usagebar vendors --json` returns the provider list and its configured,
  enabled and error state.
- Each call gets a timeout of about 30 s, runs off the Wayland dispatch path,
  and is never made while another call is in flight.
- The CLI reads the user's existing credentials locally and talks to the vendor
  endpoints. obar does not read credential files, does not perform OAuth and
  makes no HTTP requests of its own.
- obar never calls `detect`, `auth` or `login`: those can mutate accounts or
  configuration. It never writes the CLI's `[ui] primary` either; the selected
  provider is obar's own `settings.aiProvider`.
- The CLI is MIT-licensed, so invoking the binary is licence-clean. Copying its
  logic or data tables would need attribution; this design does not copy it.

Report fields used by the card:

```text
schema_version
primary
entries[]:
  id, display_name, short_name, status, stale, fetched_at,
  metrics[]:
    label, percent, percent_precise, value, headline, severity,
    reset_at, window_secs, model_pool, reading
  sections[]
```

Render only numeric and label fields. Keep the raw report out of logs and do not
display raw CLI stderr or error text.

## Reset semantics

The vendor supplies absolute reset times; the card converts them to local time.

- `reset_at` is an absolute timestamp. Show it in the local timezone and derive
  a countdown such as `resets in 2h 14m`. While the card is open the countdown
  refreshes on the existing 2 s tick; a closed card adds no timer.
- `window_secs` classifies the window for its label:
  - `<= 86400` - session or hour;
  - `604800` - weekly;
  - `2419200` to `2678400` - monthly;
  - anything else - use the provider's own label, or a neutral label when there
    is none.
- If `reset_at` is absent, do not guess a reset time. Show the window label and
  no countdown.
- Percent is the provider's integer quota. Do not derive a used/limit pair or
  invent a limit when the report carries only a percentage. Use the `value` and
  `headline` strings for the human-readable amount.
- `percent_precise` may be used for the bar fill, but the text uses `percent`.
- A provider can expose several metrics (rolling, weekly, monthly). They are
  separate rows, not one averaged number.

## Refresh

No new timer. Reuse the existing shared 2 s ticker:

- every 150th tick is 5 minutes and triggers a refresh;
- opening the card triggers one refresh, unless the last successful refresh was
  less than 60 s ago;
- a failed refresh leaves the last report marked stale and retries at the normal
  5-minute cadence, not faster;
- the CLI's own cache TTL is 60 s and the recommended vendor poll floor is
  300 s, so 5 minutes is the safe cadence;
- a closed card adds no work beyond the existing tick, and the module adds no
  goroutine that polls on its own.

The refresh runs in the background. The bar shows the previous value until the
new report arrives, so a slow or unavailable CLI cannot stall a repaint.

## Persistence

Path: `${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json`, the same file and
`os.UserConfigDir()` rule as the Phase 13 layout editor.

Phase 11 adds a top-level `settings` object and owns only
`settings.aiProvider`:

```json
{
  "version": 1,
  "settings": { "aiProvider": "opencode-go" },
  "modules": []
}
```

Rules:

- Phase 11 creates the file if it is absent, with the selected provider and an
  empty or default module list as appropriate. Phase 13 reads the same file and
  preserves `settings.aiProvider` on every write.
- Phase 13 owns `modules` and preserves unknown `settings` keys, including
  `settings.aiProvider` and the Phase 14 `settings.iconModules`; the phases do not
  overwrite each other's fields.
- Missing file: use the `-ai-provider` flag if given, otherwise the in-memory
  default for the session; no file is required.
- Missing `settings` or `settings.aiProvider`: same fallback; do not reject the
  whole layout file.
- Unknown provider id: keep it in memory for the session, show `ai --` until a
  report for it exists, and do not crash. The provider picker can replace it.
- A write happens only on a settled provider selection, using the same temp file
  plus rename rule as the layout editor. A failed write keeps the in-memory
  choice and logs once.
- Do not add a second config file or a separate state directory.

## Privacy and failure behaviour

Usage reports can contain plan names, organisation names and masked e-mail
addresses. The card renders only numbers, percentages, window labels, reset
times and the provider's own display/short name. It never renders raw report
JSON, raw CLI stderr, raw error text or credential paths, and it never logs the
report.

| Failure | Behaviour |
|---|---|
| CLI not installed | `ai --` label, one log line, card shows the module is unavailable |
| CLI exits non-zero | keep the last report marked stale; one log line per distinct failure |
| Invalid or unexpected JSON | keep the last report marked stale; one log line; never panic |
| Report has no entries for the selected provider | `ai --`; the picker still works |
| Provider is stale | draw the last numbers and a stale/updated marker, never blank the label |
| Vendor rate limit or network error | keep the last report, retry at 5 minutes, no tighter loop |
| `layout.json` write fails | keep the in-memory provider, log once, try again on the next selection |
| `-ai-provider` names an unknown id | use it in memory, show `ai --` until a report matches |

Calls are read-only, but they still count against vendor rate limits. The
5-minute cadence and 60 s open floor are the guardrails.

## Scope boundary

In scope: one optional bar label, one two-tab card, provider selection, local
reset display and persistence of the selected provider.

Out of scope, deliberately:

- authentication, login, account switching or provider setup from obar;
- `detect`, `auth` or `login`, or any mutation of the CLI's configuration;
- reading credential files or making vendor HTTP/OAuth calls in Go;
- a second config file, per-provider settings or a usage database;
- historical graphs, notifications, alerts or usage history;
- a TUI, external launcher or browser hand-off;
- album art, provider logos, glyph-heavy rows or Material styling;
- polling faster than the 5-minute tick, or a timer while the card is closed;
- adding providers that the installed CLI does not report.

## Why it comes before the wallpaper picker and layout editor

The layout editor must know about the AI usage module: it needs a row in the
panel, a default slot after `disk`, and it must preserve `settings.aiProvider`
when it rewrites the file. Landing AI usage first means the editor is written
once against the final module set and the final file shape, instead of needing a
follow-up amendment for a module and a settings field.

The wallpaper picker is Phase 12 because the owner placed it after the AI usage
bar and before the layout editor. The editor is Phase 13 and is no longer the
final feature; it depends on the Phase 10 foundation for its panel and palette.
The icon/text toggle is Phase 14, the last feature, and publish prep moves to
Phase 15 and still happens only if the owner asks.

## Open questions

- **Default label.** The proposal is the lowercased provider `short_name` plus
  the primary percent (`ocg 25%` for `opencode-go`), falling back to `ai 25%`.
  Confirm that `short_name` is stable and short enough for this host's providers;
  otherwise use `ai 25%` for every provider and keep the name in the card.
- **Default provider.** The proposal is the owner's current plugin choice,
  `opencode-go`, when it has a report; otherwise the first configured or enabled
  vendor with a usable primary metric. Confirm whether the owner wants a fixed
  `opencode-go` default or a first-available rule on a fresh install.
- **Flag precedence.** The proposal is `-ai-provider` > `settings.aiProvider` >
  in-memory default. Confirm that a flag should override the saved choice for
  the session rather than be rejected when both exist.
- **Window labels.** Providers may use windows that do not match the
  session/hour, weekly and monthly buckets. Confirm that the provider's own
  `label` is preferred when the seconds are ambiguous.
- **Provider list fields.** The exact `vendors --json` field names for
  configured, enabled and failing state need a quick check at implementation
  time; the research records only the id list and the join key.
- **Stale display.** Confirm that showing the last numbers with a stale marker
  is preferable to `ai --` after a failed refresh. The proposal keeps numbers
  visible so a transient vendor error does not blank the bar.
- **Disabled module.** Should the Phase 13 toggle stop the 5-minute CLI call?
  Proposed yes, because a hidden module should not spend vendor quota or spawn a
  process. The editor's general rule keeps data sources connected; this module
  needs an explicit exception unless the owner prefers the opposite.

## References

- `docs/research/ai-usage-bar.md` - installed plugin, CLI, providers, schema,
  reset semantics, refresh and privacy findings
- `docs/decisions/0002-module-layout-editor.md` - the layout file this module
  adds `settings.aiProvider` to
- `AGENTS.md` - visual spec, Menu card palette and layout order
- `DEPENDENCIES.md` - the optional `ai-usagebar` CLI
- `PROGRESS.md` - phase order and decision log
