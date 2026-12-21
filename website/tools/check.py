#!/usr/bin/env python3
"""Validate the OBAR static site, configuration examples, captures and docs.

Standard library only. Run from anywhere:

    python3 website/tools/check.py

Exits non-zero if any check fails.
"""

from __future__ import annotations

import hashlib
import json
import re
import shutil
import struct
import subprocess
import sys
import tomllib
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urlsplit

from pages import (
    BASE_URL,
    CANONICAL_PAGES,
    COMPAT_PAGES,
    DOC_PAGES,
    FUNDING_URLS,
    MODULE_IDS,
    SCREENSHOTS,
    TEXT_MODULE_IDS,
)

ROOT = Path(__file__).resolve().parent.parent
REPO_ROOT = ROOT.parent
VOID = {
    "area", "base", "br", "col", "embed", "hr", "img", "input",
    "link", "meta", "param", "source", "track", "wbr",
}
SKIP_SCHEMES = ("http://", "https://", "mailto:", "tel:", "data:", "javascript:")
errors: list[str] = []
warnings: list[str] = []

ALLOWED_CODE_LANGS = {"bash", "toml", "kdl", "ini", "go", "udev", "nix", "plain"}
OBAR_TABLES = {
    "bar": {"position": "enum", "surface_opacity": "enum", "border_radius": "radius",
            "workspace_style": "enum", "tray_mode": "enum"},
    "overlays": {"notify_position": "overlay", "osd_position": "overlay"},
    "modules": {"left": "modules", "center": "modules", "right": "modules",
                "text": "text_modules", "hidden": "hidden_modules"},
    "media": {"player": "str", "compact": "bool"},
    "timer": {"progress": "bool"},
    "disk": {"paths": "paths"},
    "wallpaper": {"dir": "str"},
}
OPILL_TABLES = {
    "island": {"surface_opacity": "enum", "exclusive_zone": "bool",
               "output": "str", "recording_indicator": "bool"},
    "media": {"player": "str"},
    "wallpaper": {"dir": "str"},
}


def fail(message: str) -> None:
    errors.append(message)


def warn(message: str) -> None:
    warnings.append(message)


