# 0004. Wallpaper picker

| | |
|---|---|
| Status | Implemented on `phase-12-wallpaper-picker`, 2026-11-28; live visibility check pending |
| Date | 2026-11-09 |
| Phase | 12, after the AI usage bar in Phase 11 and before the module layout editor in Phase 13 |
| Inputs | Owner request (2026-11-09), layout and visual conventions, `docs/decisions/0002-module-layout-editor.md` |

## Context

The bar has no wallpaper control. The owner wants a small in-bar picker rather
than a separate application or a terminal command, opened directly from the bar.

The owner made three choices explicit:

- the selector layout should be a horizontal preview carousel;
- the wallpaper is applied with `swaybg`, not another shell's wallpaper service
  and not `swww`;
- the picker opens on middle-click over empty bar background.

The picker is implemented on `phase-12-wallpaper-picker` (2026-11-28): a 960 px
card (clamped to the output width minus 24 px) centred on the output with up to
five visible previews, a borderless search row, a uniformly random initial file, a
bounded memory and disk preview cache, and an apply-on-result flow that closes
only after swaybg starts. This decision records the trigger, the card, the scan
and cache limits, the apply path, the multi-output behaviour and the known
background-layer coexistence risk.

## Decision

Add one in-bar wallpaper picker, opened by middle-click on empty bar background.
It shows a horizontal carousel of preview cards in a card against the
bar's inner edge and applies the selected file with `swaybg` on the output where
the picker was opened.

The selector layout is reimplemented from published behaviour. The reference
implementation is GPL-3.0, so none of its QML, Python or assets are copied into
obar.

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
| Card | Up to 960×243 logical px against the bar's inner edge, centred with at least 12 px on each side and 8 px clear of the opposite edge |
| Carousel | Five square-cornered 16:9 images with 16 px gaps and 24 px outer margins at full width. Narrow outputs clip the sides symmetrically. |
| Preview | At full size, a full-brightness 272×153 centre at y=54. The four 144×81 sides at y=90 have a 58% `#141414` wash and a 1 px half-opacity silver stroke on hover. |
| Filename | 4 px below each image in a 22 px line, middle-ellipsized to the visible width with 2 px insets. Centre uses 12 px semibold `#e4e4e4` and sides use 10 px regular `#949494`. |
| Selected card | 2 px silver `#d4d4d4` outline with a 1 px `#141414` inner gap |
| Search | Borderless 34 px row at y=12 with 8 px below it, 14 px magnifier at x=26, centred placeholder `search wallpapers...` and left-aligned query. Typing immediately filters filenames case-insensitively. Backspace edits and Escape clears first. |
| Paging | Wheel and horizontal touchpad move one card per notch, arrows move one and PageUp/PageDown move three. All wrap. Each single step starts a fresh 200 ms cubic ease-out snap of up to 16 px. Multi-step jumps settle immediately. |
| Start | a uniformly random file per open (`math/rand/v2`, injected in tests) |
| Scrollbar | none |
| Apply row | every output connector obar knows; the card closes on success |

The card shows no scrollbar because the carousel pages in fixed steps and wraps.
Opening the picker does not start a slideshow, a shuffle or a timer.

The height budget excludes the bar, its margin and the 8 px screen inset.
A smaller compositor configuration further limits the card. The search and
caption rows keep their normal size while the previews shrink in whole 16:9
units. The snap leaves room for the 1 px card border, 2 px outline and 1 px
inner gap on either side of the focal preview. With no spare room it settles
immediately.

The renderer and pointer hit test share the preview and caption rectangles,
including the current snap offset. Hover follows the last pointer position
as the row moves. A slot needs at least one logical pixel inside the border
to draw or accept input. A short filtered list draws each match once.
Only drawn slots accept clicks. The compositor drives both the reveal slide
and carousel snap.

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
set follows the reference scanner. Skipped entries:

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
Only the main loop receives scan pages and completion signals. It ignores
old generations even if the picker reopens before the previous slide ends.

