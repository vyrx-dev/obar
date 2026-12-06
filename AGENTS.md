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
- Wayland: `internal/wl`, adapted from wlbar (MIT, attribution kept) and the generated layer-shell protocol. Direct `wayland-client`; no compositor-specific IPC for the bar itself. `Hide` clears `configured` on a painted surface, so a snapshot between Show and the next configure cannot attach a buffer early.
- D-Bus: `godbus/dbus/v5` for MPRIS, UPower, NetworkManager, BlueZ, power profiles, the StatusNotifierItem watcher/host and the freedesktop notification daemon; first use is the logind resume watch. The SNI host and watcher are hand-written in `internal/tray`; the same package reads each item's `com.canonical.dbusmenu` over a short-lived, sender-scoped connection while its card is open.
- Build: a Go module plus `flake.nix` so it builds without global packages. FreeType, fontconfig, Inter and the CaskaydiaCove Nerd Font fallback are the only non-Go runtime dependencies of the bar itself; `x/sys/unix` provides inotify and the OSD's `poll(2)`. The wallpaper picker adds two optional tools: ImageMagick (`magick`, `convert` fallback) renders a 204×115 preview out of process and the bar decodes only that small JPEG, and `swaybg` applies the chosen wallpaper; without ImageMagick only sources up to 8 MP decode in-process, and without `swaybg` the apply shows one error row, while the picker keeps running. `x/image/webp`, `bmp` and `tiff` are compiled into the binary and need no external decoder. The optional Phase 11 AI usage module also shells out to the external `ai-usagebar` CLI when it is installed; the GitHub module shells out to an installed, authenticated `gh` for read-only `gh api` GETs plus one explicit mark-all-read `PUT` (30 s poll, 15 s profile read, one command at a time, no HTTP client, OAuth flow or token read), and a missing or unauthenticated `gh` hides it, and the Bluetooth module opens one system-bus BlueZ link at startup and keeps it for the session, with no new package or client binary; a missing BlueZ or adapter hides the module and `NameOwnerChanged` recovers it. Tray SVG icons use `github.com/srwiley/oksvg` plus `github.com/srwiley/rasterx` (MIT, compiled in, pulling `x/net` and `x/text` indirectly) because KDE Connect ships an SVG-only icon and no external rasteriser is installed; a pixmap or PNG icon never needs them.
- Performance contract: Phase 10.2 measures 20.9-21.0 MB idle RSS (21,412-21,544 kB at 60 s), 0.25-0.33 % idle CPU, 15-20 CPU ticks, 2,548-4,708 context switches per 60 s and 15-17 threads; the 10.2 binary is 10,902,216 B (10.902 MB) with 12 shared libraries and a 138.7-144.6 ms first frame. A third sample taken while the owner interacted with the desktop measured 31.26 MB / 0.62 % and was discarded as session noise; a closed audio card owns no timer and runs no pactl/wpctl command. Phase 10.4 measures 23,136 kB at 60 s (22.59 MB), 0.23 % idle CPU, 14 ticks, 2,741 context switches, 16 threads, an 11,273,880 B binary and a 159.941 ms first frame; a closed media card reads no position, loads no art and starts no picker work. The merged icon labels add one 13 px FreeType face per scale; Wi-Fi Strength and Connectivity ride the existing NetworkManager signals, and no timer is added. The ticks come from the shared 2 s tick, mostly the recording dot's `/proc` scan; the ticker alone is about 1033 context switches. The bar drag adds no timer (one stopped `time.AfterFunc` per press) and each dragged bar parks up to two hidden preview surfaces with no buffer. The Phase 11 AI usage build measured 22,112→22,664 kB at 60 s (22.13 MB), 0.32 % idle CPU, 19 ticks, 1,884 context switches, 16 threads, an 11,764,016 B binary and a 146.7 ms warm first frame; the final card layout adds no timer or CLI read, and its screenshot is `docs/reference/phase11-ai-usage.png`. The AI module spawns `ai-usagebar` only at startup, on card open past the 60 s floor, on the 150th 2 s tick (5 min), on logind resume and on the footer button, one read in flight. Phase 10.13 measures 23,888 kB at 60 s (23.33 MB), 0.18 % idle CPU, 11 ticks, 2,614 context switches, 15 threads, an 11,620,632 B binary and a 162.835 ms first frame; a closed Bluetooth card owns no timer, the client keeps one system-bus link for the session and the agent exists only while the card is open. The Wi-Fi flat card measures 23,612 kB start → 23,808 kB at 60 s (23.25 MB), 0.18 % idle CPU, 11 ticks, 2,420 context switches, 16 threads, an 11,636,576 B binary and a 176.296 ms first frame; its first open pays the usual one-time buffer floor (VmHWM 48,404 kB) and 12 open/close cycles stay flat at 25,592-25,904 kB, with no timer while the card is closed. Phase 14 measures 23,308 kB start → 23,744 kB at 60 s (23.19 MB), 0.30 % idle CPU, 18 ticks, 1,446 context switches, 15 threads, an 11,674,568 B binary and a 166.9 ms first frame; the text toggle adds no timer, and a middle-click only repaints. Phase 10.9 measures 23,812 kB at 60 s (23.25 MB), 0.38 % CPU, 23 ticks, 2,650 context switches, 16 threads, an 11,717,960 B binary and a 142.438 ms first frame; the calendar adds no timer and only a clock hit box and one card. One shared 2 s ticker drives CPU and memory; the clock wakes once per minute, nix update watches its directory with inotify and ticks only every 30 minutes, battery, volume and network changes arrive as UPower, `pactl` and NetworkManager signals, MPRIS reads only on `NameOwnerChanged` and `PropertiesChanged`, plus `Position` on open and on the 2 s tick while the media card is open, and the tray reacts only to SNI registrations and item signals. The full bar must stay at or below Waybar. The tray drawer adds one 18 px Nerd face per scale; hover flips the expanded state with one repaint and adds no timer or frame loop. The 0.3.0 tree with AI usage and the tray drawer measures 23,864 kB at 60 s (23.3 MB), 0.35 % idle CPU, 21 ticks, 2,759 context switches, 16 threads, an 11,791,328 B binary and a 185.3 ms first frame; the two added faces (14 px Action, 18 px Chevron) and the provider-glyph column cost only their face loads, and the tray drawer adds no timer or frame loop. The wallpaper picker adds no timer while closed; its optional startup warm fills the preview disk cache once, 5 s after the first frame, one entry per distinct output scale, with one `nice -n 10` child at a time behind a ctx-aware single-child slot and a 120 ms gap after any child (failed ones included), pauses while any picker is open, skips entries already cached, stays silent without a preview tool and stops when the pass ends or obar exits, so a warm bar owns no timer and the first picker open is a disk hit rather than a load. Phase 10.12 (OSD) measures 25,172 kB at 60 s (24.58 MB), 0.28 % idle CPU, 17 ticks, 1,906 context switches, 18 threads, a 12,903,560 B binary and a 186.3 ms first frame; `main` is 17 threads, 25,060 kB at 8 s and 12,857,680 B, so the OSD is +1 thread for the backlight `poll(2)`, a flat RSS and +45.9 kB of binary (the 0.3.0 ledger's 16 threads and 11.79 MB predate the wallpaper warm goroutine), with no idle timer; a hidden capsule owns no buffer, commit or frame callback and no OSD surface stays in `niri msg layers`. Phase 10.14 (global opacity) measures 25,412 kB at 60 s (24.82 MB), 0.35 % idle CPU, 21 ticks, 3,058 context switches, 18 threads, a 12,915,024 B binary and a 196.148 ms first frame; the double click adds no timer, goroutine or idle redraw, and the toggle repaints existing surfaces only. Phase 10.15 (section anchors, flush monitor edges, borderless flush side, full-third editor highlight) measures 25,740 kB at 60 s (25.14 MB), 0.38 % idle CPU, 23 ticks, 3,316 context switches, 17 threads, a 12,910,512 B binary and a 198.414 ms first frame; the change adds no timer, goroutine, dependency or settings key, and 10 Wi-Fi open/close cycles leave RSS at 25,828→25,796 kB with 27 fds unchanged and no open surface. The notifications module (branch `feature/notifications`, 2026-11-30, PR #66) is live-checked but not measured for idle RSS: the claim is +0.3-0.5 MB hidden, two module goroutines (godbus read and the ownership watch; an image decode exists only while a picture is processed), zero idle wakeups, about 200 kB per visible toast at 1x (two buffers) and buffers freed when the last toast leaves; the one deadline timer exists only while a toast can expire or a close animation is running. The 0.6.0 GitHub module adds no timer: notifications and the profile feed ride the existing 60th and 900th 2 s ticks, and one `gh` command runs at a time; no fresh 0.6.0 idle sample is claimed.

The owner runs NixOS with niri 26.04. Noctalia was removed by the owner on 2026-11-30 and is not restarted, so nothing overlaps the bar. `-margin N` moves the whole bar N px in from its screen edge and keeps every card attached (it was 30 for Noctalia's bar and is no longer needed). Waybar must not be running while testing.

## Directory layout

```text
cmd/obar/main.go          entry point, flags, wiring
internal/wl/              Wayland client, layer-shell, shm, seat, event loop
internal/wl/proto/        generated layer-shell protocol binding
internal/render/          canvas, text, shapes, easing
internal/niri/            niri workspace event stream and one-shot FocusWorkspace action
internal/clock/           minute-boundary timer and logind resume watch
internal/nixupdate/       flake.lock mtime, inotify watch, 30 min day tick
internal/system/          one 2 s ticker for CPU and memory, disk every 30 s,
                          plus the recording /proc scan
internal/network/         NetworkManager primary connection and Wi-Fi label events
internal/bluetooth/       BlueZ adapter/device snapshot, signals, actions and
                          the card-scoped pairing agent
internal/brightness/      backlight discovery and a poll(2) watch on the
                          selected actual_brightness, no timer or subprocess
internal/bar/             bar layout, module wiring, hit testing, drag gesture
internal/battery/         UPower device snapshot and property signals
internal/audio/           default sink/source and device/app levels via wpctl
                          and pactl JSON, pactl subscribe events
internal/powerprofile/    powerprofilesctl list/get/set wrapper
internal/menu/            popup surface, the reusable row-list menu and the
                          three-column layout editor page
internal/mpris/           session-bus player discovery, metadata and selection
internal/artwork/         mpris:artUrl cover loading, decoding, square
                          thumbnails and a one-cover cache
internal/aiusage/         ai-usagebar CLI client, schema-v1 usage report decode
internal/github/          gh CLI client, notifications, followers and stars,
                          read-only GETs plus mark-all-read PUT, tabs, ETag
                          and pagination
internal/wallpaper/       directory scan, thumbnail cache, swaybg apply/restart,
                          remembered-path state and the next/prev/random list
internal/modules/         one file per module: workspaces, clock, battery,
                          volume, nixupdate, cpu, memory, disk, aiusage, github,
                          wifi, bluetooth, recording, media, tray
internal/osd/             brightness/volume capsule draw, placement, lazy
                          overlay surfaces and the shared auto-hide timer
internal/notify/          org.freedesktop.Notifications daemon, the bounded
                          toast model, one deadline timer, lazy per-output
                          strips and the toast draw/hit layout
internal/tray/            StatusNotifierItem host and watcher, item registry,
                          icon loader/cache, per-item signals and clicks,
                          dbusmenu session, decoder and fallback
internal/settings/        the approved layout.json reader/writer,
                          settings.mediaPlayer and settings.textModules
internal/theme/           colours, font, sizes from the Waybar spec
scripts/                  measure-idle.sh only; animation measurement in Phase 10
docs/                     brief, decisions, research, reference
flake.nix                 dev shell
DEPENDENCIES.md           build and runtime dependencies, optional ones bracketed
```

No config system. Values that vary per machine are flags or constants in
`internal/theme`, not a new file format. The one exception is the layout file in
`docs/decisions/0002-module-layout-editor.md`, which also stores
`settings.mediaPlayer`, `settings.textModules`, `settings.barPosition`,
`settings.trayMode`, `settings.surfaceOpacity` and `settings.mediaCompact`;
there is no second config file.

Dependencies, grouped with what stops working without each optional one:
[`DEPENDENCIES.md`](DEPENDENCIES.md).

## Visual spec

Measured from `docs/reference/waybar.png` (1949x45 crop of the real screen). The image gives colours and spacing. The owner's Waybar `style.css` and config are the source of truth for font family, exact paddings, intervals and module actions; the Phase 0 extraction is in `docs/research/waybar-env.md`. Font size is the one deliberate exception: the reference is 11 px and the owner asked for a small readability bump to 12 px in the same 28 px bar.

| Thing | Value |
|---|---|
| Font | Inter 12px; weight 600 on modules, 400 on workspace labels. The reference Waybar is 11px; 12px is the owner-requested readability bump. The nix glyph is `U+F2DC` and comes from the CaskaydiaCove Nerd Font fallback at the same weight (600). |
| Bar background | `#121212`, no visible border or radius |
| Bar geometry | 28px tall, **bottom edge** by default; `-position top` anchors it to the top instead; `-margin N` moves the bar N px in from its screen edge, leaving the gap another bar occupies, so the bar itself starts at y=N (or ends at screen height - N) and every popup/card starts at N + 28; layer top, exclusive zone 28, full width per output. Left-click-hold on empty bar background drags the bar between the bottom and top edges; the choice applies to every output and is stored as `settings.barPosition` (written once on a settled drag), so a restart returns to it; an explicit `-position top|bottom` still wins for that session and is not written back. A double left click on empty background toggles the base surface between 1.0 and 0.85 (stored as `settings.surfaceOpacity`, `"opaque"` default or `"dim"`, applied at startup and written once on the settled double click); only the base fades, text/icons/borders stay opaque. |
| Module text | `#d0d0d0` |
| Module icons | cpu `U+F061A` + value, memory `U+F035B` + value, disk `U+F01BC` (MDI database) + value, GitHub `U+F09B` (Font Awesome mark) + unread count. Bluetooth, Wi-Fi, volume and battery change the glyph with state and draw no value. One 13 px CaskaydiaCove icon face gives all nine icon modules the same optical size; values stay 12 px. The 4 px value gap and the 14 px module gap are measured from the icon's ink, not a fixed box, and the icon ink is centred against the value's ink band (or in the bar when there is no value). A missing glyph logs once and falls back to that module's text placeholder; ethernet keeps `eth <ifname>`. Bluetooth is hidden when no adapter is present; its text label is `bt <kind>` (Phase 14). The codepoints are in the Network, Bluetooth, Battery and Volume rows below and `PROGRESS.md`. |
| Media text | playing `#d0d0d0`; paused `#d0d0d0` at opacity 0.4 over `#121212` (composites to `#5e5e5e`, so the reference screenshot is paused); centred; hidden when stopped or no player; max 55 characters and ellipsised to the free centre width. Middle-click swaps the full `artist • title` for a compact 13 px `U+F025` headphones glyph, a 4 px ink gap and the title alone capped at 32 runes before the width ellipsis; both forms keep the same tone, the full label keeps its 55-rune cap, and a missing glyph falls back to the full text label (stored as `settings.mediaCompact`, default false) |
| Nix update text | `#7a8b6e` (muted green) |
| CPU critical | `#d08a8a` at >= 92%, normal `#d0d0d0` |
| Recording | `󰻂` (`U+F0EC2`, CaskaydiaCove Nerd Font semibold) in `#d08a8a`, right edge 14 px left of the nix text; nothing drawn and no gap when idle |
| Charging | `#8fa3ad` |
| Active workspace | `#333333` block, full bar height, exactly 16px wide, label `#a0a0a0` |
| Inactive workspace label | `#505050`, no background |
| Module box | margin `2px 2px 0 0`, padding `2px 6px`, so text edges sit ~14px apart |
| Tray | padding `0 4px`, 12px icons, 4px gap between icons; the group sits permanently immediately before `nix` (left-to-right: recording, tray, nix, cpu, mem, disk, ai, github, bluetooth, wifi, vol, bat, clock), and the clock is the rightmost module in both modes. Normal is the default: the icon row only, right-aligned at the standard module gap from nix (the group edge sits `ModuleTextGap - TrayPadding` left of nix so the last icon ink ends `ModuleTextGap` away), with left `Activate`, right dbusmenu, `ItemIsMenu=true` left doing the same. Either menu press settles the tray card at that icon: its right edge lands on the clicked icon's right edge, extending left over the group and clamped to the output, and nested pages plus the inline `‹ Back` row keep the same x. Middle-click anywhere in the group toggles normal ↔ drawer on every output (stored as `settings.trayMode` on the settled press and applied at startup, no timer, and it never activates or calls `SecondaryActivate`) and closes an open tray card first; the group never moves between modes. Drawer is instant: the chevron stays at the group's right edge in both states, the MDI `U+F0141` chevron on its own 18 px Nerd face in `#d0d0d0` in both states; its ink stays `ModuleTextGap` from nix ink. Collapsed shows the chevron alone; expanded leaves the chevron in place and shows the icons to its left, the nearest icon a 4 px gap after the chevron's left ink edge, with the group growing leftwards. Hover shows the icons immediately and leaving hides them, one repaint per change, with no timer or frame loop; the pointer-inside state is tracked in both modes, so switching to drawer with the pointer already in the slot opens at once. A tray card open in drawer mode keeps it expanded until closed. Icon hits are active when expanded; the chevron has no hit box and is inert on left/right. An empty tray draws nothing and leaves no slot, and middle does nothing there; gaps only route the middle mode toggle, never an item action. Submenus replace the card list with the child plus an inline `‹ Back` row; a lazy submenu shows a disabled `loading…` row until `AboutToShow`/`GetLayout` fills it, then the children replace that row. Separators, check/radio glyphs, a submenu chevron and dim disabled rows render, text-only (no dbusmenu icons). No `Menu` or an unreadable/empty layout calls `ContextMenu` once with the click coordinates; never while a card is open. Escape/outside click closes; no timer. Items with `Status=Passive` are tracked but hidden by default (`-tray-show-passive` shows them, matching Waybar's `show-passive-items=false`); `NewStatus`/`PropertiesChanged` Status transitions add or remove the icon and hit box. Icons: pixmap, then PNG, then SVG, then a dim 8px placeholder. Scroll ignored |
| Menu card (live) | card base `#121212`, the same bar surface, so an open card and the bar read as one native surface; every card is square with no outer corner radius on any edge, and draws no border line on the bar-side edge. Card height is one border plus the header and rows. Every card keeps a clear **10 px band at the bottom of its content in both placements** and 8 px at the top and sides; a top bar does not mirror the band. The volume card's boxes sit 8 px in and the media card keeps its 15 px top and 10 px bottom gap, while Wi-Fi, battery, tray, prompt and confirmation content starts at the card's top edge and their rows run down to the 10 px bottom band. The bottom band is part of the card surface, so the 1 px borderless attachment still reads as one surface in both placements. A card's horizontal side comes from the module's current layout section, not the clicked module's position: left and right attach flush to the actual monitor edge (left x=0, right x=output width - card width) and centre is the output centre, with x clamped to >= 0 and a card wider than its output centred at that clamp. The tray card is the one exception: it settles at the clicked icon's right edge, not its layout section (see Tray), so `x = clamp(iconRight - cardWidth, 0, outputWidth - cardWidth)`. A card flush to the monitor edge draws no 1 px `#2a2a2a` vertical border on that outer side; a centred or icon-anchored card keeps both side borders unless its clamped edge lands exactly on x=0 or output width, and the bar-side edge stays borderless. The wallpaper picker and the right-click layout editor are always centred. The vertical bar attachment never changes. A card capped by the screen or its max height shrinks to its last fully visible row. 1 px divider `#2a2a2a`, selected/hover `#333333`, primary text `#d0d0d0`, secondary `#8a8a8a`, critical `#d08a8a`; flat and dark neutral, no blue tint, no Material elevation, ripple or tonal surfaces. Inner panels, fields, hover/selected row bands, the slider track and the toggle keep their existing radii, except the volume card's device and app boxes, which are square. A focused prompt and the forget confirmation are compact `#181818` sub-cards. The card base takes the global 1.0/0.85 alpha; its 1 px border, row bands, panels, text and icons stay opaque, so a selected row is never a near-opaque patch on a see-through card. The wallpaper picker shares the same base path. |
| OSD (live) | Brightness and volume only; no Caps/Num Lock and no external DDC. One 240×48 capsule on the single focused output at the bar scale (480×96 at 2x), minimal r6 (r12 at 2x) so it reads deliberate against the square bar, black `#000000` whose base alpha follows the global surface opacity (1.0 by default, 0.85 when toggled), fully transparent outside the pill; a 184×4 r2 `#333333` track inset 28 px at y=22, fill `#d0d0d0` of width `round(184*level/100)` with a square right end, and the same fill at 0.4 alpha (`0x66d0d0d0`) at the current level when muted. No text, icon, border, divider, thumb, shadow or animation. A new level or mute while visible redraws the same capsule in place and restarts the shared timer; it never hides and recreates it, and the first change of a burst paints with no coalesce delay. Horizontally centred at `(W-240)/2` with a 16 px floor; the capsule always sits at the bottom of the output, so a bottom bar ends it at `height-28-margin-16-48` and a top bar does not move it, keeping only the 16 px floor at `height-16-48`. Overlay layer, exclusive zone -1, empty input region, no keyboard focus and never registered with the pointer router (zone 0 let niri's own 28 px bar zone push the capsule a second time, found and fixed in the live check). The shared 1300 ms auto-hide timer exists only while a capsule is visible; a hidden capsule keeps no buffer, commit or frame callback, and a visible one alternates two 46,080 B buffers so an in-place update always has a free buffer. |
| AI usage card (live) | 460 px wide, capped at 640 px, square, `#121212`, 1 px `#2a2a2a` border on the screen-facing edges only and the shared 10 px band at the bottom in both placements (a top bar does not mirror it). No card header or title and no tabs. Each ready account is a square `#202020` box with a 1 px `#2a2a2a` border, inset 12 px from the card's top and sides and 10 px above the bottom edge, 12 px between boxes and 14 px above the footer. Inside a box: 16 px top padding, a 28 px account line, a 12 px gap, 34 px metric rows and 14 px bottom padding, so the box is 70 + 34n px (104 px for one metric, 138 px for two, 172 px for three), with the 12 px box inset plus its 1 px border putting text 13 px inside the border, 26/434 px from the card edge; the interior is `#202020`, not the card surface, and there is no divider row. A 34 px metric row is a 16 px text line, an 8 px gap, a 6 px meter and 4 px below. Each account header leads with a provider mark at the text edge, with the name 6 px after its advance rather than the shared 22 px icon column: Antigravity draws its official flat IDE mark as a 13 px (per scale) `#d0d0d0` image, rasterised once from the embedded SVG, while cod-openai `U+EC81`, cod-claude `U+EC82`, `</>` `U+F121` for opencode-go and the robot `U+F16A3` for any other brand stay runes; a failed rasterisation falls back to the robot and logs once. The glyph comes from `brand`, or the id before `@` when the brand is empty; the CLI's `icon` field is never used. Account name 13/600 `#d0d0d0`; a plan subtitle 11/400 `#8a8a8a` after a 6 px gap only when it adds information (normalised case/punctuation/spacing comparison, so an equal, contained or same-word plan is dropped); the auto-active account carries one 6 px `#7a8b6e` dot at the right text edge, with no `on bar` text or animation. Metric label 12/400 `#a0a0a0` at the left (`Rolling (5h)`/`Weekly (7d)`/`Monthly`, or the provider's own label; when an account reuses two or more model-pool labels across its windows, such as Antigravity's `Gemini` and `Claude & GPT OSS`, each pool gets one quiet 20 px heading at the box's text edge in 11/400 `#8a8a8a` in first-appearance order, and its rows keep the normal window labels with no per-row pool prefix; a single-pool or generic account grows no heading); on the same 16 px line, before the 13/600 percent at the right edge (`#d0d0d0` normal, `#7a8b6e` at >= 75 % and < 92 %, `#d08a8a` at >= 92 %), a secondary 11/400 `#8a8a8a` countdown text, no icon or marker, then an 8 px gap (`3h 15m`; `Mon 15:04` beyond a day, local `15:04` once passed; no `resets` prefix and nothing when the reset is absent); 6 px meter with a `#333333` track, a `#d0d0d0` fill normal, `#7a8b6e` at >= 75 % and < 92 %, and `#a85a5a` at >= 92 %, with 3 px rounded ends and 4 px of its row below the meter. Every metric row zones by its own percent, including the long-window row (no positive `window_secs`), so the Monthly row matches the bar glyph. The bar's number stays `#d0d0d0`; only its glyph takes the active account's long-horizon zone, so the colour cannot be read as the displayed 5 h value. The bar critical tone is the shared readable `#d08a8a` (6.86:1 on `#121212`); the card critical text is the same `#d08a8a` and its fill `#a85a5a`. The warning tone is the nix `#7a8b6e`. Thresholds are the theme constants `AIUsageWarningUsage=75` and `AIUsageCriticalUsage=92`. Footer 28 px: 12/400 `#a0a0a0` middle-ellipsised text `updated 2m ago · stale` (stale only when true) and a 14 px `U+F0450` refresh glyph in its own 28 px hover box; while an `ai-usagebar` read is in flight the glyph is replaced by the shared 270° arc (7.5 px radius, 1.8 px stroke, one turn per 850 ms, frame-driven, no fake minimum, no timer), which resets on the result or on close. Empty state `no accounts ready` with `ai-usagebar returned no ready accounts`; missing CLI `ai-usagebar unavailable` with `check the CLI.` No 10 px text and no `#505050` appears in the card. No graph, token count, daily series, model breakdown or projection is drawn because schema v1 does not carry them. |
| Media card (live) | 460 px wide, 200 px content height, `#121212` background; a 16 px `U+F02CB` headphones button in a 28 px box at the top-right opens the player page, settles by the media module's layout section (centred at `(outputWidth - 460) / 2` while media stays in the centre section) and is flush with the bar's inner edge: bottom bar card bottom at the bar top with a square bottom edge, top bar card top at the bar bottom with a square top edge, and no border line on that edge; the 1 px `#2a2a2a` border stays on the screen-facing edges. Row hover/selected backgrounds are clipped to the square card. It opens from the media label and settles by that section. 15 px top padding and a 10 px bottom gap in both placements (a top bar does not mirror it), 96 px cover, 16 px gap, 13 px semibold title `#d0d0d0`, 12 px artist `#8a8a8a`, optional 11 px album `#8a8a8a`, each one line ellipsised. 12 px below: 10 px elapsed/total `#8a8a8a` and a working 6 px seek track `#2a2a2a`/`#d0d0d0` with its existing rounded ends. 12 px below: three 32 px transport boxes with 22 px gaps and 16 px glyphs, previous/next `#8a8a8a`, play/pause `#d0d0d0`, fires on release inside the same box, hover `#f0f0f0` on `#333333`, press `#a0a0a0`; a 10 px bottom gap follows the transport row. Missing or broken art: 96 px `#242424` panel with a 24 px `U+F001` glyph `#505050`. No album-art dependency, visualizer, heart, shuffle/repeat or source menu. |
| Calendar card (live) | 340 px wide, 263 px tall in both placements, square, `#121212`, 1 px `#2a2a2a` border on the screen-facing edges and the shared 10 px band at the bottom like every card. Header 40 px: lowercase `november 2026` title at 12 px semibold `#d0d0d0`, then 28 px prev/next buttons 6 px apart at the right text edge with 16 px `U+F053`/`U+F054` chevrons in `#8a8a8a`; the 1 px header divider sits on the title boundary. 11 px `mon`–`sun` weekday row (20 px) in `#8a8a8a`, then a Monday-first 6×7 grid of 44×32 cells: current-month numbers only (no adjacent-month numbers), 12 px `#d0d0d0`, today on a full-cell `#333333` block. Day clicks are inert; no notes, events, dots, reminders, week numbers or month slide; prev/next repaints in place. No Google/CalDAV sync and no notifications: Noctalia used to own those and is now removed, but a second path would still add a CLI (`gcalcli`), so event dots stay deferred and unscheduled. Short outputs clamp the card to the screen and shrink the six cell rows evenly to a 20 px floor; a 1080 px output keeps 263. Opens on the clicked output, against the bar and anchored by the clock's layout section, closes on Escape, outside click or a second clock click; one popup at a time, no timer while closed, no config. |
| Labels | lowercase where text remains (text mode, ethernet, clock); icons are the default for cpu, memory, disk, ai, bluetooth, wifi, volume and battery, and nix keeps its `❄  8d` glyph; middle-click shows that module's text label instead (Phase 14), with AI as `ai 4%` / `ai --` |

Text as shown: `❄  8d`, then a chip glyph and `11%`, a memory glyph and `5.6gb`, a disk glyph and `55%`, an excited-robot glyph and the active account's shortest-window percent (`4%`), a Bluetooth state glyph, a Wi-Fi strength glyph only, a volume level glyph only, a vertical battery with its level fill, `21:27`, media as `artist • title`. The right-side icon modules carry no words: cpu, memory, disk, AI usage and GitHub keep their value beside the glyph, and Bluetooth, Wi-Fi, volume and battery carry their state in the glyph alone, in that order with the usual 14 px gaps. The Phase 8 evidence for the media label stays `kensuke ushio • in the pool` at the centre; its right side was recorded with the older word labels.

The screenshot's CPU module also shows `79°C`. The brief says no temperature. Follow the brief. The Waybar config still contains a temperature module; do not port it.

The Phase 3 power-profile popup is intentionally raw: plain rows on a flat card against the bar's inner edge (above a bottom bar, below a top bar), no animation. Tide-style animation and morphing are Phase 10.

Phase 10 menu cards use the Menu card row above: in-bar only, never a TUI or external launcher, display and actions only, and dark neutral so they sit against the `#121212` bar and echo the `#333333` active workspace. A closed menu adds no timer; the calendar is a plain read-only month grid, not a Material date picker, with no events or notification path.

### Design consistency

Every menu and card is one product, not a collection of independently styled widgets.

- Take radius, border, padding, row height, icon column, hover/selected state, motion and typography from the shared tokens in `internal/theme` and `internal/menu`. No per-menu one-off radius, padding, hover style or colour.
- The 10.4 media card is the most recent card: a later visual pass may borrow its hierarchy, spacing rhythm and typography where it fits, but the volume/audio card keeps its two separate square `#202020` device boxes (output and input side by side, equal, 8 px apart, with 8 px above and the shared 10 px band below in both placements) and the separate full-width square app box below, and the Wi-Fi, battery and tray cards keep their own row heights and content. Only the shared 10 px bottom band and the square, borderless attachment are common to every card; never restyle a working menu just to match another.
- UI/UX only. A visual pass never changes a button, action, row, label, key, value, order or behaviour; it changes how the menu looks, not what it can do.
- Where Tide has no equivalent menu (Wi-Fi, audio, battery, tray, calendar), adapt the same spacing, hierarchy, radius and motion rather than inventing a different style.
- One surface: the bar and every menu base are `#121212`, with the bar-side edge square, borderless and attached; the 1 px `#2a2a2a` divider stays on the screen-facing edges only. The compact `#181818` prompt and confirmation are the only raised tones.
- Menus slide out from behind the bar: the card is full size from its first frame and only its bar-normal offset changes (240 ms open / 160 ms close, frame-synced, no idle timer, no scale or squeeze). A page swap tweens the card rectangle and fades content inside one surface kept at the largest page size.
- A layout that needs a different structure (boxed panes, cover art, a calendar grid) still uses the same outer shell, spacing rhythm, palette and interaction states.
- Obar palette only: no Tide or Material colours.
- Check any visual change on every affected menu with screenshots before commit; it must look intentional and consistent.
- No shadows, and no blur or excess animation drawn by obar itself. Consistency is the premium signal.

### Behaviour facts

The Waybar config is the source for every row except the bar drag, which the owner requested after the port started.

| Thing | Value |
|---|---|
| Workspaces | one 16 px cell per workspace after a 1 px lead, in whichever section the layout gives them. Left-click an inactive cell sends one niri `FocusWorkspace` action over a short-lived `$NIRI_SOCKET` connection (2 s deadline, validates `{"Ok":"Handled"}`); the active cell is a no-op, and right or middle on a cell is inert and never opens the layout editor. The frame stores the row's physical origin and draw-order list; hits use the 1 px lead + 16 px pitch and the full 28 px bar height. No timer, no poll and no new dependency; a failure logs once |
| CPU | `100 * (1 - Δ(idle + iowait) / Δtotal)` from `/proc/stat`, 2 s interval; chip glyph `U+F061A` + `11%`, both in the normal colour; critical `#d08a8a` at >= 92% on both; no temperature; no click action |
| Memory | `MemTotal - MemAvailable`, GiB to one decimal, displayed as `5.9gb` beside the memory glyph `U+F035B` (the value says gb but is GiB); no click action |
| Disk | `(f_blocks - f_bfree) * 100 / f_blocks` on `/`, floor, shown beside the disk glyph `U+F01BC`; 30 s interval (every 15th 2 s tick); no click action |
| Nix update | mtime of `/etc/nixos/flake.lock`, whole days since (`❄  8d`, two spaces after the glyph); `<7d` ok `#d0d0d0`, `7–13d` warning `#7a8b6e`, `14d+` critical `#d08a8a`, missing file `❄  ?` critical; inotify on `/etc/nixos` (modify, attrib, close-write, create, moved, delete) plus a 1800s ticker for the day rollover; signals only when the day count or presence changes, no polling and no signal 8; text mode (Phase 14) drops the glyph and draws `nix 8d` / `nix ?` in the same colours |
| Recording | `/proc` scan on the existing 2 s CPU/memory tick: read each pid's `comm`, and only when it starts `gpu-screen-rec` read `cmdline` for `gpu-screen-recorder` (same process as the owner's `pgrep -f`); skip obar's own pid. `󰻂` in `#d08a8a` right edge 14 px left of nix; absent when idle. Left-click runs `~/Scripts/screenrecord` once in a goroutine; no right-click, scroll or TUI, and no animation |
| Bar drag | Left press on empty background arms a gesture; a 200 ms hold or 4 px of Manhattan movement starts it, and an earlier release is a plain click (nothing happens on empty background). The candidate edge is `origin + surface Y < output height / 2 ? top : bottom`, recomputed on motion and again on release, so a mid-screen release still snaps to the nearest edge. Module presses keep acting on press; every drawn module box in any section (including the 14 px gaps between adjacent modules in a section), the workspace cells, the media label and the tray group never arm a drag. Section gaps are not drag targets because the boxes tile them; only empty background outside a drawn group drags. Painting pauses for the gesture so no commit can make the compositor re-pick the pointer target; release hides the ghost and re-anchors every bar with one `set_anchor` + commit. Escape cancels. The ghost is a 28 px layer-top strip with exclusive zone 0 (it moves with other bars' zones but reserves nothing) and an empty input region, created lazily per edge. No animation, no timer; a completed edge change writes `settings.barPosition` once |
| Wi-Fi menu (live) | Left-click the Wi-Fi module opens the 460 px single card, capped at 372 px, in the Bluetooth card's layout: header with Wi-Fi glyph + on/off toggle, a 28 px refresh button left of a 6 px gap that requests one scan without closing the card and spins only while NetworkManager reports the scan in flight, then flat one-line 42 px rows. The current network is first with a tick, the signal as a right-aligned `NN%`, a lock when secured, and the disconnect (power) plus forget (trash, saved profile only) icons; other rows show signal + lock only. Forget asks `forget this network?` in the compact confirmation and calls `Settings.Connection.Delete` after it, disconnecting first when current. Saved profiles match by SSID + key management through `Settings.Connection.GetSettings`; saved/open networks activate directly, a locked unsaved one opens the opaque compact password prompt, and a saved activation failing with missing/wrong secrets reopens it with an error. Clicking the current network is a no-op and the current row is never repeated in the list. `WiFiSnapshot.Scanning` follows NetworkManager's `Device.Wireless.LastScan`: the session reads it as the baseline, publishes Scanning, requests one scan and clears it when LastScan advances or after a 5 s safety fallback, so the spinner has no fake minimum. The header switch keeps the card open (`Header.SwitchKeepOpen`), and the open scan uses the same path. The NM session opens with the card and closes with it; no idle timer. |
| Network | Wi-Fi glyph only for 802-11-wireless, using the five-step MDI array (`U+F092F` 0-14 %, `U+F091F` 15-39 %, `U+F0922` 40-49 %, `U+F0925` 50-59 %, `U+F0928` 60 %+), restricted `U+F0929` for portal/limited, and off/disconnected `U+F092E` in `#d08a8a`; no SSID and no number. `eth <ifname>` stays text for 802-3-ethernet. NetworkManager `PrimaryConnection`/`PrimaryConnectionType`/`Connectivity` from one `GetAll`, the active AP's `Ssid`/`Strength` from one `GetAll`; `PropertiesChanged` (manager and the one active AP), `StateChanged` and scoped `NameOwnerChanged`, no polling and no timer; left-click opens the Wi-Fi menu, scroll ignored, no TUI. A missing glyph falls back to `wifi <ssid>` / `wifi --`. |
| Bluetooth (live) | glyph-first module immediately before `wifi`, hidden when no adapter is present: off `U+F00B2` at `#505050`, on `U+F00AF` at `#d0d0d0`, connected `U+F00B1` at `#d0d0d0`, 13px CaskaydiaCove, own hit box in the no-drag set. Text mode (Phase 14) draws `bt <kind>` (`bt buds`, `bt phones`, `bt speaker`, `bt pad`, `bt kb`, `bt mouse`, `bt phone`, `bt pc`, plain `bt` when off, none or unknown, `bt N` for multiple connected); full device names and battery stay card-only. Left-click opens the 460px card capped at 372px with the shared 10px bar-side band: header `bluetooth` + glyph, a 28px refresh button that starts/stops discovery without closing the card and spins only while BlueZ reports `Discovering` (270° arc, 7.5px radius, 1.8px stroke, one turn per 850ms, drawn per frame only while the card is open and discovering), and the 36x20 power switch. Flat one-line 42px rows, names only: connected devices first with a tick, battery as a right-aligned `NN%`, `U+F1F8` forget on known rows behind `forget this device?`; no section labels, no second line and no address for named devices. Nameless nearby devices collapse behind `show N unnamed devices`, expanding to `hide unnamed devices` plus address rows, so an unpaired unnamed device stays pairable. A pending operation is the row's trailing text and disables only that row; the card stays open through actions. Empty/off/error states are one static row. BlueZ over godbus: one system-bus connection for the session, one `GetManagedObjects` at startup, `InterfacesAdded`/`Removed`, path-namespaced `PropertiesChanged` under `/org/bluez` and `NameOwnerChanged`, coalesced updates; actions carry context deadlines (30s pair/connect, 10s disconnect/remove, 5s property writes), one operation per device. An `org.bluez.Agent1` at `/org/obar/BluetoothAgent` (capability KeyboardDisplay) is registered only while the card is open on a separate connection, never calls `RequestDefaultAgent`, takes one pending request and rejects it on `Cancel`, `Release` or close; closing also calls `CancelPairing` and stops a scan obar owns. If BlueZ is absent the module hides and `NameOwnerChanged` brings it back. No polling, no timer, no OBEX, tethering, codec/profile UI, rename, auto-connect pass, discoverable switch or persisted state |
| Media | centred `artist • title`; direct `ListNames` + `NameOwnerChanged` discovery of `org.mpris.MediaPlayer2.*` (`playerctld` ignored; KDE Connect only when no other eligible player exists); show the playing player by latest Playing transition, else the most recently active paused; hide when stopped or none; max 55 characters, ellipsised to the free centre width; playing `#d0d0d0`, paused `#d0d0d0` at 0.4 opacity (`0x66`, composites to `#5e5e5e`); no animation, no timer; its hit box never starts a bar drag. Left-click opens the media card (cover, title/artist/album, seek, transport) from the selected player's `Metadata` and `Position`; right-click runs one MPRIS `PlayPause` without a card; middle-click toggles the persisted compact form (`settings.mediaCompact`, 13 px `U+F025` headphones glyph, 4 px ink gap, title only capped at 32 runes before the width ellipsis; the full label keeps its 55-rune cap) on every output and never opens the card or picker. The card reads the position on open and on the existing 2 s tick while open, calls `SetPosition`/`Seek` on release, and closes when the player stops or exits while the main page is showing; the player page stays open with one `no players` row and its back chevron closes it; no player means no card. Art comes from `mpris:artUrl` through `internal/artwork` (local file/data only in v1; remote http(s) art is deferred to keep the binary and RSS down; one cached cover per track). A 28 px headphones button at the card's top-right opens a heading-free player page with an icon-only back chevron and one row per showable player with `playing`/`paused` and a tick on the shown one; selecting only changes the display and is stored as `settings.mediaPlayer` in `layout.json`. A manual choice wins while that player is showable, then the automatic rule takes over; the stored key survives the player leaving and returns with it. |
| Clock | one timer to the next minute boundary; logind `PrepareForSleep(false)` refreshes after resume; no per-second tick. Left-click opens the calendar card; middle and right do nothing there. Its hit box is in the no-drag set, and a closed calendar owns no timer. |
| OSD | brightness and volume only. Brightness comes from `internal/brightness`, which picks the `/sys/class/backlight` device with the largest positive `max_brightness`, prefers `actual_brightness`, seeds and drains the first value, then blocks in `poll(2)` with `POLLPRI` and emits only changed rounded percentages; volume subscribes to the existing `internal/audio` `Updates()`, reads `Snapshot()` and suppresses the first valid snapshot, `ok=false` and unchanged percent/mute; the first real change of a burst paints immediately and the follow-up coalesces over 16 ms (one frame). One 240×48 capsule on niri's focused output, then the last pointer-entered output, then the sole output; with several outputs and no answer it draws nothing. A change while visible redraws the same capsule in place (percent or mute) and restarts the shared 1300 ms `AfterFunc`, which posts to the main select and hides all; a hidden capsule keeps no buffer, commit or frame callback. No timer while hidden, no startup OSD, no Caps/Num Lock, no external DDC and no config key. |
| AI usage (live) | right chain after `disk` and before bluetooth; read-only. Bar: 13 px Omarchy `md-robot_excited` `U+F16A3` plus the auto-active account's shortest positive window percent (`4%` for rolling 5 h even when monthly is 65 %; first metric when no positive `window_secs`), always `#d0d0d0`; only the glyph takes that account's long-horizon zone — normal `#d0d0d0`, warning `#7a8b6e` at >= 75 % and < 92 %, critical `#d08a8a` at >= 92 % — where the long-horizon metric is the highest-percent metric with no positive `window_secs` and no zone is drawn when none exists. The number never takes the zone tone, so the colour cannot be read as the displayed 5 h figure. The text fallback is `ai 4%` with the same zone on the `ai` token only, and `ai --` before the first read or without the CLI. Left-click only; own hit box in the no-drag set. Auto-active is the ready account with the highest shortest-window percent, ties staying in report order: no manual selection, no tabs, no providers page, no `settings.aiProvider` and no `-ai-provider`. The card is 460 px, capped at 640 px, with one `#121212` surface, no header, the shared 10 px band at the bottom in both placements, and one square `#202020` 1 px `#2a2a2a` box per ready account (12 px inset, 12 px apart, 14 px above the footer; 70 + 34n px tall, 104/138/172 px); the auto-active account carries one 6 px `#7a8b6e` dot. Account header: leading provider mark (Antigravity's official flat IDE mark as a cached 13 px-per-scale `#d0d0d0` image from the embedded SVG, © Google LLC, see NOTICE; otherwise cod-openai `U+EC81`, cod-claude `U+EC82`, `</>` `U+F121`, robot `U+F16A3` fallback; a failed rasterisation falls back to the robot and logs once), then the name at 13/600 plus a plan subtitle 11/400 `#8a8a8a` only when it adds information (normalised equality/containment, no provider-specific branch); metric rows 34 px (16 px text line: 12/400 `#a0a0a0` label, then a secondary 11/400 `#8a8a8a` countdown text, no icon or marker, an 8 px gap and the 13/600 percent at the right edge, normal `#d0d0d0`, warning `#7a8b6e` at >= 75 % and < 92 %, critical `#d08a8a` at >= 92 %; an 8 px gap, a 6 px meter with 3 px ends, fill normal `#d0d0d0` / warning `#7a8b6e` / critical `#a85a5a`, and 4 px below); footer `updated … · stale` (stale only when true) at 12/400 `#a0a0a0`, middle-ellipsised, plus a 14 px `U+F0450` refresh glyph in a 28 px hit box (the shared 270° arc, 7.5 px radius, 1.8 px stroke, one turn per 850 ms, while a read is in flight; reset on result/close); empty `no accounts ready` / `ai-usagebar unavailable`. Reads only `ai-usagebar usage --json` schema v1 (CLI 1.57.2 on this machine), with no HTTP/OAuth, token reading or new dependency; vendors are not read. Refresh on startup, on card open when > 60 s old, on the existing 150th 2 s tick (5 min), on logind resume and on the footer button (which bypasses the open floor but not the one-in-flight guard); no new timer or watch. The card follows the existing 2 s tick for reset countdowns while open. Optional external CLI |
| GitHub notifications (live) | right chain after AI usage and before bluetooth; 13 px Font Awesome GitHub mark `U+F09B` plus the unread notification count, both dim `#505050` at zero, `gh --` before the first read, hidden when `gh` is missing or unauthenticated (one log line), `-github` off flag; own no-drag hit box, left-click opens the card, middle-click toggles the tenth text label (`gh 6` / `gh 0` dim / `gh --`), no right-click or wheel. The card is 460 px, capped 372 px, square with the shared 10 px bar-side band and no title: a pinned 38 px header row has compact chips flush to the card's left edge (label + 14 px each side at 13 px, active fill `#333333` from the card's top border to the divider, inactive on `#121212`; active 13/600 `#d0d0d0`, inactive 13/400 `#8a8a8a`; no gap between chips) and the 28 px refresh (shared 270° arc only in flight) plus the global clear-all tick on the same row at the right, 6 px apart and 14 px from the right edge; no full-width fill, no separate action row. Notifications shows one 60 px row per event: 14 px padding, unread 6 px `#d0d0d0` dot, 10/400 `#8a8a8a` repo with relative time right, a one-line ellipsised 13/600 `#d0d0d0` title (12/400 `#a0a0a0` read) and 11/400 `#8a8a8a` reason; no hover band; click opens the strict page. The clear-all tick is on both tabs: one `PUT notifications` marks all notifications read, then on success it empties Notifications, invalidates the ETag/cache, clears Activity and resets its baseline to the current state, zeroes the bar and leaves both tabs empty until genuinely new events; on failure rows stay and one error row appears. Activity shows one list: up to three recent GraphQL followers first (no time), then the newest six GraphQL stars across all owned non-fork repos by `starredAt` desc (with time), one 60 px row each with no hover band, a 28 px `#202020` circular initial, a 12 px person-plus/star glyph before the action, `@login` 13/600, action 11/400 and, for stars, relative time; the follower total is the quiet `NNN followers` footer. GraphQL follower order matches the web recent list; star rows and new-star toasts open `https://github.com/<login>` (the actor), notification rows keep the repo/subject URL. Neither follower rows nor stars are a per-repo totals list. Empty states `no notifications` / `no recent activity`; one surface, flat, square. `internal/github` runs `gh api -i --method GET` through `exec.CommandContext` (unread inbox, followers through the GraphQL viewer up to 5x100, stars through one nested GraphQL query over all owned non-fork repos with `STARRED_AT` desc, one command at a time) and the one explicit `PUT notifications`; it never logs bodies, titles, logins, stderr or tokens. `ETag`/`Last-Modified`/304 keep the cache; 304 does not start the manual floor. Notifications poll on startup and every 60th 2 s tick (120 s), plus one card-open read with a 60 s floor and a 60 s manual-refresh floor; followers/stars read on Activity and every 900th tick (30 min); the first profile read is a silent baseline and later new followers/stars post one in-shell `GitHub` toast each (default opens the actor profile, `ExpireTimeout -1`, burst capped, deduped, no timer); a 403/429 reset backs off until `X-RateLimit-Reset`; no desktop notification, no per-thread mark-read, no other write; optional external `gh` and `xdg-open` |
| Battery | UPower `Percentage` rounded; ten-step vertical arrays: default `U+F007A`-`U+F0082` then full `U+F0079`, charging `U+F089C`/`U+F0086`/`U+F0087`/`U+F0088`/`U+F089D`/`U+F0089`/`U+F089E`/`U+F008A`/`U+F008B`/`U+F0085`, index `floor(percentage/10)` clamped to 9, fully charged `U+F0085`; `#8fa3ad` while charging, `#d08a8a` at <= 10 %; no number. `PropertiesChanged` only, no polling; left-click opens the power-profile card; an unavailable snapshot shows the text `bat --`. |
| Volume | `pactl subscribe` filtered to sink/server changes + `wpctl get-volume @DEFAULT_AUDIO_SINK@`; glyph-only: `U+F026` low (0-32 %), `U+F027` medium (33-65 %), `U+F028` high (66-100 %), mute `U+F075F`, at the shared 13 px optical size in `#d0d0d0`, no number; `vol --` only when the audio snapshot or the glyph is unavailable; right-click toggles mute, one wheel notch is 5 % (wheel up is louder); left-click opens the 440 px in-bar audio card: two separate equal square `#202020` device boxes inset 8 px from the card's left and right edges and 8 px apart, output on the left and input on the right (each a small label, the middle-ellipsised device name with its picker chevron, and one level row carrying the only device glyph, the track and the percent), a separate full-width square `#202020` app box 8 px below with the apps label and per-app rows; the content keeps 8 px at the top and the shared 10 px band at the bottom in both placements, so a top bar does not mirror it; output/input device pickers (370 px, current-first with a right tick), per-app level/mute, one popup at a time, no timer; source-level `pactl` events are ignored while the card is closed; semibold 12, `#d0d0d0`, no muted colour |
| Tray | hand-written SNI host: always owns `org.kde.StatusNotifierHost-<pid>` and registers with the existing watcher; if the watcher name is free it takes it with `DoNotQueue`, exports the watcher, seeds registered items and registers itself as host, switching roles on `NameOwnerChanged` (Noctalia was removed and no watcher runs live, so obar takes the watcher name itself when it is free). The group sits permanently immediately before nix, at 12 px icons with 4 px padding and a 4 px gap, keeping the standard ink-to-ink module gap from nix; the clock is rightmost. Left click `Activate`; right click opens the item's dbusmenu in the in-bar card (`ItemIsMenu=true` left also opens it), with nested pages in the same card and an inline Back row. The card settles at the clicked icon's right edge, not the tray's layout section, and changing pages keeps that x. A missing, failed or empty menu asks the item for `ContextMenu` once. Middle toggles normal ↔ drawer on every output, on the chevron or an icon (no `SecondaryActivate`), and closes an open tray card first: the single MDI `U+F0141` chevron stays at the group's right edge in both states on an 18 px face, its ink the standard module gap from nix; expanded shows the icons to its left after a 4 px gap. Hover shows and hides the row instantly with one repaint and no frame loop, and a card keeps it expanded. Icon hits are active when expanded, the chevron is inert on left/right, and an empty tray draws nothing and leaves no slot; scroll ignored. `Status=Passive` items stay in the registry but are not drawn unless `-tray-show-passive` is set; a status transition repaints only when visibility changes, and no other property filters an item. Signal-driven, no timer; every output draws the same tray |
| Event-driven | battery (UPower + udev), network (NetworkManager D-Bus), bluetooth (BlueZ ObjectManager and properties), volume (PipeWire/Pulse), nix update (inotify), niri workspaces, MPRIS (session-bus names and properties), tray (SNI registrations and per-item signals), notifications (`Notify`/`CloseNotification`/`NameOwnerChanged`) |
| Fixed timers | one shared 2 s ticker drives CPU and memory; disk is sampled every 15th tick (30 s); nix 1800 s; GitHub notifications every 60th tick (120 s) and the GitHub profile feed every 900th tick (30 min) on the same ticker. CPU/memory/disk have no click action and no TUI. The tray has no timer at all. Bluetooth adds none: the adapter and device signals drive it, and discovery/pairing live only as long as the open card. The layout editor adds no timer either: the 200 ms hold is one stopped `AfterFunc` per press, and edge autoscroll is driven by compositor frames only while a drag is held. The OSD adds no idle timer: one backlight `poll(2)` goroutine waits in the kernel, volume rides `internal/audio`, and the only OSD timer is the shared 1300 ms auto-hide, which exists only while a capsule is visible. Notifications add one deadline timer, which exists only while a toast can expire or its close animation is running; a bar with no notification owns no timer from that module. |
| Notifications (live, PR #66) | one `godbus` session connection owns `org.freedesktop.Notifications` (AllowReplacement+DoNotQueue; a non-primary reply logs once and waits for `NameOwnerChanged`, never queues or steals; losing the name clears toasts, history and queued signals and destroys the strips). Only `body`, `actions` and `icon-static` are advertised; markup and entities are stripped, summary/body cap at 1024 bytes and the body at three display lines. `expire_timeout` -1/absent uses the urgency default (low 3 s, normal 5 s, critical sticky), 0 never expires, explicit positive values are honoured and clamped to 100 ms-30 s, `resident` does not extend expiry (an action on a resident toast keeps it open until dismissed); restore re-times with the fresh urgency default; `transient` is kept out of history; unknown `replaces_id` and a replace of a closing id make a new toast. One mutex-guarded newest-first model retains 20 toasts (oldest dropped with reason 4, one log line) and draws three; a 10-entry in-memory history holds dismissed, expired and DND-suppressed toasts (consecutive duplicates collapse, no disk state, no `layout.json` key); `--notify history` or `--menu notifications` opens one 460 px, 372 px-capped centred shared card with five 52 px two-line rows (title 13/600 with the 10/400 time right-aligned on that line, body 12/400, no source line), a 28 px dim `… N more` row, a critical left accent, a 20 px right-edge delete box (12 px trash `U+F01B4`, `#505050` rest / `#d08a8a` hover, consumed without restoring) that removes the row and keeps the card open, click-to-restore with a fresh timeout, empty `no notifications`, and no timer while closed. Images are decoded off the bus: `Notify` replies first and a short-lived goroutine decodes `image-data`/`image-path`/the app icon at `40 * max(output scale)` (8 MP/16 MB caps), attaching only if the toast generation still matches; text paints immediately with the 28 px image column reserved and reflows if the decode fails. One lazy `obar-notify` overlay strip per output, anchored flush to the output's right edge and 16 px in from the bar-opposite screen edge, width = 16 px + the widest settled toast (max 356 px at 1x) and unaffected by `-margin`; toasts are right-aligned with 10 px between them and slide horizontally in from the right edge. Toasts are content-measured between 200 and 340 px wide, square like the bar and cards, with a 1 px `#2a2a2a` border on all four edges, `#121212` via `theme.WithSurfaceOpacity`, 14 px padding, no app-name line, a 13/600 title, up to three 12/400 body lines with a 4 px gap, and a 28x28 image only when one was sent. Only critical gets a 2 px `#d08a8a` left accent. Actions are a right-aligned 28 px row (`default` never rendered); there is no close X. Left, middle or right click anywhere on the body fires `default` or dismisses (reason 2), while an action button stops propagation and fires its action then dismisses. Motion: 240 ms EaseOutQuint from fully clipped at the right edge (240 ms = `MenuOpenDuration`) and 160 ms `EaseInOutQuad` back out (`MenuCloseDuration`), no fade/bounce, text from the first frame, frame-driven with no idle timer; input region = settled toast rectangles from the start. The critical 2 px accent is a plain straight full-height bar at the left inner edge. Hover pauses expiry and uses `#242424`; buttons hover `#333333`. No sound, inline reply, DND key or persisted state. Idle cost is two module goroutines (godbus read + ownership watch); no new dependency |
| Menus (Phase 10) | 10.5 tray/dbusmenu, 10.2 audio card, 10.3 battery polish, 10.4 media, 10.13 Bluetooth and 10.9 clock calendar are implemented; the icon labels are merged as PR #37, Bluetooth merged as PR #41, and the Wi-Fi card was reworked flat after the Bluetooth card on `feature/wifi-flat-card-refresh`, with the header refresh and the `LastScan`-driven spin, merged as PR #42. Historical execution order (2026-11-30; all items are now implemented or closed): the 10.12 OSD merged as PR #57 after the live check, global opacity (double-click 1.0<->0.85), section-based card anchoring plus a centred layout editor (implemented 2026-11-30 as Phase 10.15), GitHub notifications (Phase 11.5, merged as PR #74), native in-shell notifications (merged as PR #66), 15 publish prep (only if asked, last); 10.10 is closed as defaults kept, and the AI usage and GitHub cards are live. 13 layout editor (#50), 12 wallpaper picker (#53), the `obar --wall` CLI (#54), the margin fix (#56) and the wallpaper warm (#55) are merged. The text toggle landed first because it is small and independent: the text labels already existed as the missing-glyph fallback, so it was nine hit boxes plus one settings key. Wi-Fi PR #39 was closed unmerged, so main kept the last-merged Wi-Fi card until this rework. in-bar cards only, never a TUI or external launcher; the menus landed Wi-Fi, volume, battery polish, media, tray/dbusmenu, Bluetooth, the clock calendar, AI usage, the layout editor and the OSD; 10.11 workspace polish is closed as kept (the original block stays, no motion). The calendar (10.9) is a plain read-only month grid, like Omarchy: no events, no Google/CalDAV sync, no dots and no notifications. Event dots stay deferred and unscheduled even though Noctalia is removed: they would add a CLI (`gcalcli`) and the native notification work comes first (`docs/research/calendar-events.md`). The 10.4b shared design pass was reverted on 2026-11-12, and CPU, memory and disk menus are not planned because the bar values are enough. Palette and the no-Material rule are in the Menu card row above. The card is square on every corner, borderless and 10 px inset at the bottom of its content in both placements, and the media card settles by its section (centred while media stays in the centre section); its cover is drawn from `internal/artwork` and its seek row is interactive. The battery card stays as the owner wants it: 180 px, one 34 px row per profile returned by `powerprofilesctl` (three on this host) with a Nerd Font glyph, the current profile on `#333333`, first row flush, opened from the module and morphed out of it; profile selection and the charging colour are unchanged. Every card takes keyboard-exclusive focus while open, so Escape dismisses it; outside click and a second click on the module close it too. The scroll indicator is measured against the settled card and drawn only when the list really overflows, never during the open motion, so a short card never flashes a scrollbar. 10.11 is closed as kept: the owner reviewed the motion variants, rejected them all, and kept the original full-height 16×28 `#333333` block with no motion. |
| Wallpaper picker (live) | middle-click on empty bar background opens one in-bar Tide-style carousel horizontally centred on the clicked output like the media card (the click only selects the output), with the square bar-side edge attached and the shared slide-in motion, 960 px wide (clamped to the output width minus 24 px), square `#121212`, with the picker's own 12 px top band and the shared 10 px bottom band in both placements (a top bar does not mirror it), and no scrim or blur. Five previews are visible on a 187 px pitch: a 204×115 centre and four 159×90 sides at 0.78 scale and 0.65 opacity, each `#202020` with a 1 px `#2a2a2a` edge; filenames sit 4 px under each preview in a 22 px line, centre 11/600 `#d0d0d0`, sides 10/400 `#8a8a8a`, middle-elided. The centre carries a 2 px `#d0d0d0` border with a 1 px `#121212` inner gap; a side click recentres with a 200 ms `EaseOutCubic` snap on the shared frame loop, and a held arrow, wheel or Backspace repeats into one continuous motion that starts from the live offset. A borderless 34 px search row sits 8 px above the carousel: a 14 px magnifier at x≈26, a centred 11/400 `#8a8a8a` placeholder `search wallpapers...`, and a left-aligned query after the glyph once typing starts (the whole open picker auto-focuses, no click). Backspace edits, Escape clears first and closes second, typing filters file names case-insensitively, and paging/apply run on the filtered list. Wheel is 3 cards, PageUp/PageDown 3, ←/→ 1, all wrapping; Enter or a centre click applies and the picker stays open until the apply result. Empty/error states are one static row, `no wallpapers found` (also when the filter matches nothing) or `wallpaper directory missing`. Each open starts on a uniformly random file (`math/rand/v2`, injected in tests). Previews are generated out of process by one optional ImageMagick (`magick`/`convert`) child at a time (`-define jpeg:size=408x230 -thumbnail 204x115^ -extent 204x115`, `-limit memory 128MiB -limit map 256MiB`); the bar decodes only the small JPEG, stores it on disk, and scales the 159×90 sides from the same 204×115 image. A single generation-guarded worker drops superseded requests, only the five visible cards are requested, the in-memory previews are a 12-entry LRU, and the scan cap is 24 MP (a skipped count is logged). The disk cache is warmed once at startup: 5 s after the first frame `internal/wallpaper.Warm` walks the same resolved directories and fills one entry per distinct live bar scale (`theme.WallpaperPreviewWidth/Height * scale`, so the key matches the picker on every output), skips sizes already cached, skips sources over 24 MP and runs one `magick`/`convert` child at a time through a ctx-aware single-child slot shared with the picker at `nice -n 10` with a 120 ms gap after any child that ran (failed ones included), writing the child's JPEG bytes straight to the cache without decoding them in the bar; it pauses while any picker is open, logs one summary (files/new/cached/skipped/failed/time) when the pass ends, logs once and does nothing when the wallpaper directory is missing, stays silent when the preview tool is missing (the picker already logged that once) and owns no timer once warm, so the first open is already populated. Without ImageMagick only sources up to 8 MP decode in-process, so a huge source is never decoded by the bar. Closing destroys the picker menu, surfaces and buffers, clears the LRU and calls `debug.FreeOSMemory()` once; there is no closed picker cost. Apply uses `swaybg` (owner choice) with one child per output for every connector obar knows; the manager is called first, the card closes only on success, and a failure keeps it open with one error row and one log. The last applied path is saved to `$XDG_CACHE_HOME/obar/wallpaper.json` and re-applied after the next start's first frame, and `obar --wall next|prev|random|set <index>` changes it over the same socket and prints `ok <path>` (see "Wallpaper commands and restore"). tiff is decoded through `x/image/tiff`; avif is still skipped (no Go decoder). The old Noctalia `noctalia-wallpaper` layer conflict is moot because the owner removed Noctalia, but swaybg visibility is still unverified live: never claim it without the check |
| Module icons (live) | Default for cpu, memory, disk, bluetooth, wifi, volume and battery, with AI usage icon-first when a report exists and GitHub icon-first whenever the module is shown. All nine use one 13 px icon face; cpu/mem/disk/AI usage/GitHub add a 4 px ink-to-value gap and their 12 px value. Bluetooth, Wi-Fi, battery and volume use their own state arrays (Bluetooth off/on/connected, MDI five-step Wi-Fi, ten-step vertical battery, FA three-step volume) and draw no number. The value gap and the 14 px module gap are measured from icon ink, and each icon's ink is centred on the value band or the bar. Every codepoint was verified in the installed font. A missing glyph makes that module log once and draw its text placeholder instead of a blank; Bluetooth instead hides with no adapter and draws `bt` once text mode is on. Ethernet keeps `eth <ifname>` rather than a Wi-Fi glyph. Phase 14's text toggle covers all ten (cpu, memory, disk, ai, github, bluetooth, wifi, volume, battery) plus nix. |
| Text toggle (live) | icons are the default for cpu, memory, disk, ai, github, bluetooth, wifi, volume and battery, and nix keeps its glyph; middle-click on press only inside those ten module boxes returns that module to its text label, and a second middle-click returns the icon. No other module gains this text toggle, so left-click, right-click, wheel and the bar drag are unchanged and the empty-background middle-click stays the Phase 12 wallpaper trigger; the tray group has its own middle-click normal/drawer mode toggle (see the Tray row), and the AI and GitHub cards still open on left-click. Labels: `cpu 11%`, `mem 5.6gb`, `disk 55%`, `ai 4%` / `ai --` (only the `ai` token takes the active account's long-horizon zone: `#7a8b6e` at >= 75 % and < 92 %, `#d08a8a` at >= 92 %; the value stays `#d0d0d0`), `gh 6` / `gh 0` (dim) / `gh --`, `wifi <ssid>` / `eth <ifname>` / `wifi --`, `vol 85%` / `vol muted` / `vol --`, `bat 79%` / `bat --`, `bt <kind>` and `nix 8d` / `nix ?` in the existing ok/warning/critical colours. Persists as `settings.textModules` in `layout.json` in canonical order (cpu, memory, disk, ai, github, wifi, volume, battery, bluetooth, nix), absent or `[]` = icons; unknown ids are dropped, and `settings.mediaPlayer` and unknown keys are preserved. A package-level settings mutex prevents lost updates, writes are temp+rename off the dispatch with a sequence guard, and every output shares the state. |
| Surface opacity (live) | persisted as `settings.surfaceOpacity` (`"opaque"` default, `"dim"` for 0.85); one package-level `theme.SurfaceOpacity` atomic (255 = 1.0 default, 217 = 0.85), applied from the file at startup, no flag. A double left click on empty bar background only (the drag-armed region) toggles it and writes once: two plain releases within 350 ms and 6 px Manhattan, no timer, evaluated at the second click. Module, workspace, tray, media and clock presses, right-click, middle-click, a press that became a drag, an edge change and Escape cancel the record. Every bar, every open card (`Menu.Invalidate`) and a visible OSD (`Group.Repaint`) repaint on the toggle; cards opened later inherit it from the paint path. Only the bar/ card/ picker/ OSD base fill takes the alpha; text, icons, borders, dividers, hover/selected bands and content panels stay opaque, and the drag ghost, catcher and transparent OSD surround never fade. The owner's compositor uses `xray true`/`xray 1` on all three namespaces `^obar$`, `^obar-menu$` and `^obar-osd$`, so the alpha shows and blurs the wallpaper only, never windows behind it; Noctalia/Omarchy use `xray false`, obar does not. No rule means 0.85 composites straight over whatever is behind as the documented fallback. Wallpaper-only blur (`xray`) is available on niri 26.04 and Hyprland only: stock Sway/labwc/river have no blur, and KWin has blur but no xray. obar cannot emulate xray client-side, so on those compositors the honest fallback is to stay at 1.0 opaque (0.85 would show sharp windows); no wallpaper-snapshot or backdrop hack is implemented. |

Live stack: niri 26.04 with `$NIRI_SOCKET` JSON events; PipeWire 1.6.9 + WirePlumber 0.5.18 (`wpctl`/`pactl`); NetworkManager (no iwd); BlueZ 5.87 with one powered `hci0`; SNI watcher; UPower 1.91.5; `powerprofilesctl` works.

## Layout

Left: workspaces.
Middle: MPRIS media.
Right, in this order: recording (only while recording), tray (Phase 9, live), nix update, cpu, mem, disk, AI usage (live), GitHub notifications (live), bluetooth (live), wifi, vol, bat, clock. The clock is rightmost in both tray modes. While idle the dot is absent, so the tray is leftmost with no gap before nix.

Left-click a workspace cell to focus that workspace through niri's action socket; the active cell, the 1 px lead and the space after the last cell do nothing, and right or middle on a cell is inert (right does not open the layout editor).

Only empty bar background outside every drawn module box is draggable: the workspace cells, the media label, the tray group and each module group (including the 14 px gaps between adjacent modules in a section) do not start a bar drag, while a gap between sections is empty background and still drags. Only there do the other empty-background gestures apply: left-hold drags the bar, a double left click toggles the global surface opacity (1.0 <-> 0.85, persisted as `settings.surfaceOpacity`, no timer: the second plain click within 350 ms and 6 px does it, and a drag, module press, right-click, middle-click or Escape cancels the record), right-click toggles the Phase 13 layout editor (open when closed, close when open on that output), and middle-click opens the Phase 12 wallpaper picker on that output (one carousel; a side click recentres, the centre click or Enter applies, and the picker never arms a bar drag). Middle-click inside the cpu, memory, disk, ai, bluetooth, wifi, volume, battery or nix module boxes toggles that module's icon/text state (Phase 14; icons are the default); middle-click on the media label toggles its compact title-only form, middle-click on the tray group toggles its normal/drawer mode, and middle-click anywhere else does nothing. The Bluetooth module keeps its own hit box in the no-drag set, is hidden while no adapter is present and cannot be toggled then. The AI usage module keeps its own hit box in the no-drag set; left-click opens its card, middle-click toggles `ai 4%` / `ai --`, and nothing else is bound. The media hit box is part of `Bar.DragAllowed` and never starts a drag. Left-click on the media label opens the media card and right-click runs one MPRIS `PlayPause` without a card; neither acts when no player is shown. The clock keeps its own hit box in the no-drag set and opens the calendar on left-click only; middle and right do nothing there. The tray group always sits before nix: normal is the icon row, drawer is the chevron with hover-expanded icons, and middle-click anywhere in the group toggles the two; left and right in a gap or on the chevron act on no item, while a drawn icon keeps `Activate`/dbusmenu. The calendar has no Google/event path and posts no notifications.

Notifications are not modules and never enter the layout editor: one strip per output sits opposite the bar (top-right with the default bottom bar, bottom-right with a top bar), 16 px from the screen edge, right-aligned and newest at the edge. `-margin` is not applied to them. A bar-edge change recreates the strips on the new side; output removal destroys that output's strip. A visible strip repaints on the global opacity toggle; a closed one owns no surface, buffer or timer.

The same card openers and the bar visibility are available from outside the bar through the CLI: `obar --menu <name>` opens one card on the focused output and `obar --bar show|hide|toggle` controls every output. These are one-shot commands over the existing socket, add no keybind of their own, and are described under [Commands](#commands).

When text mode is on, those ten modules draw their existing text label in the same right-chain slot; no other module changes, and the other modules keep their order.

Popups open against the bar's inner edge (above a bottom bar, below a top bar): an edge change destroys the old menus and recreates them from the new `theme.BarPlacement`, so the battery card follows the bar. `-margin` moves the bar itself in from its screen edge (top bar y=margin..margin+28, bottom bar ending at screen height-margin) and every card opens exactly at that same inner edge: the popup takes an explicit margin of `margin + 28` on its anchored edge with exclusive zone -1, so a compositor that adds margins to exclusive zones, or another reserved strip, cannot push it a second time. Cards settle by their module's layout section (media is centred while it stays in the centre section, and the wallpaper picker and layout editor are always centred): left and right cards attach flush to the monitor edge and drop the 1 px border on that outer side, keep their bar-side corners square with no border on that edge, so they merge into the bar rather than floating above it. The tray card is the exception: it settles at the clicked icon's right edge, not the tray's section. With another bar at the top, `-margin` takes that bar's height (it was 30 for Noctalia, now removed); the bar then sits at y=margin..margin+28 and its cards start at y=margin+29.

### Bluetooth module

Phase 10.13, implemented on `phase-10.13-bluetooth` on 2026-11-18. The design
record is `docs/decisions/0013-bluetooth.md`, the live facts
`docs/research/bluetooth.md`. It is a glyph-first slot immediately before `wifi`,
hidden when no adapter exists, with three states verified in the installed Nerd
Font: off `U+F00B2` at `#505050`, on `U+F00AF` at `#d0d0d0`, connected
`U+F00B1` at `#d0d0d0`, 13 px CaskaydiaCove. Phase 14 adds a text form,
`bt <kind>`, toggled by middle-click on its own box; full names and battery stay
card-only.

Left-click opens the shared 460 px card, capped at 372 px, with the shared 10 px
band at the bottom in both placements. The owner asked for a cleaner names-first layout after the first
live card, so it supersedes the original 0013 draft: header `bluetooth` + glyph,
a 28 px refresh button left of a 6 px gap and the 36x20 power switch; flat
one-line 42 px rows with names only, connected first with a tick, battery as a
compact right-aligned `NN%`, and the `U+F1F8` forget icon on known rows only.
There are no section labels, no `connected`/`available` words, no second line
and no address for named devices. Nameless nearby devices collapse behind one
`show N unnamed devices` row; expanding it replaces that row with
`hide unnamed devices` plus the address rows, so an unnamed device stays
pairable. A pending operation is the row's trailing text and disables only that
row; the card stays open through actions. Empty, off and error states are one
static row.

The refresh button starts and stops discovery without closing the card and spins
only while BlueZ reports `Discovering`, with no fake minimum: a smooth 270° arc
(7.5 px radius, 1.8 px stroke, anti-aliased, one turn per 850 ms) drawn per frame
while the card is open and discovering, and the static glyph otherwise. No frame
loop or timer exists while the card is closed. The header switch keeps the card
open (`Header.SwitchKeepOpen`), and the Wi-Fi card now uses the same
`SwitchKeepOpen` and refresh button.

BlueZ is read over the existing `godbus`: one system-bus connection, one
`GetManagedObjects` at startup, `InterfacesAdded`/`InterfacesRemoved`,
path-namespaced `PropertiesChanged` under `/org/bluez`, `NameOwnerChanged` and
coalesced updates. Actions carry context deadlines (30 s pair/connect, 10 s
disconnect/remove, 5 s property writes) and one operation per device; obar owns
and only stops a scan it started. A paired device is `Paired || Bonded`; a named
device is one whose resolved BlueZ name is not its address. The card's
`org.bluez.Agent1` at `/org/obar/BluetoothAgent` (capability KeyboardDisplay) is
registered on open, unregistered on close, takes one pending request and
rejects it on `Cancel`, `Release` or close, and never calls
`RequestDefaultAgent`, because another session agent may already own that role (Noctalia used to be the default agent here, and obar never takes it over unasked).
Closing the card stops obar's scan and calls `CancelPairing`. If BlueZ is absent
the module hides, logs once and returns when `NameOwnerChanged` fires. No OBEX,
tethering, codec or profile UI, rename, auto-connect pass, discoverable switch or
persisted state is part of v1.

### AI usage bar

Phase 11, implemented on 2026-11-28 on `phase-11-ai-usage`; the final card
screenshot is `docs/reference/phase11-ai-usage.png`. The shipped design
supersedes the earlier two-tab, providers-page and `settings.aiProvider` plan
and is recorded in
`docs/decisions/0003-ai-usage-bar.md`. `internal/aiusage` shells out to the
external `ai-usagebar` CLI (`usage --json` only) with no HTTP, OAuth, token
reading or new dependency, decodes schema v1 and drops the fields the bar does
not draw.

The bar draws the Omarchy `md-robot_excited` glyph `U+F16A3` and the
auto-active account's shortest-window percent (`4%` even when monthly is 65 %) after `disk` and before bluetooth.
Auto-active is the ready account with the highest shortest-window percent, ties staying in
report order; there is no manual selection, no providers page, no
`settings.aiProvider` and no `-ai-provider`. The value is always `#d0d0d0`; only
the glyph takes the account's long-horizon zone (its highest-percent metric with
no positive `window_secs`), warning `#7a8b6e` at >= 75 % and critical `#d08a8a`
at >= 92 %, none when the account has no such metric. The number never takes the
zone tone, so the colour cannot be read as the 5 h value; text mode tints only
the `ai` token. The text fallback is `ai 4%`, and
`ai --` before the first read or without the CLI. Left-click only, and the
module's own hit box is in the no-drag set.

Left-click opens one read-only card: 460 px wide, capped at 640 px, one `#121212`
surface, no header or title, the shared 10 px band at the bottom in both
placements (a top bar does not mirror it), and one square
`#202020` box with a 1 px `#2a2a2a` border per ready account (12 px inset, 12 px
apart, 14 px above the footer). A box is 16 px top padding, a 28 px account line,
a 12 px gap, 34 px per metric and 14 px bottom padding, plus 20 px per model-pool
heading, so 70 + 34n + 20h px tall (104 px for one metric, 138 px for two,
172 px for three), with text at 26-434 px. The auto-active account carries a single 6 px `#7a8b6e` dot.
When an account reuses two or more model-pool labels across its windows
(Antigravity's `Gemini` and `Claude & GPT OSS`, each on the 5 h and weekly
metrics), each pool gets one quiet 20 px heading at the box's text edge in
11/400 `#8a8a8a`, in first-appearance order, and its rows keep the normal
window labels; a single-pool or generic account grows no heading, so Codex
(whose labels are one per window) and OpenCode Go are unchanged.
Each account shows its name at 13/600 plus a plan subtitle at 11/400 `#8a8a8a`
only when it adds information (normalised case/punctuation/spacing equality or
containment, no provider-specific branch); each metric is a 34 px row: a 16 px
text line with a 12/400 `#a0a0a0` label at the left, a secondary 11/400
`#8a8a8a` countdown text, no icon or marker, an 8 px gap and the
13/600 percent at the right (normal `#d0d0d0`, warning `#7a8b6e` at >= 75 % and
< 92 %, critical `#d08a8a` at >= 92 %); then an 8 px gap, a 6 px meter with 3 px
ends and 4 px below the meter. Beyond a day the countdown reads `Mon 15:04`, a
passed reset reads local `15:04`, and an absent reset draws no countdown or gap. Every row zones
by its own percent, including the Monthly/long-window row (no positive
`window_secs`), so the detail matches the bar glyph. The meter fill is `#d0d0d0`
normal, `#7a8b6e` at >= 75 % and < 92 %, and `#a85a5a` at >= 92 %; the card's
critical text is `#d08a8a`, and the bar glyph uses the same readable `#d08a8a`
(6.86:1 on `#121212`) while its warning tone stays `#7a8b6e` and its value stays
`#d0d0d0`. The footer is
`updated … · stale` at 12/400 `#a0a0a0`, middle-ellipsised (stale only when
true), with a 14 px `U+F0450` refresh
glyph in a 28 px hit box that becomes the shared 270° arc while a read is in
flight; the empty states are
`no accounts ready` and `ai-usagebar unavailable`. No 10 px text and no
`#505050` is used in the card.

Refresh runs at startup, on card open when the last success is older than 60 s,
on the existing 150th 2 s tick (5 min), on logind resume and on the footer button,
with one read in flight; the footer bypasses the open floor but not the in-flight
guard. The card follows the existing 2 s tick for reset countdowns while open.
The CLI's cache TTL is 60 s and its vendor poll floor 300 s, so faster polling is
not used, and the module adds no timer or watch. No graph is drawn: schema v1
carries metrics only (no token counts, daily series or model breakdown).

### GitHub notifications

Phase 11.5, implemented on `feature/github-notifications` on 2026-12-05, merged
as PR #74 (merge `2741211`) and released in 0.6.0; the design record is
`docs/decisions/0016-github-notifications.md`, the live facts
`docs/research/github-notifications.md`. The module does read-only reads plus
one explicit mark-all-read write and sits in the right chain after AI usage and
before bluetooth: the 13 px Font Awesome GitHub mark `U+F09B`, verified in
CaskaydiaCove 3.5.0, plus the unread notification count, both dim `#505050` at
zero and `gh --` before the first read. It is hidden when `gh` is missing or
unauthenticated, logs that once, and `-github` turns it off. Its own hit box is
in the no-drag set; left-click opens the card, middle-click toggles the tenth
text label (`gh 6` / `gh 0` dim / `gh --`), and right/middle/wheel do nothing
else.

The card is 460 px wide, capped at 372 px, square, `#121212`, with the shared
10 px band at the bar-side edge and the usual screen-facing border. There is no
title: a pinned 38 px header row has compact chips flush to the card's left edge
(label + 14 px each side at 13 px, active fill `#333333` from the card's top
border to the divider, inactive on `#121212`; active 13/600 `#d0d0d0`, inactive
13/400 `#8a8a8a`; no gap between chips) and the 28 px refresh button (shared
270° arc only while a read runs) plus the global clear-all tick on the same row
at the right, 6 px apart and 14 px from the right edge. There is no full-width
fill and no separate action row.

Notifications is one row per event, 60 px tall with 14 px padding: an unread
6 px `#d0d0d0` dot, a 10/400 `#8a8a8a` repo line with the relative time at the
right, a one-line ellipsised 13/600 `#d0d0d0` title (12/400 `#a0a0a0` once
read) and an 11/400 `#8a8a8a` reason. Rows draw no hover band and a click opens the
strict page. The clear-all tick is on both tabs: it marks all notifications read, empties
Notifications, clears Activity, resets the follower/star baseline to the
current state, zeroes the bar and leaves both tabs empty until genuinely new
events arrive. Activity shows one list: up to three recent GraphQL followers first (no time),
then the newest six GraphQL stars across all owned non-fork repos by
`starredAt` desc (with time); each 60 px row has a 28 px `#202020` circular
initial, a 12 px person-plus/star glyph before the action, `@login` 13/600 and
the action text 11/400. Star rows and new-star toasts open the actor profile;
notification rows keep the repo/subject URL. The follower
total is the quiet `NNN followers` footer, not a row. GraphQL follower order
matches the web recent list; REST exposes no follow timestamp, so follower
rows have no time but are in that recent order. Empty states are
`no notifications` and `no recent activity`.

`internal/github` shells out to `gh api -i --method GET` and read-only GraphQL
through `exec.CommandContext` (unread notifications, followers through the
GraphQL viewer connection up to five 100-item pages, stars through one nested
GraphQL query over all owned non-fork repos) and to one
`gh api -i --method PUT notifications` only from the tick button; it never
makes HTTP requests, reads `hosts.yml`, or passes/logs a token. It parses the
status line, headers and body, follows `Link` pagination, sends
`If-None-Match`/`If-Modified-Since` and treats 304 as unchanged (a 304 does not
start the 60 s manual floor). The notifications timeout is 30 s and the
followers/stars timeouts are 15 s; all commands are serialized in the client.
Failures are classified as unavailable, auth/401, 403/scope, rate limit,
timeout or decode, with no body or stderr in the error. A 403/429 with
`X-RateLimit-Remaining: 0`/`X-RateLimit-Reset` stores `rateLimitedUntil` and
skips reads until that reset; the existing 2 s tick resumes them. Notifications
poll on startup and every 60th shared 2 s tick (120 s), plus one card-open read
with a 60 s floor and one manual refresh with a 60 s floor; followers and stars
read on Activity and every 900th tick (30 min). The first profile read is a
silent baseline; later unseen followers/stars post one in-shell `GitHub` toast
each (title `New follower`/`New star`, body `@login`/`@login starred repo`,
default action opens the profile/repo, deduped, burst capped, no timer, no
toast while `-github=false`). There is no desktop notification and no
per-thread mark-read, PATCH or DELETE call.

### Wallpaper picker

Phase 12, implemented on `phase-12-wallpaper-picker` on 2026-11-28 and merged as
PR #53; the startup warm followed as #55. It came after the layout editor (13)
and before the OSD (10.12). The design record is
`docs/decisions/0004-wallpaper-picker.md`; the card page is
`internal/menu/wallpaper.go` and the wiring is `cmd/obar/wallpaper.go`.

Middle-click on empty bar background opens one Tide-style carousel in an in-bar
card horizontally centred on the clicked output like the media card, closing
every other card first; the click only selects the output. `obar --wall`
is the same picker requested from outside: it talks to the
running bar over `$XDG_RUNTIME_DIR/obar-<WAYLAND_DISPLAY>.sock`, opens on niri's
focused output (then the last pointer-entered bar, then the first connector),
prints `ok <display>` and exits 0; a missing or refused socket prints
`obar: wallpaper: not running` / `connection refused` and exits 1. The bar owns
the socket only while it runs, and a second bar on the same display logs once
and runs without IPC. The flag also takes `next`, `prev`, `random` and
`set <index>`: those change the wallpaper without opening the card, print
`ok <path>`, and are described under "Wallpaper commands and restore". The card is 960 px
wide (clamped to the output width minus 24 px), square `#121212`, keeps the
square bar-side edge attached and slides out from the bar like every card, with
its own 12 px top band and the shared 10 px bottom band in both placements (a
top bar does not mirror it), no scrim, blur or
scrollbar. A borderless 34 px search row sits 8 px above the
carousel: a 14 px magnifier at x≈26, a centred 11/400 `#8a8a8a` placeholder
`search wallpapers...`, and a left-aligned query after the glyph once typing
starts. The whole open picker auto-focuses, so typing goes straight into the
query with no click; Backspace edits, Escape clears the query first and closes on
a second press, and paging/apply run on the filtered list. The three geometry
constants are `WallpaperSearchHeight`, `WallpaperSearchGap` and
`WallpaperSearchIconInset`, with the row position in
`wallpaperSearchTopLocked`/`wallpaperCarouselTopLocked`, so a later reference
measurement is a one-place change. Five previews are visible on a 187 px pitch:
a 204×115 centre and four 159×90 sides at 0.78 scale and 0.65 opacity, each
`#202020` with a 1 px `#2a2a2a` edge. The filename sits 4 px under each preview
in a 22 px line, centre 11/600 `#d0d0d0` and sides 10/400 `#8a8a8a`,
middle-elided. The centre carries a 2 px `#d0d0d0` border with a 1 px `#121212`
inner gap, so it reads on a bright wallpaper. A side click recentres with a
200 ms `EaseOutCubic` snap on the shared compositor-frame loop; a held key
repeats into the same motion, which starts from the live offset instead of a
fixed pitch. Enter or a centre click applies and the picker stays open until the
apply result. Wheel is 3 cards, PageUp/PageDown 3 and ←/→ 1, all wrapping.
Escape clears the search first and closes on a second press;
an outside click or a second middle-click on empty background also closes. Empty
and error states are one static row, `no wallpapers found` (also when the filter
matches nothing) or `wallpaper directory missing`.

Each open starts on a uniformly random file from the current list, with the
random source injected for tests. Previews are rendered by one optional
ImageMagick child at a time (`magick`, then `convert`): `-define
jpeg:size=408x230` before the source, `-thumbnail 204x115^ -extent 204x115`, and
`-limit memory 128MiB -limit map 256MiB`. The bar decodes only the 204×115 JPEG
and scales the 159×90 side image from it, so a source is never decoded in the
bar. Each result is cached on disk; later opens read the cache with no child.
One generation-guarded worker drops superseded requests, only the five visible
cards are requested, and the in-memory previews are a 12-entry LRU. The scan
rejects sources over 24 MP and logs the skipped count. Without `magick` or
`convert`, only sources up to 8 MP are decoded in-process; larger files are
skipped rather than decoded by the bar. Closing destroys the picker menu,
surfaces and buffers, clears its state and LRU, drains queued results and calls
`debug.FreeOSMemory()` once, so a closed picker costs no surfaces and returns
to baseline. The scan is incremental and cancellable over
`$XDG_PICTURES_DIR/Wallpapers`, not a hardcoded home path: `XDG_PICTURES_DIR`
comes from the environment variable, then `xdg-user-dir PICTURES` when that
binary exists, then the `user-dirs.dirs` assignment, then `~/Pictures`. Only when
the primary directory is missing or holds no accepted file does it fall back to
`$XDG_DATA_HOME/wallpapers` (default `~/.local/share/wallpapers`),
`~/.local/share/wallpapers`, `/usr/share/wallpapers`, `/usr/share/backgrounds`
and the `$XDG_DATA_DIRS` entries ending in `/backgrounds` or `/wallpapers`;
only existing directories are kept, deduplicated by real path, and not recursed.
A repeatable `-wallpaper-dir <path>` replaces the whole list, and no second config
file is added. On the owner's machine the resolved directory is
`/home/vyrx/Pictures/Wallpapers`. Accepted files are jpg, jpeg, png, webp, gif,
avif, tiff and bmp; tiff decodes through `x/image/tiff`, avif is still skipped
because Go has no decoder, and the scan skips symlinks and non-regular files and
rejects images over 24 MP. Previews are cached as q80 JPEGs at
`$XDG_CACHE_HOME/obar/wallpapers/` keyed by path+mtime+size+WxH. EXIF orientation
is applied by ImageMagick's `-auto-orient` when the external tool is present. If
no directory in the final list exists, the card shows one error row and logs once
while the bar keeps running.

Apply uses `swaybg`, the owner's explicit choice over Noctalia or `swww`. swaybg
has no IPC, so obar keeps one child per output and kills/restarts
`swaybg -o <connector> -i <path> -m fill` on every output obar knows when a
wallpaper is chosen. The manager is
called first: the card closes only when the child starts, while a failure keeps
it open with one error row and one log. Noctalia's `noctalia-wallpaper` layer
used to draw on both outputs, but the owner removed Noctalia on 2026-11-30. The
picker still must verify swaybg visibility live before claiming it works; it
must not start Noctalia again.

#### Wallpaper commands and restore

`obar --wall [open|next|prev|random|set <index>]` shares the one existing IPC
socket and verb namespace; there is no second server. `open` is the default and
keeps the old bare `wallpaper` line and `ok <display>` reply. A change request is
`wallpaper <verb>` (plus the index for `set`); the bar lists the same sorted,
inspected candidates the picker draws (`wallpaper.List` reuses the scan), applies
one path to every connector, replies `ok <path>`, and on any failure replies
`error <text>` without moving the state. One change is in flight at a time; a
second gets `error busy`. The scan and swaybg restart run in a short-lived
goroutine off the dispatch path and the client waits up to 30 s, so a slow
directory never freezes the bar. The protocol still accepts a bare `wallpaper`
line so an older client keeps working.

`next` and `prev` find the current path in the fresh sorted list and wrap; a
missing or unknown current starts at the first for `next` and the last for
`prev`. `random` draws with `math/rand/v2` and never repeats the current path
while more than one exists. `set <index>` is the explicit form. The last
successfully applied path is stored in
`$XDG_CACHE_HOME/obar/wallpaper.json` (temp+rename, missing or corrupt = empty;
not a `layout.json` key and not a second config file). The picker's apply saves
the same file through `saveWallpaperState`.

After the bar's first frame it reads that state and, when the path still exists
as a regular direct child of a resolved wallpaper directory, re-applies it to
every connector. This is required because `Manager.Close` kills obar's swaybg
children on shutdown, so a restart would otherwise leave the desktop bare.
A gone file, a path outside the roots or a missing swaybg logs once and the bar
continues with no card, popup or timer. One state path is shared by every
output; it is the last applied wallpaper, not a per-output memory. No start-up,
idle or per-command timer or permanent goroutine is added.

### Module layout editor

Phase 13 is merged as PR #50 in 0.4.0 (2026-11-28), with the panel inset fix as
PR #52. It ran before the Phase 12 wallpaper picker, 10.12 OSD and the GitHub
module, so it includes a GitHub slot in the panel
and the default right chain and the module lands already placeable. The
2026-11-30 research changes its placement only: the panel always opens centred
and the click only selects the output. It is designed in
`docs/decisions/0002-module-layout-editor.md`.

Right-click on empty bar background toggles one editor per output: it opens
when that output's editor is closed and closes it when it is already open,
always centred on the output (the click only selects the output). Opening
closes every other card; the close path cancels a held drag, and a right-click
inside the card keeps its existing close behaviour. Module boxes, the left-hold
bar drag and the middle-click wallpaper trigger are untouched. The panel is a custom card page
like the calendar (`internal/menu/layout.go`): 460 px wide, a 12 px column inset,
three equal 140 px columns with 8 px gaps and 28 px rows, with the same
vertical bands as every card: 12 px above the labels and the shared 10 px band
below the last row in both placements (a top bar does not mirror it). A quiet 20 px column-label band carries 11/400 `#8a8a8a`
`left`/`center`/`right`, centred over
each column; a 6 px breath follows, then a 1 px `#2a2a2a` horizontal divider,
and nothing else between the lanes: horizontal-only sectioning, with the lanes
kept apart by their 8 px gaps. There is no title,
action row, `reset`, `done` or footer: labels and rows only. A row is a 22 px
checkbox hit box with a 12 px `#d0d0d0` mark on a `#505050` border at the lane's
left, a 12/600 label and a 16 px grip at the right. Disabled rows dim to
`#5e5e5e` but keep their place and stay draggable.

A checkbox toggles enabled on release in the same box (the press records, the
release verifies); a plain label click does nothing. A label or grip starts a
drag after a 200 ms hold or 4 px of movement. While dragging, the target lane
fills `#333333` across its full third of the panel edge-to-edge and the full
list height from the divider to the bottom band, a 2 px `#d0d0d0` insertion
marker shows the nearest slot, row
hover is suppressed and the content autoscrolls one row per compositor frame
when the pointer is in the top or bottom band, with no idle timer. Release drops
and renumbers; a same-slot drop, Escape, a release outside the lanes or a lost
pointer grab cancels with no write. An empty lane shows a dim `drop here` row.
Escape, outside click and right-click close, and Escape while dragging cancels
the drag but keeps the panel open.

Every settled toggle or drop applies the new order to every bar (`SetLayout` plus
`Invalidate`), refreshes the open rows and writes once through the existing
layout sequencer; opening, closing, cancelling and motion never write. All 15
ids are draggable across all three columns, including workspaces, media, clock
and tray; the workspaces renderer now draws its cell row in the centre and right
sections too. GitHub is draggable and placeable like every other module; before
its module landed it was a schema-only row, and the bar now draws it.

Section drag targets follow the module boxes: the 14 px gaps between adjacent
modules in any section stay inside the group's hit boxes and do not start a bar
drag, exactly like the right chain. Only empty background outside a drawn module
group (a gap between sections or an open stretch of bar) still drags.

The editor is a deliberate exception to the "no config system" rule: it reads
and writes `${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json` (module id,
enabled, section, order) once at startup and on each settled change, with the
in-memory default matching the current Waybar arrangement. Hidden modules keep
their slot. The live bar is untouched: module clicks stay press actions and the
left-hold top/bottom bar drag stays on the bar background, never in the panel.
It preserves the Phase 10.4 `settings.mediaPlayer`, Phase 14
`settings.textModules`, `settings.barPosition`, `settings.trayMode`,
`settings.surfaceOpacity` and `settings.mediaCompact` fields when it rewrites
the file. The AI usage module has
no settings key: it is read-only and auto-selects its account, so the editor only
needs to include the module in its row list. A left press on empty background
while the panel is open is consumed by the dismissal and never arms the bar drag.
There is no reset button: deleting the top-level `modules` array from
`layout.json` (or deleting the file) and restarting restores the shipped
defaults, while `settings.mediaPlayer`, `settings.textModules` and unknown keys
survive a rewrite.

### Text toggle

Phase 14, implemented on `phase-14-text-toggle` on 2026-11-27; AI became the
ninth module on 2026-11-28 and GitHub became the tenth with PR #74 (merged 2026-12-05, released in 0.6.0). Icons are the default for cpu, memory, disk, ai,
bluetooth, wifi, volume and battery, and nix keeps its `❄` glyph
(`internal/modules`; `docs/decisions/0005-icon-text-toggle.md` records the
superseded text default and the implementation notes). Middle-click on press
only inside those ten module boxes returns that module to its text label; a
second middle-click returns it to the icon. No other module gains this text
toggle: workspaces, recording and clock keep their current behaviour, the
tray group has its own middle-click normal/drawer mode toggle, the
AI card still opens on left-click, and the empty-background middle-click stays
the Phase 12 wallpaper trigger. Bluetooth left-click still opens its card, nix
left and right stay actionless, and cpu, memory, disk, ai, bluetooth and nix
gained the boxes they did not have.

Labels: `cpu 11%`, `mem 5.6gb`, `disk 55%`, `ai 4%` / `ai --` (the `ai` token
takes the active account's long-horizon zone: warning `#7a8b6e` at >= 75 % and
< 92 %, critical `#d08a8a` at >= 92 %; the value stays `#d0d0d0`), `gh 6` /
`gh 0` (dim) / `gh --`,
`wifi <ssid>` / `eth <ifname>` /
`wifi --`, `vol 85%` / `vol muted` / `vol --`, `bat 79%` / `bat --`,
`bt <kind>` (`bt buds`, `bt phones`, `bt speaker`, `bt pad`, `bt kb`,
`bt mouse`, `bt phone`, `bt pc`, plain `bt` when off, none or unknown, `bt N` for multiple
connected) and `nix 8d` / `nix ?` with the existing ok/warning/critical colours.
Bluetooth full names and battery stay card-only. Icon mode and the missing-glyph
fallback are unchanged.

The glyphs are already live from the CaskaydiaCove Nerd Font icon face at 13 px:
cpu `U+F061A` (chip), memory `U+F035B`, disk `U+F01BC`; wifi uses the five-step
`U+F092F`/`U+F091F`/`U+F0922`/`U+F0925`/`U+F0928` plus restricted `U+F0929` and
off `U+F092E`; volume uses `U+F026`/`U+F027`/`U+F028` plus mute `U+F075F`;
battery uses the ten-step `U+F007A`-`U+F0082`/`U+F0079` and charging array. The
value follows 4 px after the icon ink at 12 px, the module gap is 14 px from
ink, and each module falls back to its text placeholder if a glyph is missing.
The text state is stored as `settings.textModules` in the same `layout.json` in
canonical order (cpu, memory, disk, ai, github, wifi, volume, battery, bluetooth, nix),
default absent or `[]` = icons; unknown ids are dropped, and `settings.mediaPlayer`
and unknown keys are preserved. A package-level settings mutex prevents lost updates,
writes are temp+rename off the dispatch with a sequence guard, and every output
shares the state. No second config file and no new font, rasteriser or image
asset. The ten hit boxes are separate per-module boxes, and left-click,
right-click, wheel and the bar drag do not change. Live: the original nine
toggled and restored, the Bluetooth card still opened and closed, `layout.json`
kept `mediaPlayer` and wrote the nine canonical ids; the GitHub tenth is merged
and test-covered, with no separate live-toggle claim; screenshot
`docs/reference/phase14-text-all.png`.

The media label is a separate middle-click form, not part of the ten:
middle-click on the centred label swaps `artist • title` for the compact form
(the 13 px `U+F025` headphones glyph, a 4 px ink gap and the title only capped
at 32 runes before the width ellipsis; the full label keeps its 55-rune cap).
The mode is stored as `settings.mediaCompact` in `layout.json`, applied at
startup, and written once per settled middle press; it lives in `bar.Bar` as one
atomic shared by every output and adds no timer or goroutine. One middle press
repaints each output once. Both
forms keep the playing tone and the paused 0.4 alpha, a track with no title or a
missing glyph keeps the full text label, and left-click, right-click, the wheel
and the media card are unchanged. It was implemented on `feature/media-compact`
(2026-11-30) as an independent small PR, not a phase; the glyph moved from the
`U+F001` music note to the Font Awesome headphones `U+F025` and the compact title
gained its 32-rune cap in 0.5.1 (`feature/media-glyph`). Unit tests cover the
title/fallback/cap, the icon ink and gap, the ellipsis budget, the paused tint,
the bar box and the no-drag gate, and the persisted toggle. It has not been
checked live because the owner's bar was in use, so do not claim a live result.

### OSD

Phase 10.12, implemented on `phase-10.12-osd` on 2026-11-29 and merged as PR
#57 on 2026-11-30. The design record is `docs/decisions/0007-osd.md`. The OSD is a
transient overlay, not a menu: brightness and volume only, one 240x48 opaque
black capsule (`#000000`) with a 184x4 `#333333` track inset 28 px and a
`#d0d0d0` fill, no text, icon, border, divider, thumb, shadow or animation. The
capsule takes the global surface opacity; the double-click control covers the OSD
too. It carries a minimal 6 px radius (12 px at 2x) so it
reads deliberate next to the square bar. A muted volume draws the same fill at
0.4 alpha. It is horizontally centred at `(W-240)/2` with a 16 px edge floor and
always sits at the bottom of the output; a bottom bar leaves 16 px above its
inner edge, and a top bar does not move the capsule to the top, so it keeps only
the 16 px screen floor there (`-margin` is not reserved on the bottom edge). It
appears on the single focused output (niri `FocusedOutput`, then the last
pointer-entered output, then the sole output); with several outputs and no answer
it draws nothing.

`internal/brightness` scans `/sys/class/backlight`, keeps the device with the
largest positive `max_brightness`, prefers `actual_brightness` over
`brightness`, seeds and drains the first value, then blocks in `poll(2)` with
`POLLPRI` and emits changed rounded percentages. Volume rides the existing
`internal/audio` `Updates()` and `Snapshot()`: the first valid snapshot,
`ok=false` and unchanged percent/mute are suppressed. The snapshot is already the
fetched value when `Updates` fires, so the first real change of a burst is
applied and painted at once; only the follow-up coalesces, over 16 ms (one
frame). The capsule's overlay layer has exclusive zone -1, an empty input region,
no keyboard focus and no pointer registration; the bottom margin is measured from
the screen edge, and `-1` stops the bar's own reserved strip from pushing the
capsule a second time (zone 0 measured a 44 px gap instead of 16). A change
while visible redraws the same capsule in place: the new level or mute is
stored, the dirty surface repaints and commits on one of two alternating
buffers, and the shared 1300 ms `time.AfterFunc` is restarted, so no hide,
recreate, flicker or second surface is involved. The two buffers are 46,080 B each (240x48x4). It posts to
the main select, which hides every capsule and frees both buffers; the
`HideIfCurrent` sequence guard drops a timer that raced a newer value, so a late
auto-hide cannot remove the capsule that just replaced it. A hidden OSD keeps no
buffer, commit or frame callback, and there is no startup OSD and no idle timer.
The 2026-11-30 live check measured a 34 ms trigger-to-show in the main loop
(18 ms after `wpctl` returned) for the first change and 38 ms (19 ms after
`wpctl`) for an in-place change; a timestamped `grim` loop saw the first new
frame at 49 ms (first show) and 46 ms (in-place), under one 16-24 ms capture
period. A missing backlight logs once and disables
brightness feedback without touching the bar or volume; a failed surface logs
once and skips that show. No new dependency, config key or flag is added.

Tests: `internal/brightness/brightness_test.go` covers largest-device selection,
the `brightness` fallback, unreadable and missing roots, rounding/clamping, the
baseline read and a later change; `internal/osd/osd_test.go` pins the 240x48
capsule, 184x4 track, 28 px inset, 6 px radius, 16 ms coalesce and the first
real change returning immediately, plus fill width, placement and margins,
narrow-output clamping, the capsule/track/fill and muted draw, first/same-value
suppression, repeated visible changes updating one surface and resetting the
timer (percent and mute), hide and destroy, focus moves, output removal and
placement recreation; `cmd/obar/osd_test.go` covers the focused/pointer/sole
output selection.

## Safety and environment

- One niri session only. Never start a nested compositor, a second niri, a headless backend or a second Wayland session for testing. Use the live `$NIRI_SOCKET` and `WAYLAND_DISPLAY` read-only unless the phase says otherwise.
- Do not run `niri msg action` or change outputs in a way that moves windows or workspaces without asking the owner.
- Do not toggle or disconnect Wi-Fi while the agent session depends on the connection. Do not change volume or mute during unrelated tests.
- No TUI or external launcher from any module.
- Never run `~/Scripts/screenrecord` in an indicator test, and do not repeat the fake-process recording click test that produced a false notification.
- Noctalia is removed and must not be started again. Waybar must not be running while testing.
- Do not assume a swaybg wallpaper is visible just because Noctalia is gone; the picker still verifies it live. swaybg is optional and its absence must leave the bar running with one error row.
- Compositor blur for the opacity feature is owner-side only: niri `layer-rule { match namespace="^obar$" background-effect { blur true; xray true } }` (and the same for `^obar-menu$`/`^obar-osd$`), or Hyprland `layerrule = blur, ^obar$` + `layerrule = xray 1, ^obar$` + `layerrule = ignorealpha, 0.1, ^obar$` (and the same for the other two). All three namespaces use xray true so only the blurred wallpaper shows through, never windows; Noctalia/Omarchy use xray false, obar does not. Never apply a rule to `obar-menu-catcher` or `obar-drag-preview`, and never read, write or validate the owner's compositor config from obar. Without a rule, 0.85 is the documented no-blur fallback that shows what is behind. Wallpaper-only blur (xray) is niri 26.04/Hyprland only; stock Sway/labwc/river have no blur and KWin has blur but no xray, so they keep 1.0 opaque as the honest fallback (0.85 would show sharp windows). obar cannot emulate xray client-side and has no wallpaper-snapshot/backdrop hack; none is scheduled unless the owner asks.

## Conventions

- Names say what a thing is: `batteryPercentage`, not `val`. No abbreviations a newcomer would have to guess.
- One file per bar module. Pull shared code out only when a second module needs it.
- Comments only for the why of something non-obvious. No section banners, no comments restating the code.
- Event-driven by default: D-Bus signals, compositor events, inotify. Use a timer only where no signal exists (cpu, mem, disk), and never faster than the interval in the owner's Waybar config. An idle bar must not redraw or wake up.
- No module launches a TUI or external menu; module clicks open in-bar menus (Phase 10).
- Shelling out is fine for one-shot actions (`powerprofilesctl set ...`). Never in a polling loop.
- A failing module shows a placeholder and logs once. It never takes the bar down.
- New dependency: add a line to the decision log in `PROGRESS.md` saying why.
- Scope: only what the brief asks. No extra modules, settings systems, plugin APIs or config formats. The one config exception is the module layout file in `docs/decisions/0002-module-layout-editor.md`, which also stores `settings.mediaPlayer` for the media card, `settings.textModules` for the Phase 14 text toggle, `settings.barPosition` for the persisted bar edge, `settings.trayMode` for the persisted tray mode, `settings.surfaceOpacity` for the persisted base alpha and `settings.mediaCompact` for the persisted media label form; no second config file is added, and the AI usage module adds no key.
- Commits: one per finished phase, plain imperative message. No generated-by trailers. Code changes use the branch workflow below; docs-only Markdown changes may be committed directly to `main`.

## Licensing

The owner's policy: obar's own code is MIT and every adapted project keeps its own
notice beside it, never folded into obar's licence file.

- The repo-root `LICENSE` is obar's own: MIT, `Copyright (c) 2026 vyrx-dev`.
- Third-party code adapted into obar lives under `LICENSES/<project>-<license>.txt`,
  one file per project, holding the upstream copyright and permission text
  verbatim. `NOTICE` indexes those files and names what was adapted. Never copy an
  upstream notice into `LICENSE`, and never drop a copyright line when rewriting
  adapted code.
- Current state: wlbar (MIT, `(c) 2026 Daniel Vigh`) is adapted in `internal/wl` and
  `internal/render`. Its text still sits at `internal/wl/LICENSE.wlbar`, with that
  path named in `NOTICE` and the adapted file headers. Phase 15 moves it to
  `LICENSES/wlbar-MIT.txt` and updates the comment paths and `NOTICE`; do not move
  it mid-phase.
- Noctalia (MIT, `(c) 2026 noctalia-dev`) is not adapted today; the
  `obar --screenshot` port was reverted. If any future port adapts Noctalia
  code, add `LICENSES/noctalia-MIT.txt` and a `NOTICE`/README credit that keeps
  the copyright and says the code was adapted; the same rule applies to any
  later port.
- Phase 15 does the full audit: every adapted repo, the generated layer-shell
  protocol notice, and the third-party Go module licences in `go.mod`, plus a
  CREDITS/README licensing section.

## Branches and commits

- Code changes always use a branch and a pull request. Phase work uses `phase-N-short-name` (for example `phase-1-skeleton-workspaces`); `feature/`, `fix/` and `docs/` are fine for non-phase work. Branch, commit with a plain imperative message, push with `-u`, then `gh pr create --base main --head <branch>`. The one exception is a release: a release or version-bump change is committed directly to `main` and pushed, then tagged and published with `gh release create`; never open a PR for a release. The owner set this on 2026-11-28; earlier releases used PRs (the 0.3.0 bump was PR #49) and do not define the rule.
- Pull request titles describe the change, never the phase number: `Polish the battery popup`, not `Phase 10.3 battery popup`. Phase numbers stay in `TODO.md`, `PIPELINE.md` and branch names. The tag/release title is the version (`0.2.0`) with no phase number.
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
- Run on the top edge: `nix develop --command ./obar -position top` (add `-margin N` for another reserved strip; 30 was Noctalia's height, now removed)
- Show Passive tray items: `nix develop --command ./obar -tray-show-passive`
- Hide the GitHub module: `nix develop --command ./obar -github=false`
- Ask the running bar to open the wallpaper picker: `nix develop --command ./obar --wall` (opens on the focused output and exits, or prints `obar: wallpaper: not running` and exits 1)
- Change the wallpaper from outside: `nix develop --command ./obar --wall next` / `prev` / `random` / `set 3` (applies to every output, prints `ok <path>`, and needs the bar running)
- Control notifications from outside: `./obar --notify` (list), `./obar --notify dismiss-all`, `./obar --notify restore`, `./obar --notify history`, `./obar --notify dnd [toggle|on|off]` (bare `dnd` prints `on`/`off`); same display socket as `--wall`, no keybinds set. Suggested binds: `Mod+N` → `obar --notify history`, `Mod+Shift+N` → `obar --notify dismiss-all`, `Mod+Ctrl+N` → `obar --notify dnd`
- Open a card from outside: `nix develop --command ./obar --menu <name>` (opens on the focused output, closes any other card, prints `ok <name>`; names are `wifi`, `bluetooth`, `volume`/`audio`, `media`, `calendar`/`clock`, `ai`, `github`, `notifications`/`history`, `battery`/`power`, `layout` and `wallpaper`; bare `--menu`, `--menu list` and `--menu help` print the sorted list)
- Show or hide the bar: `nix develop --command ./obar --bar show|hide|toggle` (bare `--bar` toggles; applies to every output, prints `ok shown` or `ok hidden`, and needs the bar running)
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
- Conflicting bars: Noctalia is removed; Waybar must not be running.

`--menu`, `--bar` and `--notify` use the same display-scoped socket as `--wall`, one line in and one line out, and never start a second bar. `--menu` resolves the focused output exactly like `--wall` (niri's focused output, then the last pointer-entered bar, then the first connector), closes any open card first and mirrors the click opener; a card whose module is disabled in `layout.json` still opens, because the layout only hides the bar slot. Media with no player answers `obar: menu: no player` instead of opening an empty card. `--bar hide` unmaps every bar, releases its buffers, empties its input region and closes any open card; `--bar show` remaps and repaints; the state is deliberately session-only and adds no `layout.json` key and no timer, because a hidden bar at login would be a footgun. The owner's planned `Mod+Shift+Space` bind to `obar --bar toggle` is a follow-up and is not set by obar.

Phase 0 evidence is in `docs/research/phase-0-spikes/`.
