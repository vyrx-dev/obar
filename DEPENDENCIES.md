# Dependencies

Grouped by what OBAR needs them for. `[optional]` means the bar still starts and runs without it; the note explains what degrades or hides.

## Build

- Go 1.27+ with cgo enabled.
- A C toolchain (`gcc` or `clang`) and `pkg-config`.
- Development headers for `freetype2`, `fontconfig`, and `libxkbcommon` (`xkbcommon`, used by keyboard prompts to resolve Wayland keycodes into layout text plus effective modifiers and layout group).
- For regenerating committed Wayland bindings only: `wayland-scanner`, `wlr-protocols`, and `wayland-protocols` (including stable `xdg-shell` XML). The `ext-background-effect-v1`, `ext-workspace-v1`, and `xdg-output-unstable-v1` XML files are vendored in the repository.

The repo's `flake.nix` provides both a buildable package (`nix build`) and a full development shell (`nix develop`). On other Linux distributions, install the matching development packages (`freetype`, `fontconfig`, `libxkbcommon`, `pkg-config`, `gcc`; plus `wayland`, `wayland-protocols`, and `wlr-protocols` only if regenerating protocol bindings).

`golang.org/x/image/{webp,bmp,tiff,draw}`, `github.com/srwiley/{oksvg,rasterx}`, and `github.com/BurntSushi/toml` are compiled directly into the binary for wallpaper previews, media cover art, SVG tray/provider icons, and TOML configuration parsing. No external SVG rasteriser (`rsvg-convert`, `resvg`, `gdk-pixbuf`) is required.

## Core Runtime

- A Wayland compositor implementing `zwlr_layer_shell_v1` (such as Niri or wlroots/Smithay compositors) and `wl_shm`.
- D-Bus:
  - **Session bus** for MPRIS media controls, StatusNotifierItem tray icons, and OBAR's built-in `org.freedesktop.Notifications` daemon. No separate notification daemon is needed; if another daemon already owns the name, OBAR waits without queueing.
  - **System bus** for UPower (`battery`), NetworkManager (`wifi`/`eth`), BlueZ (`bluetooth`), and `systemd-logind` (`PrepareForSleep` resume refresh).
- `/proc` and Linux `inotify`, for CPU, memory, disk, screen-recording detection, config live-reload, and package-manager update timestamps.

Brightness OSD reads `/sys/class/backlight/*/actual_brightness` directly using `poll(2)` via `golang.org/x/sys/unix` (no root, udev rule, or subprocess required).

## Fonts

Every build embeds Obar Sans (Inter Regular and SemiBold) and Obar Icons (CaskaydiaCove Nerd Font SemiBold). The subsets cover Latin UI text, common symbols, box drawing and all built-in icons. Install the full fonts for wider coverage. obar checks `OBAR_INTER_FONT_DIR` and `OBAR_NERD_FONT_DIR` first, then accepts matching families from `fc-match`. If either family or Fontconfig is missing, FreeType reads the corresponding subset from memory.

After changing icons, run `nix develop -c python3 scripts/build-fonts.py` and commit the three files in `internal/render/fonts/`. The pinned shell supplies the source fonts and fontTools. See `NOTICE` and `LICENSES/` for the OFL terms and glyph credits.

## Setup

`obar --setup` checks enabled modules, fonts, wallpaper tools and links. `obar --setup --all` includes disabled modules. The report exits 0 even with missing tools. Invalid arguments exit 2. Neither command creates a config, starts a bar or runs the suggested fixes. The Nix wrapper provides Fontconfig (`fc-match`).

## Optional Services & Tools

