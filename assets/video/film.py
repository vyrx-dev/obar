"""Skia compositor. Draw in design seconds, sample on the edit clock."""

import itertools
import subprocess as sp
from functools import lru_cache
from math import exp, pi, sin

import numpy as np
import skia as s
from PIL import Image

from backdrop import H, W
from cues import COPY, DESIGN, EDIT, FPS, GALLERY, PROJECT, clicks, remap
from native import WORK

ink = 0xFFFCF5
t = 0
c = None


def clamp(x):
    return min(1, max(0, x))


def mix(a, b, k):
    return a + (b - a) * k


def smooth(x):
    x = clamp(x)
    return x * x * x * (10 + x * (-15 + 6 * x))


def ease(a, b):
    return smooth((t - a) / (b - a))


def spring(x):
    x = clamp(x) * 8
    return (1 - (1 + x) * exp(-x)) / (1 - 9 * exp(-8))


def settle(a, d=0.55):
    return spring((t - a) / d)


def path(keys):
    x, y = keys[0][1:3]
    for key, next_key in itertools.pairwise(keys):
        if t < key[0]:
            break
        v = ease(key[0], next_key[0])
        x = mix(key[1], next_key[1], v)
        y = mix(key[2], next_key[2], v) + (
            next_key[3] if len(next_key) > 3 else 0
        ) * sin(v * pi)
    return x, y


def paint(col=ink, a=1):
    return s.Paint(Color=(round(255 * clamp(a)) << 24) | col, AntiAlias=True)


R = s.Rect.MakeXYWH


def rect(x, y, w, h, r=0, col=ink, a=1):
    if a > 0 and w > 0 and h > 0:
        c.drawRoundRect(R(x, y, w, h), r, r, paint(col, a))


def clip(x, y, w, h, r=0):
    c.clipRRect(s.RRect.MakeRectXY(R(x, y, w, h), r, r), doAntiAlias=True)


def begin(x=0, y=0, z=1):
    c.save()
    c.translate(x, y)
    c.scale(z, z)


def end():
    c.restore()


def layer(a):
    c.saveLayer(None, paint(0, a))


def face(pattern):
    filename, index = (
        sp.check_output(["fc-match", pattern, "-f", "%{file}\n%{index}"])
        .decode()
        .splitlines()
    )
    return s.Typeface.MakeFromFile(filename, int(index))


faces = {
    450: face("Inter:style=Regular"),
    600: face("Inter:style=SemiBold"),
    700: face("Inter:style=Bold"),
}


@lru_cache(None)
def font(sz, face):
    f = s.Font(faces[face], sz)
    f.setHinting(s.FontHinting.kNone)
    f.setSubpixel(True)
    f.setLinearMetrics(True)
    f.setEdging(s.Font.Edging.kAntiAlias)
    return f


def width(txt, sz, face=600, track=-0.026):
    f = font(sz, face)
    return f.measureText(txt) + (len(txt) - 1) * sz * track


def text(txt, x, y, sz, face=600, col=ink, a=1, track=-0.026, align=0.5):
    if a <= 0:
        return
    f = font(sz, face)
    x -= align * width(txt, sz, face, track)
    p = paint(col, a)
    if track == 0:
        c.drawString(txt, x, y, f, p)
        return
    for ch in txt:
        c.drawString(ch, x, y, f, p)
        x += f.measureText(ch) + track * sz


def sk(im):
    return s.Image.fromarray(
        np.array(im.convert("RGBA")), colorType=s.ColorType.kRGBA_8888_ColorType
    )


sample = s.SamplingOptions(s.CubicResampler.Mitchell())
lin = s.SamplingOptions(s.FilterMode.kLinear)


def img(im, x, y, w=None, h=None, a=1, fast=False):
    if a <= 0:
        return
    w = w if w is not None else im.width()
    h = h if h is not None else im.height() * w / im.width()
    c.drawImageRect(im, R(x, y, w, h), lin if fast else sample, paint(0, a))


