# Tide Island: interactive menus

Source: local clone at `Tide-island/` (commit in `.git`), 28,011 lines of QML across 78 files plus a C++ backend.
All line numbers below refer to that clone unless a path says otherwise.

**Read this first.** Tide Island is a *Dynamic Island*, not a bar: one 140x38 pill floating at the top centre of
each screen that grows into a panel. Obar wants a full-width Waybar replica, so the transferable part is the
*interaction and motion language*, not the geometry. Two structural facts follow from this and colour everything
else in this report:

1. **There is only ever one panel.** Every menu is the same QML item with the same x/y; only its width, height,
   radius and content change. The state machine is a single string, `islandState`
   (`DynamicIslandWindow.qml:1013`), with 16 values. Menus cannot be open side by side because they are the same
   object.
2. **Panels are not popups anchored under a bar item.** They replace the widget that was clicked and grow
   downwards from the top edge (`DynamicIslandWindow.qml:2260-2268`). The narrow exception is the Wi-Fi /
   Bluetooth / power / calendar-note detail cards, which are separate floating cards placed *beside* the capsule
   (`qml/connectivity/ConnectivityDetailShell.qml:22-31`).

---

## 1. Inventory of interactive panels

| # | Panel | `islandState` | Size (w x h, logical px) | Implementation | How it is reached |
|---|---|---|---|---|---|
| 1 | Media player (expanded) | `expanded` | 410 x 165 | `qml/island/ExpandedPlayerLayer.qml` | primary click, default (`UserConfigBackend.cpp:497`) |
| 2 | Control centre | `control_center` | 420 x 352 (150 in power view) | `qml/controlcenter/ControlCenterLayer.qml` | secondary click, default (`UserConfigBackend.cpp:500`) |
| 3 | Wi-Fi detail | side card | 318 x 404 | `qml/connectivity/ConnectivityDetailPanel.qml` | "Wi-Fi" row inside the control centre card |
| 4 | Bluetooth detail | side card | 318 x 404 | same file | "Bluetooth" row inside the control centre card |
| 5 | Power quick card | side card | 260 x 88 | same file, `isPower` branch | power button in control centre / `togglePowerMenu` IPC |
| 6 | Notification toast | `notification` | 272-520 x 56-240 | `qml/island/NotificationLayer.qml` | incoming D-Bus notification |
| 7 | Notification centre | `notification_center` | 410 x 218 | `qml/controlcenter/NotificationCenterLayer.qml` | IPC / configured click action |
| 8 | Calendar | `calendar` | 420 x 340 | `qml/island/CalendarLayer.qml` | date chip in control centre, IPC |
| 9 | Calendar note editor | side card | 304 x 304 | `qml/island/CalendarNoteShell.qml` | click any date |
| 10 | Weather | `weather` | 460 x 340 | `qml/island/WeatherLayer.qml` | weather chip in control centre, IPC |
| 11 | Clipboard history | `clipboard` | 520 x 350 (400 with image preview) | `qml/island/ClipboardLayer.qml` | middle click, default (`UserConfigBackend.cpp:502`) |
| 12 | Application launcher | `application_launcher` | 1100 x 260 | `qml/island/ApplicationLauncherLayer.qml` | IPC |
| 13 | File shelf | `file_shelf` | 1100 x 260 | `qml/island/FileShelfLayer.qml` | drag-and-drop onto the island, IPC |
| 14 | Wallpaper picker | `wallpaper_picker` | 1100 x 260 | `qml/island/WallpaperPickerLayer.qml` | IPC |
| 15 | Workspace overview | (separate phase machine) | 760 x 308 default | `qml/workspace/WorkspaceOverviewLayer.qml` | IPC, gesture |

Sizes are the `mainCapsule` switch arms at `DynamicIslandWindow.qml:2133-2235`.
Loaders that instantiate each panel: `DynamicIslandWindow.qml:2616-2990`.

**Not menus, but part of the same vocabulary** (transient feedback, 1.2-4.2 s, no interaction):

