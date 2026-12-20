# OBAR Public Release Cleanup & Audit Tracker

Tracking document for preparing `vyrx-dev/obar` for public release: codebase audit, dead-code removal, structural cleanup, idle memory/CPU benchmarks, CI & repository readiness, and versioning strategy.

**Baseline revision:** `1351a05` (`main`, post-PR #128)
**Scope:** OBAR's own `cmd/`, `internal/`, `scripts/`, `.github/`, `flake.nix`, and root docs. Reference checkouts (`omarchy/`, `noctalia/`, `Tide-island/`, `tanujnotes.github.io/`) are strictly excluded. `website/` and launch video assets are untouched until the main codebase is signed off.

---

## 1. Skill Evaluation (Evaluated Before Adoption)

None of the six evaluated skills were blindly installed; each was read directly and judged for relevance to a native Go/Wayland codebase:

| Skill | Verdict | Rationale |
|---|---|---|
| `Leonxlnx/taste-skill` | **Skip** | Web art direction / frontend design / browser-check skill for generic AI web pages. Not relevant to Go/Wayland codebase cleanup (`website/` is deferred). |
| `deslop` (`cursor/plugins/deslop`) | **Use as review lens** | Strong checklist for trimming dead comments, abnormal defensive checks, deep nesting, and unnecessary wrappers with minimal behavior-preserving edits (ignoring TS-specific rules). |
| `thermo-nuclear-code-quality-review` (`cursor/plugins/thermo-nuclear-code-quality-review`) | **Use selectively** | Directly useful for auditing god-files (`internal/menu/menu.go` 7,658 LOC, `cmd/obar/main.go` 6,938 LOC), tangled conditionals, and redundant helpers — applied pragmatically without over-abstracting. |
| `improve-codebase-architecture` (`mattpocock/skills`) | **Use principles only (do not install)** | John Ousterhout "deep module" framing and hot-spot decomposition are useful for splitting `main.go`/`menu.go`/`bar.go` into cohesive package-local files. Skip its ADR/GLOSSARY/RFC ceremony; do not install via `npx` (flagged on skills.sh). |
| `grill-me` (`mattpocock/skills`) | **Low relevance** | Interactive interview protocol; only useful when confirming irreversible decisions (e.g., resetting git tags/releases to `v0.1.0`). |
| `create-verification-skill` (`cursor/plugins`) | **Redundant** | OBAR already has `agents/skills/testing-and-performance/SKILL.md` and `scripts/measure-idle.sh`. Sharpening `scripts/measure-idle.sh` directly is higher value than generating a duplicate skill. |

---

## 2. Idle Performance & Memory Benchmark Ledger

**Target:** Idle PSS **< 25 MiB** with zero feature or responsiveness regressions.
**Standardized measurement conditions:** Quiet host, `nix develop`, isolated temp `XDG_CONFIG_HOME` populated with a read-only copy of `~/.config/obar/layout.json` (never modifying the user's real config or flipping the bar to bottom) and isolated temp `XDG_CACHE_HOME` populated with a read-only copy of `~/.cache/obar`, `OBAR_BENCH_SETTLE=12` (so startup `wallpaper.Warm` finishes before the 60 s idle window), `OBAR_BENCH_INTERVAL=60`.

| Stage / Revision | Mode | `first_frame_us` | **Idle PSS** | `Pss_Anon` / `File` / `Shmem` | `VmRSS` | CPU % (60s) | Ticks (60s) | Child Ticks | Ctx Sw (60s) | Threads | Binary Size |
|---|---|---:|---:|---|---:|---:|---:|---:|---:|---:|---:|
| Baseline `1351a05` (`main`) | Startup-inclusive (`settle=4s`, empty cache) | `264,366` | **23.27 MiB** (`23,825 kB`) | `9,596` / `13,805` / `424 kB` | `28.20 MiB` | `0.83%` | `50` | `—` | `13,985` | `18` | `16.63 MB` |
| Baseline `1351a05` (`main`) | **Warm idle** (`settle=12s`, warm cache copy) | `261,189` | **22.79 MiB** (`23,334 kB`) | `9,420` / `13,490` / `424 kB` | `27.84 MiB` | `0.32%` | `19` | `—` | `1,526` | `16` | `16.63 MB` |
| Post-PR #131 (`efb3f73`) | **Warm idle** (`settle=12s`, fixed `measure-idle.sh`) | `360,766` | **22.89 MiB** (`23,441 kB`) | `9,236` / `13,781` / `424 kB` | `28.11 MiB` | `0.52%` | `31` | `0` | `2,776` | `16` | `16.63 MB` |
| Post-PR #133 (`3f7c7a5`) | **Warm idle** (`settle=12s`, live desktop + warm scan active) | `381,078` | **23.57 MiB** (`24,132 kB`) | `10,292` / `13,416` / `424 kB` | `29.27 MiB` | `0.60%` | `36` | `0` | `3,379` | `19` | `16.70 MB` (`12 MB` stripped Nix build) |
| Post-PR #133 (`3f7c7a5`, live bar) | Live session snapshot (`PID 147946`, post-warm) | `259,887` | **23.13 MiB** (`23,690 kB`) | `9,920` / `13,346` / `424 kB` | `28.15 MiB` | — | — | — | — | — | `16.70 MB` |
| **Post-PR #142 (`f9aae41`, final)** | **Warm idle** (`settle=12s`, warm cache copy, quiet host) | `599,414` | **22.09 MiB** (`22,619 kB`) | `9,240` / `13,167` / `212 kB` | `27.00 MiB` | `0.72%` | `43` | `0` | `2,275` | `17` | `16.70 MB` (`12 MB` stripped Nix build) |

*(Note: Final warm-idle PSS is **22.09 MiB** — 715 kB below the 22.79 MiB warm baseline and **2.91 MiB under the 25 MiB target**, with `Pss_File` down to `13,167 kB`, `0` child ticks, flat `17 -> 17` threads, and `wallpaper_warm_logged=1` settling cleanly inside the 12 s settle window.)*

---

## 3. Verified Codebase Audit Findings (Commit `1351a05`)

Every finding below was verified by reading source files, tracing callers, and running `deadcode` + `golangci-lint` across `cmd/` and `internal/` (109,954 Go LOC: 58,136 prod + 51,818 test).

### P0 — Correctness & Concurrency Bugs
- [x] **P0.1 — Confirmation dialog survives close/reopen** (`internal/menu/menu.go`): Fixed in PR #130 (`7eabfa4`); `m.confirm` retired safely on Close/reopen and cancel callbacks run at most once outside `m.mu`.
- [x] **P0.2 — Published split-slider snapshot mutated in-place** (`internal/menu/menu.go`): Fixed in PR #130 (`7eabfa4`); copy-on-write cloning applied before split-slider mutations.

### P1 — Resource Retention, Lifecycle Bugs & High-Impact Dead Code / Duplication
- [x] **P1.1 — Disk/timer/notification self-dismissal cleanup gap** (`cmd/obar/main.go`): Fixed in PR #132 (`5dc4069`) via unified `closeMenuBatch`.
- [x] **P1.2 — Closed reusable cards retain `m.items`, cover art & plaintext prompt data** (`internal/menu/menu.go`): Fixed in PR #130 (`7eabfa4`); settled close releases transient card content and masked prompt draw snapshots never store plaintext.
- [x] **P1.3 — `closeMenus()` reconciles demand 13 times per close** (`cmd/obar/main.go`): Fixed in PR #132 (`5dc4069`); `closeMenuBatch` reconciles demand once and consolidates the 7 optional backends into one table.
- [ ] **P1.4 — Duplicated inotify watcher (~250 LOC)** (`internal/lastupdate/lastupdate.go` vs `internal/nixupdate/nixupdate.go`): Intentionally kept separate — avoids adding a forced abstraction package for two distinct, stable watchers with different semantics.
- [x] **P1.5 — Dead GitHub profile & legacy `cmd/obar/github.go` code + fixtures**: Removed in PR #131 (`efb3f73`).
- [x] **P1.6 — Obsolete inline password prompt in `internal/menu/menu.go`**: Removed in PR #130 (`7eabfa4`).
- [x] **P1.7 — Multi-source-of-truth catalogues**: Unified in PR #132 (`5dc4069`) across `cmd/obar/commands.go`, `internal/bar/bar.go`, `cmd/obar/lifecycle.go`, and `internal/settings/settings.go`.
- [x] **P1.8 — Benchmark accuracy & settle window**: Fixed in PR #129 (`cb5e440`), PR #131 (`efb3f73`), and PR #134 (`a543272`: `smaps_rollup` PSS, `/proc/$pid/stat` process-wide + child CPU ticks, `OBAR_BENCH_SETTLE=12`, accurate warm log check).

### P2 — Dead Symbols, Helper Duplication, Cross-Distro Polish & Static Lint
- [x] **P2.1 — Dead production symbols & unused test helpers**: Removed in PR #131 (`efb3f73`, **-877 net LOC**, 0 new files, 2 dead JSON fixtures deleted).
- [x] **P2.2 — `golangci-lint` issues (non-generated files)**: Resolved in PR #130 & PR #131 (`golangci-lint run ./...` -> **`0 issues.`** with `.golangci.yml`).
- [x] **P2.3 — High-value helper deduplication**: Completed in PR #132 (`5dc4069`, **-522 net LOC**): generic `saveSequencer[T]` replacing 3 identical sequencers (deleted `cmd/obar/layout_save.go`), shared frosted-card row helpers across `internal/menu/feed.go` and `notification.go`, unified row-geometry traversal in `internal/menu/menu.go`, cached layout masks & single-pass center measurement in `internal/bar/bar.go`. *(Remaining small helpers like `dbusutil`/`logFailure` intentionally left separate where abstraction adds more ceremony than clarity.)*
- [ ] **P2.4 — Optional god-file file splits** (`menu.go`, `main.go`, `bar.go`): Deferred to avoid file-count bloat while paused; hot-spot geometry and lifecycle logic already simplified in place.
- [x] **P2.5 — Idle CPU & Memory optimizations**: Completed in PR #133 (`3f7c7a5`): per-scale font face deduplication (`Fallback`/`EventIcon`), narrowed `tray` D-Bus `PropertiesChanged` matches (`WithMatchArg(0, iface)`), unchanged volume/niri repaint suppression, cached-PID batched `/proc` recording scan with reused scratch buffer, and deadline-aware slow-consumer `WakeAt` scheduling.
- [x] **P2.6 — Stale docs, comments & duplicate tests**: Cleaned in PR #131 (`efb3f73`), followed by agent context/skills and final `README.md`/`DEPENDENCIES.md` passes.
- [x] **P2.7 — Cross-Linux-distro compatibility**:
  - Added optional `OBAR_RECORD_CMD` override in PR #133 (`3f7c7a5`) so non-personal setups don't depend on `~/Scripts/screenrecord`.
  - Added configurable `settings.wallpaperDir` (seeded to `<XDG Pictures>/Wallpapers` / `~/Pictures/Wallpapers`, resolved in-process from `XDG_PICTURES_DIR` -> `${XDG_CONFIG_HOME:-~/.config}/user-dirs.dirs` -> `~/Pictures` with `$HOME` sentinel handling and zero subprocess forks) and removed unnecessary multi-directory fallback scanning in PR #142 (`f9aae41`, `-29` net LOC).
  - Kept `swaybg` as default provider; pluggable wallpaper providers and evaluating a single-file `layout.json` -> `config.json` rename stay tracked in `TODO.md`.

---

## 4. Incremental PR Execution Plan

| PR | Branch | Scope | Net LOC | Status |
|---|---|---|---:|---|
| **PR #128** | `feat/osd-source-icons` | Muted gray mute + red >100% amplified OSD | — | **Merged (`1351a05`)** |
| **PR #129** | `chore/cleanup-plan-and-bench` | Add `CLEANUP.md`, roadmap items in `TODO.md`, PSS & settle controls in `scripts/measure-idle.sh` | `+217` | **Merged (`cb5e440`)** |
| **PR #130** | `fix/menu-modal-and-snapshot-safety` | Fix P0.1 (`m.confirm`), P0.2 (split-slider CoW), P1.2 (settled close release & masked prompt), P1.6 (inline prompt removal) | `+131` (`-111` prod `menu.go`) | **Merged (`7eabfa4`)** |
| **PR #131** | `refactor/dead-code-and-lint-pr3` | Remove dead code & fixtures (P1.5, P2.1), fix all lint issues (P2.2), stale docs/comments (P2.6), sharpen `scripts/measure-idle.sh` | **`-877`** | **Merged (`efb3f73`)** |
| **PR #132** | `refactor/lifecycle-and-dedup` | Cross-distro wallpaper dir fix, P1.1 self-dismissal, P1.3 `closeMenuBatch`, P1.7 catalogues, P2.3 generic `saveSequencer[T]`, shared menu helpers, `bar.go` single-pass layout | **`-522`** | **Merged (`5dc4069`)** |
| **PR #133** | `perf/idle-cpu-and-memory` | Font face dedup, narrowed tray D-Bus matches, unchanged audio/niri repaint suppression, batched/cached `/proc` scan, deadline-aware slow scheduling, `OBAR_RECORD_CMD` | `+129` | **Merged (`3f7c7a5`)** |
| **PR #134** | `chore/repo-readiness-and-docs` | `.golangci.yml`, `.github/` issue/security/dependabot templates, `flake.nix` package (`nix build` verified, `12 MB` stripped), `CLEANUP.md` & `TODO.md` updates | — | **Merged (`a543272`)** |
| **PR #142** | `feat/wallpaper-dir-setting` | Configurable `settings.wallpaperDir` defaulting to `<XDG Pictures>/Wallpapers`, hot-reload, in-process XDG parsing, remove multi-dir fallback scans | **`-29`** | **Merged (`f9aae41`)** |
| **Local branch** | `ci/workflows-and-repo-readiness` | `.github/workflows/ci.yml` + `.github/workflows/release.yml` (ready locally; requires `workflow` OAuth scope or SSH push to upload) | — | **Ready to push** |

*(Cumulative code PRs #130–#133 + #142 net change across Go codebase: **-1,168 LOC**, with `0` golangci-lint issues, full `-race` test suite green, and **22.09 MiB** warm-idle PSS.)*

---

## 5. CI, Repository Readiness & Versioning Notes

### CI & Repository Infrastructure
- **Landed in PR #134:** `.golangci.yml` (v2, `0 issues`), `.github/ISSUE_TEMPLATE/bug.yml`, `.github/ISSUE_TEMPLATE/config.yml`, `.github/SECURITY.md`, `.github/dependabot.yml`, and `flake.nix` `packages.x86_64-linux.default` (verified locally with `nix build .#default` -> `12 MB` stripped binary).
- **Ready on local branch `ci/workflows-and-repo-readiness`:** `.github/workflows/ci.yml` and `.github/workflows/release.yml` (not pushed because the current `gh` OAuth token lacks the `workflow` scope; push via SSH or after `gh auth refresh -s workflow`).
- **Automated idle benchmarks in CI:** GitHub-hosted runners lack a live Wayland compositor (`niri` / `zwlr_layer_shell_v1` + D-Bus desktop services), so keep `scripts/measure-idle.sh` as the standardized local Wayland gate.

### CodeRabbit Free / OSS Tier Evaluation
- **Private repos (Free plan):** PR summaries only (1/dev/hr) — no inline PR reviews or PR chat. Since `vyrx-dev/obar` is currently private, enabling it now adds almost no review value.
- **Public repos (Open Source tier):** Full AI PR reviews + built-in linters, but repos under 10 stars require manual `@coderabbitai review` triggers, pushes consume hourly rate limits, and automated comments overlap with our existing `golangci-lint` + `go test -race` + agent review gates.
- **Decision:** Skip adding CodeRabbit (and avoid `.coderabbit.yaml` config bloat) for now. Revisit only after going public if external contributor PR volume justifies automated first-pass triage.

### Versioning & Release Strategy Evaluation (Pending User Approval — No Tags/Releases Deleted)
Current state verified on 2026-12-20:
- Repository `vyrx-dev/obar` is currently **PRIVATE** and has **never been indexed by `proxy.golang.org`**.
- Existing tags: 17 bare semver tags (`0.1.0`..`0.8.3`), 1 `v`-prefixed tag (`v0.8.4`), plus 6 `archive/*` tags (`archive/pre-reset-cpp`, `archive/menu-design-10.4b`, `archive/wifi-*`).
- Existing GitHub releases: 18 (`0.1.0`..`0.8.3` + `v0.8.4`).
- `.git/` is **362 MB**, mostly from 10 historical `website/assets/obar.mp4` blobs (~243 MB).
- Root tracked internal logs: `PROGRESS.md` (247 KB), `PIPELINE.md` (60 KB), `TODO.md` (48 KB), plus `docs/reference/` (~8.6 MB of dev screenshots).

**Trade-off analysis for resetting pre-release versions to `v0.1.0`:**
1. **Why resetting to `v0.1.0` works cleanly *before* going public:**
   - Because the repo is private and absent from `proxy.golang.org`, there is **zero Go module proxy immutability conflict** right now.
   - It fixes the inconsistent `0.x.y` vs `v0.8.4` tag naming (Go modules require the `v` prefix: `v0.1.0`, `v0.2.0`, …, `v1.0.0`) and gives public users a clean, honest first public release (`v0.1.0` working toward `v1.0.0`).
   - Deleting the 18 pre-release GitHub Releases and their bare tags (`0.1.0`..`0.8.3`, `v0.8.4`) plus stale `archive/*` tags is safe **only if no external Nix flake or personal script pins those exact tags**.
2. **Consequences to review with the user before acting:**
   - Any local machine or Nix config referencing `github:vyrx-dev/obar/v0.8.4` or older tags would need to update to `v0.1.0` (or `main`).
   - `cmd/obar/main.go` (`const version = "0.8.4"`) and `TODO.md`/`PROGRESS.md` version references would be aligned to `0.1.0` / `v0.1.0`.
   - Separate optional decision: whether to keep full git history (362 MB clone due to old `obar.mp4` blobs) or prune historical video blobs before flipping the repo public, and whether to archive/trim internal logs (`PROGRESS.md`, `PIPELINE.md`, `docs/reference/`).
   - **Action held:** Zero tags, releases, or git history will be deleted or rewritten until explicitly approved by the user.
