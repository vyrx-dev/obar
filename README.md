# obar

A lightweight Wayland status bar written in Go. obar draws directly to shared memory with FreeType and uses layer-shell to place the bar, menus and notifications.

**0.1.0 is an early alpha.** Expect breaking changes to configuration, commands and IPC. Backward compatibility is not guaranteed before 1.0.

[Installation](https://vyrx-dev.github.io/obar/installation.html) · [Configuration](https://vyrx-dev.github.io/obar/configuration.html) · [Discussions](https://github.com/vyrx-dev/obar/discussions)

## What we’re working on

No new features are planned. The priority is to make the existing bar reliable across desktops and keep memory and CPU use low.

If an idea would solve a common problem, search [Ideas](https://github.com/vyrx-dev/obar/discussions/categories/ideas) and upvote an existing discussion or start one. We may revisit proposals that get strong support and fit a lightweight status bar. Please discuss a feature before starting a pull request.

## Alpha testing

Niri is the only compositor tested in daily use. Sway has passed limited headless tests. Other layer-shell compositors may work. A check means we’ve tested that setup on a real desktop with the current source.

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

Try opening menus, switching workspaces, moving the bar and adjusting volume. Check that popups line up and close cleanly. [Report a bug](https://github.com/vyrx-dev/obar/issues/new?template=bug.yml) with the commit, compositor version, resolution and scale. If you have a fix, a focused pull request with steps to verify it is welcome.

## Contributing

Read the [contribution guide](https://vyrx-dev.github.io/obar/contributing.html). AI assistance is welcome. Name the tool and model if known, describe what it helped with and explain how you verified the result. Review every change and be ready to explain it.

## Dependencies

Build time:

- Go matching `go.mod`, with cgo enabled
- A C compiler, `pkg-config`, FreeType, Fontconfig and `libxkbcommon` development packages
- Or the Nix flake development shell (`nix develop`)

Runtime:

- A Wayland compositor with layer-shell support, such as Niri or Sway
- Inter and CaskaydiaCove Nerd Font
- Session D-Bus
- Optional feature backends: `wpctl` or `pactl` for audio, `swaybg` for wallpapers, `magick` or `convert` for wallpaper thumbnails, NetworkManager for networking, BlueZ for Bluetooth and UPower for battery

## Build & Test Locally

```bash
nix develop
```

Inside the development shell:

```bash
go build ./cmd/obar
go test -race -count=1 ./...
```

Build the packaged binary with Nix:

```bash
nix build
```

## Companion Project

`opill` is an independent standalone Wayland floating pill: [https://github.com/vyrx-dev/opill](https://github.com/vyrx-dev/opill).

## License & Attribution

obar is licensed under the MIT License. See [`LICENSE`](LICENSE) for the license text, [`NOTICE`](NOTICE) for third-party attributions and [`LICENSES/`](LICENSES/) for the full third-party license texts.
