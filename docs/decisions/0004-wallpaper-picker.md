# 0004. Wallpaper picker

| | |
|---|---|
| Status | Implemented on `phase-12-wallpaper-picker`, 2026-11-28; refined on `fix/wallpaper-picker-look-and-scroll` (`920×199`, borderless search, single-leg motion); live visibility check pending |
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

The picker is implemented on `phase-12-wallpaper-picker` (2026-11-28) and
refined for a calmer, sleeker strip: a `920×199` card (clamped to the output
width minus 24 px) centred on the output with a `208×117` focal preview,
`160×90` side previews (focal is 1.30× side), 115 px outer peeks, a borderless
full-width top search row, single-leg fractional carousel motion with no
trailing queue, an applied-state checkmark badge and a uniformly random initial
browse selection. This decision records the trigger, the card, the scan and
cache limits, the apply path, the multi-output behaviour and the known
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
bar-side edge attached, the shared card border, opacity, blur and slide-in
motion; a middle-click only selects the output.

| Element | Value |
|---|---|
| Card | `920×199` logical px against the bar's inner edge, centred with a 12 px screen margin; height clamps to `82 + 9·k` and width to `min(920, output − 24)` |
| Carousel clip | Horizontal inset 1 px (`clipW = W − 2`, 918 px at desktop size), clipping outer peeks cleanly inside the 1 px card border and hiding any side slot with fewer than 32 px exposed |
| Focal preview | `208×117` (`16×13`, `9×13`) at `(356, 48)`, radius 10, centre Y 106.5, full brightness |
| Side previews | `160×90` at `(156, 61.5)` and `(604, 61.5)`, radius 8; focal is 1.30× side; outer neighbours peek 115 px at `x = −44` and `x = 804`; `#141414` at alpha `0x73` (~45%) wash fading with prominence `1 − f` |
| Image gap | 40 px everywhere: `1 + 115 + 40 + 160 + 40 + 208 + 40 + 160 + 40 + 115 + 1 = 920` |
| Captions | 6 px below each preview; focal at y=171 in a 18 px line (`12 px` semibold `MenuForeground`), sides at y=157.5 in a 16 px line (`11 px` regular `MenuSecondaryForeground`). Only fully visible previews show captions; clipped outer peeks never draw fragments; the 10 px bottom inset lands at y=199. |
| Selected card | 2 px silver `AccentForeground` outline outside the focal image with 1 px `MenuBackground` separation, smoothly crossfaded by prominence `f` during motion |
| Side states | 1 px `WallpaperHoverStroke` hairline on a hovered settled side; hover and thumbnail clicks are suppressed while the carousel is moving |
| Applied badge | `20×20` circular dark badge with `\uf00c` checkmark, inset 6 px from the top-right of whichever card matches the remembered applied path, independent of browse selection |
| Search | Borderless full-width top row at y=8..40, `W − 32` wide with 16 px side padding: no box fill or border. A soft `28×28` circular `MenuBoxFill` badge at the left holds the 14 px magnifier glyph (`MenuSecondaryForeground` at rest, `AccentForeground` when focused); `"Search wallpapers…"` and the typed query are centred in the middle area (`MenuSecondaryForeground` / `MenuForeground`) with a 12 px gap from the badge and clear slots; a `28×28` clear `×` button inset 2 px at the top-right appears only while the query is nonempty. Click/typing focuses; static `1×15` `MenuForeground` caret after the query (or 2 px before a visible placeholder; no blink timer); query capped at 64 runes with Unicode-safe backspace and visible suffix. |
| Paging | Wheel and horizontal touchpad move by notches, arrows one and PageUp/PageDown three with wrap. Pages Reset immediately; steps drive one bounded fractional 180 ms `EaseOutCubic` leg clamped to `±1` slot (`ActiveLimit = 1.0`) that retargets from the live offset and leaves no queued trailing leg when input stops. |
| Start | a uniformly random file per open (`math/rand/v2`, injected in tests), preserved independently of the applied-path badge |
| Scrollbar | none |
| Apply row | every output connector obar knows; the card closes on success |

