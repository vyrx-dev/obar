# Go feasibility for Obar

Phase 0, Step A, task `go-feasibility`. Research date: 2026-11-08.

Question: is a Go Wayland bar practical, and at what custom-code cost?

All API names below were checked against cloned source. Runtime checks were made on
the owner's session: **niri 26.04** (Smithay compositor, two outputs `HDMI-A-1` and
`eDP-1`), Go **1.26.10**, nixpkgs GTK **4.22.4**, gtk4-layer-shell **1.3.0**,
FreeType **2.14.3**. No repository files were changed except this report.

Short answer: **both candidates are practical, but they are different projects.**

- The GTK4 route gives layer-shell, shaped text, widgets, popovers and animation for
  roughly 3-5k lines of our own code. Its cost is build weight and memory.
- The pure-Go route gives a much smaller runtime (12.4 MB RSS, 6.8 MB binary,
  12 shared libraries measured from a real Go bar) but requires us to own the
  Wayland plumbing, renderer, layout, hit testing, menus and animations. Expect
  8-12k lines. The core library is archived and has a real wire-format bug.
- If "lighter than Waybar" is a hard requirement, pure Go is the honest choice.
  If time-to-working-menus and maintainability by strangers dominate, GTK4 wins.

---

## 1. Comparison table

| | A. gotk4 + gtk4-layer-shell | B. go-wayland + custom renderer | C. lys-ui (briefly) |
|---|---|---|---|
| Repo | `github.com/diamondburned/gotk4`, `github.com/diamondburned/gotk4-layer-shell` | `github.com/rajveermalviya/go-wayland` | `github.com/stubbedev/lys-ui` |
| Last commit | gotk4 `a6ab0d7`, 2026-09-04; binding `6efa9f6`, 2024-01-09 | `0ad78d1`, 2023-01-30 | `c171923`, 2026-11-08 |
| Maintained (≤12 months)? | gotk4 yes; layer-shell binding **no** (2.8 years) | **no, archived**; a small fork fixes the wire bug (2025-08-21) | brand new, one day old |
| Latest tag | gotk4 `v0.4.1` (2026-08-09); binding none (`v0.0.0-20240109211357-6efa9f6dc438`) | none | `v0.2.18` |
| Layer-shell | yes: `gtk4layershell.InitForWindow`, `SetAnchor`, `SetExclusiveZone`, `SetKeyboardMode`, `SetNamespace`, `SetLayer`, `SetMargin` | yes, but protocol is not in the library: generated `zwlr_layer_shell_v1` (wlbar: 751 lines) + `LayerSurface.SetAnchor/SetSize/SetExclusiveZone/SetMargin/SetKeyboardInteractivity` | yes: `(*app.Application).NewBar`, `NewLayer` |
| Text | GTK/Pango: shaping, fontconfig fallback, ellipsis, CSS fonts | custom: FreeType cgo (wlbar) or go-text + own raster/atlas; wlbar does **no** shaping | own toolkit; bundled typesetting port; 245k-line dependency |
| Popups | GTK popovers handled by gtk4-layer-shell; or second layer window | second layer surface (wlbar `NewPopupSurface`) or xdg_popup | its own layer windows |
| Animation | `Widget.AddTickCallback` + `gdk.FrameClock`, `Revealer`, `glib.TimeoutAdd` | own frame callbacks (`wl_surface.Frame`) + easing | own event loop |
| Build | CGO, pkg-config, GTK4 + gtk4-layer-shell + gobject-introspection; **9m52s cold**, 18.0 MB, 108 libs | CGO only for FreeType (optional with pure-Go raster); **6.4s cold**, 6.8 MB, 12 libs | Go 1.27.3 required (not installed), 245k lines |
| Idle RSS, one sample | 140.5 MB default (Vulkan); 54.3 MB `GSK_RENDERER=cairo` | **12.4 MB** (full wlbar, two outputs) | not run |
| Our hand-written code | ~3-5k lines | ~8-12k lines | little UI code, but huge unproven dependency |
| Main risk | stale Go binding; GTK memory/build weight; tray/dbusmenu still hand-written | archived core, wire bug, no UI toolkit; 2-3x code and long maintenance | too new/unproven; requires future Go |

RSS values above are `ps -o rss` samples, not PSS; they include shared library and
driver mappings. Use the project's Step C measurement script before treating them
as final.

Reference implementation of route B: **`codeberg.org/vighd/wlbar` v1.5.1**
(MIT, published 2026-06-19). It is a real, working, dependency-light Go bar and was
built and run during this research. It is an application, not an importable library
(all packages are `internal/`).

---

## 2. Candidate A: gotk4 + gtk4-layer-shell

### 2.1 Repos and maintenance

| Item | Value |
|---|---|
| gotk4 | https://github.com/diamondburned/gotk4 |
| commit | `a6ab0d7b121ff78e28bb20695f0e97fcd0c316cd`, 2026-09-04 |
| tag | `v0.4.1`, published 2026-08-09 |
| licence | `pkg/` is MPL-2.0; generator `gir/` is AGPL-3.0 but generated code is not AGPL (README) |
| binding | https://github.com/diamondburned/gotk4-layer-shell |
| commit | `6efa9f6dc438e10869f9ef0b8f7b5197e585bac1`, 2024-01-09 |
| tags | none; pseudo-version `v0.0.0-20240109211357-6efa9f6dc438` |
| stars / forks | 1 star, no maintained fork (GitHub API forks: `yedbie`, `brotholo`, both last pushed 2024 or earlier) |
| binding licence | `pkg/LICENSE` is MPL-2.0 |
| C library | https://github.com/wmww/gtk4-layer-shell, commit `69ad9a0`, 2026-10-16, nixpkgs 1.3.0, MIT |

The binding is stale but thin. It is generated code over the C API and the C API has
been stable. It compiled unchanged against gotk4 `v0.4.1` and GTK `4.22.4` (verified).

### 2.2 Compile proof

`/tmp/obar-research/spike` contains a 30-line application using
`gtk.NewApplication`, `gtk.NewApplicationWindow`, `gtk.NewLabel`, and
`gtk4layershell.InitForWindow`. It was built with:

```sh
nix-shell -p gtk4 gtk4-layer-shell gtk4-layer-shell.dev pkg-config gcc gobject-introspection \
  --run 'cd /tmp/obar-research/spike && go build -o spike .'
```

