# Using Hyfae

Hyfae is an experimental decentralized social-network prototype on Nostr.
Tags act as topic communities, while a per-tag Web of Trust shapes feed
composition and moderation on each device. Terms in **bold** are defined in
[../CONTEXT.md](../CONTEXT.md).

For a guided thesis walkthrough use [reviewer-guide.md](reviewer-guide.md).
For protocol, privacy, and correctness boundaries see
[limitations.md](limitations.md).

## Starting out

### Try the demo

Select **Try the demo** at the account gate. Hyfae creates a separate
scripted local account with seeded posts, tags, ratings, moderation, media,
conversations, and notifications. Bootstrap relays are disabled, so this is a
deterministic way to inspect local behavior without supplying your own keys or
relying on public infrastructure.

The demo does not prove live delivery between devices. Resetting or deleting
its slot does not affect another account.

### Create or restore an identity

The account gate also supports creating an identity, restoring a NIP-06
**recovery phrase**, importing a NIP-49 encrypted key backup, and—on the
browser—using a compatible NIP-07 extension.

Write the recovery phrase down and keep it private. It is the primary way to
restore the identity; an encrypted backup is another supported custody path.
Neither reconstructs every piece of local content. In particular, the current
DM design has no sender-side relay copy, so sent-message history depends on
the sender's local database.

A local **passphrase** seals the native key. The app supports multiple
**account slots** and per-slot deletion. Deletion removes that slot's sealed
key, database, cached media, and saved sign-in after confirmation; it does
not retract events already published or delete a key held by a browser
extension.

**Stay signed in** is a browser-only arrangement that wraps the passphrase
under a non-exportable browser key. It trades repeated entry for more
convenient access within that browser profile.

The engine initializes before the main UI. A boot failure is shown rather
than silently replacing the real engine with demo data.

## Feeds and tags

The main surface contains Home, Friends, Discover, and Subscription feeds.
Default ordering uses **traction**, trust-aware composition, and local
read/impression state; read posts may resurface.

- **Tags are communities.** Every post needs at least one tag. Tags are flat
  and global, not owned subreddits or a hierarchy.
- **Browse and subscribe:** the Tags surfaces show subscribed and trending
  tags. A Subscription concerns content; a Follow concerns a person.
- **Compose:** write a post, choose at least one tag, and optionally attach
  media, a language, or a translation relationship. Local tag suggestions are
  available when the optional embedding-model artifact is installed.
- **Aliases:** accepted alias groups let one reader treat equivalent tag
  spellings together without rewriting signed events or creating a global
  canonical name.
- **Saved:** the Saved surface stores posts for later reading.

## Discussion and ratings

Open a post for its **comment thread**. Hyfae comments use NIP-22; replies to
posts and other comments share one thread model. Social replies ask for two
judgments:

- **Agreement:** whether you agree with the claim;
- **Quality:** whether the content is well-made, independently of agreement.

You can also rate directly through the two-axis compass and quote content
with your own commentary. Agreement remains a real stated position; the
engine does not invent a personal opinion by averaging other people's
positions.

External Nostr clients using NIP-10 kind-1 replies may not present the same
thread. This is an interoperability limitation, not a claim that every Nostr
conversation is unified.

## Trust

Trust is **per-tag and viewer-specific**: a person's cooking evidence need
not imply anything about their science evidence.

- Quality ratings become positive/negative evidence with uncertainty and
  decay. Bounded, damped propagation lets a reader weigh some evidence from
  their network.
- Trust shares are public signed evidence, not anonymous endorsements.
- **Trusted contacts** and the Web of Trust settings let you inspect and
  adjust how your own graph affects presentation.
- Trust breakdown and WoT history surfaces expose aspects of the local graph
  and its changes. They do not show a global reputation score.

Trust can rank or hide content **for you**. It does not establish objective
truth or delete content from the network.

## Moderation

There are no platform-appointed moderators. Users publish **flags** and votes;
each reader's trust walk and thresholds determine their local effect.

The post options/report surfaces distinguish:

- **Block / delete:** the heavy local verdict, which can refuse future ingest
  and purge matching held records;
- **Mute / hide:** the lighter verdict, which excludes content from local
  reads without the same purge semantics.

Flags can target a post, author, media, or another supported object and may
carry content warnings or open-vocabulary labels. The Hidden content log and
flagger roster make local effects and their sources inspectable. A hidden or
blocked item is not deleted for everybody else. Personal blocks and mutes are
not published as blocklists.

Another account's **Network context** separates trusted follows, moderation
vouches, real-person attestations, direct reports and disagreements, and
curated-list endorsements. Each count opens named evidence. First observed is
this device's first local observation, not an account creation date; missing
connections are reported as unknown rather than as distrust.

**Curated moderation lists** add accountable curation over those same reports.
Anyone can propose an existing report, a curator accepts or rejects it, and
signed revisions, removal proposals, responses, diffs, and forks stay
inspectable. A rejected proposal never deletes the report. Each subscriber
chooses evidence-only, annotation, collapse, or hide locally; personal verdicts
and per-account exceptions override list effects.

