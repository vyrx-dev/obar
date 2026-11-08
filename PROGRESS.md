# Progress

## Status

Phase 2 (clock): complete. Phase 3 (battery and power-profile popup) is next.

## Decision log

Newest first. One line each: date, decision, reason.

- 2026-11-09 - Clock: `%H:%M`, `#d0d0d0`, Inter 11 px weight 600, right inset 8 px (2 px margin + 6 px padding). Reason: matches the Waybar module box; the semibold TTC face is index 12, not face 0.
- 2026-11-09 - Clock timing: one timer to the next minute boundary, re-armed if a wall-clock slew wakes it early; logind `PrepareForSleep(false)` sends one repaint after resume. Reason: no per-second wakeups and no stale minute after suspend.
- 2026-11-09 - `godbus/dbus/v5` v5.2.4 added for the logind resume watch; it will also serve battery, MPRIS and the tray in later phases. Reason: correct suspend handling needs an event, not a poll.
- 2026-11-09 - Phase 2 visual evidence is `docs/reference/phase2-edp-bar.png`; same-minute pixels are identical, the next minute differs, and a SIGSTOP/SIGCONT test showed the current minute. Reason: verifies the timer and paint-time sampling.
- 2026-11-09 - Phase 1 bar: one layer-shell surface per output, bottom edge, 28 px, `#121212`, exclusive zone 28, namespace `obar`, layer top. Reason: matches the owner's Waybar and leaves windows above the bar.
- 2026-11-09 - Workspace cells: 16 px wide starting at x=1, active `#333333` full height, active text `#a0a0a0`, inactive `#505050`, Inter 11 px regular. Reason: pixel check against the reference gives active block x=1..16 and text rows 11..18.
- 2026-11-09 - Workspace data comes from niri's `$NIRI_SOCKET` JSON event stream. Only `WorkspacesChanged` and `WorkspaceActivated` repaint; window and title events are read and discarded. Reason: no polling and no redraws on unrelated window activity.
- 2026-11-09 - Connector names come from `wl_output` v4, not xdg-output. Integer scale only; a scale or connector-name change recreates that output's bar. Reason: niri exposes names on wl_output v4 and both current outputs are scale 1.
- 2026-11-09 - FreeType uses the normal target with forced autohinting. Reason: light hinting left 11 px digits at partial coverage and visibly dimmer than the reference.
- 2026-11-09 - Keep only the clean eDP bar crop as Phase 1 visual evidence. The HDMI bar is present but niri suppresses layer surfaces while a fullscreen window covers that output.
- 2026-11-09 - Stack: Go 1.27 + direct Wayland + `wl_shm` + FreeType + `godbus`; no UI toolkit. It measured 8.27 MB idle RSS, 12 shared libraries, 13.7 ms first frame and 40 ms CPU for five open/close cycles, against 58.5-59.3 MB / 108 libs for GTK and 23.08 MB / 44 libs for C++/cairo-Pango. See `docs/decisions/0001-stack.md`.
- 2026-11-09 - Keep only the Phase 0 measurements, notes and screenshots under `docs/research/phase-0-spikes/`; the spike source and dev shells were removed. The ADR is the durable artifact and the repo stays readable.
- 2026-11-09 - Bar facts confirmed from the owner's Waybar config: 28 px tall, bottom edge, Inter 11 px weight 600, `#121212`, module box `2px 2px 0 0` / `2px 6px`, cpu critical `#6b3a3a` at 92 %.
- 2026-11-09 - One phase per branch, merged with `--no-ff`; the old C++ attempt is tagged `archive/pre-reset-cpp` before removal.
- 2026-11-09 - FreeType, fontconfig and Inter are the only non-Go runtime dependencies. No GTK, Qt, QML, EGL or web runtime.

## Performance ledger

Measured after every phase on the real session: idle RSS, idle CPU over 60s, wakeups. A phase that makes a number noticeably worse needs a note.

| Phase | RSS idle (MB) | CPU idle (%) | Notes |
|---|---|---|---|
| 2 (clock) | 11.21 | 0.00 | Two bars + clock, 7 threads, 12 shared libraries, 5.92 MB binary. 105 context switches/60 s come from one minute-boundary repaint burst; steady state is zero. First commit 27.5 ms. godbus added for the logind resume watch. |
| 1 (bar + workspaces) | 9.43 | 0.00 | Two 28 px bars, 7 threads, 2 process-wide context switches/60 s, 14.6 ms first commit, 12 shared libraries, 5.45 MB binary, 5.47 s cold build. Live samples ranged 9.2-10.8 MB. |
| 0 (three-label spike) | 8.27 | 0.00 | Pure-Go spike with one popup, 13.7 ms first frame, 2 process-wide context switches/60 s. Not a full bar. GTK cairo was 58.5-59.3 MB / 108 libs; C++ cairo-Pango was 23.08 MB / 44 libs. |

## Known issues

- Fractional scaling and viewporter are not implemented; the bar supports integer scale only. A scale change recreates the bar. Add `wp_fractional_scale_v1` + `wp_viewporter` before Phase 11.
- Niri suppresses layer surfaces on an output while a fullscreen window covers it, so the HDMI bar disappears behind fullscreen video. The surface remains in the layer list and returns when the fullscreen window closes.
- `niri msg action focus-workspace N` is clamped to existing workspaces; it does not create an empty one. Dynamic workspace creation/removal is handled through `WorkspacesChanged`, but was not exercised by an IPC-created workspace.
- A real suspend/resume was not exercised. The logind `PrepareForSleep(false)` watcher is implemented and the SIGSTOP/SIGCONT test refreshed to the current minute. If logind is unavailable, resume can leave the pre-suspend minute visible for up to 60 s.
- `first-frame-us` is measured at the first buffer commit, not at compositor presentation.
- If niri's event stream is unavailable, the reader retries with a 1 s to 30 s backoff. This is a failure path only; a connected bar has no timer.
- The system tray and dbusmenu were not prototyped. They are the largest remaining integration risk (Phases 9-10).
- The old C++ implementation is preserved at tag `archive/pre-reset-cpp`, not in the current tree.
- The Waybar temperature module is intentionally not ported; the brief excludes temperature.
