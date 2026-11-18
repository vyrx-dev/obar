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
- D-Bus: `godbus/dbus/v5` for MPRIS, UPower, NetworkManager, BlueZ, power profiles and the StatusNotifierItem watcher/host; first use is the logind resume watch. The SNI host and watcher are hand-written in `internal/tray`; the same package reads each item's `com.canonical.dbusmenu` over a short-lived, sender-scoped connection while its card is open.
- Build: a Go module plus `flake.nix` so it builds without global packages. FreeType, fontconfig, Inter and the CaskaydiaCove Nerd Font fallback are the only non-Go runtime dependencies of the bar itself; `x/sys/unix` provides inotify. The optional Phase 11 AI usage module also shells out to the external `ai-usagebar` CLI when it is installed, and the planned Phase 10.13 Bluetooth module reads BlueZ over the system bus only when it is running, with no new package or client binary. Tray SVG icons use `github.com/srwiley/oksvg` plus `github.com/srwiley/rasterx` (MIT, compiled in, pulling `x/net` and `x/text` indirectly) because KDE Connect ships an SVG-only icon and no external rasteriser is installed; a pixmap or PNG icon never needs them.
- Performance contract: Phase 10.2 measures 20.9-21.0 MB idle RSS (21,412-21,544 kB at 60 s), 0.25-0.33 % idle CPU, 15-20 CPU ticks, 2,548-4,708 context switches per 60 s and 15-17 threads; the 10.2 binary is 10,902,216 B (10.902 MB) with 12 shared libraries and a 138.7-144.6 ms first frame. A third sample taken while the owner interacted with the desktop measured 31.26 MB / 0.62 % and was discarded as session noise; a closed audio card owns no timer and runs no pactl/wpctl command. Phase 10.4 measures 23,136 kB at 60 s (22.59 MB), 0.23 % idle CPU, 14 ticks, 2,741 context switches, 16 threads, an 11,273,880 B binary and a 159.941 ms first frame; a closed media card reads no position, loads no art and starts no picker work. The ticks come from the shared 2 s tick, mostly the recording dot's `/proc` scan; the ticker alone is about 1033 context switches. The bar drag adds no timer (one stopped `time.AfterFunc` per press) and each dragged bar parks up to two hidden preview surfaces with no buffer. One shared 2 s ticker drives CPU and memory; the clock wakes once per minute, nix update watches its directory with inotify and ticks only every 30 minutes, battery, volume and network changes arrive as UPower, `pactl` and NetworkManager signals, MPRIS reads only on `NameOwnerChanged` and `PropertiesChanged`, plus `Position` on open and on the 2 s tick while the media card is open, and the tray reacts only to SNI registrations and item signals. The full bar must stay at or below Waybar.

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
                          plus the recording /proc scan