| Thing | Size | Source |
|---|---|---|
| Volume / brightness OSD with ring gauge | 248 x 38 (`split` state) | `qml/island/OsdLayer.qml`; width at `DynamicIslandWindow.qml:1101` |
| Bluetooth device just connected | 410 x 165 | `qml/island/BluetoothExpandedLayer.qml` |
| Workspace change ("Workspace 3") | 220 x 38 | `qml/island/WorkspaceLayer.qml` |
| Side-swipe previews (date/custom info/lyrics) | 220-… x 38 | `qml/island/SwipeDatePreviewLayer.qml`, `SwipeCustomInfoLayer.qml`, `SwipeLyricsLayer.qml` |

There is **no** click-through menu for CPU, memory, disk, clock or battery. Battery exposes a pull-down drawer
inside the control centre (`qml/controlcenter/ControlCenterLayer.qml:1805-2450`) and nothing else. Nix updates and
the tray do not exist in this project.

---

## 2. How panels open and close

### Open

| Trigger | Behaviour | Citation |
|---|---|---|
| Primary click | configurable action, default `toggleExpandedPlayer` | `DynamicIslandWindow.qml:1343-1354`, `UserConfigBackend.cpp:497` |
| Secondary click | default `toggleControlCenter` | `UserConfigBackend.cpp:500` |
| Middle click | default `toggleClipboard` | `UserConfigBackend.cpp:502` |
| Hover | optional; after **350 ms** inside the pill, opens player or control centre | `DynamicIslandWindow.qml:2069-2089` |
| Drag/hover edges | auto-reveal strip at top edge when auto-hidden, 240 px wide, 10 px tall | `DynamicIslandWindow.qml:320-332`, `3443-3471` |
| IPC | `qs -c tide ipc call tide toggleControlCenter` etc. | `shell.qml:170-330` |

Opening sets one state string and stops the auto-hide timer, e.g. `showControlCenter()`
(`DynamicIslandWindow.qml:1910-1918`). Width/height/radius then animate to the new target
(`DynamicIslandWindow.qml:2276-2293`); the content column fades in.

### Close

| Route | Behaviour | Citation |
|---|---|---|
| Same trigger again | `smartRestoreState()` returns to the resting capsule | `DynamicIslandWindow.qml:1874-1876`, `699-708` |
| Escape | per-state dispatch, only for states that hold keyboard focus | `DynamicIslandWindow.qml:1268-1312` |
| Auto-hide timer | 1250 ms default, 4200 ms for notification toast, 2500 ms for the Bluetooth toast | `DynamicIslandWindow.qml:1058-1060`, `2028` |
| Pointer leaves | hover-opened panels collapse after **250 ms** | `DynamicIslandWindow.qml:2090-2099` |
| View-internal | `onCloseRequested`, e.g. clicking the background of the media player | `DynamicIslandWindow.qml:2736` |
| Control centre closes | force-closes all connectivity side cards | `DynamicIslandWindow.qml:1166-1174` |
| Notifications | auto-hide timer restarts on each new notification | `DynamicIslandWindow.qml:1787-1818` |

**Click outside does not close anything.** The layer surface is full-width but its input region (`mask:`) covers
only the pill plus the visible side cards (`DynamicIslandWindow.qml:152-201`). A click outside that region is
delivered to whatever window is underneath; the island never sees it, so there is no outside-click dismissal.
This is a deliberate consequence of the mask, not an oversight — and it is the single biggest UX difference from a
bar, where outside clicks are naturally available.

While a panel is open the surface asks for exclusive keyboard focus; otherwise focus is `None`
(`DynamicIslandWindow.qml:250-268`).

### Positioning

| Group | Placement | Citation |
|---|---|---|
| Every main panel (control centre, media, notification centre, calendar, weather, clipboard, launcher, file shelf, wallpaper) | replaces the pill: same centre x, top edge at `islandTopMargin` (4 px), grows downwards | `DynamicIslandWindow.qml:2256-2266` |
| Wi-Fi card | left of the pill, 16 px gap, top aligned with the pill's top, clamped 16 px from the screen edge | `ConnectivityDetailShell.qml:22-31` |
| Bluetooth / power cards | right of the pill, same rule | `DynamicIslandWindow.qml:3397-3432` |
| Calendar note card | whichever side has room, vertically centred on the pill | `CalendarNoteShell.qml:20-29` |
| Workspace overview | same slot as the pill, centred | `DynamicIslandWindow.qml:333-337` |

So nothing is anchored to a *module* the way a bar popup would be; the anchor is always the pill itself. That is
why opening a menu never needs a popup surface, a repositioning pass, or a screen-edge flip algorithm.

