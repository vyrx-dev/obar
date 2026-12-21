# Website & Documentation Redesign Brief (Queued)

> **Execution Gate:** Do **not** begin website implementation until (1) `opill` island work (floating pill + attached notch + multi-resolution verification) is complete and (2) the final `obar` + `opill` TOML configuration architecture (`docs/decisions/0017-config-architecture.md`) is finalized.

---

## 1. Core Mandate & Priorities

**Priority order:** **Practicality > Readability > Aesthetics**

Establish **OBAR** (and sibling **opill**) as a recognizable, craft-driven brand — not another generic open-source landing page. Every page, diagram, example, and product screenshot should feel intentional, quiet, cohesive, and immediately useful.

### Explicit Non-Goals / Anti-Patterns
- **No generic AI-generated layouts** (no SaaS hero cards, feature grids with glowing icons, fake testimonials, or marketing fluff).
- **No unnecessary animations** or decorative noise.
- **No Layout Editor on the website** — remove it completely.
- **No fake interactive Menu Previews on the website** — remove them completely.

---

## 2. Mandatory Removals (Leave Zero Dead Code)

Remove both the web Layout Editor and the hoverable Menu Previews workbench completely:

- **Web Layout Editor**:
  - Remove `website/builder.html`, `website/assets/builder.js`, `website/assets/builder.css` (and any builder-only styles, icons, nav links, hero CTAs, or `website/tools/check.py` checks).
- **Interactive Menu Previews** (captured for removal in local reference `docs/research/references/obar-current-menu-previews-to-remove.png`):
  - Remove the `[data-stage]` hover/focus menu preview workbench from `website/modules.html`, all menu-preview CSS in `website/assets/style.css`, and all preview rendering/state JS in `website/assets/site.js`.
- Verify zero dead files, zero orphaned CSS selectors/JS handlers, zero broken links, and zero outdated references to the web builder or menu previews.

---

## 3. Inspiration & Brand Direction

### Reference: Pond (`https://www.butterfly.so/pond`, `/pond/docs`, `/pond/design`)
Local reference screenshot: `docs/research/references/pond-annotated-diagram-inspiration.png` (kept locally, gitignored).

What to take from Pond (adapted to OBAR's smaller, focused scope as a Wayland bar + Dynamic Island suite — not a full OS):

1. **Annotated Real-UI Diagrams (Signature Documentation Pattern)**:
   - Place crisp dark obsidian UI captures/diagrams (`#141414` / `#181818` surface with restrained `#7da680` sage accents) inside a calm, warm-neutral editorial frame.
   - Use **horizontal dashed leader lines** pointing directly from real UI elements to concise, two-line annotations:
     - **Element name** (crisp dark label)
     - **One-line behavioral rule** (muted secondary text, e.g., *"Shows up when playing audio"*, *"Expands on click; scroll adjusts volume"*, *"Auto-hides on desktop; appears on laptops"*).
   - Apply this annotated-anatomy format to:
     - The `obar` bar anatomy (left/center/right modules + gestures)
     - Key interactive menus (real captures or clean static diagrams, never brittle JS mockups)
     - The `opill` island anatomy (Floating Pill & Attached Notch states: Clock → OSD → Workspace → Media → Expanded)
2. **Documentation First, Not Conventional Wiki Clutter**:
   - Clear, task-oriented guide structure (Install → First Run → Anatomy & Interaction → Configuration (`config.toml`) → Modules & Backends → `opill` Island → Compositor Integration → Commands/IPC → Troubleshooting → Architecture/Contributing).
   - Concise numbered steps with exact commands and copy-pasteable `config.toml` snippets (with inline `#` comments).
   - Consider a clean **"View as Markdown"** (`docs.md` / raw markdown export) for LLM/terminal/offline readers, inspired by Pond's `/pond/docs.md`.
   - Quiet, scannable left navigation index without heavy borders or noisy badges.
3. **Consistent Visual Identity Across Everything**:
   - The website, documentation diagrams, real product screenshots, `obar`, and `opill` share one unmistakable palette & material language:
     - Editorial paper/neutral light canvas paired with real obsidian (`#141414`) product frames and OBAR's restrained sage (`#7da680`) accent (plus clean dark mode support consistent with obsidian `#141414`).
   - Show real engineering craft concisely (like Pond's *Design* / *Engineering* sensibility): honest resource numbers (`22.46 MiB` `obar` idle PSS, `13.60 MiB` `opill` idle PSS, sub-millisecond frame draws across 1×/2×/3× and 60/144/240 Hz), architectural clarity, and zero buzzwords.

---

## 4. Skills & Tooling to Use When Starting Website Work

1. Install/load the requested design skill before starting the redesign:
   ```bash
   npx skills add Leonxlnx/taste-skill
   ```
2. Also load and update OBAR's local `agents/skills/website-and-docs/SKILL.md` (updating its rules once the builder and menu previews are removed and the new docs structure is settled).
3. Evaluate any additional documentation/accessibility skills if useful, while preserving OBAR's zero-framework static HTML/CSS/JS footprint (or evaluating whether static generation adds unnecessary complexity — prefer zero-runtime static output).
4. Keep `website/tools/check.py` updated and green (verifying links, IDs, fragments, TOML config examples, icons, and zero nested anchors).

---

## 5. Required Content Alignment (At Time of Implementation)

When website work begins, ensure every page reflects the finalized implementation:
- Final TOML configuration format (`~/.config/obar/config.toml` and `~/.config/opill/config.toml`) and migration note from legacy `layout.json`.
- Both `obar` and `opill` (including `floating` pill and `notch` attached-to-top styles).
- Real screenshots captured from the finished `obar` + `opill` builds (sage accent, no bottom selection rails, `Automatic` media picker row, floating pill + attached notch).
- Cross-distro installation (GitHub Releases `.tar.gz`/`.deb`/`.rpm`/Arch `.pkg.tar.zst`, AUR `obar-bin`, Nix flake, build from source) and `OBAR_RECORD_CMD` / native `pidfd` recording stop.
