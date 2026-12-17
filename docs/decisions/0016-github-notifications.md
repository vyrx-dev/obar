# 0016: GitHub notifications

Date: 2026-12-05. Status: implemented on `feature/github-notifications`, merged
as PR #74 (merge `2741211`) and released in 0.6.0. Visuals:
`/tmp/opencode/github-tabs-v8.png` and `/tmp/opencode/github-live-card-v8.png`.

## Decision

The GitHub module reads the account `gh` is already signed into. It uses the
external `gh` CLI through `exec.CommandContext` and `gh api`, adds no HTTP
client, OAuth flow, token read or Go dependency, and makes read-only GETs plus
one explicit, user-triggered `PUT notifications` (mark all read). There is no
per-thread mark-read, PATCH, DELETE, subscription, follow or star call.

## Why the CLI

- The owner already has `gh` installed and authenticated, so obar adds no new
  credential path and no second source of truth.
- A direct HTTP client would need token discovery, refresh and a TLS/HTTP stack
  the bar does not otherwise use. The AI usage module set the same precedent
  with `ai-usagebar`.
- `gh api -i` exposes the status line, `ETag`, `Last-Modified`, `Link` and
  `X-RateLimit-Reset` headers the module needs. The client parses those and
  drops the body, stderr and token from every failure.

## Surface

- Bar: the 13 px `U+F09B` mark plus the unread count. Zero dims both to
  `#505050`; before the first read the text placeholder is `gh --`. The module
  is hidden when `gh` is missing or unauthenticated, and `-github` turns it
  off. It sits after AI usage and before bluetooth, with its own no-drag hit
  box. Left-click opens the card; middle-click toggles the tenth text label
  (`gh 6` / `gh 0` dim / `gh --`); right and wheel do nothing.
- Card: 460 px wide, capped at 372 px, square, `#121212`, the shared 10 px
  bar-side band and screen-facing border, no title. A pinned 38 px header row has compact chips at the left (label + 14 px
  padding, 32 px tall, active filled `#333333`/13-600 `#d0d0d0`, inactive
  transparent/13-400 `#8a8a8a`, 8 px between) and the 28 px refresh plus global
  clear-all tick on the same row at the right. No full-width fill and no
  separate action row.
- Notifications: one 60 px row per event with 14 px padding, an unread 6 px
  dot, a 10/400 source line and relative time, a one-line ellipsised 13/600
  title (12/400 `#a0a0a0` read) and an 11/400 reason; click opens the strict
  github.com page.
- Clear-all is available on both tabs: one PUT marks all notifications read on
  GitHub first; on success it empties Notifications, invalidates the ETag/cache,
  clears Activity, resets the follower/star baseline to the current state,
  zeroes the bar and leaves both tabs empty until genuinely new events arrive.
  A failure keeps the rows and shows one error.
- Activity: one list of up to three recent GraphQL followers first (no time),
  then the newest six GraphQL stars across all owned non-fork repos by
  `starredAt` desc (with time). One 60 px row each with a 28 px circular
  initial, a 12 px person-plus/star glyph, `@login` 13/600 and action text
  11/400. Star rows and new-star toasts open the actor profile; notification
  rows keep the repo/subject URL. The follower total is a quiet footer line.
  GraphQL follower order matches the web recent list and REST has no follow
  timestamp, so follower rows have no time. Empty states are `no notifications`
  and `no recent activity`.
- New activity: the first profile read is a silent baseline; later unseen
  followers/stars post one in-shell `GitHub` toast each (title
  `New follower`/`New star`, body `@login`/`@login starred repo`, default opens
  the actor profile, `ExpireTimeout: -1` so it auto-dismisses, deduped, burst
  capped, no timer, no toast while `-github=false`).
- A failing section adds one critical row and keeps cached rows; a rate-limit
  reset adds one `rate limited, resets in …` row.
- No new `layout.json` key; the layout editor's existing `github` slot draws.

## Refresh and guards

- Notifications: startup, every 60th 2 s tick (120 s), one card-open read with a
  60 s floor and one manual refresh with a 60 s floor. A failed attempt waits
  for the tick.
- Followers/stars: Activity and every 900th tick (30 min); a failed pass waits
  for the next window. The manual button refreshes the current tab. The first
  read seeds the activity baseline and posts no toast.
- One notifications read and one profile read in flight; all `gh` commands are
  serialized in the client. Timeouts: 30 s notifications, 15 s followers, 15 s
  stars.
- `ETag`/`Last-Modified` with 304 keep the cache; a 304 does not start the
  manual floor. `Link` pagination is followed up to five pages and only to
  `https://api.github.com/notifications...`.
- A 403/429 with `X-RateLimit-Remaining: 0`/`X-RateLimit-Reset` stores
  `rateLimitedUntil`; reads are skipped until the reset and the existing 2 s
  tick resumes them, with no new timer. The card shows the reset time only.
- Mark-all-read is one `PUT notifications`; success clears the unread cache and
  triggers one confirming GET, failure keeps the cache and adds one critical
  row.

## URL and failure rules

Only a strict `https://github.com/...` page, the fixed documentation wiki URL (from `--wiki`) or the fixed Ko-fi URL `https://ko-fi.com/vyrxx` (from `--support`) is allowed to reach `xdg-open`.
API subject URLs are mapped per subject type; a release opens the repo's
release list, a null subject opens the repo, and anything unrecognised is a
static row. Credentials, response bodies, stderr, titles and logins are never
logged; the rate-limit reset time is the only header value retained.

Failure classes: unavailable, auth/401, scope/403, rate limit/403 with no
remaining or 429, timeout, decode and other. Each class maps to one card line.

## Rejected

- `gh api --paginate --slurp` with `-i`: header/body framing per page is brittle;
  following `Link` directly is explicit and testable.
- REST stargazers for the Activity feed: `repos/<repo>/stargazers` page 1 is
  oldest-first, and reading only the top repos by star count surfaced
  months-old stars (the @Wilnux Apr 14 row). The shipped feed uses GraphQL
  `viewer.followers` plus one nested
  `stargazers(orderBy: {field: STARRED_AT, direction: DESC})` query across all
  owned non-fork repositories, merged by `starredAt`; no REST stargazers
  endpoint is used.
- A direct HTTP client: token reading and a TLS stack contradict the brief.
- A separate `obar-github` binary: the module is a card and a bar slot, and the
  one-binary rule stays.
- Per-thread mark-read: only the explicit mark-all-read write ships in v1.
