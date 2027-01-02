# obar

A standalone Wayland status bar written in Go. obar draws directly to shared memory (`wl_shm`) with FreeType and uses `zwlr_layer_shell_v1` for the bar, interactive cards, notifications and OSD, with no GTK, Qt or web runtime.

> **Early alpha (0.1.1):** Configuration, CLI flags and IPC may change between releases. Backward compatibility is not guaranteed before 1.0.

[Documentation](https://vyrx-dev.github.io/obar/) · [Installation](https://vyrx-dev.github.io/obar/installation.html) · [Configuration](https://vyrx-dev.github.io/obar/configuration.html) · [Modules](https://vyrx-dev.github.io/obar/modules.html) · [Contributing](https://vyrx-dev.github.io/obar/contributing.html) · [Discussions](https://github.com/vyrx-dev/obar/discussions)

## Overview

- **Native & lightweight:** Single compiled Go binary using event-driven D-Bus, `inotify`, `poll(2)` and compositor events. Hidden modules and closed cards stop their background work and release buffers.
- **Built-in interactive cards:** Calendar, countdown timer, Notification Center, audio/volume mixer, media player, Wi-Fi, Bluetooth, battery and power profiles, system stats, GitHub notifications, AI usage, wallpaper picker and a native layout editor.
- **Documentation & configuration:** Full installation steps, `config.toml` reference, compositor rules, CLI/IPC commands and troubleshooting live in the [obar documentation](https://vyrx-dev.github.io/obar/).

## Installation

### Package availability

- [x] GitHub Releases (`.tar.gz`, `.deb`, `.rpm`, `.pkg.tar.zst`)
- [x] Nix flake (`github:vyrx-dev/obar`)
- [x] Go (`go install`)
- [x] Build from source (Linux)
- [x] Arch AUR (`obar-bin`)
- [ ] Nixpkgs
- [ ] Fedora COPR
- [ ] Debian / Ubuntu APT repository

### Quick install

- **Prebuilt packages:** Download `.tar.gz`, `.deb`, `.rpm` or `.pkg.tar.zst` from [GitHub Releases](https://github.com/vyrx-dev/obar/releases).
- **Arch Linux (AUR, available):**
  ```bash
  yay -S obar-bin
  ```
- **Go install** (requires Go 1.27+ with cgo and FreeType, Fontconfig and `libxkbcommon` development headers — see per-distro commands in the [Installation guide](https://vyrx-dev.github.io/obar/installation.html#go)):
  ```bash
  CGO_ENABLED=1 go install github.com/vyrx-dev/obar/cmd/obar@latest
  ```
- **Nix flake:**
  ```bash
  nix profile install github:vyrx-dev/obar
  ```

Run [`obar --setup`](https://vyrx-dev.github.io/obar/installation.html#setup) to check enabled modules and see suggested fixes. Use `obar --setup --all` to include disabled modules. All builds include fallback text and icon fonts. Setup never installs packages or writes your config.

### Build, test & measure idle usage locally

```bash
git clone https://github.com/vyrx-dev/obar
cd obar
CGO_ENABLED=1 go build -o obar ./cmd/obar
TMPDIR=/tmp CGO_ENABLED=1 go test -race -count=1 ./...
```

On NixOS or systems with Nix flakes:

```bash
nix build          # packaged binary at ./result/bin/obar
nix develop        # pinned Go 1.27 toolchain, C headers, Wayland protocol tools and fonts
```

To verify actual idle memory (PSS/RSS) and CPU usage on your desktop without touching your `~/.config/obar`, stop any running `obar` and run one command:

```bash
./scripts/measure-idle.sh
```

It builds into a temporary directory (or pass `--bin /path/to/obar`), isolates XDG config/cache/data, runs a 60-second idle window and cleans up on exit.

## Project scope

No new features are planned. The priority is making the existing bar reliable across Wayland desktops and keeping memory and CPU use low.

If an idea solves a common problem, search [Ideas](https://github.com/vyrx-dev/obar/discussions/categories/ideas) and upvote an existing discussion or open one before writing code. Proposals with strong support that fit a lightweight status bar may be revisited.

## Alpha testing

Niri is the only compositor tested in daily use. Sway 1.12 has passed limited headless tests. All other compositors are untested on real desktops; workspace support requires native IPC (`$NIRI_SOCKET`, `$SWAYSOCK`) or `ext_workspace_manager_v1`. A checked box marks a setup tested hands-on on a real desktop with the current source.

### Compositors

- [x] Niri
- [ ] Sway
- [ ] Hyprland
- [ ] MangoWC
- [ ] labwc
- [ ] COSMIC
- [ ] River
- [ ] Wayfire
- [ ] Umbriel

### Displays

- [x] 1080p (1920 × 1080) at 100%
- [ ] 1440p (2K / QHD, 2560 × 1440)
- [ ] 4K (3840 × 2160)
- [ ] Fractional scaling at 125% and 150%
- [ ] Mixed scales across two displays
- [ ] Rotated displays and hotplug

Try opening menus, switching workspaces, dragging the bar between edges and adjusting volume. [Report a bug](https://github.com/vyrx-dev/obar/issues/new?template=bug.yml) with the commit, compositor version, resolution and scale.

## Contributing

Bug reports, real-desktop compositor testing, documentation fixes and focused pull requests are welcome. Read [`DEPENDENCIES.md`](DEPENDENCIES.md) and the [Contributing guide](https://vyrx-dev.github.io/obar/contributing.html) before opening a PR.

AI assistance is welcome: name the tool and model if known, describe what it helped with and explain how you verified the result in the PR's `## AI assistance` section. Review every change and be ready to explain it.

## Companion project

`opill` is an independent standalone Wayland floating pill: [https://github.com/vyrx-dev/opill](https://github.com/vyrx-dev/opill).

## License & attribution

obar is licensed under the MIT License. See [`LICENSE`](LICENSE), [`NOTICE`](NOTICE) and [`LICENSES/`](LICENSES/) for full license texts and third-party attributions.
