# Requirement ↔ evidence map

For each numbered requirement in `spec.md`: what already exists in `hyfae/v2`, and what is
still missing. Use this to (a) sanity-check that nothing on the graded list is unbuilt
before you let the advisor submit it, and (b) answer "is this in the assignment actually
done?" without re-deriving it. Paths are relative to `hyfae/v2/`.

Status key: **done** = in the code the app runs · **near** = exists, small gap ·
**doc-side** = implemented, but the requirement is really about writing it up.

## (a) State-of-the-art survey — doc-side
No code. Prior-art notes exist in `.scratch/common-vision/research/` (incl.
`05-nostr-topic-communities.md`, `14-trust-propagation.md`) and
`Fithesis4-diplomka/LITERATURE_TLDR.md` + `example.bib`. Needs writing, not research.

## (b) Modular P2P client — **done**
- Module contract: `backend/pkg/v3/module/{module.go,registry.go,context.go}` — capability
  interfaces (`Provisioner, Validator, Handler, Subscriber, Worker, CleanerUpper`), generic
  `Op[Req,Resp]` dispatch, registration catalogue via `init()`.
- Composition root: `backend/pkg/v3/engine/engine.go` (subscription idempotency/recovery,
  kind-union `SubscriptionFilters()`, `DeliverEvent` fan-out with note-id dedup).
- 16 modules in one import-only manifest: `backend/pkg/v3/modules/standard/standard.go`.
- The "measured duplication" claim is real: ADR 0002 records 1,497/3,454 lines (43%) of
  substrate duplication across four modules as the motivation.
- Cutover complete — `backend/cmd/hyfae_ffi/engine.go` runs only `pkg/v3`; the old
  `pkg/engine` tree survives solely in `cmd/httpapi` and `cmd/testbench`.
- Storage: `backend/pkg/v3/repository/sql/schema.sql`, 27 tables, sqlc-generated layer.
- UI: `frontend/lib/` (~22k lines Dart, Riverpod), FFI-only (no sockets in the app).

## (c) Wire protocol on Nostr — **done**
- Library: `nbd-wtf/go-nostr` v0.52.3; NIPs 01, 02, 10, 12, 18, 22, 32, 44, 59, 65, 92 in use.
- Custom kinds registry: `docs/adr/0023-custom-kinds-registry.md` — 8801 rating, 8802
  dispute, 8803 trust-share, 8804 alias, 8818 revision, 8819 merge request, 8820
  endorsement, 8821 merge response, 30117 friendship, 30002 topic→relay, 21000–21002
  P2P-only.
- "Carry, don't transcode" (ADR 0006): JSON canonical on relays, protobuf local/P2P only —
  this is the answer to "how do you extend a public protocol without breaking it".
- Interop demonstrated, not asserted: `backend/cmd/hyfae_ffi/live_e2e_test.go`, 7 tests
  against a real public relay (default `wss://nrl.ceskar.xyz`, env-gated `HYFAE_LIVE_RELAY`,
  throwaway identities, `hyfae-e2e` tag). Also `testbench/localrelay/relay.go` (khatru).
- ⚠ Item (c) promises interop with *unmodified third-party relays*; the live suite covers
  one relay. Run it against ≥2 others (e.g. a public nos.lol / relay.damus.io) before
  claiming the plural in the text.

## (d) Two-axis trust model — **done** (the thesis's conceptual core)
- `backend/pkg/v3/wot/wot.go` + `backend/pkg/v3/modules/rating/rating.go` (1,001 lines,
  31 tests). Kind 8801 carries signed agreement ∈ [−1,1] and quality ∈ [0,1].
- Per-tag person trust = 2-hop damped trust-weighted average of quality:
  `S[a] = W1·t[a] + W2·W3·(Σₙ t[n]·M[n][a] / Σₙ t[n])`, defaults W1=1, W2=0.5, W3=0.5.
