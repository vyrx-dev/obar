"""Skia compositor. Draw in design seconds, sample on the edit clock."""

import itertools
import subprocess as sp
from bisect import bisect_right
from functools import lru_cache
from math import exp, pi, sin

import numpy as np
import skia as s
from backdrop import H, W
from cues import (
    BY_ID,
    CONFIG_KEYS,
    COPY,
    DESIGN,
    DISK,
    EDIT,
    FPS,
    GALLERY,
    KEYS,
    OUTRO_KEYS,
    PREFIX,
    PROJECT,
    SUFFIX,
    clicks,
    remap,
)
from native import WORK
from PIL import Image

# Gesture times drive both the rendered states and the sound transients.
TOGGLES = [at for at, _ in BY_ID["labels"]["clicks"]]
OPEN_LAYOUT, GRAB_CLOCK, DROP_CLOCK, GRAB_MEDIA, DROP_MEDIA, CLOSE_LAYOUT = (
    at for at, _ in BY_ID["layout"]["clicks"]
)
GRAB_BAR, DOCK_BAR = (at for at, _ in BY_ID["drag"]["clicks"])
START_TIMER = BY_ID["timer"]["clicks"][-1][0]
END_TIMER = KEYS["notices"]
ink = 0xF2F2EE
charcoal = 0x111211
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
    "mono": face("FiraCode Nerd Font Mono"),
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
        + [
            0.98
            if GRAB_BAR < t < DOCK_BAR
            or GRAB_CLOCK < t < DROP_CLOCK
            or GRAB_MEDIA < t < DROP_MEDIA
            else 0
        ]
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
    if GRAB_BAR < t < DOCK_BAR:
        img(walls["solstice"][blur], 0, 0, fast=True)
        begin()
        c.clipRect(R(0, 0, W, dock_y() + 28))
        img(walls[BY_ID["drag"]["wall"]][blur], 0, 0, fast=True)
        end()
        return
    steps = PROJECT["walls"]
    base = steps[0][2]
    for start, finish, name in steps[1:]:
        if t < start:
            break
        if t < finish:
            img(walls[base][blur], 0, 0, fast=True)
            img(walls[name][blur], 0, 0, a=ease(start, finish), fast=True)
            return
        base = name
    detail = not blur and camera()[2] > 1.35
    img(walls[base][2 if detail else blur], 0, 0, W, H, fast=True)


@lru_cache(24)
def asset(name):
    im = Image.open(WORK / "capture" / f"{name}.png").convert("RGBA")
    # The native dim surface already contains the 217/255 obsidian fill.
    # Extend it through transparent pixels before clipping the outer contour.
    pixels = np.array(im)
    pixels[pixels[:, :, 3] < 217] = [20, 20, 20, 217]
    # Preserve native ink and open the dark glass slightly to the light.
    alpha = pixels[:, :, 3]
    alpha[alpha < 225] -= 14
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
    elif r:
        clip(x, y, w, h, r)
    else:
        c.clipRect(R(x, y, w, h))
    wallpaper(True)
    img(asset(name), x, y, w, h, fast=True)
    if alpha < 1:
        end()
    end()


def reveal(a, b, d=0.38):
    return settle(a, d) * (1 - ease(b, b + 0.26))


def card(name, k, center=960, scale=0.75):
    if k <= 0:
        return
    im = asset(name)
    w, h = im.width() * scale, im.height() * scale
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
    shade(960, 545, 880, 0.52 * (1 - ease(1.95, 2.6)))
    logo(563, 282, 0.08, 1.95)
    title(COPY["intro"][1], 960, 668, 52, 0.45, 1.9, face=450)


def layout():
    step = int(t >= DROP_CLOCK) + int(t >= DROP_MEDIA)
    name = (
        "drag0"
        if GRAB_CLOCK + 0.28 < t < DROP_CLOCK
        else "drag1"
        if GRAB_MEDIA + 0.32 < t < DROP_MEDIA
        else f"lanes{step}"
    )
    card(name, reveal(OPEN_LAYOUT, CLOSE_LAYOUT))
    for a, b, word in [
        (GRAB_CLOCK, DROP_CLOCK, "clock"),
        (GRAB_MEDIA, DROP_MEDIA, "media"),
    ]:
        k = reveal(a, b - 0.18, 0.19)
        if k > 0:
            x, y = cursor()
            rect(x - 130, y - 26, 151, 52, 14, 0x141414, k * 0.96)
            text(word, x - 109, y + 6, 21, 600, ink, k, 0, 0)


