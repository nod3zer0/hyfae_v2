# Hyfae domain vocabulary

Hyfae is an experimental decentralized social-network prototype built on
Nostr. Its research hypothesis is that voluntary resource sharing and a
topic-scoped Web of Trust can improve availability and moderation without
payments or a central operator.

This file defines **current** vocabulary. Historical design terms are listed
separately so old ADRs and tickets do not silently change the present model.

## Content and identity

**Note** — the engine's normalized representation of a signed Nostr event.
Posts and comments are distinguished by event kind and module behavior, not
by an inheritance hierarchy.

**Post** — a kind-1 microblog note carrying at least one tag. It may contain
text, media references, quotes, language metadata, and person/post mentions.

**Comment** — a NIP-22 kind-1111 event discussing a post or another comment.
The implementation does not reconstruct ordinary NIP-10 kind-1 replies into
the same thread model.

**Calendar event** — a NIP-52 kind-31923 time-based event with a title,
start/end times, optional locations, and explicit place/topic tags. Place
tags are discovery conventions, not verified geography. An optional `g`
geohash comes only from the user's explicit GPS or OpenStreetMap selection;
approximate area precision is the default. Feeds rank held
upcoming events by distinct latest RSVPs; they do not claim global attendance.

**RSVP** — a NIP-52 kind-31925 response with status `accepted`, `tentative`,
or `declined`. The latest response per person and event coordinate determines
local attendance counts and the viewer's own displayed status.

**Repost / Boost** — a NIP-18 kind-6 or kind-16 signed wrapper attributing a
target to a reposter. Read paths resolve wrappers to their embedded targets:
feeds and main search present the target once with reposter attribution, never
as a second wrapper-shaped post. Posts and calendar events share target-text
search and tag-scoped discovery while retaining their own appropriate post or
event cards.

Posts may carry an explicit `g` geohash and an `a` calendar-event reference.
Event details reuse the ordinary NIP-22 discussion thread. The personal
Agenda lists events authored by the viewer or marked accepted/tentative;
the event map plots held events that carry a geohash.

**Identity** — a Nostr secp256k1 keypair. Interactive devices belonging to one
user intentionally restore the same social keypair through the recovery-phrase
or encrypted-backup flow, so each can author offline under one npub and share
ordinary replaceable-event coordinates. Availability devices instead use
independently keyed ADR 0057 enrollment and cannot author social content.
NIP-46 delegation is not used for this multidevice model.

**Account slot** — one device's local custody and storage record for an
identity. Slots support multiple accounts and local deletion; they do not
represent server-side accounts.

**Signer** — a capability interface for signing and encryption, not an API
that exports private key material. Native builds use a sealed local key; the
browser can also use a NIP-07 extension.

**Demo account** — a separate deterministic local account populated through
real engine modules over an in-memory fake network. It is for inspection and
testing, not evidence of live network delivery.

## Ratings and trust

**Rating** — a user's direct judgment of a post on two independent axes:
Agreement and Quality.

**Agreement** — the rater's stated position on a claim. It is first-person:
the engine never derives, propagates, or blends somebody else's Agreement
into a synthetic personal stance.

**Quality** — the rater's judgment of how well-made content is, independently
of whether the rater agrees. Quality evidence contributes to person trust.

**Trust / WoT (Web of Trust)** — a viewer-specific assessment of a person in
a topic context. Trust is represented as positive/negative evidence counts,
with uncertainty, decay, and bounded damped propagation. Derived opinions
are views over that evidence, not global reputation scores.

**Trust share** — a public signed event carrying a sender's raw quality
evidence cells. Partial slices publish changes; a verified complete refresh
also authorizes retraction of cells absent from the sender's vector.

**Follow** — a one-way public NIP-02 kind-3 declaration of interest in a
person. It is distinct from a content Subscription and from the retired
Friendship protocol.

**Traction** — feed-ordering evidence derived from engagement and read/impression
state. It is not a global truth score and does not convert Agreement into
fact.

## Moderation

**Flag / Label** — a signed proposal about content, a person, media, or an
object. Flags do not delete content for everybody. Each viewer's trust walk
and settings determine whether a flag is displayed, prompts action, blurs,
hides, or has another local effect.

