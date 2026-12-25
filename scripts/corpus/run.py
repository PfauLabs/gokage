#!/usr/bin/env python3
"""Runs a gokage binary over the pinned repositories of manifest.tsv.

    scripts/corpus/run.py --gokage PATH [--set corpus|heldout] [--skip NAME ...] [NAME ...]

Missing repositories are fetched into ~/.cache/gokage-corpus/repos. Reports go to
results/raw/<name>.json, what is known about each run to results/raw/<name>.meta.json, and a
table to results/<set>.md. A run that fails leaves no report behind, so that precision.py
cannot take its findings for gone, and makes this script exit with 1.

Held-out repositories run only with `--set heldout`. Do that with a frozen build: once
somebody has changed a rule after seeing their findings, they are no longer held out.
"""
import argparse
import csv
import hashlib
import json
import os
import re
import subprocess
import sys
import threading
import time
from collections import Counter
from pathlib import Path

HERE = Path(__file__).resolve().parent
RAW = HERE / "results" / "raw"
REPOS = Path.home() / ".cache" / "gokage-corpus" / "repos"


def git(root, *args):
    return subprocess.run(["git", "-C", str(root), *args], check=True, capture_output=True, text=True).stdout


def checkout(entry):
    root = REPOS / entry["name"]
    if not (root / ".git").exists():
        root.mkdir(parents=True)
        git(root, "init", "-q")
        git(root, "remote", "add", "origin", entry["url"])
        git(root, "fetch", "-q", "--depth", "1", "origin", entry["commit"])
        git(root, "checkout", "-q", "FETCH_HEAD")
    if git(root, "rev-parse", "HEAD").strip() != entry["commit"] or git(root, "status", "--porcelain"):
        sys.exit(f"{root} is not a clean checkout of {entry['commit']}; remove it to fetch it again")
    return root


def kloc(root):
    """Thousands of lines of Go that are not blank: production and test code."""
    lines = Counter()
    for name in git(root, "ls-files", "-z", "*.go").split("\0"):
        if name and not {"vendor", "testdata"} & set(Path(name).parts) and (root / name).is_file():
            with open(root / name, errors="replace") as f:
                lines[name.endswith("_test.go")] += sum(1 for line in f if line.strip())
    return round(lines[False] / 1000, 1), round(lines[True] / 1000, 1)


def run(command, env, timeout):
    """Exit code, output, errors, seconds and the memory of the largest process in MB."""
    start = time.monotonic()
    p = subprocess.Popen(command, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, env={**os.environ, **env})
    timer = threading.Timer(timeout, p.kill)
    timer.start()
    errors = []
    reader = threading.Thread(target=lambda: errors.append(p.stderr.read()))
    reader.start()
    out = p.stdout.read()
    reader.join()
    _, status, usage = os.wait4(p.pid, 0)
    timer.cancel()
    p.returncode = os.waitstatus_to_exitcode(status)
    unit = 1 << 20 if sys.platform == "darwin" else 1 << 10
    return p.returncode, out, errors[0], round(time.monotonic() - start, 1), usage.ru_maxrss // unit


def check(entry, args):
    root = checkout(entry)
    words = entry["args"].split()
    env = dict(w.split("=", 1) for w in words if re.match(r"[A-Z_]+=", w))  # as a shell reads `CGO_ENABLED=0 gokage ...`
    flags = [w for w in words if w.split("=")[0] not in env]
    command = [args.gokage, "check", str(root), "--profile", "all", "--format", "json", *flags]
    code, out, err, seconds, memory = run(command, env, args.timeout)
    report = RAW / f"{entry['name']}.json"
    report.unlink(missing_ok=True)
    counts = None
    if code in (0, 1):
        counts = Counter(f["rule"] for f in json.loads(out)["findings"])
        report.write_text(out)
    production, tests = kloc(root)
    meta = {
        "commit": entry["commit"], "gokage": args.version, "sha256": args.sha256, "exit": code, "seconds": seconds,
        "memory_mb": memory, "kloc": production, "kloc_test": tests, "findings": counts, "stderr": err.splitlines()[-20:],
    }
    (RAW / f"{entry['name']}.meta.json").write_text(json.dumps(meta, indent=1) + "\n")
    if git(root, "status", "--porcelain"):
        sys.exit(f"gokage changed {root}")
    return meta


def table(entries):
    metas = {e["name"]: json.loads(p.read_text()) for e in entries if (p := RAW / f"{e['name']}.meta.json").exists()}
    rules = sorted({r for m in metas.values() for r in m["findings"] or ()})
    head = ["repository", "kind", "KLOC", "test KLOC", "seconds", "MB", "exit", *rules]
    rows = [head, ["---"] * 2 + ["---:"] * (len(head) - 2)]
    for e in entries:
        if m := metas.get(e["name"]):
            found = [m["findings"].get(r, 0) for r in rules] if m["findings"] is not None else ["-"] * len(rules)
            code = m["exit"] if m["exit"] in (0, 1) else f"**FAILED {m['exit']}**"
            rows.append([e["name"], e["kind"], m["kloc"], m["kloc_test"], m["seconds"], m["memory_mb"], code, *found])
    builds = sorted({f"{m['gokage']} ({m['sha256'][:12]})" for m in metas.values()})
    lines = ["Written by run.py. Builds: " + ", ".join(builds), ""]
    return "\n".join(lines + ["| " + " | ".join(map(str, r)) + " |" for r in rows]) + "\n"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--gokage", required=True, help="binary to run")
    parser.add_argument("--set", default="corpus", choices=["corpus", "heldout"])
    parser.add_argument("--skip", action="append", default=[], metavar="NAME")
    parser.add_argument("--timeout", type=int, default=1800, help="seconds for one repository")
    parser.add_argument("names", nargs="*")
    args = parser.parse_args()
    with open(HERE / "manifest.tsv", newline="") as f:
        entries = [e for e in csv.DictReader(f, delimiter="\t") if e["set"] == args.set]
    if unknown := {*args.names, *args.skip} - {e["name"] for e in entries}:
        sys.exit(f"not in the {args.set} set: {', '.join(sorted(unknown))}")
    args.version = subprocess.run([args.gokage, "--version"], check=True, capture_output=True, text=True).stdout.strip()
    args.sha256 = hashlib.sha256(Path(args.gokage).read_bytes()).hexdigest()
    RAW.mkdir(parents=True, exist_ok=True)
    failed = []
    for e in entries:
        if e["name"] in args.skip or args.names and e["name"] not in args.names:
            continue
        meta = check(e, args)
        print(f"{e['name']}: exit {meta['exit']}, {meta['seconds']} s", file=sys.stderr)
        if meta["findings"] is None:
            failed.append(e["name"])
            print("\n".join(meta["stderr"]), file=sys.stderr)
    text = table(entries)
    (HERE / "results" / f"{args.set}.md").write_text(text)
    print(text)
    if failed:
        sys.exit(f"FAILED: {', '.join(failed)}")


if __name__ == "__main__":
    main()
