# 0016: Read-only GitHub notifications

Date: 2026-12-05. Status: implemented on `feature/github-notifications` from
`main` (`4958556`), no merge yet.

## Decision

The GitHub module is a read-only view of the account `gh` is already signed
into. It uses the external `gh` CLI through `exec.CommandContext` and `gh api`,
makes GET requests only, and adds no HTTP client, OAuth flow, token read or Go
dependency. Notifications are the only recurring read; followers and stars are
lazy card-open reads.

## Why the CLI

- The owner already has `gh` installed and authenticated, so obar adds no new
  credential path and no second source of truth.
- A direct HTTP client would need token discovery, refresh and a TLS/HTTP stack
  the bar does not otherwise use. The AI usage module set the same precedent
  with `ai-usagebar`.
- `gh api -i` exposes the status line, `ETag`, `Last-Modified` and `Link`
  headers the module needs. The client parses those and drops the body, stderr
  and token from every failure.

## Surface

- Bar: the 13 px `U+F09B` mark plus the unread count. Zero dims both to
  `#505050`; before the first read the text placeholder is `gh --`. The module is hidden when `gh` is missing or unauthenticated,
  and `-github` turns it off. It sits after AI usage and before bluetooth, with
  its own no-drag hit box. Left-click opens the card; right, middle and wheel do
  nothing.
- Card: 460 px wide, capped at 372 px, square, `#121212`, the shared 10 px
  bar-side band and screen-facing border. Header `github` + glyph, then
  `notifications` (up to eight 42 px rows with title, `repo · reason`, relative
  time; click opens the strict github.com page with `xdg-open` and keeps the
  card open), `followers` (recent logins and total) and `stars` (the three
  most-starred repos with totals and recent stargazers). A failing section adds
  one critical row and keeps cached rows; empty states are explicit.
- No mutation: no mark-read, PATCH, DELETE, subscription, follow or star calls.
  No desktop notification. No new `layout.json` key; the layout editor's
  existing `github` slot now draws.

## Refresh and guards

- Notifications: startup, every 60th 2 s tick (120 s), and one card-open read
  with a 60 s floor. A failed attempt waits for the tick.
- Followers/stars: card open only, at most every 30 min; a failed pass waits for
  the next 30-minute window.
- One notifications read and one profile read in flight; all `gh` commands are
  serialized in the client. Timeouts: 30 s notifications, 15 s followers, 15 s
  stars.
- `ETag`/`Last-Modified` with 304 keep the cache. `Link` pagination is followed
  up to five pages and only to `https://api.github.com/...`.

## URL and failure rules

Only a strict `https://github.com/...` page is allowed to reach `xdg-open`.
API subject URLs are mapped per subject type; a release opens the repo's
release list, a null subject opens the repo, and anything unrecognised is a
static row. Credentials, response bodies, stderr, titles and logins are never
logged.

Failure classes: unavailable, auth/401, scope/403, rate limit/403 with no
remaining or 429, timeout, decode and other. Each class maps to one card line.

## Rejected

- `gh api --paginate --slurp` with `-i`: header/body framing per page is brittle;
  following `Link` directly is explicit and testable.
- GraphQL: one query could combine fields, but it adds query construction and a
  second error surface for no user-visible gain.
- A direct HTTP client: token reading and a TLS stack contradict the brief.
- A separate `obar-github` binary: the module is a card and a bar slot, and the
  one-binary rule stays.
- Marking notifications read: out of scope and a mutation.
