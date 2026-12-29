"""Piecewise map the film's original choreography to the edit in scenes.json."""

import html
import itertools
import json
from bisect import bisect_right
from pathlib import Path

BASE = Path(__file__).resolve().parent
PROJECT = json.loads((BASE / "scenes.json").read_text())
SCENES = PROJECT["scenes"]
FPS = 60
# Each scene's authored keyframes use this clock. Durations in JSON can change.
KEYS = {
    "intro": 0,
    "workspaces": 2.5,
    "labels": 5,
    "layout": 8.5,
    "media": 13.25,
    "cpu": 16,
    "memory": 17.5,
    "ai": 19,
    "disk": 22,
    "lazy": 27,
    "idle": 28.75,
    "timer": 31,
    "countdown": 33,
    "notices": 38,
    "center": 41.5,
    "picker": 43.5,
    "drag": 46.5,
    "volume": 48,
    "gallery": 49.5,
    "typing": 58,
    "fold": 60.25,
    "release": 62,
}
BY_ID = {s["id"]: s for s in SCENES}
if not PROJECT["alpha_announcement"]:
    BY_ID["release"].update(copy=[], caption="obar. [Music fades]")
DURATION = PROJECT["duration"]
EDIT = [s["start"] for s in SCENES] + [DURATION]
DESIGN = [*KEYS.values(), 64]
assert [s["id"] for s in SCENES] == list(KEYS)
assert EDIT[0] == 0 and all(
    b > a and abs(round(b * FPS) - b * FPS) < 1e-6 for a, b in itertools.pairwise(EDIT)
)
COPY = {s["id"]: s.get("copy", []) for s in SCENES}
GALLERY = BY_ID["gallery"]
DISK = BY_ID["disk"]
FIELDS = [json.dumps("~/" + name) for name in DISK["paths"]]
PREFIX = ", ".join(FIELDS[: DISK["initial"]])
SUFFIX = ", ".join(FIELDS)[len(PREFIX) :]


def keystrokes(scene, value):
    start, finish = BY_ID[scene]["type"]
    return [
        round((start + (finish - start) * i / (len(value) - 1)) * FPS) / FPS
        for i in range(len(value))
    ]


CONFIG_KEYS = keystrokes("disk", SUFFIX)
OUTRO_KEYS = keystrokes("typing", COPY["typing"][0])
clicks = [event for s in SCENES for event in s.get("clicks", [])]
typing = CONFIG_KEYS + [DISK["save"]] + BY_ID["timer"]["keys"] + OUTRO_KEYS


def remap(t, src=DESIGN, dst=EDIT):
    i = max(0, min(len(src) - 2, bisect_right(src, t) - 1))
    return dst[i] + (t - src[i]) * (dst[i + 1] - dst[i]) / (src[i + 1] - src[i])


def stamp(t):
    minutes, ms = divmod(round(t * 1000), 60000)
    return f"{minutes // 60:02}:{minutes % 60:02}:{ms // 1000:02}.{ms % 1000:03}"


def captions():
    lines = ["WEBVTT", ""]
    for scene, end in zip(SCENES, EDIT[1:]):
        entries = scene.get("captions")
        if entries is None:
            entries = [(KEYS[scene["id"]] + scene.get("delay", 0), scene["caption"])]
        starts = [remap(at) for at, _ in entries] + [end]
        pos = scene.get("position", "")
        for (at, until), (_, template) in zip(
            itertools.pairwise(starts), entries, strict=True
        ):
            assert scene["start"] <= at < until <= end
            lines.append(f"{stamp(at)} --> {stamp(until)} {pos}".rstrip())
            lines.extend([html.escape(template.format(*COPY[scene["id"]])), ""])
    return "\n".join(lines)
