# 0004. Wallpaper picker

| | |
|---|---|
| Status | Implemented on `phase-12-wallpaper-picker`, 2026-11-28; live visibility check pending |
| Date | 2026-11-09 |
| Phase | 12, after the AI usage bar in Phase 11 and before the module layout editor in Phase 13 |
| Inputs | Owner request (2026-11-09), `docs/research/phase-12-14-references.md`, `AGENTS.md` Layout and Conventions, `docs/decisions/0002-module-layout-editor.md` |

## Context

The bar has no wallpaper control. The owner wants a small in-bar picker rather
than a separate application or a terminal command, opened directly from the bar.

The owner made three choices explicit:

- the selector layout should follow Tide Island's wallpaper picker;
- the wallpaper is applied with `swaybg`, not Noctalia's wallpaper service and
  not `swww`;
- the picker opens on middle-click over empty bar background.

The picker is implemented on `phase-12-wallpaper-picker` (2026-11-28): a 960 px
card (clamped to the output width minus 24 px) centred on the output with five
visible previews, a borderless search row, a uniformly random initial file, a
bounded memory and disk preview cache, and an apply-on-result flow that closes
only after swaybg starts. This decision records the trigger, the card, the scan
and cache limits, the apply path, the multi-output behaviour and the known
Noctalia conflict.

## Decision

Add one in-bar wallpaper picker, opened by middle-click on empty bar background.
It shows a Tide-style horizontal carousel of preview cards in a card against the
bar's inner edge and applies the selected file with `swaybg` on the output where
the picker was opened.

Tide's selector layout is reimplemented from its published behaviour. Tide is
GPL-3.0, so none of its QML, Python or assets are copied into obar.

## Trigger

Middle-click on empty bar background is the only way to open the picker. The
region is the same one that left-hold drags the bar and right-click opens the
Phase 13 layout editor: between the workspace cells, the media label and the
right-side chain, and only where `Bar.DragAllowed` is true and no module box
contains the point.

Middle-click was chosen over double-click. A middle click is one event with no
timeout and no timer; double-click needs a 250-350 ms disambiguation window and a
second timer to tell a single click from a double click. Middle-click also does
not collide with the existing 200 ms / 4 px left-hold bar drag or the right-click
layout editor.

Middle-click inside a module box is not part of this feature. Phase 14 gives
middle-click to cpu, memory, disk, wifi, volume and battery for the icon/text
toggle; everywhere else, including every other module, middle-click does nothing.

## The card

The picker is an in-bar card, never a TUI, external launcher or separate window.
It is horizontally centred on the output like the media card, with its square
bar-side edge attached and the shared slide-in motion; a middle-click only
selects the output.

| Element | Value |
|---|---|
| Card | 960 px wide, clamped to the output width minus 24 px, against the bar's inner edge; the owner matched the Tide reference on 2026-11-28 |
| Carousel | 5 preview cards in one horizontal row on a 187 px pitch, Tide-style |
| Preview | 204×115 centre, 159×90 sides at 0.78 scale and 0.65 opacity |
| Filename | 4 px under each preview, 22 px line: centre 11/600 `#d0d0d0`, sides 10/400 `#8a8a8a`, middle-elided |
| Selected card | 2 px `#d0d0d0` border with a 1 px `#121212` inner gap; Tide's `#60a5fa` blue is not copied |
| Search | borderless 34 px row 8 px above the carousel; 14 px magnifier at x≈26, centred placeholder `search wallpapers...` at 11/400 `#8a8a8a`, left-aligned query after the glyph; whole picker auto-focuses, filename filter is case-insensitive, Backspace edits, Escape clears first |
| Paging | wheel 3 cards, PageUp/PageDown 3, ←/→ 1, all with wrap; held repeats continue one snap from the live offset |
| Start | a uniformly random file per open (`math/rand/v2`, injected in tests) |
| Scrollbar | none |
| Apply row | every output connector obar knows; the card closes on success |

The card shows no scrollbar because the carousel pages in fixed steps and wraps.
Opening the picker does not start a slideshow, a shuffle or a timer.

Tide's measured layout facts are recorded in
`docs/research/phase-12-14-references.md`: card slot×1.15, 0.58 aspect, 200 ms
OutCubic scale/opacity, a 2.5 px selected border, five visible and four cached
cards, and a filename under each card. Obar keeps the layout idea, not Tide's
colours or animation code.

