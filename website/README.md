# OBAR website

A zero-framework static documentation site for OBAR. Plain semantic HTML5, one
shared stylesheet, two small vanilla scripts, and no runtime dependencies. No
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
| `index.html` | Overview, video stage, interactive showcase, customization playground |
| `installation.html` | Installation and first-run guide |
| `configuration.html` | `layout.json`, layout editor, flags, IPC |
| `modules.html` | All modules and the interactive preview stage |
| `blur.html` | Translucency, blur regions, compositor rules |
| `notifications-osd.html` | Notification daemon, center, toasts, OSD |
| `battery-power.html` | UPower, power profiles, charge limits, udev |
| `extending.html` | Adding a compiled-in module |
| `troubleshooting.html` | Common issues and diagnostics |
| `contributing.html` | Architecture, invariants, tests, licensing |

Shared chrome lives in every page: the top bar, sidebar, page TOC, pager and
footer. Shared visual tokens live in `assets/style.css`.

## Add screenshots

Drop images under `assets/screenshots/` and reference them with a relative path:

```html
<img src="assets/screenshots/bar.png" alt="OBAR on a 1920px output">
```

Suggested captures:

- `bar.png` — full bar strip at 100% scale.
- `card-wifi.png` — the Wi-Fi hero card.
- `card-battery.png` — the 260 px battery card with both segmented strips.
- `osd.png` — the 200×54 volume OSD.
- `blur.png` — translucent mode with a wallpaper behind it.

Keep screenshots lossless (PNG) and reasonably sized. The site has no image
pipeline; what you commit is what ships.

## Add a demo video

The overview page has a black 16:9 stage with two commented drop-in slots in
`index.html`:

- `<!-- LOCAL_VIDEO -->` for a local `<video>` element.
- `<!-- YOUTUBE_EMBED -->` for a YouTube iframe.

The visible placeholder also accepts a local file by picker or drag-and-drop;
that preview uses `URL.createObjectURL` and never uploads the file. It is a
review convenience, not a substitute for the permanent slot.

For a local video, place the file under `assets/screenshots/` (or a new
`assets/video/` directory), add a poster image, and update the comment to a real
`<video class="demo-video" controls playsinline>` element.

## Update the interactive showcase

The simulation is intentionally separate from the documentation scripts:

- Markup: the showcase section in `index.html`.
- Behaviour: `assets/showcase.js`.
- Styling: the “Overview showcase” block at the end of `assets/style.css`.

The guided tour is the `chapters` array in `showcase.js`. Each chapter has a
title, one or two sentences, a target selector, and a `run()` action. The
tour auto-starts once the frame is visible, pauses on any pointer or keyboard
interaction inside the desktop or playground, and exposes a `Resume tour`
button. `prefers-reduced-motion` disables auto-start and transitions.

To add a bar module to the demo, add a button with `data-module="name"` and a
matching branch in the module click handler. Cards are static markup with
`data-card="name"`; the handler unhides one and positions it under or above
the bar.

The playground writes a preview configuration snippet. It is intentionally
labelled as a preview: OBAR stores `surfaceOpacity` as `opaque` or `dim`, not
as the continuous slider value.

## Verify links and structure

A small standard-library checker parses every page, verifies local `href` and
`src` targets, resolves fragments, checks duplicate IDs, validates the icon
sprite references, and reports missing required landmarks:

```bash
python3 website/tools/check.py
```

It exits non-zero on failure. Run it before publishing.

## Deploy

Copy the whole `website/` directory to any static host, or enable GitHub Pages
for the repository and point it at this directory. There is nothing to compile.
Keep `assets/` and the HTML files together; all links are relative.

## Licensing

The site follows the repository's conventions: OBAR is MIT licensed, and adapted
third-party material keeps its own verbatim notice. The small hand-drawn SVG
rules and the layout are original to this site. `Inter` and `JetBrains Mono` are
referenced by name with system fallbacks; no font files are bundled. See the
repository `LICENSE` and `NOTICE` for the project terms.
