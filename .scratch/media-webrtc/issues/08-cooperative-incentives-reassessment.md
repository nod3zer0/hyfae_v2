# 08: Reassess prior-art recommendations against current WebRTC state — cooperative incentives

Type: research

Status: resolved

Filed: 2026-11-12. Owner frame: "replace the crypto incentives with
cooperative incentives so clients and people are able and willing to share
(like WebTorrent or GitLab)."

## Question

The 2026-11-12 prior-art analysis (see `../research-prior-art.md`) produced
eight recommendations. Tickets 01–07 have since moved the blob plane
considerably (multi-source swarming landed, peer plane retired, TURN decided,
Blossom fan-out designed). Which recommendations still stand, which are
already (partially) built, which are contradicted, and what does the
cooperative-incentives thesis add?

## Answer

### Per-recommendation status

| # | Recommendation (2026-11-12) | Status against tickets 01–07 | Verdict |
|---|---|---|---|
| 1 | NIP-77 negentropy as phase-0 of NIP-HR | Untouched by blob-plane work; want-list still announces ids cold | **Stands.** Complements, not conflicts |
| 2 | Bitswap-style exchange state (`DontHave`, `Cancel`, in-flight limits, stale-provider expiry, peer quality) | 03 fixed claim reaping + MAX_SESSIONS re-check at choose; 05 added scoped per-leaf `ERR`, 64-request cap, claims age-out; `UsefulnessCredit`/peer tiers pre-exist | **Half-built.** Remaining gap: cross-fetcher peer-quality ledger propagation and a real `DontHave` broadcast (vs per-request `ERR`) |
| 3 | Fix wire encoding + 21000→30008 doc drift | Nothing in 01–07 touches it; NIP-HR §"Wire encoding mismatch" still flagged unresolved | **Stands, now more urgent** — 07's Nostr-compatibility goal (`imeta` `url` for plain clients) has the same interop spirit, but the coordination kinds remain Hyfae-internal |
| 4 | Watermarks + NIP-77 for friend-post awareness | Event-plane, not blob-plane | **Stands** (outside this feature dir) |
| 5 | People discovery via tag co-presence | Untouched here; see `.scratch/cold-tag-and-discovery-scroll` | **Stands** (outside this feature dir) |
| 6 | Track NIP-AC; add encrypted signaling | 07 decided TURN fallback (reversing ADR 0038's no-TURN posture) and reordered the ladder to local → WebRTC → Ygg → HTTP | **Contradicted in part, refined:** TURN decision is correct for "able to share" (91% NAT reality, ADR 0048) and cooperative incentives — restrictive-NAT peers go from non-participants to participants. **But the NIP text is now stale** (see doc drift below). NIP-AC alignment still worth doing at signaling-shape level |
| 7 | Pre-committed rotation onto migration labels | Identity-plane, not blob-plane | **Stands** (see `.scratch/key-custody-and-recovery`) |
| 8 | Community-Notes bridging signal for fact-checks | Unrelated to this dir | **Stands** (see `.scratch/fact-checks`) |

### Doc drift found during reassessment (fix when 07 lands)

1. `docs/nips/webrtc-signaling.md` still says "**no TURN** — pairs that need
   a relay fall back to HTTP" and the implementation section says "no TURN
   field, code path, or plan exists … rejects TURN URLs by construction."
   Issue 07 decided TURN as the WebRTC fallback. NIP, `pkg/rtc` default
   filtering, and ADR 0038 must move together with 07's implementation.
2. Same doc calls WebRTC "the ladder's third rung (local → bitswap → webrtc
   → http)". Issue 07's decided ladder is local → WebRTC → Yggdrasil → HTTP.
3. ADR 0048's "relays carry events, WebRTC carries media bytes" is
   untouched by 07 — good; the TURN change does not reopen the transport
   boundary.

### The cooperative-incentives assessment (owner's frame)

The field (research §"Incentives literature") splits into pay / enforce /
make-sharing-frictionless. Hyfae's ServePolicy is trust-tiered generosity —
the third family. Under that lens, evaluating what exists:

**What already serves the thesis well:**

- Serving is automatic and invisible — a viewer who finished a download
  seeds verified leaves with no action (05, decision 3). This is the
  WebTorrent/PeerTube property that actually drives participation.
