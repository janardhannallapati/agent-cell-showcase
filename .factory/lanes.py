#!/usr/bin/env python3
"""Change-lane check: work out a PR's lane from the files it touches, and refuse a label below it.

Java analogy: a @PreAuthorize on the merge button whose rule depends on what the change touches.
The label the agent proposes can only RAISE the lane; CI computes the floor from file paths.

    lanes.py check --base <sha> --head <sha> --labels-json '<["lane:fast"]>' [--repo .]
    lanes.py compute --base <sha> --head <sha> [--repo .]   # print the lane the files need
    lanes.py explain <path>...        # which lane each path gets, and why

Exit 0 when the label is at or above the computed lane; exit 1 otherwise (or on any doubt).
Standard library only (Python 3.11+, for tomllib).
"""
import argparse
import json
import os
import re
import subprocess
import sys
import tomllib

HERE = os.path.dirname(os.path.abspath(__file__))
DEFAULT_RULES = os.path.join(HERE, "lanes.default.toml")
PRODUCT_RULES = os.path.join(".factory", "lanes.toml")
ORDER = ["fast", "standard", "risky"]
RANK = {lane: i for i, lane in enumerate(ORDER)}


def glob_to_regex(pattern):
    out, i = [], 0
    while i < len(pattern):
        if pattern.startswith("**/", i):
            out.append("(?:.*/)?")
            i += 3
        elif pattern.startswith("/**", i) and i + 3 == len(pattern):
            out.append("/.*")
            i += 3
        elif pattern.startswith("**", i):
            out.append(".*")
            i += 2
        elif pattern[i] == "*":
            out.append("[^/]*")
            i += 1
        elif pattern[i] == "?":
            out.append("[^/]")
            i += 1
        else:
            out.append(re.escape(pattern[i]))
            i += 1
    # Case-insensitive: "makefile" and "MAKEFILE" must not dodge a risky rule (macOS/Windows checkouts).
    return re.compile("".join(out) + r"\Z", re.IGNORECASE)


def glob_match(pattern, path):
    return glob_to_regex(pattern).match(path) is not None


def parse_rules(text, source="rules"):
    data = tomllib.loads(text)
    rules = []
    for n, rule in enumerate(data.get("rule", []), 1):
        lane, paths = rule.get("lane"), rule.get("paths")
        if lane not in RANK:
            raise ValueError(f"{source}: rule {n} has unknown lane {lane!r}; use one of {ORDER}")
        if not paths or not all(isinstance(p, str) for p in paths):
            raise ValueError(f"{source}: rule {n} needs a non-empty list of paths")
        why = rule.get("why", "")
        rules.extend((lane, glob_to_regex(p), p, why) for p in paths)
    return rules


def load_rules(path):
    with open(path, encoding="utf-8") as f:
        return parse_rules(f.read(), path)


def load_product_rules(repo, rev=None):
    """The product's own rules. With rev, from that commit through git (the base, so a change never sets
    its own rules, and a symlink is refused rather than followed); without, from the working tree."""
    if rev is None:
        path = os.path.join(repo, PRODUCT_RULES)
        return load_rules(path) if os.path.exists(path) else []
    git = ["git", "-C", repo]
    entry = subprocess.run([*git, "ls-tree", "-z", rev, "--", PRODUCT_RULES],
                           check=True, capture_output=True).stdout.decode("utf-8", "replace").split("\0")[0]
    if not entry:
        return []
    mode = entry.split(" ")[0]
    if mode not in ("100644", "100755"):
        raise ValueError(f"{PRODUCT_RULES} at {rev} is not a regular file (mode {mode})")
    text = subprocess.run([*git, "cat-file", "blob", f"{rev}:{PRODUCT_RULES}"],
                          check=True, capture_output=True).stdout.decode("utf-8")
    return parse_rules(text, f"{rev}:{PRODUCT_RULES}")


def is_odd_path(path):
    """A quoted path (git's escaped form) or one with control characters can't be trusted to match."""
    return path.startswith('"') or any(ord(ch) < 32 or ord(ch) == 127 for ch in path)