Result: success (only cgo `free` warnings), **17,994,608 bytes**, **108 `ldd` entries**.
A cold build after `go clean -cache` took **9m51.9s**. The gtk4-layer-shell nixpkgs
package uses split outputs; `nix shell` exposes only the runtime output, while
`nix-shell -p` includes the dev output and its `.pc` file. Use `nix-shell -p` or a
devShell with `gtk4-layer-shell.dev` (details in §5).

### 2.3 Layer-shell API (exact names)

Package: `github.com/diamondburned/gotk4-layer-shell/pkg/gtk4layershell`
(file `pkg/gtk4layershell/gtk4-layer-shell.go`):

| Need | Function | Line |
|---|---|---|
| create layer surface on a window | `func InitForWindow(window *gtk.Window)` | 439 |
| check support | `func IsSupported() bool` | 481 |
| anchor to edge | `func SetAnchor(window *gtk.Window, edge Edge, anchorToEdge bool)` | 511 |
| exclusive zone | `func SetExclusiveZone(window *gtk.Window, exclusiveZone int)` | 541 |
| automatic exclusive zone | `func AutoExclusiveZoneEnable(window *gtk.Window)` | 136 |
| keyboard interactivity | `func SetKeyboardMode(window *gtk.Window, mode KeyboardMode)` | 563 |
| layer | `func SetLayer(window *gtk.Window, layer Layer)` | 588 |
| margin | `func SetMargin(window *gtk.Window, edge Edge, marginSize int)` | 612 |
| output | `func SetMonitor(window *gtk.Window, monitor *gdk.Monitor)` | 639 |
| namespace | `func SetNamespace(window *gtk.Window, nameSpace string)` | 665 |
| protocol version | `func GetProtocolVersion() uint` | 420 |

Constants: `LayerShellEdgeTop/Bottom/Left/Right`,
`LayerShellLayerBackground/Bottom/Top/Overlay`,
`LayerShellKeyboardModeNone/Exclusive/OnDemand`.

The generated function is a direct wrapper, for example `SetNamespace` calls
`C.gtk_layer_set_namespace` at line 673; the `#cgo` line is
`#cgo pkg-config: gtk4-layer-shell-0 gtk4` (line 7).

Width and height: layer-shell uses `set_size(width, height)` where width `0` with
both left and right anchors means "stretch". In GTK the equivalent setup is
`win.SetDefaultSize(0, barHeight)` plus `SetAnchor(..., Left/Right/Top, true)`;
the C library turns that into a full-width surface. A second window with
`InitForWindow`, `SetAnchor(Top|Left)`, `SetExclusiveZone(-1)` and `SetMargin`
is the separate-panel approach. This is the same pattern wlbar uses (§3.4).

Runtime status (verified): the second spike calls `Window.Present()` and prints
`supported: true layerwindow: true`; `niri msg layers` then shows
`Namespace: "obar"` and `Keyboard interactivity: none`. So the full path
`NewApplicationWindow -> InitForWindow -> SetAnchor/SetExclusiveZone/SetNamespace -> Present`
works on niri. The 28 px height, full width and exclusive zone were not visually
measured; the spike must screenshot and measure them before claiming a visual match.

### 2.4 Popups and placement

Two options, both real:

1. **GTK popover.** `gtk.Popover` is a GTK widget with:
   - `func NewPopover() *Popover` (gtk.go:93692)
   - `func (popover *Popover) SetParent(parent Widgetter)` via `Widget.SetParent` (137124), or `Widget` parent support
   - `func (popover *Popover) Popup()` (93927), `Popdown()` (93917), `Present()` (93943)
   - `func (popover *Popover) SetPointingTo(rect *gdk.Rectangle)` (94114)
   - `func (popover *Popover) SetPosition(position PositionType)` (94139)
   - `func (popover *Popover) SetAutohide(autohide bool)` (93964)
   - `func (popover *Popover) SetChild(child Widgetter)` (94005)
   The C library header (`include/gtk4-layer-shell.h:16`) states that it "supports
   GTK popups and popovers". This is the cheapest menu path: GTK positions the
   popover relative to the module widget, and gtk4-layer-shell supplies the
   Wayland surface. Not separately runtime-tested here.

2. **Second layer window.** For a panel that must be positioned exactly:
   `gtk.NewWindow()`, `InitForWindow`, `SetAnchor(Top|Left)`,
   `SetExclusiveZone(-1)`, `SetMargin(top, 0, 0, left)`, `SetDefaultSize(w, h)`,
   `Present()`. To compute `left`/`top` from a module:
   `func (widget *Widget) ComputeBounds(target Widgetter) (*graphene.Rect, bool)`
   (gtk.go:133254), `func (srcWidget *Widget) TranslateCoordinates(dest Widgetter, srcX, srcY float64) (destX, destY float64, ok bool)` (137524),
   `AllocatedWidth()` (133684), `AllocatedHeight()` (133657).

Moving/resizing: `Window.SetDefaultSize` (139673), `Window.SetDecorated(false)`
(139627), `Widget.SetMargin*` (136962-137013), `Widget.SetOpacity` (137076).
GTK handles output scale; no manual HiDPI buffer math.

### 2.5 Text, shapes and images

Text is the strongest part of this route:

- `gtk.NewLabel(str)` (78021), `Label.SetText` (79118), `SetMarkup` (78937),
  `SetEllipsize(pango.EllipsizeMode)` (78815), `SetMaxWidthChars` (78982),
  `SetUseMarkup` (79161).
- Pango attributes: `pango.NewAttrList()` (13338), `pango.NewAttrScale` (3364),
  `pango.NewAttrWeight` (3737), `pango.EllipsizeModeEnd` (934).
- Pango is HarfBuzz-backed: shaping, kerning, ligatures, bidi, fontconfig fallback,
  and colour emoji are handled by the GTK stack. We do not write a shaper.
- Font family/size/weight are set once in CSS; all modules inherit them.

Rounded rectangles and paths:

- CSS: `gtk.NewCSSProvider` / `gtk.CSSProvider.LoadFromString` (49809),
  `gtk.StyleContextAddProviderForDisplay(display, provider, priority)` (113455),
  `Widget.AddCSSClass` (133052). A `border-radius` + `background-color` rule gives
  the workspace block and any rounded pill without custom drawing.
- Custom paths: `gtk.DrawingArea.SetDrawFunc(func(area *DrawingArea, cr *cairo.Context, width, height int))`
  (52002), with the `github.com/diamondburned/gotk4/pkg/cairo` package. This exposes
  arcs, paths, fills and image surfaces.

Images and tray icons:

