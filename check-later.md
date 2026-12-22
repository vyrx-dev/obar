# Check Later

Deferred release, packaging, tooling, and optional items with verified technical context so any numbered point can be executed later without re-researching (e.g. *"do point 4"*).

---

## 1. Push GitHub Actions CI & Release Workflows

**Status:** Ready locally on branch `ci/workflows-and-repo-readiness` (not pushed because the current `gh` OAuth token lacks the `workflow` scope).

**What is on the branch:**
- `.github/workflows/ci.yml`: Runs `gofmt`, `go vet`, `go build`, `go test -race -count=1 ./...`, `golangci-lint`, and `python3 website/tools/check.py` on Ubuntu with `libfreetype-dev`, `libfontconfig1-dev`, `libxkbcommon-dev`, and `pkg-config`.
- `.github/workflows/release.yml`: Triggered on `v*` tag pushes; installs Linux native cgo libraries and runs `goreleaser/goreleaser-action` against `.goreleaser.yaml` to publish Linux `amd64` `.tar.gz`, `.deb`, `.rpm`, Arch `.pkg.tar.zst`, `checksums.txt`, and (when `AUR_KEY` is configured) `obar-bin` on AUR.

**How to finish:**
1. Either refresh GitHub CLI auth with `gh auth refresh -s workflow` or push via SSH.
2. Push `ci/workflows-and-repo-readiness` to `origin`, open a PR against `main`, verify CI passes on GitHub Actions, and merge.

---

## 2. Pre-Public Tag/Release Reset to `v0.1.0` & `.git` Video Blob Cleanup

**Status:** Held pending explicit approval before flipping `vyrx-dev/obar` from private to public.

**Verified repository state (2026-12-20):**
- Repo is currently **private** and has **never been indexed by `proxy.golang.org`** (zero Go module proxy immutability conflict).
- Existing tags: 17 bare tags (`0.1.0`..`0.8.3`), 1 `v`-prefixed tag (`v0.8.4`), and 6 `archive/*` tags (`archive/pre-reset-cpp`, `archive/menu-design-10.4b`, `archive/wifi-*`).
- Existing GitHub releases: 18 (`0.1.0`..`0.8.3` + `v0.8.4`).
- `.git/` is ~362 MB, mostly due to 10 historical `website/assets/obar.mp4` blobs (~243 MB).

**Action plan when approved:**
1. Check whether any personal NixOS flake/script pins an old tag (`0.8.x` / `v0.8.4`); migrate those pins to `main` or `v0.1.0`.
2. Delete the 18 pre-release GitHub releases and pre-release tags (plus any stale `archive/*` tags you no longer want public).
3. Update `var version = "0.1.0"` in `cmd/obar/main.go`, align version text in docs if needed, and tag `v0.1.0` (note: Go modules require the `v` prefix).
4. Optional history shrink before going public: run `git filter-repo --path website/assets/obar.mp4 --invert-paths` (or strip only old large video blobs) and force-push `main` before making the repository public so fresh clones are tiny.

---

## 3. Website & Documentation Redesign + Showcase Media

**Status:** Deferred to the standalone `obar` website and documentation scope; the TOML configuration architecture (`docs/decisions/0017-config-architecture.md`) is implemented.

**Scope:**
- Full design brief, Pond (`https://www.butterfly.so/pond`) inspiration, removal checklist (web Layout Editor + Menu Previews), skill command (`npx skills add Leonxlnx/taste-skill`), and local reference screenshots (`docs/research/references/`, gitignored) are documented in [docs/research/website-redesign.md](docs/research/website-redesign.md).
- Keep `python3 website/tools/check.py` green after the redesign, and keep any showcase media small (or hosted as GitHub Release assets) so `.git` stays lean.

---

## 4. Evaluate & Enable CodeRabbit (After Going Public)

**Verified facts (CodeRabbit Free & Open Source plans):**
- **Private repos on Free plan:** PR summaries only (rate-limited to 1/dev/hr), **no** inline line-by-line code review and **no** PR chat. Enabling it while `vyrx-dev/obar` is private adds almost no value.
- **Public repos on Open Source tier:** Includes full AI PR reviews and built-in static analyzers, with caveats:
  - Public repos with fewer than 10 stars are not auto-reviewed on every PR unless explicitly triggered (e.g. `@coderabbitai review`).
  - Frequent pushes hit hourly rate limits.
  - Automated review comments overlap significantly with OBAR's existing `golangci-lint` + `go test -race` + agent review gates.

