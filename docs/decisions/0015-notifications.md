# 0015: Native in-shell notifications

Status: implemented on `feature/notifications` (2026-11-30, PR #66); awaiting
the live check. No merge yet.

## Why

Noctalia owned the desktop notification daemon and was removed by the owner on
2026-11-30, so `org.freedesktop.Notifications` is unowned. The owner wants the
notification path inside obar rather than mako (about 20-30 MB) or swaync/fnott.
The 2026-11-30 research estimated one godbus daemon at 1.1-1.8k lines, 0.3-0.6 MB
hidden and 1.5-2.5 MB for a visible stack, with no idle timer. This decision
records the shipped subset, the toast UI and the lifecycle limits.

## Architecture

`internal/notify` has three layers:

- **`Server`** (`server.go`): one `godbus` session connection that exports
  `org.freedesktop.Notifications` at `/org/freedesktop/Notifications`, reads the
  model's queued emissions only from the main loop and watches
  `NameOwnerChanged`. The connection's read goroutine only mutates the
  mutex-guarded model and posts one wakeup; it never touches Wayland state and
  never calls the bus from a method handler.
- **`Manager`** (`model.go`): newest-first toast list, id allocation,
  replacement, a 20-toast bound, hovered deadlines and exactly one
  `time.AfterFunc` covering the earliest expiry or close-animation completion.
  The timer only posts a wakeup; the main loop calls `Sweep(now)`.
- **`Group` + `strip`** (`group.go`, `layer.go`, `draw.go`): one lazy
  `obar-notify` overlay strip per output, created with the first visible toast
  and destroyed with the last. Each strip owns two shm buffers (360 x stack
  height x scale); all strips share the same newest-first stack.

Wiring is `cmd/obar/notify.go` plus four places in `cmd/obar/main.go`: the
`notifyUpdates` wakeup, `notifyEvents` clicks/hover, a sync on bar add/remove,
and a sync on a bar-edge change. The global opacity toggle repaints a visible
strip.

## Freedesktop subset

Methods: `Notify`, `CloseNotification`, `GetCapabilities`,
`GetServerInformation` (`obar`, `vyrx-dev`, the binary version, `1.2`).
Signals: `NotificationClosed` (`uu`; reasons 1 expired, 2 dismissed, 3
`CloseNotification`, 4 undefined) and `ActionInvoked` (`us`). Emissions are
queued in the model and sent from the main loop after the method reply, never
inline in a handler.

Capabilities are exactly `body`, `actions` and `icon-static`. Markup,
`persistence` and `action-icons` are deliberately not advertised; `<...>` tags
and entities are stripped anyway so a client that ignores the capabilities still
draws readable text. Summary and body are capped at 1024 bytes, the body at three
lines.

Timeouts: `-1` means the 5 s default unless urgency is critical, which is sticky;
`0` means the client owns the lifetime; positive values are honoured; `resident`
is sticky too. Unknown `replaces_id` creates a new toast. Replacing an id that is
already closing is ignored and creates a new toast, so a late update never
hijacks a bubble that is leaving.

Hints read: `urgency` (byte, uint32 or int32, normalised), `category`, `resident`,
`transient`, `image-data`, `image-path`, `desktop-entry`. Unknown hints,
suppressed sounds and sound names are ignored. `image-data` is ARGB32 channels 4
or RGB channels 3, capped at 8 MP and 16 MB, rejected on a bad stride or
truncation and downscaled once to 48x48. `image-path` is a `file://` URI, an
absolute path or an icon name; remote URLs are never fetched. App icons use the
injected `tray.NamedIcon` through a bounded 8-entry, 48x48 cache. The only
surface the daemon speaks is the session bus; there is no HTTP, OAuth or token
reading.

## UI

Toasts sit opposite the bar: top-right with the default bottom bar, bottom-right
with `-position top`, always 16 px from the screen edge with `-margin` untouched.
They are right-aligned, newest at the edge, older push away with a 12 px gap, at
most three visible. A toast is 360 px wide, square, `#121212` (the shared
`theme.WithSurfaceOpacity` base), with a 1 px `#2a2a2a` border on all four edges
and no shadow.

Inside: 12 px padding, a 40x40 centre-cropped image (placeholder `U+F0E0` at
24 px in `#505050`), a text column at x=64 with the app name 10/400 `#8a8a8a`,
the title 12/600 `#d0d0d0` on one line and the body 11/400 `#a0a0a0` on up to
three 15 px lines, each width-ellipsised. Actions are a right-aligned 28 px row
8 px under the body, 12/600 with 8 px padding and 6 px gaps, hover `#333333`.
A 2 px full-height urgency accent sits at the left inner edge: low `#333333`,
normal `#505050`, critical `#d08a8a`. The close glyph `U+F0156` at 14 px
`#8a8a8a` sits in a 24 px box at the top right.

Left click invokes `default` when the client supplied it, otherwise dismisses with
reason 2; a non-default action button invokes that action and then dismisses; the
close glyph and right click dismiss with reason 2. Hover pauses the deadline and
swaps the band to `#242424`; action buttons take `#333333` under the pointer.
There is no progress bar, icon column, history view or inline reply.

Motion is frame-driven with no idle timer: a 160 ms enter and a 120 ms close with
`EaseOutCubic` and 12 px of travel from the screen edge. The strip keeps that
12 px band so motion never resizes a buffer, reflow is instant, and the frame
callback stops as soon as every toast has settled. The strip is keyboard
`KeyboardNone`, has exclusive zone -1, and its input region is only the drawn
toast rectangles (the travel band and gaps are click-through).

## Name ownership

`RequestName` uses `AllowReplacement | DoNotQueue`. `PrimaryOwner` and
`AlreadyOwner` are accepted. Any other reply logs one line and leaves the
connection idle; `NameOwnerChanged` retries as soon as the name is free. If
another process replaces obar, it records the loss and waits for the next free
window. It never queues, never steals with `ReplaceExisting` and never fights a
daemon that is starting at login. While another process owns the name, obar
serves no notifications.

## Limits and safety

- At most 20 toasts are retained; the oldest is dropped with reason 4 and one
  log line for the session.
- Expiry, close-animation completion and no other work use the one timer. A
  closed model stops it; an idle obar owns no wakeup from this module.
- Output removal destroys that output's strip; a scale or geometry change
  recreates it. A bar-edge change recreates every strip on the new side.
- The strip and its buffers are destroyed when the last toast leaves. One visible
  toast at 1x costs roughly 150 kB (two buffers); three cost about 0.9 MB while
  visible, and zero when empty.
- No history, persistence, sound, inline reply, per-app rules, DND switch,
  notification centre or persisted state. No new Go dependency: `godbus` and
  `x/image/draw` were already used.

## Tests

`internal/notify` covers the model and deadline rules (default, zero, positive,
critical/resident sticky, hover pause/resume, monotonic ordering, replace,
replace-of-closing, expiry/close/dismiss races, queue bound, signal order), text
sanitising and fitting, image-data channels 3/4, bad stride, truncation, the
8 MP cap and a fuzz seed corpus, icon fallback and cache bound, layout geometry,
top/bottom placement, hit testing, the group lifecycle and strip recreation,
pixel drawing, and a `dbus-daemon --session` end-to-end harness with
`GetCapabilities`, `GetServerInformation`, `Notify`, `CloseNotification`, signal
delivery, a fake name holder and takeover, a steal-and-recover case, and
`notify-send` on the private bus. The real session bus is never used by tests.

## Live check still required

Nothing has been started on the owner's session. The remaining check is visual
and behavioural: start a bottom bar, run `notify-send`, a browser and a volume
OSD-free client, confirm placement opposite the bar, the enter/close motion,
hover pause, actions, image and icon fallbacks, the close glyph and right click,
`NotificationClosed`/`ActionInvoked` on the real bus, and that a second daemon
starting at login is not fought. Idle RSS, thread count and `niri msg layers`
must be measured then; the figures above are estimates, not measurements.
