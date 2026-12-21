---
name: ui-cards-theme
description: Visual design tokens, neutral obsidian palette, corner radii, spacing rhythm, motion curves, card anchoring, and workspace/OSD/toast styling in internal/theme and internal/menu.
---

# UI, Cards & Theme Tokens

All visual constants live in `internal/theme/theme.go`. Never introduce one-off colors, radii, paddings, or durations in individual menus or modules. Every neutral keeps `R == G == B`; the restrained sage accent (`AccentForeground`/`AccentSurface`/`AccentOnStrong`) marks interactive selections and controls while warning amber and danger red keep their own semantics.

## Neutral Obsidian Palette (`internal/theme/theme.go`)

| Token(s) | Value | Role |
|---|---|---|
| `BarBackground`, `MenuBackground`, `OSDCapsuleBackground` | `#141414` | Base surface for bar, cards, OSD, and toasts (takes `WithSurfaceOpacity`) |
| `MenuPromptBackground` | `#1a1a1a` | Compact password prompt / confirmation sub-card |
| `MenuPanelBackground`, `MenuBoxFill` | `rgba(255,255,255,0.043)` | Raised frosted inner panels (audio split/app boxes, AI account boxes) |
| `MenuArtPlaceholder` | `#202020` | Missing media cover placeholder |
| `MenuHoverBackground` | `#222222` | Floating notification `+N more` pill only; rows and segments draw no hover fill |
| `MenuDivider` | `#2a2a2a` | 1 px hairline borders and dividers |
| `MenuSelectedBackground`, `MenuMeterTrack`, `OSDTrackBackground` | `#2b2b2b` | Inset/current row, slider / meter track, OSD track |
| `CalendarTodayFill`, `MenuSegmentActiveFill` | `AccentSurface` = `rgba(125,166,128,0.22)` (alpha `0x38`) | Quiet sage-tinted calendar today cell and selected segmented cell fill, with no bottom rail |
| `WorkspaceActiveBackground` | `#323232` | Focused workspace block |
| `WorkspaceUnfocusedBackground` | `#202020` | Active workspace on an unfocused monitor |
| `LayoutCheckboxBorder`, `MenuScrollThumb`, `MenuArtGlyph`, `TrayPlaceholderForeground` | `#595959` | Subtle chrome strokes and placeholders |
| `WorkspaceInactiveForeground`, `MenuDimForeground`, `BluetoothOffForeground`, `GitHubZeroForeground` | `#666666` | Inactive workspaces, disabled rows, off/zero states |
| `MenuSecondaryForeground` | `#949494` | Secondary metadata, subtitles, weekday headers |
| `MenuReadForeground`, `MenuPressForeground`, `WorkspaceUnfocusedForeground` | `#a8a8a8` | Read feed titles, toast body, pressed glyphs, unfocused-monitor workspace |
| `ModuleForeground`, `MenuForeground`, `MediaForeground`, `OSDForeground`, `ClockForeground`, `BatteryForeground`, `VolumeForeground`, `NixUpdateForeground` | `#e4e4e4` | Primary text and icons (paused media uses it at ~40% alpha; muted OSD uses `OSDForegroundMuted` `#666666` and unmuted `>100%` volume uses `OSDAmplifiedForeground` `#d88484`) |
| `WorkspaceActiveForeground` | `#f0f0f0` | Focused workspace semibold numeral |
| `MenuHoverForeground` | `#f5f5f5` | Brightened hover text, active-segment and calendar today text |
| `DangerForeground` (aliases: `CPUCriticalForeground`, `BatteryCriticalForeground`, `NetworkDisconnectedForeground`, `RecordingForeground`, `NixUpdateCriticalForeground`, `AIUsageCriticalForeground`, `WorkspaceUrgentForeground`, `MenuCriticalForeground`, `MenuMeterCriticalText`, `NotifyUrgencyCritical`, `OSDAmplifiedForeground`) | `#d88484` | Shared danger / critical tone |
| `MenuMeterCriticalFill` | `#b26363` | Softer critical fill for 6 px AI meters |
| `WarningForeground` (aliases: `NixUpdateWarningForeground`, `AIUsageWarningForeground`, `MenuMeterWarningText`, `MenuMeterWarningFill`) | `#cca86e` | Shared muted-amber warning tone (`AI >= 75%`, `nix 7–13d`) |
| `ActiveGreen`, `AccentForeground`, `StatusActiveGreen`, `BatteryChargingForeground` | `#7da680` | Restrained sage accent for active checks, enabled switch tracks, interactive slider/progress fills and checked layout checkbox strokes/glyphs (`AccentForeground`), plus live status: active AI account, charging battery, current Nix generation |
| `AccentSurface` | `rgba(125,166,128,0.22)` (alpha `0x38`) | Selected segmented cell fill, calendar today cell fill, checked layout checkbox fill |
| `AccentOnStrong` (alias `BarBackground`) | `#141414` | Dark knob over the solid sage switch track |
| `DiskSegmentColors` | `#7da680`, `#6f97b8`, `#c4a265`, `#9e82b0`, `#b77f89`, `#66a5a3` | Six categorical disk folder tones, largest first |
| `DiskOtherFill` | `#8a8f98` | Neutral used-space slice the folder scan cannot attribute |