def title(st, x, y, size, at, until=70, align=0.5, face=600, color=ink, dt=0.59):
    k = settle(at, dt)
    q = ease(until, until + 0.32)
    if k <= 0 or q >= 1:
        return
    begin()
    clip(0, y - size, 1920, size * 1.32)
    text(
        st,
        x,
        y + (1 - k) * size * 1.34 - q * size * 1.32,
        size,
        face,
        color,
        min(1, 3 * k, 2 * (1 - q)),
        -0.052 if size > 65 else -0.028,
        align,
    )
    end()


def pointer(x, y, a=1, z=1):
    if a <= 0:
        return
    down = max(
        [exp(-(((t - u - 0.027) / 0.046) ** 2)) for u, _ in clicks]
        + [0.98 if 50.25 < t < 51.5 or 11.5 < t < 12.5 or 13.25 < t < 14.25 else 0]
    )
    begin(x, y, z * (1 - 0.08 * down))
    p = s.Path()
    p.moveTo(0, 0)
    for pt in [(0, 33), (9, 25), (15, 39), (21, 36), (15, 23), (28, 23)]:
        p.lineTo(*pt)
    p.close()
    for col, sw, al in [(0x000000, 5, 0.23), (0xFFFFFF, 3.2, 1), (0x141414, 0, 1)]:
        pen = paint(col, al * a)
        pen.setStrokeJoin(s.Paint.kRound_Join)
        pen.setStrokeWidth(sw)
        pen.setStyle(s.Paint.kStrokeAndFill_Style)
        c.drawPath(p, pen)
    end()


def logo(y, size, at, until=70):
    word = COPY["intro"][0]
    x = 960 - width(word, size, 700, -0.057) / 2
    for j, ch in enumerate(word):
        k = settle(at + 0.055 * j, 0.66)
        q = ease(until + j * 0.03, until + 0.43 + j * 0.03)
        if k > 0 and q < 1:
            begin()
            clip(0, y - size * 0.86, 1920, size * 0.96)
            text(
                ch,
                x,
                y + size * 0.91 * (1 - k - q),
                size,
                700,
                ink,
                min(1, k * 3, (1 - q) * 3),
                0,
                0,
            )
            end()
        x += width(ch, size, 700, 0) - size * 0.057


def prepare(plates):
    global walls
    walls = {key: tuple(map(sk, pair)) for key, pair in plates.items()}


def wallpaper(blur=False):
    steps = PROJECT["walls"]
    base = steps[0][2]
    for start, finish, name in steps[1:]:
        if t <= start:
            break
        if t < finish:
            img(walls[base][blur], 0, 0, fast=True)
            img(walls[name][blur], 0, 0, a=ease(start, finish), fast=True)
            return
        base = name
    img(walls[base][blur], 0, 0, fast=True)


@lru_cache(24)
def asset(name):
    im = Image.open(WORK / "capture" / f"{name}.png").convert("RGBA")
    # The native dim surface already contains the 217/255 obsidian fill.
    # Extend it through transparent pixels before clipping the outer contour.
    pixels = np.array(im)
    pixels[pixels[:, :, 3] < 217] = [20, 20, 20, 217]
    if name.startswith(("notice", "osd")):
        # Inset the floating silhouette past its native perimeter stroke.
        pixels = pixels[4:-4, 4:-4].copy()
    return s.Image.fromarray(pixels, colorType=s.ColorType.kRGBA_8888_ColorType)


def panel(name, x, y, w, h, r, attached=False, alpha=1):
    if alpha <= 0:
        return
    begin()
    if alpha < 1:
        layer(alpha)
    if attached:
        c.clipRect(R(0, y, W, h))
        clip(x, y - r, w, h + r, r)
    else:
        clip(x, y, w, h, r)
    wallpaper(True)
    img(asset(name), x, y, w, h, fast=True)
    if alpha < 1:
        end()
    end()


