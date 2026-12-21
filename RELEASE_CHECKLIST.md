# OBAR Release Checklist

Operational checklist for the planned `v0.1.0` public launch. Detailed technical
context for many items lives in [check-later.md](check-later.md); this file is
the ordered launch gate list. Do **not** make `vyrx-dev/obar` public until every
item in Section 1 is checked off.

## Section 1 — Pre-Public Release Gates (Do Before Flipping Repo Public)

1. [ ] **Push and merge the `release/v0.1.0` PR**
   - Push and merge branch `release/v0.1.0` (includes `.github/workflows/ci.yml`
     and `.github/workflows/release.yml`, shared IPC/wallpaper/shellswitch
     hardening, `opill` IPC, TOML configuration, and public documentation).
   - Confirm a green GitHub Actions CI run on `main` (formatting, vet, build,
     `go test -race -count=1 ./...`, `golangci-lint`, and website validation).

2. [ ] **Reset pre-release releases and tags before going public (requires explicit approval)**
   - First check any personal NixOS flake/script pins to old tags (`0.8.x` /
     `v0.8.4`) and migrate them to `main` or `v0.1.0` before deleting anything.
   - Version strings are aligned to the public launch version `0.1.0` in
     `cmd/obar/main.go` (`var version`), `cmd/opill/main.go` (`var version`),
     `flake.nix` (`version`), and `.goreleaser.yaml` package metadata. Confirm
     they stay aligned when tagging (Go modules require the `v` prefix for tags).
   - Once approved, delete the **18** pre-release GitHub releases and pre-release
     tags (`0.1.0`..`0.8.3`, `v0.8.4`), plus any stale `archive/*` tags you no
     longer want public (6 exist; discretionary), **before** flipping the
     repository public. Once public, `proxy.golang.org` may index tags and Go
     module tags become effectively immutable.

3. [ ] **Optional `.git` history shrink before public launch**
   - Prune roughly **232 MiB** of historical `website/assets/obar.mp4` blobs
     with `git filter-repo --path website/assets/obar.mp4 --invert-paths` (or
     equivalent) and force-push `main` while the repository is still private,
     so fresh clones stay lean.

4. [ ] **Verify `NOTICE` and icon redistribution status**
   - Confirm `NOTICE` and `LICENSES/` accurately index all adapted code and
     protocol notices.
   - Verify the redistribution status and attribution of
     `internal/theme/antigravity_mark.svg` (official Antigravity IDE mark,
     Copyright Google LLC, currently declared outside OBAR's MIT license before
     a public launch).

5. [ ] **Smoke-test a GoReleaser CGO binary off NixOS**
   - Build and install a GoReleaser release candidate on a non-NixOS Linux
     distribution and smoke-test the `.tar.gz`, `.deb`, `.rpm`, and Arch
     `.pkg.tar.zst` artifacts.
   - Verify glibc compatibility, font fallback (Inter / CaskaydiaCove Nerd Font
     absent or present), and clean degradation when optional backends
     (PipeWire, NetworkManager, BlueZ, UPower, `swaybg`, ImageMagick, recorder)
     are absent.

6. [x] **Benchmark the exact release candidate**
   - Ran `nix develop --command scripts/measure-idle.sh` on the `v0.1.0` release
     candidate with isolated `XDG_CONFIG_HOME` / `XDG_CACHE_HOME` and recorded
     the results in [PROGRESS.md](PROGRESS.md) (`obar` `24.06 MiB` PSS, `opill`
     `15.66 MiB` PSS / `0.25%` CPU).
   - Idle PSS stays **< 25 MiB**.

7. [ ] **Tag `v0.1.0` and verify release automation**
   - Create and push the `v0.1.0` tag after Section 1 gates above pass.
   - Verify the `release.yml` GitHub Actions run publishes the GoReleaser
     artifacts (`checksums.txt`, `.tar.gz`, `.deb`, `.rpm`, Arch `.pkg.tar.zst`)
     and that the GitHub release looks clean.

## Section 2 — Post-Public Ecosystem & Packaging

Full commands, policy notes, and templates for every item below are maintained
in [check-later.md](check-later.md).

- [ ] **Enable automated AUR `obar-bin` publishing**: add the dedicated Ed25519
      private key as the `AUR_KEY` GitHub Actions repository secret so the
      gated GoReleaser `aurs` upload runs on non-prerelease tags (see
      `check-later.md` §5).
- [ ] **Enable native `linux/arm64` builds**: add an `ubuntu-24.04-arm` runner
      job for public-repository native ARM64 builds, extend `.goreleaser.yaml`
      with `arm64`, and add `aarch64-linux` to `flake.nix` (see
      `check-later.md` §6).
- [ ] **Submit downstream packaging**: submit to `NixOS/nixpkgs`
      (`check-later.md` §7), Fedora Copr (`check-later.md` §8), and Void
      `void-packages` (`check-later.md` §10).
- [ ] **Evaluate CodeRabbit**: revisit CodeRabbit on the public Open Source
      tier only after the repo is public and receiving external PRs; configure
      `.coderabbit.yaml` to skip noisy nitpicks and duplicate Go linters if
      enabled (see `check-later.md` §4).
- [ ] **Refresh website and showcase video**: update `website/` install and
      feature docs for GitHub Releases / `.deb` / `.rpm` / Arch / Nix, validate
      with `python3 website/tools/check.py`, and record a concise showcase
      video hosted outside git history (`check-later.md` §3).
