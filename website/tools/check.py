#!/usr/bin/env python3
"""Validate the OBAR static site: structure, links, fragments, IDs and icons.

Standard library only. Run from anywhere:

    python3 website/tools/check.py

Exits non-zero if any check fails.
"""

from __future__ import annotations

import json
import re
import shutil
import subprocess
import sys
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urlsplit

ROOT = Path(__file__).resolve().parent.parent
VOID = {
    "area",
    "base",
    "br",
    "col",
    "embed",
    "hr",
    "img",
    "input",
    "link",
    "meta",
    "param",
    "source",
    "track",
    "wbr",
}
SKIP_SCHEMES = ("http://", "https://", "mailto:", "tel:", "data:", "javascript:")
errors: list[str] = []
warnings: list[str] = []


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
        self.anchor_depth = 0
        self.tags: list[str] = []
        self.title = False
        self.h1 = 0
        self.has_main = False
        self.lang = ""
        self.has_css = False
        self.has_site_js = False
        self.line = 1
        self.json_block: list[str] | None = None

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        self.tags.append(tag)
        self.line = self.getpos()[0]
        values = {key.lower(): value for key, value in attrs}

        if tag == "a":
            if self.anchor_depth:
                fail(
                    f"{self.path.name}:{self.line}: nested <a> inside another <a>"
                )
            self.anchor_depth += 1

        if tag == "html":
            self.lang = values.get("lang") or ""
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

        if tag == "code" and "language-json" in (values.get("class") or "").split():
            self.json_block = []

        element_id = values.get("id")
        if element_id:
            self.ids.append(element_id)

        if tag == "a" and values.get("href") is not None:
            self.links.append((values["href"] or "", self.line))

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

    def handle_startendtag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        self.handle_starttag(tag, attrs)
        if tag == "a" and self.anchor_depth > 0:
            self.anchor_depth -= 1
        if self.stack and self.stack[-1][0] == tag:
            self.stack.pop()

    def handle_data(self, data: str) -> None:
        if self.json_block is not None:
            self.json_block.append(data)

    def handle_endtag(self, tag: str) -> None:
        line = self.getpos()[0]
        if tag == "code" and self.json_block is not None:
            try:
                json.loads("".join(self.json_block))
            except json.JSONDecodeError as exc:
                fail(f"{self.path.name}:{line}: invalid JSON example: {exc}")
            self.json_block = None
        if tag == "a" and self.anchor_depth > 0:
            self.anchor_depth -= 1
        if tag in VOID:
            return
        if not self.stack:
            fail(f"{self.path.name}:{line}: closing </{tag}> with no open tag")
            return
        if self.stack[-1][0] == tag:
            self.stack.pop()
            return
        # Tolerate optional end tags only when the tag exists further down.
        for index in range(len(self.stack) - 1, -1, -1):
            if self.stack[index][0] == tag:
                unclosed = [name for name, _ in self.stack[index + 1 :]]
                if unclosed:
                    fail(
                        f"{self.path.name}:{line}: closing </{tag}> leaves "
                        f"{', '.join(unclosed)} open"
                    )
                del self.stack[index:]
                return
        fail(f"{self.path.name}:{line}: closing </{tag}> was never opened")


def parse_pages() -> dict[str, Page]:
    pages: dict[str, Page] = {}
    for path in sorted(ROOT.glob("*.html")):
        source = path.read_text(encoding="utf-8")
        page = Page(path)
        try:
            page.feed(source)
            page.close()
        except Exception as exc:  # HTMLParser is forgiving; catch real breakage.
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

        page_ids = set(page.ids)
        for key, token, line in page.aria_refs:
            if token not in page_ids:
                fail(
                    f"{path.name}:{line}: {key}=\"{token}\" points to a missing id"
                )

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
                        fail(
                            f"{name}:{line}: fragment target {target_name} is not an HTML page"
                        )
                    elif fragment not in pages[target_name].ids:
                        fail(
                            f"{name}:{line}: missing fragment #{fragment} in {target_name}"
                        )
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


def check_icons(pages: dict[str, Page]) -> None:
    sprite = ROOT / "assets" / "icons.svg"
    if not sprite.exists():
        fail("assets/icons.svg is missing")
        return
    source = sprite.read_text(encoding="utf-8")
    symbols = set(re.findall(r'<symbol\s+id="([^"]+)"', source))
    if not symbols:
        fail("assets/icons.svg has no <symbol> definitions")
    for name, page in pages.items():
        for value, line in page.uses:
            if value.startswith(SKIP_SCHEMES):
                continue
            split = urlsplit(value)
            if split.path != "assets/icons.svg":
                warn(f"{name}:{line}: unexpected <use> path {value}")
                continue
            if split.fragment not in symbols:
                fail(
                    f"{name}:{line}: <use> references missing icon "
                    f"#{split.fragment}"
                )


def check_css(name: str) -> None:
    path = ROOT / "assets" / name
    if not path.exists():
        fail(f"assets/{name} is missing")
        return
    source = path.read_text(encoding="utf-8")
    # Strip comments and quoted strings before balancing braces.
    cleaned = re.sub(r"/\*.*?\*/", "", source, flags=re.S)
    cleaned = re.sub(r'"(?:\\.|[^"\\])*"', '""', cleaned)
    cleaned = re.sub(r"'(?:\\.|[^'\\])*'", "''", cleaned)
    if cleaned.count("{") != cleaned.count("}"):
        fail(
            f"assets/{name}: unbalanced braces "
            f"({cleaned.count('{')} open, {cleaned.count('}')} close)"
        )


def check_js() -> None:
    node = shutil.which("node")
    if not node:
        warn("node not found; skipped JavaScript syntax check")
        return
    for name in ("site.js", "builder.js"):
        path = ROOT / "assets" / name
        if not path.exists():
            fail(f"assets/{name} is missing")
            continue
        result = subprocess.run(
            [node, "--check", str(path)],
            capture_output=True,
            text=True,
        )
        if result.returncode != 0:
            fail(f"{path.name}: {result.stderr.strip()}")


def check_required_files() -> None:
    required = [
        "index.html",
        "installation.html",
        "configuration.html",
        "commands.html",
        "builder.html",
        "modules.html",
        "blur.html",
        "notifications-osd.html",
        "battery-power.html",
        "extending.html",
        "troubleshooting.html",
        "contributing.html",
        "README.md",
        "assets/style.css",
        "assets/fjord.svg",
        "assets/site.js",
        "assets/icons.svg",
        "assets/favicon.svg",
        "assets/obar-og.png",
        "assets/obar.mp4",
        "assets/obar.vtt",
        "assets/poster.webp",
        "assets/screenshots/README.md",
    ]
    for name in required:
        if not (ROOT / name).exists():
            fail(f"missing required file: {name}")


def main() -> int:
    check_required_files()
    pages = parse_pages()
    if not pages:
        fail("no HTML pages found")
    check_links(pages)
    check_icons(pages)
    check_css("style.css")
    check_css("builder.css")
    check_js()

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
        f"{sum(len(p.uses) for p in pages.values())} icon uses."
    )
    return 0


if __name__ == "__main__":
    sys.exit(main())
