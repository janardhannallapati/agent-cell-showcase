// Voice-over booth: plays the silent demo and records camera + microphone in step with it.
// The recorder starts first; the gap until the demo actually starts playing is measured and written
// into the file name (…_offset-0.284s.webm), so compose.sh can line the take up to the frame.
const $ = (id) => document.getElementById(id);
const demo = $("demo"), cam = $("cam");
const LINES = SCENES.flatMap((s) => s.lines);
let stream, recorder, chunks = [], recStartedAt = 0, offset = 0, takeNo = 0, meterCtx;

async function openDevices() {
  const camId = $("camSel").value, micId = $("micSel").value;
  stream?.getTracks().forEach((t) => t.stop());
  stream = await navigator.mediaDevices.getUserMedia({
    video: { deviceId: camId ? { exact: camId } : undefined, width: { ideal: 1920 }, height: { ideal: 1080 }, frameRate: { ideal: 30 } },
    audio: { deviceId: micId ? { exact: micId } : undefined, echoCancellation: true, noiseSuppression: true, autoGainControl: true },
  });
  cam.srcObject = stream;
  await listDevices();
  startMeter();
  $("rec").disabled = false;
  const v = stream.getVideoTracks()[0].getSettings();
  $("status").textContent = `Camera ${v.width}×${v.height}. Ready.`;
}

async function listDevices() {
  const devs = await navigator.mediaDevices.enumerateDevices();
  const fill = (sel, kind, track) => {
    const cur = track?.getSettings().deviceId;
    sel.replaceChildren(...devs.filter((d) => d.kind === kind).map((d, i) => {
      const o = new Option(d.label || `${kind} ${i + 1}`, d.deviceId);
      o.selected = d.deviceId === cur;
      return o;
    }));
  };
  fill($("camSel"), "videoinput", stream.getVideoTracks()[0]);
  fill($("micSel"), "audioinput", stream.getAudioTracks()[0]);
}

function startMeter() {
  meterCtx?.close();
  meterCtx = new AudioContext();
  const an = meterCtx.createAnalyser(); an.fftSize = 512;
  meterCtx.createMediaStreamSource(stream).connect(an);
  const buf = new Uint8Array(an.fftSize);
  (function tick() {
    an.getByteTimeDomainData(buf);
    let peak = 0; for (const v of buf) peak = Math.max(peak, Math.abs(v - 128));
    $("level").style.width = Math.min(100, (peak / 128) * 160) + "%";
    if (meterCtx.state !== "closed") requestAnimationFrame(tick);
  })();
}

function prompter() {
  const t = demo.currentTime + 0.3;   // show each line a moment before it is due
  let i = LINES.findIndex((l) => t < l.end + 0.25);
  if (i < 0) i = LINES.length - 1;
  const now = LINES[i], started = t >= now.start;
  $("now").textContent = started ? now.text : (LINES[i - 1]?.text ?? "");
  $("next").textContent = started ? (LINES[i + 1]?.text ?? "") : now.text;
  if (!demo.paused && !demo.ended) requestAnimationFrame(prompter);
}

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
async function record() {
  $("rec").disabled = true; $("stop").disabled = false;
  demo.pause(); demo.currentTime = 0;
  for (const n of [3, 2, 1]) { $("countdown").textContent = n; await sleep(1000); }
  $("countdown").textContent = "";
  chunks = [];
  const type = ["video/webm;codecs=vp9,opus", "video/webm;codecs=vp8,opus", "video/webm"].find((m) => MediaRecorder.isTypeSupported(m));
  recorder = new MediaRecorder(stream, { mimeType: type, videoBitsPerSecond: 6_000_000, audioBitsPerSecond: 192_000 });
  recorder.ondataavailable = (e) => e.data.size && chunks.push(e.data);
  recorder.onstop = saveTake;
  await new Promise((r) => { recorder.onstart = r; recorder.start(1000); });
  recStartedAt = performance.now();
  demo.addEventListener("playing", () => { offset = (performance.now() - recStartedAt) / 1000; }, { once: true });
  await demo.play();
  cam.parentElement.classList.add("live");
  $("status").textContent = "Recording…";
  prompter();
}

function stop() {
  if (recorder?.state === "recording") recorder.stop();
  demo.pause();
  cam.parentElement.classList.remove("live");
  $("stop").disabled = true; $("rec").disabled = false;
}

function saveTake() {
  takeNo += 1;
  const blob = new Blob(chunks, { type: recorder.mimeType });
  const name = `agent-cell-voice_take${takeNo}_offset-${offset.toFixed(3)}s.webm`;
  const url = URL.createObjectURL(blob);
  const li = document.createElement("li");
  const a = Object.assign(document.createElement("a"), { href: url, download: name, textContent: `Download take ${takeNo}` });
  const v = Object.assign(document.createElement("video"), { src: url, controls: true });
  li.append(a, ` (${(blob.size / 1e6).toFixed(1)} MB)`, v);
  $("takes").prepend(li);
  a.click();   // saves to Downloads straight away
  $("status").textContent = `Take ${takeNo} saved to Downloads as ${name}.`;
}

demo.addEventListener("ended", stop);
$("rec").addEventListener("click", record);
$("stop").addEventListener("click", stop);
$("camSel").addEventListener("change", openDevices);
$("micSel").addEventListener("change", openDevices);
openDevices().catch((e) => { $("status").textContent = "Camera or microphone not available: " + e.message; });
