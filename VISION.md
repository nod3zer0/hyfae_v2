# Hyfae — Vision

## What Hyfae is

Hyfae is a decentralized social network on Nostr where **every tag is a global topic-community** — a subreddit with no admins, moderated by **per-tag distributed Web of Trust** instead of a moderation team. Users post, comment on anything, and escalate durable conclusions into a federated wiki.

**Why**: debate-rot. Conclusions never persist on most platforms — the same argument gets re-fought forever because there's no memory that it was already settled. The wiki exists to make argument cumulative even though the conversation itself stays ephemeral.

**What, concretely**: there are two surfaces, not three. Posts (the idea space — low-friction, real-time) and the wiki (the persistence layer — cumulative memory), connected by one relation: comments, which work identically on anything — a post, a wiki article, another comment. Refinement isn't a separate tier; it's what a comment thread is for. Escalating a thread into a wiki article is always a deliberate human action, handed a pre-filled draft from the source — never automatic.

WoT filters and ranks. It never gates which tier content may move between, and it never fabricates an opinion on your behalf — real ideas eroded by imagined consensus is the failure mode this vision is built to avoid.

## Where the backend actually is

Two Go trees exist. The **live tree** (`pkg/engine` + `pkg/router` + 16 modules) has the working feature surface — friendship, twitter, comment, wiki all function — but an unusable backend underneath: rendezvous never converged, WoT couldn't compute anything, multi-relay handling was broken. `pkg/v3` (network, wot, social, repository) is a deliberate bottom-up rewrite fixing specifically that — currently imported by nothing, so it runs nowhere yet.

**The route**: v3 grows upward and supersedes the live tree module by module — friendship first (the smallest surface that still exercises the whole stack: identity, relays, gift-wrap, sync), then twitter, comment, wiki. The live tree stays intact as a working reference until its last covered module is ported, then is retired. One real exception: `pkg/swarm` (Yggdrasil, libp2p, Bitswap, CID) turned out to be the most mature subsystem in the entire codebase, not missing scaffolding — it's kept exactly as it is, wired into the new substrate rather than replaced by v3's currently-nonexistent P2P layer.

Full detail in `docs/adr/0001` onward.

## The least-viable product

**Target**: roughly a month (soft, postponable) to a build ~10 friends can test on mobile and desktop — adding friends, posting, tagging, commenting, reacting, writing wiki articles, with real relay resilience, not a shared hardcoded relay list standing in for it.

**In scope**: WoT (per-tag, two axes — quality damped over two hops, agreement never derived, only ever shown as someone's real stated opinion), tag-based posting and discovery, comments unifying all discussion, real relay convergence plus WoT-signaled topic→relay discovery, backfill (wiki cannot work without it — its current wire format actively destroys history on every edit, independent of anything else), a real module contract, a basic in-app Notifier, and one flagging mechanism enforced by personal responsibility rather than any moderating authority.

**Out for now, not forgotten**: Reddit, market, bazaar (bazaar's screen is kept, deliberately, as a modularity showcase), stories, Circles (private groups — nothing currently precludes adding this later), full cross-transport FriendBridge, NIP-HR's anti-amplification apparatus, multi-device signing delegation, a DHT.

**Standing principle**: the ambition is a scalable network, not a 10-person demo — the LVP is a milestone. Decisions favor seams that let later growth be additive (adding terms to a formula, adding a second engine instance, adding a transport) over anything that would need tearing out once real scale arrives.

## Reading the rest

- `CONTEXT.md` — the glossary. Canonical vocabulary; terms here should read as opinionated, not descriptive.
- `docs/adr/` — the decisions, one per file, each hard to reverse, surprising without context, or the result of a real trade-off. Several correct or supersede earlier drafts made in the same design pass — that history is worth reading in the ADRs themselves, not just the conclusions, since more than one "obviously out of scope" call turned out to be wrong once a fact changed.
- `.scratch/common-vision/map.md` — the full working record this document and the ADRs were compiled from: every question asked, every fact that changed an answer, and the fog still ahead (spaces, tag-alias UX, the source-selection scoring algorithm, `intent`, multi-device disambiguation, an IPFS-style pinning service, and more) that isn't blocking this milestone but hasn't been designed yet either.
