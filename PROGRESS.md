# Progress

## Status

Phase 6 (CPU, RAM, disk): complete. Phase 7 (Wi-Fi label) is next.

## Decision log

Newest first. One line each: date, decision, reason.

- 2026-11-09 - CPU, memory and disk share one 2 s ticker in `internal/system`; memory refreshes every tick and disk every 15th tick (30 s), so no second timer exists. Reason: matches the Waybar intervals with one wakeup source and no polling loop per module.
- 2026-11-09 - Readings use Waybar's exact formulas: CPU from the aggregate `/proc/stat` line as `100 * (1 - Δ(idle+iowait)/Δtotal)`, memory as `MemTotal - MemAvailable` in GiB to one decimal, disk as floored `(f_blocks - f_bfree) * 100 / f_blocks` on `/`. Labels are `cpu <n>%`, `mem <n.n>gb`, `disk <n>%` in the right-side order nix → cpu → mem → disk → volume → battery → clock, with 14 px text gaps. Reason: same numbers and spacing as the bar being replaced.
- 2026-11-09 - CPU turns `#6b3a3a` at >= 92 % and stays `#d0d0d0` below it; the threshold is the owner's Waybar `states.critical`. Reason: matches the reference and keeps a single colour rule.
- 2026-11-09 - A failed `/proc/stat`, `/proc/meminfo` or `statfs` read logs once and keeps the last good value on screen; the `--` placeholder appears only before the first successful read. Reason: a transient read failure must not blank a live label or take the bar down.
- 2026-11-09 - 10-minute soak: start 13.17 MB, end/peak ~16.5 MB, plateau after ~6 minutes, +12 KB over the last 5.5 minutes, threads settle at 15. The 2 s ticker explains the ~1033 context switches per 60 s and the heap plateau (two bars × 30 ticks/min), not a leak, and CPU stays 0.00 %. Reason: records the Phase 6 cost and its known source.
- 2026-11-09 - Nix update stats `/etc/nixos/flake.lock` directly instead of running the owner's last-updated-nix script, and prints whole days as `❄  8d`: `<7` ok `#d0d0d0`, `7–13` warning `#7a8b6e`, `14+` critical `#6b3a3a`, missing file `❄  ?` critical. Reason: same answer with no subprocess in the bar.
- 2026-11-09 - Nix refresh is inotify on `/etc/nixos` (modify, attrib, close-write, create, moved, delete) plus a 1800 s ticker for the midnight day rollover. Only a changed day count or presence signals a repaint, the watch is re-armed after a directory replacement, and errors log once per distinct failure. Reason: instant refresh on real changes, one timer as a safety net, and an idle bar never wakes.
- 2026-11-09 - The Nix glyph `U+F2DC` comes from `CaskaydiaCove Nerd Font:weight=semibold`, added to the flake, with two spaces after the glyph to match the owner's format string. Reason: Inter has no private-use glyph, and the semibold fallback keeps the 9 px glyph and 3 px gap of the reference.
- 2026-11-09 - Nix update has no click action and no TUI. Any menu belongs to the Phase 10 Tide-style menus. Reason: keeps the Phase 4 no-TUI rule and the label-only scope of this phase.
- 2026-11-09 - The owner overrode the Waybar `on-click` actions: no module launches a TUI or external menu. Volume left-click is now a no-op, reserved for the Phase 10 in-bar volume menu; right-click mute and 5 % scroll remain. Reason: module clicks belong to in-bar Tide-style menus, not terminal programs.
- 2026-11-09 - Volume is event-driven: `pactl subscribe` is filtered to `change` events on sinks and the server, and each match queues one `wpctl get-volume @DEFAULT_AUDIO_SINK@` query. No timer and no polling. Reason: PipeWire already emits the change, and a poll would wake an idle bar.
- 2026-11-09 - One audio worker goroutine runs every `wpctl` call, coalescing queued scroll notches and mute toggles into a single set/query pass, with a 2 s timeout per command; `Close` kills the `pactl subscribe` child and the fatal paths run the same shutdown. Reason: a subprocess must never block the Wayland dispatch, and no child may outlive the bar.
- 2026-11-09 - Volume sits immediately left of the battery in the right-side order volume → battery → clock, as `vol <n>%`, `vol muted` or `vol --`, semibold 11 px, `#d0d0d0`, 14 px text gap. Muting changes only the text because the owner's Waybar has no muted colour. Reason: matches the reference layout and Waybar's format rules.
- 2026-11-09 - Right-click toggles mute, left-click spawns `foot -e wiremix`, and one wheel notch changes the volume by 5 %, matching the owner's Waybar actions. Coalesced notches are capped at 20 so a fast spin cannot become an absurd `wpctl` argument. Reason: same actions as the bar being replaced, without adding a menu.
- 2026-11-09 - No animation in Phase 4: volume and mute changes repaint the label directly. All Tide-style animation stays in Phase 10. Reason: the phase only asks for the label and actions, and animation must not raise idle cost.
- 2026-11-09 - Battery draws as `bat <n>%` immediately left of the clock, with `bat --` when no reading exists and `#8fa3ad` only while UPower state is 1 (charging). The hit box adds the module padding around the text. Reason: matches the right-side order and Waybar's colour rule without inventing extra state.
- 2026-11-09 - First popup is an overlay card anchored above the battery plus a full-output top-layer catcher; outside click, Escape, row select and a second battery click all close it. Surfaces hide and are reused rather than destroyed, and stale pointer/keyboard enter events for dead surfaces are dropped. Reason: destroying a surface under the pointer crashes go-wayland's generated dispatcher.
- 2026-11-09 - Profiles come from `powerprofilesctl list/get/set`, called only on open and select, prefetched and cached off the Wayland dispatch path. Reason: a subprocess must never block input; the cache may be one open behind, which the background refresh corrects.
- 2026-11-09 - No animation in Phase 3: the popup opens raw. All Tide-style animation, rounded corners and morphing stay in Phase 10. Reason: Phase 3 only needs a working first popup, and animation must not raise idle cost.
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
| 6 (cpu/mem/disk) | 14.54 | 0.00 | Two bars + clock + UPower battery + volume + nix watch + one shared 2 s CPU/memory ticker (disk every 30 s), 11 threads, 12 shared libraries, 6.553 MB binary. 0 CPU ticks and ~1033 process-wide context switches/60 s from the ticker; first frame 45.58 ms. 10-minute soak: start 13.17 MB, end/peak ~16.5 MB, plateau after ~6 min (+12 KB over the last 5.5 min), threads settle at 15. |
| 5 (nix update) | 12.83 | 0.00 | Two bars + clock + UPower battery + volume + the nix inotify watch, 10 threads, 12 shared libraries, 6.51 MB binary. 0 CPU ticks and 79 process-wide context switches/60 s; first frame 45.1 ms. The 30 min day-rollover tick did not fire in the 60 s sample. |
| 4 (volume) | 12.60 | 0.00 | Two bars + clock + UPower battery + `pactl subscribe` watcher, 10 threads, 12 shared libraries, 6.48 MB binary. 0 CPU ticks and 78 process-wide context switches/60 s (the sleeping `pactl` child accounts for about 60); first frame 34.5 ms. No timer while the subscription is connected. |
| 3 (battery + popup) | 12.14 | 0.00 | Two bars + clock + UPower battery, 10 threads, 12 shared libraries, 6.42 MB binary. 0 CPU ticks and 79 process-wide context switches/60 s; first frame 28.7 ms. Menu open/close: 10/10 same-point toggles, catcher buffer transient on close. |
| 2 (clock) | 11.21 | 0.00 | Two bars + clock, 7 threads, 12 shared libraries, 5.92 MB binary. 105 context switches/60 s come from one minute-boundary repaint burst; steady state is zero. First commit 27.5 ms. godbus added for the logind resume watch. |
| 1 (bar + workspaces) | 9.43 | 0.00 | Two 28 px bars, 7 threads, 2 process-wide context switches/60 s, 14.6 ms first commit, 12 shared libraries, 5.45 MB binary, 5.47 s cold build. Live samples ranged 9.2-10.8 MB. |
| 0 (three-label spike) | 8.27 | 0.00 | Pure-Go spike with one popup, 13.7 ms first frame, 2 process-wide context switches/60 s. Not a full bar. GTK cairo was 58.5-59.3 MB / 108 libs; C++ cairo-Pango was 23.08 MB / 44 libs. |

