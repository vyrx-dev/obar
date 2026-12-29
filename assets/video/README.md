# obar Alpha film

[Direction](PROMPT.md) · [Edit and captions](scenes.json) · [Website player](../../website/index.html#demo)

The release runs for 64 seconds at 60 fps. The compositor draws 3,840 frames using synthetic data and obar’s own drawing code. It requires no Wayland session, running daemon or user settings. Run the commands below from the repository root.

## Build a review copy

Use Linux with Python 3.13, Fontconfig, Inter Regular, SemiBold and Bold, FiraCode Nerd Font Mono and CaskaydiaCove Nerd Font. FFmpeg needs libx264, AAC, Opus, ffprobe and the ebur128 filter. Install Go 1.27, CGO, pkg-config, FreeType, Fontconfig, libxkbcommon and Wayland development files, or pass --nix to run capture in the repository’s dev shell.

~~~bash
export TMPDIR="$(mktemp -d)"
export OPENBLAS_NUM_THREADS=1
python3.13 -m venv "$TMPDIR/venv"
source "$TMPDIR/venv/bin/activate"
python -m pip install -r assets/video/requirements.txt
python -B assets/video/render.py --nix --output "$TMPDIR/review"
python -B assets/video/validate.py --output "$TMPDIR/review" --proof-dir "$TMPDIR"
~~~

On NixOS, the Skia wheel may need these libraries before rendering.

~~~bash
export LD_LIBRARY_PATH="$(nix eval --impure --raw --expr '
  let pkgs = import (builtins.getFlake (toString ./.)).inputs.nixpkgs { system = builtins.currentSystem; };
  in pkgs.lib.makeLibraryPath [ pkgs.libGL pkgs.expat pkgs.stdenv.cc.cc.lib pkgs.zlib ]
')${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}"
~~~

The default uses variations of the project’s Aurora and Solstice artwork in art/. Recreate the launch sequence by adding --wallpapers "$HOME/Pictures/Wallpapers" to render.py. Supply local copies of these files with permission for the intended use. Each missing file falls back independently.

- forest-4.jpg
- cozy-fall-wallpaper-3840x2160-crisp-air-autumn-landscape-28161.jpg
- cozy-fall-wallpaper-3840x2160-peaceful-meadow-warm-tones-28162.jpg

The external originals stay outside Git. Run one job per TMPDIR. Temporary captures, the Go overlay, XDG directories, WAV and silent picture live under $TMPDIR/obar-film. For a smaller memory footprint use --workers 2. Reserve 13 GB of scratch space for the two-pass render, including the raw BT.709 frames. The release uses a 1,620 kb/s picture and 192 kb/s stereo AAC. Pass `--crf 21.5` for a single-pass review. Different font builds and encoders can affect pixels, peak level and file size.

## Change the edit

- scenes.json controls starts, duration, display copy, caption templates, placement, gesture times, gallery order, wallpaper dissolves and stem filenames. Starts and duration must lie on the 60 fps grid. cues.py maps each interval onto the authored timeline. Clicks, keypresses, caption delays and wallpaper times use the original seconds. Moving a scene boundary retimes the picture, sound and cues together. Audition large changes because score sections are resampled.
- native.py mounts the fixtures in native/ with a Go test overlay. The overlay suppresses the menu perimeter stroke for this film. It checks bar positions and runs the Antigravity robot test. The fixture files stay outside normal Go builds. The 1,280 logical pixel bar is captured at 2× and at 4× for the CPU close-ups. The film uses the amber wheel for each illustrated display change. In the current app, right-click toggles the value beside the icon and middle-click toggles text-only mode.
- backdrop.py produces sharp plates, matched Gaussian samples and picker previews. film.py clips samples to each surface before compositing native RGBA. The timer line, terminal and closing fold are motion graphics. The six native menus share one camera. The gallery focus list pairs arrival times with zero-based card indices in row order.
- The Disk fixture and the editor share the paths and initial count in scenes.json. The editor draws the configuration filename as text. Saving switches native captures on the same frame as the confirmation sound. No local configuration is read or written.
- Set `"alpha_announcement": false` to center the kinetic wordmark alone and omit the release announcement from WebVTT. The poster timestamp and both typing intervals are also in the manifest.
- sound.py and mix.py edit five supplied Opus stems from the earlier film project. The score and the mouse, keys, air and chime recordings stay separate. Tune the bus against decoded AAC. The release target is −14 LUFS integrated and −2 dBTP.
- To review individual frames after capture, run the following with the same wallpaper options. Omit --reuse-capture after edits to Go, Disk paths, fonts or wallpapers.

~~~bash
python -B assets/video/render.py --reuse-capture --still 6.25 20.8 25.75 29.8 35.5 40.7 47.25 49 57.46 60 63.85
~~~

## Release

Omit --output to render to website/assets. Inspect qa-sheet.png and closeup-proof.png from the encoded release at full resolution. The latter preserves source pixels. Check glass edges, wheel emphasis, the two Disk states, timer framing, alert timeouts, picker, curtain, all six camera stops, closing type and the URL-free end frame. Refresh the site hashes and byte counts after acceptance.

~~~bash
python -B assets/video/validate.py --proof-dir "$TMPDIR"
python -B assets/video/validate.py --pin
python3 website/tools/export_docs.py --check
python3 website/tools/check.py
node --check website/assets/site.js
git diff --check
ffmpeg -v error -xerror -i website/assets/obar.mp4 -f null -
~~~