---

## 3. Per-panel behaviour and states

### 3.1 Control centre (the hub)

Vertical stack, 12 px padding inside a 420 px capsule, column spacing 12
(`qml/controlcenter/ControlCenterLayer.qml:997-998`, `1452-1456`):

| Row | Height | Contents |
|---|---|---|
| Header | 28 | time 19 px bold, date 12 px (click → calendar), weather chip 22 px (click → weather), battery % + 28x14 battery glyph |
| Connectivity cards | 80 | Wi-Fi and Bluetooth, each 192 px wide, radius 20, with a 34x20 toggle top-right and a 30 px "open detail" row at the bottom |
| Battery drawer | 20 collapsed | peeks a 48x5 handle; drag or click opens an 80 px card with a 3-slot power-profile carousel, plus a Silent / Night-mode pair |
| Display slider | 76 | title "Display", 24 px track, 24 px knob |
| Sound slider | 76 | title "Sound" |

Citations: header `1465-1650`, cards `1650-1810`, drawer `1805-2450`, sliders `2340-2500`.

States: normal; power view (four 56 px glyph buttons, no labels, capsule shrinks to 150 px tall)
(`qml/controlcenter/ControlCenterLayer.qml:2497-2541`); battery drawer open/closed/dragging; busy/disabled on
each toggle (50 % opacity while a command runs, `qml/controlcenter/ControlCenterLayer.qml:2197`, `:2250`).

Note the split hit areas on the connectivity cards: the top-right switch only toggles the radio, the bottom strip
opens the detail card. The whole card is not one button.

### 3.2 Wi-Fi and Bluetooth detail cards

Floating 318x404 card with its own blur region (`DynamicIslandWindow.qml:109-129`), placed beside the pill:
Wi-Fi on the left, Bluetooth and power on the right, 16 px gap, clamped 16 px from the screen edges
(`qml/connectivity/ConnectivityDetailShell.qml:22-28`).

States, all rendered inline in the same column:

| State | Rendering | Citation |
|---|---|---|
| Connected network | 64 px card, SSID + "Connected" + tick | `ConnectivityDetailPanel.qml:181-250` |
| Scanning | "Scanning nearby networks…" / "Scanning nearby devices…" | `:698-706`, `:815-825` |
| Radio off | "Turn on Wi-Fi to see nearby networks." | `:688-696`, `:803-811` |
| Empty | "No devices found. Put your device in pairing mode, then scan again." | `:827-835` |
| Error | red text line, no retry button for wifi; messages auto-clear on close | `:274-282`, `:524-545` |
| Password prompt | 12 px title, inline `TextInput` focused via a 0 ms timer, Join/Cancel | `:494-620`, `:86-93` |
| Pairing prompt | PIN or numeric input, Confirm/Cancel, auto-focused | `:321-490` |
| Bluetooth sections | "Connected" / "Paired" / "Available" 10 px labels | `:840-930` |

The list is a `Flickable` with `boundsBehavior: StopAtBounds`, no scrollbar (`ConnectivityDetailPanel.qml:632-645`).
Bluetooth scanning stops itself after 8 s (`qml/controlcenter/ControlCenterLayer.qml:1301-1310`); a pending
pair-and-connect times out after 30 s (`:1327-1341`).

### 3.3 Calendar

Fixed six-row grid so the capsule height never jumps between months — the comment says so explicitly
(`qml/island/CalendarLayer.qml:549-551`). 16 px margins, 8 px spacing, 7 columns, 4 px column gap, 3 px row gap,
cells radius 7 (`:346-356`, `:506-560`). Today is a solid near-white 30 px circle with dark text; the selection is
a 14 % white circle with a 1 px border; a 5 px dot marks days with notes (`:588-624`).

Interaction: click a date to open the note editor beside the pill; wheel scrolls months; Left/Right arrows change
month; Home jumps to today; Escape closes the note first, then the panel
(`qml/island/CalendarLayer.qml:93-125`). Notes are saved on close via `flushNote()`
(`qml/island/CalendarLayer.qml:126-140`).

### 3.4 Media player

Two pages in a horizontally swiped strip: now playing and a timer (`ExpandedPlayerLayer.qml:41-44`, `246-300`).
60x60 artwork with radius 10 (`:296`), title/artist, a 5-bar visualiser that only animates while playing, a
progress bar, and transport buttons that scale to 0.92 on press (`:484-541`). Page swipe threshold is 0.22 of the
width; settling uses a 220 ms animation (`:98-130`, `:160-180`). Clicking the background closes it
(`:246-250`).

