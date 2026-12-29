"""Check the actual delivered streams, extract a proof sheet and optionally pin the release."""

import argparse
import hashlib
import io
import json
import re
import subprocess as sp
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

from cues import DURATION, FPS, captions, remap
from native import ROOT

SITE = ROOT / "website"
OUT = SITE / "assets"


def check(out):
    path = out / "obar.mp4"
    report = json.loads(
        sp.check_output(
            [
                "ffprobe",
                "-v",
                "error",
                "-show_entries",
                "stream=codec_name,profile,width,height,pix_fmt,color_space,color_primaries,color_transfer,color_range,r_frame_rate,nb_frames,channels,sample_rate,duration,bit_rate:format=duration,size,bit_rate",
                "-of",
                "json",
                path,
            ]
        )
    )
    print(json.dumps(report, indent=2))
    video, audio = report["streams"]
    assert (
        video["codec_name"],
        video["width"],
        video["height"],
        video["pix_fmt"],
        video["color_space"],
    ) == ("h264", 1920, 1080, "yuv420p", "bt709")
    assert video["profile"] == "High"
    assert video["color_primaries"] == video["color_transfer"] == "bt709"
    assert video["color_range"] == "tv"
    assert video["r_frame_rate"] == f"{FPS}/1" and int(video["nb_frames"]) == round(
        FPS * DURATION
    )
    assert (audio["codec_name"], audio["channels"], audio["sample_rate"]) == (
        "aac",
        2,
        "48000",
    )
    assert all(
        abs(float(stream["duration"]) - DURATION) < 0.025 for stream in (audio, video)
    )
    data = path.read_bytes()
    assert data.index(b"moov") < data.index(b"mdat")
    assert (out / "obar.vtt").read_text() == captions()
    with Image.open(out / "poster.webp") as im:
        assert im.size == (1920, 1080) and im.format == "WEBP"
        im.load()
    sp.run(
        ["ffmpeg", "-v", "error", "-xerror", "-i", path, "-f", "null", "-"], check=True
    )
    result = sp.run(
        [
            "ffmpeg",
            "-nostats",
            "-i",
            path,
            "-vn",
            "-af",
            "ebur128=peak=true",
            "-f",
            "null",
            "-",
        ],
        stderr=sp.PIPE,
        text=True,
        check=True,
    )
    summary = result.stderr.split("Summary:")[-1].split("[out#")[0]
    print(summary.strip())
    assert -14.15 < float(re.search(r"I:\s+([-\d.]+)", summary)[1]) < -13.85
    assert float(re.search(r"Peak:\s+([-\d.]+)", summary)[1]) <= -2


def sheet(out, target):
    shots = [
        (1.7, "Opening"),
        (3.9, "Workspaces"),
        (5.6, "Workspace four"),
        (6.65, "Icon"),
        (7.55, "Icon + label"),
        (8.95, "Text only"),
        (12.14, "Move Clock"),
        (13.8, "Center Media"),
        (14.82, "Layout saved"),
        (17.2, "Now playing"),
        (20.6, "CPU"),
        (23.35, "Memory"),
        (26.5, "AI usage"),
        (30, "Storage"),
        (34, "Quick timer"),
        (36.8, "Countdown"),
        (41.36, "Alerts"),
        (43.25, "Notification Center"),
        (45.95, "Aurora"),
        (47.5, "Solstice"),
        (49.3, "Meadow"),
        (50.9, "Drag"),
        (53.1, "Volume"),
        (54.28, "Clear desktop"),
        (56, "Connectivity"),
        (59.6, "Daily essentials"),
        (62.3, "Fold"),
        (64.2, "Dedication"),
        (67.5, "Release"),
        (68.95, "End hold"),
    ]
    w, h = 560, 315
    font = ImageFont.truetype(
        sp.check_output(["fc-match", "Inter", "-f", "%{file}"]).decode(), 18
    )
    proof = Image.new("RGB", (w * 3, (h + 38) * 10), "#101211")
    detail = Image.new("RGB", (1920, 2800), "#101211")
    # One source pixel per output pixel. The two gallery rows span the entire screen.
    crops = {
        3.9: ((0, 0, 1920, 132), (0, 42)),
        17.2: ((540, 0, 1380, 340), (32, 240)),
        26.5: ((966, 0, 1834, 1040), (1024, 240)),
        43.25: ((1080, 0, 1920, 510), (32, 686)),
        56: ((0, 296, 1920, 720), (0, 1330)),
        59.6: ((0, 292, 1920, 732), (0, 1802)),
        67.5: ((0, 300, 1920, 804), (0, 2290)),
    }
    for i, (at, name) in enumerate(shots):
        second = remap(at)
        buf = sp.check_output(
            [
                "ffmpeg",
                "-v",
                "error",
                "-ss",
                f"{second:.6f}",
                "-i",
                out / "obar.mp4",
                "-frames:v",
                "1",
                "-f",
                "image2pipe",
                "-c:v",
                "png",
                "-",
            ]
        )
        frame = Image.open(io.BytesIO(buf))
        x, y = i % 3 * w, i // 3 * (h + 38)
        proof.paste(frame.resize((w, h), Image.Resampling.LANCZOS), (x, y))
        label = f"{second:05.2f}s    {name}"
        ImageDraw.Draw(proof).text(
            (x + 12, y + h + 7), label, font=font, fill="#f9f3e7"
        )
        if at in crops:
            box, (x, y) = crops[at]
            detail.paste(frame.crop(box), (x, y))
            ImageDraw.Draw(detail).text(
                (x + 12, y - 33), label, font=font, fill="#f9f3e7"
            )
    target.mkdir(exist_ok=True, parents=True)
    proof.save(target / "qa-sheet.png")
    detail.save(target / "closeup-proof.png")


def pin():
    for file, pattern, value in [
        (
            "pages.py",
            r'"[a-f0-9]{64}"',
            lambda p: '"' + hashlib.sha256(p.read_bytes()).hexdigest() + '"',
        ),
        ("check.py", r"\d+", lambda p: str(p.stat().st_size)),
    ]:
        path = SITE / "tools" / file
        text = path.read_text()
        for name in ("obar.mp4", "obar.vtt", "poster.webp"):
            text, n = re.subn(
                r'("assets/' + re.escape(name) + r'":\s*)' + pattern,
                r"\g<1>" + value(OUT / name),
                text,
            )
            if n != 1:
                raise ValueError(f"Expected one pin for {name} in {file}")
        path.write_text(text)


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--output", type=Path, default=OUT)
    ap.add_argument("--proof-dir", type=Path)
    ap.add_argument(
        "--pin",
        action="store_true",
        help="refresh the website hashes and sizes after validation",
    )
    args = ap.parse_args()
    check(args.output)
    if args.proof_dir:
        sheet(args.output, args.proof_dir)
    if args.pin:
        if args.output.resolve() != OUT:
            ap.error("--pin requires the website assets")
        pin()
