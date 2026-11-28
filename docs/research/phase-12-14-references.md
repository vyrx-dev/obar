# Phase 12-14 references

Fact-finding for the three later owner tasks: the wallpaper picker (Phase 12),
the icon/text toggle (Phase 14) and the workspace active-highlight polish
(Phase 10.11). Collected 2026-11-09 from the local Tide Island and Noctalia
clones, the live niri session and the installed fonts. No feature was implemented
for this note.

## Tide Island: wallpaper picker

File: `Tide-island/WallpaperPickerLayer.qml`.

- A 5-card horizontal carousel. The visible card slot is card width × 1.15, the
  preview aspect is 0.58, and the transition is 200 ms `OutCubic` on scale and
  opacity (lines 32-34, 566-575, 734-880).
- A 2.5 px `#60a5fa` border marks the selected card; the filename is drawn under
  the card. The picker has a search field, five visible cards and four cached
  cards.
- It scans jpg, jpeg, png, webp, gif, avif, tiff and bmp through an embedded
  Python script.
- It caches 640×360 q80 JPEGs under
  `~/.cache/quickshell/dynamic_island/wallpaper-picker`, keyed by
  path + mtime_ns + size + WxH + quality (lines 103-172).
- It applies with `awww img` (a swww fork), then optionally runs `wal`; it copies
  the chosen file to a target path first (lines 152-172).
- Tide Island is GPL-3.0 (`Tide-island/LICENSE`). Its picker code and assets must
  not be copied into obar. Only the published layout behaviour is reimplemented.

Obar keeps the carousel idea, not the implementation: no QML, no embedded Python,
no `awww`, no `wal`, and no blue selected border (the Phase 10 menu palette
applies instead).

## Live wallpaper state

- Wallpaper directory: `XDG_PICTURES_DIR` is unset in the environment,
  `xdg-user-dir PICTURES` prints `/home/vyrx/Pictures` and
  `~/.config/user-dirs.dirs` contains `XDG_PICTURES_DIR="/home/vyrx/Pictures"`, so
  the picker's primary directory resolves to `/home/vyrx/Pictures/Wallpapers`:
  446 files, 1.9 GB total. png 332, jpg 306, jpeg 5, webp 2. The largest file is
  `green-house.jpg` at 44.3 MB.
- `swaybg` exists at `/run/current-system/sw/bin/swaybg`.
- No swaybg, awww or hyprpaper process is running.
- Both outputs currently have a Noctalia background surface named
  `noctalia-wallpaper` in `niri msg layers`.
- Consequence: a swaybg wallpaper may be hidden under Noctalia's background or
  the two may fight. Phase 12 must verify visibility live and either stop/disable
  Noctalia's wallpaper layer or document the exact Noctalia setting. Do not kill
  Noctalia and do not claim the wallpaper works before the check.

## Wallpaper approach for obar

- Trigger: middle-click on empty bar background. Middle-click is one event, no
  timeout and no timer. It does not collide with the 200 ms / 4 px left-hold drag
  or with right-click, which the Phase 13 editor uses. Double-click would need a
  250-350 ms disambiguation window and a second timer, so it is rejected.
- Card: in-bar against the bar's inner edge, about 600×230, horizontal 5-card
  carousel, 16:9 previews, filename under each card, selected border, wheel and
  PageUp/PageDown paging. No scrollbar and no search in v1.
- Scan: incremental, cancellable, over `$XDG_PICTURES_DIR/Wallpapers` resolved
  from the environment variable, then `xdg-user-dir PICTURES` when present, then
  `~/.config/user-dirs.dirs`, then `~/Pictures`; if the primary is missing or
  empty, fall back to `$XDG_DATA_HOME/wallpapers` (default
  `~/.local/share/wallpapers`), `~/.local/share/wallpapers`,
  `/usr/share/wallpapers`, `/usr/share/backgrounds` and the `$XDG_DATA_DIRS`
  entries ending in `/backgrounds` or `/wallpapers`, keeping only existing
  directories, deduplicated by real path, no recursion. A repeatable
  `-wallpaper-dir <path>` replaces the list; no second config file and no
  `xdg-user-dirs` runtime package required. Extensions jpg, jpeg, png, webp, gif,
  avif, tiff, bmp; regular files only; no symlinks; reject over 50 MP; no EXIF
  orientation in v1.
- Thumbnails: lazy for the visible page only. Decode with Go stdlib plus
  `x/image/webp` and `x/image/bmp` (already in the module), scale with
  `x/image/draw`, cache q80 JPEGs under `$XDG_CACHE_HOME/obar/wallpapers/`,
  keyed by path + mtime + size + WxH.
- Apply: `swaybg`, the owner's explicit choice over Noctalia and `swww`. swaybg
  has no IPC, so keep one child per output and kill/restart
  `swaybg -o <connector> -i <path> -m fill`. Apply to the output the picker
  opened on, plus an "all outputs" row. Failure shows one error row and logs
  once; it never takes the bar down.
