# 05: Record it, and fix the claims that now read as false

Status: resolved (2026-10-30)
Blocked by: 01, 02, 03, 04

## Question

Which documents in this repo assert things about the pre-v3 tree that the
previous four tickets made untrue? They are written in the present tense, so a
reader follows them to a path that no longer exists.

## Plan

1. Write `docs/adr/0040-…md`: the v2 engine and its HTTP frontend are retired,
   the P2P stack lives behind `repository.Store`, one database. Record the
   alternative refused (keeping `hyfae.db` beside `hyfae_v3.db`) and the identity
   migration that made the port necessary rather than cosmetic. Continue the
   numbering — the merge that produced 0039 already had to renumber a collision,
   so check `ls docs/adr` first.
2. Amend, do not delete, the two places that argue for `cmd/httpapi` in the
   present tense:
   - `docs/adr/0020-frontend-contract.md:5` — "adding auth middleware later
     requires no change to its current shape", about a server that no longer
     exists.
   - `.scratch/common-vision/issues/13-frontend-contract.md:35` — "cmd/httpapi
     costs nothing extra to maintain … genuinely useful for dev/testing without
     the Flutter app". Superseded by 0040; keep the reasoning visible.
3. Check `.scratch/lvp-implementation/issues/17-cutover.md:39` ("the old
   `pkg/bazaar` wasn't deleted … still live via `cmd/httpapi`/the old engine,
   which the app still uses until Phase B") and
   `.scratch/thesis-assignment/evidence.md:49` ("the `pkg/engine` tree survives
   solely in `cmd/httpapi` and `cmd/testbench`"). Verify each with a fresh grep
   before editing — that last line was already partly wrong before anything was
   deleted, since `cmd/testbench` never imported `pkg/engine`.
4. Regenerate anything the module registry feeds: `pkg/v3/API.md` and
   `frontend/BACKEND_API.{json,md}` via `cmd/apidocgen`. Nothing here should
   change if the swarm module's operation set survived the port — if it did
   change, that is a frontend-visible break and belongs in the ADR.
5. Sweep the present-tense-by-accident references the sweep after ticket 02
   surfaced, and for each decide whether it is history (leave it) or a live
   claim the reader will follow to nothing (fix it, in the same change):
   `docs/product-vision.md` (sections 3's `pkg/wiki`, `pkg/network`,
   `pkg/rendezvous/wantlist.go`, `pkg/twitter` — a vision doc naming code
   paths is a map, and this map is wrong), `docs/topic-graph-architecture.md`
   (same shape), `docs/adr/0019-comments-unify-discussion.md` ("unify onto
   `pkg/comment`", a package that no longer exists),
   `docs/adr/0027-signer-port-capability-not-keymaterial.md`
   ("`pkg/identity.Signer` — a separate, legacy tier — is untouched", the
   tier it calls legacy is gone), `docs/adr/0001-migration-route-v3-grows-upward.md`,
   `docs/adr/0005-sealer-shared-encryption-boundary.md`, and
   `docs/archive/design_notes.md` (named "archive", so history by file name,
   but it names the root it was about). Do NOT touch
   `docs/ERD-swarm-notes.md` in this ticket: `erddocgen` embeds its notes
   verbatim into `ERD-swarm.mmd`, and the freshness gate byte-compares, so
   that file belongs to ticket 04's regeneration pass instead.

## Amendment (2026-10-30, execution complete)

**ADR 0045 written** (`docs/adr/0045-the-pre-v3-tree-is-retired.md`,
numbering checked against `ls docs/adr` — 0039 was the collision-renumbered
trust ADR, so 0040 was free). It records the retirement, the refused
alternative (keeping `hyfae.db` beside `hyfae_v3.db`, rejected on the
two-migration-paths / cross-file-join / no-semantic-difference grounds),
the identity migration as the reason the port was necessary rather than
cosmetic, and the p2p_ledger call: schema and queries kept, zero rows
carried (the legacy writer was never wired), Bitswap accounting left as
its own future ticket.

**Amended, not deleted:** `docs/adr/0020` (httpapi-auth sentence gets a
dated pointer to 0040 — the remote-access direction stands, the server
does not), `.scratch/common-vision/issues/13` (same, keeping the "costs
nothing" reasoning visible), `.scratch/lvp-implementation/issues/17` #9
(bazaar/httpapi note annotated as all-gone), and
`.scratch/thesis-assignment/evidence.md:49` — whose "survives solely in
cmd/httpapi and cmd/testbench" was verified partly wrong even before the
deletion by grepping the last revision that still had `pkg/engine`:
`cmd/testbench` never imported it; only `cmd/httpapi/main.go` did.

**API regeneration (step 4):** `apidocgen` re-run into all three targets
(`pkg/v3/API.md`, `frontend/BACKEND_API.{md,json}`) — byte-identical,
zero diff. The swarm module's operation set survived the port with no
frontend-visible break, so nothing about it goes into the ADR.

**Present-tense sweep verdicts (all re-grepped before editing):**
- Fixed (live claims pointing at nothing): `docs/product-vision.md`
  (eight sites re-pointed to `pkg/v3/...` successors; `wantlist.go`'s
  backfill role re-pointed at the `/hyfae/route/1.0.0` gossip in
  `pkg/v3/network/p2p/swarm/routing.go`; `CalculateOverallWoT` noted as
  replaced by the ADR-0039 SL engine), `docs/topic-graph-architecture.md`
  (silo citations re-pointed to `pkg/v3/modules/{post,wiki,community,
  comment}`, `relationship` → `follow_edges`, stale line-number cites
  dropped, market/bazaar paragraph moved to past tense with the v3
  module named), `CONTEXT.md:103,106` (`pkg/wiki`/`pkg/comment` → v3
  module paths).
- ADR supersession notes (decision stands, premise dated):
  `docs/adr/0001` (exception discharged — absorbed, not replaced),
  `docs/adr/0005` (the named duplication retired, the boundary lives on
  in `pkg/v3/messaging`), `docs/adr/0012` ("kept as-is" no longer
  describes location), `docs/adr/0019` (`pkg/comment` →
  `pkg/v3/modules/comment`), `docs/adr/0027` (the "untouched legacy
  tier" is deleted; this ADR's port is the only Signer now).
  `docs/adr/0017` deliberately untouched: its `pkg/swarm` mention is
  past-tense about what was believed when decided, so it is history.
- Left as history: `docs/archive/design_notes.md` (archive by file
  name), and the pre-v3 mentions inside this feature's own spec and
  ticket files 01–04.

**Gates:** `go test ./pkg/erddoc/ ./pkg/v3/ -count=1` green (freshness
and archdoc); no Go code touched in this ticket beyond ticket 04's green
full suite.
