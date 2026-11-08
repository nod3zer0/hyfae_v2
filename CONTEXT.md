# Hyfae

Hyfae is an experimental, decentralized social network built on Nostr, whose core thesis is voluntary resource sharing — Web of Trust replaces payment as the anti-free-rider mechanism.

## Language

### Core primitives

**Note**:
The single wire content type. Post/Comment/Rating/Article are constructors that embed `Note`, differentiated by `Kind` — never an inheritance hierarchy.
_Avoid_: treating Post/Comment/Article/Rating as subtypes

**Follow**:
A one-way, public declaration of interest in another identity (NIP-02 kind-3).
_Avoid_: Friend, contact, connection

**Friend** (legacy API terminology only):
No longer a relationship in the system. Older operation and field names such as `friendAgreements` and `friendPubkey` now describe followed identities. Trust-shares are public signed events, not friend-scoped messages.

**KindSpec**:
The static, declared-at-init intent of an event kind — its `Reach` (Broadcast|Targeted), `Scope` (Public|Circle), and whether it's `Cacheable` in principle.
_Avoid_: conflating with SharingPolicy

**SharingPolicy**:
The dynamic, per-peer decision of what to actually host/cache/bridge/relay right now — `f(WoT.Score(peer) × DeviceCapabilities)`.
_Avoid_: KindSpec

**Session**:
The ergonomic composition-root facade (e.g. `session.Post(...)`) that wires a pure `Note` builder to `Sealer`/`Sender` so leaf types never import transport.

**Engine**:
The composition root that wires ports, registries, services, and modules together.

**Profile**:
The selection of which modules/services/adapters are active for a given deployment target (headless relay / library / browser).

### Identity & devices

**Identity**:
One pubkey, shared across many `Device`s.

**Device**:
A single client instance under one `Identity`, with its own `DeviceCapabilities` (e.g. `Stable`, `CanServeCache`).

**LocalSigner**:
A `Signer` adapter that holds the private key directly.

**RemoteSigner**:
A `Signer` adapter that holds no key and delegates signing to another device (NIP-46).

**DeviceLink** *(future, unbuilt)*:
The record of one device delegating signing to another device's signer (remote-signing, NIP-46-style). Bigger than the LVP needs — deferred until cross-device signing, not just cross-device presence, is required.

**Peer-address announcement**:
A device's own signed, periodically-refreshed Nostr event advertising its current network address (Yggdrasil, libp2p). Lives only here — never duplicated into a profile, since addresses change far more often than profile data.
_Avoid_: Reachability (the aspirational name for a concept this simpler, already-working mechanism supersedes)

### Trust

**WoT (Web of Trust)**:
The trust-scoring engine that filters and ranks content; it never gates which tier content may move between.
_Avoid_: "reputation system" (implies gating)

**Rating**:
A judgement a user makes about a **post**, on two axes at once. The only thing a user rates directly in the normal flow.
_Avoid_: vote, score

**Agreement**:
The signed axis of a rating — whether the rater agrees with the claim, independent of how well it is made. Always **first-person and direct**: never derived or propagated from someone else's agreement, even via a trusted friend. The UI may order friends' real stated agreement by trust, but never blend it into a synthetic personal score — trusting someone's judgment does not mean sharing their opinion.
_Avoid_: like, upvote; a "predicted" or "estimated" agreement value (none exists)

**Quality**:
The unsigned axis of a rating — how well-made the post is, independent of whether the rater agrees with it.
_Avoid_: karma

**Trust**:
How far a user relies on a **person within one tag**. Derived by aggregating that person's ratings under that tag, and overridable directly.
_Avoid_: reputation, score, weight

**Tag-repair**:
A proposal by a trusted member of a tag-community that a post's tag is irrelevant and should be removed. Wrongly disputing one costs the disputer trust in that tag.

**Pledge** *(future, unbuilt)*:
A vouch that a person **has knowledge** in a tag, as distinct from a judgement of anything they have posted.

