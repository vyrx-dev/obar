# ADR 0017: Configuration Format and `obar` / `opill` Configuration Architecture

- **Status:** Accepted (implemented for `v0.1.0`)
- **Date:** 2026-12-21
- **Scope:** Configuration format (`JSON` vs `TOML` vs alternatives) and multi-binary configuration layout for `obar` and `opill`.

---

## 1. Context & Problem Statement

OBAR previously stored its configuration in `${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json` using Go's `encoding/json`. As the project prepares for its first public release (`v0.1.0`) and introduces the decoupled sibling Dynamic Island binary (`opill`), three limitations of the current setup have become clear:

1. **No comments & high editing friction**: Users cannot annotate settings or temporarily comment out modules/paths in JSON, trailing commas fail parsing, and `modules` takes ~90 lines of repetitive `{ "id", "enabled", "section", "order" }` objects.
2. **Misleading filename**: `layout.json` now stores bar placement, tray mode, opacity, wallpaper directory, disk paths, border radius, workspace style, overlay positions, and media preferences — far beyond module layout.
3. **Second binary (`opill`)**: `opill` needs a clean configuration story (`surface_opacity`, `exclusive_zone`, `output`, `media.player`, `wallpaper.dir`) without coupling it to `obar` or creating a complex multi-file inheritance system.

Because the repository is still private, this is the best moment to establish the long-term configuration architecture once.

---

## 2. Format Evaluation

| Criterion | JSON (`layout.json`) | TOML (`config.toml`) | JSONC (`hujson`) | YAML | KDL |
|---|---|---|---|---|---|
| Inline `#` comments | No | **Yes (native)** | `//` comments | Yes | Yes |
| Section navigation | Nested braces | **Clean `[sections]`** | Nested braces | Indentation-sensitive | Braced nodes |
| Human edit friction | High (quotes, commas, ~90-line module objects) | **Very low** | Medium | Medium-High (indent + type coercion footguns) | Low for Niri users, niche elsewhere |
| Ecosystem familiarity (Linux/Wayland) | Medium | **Very high** (Alacritty, Starship, Cargo, Helix, Mise) | Low | Medium | Niche (Niri/Zellij) |
| Go parser dependency | Stdlib (`0 KB`) | `BurntSushi/toml` (MIT, 0 transitive deps, ~200 KB stripped) | `tailscale/hujson` (BSD, ~100 KB) | `yaml.v3` (~500 KB, complex) | Smaller/less standard |
| Parse overhead (2–4 KB file) | < 50 µs | **< 100 µs** (startup/reload only) | < 100 µs | ~200 µs | ~150 µs |
| Interactive write-back comment safety | N/A | **Solvable via surgical line-level key patcher** | Built-in AST | Fragile | Fragile |

### Decision on Format: **TOML (`config.toml`)**

TOML provides the best balance of readability, comments, low cognitive load, tiny zero-transitive-dep Go parsing (`github.com/BurntSushi/toml`, MIT), and Linux desktop familiarity.

**Critical engineering invariant — preserving user comments on interactive writes:**
`obar` writes back user interactions (dragging the bar to `top`/`bottom`, double-clicking opacity, picking a media player, middle-clicking text-mode toggles, saving the Layout Editor). Standard TOML marshalers strip comments. Therefore:
- Reading uses strict TOML v1.0 decoding (`BurntSushi/toml`).
- Interactive updates in `obar` use a small, deterministic **comment-preserving TOML key patcher** (updating only the targeted `key = value` line inside its `[section]`, or inserting it cleanly at the end of that section, while preserving every `#` comment, blank line, and unrelated key verbatim).
- All atomic durability bounds remain unchanged: 1 MiB read/write cap, `updateMu` serialization, temp file + `fsync` + atomic rename + parent-dir sync.

---

## 3. Multi-Binary Topology (`obar` vs `opill`)

We evaluated three topologies:

1. **Separate configuration files with consistent conventions** *(Accepted)*
   - `${XDG_CONFIG_HOME:-$HOME/.config}/obar/config.toml`
   - `${XDG_CONFIG_HOME:-$HOME/.config}/opill/config.toml`
2. **Unified single config file (`~/.config/obar/config.toml` with `[obar]` and `[opill]` sections)**
   - *Rejected*: Couples standalone `opill` users to `~/.config/obar/`, creates cross-process concurrent write races whenever `obar` interactively persists bar drag/opacity/media changes while `opill` is running or hot-reloading, and clutters `obar`-only configs with unused island keys.
