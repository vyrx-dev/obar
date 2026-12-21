# Website screenshots

These PNGs are deterministic native captures rendered by the
`//go:build websitecapture` harness. Do not edit or replace them by hand.
Regenerate them from a clean checkout with the pinned Nix development shell:

```bash
nix develop --command ./scripts/render-website.sh
```

The script writes every PNG, `manifest.json` and `../obar-og.png` using isolated
XDG paths, UTC, a fixed `10:24` session, dim native surfaces and the same
procedural alpine dusk wallpaper. It uses real production renderers for the bar,
menus, OSD, notification strip and pill, then composites at 2x physical
resolution. `manifest.json` records each file's logical and physical dimensions,
capture scale, fixture, fixed crop origin, annotation anchors, pinned source
revision, wallpaper version and SHA-256. The manifest is sorted by filename and
contains no timestamps or machine paths.

To verify reproducibility before publishing, render twice into separate
directories and compare every file:

```bash
nix develop --command ./scripts/render-website.sh /tmp/obar-caps-a
nix develop --command ./scripts/render-website.sh /tmp/obar-caps-b
diff -r /tmp/obar-caps-a /tmp/obar-caps-b
```

Files:

- `bar.png`, `bar-left.png`, `bar-center.png`, `bar-right.png`: full 712 px bar
  anatomy and detail crops for narrow layouts.
- `hero-battery.png`, `hero-battery-mobile.png`: overview hero with the Battery
  menu open at 78%, Balanced and an 80% charge limit, plus the narrow crop.
- `menu-battery.png`, `menu-layout.png`, `menu-media.png`, `menu-volume.png`,
  `menu-wifi.png`: native 1:1 menu captures with `border_radius = 14` and dim
  surfaces.
- `notification-strip.png`: two settled fictional notifications pinned under
  the top bar.
- `osd-states.png`: five 240x54 native OSD states under the top bar. The first
  capsule sits at its real pinned position; the remaining four are an editorial
  comparison, not simultaneous overlays.
- `pill-media.png`, `pill-expanded.png`: `opill` compact playing media and
  enabled expanded media controls on the same wallpaper without a bar rail.

Display every capture at 1:1 CSS pixels with explicit logical `width` and
`height` attributes matching the manifest. Never scale a desktop menu down;
use a keyboard-focusable horizontal scroll region on narrow screens.
