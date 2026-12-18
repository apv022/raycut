"""Check exported pixels, decoded sound and stream metadata with FFmpeg."""

import json, subprocess as sp, sys, math, array


def decode(path, *args):
    return sp.check_output(["ffmpeg", "-v", "error", "-i", path, *args, "-"])


def verify(path, w, h, frames):
    data = json.loads(
        sp.check_output(
            ["ffprobe", "-v", "error", "-show_streams", "-of", "json", path]
        )
    )
    v, a = data["streams"]
    assert (v["width"], v["height"], int(v["nb_frames"]), v["avg_frame_rate"]) == (
        w,
        h,
        frames,
        "25/1",
    )
    assert v["codec_name"] == "h264" and a["codec_name"] == "aac"
    assert float(v["duration"]) == float(a["duration"]) == frames / 25
    print(w, h, frames, v["duration"], a["codec_name"], a["sample_rate"])


def motion(path):
    centers = []
    for t in ["0.80", "2.64"]:
        buf = decode(
            path, "-ss", t, "-frames:v", "1", "-pix_fmt", "gray", "-f", "rawvideo"
        )
        xs = [i % 1280 for i, y in enumerate(buf) if y > 113 and i // 1280 > 430]
        assert xs
        centers.append(sum(xs) / len(xs))
        print(t, "title x bounds", min(xs), max(xs), "bright pixels", len(xs))
    assert centers[1] - centers[0] > 350
    sound = array.array(
        "h",
        decode(path, "-ss", "1", "-t", "1", "-ac", "1", "-ar", "8000", "-f", "s16le"),
    )
    for freq in (220, 880):
        amp = (
            abs(
                sum(
                    x * math.sin(i * 2 * math.pi * freq / 8000)
                    for i, x in enumerate(sound)
                )
            )
            / 4000
        )
        print(freq, "Hz amplitude", round(amp))
        assert amp > 100


if __name__ == "__main__":
    path = "evidence/morning.mp4"
    verify(path, 1280, 720, 150)
    motion(path)
