---
name: website-and-docs
description: Guide for the zero-framework OBAR documentation site under website/: eleven canonical pages in a flat five-group sidebar, obsidian dark default and crisp light mode, system font stack, restored walkthrough video, 15 native screenshots placed per page, three hand-drawn diagrams, Pond annotations, intentional support dialog, documentation validation and keeping prose aligned with the Go code.
---

# Website & Documentation

The site lives entirely under `website/`. It is plain semantic HTML5, one shared
stylesheet, one shared vanilla script, and **no bundled fonts**. It uses the
installed system sans stack (Inter first when available) and system mono stack.
There is no npm, bundler, framework, remote CDN request, remote font request or
build step. Deploy by copying the directory.

## File Map

| Path | Responsibility |
|---|---|
| `website/index.html` | Overview: exact hero, restored 4:3 walkthrough video, What stays running?, Planned and Support obar. No TOC, pager, Markdown link, diagram or PNG showcase |
| `website/installation.html` | Requirements, Go and Nix builds, release packages, launching one shell, first interactions, runtime tools |
| `website/configuration.html` | `config.toml`, annotated layout editor, mouse shortcuts, settings reference, placement diagram, transparency summary and cross-refs, reload, default file, companion pill config and labelled earlier pill disclosure |
| `website/modules.html` | Annotated bar anatomy, compact module index, all 15 modules in grouped sections plus the built-in wallpaper picker, battery cross-refs |
| `website/commands.html` | `obar` and `opill` flags, IPC, shell switching, exact 16-card menu catalogue, bar controls, notifications, wallpaper, OSD, companion pill media/seek, developer benchmarks, compositor bindings |
| `website/blur.html` | Opaque and dim modes, translucency diagram, per-shape blur regions, exact namespaces, verified Niri rules, untested Hyprland examples, warning and checklist |
| `website/notifications-osd.html` | Notification daemon, toast behavior, Notification Center, DND, native replacement toasts, five-state OSD comparison, external brightness, placement and command examples |
| `website/battery-power.html` | Event-driven monitoring, annotated Battery card, backend comparison table, power profiles, charge threshold, sysfs and UPower fallback, udev and boot persistence disclosures, degradation and verification |
| `website/troubleshooting.html` | Symptom-first diagnostics, fonts, workspaces, notification ownership, blur halos, charge limits, GitHub, AI usage, tray, outputs and `opill` limits, reset, issue report |
| `website/extending.html` | Compiled-in module walkthrough: why no plugin API, anatomy, renderer, schema, bar wiring, input and card catalogue, event contract, tests and checklist |
| `website/contributing.html` | Ways to contribute, documentation, lifecycle diagram, package map, historical extending cross-refs, invariants, build, verification, benchmark ledger, testing, licensing and PR workflow |
| `website/docs.md` | Generated Markdown export from all eleven canonical pages in order |
| `website/assets/style.css` | Obsidian dark default tokens, light overrides, typography, shell, Pond annotations, diagrams, support dialog and responsive rules |
| `website/assets/site.js` | Theme, mobile drawer with Tab trap, copy, syntax highlighting (including TOML/Nix), instant TOC with `aria-current="location"`, support dialog with focus trap and restoration |
| `website/assets/icons.svg` | Pruned monochrome icon sprite for page and runtime-injected icons only |
| `website/assets/obar.mp4`, `obar.vtt`, `poster.webp` | Original walkthrough video, English captions and 1200x900 poster restored verbatim from `14803d7~1`; exact SHA-256 hashes live in `tools/pages.py` |
| `website/assets/screenshots/` | 15 deterministic native PNGs, sorted `manifest.json`, placement README |
| `website/assets/obar-og.png` | 1200x630 social preview |
| `website/tools/pages.py` | Canonical 11-page list, derived 10-page `DOC_PAGES`, `REQUIRED_FRAGMENTS`, `DEMO_ASSETS`, module IDs, funding URLs, screenshots |
| `website/tools/check.py` | Structural, fragment, schema, capture, annotation, accessibility, support dialog, command catalogue and export checks |
| `website/tools/export_docs.py` | Standard-library Markdown generator with `--check` freshness mode and explicit `<video>` handling |
| `website/README.md` | Preview, design tokens, screenshots, illustration, support dialog and validation notes |

## Typography & Tokens

