# 05: Record it, and fix the claims that now read as false

Status: open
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
