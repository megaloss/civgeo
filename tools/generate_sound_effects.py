#!/usr/bin/env python3
"""Generate cozy, short, deterministic 16-bit mono 22050 Hz WAV sound effects for CivGeo.

Outputs directly to android/app/src/main/res/raw/sfx_*.wav using Python stdlib only.
"""

from __future__ import annotations

import math
from pathlib import Path
import random
import struct
import wave

SAMPLE_RATE = 22050
OUT_DIR = Path(__file__).resolve().parent.parent / "android" / "app" / "src" / "main" / "res" / "raw"


def write_wav(name: str, samples: list[float]) -> None:
    OUT_DIR.mkdir(parents=True, exist_ok=True)
    peak = max((abs(s) for s in samples), default=1.0)
    scale = 0.85 / peak if peak > 0.85 else 1.0
    pcm = bytearray()
    for s in samples:
        v = max(-1.0, min(1.0, s * scale))
        pcm.extend(struct.pack("<h", int(v * 32767.0)))
    dest = OUT_DIR / f"{name}.wav"
    with wave.open(str(dest), "wb") as wf:
        wf.setnchannels(1)
        wf.setsampwidth(2)
        wf.setframerate(SAMPLE_RATE)
        wf.writeframes(bytes(pcm))
    print(f"Wrote {dest.name} ({len(samples) / SAMPLE_RATE:.2f}s, {dest.stat().st_size} bytes)")


def make_wood_chop() -> list[float]:
    rng = random.Random(101)
    dur = 0.28
    n = int(SAMPLE_RATE * dur)
    out = [0.0] * n
    for hit_t in (0.0, 0.13):
        start = int(hit_t * SAMPLE_RATE)
        for i in range(int(0.095 * SAMPLE_RATE)):
            idx = start + i
            if idx >= n:
                break
            t = i / SAMPLE_RATE
            env = math.exp(-t * 48.0)
            freq = 165.0 * math.exp(-t * 14.0) + 115.0
            body = math.sin(2.0 * math.pi * freq * t) + 0.35 * math.sin(2.0 * math.pi * 340.0 * t)
            knock = (rng.random() * 2.0 - 1.0) * math.exp(-t * 120.0) * 0.55
            out[idx] += (body * 0.7 + knock) * env
    return out


def make_water_splash() -> list[float]:
    rng = random.Random(202)
    dur = 0.32
    n = int(SAMPLE_RATE * dur)
    out = [0.0] * n
    lp = 0.0
    phase = 0.0
    for i in range(n):
        t = i / SAMPLE_RATE
        # Bubbly plop sweeping up + soft filtered water spray
        plop_env = math.exp(-t * 24.0)
        plop_freq = 280.0 + 460.0 * (1.0 - math.exp(-t * 28.0))
        phase += 2.0 * math.pi * plop_freq / SAMPLE_RATE
        plop = math.sin(phase) * plop_env * 0.55

        noise = rng.random() * 2.0 - 1.0
        lp = lp * 0.72 + noise * 0.28
        spray_env = math.sin(min(1.0, t / 0.04) * math.pi / 2.0) * math.exp(-max(0.0, t - 0.03) * 14.0)
        out[i] = plop + lp * spray_env * 0.75
    return out


def make_stone_clink() -> list[float]:
    dur = 0.28
    n = int(SAMPLE_RATE * dur)
    out = [0.0] * n
    for hit_t, pitch in ((0.0, 1.0), (0.11, 1.16)):
        start = int(hit_t * SAMPLE_RATE)
        for i in range(int(0.15 * SAMPLE_RATE)):
            idx = start + i
            if idx >= n:
                break
            t = i / SAMPLE_RATE
            env = math.exp(-t * 26.0)
            s = (
                0.55 * math.sin(2.0 * math.pi * 1760.0 * pitch * t)
                + 0.35 * math.sin(2.0 * math.pi * 2680.0 * pitch * t)
                + 0.20 * math.sin(2.0 * math.pi * 4120.0 * pitch * t)
            )
            out[idx] += s * env * 0.65
    return out


