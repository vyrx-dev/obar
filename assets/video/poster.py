"""Full-resolution matching cover with a quiet center for the player controls."""

from PIL import Image

import film as f


def rgb(frame):
    return Image.fromarray(
        frame.toarray(colorType=f.s.ColorType.kRGBA_8888_ColorType)
    ).convert("RGB")


def poster(path):
    rgb(f.seek(round(1.7 * f.FPS))).save(path, quality=94, method=6)
