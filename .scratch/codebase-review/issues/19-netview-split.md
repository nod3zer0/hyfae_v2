# 19 — split NetworkView god object

Type: task
Status: open
Priority: P2
Source: review cross-cut MEDIUM 9

`netview.go`: 1,634 LOC, 69 methods, six state machines behind one mutex. Verified real coupling (not graph noise). Extract relay-health and tag-atlas components; keep the mutex per component.

Acceptance: netview.go materially smaller; `-race` suite green; behavior unchanged.

## Comments

## Answer (2026-12-02) — phase 1: file-level split done
The tag-atlas half of NetworkView (14 methods: tag activity recording, peer-participation deltas, seed/flush cycles, coverage selection, discovered relay sets) moved to `netview_tag_atlas.go`. The file-level split makes the tag atlas's surface explicit — the follow-up mutex-level split operates on a clearly-bounded file.

netview.go: 1,649 → 1,224 lines. netview_tag_atlas.go: 452 lines. Same package, same mutex — the next phase draws per-component mutexes along the boundary this file establishes.