internal/network/         NetworkManager primary connection and Wi-Fi label events
internal/bluetooth/       planned Phase 10.13: BlueZ adapter/device snapshot,
                          signals, actions and the card-scoped pairing agent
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
                          volume, nixupdate, cpu, memory, disk, wifi, bluetooth
                          (planned 10.13), recording, media, tray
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
| Bar background | `#121212`, no visible border or radius |
| Bar geometry | 28px tall, **bottom edge** by default; `-position top` anchors it to the top instead; `-margin N` records the gap another bar leaves on that edge so popups clear it; layer top, exclusive zone 28, full width per output, no margins. Left-click-hold on empty bar background drags the bar between the bottom and top edges; the choice applies to every output and is not persisted, so `-position` wins on restart. |
| Module text | `#d0d0d0` |
| Media text | playing `#d0d0d0`; paused `#d0d0d0` at opacity 0.4 over `#121212` (composites to `#5e5e5e`, so the reference screenshot is paused); centred; hidden when stopped or no player; max 55 characters and ellipsised to the free centre width |
| Nix update text | `#7a8b6e` (muted green) |
| CPU critical | `#6b3a3a` at >= 92%, normal `#d0d0d0` |
| Recording | `󰻂` (`U+F0EC2`, CaskaydiaCove Nerd Font semibold) in `#6b3a3a`, right edge 14 px left of the nix text; nothing drawn and no gap when idle |
| Charging | `#8fa3ad` |
| Active workspace | `#333333` block, full bar height, exactly 16px wide, label `#a0a0a0` |
| Inactive workspace label | `#505050`, no background |
| Module box | margin `2px 2px 0 0`, padding `2px 6px`, so text edges sit ~14px apart |
| Tray | padding `0 4px`, 12px icons, 4px gap between icons; the last icon ends ~4px from the screen edge and the clock sits 8px left of the tray container (its right limit). Left click `Activate`; right click opens the app's `com.canonical.dbusmenu` in the in-bar card, `ItemIsMenu=true` left does the same; middle `SecondaryActivate` (unbound for both live items), scroll ignored. Submenus replace the card list with the child plus an inline `‹ Back` row; a lazy submenu shows a disabled `loading…` row until `AboutToShow`/`GetLayout` fills it, then the children replace that row. Separators, check/radio glyphs, a submenu chevron and dim disabled rows render, text-only (no dbusmenu icons). No `Menu` or an unreadable/empty layout calls `ContextMenu` once with the click coordinates; never while a card is open. Escape/outside click closes; no timer. Items with `Status=Passive` are tracked but hidden by default (`-tray-show-passive` shows them, matching Waybar's `show-passive-items=false`); `NewStatus`/`PropertiesChanged` Status transitions add or remove the icon and hit box. Icons: pixmap, then PNG, then SVG, then a dim 8px placeholder |
| Menu card (live) | card base `#121212`, the same bar surface, so an open card and the bar read as one native surface; every card is square with no outer corner radius on any edge, and draws no border line on the bar-side edge. Card height is one border plus the header and rows. Every card keeps a clear **10 px band on its bar-attached edge** and 8 px on the other three: the volume card's boxes sit 8 px in, the Wi-Fi card groups its current connection and list in two square `#202020` boxes inset 8 px with an 8 px gap, and the media card keeps its 15 px screen-side top and 10 px bottom gap, while battery, tray, prompt and confirmation content starts 10 px off the bar and their rows stay flush to the screen-facing edge. A bar-side band is part of the card surface, so the 1 px borderless attachment still reads as one surface, and a top bar mirrors the band below the bar. A card capped by the screen or its max height shrinks to its last fully visible row, and a capped Wi-Fi list keeps the 10 px band instead of painting its box over it. 1 px divider `#2a2a2a`, selected/hover `#333333`, primary text `#d0d0d0`, secondary `#8a8a8a`, critical `#6b3a3a`, inline Wi-Fi action text `#b37070`; flat and dark neutral, no blue tint, no Material elevation, ripple or tonal surfaces. Inner panels, fields, hover/selected row bands, the slider track and the toggle keep their existing radii, except the volume card's device and app boxes and the Wi-Fi boxes, which are square. The password prompt is plain on the card surface (a 1 px field underline, no raised panel); the forget confirmation and the inline Wi-Fi row-action strip are the compact `#181818` raised tones. |
| Media card (live) | 460 px wide, 200 px content height, `#121212` background; a 16 px `U+F02CB` headphones button in a 28 px box at the top-right opens the player page, centred on the output at `(outputWidth - 460) / 2` and flush with the bar's inner edge: bottom bar card bottom at the bar top with a square bottom edge, top bar card top at the bar bottom with a square top edge, and no border line on that edge; the 1 px `#2a2a2a` border stays on the screen-facing edges. Row hover/selected backgrounds are clipped to the square card. Morphs out of the media label and settles centred. 15 px top padding on a bottom bar (10 px bar-side band on a top bar), 96 px cover, 16 px gap, 13 px semibold title `#d0d0d0`, 12 px artist `#8a8a8a`, optional 11 px album `#8a8a8a`, each one line ellipsised. 12 px below: 10 px elapsed/total `#8a8a8a` and a working 6 px seek track `#2a2a2a`/`#d0d0d0` with its existing rounded ends. 12 px below: three 32 px transport boxes with 22 px gaps and 16 px glyphs, previous/next `#8a8a8a`, play/pause `#d0d0d0`, fires on release inside the same box, hover `#f0f0f0` on `#333333`, press `#a0a0a0`; a 10 px bottom gap follows the transport row. Missing or broken art: 96 px `#242424` panel with a 24 px `U+F001` glyph `#505050`. No album-art dependency, visualizer, heart, shuffle/repeat or source menu. |
| Labels | lowercase, plain text, no icons except the nix glyph |