def reveal(a, b, d=0.38):
    return settle(a, d) * (1 - ease(b, b + 0.26))


def card(name, k, center=960):
    if k <= 0:
        return
    im = asset(name)
    w, h = im.width() * 0.75, im.height() * 0.75
    x = round(min(W - w, max(0, center - w / 2)))
    # Unroll from the shared edge. Never translate the background sample.
    begin()
    c.clipRect(R(0, 42, W, H))
    panel(name, x, 42 - round(h * (1 - k)), w, h, 15, True)
    end()


def shade(x, y, r, a):
    if a <= 0:
        return
    p = paint(0, a)
    p.setShader(
        s.GradientShader.MakeRadial(
            (x, y), r, [0xFF090B09, 0xDC090B09, 0x00090B09], [0, 0.38, 1]
        )
    )
    c.drawRect(R(0, 0, W, H), p)


def opening():
    shade(960, 545, 880, 0.52 * (1 - ease(2.28, 3.14)))
    logo(563, 282, 0.08, 2.28)
    title(COPY["intro"][1], 960, 668, 52, 0.52, 2.22, face=450)


def mode():
    shade(960, 860, 460, 0.67 * reveal(5.85, 10.22))
    for i, (a, b) in enumerate([(5.97, 6.72), (7, 7.97), (8.25, 9.22), (9.5, 10.05)]):
        title(COPY["labels"][i if i < 3 else 1], 960, 878, 59, a, b, dt=0.37)


def layout():
    step = int(t >= 12.5) + int(t >= 14.25)
    name = (
        "drag0"
        if 11.78 < t < 12.5
        else "drag1" if 13.57 < t < 14.25 else f"lanes{step}"
    )
    card(name, reveal(10.5, 15))
    for a, b, word in [(11.5, 12.5, "clock"), (13.25, 14.25, "media")]:
        k = reveal(a, b - 0.18, 0.19)
        if k > 0:
            x, y = cursor()
            rect(x - 130, y - 26, 151, 52, 14, 0x141414, k * 0.96)
            text(word, x - 109, y + 6, 21, 600, ink, k, 0, 0)


def state():
    if t < 4:
        return "numbers"
    if t < 5.25:
        return "pills"
    if t < 5.5:
        return "move" + str(1 + int((t - 5.25) * 60))
    if t < 7:
        return "icons"
    if 8.25 <= t < 9.5:
        return "text"
    if t < 12.5:
        return "edit0"
    if t < 14.25:
        return "edit1"
    if t < 19.5:
        return "edit2"
    if t < 24.5:
        return "dev" + str(min(19, int((t - 19.5) * 4)))
    return "agent" + str(min(8, int((t - 24.5) * 2)))


def work():
    if t < 15.4:
        mode()
        layout()
    card(f"track{min(3,max(0,int(t-15.45)))}", reveal(15.75, 18.5))
    dev = min(19, max(0, int((t - 19.5) * 4)))
    ai = min(8, max(0, int((t - 24.5) * 2)))
    card(f"cpu{dev}", reveal(19.5, 21.72), 1414)
    card(f"ram{dev}", reveal(22, 24.22), 1500)
    card(f"plans{ai}", reveal(24.5, 28.72, 0.52), 1400)
    card("folders1", reveal(29, 31.25), 1671)
    k = reveal(24.5, 28.56)
    if k:
        shade(520, 768, 690, 0.53 * k)
        title(COPY["ai"][0], 108, 810, 76, 24.68, 28.52, 0)


