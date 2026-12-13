---
name: website-and-docs
description: Guide for the zero-framework OBAR documentation site under website/: page structure, typography and spacing, right-side mobile navigation with inert, sponsorship UI synced with .github/FUNDING.yml, link/structure validation, and keeping docs aligned with the Go code.
---

# Website & Documentation

The site lives entirely under `website/`. It is plain semantic HTML5, one shared
stylesheet, and one shared vanilla script. There is no npm, bundler, framework,
CDN font, or build step. Deploy by copying the directory.

## File Map

| Path | Responsibility |
|---|---|
| `website/index.html` | Overview: hero, video stage, what you get, bottom supporters |
| `website/demo.html` | Interactive hover previews of the eleven popup menus |
| `website/installation.html` | Build, runtime services, launching, first gestures |
| `website/configuration.html` | `layout.json`, layout editor, flags, IPC |
| `website/modules.html` | Module reference and the same popup menu previews |
| `website/blur.html` | Translucency, `ext_background_effect_v1`, compositor rules |
| `website/notifications-osd.html` | Daemon, Notification Center, native state toasts, OSD |
| `website/battery-power.html` | UPower, profiles, charge-limit segments, udev |
| `website/extending.html` | Adding a compiled-in module |
| `website/troubleshooting.html` | Symptom-first diagnostics |
| `website/contributing.html` | Architecture, invariants, tests, licensing |
| `website/assets/style.css` | Every visual token and layout rule |
| `website/assets/site.js` | Theme, drawer, copy, highlighting, instant TOC, menu previews, sponsorship |
| `website/assets/icons.svg` | Shared monochrome icon sprite |
| `website/tools/check.py` | Link, fragment, ID, icon, CSS and JS validation |
| `website/README.md` | Local preview and maintenance notes |

## Typography & Spacing

Use the comfortable documentation middle ground, not display scale:

- Body: `16px`, `line-height: 1.72`.
- Reading column: `--measure: 760px`; the content shell adds its own padding.
- Overview hero `h1`: `clamp(34px, 4.2vw, 46px)`.
- Wiki page `h1`: `clamp(28px, 3vw, 34px)`.
- Section `h2`: `22px`; `h3`: `17.5px`.
- Sidebar and TOC links: `14px`.
- Code: `13.75px` mono.

Keep generous whitespace, hairline rules, and sage accents. Do not add large
display headings, card fills around the pager, or a second accent colour.

## Brand & Navigation

- The header wordmark is plain typographic `Obar` (capital O, lowercase bar).
  No logo mark, no `WIKI` badge.
- There is no top navigation. The persistent sidebar is the page navigation.
- The desktop shell is sidebar + reading column + sticky “On this page” TOC.
- The TOC never shows a scrollbar (`scrollbar-width: none` and hidden WebKit
  scrollbar). Clicking a TOC link instantly highlights that link, locks the
  scroll-spy, and jumps with `behavior: "instant"`; the lock releases on real
  wheel, touch, or key scroll. Do not restore global `scroll-behavior: smooth`.
- The sidebar ends after `Contributing`; no side footer, GitHub link, or license
  text below it.
- At `<= 940px` the sidebar becomes a fixed right-side drawer:
  `top: var(--header-h); right: 0; transform: translateX(100%)`, opening to
  `translateX(0)`. The top bar keeps `Obar` on the left and the action cluster
  on the right.
- Closed mobile navigation must set `sidebar.inert = true`; opening or returning
  to desktop clears it. Closing via the close button, scrim, or Escape restores
  focus to the menu toggle. Use the `matchMedia("(max-width: 940px)")` listener,
  not a resize handler.
- Tap targets are at least 36px. Tables live in `.table-wrap` with
  `overflow-x: auto`. The shell uses `overflow-x: clip`.
- Hide the modules preview stage at `<= 720px`; do not ship heavy desktop-only
  widgets on phones.