Text as shown: `❄  8d`, `cpu 11%`, `mem 5.6gb`, `disk 55%`, `wifi <ssid>`, `vol 70%`, `bat 80%`, `21:27`, media as `artist • title`. The Phase 8 live bar shows the centred paused label `kensuke ushio • in the pool`; its right side reads `❄  8d  cpu N%  mem 5.9gb  disk 64%  wifi Airtel_vish_0449  vol 85%  bat 79%  HH:MM`, in that order with 14 px text gaps.

The screenshot's CPU module also shows `79°C`. The brief says no temperature. Follow the brief. The Waybar config still contains a temperature module; do not port it.

The Phase 3 power-profile popup is intentionally raw: plain rows on a flat card against the bar's inner edge (above a bottom bar, below a top bar), no animation. Tide-style animation and morphing are Phase 10.

Phase 10 menu cards use the Menu card row above: in-bar only, never a TUI or external launcher, display and actions only, and dark neutral so they sit against the `#121212` bar and echo the `#333333` active workspace. A closed menu adds no timer; the calendar is a month grid, not a Material date picker.

### Design consistency

Every menu and card is one product, not a collection of independently styled widgets.

- Take radius, border, padding, row height, icon column, hover/selected state, motion and typography from the shared tokens in `internal/theme` and `internal/menu`. No per-menu one-off radius, padding, hover style or colour.
- The 10.4 media card is the most recent card: a later visual pass may borrow its hierarchy, spacing rhythm and typography where it fits, but the volume/audio card keeps its two separate square `#202020` device boxes (output and input side by side, equal, 8 px apart, with 10 px against the bar and 8 px elsewhere) and the separate full-width square app box below, the Wi-Fi card keeps its own two-box grouping and row heights, and the battery and tray cards keep their row heights and content. Only the shared 10 px bar-side band and the square, borderless attachment are common to every card; never restyle a working menu just to match another.
- UI/UX only. A visual pass never changes a button, action, row, label, key, value, order or behaviour; it changes how the menu looks, not what it can do.
- Where Tide has no equivalent menu (Wi-Fi, audio, battery, tray, calendar), adapt the same spacing, hierarchy, radius and motion rather than inventing a different style.
- One surface: the bar and every menu base are `#121212`, with the bar-side edge square, borderless and attached; the 1 px `#2a2a2a` divider stays on the screen-facing edges only. The compact `#181818` confirmation and the inline Wi-Fi row-action strip are the only raised tones; the password prompt stays on the card surface with a 1 px field underline.
- Menus slide out from behind the bar: the card is full size from its first frame and only its bar-normal offset changes (240 ms open / 160 ms close, frame-synced, no idle timer, no scale or squeeze). A page swap tweens the card rectangle and fades content inside one surface kept at the largest page size.
- A layout that needs a different structure (boxed panes, cover art, a calendar grid) still uses the same outer shell, spacing rhythm, palette and interaction states.
- Obar palette only: no Tide or Material colours.
- Check any visual change on every affected menu with screenshots before commit; it must look intentional and consistent.
- No shadows, and no blur or excess animation drawn by obar itself. Consistency is the premium signal.

### Behaviour facts

The Waybar config is the source for every row except the bar drag, which the owner requested after the port started.

