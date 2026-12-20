---
name: adding-modules
description: Guide for adding or modifying OBAR bar modules, hit boxes, layout slots, icon/text toggles, and card wiring across internal/modules, internal/settings, internal/bar, and cmd/obar.
---

# Adding & Modifying Bar Modules

OBAR has no runtime plugin system. Every bar module is compiled in and wired across four packages: `internal/modules`, `internal/settings`, `internal/bar`, and `cmd/obar`.

## End-to-End Wiring Checklist

### 1. Renderer (`internal/modules/<name>.go`)
- One file per module. Follow the shared right-aligned contract: accept `(canvas *render.Canvas, faces *render.FaceSet, scale, nextLeft int32, ...)` and return `(left, right int32)` of the drawn ink.
- Use shared helpers in `internal/modules/text.go`:
  - `drawRightAlignedModule` for text-only labels.
  - `drawRightAlignedIconModule` / `drawRightAlignedIconModuleColours` for `13 px` Nerd Font glyph + `4 px` ink gap (`iconValueGap`) + `12 px` value.
  - `hasModuleIcon(faces, rune)` checks glyph coverage, logs once per missing codepoint via `missingIconOnce`, and falls back to the text label.
- Accept `modules.Mode` (`ModeIcon` / `ModeText`) if the module supports middle-click icon ↔ text toggling.
- Return `(0, 0)` when hidden so the section layout closes the gap cleanly.
- Measure gaps from icon/text ink using `theme.ModuleTextGap` (`14 px`), never fixed boxes.

### 2. Schema & Persistence (`internal/settings/settings.go`)
- Add the lowercase ID to `ModuleIDs`, `DefaultModules()`, and `defaultSection(id)`.
- `normalizeModules` automatically migrates existing `layout.json` files by appending missing known IDs enabled at the end of their default section without clobbering user edits.
- If the module supports icon ↔ text toggling, add its ID to `TextModuleIDs` in canonical bar order.
- Do **not** add new config files or unnecessary `settings.*` keys.

### 3. Bar Layout & Hit Boxes (`internal/bar/bar.go`)
- Add the enum constant to `ModuleID` in the exact same order as `settings.ModuleIDs` (before `NumModules`); `bar` reuses `settings.ModuleIDs` directly as the single ID catalogue.
- Add the backend client or getter closure to `bar.Clients` and `Bar`.
- Sample all data once per frame in `Bar.snapshot(scale)` into `moduleSnapshot` so measurement (`measureCanvas`) and drawing observe identical state.
- Handle drawing in `moduleDraw.drawAtNextLeft` (or special-case in `drawSection` only if the module has non-standard placement like `workspaces`, `media`, `tray`, or `clock`).
- Hit boxes are stored per `ModuleID` in `Bar.boxes[id]` (`atomic.Int64` via `packBox`/`unpackBox`), updated on every frame:
  - `Bar.DragAllowed(x, y)` automatically iterates all `b.boxes[id]` plus `b.moduleBox` and `b.TrayContains`, so any drawn module box is automatically excluded from top/bottom bar drags and empty-bar gestures.
  - Add a public hit helper (`<Name>Contains(x, y int32) bool`) if `cmd/obar` needs to route clicks to it.

### 4. Event Loop & Input Routing (`cmd/obar/`)
- Add the new target to `clickTarget` in `cmd/obar/text_toggle.go`.
- If middle-click toggles icon ↔ text, add a case to `textToggleTarget(target, button)` (only `wl.BtnMiddle` triggers text toggle; never hijack empty-background middle-click, which opens the wallpaper picker).
- Wire pointer press/wheel handlers in `cmd/obar/main.go`.
- If the module opens a card:
  - Use section-based anchoring (`moduleCardAnchor` / `cardAnchor` in `cmd/obar/card_anchor.go`).
  - Register it in `destroyBarMenus` (`cmd/obar/main.go`) so output removal/teardown cleans it up.
  - Add it to `cardAction` and `cardCommands` in `cmd/obar/commands.go` (the single source of truth for aliases and descriptions) so `obar --menu <name>` works.

## Event & Performance Invariants

- **No per-module polling timers**: Prefer D-Bus signals (`godbus/dbus/v5`), inotify, or `poll(2)`. If periodic sampling is unavoidable, ride the shared `internal/system` ticker (2 s fast cadence, 30 s disk-only cadence, or deadline-aware `WakeAt` scheduling for slow consumers).
- **Skip unchanged repaints**: Follow the `systemDisplayFrom` pattern in `cmd/obar/main.go` — compare the rendered display state before calling `invalidateAll()` so idle ticks do zero Wayland commits.
- **Graceful failure**: If an optional tool/service is absent (e.g., `gh`, `ai-usagebar`, BlueZ, `$NIRI_SOCKET`), hide the module or render a placeholder (`--` / `?`) and log once with `sync.Once` or `sync.Map`.
- **Keep `internal/bar/layout_test.go` and `internal/settings/settings_test.go` updated** when `ModuleIDs` or `TextModuleIDs` changes.