- Default `:root` is obsidian dark: page `#000000`, surface `#101010`, panel
  `#141414`, ink `#ededed`, secondary `#a3a3a3`, muted `#909090`, hairlines
  `#262626`/`#1d1d1d`, sage `#7da680`, sage ink `#a9c9ac`, sage wash
  `rgba(125,166,128,.1)`, focus `#a5c7a7`, leader `#858585`, code `#0a0a0a` /
  `#101010`, warning `#cca86e`, danger `#d88484`, row hover
  `rgba(255,255,255,.04)`, scrim `rgba(0,0,0,.72)`.
- `html[data-theme="light"]` overrides: page `#ffffff`, surface `#f7f8f7`, panel
  `#ffffff`, ink `#141414`, secondary `#555b56`, muted `#626862`, hairline
  `#dce1dc`, hairline soft `#e9ece9`, sage `#2e6b40`, sage ink `#245534`, wash
  `rgba(46,107,64,.09)`, focus `#365d40`, leader `#69716b`, code `#f4f5f4` /
  `#ecefec`, warning `#805b22`, danger `#a33f3f`, row hover
  `rgba(20,20,20,.04)`, scrim `rgba(16,20,17,.38)`.
- Aliases: `--sage: var(--accent)`, `--link: var(--accent-ink)`,
  `--header-h: 64px`, `--measure: 760px`.
- Fonts: `Inter, -apple-system, BlinkMacSystemFont, system-ui, "Noto Sans",
  "Segoe UI", Roboto, Helvetica, Arial, sans-serif` and `"JetBrains Mono",
  ui-monospace, "SFMono-Regular", "Cascadia Mono", Menlo, Consolas,
  "Liberation Mono", monospace`. No `@font-face` or WOFF2.
- Overview H1 `clamp(32px,4.2vw,48px)` / 1.10 / `-.038em`; documentation H1
  `clamp(28px,3vw,36px)` / 1.18 / `-.030em`; H2 23px / 1.30 / `-.022em`; H3
  18px / 1.35 / `-.015em`; H4 16px; hero description 17px / 1.65; body 16px /
  1.70; sidebar 14px / 1.45; TOC 13.5px / 1.5; code 13.75px / 1.65; figure
  labels 14px / 500; captions 13.5px / 1.5. Reading measure 760px.
- Dark syntax comments `#999999`; light syntax comments `#626862`.
- Use whitespace as the primary separator. No decorative diagram grounds,
  enclosing card boxes, gradients, decorative shadows or pill actions. Keep
  subtle code backgrounds, table separators, focus outlines and functional
  dialog boundaries. Use tabular numerals for tables and measurements.
- Never use em-dashes (`—`) in visible prose, titles, metadata, captions or
  generated documentation.

## Page Architecture & Navigation

- Eleven canonical pages in exact sidebar and pager order, in five flat groups:
  Start (`Overview`, `Installation`), Customize (`Configuration`, `Modules`,
  `Commands`), Features (`Blur & transparency`, `Notifications & OSD`,
  `Battery & power`), Help (`Troubleshooting`), Develop (`Extending obar`,
  `Contributing`).
- `DOC_PAGES` is the ten documentation pages in order. The pager follows it
  exactly: Installation has next only; Contributing has previous only.
- Sidebar links are sticky on desktop with 36 px minimum click height, 2 px
  transparent left border on inactive links, and sage border/wash/ink plus
  weight 600 on `aria-current="page"`. Group labels are 12 px semibold sans,
  sentence case, secondary colour, 24 px above each group. No accordions.
- Overview has no TOC, no pager, no `docs.md` link, no diagram and no PNG
  showcase. Documentation pages have one quiet `View as Markdown` link and a
  sticky TOC above 1180 px. TOC marks the active link with
  `aria-current="location"`. Modules keeps a compact inline module index and
  must not duplicate individual `#module-*` links in its TOC.
- `website/tools/pages.py` is the single source for canonical order, required
  fragments, demo asset hashes, module IDs, screenshots and funding URLs.
- Preserve every fragment in `REQUIRED_FRAGMENTS`, including historical
  cross-reference anchors on `configuration.html`, `modules.html` and
  `contributing.html` that point to the dedicated Blur, Battery and Extending
  pages. Do not create compatibility redirect pages.
- Do not create `anatomy.html` or `opill.html`.

## Header, Footer & Support Dialog

Header actions are injected by `assets/site.js` and render in this exact order
on every canonical page:

1. `Sponsor`
2. GitHub icon (`https://github.com/vyrx-dev/obar`, `aria-label="GitHub"`)
3. X icon (`https://x.com/amitwt`, `aria-label="X"`)
4. Theme toggle (sun in dark mode, moon in light mode)
5. Hamburger menu (shown at 940 px and below)

