# 20 — docs/comment drift + Makefile hygiene

Type: task
Status: done
Priority: P3
Source: review cross-cut LOW 12-13, P3

- `netstate_host.go:31` "fixed seven symbols (main.go:24-83)": range holds 6, surface has 9.
- `docs/archive/features/99-Architecture-Overview.md:71-76`: 6 symbols + old router shape.
- `cmd/apidocgen/main.go:8-15`: stale "Flutter app still talks to the OLD engine" justification; generated docs exclude live host modules (`relayhost`/`suggesthost`/`net`) without saying so — add a header sentence.
- Stale pre-v3 path comments reading as live references: `chunkstore/blockstore.go:227`, `modules/media/media.go:17,1087,1120`, `repository/sql/store.go:179,416`.
- `backend/Makefile:6` `.PHONY` declares nonexistent `testbench`; live `erd` missing.
- `docs/product-vision.md:114-117` points future work at the dead p2p/relay package (replan against ConnectionManager when that thread resumes).

Acceptance: doc-only change; no behavior.

## Comments

### 2026-12-02 — closed
All drift fixed and API.md/BACKEND_API.md regenerated post-cutover;
freshness gates green.
