#!/usr/bin/env python3
"""Export the eleven canonical website pages to website/docs.md.

Usage:
    python3 website/tools/export_docs.py          # write website/docs.md
    python3 website/tools/export_docs.py --check  # verify it is current
"""

from __future__ import annotations

import re
import sys
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import urlsplit

from pages import BASE_URL, CANONICAL_PAGES

ROOT = Path(__file__).resolve().parent.parent
DOCS_PATH = ROOT / "docs.md"
VOID = {
    "area", "base", "br", "col", "embed", "hr", "img", "input",
    "link", "meta", "param", "source", "track", "wbr",
}
SKIP_TAGS = {"script", "style", "nav", "button", "svg"}
SKIP_CLASSES = {"md-link", "md-skip", "code-head", "hero-narrow", "bar-details", "diagram-narrow", "scroll-hint"}


def qualify_url(href: str, page_name: str) -> str:
    href = href.strip()
    if not href:
        return href
    if href.lower().startswith(("http://", "https://", "mailto:", "tel:")):
        return href
    if href.startswith("#"):
        return BASE_URL + page_name + href
    split = urlsplit(href)
    if split.scheme or href.startswith("//"):
        return href
    path = split.path.lstrip("./")
    qualified = BASE_URL + path
    if split.fragment:
        qualified += "#" + split.fragment
    return qualified


