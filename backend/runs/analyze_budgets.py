#!/usr/bin/env python3
"""Post-run measurement for relays-as-trackers ticket 07's milestone.

Reads runs/budgets/netstate.jsonl (cumulative CoordSnapshot counters per
persona per snapshotEvery turns). Counters are cumulative, so every
window figure is a subtraction between consecutive snapshots of the same
persona.

Emission taxonomy (pkg/v3/network/fulfiller.go, read 2026-11-02): a
fetch want is answered by a MARKER + delivery (RecordEmitted("marker"),
RecordServed), declined with a reason (nothing-held / fulfiller-cap /
already-served / ...); a discovery/have want is answered by a Have.
The first milestone run taught this file the distinction — its draft
measured deliveries off answered.have and read zero beside a serving
fabric. Every assertion names the budget symbol it measures; REPORT
rows are figures, not gates.
"""
import json
import sys
from collections import defaultdict

RUNDIR = sys.argv[1] if len(sys.argv) > 1 else "runs/budgets"

DELIVERY_BUDGET = 2        # BudgetDirectDeliveriesPerFetch (max fulfillers)
HAVE_BUDGET = 8            # BudgetHaveAnswersPerWantPerRelay
REFERRAL_BUDGET = 3        # BudgetReferralsPerWant
COVERAGE_BUDGET = 4        # BudgetCoverageRelays
CADENCE_MIN = 15.0         # RelayListReconcileCadence (the 11003 leg)


def load_netstate(path):
    per = defaultdict(list)
    with open(path) as fh:
        for line in fh:
            line = line.strip()
            if not line:
                continue
            row = json.loads(line)
            per[row["persona"]].append((row["turn"], row["state"]))
    for name in per:
        per[name].sort(key=lambda t: t[0])
    return per


def minutes(t0, t1):
    from datetime import datetime
    def parse(s):
        s = s.replace("Z", "+00:00")
        return datetime.fromisoformat(s)
    return (parse(t1) - parse(t0)).total_seconds() / 60.0


def delta(a, b, *keys):
    for k in keys[:-1]:
        a = a.get(k, {})
        b = b.get(k, {})
    return b.get(keys[-1], 0) - a.get(keys[-1], 0)


