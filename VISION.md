# Hyfae — Vision

## What Hyfae is

Hyfae is a decentralized social network on Nostr where **every tag is a global topic-community** — a subreddit with no admins, moderated by **per-tag distributed Web of Trust** instead of a moderation team. Users post, discuss, rate, and flag content, while voluntary resource sharing decides who serves it.

**Why**: centralized platforms make moderation and availability depend on an operator. Hyfae instead keeps trust, reading, storage and serving decisions on each reader's device. The original wiki/fact-check escalation design was evaluated and retired; the shipped system is a feed and DM client with trust-ranked comments and moderation, not a federated wiki.

**What, concretely**: a traction-ranked feed, NIP-22 comment threads with trust and moderation curation, gift-wrapped DMs, local search, relay/media plumbing and a network map. Trust is per-tag and two-axis: quality propagates with damping, while agreement is only displayed as the rater's stated opinion. Voluntary sharing is the anti-free-rider mechanism, not payment or zaps.

WoT filters and ranks. It never gates which tier content may move between, and it never fabricates an opinion on your behalf — real ideas eroded by imagined consensus is the failure mode this vision is built to avoid.

## Where the backend actually is

One engine tree: `backend/pkg/v3` — the bottom-up rewrite that fixed the
first-generation backend's unusable substrate (rendezvous never converged,
WoT computed nothing, multi-relay handling broken). It grew upward module by
module — friendship, twitter/post, comment, wiki, dm, relay, media — until
it covered the whole feature surface, and the pre-v3 tree was then retired
(`docs/adr/0045`). What the first pass got right is kept, not rewritten:
the Yggdrasil/libp2p/Bitswap swarm remains the most mature subsystem in the
codebase, wired into the v3 substrate behind a config flag rather than
replaced by a new P2P layer.

## The least-viable product

**Target**: a build a small group can test on mobile, desktop and browser — account creation and recovery, multiple account slots and local deletion, posting, tagging, commenting, rating, moderation and media transfer over real relay failures.

**In scope**: per-tag trust, tag-based posting and discovery, comments unified by NIP-22, relay convergence and topic→relay discovery, want-list backfill, the module contract, in-app notifications, one trust-weighted flagging mechanism, account lifecycle, localization, and documented release artifacts.

**Out for now**: wiki and fact-checking (retired), Reddit, market, bazaar, stories, private circles, cross-transport FriendBridge, NIP-HR's anti-amplification apparatus, multi-device signing delegation and a DHT. These are future options, not claims about the current app.

**Standing principle**: the ambition is a scalable network, not a 10-person demo — the LVP is a milestone. Decisions favor seams that let later growth be additive (adding terms to a formula, adding a second engine instance, adding a transport) over anything that would need tearing out once real scale arrives.

## Reading the rest

- `CONTEXT.md` — the glossary. Canonical vocabulary; terms here should read as opinionated, not descriptive.
- `docs/adr/` — the decisions, one per file, each hard to reverse, surprising without context, or the result of a real trade-off. Several correct or supersede earlier drafts made in the same design pass — that history is worth reading in the ADRs themselves, not just the conclusions, since more than one "obviously out of scope" call turned out to be wrong once a fact changed.
- `.scratch/common-vision/map.md` — the full working record this document and the ADRs were compiled from: every question asked, every fact that changed an answer, and the fog still ahead (spaces, tag-alias UX, the source-selection scoring algorithm, `intent`, multi-device disambiguation, an IPFS-style pinning service, and more) that isn't blocking this milestone but hasn't been designed yet either.