def state():
    if t < 3.25:
        return "numbers"
    if t < 4.25:
        return "pills"
    if t < 4.5:
        return "move" + str(1 + int((t - 4.25) * FPS))
    if t < TOGGLES[0]:
        return "icons"
    if TOGGLES[1] <= t < TOGGLES[2]:
        return "text"
    if t < DROP_CLOCK:
        return "edit0"
    if t < DROP_MEDIA:
        return "edit1"
    if t < 16:
        return "edit2"
    if t < 19:
        return f"dev{int((t - 16) * 6)}"
    return f"agent{min(8, int((t - 19) * 3))}"


def editor():
    save = DISK["save"]
    card(
        "folders1" if t >= save else "folders0",
        reveal(DISK["clicks"][0][0], 26.75),
        1610,
        0.96,
    )
    k = reveal(22.75, 26.75, 0.48)
    if not k:
        return
    x, y = round(112 - 310 * (1 - k)), 224
    begin()
    layer(k)
    clip(x, y, 1130, 334, 24)
    wallpaper(True)
    rect(x, y, 1130, 334, 0, 0x141414, 203 / 255)
    text(DISK["file"], x + 48, y + 62, 26, "mono", ink, 0.78, 0, 0)
    rect(x + 48, y + 92, 1034, 1, 0, ink, 0.2)
    text("[disk]", x + 48, y + 157, 34, "mono", 0xEFB674, 1, 0, 0)
    value = PREFIX + SUFFIX[: bisect_right(CONFIG_KEYS, t)]
    # Soft-wrap at a comma, keeping the closing bracket in place as we type.
    cut = len(PREFIX) + 1
    rows = [value[:cut], value[cut:].lstrip()] if len(value) > cut else [value]
    for j, row in enumerate(rows):
        u, v = x + 48, y + 216 + j * 53
        if j == 0:
            text("paths = [", u, v, 32, "mono", ink, 1, 0, 0)
        u += width("paths = [", 32, "mono", 0)
        text(row, u, v, 32, "mono", 0xAED6B6, 1, 0, 0)
        if j == len(rows) - 1:
            u += width(row, 32, "mono", 0)
            text("]", u, v, 32, "mono", ink, 1, 0, 0)
            if t < save:
                rect(u - 2, v - 31, 3, 39, 1, 0xF4C276)
    if t >= save:
        text("Saved", x + 1082, y + 62, 26, "mono", 0xB0E3B7, 1, 0, 1)
    end()
    end()


def work():
    if t < 13.4:
        layout()
    card(
        f"track{min(3, max(0, int(t - 13.25)))}",
        reveal(*(at for at, _ in BY_ID["media"]["clicks"])),
    )
    dev = min(19, max(0, int((t - 16) * 6)))
    card(f"cpu{dev}", reveal(16, 17.25), 1485)
    card(f"ram{dev}", reveal(17.5, 18.75), 1572)
    k = reveal(19, 21.75)
    if k:
        card(f"plans{min(8, int((t - 19) * 3))}", k, 1470, 0.72)
        shade(550, 742, 700, 0.69 * k)
        title(COPY["ai"][0], 175, 773, 78, 19.12, 21.65, 0)
    if t >= 22:
        editor()


def clock():
    i = bisect_right(BY_ID["timer"]["keys"], t)
    name = f"input{i}" if t < START_TIMER else "timer0"
    card(name, reveal(31.25, 33.65), W)
    for j, (at, timeout) in enumerate(BY_ID["notices"]["toasts"]):
        if at <= t < timeout + 0.4:
            dx = 476 * (1 - settle(at, 0.38) + ease(timeout, timeout + 0.4))
            panel(f"notice{j}", W - 454 + dx, H - 156 - j * 140, 422, 123, 18)
    card("center", reveal(41.5, 43.25), W)
    open_at, select, apply, close = (at for at, _ in BY_ID["picker"]["clicks"])
    frame = round(36 * clamp((t - select) / (apply - select)))
    card(f"pick{frame}", reveal(open_at, close))


