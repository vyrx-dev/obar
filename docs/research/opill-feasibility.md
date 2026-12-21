# `opill` Dynamic Island Feasibility Study & Benchmarks

**Verdict: Strongly feasible — pure Go + `wl_shm` software rendering easily hits native 144 Hz morphs at ~10–14 MiB PSS and < 2% CPU with zero GPU/toolkit runtime.**

## 1. Objective & Scope

Evaluate whether a Dynamic Island-style Wayland companion (`cmd/opill`) built on OBAR's native Go + `wl_shm` + FreeType stack can deliver smooth 60 Hz and 144 Hz morphing pills with low memory and CPU overhead, **without** coupling into `internal/bar` or `internal/menu` and **without** regressing `obar`'s `< 25 MiB` idle PSS invariant.

### Prototype Scope (v1 Feasibility)

- **Sibling executable**: `cmd/opill` + `internal/island` reusing `internal/wl`, `internal/render`, `internal/theme`, `internal/clock`, `internal/niri`, `internal/mpris`, `internal/audio`, `internal/brightness`, and `internal/system` (`Sampling{Recording: true}` only + shared `StopOrRunRecording`).
- **Zero bar/menu coupling**: verified zero imports of `internal/bar` or `internal/menu`.
- **Priority state machine**: `OSD` (1.6 s hold on brightness/volume change; silent startup baseline) > `Expanded` (click-to-expand media/status controls, 8 s inactivity collapse) > `Workspace` (1.4 s pulse on focused workspace switch) > `Media` (compact resting media pill) > `Clock` (resting `HH:MM`), plus a persistent clickable `Recording` badge.
- **Zero idle timers**: animations advance exclusively via `wl_surface.frame` callbacks while a morph is in flight, and a single one-shot hold timer is armed only when `State.NextExpiry()` reports an active hold.
- **Bounded surface tiers (zero per-frame `wl_shm` reallocation)**:
  - `Compact` (`320 × 44` logical px): covers all Clock, Workspace, Media, and OSD morphs with **0 buffer reallocations**.
  - `Expanded` (`360 × 124` logical px): upgraded only on expand entry and shrunk back to `Compact` only after the collapse morph settles.
- **Frame-coherent regions**: `LayerSurface.InputRegion` mirrors `BlurRegion` inside `LayerSurface.paint()`, deriving pixels, click-through input region, and rounded blur region from the exact same `paintedGeom` snapshot.

## 2. Benchmark Environment

- **Host CPU**: AMD Ryzen 5 5600H with Radeon Graphics (12 threads)
- **Display & Compositor**: `eDP-1` `1920×1080 @ 144.003 Hz` (scale `1×`), Niri Wayland compositor
- **Binary size (`cmd/opill`)**: `7.17 MB` (`7,165,576` bytes) default; **`4.90 MB`** (`4,898,848` bytes) stripped (`-ldflags="-s -w"`)
- **Measurement tools**:
  - Go microbenchmarks: `nix develop --command go test -bench=. -benchmem ./internal/island`
  - Live Wayland runs: `scripts/measure-opill.sh` with isolated temporary `XDG_CONFIG_HOME` and `XDG_CACHE_HOME`

## 3. Live Wayland Results (Native 144 Hz `eDP-1`)

| Workload | Window | `first_frame_us` | **PSS** | `Pss_Anon` / `File` / `Shmem` | `VmRSS` | **CPU %** | Ticks | Child Ticks | Ctx Sw | Threads | Drawn / Frame CBs | Avg / Max Draw |
|---|---|---:|---:|---|---:|---:|---:|---:|---:|---:|---|---:|
| **Warm Idle** (`settle=12s`) | `60 s` | `244,463` | **13.60 MiB** | `7,556` / `6,314` / `56 kB` | `17.80 MiB` | **0.25%** | `15` | `0` | `941` | `14` | — | — |
| **Active Morph 60 Hz** (`-bench-morph 15s -bench-hz 60`) | `10 s` | `102,895` | **12.19 MiB** | `6,112` / `6,314` / `56 kB` | `16.39 MiB` | **1.20%** | `12` | `0` | `4,447` | `13` | `267` / `268` | **`154.3 µs`** / `570 µs` |
| **Active Morph 144 Hz** (`-bench-morph 15s -bench-hz 144`) | `10 s` | `97,171` | **9.82 MiB** | `6,056` / `6,314` / `56 kB` | `16.33 MiB` | **1.90%** | `19` | `0` | `10,903` | `16` | `577` / `578` | **`143.5 µs`** / `500 µs` |

*Active morph runs continuously cycle `Clock → OSD → Workspace → Expanded → Clock` every 3.5 s (including Compact ↔ Expanded tier transitions) while connected to the live 144 Hz compositor. `Pss_Shmem` remained `56 kB` across all three runs, confirming zero shm pool leak or churn. `Frame CBs` counts compositor `wl_surface.frame` callbacks (readiness for the next commit, not `wp_presentation` scanout feedback).*