## Scan

The primary directory is `$XDG_PICTURES_DIR/Wallpapers`, not a hardcoded home
path, so the picker works on another distribution with a different user name.

`XDG_PICTURES_DIR` is resolved in this order, stopping at the first that gives a
usable value:

1. the `XDG_PICTURES_DIR` environment variable;
2. `xdg-user-dir PICTURES`, only when that binary exists on `PATH`;
3. the `XDG_PICTURES_DIR` assignment in `~/.config/user-dirs.dirs`, parsed as a
   shell-style quoted value;
4. `~/Pictures`, the XDG default when nothing else is set.

Parsing `user-dirs.dirs` is a few lines and needs no package, so the helper binary
is optional: the picker never requires `xdg-user-dirs` to be installed, and a
missing binary is not an error.

If the primary directory is missing or empty, the scan list falls back in this
order:

1. `$XDG_DATA_HOME/wallpapers`, defaulting to `~/.local/share/wallpapers`;
2. `~/.local/share/wallpapers` (also covered by 1 when `XDG_DATA_HOME` is unset);
3. `/usr/share/wallpapers`;
4. `/usr/share/backgrounds`;
5. each entry of `$XDG_DATA_DIRS` whose path ends in `/backgrounds` or
   `/wallpapers`.

Only existing directories are kept, duplicates are removed by real path (so a
symlinked or repeated entry appears once), and the scan does not recurse by
default: one directory level, as on the owner's machine.

`-wallpaper-dir <path>` overrides the whole scan list. The flag is repeatable:
each occurrence appends one directory in the order given, and when the flag
appears at all the default resolution and the fallback list are skipped. It does
not extend the default list and it is not a config file. No second config file is
added.

On this machine `XDG_PICTURES_DIR` is unset in the environment, `xdg-user-dir
PICTURES` prints `/home/vyrx/Pictures` and `~/.config/user-dirs.dirs` contains
`XDG_PICTURES_DIR="/home/vyrx/Pictures"`, so the picker resolves
`/home/vyrx/Pictures/Wallpapers`. That directory has 446 files / 1.9 GB: png 332,
jpg 306, jpeg 5 and webp 2, with `green-house.jpg` at 44.3 MB. The scan therefore
must be incremental and cancellable, not an eager decode of every file.

If no directory in the final list exists, the card shows one error row and the
module logs once; the bar keeps running.

Accepted extensions: jpg, jpeg, png, webp, gif, avif, tiff and bmp. The extension
set follows Tide's scanner. Skipped entries:

- non-regular files and symlinks;
- images whose header reports more than 24 MP;
- files that fail to decode.

AVIF is in the extension list for compatibility, but Go's standard library has
no AVIF decoder, and the build registers `x/image/webp`, `x/image/bmp` and
`x/image/tiff` only. An AVIF file is therefore skipped as a decode failure until
a decoder is chosen; it does not block the rest of the scan. TIFF decodes through
`x/image/tiff`. See the open questions.

The scan runs off the Wayland dispatch path and is cancelled when the card
closes. It publishes the completed list in one step so the random initial
centre is uniform over every file; the search row is usable while it runs. There
is no inotify watch and no background rescan while the picker is closed.

## Thumbnails and cache

Thumbnails are generated lazily for the five visible previews only. One optional
ImageMagick child at a time (`magick`, then `convert`) renders a 204×115 q80 JPEG
to stdout: `-limit memory 128MiB -limit map 256MiB -define jpeg:size=408x230
<source> -auto-orient -thumbnail 204x115^ -gravity center -extent 204x115
-quality 80 jpg:-`. The bar decodes only that small JPEG; the 159×90 side cards
are scaled from it with `x/image/draw`, so a source image is never decoded in the
bar. One worker runs one child/request at a time and drops a request or a
finished image whose generation a newer open replaced; only five previews are
requested and the picker does not derive thumbnails for all 446 files. The
in-memory previews are a 12-entry LRU. Closing destroys the menu, surfaces and
buffers, clears the LRU and calls `debug.FreeOSMemory()` once.

