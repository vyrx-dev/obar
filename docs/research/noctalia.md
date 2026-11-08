# Noctalia: implementation facts for Obar Phase 0

Source studied: local clone `/home/vyrx/testing/obar/noctalia`, `VERSION` = **5.4.1**, commit
`c9cc0b5` (2026-11-08). Nothing was fetched online.

Scope: only the eight questions asked. Line counts are `wc -l` on the clone as it stands.

---

## 1. Language, UI toolkit, rendering

| Item | Fact | Evidence |
|---|---|---|
| Language | C++23 only. Source tree is `.cpp` + `.h`; no QML, no JS, no Rust. | `meson.build:1-5` (`cpp_std=c++23`); `find src lib` → 647 `.cpp`, 770 `.h` |
| UI toolkit | **None of Qt/GTK/Quickshell.** No Qt, GTK, or Quickshell dependency exists in the build. The project ships its own immediate-ish retained scene graph + control library. | `meson.build:66-115`, `lib/meson.build:44-60`; `README.md` ("built directly on Wayland and OpenGL ES with no Qt or GTK dependency") |
| Rendering | Hand-written **OpenGL ES 2.0** backend over **EGL** / `wayland-egl`, drawing into `wl_surface` buffers. Shader programs per primitive: rect, glyph, image, blur, spinner, full-screen texture/tint. | `lib/render/backend/gles_render_backend.cpp` (`#include <GLES2/gl2.h>`, `<wayland-egl.h>`); `lib/render/programs/*.cpp` |
| Text | Pango + Cairo rasterise to textures, uploaded via `TextureManager`; drawn as glyph quads. FreeType/FontConfig/HarfBuzz underneath. | `lib/render/text/cairo_text_renderer.cpp`, `cairo_glyph_renderer.cpp`; `ARCHITECTURE.md` "Text is rasterized with Pango and Cairo" |
| Scene graph / input | Custom `Node` tree, `InputArea` hit testing, `InputDispatcher` routing, explicit `PrepareFrame → Update → Layout → Render` phases per surface. | `lib/render/scene/node.h`, `input_dispatcher.{h,cpp}`; `ARCHITECTURE.md:5-40` |
| Controls | Own widget library (`Label`, `Button`, `Glyph`, `Box`, `Image`, `ScrollView`, `VirtualListView`, `ContextMenu`, …) in `lib/ui/controls/`. | `lib/ui/` (94 files, 22,135 lines) |
| Event loop | Hand-rolled `poll()` loop; every source (Wayland fd, D-Bus fd, inotify, timers) is a `PollSource`. No GLib main loop. | `ARCHITECTURE.md:7-11`; `lib/core/poll_source.h` |
| Plugins | Optional user scripts in **Luau** (vendored, 2.6 MB in `third_party/luau`). Not part of the shell's UI code. | `src/scripting/` (17,308 lines), `meson.build:126-147` |

No QML, no Javascript, no web view, no compositor toolkit (no wlroots linking): it speaks
`wayland-client` directly.

---

## 2. Layer-shell surfaces

Protocol: `zwlr_layer_shell_v1` from a **vendored XML**, `protocols/wlr-layer-shell-unstable-v1.xml`,
generated with `wayland-scanner` at build time (the generated `namespace` field is renamed because
it is a C++ keyword — `meson.build:392-408`). Binding is capped at **version 4**
(`src/shell/wayland/layer_shell.cpp:10,19-23`). There is no layer-shell helper library: no
gtk-layer-shell, no layer-shell-qt, no smithay, no wlroots — the generated protocol code is wrapped
by hand.

### 2.1 The wrapper

| File | Lines | Role |
|---|---|---|
| `src/shell/wayland/layer_surface.h` | 106 | `LayerSurface` + `LayerSurfaceConfig`; enums `LayerShellLayer`, `LayerShellKeyboard`, anchor bitmask |
| `src/shell/wayland/layer_surface.cpp` | 398 | creation, configure/ack, runtime setters, input region, blur region |
| `src/shell/wayland/layer_shell.cpp` | 89 | binds the global, maps `wl_surface*` → `zwlr_layer_surface_v1*`, parents `xdg_popup`s to layer surfaces |
| `src/shell/wayland/layer_shell.h` | 39 | interface |

