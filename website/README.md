# OBAR website

A zero-framework static documentation site for OBAR. Plain semantic HTML5, one
shared stylesheet, one small vanilla JavaScript file, and no runtime
dependencies, remote requests or build step. The site ships no bundled fonts:
it uses the installed system sans and mono stacks, with Inter first when
available.

## Preview locally

From the repository root:

```bash
python3 -m http.server -d website 8080
```

Open <http://localhost:8080/>. The site also works from `file://` for quick
layout checks, though a local server is closer to deployment.

## Pages

Eleven canonical pages in flat five-group sidebar order. The ten documentation
pages form the pager in the same order:

| File | Group | Page |
|---|---|---|
| `index.html` | Start | Overview, Alpha launch film, What stays running?, Alpha testing and Support obar |
| `installation.html` | Start | Requirements, Go and Nix builds, release packages, launching obar, first interactions and runtime tools |
| `configuration.html` | Customize | `config.toml`, layout editor, mouse shortcuts, settings reference, overlay placement, transparency summary, reload and default file |
| `modules.html` | Customize | Annotated bar anatomy, compact module index, all 15 modules grouped by purpose and the wallpaper picker |
| `commands.html` | Customize | `obar` flags, IPC, exact menu card catalogue, notifications, wallpaper, OSD and compositor bindings |
| `blur.html` | Features | Opaque and dim modes, translucent diagram, per-shape blur regions, exact namespaces, verified Niri rules, locally untested Hyprland examples and checklist |
| `notifications-osd.html` | Features | Notification daemon, toast behavior, Notification Center, native state changes, five-state OSD comparison, external brightness and placement |
| `battery-power.html` | Features | Event-driven monitoring, annotated Battery card, backend comparison, power profiles, charge threshold, UPower fallback, udev, boot persistence and verification |
| `troubleshooting.html` | Help | Symptom-first diagnostics, fonts, workspaces, notification ownership, blur halos, charge limits, GitHub, AI usage, tray, outputs and reset |
| `extending.html` | Develop | Compiled-in module walkthrough: renderer, schema, bar wiring, input and cards, event contract, tests and checklist |
| `contributing.html` | Develop | Ways to contribute, documentation, lifecycle diagram, package map, invariants, verification, benchmark evidence, testing, licensing and workflow |

There are no compatibility redirect pages. Historical fragments resolve on the
canonical pages, including cross-reference anchors in `configuration.html`,
`modules.html` and `contributing.html` that point to the dedicated Blur,
Battery and Extending pages.

`docs.md` is generated from all eleven canonical pages in navigation order. It
is linked quietly from the ten documentation pages only. Regenerate or verify
it with:

```bash
python3 website/tools/export_docs.py
python3 website/tools/export_docs.py --check
```

## Design tokens

- **Default dark theme**: obsidian page `#000000`, raised surfaces `#101010`
  and `#141414`, ink `#ededed`, secondary `#a3a3a3`, hairline `#262626`, sage
  `#7da680`, sage ink `#a9c9ac`, focus `#a5c7a7`, code `#0a0a0a` and `#101010`.
- **Light theme**: `html[data-theme="light"]` overrides page `#ffffff`,
  surface `#f7f8f7`, panel `#ffffff`, ink `#141414`, secondary `#555b56`,
  hairline `#dce1dc`, sage `#2e6b40`, sage ink `#245534` and focus `#365d40`.
- **Typography**: system sans stack with Inter first and system mono stack with
  JetBrains Mono first. No `@font-face`, WOFF2 or remote font request. Dark
  syntax comments use `#999999`; light comments use `#626862`.
- **Active sidebar navigation**: flat five-group sidebar with a 2 px sage left
  border, sage wash and sage ink on the current page.
- **Shell widths**: 208 px sidebar, flexible 760 px reading measure in an
  840 px content box, 176 px TOC above 1180 px, and a 1320 px maximum shell.
  Overview has no TOC and a 800 px inner maximum.
