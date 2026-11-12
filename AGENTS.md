# Obar

A lightweight Wayland status bar. Full-width, edge-to-edge, visually a replica of the owner's Waybar, with Tide Island-style interactive menus added step by step. Priorities: low memory and CPU, few dependencies, code a stranger can read.

The owner's full brief is `docs/brief.md`. Read it only when scope is unclear.

## Start of every session

1. `PROGRESS.md` - what exists, decisions made, performance ledger
2. `TODO.md` - what is next
3. `PIPELINE.md` - the prompt for the current phase

Do not open the reference repos (Tide Island, Noctalia) unless the phase says so. Delegate that reading to an `explore` subagent and keep only its summary.

## Stack

Go 1.27+, no UI toolkit. Decided in `docs/decisions/0001-stack.md`; the owner approved it on 2026-11-09.

- Rendering: one `wl_shm` ARGB8888 layer surface per output, `zwlr_layer_shell_v1`, a small custom canvas, FreeType text through cgo. No GTK, Qt, QML, EGL or web runtime.
- Wayland: `internal/wl`, adapted from wlbar (MIT, attribution kept) and the generated layer-shell protocol. Direct `wayland-client`; no compositor-specific IPC for the bar itself.
- D-Bus: `godbus/dbus/v5` for MPRIS, UPower, NetworkManager, power profiles and the StatusNotifierItem watcher/host; first use is the logind resume watch. The SNI host and watcher are hand-written in `internal/tray`; the same package reads each item's `com.canonical.dbusmenu` over a short-lived, sender-scoped connection while its card is open.
- Build: a Go module plus `flake.nix` so it builds without global packages. FreeType, fontconfig, Inter and the CaskaydiaCove Nerd Font fallback are the only non-Go runtime dependencies of the bar itself; `x/sys/unix` provides inotify. The optional Phase 11 AI usage module also shells out to the external `ai-usagebar` CLI when it is installed. Tray SVG icons use `github.com/srwiley/oksvg` plus `github.com/srwiley/rasterx` (MIT, compiled in, pulling `x/net` and `x/text` indirectly) because KDE Connect ships an SVG-only icon and no external rasteriser is installed; a pixmap or PNG icon never needs them.
- Performance contract: Phase 10.2 measures 20.9-21.0 MB idle RSS (21,412-21,544 kB at 60 s), 0.25-0.33 % idle CPU, 15-20 CPU ticks, 2,548-4,708 context switches per 60 s and 15-17 threads; the 10.2 binary is 10,902,216 B (10.902 MB) with 12 shared libraries and a 138.7-144.6 ms first frame. Phase 10.4 measures 23,136 kB at 60 s (22.59 MB), 0.23 % idle CPU, 14 ticks, 2,741 context switches, 16 threads, an 11,273,880 B binary and a 159.941 ms first frame; a closed media card reads no position, loads no art and starts no picker work. Phase 10.4b measures 22.34 MB, 0.22 %, 13 ticks, 2,577 context switches, 15 threads and an 11,315,064 B binary. Phase 10.6 measures 23,416 kB at 60 s (22.87 MB), 0.25 % idle CPU, 15 ticks, 2,887 context switches, 14 threads, an 11,463,032 B binary and a 187.173 ms first frame; a closed CPU card reads no sensor and no loadavg file, and its ring costs one int append per 2 s tick. The ticks come from the shared 2 s tick, mostly the recording dot's `/proc` scan; the ticker alone is about 1033 context switches. The bar drag adds no timer (one stopped `time.AfterFunc` per press) and each dragged bar parks up to two hidden preview surfaces with no buffer. One shared 2 s ticker drives CPU and memory; the clock wakes once per minute, nix update watches its directory with inotify and ticks only every 30 minutes, battery, volume and network changes arrive as UPower, `pactl` and NetworkManager signals, MPRIS reads only on `NameOwnerChanged` and `PropertiesChanged`, plus `Position` on open and on the 2 s tick while the media card is open, and the tray reacts only to SNI registrations and item signals. The full bar must stay at or below Waybar.

The owner runs NixOS with niri 26.04. Noctalia runs at the top; obar defaults to the bottom, so they do not overlap. A top obar clears Noctalia's popup with `-margin 30`. Waybar must not be running while testing.

## Directory layout

```text
cmd/obar/main.go          entry point, flags, wiring
internal/wl/              Wayland client, layer-shell, shm, seat, event loop
internal/wl/proto/        generated layer-shell protocol binding
internal/render/          canvas, text, shapes, easing
internal/niri/            niri workspace JSON event stream
internal/clock/           minute-boundary timer and logind resume watch
internal/nixupdate/       flake.lock mtime, inotify watch, 30 min day tick
internal/system/          one 2 s ticker for CPU and memory, disk every 30 s,
                          the CPU thread count and its 30-sample history ring,
                          the on-demand CPU temperature and load average, plus
                          the recording /proc scan
internal/network/         NetworkManager primary connection and Wi-Fi label events
internal/bar/             bar layout, module wiring, hit testing, drag gesture
internal/battery/         UPower device snapshot and property signals
internal/audio/           default sink/source and device/app levels via wpctl
                          and pactl JSON, pactl subscribe events
internal/powerprofile/    powerprofilesctl list/get/set wrapper
internal/menu/            popup surface and the reusable row-list menu
internal/mpris/           session-bus player discovery, metadata and selection
internal/artwork/         mpris:artUrl cover loading, decoding, square
                          thumbnails and a one-cover cache
internal/aiusage/         planned Phase 11: ai-usagebar CLI client, JSON report
                          and provider selection
internal/wallpaper/       planned Phase 12: directory scan, thumbnail cache,
                          carousel data and swaybg apply/restart
internal/modules/         one file per module: workspaces, clock, battery,
                          volume, nixupdate, cpu, memory, disk, wifi, recording,
                          media, tray
internal/tray/            StatusNotifierItem host and watcher, item registry,
                          icon loader/cache, per-item signals and clicks,
                          dbusmenu session, decoder and fallback
internal/settings/        the approved layout.json reader/writer and
                          settings.mediaPlayer
internal/theme/           colours, font, sizes from the Waybar spec
scripts/                  measure-idle.sh only; animation measurement in Phase 10
docs/                     brief, decisions, research, reference
flake.nix                 dev shell
DEPENDENCIES.md           build and runtime dependencies, optional ones bracketed
```

