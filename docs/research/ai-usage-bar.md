# AI usage bar research

Verified on 2026-11-09 from the installed Noctalia plugin, its settings entry
and the owner's NixOS flake, and rechecked for the final Phase 11 build on
2026-11-28 against the installed CLI. No provider call was made for this document
and no credential file was read; the live numbers below are cache observations
that the installed setup had already produced.

## Installed Noctalia plugin

- Plugin: `felipeartur/ai-usagebar`, version `2.13.1`, MIT licensed, pure Luau.
- Materialised path:
  `~/.local/state/noctalia/plugins/materialized/community/ai-usagebar/`.
- `plugin.toml` depends on the `ai-usagebar` CLI and on `xdg-open`.
- Enabled in `~/.local/state/noctalia/settings.toml` at line 159.
- The bar widget uses `vendor = "opencode-go"`.
- The plugin makes no network calls of its own. It runs the CLI.

## Omarchy reference

Checked 2026-11-28 in the installed Omarchy checkout (`~/testing/obar/omarchy`,
commit `cbd0029`, 2026-11-09). Omarchy now uses its own Quickshell bar, not a
Waybar AI module.

- The `omarchy.agents` bar widget (`shell/plugins/agents/Panel.qml`) draws one
  glyph `󱚣` and no percentage. Its `active` alarm is true when any account's
  fullest window (`bindingWindow`: the highest percent across session, weekly
  and monthly) is >= 90 %, or a prepaid balance is down to its last 10 %.
- The panel meters use one `urgent` tone at >= 90 % and the foreground tone
  otherwise; there is no 75 % warning tier and no per-window colour.
- The separate installed Noctalia `ai-usagebar` 2.13.1 plugin draws 5 h and
  weekly gauge bars tinted by the CLI severity (`critical` -> error, `high` ->
  secondary, else calm) and can pin one `quota_window` (session/weekly/monthly).

obar follows the single long-horizon bar alarm rather than recolouring the
displayed number, keeping the two owner-chosen zones at 75 % and 92 %.

## CLI identity

- The `ai-usagebar` flake input in `/etc/nixos/flake.nix` is the Rust CLI.
- The version rechecked for the final build is `1.53.0` (the earlier Phase 11
  research recorded `1.47.0`).
- The CLI reads the user's credentials locally and calls the vendor endpoints.
- The plugin is only a Luau front end over that CLI.
- The CLI is MIT licensed. Invoking the binary is licence-clean; copying its
  provider logic or data tables would require attribution.

## Provider ids

The final CLI reports 36 vendors (the earlier `1.47.0` build exposed 32). The
earlier list is kept here as the historical observation:

```text
anthropic        anthropic_api   openai          copilot
zai              openrouter      deepseek        deepinfra
kimi             kilo            novita          synthetic
moonshot         grok            supergrok       grokbot
antigravity      cursor          minimax         kiro
nous             opencode-go     commandcode     ollama
orcarouter       modelstudio     lyceum          devin
cline            muse-code       droid           deeprelay
```

The vendor list is no longer a UI input: the shipped card auto-selects from the
usage report and never calls `ai-usagebar vendors --json`.

## Live state on this machine

Configured providers at the original research time:

- `openai` - Codex auth;
- `copilot` - `gh` token;
- `antigravity`;
- `opencode-go`.

Not configured: `anthropic` (`~/.claude` is absent).

Enabled in the plugin:

```text
anthropic, openai, zai, openrouter, antigravity, opencode-go
```

Cached report observed during the first live card:

- `opencode-go`: 3 % rolling (5 h), 6 % weekly (7 d), 63 % monthly;
- `openai`: free tier, 0 % on a 30-day window;
- `antigravity`: stale, with the cached message `no local server found`.

The final card screenshot (`docs/reference/phase11-ai-usage.png`, 460x387,
2026-11-28) reads:

- `OpenCode Go` active: 11 % rolling (5 h), 13 % weekly (7 d), 66 % monthly;
- `Codex` with the `ChatGPT Plus` plan: 0 % rolling and 0 % weekly;
- footer `updated 1m ago`.

The bar follows the shortest positive window per account, so a rolling 5 h 4 %
shows even when monthly is 65 %; the card sat at x=1259 y=28 on the top bar. The final idle sample is 22,112 → 22,664 kB at 60 s (22.13 MB), 0.32 %, 19
ticks, 1,884 switches, 16 threads, 11,764,016 B and 146.7 ms warm first frame;
the layout and footer-only changes add no timer or CLI read.

The numbers are snapshots of the existing cache, not a fresh vendor poll. The
earlier figures above are from the first live card and are kept as the historical
sample; the final card figures are the more recent cache and will still move as
the CLI refreshes.

## Report schema

`ai-usagebar usage --json`, schema version 1, returns:

```text
schema_version     always 1
primary            nullable; the plugin's preferred provider, not used by obar
entries[]:
  id
  display_name
  short_name
  name
  brand
  plan
  status           ready / error / failed / unavailable
  stale
  fetched_at
  metrics[]:
    label
    percent        integer quota
    value
    headline
    severity
    detail
    reset_at       RFC 3339 or null
    window_secs
```