def dock_y():
    return round((H - 28) * ease(GRAB_BAR, DOCK_BAR))


def compact(y, k=0):
    # Reflow the three native sections as the bar docks, then folds.
    height = round(mix(42, 28, ease(46.15, 46.5)) + 21 * k)
    w = round(mix(W, 952, k))
    x = (W - w) / 2
    z = height / 56
    begin()
    clip(x, y, w, height, round(k * 31))
    wallpaper(True)
    rect(x, y, w, height, 0, 0x141414, 203 / 255)
    for left, right, origin in [
        (0, 144, x + 14 * k),
        (1160, 1400, 960 - 120 * z - 224 * k),
        (1920, 2560, x + w - 640 * z - 14 * k),
    ]:
        begin()
        c.clipRect(R(origin, y, (right - left) * z, height))
        wallpaper(True)
        img(asset(state()), origin - left * z, y, 2560 * z, height, fast=True)
        end()
    end()


def bar():
    if t < 2.25:
        return
    if t >= 46.15:
        k = ease(60.12, 60.84)
        compact(round(mix(dock_y(), 426, k) - 130 * ease(61.62, 62.04)), k)
        return
    y = round(-42 * (1 - settle(2.25, 0.6)))
    suffix = "Close" if 4.6 <= t < 8.88 else ""
    panel(state() + suffix, 0, y, W, 42, 0)
    for at, prev in [
        (3.25, "numbers"),
        *zip(TOGGLES, ("icons", "edit0", "text"), strict=True),
        (DROP_CLOCK, "edit0"),
        (DROP_MEDIA, "edit1"),
    ]:
        if at <= t < at + 0.16:
            panel(prev + suffix, 0, y, W, 42, 0, alpha=1 - ease(at, at + 0.16))
    if START_TIMER <= t < END_TIMER:
        rect(0, 39, W * (END_TIMER - t) / (END_TIMER - START_TIMER), 3, 0, 0xF5BA65)


def cursor():
    return path(
        [
            (2.5, 366, 258),
            (3.2, 38, 21, -37),
            (3.4, 38, 21),
            (4.18, 84, 21, 14),
            (4.4, 84, 21),
            (5.02, 840, 179, 41),
            (5.8, 1434, 26, -36),
            (6.05, 1434, 26),
            (6.35, 1401, 63),
            (6.93, 1410, 26),
            (7.04, 1410, 26),
            (7.4, 1390, 64),
            (7.91, 1403, 26),
            (8.1, 1403, 26),
            (8.7, 1092, 22, 42),
            (8.85, 1092, 22),
            (9.44, 1046, 121, 16),
            (9.52, 1046, 121),
            (10.46, 1160, 392, 21),
            (10.66, 1160, 392),
            (11.19, 1268, 164, 12),
            (11.26, 1268, 164),
            (12.2, 958, 117, -15),
            (12.39, 958, 117),
            (12.95, 1090, 19, 8),
            (13.06, 1090, 19),
            (13.46, 943, 23, 18),
            (13.6, 943, 23),
            (14.15, 984, 221, 20),
            (14.9, 984, 221),
            (15.46, 951, 22, -8),
            (15.56, 951, 22),
            (15.96, 1485, 22, 63),
            (16.12, 1485, 22),
            (16.65, 1526, 164),
            (17.44, 1573, 22),
            (17.62, 1573, 22),
            (18, 1640, 238),
            (18.95, 1661, 21),
            (19.13, 1661, 21),
            (19.8, 1810, 364),
            (21.45, 1810, 364),
            (21.97, 1744, 21),
            (22.12, 1744, 21),
            (22.75, 1566, 185),
            (30.95, 1660, 212),
            (31.22, 1876, 21),
            (31.42, 1876, 21),
            (32, 1823, 96),
            (32.95, 1815, 139),
            (33.08, 1815, 139),
            (33.55, 1637, 307, 25),
            (41, 1640, 452),
            (41.46, 1878, 22, -48),
            (41.62, 1878, 22),
            (42.05, 1795, 287),
            (42.8, 1795, 287),
            (43.2, 1878, 22),
            (43.29, 1878, 22),
            (43.72, 1180, 22, 76),
            (43.83, 1180, 22),
            (44.47, 631, 202, -33),
            (44.54, 631, 202),
            (44.98, 950, 202),
            (45.4, 950, 202),
            (46.18, 1154, 20, -45),
            (46.5, 1154, 14),
            (48, 1108, 1066),
            (48.1, 1108, 1066),
            (48.5, 1358, 913),
        ]
    )


