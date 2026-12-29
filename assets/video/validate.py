"""Check the actual delivered streams, extract a proof sheet and optionally pin the release."""

import argparse
import hashlib
import json
import re
import subprocess as sp
from pathlib import Path

from cues import DURATION, FPS, captions, remap
from native import ROOT
from PIL import Image, ImageDraw, ImageFont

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
    assert audio["profile"] == "LC"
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
        (1.5, "Opening"),
        (3.48, "Workspace pills"),
        (4.57, "Workspace four"),
        (5.6, "Icon"),
        (6.25, "Icon + label"),
        (7.25, "Text only"),
        (8.25, "Return to value"),
        (10.25, "Move Clock"),
        (11.85, "Center Media"),
        (12.75, "Layout saved"),
        (14.82, "Now Playing"),
        (16.73, "CPU"),
        (18.38, "Memory"),
        (20.8, "AI usage"),
        (22.65, "Two folders"),
        (23.18, "Open config.toml"),
        (24.65, "Typing paths"),
        (25.7, "Before save"),
        (25.75, "Saved • five folders"),
        (27.85, "Lazy loaded"),
        (29.88, "Idle memory"),
        (31.45, "Middle-click Clock"),
        (32.6, "Quick timer"),
        (33.52, "Countdown"),
        (34.37, "Follow the line"),
        (35.5, "Track left"),
        (36.72, "Approach zero"),
        (37.9, "Back at 1×"),
        (38.4, "Timer finished"),
        (39.75, "Notifications"),
        (40.7, "First timeout"),
        (41.18, "Last timeout"),
        (42.54, "Notification Center"),
        (44.36, "Aurora"),
        (45.83, "Solstice"),
        (47.25, "Curtain wipe"),
        (48, "Bottom bar"),
        (49, "Volume"),
        (50.1, "Audio Mixer"),
        (50.65, "Glide right"),
        (51.1, "Wi-Fi"),
        (52.1, "Bluetooth"),
        (52.65, "Glide down"),
        (53.1, "CPU"),
        (54.1, "Calendar"),
        (55.1, "Battery"),
        (56.4, "Pull back"),
        (57.46, "Six menus"),
        (59, "Typing"),
        (60, "Closing line"),
        (60.68, "Fold"),
        (61.35, "Dedication"),
        (62.33, "Letter rise"),
        (63.85, "End hold"),
    ]
    # One source pixel per output pixel. Stack full-width strips and pairs of details.
    rows = [
        [(6.25, (460, 0, 1420, 458)), (7.25, (460, 0, 1420, 458))],
        [(23.18, (0, 0, 1920, 590))],
        [(25.75, (0, 0, 1920, 590))],
        [(29.88, (0, 190, 1920, 880))],
        [(35.5, (0, 0, 1920, 168))],
        [
            (39.75, (1200, 620, 1820, 1080)),
            (40.7, (1200, 620, 1820, 1080)),
            (41.18, (1200, 620, 1820, 1080)),
        ],
        [(47.25, (0, 348, 1920, 742))],
        [(49, (0, 842, 1920, 1080))],
        [(57.46, (0, 0, 1920, 1080))],
        [(60, (0, 400, 1920, 678))],
        [(62.33, (0, 310, 1920, 757))],
        [(63.85, (0, 310, 1920, 757))],
    ]
    w, h = 512, 288
    font = ImageFont.truetype(
        sp.check_output(["fc-match", "Inter", "-f", "%{file}"]).decode(), 18
    )
    proof = Image.new("RGB", (w * 3, (h + 38) * ((len(shots) + 2) // 3)), "#111211")
    crops = {}
    y = 0
    for row in rows:
        x = 0
        for at, box in row:
            crops[at] = (box, (x, y + 38))
            x += box[2] - box[0]
        assert x <= 1920
        y += 38 + max(box[3] - box[1] for _, box in row)
    detail = Image.new("RGB", (1920, y), "#111211")
    # Decode once. Select by frame number so that the save frame is exact.
    indices = [round(remap(at) * FPS) for at, _ in shots]
    assert indices == sorted(set(indices))
    select = "+".join(f"eq(n,{i})" for i in indices)
    with sp.Popen(
        [
            "ffmpeg",
            "-v",
            "error",
            "-xerror",
            "-i",
            out / "obar.mp4",
            "-vf",
            f"select='{select}'",
            "-fps_mode",
            "passthrough",
            "-pix_fmt",
            "rgb24",
            "-f",
            "rawvideo",
            "-",
        ],
        stdout=sp.PIPE,
    ) as decoder:
        for i, (at, name) in enumerate(shots):
            frame = Image.frombytes(
                "RGB", (1920, 1080), decoder.stdout.read(1920 * 1080 * 3)
            )
            x, y = i % 3 * w, i // 3 * (h + 38)
            proof.paste(frame.resize((w, h), Image.Resampling.LANCZOS), (x, y))
            label = f"{indices[i] / FPS:05.2f}s    {name}"
            ImageDraw.Draw(proof).text(
                (x + 12, y + h + 7), label, font=font, fill="#f2f2ee"
            )
            if at in crops:
                box, (x, y) = crops.pop(at)
                detail.paste(frame.crop(box), (x, y))
                ImageDraw.Draw(detail).text(
                    (x + 12, y - 32), label, font=font, fill="#f2f2ee"
                )
        if decoder.wait():
            raise RuntimeError("Proof extraction failed")
    assert not crops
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
