"""Charts for the static-overlay study (scale-free nostr population +
hyfae overlay). Reads backend/runs/notice-static/metrics.json and renders:

  1. static_coverage.png — per static author sorted by hyfae followers:
     the power-law head gets claimant coverage, the tail keeps direct
     connections (the honest efficiency boundary).
  2. static_connections.png — per overlay node: standing control
     connections in the baseline (before notice subscriptions) vs the
     steady state (after), with the per-role means.

Usage: python3 static_charts.py <runs_dir>
"""
import json
import sys
from pathlib import Path

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt


def main(runs_dir: str):
    runs = Path(runs_dir)
    m = json.loads((runs / "notice-static" / "metrics.json").read_text())

    # 1: per static author, sorted by followers (descending) — the
    # power-law head and the long tail, with served/unserved markers.
    cov = m["coverage"]
    rows = sorted(cov.items(), key=lambda kv: (-kv[1]["followers"], kv[0]))
    names = [r[0] for r in rows]
    followers = [r[1]["followers"] for r in rows]
    served = [r[1].get("served", False) for r in rows]
    claimants = [r[1]["claimants"] for r in rows]
    fig, ax = plt.subplots(figsize=(11, 4.5))
    xs = range(len(names))
    ax.bar(xs, followers, 0.65, color="#90a4ae", label="hyfae followers")
    served_x = [x for x, s in zip(xs, served) if s]
    served_y = [followers[x] for x in served_x]
    ax.bar(served_x, served_y, 0.65, color="#2e7d32", label="covered (≥2 claimants)")
    ax.plot(xs, claimants, "o", color="#6a1b9a", markersize=4, label="assigned claimants")
    ax.set_xticks(list(xs))
    ax.set_xticklabels(names, rotation=90, fontsize=7)
    ax.set_ylabel("hyfae followers")
    head = sum(1 for s in served if s)
    tail = len(names) - head
    ax.set_title(f"static authors by popularity: {head} covered (≥2 claimants), {tail} tail (direct connections kept)")
    ax.legend(fontsize=8)
    fig.tight_layout()
    fig.savefig(runs / "static_coverage.png", dpi=140)
    print(f"wrote {runs/'static_coverage.png'}")

    # 2: standing control connections per overlay node, baseline vs
    # steady state.
    before = {r["name"]: r["control"] for r in m["plans_before"]}
    after = {r["name"]: r["control"] for r in m["plans_after"]}
    order = sorted(before.keys(), key=lambda n: (m["plans_after"] and n) or n)
    role = {r["name"]: r["role"] for r in m["plans_before"]}
    order = sorted(before.keys(), key=lambda n: (role.get(n, ""), n))
    labels = order
    bvals = [before[n] for n in order]
    avals = [after.get(n, 0) for n in order]
    fig, ax = plt.subplots(figsize=(11, 4.5))
    xs = range(len(labels))
    ax.bar([x - 0.2 for x in xs], bvals, 0.4, label="baseline (before notice subscriptions)", color="#90a4ae")
    ax.bar([x + 0.2 for x in xs], avals, 0.4, label="steady state (after coverage + notice leg)", color="#2e7d32")
    ax.set_xticks(list(xs))
    ax.set_xticklabels([f"{n}\n{role.get(n,'')}" for n in labels], fontsize=7)
    mean_b = sum(bvals) / len(bvals)
    mean_a = sum(avals) / len(avals)
    saving = (mean_b - mean_a) / mean_b * 100 if mean_b else 0
    ax.set_ylabel("standing control connections")
    ax.set_title(f"overlay standing connections: mean {mean_b:.1f} → {mean_a:.1f} (−{saving:.0f}%) while carrying the same reads")
    ax.legend(fontsize=8)
    fig.tight_layout()
    fig.savefig(runs / "static_connections.png", dpi=140)
    print(f"wrote {runs/'static_connections.png'}")


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else ".")