Enums (`layer_surface.h:17-37`): layers `Background=0, Bottom=1, Top=2, Overlay=3`; keyboard
`None=0, Exclusive=1, OnDemand=2`; anchors `Top=1, Bottom=2, Left=4, Right=8`.

The exact protocol calls in one place (`layer_surface.cpp:107-126`):

```cpp
m_layerSurface = zwlr_layer_shell_v1_get_layer_surface(
    m_layerShell.manager(), m_surface, output, (uint32_t)m_config.layer, m_config.nameSpace.c_str());
zwlr_layer_surface_v1_add_listener(m_layerSurface, &kLayerSurfaceListener, this);
zwlr_layer_surface_v1_set_anchor(m_layerSurface, m_config.anchor);
zwlr_layer_surface_v1_set_size(m_layerSurface, m_config.width, m_config.height);
zwlr_layer_surface_v1_set_exclusive_zone(m_layerSurface, m_config.exclusiveZone);
zwlr_layer_surface_v1_set_margin(m_layerSurface, top, right, bottom, left);
zwlr_layer_surface_v1_set_keyboard_interactivity(m_layerSurface, (uint32_t)m_config.keyboard);
```

Configure handler acks with `zwlr_layer_surface_v1_ack_configure` (`layer_surface.cpp:139-148`).
Runtime setters exist for all five properties (`layer_surface.cpp:288-371`), plus
`setClickThrough` (input region) and `setBlurRegion` (`ext-background-effect-v1`, Wayland staging).

### 2.2 The bar surface

Created per output in `Bar::createInstance` (`src/shell/bar/bar.cpp:2485-2530`).

| Property | Value | Evidence |
|---|---|---|
| namespace | `"noctalia-bar-" + bar.name` | `bar.cpp:2508` |
| layer | config `layer`, default `"top"`, accepts `"overlay"` | `config_types.h:193`; `bar.cpp:2509` |
| anchor | `positionToAnchor(position)`: top/bottom → `Top\|Left\|Right` (resp. `Bottom\|Left\|Right`); left/right → `Top\|Bottom\|Left` (resp. `…\|Right`) | `bar.cpp:407-419` |
| size | full width (0 = compositor-assigned) × `shadowBleed + concaveBulge + thickness` (34 px default) | `bar.cpp:652-723`; `lib/ui/style.h:7` |
| margins | `marginEnds` on the two ends, `marginEdge` on the screen edge; reduced by shadow bleed / concave inset | `bar.cpp:677-716` |
| exclusive zone | `reserve_space` (default true) → `thickness + margins ± shadow`; 0 when reserve is off | `bar_reserved_zone.h:11-30`; `bar.cpp:722` |

Other layer-shell consumers (17 `LayerSurfaceConfig{}` sites): panels
(`panel_manager.cpp`, `persistent_panel_host.cpp`, `plugin_panel.cpp`), dock
(`dock_geometry.cpp:292-297`), notification toasts (`notification_toast.cpp:2358-2368`), OSD
(`osd_overlay.cpp:622-633`, overlay layer, exclusive zone `-1` when centred), wallpaper
(`wallpaper.cpp:1281-1286`, background layer, zone `-1`), window switcher
(`window_switcher.cpp:1700-1706`, overlay + `Exclusive` keyboard), screen corners, backdrop,
desktop widgets, and the screenshot/annotation overlays. The lock screen uses
`ext-session-lock-v1` instead (`src/shell/lockscreen/lock_screen.cpp:229`).

---

## 3. Popups and panels: positioning and input

Three distinct mechanisms, all custom:

| Mechanism | What uses it | Where |
|---|---|---|
| **Separate layer-shell surface** ("panel") | control center, launcher, clipboard, session, wallpaper, tray drawer, plugin panels | `src/shell/panel/panel_manager.cpp` (3,260), `persistent_panel_host.cpp` (668), `plugin_panel.cpp` (561) |
| **`xdg_popup`** | context menus, dropdowns/selects, tooltips, tray menus, submenus | `lib/wayland/popup_surface.cpp` (365), `lib/ui/popup_chrome.cpp` (128) |
| **Fullscreen transparent click catcher** | outside-click dismissal for panels | `src/shell/panel/panel_click_shield.cpp` (323) |

### 3.1 Panel placement relative to the bar

`Panel::panelPlacement()` is `Attached` or `Floating` (`panel.h:91-94`); built-in panels pick it
from config (`control_center_panel.cpp:94-95`; `tray_drawer_panel.cpp:26-31`). Placement is
computed in `panel_manager.cpp:1017-1240`:

* The bar's on-screen rectangle is reconstructed from `BarConfig` + output size
  (`resolveBarVisibleRect`, `panel_manager.cpp:96-115`) — including `marginEdge`, `marginEnds`,
  thickness and vertical-bar cases.
* **Attached:** the panel is a new layer surface named `"noctalia-attached-panel"`, same layer as
  the bar, `exclusive_zone = 0`, anchored to the bar's edge
  (`panel_manager.cpp:1223-1240`). Margins are the panel's visual position minus the bar's own
  reserved distance (`attachedAnchor` math at `1204-1221`). The panel overlaps the bar edge by
  `barConfig.panelOverlap` px to hide the seam (`1080`, `1116-1125`).
* **Along-bar alignment:** if the panel opts into open-near-click, the clicked module's anchor
  position is used and clamped inside the bar; otherwise it is bar-centred, or aligned to
  start/end for positions on the bar's own edge (`attachedPositionAlign`, `1081-1101`).
* **Module anchor coordinates:** a widget click calls the bar's `panelToggleCallback` with the
  pointer position (or an explicit widget anchor), converted from bar-surface-local to
  output-local coordinates (`bar.cpp:2757-2796`; dead-zone variant `bar.cpp:309-336`).
  `PanelOpenRequest` carries `anchorX/anchorY/hasAnchorPosition` (`panel_manager.h:39-48`).
* **Floating:** `screenPositionAnchor()` from a named screen position, or centred; filled axes are
  dual-anchored with requested size 0; `exclusive_zone = -1` for a centred floating panel
  (`panel_manager.cpp:762-930`).

### 3.2 `xdg_popup` placement

`PopupSurfaceConfig` is a direct wrapper of `xdg_positioner` fields: `anchorX/anchorY/
anchorWidth/anchorHeight`, `anchor`, `gravity`, `constraintAdjustment`, `offsetX/offsetY`, plus the
input `serial` (`lib/wayland/popup_surface.h:12-27`). Popups are parented to the bar/panel layer
surface with `zwlr_layer_surface_v1_get_popup` (`layer_shell.cpp:60-65`), and can be repositioned
live (`popup_surface.h:50`).

Placement is a hand-written per-edge matrix. Tray menu example
(`src/shell/tray/tray_menu.cpp:135-198`): the pointer position is turned into a square the size of
a tray icon, then per bar edge:

| Bar edge | positioner anchor | gravity | offset | submenu direction |
|---|---|---|---|---|
| top | `BOTTOM` | `BOTTOM` | `y +spaceMd` | right |
| bottom | `TOP` | `TOP` | `y −spaceMd` | right |
| left | `RIGHT` | `RIGHT` | `x +spaceMd` | right |
| right | `LEFT` | `LEFT` | `x −spaceMd` | left |

The same approach appears in `dock_context_menu.cpp:334`, `audio_tab.cpp:1548,1636`,
`media_tab.cpp:164`, `taskbar_widget.cpp:3312`, `launcher_panel.cpp:3616`.

