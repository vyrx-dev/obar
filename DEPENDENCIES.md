# Dependencies

Grouped by what obar needs them for. `[optional]` means the bar still starts and runs without it; the note says what stops working.

## Build

- Go 1.27+ with cgo.
- A C toolchain and `pkg-config`.
- FreeType 2 and fontconfig development files.
- Wayland development files, `wayland-scanner` and `wlr-protocols`, only to regenerate the committed layer-shell and wlr-screencopy bindings. The screenshot tool itself needs only the compositor global `zwlr_screencopy_manager_v1` at run time, and the vendored XML is in the tree.

The repo's `flake.nix` provides all of these: build and test inside `nix develop`. On another distribution install the development packages for the same libraries (`freetype`, `fontconfig`, `wayland`, `wayland-protocols`, `wlr-protocols`, `pkg-config`, `gcc`).

`x/image/webp`, `x/image/bmp`, `x/image/tiff` and `x/image/draw` are Go modules used by the wallpaper previews and the media cover art, not runtime services: they are compiled into the binary and need no package, daemon or external tool at run time. That includes `x/image/tiff`, which decodes TIFF wallpaper sources in-process alongside the webp and bmp packages. The wallpaper picker's optional ImageMagick (`magick`/`convert`) child is the only external image tool, and it is covered under Optional below.

`github.com/srwiley/oksvg` and `github.com/srwiley/rasterx` (both MIT) are bundled Go modules for the Phase 9 tray's SVG icons. They are compiled into the binary and pull `golang.org/x/net` and `golang.org/x/text` in indirectly. No external SVG rasteriser (`rsvg-convert`, `resvg`, `gdk-pixbuf`) is needed or used: KDE Connect ships an SVG-only icon, and oksvg handles that subset. A tray item that supplies a pixmap or a PNG never touches this path.

## Required at runtime

- A Wayland compositor with `zwlr_layer_shell_v1` (niri, or another wlroots/smithay compositor) and `wl_shm`.
- D-Bus: the session bus for MPRIS, the tray and the native notification daemon, the system bus for UPower, NetworkManager and logind. Obar owns `org.freedesktop.Notifications` itself; a freedesktop notification client (browser, `notify-send`, a CLI) is the only peer. No `mako`, `swaync`, `fnott` or other notification daemon is required, and obar waits without queueing if one already owns the name. `notify-send` is not needed by the bar, only by tests and a manual check.
- systemd-logind, for the `PrepareForSleep(false)` signal that refreshes the clock after resume.
- UPower, for `bat <n>%`.
- NetworkManager, for `wifi <ssid>` and `eth <ifname>`.
- PipeWire + WirePlumber, providing `wpctl` and `pactl`, for `vol <n>%`.
- power-profiles-daemon, providing `powerprofilesctl`, for the battery popup's profile list.
- niri's `$NIRI_SOCKET`, for the workspace JSON event stream.
- `/proc` and inotify, for CPU, memory, disk, the recording scan and the nix-update watch.

The planned Phase 10.12 brightness and volume OSD adds no runtime dependency to this list. It reads `/sys/class/backlight/*/actual_brightness` directly and waits on it with `poll(2)` through `golang.org/x/sys/unix`, and it takes volume from the existing `pactl`/`wpctl` path. It needs no root, udev rule, daemon, subprocess or DDC library.

`obar --screenshot output|all|region` also needs the compositor global `zwlr_screencopy_manager_v1` (niri 26.04 exposes it). Without it the command exits with one error and the bar is unaffected.

Nix packages: `upower`, `networkmanager`, `pipewire`, `wireplumber`, `power-profiles-daemon`.

Optional: `imagemagick` (ImageMagick 7 `magick`, or 6 `convert`) for wallpaper previews, and `swaybg` to apply a chosen wallpaper. With either ImageMagick binary installed the full-size decode runs in that child and the bar only decodes a 204×115 JPEG; without it the picker still works for sources up to 8 MP and skips larger files. Without `swaybg` the picker opens but the apply shows one error row.

## Fonts

Loaded through fontconfig:

- Inter, weights 400 and 600.
- CaskaydiaCove Nerd Font, for `❄` (`U+F2DC`, nix update), `󰻂` (`U+F0EC2`, recording), the media card's transport glyphs (`U+F048` previous, `U+F04B` play, `U+F04C` pause, `U+F051` next) and its missing-cover glyph `U+F001`, and the live 13 px module glyphs: cpu `U+F061A`, memory `U+F035B`, disk `U+F01BC`; wifi `U+F092F`/`U+F091F`/`U+F0922`/`U+F0925`/`U+F0928` with restricted `U+F0929` and off `U+F092E`; volume `U+F026`/`U+F027`/`U+F028` and mute `U+F075F`; battery `U+F007A`-`U+F0082`/`U+F0079` with charging `U+F089C`/`U+F0086`/`U+F0087`/`U+F0088`/`U+F089D`/`U+F0089`/`U+F089E`/`U+F008A`/`U+F008B`/`U+F0085`. Bluetooth uses `U+F00B2` off, `U+F00AF` on, `U+F00B1` connected, the refresh `U+F0450`, the connected tick `U+F00C`, forget `U+F1F8`, and the row kind glyphs `U+F02CB` (headphones), `U+F02CE` (headset), `U+F184F` (earbuds), `U+F04C3` (speaker), `U+F030C` (keyboard), `U+F037D` (mouse), `U+F0297` (gamepad), `U+F011C` (phone), `U+F0322` (computer) with `U+F00AF` as the fallback. Notifications use the close glyph `U+F0156` at 14 px and the missing-image placeholder `U+F0E0` at 24 px. Every codepoint is verified in the installed 3.5.0 font.

Nix packages: `inter`, `nerd-fonts.caskaydia-cove`. `[optional]` the Nerd Font fallback is needed only for those glyphs; without it they render blank and the rest of the bar is unchanged.

## Optional

- `[optional]` A StatusNotifierWatcher for tray icons. On the owner's machine Noctalia owns `org.kde.StatusNotifierWatcher`, so obar runs as host only; if no watcher is running, obar acquires the watcher name itself and also becomes the host. Without either role working, no tray icons are shown and the rest of the bar is unchanged.
- `[optional]` NixOS `/etc/nixos/flake.lock` for the nix-update module. Without it the label shows the red `❄  ?`.
- `[optional]` `gpu-screen-recorder` plus the owner's `~/Scripts/screenrecord` for the recording dot and its left-click. Without them the dot never appears and there is no click action.
- `[optional]` `imagemagick` (ImageMagick 7 `magick`, falling back to 6 `convert`), for the live Phase 12 wallpaper picker's previews. One generation-guarded child at a time renders a 204×115 JPEG with `-define jpeg:size=408x230` before the source, `-thumbnail 204x115^ -extent 204x115 -quality 80 jpg:-` and `-limit memory 128MiB -limit map 256MiB`, so the bar decodes only that small JPEG and never a full-size source; the 159×90 side cards are scaled from it and the result is cached on disk. The scan cap is 24 MP (a skipped count is logged). Without either binary only sources up to 8 MP decode in-process and larger files are skipped, while the picker and the rest of the bar still run. Nix package: `imagemagick`.
- `[optional]` `swaybg`, for applying wallpapers from the live Phase 12 picker, implemented on `phase-12-wallpaper-picker`. Obar starts one child per output as `swaybg -o <connector> -i <path> -m fill` and kills/restarts it on apply; without `swaybg` the picker still opens but shows one error row and logs once, and the rest of the bar is unchanged. On the owner's machine it lives at `/run/current-system/sw/bin/swaybg`. Nix package: `swaybg`. The last applied path is cached in `$XDG_CACHE_HOME/obar/wallpaper.json` and re-applied after the next first frame (the children die with the bar); if `swaybg` is missing or the file is gone, restore logs once and the bar continues. `obar --wall next|prev|random|set <index>` uses the same child and stays unavailable without it, printing the manager's error. **Conflict:** Noctalia currently draws `noctalia-wallpaper` on both outputs, so a swaybg wallpaper may be hidden beneath it or the two may fight; the live check must verify this and either stop/disable the Noctalia wallpaper layer or document the required Noctalia setting. Obar must not kill Noctalia.
- `[optional]` `xdg-user-dirs`, only for its `xdg-user-dir PICTURES` helper. The Phase 12 wallpaper scan does **not** require it: it resolves `$XDG_PICTURES_DIR/Wallpapers` from the environment variable, then uses the helper when it exists, then parses `~/.config/user-dirs.dirs`, then falls back to `~/Pictures`. Without the package the bar and picker work unchanged.
- `[optional]` `ai-usagebar`, the Rust CLI behind the installed Noctalia plugin, for the live Phase 11 AI usage bar. obar only shells out to `ai-usagebar usage --json` (schema v1, CLI 1.53.0 on this machine); it does not call `vendors --json`, read the CLI's config or provider credentials, or make HTTP/OAuth calls itself. Without the CLI the bar shows `ai --` and the card shows `ai-usagebar unavailable`. Fresh numbers need the user's existing provider credentials and network access; obar never reads credentials. The CLI's 60 s cache TTL and the 300 s vendor poll floor set the refresh guardrails: startup, card open past 60 s, the shared 5-minute tick, logind resume and the footer button, one read in flight.
- `[optional]` `gh` (GitHub CLI), for the planned Phase 11.5 GitHub notifications module. obar shells out to the installed, already-authenticated `gh api` (notifications, user, followers, repos, stargazers) and never reads, passes or logs the token or the `~/.config/gh/hosts.yml` file; it adds no HTTP client, OAuth flow or Go dependency. Without `gh`, or when it is unauthenticated, the module is hidden and one line is logged. No package beyond `gh` is needed. Not implemented yet.
- `[optional]` `wl-copy` from wl-clipboard, for the `obar --screenshot` clipboard copy. Capture uses a generated `zwlr_screencopy_manager_v1` binding and a `wl_shm` buffer, and the finished PNG is piped to one `wl-copy --type image/png` child. Without `wl-copy` (or when it fails) one line is logged and the PNG is still saved under `$XDG_PICTURES_DIR/Screenshots`, so the tool works with no clipboard installed; the bar and the rest of the session are unchanged. `grim`, `slurp` and `satty` are **not** used: satty is a GTK4 885 MiB closure and the owner rejected the CLI stack. Implemented on `feature/screenshot` (2026-11-30, stages 1-2); see `docs/research/screenshot.md`.
- `[optional]` An MPRIS player for the centred media label: `mpd` + `mpd-mpris`, a browser while a tab is actually playing, Spotify, or `mpv` + `mpv-mpris`. Without one the label is hidden.
  - The media label reads metadata only; left-click opens the media card and right-click sends one `PlayPause`. The card sends `Previous`, `PlayPause`, `Next`, `SetPosition` or a relative `Seek` only when the owner clicks it, and it reads `Position` only while it is open.
  - `settings.mediaPlayer` in `${XDG_CONFIG_HOME:-$HOME/.config}/obar/layout.json` stores the player picker choice. It is the same file the Phase 13 layout editor owns; no new config file, package or daemon is added.
  - The card's cover comes from `mpris:artUrl`: `file://` and `data:` images are read locally (2 MB and 16 MP caps) only while the card is open. Remote `http(s)` art is deferred in v1; it draws the neutral placeholder instead, because linking the TLS/HTTP stack measured +4.9 MB of binary for no gain on this host, where players publish local temp files. No URL or image data is logged.
  - mpv without `mpv-mpris` is invisible to the bar. Nix package: `pkgs.mpvScripts.mpris`. With an overridden mpv: `(pkgs.mpv.override { scripts = [ pkgs.mpvScripts.mpris ]; })`. Home Manager's `programs.mpv` is a different option and is not part of that package expression.
