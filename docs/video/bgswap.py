"""Swap the room behind the speaker for a plain studio backdrop, before compose.sh puts the face on the demo.

  uv run --python 3.12 --with mediapipe --with numpy python bgswap.py <take.webm> [out-take.mkv]
      CROP=w:h:x:y (default 800:800:525:280, the head-and-shoulders square in the 1920x1080 take)
      SECONDS=10   process only the first 10 s (a quick look)
      OFFSET=0.5   seconds to drop from the start of the take (the sync offset; the output then needs OFFSET=0)

Each frame goes through Google's MediaPipe multi-class selfie segmenter, which gives a 0-1 "person" confidence per
pixel. The mask is smoothed over time (so hair edges don't flicker) and feathered, then the person is
laid over a generated dark-blue studio gradient that matches the demo's palette. Output: a square clip
plus the take's original audio, ready for `OFFSET=0 ./compose.sh out/take-studio.mkv`.
"""
import os, subprocess, sys, time, urllib.request
from pathlib import Path
import numpy as np
import mediapipe as mp

take = sys.argv[1]
out = sys.argv[2] if len(sys.argv) > 2 else "out/take-studio.mkv"
w, h, x, y = (int(v) for v in os.environ.get("CROP", "800:800:525:280").split(":"))
offset = os.environ.get("OFFSET", "0.5")
S = 512  # working and output size

# The multi-class model (background, hair, body skin, face skin, clothes, other): the plain selfie model
# counted a red pillow behind the shoulder as part of the person; this one put it at 92% background.
model = Path("out/selfie_multiclass_256x256.tflite")
if not model.exists():
    urllib.request.urlretrieve("https://storage.googleapis.com/mediapipe-models/image_segmenter/"
                               "selfie_multiclass_256x256/float32/latest/selfie_multiclass_256x256.tflite", model)

# Studio backdrop: soft light behind the head, falling off to the demo's background colour.
yy, xx = np.mgrid[0:S, 0:S] / S
r = np.clip(np.hypot((xx - 0.5) * 1.1, (yy - 0.38) * 1.0) / 0.75, 0, 1)[..., None]
centre, edge = np.array([0x34, 0x42, 0x63], float), np.array([0x0e, 0x14, 0x26], float)
backdrop = centre * (1 - r ** 1.6) + edge * r ** 1.6
backdrop += np.random.default_rng(7).normal(0, 1.2, backdrop.shape)  # a little grain so it doesn't band

limit = ["-t", os.environ["SECONDS"]] if os.environ.get("SECONDS") else []  # SECONDS=10 for a quick test
dec = subprocess.Popen(["ffmpeg", "-v", "error", "-ss", offset, *limit, "-i", take, "-an",
                        "-vf", f"fps=30,crop={w}:{h}:{x}:{y},scale={S}:{S}", "-f", "rawvideo", "-pix_fmt", "rgb24", "-"],
                       stdout=subprocess.PIPE)
video_only = out + ".video.mp4"
# Video first, then the take's audio is copied in alongside it.
enc = subprocess.Popen(["ffmpeg", "-v", "error", "-y", "-f", "rawvideo", "-pix_fmt", "rgb24", "-s", f"{S}x{S}", "-framerate", "30",
                        "-i", "-", "-c:v", "libx264", "-crf", "14", "-preset", "medium", "-pix_fmt", "yuv420p", video_only],
                       stdin=subprocess.PIPE)

opts = mp.tasks.vision.ImageSegmenterOptions(
    base_options=mp.tasks.BaseOptions(model_asset_path=str(model)),
    running_mode=mp.tasks.vision.RunningMode.VIDEO, output_confidence_masks=True)
prev, n, t0 = None, 0, time.time()
with mp.tasks.vision.ImageSegmenter.create_from_options(opts) as seg:
    while (buf := dec.stdout.read(S * S * 3)) and len(buf) == S * S * 3:
        frame = np.frombuffer(buf, np.uint8).reshape(S, S, 3)
        res = seg.segment_for_video(mp.Image(image_format=mp.ImageFormat.SRGB, data=frame), int(n * 1000 / 30))
        m = 1 - np.squeeze(res.confidence_masks[0].numpy_view()).astype(np.float32)  # person = 1 - background
        prev = m if prev is None else 0.6 * m + 0.4 * prev          # temporal smoothing
        a = np.clip((prev - 0.35) / 0.4, 0, 1)                        # firm the edge, keep it soft
        a = (a + np.roll(a, 1, 0) + np.roll(a, -1, 0) + np.roll(a, 1, 1) + np.roll(a, -1, 1)) / 5  # feather 1 px
        comp = frame * a[..., None] + backdrop * (1 - a[..., None])
        enc.stdin.write(np.clip(comp, 0, 255).astype(np.uint8).tobytes())
        n += 1
        if n % 300 == 0:
            print(f"{n / 30:.0f}s of video in {time.time() - t0:.0f}s", flush=True)
enc.stdin.close(); enc.wait(); dec.wait()
subprocess.run(["ffmpeg", "-v", "error", "-y", "-i", video_only, "-ss", offset, "-i", take, "-map", "0:v", "-map", "1:a",
                "-c", "copy", "-shortest", out], check=True)
os.remove(video_only)
print(f"{n} frames ({n / 30:.1f}s) in {time.time() - t0:.0f}s -> {out}")