**Sage accent rule:** an active segmented cell uses the clean `MenuSegmentActiveFill` (`AccentSurface`) sage-tinted fill with `MenuHoverForeground` text, 1 px `MenuDivider` hairlines between cells and rounded end clipping, with no bottom rail; Calendar today uses the same clean `CalendarTodayFill` (`AccentSurface`) fill with no bottom rail and `MenuHoverForeground` text. Connected Wi-Fi and Bluetooth rows, the current media player and the current audio device show a sage `AccentForeground` check after the name and draw no selection band. Hover brightens the foreground only; segmented cells draw no hover fill. Enabled header switches use an `AccentForeground` track with an `AccentOnStrong` knob; interactive slider fills and marked-slider thumbs use `AccentForeground` over neutral tracks; checked layout-editor checkboxes use an `AccentSurface` fill with `AccentForeground` stroke and glyph. Bar module text/icons, active workspaces, hover/pressed fills, read-only system meters (CPU/Memory/AI/Disk), warning amber and danger red are not accented; disabled controls keep muted neutrals.

## Geometry, Radii & Opacity

- **Bar**: `BarHeight = 28`, `FontSize = 12` (`Inter:weight=semibold` on modules, `regular` on inactive workspaces), `ModuleIconSize = 13` (`CaskaydiaCove Nerd Font:weight=semibold`), `ModuleTextGap = 14`, `ClockRightInset = 8`.
- **Card widths**: `BatteryMenuWidth = 280`, `TimerMenuWidth = 252`, `CPUMenuWidth = 280`, `DiskMenuWidth = 280`, `MemoryMenuWidth = 280`, `NixMenuWidth = 280`, `WifiMenuWidth` / `BluetoothMenuWidth` / `AIMenuWidth` / `GitHubMenuWidth` / `MediaMenuWidth` / `LayoutMenuWidth = 460`.
- **Height caps**: `TimerMenuMaxHeight = 340`, `DiskMenuMaxHeight = 420`, `MemoryMenuMaxHeight = 420`, `CPUMenuMaxHeight = 400`, `NixMenuMaxHeight = 280`, `AIMenuMaxHeight = 640`, `WifiMenuMaxHeight = 372`.
- **Card shell**: Sharp `0 px` corners by default (`MenuCardRadiusValue()` honors optional `settings.borderRadius` 0–16 on free screen-facing corners only). The bar-attached edge and any flush monitor edge stay square (`r = 0`) and borderless (`drawCardBorder`, `MenuBorderWidth = 1`).
- **Inner elements**: Panels/boxes (volume split output/input boxes, app box, AI account boxes) use `MenuPanelRadiusValue()` + 1 px `MenuDivider` border. All 6 px tracks (volume slider, media seek, AI meter) use `MenuTrackRadius = 3`.
- **Card insets**: Every card keeps `MenuBarSideInset = 10` at the bottom and `MenuScreenSideInset = 8` on top/sides (not mirrored on top bar).
- **Surface opacity**: `theme.SurfaceOpacity` toggles between `255` (`1.0`) and `217` (`~0.85`). Call `theme.WithSurfaceOpacity(base)` **only** on the base fill of the bar, cards, OSD capsule, and toasts — never on text, icons, borders, dividers, or inner panels (prevents translucent fill stacking).
- **Motion (`internal/render/easing.go`)**: Full-size slide from behind the bar (`MenuOpenDuration = 240ms` `EaseOutQuint`, `MenuCloseDuration = 160ms` `EaseInOutQuad`), page morph `MenuPageDuration = 140ms`. Frame-callback driven (`OnFrame`); zero idle timers.

## Component Rules

- **Workspaces (`internal/modules/workspaces.go`)**: `WorkspaceCellWidth = 16`, `WorkspaceLeftPadding = 1`, full `28 px` flush blocks:
  - Focused: `WorkspaceActiveBackground` fill + bold `WorkspaceActiveForeground`.
  - Unfocused-monitor active: `WorkspaceUnfocusedBackground` fill + regular `WorkspaceUnfocusedForeground`.
  - Urgent (not focused): bold `WorkspaceUrgentForeground` + `WorkspaceUrgentBarHeight = 2` bottom bar.
  - Inactive: regular `WorkspaceInactiveForeground` on bar background.
  - `settings.workspaceStyle` (`numbers` default, `pills`) keeps the same 16 px cell and hit test: focused `14×6` bright capsule, unfocused `10×6` quieter solid capsule, urgent `6 px` danger dot, `5 px` muted dot at rest. Focus morphs run a `140 ms` quadratic ease-out on `OnFrame` with no timer at rest.