### 3.5 Notification toast

Width is chosen from measured text: minimum 272, compact max 400, expanded max 520; height 56 when compact,
up to 240 (`qml/island/NotificationLayer.qml:47-60`). A `TextMetrics` object measures the string each time it
changes (`:75-82`) — one of the few places text is measured rather than laid out. Long bodies promote the toast to
the expanded size on first click instead of opening anything (`DynamicIslandWindow.qml:1820-1868`).

### 3.6 Clipboard, launcher, file shelf, wallpaper, workspace overview

All are 1100x260 (workspace overview 760x308), all fade in place, all Escape-closes. Details that matter:

- Clipboard keeps a search field and a keyboard model (Up/Down browse, Del delete, Esc back, Enter copy)
  (`qml/island/ClipboardLayer.qml:569`, `:797`). Image entries enlarge the panel to 400 px
  (`DynamicIslandWindow.qml:2205-2207`).
- Application launcher: 46 px search field, radius 17, grid of app tiles, favourites drag with edge auto-scroll
  (`qml/island/ApplicationLauncherLayer.qml:487-500`, `:444-464`).
- File shelf: 176x176 cards, 5 visible, drag to reorder, accepts external drops
  (`qml/island/FileShelfLayer.qml:29-32`, `DynamicIslandWindow.qml:2990-3020`).
- Wallpaper picker: grid with a per-cell fade, search field, 150 ms hover response
  (`qml/island/WallpaperPickerLayer.qml:800-880`).

---

## 4. Animation ledger

Everything is plain QML `Behavior ... NumberAnimation`, i.e. per-property tweens driven by the scene graph. No
springs, no physics, no timer-driven interpolation, no third-party easing. Only Qt's built-in curves are used.

### Capsule morph (the signature motion)

| Property | From → to | Duration | Easing | Source |
|---|---|---|---|---|
| width (`displayedWidth`) | old width → new width | 280 ms | `OutQuint` | `DynamicIslandWindow.qml:2276-2281` |
| height | old → new | 280 ms | `OutQuint` | `:2282-2288` |
| radius | pill (h/2) ↔ 28 / 32 | 280 ms | `OutQuint` | `:2290` |
| background colour | panel tint ↔ overview card | 280 ms | `InOutQuad` | `:2291` |
| border width / colour | 1 px, `#26ffffff` | 260 ms | `InOutQuad` | `:2292-2293` |
| auto-hide y + opacity + scale | in: 120 ms `OutCubic`; out: 300 ms `InCubic` | see left | | `:368-381`, `:2260-2268` |

`morphDuration: 280` is defined once (`DynamicIslandWindow.qml:2131`). While a side swipe is being dragged the
width animation is disabled (`duration: capsuleMouseArea.sideSwipeInteractive ? 0 : 280`, `:2278`), and the height
animation is disabled while the battery drawer is being dragged (`:2282-2283`) — direct manipulation always wins
over tweening.

The window itself does not animate: `implicitHeight` is the max of all possible panel heights, grows instantly,
and only shrinks after a 1000 ms quiet timer (`:206-240`, `:858-863`).

### Panel content