- Decode gap: Go has no AVIF decoder in the standard library and this plan adds
  only webp and bmp, so an avif file may be skipped or fail to decode. This is a
  known v1 gap, not a claim of AVIF support.
- Orientation gap: v1 does not read EXIF orientation, so a rotated photo may draw
  sideways. Parsing the 4-byte orientation tag is a later option.

## Tide Island: icon glyphs

File: `Tide-island/qml/island/IslandSystemState.qml`, lines 34-47. Wi-Fi glyph
from `Tide-island/qml/island/ControlCenterLayer.qml`, line 117.

| Meaning | Codepoint | Nerd Font name |
|---|---|---|
| cpu | `U+F035B` | nf-md-memory |
| ram | `U+F061A` | nf-md-chip |
| storage | `U+F1C0` | nf-fa-database |
| volume | `U+F057E` | nf-md-volume_high |
| mute | `U+F075F` | nf-md-volume_mute |
| charging | `U+F0E7` | nf-fa-flash |
| battery | `U+F244` | nf-fa-battery_empty |
| wifi | `U+F1EB` | nf-fa-wifi |

Noctalia alternatives are Tabler glyphs: cpu `U+EF8E`, server `U+EB1F`, database
`U+EA88`, battery-4 `U+EA32`, battery-charging `U+EA33`, volume `U+EB51`, wifi
`U+EB52` (MIT; `Noctalia/CREDITS.md`).

The proposed obar set through the existing CaskaydiaCove Nerd Font fallback:

| Module | Codepoint | Notes |
|---|---|---|
| cpu | `U+F061A` | chip, matches Tide's ram glyph |
| memory | `U+F035B` | memory, matches Tide's cpu glyph |
| disk | `U+F1C0` | database, Tide's storage glyph |
| wifi | `U+F1EB` | wifi |
| volume | `U+F057E` | volume high |
| mute | `U+F075F` | mute variant |
| battery | `U+F244` | battery empty |
| charging | `U+F0E7` | flash, Tide's charging glyph |

Notes:

- The labels above are semantic; the exact codepoint in the installed font must
  be verified with FreeType/fontconfig before implementation.
- Draw with the same fallback and 12 px size as `❄`, centre by measure, and
  recompute the 14 px gap. No rasteriser, asset or new dependency is added.
- Font licences: CaskaydiaCove Nerd Font is OFL-1.1; Tabler icons are MIT.
- The layout ids in `layout.json` are `cpu`, `memory`, `disk`, `wifi`, `volume`
  and `battery`; the displayed text stays `cpu`, `mem`, `disk`, `wifi`, `vol`,
  `bat`.

## Current bar and input facts

- `internal/bar/bar.go` has one combined module box plus separate battery,
  volume, recording and media boxes (around lines 50-62, 300-322 and 383-407).
  Six per-module boxes for cpu, memory, disk, wifi, volume and battery do not
  exist yet.
- The right-side chain is already a no-drag region; module presses act on press.
  The icon toggle must keep both properties.
- Left-hold on empty background drags the bar; right-click on empty background is
  reserved for the Phase 13 layout editor. Middle-click on empty background
  becomes the Phase 12 wallpaper trigger. Middle-click inside the six module
  boxes becomes the Phase 14 icon/text toggle. Everywhere else middle-click does
  nothing.
- The one config file is `${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json`.
  `settings.mediaPlayer` (Phase 10.4) and `settings.textModules` (Phase 14) live
  in it; the AI usage module adds no key. No second config file is added.

## Workspace motion

- Noctalia animates a workspace pill's width and opacity over 200 ms
  `EaseOutCubic` on a structural change. The active pill is 2.2× the inactive
  width (`workspaces_widget.cpp` lines 38, 786-799 and 1041-1055; header
  183-184).
- Tide slides a workspace label over 300 ms `InOutQuad`
  (`qml/island/WorkspaceLayer.qml` lines 44-54).
- Obar today draws a fixed 16 px cell with a full-height `#333333` block
  (`internal/modules/workspaces.go` lines 17-38; `internal/theme` lines 7 and
  38). `internal/render` has no easing helpers. niri coalesces workspace bursts
  (`internal/niri/niri.go` lines 184-188), so the animation must not queue one
  run per event.
- Options:
  1. Static 16→20 px active block. Zero animation cost, safest; shifts the
     neighbouring cells and the media centre.
  2. Width 16→20 px plus label opacity over 140 ms `EaseOutCubic` on a switch.
     Shifts the layout on every switch.
  3. Opacity 0.6→1.0 over 120 ms `EaseOutCubic` plus a 1 px horizontal settle.
     No layout shift, cheapest animated option.
- Chosen default: option 3. Fallback: option 1 if the performance ledger must
  not move. Never animate while idle or on every niri burst.

## Licensing summary

- Tide Island: GPL-3.0. Reimplement behaviour only; no code or assets are copied.
- Noctalia: MIT. Any adapted code needs its notice.
- Tabler icons: MIT. Not used by the proposed icon set.
- CaskaydiaCove Nerd Font: OFL-1.1. Already a runtime font dependency.
