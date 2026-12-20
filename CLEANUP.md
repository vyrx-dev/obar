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

| Stage / Revision | Mode | `first_frame_us` | **Idle PSS** | `Pss_Anon` / `File` / `Shmem` | `VmRSS` | CPU % (60s) | Ticks (60s) | Ctx Sw (60s) | Threads | Binary Size |
|---|---|---:|---:|---|---:|---:|---:|---:|---:|---:|
| Baseline `1351a05` (`main`) | Startup-inclusive (`settle=4s`, empty cache) | `264,366` | **23.27 MiB** (`23,825 kB`) | `9,596` / `13,805` / `424 kB` | `28.20 MiB` | `0.83%` | `50` | `13,985` | `18` | `16.63 MB` |
| Baseline `1351a05` (`main`) | **Warm idle** (`settle=12s`, warm cache copy) | `261,189` | **22.79 MiB** (`23,334 kB`) | `9,420` / `13,490` / `424 kB` | `27.84 MiB` | `0.32%` | `19` | `1,526` | `16` | `16.63 MB` |

*(Subsequent PR rows will be appended here after before/after verification under identical warm-idle conditions.)*

---

## 3. Verified Codebase Audit Findings (Commit `1351a05`)

Every finding below was verified by reading source files, tracing callers, and running `deadcode` + `golangci-lint` across `cmd/` and `internal/` (109,954 Go LOC: 58,136 prod + 51,818 test).

### P0 — Correctness & Concurrency Bugs
- [ ] **P0.1 — Confirmation dialog survives close/reopen** (`internal/menu/menu.go:1153–1167, 1892–1955, 2300–2336, 1350–1395, 6601–6618`): `Close()` and reopen clear `m.prompt` but leave `m.confirm` intact; reopening and pressing Enter can invoke a stale confirmation callback (Wi-Fi forget, Bluetooth forget, pairing).
- [ ] **P0.2 — Published split-slider snapshot mutated in-place** (`internal/menu/menu.go:2369–2372, 2484–2487, 3601–3613`): Ordinary sliders clone `m.items` before mutation (`:6383–6396`), but split sliders (used by Volume card) mutate `m.items` in-place after publishing to atomic draw state.

### P1 — Resource Retention, Lifecycle Bugs & High-Impact Dead Code / Duplication
- [ ] **P1.1 — Disk/timer/notification self-dismissal cleanup gap** (`cmd/obar/main.go:2248–2258, 5886–5888, 5918–5920`): Self-dismissal clears active pointers before checking them, preventing `closeDiskMenu()` from invalidating the probe epoch/queued refresh; timer and notification history also lack matching self-dismissal cleanup branches.
- [ ] **P1.2 — Closed reusable cards retain `m.items`, cover art & plaintext prompt data** (`internal/menu/menu.go:2300–2326, 2455–2460`): Only wallpaper close sets `releaseDraw=true`; ordinary cached cards (e.g., Media with cover artwork) retain items and draw snapshots after close, and prompt snapshots construct plaintext text even while masked.
- [ ] **P1.3 — `closeMenus()` reconciles demand 13 times per close** (`cmd/obar/main.go:2705–2729, 2075–2200`): Each of 12 close helpers calls `reconcileDemand()`, followed by another `reconcileDemand()`, and the 7 optional backend IDs are repeated 3 times (`:2109–2158`).
- [ ] **P1.4 — Duplicated inotify watcher (~250 LOC)** (`internal/lastupdate/lastupdate.go:354–669` vs `internal/nixupdate/nixupdate.go:584–895`): Near byte-identical stop-pipe/poll inotify loop, `daysSince`/`clampDays`/`trimNul`, and `Class` thresholds.
- [ ] **P1.5 — Dead GitHub profile & legacy `cmd/obar/github.go` code + fixtures**:
  - `internal/github/profile.go:35–212`: `Followers`, `Stars`, `decodeFollowers`, `decodeStars`, `followersQuery`, `starsQuery`, `maxProfilePages`, `followersPayload`, `starsPayload` + `testdata/followers_graphql.json`, `testdata/stargazers_graphql.json` (superseded by GraphQL `Activity()`).
  - `cmd/obar/github.go:614, 813, 1207, 1371`: `githubThreadURL`, `applyGitHubActivity`, `githubRefreshTick`, `applyFollowers` + dead test clusters in `cmd/obar/github_test.go`.
- [ ] **P1.6 — Obsolete inline password prompt in `internal/menu/menu.go`**: `Item.Prompt`, `drawPromptRow` (`:5149–5212`), inline hit-testing (`:5578–5596, 5771–5787`), zero production callers (compact prompt card replaced it).
- [ ] **P1.7 — Multi-source-of-truth catalogues**: `cmd/obar/commands.go` duplicates card list across `cardCommands` (`:88`) and `cardActionForName` (`:39`); `internal/bar/bar.go:106` duplicates `settings.ModuleIDs`; `cmd/obar/lifecycle.go:26` duplicates `bar.enabledModules`; `BorderRadiusMax` duplicated in `theme.go:101` and `settings.go:37`.
- [ ] **P1.8 — Benchmark contamination**: `scripts/measure-idle.sh` settled 4s while `wallpaper.Warm` fired at 5s. *(Fixed in PR 1 via `OBAR_BENCH_SETTLE` + native `smaps_rollup` PSS reporting.)*