**Vote** — a response supporting or dissenting from a flag. It contributes
moderation evidence; it is not the same thing as a content Rating.

**Content warning** — a neutral `cw-*` community label or an author's signed
NIP-36 `content-warning` metadata. The built-in categories cover sexual
content and nudity, violence and distress, health, flashing lights, and
spoilers; custom categories remain open. Each viewer chooses show, blur, or
hide per category and for unconfigured categories. Device-local synonyms
select a canonical category at compose time and share its response without
rewriting signed events.

**Built-in report vocabulary** — the shared negative starter set covers spam,
harassment, hate, threats, doxxing, scams, malware, impersonation, malicious
bots, misinformation, manipulated media, non-consensual sexual content, CSAM,
and illegal content. These labels remain trust-weighted proposals. Severe
media accusations pause automatic retrieval and unpinned caching, but an
explicit reader review can always fetch verified bytes ephemerally; no special
evidence flow or permanent preview ban applies.

**Block** — the heavy local verdict tier. Depending on its scope, it can
refuse future ingest and purge currently held matching records on that
device.

**Mute** — the lighter local verdict tier. It excludes matching records from
reads without the block tier's destructive purge semantics.

**Hidden content log** — a local record of moderation effects applied to the
viewer's own surfaces. It is evidence of local filtering, not a network-wide
deletion log.

**Moderation standing** — evidence about a person's behavior or role used in
moderation decisions. It includes structural observations and explicit vouch
or flagging-skill signals; it is not a platform-appointed moderator role.

**Network context** — a viewer-relative, inspectable summary of an account's
trusted follows, moderation vouches, real-person attestations, first local
observation, direct reports and disagreements, and curated-list endorsements.
It is not a global reputation score.

**Curated moderation list** — a curator's signed, revisioned editorial view
referencing existing person reports. Public proposals, decisions, responses,
and forks coordinate curation without copying report evidence. Subscriptions
and target exceptions are viewer-local; no list has network-wide authority.

**Label definition** — a signed description of an open-vocabulary label's
meaning, valid targets, evidence guidance, and recommended typed local effect.
Recommendations are data, never executable code or destructive verdicts;
viewer overrides and the existing trust tally determine the actual effect.

## Tags and subscriptions

**Tag** — a flat, global topic identifier. Tags act as topic communities but
have no owners or hierarchy. Relatedness comes from co-occurrence or accepted
alias declarations.

**Alias declaration** — an author's signed statement that two tag spellings
name the same community.

**Accepted alias group** — a reader-local, reversible grouping formed from
accepted alias declarations. It does not rewrite signed events or create a
global canonical spelling.

**Subscription** — a standing interest in content such as a tag or thread,
distinct from following a person. Subscriptions affect retention, relay
wants, notification scopes, and backfill.

**Family sync** — best-effort replication of protected account state between
interactive devices holding the same social key. Self-addressed NIP-59
envelopes carry kind-21012 revisions; canonical plaintext stays in the local
DocumentStore. Drafts, outbox events, subscriptions, settings, and local
contact groups use deterministic revisions, tombstones, and visible conflicts.

**Local contact group** — an owner-private list used only as an author lens or
feed filter. Besides explicit members, a group may include active authors whose
viewer-relative trust in **any** selected trust tag meets its threshold. Scores
are not averaged across tags. It has no private post operation or outbound
policy; public posts and comments are the shared discussion. Group identity,
criteria, and membership never enter a public relay filter and do not imply a
shared roster or common membership feed.

**Shared circle** — a signed access list for reading and writing, with
`private` or `public` visibility and `reader`, `writer`, and `manager` roles.
Private circles encrypt posts/media; public circles let everyone read plaintext
signed content. Managers handle invitations and access roles only, never post
hiding/deletion or comment closure. Membership requires accepted invitations or
approved requests. Add/remove rotates future keys; removal notices carry no
new key and policy/role edits do not rotate. Any current member may request any
historical epoch key from another member, so current membership grants the
whole circle history. Already downloaded plaintext and keys are not revocable.

