# OBAR website

A zero-framework static documentation site for OBAR. Plain semantic HTML5, one
shared stylesheet, vanilla JavaScript, and no runtime dependencies or build
step. The only bundled font is a self-hosted Latin subset of Newsreader Regular
400 (about 22 KB) used for page headings; see `assets/fonts/OFL.txt`.

## Preview locally

From the repository root:

```bash
python3 -m http.server -d website 8080
```

Open <http://localhost:8080/>. The site also works from `file://` for quick
layout checks, though a local server is closer to deployment.

## Pages

Eight canonical pages in sidebar and pager order:

| File | Page |
|---|---|
| `index.html` | Overview hook, native Battery hero, layout and media highlights, support line |
| `installation.html` | Verified Go and Nix builds, release packages, compositor startup and first gestures |
| `configuration.html` | `config.toml`, settings, layout editor, placement and translucency diagrams, reload, `opill` |
| `modules.html` | Annotated bar anatomy, compact index, all 15 modules, battery and power details, wallpaper picker |
| `commands.html` | `obar` and `opill` flags, IPC, shell switching, recording controls and compositor bindings |
| `notifications-osd.html` | Notification daemon, center, DND, native toasts, five-state OSD and external brightness |
| `troubleshooting.html` | Symptom-first diagnostics and report checklist |
| `contributing.html` | Demand-driven lifecycle diagram, architecture map, extending, verification, benchmarks and licensing |

Three minimal compatibility routes stay outside navigation, pager and Markdown
export: `blur.html` forwards to `configuration.html#translucency`,
`battery-power.html` to `modules.html#module-battery`, and `extending.html` to
`contributing.html#extending`. Each maps old fragments explicitly and keeps a
canonical link plus an accessible fallback link.

`docs.md` is generated from the eight canonical pages in navigation order. It is
linked quietly from documentation pages only. Regenerate or verify it with:

```bash
python3 website/tools/export_docs.py
python3 website/tools/export_docs.py --check
```

## Native screenshots

All screenshots come from the tagged `websitecapture` Go harness. No live
desktop, D-Bus, user configuration or account data is queried. Every capture is
a deterministic top-edge desktop composition at 2x physical resolution, cropped
from one original procedural alpine dusk wallpaper (`internal/websitecapture`)
with a separable Gaussian blur (sigma 2.5 logical pixels) and a 12% black overlay
on the wallpaper only. Native surfaces use dim opacity (`217/255`), border
radius 14 for the `obar` session, and real production draw paths. The session is
fixed at `10:24` with `Night Drive` by `Violet Arc`, `Maple-5G`, `Aerie Earbuds`,
generated artwork and fictional notifications.

```bash
nix develop --command ./scripts/render-website.sh
```

The script isolates `XDG_CONFIG_HOME`, `XDG_CACHE_HOME`, `XDG_DATA_HOME` and
`XDG_RUNTIME_DIR`, uses UTC and writes `assets/screenshots/*.png`,
`assets/screenshots/manifest.json` and `assets/obar-og.png`. Pass an output
directory to render elsewhere:

```bash
nix develop --command ./scripts/render-website.sh /tmp/obar-captures
```

Run it twice into separate directories and compare hashes before publishing;
the manifest pins the source revision, wallpaper version, logical and physical
dimensions, crop origin, fixture, annotation anchors and SHA-256 for each file.
Every PNG is displayed at 1:1 CSS pixels using explicit logical `width` and
`height` attributes. Below a figure's 700 px container width, Pond-style
annotations stack the capture above its description list. Narrow menu captures
sit inside keyboard-focusable horizontal scroll regions rather than being
scaled down.

The manifest includes `bar.png`, `bar-left.png`, `bar-center.png`,
`bar-right.png`, `hero-battery.png`, `hero-battery-mobile.png`,
`menu-battery.png`, `menu-layout.png`, `menu-media.png`, `menu-volume.png`,
`menu-wifi.png`, `notification-strip.png`, `osd-states.png`, `pill-media.png`
and `pill-expanded.png`. See `assets/screenshots/README.md`.

## Illustration conventions

Three visual languages stay distinct:

- **Native captures** show the actual Go-rendered product at pixel scale. Never
  draw arrows over screenshots or recreate native UI in HTML.
- **Pond-style annotations** stay outside the screenshot in `<figure>`, `<img>`,
  `<figcaption>` and `<dl>` markup. Leaders are crisp 1 px dashed rules with 3 px
  dashes and gaps, 40 px minimum span, and no SVG elbow leaders. Around a 700 px
  figure container they stack under the capture.
- **Hand-drawn technical diagrams** live only in the three inline SVGs:
  overlay placement and translucency in `configuration.html`, and the lifecycle
  in `contributing.html`. They use `currentColor` strokes, sage for the active
  route, gentle organic curves capped around 0.5 px wobble, 14 px sans-serif
  labels at weight 500, accessible `<title>`/`<desc>`, and a visible textual
  equivalent. No runtime diagram library or new font is required.

## Editing conventions

- Tokens live at the top of `assets/style.css`: warm paper light default,
  obsidian dark alternative via `html[data-theme="dark"]`, page/ink/secondary/code/hairline/sage/focus
  values, 760 px reading measure, Newsreader reserved for H1s.
- Keep header action order exact: `Sponsor`, GitHub, X, theme toggle, hamburger.
  Sponsor, GitHub, X and the sponsor dialog are injected by `site.js`.
- The footer keeps only `Built by Amit` and `MIT License`.
- The sidebar ends after `Contributing`; the TOC scrolls without a scrollbar,
  jumps instantly and locks scroll-spy until real user scroll.
- Use `language-toml` for every TOML example and `language-ini` only for real
  INI. `check.py` parses and type-validates all TOML against separate `obar`
  and `opill` schemas.
- Keep prose free of em-dashes. Use `<details>` sparingly for advanced setup.
- Add data tables in `.table-wrap` so they scroll horizontally instead of
  widening the page.

## Validation

Run from the repository root:

```bash
python3 website/tools/export_docs.py --check
python3 website/tools/check.py
node --check website/assets/site.js
```

`check.py` validates the eight canonical pages, three compatibility routes,
sidebar and pager order, links and fragments, exact TOML schemas, screenshot
manifest hashes and 2x dimensions, 1:1 intrinsic image attributes, orphaned
screenshots, fonts and OFL file, icon sprite references, sponsorship URLs,
retired preview selectors, inline SVG accessibility, CSS/JS syntax and stale
Markdown. It does not perform HTTP checks. When claiming HTTP verification, run
an explicit fetch loop against every served file:

```bash
python3 -m http.server 8123 -d website --bind 127.0.0.1 >/tmp/obar-http.log 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
curl --retry 5 --retry-connrefused --retry-delay 1 -fsS -o /dev/null http://127.0.0.1:8123/
for f in website/*.html website/docs.md website/assets/* website/assets/fonts/* website/assets/screenshots/*.png; do
  [ -f "$f" ] || continue
  curl -fsS -o /dev/null "http://127.0.0.1:8123/${f#website/}"
done
```

## Sponsorship

The header Sponsor button, modal and bottom-right prompt are injected by
`site.js`. The four destinations mirror `.github/FUNDING.yml` exactly: GitHub
Sponsors, Ko-fi, Buy Me a Coffee and PayPal. The prompt appears once per tab
after ten seconds and 220 pixels of scrolling on documentation pages. It stays
off Overview and while inputs or menus are focused. `Maybe later` skips this
tab; closing with the close control persists the dismissal in local storage.

## Deploy

GitHub Pages is published by `.github/workflows/pages.yml`. In repository
settings, open **Pages > Build and deployment** and select **GitHub Actions** as
the source. The workflow validates the site and publishes `website/` on pushes
to `main`. There is no compile step. Keep `assets/` and the HTML files together;
all links are relative except the absolute social preview URL.

## Licensing

OBAR is MIT licensed. Adapted third-party material keeps its own verbatim
notice under the repository `LICENSES/` directory and `NOTICE`. The site's
hand-drawn SVG diagrams and layout are original. Newsreader Regular 400 is
licensed under the SIL Open Font License 1.1; see `assets/fonts/OFL.txt`.