No config system. Values that vary per machine are flags or constants in
`internal/theme`, not a new file format.

Dependencies, grouped with what stops working without each optional one:
[`DEPENDENCIES.md`](DEPENDENCIES.md).

## Visual spec

Measured from `docs/reference/waybar.png` (1949x45 crop of the real screen). The image gives colours and spacing. The owner's Waybar `style.css` and config are the source of truth for font family, exact paddings, intervals and module actions; the Phase 0 extraction is in `docs/research/waybar-env.md`. Font size is the one deliberate exception: the reference is 11 px and the owner asked for a small readability bump to 12 px in the same 28 px bar.

| Thing | Value |
|---|---|
| Font | Inter 12px; weight 600 on modules, 400 on workspace labels. The reference Waybar is 11px; 12px is the owner-requested readability bump. The nix glyph is `U+F2DC` and comes from the CaskaydiaCove Nerd Font fallback at the same weight (600). |
| Bar background | `#1A1B1E` (Graphite), the same value as every menu card, no visible border or radius. An in-memory 0.8/1.0 surface alpha applies to the plate and every card together; text, icons and borders stay opaque. Double left-click on empty bar background toggles it; it starts at 1.0 and is never persisted. |
| Bar geometry | 28px tall, **bottom edge** by default; `-position top` anchors it to the top instead; `-margin N` records the gap another bar leaves on that edge so popups clear it; layer top, exclusive zone 28, full width per output, no margins. Left-click-hold on empty bar background drags the bar between the bottom and top edges; the choice applies to every output and is not persisted, so `-position` wins on restart. |
| Module text | `#d0d0d0` |
| Media text | playing `#d0d0d0`; paused `#d0d0d0` at opacity 0.4 over the plate (the reference screenshot is paused); centred; hidden when stopped or no player; max 55 characters and ellipsised to the free centre width |
| Nix update text | `#7a8b6e` (muted green) |
| CPU critical | `#B37070` at >= 92%, normal `#d0d0d0` |
| CPU card (live) | Left-click the cpu module only; memory and disk keep their own modules and cards for later phases, not one shared system card. 460 px wide, content height 168 px, the shared Graphite card with no title row and the shared 4 px screen-facing radius: a 36 px header (`cpu` in 13 px semibold primary at the left and the current percentage right-aligned in the 22 px semibold face, both on one baseline so they read as one label-and-value line; the value box is pinned to the width of `100%` and the value turns `#B37070` at >= 92 %), a 56 px area graph of the last 30 aggregate samples (one minute at the 2 s tick, oldest at the left) with a 1 px `#D0D0D0` line and a fill fading from `0x2E` under the line to nothing at the baseline, no grid, axis, marker, legend or scrollbar, a 10 px gap and one 36 px detail row: `load 0.42/0.51/0.60` with the three averages slash-separated on the first line and a 12 px second line with `12 threads` at the left and the package temperature at the right. The temperature caption is hidden with one log line when the machine has no sensor and turns `#B37070` at >= 90 °C. No per-core rows, bars, heat strip or top-process line. One popup at a time, Escape/outside/second click close, no drag on the hit box, no timer while closed. |
| Recording | `󰻂` (`U+F0EC2`, CaskaydiaCove Nerd Font semibold) in `#B37070`, right edge 14 px left of the nix text; nothing drawn and no gap when idle |
| Charging | `#8fa3ad` |
| Active workspace | `#333333` block, full bar height, exactly 16px wide, label `#a0a0a0` |
| Inactive workspace label | `#505050`, no background |
| Module box | margin `2px 2px 0 0`, padding `2px 6px`, so text edges sit ~14px apart |
| Tray | padding `0 4px`, 12px icons, 4px gap between icons; the last icon ends ~4px from the screen edge and the clock sits 8px left of the tray container (its right limit). Left click `Activate`; right click opens the app's `com.canonical.dbusmenu` in the in-bar card, `ItemIsMenu=true` left does the same; middle `SecondaryActivate` (unbound for both live items), scroll ignored. Submenus replace the card list with the child plus an icon-only back chevron row; a lazy submenu shows a disabled `loading…` row until `AboutToShow`/`GetLayout` fills it, then the children replace that row. Separators, check/radio glyphs, a submenu chevron and dim disabled rows render, text-only (no dbusmenu icons). No `Menu` or an unreadable/empty layout calls `ContextMenu` once with the click coordinates; never while a card is open. Escape/outside click closes; no timer. Items with `Status=Passive` are tracked but hidden by default (`-tray-show-passive` shows them, matching Waybar's `show-passive-items=false`); `NewStatus`/`PropertiesChanged` Status transitions add or remove the icon and hit box. Icons: pixmap, then PNG, then SVG, then a dim 8px placeholder |
| Menu card (live) | Shared design tokens, one system for every menu. Surface and bar plate `#1A1B1E` (no second card tone), 1 px border/divider `#33373C`, primary `#D0D0D0`, secondary `#9DA0A4`, hover `#26292D`, selected `#333333`, critical `#B37070`, elevated field/cover well `#222428`; no blue tint, no Material elevation, ripple or tonal surfaces. Outer card: one small 4 px screen-facing radius on every card including the media card, square borderless bar-side edge, anti-aliased corners drawn with 8x8 edge coverage. Inner elements are square by design: rows, hover/selected highlights, panes, the password/input field and the cover art carry 0 radius and at most a 1 px `#33373C` border. Card padding 12 px top and bottom (media 20 px), content indent 12 px, section gap 10 px, rows 36 px, detail rows 64 px, header 48 px, picker rows 40 px, battery rows 36 px, back row 32 px, icon column 20 px with a 16 px glyph; text 12 px semibold, 11 px detail. A card sizes to its content; only a card that exceeds the output height scrolls, and a capped card snaps to whole rows so its bottom inset stays 12 px. The tray menu has no design cap. Header and back rows are transparent; only interactive rows hover, and the icon-only back row has no fill. A page swap with a size change tweens the card rectangle over 190 ms `EaseOutCubic` inside one surface kept at the largest page size; it never re-slides, never shrinks the surface, and never shows the old buffer at a new size. |
| Confirmation (live) | A destructive row action asks first in a compact confirmation sub-card at the seam: one 14 px inset, the question line, then `cancel` (secondary) and a confirming text action (primary) right-aligned with a 12 px gap; 104 px content height, no list behind it, Escape cancels and Enter confirms. The Wi-Fi current block uses it for `forget this network?` / `forget`; the network is deleted only after the confirmation. |
| Surface tone and blur (live) | `internal/theme.SurfaceAlphaOpaque` (1.0, the launch default) and `SurfaceAlphaSoft` (0.8). One alpha per surface: the background is composed at full opacity and every background pixel is written once at that alpha, so a row fill over the card cannot stack to a near-opaque patch; text, icons and the 1 px border/dividers stay opaque. The double left-click is detected on release, for a plain click only, within 300 ms and 6 px (Manhattan) per bar, with no timer; a drag start, module press, edge change, Escape and an open card all cancel it, and one click does nothing. Owner-side niri 26.04 rules (obar never reads or writes them): `layer-rule { match namespace="^obar$"; background-effect { blur true; xray true } }` and `layer-rule { match namespace="^obar-menu$"; background-effect { blur true; xray false } }`; never match `obar-menu-catcher`, never use `layer-rule` `opacity`. Without the rules 0.8 shows the wallpaper with no blur; the fallback is 0.85 if secondary/critical contrast is not enough. |
| Media card (live) | 460 px wide, 198 px content height, the shared `#1A1B1E` surface; a 16 px `U+F02CB` headphones button in a 28 px box at the top-right opens the player page, centred on the output at `(outputWidth - 460) / 2` and flush with the bar's inner edge: bottom bar card bottom at the bar top with square bottom corners, top bar card top at the bar bottom with square top corners, and no border line on that edge; the 1 px `#33373C` border stays on the anti-aliased 4 px screen-facing corners. Row hover/selected backgrounds are clipped to the rounded card. Slides out from behind the bar and settles centred. 12 px top and bottom padding, 96 px square cover, 16 px gap, 13 px semibold title `#d0d0d0`, 12 px artist `#9da0a4`, optional 11 px album `#9da0a4`, each one line ellipsised. 12 px below: 10 px elapsed/total `#9da0a4` and a working 6 px seek track `#33373C`/`#d0d0d0`. 12 px below: three 32 px square transport boxes with 22 px gaps and 16 px glyphs, previous/next `#9da0a4`, play/pause `#d0d0d0`, fires on release inside the same box, hover `#f0f0f0` on `#333333`, press `#a0a0a0`. Missing or broken art: 96 px square `#222428` panel with a 24 px `U+F001` glyph `#505050`. The player page starts with the shared icon-only 36 px back chevron. No album-art dependency, visualizer, heart, shuffle/repeat or source menu. |
| Labels | lowercase, plain text, no icons except the nix glyph |