- **Spacing**: 48 px content top padding on desktop and 28 px on mobile, 64 px
  between major Overview sections, 48 px above documentation H2s, 32 px above
  H3s and 14 px paragraph separation.

## Navigation and interactions

- Header action order is `obar`, Sponsor, GitHub, X, Theme, Menu. Sponsor,
  GitHub, X and the support dialog are injected by `assets/site.js` before the
  theme toggle. Below 380 px Sponsor becomes heart-only with an accessible
  `Support obar` label.
- The sidebar is sticky on desktop and becomes a right-side inert drawer at
  940 px and below, with explicit Tab wrapping, Escape, scrim close and focus
  restoration to the hamburger.
- The right TOC is sticky above 1180 px, never shows a scrollbar, jumps
  instantly, locks scroll-spy on click and marks the current link with
  `aria-current="location"`. Scroll offsets use the live header height plus
  18 px. Modules keeps one compact inline module index instead of duplicating
  individual modules in the TOC.
- The footer keeps only `Built by Amit` (`https://heyamit.dev`) and
  `MIT License`.
- `html` defaults to dark when storage is unavailable, empty or invalid. Both
  saved explicit choices survive navigation and reload.

## Sponsorship dialog

The header Sponsor button and the Overview `Other ways to help` button open the
same intentional dialog. It is injected by `assets/site.js` and is never shown
automatically: there is no prompt, scroll offer, offer timer, dismissal key or
`sponsor-prompt` element. Non-financial ways to contribute come first; financial
support is the closing optional section and links Ko-fi first with the other
three platforms underneath. The four destinations mirror `.github/FUNDING.yml`
exactly: GitHub Sponsors, Ko-fi, Buy Me a Coffee and PayPal. Opening moves focus
to the dialog heading, keeps Tab and Shift+Tab inside, closes on Escape or the
backdrop and restores focus to the exact invoking element.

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
`assets/screenshots/manifest.json` and `assets/poster-og.jpg` (a 1200x630
center-cropped JPEG derived from `assets/poster.webp` for social previews).
Pass an output directory to render elsewhere:

```bash
nix develop --command ./scripts/render-website.sh /tmp/obar-captures
```

Run it twice into separate directories and compare hashes before publishing;
the manifest pins the source revision, wallpaper version, logical and physical
dimensions, crop origin, fixture, annotation anchors and SHA-256 for each file.
Every PNG is displayed at 1:1 CSS pixels using explicit logical `width` and
`height` attributes inside a keyboard-focusable `.figure-scroll` region. Wide
captures are never scaled down; only their local region scrolls when needed.
Responsive narrow crops replace the wide anatomy and battery captures below 712
px. Pond-style descriptions stack under the capture at the same threshold.

All 13 captures are placed exactly once: modules (`bar`, three bar details,
media, Wi-Fi, volume, battery context and narrow battery variant), configuration
(layout editor), notifications (`notification-strip`, `osd-states`) and battery
power (`menu-battery`). See `assets/screenshots/README.md`.

## Illustration conventions

Three visual languages stay distinct:

- **Native captures** show the actual Go-rendered product at pixel scale. Never
  draw arrows over screenshots, recreate native UI in HTML or add shadows,
  device frames or ornamental grounds.
- **Pond-style annotations** stay outside the screenshot in `<figure>`, `<img>`,
  `<figcaption>` and `<dl>` markup. Leaders are 1 px dashed rules with 3 px
  dashes and gaps. Coordinates come from the manifest. Maximum three callouts
  per menu; the five-state OSD uses one aligned label per row. The volume
  figure uses a combined first-row label with two short definitions so the pair
  never crowds. At a figure width of 711 px or narrower, descriptions stack
  above/below the capture.
