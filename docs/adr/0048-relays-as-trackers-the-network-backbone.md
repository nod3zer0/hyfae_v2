# Relays as trackers, Blossom as custodian, direct p2p as an accelerator

Date: 2026-10-31
Status: accepted with the direct-event tier retired by ADR 0051 on 2026-11-07
and the kind-21007 referrals retired on 2026-11-18 — relay-list discovery now
asks for the author's `kind:10002` list directly over `kind:30008`
(relays-as-trackers ticket 02)

> **Transport correction (2026-11-16):** the native Yggdrasil/libp2p host,
> Bitswap exchange, `swarm.Run`, and `swarm.enabled` configuration described
> below were retired by ADR 0051's follow-up. They are not optional current
> runtime paths. Relays remain the event backbone; media uses local verified
> chunks, relay-signaled WebRTC, then HTTP/Blossom. The serving, convergence,
> and budget reasoning remains relevant only within that boundary.

(retroactive — written 2026-11-04 from `.scratch/relays-as-trackers/spec.md`,
which this project's own code-shape rule already called ADR-worthy and shipped
without one; see Context)

## Context

Over ~40 commits (2026-10-31 through 2026-11-02) this project built a
referral/ranking/serve-gate backbone on top of the relay layer — kind 21007
referrals, a trust-gated `ServePolicy`, a named-constant budget ratchet, and
a cold-start welcome allowance. Every individual piece has a test; none of
it has an ADR. A 2026-11-04 code-quality review found this gap: these are
hard-to-reverse, trust-adjacent wire-format decisions, exactly the kind this
project otherwise always writes one down for (see ADR 0046, shipped the same
week for the narrower kind-11003 discovery claim this backbone also uses).
This ADR is that record, assembled from the spec's own "Resolved decisions"
table rather than re-litigated — if something below reads wrong, that is the
review this ADR exists to invite, not a decision made here for the first
time.

The founding argument (restated, not new): direct peer-to-peer cannot be
the backbone for a mobile-majority network. Measured NAT reality (ProbeLab
May 2026, 4.4M traversals) put ~91% of peers behind NAT, hole-punch success
at 70% (±7.1), symmetric NAT at 39.7%, and ~36% of NATed peers never secure
a relay reservation at all. BitTorrent needed tracker+DHT+PEX+UPnP+uTP+BEP55
to work around this; IPFS needs DHT/IPNI/AutoNAT/CircuitRelay/DCUtR+QUIC.
Nostr relays replace all of that for discovery, signaling, and capped
fallback transport, for free, because this app already depends on them.

## Decision

**Nostr relays are trackers and custodians for events; Blossom servers are
custodians for blobs; the want-list protocol (ADR 0015/0017) is the
discovery fabric; trust-scoped clients are caches and indexers for the
people they trust; relay-signaled WebRTC (ADR 0038) is an accelerator on
every rung, never the only path.** The Yggdrasil overlay is demoted from
"the p2p stack" to a build-tagged optional dialer (`pkg/v3/network/p2p/*`),
kept for a parked future capability (ephemeral relays) rather than deleted.
No role in this design requires a mesh.

**Referrals are a coordination kind, not a `Have` variant.**
`KindReferral = 21007` grants a verifiable location hint, never bytes: a
responder that cannot serve content can tell the requester where else to
query. Event responses themselves travel over relays. The direct-event
signaling and discovery kinds 21008 and 11003 are retired by ADR 0051; media
uses its separate kind 21006 handshake.