Text as shown: `❄  8d`, `cpu 11%`, `mem 5.6gb`, `disk 55%`, `wifi <ssid>`, `vol 70%`, `bat 80%`, `21:27`, media as `artist • title`. The Phase 8 live bar shows the centred paused label `kensuke ushio • in the pool`; its right side reads `❄  8d  cpu N%  mem 5.9gb  disk 64%  wifi Airtel_vish_0449  vol 85%  bat 79%  HH:MM`, in that order with 14 px text gaps.

The screenshot's CPU module also shows `79°C`. The brief says no temperature, so the bar's CPU label stays `cpu N%` and the Waybar temperature module is not ported. The one owner-approved exception is the Phase 10.6 CPU card, which shows `temp N°C` under its graph because the owner asked for it there explicitly; it is not a bar module and has no label of its own.

The Phase 3 power-profile popup is intentionally raw: plain rows on a flat card against the bar's inner edge (above a bottom bar, below a top bar), no animation. Tide-style animation, rounded corners and morphing are Phase 10.

Phase 10 menu cards use the Menu card row above: in-bar only, never a TUI or external launcher, display and actions only, and dark neutral so they sit against the `#121212` bar and echo the `#333333` active workspace. CPU, memory and disk cards read the existing samples when they open, or the existing 2 s tick while open; a closed menu adds no timer. Calendar is a month grid, not a Material date picker.