Custom **label definitions** describe valid targets, evidence guidance, and a
recommended response such as badge, blur, collapse, hide, tag-scoped author
hiding, or tag detachment. **Moderation → Custom label responses** applies or
overrides those recommendations. Unknown or conflicting recommendations remain
badge-only. Label and list effects are reversible read-time presentation, never
block/delete verdicts and never a network-wide takedown.

## People and search

- **Follow** people through public kind-3 graph edges.
- Profiles show posts, boosts, expertise claims, person-level actions, and
  trust or moderation information where available. The **Activity** tab lists
  following, followers, mutual connections, and recent replies; every person
  and reply opens its detail. Counts describe only this device's stored
  public relationship lists and activity (up to 50 recent posts and replies),
  not a network-wide census.
- The **Network map** supports pan/zoom, person-to-profile and relay-to-detail
  navigation, name/public-key search, and trust, agreement, tag, relationship,
  and relay-kind filters. The expertise view summarizes topic-scoped evidence.
- **Search** queries locally cached posts, people, and tags through SQLite
  FTS5. It is not a complete search of every Nostr event.

## Chat

The Chat surface lists per-contact direct-message conversations. Messages use
NIP-44/59 gift-wrap encryption, so relays are not meant to read message
bodies; relays and recipients can still observe routing and timing metadata.

The current implementation is Hyfae-specific rather than full NIP-17. It has
known duplicate-ID and delivery-state limitations, no sender-side relay copy,
and plaintext message bodies in the local SQLite cache. Read the DM sections
of [limitations.md](limitations.md) before treating chat as a finished,
recoverable, or interoperable private messenger.

## Media

Attachments are referenced by events; the blob bytes themselves use:

1. local verified content-addressed storage;
2. relay-signaled **WebRTC** peers;
3. **HTTP/Blossom** fallback.

The mirror can also receive uploads. Settings → Media exposes cached media,
storage, upload outbox, and transport controls. A default public Blossom
mirror and public TURN configuration are provided; these are third-party
services. Setting the mirror to `off` disables mirror upload/fallback but does
not remove the other network metadata inherent in relays or WebRTC.

Incoming attachments may be prefetched. Hash verification checks content
integrity, not privacy or aggregate bandwidth.

## Relays and network diagnostics

Relays carry events and provide discovery/coordination.

- **Relays & peers** shows the relay list, connection state, and
  participation evidence.
- **Relay map**, **network diagnostics**, and **node status** expose current
  engine/network state.
- **Backfill** requests missing history. **Standing requests** shows active
  and completed request evidence; an open request is not proof that content
  will be found.
- Manually **pinned relays** remain in the automatic convergence set.

## Resource management

Settings → **Resource management** brings Data & battery, Storage, and Network
sharing into one destination. Data & battery shows today's usage and a
trailing-24-hour hourly chart for received and successfully published signed
events; media bytes and relay protocol overhead are not included. A daily cap
pauses background fetching after that meter reaches the configured limit.

**Concurrent relay connections** can use the platform default or a fixed limit
between 4 and 64 admitted relay leases. The screen also reports active leases
and the current dynamic limit. A lower limit can reduce discovery coverage;
it does not change sharing rules or the number of stored events.

The Storage tab retains the physical-inventory, retention, and cache actions.
Network sharing contains the serving bandwidth policy. Their existing detailed
screens remain available for focused workflows.

## Storage, keys, and diagnostics

Settings surfaces cover physical storage, retention scope, cache purge,
media budgets, identity keys, and diagnostics. Logical deletion does not
necessarily shrink SQLite files immediately; compaction and reusable pages
are separate from object counts.

The recovery phrase and encrypted backup can be protected by the passphrase,
but the content database is not application-layer encrypted. Use device-disk
protection for cached private history.

Telemetry sends nothing unless an endpoint was compiled into the build. If
one is configured, field-study telemetry starts on and can be disabled in
Diagnostics; turning it off drops pending events. Enabled graph snapshots
also share pseudonymous follow structure, relay hosts, trust tags/scores, and
local activity counts. The named first-cohort view additionally shares your
public display name, pubkey, follows, post/comment text and IDs, tags, and
relay provenance. Searches, DM text, private keys, and the alias salt are
excluded. It is not accurate to assume that every diagnostic string is free
of identifiers or user-influenced text.

## What is not here

- Wiki/fact-check escalation, Reddit, market/bazaar, stories, private circles,
  and the Friendship protocol are retired or out of scope.
- Native Yggdrasil/libp2p/Bitswap transport is retired; local content
  addressing is not a native swarm.
- Full NIP-10/NIP-17 interoperability, cross-device content sync, NIP-46
  delegation, anonymous routing, and production-hardened remote retrieval are
  not current features.
- No payments, zaps, or marketplace are used to solve resource allocation.

## Which build is this?

Settings → About shows the **build stamp** below the version. Include it and
the platform tier in bug reports. `dev` means an unstamped development build.
