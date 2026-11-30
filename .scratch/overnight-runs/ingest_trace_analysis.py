#!/usr/bin/env python3
"""The delivered-note ingest disposition: which layer dropped the recovery's
delivered notes. Reads a run dir's events.jsonl (the batch ids), the ingest
trace lines, and the per-persona stores' Notes rows.

Usage: ingest_trace_analysis.py <run-dir> [stderr-log]
"""
import glob, json, os, sqlite3, sys

run = sys.argv[1]
ids = []
for line in open(os.path.join(run, "events.jsonl")):
    e = json.loads(line)
    if (e.get("kind") == "act" and e.get("module") == "post"
            and e.get("op") == "create" and not e.get("err")
            and e.get("persona") == "holder"):
        r = e.get("response")
        r = json.loads(r) if isinstance(r, str) else (r or {})
        pid = (r.get("note") or {}).get("id")
        if pid:
            ids.append(pid)
print("holder batch ids:", len(ids))

traces = {i: 0 for i in ids}
trace_file = sys.argv[2] if len(sys.argv) > 2 else None
if trace_file:
    for line in open(trace_file):
        for i in ids:
            if i[:12] in line:
                traces[i] += 1
delivered = sum(1 for i in ids if traces[i] > 0)
print(f"batch ids with deliver traces: {delivered}/{len(ids)}")

stores = glob.glob(os.path.join(run, "stores", "reader", "*.db"))
for st in stores:
    con = sqlite3.connect(st)
    held = sum(1 for i in ids
               if con.execute("select id from notes where id = ?", (i,)).fetchone())
    print(f"reader store holds {held}/{len(ids)} batch notes ({os.path.basename(st)})")
    con.close()