- `gtk.Picture.NewForFilename` (92909), `NewForPixbuf` (92975),
  `NewForPaintable` (92940), `Picture.SetContentFit` (93270).
- SNI `IconPixmap` bytes can be wrapped with
  `gdkpixbuf.NewPixbufFromBytes(data, colorspace, hasAlpha, bits, width, height, rowstride)`
  (pkg/gdkpixbuf/v2/gdkpixbuf.go:634) and passed to `NewForPixbuf`.

### 2.6 Animation

- `func (widget *Widget) AddTickCallback(callback TickCallback) uint` (133120),
  `type TickCallback func(widget Widgetter, frameClock gdk.FrameClocker) bool`.
- `gdk.FrameClock.FrameTime() int64` (gdk.go:15752) gives the frame time in
  microseconds; this is the vsync-aligned animation clock.
- `glib.TimeoutAdd(ms uint, f interface{}) SourceHandle` (glib.go:33793) for simple
  timers; `glib.IdleAdd` for marshalling D-Bus events onto the GTK main loop.
- `gtk.Revealer`: `SetRevealChild` (101327), `SetTransitionDuration` (101346),
  `SetTransitionType` (101366) gives a built-in slide/fade; easing is GTK's, not
  custom.
- `Widget.SetOpacity` (137076) for fades.

A 200 ms ease-out grow needs ~30-50 lines around `AddTickCallback`; no animation
framework required.

### 2.7 D-Bus and tray reality

The GTK route does **not** provide MPRIS, UPower, NetworkManager, SNI or dbusmenu.
All of that is the same hand-written `godbus` code as route B (§4). GTK gives us
widgets for menus, but the dbusmenu tree still has to be parsed and rendered.

### 2.8 What we would hand-write

| Piece | Rough lines | Files |
|---|---|---|
| bar window, layout, CSS, workspace blocks | 600-1,200 | 3-6 |
| one file per module (clock, cpu, mem, disk, wifi, vol, bat, nix, media) | 1,200-2,000 | 9-12 |
| D-Bus helpers, MPRIS, UPower, NetworkManager, power profiles | 800-1,200 | 4-6 |
| popovers/menus, outside-click/Escape, 200 ms animation | 500-900 | 3-5 |
| SNI host + watcher + dbusmenu rendering | 600-1,000 | 3-5 |
| **Total** | **~3,700-6,300** | **22-34** |

This is the lowest-code route because GTK supplies text shaping, layout, widgets,
input handling, accessibility and HiDPI.

### 2.9 Build requirements (NixOS) and cross-distro

NixOS dev shell inputs:

```nix
buildInputs = with pkgs; [
  go
  gtk4
  gtk4-layer-shell        # runtime .so
  gtk4-layer-shell.dev    # headers + gtk4-layer-shell-0.pc
  pkg-config
  gobject-introspection   # gobject-introspection-1.0.pc, required by gotk4
  gcc
];
```

`CGO_ENABLED=1`. pkg-config names: `gtk4`, `gtk4-layer-shell-0`,
`gobject-introspection-1.0`. Nix split outputs matter: `nix shell
nixpkgs#gtk4-layer-shell` exposes only the runtime output, so add
`nixpkgs#gtk4-layer-shell.dev` (or use `nix-shell -p`, which includes the dev
output automatically). Without `gobject-introspection`, gotk4's `glib` package
fails at `Package gobject-introspection-1.0 was not found`.

Commands:

```sh
go build ./cmd/obar
go run ./cmd/obar
```

Cross-distro: Debian/Ubuntu need `libgtk-4-dev`, `libgtk4-layer-shell-dev`,
`libgirepository1.0-dev`, `pkg-config`, `gcc`; Arch needs `gtk4`,
`gtk4-layer-shell`, `go`; Fedora needs `gtk4-devel`, `gtk4-layer-shell-devel`,
`gobject-introspection-devel`. Debian trixie ships gtk4-layer-shell 1.0.4 while
nixpkgs has 1.3.0, so API/version drift is possible. CGO means no single static
binary and a glibc/musl split; a Nix package is the cleanest distribution.

### 2.10 Risks

- **Stale binding.** `gotk4-layer-shell` has had no commit since 2024-01-09, one
  star, and no maintained fork. It compiled today, but a future GTK 4.x or gotk4
  change could break it. Mitigation: vendor the 676-line generated file, or
  regenerate from the GIR with gotk4's generator (the C library installs
  `Gtk4LayerShell-1.0.gir`).
- **Memory.** Measured 140.5 MB with the default Vulkan renderer and 54.3 MB with
  `GSK_RENDERER=cairo` for a one-label GTK process. A real bar will be at least
  this; it will not beat Waybar on memory. The spike must measure 60 s idle RSS
  with the real bar and the chosen renderer.
- **Build weight.** 9m52s cold build, 18 MB binary, 108 shared libraries. This is
  a real cost for a "few dependencies" project.
- **Theme leakage.** GTK loads the user's `gtk.css` and theme; our CSS must reset
  font, background, borders, padding and focus rings explicitly.
- **Popover behaviour** is delegated to gtk4-layer-shell; it is advertised, but
  must be tested on niri and on a wlroots compositor before committing to it.
- **Licence.** `gotk4/pkg` and the layer-shell binding package are MPL-2.0, not
  MIT. MPL is file-level copyleft and is compatible with an MIT project as a
  dependency, but the distributed source must include the MPL files. If the owner
  wants a pure MIT tree, this matters.
- **GNOME.** No layer-shell on GNOME; same limitation for every candidate.

---

## 3. Candidate B: pure Go Wayland client + custom renderer

### 3.1 Repos and maintenance

| Item | Value |
|---|---|
| library | https://github.com/rajveermalviya/go-wayland |
| commit | `0ad78d1310b2c9fc34a6ebdc7643d65fd62288c6`, 2023-01-30 |
| tags | none |
| status | **archived** (GitHub API `archived: true`), 135 stars |
| module path | `github.com/rajveermalviya/go-wayland/wayland` |
| protocol generator | `cmd/go-wayland-scanner/scanner.go`, flags `-i` XML, `-o` output, `-pkg`, `-prefix`, `-suffix` |
| maintained fork | https://github.com/MatthiasKunnen/go-wayland, `412de80`, 2025-08-21, fixes `PutString`; 8 stars, not archived |
| reference app | `codeberg.org/vighd/wlbar` v1.5.1, MIT, published 2026-06-19 |

