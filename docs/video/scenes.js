// One source for the demo video: each scene's narration (the voice-over and captions) and its length.
// storyboard.html draws the scenes; record.html shows the same lines as a teleprompter.
// A scene lasts as long as its narration takes at a calm pace, plus a beat.
window.WPS = 2.35;          // words per second when spoken calmly
window.SCENES = [
  { id: "title", min: 6, vo: [
    "Hi, I'm Janardhan.",
    "This is Agent Cell: an AI coding agent that turns a GitHub issue into a reviewed, tested pull request,",
    "without ever holding a credential." ] },
  { id: "problem", min: 8, vo: [
    "Coding agents are fast.",
    "But give one push access, your secrets and an open network,",
    "and a single prompt-injected issue becomes a supply-chain incident.",
    "So I treat the agent like untrusted code." ] },
  { id: "arch", min: 26, vo: [
    "First, I approve the spec, and the harness stores its hash, so nobody can change it afterwards.",
    "Claude Code runs headless in a rootless Podman pod, behind an egress firewall, with no GitHub token at all.",
    "Only plain-text patches come back out, and they're scanned for secrets and binaries.",
    "A separate review agent reads the diff against the spec.",
    "And CI decides one verdict. The merge happens only when it's green." ] },
  { id: "issue", min: 7, vo: [
    "Here's a real run, recorded today.",
    "The task: rate-limit link creation in a small Go service, with a clear goal and done-when criteria." ] },
  { id: "run", min: 18, vo: [
    "I start the cell.",
    "The writer works for two and a half minutes: eleven turns, thirty-two cents.",
    "The review agent takes thirty seconds.",
    "Then the harness pushes, opens the pull request, and waits for the gate." ] },
  { id: "pr", min: 12, vo: [
    "Look at the commits: the agent wrote failing tests first, then the code.",
    "It labelled the change standard lane, and CI checks that the label is never lower than the files require." ] },
  { id: "ci", min: 6, vo: [
    "Tests, security scan and lane check: all green in forty-four seconds." ] },
  { id: "merge", min: 6, vo: [
    "Then I merge through the cell, which refuses unless the verdict is green on that exact commit." ] },
  { id: "stats", min: 12, vo: [
    "Issue to green pull request in four minutes thirty-nine seconds, for fifty cents.",
    "On my first real project it shipped five pull requests for sign-in and multi-tenancy,",
    "and the review agent caught a login CSRF gap the spec had missed." ] },
  { id: "end", min: 5, vo: [
    "The architecture, the security design and this demo are on GitHub. Thanks for watching." ] },
];

// Timeline: start/end per scene, and start/end per caption line inside it.
(function () {
  let t = 0;
  for (const s of window.SCENES) {
    const words = s.vo.map((l) => l.split(/\s+/).length);
    const speak = words.reduce((a, b) => a + b, 0) / window.WPS;
    s.start = t;
    s.dur = Math.max(s.min, speak + 1.6);
    s.end = t + s.dur;
    // captions spread over the spoken part, starting 0.5 s in
    let c = t + 0.5;
    const scale = (s.dur - 1.1) / speak;
    s.lines = s.vo.map((text, i) => {
      const d = (words[i] / window.WPS) * scale;
      const line = { text, start: c, end: c + d };
      c += d;
      return line;
    });
    t = s.end;
  }
  window.TOTAL = t;
})();