- The invariant is documented with its reasoning in `docs/adr/0009-trust-propagation.md`:
  agreement is never derived or propagated, even one hop; chaining signed values flips
  sign and manufactures consensus nobody stated. ADR 0008 covers the two-axis split.
- UI honours it: friends' real stated agreement is ordered by trust, never blended
  (`frontend/lib/modules/…`, WoT history screen; ADR 0008/0009).
- ⚠ Requirement (d) says "stated formally … and tested". The formal statement and the
  adversarial-graph tests are thesis work — that is what (j) pays for. Budget for it.

## (e) Distributed wiki — **done**
- `backend/pkg/v3/modules/wiki/wiki.go` (1,720 lines, 40 tests): immutable kind:8818
  revisions, merge requests 8819, responses 8821, endorsements 8820, forks, DAG +
  backlinks, library, merge inbox, per-tag relay routing.
- The departure-from-spec and its evidence: `docs/adr/0016-wiki-non-replaceable-revisions.md`
  — real relays delete prior revisions of a replaceable kind, so history silently vanishes;
  hence non-replaceable immutable events instead of NIP-54's 30818. This is the strongest
  "we observed deployed behaviour and designed against it" story in the project. Use it.
- Client read policy: optimistic WoT automerge, disputed spans highlighted, my-version
  pinning (`frontend/lib/.../wiki_my_version_provider.dart`, ADR 0026).
- Gap (not in the graded list): the editor is a plain textarea
  (`frontend/lib/modules/wiki/wiki_edit_screen.dart:12` TODO). Not required; don't promise
  a rich editor.

## (f) Moderation without network-wide removal — **done** as designed
- `backend/pkg/v3/modules/moderation/moderation.go` (442 lines, 7 tests): one
  WoT-weighted flag as kind:1985 (NIP-32) labels; namespaces `ugc`/`annotation`/
  `appreciation` closed by a CHECK constraint.
- `docs/adr/0022-baseline-moderation.md`: report-only, no relay-operator authority,
  enforcement by personal responsibility, **no network-wide removal ever**. That ADR is
  the argument requirement (f) asks you to make.
- ⚠ (f) is scoped to flagging + personal opt-in effects. The per-namespace effects
  (spam→hide, NSFW→blur, off-topic→demote) are **not built** — deliberately excluded, they
  are not on the graded list. Keep the text of (f) at "effects applied only to the
  individual user who opts into them", which is true of the design as implemented.

## (g) Delivery and distribution — **done**, largest engineering chapter
`backend/pkg/v3/network/` ≈9,400 lines, 182 test functions.
- Relay selection as set cover: `netview.go` `SelectByCoverage` / `SelectByCoverageOutbox`
  (greedy set-cover over NIP-65 outbox lists).
- Background convergence: `convergence.go` (5-min reconciliation, connect-before-disconnect,
  pinned relays never dropped, day-zero bootstrap fallback).
- Gap-detecting backfill: `backfill.go` (`DetectGaps` = dangling-reference scan + per-author
  oldest-held timestamp; two-phase discovery→fetch, pagination, pending-TTL pruning) +
  `fulfiller.go` (trust-gated serving via `TrustOracle`+`minTrust`, SeenOn-based answers).
  Draft NIP-HR spec: `docs/nips/content-requests.md` (ADR 0015, 0017).
- Direct fetch over authenticated P2P sessions: `directfetch.go` (ADR 0017).
- Media, content-addressed, multi-route, hash-verified: `pkg/v3/modules/media/media.go`
  (693 lines) + `bitswap.go` + `http.go`; fixed priority **Bitswap → author-hinted mirror →
  Blossom/HTTP**, sha256 verified on every fetch; NIP-92 imeta with `cid` + fallback
  extensions; 16 tests incl. `bitswap_e2e_test.go`.
