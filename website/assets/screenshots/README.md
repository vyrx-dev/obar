# Website screenshots

These PNGs are deterministic native captures rendered by the
`//go:build websitecapture` harness. Do not edit or replace them by hand.
Regenerate them from a clean checkout with the pinned Nix development shell:

```bash
nix develop --command ./scripts/render-website.sh
```

The script writes every PNG, `manifest.json` and `../poster-og.jpg` using isolated
XDG paths, UTC, a fixed `10:24` session, dim native surfaces and the same
procedural alpine dusk wallpaper. It uses real production renderers for the bar,
menus, OSD and notification strip, then composites at 2x physical resolution.
`manifest.json` records each file's logical and physical dimensions, capture
scale, fixture, fixed crop origin, annotation anchors, pinned source revision,
wallpaper version and SHA-256. The manifest is sorted by filename and contains
no timestamps or machine paths.

To verify reproducibility before publishing, render twice into separate
directories and compare every file:

```bash
nix develop --command ./scripts/render-website.sh /tmp/obar-caps-a
nix develop --command ./scripts/render-website.sh /tmp/obar-caps-b
diff -r /tmp/obar-caps-a /tmp/obar-caps-b
```

Files and current placement (20 captures total):

- `bar.png`, `bar-left.png`, `bar-center.png`, `bar-right.png`: full 712 px bar
  anatomy and the three 288 px stacked detail crops for narrow layouts on
  `modules.html`.
- Standalone menu cards (framed on the alpine dusk backdrop with no bar):
  - `modules.html`: `menu-media.png`, `menu-updates.png`, `menu-cpu.png`,
    `menu-memory.png`, `menu-disk.png`, `menu-ai.png`, `menu-github.png`,
    `menu-bluetooth.png`, `menu-wifi.png`, `menu-volume.png`,
    `menu-calendar.png`, `menu-timer.png`.
  - `configuration.html`: `menu-layout.png`.
  - `battery-power.html`: `menu-battery.png`.
- Standalone overlays (framed on the alpine dusk backdrop with no bar):
  - `notifications-osd.html`: `notification-strip.png`, `osd-states.png`.

Display every capture at 1:1 CSS pixels with explicit logical `width` and
`height` attributes matching the manifest, wrapped in a keyboard-focusable
`.figure-scroll` region so only the capture scrolls locally on narrow screens.
Never scale a desktop menu down, and never add shadows, device frames or
ornamental backgrounds. All screenshots lazy-load; the Overview uses the
walkthrough video and poster instead of PNG captures.