## Header, Footer & Links

Header actions are injected by `assets/site.js` and must render in this exact
left-to-right order on every page:

1. `Sponsor`
2. GitHub icon (`https://github.com/vyrx-dev/obar`, `aria-label="GitHub"`)
3. X icon (`https://x.com/amitwt`, `aria-label="X"`)
4. Theme toggle
5. Hamburger menu (mobile, far right)

There is no top navigation, so the GitHub and X links appear only as header icon
buttons. The footer keeps only `Built by Amit` (`https://heyamit.dev`) and
`MIT License`; GitHub and X live in the header, so they must not be repeated in
the footer. Never repeat the developer credit or MIT line in the hero or sidebar.

Never nest an `<a>` inside another `<a>`. A card that needs inner links must be
an `<article class="card">` or `<div class="card">`, with the links inside.
`website/tools/check.py` fails on any nested anchor.

## Pager & Footer

The pager is a plain hairline-separated flex row: no boxes, no fills. Left is
`← PREVIOUS` above the page title; right is `NEXT →` above the title.

## Tone & Positioning

- OBAR is a Wayland bar built on `zwlr_layer_shell_v1`, not a Niri-only tool.
  Keep Niri, Hyprland, and Sway mentions scoped to compositor snippets or the
  workspace backend note. Never put `NIRI` in the hero, title, or positioning.
- Lead with honest lightweight facts: direct Go + FreeType rendering, no
  browser/GTK/QML runtime, roughly 25 MB of RAM, quiet idle. Avoid “single
  binary”, buzzwords, and filler.
- No em-dashes (`—`) in website prose or titles. Use periods, commas, colons, or
  direct phrasing.
- The overview order is: hero, demo video, what you get, supporters. The hero
  offers only `Install` (to `installation.html`) and `Demo` (to `demo.html`). No
  install block on the overview; installation commands live only on
  `installation.html`.
- The video stage is pure black 16:9 with only `Demo video coming soon` visible.
  Keep the iframe snippet in a quiet HTML comment; no visible meta caption.

## Demo & Menu Previews

`website/demo.html` reuses the `[data-stage]` workbench from `assets/site.js`.
Show only the eleven modules and surfaces that open a popup: `wifi`,
`bluetooth`, `volume`, `battery`, `github`, `media`, `ai`, `clock` (calendar),
`notifications`, `layout editor`, and `wallpaper`. Do not add bar-only rows
(`workspaces`, `recording`, `tray`, `updates`, `cpu`, `memory`, `disk`), `.stage-bar`,
or `.stage-simple`. The right stage shows only the hovered card, never a
miniature bar. Hover and focus switch the preview; clicking a row opens its
reference. Keep the `modules.html` workbench on the same eleven rows while
retaining the full fifteen-module reference below it.

## Installation Page

Only three methods: Go, Nix, and AUR. Go is listed first and is available; Nix is
available; AUR is planned and must be dimmed with a `planned` badge, never a
working copy button. Do not make Nix the default or imply it is the only path.
Keep the dependencies to one short line and avoid long theory.

## Reference Accuracy

- Battery charge limit: three segments `60%`, `80%`, `100%` for writable sysfs;
  UPower-only uses `<N>%` / `100%`, or `limit` / `full` with an `on` / `off`
  heading when no percentage is reported; read-only is heading-only status.
- GitHub Activity groups `pull requests & issues` then `stars & followers`,
  with no follower-count footer. Notifications mark-read sends PUT/PATCH requests
  to GitHub. The Activity checkmark clears the visible Activity feed locally
  until new events or newer PR/issue updates arrive. Do not call the module
  strictly read-only.
- `configuration.html` must list the real schema. The current build has no
  `transparent`, `blur`, or `opacity` keys (use `surfaceOpacity`), and no
  `-layout`, `--reload`, or `--quit` flags. State that plainly rather than
  inventing them.

## Sponsorship

