"""Render storyboard.html to an MP4, frame by frame (deterministic: window.seek(t) then a screenshot).

Usage: python render.py [out.mp4] [--fps 30] [--stills 5,20,60]   (needs: playwright, ffmpeg)
"""
import argparse, pathlib, subprocess
from playwright.sync_api import sync_playwright

ap = argparse.ArgumentParser()
ap.add_argument("out", nargs="?", default="out/demo-silent.mp4")
ap.add_argument("--fps", type=int, default=30)
ap.add_argument("--stills", default="")
a = ap.parse_args()
here = pathlib.Path(__file__).resolve().parent
out = pathlib.Path(a.out); out.parent.mkdir(parents=True, exist_ok=True)

with sync_playwright() as p:
    b = p.chromium.launch()
    pg = b.new_page(viewport={"width": 1920, "height": 1080})
    pg.goto((here / "storyboard.html").as_uri() + "?render=1")
    pg.evaluate("window.ready")
    total = pg.evaluate("TOTAL")
    if a.stills:
        for t in a.stills.split(","):
            pg.evaluate(f"seek({t})"); pg.screenshot(path=str(out.parent / f"still-{t}.png"))
        print("stills written; total", round(total, 1), "s")
    else:
        n = int(total * a.fps)
        ff = subprocess.Popen(["ffmpeg", "-v", "error", "-y", "-f", "image2pipe", "-framerate", str(a.fps), "-c:v", "mjpeg", "-i", "-",
                               "-c:v", "libx264", "-preset", "slow", "-crf", "18", "-pix_fmt", "yuv420p", "-movflags", "+faststart", str(out)],
                              stdin=subprocess.PIPE)
        for i in range(n):
            pg.evaluate(f"seek({i / a.fps})")
            ff.stdin.write(pg.screenshot(type="jpeg", quality=95))
            if i % 300 == 0: print(f"frame {i}/{n}", flush=True)
        ff.stdin.close(); ff.wait()
        print("wrote", out, round(total, 1), "s")
    b.close()