`go-wayland` ships core Wayland, xdg-shell, viewporter, fractional-scale and many
staging protocols, but **no `zwlr_layer_shell_v1`**. The layer-shell protocol must
be generated from its XML and committed (wlbar's generated file is 751 lines).

### 3.2 The wire-format bug (verified, not folklore)

`wayland/client/request.go:31`:

```go
func PutString(dst []byte, v string, l int) {
	PutUint32(dst[:4], uint32(l))
	copy(dst[4:], []byte(v))
}
```

`Registry.Bind` computes `ifaceLen := PaddedLen(len(iface) + 1)` and passes that as
the string length (`client.go:299-306`). Wayland requires the length field to be
`len(string)+1` including the NUL, **not** the padded length. On niri 26.04 a
minimal program did this:

```text
compositor global: 1
display error: obj=... code=1 msg="invalid arguments for wl_registry#2.bind"
roundtrip after bind: ... EOF
```

The fork `MatthiasKunnen/go-wayland` changes `PutString` to write
`len(v)+1` and an explicit NUL (`request.go:35-43`); the same program then prints
`bind ok`. Upstream `go-wayland` is therefore not usable as-is on a strict
libwayland server. wlbar avoids the bug with hand-encoded `bind` and
`get_layer_surface` helpers (`internal/wayland/wire.go:12-104`).

Consequences:

- Every generated request with a string argument is suspect: `wl_registry.bind`,
  `zwlr_layer_shell_v1.get_layer_surface`, `xdg_toplevel.set_title`,
  `set_app_id`, etc.
- Use the fork, or vendor upstream plus a ~10-line patch, or hand-encode the few
  strings as wlbar does.
- This is a maintenance signal: the library has been archived since 2023 and its
  examples work only on lenient compositors.

### 3.3 Layer-shell API (exact names)

Generated package shape (wlbar `internal/wayland/proto/layershell/layer_shell.go`):

| Need | Function | Line |
|---|---|---|
| bind global | `func (i *LayerShell) GetLayerSurface(surface *client.Surface, output *client.Output, layer uint32, namespace string) (*LayerSurface, error)` | 91 |
| create proxy | `func NewLayerSurface(ctx *client.Context) *LayerSurface` | 273 |
| size | `func (i *LayerSurface) SetSize(width, height uint32) error` | 291 |
| anchor | `func (i *LayerSurface) SetAnchor(anchor uint32) error` | 317 |
| exclusive zone | `func (i *LayerSurface) SetExclusiveZone(zone int32) error` | 366 |
| margin | `func (i *LayerSurface) SetMargin(top, right, bottom, left int32) error` | 390 |
| keyboard | `func (i *LayerSurface) SetKeyboardInteractivity(keyboardInteractivity uint32) error` | 425 |
| ack configure | `func (i *LayerSurface) AckConfigure(serial uint32) error` | 483 |
| change layer | `func (i *LayerSurface) SetLayer(layer uint32) error` | 522 |

Constants: `AnchorTop/Bottom/Left/Right` (1/2/4/8), `LayerTop` (2),
`LayerSurfaceKeyboardInteractivityNone/Exclusive/OnDemand` (0/1/2).

Application setup (wlbar `internal/wayland/client.go:69-111`):

```go
disp, _ := client.Connect("")          // wl_display_connect
reg, _ := disp.GetRegistry()
reg.SetGlobalHandler(...)
reg.Bind(name, "wl_compositor", 4, compositorProxy) // use fork or hand-encoded bind
disp.Sync()                            // roundtrip helper
```

Surface creation (wlbar `internal/wayland/surface.go:89-200`):

```go
wl, _ := compositor.CreateSurface()
layer := layershell.NewLayerSurface(ctx)
getLayerSurface(ctx, shell, layer, wl, output, LayerTop, "obar") // hand-encoded
layer.SetAnchor(AnchorTop | AnchorLeft | AnchorRight)
layer.SetSize(0, uint32(height))       // 0 width + left/right = full width
layer.SetExclusiveZone(height)
layer.SetKeyboardInteractivity(0)
layer.SetConfigureHandler(func(e LayerSurfaceConfigureEvent) { layer.AckConfigure(e.Serial); ... })
wl.Commit()
```

This is exactly what wlbar runs on niri: `niri msg layers` showed two surfaces with
`Namespace: "wlbar"` and `Keyboard interactivity: none`.

### 3.4 Popups and placement

wlbar's `NewPopupSurface` (`internal/wayland/popup.go:40-130`) is a second
layer-shell surface:

```go
layer.SetAnchor(AnchorTop | AnchorLeft)
layer.SetSize(width, height)
layer.SetExclusiveZone(-1)             // ignore other exclusive zones
layer.SetMargin(marginTop, 0, 0, marginLeft)
layer.SetKeyboardInteractivity(0)
// empty input region so it is click-through
```

This is enough for a non-interactive tooltip/calendar. For an interactive menu we
would use a normal input region, `SetKeyboardInteractivity(2)` (on-demand) and
handle `wl_pointer`/`wl_keyboard`. The alternative is `xdg_popup` parented to the
layer surface (`get_popup`), which needs positioner logic and is more work; a second
layer surface is simpler and is what wlbar does.

Moving/resizing: the compositor sends `configure(width,height)`; the client
allocates buffers at the configured size and commits. There is no window manager
to move a layer surface; margins and anchors are the positioning API.

### 3.5 Drawing and text

wlbar's renderer (`internal/render`, 794 lines + 106-line tooltip) is the concrete
proof:

- `NewShmBuffer(c, width, height)` (`shm.go:34`): `memfd_create`, `ftruncate`,
  `mmap`, `shm.CreatePool`, `pool.CreateBuffer(..., client.ShmFormatArgb8888)`.
  Format is little-endian BGRA (`0xAARRGGBB`), alpha premultiplied.
- `wl_surface.Attach(buffer)`, `DamageBuffer(0,0,w,h)`, `Commit()`
  (`surface.go:314-352`).
- Frame callback:

```go
cb, _ := b.wlSurface.Frame()
b.frameCB = cb
cb.SetDoneHandler(func(client.CallbackDoneEvent) {
    b.frameCB = nil
    if b.dirty { b.paint() }
})
```

- Text: `LoadFace(path, sizePx, _)` (`font.go:78`) shells out to `fc-match` once,
  opens the font with FreeType (`#cgo pkg-config: freetype2`, `FT_Load_Char` with
  `FT_LOAD_RENDER | FT_LOAD_TARGET_LIGHT`), caches `map[rune]*glyph`, and
  `Canvas.DrawString` blits alpha masks (`draw.go:91`).
- Fallback: `FaceSet{Primary, Fallback, Bold}` (`font.go:243`), fallback used for
  missing glyphs such as `❄` or Nerd Font icons.
- **No shaping.** `MeasureString` sums per-rune advances (`font.go:347`); the
  source comment at `font.go:148` says explicitly "no kerning (advance-only is
  fine for a status bar)". There is no HarfBuzz/ligature/bidi. Fine for
  `cpu 11%`, `vol 70%`, `artist • title` in Latin; not fine for Arabic/Indic/
  complex scripts.
