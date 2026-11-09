# AI usage bar research

Verified on 2026-11-09 from the installed Noctalia plugin, its settings entry
and the owner's NixOS flake. No provider call was made for this document and no
credential file was read; the live numbers below are the cache that the installed
setup had already produced.

## Installed Noctalia plugin

- Plugin: `felipeartur/ai-usagebar`, version `2.13.1`, MIT licensed, pure Luau.
- Materialised path:
  `~/.local/state/noctalia/plugins/materialized/community/ai-usagebar/`.
- `plugin.toml` depends on the `ai-usagebar` CLI and on `xdg-open`.
- Enabled in `~/.local/state/noctalia/settings.toml` at line 159.
- The bar widget uses `vendor = "opencode-go"`.
- The plugin makes no network calls of its own. It runs the CLI as
  `ai-usagebar usage --json` and `ai-usagebar vendors --json`.

## CLI identity

- The `ai-usagebar` flake input in `/etc/nixos/flake.nix` is the Rust CLI,
  version `1.47.0`. It is not the Noctalia plugin.
- The CLI reads the user's credentials locally and calls the vendor endpoints.
- The plugin is only a Luau front end over that CLI.
- The CLI is MIT licensed. Invoking the binary is licence-clean; copying its
  provider logic or data tables would require attribution.

## Provider ids

The CLI exposes 32 provider ids:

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

## Live state on this machine

Configured providers:

- `openai` - Codex auth;
- `copilot` - `gh` token;
- `antigravity`;
- `opencode-go`.

Not configured: `anthropic` (`~/.claude` is absent).

Enabled in the plugin:

```text
anthropic, openai, zai, openrouter, antigravity, opencode-go
```

Current cached report observed:

- `opencode-go`: 12 % rolling, 7 % weekly, 25 % monthly;
- `openai`: free tier, 0 % on a 30-day window;
- `antigravity`: stale, with the cached message `no local server found`.

The numbers are a snapshot of the existing cache, not a fresh vendor poll.

## Report schema

`ai-usagebar usage --json` returns:

```text
schema_version
primary
entries[]:
  id
  display_name
  short_name
  status
  stale
  fetched_at
  metrics[]:
    label
    percent
    percent_precise
    value
    headline
    severity
    reset_at
    window_secs
    model_pool
    reading
  sections[]
```

`primary` identifies the provider whose report should lead the usage view.

The exact `vendors --json` fields for the configured, enabled and failing state
were not captured here. The provider ids above are the join key between the two
commands; confirm the remaining field names at implementation time.

## Reset semantics

- `reset_at` is a provider-supplied absolute timestamp. The bar converts it to
  the user's local time and shows a countdown.
- `window_secs` classifies the metric:
  - `<= 86400` - session or hour;
  - `604800` - weekly;
  - `2419200` to `2678400` - monthly;
  - otherwise use the provider's own label, or a label heuristic when it has
    none.
- When `reset_at` is absent, never guess a reset. Show the window label and no
  countdown.
- `percent` is the provider's integer quota. Do not invent limits or convert a
  percent into a used/limit pair that the report does not contain.
- Prefer the CLI `value` and `headline` strings for the readable amount.
- `percent_precise` is available for drawing a bar; the text uses `percent`.

## Refresh behaviour

- The Noctalia plugin's default refresh is 5 minutes.
- The CLI cache TTL is 60 s.
- 300 s is the recommended vendor poll floor.
- obar therefore reuses its existing 2 s tick: every 150th tick is 5 minutes and
  triggers a refresh. Opening the card triggers one refresh with a 60 s floor.
  No new timer is needed.
- A failed refresh keeps the last report and retries at the normal 5-minute
  cadence.

## Privacy risks

- Reports can contain plan names, organisation names and masked e-mail
  addresses.
- Render only numeric and label fields. Never render raw report JSON, raw CLI
  stderr or raw error text.
- Never log the report or credential paths.
- The CLI calls are read-only, but they count against vendor rate limits; the
  5-minute cadence and 60 s open floor are part of the safety margin.
- Do not call `detect`, `auth` or `login`: they mutate configuration or accounts.
  Do not mutate the CLI's `[ui] primary`.

## Citations

- Plugin path and version:
  `~/.local/state/noctalia/plugins/materialized/community/ai-usagebar/`
  (`plugin.toml`, plugin metadata).
- Enabled state: `~/.local/state/noctalia/settings.toml:159`.
- CLI identity: the `ai-usagebar` input in `/etc/nixos/flake.nix` (Rust CLI
  `1.47.0`).
- Report fields, provider ids, cache values and plugin refresh default: the
  installed plugin and the CLI output on this machine, as summarised above.
  These are machine observations, not upstream documentation.
