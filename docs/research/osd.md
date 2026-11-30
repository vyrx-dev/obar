# OSD research: brightness and volume

Verified on 2026-11-09 from the owner's sample image, the local Tide Island and
Noctalia clones in this checkout, the live Noctalia settings under
`~/.local/state/noctalia/`, and the live sysfs and PipeWire state on the owner's
machine. No OSD was implemented, no volume or brightness value was changed, and
no Noctalia setting was written.

Scope is brightness and volume only. Caps Lock and Num Lock OSDs are explicitly
out of scope for obar and are not part of this research except where Noctalia's
existing lock-key OSD affects the duplicate-OSD warning.

## 1. The owner's sample

File: `docs/reference/osd-sample.png`.

| Thing | Measurement |
|---|---|
| Image | 376x119 px, RGBA PNG whose alpha channel is fully opaque (alpha 1 everywhere), blurred |
| Pill | 297x62 px at x41-337, y41-102; horizontal radius about 31 px, so a capsule |
| Pill position | centred horizontally: pill centre x189, image centre x188 |
| Track | 219x4 px at x80-298, y about 72-75 |
| Insets | 39 px from the pill's left and right edges to the track |
| Fill | 26x4 px from x80 to x105, left-anchored; 26/219 = 11.9% of the track |
| Fill ends | square right end, no thumb, no knob |
| Pill colour | near-black at about 0.73 alpha over the backdrop |
| Track colour | about `#303030` |
| Fill colour | about `#d0d0d0` |
| Text, icon, divider, border | none |

The image is blurred, so the pixel values are not the source colours. Sampling
the PNG directly gives fill `#6b6b69` at (88, 73), track `#1c1c1a` at (200, 73)
and backdrop `#424140` at (20, 20). The backdrop is not the bar's `#121212`,
which means the sample was captured over a dimmed or differently coloured
backdrop, and every sampled colour is mixed with it. The pill and track values
above are the deblurred estimates, not raw samples.

What the sample establishes:

- one dark capsule, one thin horizontal track, one left-anchored fill;
- no text, no icon, no divider, no border, no thumb;
- the fill is a level indicator, not a slider with a handle;
- the capsule is much wider than the track, with generous 39 px end insets.

What it does not establish: the intended logical size (the crop may be scaled),
the exact alpha and track colour, any animation, where the capsule sits relative
to a bar, or whether it appears on one output or all outputs.

## 2. Tide Island

Source: local clone at `Tide-island/`, commit `fbc165d`.

Tide's OSD is a `split` state of the same single island capsule, not a separate
window. The relevant files are `Tide-island/qml/island/OsdLayer.qml` and
`Tide-island/DynamicIslandWindow.qml`.

| Thing | Tide value | Citation |
|---|---|---|
| Capsule in OSD mode | 248x38 logical px | `DynamicIslandWindow.qml:1102`, `:2155-2156` |
| Content | icon, bold percentage, 30x30 ring | `OsdLayer.qml:51-72`, `:82-84` |
| Ring | 30x30, 3.5 px stroke, 16% white track | `OsdLayer.qml:89-90`, `:109`, `:119` |
| Content padding | 18 px left, 16 px right | `OsdLayer.qml:55`, `:84` |
| Auto-hide | 1250 ms | `DynamicIslandWindow.qml:1058`, `:2028` |
| Show opacity | 280 ms `InOutQuad` | `OsdLayer.qml:40-45` |
| Hide opacity | 200 ms `InOutQuad` | `OsdLayer.qml:40-45` |
| Width/height/radius morph | 280 ms `OutQuint` | `DynamicIslandWindow.qml:2131`, `:2276-2290` |
| Brightness source | `QFileSystemWatcher` on `/sys/class/backlight/*/brightness` | `backend/SysBackend.cpp:427-429`, `:436-453` |
| Volume source | `pactl subscribe` | `backend/SysBackend.cpp:364-381` |

Tide's OSD is one window per screen and every monitor shows it. That per-screen
fact comes from the earlier survey in `docs/research/tide-island.md`, not from a
line citation here.

