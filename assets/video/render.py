"""Linux render entry point. Bounded shared-memory queue, ordered FFmpeg input."""

import argparse
import multiprocessing as mp
import os
import subprocess as sp
from pathlib import Path

import film
import numpy as np
from backdrop import H, W, plates
from cues import DURATION, FPS, captions
from native import ROOT, WORK, capture
from poster import poster, rgb


def frame(i):
    frames[i % len(frames)][:] = film.seek(i).toarray(
        colorType=film.s.ColorType.kBGRA_8888_ColorType
    )
    return i


def encode(path, workers, crf):
    global frames
    ctx = mp.get_context("fork")
    slots = workers * 2
    mem = ctx.RawArray("B", slots * W * H * 4)
    frames = np.frombuffer(mem, np.uint8).reshape(slots, H, W, 4)
    # Retain the converted frames for both rate-control passes.
    source = WORK / "frames.yuv"
    cmd = f"""ffmpeg -loglevel error -y -f rawvideo -pix_fmt bgra -s {W}x{H} -framerate {FPS} -i -
 -vf scale=in_range=full:out_range=tv:out_color_matrix=bt709,format=yuv420p
 -threads 4 -f rawvideo""".split()
    count = round(DURATION * FPS)
    with ctx.Pool(workers) as pool, sp.Popen([*cmd, source], stdin=sp.PIPE) as p:
        pending = {}
        for i in range(count + slots):
            if i >= slots:
                n = i - slots
                pending.pop(n).get()
                p.stdin.write(memoryview(frames[n % slots]))
                if n % 300 == 0:
                    print(n, "/", count, flush=True)
            if i < count:
                pending[i] = pool.apply_async(frame, (i,))
        p.stdin.close()
        if p.wait():
            raise RuntimeError("Frame conversion failed")
    encode_picture(source, path, crf)
    source.unlink()


def encode_picture(source, path, crf):
    cmd = f"""ffmpeg -loglevel error -y -f rawvideo -pix_fmt yuv420p -s {W}x{H} -framerate {FPS} -i""".split()
    opts = [
        "-c:v",
        "libx264",
        "-threads",
        "9",
        "-profile:v",
        "high",
        "-preset",
        "medium",
        "-g",
        "600",
        "-keyint_min",
        "60",
        "-colorspace",
        "bt709",
        "-color_primaries",
        "bt709",
        "-color_trc",
        "bt709",
        "-color_range",
        "tv",
    ]
    if crf is not None:
        sp.run([*cmd, source, *opts, "-crf", str(crf), path], check=True)
        return
    for n in ("1", "2"):
        print("x264 pass", n, flush=True)
        output = ["-f", "null", "-"] if n == "1" else [path]
        sp.run(
            [
                *cmd,
                source,
                *opts,
                "-b:v",
                "1620k",
                "-pass",
                n,
                "-passlogfile",
                WORK / "pass",
                *output,
            ],
            check=True,
        )


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--wallpapers", type=Path)
    ap.add_argument(
        "--nix", action="store_true", help="run native capture via nix develop"
    )
    ap.add_argument("--reuse-capture", action="store_true")
    ap.add_argument(
        "--still",
        nargs="+",
        type=float,
        help="render only these edit seconds into scratch",
    )
    ap.add_argument("--workers", type=int, default=min(5, os.cpu_count() or 1))
    ap.add_argument(
        "--crf", type=float, help="single-pass review instead of release bitrate"
    )
    ap.add_argument("--output", type=Path, default=ROOT / "website/assets")
    args = ap.parse_args()
    layers = plates(args.wallpapers)
    if not args.reuse_capture:
        capture(args.nix)
    film.prepare(layers)
    if args.still:
        for second in args.still:
            rgb(film.seek(round(second * FPS))).save(WORK / f"{second}.png")
        return
    video = WORK / "picture.mp4"
    encode(video, args.workers, args.crf)
    from mix import mixdown

    wav = WORK / "master.wav"
    mixdown(wav)
    out = args.output
    out.mkdir(exist_ok=True, parents=True)
    mux(video, wav, out)
    (out / "obar.vtt").write_text(captions())
    poster(out / "poster.webp")


def mux(video, wav, out):
    """Keep BT.709 metadata in both the AVC bitstream and MP4 container."""
    sp.run(
        [
            "ffmpeg",
            "-v",
            "error",
            "-y",
            "-i",
            video,
            "-i",
            wav,
            "-c:v",
            "copy",
            "-bsf:v",
            "h264_metadata=colour_primaries=1:transfer_characteristics=1:matrix_coefficients=1:video_full_range_flag=0",
            "-color_primaries",
            "bt709",
            "-color_trc",
            "bt709",
            "-colorspace",
            "bt709",
            "-c:a",
            "aac",
            "-b:a",
            "192k",
            "-movflags",
            "+faststart",
            "-metadata",
            "title=obar",
            out / "obar.mp4",
        ],
        check=True,
    )


if __name__ == "__main__":
    main()