### 3.3 Keyboard focus

`Panel::keyboardMode()` defaults to `OnDemand` (`panel.h:79-86`). `resolvePanelKeyboardPlan`
(`panel_manager.cpp:53-84`) produces two interactivity values — one at map time, one relaxed
~100 ms later by `m_keyboardRelaxTimer` (`panel_manager.cpp:47`):

| Situation | initial | relaxed |
|---|---|---|
| panel asks `None` | `None` | – |
| compositor has a focus grab (Hyprland) | `Exclusive` | `OnDemand` if the grab will activate |
| attached panel without grab | `None` | `Exclusive` (after the bar-anchored map) |
| detached panel without grab | requested mode | – |

Text input/IME goes through `text-input-v3` (`lib/wayland/text_input_service.cpp`, 402 lines);
the bar itself is `keyboard = None`, so typing never leaves the focused app.

**Escape:** handled centrally as the `cancel` keybind (default `["escape"]`, `example.toml:400`).
`PanelManager::onKeyboardEvent` matches `KeybindAction::Cancel` and then, in order: panel
`handleGlobalKey`, panel `dismissTransientUi`, else `closePanel()`
(`panel_manager.cpp:2182-2206`; `lib/core/input/keybind_action.h:8`). Keys are only routed when
the compositor reports the panel's own surface as focused (`panel_manager.cpp:2164-2177`).

**Outside click** — two mutually exclusive paths:

1. `hyprland_focus_grab_v1` when available: a compositor grab over the panel + bars; the
   `cleared` event closes the panel (`src/shell/wayland/hyprland/focus_grab_service.cpp`, 93 lines;
   `panel_manager.cpp:1435-1471`).
2. Otherwise `PanelClickShield`: one transparent fullscreen layer surface per output on the panel's
   layer, whose input region **excludes** the panel and the bars, so a click on an app window still
   reaches the app but also dismisses the panel. It uses a single shared 1×1 ARGB8888 SHM buffer
   stretched with `wp_viewport` (~4 bytes total). Keyboard interactivity is `Exclusive` on
   Hyprland (it refuses pointer delivery to `None` surfaces) and `None` elsewhere
   (`panel_click_shield.h:14-40`; `panel_click_shield.cpp:50-52,62-110`).
   Additionally a button press received on the panel surface with the pointer outside the
   panel's rect closes it (`panel_manager.cpp:1862-1866`).

---

## 4. MPRIS

**Custom code on `sdbus-c++`; no MPRIS library.** 3,466 lines for the service plus ~1,700 for the
UI that consumes it.

| File | Lines | Role |
|---|---|---|
| `src/dbus/mpris/mpris_service.cpp` | 2,951 | discovery, proxies, metadata, position projection, controls, IPC |
| `src/dbus/mpris/mpris_service.h` | 244 | `MprisPlayerInfo`, API |
| `src/dbus/mpris/mpris_art.cpp` | 232 | album-art URL rewriting/download/cache |
| `src/dbus/mpris/mpris_art.h` | 39 | |
| `src/shell/bar/widgets/media_widget.cpp` + `.h` | 431 + 99 | bar media module (`artist • title`, art, progress) |
| `src/shell/control_center/tabs/media_tab.cpp` + `.h` | 1,067 + 115 | player popup: transport, seek, volume, player picker |
| `src/net/http_client.cpp` | 794 | libcurl wrapper used to fetch art |

Details:

* **Interfaces:** `org.mpris.MediaPlayer2`, `org.mpris.MediaPlayer2.Player`, path
  `/org/mpris/MediaPlayer2` (`mpris_service.cpp:43-60`).
* **Discovery:** `ListNames` on the session bus filtered by the `org.mpris.MediaPlayer2.` prefix
  (`1642-1671`), drained one name per deferred call to avoid a startup burst (`1672-1694`), plus a
  `NameOwnerChanged` signal subscription for add/remove (`1618-1641`). Start-up re-discovers 4
  times and failures back off exponentially to 30 s (`1695-1729`).