### P2 — Dead Symbols, Helper Duplication, God-Files & Static Lint
- [ ] **P2.1 — Dead production symbols (verified via `deadcode` & grep)**:
  - `internal/artwork/artwork.go:60, 81–121`: `Loader.Load` + `loadMu` (production uses only async `Request`).
  - `internal/osd/osd.go:25–32`: `BlurRects()` (production uses `BlurRectsForSize`).
  - `internal/notify/group.go:252–270`: `SetHover`, `SetHoverState` (production uses `SetHoverStateAt`).
  - `internal/lastupdate/arch.go:71`: `parsePacmanLog` (production uses `parsePacmanBackward`).
  - `internal/lastupdate/distro.go:24–36, 305`: `Detect()`, `DistroKind`, `Distro*` aliases.
  - `internal/tray/icons.go:255`: `iconSearch.load` (production uses `iconCache.icon`).
  - `internal/modules/workspaces.go:248`: `DrawWorkspacesAt` (production uses `DrawWorkspacesStyledAt`).
  - `internal/theme/theme.go:169`: unused `GitHubNotificationRowHeight`.
  - `internal/bar/bar.go:742`: test-only `Bar.trayExpanded`.
  - `internal/system/system.go:125`: unused `system.New`; `internal/nixupdate/nixupdate.go:160`: unused `nixupdate.New` (production uses `NewWithMask`/`NewSystem`).
  - `internal/render/font.go:32, 196`: vestigial `glyph.maskOff` (always zero).
  - `internal/wl/registry.go:334`: `min32` -> Go builtin `min`; `internal/notify/image.go:82`: `variantValue` wrapper; `internal/aiusage/aiusage.go:183`: unreachable `*ExitError` branch; `internal/network/wifi.go:324`: redundant `if/else`; `cmd/obar/layout_editor.go:94`: `sameLayoutModules` -> `slices.Equal`.
  - Unused test helpers: `cmd/obar/github_test.go:1541` (`githubItemIndex`), `internal/menu/layout_test.go:103` (`layoutGripX`), `internal/modules/tray_test.go:723` (`canvasRegionEqual`).
- [ ] **P2.2 — `golangci-lint` issues (non-generated files)**:
  - `ineffassign`: `cmd/obar/ipc.go:421`, `internal/menu/menu.go:2582, 3136`, `internal/notify/group_test.go:482`.
  - `staticcheck`: `cmd/obar/aiusage.go:748`, `cmd/obar/disk_menu.go:217`, `cmd/obar/disk_menu_test.go:549`, `internal/bar/tray_test.go:170`, `internal/menu/menu.go:4308`, `internal/notify/model.go:824`, `internal/notify/model_test.go:491`, `internal/wallpaper/resolve_test.go:59`.
  - `unconvert`: `internal/render/font.go:148`.
- [ ] **P2.3 — Copy-pasted helpers**:
  - Three identical save sequencers (`barStateSaveSequencer`, `layoutSaveSequencer`, `textSaveSequencer`) -> one generic `saveSequencer[T]`.
  - Menu frosted-card row boilerplate duplicated across `internal/menu/feed.go` and `notification.go` (`drawLine`, inset box, action box, close/action draw).
  - Bounded `commandBuffer` + runner duplicated between `internal/github` and `internal/aiusage`.
  - D-Bus typed property accessors & `dbusErrorName` duplicated across `bluetooth`, `network`, `mpris`, `tray`.
  - `logFailure` once-per-error dedup duplicated across `internal/osd/group.go`, `internal/notify/group.go`, `internal/notify/server.go`.
- [ ] **P2.4 — God-file decomposition & unified row geometry**:
  - `internal/menu/menu.go` (7,658 LOC) -> cohesive package-local files (`menu.go`, `surface.go`, `animation.go`, `rows.go`, `draw.go`, `controls.go`, `interaction.go`, `prompt.go`) + unified row geometry helper (`rowPositionLocked`/`itemAtLocked`/`rowAtLocked`).
  - `cmd/obar/main.go` (6,938 LOC) -> extract cohesive files (`wifi.go`, `battery.go`, `fonts.go`, `outputs.go`, `github_controller.go`, `media_controller.go`).
  - `internal/bar/bar.go` (1,560 LOC) -> extract `layout.go`, `snapshot.go`, `sections.go`; cache validated module mask and eliminate double center-section measurement.
