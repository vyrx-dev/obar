# Phase 0 spike evidence

Phase 0 built three throwaway spikes to choose the Obar stack. The spike source
and its dev shells were removed after the decision; this directory keeps the
measurements, notes, screenshots and the measurement harness so the numbers can
be audited.

- Decision: `docs/decisions/0001-stack.md`
- Results: `REMEASURED.md`
- Per-spike notes: `notes/`
- Raw runs: `measurements/`
- Screenshots: `screenshots/`
- Harness: `measure.sh`

## What each spike did

Each spike drew a 28 px full-width bottom bar (`#121212`, exclusive zone 28),
three labels (`ws 1`, `cpu 11%`, `21:27`, `#d0d0d0`, Inter 11 px/600), and a
220x140 popup anchored above the clicked label (`#202125`, radius 12) with a
200 ms ease-out grow (scale 0.92 -> 1.0, opacity 0 -> 1). A second click or
Escape closed the popup; SIGUSR1 toggled it for measurement.

- `gotk4`: Go + gotk4 + gtk4-layer-shell, cairo and Vulkan renderers.
- `go-wayland`: Go + go-wayland + generated layer-shell + shm/FreeType.
- `cpp-cairo`: C++20 + wayland-client + layer-shell + cairo/Pango.

## Measurement method

`measure.sh` started the binary on the live niri session, waited for the
binary's `first-frame-us=` line, sampled `/proc` `VmRSS` and CPU ticks for 60 s,
sent ten SIGUSR1 toggles (five open/close cycles), and recorded `ldd` count and
binary size. Idle wakeups are reported as context switches summed over every
thread in `/proc/<pid>/task/*/status`; context switches are a wakeup proxy, not a
perf counter.

The measurements are from one machine (niri 26.04, HDMI-A-1, 1920x1080, scale 1).
RSS includes shared mappings; it is not PSS. Read `REMEASURED.md` for the caveats
before quoting a number.