* **Per-player proxy:** created on first sight; subscribes to `PropertiesChanged` on
  `org.freedesktop.DBus.Properties` (`1731-1770`).
* **Metadata changes:** `PropertiesChanged` with `Metadata` triggers an immediate full refresh (no
  debounce, deliberately — the comment at `1751-1753` explains partial-then-full metadata bursts);
  other property changes are debounced 120 ms (`46`, `1755-1775`). Refresh is two async `GetAll`
  calls, `MediaPlayer2` then `MediaPlayer2.Player` (`1843-1870`).
* **Position:** not polled continuously. Each `Position`/seek/track change re-anchors
  `positionOffsetsUs` and playback rate, and the UI projects position locally
  (`projectedPositionUs`, `687-735`); targeted resync timers with backoff correct drift
  (`473-485`). A "logical track signature" avoids re-emitting track changes while a player seeks
  (`logicalTrackSignature`, `377-383`).
* **Which player is shown** (`chooseActivePlayer`, `2340-2406`), first match wins:
  1. an explicitly pinned player (`setPinnedPlayerPreference`, `1267-1292`),
  2. the most recently started `Playing` player,
  3. a configured preferred name that is `Playing`,
  4. a configured preferred name in any state,
  5. the previously active player,
  6. any non-blacklisted, non-dismissed player.
  `cycleActivePlayer` pins the next/previous player (`2408-2427`); the blacklist and preference
  list are config (`1293-1350`), and "dismiss" (`m_stoppedPlayers`) is runtime-only.
* **Control:** every action is an async `callPlayerMethod` on
  `org.mpris.MediaPlayer2.Player` gated by the player's `Can*` flags (`2446-2487`); the same
  operations are exposed over Noctalia's own IPC namespace (`registerControlApi`, `1368-1570`).
* **Album art:** `mpris_art.cpp` rewrites known provider URLs (e.g. YouTube thumbnails), caches by
  URL hash under `/tmp/noctalia-media-art/<hash>.img` (`215-217`), and downloads through the shared
  libcurl `HttpClient` (`183-210`).

---

## 5. Power profiles

**Direct D-Bus on `org.freedesktop.UPower.PowerProfiles`; `powerprofilesctl` is never invoked.**
`powerprofilesctl` does not appear anywhere in the tree, and the service file contains no process
spawning — only async `sdbus-c++` calls.

| File | Lines | Role |
|---|---|---|
| `src/dbus/power/power_profiles_service.cpp` | 359 | proxy, signal, set, cycle, IPC |
| `src/dbus/power/power_profiles_service.h` | 76 | `PowerProfilesState` |
| `src/shell/control_center/tabs/power_tab.cpp` + `.h` | 796 + 126 | popup: profile selector + battery detail |
| `src/shell/bar/widgets/power_profile_widget.cpp` | 75 | bar module: glyph only |

* Bus name / path / interface all `org.freedesktop.UPower.PowerProfiles`
  (`power_profiles_service.cpp:35-38`) — the newer unified UPower interface, not the old
  `net.hadess.PowerProfiles`.
* State = `ActiveProfile`, `Profiles` (array of `{Profile: s}` dicts, decoded and de-duplicated at
  `46-73`), `PerformanceInhibited` (`86-99`).
* **Updates:** `PropertiesChanged` on `org.freedesktop.DBus.Properties`, filtered to the three
  relevant keys (including invalidated ones), then a serialised async `GetAll`
  (`146-217`); a second refresh is queued instead of overlapping, and one timeout retry is allowed
  before the first snapshot.
* **Set:** `setPropertyAsync("ActiveProfile")` with an optimistic local update, then `refresh()`
  (`224-259`). The change callback carries an origin (`External` / `Noctalia`) so events/OSD are not
  fired for the shell's own change (`282-310`).
* **Cycle:** canonical order `power-saver → balanced → performance`, wrapping, restricted to the
  profiles the daemon reports (`106-128`, `261-280`).