class Page(HTMLParser):
    def __init__(self, path: Path) -> None:
        super().__init__(convert_charrefs=True)
        self.path = path
        self.ids: list[str] = []
        self.links: list[tuple[str, int]] = []
        self.refs: list[tuple[str, str, int]] = []
        self.uses: list[tuple[str, int]] = []
        self.aria_refs: list[tuple[str, str, int]] = []
        self.stack: list[tuple[str, int]] = []
        self.attr_stack: list[dict[str, str]] = []
        self.anchor_depth = 0
        self.tags: list[str] = []
        self.title = False
        self.h1 = 0
        self.has_main = False
        self.lang = ""
        self.has_css = False
        self.has_site_js = False
        self.line = 1
        self.headings: list[tuple[str, str, int]] = []
        self.heading_buf: list[str] = []
        self.heading_level = 0
        self.sidebar_links: list[str] = []
        self.sidebar_current: list[str] = []
        self.pager_links: list[tuple[str, str]] = []
        self.toc_links: list[str] = []
        self.has_toc = False
        self.md_links: list[str] = []
        self.footer_links: list[str] = []
        self.topbar_actions: list[str] = []
        self.imgs: list[dict[str, str]] = []
        self.code_blocks: list[dict[str, object]] = []
        self.language_classes: set[str] = set()
        self.diagram_figures: list[str] = []
        self.figure_ids: list[str] = []
        self.svg_findings: list[dict[str, object]] = []
        self.svg_stack: list[dict[str, object]] = []
        self.pending_code_head = ""
        self.code_head_level = 0
        self.code_head_buf: list[str] = []
        self.code_head_skip = 0
        self.pre_depth = 0
        self.code_active = False
        self.code_lang = ""
        self.code_buf: list[str] = []
        self.code_line = 0
        self.raw_source = ""

    # -------------------------------------------------------------- context
    def in_class(self, token: str) -> bool:
        for attrs in self.attr_stack:
            if token in attrs.get("class", "").split():
                return True
        return False

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        self.tags.append(tag)
        self.line = self.getpos()[0]
        values = {key.lower(): (value or "") for key, value in attrs}
        classes = set(values.get("class", "").split())

        if tag == "a":
            if self.anchor_depth:
                fail(f"{self.path.name}:{self.line}: nested <a> inside another <a>")
            self.anchor_depth += 1
        if tag == "html":
            self.lang = values.get("lang", "")
        if tag == "title":
            self.title = True
        if tag == "h1":
            self.h1 += 1
        if tag == "main":
            self.has_main = True
        if tag == "link" and values.get("rel") == "stylesheet":
            if values.get("href") == "assets/style.css":
                self.has_css = True
        if tag == "script" and values.get("src") == "assets/site.js":
            self.has_site_js = True
        if tag == "aside" and "toc" in classes:
            self.has_toc = True

        element_id = values.get("id")
        if element_id:
            self.ids.append(element_id)

        if tag in ("h1", "h2", "h3", "h4"):
            self.heading_level = int(tag[1])
            self.heading_buf = []
            self._heading_line = self.line

        if tag == "code":
            lang_match = re.search(r"language-([a-z0-9]+)", values.get("class", ""))
            if lang_match:
                self.language_classes.add(lang_match.group(1))
            if self.pre_depth:
                self.code_active = True
                self.code_lang = lang_match.group(1) if lang_match else "plain"
                self.code_buf = []
                self.code_line = self.line

        if tag == "pre":
            self.pre_depth += 1

        if tag == "div" and "code-head" in classes:
            self.code_head_level = len(self.attr_stack) + 1
            self.code_head_buf = []
            self.code_head_skip = 0

        if self.code_head_level and len(self.attr_stack) >= self.code_head_level:
            if tag in ("button", "svg"):
                self.code_head_skip += 1

        if tag == "a" and values.get("href") is not None:
            href = values["href"] or ""
            self.links.append((href, self.line))
            if self.in_class("sidebar"):
                self.sidebar_links.append(href)
                if values.get("aria-current") == "page":
                    self.sidebar_current.append(href)
            if self.in_class("pager"):
                link_classes = classes
                if "prev" in link_classes:
                    self.pager_links.append(("prev", href))
                elif "next" in link_classes:
                    self.pager_links.append(("next", href))
            if self.in_class("toc"):
                self.toc_links.append(href)
            if self.in_class("md-link"):
                self.md_links.append(href)
            if self.in_class("footer-inner"):
                self.footer_links.append(href)

        if tag in ("a", "button") and self.in_class("topbar-actions"):
            label = "a" if tag == "a" else "button"
            key = "theme-toggle" if "theme-toggle" in classes else (
                "menu-toggle" if "menu-toggle" in classes else label
            )
            self.topbar_actions.append(key)

        if tag == "img":
            self.imgs.append({
                "src": values.get("src", ""),
                "alt": values.get("alt", ""),
                "width": values.get("width", ""),
                "height": values.get("height", ""),
                "loading": values.get("loading", ""),
                "class": values.get("class", ""),
            })

        if tag == "figure":
            if "diagram" in classes:
                self.diagram_figures.append(element_id or "")
                self.figure_ids.append(element_id or "")
            elif "pond" in classes:
                self.figure_ids.append(element_id or "")

        if tag == "svg":
            self.svg_stack.append({
                "line": self.line,
                "role": values.get("role", ""),
                "hidden": values.get("aria-hidden", ""),
                "labelledby": values.get("aria-labelledby", ""),
                "title": False,
                "desc": False,
            })
        elif self.svg_stack:
            if tag == "title":
                self.svg_stack[-1]["title"] = True
            elif tag == "desc":
                self.svg_stack[-1]["desc"] = True

        for key in ("href", "src"):
            value = values.get(key)
            if not value:
                continue
            if tag == "use":
                self.uses.append((value, self.line))
            elif tag in ("a", "link") and key == "href":
                pass
            else:
                self.refs.append((key, value, self.line))

        for key in ("aria-controls", "aria-labelledby", "aria-describedby"):
            value = values.get(key)
            if value:
                for token in value.split():
                    self.aria_refs.append((key, token, self.line))

        if tag not in VOID:
            self.stack.append((tag, self.line))
            self.attr_stack.append(values)

    def handle_startendtag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        self.handle_starttag(tag, attrs)
        if tag not in VOID:
            self.handle_endtag(tag)

    def handle_data(self, data: str) -> None:
        if self.heading_level:
            self.heading_buf.append(data)
        if self.pre_depth and self.code_active:
            self.code_buf.append(data)
            return
        if self.code_head_level and len(self.attr_stack) >= self.code_head_level and not self.code_head_skip:
            self.code_head_buf.append(data)

    def handle_endtag(self, tag: str) -> None:
        line = self.getpos()[0]
        if tag == "code" and self.code_active:
            raw = "".join(self.code_buf)
            self.code_blocks.append({
                "line": self.code_line,
                "lang": self.code_lang,
                "head": self.pending_code_head.strip(),
                "raw": raw,
            })
            self.code_active = False
            self.code_buf = []
            self.pending_code_head = ""
        if tag == "pre" and self.pre_depth:
            self.pre_depth -= 1
        if tag in ("h1", "h2", "h3", "h4") and self.heading_level:
            text = re.sub(r"\s+", " ", "".join(self.heading_buf)).strip()
            self.headings.append((tag, " ".join(text.split()), line))
            self.heading_level = 0
            self.heading_buf = []
        if tag == "svg":
            if self.svg_stack:
                svg = self.svg_stack.pop()
                self.svg_findings.append(svg)
        elif self.svg_stack:
            # title/desc toggles need no closing work
            pass
        if self.code_head_level and len(self.attr_stack) == self.code_head_level and tag == "div":
            self.pending_code_head = "".join(self.code_head_buf).strip()
            self.code_head_level = 0
            self.code_head_buf = []
            self.code_head_skip = 0
        elif self.code_head_level and len(self.attr_stack) > self.code_head_level and tag in ("button", "svg"):
            if self.code_head_skip:
                self.code_head_skip -= 1

        if tag == "a" and self.anchor_depth > 0:
            self.anchor_depth -= 1
        if tag in VOID:
            return
        if self.attr_stack:
            self.attr_stack.pop()
        if not self.stack:
            fail(f"{self.path.name}:{line}: closing </{tag}> with no open tag")
            return
        if self.stack[-1][0] == tag:
            self.stack.pop()
            return
        for index in range(len(self.stack) - 1, -1, -1):
            if self.stack[index][0] == tag:
                unclosed = [name for name, _ in self.stack[index + 1:]]
                if unclosed:
                    fail(f"{self.path.name}:{line}: closing </{tag}> leaves {', '.join(unclosed)} open")
                del self.stack[index:]
                return
        fail(f"{self.path.name}:{line}: closing </{tag}> was never opened")