def file_lane(path, rules):
    """Highest lane of every matching rule; 'standard' when nothing matches; 'risky' for odd paths."""
    if is_odd_path(path):
        return "risky", "quoted path or control character in the name (fail closed)"
    best, reason = None, "no rule matched"
    for lane, rx, pattern, why in rules:
        if rx.match(path) and (best is None or RANK[lane] > RANK[best]):
            best, reason = lane, f"{pattern} ({why})" if why else pattern
    return (best or "standard"), reason


def shown(path):
    """A path as it is safe to print in a CI log: JSON-quoted, so no line can start a workflow command."""
    return json.dumps(path)


def change_lane(paths, rules):
    if not paths:
        return "standard", "no changed files found, so not fast"
    lane, why = "fast", []
    for p in paths:
        fl, reason = file_lane(p, rules)
        if RANK[fl] > RANK[lane]:
            lane = fl
        if fl != "fast":
            why.append(f"{shown(p)}: {fl}, {reason}")
    return lane, "\n".join(why) or "every file is fast-lane"


def paths_from_name_status(text):
    """Parses `git diff --name-status -z`: a status token, then one path (two for renames and copies)."""
    tokens = text.split("\0")
    if tokens and tokens[-1] == "":
        tokens.pop()
    paths, i = [], 0
    while i < len(tokens):
        status = tokens[i]
        n = 2 if status[:1] in ("R", "C") else 1
        if not status or i + n >= len(tokens):
            raise ValueError(f"truncated git diff record at token {i}: {status!r}")
        paths.extend(tokens[i + 1:i + 1 + n])
        i += 1 + n
    return paths


def changed_paths(repo, base, head):
    # -z: NUL-separated and never quoted, so a non-ASCII or odd name can't dodge a rule.
    out = subprocess.run(["git", "-C", repo, "-c", "core.quotePath=false", "diff", "--name-status", "-z",
                          "-M", f"{base}...{head}"],
                         check=True, capture_output=True, text=True, encoding="utf-8",
                         errors="surrogateescape").stdout
    return paths_from_name_status(out)


def decide(labels, computed):
    """Returns (ok, final_lane, message). The label may raise the lane, never lower it."""
    declared = [lab.split(":", 1)[1] for lab in labels if lab.startswith("lane:")]
    unknown = [d for d in declared if d not in RANK]
    if unknown:
        return False, computed, f"unknown lane label(s): {', '.join(shown('lane:' + u) for u in unknown)}"
    if not declared:
        return False, computed, f"no lane label; add lane:{computed} (or higher)"
    top = max(declared, key=RANK.get)
    final = max(top, computed, key=RANK.get)
    if RANK[top] < RANK[computed]:
        return False, final, f"labelled lane:{top} but the files need lane:{computed}; relabel it lane:{computed}"
    return True, final, f"lane:{final} (files need {computed}, label says {top})"


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    sub = ap.add_subparsers(dest="cmd", required=True)
    c = sub.add_parser("check")
    c.add_argument("--base", required=True)
    c.add_argument("--head", required=True)
    c.add_argument("--labels-json", required=True)
    c.add_argument("--repo", default=".")
    k = sub.add_parser("compute", help="print the lane the changed files need (renames count both paths)")
    k.add_argument("--base", required=True)
    k.add_argument("--head", required=True)
    k.add_argument("--repo", default=".")
    e = sub.add_parser("explain")
    e.add_argument("paths", nargs="+")
    e.add_argument("--repo", default=".")
    a = ap.parse_args(argv)

    rules = load_rules(DEFAULT_RULES) + load_product_rules(a.repo, None if a.cmd == "explain" else a.base)
    if a.cmd == "explain":
        for p in a.paths:
            print(shown(p), *file_lane(p, rules), sep="\t")
        return 0

    if a.cmd == "compute":
        print(change_lane(changed_paths(a.repo, a.base, a.head), rules)[0])
        return 0

    labels = json.loads(a.labels_json)
    if not isinstance(labels, list):
        print("::error::--labels-json must be a JSON list of label names")
        return 1
    computed, why = change_lane(changed_paths(a.repo, a.base, a.head), rules)
    ok, final, msg = decide([str(x) for x in labels], computed)
    print(why)
    print(("" if ok else "::error::") + msg)
    out = os.environ.get("GITHUB_OUTPUT")
    if out:
        with open(out, "a", encoding="utf-8") as f:
            f.write(f"lane={final}\n")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