def wheel_badge(at, a):
    x, y = clickpos(at)
    # Put the mouse beside the hotspot, away from the active control.
    begin(x + (-49 if x > 1700 else 48), y + 69, 1 if 5 < t < 8.6 else 1.32)
    rect(-21, -28, 42, 56, 20, 0x111211, 0.91 * a)
    pen = paint(ink, a)
    pen.setStyle(s.Paint.kStroke_Style)
    pen.setStrokeWidth(1.9)
    c.drawRoundRect(R(-14, -21, 28, 42), 14, 14, pen)
    rect(-0.8, -21, 1.6, 20, 0, ink, a)
    rect(-14, -2, 28, 1.6, 0, ink, a)
    rect(-5, -17, 10, 19, 5, 0x111211, a)
    rect(-3.2, -15, 6.4, 15, 3, 0xFFC461, a)
    end()


def mouse():
    a = reveal(2.5, 48.09)
    for start, finish in [
        (19.25, 21.38),
        (22.45, 30.82),
        (33.22, 40.96),
        (41.87, 42.6),
    ]:
        a *= 1 - reveal(start, finish, 0.3)
    if a <= 0:
        return
    for at, kind in clicks:
        u = (t - at) / 0.37
        if 0 < u < 1:
            radius = 10 + 23 * (1 - (1 - u) ** 3)
            p = paint(0xFFDC99 if kind == "mid" else ink, 0.82 * (1 - u) ** 2)
            p.setStyle(s.Paint.kStroke_Style)
            p.setStrokeWidth(2.4)
            c.drawCircle(*clickpos(at), radius, p)
        if kind == "mid" and -0.05 <= t - at <= 0.63:
            wheel_badge(at, reveal(at - 0.05, at + 0.36, 0.16))
    pointer(*cursor(), a, 0.78)


@lru_cache(None)
def clickpos(at):
    global t
    old = t
    t = at
    point = cursor()
    t = old
    return point