- Transport: `pkg/yggdrasil/` embeds Yggdrasil + yggstack (gVisor netstack) as a real libp2p
  `TransportConstructor`; `pkg/swarm/` libp2p host, CIDv1/SHA-256 blockstore, UnixFS
  balanced DAG (`PutFileChunked`), Bitswap, deliberately **no DHT** (`routing.go` no-op
  router, ADR 0012 — that is the rejected alternative (g) asks you to name).
- ⚠ Known deferrals, all outside (g) as written: UnixFS chunking not used on the v3 put
  path for >256 KiB attachments; no `OnFetch` re-seed hook; eviction doesn't delete swarm
  blocks; `p2p_ledger` has zero writers. (g) doesn't claim them. Leave them out of the
  requirement list and put them in the limitations section.
- ⚠ `pkg/v3/network/signaler.go` has an **empty `Loop()` body**. (g) does not mention NAT
  traversal or relay-preference negotiation — keep it that way; do not let the write-up
  drift into claiming it.

## (h) Private coordination — **done**
- `backend/pkg/v3/messaging/sealer.go`: NIP-59 gift-wrap over NIP-44, one shared boundary
  (ADR 0005 — "why one boundary not four" is the reasoning (h) asks for).
- Users: `friendship` (bilateral consent, gift-wrapped rumor kind:30117), `dm` (ADR 0025:
  gift-wrapped, append-only, client-derived conversations, idempotent by rumor id),
  trust-shares broadcast to friends as kind:8803.
- The privacy claim is honestly scoped in ADR 0009: friend-scoped, not cryptographic —
  aggregates are invertible even at ~10 users, so broadcast-own-opinion was chosen.
  Requirement (k) names this; keep them linked.

## (i) Working implementation, tests, contract gate — **done**
- Backend: 845 test functions / 131 files; v3 alone 75 files.
- Live cross-relay e2e: `cmd/hyfae_ffi/live_e2e_test.go` (7 tests: post, comment+rating,
  friendship gift-wrap, DM, swarm media blob, notification sink, notification store).
- Auto-checked frontend↔backend contract: `backend/cmd/apidocgen` + `pkg/v3/apidoc`
  generate `frontend/BACKEND_API.md`/`.json` from the registry; freshness enforced by
  `pkg/v3/apidoc_freshness_test.go`; the frontend side is
  `frontend/test/backend_contract_conformance_test.dart` (every module/operation pair the UI
  calls must exist in the manifest). This is a genuine, demonstrable anti-drift mechanism —
  worth a figure and a demo at the defence.
- FFI round-trip against the real `.so`: `frontend/test/ffi_roundtrip_test.go`.
- 23 Dart test files; UI rework tickets 01–11 all resolved.
- "Used by its author and usable by others": true of the app; if you can add even one other
  real user by December, say so with a number in the text — FI §2.3.1 explicitly rewards an
  implementation "kterou v době odevzdání práce používá nejen autor".

### (i)'s documentation clause — the one genuinely thin spot, and it is cheap

Requirement (i) asks for documentation that lets a third party build and run the thing.
**Build instructions do exist** — `OVERVIEW.md:143-162` gives `make build` /
`go build -buildmode=c-shared ./cmd/hyfae_ffi`, `flutter pub get`, `flutter run`, and a
prerequisites list; `frontend/README.md` and the testbench READMEs add detail. So (i) is
satisfiable, not aspirational.

But do not submit that file as-is, for two reasons I hit directly:

1. `OVERVIEW.md` is the document the inventory found **stale** — its status table describes
   the pre-v3 tree ("Wiki: backend not implemented") and contradicts current code. The
   instructions work; the surrounding claims do not. Its dependency list also names
   `modernc.org/sqlite` where the build uses `mattn/go-sqlite3` (cgo is unavoidable given
   `buildmode=c-shared` + libp2p, so check which driver is actually linked before writing it
   down).
2. There is **no repository-root README**. The entry point for "clone this and run it" is a
   design-overview document, which is the wrong shape for an appendix a committee will open.

The build also has requirements a stranger would not guess, all of them real and none
recorded outside the Makefile itself (`backend/Makefile`):

