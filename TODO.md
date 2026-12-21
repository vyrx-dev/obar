# TODO

Active roadmap for **OBAR**. Current architecture, invariants, and benchmark baseline live in [PROGRESS.md](PROGRESS.md); deferred release, packaging, and repository operations live in [check-later.md](check-later.md).

## Active Priority 1: `opill` Island Refinement & Multi-Resolution Scaling

- [x] **Floating pill proportions, exclusive zone, workspace morph & auto-seeded TOML config**
  - Compact floating pill (`28 px` height, `TopMargin = 6`, default `34 px` Wayland layer-shell exclusive zone flush with the pill bottom so compositor outer gaps never double-stack and windows never overlap or reflow on expand): narrow resting clock (`76×28`, resting in Clock even when media is paused), dynamic workspace width (`58–78×28` for 1–5 workspaces, `+18 px` only while recording) with `180 ms` `EaseOutQuint` dot-to-capsule focus animation (no outer halo), and clean expanded header without redundant `ws` text.
  - Auto-seeds `${XDG_CONFIG_HOME:-$HOME/.config}/opill/config.toml` with inline comments (`surface_opacity`, `exclusive_zone`, `output`, `media.player`) on first run (never overwriting user edits) alongside CLI overrides (`-opacity`, `-output`, `-config`).
- [ ] **Cross-resolution & refresh-rate performance verification (`obar` + `opill`)**
  - Ensure both `obar` and `opill` perform smoothly across common display scales and resolutions (`1080p 1×`, `1440p 1×/1.5×`, `4K 2×`, `3×`, ultrawide) and refresh rates (`60`, `120`, `144`, `240 Hz`), measuring PSS/RSS, CPU, and draw-time headroom after every meaningful addition.
- [ ] **Post-`v0.1.0` `opill` interactive & media polish (references saved in `docs/research/references/`)**
  - **Click-outside-to-dismiss** expanded pill via a lazy transparent click-catcher layer surface mapped only while expanded (zero idle overhead).
  - **Compact playing media pill** (`opill-compact-media-eq-reference.png`): local rounded album cover art (`internal/artwork`, `file://`/`data:` only) on the left instead of a generic icon, track title centered, and a subtle animated 5-bar equalizer on the right while actively playing.
  - **Cleaner expanded media card** (`opill-expanded-media-reference.png`): rounded album cover art, bold title + muted artist, compact equalizer, clickable seek/progress bar with elapsed/total timestamps, and centered transport controls.
  - **Right-click quick settings & wallpaper carousel** (`opill-wallpaper-carousel-reference.png`, `pond-annotated-diagram-inspiration.png`): priority-ordered quick settings menu (Wi-Fi, Bluetooth, Volume, Power/Battery, etc.) plus shared rounded wallpaper selector carousel reusing `internal/wallpaper` (shared config, thumbnail cache, and detached persistent wallpaper state with `obar`).
  - **Later companion additions**: attached top-edge notch style with concave outer corners, multi-output / hot-plug tracking, notification preview morph (`internal/notify`), rounded corner input regions, and optional `flake.nix` package output. See [docs/research/opill-feasibility.md](docs/research/opill-feasibility.md).

## Active Priority 2: Configuration Architecture & Wallpaper

- [x] **Migrate configuration to TOML (`config.toml`), shared detached wallpaper management & seamless switching**
  - See [docs/decisions/0017-config-architecture.md](docs/decisions/0017-config-architecture.md).
  - Separate sibling XDG configs with shared conventions: `~/.config/obar/config.toml` and `~/.config/opill/config.toml`.
  - Comment-preserving surgical TOML key patcher for `obar` interactive saves + automatic backward-compatible import from legacy `layout.json`.
  - Detached `swaybg` wallpaper management (`internal/wallpaper`, `Setsid` + shared `pidfd`-verified runtime registry) so switching shells never drops or flickers the wallpaper.
  - Built-in seamless shell switcher (`obar --switch` / `opill --switch` via `internal/shellswitch`, flock session locks + race-free `pidfd` shutdown) so `obar` and `opill` never overlap or leave stale exclusive zones.
- [ ] **Configurable wallpaper provider**
  - Keep `swaybg` as the default wallpaper provider (avoiding unnecessary fallback chains).
  - Allow users to explicitly select a wallpaper provider in `[wallpaper]` config (e.g. `swaybg`, `awww`/`swww`, `hyprpaper`, `wpaperd`, `mpvpaper`, `wbg`).

