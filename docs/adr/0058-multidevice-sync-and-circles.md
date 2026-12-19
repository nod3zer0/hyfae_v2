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

Local groups are owner-private recipient lists and author lenses. Their
membership never appears in a public tag filter. In addition to explicit
people, a synced group may carry `trustTag` and `minimumTrust`: effective
membership then unions explicit people with active tag authors whose
viewer-relative `rating.trust` meets that threshold. The resolved author set
may scope a tag feed or private delivery, but group identity and criteria stay
local. Local publication seals a separate payload to each recipient and carries no full recipient list. There is
no shared local-group roster or common membership feed.

### Shared circles

Shared circles begin with founder/admin governance and a signed membership
history. Membership and key epochs advance on every add/remove. New members get
only the current epoch key (join-forward); removed members receive no future
key, and downloaded plaintext remains unrevocable.

Roster/key rumors use kind 21013, encrypted signed posts kind 21014, member
delivery rumors kind 21015, and self-epoch reconciliation kind 21016. Roster and
post delivery always include self so another device with the same social key
can bootstrap. `publicMailbox=false` never publishes kind 21014 to an ordinary
public relay; member delivery remains sealed. `publicMailbox=true` publishes
ciphertext only.

Posts and media are encrypted under the current epoch key. Language,
translations, mentions, geohash/event references, comment parent IDs, and
quote/repost targets use the same encrypted payload. Plain boosts carry
`repostOf`; commentary boosts carry `quoteId`. Circle ratings are also sealed
updates keyed by post and rater, with only aggregate counts/means returned on
decrypted feed rows. No rich metadata or rating becomes a public cleartext
event. Local-post media
uses per-media keys carried inside the private payload. CIDs and Blossom URLs
address ciphertext only; decryption requires current membership. Every derived
want, referral, cache, preview, notification, and media path inherits the same
audience restriction. A hash alone grants no plaintext access.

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