The wordmark is lowercase `obar`, 22 px semibold, `-.04em`. The header is solid
page-coloured, 64 px tall, with one bottom hairline. Sponsor is a quiet text
button with a sage outline heart; below 380 px it becomes heart-only with
`aria-label="Support obar"`. Every icon control has at least a 36x36 px target
(preferably 40x40 px).

The footer keeps only `Built by Amit` (`https://heyamit.dev`) and
`MIT License`. Never repeat the developer credit or MIT line in the hero or
sidebar.

The header Sponsor button and Overview `Other ways to help` text button open
the same intentional modal. There is no automatic sponsorship prompt, offer
timer, scroll listener, dismissal key or `sponsor-prompt` CSS/DOM. The modal
heading is `There are many ways to support obar.` Non-financial ways to
contribute (Report a bug, Improve the wiki and docs) come first. Financial
support is a closing optional section: Ko-fi primary link and the other three
destinations underneath. The four URLs mirror `.github/FUNDING.yml` exactly:
GitHub Sponsors, Ko-fi, Buy Me a Coffee and PayPal. Preserve the accessible
dialog (`role="dialog"`, `aria-modal="true"`, heading focus with
`tabindex="-1"`, Tab/Shift+Tab trap, Escape, backdrop close, focus restoration
to the exact invoker or header support button/brand fallback).

## Responsive Shell

- Above 1180 px: 208 px sticky sidebar, flexible content, 176 px sticky TOC,
  1320 px maximum shell width. At 941 to 1180 px hide the TOC. At 940 px and
  below: single content column with a fixed right-side drawer, top at
  `var(--header-h)`, translating in from the right. Closed mobile navigation is
  `inert` and `aria-hidden`. Escape, scrim and close button restore focus to the
  hamburger. Use `matchMedia("(max-width: 940px)")`; clear inert and close the
  drawer when returning to desktop. Trap Tab inside an open drawer.
- Content padding: 48 px 40 px 80 px on desktop; 28 px top and 56 px bottom on
  mobile. At 480 px and below use 16 px gutters; at 360 px and below use 12 px
  gutters and 36 px icon controls.
- Screenshots live in keyboard-focusable `.figure-scroll` regions
  (`tabindex="0"`, `role="region"`, `aria-label`) with local horizontal
  overflow only. Explicit logical `width`/`height` match the manifest at 1:1 CSS
  pixels; never scale a capture down. Responsive duplicate variants are skipped
  in Markdown export via classes `hero-narrow`, `bar-details` and
  `diagram-narrow`. Never use page-level `overflow-x: hidden/clip` to conceal
  layout.
- Tables live in `.table-wrap`; code blocks scroll inside `.code pre`.

## Restored Walkthrough Media

- `website/assets/obar.mp4`, `obar.vtt` and `poster.webp` must remain
  byte-identical to `14803d7~1` with the hashes in `tools/pages.py`. Do not
  re-encode, replace the poster, add custom controls or enable autoplay.
- Overview uses the exact semantic `<figure id="demo" class="walkthrough">`
  markup with native `<video controls playsinline preload="metadata"
  width="1440" height="1080" aria-label="obar walkthrough"
  poster="assets/poster.webp" src="assets/obar.mp4">`, English captions track,
  fallback link, and the explanatory caption linking the retired web editor to
  `configuration.html#layout-editor`.
- Presentation is max 760x570, 4:3 aspect ratio, left aligned with the hero,
  background `#efeee9`, 4 px radius, no autoplay.
- `export_docs.py` emits the qualified walkthrough link once and skips the
  fallback anchor inside `<video>` so it is not duplicated.

## Screenshots, Annotations & Capture Pipeline

- All captures are generated by `scripts/render-website.sh` using build-tagged
  `//go:build websitecapture` code: `internal/websitecapture/{backdrop,composite}.go`,
  tagged offscreen helpers and package tests, and
  `cmd/obar/website_capture_test.go`. Never edit or replace PNGs by hand.
- Never query the live desktop, D-Bus, network, user configuration or account
  data. Use isolated XDG paths, UTC, fixed time `10:24`, pinned Nix fonts and the
  fictional session (`Night Drive` by `Violet Arc`, `Maple-5G`, `Aerie Earbuds`,
  generated cover art, fictional notifications).
- Every capture is a top-edge composition at 2x physical resolution exported
  losslessly at exactly twice logical size. Composite native premultiplied
  ARGB8888 surfaces onto one procedural 1440x900 alpine dusk wallpaper (Gaussian
  blur sigma 2.5 logical px plus 12% black overlay on wallpaper only). Never blur
  foreground glyphs, icons, strokes or menus.
