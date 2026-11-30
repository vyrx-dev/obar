# 0015: Native in-shell notifications

Status: implemented on `feature/notifications` (2026-11-30, PR #66, live-checked);
not merged.

## Why

Noctalia owned the desktop notification daemon and was removed by the owner on
2026-11-30, so `org.freedesktop.Notifications` is unowned. The owner wants the
notification path inside obar rather than mako (about 20-30 MB) or swaync/fnott.
This decision records the shipped subset, the toast UI, the history/DND commands
and the lifecycle limits.

## Architecture

`internal/notify` has three layers:

- **`Server`** (`server.go`): one `godbus` session connection that exports
  `org.freedesktop.Notifications` at `/org/freedesktop/Notifications`, reads the
  model's queued emissions only from the main loop and watches
  `NameOwnerChanged`. The connection's read goroutine only mutates the
  mutex-guarded model and posts one wakeup; it never touches Wayland state and
  never calls the bus from a method handler.
- **`Manager`** (`model.go`): newest-first toast list, id allocation,
  replacement, a 20-toast bound, a 10-entry in-memory history, DND, hovered
  deadlines and exactly one `time.AfterFunc` covering the earliest expiry or
  close-animation completion. The timer only posts a wakeup; the main loop calls
  `Sweep(now)`.
- **`Group` + `strip`** (`group.go`, `layer.go`, `draw.go`): one lazy
  `obar-notify` overlay strip per output, created with the first visible toast
  and destroyed with the last. Each strip owns two shm buffers (340 x stack
  height x scale); all strips share the same newest-first stack.

Images are decoded off the bus. `Notify` normalises text and records the
generation stamp from `Manager.AddWithStamp`; the reply leaves the handler, then
a short-lived goroutine acquires a one-slot semaphore and decodes the image. The
toast paints immediately with its image column reserved, and the decoded picture
attaches only if the toast generation still matches. An idle bar has two module
goroutines (the godbus read loop and the ownership watch); a decode goroutine
exists only while a picture is being processed.

Wiring is `cmd/obar/notify.go` plus the `notifyUpdates`/`notifyEvents` channels,
the `Images()` result channel, bar add/remove/scale updates, the bar-edge change
and the opacity repaint in `cmd/obar/main.go`.

## Freedesktop subset

Methods: `Notify`, `CloseNotification`, `GetCapabilities`,
`GetServerInformation` (`obar`, `vyrx-dev`, the binary version, `1.2`).
Signals: `NotificationClosed` (`uu`; reasons 1 expired, 2 dismissed, 3
`CloseNotification`, 4 undefined) and `ActionInvoked` (`us`). Emissions are
queued in the model and sent from the main loop.

Capabilities are exactly `body`, `actions` and `icon-static`. Markup,
`persistence` and `action-icons` are deliberately not advertised; `<...>` tags
and entities are stripped anyway. Summary and body are capped at 1024 bytes and
the body at three lines.

Timeouts: `-1` or absent means the server default per urgency: low 3 s, normal
5 s, critical sticky (never auto-expires). `0` means the client owns the lifetime
until a click, right-click or `dismiss-all`; explicit positive values are honoured
and clamped to 100 ms-30 s. Critical with an explicit non-zero timeout uses the
client's value. `resident` does not change the timeout by itself: KDE Connect/ping
notifications (-1 + resident) auto-hide with the urgency default, text-share low
toasts use 3 s, and a pairing request with `0` stays sticky with its buttons. If
an action is invoked on a resident toast the toast stays open until the user
dismisses it or `--notify dismiss-all` runs. `restore` gives the toast the fresh urgency default rather
than its original timeout. There is no countdown or progress bar. `transient` notifications never enter history. Unknown
`replaces_id` creates a new toast. Replacing an id that is already closing is
ignored and creates a new toast.

Hints read: `urgency` (byte, uint32 or int32), `category`, `resident`,
`transient`, `image-data`, `image-path`, `desktop-entry`. Unknown hints and
sounds are ignored. `image-data` is ARGB32 channels 4 or RGB channels 3, capped
at 8 MP and 16 MB, rejected on a bad stride or truncation and downscaled once.
`image-path` is a `file://` URI, an absolute path or an icon name; remote URLs
are never fetched. App icons use the injected `tray.NamedIcon` through a bounded
8-entry cache. Images and app icons are decoded at `40 * max(output scale)` and
drawn at 28 px logical. The only surface the daemon speaks is the session bus;
there is no HTTP, OAuth or token reading.

## UI

Toasts sit opposite the bar: top-right with the default bottom bar, bottom-right
with `-position top`, always 16 px from the screen edge with `-margin` untouched.
They are right-aligned, newest at the edge, older push away with a 10 px gap, at
most three visible. Width is content-measured between 200 and 340 px, so a short
one-line toast does not force the maximum width; right edges stay aligned inside
the right-flush strip.

A toast is square like the bar and cards, `#121212` through the shared
`theme.WithSurfaceOpacity`, with a 1 px `#2a2a2a` border on all four edges and no
shadow. There is
no app-name line. Text starts at the 14 px padding unless the client sent
`image-data`, `image-path` or `app_icon`, in which case a 28x28
image is drawn on the left (blank while its decode is in flight, never a
placeholder icon). The title is 13/600 `#d0d0d0` on one 15 px line; the body is
12/400 `#a0a0a0` on up to three 14 px lines, with a 4 px gap and width ellipsis.
The title starts at the 14 px padding and the body follows a 4 px gap; there is
no close X and no header row. Only a critical notification carries a plain straight 2 px `#d08a8a` accent at
the left inner edge running the full toast height; low and normal have none.

Actions are a right-aligned 28 px row 8 px under the content, 12/600 with 8 px
padding and 6 px gaps, hover `#333333`. `default` is the body click and is never
rendered. A literal Dismiss/Close action is just one button, once. Left, middle
or right click anywhere on the body invokes `default` or dismisses with reason 2;
a button stops propagation, invokes its action and then dismisses.
Hover pauses the deadline and swaps the band to `#242424`.

Motion is the macOS-style horizontal entrance: the toast starts fully clipped
with its left edge at the output's right edge and slides left to its settled x
over 240 ms with `EaseOutQuint`, the same token as the menus; closing slides it
back out over 160 ms with `EaseInOutQuad`. Text is visible from the first frame,
there is no fade or bounce, reflow is instant, and the frame callback stops once
every toast has settled. The strip is anchored flush to the output's right edge
and is `outputWidth - minSettledToastX` wide (16 px + the widest settled toast,
356 px max at 1x), so the tween happens inside the surface and the buffer stays
bounded; buffers are freed when the stack empties. It is keyboard `KeyboardNone`,
has exclusive zone -1, and its input region is the settled toast rectangles from
the first frame, so clicks and actions work for the whole tween.

## History, DND and CLI

The manager keeps one in-memory history of the 10 most recent dismissed,
expired or DND-suppressed notifications, newest first. Consecutive duplicates
are collapsed, transient notifications do not enter history, and neither the
history nor DND is persisted. `restore` pops the newest entry and shows it as a
new toast with a new id; it bypasses DND because it is an explicit owner action.

The CLI uses the same display-scoped socket as `--wall`, `--menu` and `--bar`:

- `obar --notify` or `obar --notify list` prints the commands locally.
- `obar --notify history`, or `obar --menu notifications`, opens the history card
  on the focused output; the same command closes it. It is one 460 px card,
  capped at 372 px, centred on the output, with five 52 px two-line rows: title
  13/600 `#d0d0d0` with the 10/400 `#8a8a8a` relative time right-aligned on that
  line, then a 4 px gap and body 12/400 `#a0a0a0`; 14 px horizontal padding,
  hover `#333333`, and a critical 2 px full-height left accent. There is no
  source/app line. A bodyless row centres its title alone. Each row's right edge
  carries a 20 px delete box with a 12 px trash glyph (`U+F01B4`, `#505050` at
  rest/`#d08a8a` on hover); its click removes that history entry, keeps the card
  open and never restores. A 28 px dim non-interactive `… N more` row appears
  when older entries are hidden, and one static `no notifications` row when
  empty. Clicking the rest of a row restores it as a new toast with a fresh
  urgency timeout and closes the card; Escape, an outside click or the second
  command closes it. No timer while closed.
- `obar --notify dismiss-all` closes every retained toast with reason 2 and
  keeps each in history. It reports `ok dismissed N`.
- `obar --notify restore` shows the newest history entry and reports `ok <id>`,
  or `error history empty`.
- `obar --notify history` opens the history card described above.
- `obar --notify dnd [toggle|on|off]` changes or reports DND; bare `dnd` prints
  `on` or `off`. DND blocks new toasts (each is pushed to history and closed with
  reason 4) while existing visible toasts stay and still expire normally.
- One notify request is in flight at a time; a second gets `error busy`.

The owner's suggested binds are `Mod+N` → `obar --notify dnd toggle`,
`Mod+Shift+N` → `obar --notify restore`, and `Mod+Ctrl+N` →
`obar --notify dismiss-all`. Obar does not set keybinds.

## Name ownership

`RequestName` uses `AllowReplacement | DoNotQueue`. `PrimaryOwner` and
`AlreadyOwner` are accepted. Any other reply logs one line and leaves the
connection idle; `NameOwnerChanged` retries as soon as the name is free. If
another process replaces obar, it drops every toast, history entry and queued
signal (DND is kept), the main loop destroys the strips, and the module waits for
the next free window. It never queues, never steals with `ReplaceExisting` and
never fights a daemon that is starting at login.

## Limits and safety

- At most 20 toasts are retained; the oldest is dropped with reason 4 and one
  log line for the session. History is capped at 10.
- Expiry, close-animation completion and no other work use the one timer. A
  closed model stops it; an idle obar owns no wakeup from this module.
- Output removal destroys that output's strip; a scale or geometry change
  recreates it. A bar-edge change recreates every strip on the new side.
- The strip and its buffers are destroyed when the last toast leaves. One 340 px
  toast at 1x costs roughly 200 kB (two buffers); three cost about 0.6 MB while
  visible, and zero when empty. Idle module cost is the session connection and
  two goroutines; history holds only text and at most 10 small images.
- No sound, inline reply, per-app rules, notification centre or persisted state.
  No new Go dependency: `godbus` and `x/image/draw` were already used.

## Signal order

Signals are queued by the model and emitted by the main loop. The `Notify` handler
only queues a toast and starts the decode, so its reply is written before the
main loop can act; that ordering is practical, not a protocol guarantee. A
`CloseNotification` or queue-full signal is emitted after its handler returns,
but a client must not assume it arrives before or after any other reply.

## Tests

`internal/notify` covers the model and deadline rules (default, zero, positive,
critical sticky / resident not sticky, hover pause/resume, replace, replace-of-closing,
expiry/close/dismiss races, queue bound, signal order), history and DND
(dismiss-all ordering, restore, empty restore, duplicate collapse, 10-entry cap,
suppression, replace under DND, transient, expiry, name loss), text sanitising
and fitting, image-data channels 3/4, bad stride, truncation, the 8 MP cap and a
fuzz seed corpus, icon fallback and cache bound, adaptive width, image column,
top/bottom placement, hit testing, layer geometry, settled input rects, the group
lifecycle, pixel drawing with three stacked toasts, and a `dbus-daemon --session`
harness with `GetCapabilities`, `GetServerInformation`, `Notify`,
`CloseNotification`, signal delivery, a fake name holder, takeover and a
steal-and-recover case that asserts the model is cleared. A slow decoder proves
the `Notify` reply does not wait for the image. `notify-send` runs only on the
private bus. `cmd/obar` covers the notify flag, IPC parse and DND state output.
The real session bus is never used by tests.

## Live check (2026-11-30)

Built `/tmp/opencode/obar-notify-bin2`, briefly replaced the running main bar,
and restored the main worktree's `./obar` afterwards. Screenshot:
`/tmp/opencode/notify-redesign.png` (three stacked toasts: action row, X,
critical accent, aligned right edges; the later owner decision made the toasts
square, so that screenshot predates the square corners). A 128x128 image and a
1280x720 image rendered correctly. `Notify` reply wall time was 7-8 ms for
text-only, 128x128 and 1280x720 sends (process startup included), so the decode
does not block the reply. `--notify` list/dnd/on/off/toggle/dismiss-all/restore
worked on the live bar; DND suppressed a toast and `restore` showed it again.
The notification name was free after the test and the main bar was running again.

The same-day refinement pass added the full-height urgency accent and replaced the vertical travel with the
240 ms EaseOutQuint right-edge slide and 160 ms EaseInOutQuad close; the close X
was then removed, leaving the whole body as the click-to-close target. It
is covered by render tests (travel math, tight right-flush strip, first-frame
clip, mid-tween partial visibility, settled input rect, close direction and
duration, no replace re-slide, no idle frame loop, buffers freed on empty, at 1x
and 2x). No new live screenshot was taken because the running demo bar is the
previous binary and must not be restarted; `/tmp/opencode/notify-current.png` is
the owner's pre-refinement capture.
