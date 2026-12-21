# TODO

Active roadmap for **OBAR**. Current architecture, invariants, and benchmark baseline live in [PROGRESS.md](PROGRESS.md); deferred release, packaging, and repository operations live in [check-later.md](check-later.md).

## Wallpaper & Configuration

- [ ] **Configurable wallpaper provider & single config filename**
  - Keep `swaybg` as the default wallpaper provider (avoiding unnecessary fallback chains).
  - Allow users to explicitly select a wallpaper provider in config (e.g. `swaybg`, `awww`/`swww`, `hyprpaper`, `wpaperd`, `mpvpaper`, `wbg`).
  - Evaluate renaming the single config file from `layout.json` to `config.json` while strictly maintaining **one** config file total and preserving clean backward-compatible migration for existing `layout.json` files.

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
- [ ] **`opill` companion expansion (post-feasibility)**
  - Feasibility prototype (`cmd/opill` + `internal/island`) verified at `13.60 MiB` idle PSS and `143.5 µs` avg draw @ native `144 Hz` (`1.90%` CPU). See [docs/research/opill-feasibility.md](docs/research/opill-feasibility.md).
  - Potential next steps if promoted: multi-output / hot-plug tracking, notification preview morph (`internal/notify`), local MPRIS cover art in expanded mode (`internal/artwork`), rounded corner input regions, and optional `flake.nix` package output.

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
- **Plugin API, config DSL, or separate theme files**: OBAR stays a single-binary bar with one JSON config file and theme tokens compiled in `internal/theme/theme.go`.