class MarkdownExtractor(HTMLParser):
    def __init__(self, page_name: str) -> None:
        super().__init__(convert_charrefs=True)
        self.page_name = page_name
        self.blocks: list[str] = []
        self.in_main = False
        self.main_depth = 0
        self.skip_depth = 0
        self.pre_depth = 0
        self.pre_lang = ""
        self.pre_buffer: list[str] = []
        self.pending_pre_lang = ""
        self.buffers: list[list[str]] = []
        self.buffer_kinds: list[str] = []
        self.heading_level = 0
        self.heading_buffer: list[str] = []
        self.link_stack: list[str] = []
        self.link_standalone: list[bool] = []
        self.list_stack: list[dict[str, object]] = []
        self.li_buffer: list[str] = []
        self.li_depth = 0
        self.table_rows: list[list[str]] = []
        self.table_row: list[str] = []
        self.cell_buffer: list[str] = []
        self.dl_term = ""
        self.dl_items: list[str] = []
        self.dt_buffer: list[str] = []
        self.dd_buffer: list[str] = []
        self.video_depth = 0
        self.video_src = ""

    # ------------------------------------------------------------- helpers
    def emit(self, text: str) -> None:
        text = text.strip()
        if text:
            self.blocks.append(text)

    def current_inline(self) -> list[str]:
        if self.heading_level:
            return self.heading_buffer
        if self.li_depth:
            return self.li_buffer
        if self.buffer_kinds and self.buffer_kinds[-1] == "cell":
            return self.cell_buffer
        if self.buffer_kinds and self.buffer_kinds[-1] == "dt":
            return self.dt_buffer
        if self.buffer_kinds and self.buffer_kinds[-1] == "dd":
            return self.dd_buffer
        if self.buffers:
            return self.buffers[-1]
        return []

    # ------------------------------------------------------------- parser
    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        values = {key.lower(): (value or "") for key, value in attrs}
        classes = set(values.get("class", "").split())

        if tag == "main":
            if not self.in_main:
                self.in_main = True
                self.main_depth = 1
            return
        if not self.in_main:
            return
        if self.video_depth:
            if tag == "video":
                self.video_depth += 1
            return
        if self.skip_depth:
            if tag not in VOID:
                self.skip_depth += 1
            return
        if (tag in SKIP_TAGS and not (tag == "button" and "arch-trigger" in classes)) or (classes & SKIP_CLASSES):
            if tag not in VOID:
                self.skip_depth = 1
            return
        if tag == "video":
            self.video_depth = 1
            self.video_src = values.get("src", "").strip()
            return
        if tag == "input" and values.get("type") == "checkbox" and self.li_depth:
            self.li_buffer.append("[x] " if "checked" in values else "[ ] ")
            return

        if tag == "pre":
            self.pre_depth += 1
            self.pre_buffer = []
            self.pre_lang = self.pending_pre_lang or "plain"
            self.pending_pre_lang = ""
            return
        if self.pre_depth:
            if tag == "code":
                match = re.search(r"language-([a-z0-9]+)", values.get("class", ""))
                if match:
                    self.pre_lang = match.group(1)
            return

        if tag in ("h1", "h2", "h3", "h4"):
            self.heading_level = int(tag[1])
            self.heading_buffer = []
            return
        if tag in ("p", "figcaption", "summary"):
            self.buffers.append([])
            self.buffer_kinds.append("summary" if tag == "summary" else "p")
            return
        if tag == "code":
            self.current_inline().append("`")
            return
        if tag in ("strong", "b"):
            self.current_inline().append("**")
            return
        if tag == "a":
            standalone = (
                not self.heading_level
                and not self.li_depth
                and not self.buffers
                and not self.buffer_kinds
            )
            if standalone:
                self.buffers.append([])
                self.buffer_kinds.append("p")
            self.link_standalone.append(standalone)
            self.link_stack.append(qualify_url(values.get("href", ""), self.page_name))
            self.current_inline().append("[")
            return
        if tag == "img":
            alt = values.get("alt", "").strip()
            src = values.get("src", "").strip()
            self.emit(f"![{alt}]({src})")
            return
        if tag in ("ul", "ol"):
            self.list_stack.append({"ordered": tag == "ol", "index": 0})
            return
        if tag == "li":
            self.li_depth += 1
            self.li_buffer = []
            return
        if tag == "table":
            self.table_rows = []
            return
        if tag == "tr":
            self.table_row = []
            return
        if tag in ("th", "td"):
            self.cell_buffer = []
            self.buffer_kinds.append("cell")
            self.buffers.append(self.cell_buffer)
            return
        if tag == "dl":
            self.dl_items = []
            self.dl_term = ""
            return
        if tag == "dt":
            self.dt_buffer = []
            self.buffer_kinds.append("dt")
            self.buffers.append(self.dt_buffer)
            return
        if tag == "dd":
            self.dd_buffer = []
            self.buffer_kinds.append("dd")
            self.buffers.append(self.dd_buffer)
            return
        if tag == "hr":
            self.emit("---")
            return
        if tag == "br":
            self.current_inline().append(" ")

    def handle_startendtag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        self.handle_starttag(tag, attrs)
        if tag not in VOID:
            self.handle_endtag(tag)

    def handle_endtag(self, tag: str) -> None:
        if tag == "main":
            if self.in_main:
                self.main_depth -= 1
                if self.main_depth <= 0:
                    self.in_main = False
            return
        if not self.in_main:
            return
        if self.video_depth:
            if tag == "video":
                self.video_depth -= 1
                if self.video_depth == 0:
                    href = qualify_url(self.video_src, self.page_name)
                    if href:
                        self.emit(f"[Watch the obar walkthrough]({href})")
                    self.video_src = ""
            return
        if self.skip_depth:
            if tag not in VOID:
                self.skip_depth -= 1
            return

        if self.pre_depth:
            if tag == "pre":
                raw = "".join(self.pre_buffer).strip("\n")
                lang = self.pre_lang or "plain"
                self.emit(f"```{lang}\n{raw}\n```")
                self.pre_depth = 0
                self.pre_buffer = []
            return
        if tag in ("h1", "h2", "h3", "h4"):
            text = re.sub(r"\s+", " ", "".join(self.heading_buffer)).strip()
            if text:
                self.emit("#" * self.heading_level + " " + text)
            self.heading_level = 0
            self.heading_buffer = []
            return
        if tag in ("p", "figcaption", "summary"):
            if self.buffers:
                text = re.sub(r"\s+", " ", "".join(self.buffers[-1])).strip()
                kind = self.buffer_kinds[-1]
                self.buffers.pop()
                self.buffer_kinds.pop()
                if kind == "summary" and text:
                    self.emit("**" + text + "**")
                elif text:
                    self.emit(text)
            return
        if tag == "code":
            self.current_inline().append("`")
            return
        if tag in ("strong", "b"):
            self.current_inline().append("**")
            return
        if tag == "a":
            href = self.link_stack.pop() if self.link_stack else ""
            standalone = self.link_standalone.pop() if self.link_standalone else False
            if standalone and self.buffers:
                parts = self.buffers[-1]
                while parts and not parts[-1].strip():
                    parts.pop()
                if parts:
                    parts[-1] = parts[-1].rstrip()
                parts.append(f"]({href})")
                text = re.sub(r"\s+", " ", "".join(parts)).strip()
                text = re.sub(r"^\[\s+", "[", text)
                self.buffers.pop()
                self.buffer_kinds.pop()
                if text:
                    self.emit(text)
            else:
                parts = self.current_inline()
                if parts:
                    parts[-1] = parts[-1].rstrip()
                parts.append(f"]({href})")
            return
        if tag == "li":
            text = re.sub(r"\s+", " ", "".join(self.li_buffer)).strip()
            self.li_buffer = []
            self.li_depth = max(0, self.li_depth - 1)
            prefix = "- "
            if self.list_stack:
                top = self.list_stack[-1]
                if top["ordered"]:
                    top["index"] = int(top["index"]) + 1  # type: ignore[arg-type]
                    prefix = f"{top['index']}. "
            indent = "  " * max(0, len(self.list_stack) - 1)
            self.emit(indent + prefix + text)
            return
        if tag in ("ul", "ol"):
            if self.list_stack:
                self.list_stack.pop()
            return
        if tag in ("th", "td"):
            text = re.sub(r"\s+", " ", "".join(self.cell_buffer)).strip()
            self.cell_buffer = []
            if self.buffers and self.buffer_kinds and self.buffer_kinds[-1] == "cell":
                self.buffers.pop()
                self.buffer_kinds.pop()
            self.table_row.append(text.replace("|", "\\|"))
            return
        if tag == "tr":
            if self.table_row:
                self.table_rows.append(self.table_row)
            self.table_row = []
            return
        if tag == "table":
            if self.table_rows:
                header = self.table_rows[0]
                lines = [
                    "| " + " | ".join(header) + " |",
                    "| " + " | ".join(["---"] * len(header)) + " |",
                ]
                for row in self.table_rows[1:]:
                    cells = row + [""] * (len(header) - len(row))
                    lines.append("| " + " | ".join(cells[: len(header)]) + " |")
                self.emit("\n".join(lines))
            self.table_rows = []
            return
        if tag == "dt":
            text = re.sub(r"\s+", " ", "".join(self.dt_buffer)).strip()
            self.dt_buffer = []
            if self.buffers and self.buffer_kinds and self.buffer_kinds[-1] == "dt":
                self.buffers.pop()
                self.buffer_kinds.pop()
            self.dl_term = text
            return
        if tag == "dd":
            text = re.sub(r"\s+", " ", "".join(self.dd_buffer)).strip()
            self.dd_buffer = []
            if self.buffers and self.buffer_kinds and self.buffer_kinds[-1] == "dd":
                self.buffers.pop()
                self.buffer_kinds.pop()
            if self.dl_term:
                self.dl_items.append(f"- **{self.dl_term}:** {text}")
            else:
                self.dl_items.append(f"- {text}")
            self.dl_term = ""
            return
        if tag == "dl":
            if self.dl_items:
                self.emit("\n".join(self.dl_items))
            self.dl_items = []

    def handle_data(self, data: str) -> None:
        if not self.in_main or self.skip_depth or self.video_depth:
            return
        if self.pre_depth:
            self.pre_buffer.append(data)
            return
        if self.heading_level:
            self.heading_buffer.append(re.sub(r"[ \t\r\n]+", " ", data))
            return
        if self.buffer_kinds and self.buffer_kinds[-1] == "cell":
            self.cell_buffer.append(re.sub(r"[ \t\r\n]+", " ", data))
            return
        if self.buffer_kinds and self.buffer_kinds[-1] == "dt":
            self.dt_buffer.append(re.sub(r"[ \t\r\n]+", " ", data))
            return
        if self.buffer_kinds and self.buffer_kinds[-1] == "dd":
            self.dd_buffer.append(re.sub(r"[ \t\r\n]+", " ", data))
            return
        if self.buffers:
            self.buffers[-1].append(re.sub(r"[ \t\r\n]+", " ", data))
            return
        if self.li_depth:
            self.li_buffer.append(re.sub(r"[ \t\r\n]+", " ", data))
            return
        text = re.sub(r"[ \t\r\n]+", " ", data).strip()
        if text:
            self.emit(text)

    def result(self) -> str:
        return "\n\n".join(self.blocks).strip() + "\n"


def render_docs() -> str:
    parts: list[str] = []
    for filename, _, _ in CANONICAL_PAGES:
        source = (ROOT / filename).read_text(encoding="utf-8")
        parser = MarkdownExtractor(filename)
        parser.feed(source)
        parser.close()
        text = parser.result()
        if text.strip():
            parts.append(text.strip())
    return "\n\n".join(parts).rstrip() + "\n"


def main(argv: list[str]) -> int:
    expected = render_docs()
    if "--check" in argv:
        if not DOCS_PATH.exists():
            print("FAIL: website/docs.md is missing; run python3 website/tools/export_docs.py")
            return 1
        if DOCS_PATH.read_text(encoding="utf-8") != expected:
            print("FAIL: website/docs.md is out of date; run python3 website/tools/export_docs.py")
            return 1
        print("OK: website/docs.md is current.")
        return 0
    DOCS_PATH.write_text(expected, encoding="utf-8")
    print(f"Wrote {DOCS_PATH.relative_to(ROOT)} ({len(expected)} bytes).")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