`assets/site.js` injects the header Sponsor button, the accessible modal
(`role="dialog"`, `aria-modal="true"`, focus trap, Escape/backdrop/× close,
focus restore), and the bottom-right prompt.

The four destinations mirror `.github/FUNDING.yml` exactly:

| Platform | URL |
|---|---|
| GitHub Sponsors | `https://github.com/sponsors/vyrx-dev` |
| Ko-fi | `https://ko-fi.com/vyrxx` |
| Buy Me a Coffee | `https://buymeacoffee.com/vyrx` |
| PayPal | `https://paypal.me/vyrxxx` |

Each modal option shows only the icon, the platform name, and the external
arrow. There are no subtitle lines.

All links use `target="_blank"` and `rel="noopener noreferrer"`. The prompt waits
about ten seconds of active browsing, pauses while `document.hidden`, never opens
over the modal, and offers `Sponsor`, `Maybe later`, and `×`. Dismissal is stored
in `localStorage["obar-sponsor-dismissed"]`. Respect `prefers-reduced-motion`.
Update the `FUNDING` array in `site.js` when the repository funding file changes.

The homepage ends with a spacious two-column hairline supporters grid: heading
`Supporters`, the line “Support Obar and, as a thank-you, your avatar or project
will appear here.”, and two minimal `Open slot` cells with avatar placeholders.
There is no Sponsor button inside this block; the header Sponsor button handles
that. Supporters appear only on the homepage. There is no right-rail supporter
block and no shared `SUPPORTERS` array. Add real entries only through the
commented `SUPPORTER_SLOT_TEMPLATE` in `index.html`; never invent supporters.

## Keep Docs Aligned With Go

Every flag, key, path, default, socket name, notification limit and card control
must match the real repository. Before writing behavior:

- Read `README.md`, `DEPENDENCIES.md`, `AGENTS.md`, and the scoped skills.
- Check `internal/settings/settings.go` for `layout.json` keys and defaults.
- Check `cmd/obar/` for flags, IPC names and aliases.
- Check `internal/theme/theme.go` for colors, radii, OSD/toast dimensions.
- Check the relevant backend (`internal/battery`, `internal/notify`,
  `internal/network`, `internal/bluetooth`, `internal/github`, etc.).

Do not document planned behavior as shipped. If a parallel Go change is in
flight, label the doc accordingly or wait for the code.

## Validation

Run from the repository root:

```bash
python3 website/tools/check.py
node --check website/assets/site.js
```

The checker verifies local links and fragments, duplicate IDs, required files,
icon sprite references, nested anchors, CSS brace balance, JS syntax (when Node is
present), and page landmarks. It does not perform HTTP checks.

`python3 -m http.server -d website 8080` is for manual preview only. When
claiming HTTP verification, run an explicit fetch loop:

```bash
python3 -m http.server 8123 -d website --bind 127.0.0.1 >/tmp/obar-http.log 2>&1 &
pid=$!
for f in website/*.html website/assets/style.css website/assets/site.js website/assets/icons.svg; do
  curl -fsS -o /dev/null "http://127.0.0.1:8123/${f#website/}" || exit 1
done
kill "$pid"
```

Update `tools/check.py` when adding or removing a required asset. The site must
not reference a deleted file.

## Adding Content

- Add a page to the sidebar, the pager chain, and `tools/check.py` if it is a
  required entry point.
- Use `.table-wrap` for any table; never let a table widen the page.
- Use `<div class="code">` with a `.copy` button for copyable snippets. Language
  classes: `bash`, `json`, `kdl`, `ini`, `go`, `udev`.
- External links need a small `class="i ext-i"` icon with explicit
  `width="12" height="12"`; never let an inline SVG default to 300×150.
- Add screenshots under `assets/screenshots/` and reference them relatively.
- The overview video is a pure-black 16:9 stage with a commented YouTube iframe
  slot in `index.html`. There is no local video upload path.