### Frame-Budget Headroom (Live 1× @ 144 Hz)

- **60 Hz budget (`16,667 µs/frame`)**: live average `154.3 µs` = **0.93%** of frame budget (max `570 µs` = **3.42%**).
- **144 Hz budget (`6,944 µs/frame`)**: live average `143.5 µs` = **2.07%** of frame budget (max `500 µs` = **7.20%**), with `578` compositor `wl_surface.frame` callbacks matching the `577` drawn morph frames plus initial commit.

## 4. Go Software-Renderer Microbenchmarks (1× and 2× HiDPI)

Measured on AMD Ryzen 5 5600H (`go test -bench=. -benchmem ./internal/island`):

| Benchmark | Frames / Op | Time / Op | **Time / Frame** | % of Target Frame Budget | Alloc / Op |
|---|---:|---:|---:|---:|---|
| `BenchmarkDrawClock1x` | 1 | `66.1 µs` | **`66.1 µs`** | 0.95% @ 144 Hz | `5 B`, `1 alloc` |
| `BenchmarkDrawClock2x` | 1 | `175.7 µs` | **`175.7 µs`** | 2.53% @ 144 Hz | `5 B`, `1 alloc` |
| `BenchmarkDrawExpandedMedia1x` | 1 | `264.3 µs` | **`264.3 µs`** | 3.81% @ 144 Hz | `7 B`, `1 alloc` |
| `BenchmarkDrawExpandedMedia2x` | 1 | `782.7 µs` | **`782.7 µs`** | 11.27% @ 144 Hz | `16 B`, `1 alloc` |
| `BenchmarkMorphClockToOSD60Hz1x` | 14 (220 ms) | `1.11 ms` | **`79.0 µs`** | 0.47% @ 60 Hz | `57 B`, `14 allocs` |
| `BenchmarkMorphClockToOSD60Hz2x` | 14 (220 ms) | `3.06 ms` | **`218.3 µs`** | 1.31% @ 60 Hz | `65 B`, `14 allocs` |
| `BenchmarkMorphClockToOSD144Hz1x` | 32 (220 ms) | `2.55 ms` | **`79.6 µs`** | 1.15% @ 144 Hz | `131 B`, `32 allocs` |
| `BenchmarkMorphClockToOSD144Hz2x` | 32 (220 ms) | `7.04 ms` | **`220.0 µs`** | 3.17% @ 144 Hz | `150 B`, `32 allocs` |
| `BenchmarkMorphCompactToExpanded144Hz1x` | 32 (220 ms) | `8.01 ms` | **`250.4 µs`** | 3.61% @ 144 Hz | `419 B`, `38 allocs` |
| `BenchmarkMorphCompactToExpanded144Hz2x` | 32 (220 ms) | `23.17 ms` | **`724.1 µs`** | 10.43% @ 144 Hz | `715 B`, `40 allocs` |

Even in the worst-case **2× HiDPI (`720 × 248` physical px) Compact → Expanded morph at 144 Hz**, software rendering averages `724 µs/frame` (**10.4%** of the `6.94 ms` 144 Hz budget) with ~1.25 allocations per frame.

## 5. Comparison Against OBAR Baseline

| Binary | Warm Idle PSS (60 s) | Warm Idle CPU % (60 s) | Stripped Binary | Notes |
|---|---:|---:|---:|---|
| **`obar`** (`2dc7d1b`, 15 modules) | `22.46 MiB` | `0.27%` (`16` ticks) | `~12 MB` | Full top/bottom bar + 12 interactive cards + tray + wallpaper picker |
| **`opill`** (prototype, 5 island modes) | `13.60 MiB` | `0.25%` (`15` ticks) | `4.90 MB` | Top-centered morphing pill; zero bar/menu coupling |

## 6. Conclusions & Next Steps (If Expanding `opill`)

1. **Pure Go + `wl_shm` is more than fast enough for 144 Hz**: no OpenGL/Vulkan/Qt/GTK runtime is needed to keep morphs silky smooth at 1× or 2× scale.
2. **Memory and idle CPU stay strictly minimal**: `13.60 MiB` warm idle PSS (and `9.82–12.19 MiB` during active morphs) with `0.25%` idle CPU and `56 kB` `Pss_Shmem`.
3. **Recommended follow-up scope if promoted beyond prototype**:
   - Multi-output awareness (follow focused Niri output or mirror across outputs) and `wl_output` hot-plug handling.
   - Optional notification preview morph mode (reusing `internal/notify`) and local MPRIS cover art thumbnail in `ModeExpanded` (reusing `internal/artwork`).
   - Rounded input-region rects matching the pill silhouette for strict corner click-through, plus optional `flake.nix` package output once UX is finalized.