def parse_pages() -> dict[str, Page]:
    expected = {name for name, _, _ in CANONICAL_PAGES} | set(COMPAT_PAGES)
    actual = {path.name for path in ROOT.glob("*.html")}
    for missing in sorted(expected - actual):
        fail(f"missing required page: {missing}")
    for extra in sorted(actual - expected):
        fail(f"unexpected HTML page: {extra}")
    pages: dict[str, Page] = {}
    for path in sorted(ROOT.glob("*.html")):
        source = path.read_text(encoding="utf-8")
        page = Page(path)
        page.raw_source = source
        try:
            page.feed(source)
            page.close()
        except Exception as exc:
            fail(f"{path.name}: parser crashed: {exc}")
            continue
        if not source.lstrip().lower().startswith("<!doctype html>"):
            fail(f"{path.name}: missing <!doctype html>")
        if page.lang != "en":
            fail(f"{path.name}: <html> must declare lang=\"en\"")
        if not page.title:
            fail(f"{path.name}: missing <title>")
        if page.h1 != 1:
            fail(f"{path.name}: expected exactly one <h1>, found {page.h1}")
        if not page.has_main:
            fail(f"{path.name}: missing <main>")
        if not page.has_css:
            fail(f"{path.name}: does not link assets/style.css")
        if not page.has_site_js:
            fail(f"{path.name}: does not include assets/site.js")
        if page.stack:
            unclosed = ", ".join(f"<{name}> at line {line}" for name, line in page.stack)
            fail(f"{path.name}: unclosed tags: {unclosed}")
        if page.anchor_depth:
            fail(f"{path.name}: unclosed <a> elements")
        seen: set[str] = set()
        for element_id in page.ids:
            if element_id in seen:
                fail(f"{path.name}: duplicate id #{element_id}")
            seen.add(element_id)
        for key, token, line in page.aria_refs:
            if token not in seen:
                fail(f"{path.name}:{line}: {key}=\"{token}\" points to a missing id")
        for svg in page.svg_findings:
            if svg["role"] == "img":
                if not svg["title"] or not svg["desc"]:
                    fail(f"{path.name}:{svg['line']}: role=img SVG needs <title> and <desc>")
                if not str(svg["labelledby"]).strip():
                    fail(f"{path.name}:{svg['line']}: role=img SVG needs aria-labelledby")
            elif svg["hidden"] != "true":
                fail(f"{path.name}:{svg['line']}: decorative SVG must set aria-hidden=\"true\"")
        pages[path.name] = page
    return pages


def check_links(pages: dict[str, Page]) -> None:
    for name, page in pages.items():
        base = ROOT / name
        for href, line in page.links:
            if not href.strip():
                fail(f"{name}:{line}: empty href")
                continue
            if href == "#":
                fail(f"{name}:{line}: placeholder href=\"#\"")
                continue
            if href.lower().startswith(SKIP_SCHEMES):
                if href.lower().startswith("http://"):
                    warn(f"{name}:{line}: insecure external link {href}")
                continue
            if href.startswith("//"):
                warn(f"{name}:{line}: protocol-relative link {href}")
                continue
            split = urlsplit(href)
            target = unquote(split.path)
            fragment = unquote(split.fragment)
            if target:
                resolved = (base.parent / target).resolve()
                try:
                    resolved.relative_to(ROOT)
                except ValueError:
                    fail(f"{name}:{line}: link escapes website/: {href}")
                    continue
                if not resolved.exists():
                    fail(f"{name}:{line}: missing file for {href}")
                    continue
                if fragment:
                    target_name = resolved.name
                    if target_name not in pages:
                        fail(f"{name}:{line}: fragment target {target_name} is not an HTML page")
                    elif fragment not in pages[target_name].ids:
                        fail(f"{name}:{line}: missing fragment #{fragment} in {target_name}")
                if name in {p[0] for p in CANONICAL_PAGES} and target in COMPAT_PAGES:
                    fail(f"{name}:{line}: canonical page links to compatibility route {target}")
            elif fragment:
                if fragment not in page.ids:
                    fail(f"{name}:{line}: missing fragment #{fragment} on this page")
        for kind, value, line in page.refs:
            if value.lower().startswith(SKIP_SCHEMES):
                continue
            split = urlsplit(value)
            target = unquote(split.path)
            if not target:
                continue
            resolved = (base.parent / target).resolve()
            if not resolved.exists():
                fail(f"{name}:{line}: missing {kind}=\"{value}\"")


def check_navigation(pages: dict[str, Page]) -> None:
    canonical_names = [name for name, _, _ in CANONICAL_PAGES]
    label_map = {name: label for name, label, _ in CANONICAL_PAGES}
    for name, label, group in CANONICAL_PAGES:
        page = pages.get(name)
        if not page:
            continue
        if page.sidebar_links != canonical_names:
            fail(f"{name}: sidebar links do not match canonical order")
        if page.sidebar_current != [name]:
            fail(f"{name}: sidebar must mark only {name} with aria-current=\"page\"")
        if name == "index.html":
            if page.has_toc:
                fail("index.html: overview must not include a TOC")
            if page.pager_links:
                fail("index.html: overview must not include a pager")
            if page.md_links:
                fail("index.html: overview must not link to docs.md")
            continue
        if not page.has_toc:
            fail(f"{name}: documentation page needs a sticky TOC")
        if not page.toc_links:
            fail(f"{name}: TOC has no links")
        if page.md_links != ["docs.md"]:
            fail(f"{name}: documentation page needs one quiet docs.md link")
        expected_pager: list[tuple[str, str]] = []
        doc_names = [p[0] for p in DOC_PAGES]
        index = doc_names.index(name)
        if index > 0:
            expected_pager.append(("prev", doc_names[index - 1]))
        if index + 1 < len(doc_names):
            expected_pager.append(("next", doc_names[index + 1]))
        if page.pager_links != expected_pager:
            fail(f"{name}: pager {page.pager_links} does not match {expected_pager}")
        if page.footer_links != ["https://heyamit.dev", "https://github.com/vyrx-dev/obar/blob/main/LICENSE"]:
            fail(f"{name}: footer must keep only Built by Amit and MIT License links")
        if page.topbar_actions[:2] != ["theme-toggle", "menu-toggle"]:
            fail(f"{name}: topbar action order must start with theme toggle then menu toggle")