* **Popup contents:** the control center "Power" tab renders a card with a three-way segmented
  selector built from the daemon's profile list, labelled from i18n, plus `PerformanceInhibited`
  text (`power_tab.cpp:261-320`, sync at `685+`), and a separate battery card (percent, state,
  time, rate, per-battery charge limits).
* **Bar module:** a single glyph (`balanced` / `performance` / `powersaver`) with no text
  (`power_profile_widget.cpp:17-30`, `syncState` 55-75). Left click is the action
  `power-cycle next`, right/scroll are `prev` (`src/shell/bar/widget_gesture_defaults.cpp:67-70`),
  routed through IPC (`power_profiles_service.cpp:312-359`).

---

## 6. System tray

**Fully custom StatusNotifierItem host + `com.canonical.dbusmenu` client on `sdbus-c++`.** No
libappindicator, no `dbusmenu-glib`, no `StatusNotifier` library.

| File | Lines | Role |
|---|---|---|
| `src/dbus/tray/tray_service.cpp` | 2,207 | watcher role, item registry, metadata, dbusmenu cache |
| `src/dbus/tray/tray_service.h` | 169 | `TrayItemInfo`, `TrayMenuEntry`, API |
| `src/shell/tray/tray_menu.cpp` | 1,331 | dbusmenu → context menu UI, submenus, events |
| `src/shell/tray/tray_menu.h` | 120 | |
| `src/shell/tray/tray_drawer_panel.cpp` | 199 | optional grid "drawer" panel |
| `src/shell/tray/tray_identifier.h` | 291 | item id ↔ bus name/object path canonicalisation |
| `src/shell/tray/tray_theme_path_index.cpp` | 247 | worker-thread index of private `IconThemePath` trees |
| `src/shell/bar/widgets/tray_widget.cpp` + `.h` | 1,188 + 133 | bar icons, hover, click routing |
| `src/dbus/tray/fcitx_status.cpp` | 52 | input-method indicator helper |

Names: watcher `org.kde.StatusNotifierWatcher` at `/StatusNotifierWatcher`; item
`org.kde.StatusNotifierItem`; menu `com.canonical.dbusmenu`; default item path
`/StatusNotifierItem` (`tray_service.cpp:23-32`).

* **Watcher:** on start it detects whether another watcher owns the name (`571-624`). If not, it
  **becomes the watcher** — exports `RegisterStatusNotifierItem`, `RegisterStatusNotifierHost`,
  the `RegisteredStatusNotifierItems` / `IsStatusNotifierHostRegistered` properties and the
  `StatusNotifierItemRegistered/Unregistered` signals, and requests the bus name itself
  (`643-706`). If a watcher already exists (`kded6`, etc.) it becomes a **client**: registers
  `org.kde.StatusNotifierHost-<pid>` and reads `RegisteredStatusNotifierItems` (`707-760`). It also
  watches for the watcher's owner changing and switches role (`571-600`).
* **Discovery:** `ListNames` filtered by `org.kde.StatusNotifierItem-` /
  `org.freedesktop.StatusNotifierItem-` / `org.ayatana.StatusNotifierItem-` prefixes
  (`1576-1596`, `40-45`), with retries when an item's metadata is not yet published.
* **Item updates:** each item proxy subscribes to `NewIcon`, `NewAttentionIcon`, `NewOverlayIcon`,
  `NewToolTip`, `NewStatus`, `NewTitle`, plus `PropertiesChanged`, and re-reads the item
  (`1866-1896`). Item properties read: `Id`, `Category`, `Status`, `IconName`,
  `IconThemePath`, `IconPixmap`, `OverlayIcon*`, `AttentionIcon*`, `Menu`, `Title`,
  `ToolTip`, plus the process name from the bus connection's PID.