3. **Shared defaults file + per-app overrides (`shared.toml` + `obar.toml` + `opill.toml`)**
   - *Rejected*: Three files, precedence ambiguity, and multi-file reload complexity solely to share 2–3 keys (`surface_opacity`, `media.player`) that users often want configured differently between a full bar and a compact island anyway.

### Decision on Topology: **Separate Files, Shared Conventions**

- `obar` owns `${XDG_CONFIG_HOME:-$HOME/.config}/obar/config.toml`.
- `opill` owns `${XDG_CONFIG_HOME:-$HOME/.config}/opill/config.toml`.
- Both share the same TOML naming style (`snake_case` keys, flat predictable `[sections]`, identical enum values like `surface_opacity = "opaque" | "dim"` and `[wallpaper] dir`), and share detached persistent wallpaper management (`internal/wallpaper`) plus seamless built-in switching (`obar --switch` / `opill --switch` via `internal/shellswitch`).
- Both binaries work out of the box with sensible defaults (`obar` and `opill` both auto-seed a commented `config.toml` on first run) and accept CLI overrides for quick testing (e.g. `opill -opacity dim`).

---

## 4. Target Schemas

### `opill`: `~/.config/opill/config.toml`

```toml
# opill configuration
# Edit values below and restart opill to apply changes.

[island]
# Surface transparency: "opaque" or "dim" (compositor blur where supported)
surface_opacity = "opaque"
# Reserve top screen space via Wayland layer-shell exclusive zone so windows
# never extend underneath the floating pill (true or false)
exclusive_zone = true
# Target output connector name, e.g. "eDP-1" (empty = focused/primary output)
output = ""
# Future release: style = "floating" | "notch"

[media]
# Preferred MPRIS player key or bus name (empty = automatic)
player = ""

[wallpaper]
# Directory scanned by the wallpaper picker (empty = XDG Pictures/Wallpapers)
dir = ""
```

### `obar`: `~/.config/obar/config.toml`

```toml
# obar configuration

[bar]
position = "bottom"          # "top" | "bottom"
surface_opacity = "opaque"   # "opaque" | "dim"
border_radius = 0            # 0..16
workspace_style = "numbers"  # "numbers" | "pills"
tray_mode = "normal"         # "normal" | "drawer"

[overlays]
notify_position = "auto"     # "auto" | "top" | "bottom"
osd_position = "auto"        # "auto" | "top" | "bottom"

[modules]
left = ["workspaces"]
center = ["media"]
right = [
  "recording", "tray", "updates", "cpu", "memory", "disk",
  "ai", "github", "bluetooth", "wifi", "volume", "battery", "clock",
]
# Optional: modules rendered with text labels instead of icons
text = []
# Optional: explicitly disabled modules (any known module omitted from left/center/right is disabled)

[media]
player = ""                  # empty = automatic
compact = false

[timer]
progress = true

[disk]
paths = ["~/Downloads", "~/Desktop", "~/Music", "~/Pictures", "~/Videos"]

[wallpaper]
dir = "~/Pictures/Wallpapers"
# provider = "swaybg"        # planned: swaybg | awww | hyprpaper | wpaperd | mpvpaper | wbg
```

---

## 5. Backward Compatibility & Migration (`obar`)

When `obar` migrates from `layout.json` to `config.toml`:
1. If `config.toml` exists, load it directly (single source of truth).
2. If `config.toml` does not exist and legacy `layout.json` exists, load `layout.json` cleanly (preserving every setting and module order) and write `config.toml` on first save (or one-time migration without deleting `layout.json` until verified), logging a single notice.
3. Missing keys always fall back to sensible shipped defaults; unknown keys are ignored with a one-time warning rather than crashing.

---

## 6. Consequences

- **Positive**: Clean comments, ~3× shorter and far more scannable config files, natural home for `opill`'s `style = "floating" | "notch"` and future `obar` wallpaper provider settings, zero cross-daemon file contention.
- **Trade-offs**: Adds one pure-Go MIT dependency (`github.com/BurntSushi/toml`, ~200 KB stripped, updating `flake.nix` `vendorHash` and `DEPENDENCIES.md`) and requires a small, thoroughly tested comment-preserving TOML key patcher for `obar`'s interactive saves.