| Element | Duration | Easing | Source |
|---|---|---|---|
| Control centre root scale (1.0 ↔ 0.97, origin top) | 240 in / 160 out | `OutCubic` | `qml/controlcenter/ControlCenterLayer.qml:27-35` |
| Control centre opacity | 240 in / 100 out | `InOutQuad` | `:1035-1039` |
| Slider value (only when not dragging) | 130 ms | `OutCubic` | `:1042-1058` |
| Battery drawer | 240 ms | `OutCubic` | `:1060-1068` |
| Battery/profiles carousel x | 180 ms | `OutCubic` | `:1969-1982` |
| Power-mode glyph size/colour | 140 ms | `OutCubic` / linear | `:2009-2026` |
| Toggle switch knob x | 140 ms | `OutCubic` | `:1693-1697` |
| Toggle switch track colour | 120 ms (`durationFast`) | linear | `:1679-1684` |
| Card press scale (0.98) | 120 ms | `OutCubic` | `:1636-1638` |
| Silent/night glyph press scale | 120 ms | `OutCubic` | `:2200-2203`, `:2310-2313` |
| Battery bar fill | 300 ms | `OutCubic` | `:1602-1608` |
| Wi-Fi/BT side card reveal (x, y, opacity, scale 0.96→1) | 240 in / 160 out | `OutCubic` | `qml/connectivity/ConnectivityDetailShell.qml:38-55` |
| Side-card content fade | 140 ms | `OutCubic` | `qml/connectivity/ConnectivityDetailPanel.qml:116-121` |
| Calendar / weather panel opacity | 240 ms (`durationStandard`) | `InOutQuad` | `qml/island/CalendarLayer.qml:86-92`, `WeatherLayer.qml:24-30` |
| Calendar cell hover colour | 100 ms | linear | `qml/island/CalendarLayer.qml:584` |
| Month arrows scale (0.85 press, 1.08 hover) | 100 ms | linear | `qml/island/CalendarLayer.qml:437-439` |
| Calendar note card | 240 in / 160 out | `OutCubic` | `qml/island/CalendarNoteShell.qml:59-80` |
| Media player opacity | 300 in / 100 out | `InOutQuad` | `qml/island/ExpandedPlayerLayer.qml:154-159` |
| Media page settle | 220 ms | `OutCubic` | `:160-180` |
| Media transport press scale | 100 ms | linear | `:484-488` |
| Notification toast opacity | 280 in / 140 out | `InOutQuad` | `qml/island/NotificationLayer.qml:65-70` |
| OSD opacity | 280 in / 200 out | `InOutQuad` | `qml/island/OsdLayer.qml:44-51` |
| Bluetooth toast opacity | 260 in / 100 out | `InOutQuad` | `qml/island/BluetoothExpandedLayer.qml:63-68` |
| Clipboard/launcher/file shelf/wallpaper opacity | 220-240 in / 100-120 out | `InOutQuad` | `ClipboardLayer.qml:42-47`, `ApplicationLauncherLayer.qml:40-45`, `FileShelfLayer.qml:38-43`, `WallpaperPickerLayer.qml:182-188` |

Token durations, which everything nominally uses: fast 120, control 130, quick 140, standard 240
(`backend/StyleTokensBackend.cpp:84-87`).

**Summary of the motion language:** 100-360 ms; entrances 220-280 ms `OutCubic`/`InOutQuad`; exits
100-160 ms and quicker than entrances; size changes 280 ms `OutQuint`; colour changes 100-280 ms; press feedback
120 ms. Nothing bounces (one `OutBack` at `qml/island/ClipboardLayer.qml:786` is the only exception).

**Mount/unmount timing**, which is really part of the animation:

| Thing | Delay before destroying | Source |
|---|---|---|
| Connectivity side cards | 360 ms (== animation length) | `DynamicIslandWindow.qml:364`, `961-980` |
| Calendar note card | 190 ms | `qml/island/CalendarNoteShell.qml:105-112` |
| Every panel | immediately on state change (`Loader.active` binding), but the window keeps its old height for 1000 ms | `DynamicIslandWindow.qml:224-240` |

---

## 5. Visual construction

### The capsule / panel surface

| Property | Value | Source |
|---|---|---|
| Shape | single rounded rect, `clip: true` | `DynamicIslandWindow.qml:2263-2266` |
| Resting size | 140 x 38, radius 19 (= height/2) | `UserConfigBackend.cpp:508,511`; `DynamicIslandWindow.qml:2234-2235` |
| Resting offset | top margin 4 px, x centred at 50 % of screen | `UserConfigBackend.cpp:513,514`; `DynamicIslandWindow.qml:2260-2262` |
| Open-panel radius | 28 px (player 32, workspace overview 44) | `DynamicIslandWindow.qml:2223-2246`, `334-338` |
| Background | `#202125` at 60 % opacity by default | `StyleTokensBackend.cpp:34`; `UserConfigBackend.cpp:509`; `DynamicIslandWindow.qml:2256-2259` |
| Border | 1 px `#26ffffff`; plus a second 1 px `#12ffffff` inset by 1 px | `StyleTokensBackend.cpp:35`; `DynamicIslandWindow.qml:2294-2308` |
| Blur | compositor blur, per-visible-surface region, not the whole layer | `DynamicIslandWindow.qml:89-150` |
| Shadow | **none anywhere in the shell** | grep: only `qml/lockscreen/LockScreenView.qml:232` uses `MultiEffect` |