Without `magick` or `convert`, only sources up to 8 MP are decoded in-process
(Go's standard image packages plus `x/image/webp`, `x/image/bmp` and
`x/image/tiff`); a larger source returns a skip and is logged rather than held in
the bar. There is no rasteriser dependency of obar itself and no image daemon;
ImageMagick is an optional external tool.

Previews are cached as q80 JPEGs under
`$XDG_CACHE_HOME/obar/wallpapers/`, or the platform config/cache equivalent when
`XDG_CACHE_HOME` is unset. The cache key contains:

- the absolute source path;
- the source mtime;
- the source size;
- the requested width and height.

A changed source file therefore misses the old entry and is re-rendered. The
cache holds only thumbnails; the original wallpaper is never modified or copied
over. An unwritable cache directory degrades to in-memory previews and logs once.

## Apply with swaybg

`swaybg` is the owner's explicit choice. Obar runs one `swaybg` child per output
and keeps it after the picker closes, so the wallpaper stays up without a daemon
of obar's own.

`swaybg` has no IPC. To change a wallpaper, obar kills the child for that output
and starts a new one:

```text
swaybg -o <connector> -i <path> -m fill
```

- The picker applies to every connector the bar currently knows, one
  kill/restart per output; there is no per-output choice in v1.
- The restart runs off the Wayland dispatch path and never blocks input.
- A missing `swaybg`, a non-zero exit or a failed spawn keeps the card open with
  one error row and logs once. The card closes only after the manager starts the
  child; a failure never takes the bar down.
- Children are terminated on bar shutdown. A stale child from an earlier obar
  run is not trusted to belong to this process; the phase must identify its own
  children before killing anything.

There is no slideshow, interval, random rotation or per-output persistence in
this feature. Applying a wallpaper is a one-shot action.

## Multi-output

The bar already creates one layer surface per output. The picker follows the same
model: its card opens on the output whose bar received the middle-click, and one
apply then restarts a child for every connector the bar knows.

If an output is unplugged while a swaybg child is running, the child is not
re-parented or migrated; the next apply starts a child for the connected outputs.
Per-output wallpaper memory is not kept across restarts. A future "remember last
wallpaper per output" would need a settings field and is out of scope here.

## Noctalia conflict and open risk

Noctalia currently draws a `noctalia-wallpaper` background surface on both
outputs (`niri msg layers`). `swaybg` exists at
`/run/current-system/sw/bin/swaybg`, but no swaybg, awww or hyprpaper process is
running.

This is an open risk: swaybg may be hidden underneath Noctalia's background, or
the two may fight over the output. The owner explicitly wants swaybg, so Phase 12
must resolve the conflict as part of the feature:

1. Verify visibility live on the owner's session with Noctalia running.
2. Either stop/disable Noctalia's wallpaper layer, or document the exact Noctalia
   setting the owner must change.
3. Do not kill Noctalia. Only the wallpaper layer or its configuration may be
   changed, and only with the owner's knowledge.
4. Do not claim the wallpaper works before this check. A card that updates while
   the screen does not change is a failure, not a success.

## Failure and recovery

| Failure | Behaviour |
|---|---|
| No resolved scan directory exists, or it is unreadable | Empty card with one error row; one log line. |
| A file fails to decode | Skip it, continue the page, one log line per distinct failure. |
| Image over 24 MP | Reject before decode, no preview card; the skipped count is logged once. |
| Cache directory unwritable | In-memory previews only, one log line. |
| `swaybg` missing | One error row and one log line; the picker stays open. |
| `swaybg` exits non-zero | One error row and one log line; the previous child is gone. |
| Output disconnected during apply | Skip that output, finish the others, one log line. |
| Card closed during scan or decode | Cancel the work; no commit after close. |

A failed apply leaves the bar and the picker running. The user can close and
reopen the card or pick another file.

## Licensing

- Tide Island is GPL-3.0. Its `WallpaperPickerLayer.qml`, embedded Python scanner
  and assets are not copied. Only the observed layout behaviour is reimplemented.
- Noctalia is MIT; any adapted Noctalia pattern needs its notice.
- Tabler icons are MIT, but this feature uses no Tabler assets.
- CaskaydiaCove Nerd Font is OFL-1.1 and is already a runtime font dependency; the
  wallpaper picker adds no glyph.

No new font, icon set, image asset or QML/runtime is added.

## Scope boundary