**Action when ready:**
- Revisit **only after** `vyrx-dev/obar` is public and receiving external contributor PRs.
- If enabled, install the CodeRabbit GitHub App on `vyrx-dev/obar` and optionally add a minimal `.coderabbit.yaml` configured to skip noisy nitpicks and disable duplicate Go linters already enforced by `.golangci.yml`.

---

## 5. Activate Automated AUR `obar-bin` Publishing & Optional Source `obar` AUR Package

**Already configured in `.goreleaser.yaml`:**
- `.goreleaser.yaml` already defines `aurs` for `obar-bin` (`depends: [freetype2, fontconfig, libxkbcommon]`, full `optdepends`, installs `/usr/bin/obar` and `/usr/share/licenses/obar/*`), safely gated with:
  `skip_upload: '{{ if or .Prerelease (not (index .Env "AUR_KEY")) }}true{{ else }}false{{ end }}'`

**One-time setup to activate automated `obar-bin` uploads:**
1. Create an AUR account at `https://aur.archlinux.org` and add a dedicated Ed25519 SSH public key (`ssh-keygen -t ed25519 -C "obar-aur-release" -f ~/.ssh/obar_aur -N ""`).
2. Add the private key (`~/.ssh/obar_aur`) as repository secret `AUR_KEY` in `vyrx-dev/obar` GitHub Settings -> Secrets and variables -> Actions.
3. Verify `maintainers` email in `.goreleaser.yaml` matches your AUR profile.
4. Push a non-prerelease tag (e.g. `v0.1.0`): GoReleaser will create/update `ssh://aur@aur.archlinux.org/obar-bin.git` (`PKGBUILD` + `.SRCINFO`) automatically.

**Optional later addition — source `obar` AUR package:**
- Users who prefer compiling from source can use a separate `obar` AUR package (`makedepends=('go' 'pkgconf')`, `depends=('freetype2' 'fontconfig' 'libxkbcommon')`, `CGO_ENABLED=1 go build -trimpath -buildmode=pie -mod=readonly -modcacherw -ldflags "-s -w -X main.version=${pkgver}" ./cmd/obar`).

---

## 6. Native `linux/arm64` Release Builds

**Why deferred:**
- OBAR uses `CGO_ENABLED=1` linking native `freetype2`, `fontconfig`, and `libxkbcommon`, so cross-compiling `linux/arm64` from an `x86_64` runner requires an aarch64 cross-sysroot (`gcc-aarch64-linux-gnu` + multiarch dev libraries), whereas native ARM64 builds are much cleaner.

