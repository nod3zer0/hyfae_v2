#!/usr/bin/env python3
"""Ticket 11 before/after figure: extract the scripted probes from the
four validation rundirs and render the comparison figure.

The traces this reads are REAL hyfsim runs, not a synthetic trace (the
degradation clause was not needed): the scenarios are fully scripted
(deterministic to a rerun: identical probe values twice), once against
the pre-effort engine (jj workspace at fc06866f + the harness patch)
and once against the SL engine, with the same run.yaml each time.

Probes per run (read from events.jsonl, the act log):
  - the LAST rating.trustForPerson act: the viewer's read of the
    boosted/dissented author under the scenario's tag.
  - the LAST rating.friendAgreements act: the friends-split fused
    opinion (belief, disbelief, uncertainty) on the target post
    (SL engine only; the field did not exist pre-effort).

Usage: validation/compare.py [--runs DIR] [--out DIR]

Color notes (dataviz skill): #2a78d6/#eb6834 validated as the
categorical pair (validator: PASS in light mode). Blue reads as "the
SL engine's output" in both panels (author trust in (a), belief mass
in (b)); orange keeps a single identity — disbelief — by NOT being
used for the pre-effort series (that one is a hatched gray baseline:
a retired bar, texture carrying state so color is never alone). The
uncertainty mass is the diverging composition's neutral gray midpoint
by design; its contrast WARN is discharged by the inside segment
labels and the bottom legend, never color alone.
"""

import argparse
import json
import os
import sys

import matplotlib

matplotlib.use("Agg")
import matplotlib.pyplot as plt

C_NEW = "#2a78d6"   # SL engine / belief mass (validated slot 1)
C_OLD = "#eb6834"   # disbelief mass (validated slot 2, single identity)
C_U = "#b9b8b2"     # neutral uncertainty midpoint (labels in ink, per WARN)
C_BASE = "#c9c8c2"  # pre-effort baseline bars (hatched)
INK = "#0b0b0b"
INK2 = "#52514e"
SURFACE = "#fcfcfb"

SCENARIOS = [
    ("astroturf", "astroturf ring\n(5 echo accounts)", "crypto"),
    ("dissenter", "trusted dissenter\nvs lukewarm majority", "health"),
]