- Rounded shapes: `Canvas.FillRoundRect(x,y,w,h,radius,col)` (`shape.go:12`),
  `FillCircle` (82), alpha blending (`blendPixel`, 116).
- Images: no image decoder in wlbar's renderer; SNI icons would need decode + blit
  (or use `golang.org/x/image` to decode PNG/JPEG).

### 3.6 Text rendering in the pure-Go case (concrete pipeline)

If we want a fully pure-Go build (no FreeType cgo), this is the realistic pipeline:

1. **Font discovery/loading.**
   - `fc-match -f '%{file}' "JetBrains Mono"` once at startup (one-shot shell-out,
     allowed by the project rules), or parse fontconfig files.
   - Parse the TTF/OTF with `github.com/go-text/typesetting/font.ParseTTF(r)`
     (`font/font.go:48`) which returns `*font.Face`, or with
     `golang.org/x/image/font/sfnt.Parse`.
   - Maintain a list of faces for fallback (text font, Nerd Font for `❄`/icons).

2. **Shaping.**
   - `github.com/go-text/typesetting/shaping` contains a pure-Go HarfBuzz port:
     `type HarfbuzzShaper struct` and `func (t *HarfbuzzShaper) Shape(input Input) Output`
     (`shaping/shaping.go:35,184`).
   - `shaping.Input` fields (verified, `shaping/input.go:16`):
     `Text []rune`, `RunStart, RunEnd int`, `Direction di.Direction`,
     `Face *font.Face`, `FontFeatures []FontFeature`, `Size fixed.Int26_6`,
     `Script language.Script`, `Language language.Language`, `Level bidi.Level`.
   - `shaping.Output` (`shaping/output.go:148`) gives `Glyphs []Glyph`,
     `Advance fixed.Int26_6`, `LineBounds`, `GlyphBounds`, `Face`, `Direction`.
     Each `Glyph` has `GlyphID font.GID`, `Advance`, `XOffset, YOffset`,
     `XBearing/YBearing`, `Width/Height` (`output.go:14-70`).
   - For fallback, `shaping.SplitByFontGlyphs(input, availableFaces)` or
     `SplitByFace(input, fontmap)` splits runs by face (`input.go:90+`).
   - A live test on this machine shaped `"vol 70%"` with `DejaVuSansMono` into
     7 glyphs, advance 67.48 px at 16 px. API verified, no cgo.

3. **Rasterisation.**
   - Option 1 (simple, what wlbar replaced): `golang.org/x/image/font/opentype.NewFace`
     + `font.Drawer.DrawString` into an `image.Alpha`/`image.RGBA`. This gives
     correct advances but no HarfBuzz shaping; wlbar's comment says its previous
     pure-Go opentype rasteriser ignored hinting and left diagonals soft.
   - Option 2 (shaped + pure Go): take each `GlyphID` from the shaper, get its
     outline with `(*font.Face).GlyphDataOutline(gid)` (`font/renderer.go:428`) or
     `golang.org/x/image/font/sfnt`, feed the segments to
     `golang.org/x/image/vector.Rasterizer` (accumulate alpha), and blit.
   - Option 3 (quality, cgo): FreeType exactly as wlbar does. This is still a small
     dependency (12 shared libs total) and gives the font's native hinting.

4. **Glyph atlas.**
   - Cache key `{face, pixelSize, glyphID}` → `{alpha mask, advance, bearing}`.
   - Pack masks into one `image.Alpha` atlas (or one `wl_shm` buffer) and blit
     sub-rectangles; evict only on font-size/scale change. wlbar instead keeps a
     `map[rune]*glyph` of individual masks, which is simpler and fine for a bar
     with a few hundred distinct glyphs.
   - At HiDPI, rasterise at physical pixel size; no runtime scaling of bitmaps.

5. **Draw.**
   - Walk shaped glyphs, apply `XOffset/YOffset`, advance the pen, blit alpha with
     the module colour. Ellipsise by shaping/truncating until `Advance <= maxWidth`
     and appending `…` (or draw a clipped string).
   - Use `go-text` for `artist • title` if it may contain non-Latin; use fallback
     faces for icons/emoji. If we only ever draw ASCII labels, a simple
     `x/image/font` pipeline is enough and go-text is over-engineering.

**Realism:** for this bar's labels, text is not the hard part; **layout, input,
menus and Wayland plumbing** are. A full shaper is optional. The honest split is:

- Latin-only labels, no shaping: ~300-500 lines of text code, acceptable quality
  with `x/image` + hinting, or FreeType for best quality.
- Correct shaping/fallback for media titles and icons: add `go-text` (~300 lines
  integration) + atlas (~300-500), total ~700-1,000 lines. That is reasonable, not
  over-engineering, **if** the owner wants non-Latin titles. It is over-engineering
  for `vol 70%` alone.

Libraries checked:

| Library | Status | Role |
|---|---|---|
| `golang.org/x/image/font`, `font/opentype`, `font/sfnt`, `vector` | maintained, BSD | load, rasterise, draw |
| `github.com/go-text/typesetting` tag v0.3.5; HEAD `45369a0`, 2026-10-10 | maintained, Unlicense/BSD | pure-Go HarfBuzz shaping, font parsing, fallback splitting |
| `github.com/goharfbuzz/goharfbuzz` | cgo binding to HarfBuzz | only if we accept cgo + system HarfBuzz |
| `github.com/golang/freetype` | old/deprecated | avoid; use x/image or FreeType cgo |
| FreeType via cgo (`wlbar`) | maintained system lib, 2.14.3 | best hinting with ~10 lines of cgo |

### 3.7 D-Bus and tray reality

Identical `godbus` code to route A (§4). The difference is only how menus are
drawn: custom canvas/hit testing here, GTK widgets there.