Depth is created by three cheap tricks instead of a shadow: the compositor blur behind the surface, the
double hairline border, and a vertical gradient overlay in `GlassSurface.qml:18-24`
(`#0cffffff` → `#02ffffff` → `#04000000`). The main capsule itself has no gradient — only the side cards use
`GlassSurface` (`qml/connectivity/ConnectivityDetailPanel.qml:106`).

### Inner surfaces

| Element | Construction | Source |
|---|---|---|
| Card | radius 20, fill `#00000000` + `MatteSurface` overlay | `qml/controlcenter/ControlCenterLayer.qml:1653-1660` |
| `MatteSurface` | 1 px border, fill `#13ffffff` idle / `#1fffffff` hover / `#10000000` pressed, 120 ms | `qml/controlcenter/MatteSurface.qml:12-20` |
| Slider track | height 24, radius 12, `#30000000`, 1 px `#0cffffff` inner highlight | `qml/controlcenter/ControlSliderCard.qml:57-65` |
| Slider fill | `#e6e6eb`, min width 34, radius = track radius | `ControlSliderCard.qml:76-82` |
| Slider knob | 24 px circle `#f4f5f7`, 1 px `#b8ffffff` border | `ControlSliderCard.qml:84-92` |
| Switch | 34x20 track, 16 px knob, 2 px inset, green `#34c759` when on | `ControlCenterLayer.qml:1670-1700` |
| Section label | 10 px `Font.DemiBold`, `#7f828a` | `ConnectivityDetailPanel.qml:848-854` |
| Divider | 1 px `rgba(1,1,1,0.09)` | `qml/island/CalendarLayer.qml:502-505` |

### Spacing

| Context | Value | Source |
|---|---|---|
| Control centre outer padding | 12 px | `ControlCenterLayer.qml:997-998` |
| Control centre row gap | 12 px | `:1455` |
| Gap between the two connectivity cards | 12 px | `:1651` |
| Side card padding | 16 px, gap to capsule 16 px | `ConnectivityDetailPanel.qml:113`; `ConnectivityDetailShell.qml:13` |
| Side card offset while hidden | 12 px horizontally, 4 px vertically | `ConnectivityDetailShell.qml:31-32` |
| Calendar padding / grid gaps | 16 / 8 / 4 / 3 px | `CalendarLayer.qml:347-356` |
| Media player padding | 20 px, spacing 10 | `ExpandedPlayerLayer.qml:278-279` |
| Notification padding | 16 px horizontal, 7 or 13 px vertical | `NotificationLayer.qml:38-40` |
| Base radius vocabulary | 28 panel, 20 module, 16 prompt, 12 button | `StyleTokensBackend.cpp:80-83` |

### Icons and typography

- Icons are **font glyphs** in `Text` elements, default family `JetBrainsMono Nerd Font`
  (`UserConfigBackend.cpp:486`). Glyphs are hard-coded per module (`ControlCenterLayer.qml:117-126`), some as
  private-use codepoints (`"\u{F057E}"`), one as emoji (`defaultSplitIcon: "🎧"`,
  `DynamicIslandWindow.qml:278`).
- A minority of icons are hand-written SVG paths drawn with `Shape`/`PathSvg` at 1.4-2 px stroke: calendar
  (`CalendarLayer.qml:359-372`), chevrons (`:452-467`), trash and bell (`NotificationCenterLayer.qml:83-160`,
  `NotificationHistory.qml:66-108`), silence and night glyphs (`ControlCenterLayer.qml:2210-2245`). These are the
  ones that stay crisp at small sizes.
- Three font roles: `iconFontFamily`, `textFontFamily` (default "Sans Serif"), `heroFontFamily` (default
  "Sans Serif"), plus `timeFontFamily` (`UserConfigBackend.cpp:486-489`).
- Sizes: body 16, title 20, icon 18 as user defaults (`UserConfigBackend.cpp:515-517`), but panels override
  locally: control-centre clock 19 bold with `letterSpacing: -0.45` (`ControlCenterLayer.qml:1480-1486`), date
  12 (`:1494-1500`), card titles 13 `DemiBold` (`:1735-1741`), status lines 10 `Medium` (`:1747-1754`), section
  labels 10 `DemiBold`, calendar month 15 `DemiBold`, day numbers 12.