| Thing | Value |
|---|---|
| CPU | `100 * (1 - Δ(idle + iowait) / Δtotal)` from `/proc/stat`, 2 s interval; critical `#6b3a3a` at >= 92%; no temperature |
| Memory | `MemTotal - MemAvailable`, GiB to one decimal, displayed as `5.9gb` (label says gb, value is GiB) |
| Disk | `(f_blocks - f_bfree) * 100 / f_blocks` on `/`, floor; 30 s interval (every 15th 2 s tick) |
| Nix update | mtime of `/etc/nixos/flake.lock`, whole days since (`❄  8d`, two spaces after the glyph); `<7d` ok `#d0d0d0`, `7–13d` warning `#7a8b6e`, `14d+` critical `#6b3a3a`, missing file `❄  ?` critical; inotify on `/etc/nixos` (modify, attrib, close-write, create, moved, delete) plus a 1800s ticker for the day rollover; signals only when the day count or presence changes, no polling and no signal 8 |
| Recording | `/proc` scan on the existing 2 s CPU/memory tick: read each pid's `comm`, and only when it starts `gpu-screen-rec` read `cmdline` for `gpu-screen-recorder` (same process as the owner's `pgrep -f`); skip obar's own pid. `󰻂` in `#6b3a3a` right edge 14 px left of nix; absent when idle. Left-click runs `~/Scripts/screenrecord` once in a goroutine; no right-click, scroll or TUI, and no animation |
| Bar drag | Left press on empty background arms a gesture; a 200 ms hold or 4 px of Manhattan movement starts it, and an earlier release is a plain click (nothing happens on empty background). The candidate edge is `origin + surface Y < output height / 2 ? top : bottom`, recomputed on motion and again on release, so a mid-screen release still snaps to the nearest edge. Module presses keep acting on press; the workspace cells, the whole right-side chain and the battery, volume, recording and media hit boxes never arm a drag. Painting pauses for the gesture so no commit can make the compositor re-pick the pointer target; release hides the ghost and re-anchors every bar with one `set_anchor` + commit. Escape cancels. The ghost is a 28 px layer-top strip with exclusive zone 0 (it moves with other bars' zones but reserves nothing) and an empty input region, created lazily per edge. No animation, no timer, no persistence |
| Wi-Fi menu (live) | Left-click the Wi-Fi module opens the 460 px card, capped at 372 px, as two square `#202020` boxes on the `#121212` card. The current box header is one compact line: the Wi-Fi glyph, `wifi` and a small 28×16 capsule toggle inline right of the text (never a switch on a row of its own). Below it the current connection stays compact: SSID with a check, then `IP · band · signal` with the power/disconnect icon and a trash/forget icon only when a saved profile exists. Off shows `wi-fi is off` with the switch and no list box; enabled-but-idle shows `not connected`; the box is a header plus at most two rows. An 8 px gap separates it from the single list box: `saved`/`available` sections, then scrollable 42 px rows whose lock + signal sit in a fixed 48 px right column (the name ellipsizes before it), plus a top `scanning…` row with a small refresh glyph while a scan is in flight. The current network is never repeated. Boxes are inset 8 px from the left, right and screen-facing edges, padded 8 px, and keep the shared 10 px bar-side band; a top bar keeps a 10 px gap below the list box even when it caps and scrolls. The password prompt is plain: the network name, then a lock / masked field / eye row over a single 1 px underline (no `#181818` sub-card and no boxed field), then cancel/connect; the list is not painted behind it. Right-clicking a network row, or anywhere on the current connection, expands one 32 px action strip directly under that row inside the same list: `connect` + `forget` on a saved row, `connect` alone on an unsaved row (a locked one opens the prompt), `disconnect` + `forget` on the current saved row and `disconnect` alone when it is unsaved. The strip is the raised `#181818` tone with 1 px `#2a2a2a` top and bottom edges, split into equal halves with red `#b37070` labels; one action uses the whole strip. The owning row stays `#333333`, the list keeps its rows, fixed right column and scroll, and no second page or Back row is created. Right-clicking the same row, pressing elsewhere on the card or Escape collapses the strip without closing the card; choosing an action collapses it and then runs. The NM session opens with the card and closes with it; scanning clears when `LastScan` advances, with no timer of its own. Forget asks `forget this network?` in the compact confirmation and calls `Settings.Connection.Delete` after it, disconnecting first when current. Saved profiles match by SSID + key management through `Settings.Connection.GetSettings`; saved/open networks activate directly, a locked unsaved one opens the plain prompt, and a saved activation failing with missing/wrong secrets reopens it with an error. Clicking the current network is a no-op. One popup at a time, no idle timer. |
| Network | `wifi <ssid>` for 802-11-wireless, `eth <ifname>` for 802-3-ethernet, `wifi --` otherwise; connected and ethernet `#d0d0d0`, disconnected or Wi-Fi off `#6b3a3a`; NetworkManager `PrimaryConnection`/`PrimaryConnectionType` from one `GetAll`, AP `Ssid` bytes (first NUL, `Id` fallback) or device `Interface`; `PropertiesChanged` + `StateChanged` + scoped `NameOwnerChanged`, no polling and no timer; no click, scroll or TUI |
| Bluetooth (planned Phase 10.13) | glyph-only module immediately before `wifi`, hidden when no adapter is present: off `U+F00B2` at `#505050`, on `U+F00AF` at `#d0d0d0`, connected `U+F00B1` at `#d0d0d0`, 13px CaskaydiaCove. Left-click opens the 460px card capped at 372px: header switch, a scan row, `connected`/`paired`/`available` sections with kind glyphs, battery and RSSI only where BlueZ exposes them, connect/disconnect/pair on the row and `U+F1F8` forget behind `forget this device?`. BlueZ over godbus: one `GetManagedObjects` plus ObjectManager and `PropertiesChanged` signals, no polling and no timer. An `org.bluez.Agent1` is registered only while the card is open, never calls `RequestDefaultAgent` (Noctalia is the default agent live), and rejects a pending request on close; scan and pairing stop with the card. No OBEX, tethering, codec/profile UI, rename, auto-connect pass, discoverable switch or persisted state |
| Media | centred `artist • title`; direct `ListNames` + `NameOwnerChanged` discovery of `org.mpris.MediaPlayer2.*` (`playerctld` ignored; KDE Connect only when no other eligible player exists); show the playing player by latest Playing transition, else the most recently active paused; hide when stopped or none; max 55 characters, ellipsised to the free centre width; playing `#d0d0d0`, paused `#d0d0d0` at 0.4 opacity (`0x66`, composites to `#5e5e5e`); no animation, no timer; its hit box never starts a bar drag. Left-click opens the media card (cover, title/artist/album, seek, transport) from the selected player's `Metadata` and `Position`; right-click runs one MPRIS `PlayPause` without a card. The card reads the position on open and on the existing 2 s tick while open, calls `SetPosition`/`Seek` on release, and closes when the player stops or exits while the main page is showing; the player page stays open with one `no players` row and its back chevron closes it; no player means no card. Art comes from `mpris:artUrl` through `internal/artwork` (local file/data only in v1; remote http(s) art is deferred to keep the binary and RSS down; one cached cover per track). A 28 px headphones button at the card's top-right opens a heading-free player page with an icon-only back chevron and one row per showable player with `playing`/`paused` and a tick on the shown one; selecting only changes the display and is stored as `settings.mediaPlayer` in `layout.json`. A manual choice wins while that player is showable, then the automatic rule takes over; the stored key survives the player leaving and returns with it. |
| Clock | one timer to the next minute boundary; logind `PrepareForSleep(false)` refreshes after resume; no per-second tick |
| AI usage (planned Phase 11) | right chain after `disk` and before `wifi`; label is the selected provider's lowercased `short_name` plus the primary percent (`ocg 25%`), fallback `ai 25%`, placeholder `ai --`, critical `#6b3a3a` at >= 92%; left-click opens a two-tab in-bar card (usage and providers); reads only `ai-usagebar usage --json` and `ai-usagebar vendors --json`, with no HTTP/OAuth or credentials in obar; refreshes on every 150th 2 s tick (5 min) and once on card open with a 60 s floor; the provider is stored as `settings.aiProvider` in `layout.json`; optional external CLI |
| Battery | UPower `Percentage` rounded, `bat <n>%`; `#8fa3ad` only for UPower state 1 (charging); `bat --` placeholder; `PropertiesChanged` only, no polling |
| Volume | `pactl subscribe` filtered to sink/server changes + `wpctl get-volume @DEFAULT_AUDIO_SINK@`; `vol <n>%`, `vol muted`, `vol --` placeholder; right-click toggles mute, one wheel notch is 5 % (wheel up is louder); left-click opens the 440 px in-bar audio card: two separate equal square `#202020` device boxes inset 8 px from the card's left and right edges and 8 px apart, output on the left and input on the right (each a small label, the middle-ellipsised device name with its picker chevron, and one level row carrying the only device glyph, the track and the percent), a separate full-width square `#202020` app box 8 px below with the apps label and per-app rows; the bar-attached side takes 10 px and the other three sides 8 px, so a bottom bar starts the boxes 8 px below the screen-facing top and leaves 10 px under the app box while a top bar mirrors that; output/input device pickers (370 px, current-first with a right tick), per-app level/mute, one popup at a time, no timer; source-level `pactl` events are ignored while the card is closed; semibold 12, `#d0d0d0`, no muted colour |
| Tray | hand-written SNI host: always owns `org.kde.StatusNotifierHost-<pid>` and registers with the existing watcher; if the watcher name is free it takes it with `DoNotQueue`, exports the watcher, seeds registered items and registers itself as host, switching roles on `NameOwnerChanged` (Noctalia owns the watcher live, so obar is host only). Icons draw from the right edge inward at 12 px with 4 px padding and a 4 px gap; the clock uses the container's left edge as its right limit with its usual 8 px inset. Left click `Activate`; right click opens the item's dbusmenu in the in-bar card (`ItemIsMenu=true` left also opens it), with nested pages in the same card and an inline Back row. A missing, failed or empty menu asks the item for `ContextMenu` once. Middle `SecondaryActivate`/unbound, scroll ignored. `Status=Passive` items stay in the registry but are not drawn unless `-tray-show-passive` is set; a status transition repaints only when visibility changes, and no other property filters an item. Signal-driven, no timer; every output draws the same tray |
| Event-driven | battery (UPower + udev), network (NetworkManager D-Bus), bluetooth (BlueZ ObjectManager and properties), volume (PipeWire/Pulse), nix update (inotify), niri workspaces, MPRIS (session-bus names and properties), tray (SNI registrations and per-item signals) |
| Fixed timers | one shared 2 s ticker drives CPU and memory; disk is sampled every 15th tick (30 s); nix 1800 s. CPU/memory/disk have no click action and no TUI. The tray has no timer at all. Bluetooth adds none: the adapter and device signals drive it, and discovery/pairing live only as long as the open card. |
| Menus (Phase 10) | 10.5 tray/dbusmenu, 10.2 audio card, 10.3 battery polish and 10.4 media are implemented; next is 10.9 clock calendar, then 10.13 Bluetooth once the `bar-icon-labels` branch is merged. in-bar cards only, never a TUI or external launcher; Wi-Fi, volume, battery polish, media, tray/dbusmenu, then clock calendar and Bluetooth. The 10.4b shared design pass was reverted on 2026-11-12, and CPU, memory and disk menus are not planned because the bar values are enough. Palette and the no-Material rule are in the Menu card row above. The card is square on every corner, borderless and 10 px inset on its content at the bar side, and the media card settles centred on the output; its cover is drawn from `internal/artwork` and its seek row is interactive. The battery card stays as the owner wants it: 180 px, three 34 px rows with a Nerd Font glyph, the current profile on `#333333`, first row flush, opened from the module and morphed out of it; profile selection and the charging colour are unchanged. Every card takes keyboard-exclusive focus while open, so Escape dismisses it; outside click and a second click on the module close it too. The scroll indicator is measured against the settled card and drawn only when the list really overflows, never during the open motion, so a short card never flashes a scrollbar. 10.11 adds the workspace active-highlight polish: option 3, label opacity 0.6→1.0 over 120 ms `EaseOutCubic` plus a 1 px horizontal settle on a switch, with no layout shift and no idle animation; option 1, a static 16→20 px active block, is the fallback |
| Wallpaper picker (planned Phase 12) | middle-click on empty bar background opens an in-bar Tide-style 5-card carousel against the bar's inner edge, about 600×230, 16:9 previews, filename under each card, selected border, wheel/PageUp-PageDown paging, no scrollbar and no search in v1; applies with `swaybg` (owner choice), one process per output via `swaybg -o <connector> -i <path> -m fill`, kill/restart on apply, open-output plus an "all outputs" row; incremental cancellable scan of `$XDG_PICTURES_DIR/Wallpapers` with the XDG data-dir and `/usr/share` fallbacks and a repeatable `-wallpaper-dir` override, lazy visible-page thumbnails, q80 JPEG cache at `$XDG_CACHE_HOME/obar/wallpapers/` keyed by path+mtime+size+WxH; Noctalia's wallpaper layer conflict is an open risk, never claim visibility without a live check |
| Icon/text toggle (planned Phase 14) | middle-click on press only inside the cpu, memory, disk, wifi, volume and battery module boxes toggles that module between its existing text and a Nerd Font glyph; a second middle-click returns it to text; no other module gains middle-click; persists as `settings.iconModules` in `layout.json`, default `[]` = text; left-click, right-click, wheel and the bar drag are unchanged |

Live stack: niri 26.04 with `$NIRI_SOCKET` JSON events; PipeWire 1.6.9 + WirePlumber 0.5.18 (`wpctl`/`pactl`); NetworkManager (no iwd); BlueZ 5.87 with one powered `hci0`; SNI watcher; UPower 1.91.5; `powerprofilesctl` works.

## Layout

Left: workspaces.
Middle: MPRIS media.
Right, in this order: recording (only while recording), nix update, cpu, mem, disk, AI usage (planned Phase 11), bluetooth (planned 10.13), wifi, vol, bat, clock, tray (Phase 9, live). While idle the dot is absent, so nix is leftmost with no gap.

Only the empty background between the workspace cells, the media label and the right-side chain is draggable, and only there do the other empty-background gestures apply: left-hold drags the bar, right-click opens the Phase 13 layout editor, and middle-click opens the Phase 12 wallpaper picker. Middle-click inside the cpu, memory, disk, wifi, volume or battery module boxes toggles that module's text/icon state (Phase 14); middle-click on any other module or region does nothing. The Bluetooth glyph has its own hit box in the no-drag set and no middle-click action, and it is hidden while no adapter is present. The media hit box is part of `Bar.DragAllowed` and never starts a drag. Left-click on the media label opens the media card and right-click runs one MPRIS `PlayPause` without a card; neither acts when no player is shown.

When icon/text mode is on, those six modules draw their glyph in place of their text in the same right-chain slot; no other module changes, and the other modules keep their order.

Popups open against the bar's inner edge (above a bottom bar, below a top bar): an edge change destroys the old menus and recreates them from the new `theme.BarPlacement`, so the battery card follows the bar. The media card is centred on the output and keeps its bar-side corners square with no border on that edge, so it merges into the bar rather than floating above it. `-margin` is the gap another bar leaves on the edge obar occupies; with Noctalia at the top, use `-margin 30` for the current 30 px Noctalia bar so the popup clears it. If Noctalia's height changes, use that exclusive height.

### Planned Bluetooth module

Phase 10.13, after 10.9 clock calendar and after the `bar-icon-labels` branch is
merged, adds the module designed in `docs/decisions/0013-bluetooth.md` with the
facts in `docs/research/bluetooth.md`. It is a glyph-only slot immediately
before `wifi`, hidden when no adapter exists, with three states verified in the
installed Nerd Font: off `U+F00B2` at `#505050`, on `U+F00AF` at `#d0d0d0`,
connected `U+F00B1` at `#d0d0d0`, 13 px CaskaydiaCove.

Left-click opens the shared 460 px card, capped at 372 px: the power switch, a
scan row, and `connected` / `paired` / `available` sections with per-kind glyphs,
battery and RSSI only where BlueZ exposes them, connect/disconnect/pair on the
row and the Wi-Fi forget icon behind `forget this device?`. BlueZ is read over
the existing `godbus` with one `GetManagedObjects` and ObjectManager/property
signals, so there is no polling, no new Go dependency and no persisted state.
Discovery and pairing exist only while the card is open; the card's
`org.bluez.Agent1` is registered on open, unregistered on close and never calls
`RequestDefaultAgent`, because Noctalia is the default agent on this machine.
The owner's adapter `hci0` is powered and pairable, the OnePlus Buds 4 is
connected with a 30 % `Battery1` value, and the unpaired Xbox pad is cached in
the object tree, so "paired" means `Paired || Bonded`. No OBEX, tethering, codec
or profile UI, rename, auto-connect pass, notification or discoverable switch is
part of v1.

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
