# obar

> **Under Development:** obar is under active development. APIs, configuration and IPC may change between releases. Contributions and feedback are welcome.

obar is a standalone native Wayland status bar written in Go. It renders directly to `wl_shm` surfaces with FreeType and `wlr-layer-shell`, with no widget toolkit or web runtime.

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
