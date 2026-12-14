---
name: ui-cards-theme
description: Visual design tokens, neutral obsidian palette, corner radii, spacing rhythm, motion curves, card anchoring, and workspace/OSD/toast styling in internal/theme and internal/menu.
---

# UI, Cards & Theme Tokens

All visual constants live in `internal/theme/theme.go`. Never introduce one-off colors, radii, paddings, or durations in individual menus or modules. Every neutral keeps `R == G == B`; selection and hover are monochrome, and green marks live operational status only.

## Neutral Obsidian Palette (`internal/theme/theme.go`)

| Token(s) | Value | Role |
|---|---|---|
| `BarBackground`, `MenuBackground`, `OSDCapsuleBackground` | `#141414` | Base surface for bar, cards, OSD, and toasts (takes `WithSurfaceOpacity`) |
| `MenuPromptBackground` | `#1a1a1a` | Compact password prompt / confirmation sub-card |
| `MenuPanelBackground`, `MenuBoxFill` | `rgba(255,255,255,0.043)` | Raised frosted inner panels (audio split/app boxes, AI account boxes) |
| `MenuBoxHoverFill` | `rgba(255,255,255,0.086)` | Hovered inset card or connected hero box |
| `MenuBoxActiveFill` | `rgba(255,255,255,0.11)` | Active group / box: one neutral raised wash, never a colored rail |
| `MenuSegmentActiveFill` | `rgba(255,255,255,0.086)` | Selected segmented cell |
| `MenuSegmentHoverFill` | `rgba(255,255,255,0.063)` | Hovered segmented cell |
| `MenuSegmentActiveAccent` | `#e4e4e4` | 2 px bottom accent on the selected segment |
| `MenuArtPlaceholder` | `#202020` | Missing media cover placeholder |
| `MenuHoverBackground` | `#222222` | Row / toast / control hover fill |
| `MenuDivider` | `#2a2a2a` | 1 px hairline borders and dividers |
| `MenuSelectedBackground`, `MenuMeterTrack`, `OSDTrackBackground` | `#2b2b2b` | Selected row, slider / meter track, OSD track |
| `WorkspaceActiveBackground` | `#323232` | Focused workspace block |
| `WorkspaceUnfocusedBackground` | `#202020` | Active workspace on an unfocused monitor |
| `LayoutCheckboxBorder`, `MenuScrollThumb`, `MenuArtGlyph`, `TrayPlaceholderForeground` | `#595959` | Subtle chrome strokes and placeholders |
| `WorkspaceInactiveForeground`, `MenuDimForeground`, `BluetoothOffForeground`, `GitHubZeroForeground` | `#666666` | Inactive workspaces, disabled rows, off/zero states |
| `MenuSecondaryForeground` | `#949494` | Secondary metadata, subtitles, weekday headers |
| `MenuReadForeground`, `MenuPressForeground`, `WorkspaceUnfocusedForeground` | `#a8a8a8` | Read feed titles, toast body, pressed glyphs, unfocused-monitor workspace |
| `ModuleForeground`, `MenuForeground`, `MediaForeground`, `OSDForeground`, `ClockForeground`, `BatteryForeground`, `VolumeForeground`, `NixUpdateForeground` | `#e4e4e4` | Primary text and icons (paused media / muted OSD use it at ~40% alpha) |
| `WorkspaceActiveForeground` | `#f0f0f0` | Focused workspace semibold numeral |
| `MenuHoverForeground` | `#f5f5f5` | Brightened hover text on quiet rows |
| `DangerForeground` (aliases: `CPUCriticalForeground`, `BatteryCriticalForeground`, `NetworkDisconnectedForeground`, `RecordingForeground`, `NixUpdateCriticalForeground`, `AIUsageCriticalForeground`, `WorkspaceUrgentForeground`, `MenuCriticalForeground`, `MenuMeterCriticalText`, `NotifyUrgencyCritical`) | `#d88484` | Shared danger / critical tone |
| `MenuMeterCriticalFill` | `#b26363` | Softer critical fill for 6 px AI meters |
| `WarningForeground` (aliases: `NixUpdateWarningForeground`, `AIUsageWarningForeground`, `MenuMeterWarningText`, `MenuMeterWarningFill`) | `#cca86e` | Shared muted-amber warning tone (`AI >= 75%`, `nix 7–13d`) |
| `ActiveGreen`, `StatusActiveGreen`, `BatteryChargingForeground` | `#7da680` | Live status only: active AI account, charging battery, current Nix generation |
| `DiskSegmentColors` | `#7da680`, `#6f97b8`, `#c4a265`, `#9e82b0`, `#b77f89`, `#66a5a3` | Six categorical disk folder tones, largest first |
| `DiskOtherFill` | `#8a8f98` | Neutral used-space slice the folder scan cannot attribute |

