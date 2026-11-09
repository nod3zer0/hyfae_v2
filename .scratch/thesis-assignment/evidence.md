# Requirement ↔ evidence map

For each lettered requirement in `spec.md` §1 (seven items, a–g), what already exists in
`hyfae/v2` and what is still missing. Use this to (a) sanity-check that nothing on the
graded list is unbuilt before the advisor submits it, and (b) answer "is this in the
assignment actually done?" without re-deriving it. Paths are relative to `hyfae/v2/`.

Status key: **done** = in the code the app runs · **near** = exists, small gap ·
**doc-side** = implemented, but the requirement is really about writing it up ·
**remaining** = genuinely not done yet.

The operative policy (spec.md §3): **the graded list contains no unbuilt system
functionality** — requirements (b)–(f) are satisfied by code in the repository today. The
two writing-side items, (a) the survey and (g) the evaluation, are inherent thesis work, not
system scope, and neither is stated as such in the assignment text.

**Letter map, for readers of older drafts.** The assignment has been reshaped twice: the
architecture is a relay/P2P hybrid rather than pure P2P, the aim is the collaborative
moderation system over distributed storage, and distributed storage was promoted from the
ungraded context paragraph to a graded item. Old → new: old b (client) + old c (protocol) →
new **b**; old context "delivery" → new **c**; old d (trust) → new **d**; old f (moderation)
→ new **e**; old i (implementation) → new **f**; old j (evaluation) → new **g**; old k
(limitations) → unlettered section at the end.

Measured today (recounted this session, so the numbers below are current rather than
inherited): 54,159 LOC non-test Go + ~992 test functions across 141 test files; 27,079 LOC
Dart in `frontend/lib`; 34 Dart test files; 26 ADRs; 20 feature modules imported by
`modules/standard/standard.go`.

## (a) State-of-the-art survey — doc-side
No code. Prior-art notes exist in `.scratch/common-vision/research/` (incl.
`05-nostr-topic-communities.md`, `14-trust-propagation.md`) and
`Fithesis4-diplomka/LITERATURE_TLDR.md` + `example.bib`. Needs writing, not research.
The old tex's four survey chapters (~27.5 nn) are the donor material — (a) wants one coherent
~10 nn chapter, per spec.md §4.

## (b) Modular client, Nostr-compatible protocol, cross-platform UI — **done**
The client half:
- Module contract: `backend/pkg/v3/module/{module.go,registry.go,context.go}` — capability
  interfaces (`Provisioner, Validator, Handler, Subscriber, Worker, CleanerUpper`), generic
  `Op[Req,Resp]` dispatch, registration catalogue via `init()`.
- Composition root: `backend/pkg/v3/engine/engine.go` (subscription idempotency/recovery,
  kind-union `SubscriptionFilters()`, `DeliverEvent` fan-out with note-id dedup).
- 20 feature modules in one import-only manifest: `backend/pkg/v3/modules/standard/standard.go`.
- The module contract's justification is a measurement, not a preference: ADR 0002 records
  1,497/3,454 lines (43%) of substrate duplication across four modules as its motivation.
  This is thesis material, deliberately absent from the assignment text (spec.md §3).
- Cutover complete — `backend/cmd/hyfae_ffi/engine.go` runs only `pkg/v3`.
  (2026-10-30: nothing survives — the old `pkg/engine` tree, `cmd/httpapi` and
  `cmd/testbench` were all deleted in the v2 retirement, ADR 0040. The earlier
  wording "survives solely in `cmd/httpapi` and `cmd/testbench`" was already
  half-wrong: `cmd/testbench` never imported `pkg/engine`.)
- UI: `frontend/lib/` (27k lines Dart, Riverpod), FFI-only (no sockets in the app).

The protocol half:
- Library: `nbd-wtf/go-nostr` v0.52.3; NIPs 01, 02, 10, 12, 18, 22, 32, 44, 59, 65, 92 in use.
- Custom kinds registry: `docs/adr/0023-custom-kinds-registry.md` — 8801 rating, 8802
  dispute, 8803 trust-share, 8804 alias declaration, 8805 alias withdrawal,
  8825 moderation vote, 8818 revision, 8819 merge
  request, 8820 endorsement, 8821 merge response, 30117 friendship, 30002 topic→relay,
  21000–21002 P2P-only. (Do NOT carry the old tex's 30100–30107 or TECHNICAL_OVERVIEW's
  30001–30003 forward — both are dead ranges; only the 88xx set is live.)
