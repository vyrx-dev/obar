"""Piecewise map the film's original choreography to the edit in scenes.json."""

import html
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
    "workspaces": 3,
    "labels": 6,
    "layout": 10,
    "media": 15.5,
    "cpu": 19,
    "memory": 22,
    "ai": 24.5,
    "disk": 29,
    "timer": 32,
    "countdown": 34.5,
    "notices": 39.5,
    "center": 42,
    "picker": 45,
    "drag": 50,
    "volume": 52,
    "audio": 54.5,
    "daily": 58,
    "fold": 61.5,
    "release": 65.5,
}
DURATION = PROJECT["duration"]
EDIT = [s["start"] for s in SCENES] + [DURATION]
DESIGN = [*KEYS.values(), 69]
assert [s["id"] for s in SCENES] == list(KEYS)
assert EDIT[0] == 0 and all(
    b > a and abs(round(b * FPS) - b * FPS) < 1e-6 for a, b in zip(EDIT, EDIT[1:])
)
COPY = {s["id"]: s.get("copy", []) for s in SCENES}
GALLERY = [s["cards"] for s in SCENES if "cards" in s]
clicks = [event for s in SCENES for event in s.get("clicks", [])]
typing = [at for s in SCENES for at in s.get("keys", [])]


def remap(t, src=DESIGN, dst=EDIT):
    i = max(0, min(len(src) - 2, bisect_right(src, t) - 1))
    return dst[i] + (t - src[i]) * (dst[i + 1] - dst[i]) / (src[i + 1] - src[i])


def stamp(t):
    minutes, ms = divmod(round(t * 1000), 60000)
    return f"{minutes // 60:02}:{minutes % 60:02}:{ms // 1000:02}.{ms % 1000:03}"


def captions():
    lines = ["WEBVTT", ""]
    for scene, end in zip(SCENES, EDIT[1:]):
        at = remap(KEYS[scene["id"]] + scene.get("delay", 0))
        assert scene["start"] <= at < end
        pos = scene.get("position", "")
        lines.append(f"{stamp(at)} --> {stamp(end)} {pos}".rstrip())
        lines.extend([html.escape(scene["caption"].format(*COPY[scene["id"]])), ""])
    return "\n".join(lines)