- Stranger generosity is bounded, not refused: welcome allowance (32
  items / 4 MiB / hour) + referrals (21007) mean an unknown peer is served
  a little and pointed further — nobody hits a hard "pay me" wall.
- Reciprocity exists as ranking, not accounting: `PeerTierServed` >
  `PeerTierFollows` > stranger, `UsefulnessCredit` reordering within a
  tier. This matches the Piatek one-hop-reputation result (better than
  byte-accounting) and avoids the Levin tit-for-tat trap.
- 07's TURN decision is an *ability* fix: without it ~40% of NATed peers
  could only ever consume. Cooperative incentives require the median peer
  to be able to give at all.

**Gaps the literature says matter (recommendations, in priority order):**

1. **Contribution visibility (GitLab lesson).** Serving is currently
   invisible to the server's own user — no surface says "you served N peers,
   M chunks, this week." In volunteer communities, visible contribution is
   the incentive; enforcement is not. Cheap: a NetworkView counter + one
   diagnostics/dashboard line. No wire change.
2. **Reciprocity is durable already — surface it, don't rebuild it.**
   Verified during this pass: the served-me ledger persists (Backfill's
   `SetServedRecorder` writes durable rows; `PeerRanker.Seed` reads them
   back at boot, stale rows keep their original decay stamp), with a
   one-day half-life answering "who will answer me right now" and the
   `UsefulnessCredit = 8.0` saturation ceiling keeping measured credit
   below the tier table (`pkg/v3/network/peerrank.go`,
   `budgets.go:143`). One-hop reciprocity has durable memory and correct
   decay; it is just never shown to the user who earned it — so gap 1's
   visibility surface is the only missing piece.
3. **Do NOT add byte-for-byte accounting or serve-gates-as-punishment.**
   The measurement literature (Levin; Meulpolder) is unambiguous: strict
   tit-for-tat breeds strategic clients and private-tracker-style ratchet
   enforcement breeds hoarding. Keep tiers generous at the top and bounded
   at the bottom. If anything tightens, tighten the *stranger welcome
   allowance* under load, never the trusted tier.
4. **Finish recommendation 2's remaining half as cooperative signaling,**
   not as enforcement: a `DontHave`-grade response lets honest
   non-holders decline cheaply instead of going silent ("treat silence as
   retry-wider" is exactly the ambiguity that wastes goodwill budget).
   Peer-quality observations should feed ranking only.
5. **Trust-from-service is already built — this item was written in
   error and is superseded by the 2026-11-12 grilling session.** The
   `fn:contribution` axis (`rendezvous.handleContribution`, main-functions
   ticket 05) already publishes decayed per-peer serving scores into the
   WoT self-vector, with the anti-gaming matched-to-want rule (volume
   counts only wants this node actually saw) and the self-row exclusion.
   The farmed-trust concern is answered by that rule plus per-peer
   top-scorer normalization, not by abstaining. The axis is already
   surfaced in the Dart trust breakdown sheet.

**Net:** the ticket state has converged on the cooperative-incentive design
more than the original recommendation list assumed — ability (TURN, Blossom
fallback, chunk swarming with partial seeding) is nearly complete; the
remaining work is visibility (gap 1), durable memory (gap 2), and honest
docs (drift list above). None of the eight original recommendations is
invalidated; two are partially built, one (TURN) was decided in the opposite
direction to the original NIP text and that text now needs the update.

## Session outcome (grilling, 2026-11-12)

A grilling session on implementing the cooperative-incentives
recommendations settled every branch; the gaps narrow to **blob-plane
ledger rows + a serving digest + week framing** (trust-from-service and
durable reciprocity already existed, per gaps 2 and 5 above). Four
tickets carry the outcome:

- **09** — blob-plane serving enters the contribution ledger and panel
- **10** — `contribution.served` digest notification (blocked by 09)
- **11** — measure silence-cost in hyfsim; `DontHave` only on evidence
- **12** — doc drift: TURN/ladder texts (blocked by 07's implementation)

Round 1 also settled: two parallel digests (resource and judgment) in
one presentation family, never merged; both planes counted in v1; both
directions shown, aggregates only; per-peer detail stays diagnostics.