- [ ] **P2.5 — Idle CPU & Memory optimization candidates (measure before/after)**:
  - Share duplicate 12 px Nerd Font face (`Fallback` & `EventIcon` in `fonts.go`) and deduplicate loaded faces by `(pattern, px)` per scale.
  - Narrow `internal/tray/tray.go:117–125` D-Bus `PropertiesChanged` match rules to SNI interfaces (avoid waking up on unrelated session-bus signals).
  - Suppress unchanged `audio` sink-display and `niri` workspace repaints.
  - Optimize `recordingRunning` `/proc` scan (`internal/system/system.go:431–471`): bounded `Readdirnames` batches, reused scratch buffers, cached positive recorder PID.
  - Deadline-aware slow-consumer scheduling when no 2 s fast consumer is active.
  - Evaluate release binary stripping (`-trimpath -ldflags="-s -w"`) for distribution size & `Pss_File`.
- [ ] **P2.6 — Stale docs, comments & test scaffolding**:
  - Fix stale OSD amber comments (`README.md:28`, `AGENTS.md:25`, `agents/skills/ui-cards-theme/SKILL.md:66`) and stale color/Noctalia/Phase-N comments in Go files.
  - Consolidate duplicate `restoreWallpaper` tests and deduplicate pixel-scanning test helpers in `internal/menu/`.

---

## 4. Incremental PR Execution Plan

| PR | Branch | Scope | Status |
|---|---|---|---|
| **PR 1** | `chore/cleanup-plan-and-bench` | Add `CLEANUP.md`, add Umbriel & right-click text toggle to `TODO.md`, add `smaps_rollup` PSS + `OBAR_BENCH_SETTLE` to `scripts/measure-idle.sh` | **In progress** |
| **PR 2** | `fix/menu-modal-and-snapshot-safety` | Fix P0.1 (`m.confirm` survives close/reopen), P0.2 (split-slider snapshot mutation), P1.2 (release settled closed-card content & avoid masked plaintext draw state) | Pending |
| **PR 3** | `refactor/dead-code-and-lint` | Remove verified dead code (P1.5, P1.6, P2.1), fix all `golangci-lint` issues (P2.2), clean stale comments/docs (P2.6) | Pending |
| **PR 4** | `refactor/deduplicate-helpers` | Deduplicate catalogues (P1.7), generic `saveSequencer[T]`, shared menu row helpers, shared `dbusutil`, shared bounded exec runner, shared `inotifywatch` (P1.4, P2.3) | Pending |
| **PR 5** | `refactor/decompose-god-files` | Fix P1.1/P1.3 lifecycle bugs; cohesively split `menu.go` (+ unified row geometry), `main.go`, and `bar.go` (+ single-pass center measurement & cached mask) | Pending |
| **PR 6** | `perf/idle-cpu-and-memory` | Share duplicate font faces, narrow tray D-Bus matches, suppress unchanged audio/niri repaints, optimize `/proc` recording scan, deadline-aware slow scheduling; benchmark before/after | Pending |
| **PR 7** | `ci/workflows-and-repo-readiness` | Practical GitHub Actions CI (`gofmt`, `go vet`, `go build`, `go test -race`, `golangci-lint`, website check), tag-triggered release workflow, issue/security/dependabot templates, `flake.nix` package output | Pending |

---

## 5. CI, Repository Readiness & Versioning Notes

### CI & Repository Infrastructure (PR 7)
- Currently `.github/workflows/` only contains `pages.yml` (website validation & deploy); there is no Go CI or release workflow.
- Planned practical, low-ceremony setup (inspired by clean OSS setups like Omarchy without heavy VM/QEMU machinery):
  - **`.github/workflows/ci.yml`**: Ubuntu runner with `libfreetype-dev`, `libfontconfig1-dev`, `libxkbcommon-dev`, `dbus` (`dbus-daemon`), running `gofmt`, `go vet ./...`, `go build ./...`, `go test -race -count=1 ./...`, `golangci-lint`, and `website/tools/check.py` (when `website/` changes).
  - **`.github/workflows/release.yml`**: Tag-triggered (`v*`) stripped Linux release build (`-trimpath -ldflags="-s -w"`), SHA256 checksums, and GitHub Release upload.
  - **`.github/` community files**: `ISSUE_TEMPLATE/bug.yml`, `ISSUE_TEMPLATE/config.yml`, `SECURITY.md`, `dependabot.yml` (weekly with 7-day cooldown for GitHub Actions & Go modules).
  - **Automated idle benchmarks in CI**: GitHub-hosted runners lack a live Wayland compositor (`niri` / `zwlr_layer_shell_v1` + D-Bus desktop services), so full idle PSS (`scripts/measure-idle.sh`) cannot produce realistic Wayland numbers in headless CI. Instead, keep Go microbenchmarks (`go test -bench` on hot paths like `/proc` scan, canvas/bar layout) runnable in CI and keep `scripts/measure-idle.sh` as the standardized local Wayland gate.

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