def check_compat_pages(pages: dict[str, Page]) -> None:
    for name, spec in COMPAT_PAGES.items():
        page = pages.get(name)
        if not page:
            continue
        source = page.raw_source
        canonical = f'<link rel="canonical" href="{BASE_URL}{spec["target"]}">'
        if canonical not in source:
            fail(f"{name}: missing canonical link to {BASE_URL}{spec['target']}")
        if f'<a href="{spec["target"]}">' not in source:
            fail(f"{name}: missing accessible static fallback link")
        if "<noscript><meta http-equiv=\"refresh\"" not in source:
            fail(f"{name}: missing no-script forwarding")
        if page.sidebar_links:
            fail(f"{name}: compatibility page must stay outside navigation")
        if page.pager_links or page.has_toc or page.md_links:
            fail(f"{name}: compatibility page must stay outside pager, TOC and Markdown")
        for old, target in spec["fragments"].items():
            if f'"{old}": "{target}"' not in source:
                fail(f"{name}: fragment mapping missing {old} -> {target}")
            target_name, _, frag = target.partition("#")
            if target_name not in pages or frag not in pages[target_name].ids:
                fail(f"{name}: mapped target {target} is not a valid page fragment")
        # The redirect script must be parseable unstructured JS and run before body.
        if "location.replace" not in source:
            fail(f"{name}: missing fragment-aware redirect")


def check_overview(pages: dict[str, Page]) -> None:
    page = pages.get("index.html")
    if not page:
        return
    source = page.raw_source
    required = [
        "<h1>A quieter Wayland bar.</h1>",
        "Switch workspaces, control your music and adjust your desktop without leaving the bar.",
        ">Install ",
        "Make it yours.",
        "Right-click an empty space to rearrange the bar.",
        "Your music, one click away.",
        "Click the track to open your player's controls.",
        "assets/screenshots/menu-layout.png",
        "assets/screenshots/menu-media.png",
        "https://ko-fi.com/vyrxx",
    ]
    for needle in required:
        if needle not in source:
            fail(f"index.html: missing overview content: {needle}")
    if source.count('class="btn primary"') != 1:
        fail("index.html: overview must have exactly one primary Install action")
    if "osd-volume.png" in source:
        fail("index.html: overview must not use osd-volume.png")
    main = source.split('<main class="content" id="main">', 1)[-1].split("</main>", 1)[0]
    if "hero-battery.png" not in main or "hero-battery-mobile.png" not in main:
        fail("index.html: overview hero must include wide and narrow Battery captures")
    if len(re.findall(r'class="btn(?:\s|")', main)) != 1:
        fail("index.html: overview main must not add secondary actions")


def check_figures(pages: dict[str, Page]) -> None:
    diagram_count = sum(len(p.diagram_figures) for p in pages.values())
    if diagram_count != 3:
        fail(f"expected exactly 3 hand-drawn technical diagrams, found {diagram_count}")
    for name in ("index.html", "installation.html", "configuration.html", "commands.html", "contributing.html"):
        pass
    # Diagram alternatives must accompany each diagram figure.
    for name, page in pages.items():
        if page.diagram_figures:
            if page.raw_source.count('class="diagram-alternative"') != len(page.diagram_figures):
                fail(f"{name}: every diagram figure needs a textual equivalent")
    labels_required = {
        "modules.html": ["Workspaces", "Media", "System", "Charge", "Power mode", "Charge limit",
                          "Output", "Input", "Applications"],
        "configuration.html": ["Left", "Center", "Right"],
        "notifications-osd.html": ["Volume 60%", "Brightness 60%", "Muted volume 60%",
                                    "Volume 0%", "Amplified volume 200%"],
    }
    for name, labels in labels_required.items():
        source = pages[name].raw_source if name in pages else ""
        for label in labels:
            if label not in source:
                fail(f"{name}: missing Pond annotation label {label!r}")
    for name, page in pages.items():
        for figure_id in page.figure_ids:
            if not figure_id:
                fail(f"{name}: annotated figure is missing an id")
    ids = [fid for p in pages.values() for fid in p.figure_ids if fid]
    if len(ids) != len(set(ids)):
        fail("figure ids are not unique across pages")


def check_code_examples(pages: dict[str, Page]) -> None:
    for name, page in pages.items():
        for block in page.code_blocks:
            lang = str(block["lang"])
            head = str(block["head"]).lower()
            raw = str(block["raw"])
            if lang not in ALLOWED_CODE_LANGS:
                fail(f"{name}:{block['line']}: unsupported code language {lang!r}")
            if lang != "toml":
                continue
            try:
                data = tomllib.loads(raw)
            except tomllib.TOMLDecodeError as exc:
                fail(f"{name}:{block['line']}: invalid TOML example: {exc}")
                continue
            if "opill" in head:
                validate_opill_toml(name, int(block["line"]), data)
            else:
                validate_obar_toml(name, int(block["line"]), data)
        for lang in page.language_classes:
            if lang not in ALLOWED_CODE_LANGS:
                fail(f"{name}: unsupported language-{lang} code class")