- Android needs **cgo + the NDK**, and `NDK_ROOT` defaults to a specific installed version
  (`$(HOME)/Android/Sdk/ndk/27.0.12077973`) with only a comment saying to override it.
- Android builds need `-ldflags "-checklinkname=0"` (libp2p linkname trickery), which fails
  cryptically without it.
- `CGO_ENABLED=1` throughout, so a plain `go build` on a machine without a C toolchain fails
  for reasons the repo never states.
- The P2P layer is behind a **`nop2p` build tag** (`pkg/swarm/*.go`, `//go:build !nop2p`), so
  `go build -tags nop2p` is a supported configuration nobody documents.
- `frontend/BACKEND_API.md` is generated, not hand-written; editing it is the wrong move and
  the freshness test will say so in a way that reads like a broken build.

Action, roughly an hour: a root `README.md` covering prerequisites (Go with a C toolchain,
Flutter, NDK for Android), `make build` + `make copy` + `flutter run`, the `-tags nop2p`
variant, how to run tests including the env-gated live suite (`HYFAE_LIVE_RELAY`), a note
that `BACKEND_API.md` is generated, and a pointer to `docs/adr/`; then correct or visibly
mark the stale status table in `OVERVIEW.md`. For a Software Engineering DP this is the
cheapest quality signal available, and it converts the appendix from "source code attached"
into "source code that another engineer can actually build" — which is what FI §2.3.1 asks
for. It is also the part of (i) an opponent can test in five minutes, in your favour.

## (j) Evaluation — **the actual remaining work**
No measurement suite exists yet. Existing raw material: the firehose/24k-post incident and
its fix (ADR 0024 + the follow-scoped REQ in `subscriber.go`), the payload-size freeze, and
`cmd/testbench` (multi-user TUI simulator over the old engine with a local khatru relay) as
harness scaffolding.

Cheapest two that satisfy (j), in priority order:
1. **Trust propagation on synthetic graphs** — randomised/small-world graphs, injected
   adversaries, measure what 2-hop damping costs in coverage and how much it blunts a
   sybil-adjacent attack. Self-contained, no network dependency, directly tests the (d)
   invariant. Start here.
2. **Delivery cost on real relays** — backfill gap-closure rate, relay-convergence churn,
   and per-feature protocol overhead vs. a plain Nostr client. Turns (g) from description
   into evidence, and you already have the live-relay test harness to extend.

## (k) Limitations — doc-side
Three named, all already true and documented: friend-scoped ≠ cryptographic privacy
(ADR 0009), no sybil defence (ADR 0009: nothing in the literature is non-vacuous below
~10⁴ nodes), never operated at scale. Add: single-relay interop until (c)'s ⚠ is cleared;
plain-text wiki editor; media-plane deferrals from (g).

## Beyond-core items — status, for honesty when asked
| item in that paragraph | real state |
|---|---|
| stance-annotated discussion tier | designed, unbuilt (`comment.go:9` is explicitly stance-free); `.scratch/next-horizon/issues/02-*` |
| post→wiki escalation | backend op `wiki.seedFromPost` exists (`wiki.go:561`) and its name is even declared in the frontend contract (`backend_endpoints.dart:74`), but **nothing calls it** — `wiki_providers.dart:334` only documents the intent ("a read that prefills"). Merge-hint on high-quality ratings missing. |
| key custody / NIP-46 delegated signing | `Signer` seam exists (ADR 0004), `RemoteSigner` unimplemented |
| private groups (MLS / shared key) | deferred entirely; nothing in code |
| additional transports (Tor, I2P) | enum-only today; FriendBridge deferred (ADR 0018) |
| sybil resistance | not built, explicitly rejected at this scale (ADR 0009) |

Every one of these is described in the assignment as "designed and partially prepared",
which is accurate. Do not upgrade any of them to a requirement after the assignment is
confirmed — it cannot be edited then (FI §1.1.4).
