# OBAR website

A zero-framework static documentation site for OBAR. Plain semantic HTML5, one
shared stylesheet, one small vanilla script, and no runtime dependencies. No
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
| `index.html` | Overview, what you get, bottom supporters |
| `installation.html` | Installation and first-run guide |
| `configuration.html` | `layout.json`, layout editor, flags, IPC |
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

**Watch demo** opens the 96-second walkthrough. The browser fetches
`assets/obar.mp4` on demand. Without JavaScript the link opens the MP4
directly. Keep the English captions in `assets/obar.vtt` and the duration
in `index.html` in sync when replacing it.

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
`FUNDING` array in `site.js` when the funding destinations change. On the overview, the prompt
waits for about ten seconds of active browsing and stores dismissal in
`localStorage` under `obar-sponsor-dismissed`.

The homepage ends with a two-column hairline supporters grid. Replace an
`Open slot` using the commented `SUPPORTER_SLOT TEMPLATE` in `index.html`; do not
add invented supporters. The supporters block appears only on the homepage.

## Interactive menu previews

The top of `modules.html` uses the `[data-stage]` workbench in
`assets/site.js`. It shows eleven example menus. At 940 px or below, a selector replaces
the list when JavaScript is available. Test the battery options and GitHub tabs.

In Configuration, try all three position controls. The clipboard must match the
visible JSON. The complete generated file is under the reset instructions.

## Verify links and structure

A small standard-library checker parses every page, verifies local `href` and
`src` targets, resolves fragments, checks duplicate IDs and nested anchors,
parses JSON examples, validates the icon sprite references and CSS/JS syntax,
and reports missing required landmarks:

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
rules and the layout are original to this site. `Inter` and `JetBrains Mono` are
referenced by name with system fallbacks; no font files are bundled. See the
repository `LICENSE` and `NOTICE` for the project terms.