**Monochrome selection rule:** active boxes (`MenuBoxActiveFill`), segmented cells (`MenuSegmentActiveFill` + neutral `MenuSegmentActiveAccent`), hovered feed marks and the Calendar today rail are all neutral. Green never marks a selection, a hover, or a completed control; it means a device or account is live right now.

## Geometry, Radii & Opacity

- **Bar**: `BarHeight = 28`, `FontSize = 12` (`Inter:weight=semibold` on modules, `regular` on inactive workspaces), `ModuleIconSize = 13` (`CaskaydiaCove Nerd Font:weight=semibold`), `ModuleTextGap = 14`, `ClockRightInset = 8`.
- **Card widths**: `BatteryMenuWidth = 216`, `TimerMenuWidth = 252`, `CPUMenuWidth = 280`, `DiskMenuWidth = 280`, `MemoryMenuWidth = 280`, `NixMenuWidth = 280`, `WifiMenuWidth` / `BluetoothMenuWidth` / `AIMenuWidth` / `GitHubMenuWidth` / `MediaMenuWidth` / `LayoutMenuWidth = 460`.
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
  - `settings.workspaceStyle` (`numbers` default, `pills`) keeps the same 16 px cell and hit test: focused `14×6` bright capsule, unfocused `10×6` outlined capsule, urgent `6 px` danger dot, `5 px` muted dot at rest. Focus morphs run `140 ms` on `OnFrame` with no timer at rest.
- **Timer card (`cmd/obar/timer_menu.go`)**: `TimerMenuWidth = 252`; one inline duration field, `Start`, and `Pomodoro · 25/5` on the idle page, then the fixed-width readout, phase line, meter, and `Pause` / `Resume` / `Cancel` (`Danger: true`, muted danger text on the neutral cell). Deadline-driven from `CLOCK_BOOTTIME`; no ticker while idle, paused, or awaiting the next focus.
- **Battery card (`cmd/obar/main.go`)**: `BatteryMenuWidth = 216`; live charge meter, `power profile` heading with the human profile name, icon-only segments, stacked text rows for unknown daemon profiles, and `60%` / `80%` / `100%` charge-limit segments. Green stays on charging/status; selection is neutral.
- **Disk card (`cmd/obar/disk_menu.go`)**: `DiskMenuWidth = 280`; one-line `used / total` + `<avail> free` header over a segmented root meter. `settings.diskPaths` supplies up to six folders sorted by size, colored in list order from `DiskSegmentColors` (six tones), with `DiskOtherFill` for unattributed used space and the dark track for free space. Tiny slices keep at least one visible pixel. An explicit `[]` hides the folders section and skips scanning.
- **Updates card (`cmd/obar/update_menu.go`)**: `NixMenuMaxHeight = 280`, pinned identity and `nixpkgs` date, conditional `rebuild pending`, and a scrolling generation list. Exact dates only; the bar module already carries the relative day age.
- **Card anchoring (`internal/menu/menu.go`, `cmd/obar/card_anchor.go`)**: Cards anchor by their module's layout section (`AnchorLeft` at `x=0`, `AnchorRight` at `W-cardW`, `AnchorCenter` centered). Exceptions: tray cards use `AnchorAt` (clicked icon's right edge); layout editor, wallpaper carousel, and notification history are always centered.
- **OSD (`internal/osd/osd.go`)**: `240×54` capsule, `OSDCapsuleRadiusValue()`, 1 px `MenuDivider` hairline, `156×6` track inset `18 px` + right-aligned percentage (`[0, 200]` volume, track capped at `100%`, warm amber `OSDAmplifiedForeground` above `100%` when unmuted), independent `osdPosition` (`auto`, `top`, `bottom`), `OSDHideDelay = 1300ms`, `OSDCoalesceDelay = 16ms`.
- **Notifications (`internal/notify/draw.go`)**: Right-aligned strip positioned by `notifyPosition` (`auto`, `top`, `bottom`), content-measured `200–340 px` wide, `NotifyCornerRadiusValue()`, 1 px `MenuDivider` border, critical-only `2 px` left accent clipped via `FillRoundRectSegment`, max 4 visible + `+N more` pill / 20 queued / 10 history.
- **Popup hygiene**: Only one card open at a time. Register new card pointers in `destroyBarMenus` (`cmd/obar/main.go`). Closing must release card-scoped resources (e.g., BlueZ agent, NM scan session, wallpaper picker memory).