- "Carry, don't transcode" (ADR 0006): JSON canonical on relays, protobuf local/P2P only —
  the answer to "how do you extend a public protocol without breaking it".
- ⚠ **Interop is demonstrated against one relay, and (b) says "Nostr-compatible".**
  `backend/cmd/hyfae_ffi/live_e2e_test.go` runs 7 tests against a real public relay (default
  `wss://nrl.ceskar.xyz`, env-gated `HYFAE_LIVE_RELAY`, throwaway identities, `hyfae-e2e`
  tag); `testbench/localrelay/relay.go` (khatru) covers the local case. Run the live suite
  against ≥2 more (a public nos.lol / relay.damus.io) before the thesis text claims
  third-party compatibility in the plural — this is the cheapest unmet-sounding claim in the
  whole package, and the fix is one afternoon of CI env vars.

## (c) Distributed storage and delivery over relays + peer-to-peer — **done**
Graded as of this revision (it is half the stated aim); previously parked as an ungraded
context feature. This is the largest engineering chapter in the system.

- Local persistence: `backend/pkg/v3/repository/sql/schema.sql`, 27 tables, sqlc-generated
  layer (`post_labels` PK widened to (post_id, labeler_pubkey, namespace, value) by the label
  multiplicity migration).
- Relay selection as set cover: `pkg/v3/network/netview.go` `SelectByCoverage` /
  `SelectByCoverageOutbox` (greedy set-cover over NIP-65 outbox lists).
- Background convergence: `convergence.go` (5-min reconciliation, connect-before-disconnect,
  pinned relays never dropped, day-zero bootstrap fallback).
- Gap-detecting backfill: `backfill.go` (dangling-reference scan + per-author oldest-held
  timestamp; two-phase discovery→fetch, pagination, pending-TTL pruning; early sweep on
  RecordHave) + `fulfiller.go` (trust-gated serving via `TrustOracle`+`minTrust`, SeenOn-based
  answers; `SetNameSearcher` answering Query-carrying wants — production wantlist answering
  since the search ticket). Draft NIP-HR spec: `docs/nips/content-requests.md` (ADR 0015,
  0017).
- Direct fetch over authenticated P2P sessions: `directfetch.go` (ADR 0017).
- Media, content-addressed, multi-route, hash-verified: `modules/media/media.go` (693 lines)
  + `bitswap.go` + `http.go`; fixed priority **Bitswap → author-hinted mirror → Blossom/HTTP**,
  sha256 verified on every fetch; 16 tests incl. `bitswap_e2e_test.go`.
- Transport: `pkg/yggdrasil/` embeds Yggdrasil + yggstack (gVisor netstack) as a real libp2p
  `TransportConstructor`; `pkg/swarm/` libp2p host, CIDv1/SHA-256 blockstore, UnixFS balanced
  DAG, Bitswap, deliberately **no DHT** (`routing.go` no-op router, ADR 0012).
- **The hybrid framing is (c)'s framing** — say it the same way in the thesis and at the
  defence: relays for reach and persistence without operating a server oneself, P2P for what
  relays will not hold and for recovery. Expect "why not one or the other?", and never write
  "serverless" — relays are servers.
- ⚠ Known deferrals, honest to state but outside what (c) asks for: UnixFS chunking not used
  on the v3 put path for >256 KiB attachments; no `OnFetch` re-seed hook; eviction doesn't
  delete swarm blocks; `p2p_ledger` was a zero-writer table until the contribution axis
  landed writers.
- ⚠ `pkg/v3/network/signaler.go` has an **empty `Loop()` body**. (c) does not mention NAT
  traversal or relay-preference negotiation; keep it that way and don't let the write-up
  drift into claiming either.