Two details matter for obar:

- Tide reads `brightness`, not `actual_brightness`, and watches it with
  `QFileSystemWatcher`. The owner's verified mechanism is stronger: block in
  `poll(2)` on `actual_brightness`, as recorded in section 4.
- Tide coalesces audio events before querying. The current clone uses an 80 ms
  debounce (`SysBackend.cpp:19`, `:364-367`); the 16 ms value from the owner's
  earlier note was not reproduced in this checkout, so the exact Tide value is
  unconfirmed. Obar's proposed 30-50 ms coalescing window is independent of it.

Transferable: the transient capsule, the 1250 ms auto-hide, the short opacity
fade and the width morph. Not transferable: the icon, the percentage text and
the ring, because the owner's sample deliberately has none of them.

## 3. Noctalia

Source: local clone at `noctalia/`, plus the live settings.

Noctalia runs a dedicated overlay named `noctalia-osd`:

| Thing | Noctalia value | Citation |
|---|---|---|
| Layer | `LayerShellLayer::Overlay` | `src/shell/osd/osd_overlay.cpp:623` |
| Exclusive zone | 0 (`-1` only for the centred case) | `osd_overlay.cpp:628` |
| Keyboard | `LayerShellKeyboard::None` | `osd_overlay.cpp:633` |
| Input region | empty | `osd_overlay.cpp:660` |
| Blur | requested via `setBlurRegion` on the rounded card | `osd_overlay.cpp:914`, `:719-720` |
| Surface / card | 252x62 surface, 252x46 card | live measurement |
| Radius | 12 px, derived from the shared style token | `osd_overlay.cpp:172-175`, `:913` |
| Progress | 6 px high, rounded | `osd_overlay.cpp:164`, `noctalia/src/config/config_types.h` |
| Content | icon, percentage, progress bar | `src/shell/osd/audio_osd.cpp:19-27` |
| Hide delay | 1400 ms default | `src/config/config_types.h:882` |
| Show | 200 ms `EaseOutCubic`, clip-grow from the anchored edge | `osd_overlay.cpp:933-945`, `:995` |
| Hide | 200 ms `EaseInQuad` | `osd_overlay.cpp:1011-1013` |
| Position | `top_center` default | `config_types.h:879` |
| Offsets | live 18 px horizontal, 7 px vertical | `~/.local/state/noctalia/settings.toml:154-156` |
| Monitors | empty list means all outputs | `osd_overlay.cpp:432-436`, `:447-450` |
| Follow focused output | false by default | `config_types.h:888` |

The live `settings.toml` has an `[osd]` table that sets only `offset_x = 18` and
`offset_y = 7`. Everything else comes from the defaults in
`noctalia/src/config/config_types.h:856-891`: `enabled = true`,
`kinds.volume = true`, `kinds.volume_output = true`,
`kinds.brightness = true`, `hide_delay_ms = 1400`, `position = top_center`,
`monitors = []` and `follow_focused_output = false`. Noctalia therefore already
shows volume and brightness OSDs on every output today.

Noctalia's `kinds.lock_keys` default is also true, so it also shows Caps Lock and
Num Lock OSDs. Those are out of scope for obar. This matters for the duplicate
warning: disabling Noctalia's entire OSD also removes its lock-key OSD, while
disabling only the two duplicate kinds leaves it in place.

### Duplicate warning

Obar's OSD and Noctalia's OSD would both appear for the same volume or
brightness change. They do not overlap exactly (Noctalia at top centre, obar at
the bar edge), but the user would see two different indicators for one action.
Noctalia must be told to stop showing those two kinds, or the owner must accept
the duplication. Obar does not detect, suppress or reconfigure Noctalia.

The exact owner action is recorded in `docs/decisions/0007-osd.md`. It is a
Noctalia CLI command, not an obar change, and it was deliberately not run while
this document was written.

## 4. Live brightness environment