**Intent** *(named, not fully designed)*:
A lightweight agree/disagree stance attached when sharing, quoting, or commenting on content — feeds the Agreement axis only, without requiring a full `Rating`.
_Avoid_: Rating (a heavier, two-axis judgement; Intent is agreement-only and casual)

### Product surfaces

Two surfaces, plus one relation that cuts across both. There is no third surface.

**Idea space**:
The low-friction, real-time, disposable posting surface (Twitter-like).

**DM (direct message)**:
One gift-wrapped, append-only message between exactly two identities (ADR 0025). A conversation is client-derived from stored messages, never a stored thread entity; no read receipts or deletion exist. Sent and received through the same Sealer path a Friend request uses.
_Avoid_: Chat (the old engine's server-side thread-store model — retired with the old engine); kind-4 plaintext DM conventions

**Wiki**:
The persistence surface (NIP-54, `pkg/v3/modules/wiki`) — the network's cumulative memory, reached via an argument path (a debate written up as an article) or a reference path (a tip clipped directly from a casual post).

**Comment**:
The one relation for discussing or arguing about anything — a post, a wiki article, another comment. Freeform at write time; no stance, source, or for/against structure. One primitive (`pkg/v3/modules/comment`, NIP-22) for every surface, not a separate mechanism per content type.
_Avoid_: Refinement (retired — was a third surface in an earlier, superseded model; discussion is not a tier of its own)

**Fact check**:
A trust-weighted verdict on whether an attached wiki article belongs on a post (ADR 0034): the check IS the attachment (`post.attachContext`, kind:30007) — there is no separate free-text annotation kind. Readers cast an agree/disagree vote (kind:8823) that tiers the check hidden/plain/prominent per viewer, weighted by the voter's own `fn:fact-checking` standing with that viewer; readers who disagree are pointed at "Improve" (open the article in the wiki editor) rather than a bare downvote. Never has any post-level effect — Label is the one post-moderation concept.
_Avoid_: Community note (retired — ticket 11; the original free-text annotation, kind:30005, one per person per post, NIP-33 replaceable — folded into this, article-backed-only, surface because its tier gate degraded toward comment-spam under flooding instead of toward silence); Comment (threaded discussion, kind:1111, many per person, no verdict); Label (a NIP-32 namespace/value flag, open-vocabulary, never a trust-weighted per-viewer tier)

**Escalation**:
The always-manual, human-initiated act of turning a comment thread into a wiki article, pre-filled as a draft the author freely synthesizes; never automated, and does not attempt to structurally preserve which comments were for or against.

**Shelf**:
A person's public activity page — their posts, filterable by tag.
_Avoid_: Profile (already means the deployment-target module/adapter selection — an unrelated concept; do not conflate)

**Mention**:
An inline, freeform reference embedded in a post's body pointing at a specific other post (e.g. `[[post x]]`). Carries no stance — a plain reference, not an argument-graph edge. *v1 scope*: one `Mention` per post; letting an author reference several prior posts at once is deferred future work, to avoid complicating the first version. *Tentative, unbuilt*: could later optionally carry an `Intent` on the mentioned post, so the network learns how the mentioning author views each mentioned post — deferred, since forcing a stance gesture on every mention risks adding friction to what should stay a lightweight, casual reference.
_Avoid_: Cites (the topic-graph doc's stance-carrying shape — rejected; would resurrect the retired `Refinement` structure); conflating with the wire-level `Mentions` p-tag field (pubkeys addressed, for inbox-relay delivery routing) — a post-level `Mention` derives an entry there for the target's author, but the two are different granularities (a post vs. a person)

### Circles & privacy

**SharedCircle**:
A mutual-consent, shared-key (or MLS) private group; protects against both outsiders and relays (metadata-private).
_Avoid_: PersonalLens

**PersonalLens**:
A unilateral, WoT-derived private list used as a view filter or targeting set; a guardrail, not a privacy boundary.
_Avoid_: SharedCircle, "Circle" when the meaning is ambiguous

**CircleConfig**:
A Circle's versioned, policy-driven configuration (governance, module set, relay, moderation, membership).

**CirclePolicy**:
A pluggable, registered implementation of one facet of a Circle's configuration (e.g. `GovernancePolicy`, `RelayPolicy`).

**EmbeddedRelay**:
An in-process Nostr relay a stable node runs for itself or, in circle-private mode, for a fixed set of allowed pubkeys.

### Transport & relays

**Relay convergence**:
A client actively switching which relays it connects to as it learns which ones its friends use, to maximize coverage without needing a static list. The differentiator versus other Nostr clients, which sit on a fixed relay list.
_Avoid_: relay selection (too static-sounding — convergence is ongoing, not one-time)

**Topic-relay signal**:
A social, WoT-filtered "I find this relay useful for this tag" declaration (`kind:30002`), read by others to learn which relay to ask about a tag they haven't found yet. Signaling, not a scored ranking.
_Avoid_: relay set (implies curation/nomination, not an ambient signal)

**Pinned relay**:
A relay the user manually declared they want kept connected; relay convergence always includes it in its target set and never drops it, so manual choice and automatic convergence coexist instead of one overriding the other.
_Avoid_: Custom relay (UI copy, ambiguous about persistence); static relay list (the anti-pattern Relay convergence exists to avoid — a Pin is a per-relay opt-out, not a fixed set)

**Temp relay**:
A TTL'd, ephemeral rendezvous relay for an active session; an optimization layer that always falls back to the permanent inbox/outbox.

**Gateway**:
A native node that proxies mesh access for a browser peer that can't dial in directly.

**Publication watermark**:
An author's signed, per-week replaceable event (kind 30006, d-tag = ISO week) carrying per-kind counters of everything the author published since Monday UTC. Followers compare the counters against what they've actually seen and gap-fill via wantlist on a shortfall. The detection half of relay-robustness; history beyond the current week stays the historical-ask mechanism's business.
_Avoid_: sync marker (implies state reconciliation, not gap detection); heartbeat (that's the canary's business — liveness of the relay, not completeness of content)

**Relay canary**:
The per-relay loss detector riding the Healer's 1-minute tick: re-request one of the node's own recently-published events from each relay it published to, where 3 consecutive misses mark the relay as wiped in the NetworkView (a single hit clears it). A wiped verdict kicks one convergence pass and triggers self-redelivery.
_Avoid_: health check (latency probing is the Healer's other half; the canary detects content loss, not slowness)

**Self-redelivery**:
Re-seeding a relay the canary convicted of wiping content: the last ~month of the node's own posts plus the current state events (profile, follow list, watermark), verdict-triggered with a per-relay daily cooldown — eventually-consistent healing, never periodic re-push.
_Avoid_: re-publish (the events already existed; this re-pushes held content to a relay that lost it)

**FriendBridge** *(future, unbuilt)*:
A courier that rebroadcasts a signed event between two friends isolated on different transports (e.g. Tor-only and clearnet), who cannot otherwise share a relay. Not a fix for relay-convergence lag — ties to transports not yet built.

**Notifier**:
The in-app, author-aware alert that something happened to you specifically (a comment on your post, a reaction, an accepted friend request) — as opposed to a generic feed refresh signal. No OS push; distinct from and independent of `FriendBridge`. Surfaces an already-received event locally; it never delivers anything over the network itself — that's the note's `Mentions`/`Recipients()`-driven inbox-relay routing's job (NIP-65 inbox/outbox).

### Tags

**Tag**:
A flat, global topic-community. Posts, comments, and wiki articles all carry tags; a piece of content may carry several and is visible through each independently. Not hierarchical — relatedness between tags comes from co-occurrence or a viewer-accepted equality declaration, never a declared parent.
_Avoid_: Topic-as-node, category, subreddit (as an owned entity — a tag has no owner)

**Space** *(future, unbuilt)*:
A view aggregating several tags together. Mechanics undecided — whether persisted, shared, or a private saved filter.

**Subscription**:
A standing declaration of interest in a specific article, thread, or tag, distinct from following a person. Drives automatic backfill; content outside a subscription is only backfilled on demand when opened. Created either explicitly by the user or implicitly by reading/interacting with a tag enough to strengthen or create one — one editable list either way, not two parallel interest-tracking mechanisms.
_Avoid_: follow (person-scoped, not content-scoped)

**Alias declaration**:
An identity's public, signed statement that two tag spellings name the same community (e.g. `#bio` and `#biology`). A declaration has an attributable author and remains a historical fact; it is neither ownerless canon nor a change to somebody else's view.
_Avoid_: canonical tag, rename, merge (there is no naming authority and signed posts are not rewritten)

**Accepted alias group**:
A reader-local, reversible grouping formed by the symmetric, transitive closure of alias declarations that reader accepts. It joins matching, trust presentation and local tag moderation without erasing the original spellings. Suggestions do not join until accepted. Removing an accepted declaration recomputes the remaining groups; it does not delete another identity's declaration.
_Avoid_: global alias table, permanent merge

**Alias withdrawal**:
A declarer's signed statement withdrawing one of their earlier alias declarations. Other readers may use it to recompute their local groups. It is not deletion of the historical declaration and gives the declarer no veto over other declarations.

### NIP-HR (content backfill protocol)

**Discovery request / Have**:
Phase-A — "which events matching this filter do you hold?" and the additive, uncapped answer listing ids held.

**Fetch request / Fulfillment marker / Fetch reject**:
Phase-B — "send me these ids over one of these transports," a delivery claim used to cap duplicate responders, and a transport-negotiation response.

**SeenOn**:
The relay a responder itself received a request on — the only non-spoofable relay-mode delivery destination.

**Direct mode**:
Answering a fetch over an already-authenticated connection (Yggdrasil/libp2p) to a specific known peer, instead of over a relay. Any connected friend holding the content may answer, not only the content's author.
_Avoid_: relay mode (the other delivery path, chosen by source selection, not by the requester naming a destination)

### Local data

**Refetchable cache**:
Foreign content, evidence and media plus rebuildable artifacts that the active account can discard locally with later rediscovery possible. Rediscovery is not guaranteed. Refetchable-cache usage is distinct from protected records and from unrelated accounts on the same device.
_Avoid_: disposable database (logical objects and physical disk overhead have different accounting)

**Protected local state**:
The active account's identity/device state, authored history, curated choices and evidence needed to preserve them, local read/navigation state, and explicitly retained media. It remains visible in physical storage accounting but is not eligible for generic cache purge or eviction.
_Avoid_: cache trash (being stored locally does not make every record disposable)

**Retention scope**:
A global default or an explicitly configured person, exact-tag or accepted-alias-group retention choice for refetchable cache. Age means the content's authored age; a count means unique logical objects. When several explicit scopes apply to one object, any admitting scope preserves it. Media-byte ceilings govern unpinned media rather than implicit lifetime limits on protected media.

**Cache purge**:
A local, whole-object removal of currently held refetchable cache after preview of unique objects and shared effects. Ordinary subscriptions or explicit requests may repopulate it. Never an unsubscribe, unfollow, block, unalias, moderation verdict or relay deletion.
_Avoid_: delete everywhere, permanent block

**Orphan annotation**:
An annotation whose referenced content is not currently held. It may be retained within a bounded buffer and expire or be evicted early, but it cannot establish that its missing root was locally held or verified. Protected own annotations remain protected independently of a foreign root's availability.

**Physical storage usage**:
Actual on-device file/page consumption for the active account, separately identifying media, database content, indexes, reusable free pages and write-ahead/temp files where measurable. It is not the sum of logical per-person or per-tag attributions and does not necessarily fall by the nominal size of purged content until space is reused or compacted.
