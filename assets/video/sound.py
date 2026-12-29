"""48 kHz stereo audio inputs and transient placement for the supplied Opus stems."""

import subprocess as sp

import numpy as np
from cues import BASE, PROJECT, remap
from scipy import signal

SR = 48000


def take(name):
    path = BASE / "audio" / PROJECT["audio"][name]
    data = sp.check_output(
        [
            "ffmpeg",
            "-v",
            "error",
            "-i",
            path,
            "-ac",
            "2",
            "-ar",
            str(SR),
            "-f",
            "f32le",
            "-",
        ]
    )
    return np.frombuffer(data, "<f4").reshape(-1, 2).astype(float)


def event(fx, x, at, ref, pre, post, vol, rate=1, pan=0):
    """Cut around ref and align that transient to the remapped animation beat."""
    i = max(0, round((ref - pre) * SR))
    j = min(len(x), round((ref + post) * SR))
    z = x[i:j].copy()
    if rate != 1:
        z = signal.resample(z, int(len(z) / rate))
    k = round(remap(at) * SR - (ref * SR - i) / rate)
    w = min(140, len(z) // 8)
    z[:w] *= np.linspace(0, 1, w)[:, None]
    z[-w * 2 :] *= np.linspace(1, 0, w * 2)[:, None]
    z *= vol / max(abs(z).max(), 1e-6) * np.sqrt([1 - pan, 1 + pan])
    lo = max(0, -k)
    hi = min(len(fx) - k, len(z))
    if hi > lo:
        fx[lo + k : hi + k] += z[lo:hi]