The card shows no scrollbar because the carousel pages in fixed steps and
wraps. Opening the picker does not start a slideshow, a shuffle or a timer.

The responsive ladder uses `clipW = W − 2`,
`k = min(13, (clipW − 6)/16, (H − 82)/9)`, `focalW = 16·k`,
`focalH = 9·k`, `cardH = 82 + 9·k`. At `k < 13`, or when
`clipW < focalW + 2·(40 + 32)`, the picker is focal-only and slide animation is
disabled; at `k < 6` it shows one bounded message and any dismiss press closes
the card. The search row spans `W − 32` (16 px side padding) and drops its
decorative magnifier badge before sacrificing usable query width.

The geometry lives in the zero-dependency `internal/carousel` package:
`AnchorOffset` keeps adjacent edges exactly 40 px apart at every fractional
position, `CardAt` interpolates rectangle, radius and prominence, `RoundPhysical`
rounds physical edges independently, circular indexing wraps long lists and
deduplicates short lists by nearest distinct item. Draw order is `-4..+4`
farthest-to-nearest around the live offset so the focal card paints last.
Motion is a single clamped leg (`ActiveLimit = 1.0`) with no queued `Pending`
steps or `Advance` legs, so a fast touchpad burst settles within one
`WallpaperSnapDuration` (180 ms) after the last input and never trails.
`internal/render` adds zero-allocation fractional bilinear rounded-image draw
(`DrawImageRoundRectFractional`) and an exact-size settled fast path
(`DrawImageRoundRect`). The renderer and pointer hit test share the same moving
rectangles and physical clip; a slot needs at least 32 logical px inside the
horizontal clip to draw or accept input, outer peeks stay clickable over their
visible image pixels, and only drawn slots accept clicks. A short filtered list
draws each match once. The compositor frame callback drives both the reveal
slide and carousel motion, stopping cleanly with one final settled repaint and
no idle timer or wakeup.

Escape clears a nonempty query or focused search and exits focus first; a
second Escape dismisses the picker. Left/right arrows, PageUp/PageDown and
Enter continue to work while the search is focused.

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

The picker and startup warm pass share one 208×117 q80 JPEG per source.
ImageMagick (`magick`, then `convert`) uses `-define jpeg:size=416x234`,
`-auto-orient -thumbnail 208x117^ -gravity center -extent 208x117 -quality 80 jpg:-`
with the existing memory and map limits. The focal preview uses the native
JPEG dimensions at full size and 1×. Higher output scales and the smaller side images are
derived in memory only. The warm pass pauses while the picker is open.

The menu submits one decode at a time. The settled preview demand window is the
seven paths around the base selection in order `0, −1, +1, −2, +2, −3, +3`, plus
one directional outer slot (`−4` or `+4`) during a transition spanning more than
one slot, capped at eight paths. On completion it asks for the first missing
preview; no list of scrolled-past work builds up. `WallpaperNeed` carries the
scanned source `Size`/`ModTime` and target focal/side geometry, so completions
with stale generation, geometry or source metadata are rejected. A failed path
is skipped for the rest of that open. The worker checks the settled demand
window and card geometry before scaling a side image outside the menu lock.
Delivery rechecks geometry, metadata and demand again so a filter, resize or
scroll cannot insert a stale pair. The draw snapshot is a fixed `[9]` array of
slot `-4..+4`, and fitted captions/search text are cached on selection, query
or layout changes so animated paint frames perform zero string fitting and zero
allocations. Frame callbacks never scale images or build scaled buffers.

The shared LRU holds at most 12 canonical previews. The menu retains at most
16 display images as eight focal/side pairs, covering the seven-path window and
one transition path, promoting the visible paths together. Closing cancels the
generation and clears the shared memory cache. The closing snapshot survives
the slide-out, then the picker releases its buffers, images and surfaces and
calls `debug.FreeOSMemory()` once.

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
