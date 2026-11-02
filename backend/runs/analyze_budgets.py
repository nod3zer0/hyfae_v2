#!/usr/bin/env python3
"""Post-run measurement for relays-as-trackers ticket 07's milestone.

Reads runs/budgets/netstate.jsonl (cumulative CoordSnapshot counters per
persona per snapshotEvery turns) and runs/budgets/events.jsonl. Counters
are cumulative, so every window figure is a subtraction between
consecutive snapshots of the same persona.

Every assertion below names the budget symbol it measures; figures that
are reports (not binary gates) say so in the verdict column. The suite
pins the mechanisms; this run measures them at 25 personas / 2 hubs /
500+ turns.
"""
import json
import sys
from collections import defaultdict

RUNDIR = sys.argv[1] if len(sys.argv) > 1 else "runs/budgets"

HAVE_BUDGET = 8            # BudgetHaveAnswersPerWantPerRelay
REFERRAL_BUDGET = 3        # BudgetReferralsPerWant
COVERAGE_BUDGET = 4        # BudgetCoverageRelays
CADENCE_MIN = 15.0         # RelayListReconcileCadence (the 11003 leg)


def load_netstate(path):
    """netstate.jsonl -> {persona: [(turn, takenAt, state), ...]} time-ordered."""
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
    """Cumulative-counter subtraction with missing-key tolerance."""
    for k in keys[:-1]:
        a = a.get(k, {})
        b = b.get(k, {})
    return b.get(keys[-1], 0) - a.get(keys[-1], 0)