def clock():
    i = int(t >= 33.25) + int(t >= 33.5)
    name = f"input{i}" if t < 34.5 else "timer" + str(min(4, int(t - 34.5)))
    card(name, reveal(32.5, 39.18), W)
    for j, start in enumerate([39.5, 40.2, 40.9]):
        k = reveal(start, 41.59 + 0.045 * j)
        if k:
            panel(
                "notice" + str(j),
                W - 374 + round((1 - k) * 72),
                64 + 119 * j,
                352,
                103,
                15,
                alpha=k,
            )
    card("center", reveal(42, 44.5), W)
    frame = sum(round(36 * clamp((t - u) / 0.6)) for u in (46.25, 48))
    card(f"pick{frame}", reveal(45.25, 49.5))


def showcase():
    osd = reveal(52, 53.53, 0.28)
    if osd:
        n = 42 + 4 * min(8, int((t - 52) / 0.082))
        panel(f"osd{n}", 724, 490 + round(24 * (1 - osd)), 472, 100, 18, alpha=osd)
    for beat, group in enumerate(GALLERY):
        for i, name in enumerate(group):
            a = 54.5 + 3.5 * beat + 0.105 * i
            k = reveal(a, a + 2.93, 0.55)
            if k:
                im = asset(name)
                w = [528, 552, 552][i] if not beat else [448, 530, 448][i]
                h = round(w * im.height() / im.width())
                x = 960 + (i - 1) * 606 - w / 2
                panel(name, x, round(510 - h / 2 + 60 * (1 - k)), w, h, 18, alpha=k)


def folded(k):
    # Reflow the live workspaces, song and status cluster as the bar contracts.
    width = round(mix(1920, 764, k))
    x = round((W - width) / 2)
    y = round(mix(H - 42, 399, k))
    height = round(mix(42, 62, k))
    begin()
    clip(x, y, width, height, round(k * 31))
    wallpaper(True)
    rect(x, y, width, height, 0, 0x141414, 217 / 255)
    z = height / 56
    bar = asset(state())

    def strip(a, b, left, alpha=1):
        if alpha <= 0:
            return
        begin()
        c.clipRect(R(left, y, (b - a) * z, height))
        wallpaper(True)
        img(bar, left - a * z, y, 2560 * z, height, fast=True)
        end()

    inset = round(14 * k)
    strip(0, 144, x + inset)
    strip(1160, 1400, 960 - 120 * z - 74 * k)
    right = x + width - inset
    strip(2280, 2560, right - 280 * z)
    if k < 0.46:
        begin()
        layer(1 - smooth(k / 0.46))
        strip(1810, 2280, right - 750 * z)
        end()
        end()
    end()


def bar():
    if t < 2.7:
        return
    if t >= 61.5:
        folded(ease(61.5, 63))
        return
    y = round(-42 * (1 - settle(2.72, 0.63)) + (H - 42) * ease(50.25, 51.5))
    panel(state(), 0, y, W, 42, 0)
    for at, prev in [
        (4, "numbers"),
        (7, "icons"),
        (8.25, "edit0"),
        (9.5, "text"),
        (12.5, "edit0"),
        (14.25, "edit1"),
    ]:
        if at <= t < at + 0.19:
            panel(prev, 0, y, W, 42, 0, alpha=1 - ease(at, at + 0.19))
    if 34.5 <= t < 39.5:
        rect(0, 39, round(W * (39.5 - t) / 5), 3, 0, 0xF5BA65)


