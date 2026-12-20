# OSD research: brightness and volume

Verified on 2026-11-09 from the owner's sample image, two reference OSD
implementations, the live settings, and the live sysfs and PipeWire state on
the owner's machine. No OSD was implemented, no volume or brightness value was
changed, and no settings file was written.

Scope is brightness and volume only. Caps Lock and Num Lock OSDs are explicitly
out of scope for obar and are not part of this research except where another
shell's existing lock-key OSD affects the duplicate-OSD warning.

## 1. The owner's sample

Owner's sample image, measured with ImageMagick on 2026-11-09:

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

## 2. Reference OSD observations

Two reference implementations were inspected for visual and event details. One
draws the OSD as a `split` state of an island capsule rather than a separate
window; the other runs a dedicated overlay window. Icon, percentage text and
ring are not transferable because the owner's sample deliberately has none.

### Capsule OSD

| Thing | Value |
|---|---|
| Capsule in OSD mode | 248x38 logical px |
| Content | icon, bold percentage, 30x30 ring |
| Ring | 30x30, 3.5 px stroke, 16% white track |
| Content padding | 18 px left, 16 px right |
| Auto-hide | 1250 ms |
| Show opacity | 280 ms `InOutQuad` |
| Hide opacity | 200 ms `InOutQuad` |
| Width/height/radius morph | 280 ms `OutQuint` |
| Brightness source | `QFileSystemWatcher` on `/sys/class/backlight/*/brightness` |
| Volume source | `pactl subscribe` |

One OSD window per screen shows the capsule on every monitor.

Two details matter for obar:

- The reference reads `brightness`, not `actual_brightness`, and watches it with
  `QFileSystemWatcher`. The owner's verified mechanism is stronger: block in
  `poll(2)` on `actual_brightness`, as recorded in section 3.
- The reference coalesces audio events before querying. It uses an 80 ms
  debounce; an earlier 16 ms note was not reproduced, so the exact value is
  unconfirmed. Obar's proposed 30-50 ms coalescing window is independent of it.

Transferable: the transient capsule, the 1250 ms auto-hide, the short opacity
fade and the width morph. Not transferable: the icon, the percentage text and
the ring, because the owner's sample deliberately has none of them.

### Dedicated overlay OSD

| Thing | Value |
|---|---|
| Layer | `LayerShellLayer::Overlay` |
| Exclusive zone | 0 (`-1` only for the centred case) |
| Keyboard | `LayerShellKeyboard::None` |
| Input region | empty |
| Blur | requested via `setBlurRegion` on the rounded card |
| Surface / card | 252x62 surface, 252x46 card |
| Radius | 12 px, derived from a shared style token |
| Progress | 6 px high, rounded |
| Content | icon, percentage, progress bar |
| Hide delay | 1400 ms default |
| Show | 200 ms `EaseOutCubic`, clip-grow from the anchored edge |
| Hide | 200 ms `EaseInQuad` |
| Position | `top_center` default |
| Offsets | live 18 px horizontal, 7 px vertical |
| Monitors | empty list means all outputs |
| Follow focused output | false by default |

The live settings file sets only `offset_x = 18` and `offset_y = 7`. Everything
else comes from the defaults: `enabled = true`, `kinds.volume = true`,
`kinds.volume_output = true`, `kinds.brightness = true`, `hide_delay_ms = 1400`,
`position = top_center`, `monitors = []` and `follow_focused_output = false`.
That implementation therefore already shows volume and brightness OSDs on every
output today.

Its `kinds.lock_keys` default is also true, so it also shows Caps Lock and
Num Lock OSDs. Those are out of scope for obar. This matters for the duplicate
warning: disabling the entire OSD also removes its lock-key OSD, while
disabling only the two duplicate kinds leaves it in place.

### Duplicate warning

Obar's OSD and another shell's OSD would both appear for the same volume or
brightness change. They do not overlap exactly (the other OSD at top centre,
obar at the bar edge), but the user would see two different indicators for one
action. The other shell must be told to stop showing those two kinds, or the
owner must accept the duplication. Obar does not detect, suppress or
reconfigure another shell's OSD.

The exact owner action is recorded in `docs/decisions/0007-osd.md`. It is a CLI
command for the other shell, not an obar change, and it was deliberately not
run while this document was written.

## 3. Live brightness environment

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
external DDC/CI change. v1 declares external monitors out of scope. A reference
brightness OSD also only follows the internal backlight, so the owner's
`Mod+XF86Audio*` binds are silent in both implementations today.

## 4. Live volume environment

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

## 5. Multi-output behaviour

Both references default to every output:

- One creates one island window per screen and every monitor shows the OSD.
- The dedicated overlay defaults to an empty monitor list (all outputs) and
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

## 6. What this means for obar

- The sample is a capsule with one track, not a card with text. Obar's visual
  spec should follow the capsule and drop the icon, percentage and ring that
  both references draw.
- Brightness can be fully event-driven with one `poll(2)` goroutine on
  `actual_brightness`; no root, no timer, no external tool.
- Volume is already event-driven through `internal/audio`; the OSD only listens.
- Both OSDs are transient overlays: overlay layer, exclusive zone 0, keyboard
  none, empty input region, no focus stealing, no layout effect.
- The duplicate-OSD problem with another shell's OSD is real and needs an owner
  action, not code in obar.
- External DDC/CI brightness is out of scope for v1 because it has no kernel
  event and a query costs about 0.16 s.
- The rounded capsule needs a small rounded-rectangle rasteriser in
  `internal/render`; the current canvas has `Fill` and `FillRect` only and no
  transform, so a scale animation would require re-rasterising rather than a
  cheap transform.

## 7. Sources

- Owner's visual reference image; measured with ImageMagick on 2026-11-09.
- Reference capsule OSD implementation - content, ring, opacity, padding, split
  size, auto-hide interval, morph duration, backlight watcher, `pactl`
  subscription and audio debounce.
- Reference dedicated overlay implementation - overlay layer, input region,
  blur, reveal animation, volume content, defaults and monitor selection.
- Live reference OSD offsets from the shell's settings file.
- `/sys/class/backlight/amdgpu_bl1/` - live backlight device and values.
- `~/.config/niri/config.kdl` - live brightness keybinds.
- `internal/audio/audio.go` - existing volume events and snapshot.
- `internal/render/draw.go` - existing `Fill` and `FillRect`, no rounded rect.
- `internal/niri/niri.go` - existing workspace focus and output state.
- `docs/decisions/0007-osd.md` - the resulting design.