def validate_obar_toml(name: str, line: int, data: dict) -> None:
    for table_name, table in data.items():
        if table_name not in OBAR_TABLES:
            fail(f"{name}:{line}: unknown obar TOML table [{table_name}]")
            continue
        if not isinstance(table, dict):
            fail(f"{name}:{line}: [{table_name}] must be a table")
            continue
        allowed = OBAR_TABLES[table_name]
        for key, value in table.items():
            if key not in allowed:
                fail(f"{name}:{line}: unknown obar key {table_name}.{key}")
                continue
            kind = allowed[key]
            where = f"{name}:{line}: {table_name}.{key}"
            if kind == "str":
                if not isinstance(value, str):
                    fail(f"{where} must be a string")
            elif kind == "bool":
                if not isinstance(value, bool):
                    fail(f"{where} must be a boolean")
            elif kind == "radius":
                if isinstance(value, bool) or not isinstance(value, int) or not 0 <= value <= 16:
                    fail(f"{where} must be an integer from 0 to 16")
            elif kind == "enum":
                allowed_values = {
                    "position": {"top", "bottom"},
                    "surface_opacity": {"opaque", "dim"},
                    "workspace_style": {"numbers", "pills"},
                    "tray_mode": {"normal", "drawer"},
                }[key]
                if value not in allowed_values:
                    fail(f"{where} has unsupported value {value!r}")
            elif kind == "overlay":
                if value not in {"auto", "top", "bottom"}:
                    fail(f"{where} has unsupported value {value!r}")
            elif kind == "modules":
                if not isinstance(value, list) or not all(isinstance(v, str) for v in value):
                    fail(f"{where} must be an array of module IDs")
                    continue
                for module_id in value:
                    if module_id not in MODULE_IDS:
                        fail(f"{where} contains unknown module ID {module_id!r}")
                if len(value) != len(set(value)):
                    fail(f"{where} contains duplicate module IDs")
            elif kind == "text_modules":
                if not isinstance(value, list) or not all(isinstance(v, str) for v in value):
                    fail(f"{where} must be an array of module IDs")
                    continue
                for module_id in value:
                    if module_id not in TEXT_MODULE_IDS:
                        fail(f"{where} contains unsupported text module {module_id!r}")
            elif kind == "hidden_modules":
                if not isinstance(value, list) or not all(isinstance(v, str) for v in value):
                    fail(f"{where} must be an array of section:id strings")
                    continue
                for entry in value:
                    section, sep, module_id = entry.partition(":")
                    if not sep or section not in {"left", "center", "right"} or module_id not in MODULE_IDS:
                        fail(f"{where} contains malformed hidden entry {entry!r}")
            elif kind == "paths":
                if not isinstance(value, list) or not all(isinstance(v, str) for v in value):
                    fail(f"{where} must be an array of paths")
                elif len(value) > 6:
                    fail(f"{where} supports at most 6 paths")


def validate_opill_toml(name: str, line: int, data: dict) -> None:
    for table_name, table in data.items():
        if table_name not in OPILL_TABLES:
            fail(f"{name}:{line}: unknown opill TOML table [{table_name}]")
            continue
        if not isinstance(table, dict):
            fail(f"{name}:{line}: [{table_name}] must be a table")
            continue
        allowed = OPILL_TABLES[table_name]
        for key, value in table.items():
            if key not in allowed:
                fail(f"{name}:{line}: unknown opill key {table_name}.{key}")
                continue
            kind = allowed[key]
            where = f"{name}:{line}: {table_name}.{key}"
            if kind == "str":
                if not isinstance(value, str):
                    fail(f"{where} must be a string")
            elif kind == "bool":
                if not isinstance(value, bool):
                    fail(f"{where} must be a boolean")
            elif kind == "enum":
                if value not in {"opaque", "dim"}:
                    fail(f"{where} has unsupported value {value!r}")


def png_size(path: Path) -> tuple[int, int] | None:
    try:
        with path.open("rb") as handle:
            head = handle.read(24)
    except OSError:
        return None
    if len(head) != 24 or head[:8] != b"\x89PNG\r\n\x1a\n" or head[12:16] != b"IHDR":
        return None
    width, height = struct.unpack(">II", head[16:24])
    return int(width), int(height)