* **Icon rendering** (`tray_widget.cpp:982-1130`):
  1. named icon resolved through `IconResolver` (XDG icon theme, SVG/PNG, 873 lines in
     `src/system/icon_resolver.*`);
  2. `IconThemePath`-private trees served by a background-scanned index
     (`tray_theme_path_index.cpp`), with the app's private icon winning over the theme;
  3. raw ARGB32 pixmap fallback: the largest `IconPixmap` is uploaded directly as a texture via
     `Image::setSourceRaw(..., PixmapFormat::ARGB, ...)` (`tray_widget.cpp:704-730`), with optional
     app-icon colorisation;
  4. overlay icons and attention icons composited as extra image nodes (`744-790`).
* **dbusmenu** (`tray_service.cpp:885-1300`, `tray_menu.cpp`):
  `AboutToShow` (root primed only once per cache, `1022-1045`), `GetLayout` per parent
  (`1081-1100`), `GetGroupProperties` for dirty ids (`952-994`), `LayoutUpdated` signal handling
  with revision de-duplication (`1256-1290`), `Event("clicked"/"closed"/…)`
  (`sendMenuEvent`), and paired `opened`/`closed` notifications, which the code notes Electron
  needs to avoid state drift (`tray_service.h:80-87`). Submenus are loaded lazily on open.
  Menu rows are rendered by the shared context-menu control; the menu itself is an `xdg_popup`
  parented to the bar or drawer surface (`tray_menu.cpp:669-800`).

---

## 7. Custom vs third-party, by feature

| Feature | Custom implementation | Third-party used | Size (lines) |
|---|---|---|---|
| Layer-shell wrapper | Yes: thin hand-written wrapper over generated `zwlr_layer_shell_v1` code | `wayland-client`, protocol XML + `wayland-scanner` | 632 (`layer_surface.*` + `layer_shell.*`) |
| Panels + placement | Yes: all geometry arithmetic, reveal animation, keyboard plans | layer-shell, `wp_viewport`, `hyprland-focus-grab-v1` | 5,859 (`src/shell/panel/`) |
| `xdg_popup` menus | Yes: positioner config per edge, grab handling, chrome | `xdg-shell`, `hyprland-focus-grab-v1` | 447 (`popup_surface.*`) + 128 (`popup_chrome.cpp`) |
| MPRIS | Yes: discovery, proxies, selection policy, position projection, art cache | `sdbus-c++`, `libcurl` | 3,466 + 1,712 UI + art download |
| Power profiles | Yes: proxy, decode, set, cycle, IPC | `sdbus-c++` only | 435 + 922 UI + 75 widget |
| System tray | Yes: SNI watcher **and** client, dbusmenu client, icon index, menu UI | `sdbus-c++`, `IconResolver` (own), SVG/PNG codecs | ~6,000 |
| Rendering / UI | Yes: scene graph, controls, shaders, text pipeline | EGL/GLES2, Pango/Cairo/FreeType/FontConfig/HarfBuzz | `lib/render` 15,939 + `lib/ui` 22,135 |

There is no third-party bar, panel, popup, MPRIS, power, or tray component. The only third-party
code that is *vendored* is Wuffs (image decode, 86,865-line C file), Luau (plugins), fzy (fuzzy
match), and Material Color Utilities (`third_party/`, `lib/third_party/`).

---

## 8. Total code size and runtime dependencies

### Size

| Scope | Files | Lines |
|---|---|---|
| `src/` (application: bar, panels, services, config, compositor backends) | 1,174 | 308,129 |
| `lib/` (own code: core, i18n, render, ui, util, wayland) | 243 | 48,382 |
| **Total own C++** | **1,417** | **356,511** |
| `tests/` | — | 41,548 |
| Vendored Wuffs (single `.c`) | 1 | 86,865 |

Largest subsystems: `src/shell` 161,815 (578 files, of which `bar` 26,698 and `settings` 31,467),
`lib/ui` 22,135, `src/dbus` 19,716, `src/scripting` 17,308 (Luau plugin API), `src/system` 17,192,
`src/config` 16,958, `lib/render` 15,939, `src/compositors` 14,170, `src/theme` 13,802,
`src/capture` 11,936, `lib/wayland` 6,105.

