"""Charts for the post-notice forwarding scale study.

Reads backend/runs/notice-{small,large}/metrics.json and renders:
  1. connections.png  — per-persona standing control connections before
     vs after the coverage trim, grouped by size (the headline saving).
  2. savings.png      — mean control-plan size before/after per size with
     the relative saving labeled.
  3. delivery.png     — post-notice rows per subscriber (delivery ratio
     proxy) and per-subscriber notice latency where measured.

Usage: python3 notice_charts.py <runs_dir>
"""
import json
import sys
from pathlib import Path

import matplotlib
matplotlib.use("Agg")
import matplotlib.pyplot as plt

SIZES = ["small", "large"]
ROLES = ["subscriber", "follower"]  # the roles the trim consumes


def load(runs: Path):
    out = {}
    for size in SIZES:
        p = runs / f"notice-{size}" / "metrics.json"
        if p.exists():
            out[size] = json.loads(p.read_text())
    return out


def main(runs_dir: str):
    runs = Path(runs_dir)
    data = load(runs)
    if not data:
        sys.exit("no metrics found")
    out = runs

    # 1 + 2: standing connections before/after per size.
    fig, axes = plt.subplots(1, len(data), figsize=(6 * len(data), 4.5), squeeze=False)
    for ax, size in zip(axes[0], [s for s in SIZES if s in data]):
        m = data[size]
        consumers = [r for r in m["plans"] if r["role"] in ROLES]
        before = [r["controlBefore"] for r in consumers]
        after = [r["controlAfter"] for r in consumers]
        xs = range(len(consumers))
        ax.bar([x - 0.2 for x in xs], before, 0.4, label="before trim", color="#90a4ae")
        ax.bar([x + 0.2 for x in xs], after, 0.4, label="after trim", color="#2e7d32")
        ax.set_xticks(list(xs))
        ax.set_xticklabels([r["name"] for r in consumers], fontsize=8)
        ax.set_title(f"{size}: {m['personas']} personas / {m['relays']} relays")
        ax.set_ylabel("standing control connections")
        ax.legend(fontsize=8)
        mean_b = sum(before) / len(before)
        mean_a = sum(after) / len(after)
        saving = (mean_b - mean_a) / mean_b * 100 if mean_b else 0
        ax.set_xlabel(f"mean {mean_b:.2f} → {mean_a:.2f}  (−{saving:.0f}%)")
    fig.suptitle("Standing control connections per coverage consumer, before vs after notice coverage")
    fig.tight_layout()
    fig.savefig(out / "connections.png", dpi=140)
    print(f"wrote {out/'connections.png'}")

    # 3: delivery — notice rows per consumer + latency.
    fig, axes = plt.subplots(1, len(data), figsize=(6 * len(data), 4.5), squeeze=False)
    for ax, size in zip(axes[0], [s for s in SIZES if s in data]):
        m = data[size]
        consumers = [r for r in m["plans"] if r["role"] in ROLES]
        rows = [r["noticeRows"] for r in consumers]
        ax.bar([r["name"] for r in consumers], rows, color="#6a1b9a")
        ax.set_title(f"{size}: post-notice rows per consumer")
        ax.set_ylabel("delivered notice notifications")
        lat = m.get("notice_latency_seconds", {})
        lat_clean = {k: v for k, v in lat.items() if v >= 0}
        if lat_clean:
            mean_lat = sum(lat_clean.values()) / len(lat_clean)
            shortfall = len(lat) - len(lat_clean)
            note = f"mean latency {mean_lat*1000:.0f} ms"
            if shortfall:
                note += f" ({shortfall} consumers short)"
            ax.set_xlabel(note)
    fig.suptitle("Delivered post notices per coverage consumer")
    fig.tight_layout()
    fig.savefig(out / "delivery.png", dpi=140)
    print(f"wrote {out/'delivery.png'}")


if __name__ == "__main__":
    main(sys.argv[1] if len(sys.argv) > 1 else ".")
