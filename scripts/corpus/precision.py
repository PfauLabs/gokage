#!/usr/bin/env python3
"""Keeps the labels in step with the last run and computes the precision of each rule.

    scripts/corpus/precision.py
    scripts/corpus/precision.py --unlabelled RULE [--set corpus|heldout] [--total 40] [--per-repo 12]

TP: a maintainer would accept a change that addresses the finding. FP: the finding is wrong
about the code, or right and not worth changing there. unsure: the rest; it does not count.

Labels of findings that are gone move to labels-retired.tsv and come back with the finding.
A label follows a finding whose fingerprint changed at the same place. Only a successful run
moves labels. Those in labels-heldout.tsv never move: they measure the build that was frozen
before it saw them, and a later fix must not raise that number. The two sets are never added
up here; the test in internal/fixtures/labels_test.go sets the bar.

--unlabelled prints rows for labels.tsv in the order of their fingerprints, which are hashes,
so the first ones are a random sample. The limits count the labels that exist already.
"""
import argparse
import csv
import json
import math
import sys
from collections import Counter, defaultdict
from pathlib import Path

HERE = Path(__file__).resolve().parent
RAW = HERE / "results" / "raw"
FIELDS = ["fingerprint", "rule", "repo", "location", "label", "note"]


def read(name):
    with open(HERE / name, newline="") as f:
        return list(csv.DictReader(f, delimiter="\t", quoting=csv.QUOTE_NONE))


def write(out, rows):
    writer = csv.DictWriter(out, FIELDS, delimiter="\t", lineterminator="\n", quoting=csv.QUOTE_NONE, quotechar=None)
    writer.writeheader()
    writer.writerows(rows)


def findings(repo):
    """The findings of the last run by fingerprint, None if it failed or never ran."""
    path = RAW / f"{repo}.json"
    if not path.exists():
        return None
    out = {}
    for f in json.loads(path.read_text())["findings"]:
        at = f["location"]
        row = [f["fingerprint"], f["rule"], repo, f"{at['file']}:{at['line']}:{at['column']}", "", " ".join(f["message"].split())]
        out[f["fingerprint"]] = dict(zip(FIELDS, row))
    return out


def reconcile(rows, found):
    """Splits the rows into labels that hold and labels whose finding is gone."""
    taken = {(r["repo"], r["fingerprint"]) for r in rows}
    kept, retired = [], []
    for r in rows:
        now = found[r["repo"]]
        if now is None:
            (retired if r["gone"] else kept).append(r)
        elif r["fingerprint"] in now:
            kept.append({**r, "location": now[r["fingerprint"]]["location"]})
        else:
            same = [f for f in now.values() if (f["rule"], f["location"]) == (r["rule"], r["location"]) and (r["repo"], f["fingerprint"]) not in taken]
            if same:
                taken.add((r["repo"], same[0]["fingerprint"]))
                kept.append({**r, "fingerprint": same[0]["fingerprint"]})
            else:
                retired.append(r)
    return kept, retired


def wilson(tp, n, z=1.96):
    p = tp / n
    middle, half = p + z * z / (2 * n), z * math.sqrt(p * (1 - p) / n + z * z / (4 * n * n))
    return (middle - half) / (1 + z * z / n), (middle + half) / (1 + z * z / n)


def table(labels, heldout):
    groups = defaultdict(list)
    for which, rows in ("corpus", labels), ("heldout", heldout):
        for r in rows:
            groups[r["rule"], which].append(r)
    lines = ["| rule | set | TP | FP | unsure | precision | 95% interval | repositories |", "| --- | --- | ---: | ---: | ---: | ---: | --- | ---: |"]
    for (rule, which), rows in sorted(groups.items()):
        n = Counter(r["label"] for r in rows)
        judged = n["TP"] + n["FP"]
        low, high = wilson(n["TP"], judged) if judged else (0, 1)
        precision = f"{n['TP'] / judged:.2f}" if judged else "-"
        lines.append(f"| {rule} | {which} | {n['TP']} | {n['FP']} | {n['unsure']} | {precision} | {low:.2f}-{high:.2f} | {len({r['repo'] for r in rows})} |")
    return "\n".join(lines) + "\n"


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--unlabelled", metavar="RULE")
    parser.add_argument("--set", default="corpus", choices=["corpus", "heldout"])
    parser.add_argument("--total", type=int, default=40)
    parser.add_argument("--per-repo", type=int, default=12)
    args = parser.parse_args()

    sets = {e["name"]: e["set"] for e in read("manifest.tsv")}
    found = {name: findings(name) for name in sets}
    rows = [{**r, "gone": ""} for r in read("labels.tsv")] + [{**r, "gone": "yes"} for r in read("labels-retired.tsv")]
    for r in rows:
        if r["repo"] not in sets or r["label"] not in ("TP", "FP", "unsure") or not r["note"]:
            sys.exit(f"bad row: {r}")
    was_gone = sum(bool(r["gone"]) for r in rows)
    kept, retired = reconcile(rows, found)
    heldout = read("labels-heldout.tsv")
    back, gone = sum(bool(r["gone"]) for r in kept), sum(not r["gone"] for r in retired)
    for r in rows + kept + retired:
        r.pop("gone", None)
    for name, part in ("labels.tsv", kept), ("labels-retired.tsv", retired):
        part.sort(key=lambda r: (r["rule"], r["repo"], r["fingerprint"]))
        with open(HERE / name, "w", newline="") as f:
            write(f, part)
    print(f"{len(kept)} labels, {gone} retired now, {back} of {was_gone} back", file=sys.stderr)
    if silent := sorted({r["repo"] for r in kept if found[r["repo"]] is None}):
        print(f"NO REPORT, labels left alone: {', '.join(silent)}", file=sys.stderr)
    builds = {json.loads(p.read_text())["sha256"] for n in sets if found[n] is not None and (p := RAW / f"{n}.meta.json").exists()}
    if len(builds) > 1:
        print("WARNING: the reports come from different builds; run run.py for all repositories", file=sys.stderr)

    if args.unlabelled:
        have = {(r["repo"], r["fingerprint"]) for r in kept + heldout}
        count = Counter(r["repo"] for r in kept + heldout if r["rule"] == args.unlabelled and sets[r["repo"]] == args.set)
        rest = [f for n, fs in found.items() if fs and sets[n] == args.set for f in fs.values() if f["rule"] == args.unlabelled and (n, f["fingerprint"]) not in have]
        out = []
        for f in sorted(rest, key=lambda f: f["fingerprint"]):
            if count.total() < args.total and count[f["repo"]] < args.per_repo:
                count[f["repo"]] += 1
                out.append(f)
        write(sys.stdout, out)
        print(f"{len(rest)} findings without a label", file=sys.stderr)
        return
    text = table(kept, heldout)
    (HERE / "results" / "precision.md").write_text("Written by precision.py.\n\n" + text)
    print(text)


if __name__ == "__main__":
    main()
