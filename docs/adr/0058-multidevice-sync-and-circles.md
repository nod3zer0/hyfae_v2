# Multidevice sync and encrypted circles

Date: 2026-12-19
Status: accepted

## Context

The owner requires opening the same account on several devices and posting from
any of them without an online master signer. NIP-46 delegation is therefore
rejected. A keyset would preserve per-device authorship only inside Hyfae and
would break ordinary Nostr replaceable coordinates, so interactive devices
deliberately share one social key. Independently keyed ADR 0057 devices remain
the resource-plane boundary for `hyfaed`.

## Decision

### Social identity and resource devices

Interactive devices hold the same social Nostr keypair, sealed separately in
each platform vault. Provisioning uses recovery-phrase or encrypted-backup
transfer; the key never travels through sync. A device QR contains only the
NIP-49 `ncryptsec` ciphertext under a newly chosen backup password, and the
other device scans it into the ordinary encrypted-backup import form. Neither
the plaintext social key nor the backup password rides the QR. Every device can sign and publish
offline, and replaceable events keep their ordinary `(kind, pubkey, d)`
coordinates. One compromised interactive device is a social-account compromise
and requires rotation; there is no per-device social-signature audit.

`hyfaed` still has only its independent device key and master-signed roster. It
can serve public signed events, media, and family-addressed ciphertext but
cannot author social content or decrypt protected synchronization.

### Family synchronization

Kind 21012 records travel inside self-addressed NIP-59 gift wraps. A stable
random installation ID and monotonically increasing revision order updates;
revision ties break lexicographically by device ID. Records carry a stream,
record ID, deletion tombstone, JSON payload, optional signed raw outbox event,
and an optional sibling-operation apply descriptor. The source device skips its
own apply descriptor; each other device applies an accepted revision once.
Conflicting revisions remain visible instead of silently discarding text.

Private canonical state lives in the optional DocumentStore, never in public
notes. Outbox forwarding verifies and republishes the exact signed raw event,
so relays deduplicate by event ID. Drafts, subscriptions, settings, and local
contact groups use this path. Ordinary public events still synchronize through
relays. Merge behavior is best-effort and deterministic, not transactional.

### Local contact groups

Local groups are owner-private recipient-free author lenses. Their membership
never appears in a public tag filter. In addition to explicit people, a synced
group may carry `trustTags` and `minimumTrust`: effective membership then unions
explicit people with active tag authors whose viewer-relative `rating.trust`
meets that threshold in **any** selected tag. Scores are never averaged. The
resolved author set may scope a tag feed, but group identity and criteria stay
local. Local groups have no private post operation or outbound-sharing policy;
public posts and their ordinary public comments remain the shared discussion.

### Shared circles

Shared circles are access lists for reading and writing, not content-moderation
systems. A signed roster has `private` or `public` visibility and `reader`,
`writer`, and `manager` roles. Private circles restrict reads to members;
public circles let everyone read plaintext signed posts and media. In both
modes only writers and managers may post, comment, rate, or upload media.
Managers manage invitations and access roles only: they cannot hide, delete,
or close comments on members' posts.

Creation starts with the founder as manager. Initial contacts accept or decline
signed invitations before any roster/key delivery. Nonmembers may request
membership, which managers approve or decline. There is no direct add-member
operation. Kind 21017 carries invitations and responses; kind 21018 carries
membership requests and reviews.

Membership add/remove advances membership and key epochs and rotates keys.
Role and policy changes do not rotate keys. Removed members receive a keyless
removal notice and cannot request more keys; downloaded plaintext and keys
already held remain unrevocable.

Roster/key rumors use kind 21013, signed posts kind 21014, member delivery
rumors kind 21015, and self-epoch reconciliation kind 21016. Roster and private
post delivery include self so another device with the same social key can
bootstrap. Private `publicMailbox=false` never publishes kind 21014 to an
ordinary public relay; `publicMailbox=true` publishes ciphertext only. Public
circles publish their roster and plaintext posts/media openly, never epoch keys.

Current membership grants the whole circle history. Any current member may
request any epoch key from any member holding it. Kind 21019 carries key
requests; kind 21020 returns the key, latest roster, and exact signed events
for that epoch. Exact signed events are retained locally, and pending
ciphertext is retried after roster/key catch-up. New members therefore recover
history without an online manager or a join-forward restriction.

Private posts and media use the current epoch key. Language, translations,
mentions, geohash/event references, comment parent IDs, and quote/repost targets
use the same encrypted payload. Plain boosts carry `repostOf`; commentary boosts
carry `quoteId`. Circle ratings are also sealed updates keyed by post and rater,
with only aggregate counts/means returned on decrypted feed rows. No private
rich metadata or rating becomes a public cleartext event. `publicMailbox`
defaults to true for private circles and can be explicitly disabled. CIDs and
Blossom URLs address ciphertext only for private circles; public circles use
ordinary plaintext media. Every private derived want, referral, cache, preview,
notification, and media path inherits the same audience restriction. A hash
alone grants no plaintext access.

### Recovery and revocation

Revoking a resource-only device does not require social rotation. Revoking an
interactive device rotates future family-sync access, but cannot remove the
copied social key or invalidate its past signatures. If that key may be
compromised, rotate the social account, rotate future circle epochs, reissue
replaceable state, and use attestation for graph continuity. Never claim that
revocation erases downloaded plaintext.

## Consequences

- Offline authoring works on every interactive device with one npub and no
  signing coordinator.
- A low-privilege availability node can persist family ciphertext without
  acquiring social authority.
- Best-effort sync does not promise immediate consistency, online revocation,
  conflict-free simultaneous edits, or recovery of plaintext already obtained.
- Resource contribution remains distinct from content trust and never
  multiplies with device count.
