# Gap analysis — what's missing to finish and submit

Snapshot: 2026-11-12. Question asked: "analyze the codebase, find what's missing
for finishing it — holes, issues — and whether basic functionality is there,"
plus good/bad design patterns and code smells. Companion to `spec.md` /
`evidence.md` in this directory; where this file disagrees with them, this file
is newer (measured against the 2026-11-06 `fi-pdflatex.pdf` and the tree as of
jj change `zzqqxsmnywkr`).

**Bottom line.** The system is feature-complete for the graded requirements
(b)–(f); core paths verified building and passing today. The submission
blockers are thesis-side (README, LICENSE, red `make ci`, length ceiling), not
code-side. Note: `spec.md`'s picture is itself stale in one direction — the
Evaluation chapter now exists and is substantial (spec still records 0.0 nn).

## 1. Basic functionality — present (verified 2026-11-12)

- `go test ./pkg/v3/wot/` → ok. `go test -tags sqlite_fts5
  ./pkg/v3/modules/media/` → ok (incl. WebRTC + Bitswap tiers).
- `flutter test test/backend_contract_conformance_test.dart` → all pass.
- Media source ladder wired end-to-end in `backend/cmd/hyfae_ffi/engine.go:457-473`
  (local → Bitswap → WebRTC → HTTP, sha256-verified at every rung); cross-tier
  wiring confirmed by the `hyfsim/world.go:321-332` and `demoseed/world.go:228`
  composition roots.
- All originally ship-blocking main-functions-readiness areas resolved/implemented
  per tracker sweep (user search, vote tally, tag block/mute, quality ordering,
  load-more, storage accounting).

## 2. Submission blockers (deadline: mid-December 2026)

| # | Gap | Effort |
|---|---|---|
| 1 | No `LICENSE` / no `license` field in `backend/go.mod` — zadání names AGPL v3.0; submission would assert something the archived repo contradicts | ~1 h |
| 2 | No root `README.md` — third-party build/run docs (cgo, NDK + `NDK_ROOT`, `-ldflags "-checklinkname=0"`, `-tags nop2p`, `BACKEND_API.md` is generated) all undocumented outside Makefiles | ~1 h |
| 3 | `make ci` red: root `Makefile:68` runs `go test ./...` without `-tags sqlite_fts5`; media package fails (`no such module: fts5`). No Makefile passes that tag, though the failure text claims "use the repository Makefiles" | ~10 min + rerun |
| 4 | Thesis length: crude measure (LaTeX stripped, appendices excluded — `\appendix` at `fi-pdflatex.tex:1106`) puts the 5 core chapters at ~73 normostrany; ceiling is 70 and figures push further. Spec's plan (cut 15–20 nn from survey donors) still applies | writing |
| 5 | Doc drift: `docs/nips/webrtc-signaling.md` still says "no TURN" and the old ladder order; ADR 0038 same; `media.go:68-72` doc comment describes the ladder without WebRTC at all | rides media-webrtc 07 |
| 6 | Bibliography: EigenTrust/Kamvar, real Community-Notes evaluation, Bitswap/libp2p citations missing (0 hits in `example.bib`); 125/215 entries never cited (not fatal — signals stale corpus); 0 dangling citations | an afternoon |
| 7 | Advisor confirmations: title (peer-to-peer dropped), department string | a message |
| 8 | `spec.md` §3 "Evaluation = 0.0 nn" is stale — the chapter now exists (RQ1–6, factcheck3/fame7 runs, ~15 nn by the crude measure). Re-derive all spec/evidence claims from the 2026-11-06 PDF, not the older spec text | awareness |

## 3. In-flight / open implementation work

- **media-webrtc** (current effort): tickets 01–05, 08 done. Remaining = 06 + 07:
  code still has old ladder order (`engine.go:457-473`), `pkg/rtc/config.go:149-151`
  still enforces STUN-only (TURN decided, not built), no Blossom upload client
  and no `imeta` `url` writer anywhere (verified by grep). Plus the doc-drift
  trio in ticket 08's list.
