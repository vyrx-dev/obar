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
from html import unescape as html_unescape
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urlsplit

from pages import (
    BASE_URL,
    CANONICAL_PAGES,
    COMPAT_PAGES,
    DEMO_ASSETS,
    DOC_PAGES,
    FUNDING_URLS,
    LABEL_MODULE_IDS,
    MODULE_IDS,
    REQUIRED_FRAGMENTS,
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

ALLOWED_CODE_LANGS = {"bash", "toml", "kdl", "ini", "lua", "go", "udev", "nix", "plain"}
OBAR_TABLES = {
    "bar": {"position": "enum", "surface_opacity": "enum", "border_radius": "radius",
            "workspace_style": "enum", "tray_mode": "enum"},
    "overlays": {"notify_position": "overlay", "osd_position": "overlay"},
    "modules": {"left": "modules", "center": "modules", "right": "modules",
                "text": "text_modules", "labels": "label_modules", "hidden": "hidden_modules"},
    "media": {"player": "str", "compact": "bool"},
    "timer": {"progress": "bool"},
    "disk": {"paths": "paths"},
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
        self.title_text = ""
        self.title_buf: list[str] = []
        self.meta_description = ""
        self.h1 = 0
        self.has_main = False
        self.lang = ""
        self.has_css = False
        self.has_site_js = False
        self.external_assets: list[str] = []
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
        self.videos: list[dict[str, object]] = []
        self.tracks: list[dict[str, str]] = []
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
        if tag == "meta" and values.get("name", "").lower() == "description":
            self.meta_description = values.get("content", "").strip()
        if tag == "link" and values.get("rel") == "stylesheet":
            if values.get("href") == "assets/style.css":
                self.has_css = True
            elif str(values.get("href", "")).startswith(("http://", "https://", "//")):
                self.external_assets.append(values.get("href", ""))
        if tag == "script":
            src = values.get("src", "")
            if src == "assets/site.js":
                self.has_site_js = True
            elif src.startswith(("http://", "https://", "//")):
                self.external_assets.append(src)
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
            if str(values.get("src", "")).startswith(("http://", "https://", "//")):
                self.external_assets.append(values.get("src", ""))

        if tag == "video":
            self.videos.append({
                "line": self.line,
                "controls": "controls" in values,
                "playsinline": "playsinline" in values,
                "autoplay": "autoplay" in values,
                "preload": values.get("preload", ""),
                "poster": values.get("poster", ""),
                "src": values.get("src", ""),
                "width": values.get("width", ""),
                "height": values.get("height", ""),
                "aria_label": values.get("aria-label", ""),
            })
        if tag == "track":
            self.tracks.append({
                "line": self.line,
                "kind": values.get("kind", ""),
                "src": values.get("src", ""),
                "srclang": values.get("srclang", ""),
                "label": values.get("label", ""),
            })

        if tag == "figure":
            if element_id:
                self.figure_ids.append(element_id)
            if "diagram" in classes:
                self.diagram_figures.append(element_id or "")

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
        if tag == "video" and values.get("poster"):
            self.refs.append(("poster", values["poster"], self.line))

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
        if self.title:
            self.title_buf.append(data)
        if self.heading_level:
            self.heading_buf.append(data)
        if self.pre_depth and self.code_active:
            self.code_buf.append(data)
            return
        if self.code_head_level and len(self.attr_stack) >= self.code_head_level and not self.code_head_skip:
            self.code_head_buf.append(data)

    def handle_endtag(self, tag: str) -> None:
        line = self.getpos()[0]
        if tag == "title":
            self.title_text = re.sub(r"\s+", " ", "".join(self.title_buf)).strip()
            self.title = False
            self.title_buf = []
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
        if not page.title_text:
            fail(f"{path.name}: missing <title>")
        if page.h1 != 1:
            fail(f"{path.name}: expected exactly one <h1>, found {page.h1}")
        if not page.has_main:
            fail(f"{path.name}: missing <main>")
        if not page.has_css:
            fail(f"{path.name}: does not link assets/style.css")
        if not page.has_site_js:
            fail(f"{path.name}: does not include assets/site.js")
        if page.external_assets:
            fail(f"{path.name}: remote script, stylesheet or image request: {page.external_assets[0]}")
        for snippet in (
            'root.classList.add("js");',
            'localStorage.getItem("obar-wiki-theme")',
            'if (theme === "light" || theme === "dark")',
            'root.setAttribute("data-theme", theme);',
        ):
            if snippet not in source:
                fail(f"{path.name}: theme initialization is missing {snippet!r}")
        if "data-theme\",\"dark\"))" in source or 't==="dark")document' in source:
            fail(f"{path.name}: obsolete dark-only theme initialization remains")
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
    if len(CANONICAL_PAGES) != 11 or len(DOC_PAGES) != 10:
        fail(f"expected 11 canonical pages and a 10-page documentation pager, found {len(CANONICAL_PAGES)} and {len(DOC_PAGES)}")
    expected_groups: list[tuple[str, str]] = []
    current_group = None
    for name, label, group in CANONICAL_PAGES:
        if group != current_group:
            expected_groups.append(("group", group))
            current_group = group
        expected_groups.append(("link", label))
    for name, label, group in CANONICAL_PAGES:
        page = pages.get(name)
        if not page:
            continue
        if page.sidebar_links != canonical_names:
            fail(f"{name}: sidebar links do not match canonical order")
        if page.sidebar_current != [name]:
            fail(f"{name}: sidebar must mark only {name} with aria-current=\"page\"")
        nav_match = re.search(r'<nav class="side-nav"[^>]*>(.*?)</nav>', page.raw_source, flags=re.S)
        if not nav_match:
            fail(f"{name}: missing .side-nav")
        else:
            nav = nav_match.group(1)
            if "<details" in nav or "<summary" in nav:
                fail(f"{name}: sidebar must stay flat, without accordions")
            actual_groups: list[tuple[str, str]] = []
            for match in re.finditer(
                r'<p class="side-label">([^<]+)</p>|<a href="[^"]+"[^>]*><span>([^<]+)</span></a>',
                nav,
            ):
                if match.group(1) is not None:
                    actual_groups.append(("group", html_unescape(match.group(1)).strip()))
                else:
                    actual_groups.append(("link", html_unescape(match.group(2)).strip()))
            if actual_groups != expected_groups:
                fail(f"{name}: sidebar group and link order does not match the five canonical groups")
        footer_match = re.search(r'<footer class="site-footer">(.*?)</footer>', page.raw_source, flags=re.S)
        footer_html = footer_match.group(1) if footer_match else ""
        if (
            page.footer_links != ["https://heyamit.dev", "https://github.com/vyrx-dev/obar/blob/main/LICENSE"]
            or "Built by" not in footer_html
            or "https://heyamit.dev" not in footer_html
            or "MIT License" not in footer_html
        ):
            fail(f"{name}: footer must keep only Built by Amit and MIT License links")
        if page.topbar_actions[:2] != ["theme-toggle", "menu-toggle"]:
            fail(f"{name}: topbar action order must start with theme toggle then menu toggle")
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
        if name == "modules.html":
            individual = [href for href in page.toc_links if href.startswith("#module-")]
            if individual:
                fail(f"modules.html: module index and TOC duplicate individual module destinations: {individual}")


def check_required_fragments(pages: dict[str, Page]) -> None:
    if COMPAT_PAGES:
        fail("compatibility redirect routes must be folded into canonical pages")
    for name, fragments in REQUIRED_FRAGMENTS.items():
        page = pages.get(name)
        if not page:
            fail(f"required fragments reference missing page {name}")
            continue
        for fragment in fragments:
            if fragment not in page.ids:
                fail(f"{name}: missing required fragment #{fragment}")
    for name in [p[0] for p in CANONICAL_PAGES]:
        if name not in REQUIRED_FRAGMENTS:
            fail(f"{name}: no REQUIRED_FRAGMENTS entry")


def check_overview(pages: dict[str, Page]) -> None:
    page = pages.get("index.html")
    if not page:
        return
    source = page.raw_source
    expected_title = "obar · A Wayland bar for minimalists"
    expected_desc = "A native Wayland status bar written in Go. Drawn directly to Wayland with FreeType, without GTK, Qt or a web runtime."
    if page.title_text != expected_title:
        fail(f"index.html: title {page.title_text!r} does not match the Overview metadata")
    if page.meta_description != expected_desc:
        fail("index.html: meta description does not match the Overview metadata")
    h1_texts = [text for tag, text, _ in page.headings if tag == "h1"]
    if h1_texts != ["A Wayland bar for minimalists."]:
        fail(f"index.html: unexpected H1 text {h1_texts}")
    if "opill" in source.lower():
        fail("index.html: obsolete opill reference remains in Overview")
    required = [
        '<h1 id="hero-title">',
        "A Wayland bar",
        '<span class="thin">for minimalists.</span>',
        "<strong>obar</strong> is a standalone Wayland status bar written in Go.",
        "It draws directly to Wayland with FreeType, without GTK, Qt or a web runtime.",
        'class="hero-link" href="modules.html#anatomy"',
        "Explore modules",
        "Hide CPU, memory and disk, then close their menus.",
        "24.06 MiB",
        "20 MiB",
        "Early alpha · 0.1.0",
        "No new features are planned.",
        "https://github.com/vyrx-dev/obar/discussions/categories/ideas",
        '<h2 id="supporters-title">Support obar</h2>',
        "If something feels confusing, slow or broken, I’d love to hear about it.",
        "Thanks for giving obar a little space on your desktop. :)",
        '<button class="text-link" type="button" data-sponsor-open>Other ways to help</button>',
    ]
    for needle in required:
        if needle not in source:
            fail(f"index.html: missing overview content: {needle}")
    if 'class="btn primary"' in source or "Install obar" in source:
        fail("index.html: overview must not include a distracting Install button")
    if source.count('class="hero-link"') != 1:
        fail("index.html: overview must have exactly one Explore modules link")
    main = source.split('<main class="content" id="main">', 1)[-1].split("</main>", 1)[0]
    if re.search(r'class="btn(?:\s|")', main):
        fail("index.html: overview main must not include button CTAs")
    if "assets/screenshots/" in source:
        fail("index.html: Overview must not show PNG screenshots or a screenshot showcase")
    if 'class="diagram"' in source or "<svg viewBox" in source:
        fail("index.html: Overview must not include a technical diagram")
    if page.videos and len(page.videos) == 1:
        video = page.videos[0]
        expectations = {
            "controls": True,
            "playsinline": True,
            "autoplay": False,
            "preload": "metadata",
            "poster": "assets/poster.webp",
            "src": "assets/obar.mp4",
            "width": "1920",
            "height": "1080",
            "aria_label": "obar walkthrough",
        }
        for key, wanted in expectations.items():
            if video.get(key) != wanted:
                fail(f"index.html: video {key}={video.get(key)!r}, want {wanted!r}")
    else:
        fail(f"index.html: overview needs exactly one walkthrough video, found {len(page.videos)}")
    if len(page.tracks) != 1:
        fail(f"index.html: walkthrough needs exactly one caption track, found {len(page.tracks)}")
    else:
        track = page.tracks[0]
        for key, wanted in {
            "kind": "captions",
            "src": "assets/obar.vtt",
            "srclang": "en",
            "label": "English",
        }.items():
            if track.get(key) != wanted:
                fail(f"index.html: caption track {key}={track.get(key)!r}, want {wanted!r}")
    if '<a href="assets/obar.mp4">Watch the walkthrough</a>' not in source:
        fail("index.html: video needs its fallback link")
    if "59 second" in source or "59-second" in source:
        fail("index.html: remove runtime-duration fluff from walkthrough caption")
    for needle in (
        'id="demo" class="walkthrough"',
        "One native Wayland binary with a",
        'href="configuration.html#layout-editor"',
        "built-in layout editor",
    ):
        if needle not in source:
            fail(f"index.html: missing walkthrough markup or caption: {needle}")
    markers = [
        '<header class="overview-head">',
        '<figure id="demo" class="walkthrough">',
        '<section id="resources"',
        '<section id="planned"',
        '<section id="supporters"',
    ]
    positions = [source.find(marker) for marker in markers]
    if any(pos < 0 for pos in positions) or positions != sorted(positions):
        fail("index.html: Overview sections are not in the specified order")
    h2_texts = [text for tag, text, _ in page.headings if tag == "h2"]
    if h2_texts != ["What stays running?", "Alpha testing", "Support obar"]:
        fail(f"index.html: unexpected Overview H2 order {h2_texts}")
    for asset, expected_hash in DEMO_ASSETS.items():
        path = ROOT / asset
        if not path.exists():
            fail(f"index.html: missing walkthrough asset {asset}")
        elif sha256_file(path) != expected_hash:
            fail(f"{asset}: SHA-256 does not match the checked-in walkthrough asset")
    css = (ROOT / "assets" / "style.css").read_text(encoding="utf-8")
    if "aspect-ratio: 16 / 9;" not in css or "width: min(100%, 760px);" not in css:
        fail("assets/style.css: walkthrough video needs 16:9 presentation at max 760px")


def figure_block(source: str, figure_id: str) -> str:
    match = re.search(
        rf'<figure\b[^>]*\bid="{re.escape(figure_id)}"[^>]*>.*?</figure>',
        source,
        flags=re.S,
    )
    return match.group(0) if match else ""


def annotation_entries(block: str, axis: str) -> list[tuple[str, float]]:
    dl = re.search(r'<dl class="pond-(?:notes|columns)">(.*?)</dl>', block, flags=re.S)
    if not dl:
        return []
    entries: list[tuple[str, float]] = []
    for div in re.finditer(r"<div\b([^>]*)>(.*?)</div>", dl.group(1), flags=re.S):
        attrs, inner = div.group(1), div.group(2)
        coord = re.search(rf"--{axis}:\s*([0-9]+(?:\.[0-9]+)?)%", attrs)
        dt = re.search(r"<dt[^>]*>(.*?)</dt>", inner, flags=re.S)
        if not coord or not dt:
            continue
        label = html_unescape(re.sub(r"<[^>]+>", "", dt.group(1))).strip()
        entries.append((label, round(float(coord.group(1)), 2)))
    return entries


def check_figures(pages: dict[str, Page]) -> None:
    diagram_count = sum(len(p.diagram_figures) for p in pages.values())
    if diagram_count != 3:
        fail(f"expected exactly 3 hand-drawn technical diagrams, found {diagram_count}")
    expected_diagrams = {
        "configuration.html": ("placement-diagram", ["0 0 720 214", "0 0 280 400"]),
        "blur.html": ("translucency-diagram", ["0 0 720 230", "0 0 280 440"]),
        "contributing.html": ("lifecycle-diagram", ["0 0 720 240", "0 0 300 470"]),
    }
    for name, (figure_id, viewboxes) in expected_diagrams.items():
        page = pages.get(name)
        if not page:
            continue
        block = figure_block(page.raw_source, figure_id)
        if not block:
            fail(f"{name}: missing diagram figure #{figure_id}")
            continue
        for box in viewboxes:
            if f'viewBox="{box}"' not in block:
                fail(f"{name}: diagram #{figure_id} missing viewBox {box}")
        if 'class="diagram-alternative"' not in block:
            fail(f"{name}: diagram #{figure_id} needs a visible textual equivalent")
        if block.count("<title") < 1 or block.count("<desc") < 1:
            fail(f"{name}: diagram #{figure_id} needs accessible title and desc")
        if 'aria-labelledby="' not in block:
            fail(f"{name}: diagram #{figure_id} needs aria-labelledby")
    for name, page in pages.items():
        if page.diagram_figures and name not in expected_diagrams:
            fail(f"{name}: unexpected technical diagram")
        if page.diagram_figures:
            if page.raw_source.count('class="diagram-alternative"') != len(page.diagram_figures):
                fail(f"{name}: every diagram figure needs a textual equivalent")

    if "blur.html" in pages:
        blur_source = pages["blur.html"].raw_source
        if 'class="blur-region"' not in blur_source:
            fail("blur.html: translucency diagram needs the dashed sage blur region")

    annotation_rules = [
        ("modules.html", "anatomy-figure", "x", [("Workspaces", 4.49), ("Media", 50.0), ("System", 90.03)]),
        ("configuration.html", "layout-figure", "x", [("Left", 19.92), ("Center", 50.0), ("Right", 80.08)]),
        ("battery-power.html", "battery-popover-figure", "y",
         [("Charge", 24.3), ("Power mode", 53.27), ("Charge limit", 80.37)]),
        ("modules.html", "volume-figure", "y",
         [("Output", 27.78), ("Input", 27.78), ("Applications", 51.74)]),
        ("notifications-osd.html", "osd-figure", "y",
         [("Volume 60%", 20.29), ("Brightness 60%", 37.14), ("Muted volume 60%", 54.0),
          ("Volume 0%", 70.86), ("Amplified volume 200%", 87.71)]),
    ]
    for page_name, figure_id, axis, expected_pairs in annotation_rules:
        page = pages.get(page_name)
        if not page:
            continue
        block = figure_block(page.raw_source, figure_id)
        if not block:
            fail(f"{page_name}: missing annotated figure #{figure_id}")
            continue
        entries = annotation_entries(block, axis)

        def label_matches(text: str, label: str) -> bool:
            if text == label:
                return True
            return label in [part.strip() for part in text.split("/")]

        for label, expected_coord in expected_pairs:
            matches = [(text, coord) for text, coord in entries if label_matches(text, label)]
            if len(matches) != 1:
                fail(
                    f"{page_name}: #{figure_id} annotation label {label!r} must be paired with "
                    f"{axis}={expected_coord}, found {matches or 'none'}"
                )
            elif abs(matches[0][1] - expected_coord) > 0.02:
                fail(
                    f"{page_name}: #{figure_id} annotation {label!r} is paired with "
                    f"{axis}={matches[0][1]}, want {expected_coord}"
                )
        for text, coord in entries:
            if not any(label_matches(text, label) for label, _ in expected_pairs):
                fail(f"{page_name}: #{figure_id} has unexpected annotation label {text!r} at {axis}={coord}")
        leader_coords: list[float] = []
        for tag in re.finditer(r'<span\b[^>]*\bclass="[^"]*\bpond-leader\b[^"]*"[^>]*>', block):
            coord_match = re.search(r"--y:\s*([0-9]+(?:\.[0-9]+)?)%", tag.group(0))
            if not coord_match:
                fail(f"{page_name}: #{figure_id} .pond-leader is missing its --y coordinate")
                continue
            leader_coords.append(round(float(coord_match.group(1)), 2))
        note_coords: list[float] = []
        for tag in re.finditer(r'<div\b[^>]*\bclass="[^"]*\bpond-note\b[^"]*"[^>]*>', block):
            coord_match = re.search(r"--y:\s*([0-9]+(?:\.[0-9]+)?)%", tag.group(0))
            if not coord_match:
                fail(f"{page_name}: #{figure_id} .pond-note is missing its --y coordinate")
                continue
            note_coords.append(round(float(coord_match.group(1)), 2))
        expected_leaders = (
            sorted({round(coord, 2) for _, coord in expected_pairs}) if axis == "y" else []
        )
        if sorted(leader_coords) != expected_leaders:
            fail(
                f"{page_name}: #{figure_id} .pond-leader coordinates {sorted(leader_coords)} "
                f"do not match expected annotations {expected_leaders}"
            )
        if sorted(note_coords) != expected_leaders:
            fail(
                f"{page_name}: #{figure_id} .pond-note coordinates {sorted(note_coords)} "
                f"do not match expected annotations {expected_leaders}"
            )
        if 'class="figure-scroll"' not in block and not re.search(r'class="[^"]*\bfigure-scroll\b', block):
            fail(f"{page_name}: #{figure_id} needs a local keyboard-focusable .figure-scroll region")
        if 'role="region"' not in block or 'aria-label="' not in block:
            fail(f"{page_name}: #{figure_id} scroll region needs role=region and an aria-label")

    for name, page in pages.items():
        for figure_id in page.figure_ids:
            if not figure_id:
                fail(f"{name}: annotated figure is missing an id")
    ids = [fid for p in pages.values() for fid in p.figure_ids if fid]
    if len(ids) != len(set(ids)):
        fail("figure ids are not unique across pages")

    expected_shots_by_page = {
        "modules.html": {
            "bar.png", "bar-left.png", "bar-center.png", "bar-right.png",
            "menu-media.png", "menu-wifi.png", "menu-volume.png",
            "hero-battery.png", "hero-battery-mobile.png",
        },
        "configuration.html": {"menu-layout.png"},
        "notifications-osd.html": {"notification-strip.png", "osd-states.png"},
        "battery-power.html": {"menu-battery.png"},
    }
    seen_shots: dict[str, int] = {}
    for name, page in pages.items():
        actual = {
            Path(img["src"]).name
            for img in page.imgs
            if img["src"].startswith("assets/screenshots/")
        }
        expected = expected_shots_by_page.get(name, set())
        if actual != expected:
            fail(f"{name}: screenshot placement {sorted(actual)} does not match {sorted(expected)}")
        for img in page.imgs:
            if img["src"].startswith("assets/screenshots/"):
                shot = Path(img["src"]).name
                seen_shots[shot] = seen_shots.get(shot, 0) + 1
    for shot in SCREENSHOTS:
        if seen_shots.get(shot, 0) != 1:
            fail(f"{shot}: expected exactly one reference in canonical HTML, found {seen_shots.get(shot, 0)}")
    for shot, count in seen_shots.items():
        if shot not in SCREENSHOTS:
            fail(f"unexpected screenshot reference {shot}")

    if "notifications-osd.html" in pages:
        source = pages["notifications-osd.html"].raw_source
        intro = source.find('<h3 id="toast-behavior">')
        figure = source.find('id="toast-figure"')
        if intro < 0 or figure < 0 or figure < intro:
            fail("notifications-osd.html: notification strip figure must follow the toast behavior introduction")
        osd_block = figure_block(source, "osd-figure")
        for needle in ("Five comparison states", "Only one OSD appears at a time"):
            if needle not in osd_block:
                fail(f"notifications-osd.html: OSD figure must state {needle!r}")
        for label in ("Volume 60%", "Brightness 60%", "Muted volume 60%", "Volume 0%", "Amplified volume 200%"):
            if label not in osd_block:
                fail(f"notifications-osd.html: OSD annotation missing {label!r}")

    for name, page in pages.items():
        for match in re.finditer(r'<figure\b[^>]*>(.*?)</figure>', page.raw_source, flags=re.S):
            block = match.group(1)
            if "assets/screenshots/" not in block:
                continue
            if not re.search(r'class="[^"]*\bfigure-scroll\b', block):
                fail(f"{name}: screenshot figure missing .figure-scroll")
            elif 'tabindex="0"' not in block or 'role="region"' not in block or 'aria-label="' not in block:
                fail(f"{name}: screenshot .figure-scroll needs tabindex, role=region and aria-label")
    if "modules.html" in pages:
        source = pages["modules.html"].raw_source
        if 'id="battery-profiles"' not in source or 'battery-power.html#profiles' not in source:
            fail("modules.html: battery cross-reference fragments must point to battery-power.html")
    if "battery-power.html" in pages:
        source = pages["battery-power.html"].raw_source
        for needle in (
            "Writable sysfs threshold",
            "UPower with a known hardware limit",
            "UPower with an unknown hardware limit",
            "Readable threshold without a writable backend",
            "Unsupported hardware",
            "60%, 80%, 100%",
            "does not set a fixed boot charge limit",
        ):
            if needle not in source:
                fail(f"battery-power.html: missing required backend guidance {needle!r}")


def check_code_examples(pages: dict[str, Page]) -> None:
    for name, page in pages.items():
        for block in page.code_blocks:
            lang = str(block["lang"])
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
                if not isinstance(value, str) or value not in allowed_values:
                    fail(f"{where} has unsupported value {value!r}")
            elif kind == "overlay":
                if not isinstance(value, str) or value not in {"auto", "top", "bottom"}:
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
                if len(value) != len(set(value)):
                    fail(f"{where} contains duplicate module IDs")
            elif kind == "label_modules":
                if not isinstance(value, list) or not all(isinstance(v, str) for v in value):
                    fail(f"{where} must be an array of module IDs")
                    continue
                for module_id in value:
                    if module_id not in LABEL_MODULE_IDS:
                        fail(f"{where} contains unsupported label module {module_id!r}")
                if len(value) != len(set(value)):
                    fail(f"{where} contains duplicate module IDs")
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
        if table_name == "modules":
            seen_layout: set[str] = set()
            for col in ("left", "center", "right"):
                col_val = table.get(col)
                if not isinstance(col_val, list) or not all(isinstance(v, str) for v in col_val):
                    continue
                col_seen: set[str] = set()
                for module_id in col_val:
                    if module_id in col_seen:
                        continue
                    col_seen.add(module_id)
                    if module_id in seen_layout:
                        fail(f"{name}:{line}: modules.{col} duplicates {module_id!r} from another column")
                    seen_layout.add(module_id)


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


def jpeg_size(path: Path) -> tuple[int, int] | None:
    try:
        data = path.read_bytes()
    except OSError:
        return None
    if len(data) < 4 or data[:2] != b"\xff\xd8":
        return None
    offset = 2
    while offset + 4 <= len(data):
        if data[offset] != 0xFF:
            offset += 1
            continue
        marker = data[offset + 1]
        if marker in (0xD8, 0xD9, 0x01) or 0xD0 <= marker <= 0xD7:
            offset += 2
            continue
        length = int.from_bytes(data[offset + 2:offset + 4], "big")
        if length < 2:
            return None
        if marker in (0xC0, 0xC1, 0xC2, 0xC3, 0xC5, 0xC6, 0xC7, 0xC9, 0xCA, 0xCB, 0xCD, 0xCE, 0xCF):
            if offset + 9 > len(data):
                return None
            height = int.from_bytes(data[offset + 5:offset + 7], "big")
            width = int.from_bytes(data[offset + 7:offset + 9], "big")
            return int(width), int(height)
        offset += 2 + length
    return None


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
    composite = REPO_ROOT / "internal" / "websitecapture" / "composite.go"
    if composite.exists():
        match = re.search(r'SourceRevision\s*=\s*"([0-9a-f]{40})"', composite.read_text(encoding="utf-8"))
        if not match:
            fail("manifest.json: could not extract SourceRevision from internal/websitecapture/composite.go")
        elif revision != match.group(1):
            fail(f"manifest.json: source_revision {revision} does not match composite.go {match.group(1)}")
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
        "--page: #000000;",
        "--surface: #101010;",
        "--panel: #141414;",
        "--ink: #ededed;",
        "--secondary: #a3a3a3;",
        "--muted: #909090;",
        "--hairline: #262626;",
        "--hairline-soft: #1d1d1d;",
        "--accent: #7da680;",
        "--accent-ink: #a9c9ac;",
        "--accent-wash: rgba(125, 166, 128, 0.1);",
        "--focus: #a5c7a7;",
        "--leader: #858585;",
        "--code-bg: #0a0a0a;",
        "--code-head: #101010;",
        "--warning: #cca86e;",
        "--danger: #d88484;",
        "--row-hover: rgba(255, 255, 255, 0.04);",
        "--scrim: rgba(0, 0, 0, 0.72);",
        'html[data-theme="light"]',
        "--page: #ffffff;",
        "--surface: #f7f8f7;",
        "--panel: #ffffff;",
        "--ink: #141414;",
        "--secondary: #555b56;",
        "--muted: #626862;",
        "--hairline: #dce1dc;",
        "--accent: #2e6b40;",
        "--accent-ink: #245534;",
        "--focus: #365d40;",
        "--sage: var(--accent);",
        "--link: var(--accent-ink);",
        "--header-h: 64px;",
        "--measure: 760px;",
        "--tok-c: #999999;",
        "--tok-c: #626862;",
        "Inter, -apple-system, BlinkMacSystemFont",
        '"JetBrains Mono", ui-monospace',
        "grid-template-columns: 208px minmax(0, 1fr) 176px;",
        "max-width: 1320px;",
        "max-width: 1200px;",
        "container: content / inline-size;",
        "max-width: calc(var(--measure) + 80px);",
        "padding: 48px 40px 80px;",
        "border-left: 2px solid transparent;",
        "width: min(100%, 760px);",
        "aspect-ratio: 16 / 9;",
        "background: #141414;",
        "overflow-x: auto;",
        "overscroll-behavior-inline: contain;",
        "min-width: 0;",
        "margin: 28px 0;",
        "@container pond (max-width: 711px)",
        "@container content (max-width: 711px)",
        "@media (prefers-reduced-motion: reduce)",
        ".sponsor-modal",
        ".sponsor-dialog",
        "width: min(100%, 520px);",
        "border-radius: 10px;",
        "max-height: calc(100dvh - 32px);",
        "padding: 32px;",
        ".support-actions",
        ".support-coffee",
        ".coffee-link",
        ".support-alternatives",
        "140ms",
        ".sponsor-close",
    ]
    for needle in required_css:
        if needle.lower() not in css.lower():
            fail(f"assets/style.css: missing required token or rule {needle!r}")
    active_rule = re.search(
        r'\.side-nav a\[aria-current="page"\]\s*\{([^}]*)\}',
        css,
        flags=re.S,
    )
    if not active_rule:
        fail("assets/style.css: missing active sidebar navigation rule")
    else:
        body = active_rule.group(1)
        for needle in (
            "border-left-color: var(--accent);",
            "background: var(--accent-wash);",
            "color: var(--accent-ink);",
            "font-weight: 600;",
        ):
            if needle not in body:
                fail(f"assets/style.css: active sidebar rule missing {needle!r}")
    for needle in ("Newsreader", "@font-face", "fonts/", ".woff2", ".woff", "#f6f4ee", "#365d40"):
        if needle.lower() in css.lower():
            if needle == "#365d40":
                continue  # valid light-mode focus token
            fail(f"assets/style.css: obsolete serif/warm-paper token remains: {needle!r}")
    if re.search(r"\.figure-scroll\s+img\s*\{[^}]*max-width:\s*none", css, flags=re.S) is None:
        fail("assets/style.css: .figure-scroll img must disable max-width shrinking for 1:1 captures")
    if re.search(r"transform:\s*scale|zoom\s*:", css):
        fail("assets/style.css: screenshots must never be scaled down with CSS transforms")
    if re.search(r"overflow-x:\s*(?:hidden|clip)", css):
        fail("assets/style.css: page-level overflow clipping must not conceal layout defects")
    forbidden_css = [
        r"\.workbench\b", r"\.module-row\b", r"\.module-list\b", r"\.stage\b",
        r"\.stage-", r"\.mc-", r"\.preview", r"\.film\b", r"\.hero-grid\b",
        r"\.zed-hero\b", r"\.roadmap\b", r"\.placement\b", r"\.lane-sketch\b",
        r"\.screen\b", r"\.strip\b", r"\.note\b", r"\.card\b", r"\.grid\.two",
        r"\.toast-sample\b", r"\.level-sample\b", r"\.config-nav\b", r"\.glance\b",
        r"\.sponsor-prompt\b", r"\.sponsor-platform\b", r"\.sponsor-list\b",
        r"\.sponsor-kicker\b", r"\.sponsor-note\b", r"\.pill-figures\b",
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
    forbidden_js = [
        "sponsor-prompt", "obar-sponsor-dismissed", "obar-offered",
        "Maybe later", "offerSupport", "sponsorPrompt", "showSponsorPrompt",
        "hideSponsorPrompt", "sessionStorage", "pagehide",
        "data-stage", "data-preview", "data-tabs", "workbench", "mc-seg",
        "lane-sketch", "10000", "visibilitychange", "IntersectionObserver",
        "DOMContentLoaded", ".click()",
    ]
    for needle in forbidden_js:
        if needle in js:
            fail(f"assets/site.js: obsolete prompt or preview runtime remains: {needle}")
    if len(re.findall(r"\b(?:setTimeout|setInterval)\s*\(", js)) != 1:
        fail("assets/site.js: only the copy feedback timeout may exist; no sponsor auto-open timer is allowed")
    sponsor_references = list(re.finditer(r"\bopenSponsor\b", js))
    declarations = list(re.finditer(r"\bfunction\s+openSponsor\s*\([^)]*\)\s*\{", js))
    click_bindings = list(
        re.finditer(r'\baddEventListener\(\s*["\']click["\']\s*,\s*openSponsor\b', js)
    )
    allowed_sponsor_spans = [
        (match.start(), match.end()) for match in declarations + click_bindings
    ]
    if len(declarations) != 1:
        fail("assets/site.js: openSponsor must be declared exactly once with function openSponsor")
    if not click_bindings:
        fail("assets/site.js: openSponsor must be bound to an explicit click handler")
    for ref in sponsor_references:
        if not any(start <= ref.start() and ref.end() <= end for start, end in allowed_sponsor_spans):
            line = js.count("\n", 0, ref.start()) + 1
            fail(
                f"assets/site.js:{line}: openSponsor may only be declared and bound to explicit click handlers"
            )
    if js.count("sponsorModal.hidden = false") != 1:
        fail("assets/site.js: sponsor modal reveal must happen only inside openSponsor")
    sponsor_marker = "/* ---------------------------------------------------------- sponsorship */"
    if sponsor_marker not in js:
        fail("assets/site.js: missing sponsorship section marker")
    else:
        sponsor_js = js.split(sponsor_marker, 1)[1]
        for needle in (
            "setTimeout", "setInterval", "requestAnimationFrame",
            'addEventListener("scroll"', "addEventListener('scroll'",
            'addEventListener("wheel"', 'addEventListener("touchstart"',
            "localStorage", "sessionStorage", "visibilitychange",
            "IntersectionObserver", "pageshow", "DOMContentLoaded",
        ):
            if needle in sponsor_js:
                fail(f"assets/site.js: sponsorship must never auto-open from scroll, timers or storage: {needle!r}")
    sites = re.findall(r'url:\s*"(https://[^"]+)"', js)
    if sites != FUNDING_URLS:
        fail(f"assets/site.js: FUNDING destinations {sites} do not match FUNDING.yml")
    required_js = [
        "theme-toggle",
        'THEME_KEY = "obar-wiki-theme"',
        "isLightTheme",
        "inert = sidebarBlocked",
        "drawerFocusables",
        "insertBefore(xLink, insertRef)",
        "insertBefore(githubLink, xLink)",
        "insertBefore(sponsorButton, githubLink)",
        'aria-label", "Support obar"',
        "function headerOffset()",
        'behavior: "instant"',
        'setAttribute("aria-current", "location")',
        'role="dialog"',
        'aria-modal="true"',
        'id="sponsor-dialog"',
        'aria-labelledby="sponsor-title"',
        'tabindex="-1"',
        "There are many ways to support obar.",
        "Sharing an idea",
        "performance report",
        "Report a bug",
        "Improve the wiki and docs",
        "contributing.html#documentation",
        "support-coffee",
        "Buy me a coffee on Ko-fi",
        "ko-fi.com/vyrxx",
        "support-alternatives",
        "GitHub Sponsors",
        "Buy Me a Coffee",
        "PayPal",
        "sponsorFocusables",
        "sponsorLastFocus",
        "Close support dialog",
        "toml: {",
        "nix: {",
    ]
    for needle in required_js:
        if needle not in js:
            fail(f"assets/site.js: missing retained behavior marker {needle!r}")
    if 'aria-label", "Close sponsor dialog"' in js or "Close sponsor dialog" in js:
        fail("assets/site.js: support dialog close control must use the accessible label from v2")
    if js.find("Report a bug") > js.find("support-coffee") or js.find("Improve the wiki and docs") > js.find("support-coffee"):
        fail("assets/site.js: non-financial contribution links must come before financial support")
    if js.find("support-coffee") > js.find("Buy me a coffee on Ko-fi"):
        fail("assets/site.js: financial support must remain in the closing optional section")
    if "Sharing an idea, reporting a bug, sending a performance report" not in js or "You don't have to be a developer to contribute." not in js:
        fail("assets/site.js: support dialog copy is incomplete")
    if "It's entirely optional" not in js:
        fail("assets/site.js: financial support must be described as entirely optional")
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
    video_assets = ("<video", "obar.mp4", "obar.vtt", "poster.webp")
    forbidden_html = [
        "data-stage", "data-preview", "data-tabs", "class=\"workbench\"",
        "class=\"placement\"", "stage-card", "mc-head", "lane-sketch",
        "class=\"note", "class=\"card", "zed-hero", "class=\"roadmap",
        "fjord.svg", "assets/screenshots/osd-volume.png", "language-json",
        "sponsor-prompt", "obar-sponsor-dismissed", "obar-offered",
        "window.location.replace", "http-equiv=\"refresh\"", "compat-page",
        "class=\"config-nav\"", "data-layout", "simulated menu",
        "placement workbench",
    ]
    for name, page in pages.items():
        for needle in forbidden_html:
            if needle in page.raw_source:
                fail(f"{name}: forbidden retired markup or asset reference: {needle}")
        if "opill" in page.raw_source.lower():
            fail(f"{name}: retired opill reference found in page")
        if name != "index.html":
            for needle in video_assets:
                if needle in page.raw_source:
                    fail(f"{name}: walkthrough video assets are permitted only on index.html: {needle}")
        if "\u2014" in page.raw_source:
            fail(f"{name}: em-dash found in page prose, title, metadata or caption")
    # The walkthrough video is only allowed on Overview.
    index = pages.get("index.html")
    if index is not None:
        for needle in video_assets:
            if needle not in index.raw_source:
                fail(f"index.html: restored walkthrough asset reference missing: {needle}")


def check_commands_reference(pages: dict[str, Page]) -> None:
    modules = pages.get("modules.html")
    if modules:
        lowered = modules.raw_source.lower()
        if "weather" in lowered or "wx --" in lowered:
            fail("modules.html: hypothetical weather module must not appear in the shipped module reference")
    commands = pages.get("commands.html")
    if not commands:
        return
    source = commands.raw_source
    lowered = source.lower()
    if "weather" in lowered or "wx --" in lowered:
        fail("commands.html: hypothetical weather module must not appear in the shipped command reference")
    expected_menu_cards = {
        "ai": [],
        "battery": ["power"],
        "bluetooth": [],
        "calendar": ["clock"],
        "cpu": [],
        "disk": [],
        "github": [],
        "layout": [],
        "media": [],
        "memory": ["ram"],
        "notifications": ["history"],
        "timer": [],
        "updates": ["last-update", "nix"],
        "volume": ["audio"],
        "wallpaper": [],
        "wifi": [],
    }
    menu_section = re.search(r'<h3 id="open-menu">(.*?)(?=<h[234]\b)', source, flags=re.S)
    if not menu_section:
        fail("commands.html: missing #open-menu section")
    else:
        menu_table = re.search(r"<table>(.*?)</table>", menu_section.group(1), flags=re.S)
        if not menu_table:
            fail("commands.html: missing menu card catalogue table")
        else:
            parsed_rows: dict[str, list[str]] = {}
            for row in re.findall(r"<tr>(.*?)</tr>", menu_table.group(1), flags=re.S):
                codes = [html_unescape(code).strip() for code in re.findall(r"<code>(.*?)</code>", row, flags=re.S)]
                if not codes:
                    continue
                if codes[0] in parsed_rows:
                    fail(f"commands.html: duplicate menu card row {codes[0]!r}")
                    continue
                parsed_rows[codes[0]] = codes[1:]
            if len(parsed_rows) != len(expected_menu_cards):
                fail(
                    f"commands.html: expected exactly {len(expected_menu_cards)} menu card rows, "
                    f"found {len(parsed_rows)}"
                )
            if list(parsed_rows.keys()) != list(expected_menu_cards.keys()):
                fail(
                    "commands.html: menu card names or order do not match the catalogue: "
                    f"found {list(parsed_rows.keys())}"
                )
            for card, expected_aliases in expected_menu_cards.items():
                if parsed_rows.get(card) != expected_aliases:
                    fail(
                        f"commands.html: menu card {card!r} aliases {parsed_rows.get(card)} "
                        f"do not match row aliases {expected_aliases}"
                    )
            for card, aliases in parsed_rows.items():
                if card not in expected_menu_cards:
                    fail(f"commands.html: unexpected menu card row {card!r} with aliases {aliases}")
    for needle in (
        "obar --menu",
        "obar --bar toggle",
        "obar --notify dismiss-all",
        "obar --wall next",
        "obar --osd brightness 75",
        "no <code>--osd volume</code> command",
        "workspaces</code>, <code>recording</code> and <code>tray</code> do not have standalone cards",
    ):
        if needle not in source:
            fail(f"commands.html: missing required command reference detail: {needle!r}")
    malformed = [
        "configuration.html",
        "extending.html",
    ]
    for other in malformed:
        page = pages.get(other)
        if not page:
            continue
        if other == "configuration.html":
            for needle in (
                "no <code>transparent</code>, <code>opacity</code> or <code>blur</code> TOML keys",
                "no public <code>--reload</code> or <code>--quit</code> commands",
            ):
                if needle not in page.raw_source:
                    fail(f"configuration.html: missing reference safeguard {needle!r}")
        if other == "extending.html":
            for needle in (
                "ModuleID.String()",
                "settings.ModuleIDs",
                "do not maintain a separate string catalogue",
                "cardAction",
                "cardCommands",
                "cardActionForName",
                "openMenuByName",
                "cardDemand()",
                "moduleLifecycle.plan",
                "hypothetical",
            ):
                if needle not in page.raw_source:
                    fail(f"extending.html: missing required implementation detail {needle!r}")


def check_required_files() -> None:
    required = [
        "README.md",
        "docs.md",
        "assets/style.css",
        "assets/site.js",
        "assets/icons.svg",
        "assets/favicon.svg",
        "assets/obar.mp4",
        "assets/obar.vtt",
        "assets/poster-og.jpg",
        "assets/poster.webp",
        "assets/screenshots/README.md",
        "assets/screenshots/manifest.json",
        "tools/export_docs.py",
        "tools/pages.py",
    ]
    required.extend(f"assets/screenshots/{name}" for name in SCREENSHOTS)
    for name in required:
        if not (ROOT / name).exists():
            fail(f"missing required file: {name}")
    removed = [
        "assets/fjord.svg",
        "assets/fonts/newsreader-latin-400.woff2",
        "assets/fonts/OFL.txt",
        "assets/fonts",
        "assets/screenshots/pill-expanded.png",
        "assets/screenshots/pill-media.png",
        "anatomy.html",
        "opill.html",
    ]
    for name in removed:
        if (ROOT / name).exists():
            fail(f"obsolete file must be removed: {name}")
    demo_sizes = {
        "assets/obar.mp4": 14769651,
        "assets/obar.vtt": 2123,
        "assets/poster.webp": 289214,
    }
    for asset, expected_hash in DEMO_ASSETS.items():
        path = ROOT / asset
        if not path.exists():
            continue
        if sha256_file(path) != expected_hash:
            fail(f"{asset}: SHA-256 does not match the checked-in walkthrough asset")
        if path.stat().st_size != demo_sizes[asset]:
            fail(f"{asset}: size {path.stat().st_size} does not match expected {demo_sizes[asset]}")
    og = ROOT / "assets" / "poster-og.jpg"
    if og.exists() and jpeg_size(og) != (1200, 630):
        fail(f"assets/poster-og.jpg must be 1200x630, found {jpeg_size(og)}")


def check_docs_export() -> None:
    try:
        sys.path.insert(0, str(ROOT / "tools"))
        import export_docs
    except Exception as exc:
        fail(f"tools/export_docs.py cannot be imported: {exc}")
        return
    if "eleven" not in (export_docs.__doc__ or "").lower():
        fail("tools/export_docs.py docstring must describe eleven canonical pages")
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
    if "Blur and transparency moved" in current or "Battery and power moved" in current or "Extending Obar moved" in current:
        fail("docs.md must not include compatibility redirect pages")
    overview_heading = "# A Wayland bar for minimalists."
    if len(re.findall(rf"^{re.escape(overview_heading)}$", current, flags=re.M)) != 1:
        fail("docs.md: Overview heading expected once")
    overview_match = re.search(rf"^{re.escape(overview_heading)}$", current, flags=re.M)
    last_pos = overview_match.start() if overview_match else -1
    for filename, label, _ in CANONICAL_PAGES:
        if filename == "index.html":
            continue
        heading = f"# {label}"
        matches = list(re.finditer(rf"^{re.escape(heading)}$", current, flags=re.M))
        if len(matches) != 1:
            fail(f"docs.md: page heading {heading!r} expected once, found {len(matches)}")
            continue
        pos = matches[0].start()
        if pos <= last_pos:
            fail(f"docs.md: canonical page {label!r} is out of order")
        last_pos = pos
    walkthrough = "[Watch the obar walkthrough](https://vyrx-dev.github.io/obar/assets/obar.mp4)"
    if current.count(walkthrough) != 1:
        fail(f"docs.md: walkthrough link expected once, found {current.count(walkthrough)}")
    if "[Watch the walkthrough]" in current or "assets/obar.mp4" in current.replace(walkthrough, ""):
        fail("docs.md: video fallback link must not be emitted twice")
    for needle in (
        "One native Wayland binary with a",
        "[built-in layout editor](https://vyrx-dev.github.io/obar/configuration.html#layout-editor)",
        "The compositor blurs the wallpaper inside a rounded region behind the bar and cards.",
        "Left, or top in the narrow diagram",
        "A visible module or open card creates backend demand on one shared backend.",
        "Charge",
        "Power mode",
        "Charge limit",
        "Output",
        "Input",
        "Applications",
        "```toml",
        "```bash",
        "```kdl",
        "```go",
    ):
        if needle not in current:
            fail(f"docs.md: missing exported content {needle!r}")
    for skipped in (
        "bar-left.png", "bar-center.png", "bar-right.png",
        "hero-battery-mobile.png", "scroll-hint", "View as Markdown",
        "On this page", "There are many ways to support obar",
        "Close support dialog", "role=\"dialog\"", "data-copy-label",
        "sponsor-prompt", "class=\"diagram-narrow\"",
    ):
        if skipped in current:
            fail(f"docs.md: responsive duplicate, navigation or UI control leaked into Markdown: {skipped!r}")
    image_targets = set(re.findall(r"!\[[^\]]*\]\((assets/screenshots/[^)]+)\)", current))
    expected_images = {
        "assets/screenshots/bar.png",
        "assets/screenshots/menu-media.png",
        "assets/screenshots/menu-wifi.png",
        "assets/screenshots/menu-volume.png",
        "assets/screenshots/hero-battery.png",
        "assets/screenshots/menu-layout.png",
        "assets/screenshots/notification-strip.png",
        "assets/screenshots/osd-states.png",
        "assets/screenshots/menu-battery.png",
    }
    if image_targets != expected_images:
        fail(f"docs.md: exported screenshot set {sorted(image_targets)} does not match wide captures")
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
    checklist = r"^- \[[ x]\] .+$"
    export = ROOT / "docs.md"
    exported = export.read_text(encoding="utf-8") if export.is_file() else ""
    overview = exported.split("## Support obar", 1)[0]
    tested = re.findall(checklist, overview, re.M)
    alpha_section = source.split("## Alpha testing", 1)[-1].split("## Contributing", 1)[0]
    if not tested or tested != re.findall(checklist, alpha_section, re.M):
        fail("Keep the alpha testing checklists in README.md and index.html in sync")
    install_doc = exported.split("## Package availability", 1)[-1].split("## Prebuilt packages", 1)[0]
    pkg_doc = re.findall(checklist, install_doc, re.M)
    pkg_readme = re.findall(
        checklist,
        source.split("### Package availability", 1)[-1].split("### Quick install", 1)[0],
        re.M,
    )
    if not pkg_doc or pkg_doc != pkg_readme:
        fail("Keep the package availability checklists in README.md and installation.html in sync")
    for retired in ("website/anatomy.html", "website/opill.html", "website/assets/fonts"):
        if retired in source:
            fail(f"README.md still links to retired path {retired}")
    if "sage accent progress fill" in source:
        fail("README.md still describes the retired sage OSD progress fill")


def check_pages_em_dash() -> None:
    paths = (
        sorted(ROOT.glob("*.html"))
        + [
            ROOT / "docs.md",
            ROOT / "assets" / "site.js",
            ROOT / "assets" / "style.css",
            ROOT / "README.md",
            ROOT / "assets" / "screenshots" / "README.md",
        ]
    )
    for path in paths:
        if not path.exists():
            continue
        text = path.read_text(encoding="utf-8")
        if "\u2014" in text:
            fail(f"{path.relative_to(ROOT)}: em-dash found")
        if path.suffix in {".md", ".html"} and "opill" in text.lower():
            fail(f"{path.relative_to(ROOT)}: retired opill reference found")


def main() -> int:
    check_required_files()
    check_funding_config()
    pages = parse_pages()
    if not pages:
        fail("no HTML pages found")
    check_links(pages)
    check_navigation(pages)
    check_required_fragments(pages)
    check_overview(pages)
    check_figures(pages)
    check_code_examples(pages)
    check_manifest(pages)
    check_icons(pages)
    check_css_js(pages)
    check_forbidden_markup(pages)
    check_commands_reference(pages)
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
