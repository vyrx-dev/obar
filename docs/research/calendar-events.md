# Calendar events research

Status: deferred, not scheduled. Phase 10.9 ships a plain read-only month grid
with no event data. This file records the references and the optional later path
so the decision survives a context reset.

## What the references do

- **Omarchy** has no calendar events. Its calendar is a month view only, which is
  the model Phase 10.9 follows.
- **Noctalia** has a calendar tab in its control centre with Google/CalDAV sync,
  up to three event dots per day, and reminders. Its cache is encrypted and
  it exposes no IPC for other clients. Relevant code:
  `noctalia/src/shell/calendar/` and
  `noctalia/src/shell/control_center/tabs/calendar_tab.cpp`; the bar clock opens
  the tab through `noctalia/src/shell/bar/widget_gesture_defaults.cpp`.
- **Tide** has no calendar-event integration. It draws a 5 px note dot at a
  day's top-right when that date has a note (`CalendarLayer.qml`), and the note
  lives in a separate card. That is a local note, not a synced event.

Noctalia is the only reference with real event data, and it is also the only one
that sends reminders.

## Machine state (2026-11-27)

- Noctalia runs at the top and owns Google sync, up to three event dots and
  reminders. The owner will remove Noctalia once obar is fully done.
- `gcalcli`, `khal` and `vdirsyncer` are not installed (`command -v` finds none),
  and there is no `~/.config/gcalcli`.
- Obar has no Google OAuth, CalDAV client, credentials, event store or HTTP
  calendar path. The bar keeps no event data at all.

## Why it is deferred

A second sync and reminder path would duplicate Noctalia's notifications while
both run, and it would add a CLI plus credential and cache handling to obar. The
brief does not ask for events. Event dots therefore stay out of Phase 10.9 and
out of the scheduled list; they are an optional item under 10.10, after Noctalia
is removed.

## Optional future design: `gcalcli` dots

Only if the owner asks after removing Noctalia:

- Fetch on card open only, never on a timer. Obar shells out to the external
  `gcalcli` for a short date range around the shown month and draws one 5 px dot
  at the top-right of each day that has at least one event. One dot per day, not
  one per event.
- `gcalcli` keeps its own OAuth token and config. Obar never reads, passes or
  logs the token, makes no HTTP request and adds no Go dependency; a missing or
  failing CLI draws no dots, logs once and leaves the grid working.
- No obar notifications, no event titles or popovers in v1, and day clicks stay
  inert. Reminders remain Noctalia's until the owner removes it; after that they
  are out of scope unless the owner asks separately.
- The dot colour should be a secondary tone (`#8a8a8a` proposed) so today's
  `#333333` block and the day number stay the strongest marks.
- The exact `gcalcli` subcommand and output format must be checked at
  implementation time; the CLI is not installed here, so nothing about its
  output was verified on this machine.

No code, dependency, config key or timer exists for this design.
