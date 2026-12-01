# 19 — split NetworkView god object

Type: task
Status: open
Priority: P2
Source: review cross-cut MEDIUM 9

`netview.go`: 1,634 LOC, 69 methods, six state machines behind one mutex. Verified real coupling (not graph noise). Extract relay-health and tag-atlas components; keep the mutex per component.

Acceptance: netview.go materially smaller; `-race` suite green; behavior unchanged.

## Comments
