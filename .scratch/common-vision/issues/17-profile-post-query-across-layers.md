# Querying a person's profile/posts when relays are stale, across both layers

Type: grilling
Status: resolved

## Question

How does a client fetch a person's profile and posts when the relays it's on don't have current data — and how does that draw on both the Nostr-relay layer ([Minimum backfill](07-minimum-backfill.md)'s want/fetch protocol) and the P2P layer ([P2P layer scope](09-p2p-scope.md)'s Yggdrasil/libp2p/swarm), including answers from peers other than the author (who may be offline or overloaded)?

This surfaced after both of those tickets closed, and may reopen part of the map's Out-of-scope call on NIP-HR "direct mode" — that call was made before [P2P layer scope](09-p2p-scope.md) established that Yggdrasil/libp2p is real, working, production infrastructure, not scaffolding. Direct-mode fetch (asking a specific friend over an authenticated Yggdrasil/libp2p session, per `docs/nips/content-requests.md`'s original delivery model) may now be cheap to add rather than genuinely out of reach.

Resolve:

- Is the relay-based want/fetch protocol (already adopted per [Minimum backfill](07-minimum-backfill.md)) sufficient on its own for "fetch X's profile/posts," given it already supports author-range filters and third-party answering (any peer holding matching content can respond, not just the author) is inherent to that protocol's design?
- Does a direct P2P path (asking a friend's device directly via Yggdrasil, bypassing relays) get added for the LVP, given the infrastructure to carry it already exists? If so, is it a fallback when relay fetch is slow/empty, a preference tried first for friends, or parallel?
- Does this reopen the map's "NIP-HR direct mode... far beyond what a 10-friend test needs" out-of-scope call?
- Profile (kind 0) specifically: confirm the existing want-query shape (author + kind + time range) already covers fetching a stale profile, or whether it needs its own case.

Outcome may amend [Minimum backfill](07-minimum-backfill.md) and the map's Out-of-scope section.

## Answer

### Direct mode is back in scope; the anti-amplification apparatus stays out — but build the seam for it

The map's original out-of-scope call bundled two different things: direct-mode delivery to a specific authenticated peer, and the budget/tier/jitter machinery NIP-HR built to defend against reflection at internet scale. Only the second is genuinely unneeded at 10 users — the first carries none of the amplification risk the machinery defends against (a direct session can't be redirected at a third party; the requester can only flood itself). **Resolved: add direct-mode fetch to a known, addressable friend now; the anti-amplification apparatus (budgets, transport tiers, jitter, `MAX_FULFILLERS`) stays out.**

**One qualification**: "some mechanism is needed, as we need to have the app ready to scale." The decision point introduced below (source selection) must be built as an extensible seam a real budget/scoring policy can slot into later, not hardcoded logic that would need tearing out — the same "no scaling corner" shape already used for [How trust propagates](15-trust-propagation-model.md)'s damped propagation.

### Source selection belongs to rendezvous/the connection manager, not to individual fetch call sites

This is the most significant addition. Deciding *how* to ask for something — relay want/fetch, or a direct ask to a specific connected friend — is not a per-request choice made by whatever feature needs the data; it is a **standing capability of rendezvous/the connection manager**, which gathers signals and decides per request:

- Which relay already has active peers who know the target (a relay-level social-proximity signal).
- Whether you already have a free/live connection to a relevant peer, or an independent reason to be talking to them anyway (piggyback opportunistic exchange rather than opening a new connection for one ask).
- Device capability/stability of a candidate peer (a fast, long-lived server-tier device is a better source than a phone that might sleep) — ties to the existing `DeviceCapabilities` concept.

**Decided**: this scoring/decision function exists as a first-class component. **Not decided, deliberately**: its exact weights/algorithm — that's implementation, and this map produces decisions, not code.

### Batch by common source, not one request per author/tag

If one friend is a good source for several things you're interested in (multiple authors you both follow, or a shared tag), a direct-mode ask should be able to name multiple interests in a single request rather than firing one request per author. Decided as a requirement on the fetch request shape; the batching logic itself is implementation.

### A decliner may point elsewhere

When a peer can't or won't answer a direct-mode ask, it may optionally name another peer likely to have the content, if it knows one — extending the existing reject/negotiation path (`FetchReject`, kind 21005) beyond transport renegotiation to also carry a peer suggestion.

### Users may state a preferred way to be reached

Device, relay, or address preference is user-specifiable, not purely inferred by the connection manager. This connects to the multi-device work already deferred in [P2P layer scope](09-p2p-scope.md) — full design (the settings surface, how a stated preference weighs against the automatic scoring function) is fog, not decided here.

### Urgency reuses the split already decided in backfill, extended to source selection

[Minimum backfill](07-minimum-backfill.md) already split automatic backfill (subscribed content) from on-demand, notify-when-ready backfill (cold browsing, explicitly naming "opening a random profile" as the example). That same split now also governs *source selection*: prefetching can afford to wait for the cheapest single source; a user who just tapped a profile and needs data now can justify asking multiple sources more aggressively. No new mechanism — this is the existing distinction doing double duty.

### Confirmed without change

- Any connected friend holding matching content may answer in direct mode, not only the content's author — same Fulfiller logic already decided for relay mode, applied over a direct transport instead of relay pub/sub. Restricting direct mode to author-only would make it strictly weaker than relay mode for no reason.
- Profile (kind 0) needs no new mechanism — it's a regular replaceable event, and the existing want-query shape (author + kind + time range) already covers fetching the latest one.