- Lowercase is not used; Tide Island uses sentence case and all-caps nowhere. Numbers are not tabular, so the
  clock shifts by a pixel when digits change.

---

## 6. Performance-relevant implementation

**What it does well**

| Practice | Detail | Source |
|---|---|---|
| One layer surface, never recreated | `PanelWindow` per screen, content swapped inside | `DynamicIslandWindow.qml:12`, `shell.qml:440-456` |
| Height grows instantly, shrinks late | avoids resize storms while a panel animates closed | `:206-240`, `:858-863` |
| Panels destroyed on close | `Loader.active` bound to state; details linger 360 ms | `:2716-2990`, `:961-980` |
| No idle repaint | every animation is triggered by a property change; no render loop | throughout |
| Clock wakes once per minute | after each tick it re-arms to the next minute boundary | `qml/island/IslandClock.qml:30-48` |
| Stats poll on 3 s (cpu/mem) and 10 s (disk) | C++ timers, not QML | `backend/SystemStats.cpp:14-15` |
| Weather every 30 min | user-configurable, minimum 60 s | `qml/island/WeatherService.qml:14`, `:195-199` |
| Media progress polling only while expanded | 500 ms, `running: activePlayer !== null && expanded` | `qml/island/IslandMprisController.qml:246-252` |
| Visualiser timer only while playing, main page | 64 ms (~15 fps), `running: showCondition && isPlaying && currentPage === 0` | `qml/island/ExpandedPlayerLayer.qml:181-190` |
| Network via D-Bus signals | single-shot refresh timers, not polling loops | `backend/WifiController.cpp:625-637` |
| Audio via `pactl subscribe` | event stream + 55 ms debounce | `backend/SysBackend.cpp:364-372` |
| Volume/brightness writes coalesced | 55 ms timers, last value wins; no command storm while dragging | `ControlCenterLayer.qml:688-730`, `:1257-1269` |
| Bluetooth scan self-stops | 8 s | `ControlCenterLayer.qml:1301-1310` |
| Share one QML component per panel | no per-module copies | whole tree |

**What it costs, and what to avoid copying**

| Cost | Detail | Source |
|---|---|---|
| Blur region built from per-row strips | 4 `Region` objects per corner row; radius 28 means ~112 region QObjects per blurred surface, rebuilt on every transform change and on `AfterAnimating` every frame | `qml/common/InsetBlurRegion.qml:18-56`, `:86-107` |
| Synchronous loaders | `asynchronous: false` everywhere, so opening a panel compiles/instantiates its QML on the UI thread | `DynamicIslandWindow.qml:2716-2990` |
| 3,476-line single file | the whole island logic and layout live in one QML file | `DynamicIslandWindow.qml` |
| Always-running clipboard watcher | `Process` started at shell start and kept for the session | `shell.qml:25-28` |
| Text measured in JS on every content change | `TextMetrics` for notification sizing | `qml/island/NotificationLayer.qml:75-82` |
| Big JS state machines | 2,541-line control centre, 1,266-line clipboard, 1,072-line player, all in JS/QML | file sizes |
| Hand-rolled everything | toggles, sliders, badges, carousels are bespoke QML, not `QtQuick.Controls` | `ControlCenterLayer.qml`, `ControlSliderCard.qml` |
| Idle CPU is not zero | stats timers + clock + `pactl subscribe` + D-Bus signals at rest | as above |

---

## 7. Ideas worth recreating in a lightweight bar (max 8)

1. **Morph the clicked item into its menu** — animate width/height/radius of one surface instead of spawning a popup;
   one surface means one blur region, one input region, no popup positioning bugs (`DynamicIslandWindow.qml:2276-2293`).
2. **One state string, one panel** — mutually exclusive states make "close everything" trivial and prevent stacked
   menus (`DynamicIslandWindow.qml:1013`, `1874`).
3. **280 ms OutQuint for size, 240/160 OutCubic for content, 100-160 ms exits** — cheap to implement in any toolkit
   and produces the "settles fast, never bounces" feel (ledger in section 4).
4. **Split hit areas on a status card** — switch toggles the radio, the row below opens the detail panel; users get
   both without a separate chevron menu (`ControlCenterLayer.qml:1700-1750`).