### Design consistency

Every menu and card is one product, not a collection of independently styled widgets.

- Take radius, border, padding, row height, icon column, hover/selected state, motion and typography from the shared tokens in `internal/theme` and `internal/menu`. No per-menu one-off radius, padding, hover style or colour.
- The media card (10.4) is the reference: every menu matches its Tide-inspired aesthetic — the same hierarchy, spacing rhythm, radius, typography, motion language and the bar's own surface token. A menu that predates the media card is brought in line with it, never the other way round.
- UI/UX only. A visual pass never changes a button, action, row, label, key, value, order or behaviour; it changes how the menu looks, not what it can do.
- Where Tide has no equivalent menu (Wi-Fi, audio, battery, tray, calendar), adapt the same spacing, hierarchy, radius and motion rather than inventing a different style.
- One background: the bar and every menu base use the same surface token (Graphite `#1A1B1E`), separated only by the 1 px border, with the bar-side edge square and attached. There is no separate `#181818` card tone.
- Menus slide out of the bar rather than growing. The card is full size and translates in from behind the bar (a top bar slides the other way) and close reverses it; no scale-up, no pill growth. Frame-synced, no idle timer. See `docs/decisions/0011-bar-surface-and-transparency.md`.
- Outer card nearly square, inner elements square: every card, the media card included, keeps a 4 px screen-facing radius with 8x8-supersampled edges, while panes, fields, sliders, rows, hover fills and cover art are square with at most a 1 px border. Never round an inner element; never square the outer card.
- Every card has equal 12 px content padding at the top and bottom and one 10 px section gap; no blank band above the first row, no dead space below the last, and no page-level spacer that doubles one side. A header or back row is content at normal height, transparent and never hover-filled.
- A nested page (audio device picker, media player picker, dbusmenu submenu, any later picker) starts with an icon-only back chevron `U+F060`: 16 px glyph in a 36 px row at the top-left, shared styling. Never a text `Back`/`‹ Back` label. A focused prompt (the Wi-Fi password field) has no back control; it has `cancel`.
- A layout that needs a different structure (boxed panes, cover art, a calendar grid) still uses the same outer shell, spacing rhythm, palette and interaction states.
- Obar palette only: no Tide or Material colours.
- Check any visual change on every affected menu with screenshots before commit; it must look intentional and consistent.
- No shadows, and no blur or excess animation drawn by obar itself; the planned 0.8 surface alpha relies on the compositor's own blur (`docs/decisions/0011-bar-surface-and-transparency.md`). Consistency is the premium signal.

### Behaviour facts

The Waybar config is the source for every row except the bar drag, which the owner requested after the port started.