wlbar's MPRIS module is a concrete template (511 lines):
`conn.AddMatchSignal(dbus.WithMatchInterface("org.freedesktop.DBus.Properties"), ...)`
(mpris.go:178), `conn.Object(bus, path).Call(...)` (338),
`conn.BusObject().Call("org.freedesktop.DBus.ListNames", 0).Store(&names)` (385).
It has **no tray** (`rg StatusNotifier|dbusmenu` found nothing).

### 3.8 What we would hand-write

| Piece | Rough lines | Files |
|---|---|---|
| Wayland core: connect, registry, outputs, seat, pointer, keyboard | 1,500-2,500 | 6-8 |
| layer-shell protocol generation + surface lifecycle + shm buffers | 1,000-1,500 | 4-6 |
| text: fontconfig/FreeType or go-text + atlas + draw | 700-1,200 | 4-6 |
| bar layout, modules, ellipsis, hit testing | 1,000-1,800 | 10-14 |
| popups/menus, input regions, keyboard, animations | 1,000-2,000 | 6-10 |
| D-Bus clients (MPRIS, UPower, NM, profiles) | 800-1,200 | 4-6 |
| SNI host + watcher + dbusmenu rendering | 600-1,000 | 4-6 |
| **Total** | **~6,600-11,200** | **38-56** |

If we copy/adapt wlbar's MIT plumbing (4,843 lines of `internal/wayland`, 900 lines
of render/tooltip), we can start from a working base, but we still own it and must
remove River/niri-specific code. The estimate above assumes adaptation, not a
from-scratch protocol implementation.

### 3.9 Build requirements and measured cost

```sh
# pure Go, no cgo (with x/image rasteriser)
CGO_ENABLED=0 go build ./cmd/obar

# with FreeType text (wlbar-style)
nix-shell -p freetype pkg-config gcc --run 'go build ./cmd/obar'
```

Measured from wlbar v1.5.1 on this machine:

- `go build` cold after `go clean -cache`: **6.4 s**
- binary: **6,785,232 bytes** (6.8 MB)
- `ldd`: **12** entries (`libfreetype`, `libpng`, `libbz2`, `libbrotli*`, `libz`,
  `libm`, `libc`, `libresolv`, `libpthread`)
- idle RSS: **12,428 KB** (12.4 MB), stable over 6 s, full bar on two outputs
- `niri msg layers`: two surfaces, namespace `wlbar`, keyboard interactivity none

This is the strongest argument for pure Go: a complete bar with 54 Go files
(including tests) and 15,270 lines runs in 12 MB and links 12 libraries, versus
18 MB / 108 libraries / 54-140 MB for the GTK route.

### 3.10 Risks

- **Archived core.** `go-wayland` has not had an upstream commit since 2023-01-30.
  The MatthiasKunnen fork fixes the wire bug but is one person, 8 stars, last
  commit 2025-08-21. We would effectively maintain a Wayland client.
- **No layer-shell in the library.** Generate and commit the protocol; ~750 lines
  of generated code, plus the surface lifecycle.
- **Wire bug.** Upstream `Registry.Bind` fails on niri; use the fork or patch.
  Every string-bearing request must be checked.
- **No toolkit.** No layout engine, no focus system, no accessibility, no IME, no
  text input. Menus, hover, click routing, Escape handling, scroll and animations
  are ours.
- **Keyboard.** `go-wayland` exposes `Keyboard.SetKeyHandler` and keycodes
  (`KeyboardKeyEvent.Key` is the evdev code; Escape is 1) but does not translate
  keysyms. wlbar ignores keyboard entirely (all surfaces `SetKeyboardInteractivity(0)`).
  For Escape/arrow navigation we can use keycodes; for text entry (Wi-Fi password
  later) we need xkbcommon (`libxkbcommon` cgo) or the `text-input-v3` protocol.
- **Text quality.** Pure-Go rasterisation is possible but wlbar replaced it with
  FreeType because hinting was visibly worse. Media titles with non-Latin scripts
  need `go-text` and fallback fonts; wlbar's per-rune renderer does not shape.
- **HiDPI.** Must implement `wp_viewporter` + `wp_fractional_scale_v1` (wlbar does:
  `fractional-scale-v1`, `e.Viewport.SetDestination`, `e.Scale/120`) or accept
  blurry text at 1.25/1.5 scale.
- **Buffer lifecycle.** Double-buffered shm, `wl_buffer.release`, frame callbacks,
  configure/ack; wlbar's `surface.go` is the checklist.
- **Multi-output/hotplug.** niri has two outputs; bind/remove `wl_output`, one bar
  surface per output, fractional scale per output.
- **Maintenance surface.** Every new compositor quirk, protocol version and
  HiDPI behaviour is ours to debug. This is the opposite of "code a stranger can
  read" in the Wayland layer.

---

## 4. D-Bus: same for both candidates

`github.com/godbus/dbus/v5` is healthy:

| Item | Value |
|---|---|
| commit | `4e46d5eb6d1926b98ce405d4909cf3588698ace5`, 2026-10-13 |
| tag | `v5.2.4` |
| licence | BSD-2-Clause |
| used by wlbar | `v5.2.2` |

Exact API (verified in cloned source):

| Need | API | Source |
|---|---|---|
| session/system bus | `dbus.ConnectSessionBus()`, `dbus.ConnectSystemBus()` | conn.go:137,146 |
| remote object | `conn.Object(dest string, path dbus.ObjectPath) dbus.BusObject` | conn.go:493 |
| method call | `obj.Call(method string, flags Flags, args ...any) *Call`; `.Store(&v)`, `.Err` | object.go:33, call.go:55 |
| property | `obj.GetProperty(p string) (dbus.Variant, error)`, `SetProperty` | object.go:130,155 |
| signal match | `conn.AddMatchSignal(dbus.WithMatchInterface(...), dbus.WithMatchMember(...), dbus.WithMatchPathNamespace(...), dbus.WithMatchArg(0, ...))` | conn.go:656, match.go:36-87 |
| receive signals | `ch := make(chan *dbus.Signal); conn.Signal(ch)` | conn.go:696 |
| export an object | `conn.Export(v any, path ObjectPath, iface string) error`, `ExportSubtree` | export.go:277,312 |
| emit a signal | `conn.Emit(path ObjectPath, name string, values ...any) error` | export.go:221 |
| own a bus name | `conn.RequestName(name string, flags RequestNameFlags) (RequestNameReply, error)`; `NameFlagDoNotQueue` | export.go:423,457 |
| variants | `dbus.MakeVariant(v)`, `type Variant`, `v.Value() any`, `v.Store(&x)` | variant.go:12,19,161,167 |
| property export helper | `prop.New(conn, path, prop.Map{...})`, `prop.Export` | prop/prop.go:188,200 |

