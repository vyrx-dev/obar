---
name: ui-cards-theme
description: Visual design tokens, cool-charcoal palette, corner radii, spacing rhythm, motion curves, card anchoring, and workspace/OSD/toast styling in internal/theme and internal/menu.
---

# UI, Cards & Theme Tokens

All visual constants live in `internal/theme/theme.go`. Never introduce one-off colors, radii, paddings, or durations in individual menus or modules.

## Cool-Charcoal Palette (`internal/theme/theme.go`)

| Token(s) | Hex | Role |
|---|---|---|
| `BarBackground`, `MenuBackground`, `OSDCapsuleBackground` | `#141518` | Base surface for bar, cards, OSD, and toasts (takes `WithSurfaceOpacity`) |
| `MenuPromptBackground` | `#191b20` | Compact password prompt / confirmation sub-card |
| `MenuPanelBackground`, `MenuBoxFill`, `WorkspaceUnfocusedBackground` | `#1c1e24` | Raised inner panels (audio split/app boxes, AI account boxes) and unfocused-monitor active workspace |
| `MenuArtPlaceholder` | `#22252d` | Missing media cover placeholder |
| `MenuHoverBackground` | `#242730` | Row / toast / control hover fill |
| `MenuDivider` | `#2a2d36` | 1 px hairline borders and dividers |
| `MenuSelectedBackground`, `WorkspaceActiveBackground`, `OSDTrackBackground` | `#2e323d` | Selected row, focused workspace block, OSD/slider/meter track |
| `LayoutCheckboxBorder`, `MenuScrollThumb`, `MenuArtGlyph`, `TrayPlaceholderForeground` | `#555a66` | Subtle chrome strokes and placeholders |
| `WorkspaceInactiveForeground`, `MenuDimForeground`, `BluetoothOffForeground`, `GitHubZeroForeground` | `#606573` | Inactive workspaces, disabled rows, off/zero states |
| `MenuSecondaryForeground` | `#8e93a0` | Secondary metadata, subtitles, weekday headers |
| `MenuReadForeground`, `MenuPressForeground`, `NotifyBodyForeground` | `#a3a8b5` | Read feed titles, toast body text, pressed transport glyphs |
| `WorkspaceUnfocusedForeground` | `#a6acba` | Active workspace numeral on an unfocused monitor |
| `ModuleForeground`, `MenuForeground`, `MediaForeground`, `OSDForeground`, `ClockForeground`, `BatteryForeground`, `VolumeForeground`, `NixUpdateForeground` | `#e0e2e8` | Primary text and icons (paused media / muted OSD use `#e0e2e8` at `0x66` / ~40% alpha) |
| `WorkspaceActiveForeground` | `#e8eaf0` | Focused workspace semibold numeral |
| `MenuHoverForeground` | `#f2f4f8` | Brightened hover text on quiet audio rows |
| `DangerForeground` (aliases: `CPUCriticalForeground`, `BatteryCriticalForeground`, `NetworkDisconnectedForeground`, `RecordingForeground`, `NixUpdateCriticalForeground`, `AIUsageCriticalForeground`, `WorkspaceUrgentForeground`, `MenuCriticalForeground`, `MenuMeterCriticalText`, `NotifyUrgencyCritical`) | `#d88484` | Shared danger/critical tone |
| `MenuMeterCriticalFill` | `#b26363` | Softer critical fill for 6 px AI meters |
| `WarningForeground` (aliases: `NixUpdateWarningForeground`, `AIUsageWarningForeground`, `MenuMeterWarningText`, `MenuMeterWarningFill`) | `#cca86e` | Shared muted-amber warning tone (`AI >= 75%`, `nix 7–13d`) |
| `ActiveGreen` (`StatusActiveGreen`) | `#7da680` | Active AI account dot (never neon) |
| `BatteryChargingForeground` | `#89abc2` | Charging battery state (critical `<= 10%` overrides charging) |

## Geometry, Radii & Opacity

- **Bar**: `BarHeight = 28`, `FontSize = 12` (`Inter:weight=semibold` on modules, `regular` on inactive workspaces), `ModuleIconSize = 13` (`CaskaydiaCove Nerd Font:weight=semibold`), `ModuleTextGap = 14`, `ClockRightInset = 8`.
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
- **Card anchoring (`internal/menu/menu.go`, `cmd/obar/card_anchor.go`)**: Cards anchor by their module's layout section (`AnchorLeft` at `x=0`, `AnchorRight` at `W-cardW`, `AnchorCenter` centered). Exceptions: tray cards use `AnchorAt` (clicked icon's right edge); layout editor, wallpaper carousel, and notification history are always centered.
- **OSD (`internal/osd/osd.go`)**: `240×54` capsule, `OSDCapsuleRadiusValue()`, 1 px `MenuDivider` hairline, `156×6` track inset `18 px` + right-aligned percentage (`[0, 200]` volume, track capped at `100%`, warm amber `OSDAmplifiedForeground` above `100%` when unmuted), independent `osdPosition` (`auto`, `top`, `bottom`), `OSDHideDelay = 1300ms`, `OSDCoalesceDelay = 16ms`.
- **Notifications (`internal/notify/draw.go`)**: Right-aligned strip positioned by `notifyPosition` (`auto`, `top`, `bottom`), content-measured `200–340 px` wide, `NotifyCornerRadiusValue()`, 1 px `MenuDivider` border, critical-only `2 px` left accent clipped via `FillRoundRectSegment`, max 4 visible + `+N more` pill / 20 queued / 10 history.
- **Popup hygiene**: Only one card open at a time. Register new card pointers in `destroyBarMenus` (`cmd/obar/main.go`). Closing must release card-scoped resources (e.g., BlueZ agent, NM scan session, wallpaper picker memory).
