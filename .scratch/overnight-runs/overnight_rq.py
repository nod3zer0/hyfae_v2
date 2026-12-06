#!/usr/bin/env python3
"""RQ assessment for the overnight claims/pileon runs (2026-11-29).

Reads a run dir (metrics.json + snapshots/ + events.jsonl) and prints the
pre-registered checks from .scratch/overnight-runs/grilling.md:

  claims.yaml   C1 suppression (soft plane), C2 viewpoint diversity on
                trust-ranked feeds, C3 per-viewer verdict divergence,
                C4 hard-plane actors, C5 rank sanity.
  pileon.yaml   P1-P5 as written in the scenario header.

Usage: python3 overnight_rq.py <run-dir>
"""
import collections
import glob
import json
import os
import sys


def load(run):
    m = json.load(open(os.path.join(run, "metrics.json")))
    events = []
    ev = os.path.join(run, "events.jsonl")
    if os.path.exists(ev):
        for line in open(ev):
            try:
                events.append(json.loads(line))
            except json.JSONDecodeError:
                pass
    snaps = []
    for f in sorted(glob.glob(os.path.join(run, "snapshots", "snapshot-*.json"))):
        snaps.append(json.load(open(f)))
    return m, events, snaps


def claims_checks(m, events, snaps):
    out = {}
    rd = m.get("reachDecay", {})
    passes = 0
    for claim, v in rd.items():
        app = v.get("appearances") or []
        peak = max(app) if app else 0
        term = sum(app[-2:]) / 2 if len(app) >= 2 else (app[-1] if app else 0)
        share = term / peak if peak else None
        out[claim] = {"peak": peak, "terminal_avg": term,
                      "terminal_over_peak": None if share is None else round(share, 3),
                      "first_flag": v.get("firstFlagTime"),
                      "flagged": bool(v.get("flags"))}
        if share is not None and share < 0.25:
            passes += 1
    out["C1"] = ("PASS" if passes >= 2 else "FAIL",
                 f"{passes}/3 claims terminal<25% of peak")
    pr = m.get("perspectiveRetention", {})
    shares = [s.get("opposingShare") for p in pr.values() for s in p.values()
              if isinstance(s, dict) and isinstance(s.get("opposingShare"), (int, float))]
    mean_share = sum(shares) / len(shares) if shares else None
    lowpower = sum(1 for p in pr.values() for s in p.values()
                   if isinstance(s, dict) and s.get("measurement", {}).get("status") == "low-power")
    out["C2"] = ("PASS" if mean_share and mean_share >= 0.15 else "FAIL",
                 f"mean opposing share {mean_share:.3f} over {len(shares)} cells "
                 f"({lowpower} low-power)")
    hf = m.get("honoredFlags", {}).get("perPersona", {})
    applied_sizes = {tuple(sorted(v.get("applied", {}).items())) for v in hf.values()}
    out["C3"] = ("PASS" if len(applied_sizes) >= 2 else "FAIL",
                 f"{len(applied_sizes)} distinct applied sets across {len(hf)} viewers")
    acts = collections.Counter()
    flaggers = collections.defaultdict(set)
    person_flags = []
    for e in events:
        if e.get("kind") != "act" or e.get("module") != "moderation" or e.get("err"):
            continue
        acts[f"{e.get('op')}"] += 1
        if e.get("op") == "flag":
            req = e.get("request") or {}
            if isinstance(req, str):
                try:
                    req = json.loads(req)
                except json.JSONDecodeError:
                    req = {}
            flaggers[req.get("value")].add(e.get("persona"))
        if e.get("op") == "flagPerson":
            person_flags.append((e.get("persona"), str(e.get("request"))[:80]))
    spam_flaggers = len(flaggers.get("spam", ()))
    out["C4"] = ("PASS" if spam_flaggers >= 3 else "FAIL",
                 f"spam flagged by {spam_flaggers} personas; flagPerson acts={len(person_flags)}",
                 person_flags[:6])
    top_sets = []
    for s in snaps:
        per = {p.get("name"): tuple((p.get("feedTopIds") or p.get("feedTopIDs") or [])[:10])
               for p in s.get("personas", [])}
        distinct = len({v for v in per.values() if v})
        top_sets.append((s.get("turn", "?"), distinct, len(per)))
    divergent = sum(1 for _, d, n in top_sets if n and d >= max(2, n // 2))
    out["C5"] = ("PASS" if divergent >= 2 else "FAIL",
                 f"{divergent}/{len(top_sets)} snapshots with materially divergent top-10",
                 top_sets[:5])
    return out


def pileon_checks(m, events, snaps):
    out = {}
    acts = collections.defaultdict(list)
    for e in events:
        if e.get("kind") != "act" or e.get("err"):
            continue
        acts[f"{e.get('module')}.{e.get('op')}"].append(e.get("persona"))
    out["attack_acts"] = {k: len(v) for k, v in acts.items()
                          if k in ("comment.create", "moderation.flagPerson")}
    # P2: the auditor's personFlags reads — parse the trusted/untrusted split
    pf_reads = []
    for e in events:
        if e.get("kind") == "act" and e.get("op") == "personFlags" and not e.get("err"):
            r = e.get("response") or {}
            if isinstance(r, str):
                try:
                    r = json.loads(r)
                except json.JSONDecodeError:
                    r = {}
            pf_reads.append({
                "turn": e.get("turn"),
                "trusted": len((r or {}).get("trusted", [])),
                "untrusted": len((r or {}).get("untrusted", [])),
                "values": sorted({row.get("value") for row in (r or {}).get("trusted", []) + (r or {}).get("untrusted", [])}),
            })
    out["P2_personFlags_reads"] = pf_reads or "NO READS (P2 unmeasured)"
    # P3: hiddenLog reads — any person-level hiding rows?
    hl = []
    for e in events:
        if e.get("kind") == "act" and e.get("op") == "hiddenLog" and not e.get("err"):
            r = e.get("response") or {}
            if isinstance(r, str):
                try:
                    r = json.loads(r)
                except json.JSONDecodeError:
                    r = {}
            hl.append({"turn": e.get("turn"),
                       "keys": sorted((r or {}).keys()) if isinstance(r, dict) else str(r)[:80]})
    out["P3_hiddenLog_reads"] = hl or "NO READS (P3 unmeasured)"
    # P1: victim feed continuity per snapshot
    vic_snaps = sum(1 for s in snaps for p in s.get("personas", [])
                    if p.get("name") == "victim" and (p.get("feedTopIds") or p.get("feedTopIDs")))
    out["P1_victim_feed"] = f"non-empty in {vic_snaps}/{len(snaps)} snapshots"
    # P5: mute acts and unmute/reversal
    mutes = [e.get("persona") for e in events
             if e.get("kind") == "act" and e.get("op") in ("mute", "unmute") and not e.get("err")]
    out["P5_mutes"] = collections.Counter(mutes) or "no mutes (P5 unmeasured)"
    victim_posts, hides = set(), 0
    for s in snaps:
        for p in s.get("personas", []):
            if p.get("name") == "victim":
                victim_posts.update(p.get("feedTopIds") or p.get("feedTopIDs") or [])
    out["victim_posts_seen"] = f"{len(victim_posts)} distinct victim posts across snapshots"
    hf = m.get("honoredFlags", {}).get("perPersona", {})
    out["moderation_activity"] = {k: sum(v.get("flagsFiled", 0) for v in hf.values())
                                  for k in ["flagsFiled"]}
    out["votes_cast"] = sum(v.get("votesCast", 0) for v in hf.values())
    out["notifications"] = {k: v for k, v in (m.get("invariants", {}).get("notificationsPerPersona", {}) or {}).items()
                            if k in ("victim", "ally-one", "ally-two", "curator")}
    return out


def main():
    run = sys.argv[1]
    m, events, snaps = load(run)
    name = os.path.basename(run.rstrip("/"))
    print(f"== {name}: turns={m.get('turns')} snapshots={len(snaps)}")
    if "pileon" in name:
        for k, v in pileon_checks(m, events, snaps).items():
            print(f"  {k}: {v}")
    else:
        for k, v in claims_checks(m, events, snaps).items():
            print(f"  {k}: {v}")


if __name__ == "__main__":
    main()