def make_food_harvest() -> list[float]:
    rng = random.Random(404)
    dur = 0.24
    n = int(SAMPLE_RATE * dur)
    out = [0.0] * n
    lp = 0.0
    for i in range(n):
        t = i / SAMPLE_RATE
        # Soft rustle
        noise = rng.random() * 2.0 - 1.0
        lp = lp * 0.65 + noise * 0.35
        rustle_env = math.exp(-((t - 0.05) ** 2) / 0.0022)
        # Warm pluck (F4 -> A4 gentle pop)
        pluck_env = math.exp(-max(0.0, t - 0.04) * 20.0) if t >= 0.04 else 0.0
        tp = max(0.0, t - 0.04)
        pluck = (
            math.sin(2.0 * math.pi * 392.0 * tp)
            + 0.35 * math.sin(2.0 * math.pi * 784.0 * tp) * math.exp(-tp * 30.0)
        )
        out[i] = lp * rustle_env * 0.42 + pluck * pluck_env * 0.58
    return out


def make_science_chime() -> list[float]:
    dur = 0.34
    n = int(SAMPLE_RATE * dur)
    out = [0.0] * n
    for i in range(n):
        t = i / SAMPLE_RATE
        atk = min(1.0, t / 0.008)
        env = atk * math.exp(-t * 9.5)
        s = (
            0.65 * math.sin(2.0 * math.pi * 880.0 * t)
            + 0.30 * math.sin(2.0 * math.pi * 1760.0 * t) * math.exp(-t * 6.0)
            + 0.15 * math.sin(2.0 * math.pi * 2637.0 * t) * math.exp(-t * 14.0)
        )
        out[i] = s * env * 0.72
    return out


def make_treasure_sparkle() -> list[float]:
    notes = [(0.0, 587.33), (0.07, 739.99), (0.14, 880.0), (0.21, 1174.66)]
    dur = 0.42
    n = int(SAMPLE_RATE * dur)
    out = [0.0] * n
    for start_t, freq in notes:
        start = int(start_t * SAMPLE_RATE)
        for i in range(int(0.20 * SAMPLE_RATE)):
            idx = start + i
            if idx >= n:
                break
            t = i / SAMPLE_RATE
            atk = min(1.0, t / 0.006)
            env = atk * math.exp(-t * 14.0)
            s = (
                0.70 * math.sin(2.0 * math.pi * freq * t)
                + 0.28 * math.sin(2.0 * math.pi * freq * 2.0 * t) * math.exp(-t * 12.0)
            )
            out[idx] += s * env * 0.45
    return out


def make_milestone_fanfare() -> list[float]:
    notes = [(0.0, 523.25), (0.10, 659.25), (0.20, 783.99)]
    dur = 0.48
    n = int(SAMPLE_RATE * dur)
    out = [0.0] * n
    for start_t, freq in notes:
        start = int(start_t * SAMPLE_RATE)
        length = int(0.28 * SAMPLE_RATE)
        for i in range(length):
            idx = start + i
            if idx >= n:
                break
            t = i / SAMPLE_RATE
            atk = min(1.0, t / 0.01)
            env = atk * math.exp(-t * 8.5)
            s = (
                0.65 * math.sin(2.0 * math.pi * freq * t)
                + 0.25 * math.sin(2.0 * math.pi * freq * 1.5 * t) * math.exp(-t * 12.0)
                + 0.18 * math.sin(2.0 * math.pi * freq * 2.0 * t) * math.exp(-t * 14.0)
            )
            out[idx] += s * env * 0.48
    return out


def main() -> None:
    write_wav("sfx_wood_chop", make_wood_chop())
    write_wav("sfx_water_splash", make_water_splash())
    write_wav("sfx_stone_clink", make_stone_clink())
    write_wav("sfx_food_harvest", make_food_harvest())
    write_wav("sfx_science_chime", make_science_chime())
    write_wav("sfx_treasure_sparkle", make_treasure_sparkle())
    write_wav("sfx_milestone_fanfare", make_milestone_fanfare())


if __name__ == "__main__":
    main()