In scope: one scanned directory list, one in-bar carousel, a filename search
field, apply with swaybg on the opened output, lazy thumbnails, one cache, error
rows and logs.

Out of scope for v1:

- tags, favourites or sorting controls;
- a scrollbar, grid view or free arrangement;
- a slideshow, shuffle, interval or random wallpaper;
- EXIF orientation is handled by ImageMagick's `-auto-orient` when the preview
  tool is present; the in-process fallback still does not read it;
- an AVIF decoder beyond the extension list;
- copying, editing or deleting the user's wallpaper files;
- a second config file, per-output wallpaper memory or a wallpaper history;
- applying through Noctalia, `swww` or any other wallpaper daemon;
- a TUI, external launcher or separate picker window.

## Open questions

- **Noctalia conflict:** can swaybg be visible while Noctalia still draws its
  background, or must the owner disable Noctalia's wallpaper layer? Phase 12 must
  answer this live.
- **Default selection:** should the picker preselect the wallpaper currently on
  screen? swaybg has no IPC, so obar cannot ask it which file it is showing; a
  remembered path would need persistence. Resolved: no preselection; each open
  starts on a uniformly random file from the list.
- **AVIF:** accept the extension and skip files that fail, or remove avif from the
  v1 list until a decoder is chosen? Proposed: keep the list and skip decode
  failures, without claiming AVIF support.
- **EXIF orientation:** resolved for the normal path: ImageMagick's
  `-auto-orient` applies the tag. The 8 MP in-process fallback still does not
  read it.
- **Cache growth:** evict by total size, by age, or not at all in v1? Proposed:
  no automatic eviction; the cache is small JPEGs and lives under the user cache
  directory, so the owner can delete it.

## References

- `docs/research/phase-12-14-references.md` - Tide and Noctalia citations, live
  wallpaper counts and the conflict evidence
- `docs/decisions/0002-module-layout-editor.md` - Phase 13, the next feature
- `docs/decisions/0003-ai-usage-bar.md` - Phase 11, the preceding feature
- `AGENTS.md` - layout, gesture regions, menu palette and safety rules
- `PROGRESS.md` - performance ledger and known issues

## Addendum: commands, state and restore (2026-11-30)

Next/previous/random existed only in Noctalia and vanished with it; the shell
scripts (`~/Scripts/set-wallpaper*`) `shuf`, `pkill` and restart `swaybg` with no
remembered state. This addendum keeps one wallpaper manager and one IPC socket
and adds the missing verbs on top.

`obar --wall` now accepts `open` (default and bare), `next`, `prev`, `random`
and `set <index>`. The flag is a `flag.Value` with `IsBoolFlag`, so a bare
`--wall` still works while `--wall next` and `--wall=next` both parse; unknown
values exit 2 with one line. The socket request stays `wallpaper` for open and
becomes `wallpaper <verb> [index]` for a change; the reply is `ok <display>` for
open, `ok <path>` for a change and `error <text>` otherwise. The open path and
its print are unchanged, and a bare `wallpaper` line is still accepted. One
change is in flight at a time (`error busy` otherwise); the scan and apply run
off the dispatch path and the client's budget is 30 s.

`internal/wallpaper.List` collects the same sorted, header-checked candidates the
picker draws. `next` and `prev` index the fresh list and wrap; an unknown or
absent current starts at the first/last. `random` uses `math/rand/v2` and
excludes the current path while another exists. The last successfully applied
path is stored in `$XDG_CACHE_HOME/obar/wallpaper.json` through temp+rename;
missing, unreadable or corrupt content is the empty state. It is a cache file,
not a `layout.json` key and not a second config file. The picker's successful
apply saves it too. One path is applied to every connector and remembered, so the
state is the last wallpaper rather than per-output memory (which remains out of
scope).

After the first frame the bar re-applies that path when it still exists as a
regular direct child of a resolved wallpaper directory. This is not optional:
`Manager.Close` kills obar's own swaybg children on shutdown, so without restore
a bar restart removes the wallpaper entirely. A gone file, a path outside the
roots or a missing `swaybg` logs once and leaves the bar running, with no card,
popup or timer. `swaybg` stays optional. No idle timer, permanent goroutine or
new dependency is added; a change is one short-lived goroutine and a one-shot
client request.