- **Hand-drawn technical diagrams** live only in the three inline SVGs: overlay
  placement in `configuration.html`, translucency in `blur.html`, and the
  lifecycle in `contributing.html`. Each has wide and narrow viewBoxes,
  `currentColor` strokes, sage highlights, accessible `<title>`/`<desc>` and
  `aria-labelledby`, plus a visible textual equivalent.

## Alpha launch film

The Overview plays a 64-second, 1080p60 H.264 film with a WebP cover and
English WebVTT captions. The player uses the same dark background as the
native bar while loading. The [source package](../assets/video/README.md)
contains the edit list, native fixtures, audio stems and release checks.
The film follows a live Disk configuration edit, a five-second timer and
a six-menu panorama. Set `alpha_announcement` to `false` in the edit list
to export a wordmark-only ending with matching captions.
Render into a review directory first. Review the storyboard and native-size
crops from the encoded video before updating the asset pins.

## Editing conventions

- Update the alpha checklists in both the root README and `index.html`.
  Check a setup after hands-on desktop testing. Record headless results separately.
  Regenerate `docs.md` and run the checker to confirm the lists agree.

- Keep the walkthrough media assets aligned with `tools/pages.py`:
  `assets/obar.mp4`, `assets/obar.vtt` and `assets/poster.webp` match the
  checked-in hashes and sizes in `tools/pages.py` and `tools/check.py`. The
  video keeps native controls, `playsinline`, metadata preload, poster, English
  captions and no autoplay.
- Use `language-toml` for every TOML example and `language-ini` only for real
  INI. `check.py` parses and type-validates all TOML against the `obar` schema,
  including `modules.labels`.
- Keep prose, metadata, titles and captions free of em-dashes. Use headings and
  paragraphs for explanations; reserve callouts for actionable warnings.
- Add data tables in `.table-wrap` so they scroll horizontally instead of
  widening the page.
- Update `website/tools/pages.py` when canonical order, required fragments or
  screenshots change; keep `export_docs.py --check` and `check.py` green.
- Never add an unsolicited prompt, auto-playing media, a tracking script or an
  external font request.

## Validation

Run from the repository root:

```bash
python3 website/tools/export_docs.py --check
python3 website/tools/check.py
node --check website/assets/site.js
git diff --check
```

`check.py` validates all eleven canonical pages, required fragments, sidebar
groups and pager order, links and fragments, exact TOML schemas, screenshot
manifest hashes and 2x dimensions, page-specific screenshot placement, 1:1
intrinsic image attributes, per-figure annotation coordinates, restored
walkthrough hashes, support dialog copy and absence of the old prompt, icon
sprite references, remote-request bans, CSS/JS syntax and stale Markdown. It
does not perform live browser checks. When claiming HTTP verification, run an
explicit fetch loop against every served file:

```bash
python3 -m http.server 8123 -d website --bind 127.0.0.1 >/tmp/obar-http.log 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
curl --retry 5 --retry-connrefused --retry-delay 1 -fsS -o /dev/null http://127.0.0.1:8123/
for f in website/*.html website/docs.md website/assets/* website/assets/screenshots/*.png website/assets/screenshots/manifest.json; do
  [ -f "$f" ] || continue
  curl -fsS -o /dev/null "http://127.0.0.1:8123/${f#website/}"
done
```

## Deploy

GitHub Pages is published by `.github/workflows/pages.yml`. In repository
settings, open **Pages > Build and deployment** and select **GitHub Actions** as
the source. The workflow validates the site and publishes `website/` on pushes
to `main`. There is no compile step. Keep `assets/` and the HTML files together;
all links are relative except the absolute social preview URL.

## Licensing

OBAR is MIT licensed. Adapted third-party material keeps its own verbatim
notice under the repository `LICENSES/` directory and `NOTICE`. The site's
hand-drawn SVG diagrams and layout are original. The website ships no bundled
fonts. The film uses local wallpaper artwork. The source package includes
original mountain art and omits the external wallpaper files.