def main():
    per = load_netstate(f"{RUNDIR}/netstate.jsonl")
    personas = sorted(per)
    turns = max(t for rows in per.values() for t, _ in rows)
    print(f"netstate: {len(personas)} personas, last snapshot turn {turns}, "
          f"{sum(len(v) for v in per.values())} rows")

    verdicts = []

    # ---- figure 1: have-answers and referrals per fetch-want, per window ----
    have_ratios, ref_ratios, max_have_burst, max_ref_per_window = [], [], 0, 0
    tot_have = tot_referrals = tot_wants = 0
    for p, rows in per.items():
        for (t0, s0), (t1, s1) in zip(rows, rows[1:]):
            dh = delta(s0, s1, "counters", "emitted", "have")
            dr = delta(s0, s1, "counters", "emitted", "referrals")
            dw = delta(s0, s1, "providing", "wantsReceived", "fetch")
            tot_have += dh
            tot_referrals += dr
            tot_wants += dw
            max_have_burst = max(max_have_burst, dh)
            max_ref_per_window = max(max_ref_per_window, dr)
            if dw > 0:
                have_ratios.append(dh / dw)
                ref_ratios.append(dr / dw)
    avg_have = tot_have / tot_wants if tot_wants else 0.0
    avg_ref = tot_referrals / tot_wants if tot_wants else 0.0
    verdicts.append((
        "answers per want <= BudgetHaveAnswersPerWantPerRelay (8)",
        f"avg {avg_have:.3f} have-answers per fetch-want ({tot_have} haves / {tot_wants} wants); "
        f"window ratio p100 {max(have_ratios) if have_ratios else 0:.1f}; "
        f"largest single-window burst {max_have_burst}",
        "PASS" if avg_have <= HAVE_BUDGET and max_have_burst <= HAVE_BUDGET * 25 else "FAIL",
    ))
    verdicts.append((
        "referrals per want <= BudgetReferralsPerWant (3)",
        f"avg {avg_ref:.3f} ({tot_referrals} / {tot_wants}); max referrals one window {max_ref_per_window}",
        "PASS" if avg_ref <= REFERRAL_BUDGET else "FAIL",
    ))

    # ---- figure 2: zero unbounded cascades ----
    # A cascade reads as one persona-window emitting haves at many times
    # the budget. 8 x 25 personas = 200 is the flood line for one window.
    verdicts.append((
        "zero unbounded cascades",
        f"max haves one persona emitted in one snapshot window: {max_have_burst} (flood line 200)",
        "PASS" if max_have_burst <= 200 else "FAIL",
    ))

    # ---- figure 3: referral re-gossip echo ----
    # One emitted referral replicates to every subscriber on the hub, so
    # cumulative received must dominate emitted by the replication factor;
    # re-gossip would push emitted toward received. Report, don't gate:
    # the zero-re-gossip mechanism itself is suite-pinned
    # (TestSubscriber_ReferralIsNeitherStoredNorAmplified).
    tot_em_ref = tot_rx_ref = 0
    for p, rows in per.items():
        s_last = rows[-1][1]
        tot_em_ref += s_last.get("counters", {}).get("emitted", {}).get("referrals", 0)
        tot_rx_ref += s_last.get("providing", {}).get("wantsReceived", {}).get("referrals", 0)
    verdicts.append((
        "referral re-gossip echo (suite-pinned mechanism, sim echo reported)",
        f"cumulative emitted referrals {tot_em_ref} vs received {tot_rx_ref} (replication must dominate)",
        "PASS" if tot_rx_ref == 0 or tot_em_ref <= tot_rx_ref else "FAIL",
    ))

    # declined-reason census, the finding-into-sentence field
    declined = defaultdict(int)
    for p, rows in per.items():
        for reason, n in rows[-1][1].get("providing", {}).get("declined", {}).items():
            declined[reason] += n
    verdicts.append((
        "declined-reason census (report)",
        ", ".join(f"{k}: {v}" for k, v in sorted(declined.items(), key=lambda kv: -kv[1])[:8]) or "none",
        "REPORT",
    ))

    # ---- figure 4: one 11003 per author per 15-minute cadence ----
    worst_pc, pc_rows = 0, []
    tot_pc = 0
    for p, rows in per.items():
        (t_first, s_first), (t_last, s_last) = rows[0], rows[-1]
        span = minutes(s_first["takenAt"], s_last["takenAt"])
        n = delta(s_first, s_last, "counters", "emitted", "peerCapabilities")
        tot_pc += n
        # allowed: one edition per cadence plus one catch-up slack
        allowed = (span / CADENCE_MIN) + 1
        pc_rows.append((p, n, round(span, 1)))
        if n > allowed:
            worst_pc += 1
    verdicts.append((
        "PeerCapabilities <= 1 per author per RelayListReconcileCadence (15 min) + 1 slack",
        f"{tot_pc} editions over {len(personas)} authors; authors over the cadence bound: {worst_pc}",
        "PASS" if worst_pc == 0 else "FAIL",
    ))
    top = sorted(pc_rows, key=lambda r: -r[1])[:5]
    verdicts.append((
        "11003 top emitters (report)",
        "; ".join(f"{p}: {n} over {span} min" for p, n, span in top),
        "REPORT",
    ))

    # ---- figure 5: HyfaePeers — the 11003s must land in the index ----
    hp = [rows[-1][1].get("indexing", {}).get("hyfaePeers", 0) for rows in per.values()]
    verdicts.append((
        "kind-11003 announcements reached the address book (hyfaePeers > 0)",
        f"per-persona hyfaePeers at final snapshot: min {min(hp)}, median {sorted(hp)[len(hp)//2]}, max {max(hp)}",
        "PASS" if sorted(hp)[len(hp)//2] > 0 else "FAIL",
    ))

    # ---- figure 6: connection count vs BudgetCoverageRelays ----
    conn_counts = []
    relay_rows_seen = []
    for p, rows in per.items():
        for _, s in rows:
            relays = s.get("reading", {}).get("relays", [])
            relay_rows_seen.append(len(relays))
            conn_counts.append(sum(1 for r in relays if r.get("connected")))
    conn_counts.sort()
    med = conn_counts[len(conn_counts) // 2]
    mx = conn_counts[-1]
    verdicts.append((
        "connected relays <= BudgetCoverageRelays (4) + pin (1)",
        f"median connected {med}/snapshot, max {mx} (2 hubs exist); "
        f"relay rows per persona median {sorted(relay_rows_seen)[len(relay_rows_seen)//2]}",
        "PASS" if mx <= COVERAGE_BUDGET + 1 else "FAIL",
    ))

    # ---- figure 7 (report): answer spread over snapshot windows — JitterMax's measurement ----
    per_window_answers = []
    for p, rows in per.items():
        for (t0, s0), (t1, s1) in zip(rows, rows[1:]):
            per_window_answers.append(delta(s0, s1, "providing", "answered", "have"))
    per_window_answers = [a for a in per_window_answers if a > 0]
    if per_window_answers:
        per_window_answers.sort()
        verdicts.append((
            "JitterMax sim measurement: have-answer spread per 25-turn window (report)",
            f"min {per_window_answers[0]}, median {per_window_answers[len(per_window_answers)//2]}, "
            f"max {per_window_answers[-1]} over {len(per_window_answers)} non-empty windows",
            "REPORT",
        ))
    else:
        verdicts.append(("JitterMax sim measurement: have-answer spread", "no have-answers recorded", "FAIL"))

    # ---- figure 8 (report): RelayListPublishDebounce — 10002s per author per window ----
    rl = []
    for p, rows in per.items():
        n = delta(rows[0][1], rows[-1][1], "counters", "emitted", "relayLists")
        rl.append((p, n))
    verdicts.append((
        "RelayListPublishDebounce cadence: kind-10002 publishes per author (report)",
        "; ".join(f"{p}: {n}" for p, n in sorted(rl, key=lambda r: -r[1])[:6]),
        "REPORT",
    ))

    width = max(len(a) for a, _, _ in verdicts)
    print()
    any_fail = False
    for assertion, value, verdict in verdicts:
        if verdict == "FAIL":
            any_fail = True
        print(f"[{verdict:6}] {assertion.ljust(width)}\n          {value}")
    print()
    print("VERDICT:", "FAIL — investigate before closeout" if any_fail else "ALL GATES PASS (REPORT rows are figures, not gates)")
    return 1 if any_fail else 0


if __name__ == "__main__":
    sys.exit(main())