- `[optional]` BlueZ (`bluez`, `bluetoothd`), for the Bluetooth module. obar talks to `org.bluez` on the system D-Bus (`Adapter1`, `Device1`, `Battery1`, `ObjectManager`, `AgentManager1`) over the `godbus` dependency it already has; it adds no `bluetoothctl`, `bluez-tools`, `rfkill` call or Go module. The client opens one system-bus connection at startup and keeps it for the session; without BlueZ, or without an adapter, the glyph is hidden, one line is logged, and `NameOwnerChanged` brings the module back when BlueZ returns. Pairing uses an `org.bluez.Agent1` on its own connection that exists only while the card is open and never calls `RequestDefaultAgent`, so Noctalia's default agent and its own pairing prompts are left alone. `Adapter1.Powered` is not persisted by BlueZ; the module adds no rfkill persistence and no discoverable switch.
- `[optional]` A readable `/sys/class/backlight` device with `actual_brightness` and `max_brightness`, for the planned Phase 10.12 brightness OSD. Without it the brightness OSD never appears and the volume OSD and the rest of the bar are unchanged.
- `[optional]` `brightnessctl` and `ddcutil`, only for the owner's own brightness keybinds. Obar never invokes either tool: the OSD reads the kernel backlight class directly, and external DDC/CI brightness is out of scope for v1. Without them the bar, the volume OSD and the internal-panel brightness OSD are unchanged.

## Testing only

- `grim`, for bar screenshots.
- ImageMagick, for pixel and colour checks on those screenshots.
- `dbus-daemon` and a private session bus, for the MPRIS integration tests. The tests start their own bus and never touch the real session bus.
- `notify-send` (libnotify, optional), for the notification end-to-end test. It runs only against the test's private `DBUS_SESSION_BUS_ADDRESS` and is skipped when the binary is missing.

## Not dependencies

No GTK, Qt, QML, EGL or web runtime: rendering is `wl_shm` plus FreeType.

## libxkbcommon

Required by the Wi-Fi password prompt to turn compositor keycodes into layout text; linked through cgo (`pkg-config xkbcommon`) and provided by `flake.nix`.
