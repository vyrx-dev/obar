# Progress

## Status

Phase 0 (research and stack decision): complete. The owner approved pure Go with a direct Wayland client on 2026-11-09. Phase 1 is next.

## Decision log

Newest first. One line each: date, decision, reason.

- 2026-11-09 - Stack: Go 1.27 + direct Wayland + `wl_shm` + FreeType + `godbus`; no UI toolkit. It measured 8.27 MB idle RSS, 12 shared libraries, 13.7 ms first frame and 40 ms CPU for five open/close cycles, against 58.5-59.3 MB / 108 libs for GTK and 23.08 MB / 44 libs for C++/cairo-Pango. See `docs/decisions/0001-stack.md`.
- 2026-11-09 - Keep only the Phase 0 measurements, notes and screenshots under `docs/research/phase-0-spikes/`; the spike source and dev shells were removed. The ADR is the durable artifact and the repo stays readable.
- 2026-11-09 - Bar facts confirmed from the owner's Waybar config: 28 px tall, bottom edge, Inter 11 px weight 600, `#121212`, module box `2px 2px 0 0` / `2px 6px`, cpu critical `#6b3a3a` at 92 %.
- 2026-11-09 - One phase per branch, merged with `--no-ff`; the old C++ attempt is tagged `archive/pre-reset-cpp` before removal.
- 2026-11-09 - FreeType, fontconfig and Inter are the only non-Go runtime dependencies. No GTK, Qt, QML, EGL or web runtime.

## Performance ledger

Measured after every phase on the real session: idle RSS, idle CPU over 60s, wakeups. A phase that makes a number noticeably worse needs a note.

| Phase | RSS idle (MB) | CPU idle (%) | Notes |
|---|---|---|---|
| 0 (three-label spike) | 8.27 | 0.00 | Pure-Go spike with one popup, 13.7 ms first frame, 2 process-wide context switches/60 s. Not a full bar. GTK cairo was 58.5-59.3 MB / 108 libs; C++ cairo-Pango was 23.08 MB / 44 libs. |

## Known issues

- Fractional scaling and viewporter are not implemented; the Phase 0 spike ran at scale 1.0 only. Add `wp_fractional_scale_v1` + `wp_viewporter` before Phase 11.
- The system tray and dbusmenu were not prototyped. They are the largest remaining integration risk (Phases 9-10).
- The old C++ implementation is preserved at tag `archive/pre-reset-cpp`, not in the current tree.
- The Waybar temperature module is intentionally not ported; the brief excludes temperature.