**How to enable once public:**
- GitHub Actions provides free `ubuntu-24.04-arm` runners for **public** repositories.
- Either add a matrix/split build job on `ubuntu-24.04-arm` (or use `goreleaser`'s partial/merge workflow or cross-sysroot on `ubuntu-24.04`) and add `arm64` under `builds[].goarch` in `.goreleaser.yaml` + `flake.nix` (`aarch64-linux`).

---

## 7. Official Nixpkgs Packaging

**Current state:**
- Flake users can already install directly via `nix profile install github:vyrx-dev/obar` using the repo's `flake.nix` (`buildGoModule`, verified `12 MB` stripped binary).

**Steps to submit OBAR to official `NixOS/nixpkgs` (after public `v0.1.0` release):**
1. Fork `NixOS/nixpkgs` and create `pkgs/by-name/ob/obar/package.nix` using `lib.callPackage` conventions (`buildGoModule`, `pkg-config` in `nativeBuildInputs`, `freetype`, `fontconfig`, `libxkbcommon` in `buildInputs`, `ldflags = [ "-s" "-w" "-X main.version=${finalAttrs.version}" ]`, `meta` with `license = lib.licenses.mit`, `platforms = lib.platforms.linux`, `mainProgram = "obar"`).
2. Add your maintainer entry in `maintainers/maintainer-list.nix` if not already listed.
3. Verify locally:
   - `nix-build -A obar`
   - `nixpkgs-review pr <PR_NUMBER>` (or `nixpkgs-review rev HEAD`)
4. Open a PR against `NixOS/nixpkgs` `master` titled `obar: init at 0.1.0` following `CONTRIBUTING.md`.

---

## 8. Fedora Packaging (Copr & Official Fedora Repos)

**Immediate path (already automated):**
- GoReleaser `nfpms` produces an installable `.rpm` on every GitHub Release (`freetype`, `fontconfig`, `libxkbcommon` dependencies).

**Phase 1 — Fedora Copr (fast, self-maintained, gives users `dnf copr enable`):**
1. Create a Fedora Account System (FAS) account and a Copr project (`copr.fedorainfracloud.org`).
2. Generate a vendored Go RPM spec using `go2rpm --profile vendor` (or a clean `.spec` using `%gobuild` / `go build` with `BuildRequires: golang pkgconfig(freetype2) pkgconfig(fontconfig) pkgconfig(xkbcommon)`).
3. Test locally in a clean chroot with `mock -r fedora-rawhide-x86_64` and upload via `copr-cli build` (can later be triggered via webhook/GitHub Action on tag push).

**Phase 2 — Official Fedora Repositories:**
- Fedora's Go Packaging Guidelines accept vendored Go applications (`go2rpm --profile vendor` with bundled `Provides: bundled(golang(...))` generated automatically) for standalone leaf applications like `obar`.
- Requires a Fedora Package Review Bugzilla ticket, sponsorship into the `packager` group (if first package), and ongoing maintenance in Dist-Git (`fedpkg`).

---

## 9. Debian & Ubuntu Packaging

**Immediate path (already automated):**
- GoReleaser `nfpms` produces an installable `.deb` on every GitHub Release (`libfreetype6`, `libfontconfig1`, `libxkbcommon0` dependencies, `swaybg` + `imagemagick` recommends).

**Apt repository options (lowest friction):**
- Publish signed `.deb` packages via an Apt repo (e.g. openSUSE Build Service / OBS or Launchpad PPA for Ubuntu) so users get `apt upgrade` without waiting for Debian unstable.

**Official Debian (`pkg-go` team) — high bar, factual policy notes:**
- Debian Go Packaging Team (`pkg-go`) **strictly forbids vendoring** third-party Go dependencies in official Debian source packages. Every transitive dependency in `go.mod` (`godbus`, `go-wayland`, `oksvg`, `rasterx`, `golang.org/x/image`, `golang.org/x/sys`, etc.) must already exist as a separate `golang-*-dev` Debian package (or be packaged and sponsored individually first).
- Tooling if ever pursued: `dh-make-golang`, `dh-golang`, `gbp buildpackage`, `sbuild`, `lintian`, and filing an ITP bug via `reportbug wnpp`.
- **Recommendation:** Stick to GitHub Release `.deb` (and optionally OBS/PPA) unless there is strong demand and maintainer bandwidth for unvendored Debian packaging.

---

## 10. Void Linux Packaging (`void-packages`)

**Why Void is straightforward for Go apps:**
- Void Linux uses `build_style=go` in `void-packages` and natively fetches `go.mod` dependencies cleanly without requiring unvendored system Go libraries.

**Steps after public `v0.1.0` release:**
1. Fork `void-linux/void-packages`, bootstrap with `./xbps-src binary-bootstrap`.
2. Create `srcpkgs/obar/template`:
   - `build_style=go`
   - `go_import_path="github.com/vyrx-dev/obar"`
   - `go_package="./cmd/obar"`
   - `go_ldflags="-s -w -X main.version=${version}"`
   - `hostmakedepends="pkg-config"`
   - `makedepends="freetype-devel fontconfig-devel libxkbcommon-devel"`
   - `license="MIT"`, `vlicense LICENSE` + `vlicense NOTICE` + `LICENSES/*` in `post_install`.
3. Verify locally with `./xbps-src pkg obar`, `xlint srcpkgs/obar/template` (from `xtools`), and test the built binary.
4. Open a PR against `void-linux/void-packages` titled `New package: obar-0.1.0`.

---

## 11. Optional Calendar Event Dots via `gcalcli`

**Status:** Unscheduled; OBAR's calendar card intentionally ships as a fast, read-only month grid with no OAuth/CalDAV/HTTP client.

**Design notes preserved from earlier research (only if requested later):**
- Fetch **on calendar card open only** (never on an idle timer) by shelling out to external `gcalcli` with a timeout for the visible month range.
- Draw one `5 px` muted dot (`#8a8a8a`) at the top-right of each day cell that has at least one event (one dot per day, not per event). Day clicks stay inert and no notifications are added.
- `gcalcli` owns its own OAuth token and config; OBAR never reads, passes, or logs credentials, adds zero Go dependencies, and degrades silently if `gcalcli` is absent or fails.
- Exact `gcalcli` subcommand/flags and output format must be verified against the installed version at implementation time.
