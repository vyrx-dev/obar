# OBAR website

A zero-framework static documentation site for OBAR. Plain semantic HTML5, one
shared stylesheet, vanilla JavaScript, and no runtime dependencies. No
npm, no bundler, no external requests, no build step.

## Preview locally

From the repository root:

```bash
python3 -m http.server -d website 8080
```

Open <http://localhost:8080/>. The site also works from `file://` for quick
checks, though a local server is closer to deployment.

## Pages

| File | Page |
|---|---|
| `index.html` | Overview, inline demo, resource use, roadmap and support |
| `installation.html` | Installation and first-run guide |
| `configuration.html` | `config.toml`, `opill` config, layout editor, gestures |
| `commands.html` | Flags and IPC commands |
| `modules.html` | All modules, with interactive popup menu previews |
| `blur.html` | Translucency, blur regions, compositor rules |
| `notifications-osd.html` | Notification daemon, center, toasts, OSD |
| `battery-power.html` | UPower, power profiles, charge-limit segments, udev |
| `extending.html` | Adding a compiled-in module |
| `troubleshooting.html` | Common issues and diagnostics |
| `contributing.html` | Architecture, invariants, tests, licensing |

Shared chrome lives in every page: the top bar, sidebar, page TOC, pager and
footer. Shared visual tokens live in `assets/style.css`.

## Homepage video

The player works without JavaScript. It requests metadata before playback
so the browser can read the duration and prepare the first frame. Export
`assets/obar.mp4` with the MP4 index at the start (`-movflags +faststart`)
and keep keyframes at most two seconds apart for seeking.
Keep the English captions in `assets/obar.vtt` and the poster
in `assets/poster.webp` in sync with the 4:3 website cut. Keep the square social cut local.
The homepage link preview uses the absolute Pages URL for the 1200 × 630
image at `assets/obar-og.png`.

## Add screenshots

Drop images under `assets/screenshots/` and reference them with a relative path:

```html
<img src="assets/screenshots/bar.png" alt="OBAR on a 1920px output">
```

Suggested captures:

- `bar.png`: full bar strip at 100% scale.
- `card-wifi.png`: the Wi-Fi hero card.
- `card-battery.png`: the battery card with the 60/80/100 charge-limit segments.
- `osd.png`: the 240×54 volume OSD.
- `blur.png`: translucent mode with a wallpaper behind it.

Keep screenshots lossless (PNG) and reasonably sized. The site has no image
pipeline; what you commit is what ships.

## Sponsorship

The header Sponsor button, modal, and bottom-right prompt are injected by
`assets/site.js`. The four destinations mirror `.github/FUNDING.yml`. Edit the
`FUNDING` array in `site.js` when the funding destinations change. The prompt
appears once per tab after ten seconds and 220 pixels of scrolling on a wiki
page. It stays hidden on Overview and while the layout editor is open.
“Maybe later” skips this tab. Closing with × saves the dismissal in local storage.

## Interactive menu previews

The top of `modules.html` uses the `[data-stage]` workbench in
`assets/site.js`. It shows eleven example menus. At 940 px or below, a selector replaces
the list when JavaScript is available. Test the battery options and GitHub tabs.

In Configuration, try all three position controls. The clipboard must match the visible TOML. Test the placement preview on desktop and mobile and confirm the copied table values move the bar and overlays.

## Verify links and structure

A small standard-library checker parses every page, verifies local `href` and
`src` targets, resolves fragments, checks duplicate IDs and nested anchors,
validates the icon sprite references and CSS/JS syntax, and reports missing
required landmarks:

```bash
python3 website/tools/check.py
```

It exits non-zero on failure. Run it before publishing.

## Deploy

GitHub Pages is published by `.github/workflows/pages.yml`. In the repository
settings, open **Pages > Build and deployment** and select **GitHub Actions** as
the source. The workflow validates `website/tools/check.py` and
`website/assets/site.js`, then publishes the `website/` directory on pushes to
`main`. There is no compile step. Keep `assets/` and the HTML files together;
all links are relative.

## Licensing

The site follows the repository's conventions: OBAR is MIT licensed, and adapted
third-party material keeps its own verbatim notice. The small hand-drawn SVG
rules and the layout are original to this site. The site uses system fonts; no font files are bundled. See the
repository `LICENSE` and `NOTICE` for the project terms.