## Queued Priority 3: Website & Documentation Redesign (After Island + Config)

- [ ] **Redesign `website/` into structured brand documentation (gated until `opill` + TOML config are finalized)**
  - See [docs/research/website-redesign.md](docs/research/website-redesign.md) and local references in `docs/research/references/` (gitignored).
  - Completely remove the web Layout Editor (`builder.html`/`builder.js`/`builder.css`) and interactive Menu Previews (`modules.html` workbench + `site.js`/`style.css` rules) with zero dead code or stale links.
  - Adopt annotated real-UI anatomy diagrams with dashed leader callouts (inspired by `https://www.butterfly.so/pond` docs), clear task-oriented documentation, `npx skills add Leonxlnx/taste-skill`, consistent visual identity across site/docs/screenshots/`obar`/`opill`, and **Practicality > Readability > Aesthetics** with zero generic AI layouts or marketing fluff.

## Compositors & Wayland

- [ ] **Multi-compositor workspace backend**
  - Replace the Niri-only workspace client (`internal/niri`) with a pluggable compositor backend interface producing normalized workspace snapshots (focused, unfocused-monitor-active, urgent, inactive) and a `FocusWorkspace` action:
    - Standard Wayland `ext_workspace_v1` as the compositor-agnostic default
    - Compositor-specific IPC backends where richer metadata or activation is needed: Niri (`$NIRI_SOCKET`), **Umbriel**, Hyprland (`$HYPRLAND_INSTANCE_SIGNATURE`), Sway/i3 IPC (`$SWAYSOCK`), River (`zriver_status_manager_v1`), and dwl/MangoWC
- [ ] **Umbriel workspace support**
  - Add native workspace integration for the Umbriel compositor as part of or alongside the multi-compositor workspace backend.
- [ ] **Fractional scaling (`wp_fractional_scale_v1` + `wp_viewporter`)**
  - Support fractional display scale factors cleanly instead of integer-only output scaling.

## Modules & Interaction

- [ ] **Right-click text visibility toggle for icon+text modules**
  - Allow right-clicking modules that render both an icon and a value (e.g. `cpu`, `memory`, `disk`, `ai`, `github`, `updates`) to toggle text value visibility cleanly without interfering with existing middle-click icon↔text-label toggling or modules that already bind right-click actions.
- [ ] **Native OBAR screenshot (`obar --screenshot`)**
  - Built-in region/output/fullscreen capture and annotation workflow using Wayland `wlr-screencopy` + existing `internal/wl`/`internal/render` surfaces, clipboard + file save, and native toast feedback without heavy external GUI daemons. See [docs/research/screenshot.md](docs/research/screenshot.md).

## Maintainability (Deferred Post-v0.1.0)

- [ ] **Incrementally split the two large Go files**
  - Splitting `cmd/obar/main.go` and `internal/menu/menu.go` is intentionally
    deferred until after the public `v0.1.0` release: a broad pre-launch
    refactor has high regression risk for low immediate user benefit.
  - After `v0.1.0`, extract in small, test-backed steps in this order:
    - `internal/menu/menu.go` → `internal/menu/segments.go`,
      `internal/menu/sliders.go`, `internal/menu/switches.go`,
      `internal/menu/placement.go`, `internal/menu/surface.go`
    - `cmd/obar/main.go` → `cmd/obar/settings_apply.go`,
      `cmd/obar/battery_menu.go`, `cmd/obar/input_dispatch.go`,
      `cmd/obar/outputs.go`

## Explicitly Out of Scope (Unless Requested)

- **Client-side wallpaper blur fallback**: Compositors without `xray` blur (`niri` 26.04 and Hyprland support `xray`; stock Sway/labwc/river lack blur and KWin lacks `xray`) keep opaque `1.0` as the clean default rather than taking heavy client-side wallpaper snapshots.
- **Remote HTTP(S) cover art fetching**: MPRIS cover art stays local `file://` and `data:` only to avoid pulling `net/http` + TLS (~4.9 MB binary growth) into the bar.
- **Plugin API, config DSL, or separate theme files**: OBAR and `opill` stay compiled native binaries with one declarative config file each (`config.toml`, see ADR 0017) and theme tokens compiled in `internal/theme/theme.go`.