def cell(i):
    return 336 + (i % 3) * 624, 274 + (i // 3) * 498


def gallery_camera():
    focus = GALLERY["focus"]
    a, b = GALLERY["pullback"]
    k = ease(49.35, 50) * (1 - ease(a, b))
    x, y = cell(focus[0][1])
    # Interpolate in world space. Ease out a little on each traverse.
    travel = 0
    for (_, prev), (beat, index) in itertools.pairwise(focus):
        u = ease(beat - 0.72, beat)
        x += (cell(index)[0] - cell(prev)[0]) * u
        y += (cell(index)[1] - cell(prev)[1]) * u
        travel += sin(pi * u)
    z = mix(1, GALLERY["zoom"] - 0.19 * travel, k)
    dx = min(0, max(W * (1 - z), 960 - mix(960, x, k) * z))
    return dx, 540 - mix(540, y, k) * z, z


def showcase():
    ticks = BY_ID["volume"]["ticks"]
    count = bisect_right(ticks, t)
    k = reveal(ticks[0], 49.12, 0.26)
    if k:
        panel(f"osd{38 + 4 * count}", 724, 912 + 36 * (1 - k), 472, 100, 18, alpha=k)
    if t < 49.72:
        return
    for i, name in enumerate(itertools.chain.from_iterable(GALLERY["cards"])):
        x, y = cell(i)
        w = (474, 480, 480, 470, 452, 400)[i]
        h = w * asset(name).height() / asset(name).width()
        panel(name, x - w / 2, y - h / 2, w, h, 17, alpha=settle(49.72, 0.36))


def camera():
    if 49.35 <= t < 58:
        return gallery_camera()
    if 38 <= t < 41.5:
        k = ease(38, 38.48) * (1 - ease(41.12, 41.5))
        return 134.4 * k, 130 * k, 1 - 0.14 * k
    if START_TIMER <= t < END_TIMER:
        k = ease(START_TIMER, START_TIMER + 1.18) * (
            1 - ease(END_TIMER - 1.32, END_TIMER - 0.13)
        )
        z = mix(1, BY_ID["countdown"]["zoom"], k)
        # Keep the leading edge in frame without overshooting either end.
        x = W * (1 - clamp((t - 33.4) / 4.2))
        return x * (1 - z), 0, z
    for start, hold, leave, finish, anchor, scene in [
        (4.62, 5.55, 8.12, 8.85, 1900, "labels"),
        (13.28, 14.66, 15.28, 15.99, 960, "media"),
        (18.86, 20.66, 21.51, 22, 1500, "ai"),
    ]:
        if start <= t < finish:
            k = ease(start, hold) * (1 - ease(leave, finish))
            z = mix(1, BY_ID[scene]["zoom"], k)
            return anchor * (1 - z), 0, z
    return 0, 0, 1


def editorial():
    if 4.8 < t < 8.8:
        for i, at in enumerate([KEYS["labels"], *TOGGLES]):
            title(
                COPY["labels"][[0, 1, 2, 1][i]],
                950,
                372,
                76,
                at,
                at + (0.62 if i < 3 else 0.4),
                dt=0.32,
            )
    if 26.75 <= t < 31.25:
        rect(0, 0, W, H, 0, charcoal, ease(26.75, 27) * (1 - ease(30.76, 31.25)))
        title(COPY["lazy"][0], 960, 578, 221, 27, 28.42, face=700, dt=0.42)
        title(COPY["lazy"][1], 960, 717, 54, 27.14, 28.42, face=450, dt=0.4)
        for line, y, sz, weight, at in zip(
            COPY["idle"],
            [305, 660, 806],
            [56, 304, 52],
            [450, 700, 450],
            [28.72, 28.8, 28.98],
        ):
            title(line, 960, y, sz, at, 30.57, face=weight, dt=0.46)
    if 38 <= t < 41.5:
        title(COPY["notices"][0], 960, 91, 64, 38.16, 41.04, dt=0.38)
    if 57.74 <= t < 60.58:
        rect(0, 0, W, H, 0, charcoal, ease(57.74, 58) * (1 - ease(60.17, 60.58)))
        if t >= 58:
            full = COPY["typing"][0]
            typed = full[: bisect_right(OUTRO_KEYS, t)]
            x = 960 - width(full, 87, "mono", 0) / 2
            a = 1 - ease(60.08, 60.32)
            text(typed, x, 566, 87, "mono", ink, a, 0, 0)
            rect(x + width(typed, 87, "mono", 0) + 6, 487, 5, 99, 0, ink, a)
    if t >= 60.25:
        title(COPY["fold"][0], 960, 622, 76, 60.56, 61.65)
        logo(584 if COPY["release"] else 634, 278, 62)
        if COPY["release"]:
            title(COPY["release"][0], 960, 711, 62, 62.31, face=450)


def seek(i):
    global t, c
    t = remap(i / FPS, EDIT, DESIGN)
    surf = s.Surface(W, H)
    c = surf.getCanvas()
    c.clear(0xFF000000 | charcoal)
    if not (27 <= t <= 30.76 or 58 <= t <= 60.17):
        begin(*camera())
        c.clipRect(R(0, 0, W, H))
        wallpaper()
        if t < 2.7:
            opening()
        if 3 < t < 27:
            work()
        if 30.76 < t < 46.6:
            clock()
        if 48 <= t < 58:
            showcase()
        if t > 60:
            shade(960, 540, 1000, 0.57)
        if t < 62.04:
            if t > 61.62:
                layer(1 - ease(61.62, 62.04))
            bar()
            if t > 61.62:
                end()
        if 4.8 < t < 8.8:
            end()
            shade(950, 365, 340, 0.74 * reveal(4.88, 8.42))
            begin(*camera())
        mouse()
        end()
    editorial()
    assert c.getSaveCount() == 1
    return surf.makeImageSnapshot()