**Proximity alert** — an owner-local geohash/radius rule for upcoming calendar
events. First-ingest matching events raise a local `calendar.proximity`
notification once per event coordinate. The rule and its history are not
published and do not provide remote push while the engine is offline.

**Family mailbox** — the independently keyed availability node's retained raw
NIP-59 envelopes addressed to the family. It supports later retrieval without
giving the node social-authorship or decryption capability.

## Network and storage

**Engine** — the Go composition root and module runtime linked into the
Flutter process through native FFI or compiled to WASM. There is no HTTP
server between the UI and engine.

**Module** — a registered unit of engine capability. Modules may expose
operations, declare subscriptions, run supervised workers, validate config,
and receive narrow host interfaces.

**Operation** — one typed `(module, operation, payload)` request/response
pair. The generated `frontend/BACKEND_API.md` is the canonical list.

**Relay convergence** — ongoing relay selection as the client learns about
followed people and topic activity. It is not a one-time static relay-list
choice.

**Pinned relay** — a manually retained relay that automatic convergence must
keep in its target set.

**Backfill** — retrieval of events missing from the local store. The current
protocol discovers held event IDs and fetches originals through relays;
direct WebRTC event transfer is retired.

**SeenOn** — relay provenance observed by the responder itself. It is the
relay-mode delivery anchor for want/fetch responses, not a requester-supplied
destination.

**Media blob** — content-addressed bytes referenced by an event. Blob bytes
do not travel inside Nostr events. Retrieval is local, then relay-signaled
WebRTC, then HTTP/Blossom; signaling and metadata still use relays.

**Content-addressed chunk store** — the local UnixFS/CID-compatible chunk
representation used by media. Some schema and code identifiers retain the
prefix `p2p_`; this does not mean the retired native libp2p transport still
runs.

**Refetchable cache** — foreign content and rebuildable artifacts that may
be discarded locally and requested again later. Rediscovery is not guaranteed.

**Protected local state** — identity/device state, authored history, curated
choices, read/navigation state, and explicitly retained media that generic
cache purges must preserve.

**Retention scope** — a global or person/tag/group-specific policy governing
refetchable cache. Multiple admitting scopes preserve an object; physical
disk usage need not fall immediately after a logical purge.

**Sharing rule** — an ordered, first-match, device-local decision joining a
held resource, a requester audience, discovery/byte service, and a rolling
allowance. Sharing rules do not acquire, pin, or change the public visibility
of content.

**Seeding** — a derived state: verified local bytes are retained, at least one
audience may receive them, and the relevant event or media transport is
active. A cache row, pin, mirror upload, or active transfer alone is not
seeding.

**Availability snapshot** — the engine-owned operator view of serving planes,
coverage, policy posture, mirrors, devices, and local transfer observations.
Daemon and Flutter surfaces read this same state rather than deriving separate
status badges.

**Archive checkpoint** — a social-key-signed, paginated statement of the
author's event IDs and referenced media hashes at a point in time. It is the
only completeness denominator stronger than the locally discovered archive.

## Retired or deferred vocabulary

- **Wiki, Fact check, Escalation, Refinement** — retired product surfaces and
  their associated escalation model. Historical documents preserve them;
  current feed and comment behavior does not include them.
- **Friend / Friendship** — retired symmetric relationship protocol. Use
  Follow, Trust share, or the legacy field name only when reading old APIs.
- **FriendBridge, PersonalLens, Space, DeviceLink** — deferred or unbuilt
  concepts, not current features.
- **Yggdrasil identity, native Swarm, Bitswap exchange** — retired native
  transport and identity plane. Local content addressing remains.
- **RemoteSigner (NIP-46)** — not used for multidevice authoring; interactive
  devices restore the same social key instead. The working browser NIP-07
  extension signer is a separate capability.

## Deeper sources

- [docs/architecture.md](docs/architecture.md) — effective system boundaries.
- [docs/adr/README.md](docs/adr/README.md) — decisions and their history.
- [docs/agents/domain.md](docs/agents/domain.md) — documentation conventions.
- [docs/agents/go-tooling.md](docs/agents/go-tooling.md) — optional gopls
  automation guidance; not domain vocabulary.
- `.scratch/<feature-slug>/` — working feature records, subordinate to current
  source and guides.