## Known issues

- The shared 2 s CPU/memory ticker raises process-wide context switches to about 1033 per 60 s with two bars (30 ticks/min each) and produces the heap plateau at ~16.5 MB; CPU remains 0.00 % and the plateau is flat, so it is timer cost rather than a leak.
- The CPU critical boundary is unit-tested at exactly 92 %, but a live 92 %+ reading was only observed at 99 %; the red `#6b3a3a` was verified live at that point.
- `/` on this host is not ZFS, so the disk formula was not exercised against ZFS ARC accounting; it matches `statfs("/")` on the tested filesystem.
- The 30 minute day-rollover tick did not fire in the 60 s idle sample. Day rollover itself is unit-tested only; the live check changed the file mtime, not the clock.
- The Nerd Font fallback is required: without `CaskaydiaCove Nerd Font` installed, the Nix glyph renders blank while the day count still shows.
- The Nix label uses two spaces after the glyph to match the owner's format string, so it differs from the one-space example in older notes.
- The live mtime check modified the user-owned `/etc/nixos/flake.lock` and restored epoch `1793454299`; do not repeat it on a lock file that is not disposable.
- niri's virtual pointer rewrites `axis_source` to continuous and drops `axis_stop`, so the scroll reset paths (source change, axis stop, focus leave) are unit-tested only; a real wheel still steps 5 % per notch.
- Keyboard media keys could not be exercised. External change verification used `pactl`/`wpctl` instead, and mute, default-sink changes and reconnect were confirmed.
- The audio subscription backoff resets only after 3 s of uptime, so a `pactl subscribe` that dies sooner keeps the previous retry delay (bounded at 30 s).
- The first paint can show `vol --` for one frame before the initial `wpctl` query returns; the query deliberately runs off the startup path.
- The charging colour `#8fa3ad` is wired to UPower state 1, but the test machine was pending-charge, so it could not be observed. Verify on a machine that is actually charging.
- Output hotplug and reconfigure were not exercised in Phase 3. The menu teardown path is the same one used on shutdown, but a live unplug with a menu open is untested.
- The cached power-profile list can be one open behind: opening from cache refreshes in the background and the next open shows the newer list. `set` updates the current marker immediately.
- The menu catcher's shm buffer is freed on close, but Go's heap retains some of the allocation; idle RSS settles above the pre-menu figure rather than returning exactly to it.
- A hidden menu surface is parked on the Background layer, so `niri msg layers` reports it there even though it is unmapped and invisible.
- Fractional scaling and viewporter are not implemented; the bar supports integer scale only. A scale change recreates the bar. Add `wp_fractional_scale_v1` + `wp_viewporter` before Phase 11.
- Niri suppresses layer surfaces on an output while a fullscreen window covers it, so the HDMI bar disappears behind fullscreen video. The surface remains in the layer list and returns when the fullscreen window closes.
- `niri msg action focus-workspace N` is clamped to existing workspaces; it does not create an empty one. Dynamic workspace creation/removal is handled through `WorkspacesChanged`, but was not exercised by an IPC-created workspace.
- A real suspend/resume was not exercised. The logind `PrepareForSleep(false)` watcher is implemented and the SIGSTOP/SIGCONT test refreshed to the current minute. If logind is unavailable, resume can leave the pre-suspend minute visible for up to 60 s.
- `first-frame-us` is measured at the first buffer commit, not at compositor presentation.
- If niri's event stream is unavailable, the reader retries with a 1 s to 30 s backoff. This is a failure path only; a connected bar has no timer.
- The system tray and dbusmenu were not prototyped. They are the largest remaining integration risk (Phases 9-10).
- The old C++ implementation is preserved at tag `archive/pre-reset-cpp`, not in the current tree.
- The Waybar temperature module is intentionally not ported; the brief excludes temperature.
