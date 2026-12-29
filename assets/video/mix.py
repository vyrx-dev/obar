"""Edit the supplied score, layer UI sounds and limit the stereo master."""

from functools import partial

import numpy as np
import pyloudnorm as pyln
from scipy import ndimage as nd
from scipy import signal as sig
from scipy.io import wavfile

from cues import DURATION, clicks, typing, remap
from sound import SR, take
from sound import event as place


def score():
    music = take("score")
    song = np.zeros((round(DURATION * SR), 2))
    # Destination in design seconds, source in seconds from the first downbeat.
    for a, b, src in [
        (0, 24, 0),
        (24, 40, 8),
        (40, 43, 21),
        (43, 65.5, 24),
        (65.5, 69, 16),
    ]:
        i = round(remap(a) * SR)
        j = round(remap(b) * SR)
        k = round((src + 0.974) * SR)
        h = min(i, 2400)
        cross = np.linspace(0, 1, h)[:, None]
        song[i - h : i] = song[i - h : i] * (1 - cross) + music[k - h : k] * cross
        section = music[k : k + round((b - a) * SR)]
        song[i:j] = section if len(section) == j - i else sig.resample(section, j - i)
    times = [
        0,
        1,
        10,
        18,
        24,
        31,
        33,
        38.9,
        39.45,
        40,
        42,
        49,
        52,
        54,
        55,
        61,
        63,
        65.4,
        65.6,
        67.6,
        68.95,
    ]
    gains = [
        0.85,
        1,
        1.08,
        1.12,
        1,
        0.98,
        0.87,
        0.9,
        0.50,
        0.66,
        0.98,
        1,
        0.9,
        0.7,
        1.12,
        1,
        0.88,
        0.60,
        1,
        0.94,
        0,
    ]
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
        p = -0.42 if at < 6 else 0.35 if 6 < at < 10 or 19 < at < 45 else 0
        rate = {
            "right": 0.91,
            "mid": 0.84,
            "grab": 0.63,
            "tap": 1,
            "dock": 0.76,
            "apply": 0.95,
        }[kind]
        event(mouse, at, m[i % 5], 0.018, 0.10, 0.36, rate, p)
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
    for i, at in enumerate(typing + [52 + i * 0.082 for i in range(9)]):
        event(
            keys,
            at,
            ks[i % 8],
            0.011,
            0.07,
            0.2 if at < 40 else 0.12,
            rng.uniform(0.86, 1.14),
            0.3 if at < 40 else 0,
        )
    for at, rate, vol in [
        (0.3, 1.4, 0.17),
        (2.87, 0.96, 0.24),
        (5.3, 1.6, 0.12),
        (10.56, 1.24, 0.17),
        (12.13, 1.5, 0.16),
        (13.95, 1.44, 0.15),
        (15.85, 1.36, 0.14),
        (18.95, 0.89, 0.21),
        (22.05, 1.52, 0.10),
        (24.63, 1, 0.19),
        (29, 1.25, 0.12),
        (31.74, 0.82, 0.24),
        (34.55, 1.42, 0.14),
        (40.24, 1.8, 0.12),
        (40.93, 1.7, 0.12),
        (42, 1.32, 0.15),
        (45.35, 1.2, 0.14),
        (46.62, 1.15, 0.19),
        (48.31, 0.95, 0.18),
        (50.94, 0.69, 0.26),
        (52, 1.45, 0.12),
        (54.82, 0.95, 0.22),
        (58.3, 1.03, 0.22),
        (62.2, 0.75, 0.28),
        (65.57, 0.94, 0.18),
    ]:
        event(air, at, 2.335, 1.25, 1, vol, rate)
    event(ding, 39.5, 0.012, 0.012, 1.88, 0.13, 1, 0.18)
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
            np.minimum(1, 0.779 / np.maximum(0.001, peaks)), size=905
        )
        result = y * red[:, None]
    wavfile.write(path, SR, result.astype("float32"))
