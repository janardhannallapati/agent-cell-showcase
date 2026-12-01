#!/usr/bin/env bash
# Put a recorded voice-over take on the silent demo: face in a circle, bottom right, voice cleaned up.
#
#   ./compose.sh <take.webm> [demo-silent.mp4] [out.mp4]
#
# The take's file name carries the sync offset written by record.html (…_offset-0.284s.webm): the
# seconds between the recorder starting and the demo starting to play. Override with OFFSET=0.3.
# Optional: SIZE (bubble diameter, default 300), FACE_X/FACE_Y (crop centre as a 0-1 fraction, default 0.5/0.45).
set -euo pipefail
take=${1:?usage: compose.sh <take.webm> [demo-silent.mp4] [out.mp4]}
demo=${2:-out/demo-silent.mp4}
out=${3:-out/agent-cell-demo.mp4}
offset=${OFFSET:-$(sed -nE 's/.*_offset-([0-9.]+)s\.[a-z0-9]+$/\1/p' <<<"$take")}
offset=${offset:-0}
size=${SIZE:-300}; r=$((size / 2)); ring=6
fx=${FACE_X:-0.5}; fy=${FACE_Y:-0.45}
x=$((1920 - size - 2 * ring - 44)); y=$((1080 - size - 2 * ring - 44))
dur=$(ffprobe -v error -show_entries format=duration -of csv=p=0 "$demo")
echo "offset ${offset}s, demo ${dur}s -> $out"

ffmpeg -v error -stats -y -i "$demo" -ss "$offset" -i "$take" -filter_complex "
  [1:v]setpts=PTS-STARTPTS,fps=30,
       crop='min(iw,ih)':'min(iw,ih)':'(iw-min(iw,ih))*${fx}':'(ih-min(iw,ih))*${fy}',
       scale=${size}:${size},format=yuva420p,
       geq=lum='p(X,Y)':cb='p(X,Y)':cr='p(X,Y)':a='255*clip(${r}+0.5-hypot(X-${r},Y-${r}),0,1)'[face];
  color=c=0xffb057:s=$((size + 2 * ring))x$((size + 2 * ring)),format=yuva420p,
       geq=lum='p(X,Y)':cb='p(X,Y)':cr='p(X,Y)':a='255*clip($((r + ring))+0.5-hypot(X-$((r + ring)),Y-$((r + ring))),0,1)'[ring];
  [0:v][ring]overlay=${x}:${y}:shortest=1[bg];
  [bg][face]overlay=$((x + ring)):$((y + ring)):eof_action=pass,format=yuv420p[v];
  [1:a]asetpts=PTS-STARTPTS,highpass=f=80,afftdn=nf=-25,loudnorm=I=-16:TP=-1.5:LRA=11,apad[a]" \
  -map "[v]" -map "[a]" -t "$dur" -r 30 -c:v libx264 -preset slow -crf 18 -c:a aac -b:a 160k -ar 48000 -movflags +faststart "$out"
echo "wrote $out"