- Set `theme.SurfaceOpacity` to `SurfaceOpacityDimmed` (`217/255`) and restore
  via cleanup. Use `border_radius = 14` consistently across the `obar` session
  (not for opill's native geometry). Pin `osd_position = "top"` and
  `notify_position = "top"` for relevant captures. Render `opill` standalone
  without a bar rail.
- Run twice into separate directories and require byte-identical PNGs. Commit
  only consumed PNGs, sorted `manifest.json` and README. Manifest fields include
  filename, logical/physical dimensions, scale, fixture, crop origin,
  normalized annotation anchors, pinned source revision, wallpaper version and
  SHA-256. No timestamps or machine paths.
- `obar-og.png` is 1200x630 and regenerated from the harness. All 15 PNGs are
  displayed at 1:1 logical size, lazy-loaded, and placed exactly once per page:
  - `modules.html`: `bar.png` wide anatomy with `bar-left.png`,
    `bar-center.png`, `bar-right.png` narrow crops; `menu-media.png`,
    `menu-wifi.png`, `menu-volume.png`; `hero-battery.png` wide context with
    `hero-battery-mobile.png` narrow crop.
  - `configuration.html`: `menu-layout.png` annotated; `pill-media.png` and
    `pill-expanded.png` inside the labelled disclosure explaining they show the
    earlier media controls from before PR #152.
  - `notifications-osd.html`: `notification-strip.png` below the toast
    behavior introduction; `osd-states.png` with five aligned labels.
  - `battery-power.html`: `menu-battery.png` with three annotations.
- **Pond-style annotations** stay outside native captures in `<figure>`,
  `<img>`, `<figcaption>` and `<dl>`. Leaders are 1 px dashed rules (3 px dash
  and gap). Coordinates come from the manifest:
  - `modules.html#anatomy`: X 4.49%, 50%, 90.03% for Workspaces, Media, System.
  - `configuration.html#layout-editor`: X 19.92%, 50%, 80.08% for Left, Center,
    Right.
  - `battery-power.html#popover`: Y 24.30%, 53.27%, 80.37% for Charge, Power
    mode, Charge limit.
  - `modules.html#module-volume`: Y 27.78% for the combined Output/Input row and
    51.74% for Applications. Keep the first-row definitions concise.
  - `notifications-osd.html#osd`: Y 20.29%, 37.14%, 54%, 70.86%, 87.71% for
    Volume 60%, Brightness 60%, Muted volume 60%, Volume 0%, Amplified volume
    200%. State clearly these are five comparison states and only one OSD
    appears at a time.
  At figure container width 711 px or narrower, stack descriptions below the
  capture and replace leaders with short dashed rules.

## Hand-Drawn Technical Diagrams

Exactly three inline SVGs, no runtime library or raster export. Shared style
uses `currentColor`, sage for active highlights, 1.7 px strokes, gentle wobble
capped around 0.5 px, open arrowheads, 14 px labels at weight 500, transparent
background, accessible `<title>`/`<desc>`, `role="img"` with unique
`aria-labelledby`, and a visible `.diagram-alternative` textual equivalent. Wide
variants switch to the narrow viewBox via container query.

1. `configuration.html#placement`: wide `0 0 720 214`, narrow `0 0 280 400`. A
   top bar places automatic overlays at the bottom; a bottom bar places them at
   the top. Follow with copyable TOML and pinned-overlay clearance prose.
2. `blur.html#dim-mode` (`#translucency-diagram`): wide `0 0 720 230`, narrow
   `0 0 280 440`. Three flat slightly offset layers, sage dashed blur region,
   text stays sharp. No PNG.
3. `contributing.html#architecture` (`#lifecycle-diagram`): wide
   `0 0 720 240`, narrow `0 0 300 470`. Visible module or open card creates
   shared backend demand and native repaint; unchanged snapshot skips repaint
   and closed cards hold zero timers/buffers. Explain shared audio demand for
   the volume OSD in adjacent prose. Keep a compact link to Extending obar.

## Reference Accuracy

- Every flag, key, path, default, socket name, notification limit, card name
  and control must match the real repository. Read `cmd/obar/`, `cmd/opill/`,
  `internal/settings/`, `internal/island/config.go`, `internal/theme/` and the
  relevant backend before documenting behavior.
- TOML schemas are checked by `check.py` with separate `[obar]` and `[opill]`
  allowlists using `tomllib`. Use `language-toml` only for TOML; keep
  `language-ini` for genuine Hyprland INI. Include `recording_indicator` in
  opill config reference. `opill` requires restart for config edits; `obar`
  hot-reloads valid external edits.
- Only top and bottom are valid bar edges. Automatic overlays follow the
  opposite edge on every move; pinned overlays clear the bar height and margin.
  No `transparent`, `opacity` or `blur` TOML keys and no public `--reload` or
  `--quit` flags.
- Module order: `workspaces`, `media`, `recording`, `tray`, `updates`, `cpu`,
  `memory`, `disk`, `ai`, `github`, `bluetooth`, `wifi`, `volume`, `battery`,
  `clock`. Text-capable IDs: `cpu`, `memory`, `disk`, `ai`, `github`, `wifi`,
  `volume`, `battery`, `bluetooth`, `updates`. Wallpaper is a built-in picker
  outside the fifteen-module count.
- Exact `obar --menu` cards: `ai`, `battery` (`power`), `bluetooth`, `calendar`
  (`clock`), `cpu`, `disk`, `github`, `layout`, `media`, `memory` (`ram`),
  `notifications` (`history`), `timer`, `updates` (`last-update`, `nix`),
  `volume` (`audio`), `wallpaper`, `wifi`. `workspaces`, `recording` and `tray`
  have no standalone cards.
- `opill --media seek` accepts signed whole seconds with explicit sign and no
  `s` suffix (`+10`, `-10`) or unsigned `0%` through `100%`. Include
  `-bench-morph` and `-bench-hz` only as developer benchmark flags.
- Shared command fallback happens only when the primary shell is unavailable
  before delivery; never describe replaying a command after failure. No
  `--osd volume` command exists. Brightness IPC accepts 0 through 100 and
  displays the supplied reading.
- Battery: writable sysfs gives `60% | 80% | 100%`; UPower uses
  `EnableChargeThreshold(bool)` with the hardware-reported limit and `100%`, or
  `limit`/`full` when unknown. The udev permission rule does not set a fixed
  boot charge limit. Explain `opill` uses one selected startup output and exits
  cleanly if it disappears; it does not follow focus or recover automatically.
- Notification model: four visible toasts, max twenty active entries, thirty
  retained history entries, five visible history rows; default expiry 3 s low
  and 5 s normal urgency, critical sticky by default, positive client timeouts
  handled separately; timer alarms bypass DND. GitHub mark-all-read PUT,
  per-thread mark-read PATCH, work/social clear locally.
- Benchmark ledger: `obar` final v0.1.0 RC 24.06 MiB warm idle; `opill` final
  RC 15.66 MiB; `opill` `231b8e9` 12.38 MiB with recording indicator enabled and
  12.03 MiB disabled; media phases 2-4 12.61-12.83 MiB with recording indicator
  disabled. `scripts/measure-idle.sh` launches `./obar`; label companion runs
  with their setting and never present 12.03 MiB as the current default.
- Keep hypothetical `weather` examples only in `extending.html`, explicitly
  labelled hypothetical. Never add them to the shipped module or command
  reference.

## Validation

Run from the repository root:

```bash
python3 website/tools/export_docs.py
python3 website/tools/export_docs.py --check
python3 website/tools/check.py
node --check website/assets/site.js
git diff --check
```

For capture or renderer changes also run:

```bash
nix develop --command ./scripts/render-website.sh
gofmt -l cmd internal
nix develop --command bash -lc 'go vet ./... && go vet -tags websitecapture ./... && go build ./... && go build -tags websitecapture ./... && go test -race -count=1 ./... && golangci-lint run ./... && golangci-lint run --build-tags websitecapture ./...'
```

When claiming HTTP verification, run an explicit `curl` loop for every served
HTML, `docs.md`, CSS, JS, SVG, PNG, manifest and video asset. Do not claim HTTP
or browser verification from the checker alone.

## Adding Content

- Update `website/tools/pages.py` when canonical order, required fragments,
  demo asset hashes or screenshots change; keep `export_docs.py --check` and
  `check.py` green.
- Use `.table-wrap` for any data table. Use `.code` with `.copy` and
  `data-copy-label` for copyable snippets.
- External links need `class="i ext-i"` with explicit `width="12" height="12"`.
- Add consumed screenshots through `cmd/obar/website_capture_test.go` and
  `scripts/render-website.sh`, update `SCREENSHOTS` in `pages.py`, place each
  capture exactly once on the page that explains it, then regenerate `docs.md`.
- Keep the support dialog intent-driven only. Never reintroduce an automatic
  prompt, offer timer or dismissal storage key.
