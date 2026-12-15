# Hyfae — Vision

## What Hyfae is

Hyfae is an experimental decentralized social-network prototype on Nostr
where **every tag is a global, ownerless topic-community**. Users post,
discuss, rate, and flag content while a **per-tag distributed Web of Trust**
and voluntary resource sharing shape what each reader sees and serves.

**Why:** centralized platforms make moderation and availability depend on an
operator. Hyfae instead keeps trust, reading, storage, and serving decisions
on each reader's device. The original wiki/fact-check escalation design was
evaluated and retired; the current prototype is a feed and DM client with
trust-aware comments and moderation, not a federated wiki.

**What, concretely:** traction-aware feeds, NIP-22 comment threads,
two-axis ratings, gift-wrapped DMs, local search, relay/media plumbing, and
network/storage diagnostics. Trust has two distinct inputs: Quality can
propagate as damped evidence, while Agreement is only a rater's stated
opinion. Voluntary sharing is the proposed anti-free-rider mechanism, not
payment or zaps.

WoT filters and ranks. It does not appoint a global moderator, establish
objective truth, or fabricate consensus on a reader's behalf. The simulation
results include failure modes and negative results; the vision is a research
hypothesis, not a claim of demonstrated social success.

## Where the backend is

One engine tree: `backend/pkg/v3`. The rewrite replaced the first-generation
backend's broken substrate and grew through module contracts for identity,
posts, comments, ratings, moderation, DMs, relays, media, retention, search,
and storage. The pre-v3 tree is retired (ADR 0045).

The effective network boundary is now explicit (ADR 0051): **relays carry
all events; WebRTC carries media blob bytes only**. Event backfill uses relay
want/fetch messages. Media resolution uses local verified chunks, relay-
signaled WebRTC, then HTTP/Blossom. The old native Yggdrasil/libp2p/Bitswap
host and dual-key identity plane were retired on 2026-11-16; local UnixFS/CID
chunking remains and is not a native swarm.

Flutter is a presentation/platform tier over the same Go engine on native
FFI and browser WASM. There is no HTTP server between UI and engine.

## The least-viable product

**Target:** a build that a small group can test on mobile, desktop, and browser:
account creation and recovery, multiple account slots and local deletion,
posting, tagging, commenting, rating, moderation, and media transfer under
relay failures.

**Implemented in the prototype:** per-tag trust, tag-based posting and
discovery, NIP-22 comments, relay convergence and topic→relay discovery,
want-list backfill, the module contract, in-app notifications, trust-aware
flagging, account lifecycle, localization, a deterministic demo, and stamped
build tooling.

**Out of scope or retired:** wiki and fact-checking, Reddit, market, bazaar,
stories, private circles, cross-transport FriendBridge, native
Yggdrasil/libp2p/Bitswap, multi-device signing delegation, and a DHT.
NIP-10-complete thread interoperability and full NIP-17 DM semantics are also
not current capabilities.

**Validation boundary:** Linux, Android, and Chromium have recorded runtime
evidence; iOS has no equivalent recorded validation. The final submission
sweep did not produce a signed, updateable release APK. Public-relay
availability, production scale, and effects on real human beliefs remain
unproven. See
[docs/evaluation.md](docs/evaluation.md) and
[docs/limitations.md](docs/limitations.md).

**Standing principle:** the ambition is a scalable network, not only a small
demo. The prototype is a milestone. Decisions favor seams that let later
growth be additive—new ranking terms, another engine instance, or another
transport—over changes that would require replacing the module and storage
contracts.

## Reading the rest

- [docs/reviewer-guide.md](docs/reviewer-guide.md) — guided implementation,
  demo, source, and evidence tour.
- [CONTEXT.md](CONTEXT.md) — current canonical vocabulary; retired and
  deferred terms are explicitly separated.
- [docs/architecture.md](docs/architecture.md) — effective system boundaries.
- [docs/evaluation.md](docs/evaluation.md) — measured results, including
  unsuccessful criteria and alternative explanations.
- [docs/adr/README.md](docs/adr/README.md) — decision history with a short
  current-decision reading list and a complete index.
- [docs/archive/README.md](docs/archive/README.md) — superseded product and
  transport studies, retained only for rationale.
- `.scratch/common-vision/map.md` — the older working record from which parts
  of the vision and ADRs were compiled. It is working history, not a current
  implementation guide.
