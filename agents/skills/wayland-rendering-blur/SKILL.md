---
name: wayland-rendering-blur
description: Guide for Wayland client locking, wl_shm LayerSurface lifecycle, ext_background_effect_v1 rounded blur regions, software canvas drawing, FreeType rendering, OSD, and notification strips.
---

# Wayland, Rendering & Blur Regions

## Wayland Locking & Dispatch (`internal/wl/client.go`)

- `go-wayland`'s `client.Context` is **not** goroutine-safe (`Register` and `WriteMsg` mutate its proxy map).
- Hold `Client.WlLock()` / `WlUnlock()` around every Wayland request, proxy lookup, and buffer state mutation.
- Keep `ctx.ReadMsg()` **outside** `WlLock` so blocking socket reads never deadlock handlers or main-loop invalidations; callbacks re-enter `WlLock` for their own writes.
- `Client.staleSurfaceEvent` drops pointer/keyboard `enter`/`leave` events referencing an already-destroyed `wl_surface` proxy so `go-wayland`'s unchecked type assertion cannot panic.

## `LayerSurface` & `wl_shm` Buffers (`internal/wl/surface.go`, `shm.go`)

- **Buffer allocation**: `NewShmBuffer` creates `MFD_CLOEXEC` memfd-backed ARGB8888 buffers (BGRA byte order on little-endian).
- **Double vs single buffering**: Surfaces that repaint while mapped (`obar`, `obar-menu`, `obar-osd`, `obar-notify`) **must** use `SingleBuffer: false`. A mapped surface keeps its committed buffer busy until `wl_buffer.release`; single buffering would stall in-place updates.
- **Safe buffer teardown**: Never unmap/destroy a busy buffer directly. `releaseBufferLocked` sets `buf.destroyWhenFree = true` and lets `bufferReleased` destroy it once the compositor releases it.
- **`Hide()` / `Show()` role-reset protocol**:
  - Unmapping a painted layer surface (`Attach(nil, 0, 0)` + `Commit()`) makes compositors discard its layer-shell role state.
  - `Hide()` clears `configured` when `painted` was true, sets `needsConfigure = true`, parks on `LayerBackground` (if `LayerShellVersion >= 2`), sets `ExclusiveZone = -1` (never `0`, which reserves the surface's height), empties the input region, calls `clearBlurLocked()`, and frees released buffers.
  - `Show()` re-sends full state (`resendLayerStateLocked`) and waits for the fresh `configure` before attaching a buffer.
- **Layer namespaces**:
  - `obar` (`LayerTop`, exclusive zone `28`)
  - `obar-menu` (`LayerTop`, popup card)
  - `obar-menu-catcher` (`LayerTop`, outside-click dismiss catcher — never blur)
  - `obar-drag-preview` (`LayerTop`, `InputNone` drag ghost — never blur)
  - `obar-osd` (`LayerOverlay`, exclusive zone `-1`, `InputNone`, `KeyboardNone`)
  - `obar-notify` (`LayerOverlay`, exclusive zone `-1`, toast-only `SetInputRects`, `KeyboardNone`)

## Compositor-Agnostic Blur (`ext_background_effect_v1`)

Bound optionally in `internal/wl/registry.go` (`Globals.BackgroundEffect`, bindings in `internal/wl/proto/backgroundeffect/`).

- **Empty region vs `NULL`**: Always return `nil`/empty from `BlurRegion` when a surface is opaque (`theme.SurfaceOpacity.Load() >= uint32(theme.SurfaceOpacityOpaque)`) or hidden. `LayerSurface` applies an explicit **empty** `wl_region` (never `NULL`, which would make compositors fall back to a whole-surface blur and frost transparent corners) and caches the last submitted region to skip redundant Wayland requests on unchanged repaints.
- **HiDPI rounding rule**: Round physical bounds inward to logical coordinates via `wl.InwardLogicalRect` (ceiling left/top, floor right/bottom), compute `wl.RoundedBlurRects(x, y, w, h, tl, tr, br, bl)` in logical pixels, then convert back with `wl.ScaleInputRectsInPlace` and `wl.ClipInputRects` so fractional animated offsets never round outward into transparent corners.
- **Per-surface contracts**:
  - `barBlurRegion` (`internal/bar/bar.go`): full strip when dimmed, `nil` when opaque.
  - `Menu.blurRegion` (`internal/menu/menu.go`): animated card/prompt plate clipped to the card rect with `cardCornerRadii`.
  - `osd.BlurRectsForSize` (`internal/osd/osd.go`): `240×54` capsule sharing `capsuleRect` with `osd.Draw` and `OSDCapsuleRadiusValue()` (`0` sharp default or `settings.borderRadius`).
  - `notify.toastBlurRects` (`internal/notify/draw.go`): per-toast rounded rects using the exact `drawState`/`drawTime` captured by `Draw`, clipped square at the sliding right edge so transparent strip padding is never frosted.

## Software Canvas & FreeType (`internal/render/`)

- **Translucent corner blending (`draw.go`)**: Always use `FillRoundRect` / `FillRoundRectCorners` / `FillRoundRectSegment` for rounded fills, and prefer `FillAndStrokeRoundRect` when painting a translucent rounded surface with a 1 px border (OSD capsule, notification toasts) so outer-edge coverage is resolved once without double-blending border and fill. `FillRoundRectSegment` splits each corner row into disjoint solid middle and 4×4 supersampled edge bands so translucent (`0.85`) pixels are never blended twice.
- **Borders & clipping**: Use `StrokeRoundRectCorners` for separate 1 px hairlines (expanding hidden edges under `SetClip` as in `drawCardBorder`), and `FillRoundRectSegment` for accents/rows inside rounded shells (e.g., critical toast left accent). Guard `int32` additions with `int64` clamping.
- **Text (`font.go`, `text.go`)**: All `FT_*` cgo calls serialize on `ftMu`. Use `render.Ellipsize` (true single-pass) and `render.EllipsizeMiddle` for rune-safe truncation — never slice UTF-8 strings by byte index without iterating runes.