**Serving is trust-gated by one policy, consulted once.**
`pkg/v3/network/serve_policy.go`'s `ServePolicy` returns a `Decision{Content
Allowance, Locations bool}` from a three-state `Verdict` —
`VerdictTrusted` / `VerdictUnknown` / `VerdictDistrusted` — because the
WoT's own `GetOpinion` already distinguishes "evidenced negative" from
"never evidenced" (carries uncertainty `u`) while the simpler
`TrustOracle.Trust(pubkey) float64` collapses both to `0.0`. Strangers get
referrals, never content bytes; follows, ledger-positive, and WoT-above-floor
requesters get full, uncapped service (`NoLimit`); everyone else gets
whatever a time-boxed welcome allowance still holds
(`BudgetWelcomeItems = 32`, `BudgetWelcomeBytes = 4 MiB`,
`BudgetWelcomeWindow = 1h`) — bounded per pubkey, not a location hint, since
a rate limit a requester can step around by asking for the cheaper thing
instead is not a rate limit. A config escape hatch can restore serve-everyone.

**Transport boundary (ADR 0051).** Relays are the only transport for Nostr
events. Relay-signaled WebRTC carries media blob bytes only; it does not offer
an alternate route for the event requests described in this backbone.
The fulfiller and the referral path both call this one policy, so "what may
I say to this pubkey" has exactly one author.

**Desktop and browser P2P startup is explicitly opt-in (2026-11-10).**
`swarm.Run` starts Yggdrasil/libp2p only when `swarm.enabled=true`; a missing,
false, or unreadable setting leaves fresh installs relay-only. The explicit
`swarm.start` operation remains available for a session-scoped opt-in, and the
P2P package's integration tests continue to exercise the listener/Bitswap
paths. This supersedes the earlier decision to defer the `nop2p` desktop
default flip; production startup no longer depends on changing build tags.

**Every emission rate is a named constant in `pkg/v3/network/budgets.go`,
never a literal at the call site**, so a protocol change that moves a rate
moves one symbol and the test that reads it, and two components can no
longer each pick their own cap: `BudgetReferralsPerWant = 3`,
`BudgetCapabilityRelays = 3`, `BudgetCoverageRelays = 4`,
`BudgetTagRelays = 2`, `BudgetDirectDeliveriesPerFetch = 2`,
`BudgetHaveAnswersPerWantPerRelay = 8`, `BudgetSignalingOffersPerFetch = 3`.
Measured by a 25-persona, two-shared-hub, 500+-turn hyfsim run with the
counters asserted post-run (ticket 07 milestone, 2026-11-02).

**Publishing this node's own relay list (kind 10002, NIP-65) was always the
intent; the prior silence was a bug, not a privacy stance.** A kind-10002 is
public by construction — that is what makes a node findable — so there is
no opt-in gate and no confirmation dialog on publish
(`pkg/v3/modules/rendezvous/relaylist_publish.go`). What the user gets
instead is visibility into *what* is being advertised and *how old* it is,
via the Indexing/Network diagnostics panel, not a prompt before every
publish.

**One concern per file, protocol constants exist once, decisions return a
reason, no speculative wire fields** — binding code-shape rules carried
over verbatim from the spec, because this part of the tree gets edited
often enough that the shape needed fixing ahead of time rather than
discovered in review.

## Deferred, not decided here

- Want-broadcast privacy (wants are visible to every subscribed hub peer,
  which is today's public-network status quo) waits on a parked,
  RetroShare-style "circles" scoping mechanism — no speculative wire fields
  land until that is unparked.
- A 24-hour (rather than flat 7-day) freshness floor for mobile relay lists
  was considered and parked, not built.

## Consequences

- Trust-gating now has one call site to audit, not one per feature that
  wants to know "may I tell this pubkey anything" — but it also means a bug
  in `ServePolicy` is a bug in every one of relay-serving, referral-answering,
  and the welcome allowance at once, not three independent failure domains.
- The budget constants are a claim someone can quote and measure against a
  named sim run; they are also now the one place a future ticket must touch
  to change amplification behavior, which is the point, not a cost.
- Yggdrasil/libp2p is now both build-tagged-optional and runtime opt-in.
  Production boots create no overlay listener by default; explicit starts and
  the P2P package's own tests remain the exercised paths.
