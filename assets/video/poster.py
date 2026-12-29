"""Full-resolution matching cover with a quiet center for the player controls."""

import film as f
from PIL import Image


def rgb(frame):
    return Image.fromarray(
        frame.toarray(colorType=f.s.ColorType.kRGBA_8888_ColorType)
    ).convert("RGB")


def poster(path):
    rgb(f.seek(round(f.remap(f.PROJECT["poster"]) * f.FPS))).save(
        path, quality=94, method=6
    )
