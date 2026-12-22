# ADR 0017: OBAR Configuration Format and Architecture

- **Status:** Accepted (implemented for `v0.1.0`)
- **Date:** 2026-12-21
- **Scope:** Configuration format (`JSON` vs `TOML` vs alternatives) and single XDG configuration ownership for `obar`.

---

## 1. Context & Problem Statement

OBAR previously stored its configuration in `${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json` using Go's `encoding/json`. As the project prepares for its first public release (`v0.1.0`), three limitations of the current setup have become clear:

1. **No comments & high editing friction**: Users cannot annotate settings or temporarily comment out modules/paths in JSON, trailing commas fail parsing, and `modules` takes ~90 lines of repetitive `{ "id", "enabled", "section", "order" }` objects.
2. **Misleading filename**: `layout.json` now stores bar placement, tray mode, opacity, wallpaper directory, disk paths, border radius, workspace style, overlay positions, and media preferences — far beyond module layout.
3. **Interactive write-back**: `obar` persists bar drags, opacity, tray mode, workspace style, compact media mode, text modules, and player choice, so writes need a comment-preserving path that cooperates with external edits and hot reload.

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

## 3. Configuration Ownership

OBAR owns one configuration file:

- `${XDG_CONFIG_HOME:-$HOME/.config}/obar/config.toml`

- `[bar]`, `[overlays]`, `[modules]`, `[media]`, `[timer]`, `[disk]`, and `[wallpaper]` live together in that single file.
- Interactive updates use the comment-preserving TOML key patcher while preserving every user comment, blank line, unknown key, and unrelated section.
- `obar` auto-seeds a commented default `config.toml` on first run, watches it for external edits, and imports legacy `layout.json` when `config.toml` is missing.
- One display-scoped IPC socket (`$XDG_RUNTIME_DIR/obar-<display>.sock`) and one instance lock (the sibling `.instance` file) belong to the same `obar` process. No other binary, config file, or XDG directory participates.

---

## 4. Target Schema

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
# hidden = ["ai", "github"]

[media]
player = ""                  # empty = automatic
compact = false

[timer]
progress = true

[disk]
paths = ["~/Downloads", "~/Desktop", "~/Music", "~/Pictures", "~/Videos"]

[wallpaper]
dir = "~/Pictures/Wallpapers"
```

---

## 5. Backward Compatibility & Migration (`obar`)

When `obar` migrates from `layout.json` to `config.toml`:
1. If `config.toml` exists, load it directly (single source of truth).
2. If `config.toml` does not exist and legacy `layout.json` exists, import `layout.json` once into a new `config.toml` (preserving every setting and module order) while keeping `layout.json` intact, logging a single notice.
3. Missing keys fall back to the shipped defaults; unknown keys are ignored rather than crashing.

---

## 6. Consequences

- **Positive**: Clean comments, ~3× shorter and far more scannable config files, one XDG-owned path for every `obar` setting, process-local write serialization (`updateMu`) with atomic temp+rename saves (note: separate displays running separate `obar` processes still share the same TOML path), and room for future `[wallpaper]` provider settings.
- **Trade-offs**: Adds one pure-Go MIT dependency (`github.com/BurntSushi/toml`, ~200 KB stripped, updating `flake.nix` `vendorHash` and `DEPENDENCIES.md`) and requires a small, thoroughly tested comment-preserving TOML key patcher for `obar`'s interactive saves.
