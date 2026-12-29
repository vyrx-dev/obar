"""Render deterministic UI layers through production Go code using a test overlay."""

import json
import os
import subprocess
from pathlib import Path

from cues import DISK

BASE = Path(__file__).resolve().parent
ROOT = BASE.parents[1]
WORK = Path(os.environ.get("TMPDIR", "/tmp")).resolve() / "obar-film"


def capture(nix=False):
    (WORK / "capture").mkdir(exist_ok=True, parents=True)
    paths = {
        "bar": "internal/bar/film_bar.go",
        "picker": "internal/menu/film_picker.go",
        "capture_test": "cmd/obar/film_capture_test.go",
        "fixture": "cmd/obar/film_fixture_test.go",
    }
    replacements = {
        str(ROOT / target): str(BASE / "native" / f"{name}.go.txt")
        for name, target in paths.items()
    }
    # Omit only the outer stroke. Keep the native panel fills and dividers.
    menu = ROOT / "internal/menu/menu.go"
    source = menu.read_text()
    start = source.index("func drawCardBorder(")
    body = source.index("{", start)
    end = source.index("\n}", body)
    borderless = WORK / "menu.go"
    borderless.write_text(source[: body + 1] + source[end:])
    replacements[str(menu)] = str(borderless)
    overlay = WORK / "overlay.json"
    overlay.write_text(json.dumps({"Replace": replacements}))
    env = dict(os.environ, OUT=str(WORK), TZ="UTC", TMPDIR=str(WORK))
    env.update(FILM_PATHS=json.dumps(DISK["paths"]), FILM_INITIAL=str(DISK["initial"]))
    for key in ("XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_RUNTIME_DIR"):
        folder = WORK / key
        folder.mkdir(mode=0o700, exist_ok=True)
        env[key] = str(folder)
    cmd = [
        "go",
        "test",
        "-overlay=" + str(overlay),
        "-count=1",
        "-tags",
        "websitecapture",
        "./cmd/obar",
        "-run",
        "^(TestFilm|TestAIUsageAntigravityHeaderUsesRobotGlyph)$",
    ]
    subprocess.run(
        (["nix", "develop", "--command"] if nix else []) + cmd,
        cwd=ROOT,
        env=env,
        check=True,
    )

    boxes = json.loads((WORK / "capture/boxes.json").read_text())
    for name, modules in boxes.items():
        if {key for key, (left, _) in modules.items() if left < 500} != {"workspaces"}:
            raise ValueError(f"Unexpected left section in {name}")
    for mode in ("edit0", "text"):
        for key, bounds in boxes["icons"].items():
            if key != "cpu" and bounds != boxes[mode][key]:
                raise ValueError(f"{key} moved during CPU label toggle")
    final = boxes["edit2"]
    if final["clock"][1] != 1280 or abs(sum(final["media"]) / 2 - 640) > 2:
        raise ValueError("Check Clock and Media placement after the layout edit")