Scale context: the **bar module tree alone** is 68 widget `.cpp` files / 18,703 lines (bar core plus
widgets: 26,698 lines); the panel system is 5,859 lines; the settings UI is 31,467 lines; the theme
engine 13,802. Noctalia is a full desktop shell, not a bar.

### Runtime dependencies that matter

Declared in `meson.build:66-115` and `lib/meson.build:44-60`:

| Dependency | Why it is needed | Needed for the bar alone? |
|---|---|---|
| `wayland-client`, `wayland-protocols`, `wayland-scanner` | everything | yes |
| EGL (`egl` / `wayland-egl` / `epoxy` fallback) | buffer presentation | yes |
| `glesv2` (or `epoxy`) | rendering | yes |
| `cairo`, `pango>=1.50`, `pangocairo`, `pangoft2`, `cairo-ft`, `freetype2`, `fontconfig`, `harfbuzz` | text | yes |
| `xkbcommon` | key handling, layouts | yes |
| `sdbus-c++` | **all** D-Bus clients/services | yes (MPRIS, power, tray, UPower, backlight…) |
| `glib-2.0`, `gobject-2.0`, `gio-2.0` | desktop-entry lookup/launch, icon theme, `url_open` | no (app launching) |
| `tomlplusplus` | TOML config | yes |
| `nlohmann_json` | IPC, theme JSON, plugin data | yes |
| `libcurl` | album art, weather, update checks | no |
| `libpipewire-0.3`, `wireplumber-0.5` | volume, mixer, visualiser | no (vol module) |
| `librsvg-2.0`, `libwebp`(+demux), `libjxl` | SVG/WebP/JPEG-XL image decode (icons, wallpapers) | yes-ish (SVG icons) |
| `libical` | calendar | no |
| `md4c` | markdown (changelogs, notes) | no |
| `libsecret-1`, `libsodium`, `polkit-agent-1`, `polkit-gobject-1`, `pam` | secret storage, lock screen, polkit prompts | no |
| `libqalculate` | calculator in launcher | no |
| `libwebp`, `sndfile` | screenshot output, UI sounds | no |
| `jemalloc` (optional, glibc) | allocator | optional |
| Vendored: Wuffs, Luau, fzy, Material Color Utilities | image decode, scripting, fuzzy search, palette | Wuffs yes, rest no |

No Qt, no GTK, no Quickshell, no wlroots, no systemd-logind link (logind is reached over D-Bus),
no `power-profiles-daemon` CLI, no `dbusmenu-glib`.

---

## 9. Observations relevant to Obar's stack decision

* All shell chrome (bar, panels, dock, OSD, notifications) is a layer-shell surface; panels are
  **not** `xdg_popup`s. The cost of this choice is that all placement math is manual: 3,260 lines
  in `panel_manager.cpp` covering bar-edge anchoring, shadow bleed, concave bar corners, multi-bar
  outputs, clamp margins, and reveal animation.
* `xdg_popup` is used only for menus/dropdowns/tooltips, where the compositor does the flipping
  and constraint adjustment for you, at the cost of a per-bar-edge anchor/gravity table
  (`tray_menu.cpp:135-198`).
* Two compositor quirks are documented in the code comments and cost real complexity: Hyprland
  needs either `hyprland_focus_grab_v1` or `Exclusive` keyboard interactivity for pointer delivery
  (`panel_click_shield.h:23-33`), and layer-shell popups inherit the parent's keyboard
  interactivity, so a `None` bar makes ESC unreachable until it is bumped to `OnDemand`
  (`tray_menu.cpp:746-763`).
* MPRIS, power profiles, and the tray are each a self-contained service behind a change callback;
  none of them poll on a fast timer (MPRIS projects position locally, power profiles is
  signal-only, the tray is signal-only). That matches Obar's event-driven convention.