def cursor():
    return path(
        [
            (3.2, 366, 258),
            (3.94, 38, 21, -37),
            (4.18, 38, 21),
            (5.17, 84, 21, 16),
            (5.36, 84, 21),
            (5.99, 687, 172, 64),
            (6.85, 1362, 22, -41),
            (7.05, 1362, 22),
            (7.35, 1320, 72, 4),
            (7.96, 1338, 23),
            (8.33, 1338, 23),
            (8.7, 1300, 81),
            (9.4, 1340, 23),
            (9.66, 1340, 23),
            (10.42, 1092, 22, 44),
            (10.64, 1092, 22),
            (11.4, 1046, 121, 16),
            (11.52, 1046, 121),
            (12.46, 1160, 466, 21),
            (12.66, 1160, 466),
            (13.19, 1268, 164, 12),
            (13.26, 1268, 164),
            (14.2, 958, 117, -15),
            (14.39, 958, 117),
            (14.95, 1090, 19, 8),
            (15.16, 1090, 19),
            (15.66, 943, 23, 18),
            (15.92, 943, 23),
            (16.58, 1005, 239, 20),
            (17.6, 1005, 239),
            (18.46, 951, 22, -8),
            (18.6, 951, 22),
            (19.42, 1403, 22, 63),
            (19.67, 1403, 22),
            (20.24, 1509, 175, 20),
            (21.29, 1509, 175),
            (21.93, 1497, 22),
            (22.18, 1497, 22),
            (22.72, 1632, 228, 12),
            (23.87, 1632, 228),
            (24.42, 1585, 21),
            (24.68, 1585, 21),
            (25.45, 1818, 365, 42),
            (28.32, 1818, 365),
            (28.95, 1668, 22),
            (29.14, 1668, 22),
            (29.63, 1849, 224),
            (30.6, 1849, 224),
            (31.2, 1668, 21),
            (31.44, 1668, 21),
            (32.41, 1876, 21, 75),
            (32.66, 1876, 21),
            (33.19, 1823, 96),
            (34.42, 1815, 139),
            (34.58, 1815, 139),
            (35.3, 1637, 307, 25),
            (41.15, 1640, 452),
            (41.91, 1878, 22, -48),
            (42.15, 1878, 22),
            (42.67, 1795, 287),
            (43.92, 1795, 287),
            (44.42, 1878, 22),
            (44.57, 1878, 22),
            (45.19, 1180, 22, 76),
            (45.34, 1180, 22),
            (46.17, 631, 202, -33),
            (46.45, 631, 202),
            (47.08, 696, 227),
            (47.93, 629, 202),
            (48.19, 629, 202),
            (48.7, 837, 232),
            (49.44, 1154, 20, -45),
            (50.25, 1154, 20),
            (51.5, 1108, 1058),
            (51.59, 1108, 1058),
            (52.08, 1358, 913),
        ]
    )


def mouse():
    a = reveal(3.2, 51.69)
    for start, finish in [(25.05, 28.12), (34.96, 41.09), (42.56, 43.68)]:
        a *= 1 - reveal(start, finish, 0.3)
    if a <= 0:
        return
    x, y = cursor()
    for at, kind in clicks:
        u = (t - at) / 0.37
        if 0 < u < 1:
            radius = 10 + 23 * (1 - (1 - u) ** 3)
            p = paint(0xFFDC99 if kind == "mid" else 0xFFFFFF, 0.82 * (1 - u) ** 2)
            p.setStyle(s.Paint.kStroke_Style)
            p.setStrokeWidth(2.4)
            c.drawCircle(*clickpos(at), radius, p)
    pointer(x, y, a, 0.78)


@lru_cache(None)
def clickpos(at):
    global t
    old = t
    t = at
    point = cursor()
    t = old
    return point


def seek(i):
    global t, c
    t = remap(i / FPS, EDIT, DESIGN)
    surf = s.Surface(W, H)
    c = surf.getCanvas()
    wallpaper()
    if t < 3.5:
        opening()
    if 3 < t < 32:
        work()
    if 32 <= t < 50:
        clock()
    if 52 <= t < 61.5:
        showcase()
    if t >= 61.45:
        shade(960, 570, 960, ease(61.45, 63) * 0.53)
        title(COPY["fold"][0], 960, 614, 72, 63, 65.08)
        title(COPY["release"][0], 960, 593, 86, 65.5)
        title(COPY["release"][1], 960, 684, 44, 65.75, face=450)
    bar()
    mouse()
    assert c.getSaveCount() == 1
    return surf.makeImageSnapshot()