- **Timer card (`cmd/obar/timer_menu.go`)**: Keep the 252 px card to one blank field with a static caret and Reset / Start below. Reset clears the value and validation hint. Enter and Start share submission. The active card shows exact time, meter and Pause / Resume / Cancel. Draw `bar.TimerLine` inside the desktop-facing edge (top for a bottom bar, bottom for a top bar). Its left end is fixed. Use warm amber (`TimerLineRunningForeground`, `#edbd75`) when running and gray when paused. Keep clock geometry stable and preserve urgent workspace marks. The deadline uses `CLOCK_BOOTTIME` and the shared wakeup stops while paused or idle.
- **Battery card (`cmd/obar/main.go`)**: `BatteryMenuWidth = 280`; a 34 px flat charge state row with its percentage meter, a 1 px divider with 4 px above and below before controls, 20 px group headings directly above their segmented control, 32 px segments and a 6 px intergroup gap. Known `power mode` profiles are icon-only segments (`power-saver` leaf, `balanced` scale, `performance` gauge) that switch to stacked full-label rows with a sage check when the daemon reports an unknown profile; charge limits use `60%` / `80%` / `100%` segments or the UPower limit/full fallback. `openBatteryMenu` sets `SetBoxInset(theme.MenuTextIndent)` so control sides and hit testing align with the summary. Active segments use the clean `MenuSegmentActiveFill` (`AccentSurface`) sage-tinted fill with `MenuHoverForeground` text and no bottom rail; connected rows use a sage `AccentForeground` check and no selection band. Hover draws no fill; charging keeps its sage status tone and warning/danger semantics stay unchanged.
- **Disk card (`cmd/obar/disk_menu.go`)**: `DiskMenuWidth = 280`; one-line `used / total` + `<avail> available` header over a segmented root meter. `available` is statfs `Bavail` (writable space), not raw unused blocks, and filesystem overhead/reserved blocks mean `used + available` can be below `total`; values use binary `1024`-based `K`/`M`/`G`/`T` units. `settings.diskPaths` supplies up to six folders sorted by size, colored in list order from `DiskSegmentColors` (six tones), with `DiskOtherFill` for unattributed used space and the dark track for remaining space. Tiny slices keep at least one visible pixel. An explicit `[]` hides the folders section and skips scanning.
- **Updates card (`cmd/obar/update_menu.go`)**: `NixMenuMaxHeight = 280`, pinned identity and timestamp row, conditional `rebuild pending`, and a scrolling generation list. The row label names the source: `nixpkgs revision` for the running system, `locked nixpkgs` for lock-only, and `flake.lock modified` when the lock mtime fallback is used. The timestamp is the nixpkgs revision's date, distinct from each generation row's numbered symlink creation date. Exact dates only; the bar module already carries the relative day age.
- **Tray drawer** uses the bar’s existing compositor frame callback. Measure and draw with the same sampled width. Keep moving icons out of hit testing, pin the open drawer while its card is visible, and skip icon lookups when collapsed.
- **Card anchoring (`internal/menu/menu.go`, `cmd/obar/card_anchor.go`)**: Cards anchor by their module's layout section (`AnchorLeft` at `x=0`, `AnchorRight` at `W-cardW`, `AnchorCenter` centered). Exceptions: tray cards use `AnchorAt` (clicked icon's right edge); layout editor, wallpaper carousel, and notification history are always centered.
- **OSD (`internal/osd/osd.go`)**: `240×54` capsule, `OSDCapsuleRadiusValue()`, 1 px `MenuDivider` hairline, source icon on the left and a `130×6` track starting at `44 px` + right-aligned percentage (`[0, 200]` volume, track capped at `100%`). In the normal range the progress fill is sage `AccentForeground` while the icon and percentage stay neutral `OSDForeground`; while muted both use muted gray `OSDForegroundMuted`; above `100%` when unmuted both use red `OSDAmplifiedForeground`. Independent `osdPosition` (`auto`, `top`, `bottom`), `OSDHideDelay = 1300ms`, `OSDCoalesceDelay = 16ms`.
- **Notifications (`internal/notify/draw.go`)**: Right-aligned strip positioned by `notifyPosition` (`auto`, `top`, `bottom`), content-measured `200–340 px` wide, `NotifyCornerRadiusValue()`, 1 px `MenuDivider` border, critical-only `2 px` left accent clipped via `FillRoundRectSegment`, max 4 visible + `+N more` pill / 20 queued / 10 history.
- **Popup hygiene**: Only one card open at a time. Register new card pointers in `destroyBarMenus` (`cmd/obar/main.go`). Closing must release card-scoped resources (e.g., BlueZ agent, NM scan session, wallpaper picker memory), retire pending confirmation callbacks (`Menu.confirm`), and clear transient card content on settled close.
