# Demo video: sources and pipeline

> **Version:** 1 · **Last updated:** 2026-12-01 10:20 IST

The demo video is built from real artifacts of the live run (issue #1 → PR #2), not mocked footage.

| File | What it does |
|---|---|
| `scenes.js` | The one source of truth: each scene's narration, from which captions, timing and the teleprompter all derive. |
| `storyboard.html` + `storyboard.css` | Draws the scenes at 1920×1080. `window.seek(t)` makes every frame deterministic. Open it in a browser to watch it play live. |
| `render.py` | Steps through the storyboard at 30 fps with Playwright and pipes JPEG frames to ffmpeg (x264, CRF 18). `--stills 5,20` writes check frames instead. |
| `record.html` + `record.js` | Voice-over booth: plays the silent demo with a teleprompter and records camera + microphone from the same moment. The measured start gap goes into the file name (`…_offset-0.012s.webm`). |
| `compose.sh` | Lines the take up using that offset, crops the face into a circle with a ring (bottom right), cleans the voice (high-pass, denoise, loudness −16 LUFS) and writes the final MP4. |
| `assets/` | Screenshots of the public issue, PR, diff and CI run, taken with Playwright. |

```bash
uv run --with playwright python render.py out/demo-silent.mp4    # about 8 minutes
# open record.html in Chrome, record a take
./compose.sh ~/Downloads/agent-cell-voice_take2_offset-0.012s.webm
```

The terminal lines in the "live run" scene are copied from the recorded server log, with their real timestamps.