| Thing | Live value |
|---|---|
| Backlight devices | one: `/sys/class/backlight/amdgpu_bl1`, symlinked to the eDP connector |
| `brightness` | 65535 |
| `actual_brightness` | 63576 |
| `max_brightness` | 65535 |
| Ownership and modes | `root:root`; `brightness` 0644, `actual_brightness` 0444 |
| User writable | no, and obar does not need to write |
| `brightnessctl` | 0.5, present, uses logind for the privileged write |
| `light`, `xbacklight` | absent |
| `ddcutil` | 2.2.7, present |
| Internal percentage | 63576 / 65535 = 97.0% |

### Event mechanism

The kernel backlight core calls `kobject_uevent(KOBJ_CHANGE)` and
`sysfs_notify()` on the `actual_brightness` attribute when the brightness
changes. A userspace process can therefore wait without polling:

1. open `actual_brightness` read-only;
2. read the current value once to seed the baseline;
3. block in `poll(2)`/`unix.Poll` with `POLLPRI` on that descriptor;
4. on return, seek to offset 0 and read the file to clear the notification;
5. parse the value and compare it with the last one.

This needs no root, no timer, no subprocess and no udev rule. Inotify on sysfs
is not reliable for this attribute; `poll(2)` on the attribute itself is the
supported path. A single goroutine can own the descriptor for the life of the
bar. If the descriptor is closed or the device disappears, the goroutine exits
and the brightness OSD is disabled for the rest of the run.

`actual_brightness` is preferred over `brightness` because it reflects what the
panel is actually doing. Reading `brightness` would show the requested value
even when the hardware clamps it. If a machine exposes only `brightness`, the
same mechanism works on that file.

### The owner's keybinds

From the live niri config:

| Bind | Command |
|---|---|
| `XF86MonBrightnessUp` | `brightnessctl --class=backlight set +10%` |
| `XF86MonBrightnessDown` | `brightnessctl --class=backlight set 10%-` |
| `Mod+Alt+XF86AudioRaiseVolume` | `brightnessctl --class=backlight set +10%` |
| `Mod+Alt+XF86AudioLowerVolume` | `brightnessctl --class=backlight set 10%-` |
| `Mod+XF86AudioRaiseVolume` | `ddcutil setvcp 10 + 10` |
| `Mod+XF86AudioLowerVolume` | `ddcutil setvcp 10 - 10` |

The `brightnessctl` binds change the internal panel, which produces the kernel
event above. The `ddcutil` binds change the external monitor over DDC/CI and
produce no kernel event. `ddcutil detect` identifies `HDMI-A-1` as DDC/CI
capable, and `ddcutil getvcp 10` reports 20/100 after about 0.16 s. That is fast
for a one-shot query but far too expensive for a poll loop, and observing the
owner's bind without owning the key would require either polling `ddcutil` or
re-binding the key in obar. Both are out of scope for v1.

Consequence: an obar OSD can observe every internal-panel brightness change
from any source, including the owner's current binds, but it cannot observe an
external DDC/CI change. v1 declares external monitors out of scope. Noctalia's
brightness OSD also only follows the internal backlight, so the owner's
`Mod+XF86Audio*` binds are silent in both implementations today.

## 5. Live volume environment

Obar already has the volume source in `internal/audio`:

- `pactl subscribe` is the event stream, filtered to sink and server changes;
- one `wpctl get-volume @DEFAULT_AUDIO_SINK@` query returns the level and mute
  state;
- `Client.Updates()` fires when the cached level or mute state changed, or when
  a reading becomes available again after a failure;
- `Client.Snapshot()` returns `(percent, muted, ok)`;
- there is no timer while the subscription is connected.

The OSD therefore needs no new audio dependency, no new subprocess and no new
polling loop. It only needs to subscribe to `Updates()`, read `Snapshot()` and
compare against the last value it displayed.

Trigger rules derived from that API:

- suppress the first snapshot after startup, so launching obar does not flash an
  OSD;
