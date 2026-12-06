# GitHub notifications research (Phase 11.5)

Read on 2026-12-05 against `gh` 2.105.0 on the owner's machine. All reads below
are GETs; the only write is the explicit mark-all-read `PUT notifications`.

## CLI and auth

- `gh auth status` is local and exits 0 only with a usable account. Its output
  can contain a token prefix on older versions, so obar reads only the exit
  code and never captures or logs stdout/stderr.
- `gh api -i --method GET <endpoint>` prints the status line, headers and body.
  The CLI exits non-zero for 304 and for HTTP errors but still prints the
  response, so the client parses stdout before it looks at the exit status.
- A 304 response looks like a successful parse with `Status=304`; the cached
  threads stay and the response is not an error.
- `gh` reads its own credential store. obar never opens `hosts.yml`, never sets
  an `Authorization` header itself and never puts a token in argv, the
  environment or a log line.
- `gh api --paginate --slurp` works, but combining it with `-i` makes the
  header/body framing per page awkward. The client follows the `Link:
  <...>; rel="next"` header itself and caps the chain at five pages.

## Endpoints and fields drawn

| Section | Endpoint | Fields |
|---|---|---|
| notifications | `notifications?per_page=100` (unread) | `id`, `unread`, `reason`, `updated_at`, `subject.title`, `subject.url`, `repository.full_name`, `repository.html_url` |
| followers total | GraphQL `viewer.followers` | `totalCount` |
| followers | GraphQL `viewer.followers(first:100, after:$cursor)` (five pages) | `totalCount`, `nodes { login }`, `pageInfo` (web recent order, no follow time) |
| stargazers | GraphQL `viewer.repositories(first:100, after:$cursor, ownerAffiliations:OWNER, isFork:false, orderBy:{field:PUSHED_AT,direction:DESC}) { stargazers(first:10, orderBy:{field:STARRED_AT,direction:DESC}) }`, paginated | `nameWithOwner`, `stargazerCount`, `starredAt`, node `login` (merged descending) |
| mark all read | `PUT notifications` | none (205 No Content) |

Read threads stay out of the card so the global clear-all can show an honest
empty state. The card has a compact 38 px chip header; Activity is a recent
follower/star feed, and clear-all is the only write.

## Validators and pagination

The first notifications response supplies `ETag` and `Last-Modified`. The next
poll sends `If-None-Match`, or `If-Modified-Since` when no ETag was supplied.
A 304 keeps the cached threads. Only the first page's validators are stored,
which is the same trade-off gh makes: the full unread list is represented by
the first page's validator.

A `Link` value is followed only when it is an `https://api.github.com/...`
URL, so a malformed or hostile header cannot send gh somewhere else. The
client stops after five pages. In tests, page 1 carries a `rel="next"` link and
the fake `gh` returns page 2 from that absolute URL.

## Follower order finding (2026-12-05)

GraphQL matches the web page. Live
`gh api graphql -f query='{ user(login:"vyrx-dev") { followers(first: 10) { nodes { login } } } }'`
returned `Atnatewoss`, `devilcheng`, `k3rn3lbr3ach3r`, `DN-Chandan`,
`victorpreston`, `dhaniyaacoded`, `skullofthemartyr`, `usaggii`,
`proziyan2008-stack`, `gurvindersingh-web`, exactly the web recent order.

The public REST endpoint
`users/vyrx-dev/followers?per_page=100` returned `stefanomainardi`, `baxtr`,
`osde8info` first; the web top names sat at REST positions 103, 6 and 121, so
the REST order is neither newest-first nor oldest-first for the web list, and
reversing it does not help.

GraphQL `UserConnection` has `edges { cursor, node }`, `nodes`, `pageInfo` and
`totalCount`; it does not expose a follow timestamp. The GraphQL node order is
therefore the true recent order without an exact time. The client uses the
viewer followers connection for the Activity feed, paginating up to five
100-item pages. Followers show no relative time; stars come from GraphQL over every owned
non-fork repository with `STARRED_AT` descending, merged and capped at the
newest six. Star rows and new-star toasts open the actor profile.

