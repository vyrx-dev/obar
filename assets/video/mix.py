"""Edit the supplied score, layer UI sounds and limit the stereo master."""

from functools import partial

import numpy as np
import pyloudnorm as pyln
from cues import BY_ID, DISK, DURATION, GALLERY, PROJECT, clicks, remap, typing
from scipy import ndimage as nd
from scipy import signal as sig
from scipy.io import wavfile
from sound import SR, take
from sound import event as place


def score():
    music = take("score")
    song = np.zeros((round(DURATION * SR), 2))
    # Destination in design seconds, source in seconds from the first downbeat.
    for a, b, src in PROJECT["score_sections"]:
        i = round(remap(a) * SR)
        j = round(remap(b) * SR)
        k = round((src + 0.974) * SR)
        h = min(i, 2400)
        cross = np.linspace(0, 1, h)[:, None]
        song[i - h : i] = song[i - h : i] * (1 - cross) + music[k - h : k] * cross
        section = music[k : k + round((b - a) * SR)]
        song[i:j] = section if len(section) == j - i else sig.resample(section, j - i)
    # Duck under the editor, the three chimes and the final typing interlude.
    times, gains = zip(
        *[
            (0, 0.86),
            (1, 1),
            (16, 1.06),
            (22, 0.87),
            (23, 0.64),
            (25.8, 0.69),
            (27, 1.04),
            (31, 0.93),
            (33, 0.88),
            (37.3, 1),
            (37.96, 0.48),
            (39.3, 0.62),
            (40.3, 0.72),
            (45, 0.78),
            (48, 0.66),
            (49.5, 0.84),
            (54, 0.86),
            (55.2, 0.72),
            (56, 1.04),
            (57, 1.15),
            (57.65, 1.03),
            (58, 0.52),
            (59.8, 0.65),
            (60.1, 0.91),
            (62, 1),
            (63.45, 0.8),
            (63.98, 0),
        ]
    )
    return (
        song
        * np.interp(np.arange(len(song)) / SR, list(map(remap, times)), gains)[:, None]
    )


def effects():
    fx = np.zeros((round(DURATION * SR), 2))
    event = partial(place, fx)
    rng = np.random.default_rng(351)
    mouse, keys, ding, air = map(take, ["mouse", "keys", "chime", "air"])
    m = [0.663, 2.883, 4.440, 6.630, 8.629]
    ks = [0.751, 1.023, 1.266, 1.575, 2.58, 2.753, 3.448, 3.659]
    for i, (at, kind) in enumerate(clicks):
        p = -0.42 if at < 5 else 0.32 if 16 <= at < 43.5 else 0
        rate = {
            "right": 0.91,
            "mid": 1.02,
            "grab": 0.63,
            "tap": 1,
            "dock": 0.76,
            "apply": 0.95,
        }[kind]
        event(
            mouse, at, m[i % 5], 0.018, 0.10, 0.48 if kind == "mid" else 0.36, rate, p
        )
        event(keys, at + 0.002, 3.659, 0.016, 0.063, 0.31, 0.64 * rate, p)
        if kind != "grab":
            event(
                mouse,
                at + (0.067 if kind == "mid" else 0.042),
                m[(i + 3) % 5],
                0.015,
                0.065,
                0.205,
                1.17 * rate,
                p,
            )
    for i, at in enumerate(typing):
        event(
            keys,
            at,
            ks[i % 8],
            0.011,
            0.07,
            0.28 if at >= 58 else 0.23,
            rng.uniform(0.86, 1.14),
            -0.2 if at < 27 else 0,
        )
    for i, at in enumerate(BY_ID["volume"]["ticks"]):
        event(keys, at, 1.023, 0.011, 0.055, 0.16, 0.96 + 0.04 * i)
    event(ding, DISK["save"], 0.012, 0.012, 0.66, 0.086, 1.42, 0.29)
    for i, (start, timeout) in enumerate(BY_ID["notices"]["toasts"]):
        event(ding, start, 0.012, 0.012, 1.55, 0.175 if not i else 0.095, 1, 0.32)
        event(air, timeout + 0.2, 2.335, 0.5, 0.45, 0.077, 2.1, 0.45)
    for at, rate, vol in [
        (0.25, 1.4, 0.17),
        (2.5, 0.96, 0.24),
        (5, 1.55, 0.14),
        (8.75, 1.24, 0.17),
        (10, 1.5, 0.16),
        (11.75, 1.44, 0.15),
        (13.5, 1.36, 0.14),
        (16, 0.89, 0.21),
        (17.5, 1.55, 0.10),
        (19, 1, 0.19),
        (22, 1.25, 0.12),
        (23, 1.36, 0.18),
        (27, 1.24, 0.18),
        (28.75, 1.16, 0.17),
        (31, 0.82, 0.2),
        (33.5, 1.42, 0.14),
        (37.25, 0.84, 0.19),
        (41.5, 1.32, 0.15),
        (43.75, 1.2, 0.14),
        (45.25, 1.15, 0.19),
        (47.25, 0.72, 0.28),
        (48.25, 1.45, 0.12),
        (49.75, 1, 0.19),
        (60.5, 0.85, 0.24),
        (62.25, 1.05, 0.20),
    ]:
        event(air, at, 2.335, 1.25, 1, vol, rate)
    for beat, index in GALLERY["focus"][1:]:
        event(air, beat - 0.36, 2.335, 0.64, 0.59, 0.19, 1.62, 0.32 * (index % 3 - 1))
    # Spread the low rush and the high tail across the two sides of the pullback.
    a, b = GALLERY["pullback"]
    event(air, (a + b) / 2, 2.335, 1.05, 1.0, 0.32, 0.69, -0.38)
    event(air, b - 0.22, 2.335, 1.18, 1.0, 0.24, 0.92, 0.38)
    return fx


def mixdown(path):
    bus = sig.sosfilt(
        sig.butter(2, 27, "highpass", fs=SR, output="sos"), score() + effects(), axis=0
    )
    meter = pyln.Meter(SR)
    gain = 1
    result = bus
    for _ in range(3):
        gain *= 10 ** ((-14 - meter.integrated_loudness(result)) / 20)
        y = bus * gain
        peaks = nd.maximum_filter1d(abs(y).max(1), size=1020)
        red = nd.uniform_filter1d(
            np.minimum(1, 0.752 / np.maximum(0.001, peaks)), size=905
        )
        result = y * red[:, None]
    wavfile.write(path, SR, result.astype("float32"))