### 4.1 Modules

- **MPRIS**: `ListNames`, watch `NameOwnerChanged` and
  `PropertiesChanged`, read `org.mpris.MediaPlayer2.Player` `Metadata`/`PlaybackStatus`,
  call `PlayPause`/`Next`/`Previous`/`Raise`. ~250-350 lines. wlbar's 511-line
  module is a working reference.
- **UPower**: read `org.freedesktop.UPower.Device.Percentage`,
  `TimeToEmpty`, `State`; watch `PropertiesChanged`. ~150-250 lines.
- **NetworkManager**: read `org.freedesktop.NetworkManager` `PrimaryConnection`,
  `Devices`, `State`; read `org.freedesktop.NetworkManager.Device.Wireless`
  `ActiveAccessPoint`; watch `PropertiesChanged`/`StateChanged`. ~250-400 lines.
- **Power profiles**: `powerprofilesctl` on open/select, per the brief; no D-Bus
  needed. ~50-100 lines.

### 4.2 SNI host/watcher and dbusmenu: hand-written in both routes

There is **no maintained Go StatusNotifier host library**. The closest is
`github.com/knightpp/sni` (commit `ecb45ff`, 2023-03-28, MIT, 3,207 lines / 16 files):

- Generated client bindings exist: `status_notifier_item.NewStatusNotifierItem(obj)`
  with `GetId`, `GetTitle`, `GetStatus`, `GetIconName`, `GetIconPixmap`, `GetMenu`
  (generated/status_notifier_item/status_notifier_item.go:217,257-309);
  `d_bus_menu.NewDbusmenu(obj)` with `GetLayout`, `Event`, `AboutToShow`
  (generated/d_bus_menu/d_bus_menu.go:284,294,319,336).
- But `pkg/tray` is an **item** (an app publishing a tray icon), not a host;
  `pkg/menu` is a **dbusmenu server**, not a menu renderer.
- It builds today, but has had no commit since 2023 and no tags.

So we still write:

1. Own `org.kde.StatusNotifierWatcher` if no watcher exists, or register as a host
   with the existing one; implement `RegisterStatusNotifierHost`,
   `RegisterStatusNotifierItem`, emit `StatusNotifierItemRegistered`.
2. Watch `NameOwnerChanged` and `StatusNotifierItemRegistered`; enumerate
   `RegisteredStatusNotifierItems`.
3. For each item read `Id`, `Title`, `Status`, `IconName`, `IconPixmap`, `Menu`,
   `ItemIsMenu`; subscribe to `NewIcon`, `NewStatus`, `NewTitle`.
4. On click call `Activate(x,y)`, `SecondaryActivate`, `ContextMenu`; on right-click
   read `Menu` and call `com.canonical.dbusmenu.GetLayout`; render the tree; call
   `Event(id, "clicked", ...)`; listen for `LayoutUpdated`/`ItemsPropertiesUpdated`.

Estimate: **600-1,000 lines / 4-6 files**, even with the generated bindings.

Icon pixels: SNI `IconPixmap` is an array of `(width,height,bytes)` ARGB32,
network byte order. GTK route converts to `gdkpixbuf`; pure-Go route blits into the
shm canvas (note byte order/premultiplication). Both need care.

---

## 5. Build and NixOS summary

| | GTK route | Pure-Go route |
|---|---|---|
| CGO | required | optional (FreeType for best text; pure Go possible) |
| pkg-config packages | `gtk4`, `gtk4-layer-shell-0`, `gobject-introspection-1.0` | `freetype2` only if cgo text |
| Nix packages | `gtk4`, `gtk4-layer-shell`, `gtk4-layer-shell.dev`, `pkg-config`, `gobject-introspection`, `gcc` | `freetype`, `pkg-config`, `gcc` (optional) |
| cold build | 9m52s | 6.4s |
| binary | 18.0 MB | 6.8 MB |
| shared libs | 108 | 12 |
| idle RSS (sample) | 140.5 MB Vulkan / 54.3 MB cairo | 12.4 MB |
| runtime deps | GTK4 stack + gtk4-layer-shell | FreeType (+ libpng/bz2/brotli for FreeType) |

The GTK split-output trap on NixOS:

```sh
# fails: nix shell does not populate PKG_CONFIG_PATH
nix shell nixpkgs#gtk4 nixpkgs#gtk4-layer-shell nixpkgs#pkg-config

# works: nix-shell runs the stdenv setup hooks
nix-shell -p gtk4 gtk4-layer-shell pkg-config gcc gobject-introspection \
  --run 'go build ./cmd/obar'
```

or in `flake.nix`:

```nix
devShells.default = pkgs.mkShell {
  packages = with pkgs; [ go gtk4 gtk4-layer-shell gtk4-layer-shell.dev pkg-config gobject-introspection gcc ];
};
```

Cross-distro: GTK route needs dev headers and a C toolchain everywhere; pure-Go
route needs only Go and (optionally) FreeType. The pure-Go route is materially
easier to package and to build on a clean machine.

---

## 6. What is actually hard (ranked)

1. **Menus, input and animations** (both routes). GTK gives widgets, focus,
   Escape/autohide and popover placement; pure Go gives nothing. This is where
   most of the schedule risk lives.
2. **Tray (SNI + dbusmenu)** (both routes). No maintained Go host library; GTK4
   has no dbusmenu-gtk4 equivalent, so menus are parsed and rendered ourselves.
3. **Text quality in pure Go.** Solvable with go-text + atlas or FreeType cgo, but
   it is real work and easy to underestimate. wlbar shipped a pure-Go rasteriser,
   then replaced it with FreeType for hinting.
4. **Wayland plumbing in pure Go.** The archived library, the wire bug, layer-shell
   generation, HiDPI, buffer release and multi-output are all solvable (wlbar
   proves it), but they are 4-5k lines we own forever.
5. **GTK build/memory.** Not intellectually hard, but 10-minute cold builds and
   54-140 MB RSS may violate the project's stated priorities.

---

## 7. Recommendation for Step B (shortlist)

Keep **both** GTK and pure Go for Step C. They are both genuinely viable; the
choice is a trade-off, not a capability gap.

- **GTK4 + gtk4-layer-shell** is the fastest route to the Phase 3/10 UI: text
  shaping, widgets, popovers, CSS, accessibility and HiDPI are solved. Its weak
  points are a stale (but working) Go binding, 54-140 MB RSS, 108 shared libraries
  and a 10-minute cold build.