| Thing | Value |
|---|---|
| CPU | `100 * (1 - Δ(idle + iowait) / Δtotal)` from `/proc/stat`, 2 s interval; critical `#B37070` at >= 92%; no temperature in the bar label. The `cpuN` lines are only counted from the same read, for the card's `12 threads` caption (no per-core percentages are parsed), and the same tick appends the aggregate percentage to a fixed 30-sample ring (`internal/system`) so the card opens with a one-minute history; the ring allocates once and a closed card reads nothing. The card also reads `/proc/loadavg` and the CPU package temperature on open and on the existing 2 s tick only while it is open: hwmon `coretemp`, then `k10temp`, then `zenpower`, inside the device preferring a sensor labelled `Tdie` and otherwise `temp1_input` (Tctl on AMD, "Package id 0" on Intel), in millidegrees, then the `x86_pkg_temp` thermal zone; a missing sensor hides the caption value and logs once; >= 90 °C is critical. On the owner's machine k10temp exposes only Tctl, which can sit above Tdie by a model-specific offset, so the shown number is the sensor's own and the critical threshold can fire early there. The load average prints as `0.42/0.51/0.60`. No temperature sensor is read while the card is closed and no new timer exists |
| Memory | `MemTotal - MemAvailable`, GiB to one decimal, displayed as `5.9gb` (label says gb, value is GiB) |
| Disk | `(f_blocks - f_bfree) * 100 / f_blocks` on `/`, floor; 30 s interval (every 15th 2 s tick) |
| Nix update | mtime of `/etc/nixos/flake.lock`, whole days since (`❄  8d`, two spaces after the glyph); `<7d` ok `#d0d0d0`, `7–13d` warning `#7a8b6e`, `14d+` critical `#6b3a3a`, missing file `❄  ?` critical; inotify on `/etc/nixos` (modify, attrib, close-write, create, moved, delete) plus a 1800s ticker for the day rollover; signals only when the day count or presence changes, no polling and no signal 8 |
| Recording | `/proc` scan on the existing 2 s CPU/memory tick: read each pid's `comm`, and only when it starts `gpu-screen-rec` read `cmdline` for `gpu-screen-recorder` (same process as the owner's `pgrep -f`); skip obar's own pid. `󰻂` in `#6b3a3a` right edge 14 px left of nix; absent when idle. Left-click runs `~/Scripts/screenrecord` once in a goroutine; no right-click, scroll or TUI, and no animation |
| Bar drag | Left press on empty background arms a gesture; a 200 ms hold or 4 px of Manhattan movement starts it, and an earlier release is a plain click (nothing happens on empty background). The candidate edge is `origin + surface Y < output height / 2 ? top : bottom`, recomputed on motion and again on release, so a mid-screen release still snaps to the nearest edge. Module presses keep acting on press; the workspace cells, the whole right-side chain and the battery, volume, recording and media hit boxes never arm a drag. Painting pauses for the gesture so no commit can make the compositor re-pick the pointer target; release hides the ghost and re-anchors every bar with one `set_anchor` + commit. Escape cancels. The ghost is a 28 px layer-top strip with exclusive zone 0 (it moves with other bars' zones but reserves nothing) and an empty input region, created lazily per edge. No animation, no timer, no persistence |
| Wi-Fi menu (Phase 10.1) | Left-click the Wi-Fi module opens a 460 px card against the bar, capped at 372 px: a 44 px header with Wi-Fi glyph + circular on/off switch, a pinned 46 px current block (SSID with inline check, `IP · band · signal`, 16 px power icon), then scrollable 32 px rows with lock + signal in a fixed right column. A saved profile (matched by SSID and its own key management) or an open network activates on click with no prompt; clicking the connected network is a no-op. The current block has two icon buttons: a power glyph that disconnects and, only while a saved profile exists, a trash glyph (`U+F1F8`) that asks `forget this network?` in the compact confirmation and then calls NetworkManager `Settings.Connection.Delete` (disconnecting first when it is the live connection); a network without a profile offers no forget action, and disconnect never deletes. A locked network with no compatible saved profile opens a focused compact password prompt (158 px, 182 px with its error line): one 14 px inset, the network name, a square 1 px bordered field with lock, masked text and a 24 px eye button, then `cancel`/`connect` text actions and an inline error; Enter connects, Escape cancels. A saved profile whose activation fails with missing/wrong secrets reopens that prompt with the error; any other failure shows `could not connect`. Scrolling is wheel/PageUp/PageDown with a subtle indicator that appears only once the card has settled and only when the rows really overflow the 372 px cap; the current block stays pinned. The NM session opens with the card (`RequestScan` + signals) and closes with it; no idle timer. |
| Network | `wifi <ssid>` for 802-11-wireless, `eth <ifname>` for 802-3-ethernet, `wifi --` otherwise; connected and ethernet `#d0d0d0`, disconnected or Wi-Fi off `#6b3a3a`; NetworkManager `PrimaryConnection`/`PrimaryConnectionType` from one `GetAll`, AP `Ssid` bytes (first NUL, `Id` fallback) or device `Interface`; `PropertiesChanged` + `StateChanged` + scoped `NameOwnerChanged`, no polling and no timer; no click, scroll or TUI |
| Media | centred `artist • title`; direct `ListNames` + `NameOwnerChanged` discovery of `org.mpris.MediaPlayer2.*` (`playerctld` ignored; KDE Connect only when no other eligible player exists); show the playing player by latest Playing transition, else the most recently active paused; hide when stopped or none; max 55 characters, ellipsised to the free centre width; playing `#d0d0d0`, paused `#d0d0d0` at 0.4 opacity (`0x66`, composites to `#5e5e5e`); no animation, no timer; its hit box never starts a bar drag. Left-click opens the media card (cover, title/artist/album, seek, transport) from the selected player's `Metadata` and `Position`; right-click runs one MPRIS `PlayPause` without a card. The card reads the position on open and on the existing 2 s tick while open, calls `SetPosition`/`Seek` on release, and closes when the player stops or exits while the main page is showing; the player page stays open with one `no players` row and its back chevron closes it; no player means no card. Art comes from `mpris:artUrl` through `internal/artwork` (local file/data only in v1; remote http(s) art is deferred to keep the binary and RSS down; one cached cover per track). A 28 px headphones button at the card's top-right opens a heading-free player page with an icon-only back chevron and one row per showable player with `playing`/`paused` and a tick on the shown one; selecting only changes the display and is stored as `settings.mediaPlayer` in `layout.json`. A manual choice wins while that player is showable, then the automatic rule takes over; the stored key survives the player leaving and returns with it. |
| Clock | one timer to the next minute boundary; logind `PrepareForSleep(false)` refreshes after resume; no per-second tick |
| AI usage (planned Phase 11) | right chain after `disk` and before `wifi`; label is the selected provider's lowercased `short_name` plus the primary percent (`ocg 25%`), fallback `ai 25%`, placeholder `ai --`, critical `#6b3a3a` at >= 92%; left-click opens a two-tab in-bar card (usage and providers); reads only `ai-usagebar usage --json` and `ai-usagebar vendors --json`, with no HTTP/OAuth or credentials in obar; refreshes on every 150th 2 s tick (5 min) and once on card open with a 60 s floor; the provider is stored as `settings.aiProvider` in `layout.json`; optional external CLI |
| Battery | UPower `Percentage` rounded, `bat <n>%`; `#8fa3ad` only for UPower state 1 (charging); `bat --` placeholder; `PropertiesChanged` only, no polling |
| Volume | `pactl subscribe` filtered to sink/server changes + `wpctl get-volume @DEFAULT_AUDIO_SINK@`; `vol <n>%`, `vol muted`, `vol --` placeholder; right-click toggles mute, one wheel notch is 5 % (wheel up is louder); left-click opens the 440 px in-bar audio card (Phase 10.2): boxed output/input/apps panes, output/input device pickers (370 px, current-first with a right tick), per-app level/mute, one popup at a time, no timer; source-level `pactl` events are ignored while the card is closed; semibold 12, `#d0d0d0`, no muted colour |
| Tray | hand-written SNI host: always owns `org.kde.StatusNotifierHost-<pid>` and registers with the existing watcher; if the watcher name is free it takes it with `DoNotQueue`, exports the watcher, seeds registered items and registers itself as host, switching roles on `NameOwnerChanged` (Noctalia owns the watcher live, so obar is host only). Icons draw from the right edge inward at 12 px with 4 px padding and a 4 px gap; the clock uses the container's left edge as its right limit with its usual 8 px inset. Left click `Activate`; right click opens the item's dbusmenu in the in-bar card (`ItemIsMenu=true` left also opens it), with nested pages in the same card and an icon-only back chevron row. A missing, failed or empty menu asks the item for `ContextMenu` once. Middle `SecondaryActivate`/unbound, scroll ignored. `Status=Passive` items stay in the registry but are not drawn unless `-tray-show-passive` is set; a status transition repaints only when visibility changes, and no other property filters an item. Signal-driven, no timer; every output draws the same tray |
| Event-driven | battery (UPower + udev), network (NetworkManager D-Bus), volume (PipeWire/Pulse), nix update (inotify), niri workspaces, MPRIS (session-bus names and properties), tray (SNI registrations and per-item signals) |
| Fixed timers | one shared 2 s ticker drives CPU and memory and appends the CPU card's history ring; disk is sampled every 15th tick (30 s); nix 1800 s. The tray has no timer at all, and the CPU card adds none: its graph and load average come from that tick, and its temperature sensor is read only while the card is open. |
| Menus (Phase 10) | 10.5 tray/dbusmenu, 10.2 audio card, 10.3 battery polish, 10.4 media, 10.4b shared design system and 10.6 CPU are implemented; next are 10.7 memory and 10.8 disk, each its own card. in-bar cards only, never a TUI or external launcher; Wi-Fi, volume, battery polish, media, tray/dbusmenu, then CPU, memory, disk and clock calendar; CPU/memory/disk refresh on open or on the existing 2 s tick while the card is open, so a closed menu adds no timer; palette and the no-Material rule are in the Menu card row above. Every card shares the outer 4 px radius, square bar side, 12 px top/bottom padding and the same slide out from behind the bar; the media card settles centred on the output, its cover is drawn from `internal/artwork` and its seek row is interactive. The battery card is 180 px wide with three 34 px rows, a Nerd Font glyph, the current profile on `#333333` and the shared 12 px inset above and below; profile selection and the charging colour are unchanged. Every card takes keyboard-exclusive focus while open, so Escape dismisses it; outside click and a second click on the module close it too. The scroll indicator is measured against the settled card and drawn only when the list really overflows, never during the open motion, so a short card never flashes a scrollbar. 10.11 adds the workspace active-highlight polish: option 3, label opacity 0.6→1.0 over 120 ms `EaseOutCubic` plus a 1 px horizontal settle on a switch, with no layout shift and no idle animation; option 1, a static 16→20 px active block, is the fallback |
| Wallpaper picker (planned Phase 12) | middle-click on empty bar background opens an in-bar Tide-style 5-card carousel against the bar's inner edge, about 600×230, 16:9 previews, filename under each card, selected border, wheel/PageUp-PageDown paging, no scrollbar and no search in v1; applies with `swaybg` (owner choice), one process per output via `swaybg -o <connector> -i <path> -m fill`, kill/restart on apply, open-output plus an "all outputs" row; incremental cancellable scan of `$XDG_PICTURES_DIR/Wallpapers` with the XDG data-dir and `/usr/share` fallbacks and a repeatable `-wallpaper-dir` override, lazy visible-page thumbnails, q80 JPEG cache at `$XDG_CACHE_HOME/obar/wallpapers/` keyed by path+mtime+size+WxH; Noctalia's wallpaper layer conflict is an open risk, never claim visibility without a live check |
| Icon/text toggle (planned Phase 14) | middle-click on press only inside the cpu, memory, disk, wifi, volume and battery module boxes toggles that module between its existing text and a Nerd Font glyph; a second middle-click returns it to text; no other module gains middle-click; persists as `settings.iconModules` in `layout.json`, default `[]` = text; left-click, right-click, wheel and the bar drag are unchanged |

Live stack: niri 26.04 with `$NIRI_SOCKET` JSON events; PipeWire 1.6.9 + WirePlumber 0.5.18 (`wpctl`/`pactl`); NetworkManager (no iwd); SNI watcher; UPower 1.91.5; `powerprofilesctl` works.

## Layout

Left: workspaces.
Middle: MPRIS media.
Right, in this order: recording (only while recording), nix update, cpu, mem, disk, AI usage (planned Phase 11), wifi, vol, bat, clock, tray (Phase 9, live). While idle the dot is absent, so nix is leftmost with no gap.

Only the empty background between the workspace cells, the media label and the right-side chain is draggable, and only there do the other empty-background gestures apply: left-hold drags the bar, right-click opens the Phase 13 layout editor, and middle-click opens the Phase 12 wallpaper picker. Middle-click inside the cpu, memory, disk, wifi, volume or battery module boxes toggles that module's text/icon state (Phase 14); middle-click on any other module or region does nothing. The media hit box is part of `Bar.DragAllowed` and never starts a drag. Left-click on the media label opens the media card and right-click runs one MPRIS `PlayPause` without a card; neither acts when no player is shown.

When icon/text mode is on, those six modules draw their glyph in place of their text in the same right-chain slot; no other module changes, and the other modules keep their order.

Popups open against the bar's inner edge (above a bottom bar, below a top bar): an edge change destroys the old menus and recreates them from the new `theme.BarPlacement`, so the battery card follows the bar. The media card is centred on the output and keeps its bar-side corners square with no border on that edge, so it merges into the bar rather than floating above it. `-margin` is the gap another bar leaves on the edge obar occupies; with Noctalia at the top, use `-margin 30` for the current 30 px Noctalia bar so the popup clears it. If Noctalia's height changes, use that exclusive height.

### Planned AI usage bar

Phase 11, after the per-menu work in Phase 10 and before the wallpaper picker and
the layout editor, adds an optional AI usage module designed in
`docs/decisions/0003-ai-usage-bar.md`. It shells out to the external
`ai-usagebar` CLI (`usage --json` and `vendors --json`) with no HTTP, OAuth or
credential reading in Go, shows the selected provider's primary percent after
`disk`, and opens a two-tab in-bar card on click: usage first, providers second.
The card shows used/limit text from the CLI's own strings, local reset times and
countdowns, and a provider picker. The selected provider is stored as
`settings.aiProvider` in the same `layout.json`; no second config file is added.
Without the CLI the label shows `ai --` and the module logs once. It reuses the
existing 2 s tick every 150th tick (5 minutes), plus one refresh on card open with
a 60 s floor.

### Planned wallpaper picker

Phase 12, after the AI usage bar in Phase 11, adds the wallpaper picker designed
in `docs/decisions/0004-wallpaper-picker.md`. Middle-click on empty bar
background opens a Tide-style 5-card carousel in an in-bar card against the bar's
inner edge, about 600×230, with 16:9 previews, the filename under each card, a
selected border from the Phase 10 menu palette, and wheel/PageUp-PageDown paging;
there is no scrollbar and no search in v1. The scan is incremental and
cancellable over `$XDG_PICTURES_DIR/Wallpapers`, not a hardcoded home path:
`XDG_PICTURES_DIR` comes from the environment variable, then `xdg-user-dir
PICTURES` when that binary exists, then the `user-dirs.dirs` assignment, then
`~/Pictures`. When the primary directory is missing or empty it falls back to
`$XDG_DATA_HOME/wallpapers` (default `~/.local/share/wallpapers`),
`~/.local/share/wallpapers`, `/usr/share/wallpapers`, `/usr/share/backgrounds`
and the `$XDG_DATA_DIRS` entries ending in `/backgrounds` or `/wallpapers`;
only existing directories are kept, deduplicated by real path, and not recursed.
A repeatable `-wallpaper-dir <path>` replaces the whole list, and no second config
file is added. On the owner's machine the resolved directory is
`/home/vyrx/Pictures/Wallpapers`. Accepted files are jpg, jpeg, png, webp, gif,
avif, tiff and bmp; the scan skips symlinks and non-regular files and rejects
images over 50 MP. Thumbnails are decoded lazily for the visible page only with Go
stdlib plus `x/image/webp` and `x/image/bmp`, scaled with `x/image/draw`, and
cached as q80 JPEGs at `$XDG_CACHE_HOME/obar/wallpapers/` keyed by
path+mtime+size+WxH. v1 does not read EXIF orientation. If no directory in the
final list exists, the card shows one error row and logs once while the bar keeps
running.

Apply with `swaybg`, the owner's explicit choice over Noctalia or `swww`. swaybg
has no IPC, so obar keeps one child per output and kills/restarts
`swaybg -o <connector> -i <path> -m fill` on apply; the picker applies to the
output it opened on, plus an "all outputs" row. Noctalia currently draws
`noctalia-wallpaper` on both outputs, so swaybg may be hidden underneath or the
two may fight. Phase 12 must verify visibility live and either stop/disable
Noctalia's wallpaper layer or document the required Noctalia setting; it must not
claim the wallpaper is visible before that check, and must not kill Noctalia.

### Planned module layout editor

The module layout editor is Phase 13, after the AI usage bar in Phase 11 and the
wallpaper picker in Phase 12. It is no longer the final feature: the icon/text
toggle in Phase 14 is. It is designed in
`docs/decisions/0002-module-layout-editor.md`. Right-click on empty bar
background opens a panel with one checkbox row per module and three columns
(`left`, `center`, `right`). Click-hold a row's label and drag it between the
columns; while holding, all three drop lanes highlight and a 2 px insertion
marker shows the landing slot, so a drop can set the section, the first or last
place, or a reorder inside the same section. A plain click on a label does
nothing; only the checkbox toggles. Escape or a release outside the lanes
cancels.

The editor is a deliberate exception to the "no config system" rule: it reads
and writes `${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json` (module id,
enabled, section, order) once at startup and on each settled change, with the
in-memory default matching the current Waybar arrangement. Hidden modules keep
their slot. The live bar is untouched: module clicks stay press actions and the
left-hold top/bottom bar drag stays on the bar background, never in the panel.
It preserves both the Phase 11 `settings.aiProvider` field and the Phase 14
`settings.iconModules` field when it rewrites the file.

### Planned icon/text toggle

The icon/text toggle is Phase 14, the very last feature, designed in
`docs/decisions/0005-icon-text-toggle.md`. Middle-click on press only inside the
cpu, memory, disk, wifi, volume and battery module boxes toggles that module
between its existing text and a Nerd Font glyph; a second middle-click returns it
to text. No other module gains middle-click: workspaces, media, recording, nix,
clock, tray and AI usage keep their current behaviour. The empty-background
middle-click stays the Phase 12 wallpaper trigger.

Glyphs come from the existing CaskaydiaCove Nerd Font fallback at the same 12 px
size: cpu `U+F061A` (chip), memory `U+F035B`, disk `U+F1C0`, wifi `U+F1EB`,
volume `U+F057E` (mute `U+F075F`), battery `U+F244` (charging `U+F0E7`). Verify
each codepoint exists in the installed font before implementing. Draw with the
same fallback and size as `❄`, centre by measure, and recompute the 14 px gap so
the right chain does not jump. The state is stored as `settings.iconModules` in
the same `layout.json`, default `[]` = text; no second config file and no new
font, rasteriser or image asset. The six hit boxes are separate per-module boxes,
and left-click, right-click, wheel and the bar drag do not change.

## Safety and environment

- One niri session only. Never start a nested compositor, a second niri, a headless backend or a second Wayland session for testing. Use the live `$NIRI_SOCKET` and `WAYLAND_DISPLAY` read-only unless the phase says otherwise.
- Do not run `niri msg action` or change outputs in a way that moves windows or workspaces without asking the owner.
- Do not toggle or disconnect Wi-Fi while the agent session depends on the connection. Do not change volume or mute during unrelated tests.
- No TUI or external launcher from any module.
- Never run `~/Scripts/screenrecord` in an indicator test, and do not repeat the fake-process recording click test that produced a false notification.
- Do not kill Noctalia. Waybar must not be running while testing.
- Do not assume a swaybg wallpaper is visible while Noctalia's `noctalia-wallpaper` layer is drawing on the same output. The Phase 12 picker must verify it live, then either stop/disable that layer or document the required Noctalia setting; never claim visibility without the check. swaybg is optional and its absence must leave the bar running with one error row.

## Conventions

- Names say what a thing is: `batteryPercentage`, not `val`. No abbreviations a newcomer would have to guess.
- One file per bar module. Pull shared code out only when a second module needs it.
- Comments only for the why of something non-obvious. No section banners, no comments restating the code.
- Event-driven by default: D-Bus signals, compositor events, inotify. Use a timer only where no signal exists (cpu, mem, disk), and never faster than the interval in the owner's Waybar config. An idle bar must not redraw or wake up.
- No module launches a TUI or external menu; module clicks open in-bar menus (Phase 10).
- Shelling out is fine for one-shot actions (`powerprofilesctl set ...`). Never in a polling loop.
- A failing module shows a placeholder and logs once. It never takes the bar down.
- New dependency: add a line to the decision log in `PROGRESS.md` saying why.
- Scope: only what the brief asks. No extra modules, settings systems, plugin APIs or config formats. The one config exception is the module layout file in `docs/decisions/0002-module-layout-editor.md`, which also stores `settings.aiProvider` for the Phase 11 AI usage bar and `settings.iconModules` for the Phase 14 icon/text toggle; no second config file is added.
- Commits: one per finished phase, plain imperative message. No generated-by trailers. Code changes use the branch workflow below; docs-only Markdown changes may be committed directly to `main`.

## Branches and commits

- Code changes always use a branch and a pull request. Phase work uses `phase-N-short-name` (for example `phase-1-skeleton-workspaces`); `feature/`, `fix/` and `docs/` are fine for non-phase work. Branch, commit with a plain imperative message, push with `-u`, then `gh pr create --base main --head <branch>`.
- Pull request titles describe the change, never the phase number: `Polish the battery popup`, not `Phase 10.3 battery popup`. Phase numbers stay in `TODO.md`, `PIPELINE.md` and branch names. The tag/release title stays `0.1.0` with no phase number.
- Merge with `gh pr merge <number> --merge --delete-branch`, then `git switch main` and `git pull --ff-only`.
- Docs-only Markdown changes may be committed directly to `main` and pushed without a PR. Do not mix code into a docs-only commit; if a change touches code, use the branch and PR workflow.
- Commit as the owner's configured identity. No generated-by trailers, no assistant/Claude attribution, no co-author lines, no fixup commits in the merged branch.
- Tag an archived attempt before replacing it, so old work is never lost.

## Working with subagents

There are no project-local `.opencode/agents/`; use the harness's `explore` and `general` subagents.

- `explore` for large reads, reference repos and fact-finding; only a short summary comes back.
- `general` for a review pass on the phase diff; give it the diff and this file.
- If no subagent is available, do the review yourself against the gate and say so in the reply.
- Delegate one level deep. Subagents do not call other subagents.
- Every phase ends with a review pass on the diff, then fixes, then docs, then commit.
- One phase per session. Stop at the phase gate and wait for the owner.

## Commands

- Dev shell: `nix develop`
- Build: `nix develop --command go build -o obar ./cmd/obar`
- Run: `nix develop --command ./obar`
- Run on the bottom edge: `nix develop --command ./obar -position bottom`
- Run on the top edge: `nix develop --command ./obar -position top`
- Run on the top edge below Noctalia: `nix develop --command ./obar -position top -margin 30`
- Show Passive tray items: `nix develop --command ./obar -tray-show-passive`
- Restart: `pkill -x obar; nix develop --command ./obar &`
- Kill: `pkill -x obar`
- Tests: `nix develop --command go test ./...`
- Race tests: `nix develop --command go test -race ./...`
- Measure idle: `nix develop --command scripts/measure-idle.sh` (refuses while another obar is live; starts and stops its own bar)
- Layer check: `niri msg layers`
- Screenshot bottom eDP bar: `grim -g "0,1052 1920x28" docs/reference/phase1-edp-bar.png`
- Screenshot bottom HDMI bar: `grim -g "1920,1052 1920x28" ...` (hidden while a fullscreen window covers HDMI)
- Screenshot top eDP bar: `grim -g "0,0 1920x28" ...`
- Screenshot top HDMI bar: `grim -g "1920,0 1920x28" ...`
- After a drag test: restart with the bottom default before screenshots or measurement; a drag leaves the bar on the dragged edge.
- Conflicting bars: Noctalia is at the top; Waybar must not be running.

Phase 0 evidence is in `docs/research/phase-0-spikes/`.