- Decided-but-unbuilt elsewhere (all ungraded "beyond scope" per
  `evidence.md`): key-custody 06–10 (open), network-resilience 02–07 (open),
  hyfsim 05–08, relay-topology 06–08, subjective-logic 15 (design only),
  wiki-collaboration (research only), storage UI 17–18 (claimed).
- Known thin spots already recorded elsewhere: `wiki.seedFromPost` has no
  frontend call site; `RemoteSigner`/NIP-46 unimplemented; wiki editor is a
  plain textarea (`wiki_edit_screen.dart:23` — the only TODO in `frontend/lib`).

## 4. Good design patterns (keep; cite in thesis)

- **Module contract + composition roots** — capability interfaces, generic
  `Op[Req,Resp]` dispatch, one import-only manifest
  (`backend/pkg/v3/modules/standard/standard.go`); the 43%-duplication
  measurement (ADR 0002) is the strongest SE story.
- **Generated, test-enforced backend↔frontend contract**
  (`pkg/v3/apidoc_freshness_test.go` +
  `frontend/test/backend_contract_conformance_test.dart`) — verified green
  2026-11-12; genuinely rare anti-drift mechanism.
- **Media `Source` chain** (`pkg/v3/modules/media/media.go:73-82`) — strategy
  pattern with explicit fail-fast contract ("empty path + nil error would
  short-circuit"); the `OnHostChanged` hook for the late-wired swarm host is a
  clean lifecycle seam.
- **Degraded-mode boot** (`frontend/lib/src/app/bootstrap.dart:59-97`) —
  engine failure never kills the host app; web-safe logging; reasoning kept
  in comments.
- ADR discipline (51 ADRs) with test-enforced claims; design-doctrine/WCAG
  guard tests in the frontend suite.

## 5. Code smells (ranked)

1. **God files**: `profile_screen.dart` 2,451 lines; `twitter_post_card.dart`
   2,116; `twitter_feed_screen.dart` 1,917; backend `engine.go` 2,611
   (composition root — acceptable, but `netFul` is written (`:89`, `:2264`),
   nil'd (`:2464`), never read — flagged in the 2026-10-27 review, still
   unfixed; reads like a missed `Stop()`).
2. **Doc-comment drift**: `media.go:68-72` documents "local → Bitswap →
   mirror → Blossom" — no WebRTC mention; ticket 07 reorders it again. Wire
   shape and comments disagree in exactly the chapter being written up.
3. **Modules call `go` themselves** — 10 production sites (2026-10-27 review
   finding 3; ADR 0002 divergence; owner decision pending).
4. **Flaky/known-blocked gates**: `TestRelayModuleFfiRoundTrip` ~1-in-3
   ghost-connection flake (teardown design, unresolved since the Oct review);
   `-race` blocked upstream in go-nostr v0.52.3 (all reports inside the
   library's `ConnectWithTLS` vs `Relay.close`). Two things that make the
   suite occasionally lie — fix or document before the defence.
5. **Duplicated composition wiring** across `engine.go` / `hyfsim/world.go` /
   `demoseed/world.go` — hyfsim's ladder lacks the Bitswap rung, so sim
   evidence and the production ladder can silently diverge.
6. **Mock engine acks everything** (`mock_hyfae_engine.dart`) → null-cast
   crashes far from cause; documented in a comment, still a smell.
7. Cleaned since the 2026-10-27 review (good): `pkg/chat`, `pkg/relay`,
   `pkg/twitter` retired (0 deprecated go-nostr calls left); 0 empty catches
   in frontend; 1 TODO total in `frontend/lib`.

## Recommended order

1. Fix `make ci` (sqlite_fts5 tag) + root README + LICENSE — an afternoon;
   unblocks requirement (f)'s documentation clause.
2. Finish media-webrtc 06+07 with the doc-drift trio — stated aim's delivery
   item (c), already in flight.
3. Address the two flaky gates (ffi round-trip teardown, -race policy).
4. Thesis text: trim to ≤70 nn, bibliography acquisitions, re-derive claims
   from the current PDF.
5. Leave key-custody 06–10, network-resilience, wiki-collaboration open —
   all safely ungraded.