- **Pure Go** is the only route that clearly beats Waybar on memory and dependency
  count: 12.4 MB RSS, 6.8 MB binary, 12 libraries, 6.4 s build, measured on niri.
  Its weak points are 2-3x more code, an archived core with a real wire bug, no
  shaping in the reference implementation, and owning all input/menu/animation
  code.

Do **not** shortlist `lys-ui`: it is one day old, 245,786 lines, requires Go 1.27.3
(not installed), has zero importers, and is a whole toolkit, not a small bar
dependency. `puregotk` moved to Codeberg, is experimental, and its listed GIR set does not
include gtk4-layer-shell. `go-wlroots` is a compositor binding, not a client. Fyne has no
layer-shell support.

If the owner's hard constraint is "lighter than Waybar", spike pure Go first.
If the hard constraint is "working menus and animations soon, maintainable by
strangers", spike GTK first. The spike measurements (60 s idle RSS/CPU, five
open/close cycles, first-frame time) should decide, not this report.

---

## 8. Evidence appendix

### 8.1 Commits and tags

```text
gotk4                  a6ab0d7b121ff78e28bb20695f0e97fcd0c316cd  2026-09-04  v0.4.1
gotk4-layer-shell      6efa9f6dc438e10869f9ef0b8f7b5197e585bac1  2024-01-09  no tags
go-wayland             0ad78d1310b2c9fc34a6ebdc7643d65fd62288c6  2023-01-30  archived
MatthiasKunnen fork    412de804cb23568a899c4ad2f6b8408b38184e9c  2025-08-21  fixes PutString
godbus/dbus/v5         4e46d5eb6d1926b98ce405d4909cf3588698ace5  2026-10-13  v5.2.4
go-text/typesetting    45369a0f7e1185c19ad9270d90f3985617e4741f  2026-10-10  v0.3.5
knightpp/sni           ecb45ff3479b4238c6782e0fcf4c4764185cc22e  2023-03-28  no tags
gtk4-layer-shell (C)   69ad9a02a8c31ac2d3db6710f43b3d8434559e46  2026-10-16  nixpkgs 1.3.0
wlbar                   v1.5.1 module zip, published 2026-06-19 (Codeberg git clone/API returned 404)
lys-ui                 c17192385821a7bfd2047cdccd74f7e567958a39  2026-11-08
```

### 8.2 Measured outputs

GTK build:

```text
# after go clean -cache
real  9m51.937s
-rwxr-xr-x 1 vyrx users 17994608 ... spike-cold
ldd spike | wc -l  -> 108
```

GTK process RSS (one label, layer surface mapped; `niri msg layers` showed
`Namespace: "obar"`, `Keyboard interactivity: none`):

```text
default (Vulkan): 140476 KB (and 140492 KB on the earlier run)
GSK_RENDERER=cairo: 54348 KB (and 54256 KB on the earlier run)
```

wlbar build/run:

```text
real  0m6.399s
-rwxr-xr-x 1 vyrx users 6785232 ... wlbar
ldd wlbar | wc -l  -> 12
rss 12428 KB (stable over 6 s)
niri msg layers:
  Namespace: "wlbar"
  Keyboard interactivity: none
```

go-wayland wire bug:

```text
compositor global: 1
display error: ... msg="invalid arguments for wl_registry#2.bind"
roundtrip after bind: ... EOF
```

fork:

```text
compositor global: 1
bind ok
```

go-text shaping:

```text
font=.../DejaVuSansMono.ttf glyphs=7 advance=67.48px
```

### 8.3 Source locations used

- `gotk4-layer-shell/pkg/gtk4layershell/gtk4-layer-shell.go`: 136, 420, 439, 481,
  511, 541, 563, 588, 612, 639, 665.
- `gotk4/pkg/gtk/v4/gtk.go`: 78021, 78815, 78937, 78982, 79118, 79161, 92909,
  92975, 93270, 93692, 93917, 93927, 93943, 93964, 94005, 94114, 94139, 101327,
  101346, 101366, 113455, 133052, 133120, 133254, 137076, 137124, 137524, 138717,
  139525, 139597, 139627, 139673.
- `gotk4/pkg/gdk/v4/gdk.go`: 15549 (`FrameClocker`), 15752 (`FrameTime`).
- `gotk4/pkg/gdkpixbuf/v2/gdkpixbuf.go`: 634 (`NewPixbufFromBytes`).
- `go-wayland/wayland/client/request.go`: 31 (`PutString`); `client.go`: 299
  (`Registry.Bind`); `context.go`: 55 (`Connect`).
- `wlbar/internal/wayland/surface.go`: 89, 182, 185, 188, 191, 314, 333, 336;
  `popup.go`: 40, 82; `shm.go`: 34; `wire.go`: 12, 55, 87; `registry.go`: 29;
  `proto/layershell/layer_shell.go`: 91, 273, 291, 317, 366, 390, 425, 483, 522.
- `wlbar/internal/render/font.go`: 78; `draw.go`: 91; `shape.go`: 12, 82.
- `wlbar/internal/modules/mpris/mpris.go`: 178, 338, 385.
- `godbus` lines as in §4.
- `go-text/typesetting/shaping/input.go`: 16; `shaping.go`: 35, 184;
  `shaping/output.go`: 14, 148; `font/font.go`: 48; `font/renderer.go`: 428.
- `knightpp/sni/generated/status_notifier_item/status_notifier_item.go`: 217,
  257, 287; `generated/d_bus_menu/d_bus_menu.go`: 284, 294, 319, 336.

### 8.4 Reproduce

```sh
mkdir -p /tmp/obar-research && cd /tmp/obar-research
git clone --depth 1 https://github.com/diamondburned/gotk4
git clone --depth 1 https://github.com/diamondburned/gotk4-layer-shell
git clone --depth 1 https://github.com/rajveermalviya/go-wayland
git clone --depth 1 https://github.com/MatthiasKunnen/go-wayland mk-go-wayland
git clone --depth 1 https://github.com/godbus/dbus
git clone --depth 1 https://github.com/go-text/typesetting
git clone --depth 1 https://github.com/knightpp/sni
git clone --depth 1 https://github.com/wmww/gtk4-layer-shell
GOPROXY=https://proxy.golang.org go mod download -json codeberg.org/vighd/wlbar@v1.5.1
```

The GTK spike and wlbar build directories are under `/tmp/obar-research/`
(`spike/`, `wlbar/`); they are throwaway and not part of the repo.