- suppress every snapshot with `ok == false`;
- show only when `percent` or `muted` differs from the last shown value;
- coalesce a burst of subscription events over 30-50 ms and query once, so one
  volume step that produces several `pactl` lines is one redraw;
- if PipeWire or `pactl` is unavailable, show nothing; the bar keeps its
  existing `vol --` placeholder.

Mute is a state, not a separate card. The proposed visual is the same fill at
0.4 alpha at the current level, mirroring the paused-media label's 0.4 opacity
idiom. That says "muted" without a text glyph or a second bar.

## 6. Multi-output behaviour

Both references default to every output:

- Tide creates one island window per screen and every monitor shows the OSD.
- Noctalia defaults to `monitors = []` (all outputs) and
  `follow_focused_output = false`.

Obar has one bar per output and already knows the output geometry. The proposed
policy is focused-output first:

- on show, resolve the focused output from the existing niri state
  (`Workspace.IsFocused` plus `Workspace.Output`) or from a one-shot
  `niri msg -j focused-output` query;
- draw on that output only;
- if the focused output cannot be resolved (no focused workspace, overview, a
  startup race), fall back to every output so the feedback is never lost;
- cache the last resolved output; do not poll and do not add a timer;
- create a surface lazily per output and drop it if that output disappears.

The one-shot query is read-only and happens only when an OSD is about to show,
so it adds no idle work. The existing niri event state is cheaper still and is
the preferred source; the CLI query is the fallback when the state has no
focused workspace.

Shipped (2026-11-29): the OSD uses niri's focused output, then the last output
the pointer entered, then the sole output, and draws nothing when several
outputs have no answer. The all-outputs fallback and the one-shot
`niri msg` query below are not implemented.

## 7. What this means for obar

- The sample is a capsule with one track, not a card with text. Obar's visual
  spec should follow the capsule and drop the icon, percentage and ring that
  both references draw.
- Brightness can be fully event-driven with one `poll(2)` goroutine on
  `actual_brightness`; no root, no timer, no external tool.
- Volume is already event-driven through `internal/audio`; the OSD only listens.
- Both OSDs are transient overlays: overlay layer, exclusive zone 0, keyboard
  none, empty input region, no focus stealing, no layout effect.
- The duplicate-Noctalia problem is real and needs an owner action, not code in
  obar.
- External DDC/CI brightness is out of scope for v1 because it has no kernel
  event and a query costs about 0.16 s.
- The rounded capsule needs a small rounded-rectangle rasteriser in
  `internal/render`; the current canvas has `Fill` and `FillRect` only and no
  transform, so a scale animation would require re-rasterising rather than a
  cheap transform.

## 8. Sources

- `docs/reference/osd-sample.png` - owner's visual reference; measured with
  ImageMagick on 2026-11-09.
- `Tide-island/qml/island/OsdLayer.qml` - Tide OSD content, ring, opacity and
  padding.
- `Tide-island/DynamicIslandWindow.qml` - Tide `split` size, auto-hide interval,
  morph duration and OSD entry point.
- `Tide-island/backend/SysBackend.cpp` - Tide backlight watcher, `pactl`
  subscription and audio debounce.
- `noctalia/src/shell/osd/osd_overlay.cpp` - Noctalia overlay layer, input
  region, blur, reveal animation and monitor selection.
- `noctalia/src/shell/osd/audio_osd.cpp` - Noctalia volume content and percent.
- `noctalia/src/config/config_types.h` - Noctalia OSD defaults.
- `~/.local/state/noctalia/settings.toml` - live Noctalia OSD offsets.
- `/sys/class/backlight/amdgpu_bl1/` - live backlight device and values.
- `~/.config/niri/config.kdl` - live brightness keybinds.
- `internal/audio/audio.go` - existing volume events and snapshot.
- `internal/render/draw.go` - existing `Fill` and `FillRect`, no rounded rect.
- `internal/niri/niri.go` - existing workspace focus and output state.
- `docs/research/tide-island.md` - earlier Tide survey, including one window per
  screen.
- `docs/decisions/0007-osd.md` - the resulting design.