5. **Fixed-size calendar grid** (six rows always) so the panel height never jumps when the month changes
   (`qml/island/CalendarLayer.qml:549-551`).
6. **Inline status line instead of modal dialogs** — scanning, empty, error, off and pairing all render as one
   self-replacing row in the panel (`ConnectivityDetailPanel.qml:688-835`).
7. **Debounce slider writes, coalesce to the last value, and freeze the tween while dragging**
   (`ControlCenterLayer.qml:688-730`, `:1042-1058`).
8. **Two hairlines plus a 3-stop gradient instead of a drop shadow** — near-zero cost and reads as depth over blur
   (`DynamicIslandWindow.qml:2294-2308`, `qml/common/GlassSurface.qml:18-24`).

## 8. Things to skip

| Skip | Reason |
|---|---|
| Slide/scale/opacity on every panel open | The pill can afford it; a full-width bar cannot slide out of the screen edge without looking wrong. Use content fades only. |
| Hover-to-open and auto-hide pill | Obar's bar is always visible and reserves space; the auto-hide/reveal logic is ~90 lines of edge cases (`DynamicIslandWindow.qml:382-470`). |
| Per-row rounded blur regions | 112 region objects per surface; waybar-scale panels make this worse. One rectangular blur region or none. |
| Side-swipe / two-finger gesture layer | Touch-first interaction (`DynamicIslandWindow.qml:2504-2580`); mouse-and-keyboard bar does not need it. |
| Calendar note editor, file shelf, wallpaper picker, app launcher, workspace overview | Not in the brief; each is 300-900 lines and drags in filesystem, Hyprland and image-cache dependencies. |
| Spotify "like" bridge, lyrics backend, cava visualiser | Out of scope, and each spawns a helper process (`backend/SysBackend.cpp:504-508`, `backend/SpotifyBridge.cpp`). |
| Notification toasts with content-measured widths | `TextMetrics` on every notification, plus a 272-520 px width range; a fixed-width toast is enough. |
| Battery drawer carousel / TLP profile slider | Owner wants `powerprofilesctl` only (three states), not a draggable 3-slot carousel with rollback and 1.5 s polling (`ControlCenterLayer.qml:335-400`, `:1283-1300`). |
| Night-light and "Silent"/DND toggles | Extra shell commands (`hyprsunset`, `gammastep`, `swaync-client`) the owner never asked for. |
| Nerd Font glyph icon set as the only icon path | PUA codepoints break with font updates; use the SVG-path approach for the handful of icons needed. |
| Ambient animated anything (visualiser, pulsing completion) | 64 ms timer while playing; an idle bar must not repaint. |
| Lockscreen | Entire `qml/lockscreen/` tree, 1,300+ lines, unrelated to a bar. |

---

## 9. File map (for follow-up reading)

| Path | Lines | What it holds |
|---|---|---|
| `DynamicIslandWindow.qml` | 3,476 | Layer surface, mask, blur regions, capsule geometry, state machine, all loaders |
| `shell.qml` | 456 | Per-screen variants, IPC handlers, notification fan-out |
| `qml/controlcenter/ControlCenterLayer.qml` | 2,541 | Control centre content, Wi-Fi/BT backends, sliders, battery drawer, power view |
| `qml/island/ClipboardLayer.qml` | 1,266 | Clipboard history |
| `qml/island/ExpandedPlayerLayer.qml` | 1,072 | Media player + timer pages |
| `qml/connectivity/ConnectivityDetailPanel.qml` | 940 | Wi-Fi / Bluetooth / power detail card |
| `qml/island/CalendarLayer.qml` | 673 | Month grid, notes |
| `qml/island/WeatherLayer.qml` | 556 | Current conditions + forecast |
| `qml/island/CalendarNoteShell.qml` | 249 | Note editor card placement and animation |
| `qml/connectivity/ConnectivityDetailShell.qml` | 98 | Side-card placement and reveal animation |
| `qml/common/InsetBlurRegion.qml` | 108 | Rounded blur region construction |
| `qml/common/GlassSurface.qml` | 28 | Tint + hairline + gradient material |
| `backend/StyleTokensBackend.cpp` | 90 | Colours, radii, durations |
| `backend/UserConfigBackend.cpp` | 572 | Defaults: 140x38, 60 % opacity, 350 ms hover, click actions |