- `[optional]` **Workspace backends (`$NIRI_SOCKET`, `$SWAYSOCK`, or Wayland `ext_workspace_manager_v1`)**: selected automatically in that order to supply live workspace state, click/scroll switching, and focused-output hints without external CLI tools. Without any supported workspace backend, the workspaces module hides cleanly and the rest of the bar continues working on any `zwlr_layer_shell_v1` compositor.
- `[optional]` **PipeWire + WirePlumber (`wpctl`, `pactl`)**: powers the `volume` module, audio card, device-switch replacement toasts, and volume OSD.
- `[optional]` **UPower (`upower`) & `power-profiles-daemon` (`powerprofilesctl`)**: powers the `battery` module, charge-limit controls, and power-profile selector.
- `[optional]` **NetworkManager**: powers the `wifi` / Ethernet module and Wi-Fi card.
- `[optional]` **BlueZ (`bluez`, `bluetoothd`)**: powers the `bluetooth` module and device card over system D-Bus (`org.bluez`). Pairing registers a card-scoped `org.bluez.Agent1` only while the card is open and never calls `RequestDefaultAgent`, leaving any existing system default agent untouched. Without BlueZ or an adapter, the module hides cleanly.
- `[optional]` **StatusNotifierWatcher**: if another watcher is running, OBAR registers as host; if none is present, OBAR acquires the watcher name itself and runs as both watcher and host.
- `[optional]` **Distro package logs (`updates` module)**: detects the host distribution and watches its native package/update timestamp (NixOS `/etc/nixos/flake.lock` + generations, Arch family, Debian/Ubuntu family, Fedora DNF4/DNF5, Void, openSUSE).
- `[optional]` **Screen recording (`gpu-screen-recorder`, `wf-recorder`, `wl-screenrec`, or `OBAR_RECORD_CMD`)**: shows the recording dot when a supported recorder owned by the current user is running. Clicking the recording module revalidates live recorder presence and stops every matching owned recorder globally (`pidfd`-pinned identity checks, `SIGINT`, escalating to `SIGKILL` after a 5 s grace period), or runs `OBAR_RECORD_CMD` if set. Without a supported recorder, the indicator stays hidden.
- `[optional]` **ImageMagick (`magick` or `convert`)**: renders the shared canonical `204×115` JPEG thumbnails used by `obar`'s wallpaper picker in a single bounded child process (`-limit memory 128MiB -limit map 256MiB`, 24 MP scan cap) cached under `$XDG_CACHE_HOME/obar/wallpapers/` with one cache entry per source regardless of output scale, warmed once at startup in the background. Without ImageMagick, the picker decodes sources up to 8 MP in-process and skips larger files.
- `[optional]` **`swaybg`**: applies wallpapers selected from the picker or `obar --wall` (`swaybg -o <connector> -i <path> -m fill`, one detached process per output). `obar` scans only the directory configured in `[wallpaper] dir` (defaulting to `<XDG Pictures>/Wallpapers`, overridden by `-wallpaper-dir`). The last applied path is cached in `$XDG_CACHE_HOME/obar/wallpaper.json`, and active detached `swaybg` PIDs are tracked in `$XDG_RUNTIME_DIR/obar-swaybg-<display>.json` (falling back to `obar-swaybg.json` without a display) so a restart never drops or flickers the wallpaper. Closing the picker only releases its in-memory previews and workers; it never stops detached wallpapers. Without `swaybg`, the picker still opens and reports an inline error on apply.
- `[optional]` **`ai-usagebar`**: external CLI used by the `ai` module (`ai-usagebar usage --json`, schema v1, one call in flight). Setup checks enabled, configured providers locally with `ai-usagebar vendors --json`. OBAR never reads provider credentials or makes HTTP/OAuth calls itself. Without it, the bar shows `ai --` and the card reports `ai-usagebar unavailable`.
- `[optional]` **`gh` (GitHub CLI)**: powers the `github` module via authenticated `gh api` calls for notifications and activity (plus explicit mark-read writes). OBAR never reads tokens or `~/.config/gh/hosts.yml`. Without an authenticated `gh`, or with `-github=false`, the module hides cleanly.
- `[optional]` **`xdg-open` (`xdg-utils`)**: opens URLs for `obar --wiki`, `obar --support`, and clicked GitHub notification items (validated `https://github.com/...` URLs only, 10 s timeout).
- `[optional]` **MPRIS player** (`mpd` + `mpd-mpris`, Spotify, browsers, or `mpv` + `mpv-mpris`): powers the centered `media` label and media card. Local `file://` and `data:` cover art and guarded public HTTPS artwork (including Spotify image URLs rewritten to `i.scdn.co`, with WebP) are decoded in-process under a 2 MB source cap, 16 MP local and 4 MP / 4096 px remote limits; HTTPS uses the Go TLS stack with DNS/IP validation, redirect rechecks and no proxy. `[media] player` persists player choice in `config.toml`.
- `[optional]` **External brightness tools (`brightnessctl`, `ddcutil`)**: for monitors without `/sys/class/backlight` (such as DDC/CI desktop displays), keybinds can trigger OBAR's brightness OSD via `obar --osd brightness <0..100>`.

## Development & Testing Only

- `golangci-lint` (v2, configured in `.golangci.yml`), for static analysis.
- `dbus-daemon`, for private session-bus integration tests (`internal/mpris`, `internal/bluetooth`, `internal/tray`, `internal/notify`).
- `notify-send` (`libnotify`, optional), for the private-bus notification end-to-end test (skipped when absent).
- `grim` + ImageMagick (optional), for manual Wayland screenshot inspection.

## Not Dependencies

No GTK, Qt, QML, EGL, or web runtime: OBAR renders directly to `wl_shm` ARGB8888 buffers with FreeType.
