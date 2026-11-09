# Dependencies

Grouped by what obar needs them for. `[optional]` means the bar still starts and runs without it; the note says what stops working.

## Build

- Go 1.27+ with cgo.
- A C toolchain and `pkg-config`.
- FreeType 2 and fontconfig development files.
- Wayland development files, `wayland-scanner` and `wlr-protocols`, only to regenerate the committed layer-shell binding.

The repo's `flake.nix` provides all of these: build and test inside `nix develop`. On another distribution install the development packages for the same libraries (`freetype`, `fontconfig`, `wayland`, `wayland-protocols`, `wlr-protocols`, `pkg-config`, `gcc`).

## Required at runtime

- A Wayland compositor with `zwlr_layer_shell_v1` (niri, or another wlroots/smithay compositor) and `wl_shm`.
- D-Bus: the session bus for MPRIS, the system bus for UPower, NetworkManager and logind.
- systemd-logind, for the `PrepareForSleep(false)` signal that refreshes the clock after resume.
- UPower, for `bat <n>%`.
- NetworkManager, for `wifi <ssid>` and `eth <ifname>`.
- PipeWire + WirePlumber, providing `wpctl` and `pactl`, for `vol <n>%`.
- power-profiles-daemon, providing `powerprofilesctl`, for the battery popup's profile list.
- niri's `$NIRI_SOCKET`, for the workspace JSON event stream.
- `/proc` and inotify, for CPU, memory, disk, the recording scan and the nix-update watch.

Nix packages: `upower`, `networkmanager`, `pipewire`, `wireplumber`, `power-profiles-daemon`.

## Fonts

Loaded through fontconfig:

- Inter, weights 400 and 600.
- CaskaydiaCove Nerd Font, for `❄` (`U+F2DC`, nix update) and `󰻂` (`U+F0EC2`, recording).

Nix packages: `inter`, `nerd-fonts.caskaydia-cove`. `[optional]` the Nerd Font fallback is needed only for those two glyphs; without it they render blank and the rest of the bar is unchanged.

## Optional

- `[optional]` NixOS `/etc/nixos/flake.lock` for the nix-update module. Without it the label shows the red `❄  ?`.
- `[optional]` `gpu-screen-recorder` plus the owner's `~/Scripts/screenrecord` for the recording dot and its left-click. Without them the dot never appears and there is no click action.
- `[optional]` `ai-usagebar`, the Rust CLI behind the installed Noctalia plugin, for the Phase 11 AI usage bar. obar only shells out to `ai-usagebar usage --json` and `ai-usagebar vendors --json`; it does not read the CLI's config or provider credentials, and it makes no HTTP/OAuth calls itself. Without the CLI the module shows `ai --`. Fresh numbers need the user's existing provider credentials and network access; obar never reads credentials. The CLI's 60 s cache TTL and the 300 s vendor poll floor set the refresh guardrails.
- `[optional]` An MPRIS player for the centred media label: `mpd` + `mpd-mpris`, a browser while a tab is actually playing, Spotify, or `mpv` + `mpv-mpris`. Without one the label is hidden.
  - obar does not launch or control players; it only reads MPRIS metadata from the session bus.
  - mpv without `mpv-mpris` is invisible to the bar. Nix package: `pkgs.mpvScripts.mpris`. With an overridden mpv: `(pkgs.mpv.override { scripts = [ pkgs.mpvScripts.mpris ]; })`. Home Manager's `programs.mpv` is a different option and is not part of that package expression.

## Testing only

- `grim`, for bar screenshots.
- ImageMagick, for pixel and colour checks on those screenshots.
- `dbus-daemon` and a private session bus, for the MPRIS integration tests. The tests start their own bus and never touch the real session bus.

## Not dependencies

No GTK, Qt, QML, EGL or web runtime: rendering is `wl_shm` plus FreeType.