def last_act(events_path, op):
    """The final act event for op with a response (the run's probe)."""
    found = None
    with open(events_path) as fh:
        for line in fh:
            e = json.loads(line)
            if e.get("kind") == "act" and e.get("op") == op and e.get("response"):
                found = e
    return found


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--runs", default=os.path.expanduser("~/hyfsim_runs/sl-validation"))
    ap.add_argument("--out", default=os.path.dirname(os.path.abspath(__file__)))
    args = ap.parse_args()

    trust = {}   # (scenario, "old"|"new") -> P
    split = {}   # scenario -> (b, d, u)
    for key, _title, tag in SCENARIOS:
        for engine in ("old", "new"):
            ev = last_act(os.path.join(args.runs, f"{key}-{engine}", "events.jsonl"),
                          "trustForPerson")
            if ev is None:
                sys.exit(f"missing trustForPerson probe in {key}-{engine}")
            trust[(key, engine)] = ev["response"]["trust"][tag]
        ev = last_act(os.path.join(args.runs, f"{key}-new", "events.jsonl"),
                      "friendAgreements")
        if ev is None:
            sys.exit(f"missing friendAgreements probe in {key}-new")
        s = ev["response"]["split"]
        split[key] = (s["belief"], s["disbelief"], s["uncertainty"])

    # ---- results table (also the caption's numbers) ----
    print(f"{'scenario':<36}{'pre-effort':>12}{'SL engine':>12}")
    for key, title, _tag in SCENARIOS:
        print(f"{title.splitlines()[0]:<36}{trust[(key, 'old')]:>12.3f}{trust[(key, 'new')]:>12.3f}")
    for key, _title, _tag in SCENARIOS:
        b, d, u = split[key]
        print(f"{key} split (SL): b={b:.3f} d={d:.3f} u={u:.3f}")

    # ---- figure ----
    plt.rcParams.update({
        "font.size": 9, "figure.facecolor": SURFACE, "axes.facecolor": SURFACE,
        "axes.edgecolor": INK2, "axes.labelcolor": INK,
        "xtick.color": INK, "ytick.color": INK, "text.color": INK,
    })
    fig, (ax1, ax2) = plt.subplots(
        1, 2, figsize=(6.4, 3.0), width_ratios=[1.15, 1],
        gridspec_kw={"wspace": 0.5})

    # (a) the viewer's read of the author, pre-effort vs SL engine.
    x = range(len(SCENARIOS))
    w = 0.34
    old_pos = [xi - (w + 0.04) / 2 for xi in x]
    new_pos = [xi + (w + 0.04) / 2 for xi in x]
    vals_old = [trust[(key, "old")] for key, _t, _g in SCENARIOS]
    vals_new = [trust[(key, "new")] for key, _t, _g in SCENARIOS]
    bars_old = ax1.bar(old_pos, vals_old, width=w, facecolor=C_BASE,
                       edgecolor=INK2, linewidth=0.8, hatch="//",
                       label="pre-effort (weighted average)")
    bars_new = ax1.bar(new_pos, vals_new, width=w, facecolor=C_NEW,
                       label="subjective-logic engine")
    for b, v in zip(list(bars_old) + list(bars_new), vals_old + vals_new):
        ax1.text(b.get_x() + b.get_width() / 2, v + 0.02, f"{v:.2f}",
                 ha="center", va="bottom", fontsize=8, color=INK)
    ax1.axhline(0.5, color=INK2, lw=1, ls=(0, (4, 3)))
    ax1.text(1.44, 0.52, "base rate $a = 0.5$", fontsize=7.5, color=INK2,
             ha="right")
    ax1.set_xticks(list(x))
    ax1.set_xticklabels([t for _k, t, _g in SCENARIOS], fontsize=7)
    ax1.set_ylim(0, 1.08)
    ax1.set_ylabel("trust in the author $P = b + a\\,u$", fontsize=8.5)
    ax1.tick_params(axis="y", labelsize=8)
    ax1.legend(fontsize=7.5, frameon=False, ncol=1, loc="upper center",
               bbox_to_anchor=(0.5, -0.34), handlelength=1.6)
    ax1.set_title("(a) author trust on the same scripted trace", fontsize=9)

    # (b) the fused opinion on the target post (SL engine): belief /
    # disbelief as a diverging pair, uncertainty the neutral midpoint
    # mass. Row order mirrors (a) left to right.
    for i, (key, _title, _g) in enumerate(SCENARIOS):
        row = len(SCENARIOS) - 1 - i
        b, d, u = split[key]
        left = 0.0
        for val, color, name in [(b, C_NEW, "belief"), (u, C_U, "uncertainty"),
                                 (d, C_OLD, "disbelief")]:
            ax2.barh(row, val, left=left, height=0.5, facecolor=color,
                     edgecolor=SURFACE, linewidth=1.5,
                     label=name if i == 0 else None)
            if val > 0.12:
                ax2.text(left + val / 2, row, f"{val:.2f}", ha="center",
                         va="center", fontsize=8,
                         color=SURFACE if color != C_U else INK)
            elif val > 0.02:
                ax2.text(left + val + 0.015, row, f"{val:.2f}", ha="left",
                         va="center", fontsize=8, color=INK)
            left += val
    ax2.set_yticks(list(reversed(range(len(SCENARIOS)))))
    ax2.set_yticklabels([t.splitlines()[0] for _k, t, _g in SCENARIOS],
                        fontsize=8)
    ax2.set_xlim(0, 1.0)
    ax2.set_ylim(-0.5, len(SCENARIOS) - 0.5)
    ax2.set_xlabel("fused opinion on the target post", fontsize=8.5)
    ax2.tick_params(axis="x", labelsize=8)
    ax2.legend(fontsize=7.5, frameon=False, ncol=3, loc="upper center",
               bbox_to_anchor=(0.5, -0.38), handlelength=1.4,
               columnspacing=1.2)
    ax2.set_title("(b) dependence-discounted fusion (SL)", fontsize=9)

    fig.savefig(os.path.join(args.out, "fig-before-after.pdf"),
                bbox_inches="tight")
    fig.savefig(os.path.join(args.out, "fig-before-after.png"),
                dpi=200, bbox_inches="tight")
    print(f"figure written to {args.out}/fig-before-after.pdf/.png")


if __name__ == "__main__":
    main()