## (d) Trust model between users, weighting moderation — **done**
**Replaced 2026-10-26 by the subjective-logic effort** (`.scratch/subjective-logic/`,
tickets 01–11 landed and validated, 12 = thesis text). The model below is the predecessor
arithmetic, kept for the record; the landed model stores Dirichlet evidence counts, not
scalars. One row per landed ticket:

- **01** — `.scratch/subjective-logic/sources.md`: every operator the model uses, cited to
  Jøsang by page (opinion ↔ counts Eq 3.11 p.28; cumulative fusion = count addition Thm 12.2
  p.227; discounting Def 14.6 p.256; hybrid ABF/CBF p.231; forgetting Eq 16.5–16.8 pp.293-294),
  the adopted parameter table (W=2 forced, E=4 pseudo-evidence, half-life 180 days, co-rating
  floor n=5), and the verified Community Notes comparison.
- **02** — `wot.Evidence{R, W}` everywhere; legacy scalar columns dropped; `cmd/wotbackfill`
  replays the dev corpus (18 ratings → 926 axes, 0 mismatches) — derivability proven, not
  argued.
- **03** — `computeTag` is Def-14.6 discounting converted to counts fused by Thm-12.2
  addition; **W1/W2/W3 retired** (boundedness structural: discounting never inflates counts);
  a trusted dissenter keeps visible d-mass (P = 585/1282 pinned) — the weighted-average
  formula recorded below is gone, not tuned.
- **04** — `docs/adr/0039-trust-as-evidence-opinion-as-view.md`, the normative record.
- **05** — flag tally = Def-14.6-discounted unit testimony count-fused per (post, value);
  tiers are P vs 0.6 apply / 0.55 prompt; vote accrual is real (r, w) addition (agree+disagree
  = honestly contested).
- **06** — endorsement cap deleted: slope-damped lean (ceiling 0.6), per-source mass
  (0.25 derived / 1.0 compass), fused A⊕B cell write; ring {r:0, w:2} → 0.25 with belief
  exactly zero pinned.
- **07** — wiki revision resolution = trust-discounted endorsement fusion; contested is a
  verdict on the wire, never thinness.
- **08** — forgetting: day-granular λ_d = 2^(−1/180), lazy ≡ per-row (proven to 1e-12),
  unit-mass cell crosses absence at ≈ 598 days (pinned).
