#!/usr/bin/env python3
"""Run inside nix develop. All inputs, including fontTools, follow flake.lock."""
import os
from pathlib import Path
import re
import unicodedata

from fontTools import subset
from fontTools.ttLib import TTFont

ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT / "internal/render/fonts"
LICENSES = ROOT / "LICENSES"


def source_icons():
    # Go rune and string literals can be UTF-8 or escaped. Some tables
    # (notably battery levels) use integer constants instead.
    icons = set()
    for tree in ("cmd", "internal"):
        for path in (ROOT / tree).rglob("*.go"):
            if path.name.endswith("_test.go"):
                continue
            text = path.read_text()
            values = set(map(ord, text))
            for token in re.findall(r"\\u[\da-fA-F]{4}|\\U[\da-fA-F]{8}|\b0[xX][\da-fA-F_]+\b", text):
                values.add(int(token[2:], 16))
            icons.update(v for v in values if v <= 0x10FFFF and unicodedata.category(chr(v)) == "Co")
    return icons


def build(font, family, style, points, licenses, extra_notice=""):
    options = subset.Options()
    # obar rasterizes individual glyphs with FreeType's autohinter.
    options.hinting = False
    options.drop_tables += ["GSUB", "GPOS", "GDEF", "PfEd"]
    cutter = subset.Subsetter(options)
    cutter.populate(unicodes=points)
    cutter.subset(font)
    ps = family.replace(" ", "") + "-" + style
    names = font["name"]
    names.names = [n for n in names.names if n.nameID in (0, 5)]
    ofl_marker = "-----------------------------------------------------------\nSIL OPEN FONT LICENSE Version 1.1"
    ofl_seen = False
    parts = []
    for f in licenses:
        text = (LICENSES / f).read_text()
        idx = text.find(ofl_marker)
        if idx != -1:
            if ofl_seen:
                text = text[:idx].rstrip() + "\n(See SIL Open Font License Version 1.1 text above.)\n"
            else:
                ofl_seen = True
        parts.append(text)
    if extra_notice:
        parts.append(extra_notice)
    license_text = "\n".join(parts)
    for key, value in {1: family, 2: style, 3: ps, 4: family + " " + style,
                       6: ps, 13: license_text}.items():
        names.setName(value, key, 3, 1, 0x409)
    path = OUT / (ps + ".ttf")
    font.save(path)
    print(f"{path.name}: {len(font.getBestCmap())} codepoints, {path.stat().st_size} bytes")


def main():
    OUT.mkdir(exist_ok=True)
    inter = Path(os.environ["OBAR_INTER_FONT_DIR"]) / "truetype/Inter.ttc"
    nerd = Path(os.environ["OBAR_NERD_FONT_DIR"])
    icons = source_icons()
    font = TTFont(next(nerd.rglob("CaskaydiaCoveNerdFont-SemiBold.ttf")), recalcTimestamp=False)
    missing = icons - font.getBestCmap().keys()
    if missing:
        raise ValueError(f"Missing icons: {sorted(map(hex, missing))}")
    # Embed the full SIL OFL 1.1 (once, preserving all upstream copyright headers),
    # MIT notices, full Apache 2.0 text, and Codicons CC BY 4.0 attribution.
    # Verbatim CC BY 4.0 legalcode ships in LICENSES/codicons.txt.
    codicons_notice = (
        "Codicons (U+EC81, U+EC82) — Copyright (c) Microsoft Corporation\n"
        "Source: https://github.com/microsoft/vscode-codicons (subsetted via CaskaydiaCove Nerd Font 3.5.0)\n"
        "Licensed under Creative Commons Attribution 4.0 International (CC BY 4.0): "
        "https://creativecommons.org/licenses/by/4.0/\n"
        "Full license text: LICENSES/codicons.txt\n"
    )
    build(font, "Obar Icons", "SemiBold", icons | set(range(0x2500, 0x2600)), [
        "CascadiaCode-OFL.txt", "NerdFonts.txt", "font-awesome.txt", "font-logos.txt",
        "materialdesign.txt", "Apache-2.0.txt", "octicons.txt",
    ], extra_notice=codicons_notice)
    text = set(range(0x20, 0x250)) | set(range(0x2000, 0x2800)) | {0x394, 0xFFFD}
    for index, style in [(0, "Regular"), (12, "SemiBold")]:
        font = TTFont(inter, fontNumber=index, recalcTimestamp=False)
        if font["name"].getDebugName(6) != "Inter-" + style:
            raise ValueError("Inter.ttc face order changed")
        build(font, "Obar Sans", style, text, ["Inter-OFL.txt"])


if __name__ == "__main__":
    main()