## Thumbnails and cache

The picker and startup warm pass share one 272×153 q80 JPEG per source.
ImageMagick (`magick`, then `convert`) uses `-define jpeg:size=544x306`,
`-auto-orient -thumbnail 272x153^ -gravity center -extent 272x153 -quality 80 jpg:-`
with the existing memory and map limits. The focal preview uses the native
JPEG dimensions at full size and 1×. Higher output scales and the smaller side images are
derived in memory only. The warm pass pauses while the picker is open.

The menu submits one decode at a time. On completion it rechecks the latest
selection in order 0, −1, +1, −2, +2 and asks for the first missing preview.
No list of scrolled-past work builds up. A failed path is skipped for the
rest of that open. The worker checks the settled row inside the card border
before scaling a side image outside the menu lock. Delivery checks visibility
and dimensions again so a filter, resize or scroll cannot insert a stale pair.
Drawing and frame callbacks never request or scale images.

The shared LRU holds at most 12 canonical previews. The menu retains at most
12 display images as six focal/side pairs, promoting the visible paths
together. Closing cancels the generation and clears the shared memory cache.
The closing snapshot survives the slide-out, then the picker releases its
buffers, images and surfaces and calls `debug.FreeOSMemory()` once.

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
- the canonical width and height, independent of output scale.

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

## Background-layer conflict and open risk

Another desktop shell may draw its own background surface on every output.
`swaybg` exists at `/run/current-system/sw/bin/swaybg`, but no swaybg, awww or
hyprpaper process is running.

This is an open risk: swaybg may be hidden underneath another wallpaper layer,
or the two may fight over the output. The owner explicitly wants swaybg, so
Phase 12 must resolve the conflict as part of the feature:

1. Verify visibility live on the owner's session while another background layer is running.
2. Either stop/disable the other shell's wallpaper layer, or document the exact
   setting the owner must change.
3. Do not kill the other desktop shell. Only the wallpaper layer or its
   configuration may be changed, and only with the owner's knowledge.
4. Do not claim the wallpaper works before this check. A card that updates while
   the screen does not change is a failure, not a success.

## Failure and recovery

| Failure | Behaviour |
|---|---|
| No resolved scan directory exists, or it is unreadable | Empty card with one error row; one log line. |
| A preview fails to decode | Keep its placeholder, continue with the next visible file and log the first failure. |
| Image over 24 MP | Reject before decode, no preview card; the skipped count is logged once. |
| Cache directory unwritable | In-memory previews only, one log line. |
| `swaybg` missing | One error row and one log line; the picker stays open. |
| `swaybg` exits non-zero | One error row and one log line; the previous child is gone. |
| Output disconnected during apply | Skip that output, finish the others, one log line. |
| Card closed during scan or decode | Cancel the work; no commit after close. |

A failed apply leaves the bar and the picker running. The user can close and
reopen the card or pick another file.

## Licensing

- The reference picker is GPL-3.0. Its QML, embedded Python scanner and assets
  are not copied. Only the observed layout behaviour is reimplemented.
- The other desktop-shell reference is MIT; any adapted pattern from it needs its notice.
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
- applying through another shell's wallpaper service, `swww` or any other wallpaper daemon;
- a TUI, external launcher or separate picker window.

## Open questions

- **Background-layer conflict:** can swaybg be visible while another shell still
  draws its background, or must the owner disable that wallpaper layer? Phase 12
  must answer this live.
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
- **Cache growth:** the completed warm pass prunes old entries and enforces
  a 128 MiB disk budget.

## References

- `docs/decisions/0002-module-layout-editor.md` - Phase 13, the next feature
- `docs/decisions/0003-ai-usage-bar.md` - Phase 11, the preceding feature
- Layout, gesture regions, menu palette and safety rules

## Addendum: commands, state and restore (2026-11-30)

Next/previous/random vanished with the previous desktop shell; the shell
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