- **09** — `co_ratings` legs table + `dis = (c+1)/(n+2)` at n≥5; dependence-discounted friend
  fusion (a clone pair pinned at 91/311 vs one voice's 7/27); the friends-split badge in the
  thread view.
- **10** — bridge-weighted check tallies; prominent gated on a cross-camp supporter pair
  (one camp's word tops at plain); author's `dissentersApproving` is display-only and the
  (self, ·) prohibition is pinned experimentally.
- **11** — hyfsim scripted before/after on both engine binaries, bit-identical on replay:
  astroturf 0.250 → 0.793 (chorus fuses to b 0.398 / u 0.602), dissenter 0.103 → 0.416
  (below base rate, d = 0.270 visible). Figure + script + provenance:
  `.scratch/subjective-logic/validation/`.

The assignment names the model's *role*, not its rules (spec.md §3 explains why that is
deliberate while the design is still open). What exists (predecessor arithmetic, superseded
by the block above):

- `backend/pkg/v3/wot/wot.go` + `backend/pkg/v3/modules/rating/rating.go` (1,001 lines,
  31 tests). Kind 8801 carries signed agreement ∈ [−1,1] and quality ∈ [0,1].
- Per-tag person trust = 2-hop damped trust-weighted average of quality:
  `S[a] = W1·t[a] + W2·W3·(Σₙ t[n]·M[n][a] / Σₙ t[n])`, defaults W1=1, W2=0.5, W3=0.5.
- The never-derive/never-propagate rule is documented with its reasoning in
  `docs/adr/0009-trust-propagation.md` (chaining signed values flips sign and manufactures
  consensus nobody stated); ADR 0008 covers the two-axis split; the rule also lives in code
  comments at `rating.go:8-12` and `repository.go:503`.
- **Test enforcement is real and named** (re-verified this session):
  `TestRating_PropagatedTrustReflectsOnlyQualityNeverAgreement` (agreement=−1, quality=0.9;
  asserts propagated trust = W2·W3·quality, unaffected by the disagreement); the
  friend-agreements test (each friend's agreement surfaces as its own real,
  individually-attributed value, ordered by trust, never blended); the no-chaining test (bob
  never relays alice's opinion of dave to carol). Supporting: ~40 tests in `wot_test.go`
  (direct/transitive trust, tag isolation, pruning thresholds, IngestBulk gatekeeping,
  finite/non-negative scores).
- **No formal statement or proof exists anywhere** — grep for invariant/lemma/theorem/proof
  across the backend and all 26 ADRs returns prose only. The assignment asks for no proof, so
  this is not a gap; if the thesis ever claims one, it must actually supply one.
- UI honours the split: friends' real stated agreement is ordered by trust, never blended
  (`frontend/lib/modules/…`, WoT history screen; ADR 0008/0009).

## (e) Collaborative trust-weighted moderation, per-user effects, no network-wide removal — **done**
The centre of gravity of the revised aim. An early draft of this map said the value-based
effects were "not built — deliberately excluded"; superseded — the flagging ticket landed the
mechanism end to end and a review pass fixed three bugs in it.

- One WoT-weighted flag as kind:1985 (NIP-32) labels; namespaces `ugc`/`annotation`/
  `appreciation` closed by a CHECK constraint. Shared label code in `backend/pkg/v3/labels/`
  (Build/Parse over kind:1985) used by both moderation and wiki.
- **Weighted tally**: labelWeight = max(overall WoT, flagging-trust axis) + `flag:<value>`
  axis; benefit of the doubt 0.03/distance for unscored in-graph flaggers; clamped [0,1];
  apply tier = any trusted carrier OR tally ≥ 0.1 OR self-label; prompt tier = tally ≥ 0.03
  rendered as the agree/disagree row. In `modules/moderation/moderation.go`.
- **Collaborative votes**: kind:8825 (tags e/p/L/l, content `{"agree":bool}`). Agreeing
  applies the label for the voter AND accrues the flagger's trust-for-flagging and
  trust-in-flagged-tags (+0.2 both axes, persisted via SaveSelfRating); disagreeing lowers
  both. Foreign votes gatekept on voter WoT ≥ flag threshold.
- **Value-based effects, per-user, kill-switched**: nsfw and every cw-* value blur, spam
  hides-behind-reveal, off-topic/<tag> detaches the post from that tag's feed at read time
  (post module's feed assembly via the DetachedTags seam — moderation never imported);
  unknown values badge-only; settings kill-switch (`moderation.effects`) with a
  moderation.getEffects/setEffects op pair. Frontend renders all three effect shapes plus the
  vote row (`twitter_post_card`, `post_labels_provider` → PostLabelsView).
- **Self-label rules**: own-content values allowed; community-verdict values (spam, illegal)
  and off-topic rejected for self-labels, with a telling message.
- **Label multiplicity**: post_labels PK widened to (post_id, labeler_pubkey, namespace,
  value) via a data-preserving rebuild migration; same-value relabels latest-wins under the
  stale-replay guard.
- **No network-wide removal ever** is ADR 0022's documented stance (report-only, no
  relay-operator authority, enforcement by personal responsibility), with DetachedTags as the
  documented kill-switched exception at read time. That ADR plus the detach-seam story is the
  argument (e)'s clause asks for.
- Tests: moderation suite (tally tiers, vote agree applies+accrues, vote disagree lowers,
  foreign vote gated on voter trust, self-label rules, off-topic detaches tag, kill-switch),
  labels package suite, repository multiplicity test, six post-card moderation tests incl.
  the cw-food blur case.

## (f) Working, tested, documented implementation — **done**, except the documentation clause
- Backend: ~992 test functions across 141 files; 54k LOC non-test Go, 32k LOC tests.
- Live cross-relay e2e: `cmd/hyfae_ffi/live_e2e_test.go` (7 tests: post, comment+rating,
  friendship gift-wrap, DM, swarm media blob, notification sink, notification store).
- Auto-checked frontend↔backend contract: `backend/cmd/apidocgen` + `pkg/v3/apidoc` generate
  `frontend/BACKEND_API.md`/`.json` from the registry; freshness enforced by
  `pkg/v3/apidoc_freshness_test.go`; frontend side
  `frontend/test/backend_contract_conformance_test.dart`. A genuine, demonstrable anti-drift
  mechanism — worth a figure and a demo at the defence, and (as with (b)'s module contract)
  worth claiming in the thesis without having promised it in the assignment.
- FFI round-trip against the real `.so`: `frontend/test/ffi_roundtrip_test.go`.
- Frontend: 27k LOC Dart, 34 test files, analyze clean.
- "Used by its author and usable by others": true of the app; if you can add even one other
  real user by December, say so with a number in the text — FI §2.3.1 explicitly rewards an
  implementation "kterou v době odevzdání práce používá nejen autor".

### (f)'s documentation clause — the one genuinely thin spot, and it is cheap

(f) asks for documentation that lets a third party build and run the thing. **Build
instructions do exist** — `OVERVIEW.md:143-162` gives `make build` /
`go build -buildmode=c-shared ./cmd/hyfae_ffi`, `flutter pub get`, `flutter run`, plus a
prerequisites list; `frontend/README.md` and the testbench READMEs add detail. So (f) is
satisfiable, not aspirational.

But do not submit that file as-is, for two reasons found directly:

1. `OVERVIEW.md` is the document the inventory found **stale** — its status table describes
   the pre-v3 tree ("Wiki: backend not implemented") and contradicts current code. The
   instructions work; the surrounding claims do not. Its dependency list also names
   `modernc.org/sqlite` where the build uses `mattn/go-sqlite3` (cgo is unavoidable given
   `buildmode=c-shared` + libp2p, so check which driver is actually linked before writing it
   down).
2. There is **no repository-root README**. The entry point for "clone this and run it" is a
   design-overview document, which is the wrong shape for an appendix a committee will open.
   The **licence file is also missing** — the assignment names AGPL v3 and the repo has
   neither `LICENSE` nor a `license` field in `backend/go.mod` (see spec.md's Licence note).

The build has requirements a stranger would not guess, all real, none recorded outside
`backend/Makefile`:

- Android needs **cgo + the NDK**, and `NDK_ROOT` defaults to a specific installed version
  (`$(HOME)/Android/Sdk/ndk/27.0.12077973`) with only a comment saying to override it.
- Android builds need `-ldflags "-checklinkname=0"` (libp2p linkname trickery), which fails
  cryptically without it.
- `CGO_ENABLED=1` throughout, so a plain `go build` without a C toolchain fails for reasons
  the repo never states.
- The P2P layer is behind a **`nop2p` build tag** (`pkg/swarm/*.go`, `//go:build !nop2p`), so
  `go build -tags nop2p` is a supported configuration nobody documents.
- `frontend/BACKEND_API.md` is generated; editing it is the wrong move and the freshness test
  will say so in a way that reads like a broken build.

Action, roughly an hour: a root `README.md` covering prerequisites (Go with a C toolchain,
Flutter, NDK for Android), `make build` + `make copy` + `flutter run`, the `-tags nop2p`
variant, how to run tests including the env-gated live suite (`HYFAE_LIVE_RELAY`), a note
that `BACKEND_API.md` is generated, a pointer to `docs/adr/`, and the AGPL `LICENSE` file;
then correct or visibly mark the stale status table in `OVERVIEW.md`. For a Software
Engineering DP this is the cheapest quality signal available, and it is the part of (f) an
opponent can test in five minutes — in your favour.

## (g) Evaluation — **remaining** (the actual work of the writing semester)
**Update 2026-10-26:** a measurement suite exists — `backend/pkg/hyfsim` runs real engines
(one identity + database + trust view per persona, deterministic in-memory wire, action
schema generated from the operation registry); two language-model-driven pilots (factcheck3,
fame7) measured suppression, coverage, verdict divergence and long-run sanity on the
predecessor arithmetic, and the paired scripted adversarial campaigns of ticket 11 measured
both engines' arithmetic on identical configurations with bit-identical determinism. What
remains: the population-scale re-run of the pilots under the evidence model (deferred to the
user), and any human-subjects claim, which the design does not try to make. The chapter text
reflects exactly this split.

No measurement suite exists — zero `func Benchmark` in the backend, no eval/ or measurement/
folders. This is normal: the evaluation is the one part of any thesis that is necessarily
done while writing it. Raw material and harnesses that DO exist:

- **Recorded measurements to build on:** the duplication measurement (ADR 0002,
  1,497/3,454 lines = 43%); the relay-retention observation (ADR 0016 — deployed relays
  delete prior revisions of a replaceable kind; behavioural, with design consequence); the
  firehose/24k-post incident and its fix (ADR 0024 + follow-scoped REQ in `subscriber.go`);
  the payload-size freeze.
- **Harnesses:** `cmd/testbench` (multi-user TUI simulator over a local khatru relay) for
  multi-peer simulation; `cmd/hyfae_ffi/live_e2e_test.go` (env-gated live-relay suite) for
  real-relay measurement.

The two cheapest evaluations that satisfy (g), in priority order — both attack graded items:
1. **Flag-tally robustness** — how many colluding low-trust flaggers it takes to reach the
   apply tier (0.1) and the prompt tier (0.03), across graph distances and the
   benefit-of-the-doubt gradient. Attacks the centre of the stated aim (e) directly.
2. **Trust propagation on synthetic graphs** — randomised/small-world graphs, injected
   adversaries, what 2-hop damping costs in coverage and how much it blunts a sybil-adjacent
   attack. Tests (d), reuses the same synthetic-graph harness as 1.

Protocol overhead vs. a plain Nostr client is the cheap third option if a third data point is
wanted without new harness work (it reuses the payload-size freeze measurements), and it
touches (c).

## Limitations — doc-side (no longer a lettered requirement)
Three named, all already true and documented: friend-scoped ≠ cryptographic privacy
(ADR 0009), no sybil defence (ADR 0009: nothing in the literature is non-vacuous below ~10⁴
nodes), never operated at scale. Add: single-relay interop until (b)'s ⚠ is cleared;
plain-text wiki editor; media-plane deferrals listed under (c).

---

# Beyond the graded scope — delivered, not individually graded

These back the "beyond the graded scope" sentence of `spec.md` §1. None is a lettered
requirement; an opponent asking about any of them gets a description, not a defence. Do not
let the thesis text drift into grading them item-by-item. (Delivery/storage moved out of
this section into graded item (c) when the aim was restated.)

## Distributed collaborative wiki — **done**
- `backend/pkg/v3/modules/wiki/wiki.go` (1,720 lines, 40 tests): immutable kind:8818
  revisions, merge requests 8819, responses 8821, endorsements 8820, forks, DAG + backlinks,
  library, merge inbox, per-tag relay routing; LIKE search with newest-per-article dedup
  (also serving the search module's articles scope).
- The departure-from-spec and its evidence: `docs/adr/0016-wiki-non-replaceable-revisions.md`
  — real relays delete prior revisions of a replaceable kind, so history silently vanishes;
  hence non-replaceable immutable events instead of NIP-54's 30818. The strongest "we
  observed deployed behaviour and designed against it" story in the project.
- Client read policy: optimistic WoT automerge, disputed spans highlighted, my-version
  pinning (`frontend/lib/.../wiki_my_version_provider.dart`, ADR 0026).
- Gap (not graded): the editor is a plain textarea (`wiki_edit_screen.dart` TODO) — don't
  promise a rich editor.

## Encrypted private coordination — **done**
- `backend/pkg/v3/messaging/sealer.go`: NIP-59 gift-wrap over NIP-44, one shared boundary
  (ADR 0005 — "why one boundary not four").
- Users: `friendship` (bilateral consent, gift-wrapped rumor kind:30117), `dm` (ADR 0025:
  gift-wrapped, append-only, client-derived conversations, idempotent by rumor id),
  trust-shares broadcast to friends as kind:8803.
- Privacy honestly scoped in ADR 0009: friend-scoped, not cryptographic — aggregates are
  invertible even at ~10 users, so broadcast-own-opinion was chosen.

## Unified search — **done**
- `backend/pkg/v3/modules/search`: one search.query op over three day-one scopes — people
  (nodes SearchNodes matcher, case-insensitive name substring + npub/hex short-circuit),
  tags (post census prefix, blocked tags skipped), articles (wiki LIKE search); named scopes
  return only those sections, limit default 40 cap 100.
- Network ask for cold stores: name-search wantlist variant (WantList.Query) broadcast via
  rendezvous, answered by peers through the Fulfiller's SetNameSearcher hook. Honest ceiling
  kept: finds reachable people, not all people.
- Frontend: unified search screen with scope chips, people rows with follow buttons,
  ask-the-network action; search navigation (profile / tag-feed / article rows) tested.

## Browser (wasm) tier — **done**, not graded
The narrow claim, safe to make verbatim: *the v3 core runs unmodified in a browser, and here
is what that costs.* Design record: `.scratch/browser-wasm/spec.md` (6 tickets, all resolved).

- One Go package, two transports: `cmd/hyfae_ffi` builds the same engine composition root as
  cgo `.so` (`main.go`) and as a JS-global `.wasm` (`main_js.go`) — the wire contract is
  byte-identical, so the two cannot drift. Flutter picks the platform at one conditional
  import (`engine_factory_stub.dart`: io → FFI engine, web → worker-bridge engine).
- What genuinely did NOT change: all of `pkg/v3` — modules, engine, contracts. The whole
  browser adaptation is (a) build-tagged twins at 4 seams (identity, DSN, SQLite driver,
  swarm stub), (b) the Worker/bridge JS, ~250 lines.
- Storage: same 30-table schema on SQLite-in-wasm over OPFS (`ncruces/go-sqlite3` +
  `danmestas/go-sqlite3-opfs` VFS), verified in real Chrome — DB and identity both survive
  reload and cold restart (CDP smoke: `profile.set` marker read back by a fresh Chrome
  process). Identity mnemonic lives in IndexedDB, redacted from all logs.
- Measured costs (the honest half of the claim): binary **34.7 MB** trimmed (`-s -w`,
  `make wasm`); **P2P absent** — the `nop2p` swarm stub announces "P2P not available on
  this platform" in-band rather than silently missing (honesty rule); no filesystem (OPFS
  seam replaces it); polling event delivery (bounded 1024-event ring) instead of callbacks.
- Measured correction worth recording: the ENGINE needs no COOP/COEP (boots and serves on
  plain HTTP, `crossOriginIsolated:false`), but Flutter's `--wasm` dev server DOES send
  the headers (it loads skwasm), and under cross-origin isolation Chrome blocks Worker
  scripts served without their own COEP header — so the worker must load from a blob URL
  (as Flutter's own skwasm worker does). That blob-worker fix is what makes
  `flutter run -d chrome --wasm` work out of the box.
- Verified paths: `flutter build web --wasm` green; backend suite green on default and
  `nop2p` tags; js build green (`GOOS=js GOARCH=wasm`).

---

# Exploratory items — status, for honesty when asked
| item named in the assignment's "beyond the graded scope" sentence | real state |
|---|---|
| stance-annotated discussion tier | designed, unbuilt (`comment.go:9` is explicitly stance-free); `.scratch/next-horizon/issues/02-*` |
| post→wiki escalation | backend op `wiki.seedFromPost` exists (`wiki.go:561`) and is declared in the frontend contract (`backend_endpoints.dart:74`), but **nothing calls it** — `wiki_providers.dart:334` only documents the intent. Merge-hint on high-quality ratings missing. |
| key custody / NIP-46 delegated signing | `Signer` seam exists (ADR 0004), `RemoteSigner` unimplemented |
| private groups (MLS / shared key) | deferred entirely; nothing in code |
| additional transports (Tor, I2P) | enum-only today; FriendBridge deferred (ADR 0018) |
| sybil resistance | not built, explicitly rejected at this scale (ADR 0009) |

Nothing above is a graded requirement, so none of it can be missed. Do not upgrade any of it
to a requirement after the assignment is confirmed — the zadání cannot be edited then
(FI §1.1.4).

Roadmap tickets still open (all ungraded; free-hand work): functional-expertise trust axis
seed/leech polish, relay robustness/self-healing, escalation tail, aliasing/alias sharing,
visible load-more/backfill buttons. Tag block/mute and the composed feed builder have since
landed.