`primary` is null in the final reports this build was checked against, so the
bar must not depend on it. `sections` and other plugin-only fields are ignored.
Sections, per-metric error text and unknown fields are intentionally dropped by
the decoder.

The shipped Go decoder (`internal/aiusage`) keeps only the fields the bar and
card draw plus the ones the card needs for labels: entry identity, plan, status,
stale, `fetched_at`, and metric label, percent, `reset_at` and `window_secs`.
`primary`, `short_name`, `brand`, `value`, `headline`, `severity` and `detail`
are not decoded at all.

## Reset semantics

- `reset_at` is a provider-supplied absolute timestamp. The card converts it to
  the user's local time and draws one bare 11/400 `#8a8a8a` value: a countdown
  (`3h 15m`), `Mon 15:04` beyond 24 h, or the local time once the reset has
  passed. An absent reset draws nothing.
- No burn-rate comparison is derived or drawn: the row carries the provider's percent, the reset
  value and the meter only, following the Noctalia reference.
- The active account uses the shortest positive `window_secs` (rolling 5 h over
  weekly/monthly), falling back to the first metric when none is positive.
- Colour zones: the bar value (shortest positive window) is always `#d0d0d0`.
  Only the glyph carries the account's long-horizon metric, the highest-percent
  metric with no positive `window_secs`: normal < 75 %, warning >= 75 % and
  < 92 % (`#7a8b6e`), critical >= 92 % (`#d08a8a`, 6.86:1 on `#121212`; this
  readable tone is now shared by CPU, battery, recording, Wi-Fi, nix and menu
  critical states, replacing the old `#6b3a3a` at 2.04:1). Text
  mode tints only the `ai` token. Card rows keep their own zones: normal
  `#d0d0d0`, warning `#7a8b6e`, critical text `#d08a8a` and fill `#a85a5a`, with
  the countdown text quiet in every zone. No long-horizon metric means
  no bar zone, even when the 5 h value is high.
- `window_secs` classifies the metric:
  - `<= 86400` - rolling/session/hour (`Rolling (5h)`);
  - `604800` - weekly (`Weekly (7d)`);
  - `2419200` to `2678400` - monthly (`Monthly`);
  - otherwise use the provider's own label, or `Usage` when it has none.
- When `reset_at` is absent, never guess a reset. Show the window label and no
  countdown line.
- `percent` is the provider's integer quota, clamped to 0-100 for display. Do
  not invent limits or convert a percent into a used/limit pair that the report
  does not contain. Do not average several windows: each metric is its own row.
- `percent_precise` is not used by the shipped card or bar.

## Refresh behaviour

- The Noctalia plugin's default refresh is 5 minutes.
- The CLI cache TTL is 60 s.
- 300 s is the recommended vendor poll floor.
- obar therefore reuses its existing 2 s tick: every 150th tick is 5 minutes and
  triggers a refresh. Opening the card triggers one refresh when the last
  success is at least 60 s old. Logind resume triggers one, and the footer
  button triggers one (bypassing the 60 s open floor but not the one-in-flight
  guard).
- No new timer or watch is created. A failed refresh keeps the last report and
  retries at the normal 5-minute cadence, not faster.
- The CLI's cache TTL and poll floor are why faster polling is not offered: a
  60 s or 30 s interval would add vendor calls without new data.

## No graph

Schema v1 carries metrics only: a label, a percent, a reset time and window. It
does not carry token counts, a daily series, per-model breakdown or a usage
projection. The shipped card therefore draws no graph beyond the 5 px per-metric
meter; a chart would need derived or invented numbers, which the design forbids.

## Privacy risks

- Reports can contain plan names, organisation names and masked e-mail
  addresses.
- Render only numeric and label fields. Never render raw report JSON, raw CLI
  stderr or raw error text, and never log the report or credential paths.
- The card's plan subtitle is the only free-text provider field drawn besides the
  account name, and it is omitted when it merely repeats the name.
- The CLI calls are read-only, but they count against vendor rate limits; the
  5-minute cadence, the 60 s open floor and one-in-flight are part of the safety
  margin.
- Do not call `detect`, `auth` or `login`: they mutate configuration or accounts.
  Do not mutate the CLI's `[ui] primary`, and do not call `vendors --json` any
  more.

## Citations

- Plugin path and version:
  `~/.local/state/noctalia/plugins/materialized/community/ai-usagebar/`
  (`plugin.toml`, plugin metadata).
- Enabled state: `~/.local/state/noctalia/settings.toml:159`.
- CLI identity: the `ai-usagebar` input in `/etc/nixos/flake.nix`; version
  `1.53.0` for the final Phase 11 build (`1.47.0` in the original research).
- Report fields, provider ids, cache values and plugin refresh default: the
  installed plugin and the CLI output on this machine, as summarised above.
  These are machine observations, not upstream documentation.