## URL derivation from `subject.url`

`subject.url` is an API URL such as
`https://api.github.com/repos/owner/repo/pulls/12`. The card must open a
`github.com` page, never the API URL. The client maps:

| API path | Web page |
|---|---|
| `/repos/o/r/pulls/N` | `https://github.com/o/r/pull/N` |
| `/repos/o/r/issues/N` | `https://github.com/o/r/issues/N` |
| `/repos/o/r/discussions/N` | `https://github.com/o/r/discussions/N` |
| `/repos/o/r/commits/<sha>` | `https://github.com/o/r/commit/<sha>` |
| `/repos/o/r/releases/<id>` | `https://github.com/o/r/releases` |
| `/repos/o/r/check-suites/...` | `https://github.com/o/r` |

A null `subject.url` (CI activity) falls back to the repository. The final URL
must parse as `https`, host exactly `github.com`, no userinfo, no port, and a
path starting with a single `/`; otherwise the row is static. Repository names
must match `owner/repo` with letters, digits, `-`, `_` and `.` only. This keeps
`xdg-open` from receiving an API, `javascript:` or foreign URL.

## Relative time

The card's trailing column uses `now`, `5m`, `3h`, `2d`, `3w` and then
`Jan 2` for older items. A future timestamp clamps to `now`; a missing one
draws nothing.

## Failure classes

The client keeps only the class and HTTP status:

| Class | Trigger | Card line |
|---|---|---|
| unavailable | `gh` not on PATH | `gh unavailable` / `install the GitHub CLI` |
| auth | 401 or `gh auth status` false | `not signed in` / `run gh auth login` |
| scope | 403 with rate-limit remaining | `notifications scope missing` |
| rate limit | 403 with `X-RateLimit-Remaining: 0`, or 429 | `rate limit reached` |
| timeout | the context deadline | `request timed out` |
| decode | non-JSON or an unsupported body | `unreadable response` |
| other | any other non-2xx | `github request failed` |

Response bodies, stderr, titles, logins and token material never reach a log
line or the card. A failing section keeps its cached rows and adds one critical
line; the bar keeps the last unread count.

## Refresh and cost

- Notifications: startup, every 60th shared 2 s tick (120 s), and one read on
  card open when the last success is at least 60 s old. A failed attempt waits
  for the tick so a broken scope is not spawned on every click.
- Followers and stars: on Activity and every 900th shared tick (30 min); a
  failed pass waits for the next 30-minute window. The first pass is a silent
  activity baseline; later unseen followers/stars post one in-shell toast. The
  Activity feed shows up to three recent followers and the newest six stars.
- One notifications read and one profile read in flight; the client serializes
  all `gh` commands.
- Timeouts: 30 s for notifications (including pages), 15 s for followers and
  15 s for stars. The live check (notifications + followers + stars, four
  `gh` processes) took 4.66 s.
- No timer is added; the existing 2 s ticker supplies the 60-tick and 900-tick
  boundaries.
- A manual refresh has its own 60 s floor and refreshes the current tab. A 304
  keeps the cache and does not start that floor.

## Live check (read-only)

On 2026-12-05, `gh auth status` reported an authenticated account. A gated
`TestLiveReadOnly` (`OBAR_GH_LIVE=1`) read the real API through the new client:
6 unread notifications, an ETag, 160 followers, 5 recent logins and 3
starred repos. No title, login or token was printed. The owner's bar was
running throughout, so the new binary replaced it with `setsid` and no second
bar was left. The live Notifications card was captured at
`/tmp/opencode/github-live-card-v8.png` and the attached-tab mockup at
`/tmp/opencode/github-tabs-v8.png`; PR #74 merged as `2741211` and shipped in
0.6.0. The shipped clear-all `PUT notifications` was verified live (unread
`1 → 0`, no row returned). The fake-`gh` tests cover the PUT, the tabs, the
60 px rows, new-activity detection and the rate-limit backoff.