def sha256_file(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def check_manifest(pages: dict[str, Page]) -> None:
    shots_dir = ROOT / "assets" / "screenshots"
    manifest_path = shots_dir / "manifest.json"
    if not manifest_path.exists():
        fail("assets/screenshots/manifest.json is missing")
        return
    try:
        manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    except json.JSONDecodeError as exc:
        fail(f"manifest.json: invalid JSON: {exc}")
        return
    if not isinstance(manifest, dict):
        fail("manifest.json: top level must be an object")
        return
    if manifest.get("capture_scale") != 2:
        fail("manifest.json: capture_scale must be 2")
    if manifest.get("wallpaper_version") != "alpine-dusk-v1":
        fail("manifest.json: unexpected wallpaper_version")
    revision = manifest.get("source_revision", "")
    if not isinstance(revision, str) or not re.fullmatch(r"[0-9a-f]{40}", revision):
        fail("manifest.json: source_revision must be a 40-character git SHA")
    images = manifest.get("images")
    if not isinstance(images, list):
        fail("manifest.json: images must be an array")
        return
    files = [entry.get("file") for entry in images if isinstance(entry, dict)]
    if files != sorted(files):
        fail("manifest.json: images must be sorted by filename")
    if sorted(files) != sorted(SCREENSHOTS):
        fail(f"manifest.json: images {sorted(files)} do not match expected {sorted(SCREENSHOTS)}")

    pngs = sorted(p.name for p in shots_dir.glob("*.png"))
    if pngs != sorted(SCREENSHOTS):
        fail(f"screenshots directory PNGs {pngs} do not match expected set")

    manifest_by_name: dict[str, dict] = {}
    for entry in images:
        if not isinstance(entry, dict):
            continue
        name = entry.get("file")
        if not isinstance(name, str):
            continue
        manifest_by_name[name] = entry
        path = shots_dir / name
        if not path.exists():
            fail(f"manifest.json: missing screenshot file {name}")
            continue
        logical_w, logical_h = entry.get("logical_width"), entry.get("logical_height")
        phys_w, phys_h = entry.get("physical_width"), entry.get("physical_height")
        if not all(isinstance(v, int) for v in (logical_w, logical_h, phys_w, phys_h)):
            fail(f"manifest.json: {name}: dimensions must be integers")
            continue
        if entry.get("capture_scale") != 2 or phys_w != logical_w * 2 or phys_h != logical_h * 2:
            fail(f"manifest.json: {name}: physical dimensions must be exactly 2x logical")
        actual = png_size(path)
        if actual != (phys_w, phys_h):
            fail(f"manifest.json: {name}: PNG size {actual} does not match {phys_w}x{phys_h}")
        if entry.get("fixture") in (None, ""):
            fail(f"manifest.json: {name}: missing fixture name")
        origin = entry.get("crop_origin")
        if not (isinstance(origin, list) and len(origin) == 2 and all(isinstance(v, int) for v in origin)):
            fail(f"manifest.json: {name}: crop_origin must be [x, y] integers")
        elif origin[0] < 0 or origin[1] != 0 or origin[0] + logical_w > 1440 or logical_h > 900:
            fail(f"manifest.json: {name}: crop origin or bounds outside the 1440x900 top-edge master")
        if entry.get("source_revision") != revision:
            fail(f"manifest.json: {name}: source_revision does not match top level")
        if entry.get("wallpaper_version") != manifest.get("wallpaper_version"):
            fail(f"manifest.json: {name}: wallpaper_version does not match top level")
        if entry.get("sha256") != sha256_file(path):
            fail(f"manifest.json: {name}: sha256 mismatch")
        anchors = entry.get("annotations")
        if not isinstance(anchors, list):
            fail(f"manifest.json: {name}: annotations must be an array")
            continue
        anchor_ids: set[str] = set()
        all_source = "\n".join(p.raw_source for p in pages.values())
        for anchor in anchors:
            if not isinstance(anchor, dict):
                fail(f"manifest.json: {name}: malformed annotation")
                continue
            aid = anchor.get("id")
            label = anchor.get("label")
            x, y = anchor.get("x"), anchor.get("y")
            if not isinstance(aid, str) or not aid or aid in anchor_ids:
                fail(f"manifest.json: {name}: annotation id missing or duplicate")
            else:
                anchor_ids.add(aid)
            if not isinstance(label, str) or not label:
                fail(f"manifest.json: {name}: annotation label missing")
            elif label not in all_source:
                fail(f"manifest.json: {name}: annotation label {label!r} not found in page prose")
            if not all(isinstance(v, (int, float)) and 0 <= v <= 1 for v in (x, y)):
                fail(f"manifest.json: {name}: anchor {aid} coordinates must be normalized 0..1")

    # Every screenshot referenced by a canonical page with exact intrinsic size.
    referenced: dict[str, str] = {}
    for name in [p[0] for p in CANONICAL_PAGES]:
        page = pages.get(name)
        if not page:
            continue
        for img in page.imgs:
            src = img["src"]
            if not src.startswith("assets/screenshots/"):
                continue
            shot = Path(src).name
            referenced[shot] = name
            entry = manifest_by_name.get(shot)
            if entry is None:
                fail(f"{name}: screenshot {shot} is not in manifest.json")
                continue
            if img["width"] != str(entry["logical_width"]) or img["height"] != str(entry["logical_height"]):
                fail(f"{name}: {shot} width/height must equal logical {entry['logical_width']}x{entry['logical_height']} for 1:1 scale")
            if not img["alt"].strip():
                fail(f"{name}: {shot} needs meaningful alt text")
            if name == "index.html" and img["class"] in {"hero-wide", "hero-narrow"}:
                if img["loading"] != "eager":
                    fail(f"{name}: overview hero {shot} must load eagerly")
            elif img["loading"] != "lazy":
                fail(f"{name}: non-hero screenshot {shot} must load lazily")
    for shot in SCREENSHOTS:
        if shot not in referenced:
            fail(f"orphaned screenshot not referenced by any canonical page: {shot}")

    # Manifest annotation Y values must match the figure CSS anchor positions.
    style_values = set()
    column_labels: set[str] = set()
    for page in pages.values():
        for match in re.finditer(r"--y:\s*([0-9]+(?:\.[0-9]+)?)%", page.raw_source):
            style_values.add(round(float(match.group(1)), 2))
        for dl in re.findall(r'<dl class="pond-columns">(.*?)</dl>', page.raw_source, flags=re.S):
            column_labels.update(re.findall(r"<dt>([^<]+)</dt>", dl))
    anchor_values = set()
    for entry in images:
        for anchor in entry.get("annotations", []):
            if isinstance(anchor, dict) and isinstance(anchor.get("y"), (int, float)):
                anchor_values.add(round(float(anchor["y"]) * 100, 2))
    for value in style_values:
        if not any(abs(value - anchor) <= 0.02 for anchor in anchor_values):
            fail(f"figure CSS anchor --y:{value}% has no matching manifest annotation")
    for entry in images:
        for anchor in entry.get("annotations", []):
            if not isinstance(anchor, dict) or not isinstance(anchor.get("y"), (int, float)):
                continue
            if anchor.get("label") in column_labels:
                continue
            value = round(float(anchor["y"]) * 100, 2)
            if not any(abs(value - style) <= 0.02 for style in style_values):
                fail(f"manifest annotation y={value / 100:.4f} is not used by any annotated figure")


def check_icons(pages: dict[str, Page]) -> None:
    sprite = ROOT / "assets" / "icons.svg"
    if not sprite.exists():
        fail("assets/icons.svg is missing")
        return
    source = sprite.read_text(encoding="utf-8")
    symbols = set(re.findall(r'<symbol\s+id="([^"]+)"', source))
    if not symbols:
        fail("assets/icons.svg has no <symbol> definitions")
    used: set[str] = set()
    for name, page in pages.items():
        for value, line in page.uses:
            if value.startswith(SKIP_SCHEMES):
                continue
            split = urlsplit(value)
            if split.path != "assets/icons.svg":
                warn(f"{name}:{line}: unexpected <use> path {value}")
                continue
            if not split.fragment:
                fail(f"{name}:{line}: empty icon symbol reference")
                continue
            used.add(split.fragment)
            if split.fragment not in symbols:
                fail(f"{name}:{line}: <use> references missing icon #{split.fragment}")
    js_path = ROOT / "assets" / "site.js"
    if js_path.exists():
        js = js_path.read_text(encoding="utf-8")
        used.update(re.findall(r"assets/icons\.svg#([a-z0-9-]+)", js))
        used.update(re.findall(r'icon:\s*"([a-z0-9-]+)"', js))
    missing = sorted(used - symbols)
    orphaned = sorted(symbols - used)
    if missing:
        fail(f"icons.svg is missing used symbols: {', '.join(missing)}")
    if orphaned:
        fail(f"icons.svg has orphaned symbols: {', '.join(orphaned)}")


def check_css_js(pages: dict[str, Page]) -> None:
    css_path = ROOT / "assets" / "style.css"
    if not css_path.exists():
        fail("assets/style.css is missing")
        return
    css = css_path.read_text(encoding="utf-8")
    cleaned = re.sub(r"/\*.*?\*/", "", css, flags=re.S)
    cleaned = re.sub(r'"(?:\\.|[^"\\])*"', '""', cleaned)
    cleaned = re.sub(r"'(?:\\.|[^'\\])*'", "''", cleaned)
    if cleaned.count("{") != cleaned.count("}"):
        fail(f"assets/style.css: unbalanced braces ({cleaned.count('{')} open, {cleaned.count('}')} close)")
    required_css = [
        'font-family: "Newsreader"',
        "fonts/newsreader-latin-400.woff2",
        "font-display: swap",
        "#f6f4ee",
        "#141414",
        "#7da680",
        "#365d40",
        "#a5c7a7",
        "--measure: 760px",
        "@container pond (max-width: 711px)",
    ]
    for needle in required_css:
        if needle.lower() not in css.lower():
            fail(f"assets/style.css: missing required token or rule {needle!r}")
    if re.search(r"\.figure-scroll\s+img\s*\{[^}]*max-width:\s*none", css, flags=re.S) is None:
        fail("assets/style.css: .figure-scroll img must disable max-width shrinking for 1:1 captures")
    if re.search(r"transform:\s*scale|zoom\s*:", css):
        fail("assets/style.css: screenshots must never be scaled down with CSS transforms")
    forbidden_css = [
        r"\.workbench\b", r"\.module-row\b", r"\.module-list\b", r"\.stage\b",
        r"\.stage-", r"\.mc-", r"\.preview", r"\.film\b", r"\.hero-grid\b",
        r"\.zed-hero\b", r"\.roadmap\b", r"\.placement\b", r"\.lane-sketch\b",
        r"\.screen\b", r"\.strip\b", r"\.note\b", r"\.card\b", r"\.grid\.two",
        r"\.toast-sample\b", r"\.level-sample\b", r"\.config-nav\b", r"\.glance\b",
    ]
    for pattern in forbidden_css:
        if re.search(pattern, css):
            fail(f"assets/style.css: obsolete selector family remains: {pattern}")
    if "http://" in css or "https://" in css:
        fail("assets/style.css: remote requests are not allowed")

    js_path = ROOT / "assets" / "site.js"
    if not js_path.exists():
        fail("assets/site.js is missing")
        return
    js = js_path.read_text(encoding="utf-8")
    forbidden_js = ["data-stage", "data-preview", "data-tabs", "workbench", "mc-seg", "lane-sketch"]
    for needle in forbidden_js:
        if needle in js:
            fail(f"assets/site.js: obsolete preview runtime remains: {needle}")
    sites = re.findall(r'url:\s*"(https://[^"]+)"', js)
    if sites != FUNDING_URLS:
        fail(f"assets/site.js: FUNDING destinations {sites} do not match FUNDING.yml")
    required_js = [
        "theme-toggle",
        "inert = sidebarBlocked",
        "insertBefore(xLink, insertRef)",
        "insertBefore(githubLink, xLink)",
        "insertBefore(sponsorButton, githubLink)",
        "behavior: \"instant\"",
        "aria-modal=\"true\"",
        "sponsor-platform",
        "toml: {",
        "nix: {",
    ]
    for needle in required_js:
        if needle not in js:
            fail(f"assets/site.js: missing retained behavior marker {needle!r}")
    for lang in ALLOWED_CODE_LANGS - {"plain"}:
        if not re.search(rf"\b{lang}:\s*\{{", js):
            fail(f"assets/site.js: missing syntax highlighter for {lang}")
    if "smooth" in js:
        fail("assets/site.js: TOC navigation must stay instant, not smooth")

    node = shutil.which("node")
    if not node:
        warn("node not found; skipped JavaScript syntax check")
    else:
        result = subprocess.run([node, "--check", str(js_path)], capture_output=True, text=True)
        if result.returncode != 0:
            fail(f"site.js: {result.stderr.strip()}")


def check_funding_config() -> None:
    path = REPO_ROOT / ".github" / "FUNDING.yml"
    if not path.exists():
        fail(".github/FUNDING.yml is missing")
        return
    source = path.read_text(encoding="utf-8")
    expected = [
        "github: vyrx-dev",
        "ko_fi: vyrxx",
        "buy_me_a_coffee: vyrx",
        'https://paypal.me/vyrxxx',
    ]
    for line in expected:
        if line not in source:
            fail(f".github/FUNDING.yml: missing {line}")


def check_forbidden_markup(pages: dict[str, Page]) -> None:
    forbidden_html = [
        "data-stage", "data-preview", "data-tabs", "class=\"workbench\"",
        "class=\"placement\"", "stage-card", "mc-head", "lane-sketch",
        "class=\"note", "class=\"card", "zed-hero", "class=\"roadmap",
        "<video", "obar.mp4", "obar.vtt", "poster.webp", "fjord.svg",
        "assets/screenshots/osd-volume.png", "language-json",
    ]
    for name, page in pages.items():
        for needle in forbidden_html:
            if needle in page.raw_source:
                fail(f"{name}: forbidden retired markup or asset reference: {needle}")
        if "\u2014" in page.raw_source:
            fail(f"{name}: em-dash found in page prose, title, metadata or caption")


def check_required_files() -> None:
    required = [
        "README.md",
        "docs.md",
        "assets/style.css",
        "assets/site.js",
        "assets/icons.svg",
        "assets/favicon.svg",
        "assets/obar-og.png",
        "assets/fonts/newsreader-latin-400.woff2",
        "assets/fonts/OFL.txt",
        "assets/screenshots/README.md",
        "assets/screenshots/manifest.json",
        "tools/export_docs.py",
        "tools/pages.py",
    ]
    required.extend(f"assets/screenshots/{name}" for name in SCREENSHOTS)
    for name in required:
        if not (ROOT / name).exists():
            fail(f"missing required file: {name}")
    removed = ["assets/fjord.svg", "assets/obar.mp4", "assets/obar.vtt", "assets/poster.webp", "anatomy.html", "opill.html"]
    for name in removed:
        if (ROOT / name).exists():
            fail(f"obsolete file must be removed: {name}")
    font = ROOT / "assets" / "fonts" / "newsreader-latin-400.woff2"
    if font.exists():
        size = font.stat().st_size
        if not (15000 <= size <= 40000):
            fail(f"fonts/newsreader-latin-400.woff2 size {size} is outside the expected ~22 KB range")
    ofl = ROOT / "assets" / "fonts" / "OFL.txt"
    if ofl.exists():
        source = ofl.read_text(encoding="utf-8")
        for needle in ("SIL Open Font License", "Version 1.1", "Newsreader", "Production Type"):
            if needle not in source:
                fail(f"fonts/OFL.txt: missing {needle!r}")
    og = ROOT / "assets" / "obar-og.png"
    if og.exists() and png_size(og) != (1200, 630):
        fail(f"assets/obar-og.png must be 1200x630, found {png_size(og)}")
    extra_fonts = sorted(p.name for p in (ROOT / "assets" / "fonts").glob("*")) if (ROOT / "assets" / "fonts").exists() else []
    if extra_fonts != ["OFL.txt", "newsreader-latin-400.woff2"]:
        fail(f"assets/fonts contains unexpected files: {extra_fonts}")


def check_docs_export() -> None:
    try:
        sys.path.insert(0, str(ROOT / "tools"))
        import export_docs
    except Exception as exc:
        fail(f"tools/export_docs.py cannot be imported: {exc}")
        return
    expected = export_docs.render_docs()
    docs_path = ROOT / "docs.md"
    if not docs_path.exists():
        fail("docs.md is missing")
        return
    current = docs_path.read_text(encoding="utf-8")
    if current != expected:
        fail("docs.md is stale; run python3 website/tools/export_docs.py")
    if "\u2014" in current:
        fail("docs.md: em-dash found in exported documentation")
    for _, label, _ in CANONICAL_PAGES:
        if f"# {label}" not in current and label not in ("Overview",):
            pass
    if "Blur and transparency moved" in current or "Battery and power moved" in current or "Extending Obar moved" in current:
        fail("docs.md must not include compatibility redirect pages")
    for match in re.finditer(r"\[[^\]]*\]\(([^)]+)\)", current):
        target = match.group(1)
        if target.startswith(("http://", "https://", "#")):
            continue
        if target.startswith("assets/"):
            if not (ROOT / target).exists():
                fail(f"docs.md: missing image asset {target}")
            continue
        if target.endswith(".html") or ".html#" in target:
            fail(f"docs.md: page-relative documentation link is not qualified: {target}")


def check_root_readme() -> None:
    readme = REPO_ROOT / "README.md"
    if not readme.exists():
        return
    source = readme.read_text(encoding="utf-8")
    for retired in ("website/blur.html", "website/battery-power.html", "website/extending.html", "website/anatomy.html", "website/opill.html"):
        if retired in source:
            fail(f"README.md still links to retired page {retired}")
    for canonical in ("website/index.html", "website/installation.html", "website/configuration.html",
                      "website/modules.html", "website/commands.html", "website/notifications-osd.html",
                      "website/troubleshooting.html", "website/contributing.html"):
        if canonical not in source:
            fail(f"README.md does not link to canonical page {canonical}")


def check_pages_em_dash() -> None:
    for path in sorted(ROOT.glob("*.html")) + [ROOT / "docs.md", ROOT / "assets" / "site.js", ROOT / "assets" / "style.css"]:
        if path.exists() and "\u2014" in path.read_text(encoding="utf-8"):
            if path.name not in {p.name for p in ROOT.glob("*.html")}:
                fail(f"{path.relative_to(ROOT)}: em-dash found")


def main() -> int:
    check_required_files()
    check_funding_config()
    pages = parse_pages()
    if not pages:
        fail("no HTML pages found")
    check_links(pages)
    check_navigation(pages)
    check_compat_pages(pages)
    check_overview(pages)
    check_figures(pages)
    check_code_examples(pages)
    check_manifest(pages)
    check_icons(pages)
    check_css_js(pages)
    check_forbidden_markup(pages)
    check_pages_em_dash()
    check_docs_export()
    check_root_readme()

    for message in warnings:
        print(f"warn: {message}")
    for message in errors:
        print(f"FAIL: {message}")

    if errors:
        print(f"\n{len(errors)} problem(s) across {len(pages)} page(s).")
        return 1

    print(
        f"OK: {len(pages)} pages, "
        f"{sum(len(p.ids) for p in pages.values())} ids, "
        f"{sum(len(p.links) for p in pages.values())} links, "
        f"{sum(len(p.uses) for p in pages.values())} icon uses, "
        f"{len(SCREENSHOTS)} screenshots."
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