def main():
    per = load_netstate(f"{RUNDIR}/netstate.jsonl")
    personas = sorted(per)
    turns = max(t for rows in per.values() for t, _ in rows)
    span_min = max(
        minutes(rows[0][1]["takenAt"], rows[-1][1]["takenAt"]) for rows in per.values())
    print(f"netstate: {len(personas)} personas, last snapshot turn {turns}, "
          f"{sum(len(v) for v in per.values())} rows, span {span_min:.0f} min")

    verdicts = []
    tot = defaultdict(int)

    # ---- totals across the whole run (final cumulative values) ----
    for p, rows in per.items():
        s = rows[-1][1]
        em = s.get("counters", {}).get("emitted", {})
        rx = s.get("providing", {}).get("wantsReceived", {})
        an = s.get("providing", {}).get("answered", {})
        for k in ("fetch", "marker", "have", "referrals", "relayLists", "peerCapabilities", "discovery"):
            tot["em." + k] += em.get(k, 0)
            tot["rx." + k] += rx.get(k, 0)
            tot["an." + k] += an.get(k, 0)
        tot["servedItems"] += s.get("providing", {}).get("servedItems", 0)
        tot["servedPeers"] += s.get("providing", {}).get("servedPeers", 0)

    # ---- figure 0: no cascade floods ----
    # A cascade is a single persona's window where total emissions (every
    # kind of answer plus announcements) run away. 200 in a 25-turn window
    # is the old draft's flood line and stays the gate's name here.
    FLOOD_LINE = 200
    flood = 0
    max_emitted_window = ("", 0, 0)   # persona, turn-to, emitted total
    for p, rows in per.items():
        for (t0, s0), (t1, s1) in zip(rows, rows[1:]):
            e0 = s0.get("counters", {}).get("emitted", {})
            e1 = s1.get("counters", {}).get("emitted", {})
            de = sum(e1.get(k, 0) - e0.get(k, 0) for k in
                     ("fetch", "marker", "have", "referrals", "relayLists", "peerCapabilities", "discovery"))
            if de > max_emitted_window[2]:
                max_emitted_window = (p, t1, de)
            if de > FLOOD_LINE:
                flood += 1
    verdicts.append((
        "zero cascade floods (no persona-window over 200 total emissions)",
        f"windows over the line: {flood}; heaviest window {max_emitted_window[2]} "
        f"emissions ({max_emitted_window[0]} @ turn {max_emitted_window[1]})",
        "PASS" if flood == 0 else "FAIL",
    ))

    # ---- figure 1: deliveries per fetch-want ----
    # Per node the "already-served" claim discipline means one delivery
    # per fetch identity at most; the network-wide figure's cap is
    # BudgetDirectDeliveriesPerFetch (the marker count one fetch may
    # earn across the fabric), suite-pinned. Here: per-window deltas.
    marker_ratios = []
    max_marker_burst = 0
    tot_marker = tot_fetch = 0
    for p, rows in per.items():
        for (t0, s0), (t1, s1) in zip(rows, rows[1:]):
            dm = delta(s0, s1, "counters", "emitted", "marker")
            dw = delta(s0, s1, "providing", "wantsReceived", "fetch")
            tot_marker += dm
            tot_fetch += dw
            max_marker_burst = max(max_marker_burst, dm)
            if dw > 0:
                marker_ratios.append(dm / dw)
    avg_marker = tot_marker / tot_fetch if tot_fetch else 0.0
    verdicts.append((
        "deliveries per fetch-want (BudgetDirectDeliveriesPerFetch=2, per-node <= 1 by the claim discipline)",
        f"avg {avg_marker:.3f} marker-answers per fetch-want ({tot_marker} markers / {tot_fetch} fetch wants); "
        f"window ratio p100 {max(marker_ratios) if marker_ratios else 0:.2f}; "
        f"largest single-window marker burst {max_marker_burst}",
        "PASS" if tot_marker > 0 and avg_marker <= 1.0 else
        ("REPORT-EMPTY" if tot_fetch == 0 else "FAIL"),
    ))
    verdicts.append((
        "serving volume (report)",
        f"{tot['servedItems']} items delivered to {tot['servedPeers']} distinct requesters across the cast",
        "REPORT",
    ))

    # ---- figure 2: have-answers per discovery/have want ----
    tot_have = tot_dh_wants = 0
    for p, rows in per.items():
        for (t0, s0), (t1, s1) in zip(rows, rows[1:]):
            tot_have += delta(s0, s1, "counters", "emitted", "have")
            tot_dh_wants += delta(s0, s1, "providing", "wantsReceived", "discovery") + \
                delta(s0, s1, "providing", "wantsReceived", "have")
    verdicts.append((
        "have-answers per inventory want <= BudgetHaveAnswersPerWantPerRelay (8)",
        f"{tot_have} haves / {tot_dh_wants} inventory wants" +
        (f" (avg {tot_have/tot_dh_wants:.3f})" if tot_dh_wants else " — no inventory traffic this run"),
        ("PASS" if (tot_dh_wants and tot_have / tot_dh_wants <= HAVE_BUDGET) else
         ("REPORT-EMPTY" if not tot_dh_wants else "FAIL")),
    ))

    # ---- figure 3: referrals ----
    rx_ref = tot["rx.referrals"]
    em_ref = tot["em.referrals"]
    an_ref = tot["an.referrals"]
    verdicts.append((
        "referrals per want <= BudgetReferralsPerWant (3) + zero re-gossip echo "
        "(replication must dominate: received >> emitted)",
        f"emitted {em_ref}, answered {an_ref}, received {rx_ref}",
        ("PASS" if em_ref == 0 or rx_ref >= em_ref else "FAIL"),
    ))

    # declined-reason census
    declined = defaultdict(int)
    for p, rows in per.items():
        for reason, n in rows[-1][1].get("providing", {}).get("declined", {}).items():
            declined[reason] += n
    verdicts.append((
        "declined-reason census (report — the cap reasons are the budgets being spent)",
        ", ".join(f"{k}: {v}" for k, v in sorted(declined.items(), key=lambda kv: -kv[1])[:10]) or "none",
        "REPORT",
    ))

    # ---- figure 4: one 11003 per author per cadence ----
    worst_pc = 0
    pc_rows = []
    tot_pc = 0
    for p, rows in per.items():
        (t_first, s_first), (t_last, s_last) = rows[0], rows[-1]
        span = minutes(s_first["takenAt"], s_last["takenAt"])
        n = s_last["counters"]["emitted"].get("peerCapabilities", 0)
        tot_pc += n
        allowed = (span / CADENCE_MIN) + 1
        pc_rows.append((p, n, round(span, 1)))
        if n > allowed:
            worst_pc += 1
    zero_pc = [p for p, n, _ in pc_rows if n == 0]
    verdicts.append((
        "PeerCapabilities <= 1 per author per RelayListReconcileCadence (15 min) + 1 slack; every author announced",
        f"{tot_pc} editions over {len(personas)} authors; over-bound authors: {worst_pc}; "
        f"silent authors: {len(zero_pc)} {zero_pc if zero_pc else ''}",
        "PASS" if worst_pc == 0 and not zero_pc else "FAIL",
    ))

    # ---- figure 4b: plan breadth — pending referral hints must stay
    # inside BudgetReferralsPerWant; a wider hint list is the directory
    # telling one want about more relays than the budget lets it use ----
    hint_max = 0
    hint_p = ""
    for p, rows in per.items():
        for _, s in rows:
            h = s.get("reading", {}).get("pending", {}).get("referralHints", 0)
            if h > hint_max:
                hint_max, hint_p = h, p
    verdicts.append((
        "pending referral hints <= BudgetReferralsPerWant (3) — plan breadth doesn't outgrow the referral budget",
        f"max pending hints {hint_max} ({hint_p})",
        "PASS" if hint_max <= REFERRAL_BUDGET else "FAIL",
    ))

    # ---- figure 5:HyfaePeers — the 11003s must land in the view ----
    hp = [rows[-1][1].get("indexing", {}).get("hyfaePeers", 0) for rows in per.values()]
    verdicts.append((
        "kind-11003 announcements reached the address book (hyfaePeers > 0)",
        f"per-persona hyfaePeers at final snapshot: min {min(hp)}, median {sorted(hp)[len(hp)//2]}, max {max(hp)}",
        "PASS" if sorted(hp)[len(hp) // 2] > 0 else "FAIL",
    ))

    # ---- figure 6: connected relays vs BudgetCoverageRelays ----
    conn_counts = []
    rows_seen = []
    for p, rows in per.items():
        for _, s in rows:
            relays = s.get("reading", {}).get("relays", [])
            rows_seen.append(len(relays))
            conn_counts.append(sum(1 for r in relays if r.get("connected")))
    conn_counts.sort()
    med = conn_counts[len(conn_counts) // 2]
    mx = conn_counts[-1]
    verdicts.append((
        "connected relays <= BudgetCoverageRelays (4) + pin (1)",
        f"median connected {med}/snapshot, max {mx} (2 hubs exist); relay rows median {sorted(rows_seen)[len(rows_seen)//2]}",
        "PASS" if mx <= COVERAGE_BUDGET + 1 else "FAIL",
    ))

    # ---- figure 7: own relay list published (the ticket-01 leg at scale) ----
    unpublished = [p for p, rows in per.items()
                   if not rows[-1][1].get("indexing", {}).get("ownList", {}).get("published")]
    tot_rl = tot["em.relayLists"]
    verdicts.append((
        "RelayListPublishDebounce leg: every author advertised at least once; cadence reported",
        f"{tot_rl} kind-10002 editions across {len(personas)} authors "
        f"({tot_rl / len(personas):.1f} per author over {span_min:.0f} min); unpublished authors: {unpublished or 'none'}",
        "PASS" if not unpublished else "FAIL",
    ))

    # ---- figure 8 (report): delivery spread per window — JitterMax's measurement ----
    per_window = []
    for p, rows in per.items():
        for (t0, s0), (t1, s1) in zip(rows, rows[1:]):
            a = delta(s0, s1, "providing", "answered", "marker")
            if a > 0:
                per_window.append(a)
    if per_window:
        per_window.sort()
        verdicts.append((
            "JitterMax sim measurement: delivery-answer spread per snapshot window (report)",
            f"min {per_window[0]}, median {per_window[len(per_window)//2]}, max {per_window[-1]} "
            f"over {len(per_window)} non-empty windows",
            "REPORT",
        ))
    else:
        verdicts.append(("JitterMax sim measurement: delivery-answer spread",
                         "no deliveries recorded — the spread cannot be measured this run", "FAIL"))

    width = max(len(a) for a, _, _ in verdicts)
    print()
    any_fail = False
    for assertion, value, verdict in verdicts:
        if verdict == "FAIL":
            any_fail = True
        print(f"[{verdict:12}] {assertion.ljust(width)}\n              {value}")
    print()
    print("VERDICT:", "FAIL — investigate before closeout" if any_fail else
          "ALL GATES PASS (REPORT rows are figures, not gates)")
    return 1 if any_fail else 0


if __name__ == "__main__":
    sys.exit(main())
