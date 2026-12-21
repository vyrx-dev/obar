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

Files and current placement:

- `bar.png`, `bar-left.png`, `bar-center.png`, `bar-right.png`: full 712 px bar
  anatomy and the three 288 px stacked detail crops for narrow layouts on
  `modules.html`.
- `menu-media.png`, `menu-wifi.png`, `menu-volume.png`: native menu captures on
  `modules.html` beside their module explanations. Volume carries Output,
  Input and Applications annotations.
- `hero-battery.png`, `hero-battery-mobile.png`: Battery menu context at 78%,
  Balanced and an 80% charge limit on `modules.html`, with the 288 px narrow
  crop replacing the 712 px wide capture below 712 px.
- `menu-layout.png`: annotated three-column layout editor on
  `configuration.html`.
- `pill-media.png`, `pill-expanded.png`: earlier compact and expanded pill
  captures on `configuration.html`, inside the labelled disclosure. Both were
  generated from `98a9df3`, before PR #152 introduced the current compact
  media presentation and expanded seeking controls; they must not be presented
  as the latest pill design.
- `notification-strip.png`: two settled fictional notifications pinned under
  the top bar on `notifications-osd.html`.
- `osd-states.png`: five 240x54 native OSD states under the top bar on
  `notifications-osd.html`. The first capsule sits at its real pinned position;
  the remaining four are an editorial comparison of states, not simultaneous
  overlays. Only one OSD appears at a time.
- `menu-battery.png`: annotated Battery control reference on
  `battery-power.html`.

Display every capture at 1:1 CSS pixels with explicit logical `width` and
`height` attributes matching the manifest, wrapped in a keyboard-focusable
`.figure-scroll` region so only the capture scrolls locally on narrow screens.
Never scale a desktop menu down, and never add shadows, device frames or
ornamental backgrounds. All screenshots lazy-load; the Overview uses the
restored walkthrough video and poster instead of PNG captures.
