# Multidevice synchronization and encrypted circles

Status: current (ADR 0058)

This document specifies Hyfae's replicated-social-key multidevice sync,
recipient-private local groups, founder/admin shared circles, and encrypted
availability mailboxes. Interactive devices intentionally hold the same social
key; independently keyed availability devices do not receive it.

## Self-synchronized protected state (kind 21012)

A kind-21012 rumor is carried inside a NIP-59 gift wrap addressed to the
account's own social pubkey. Hubs and availability devices may retain the outer
ciphertext without reading it.

Canonical record JSON:

```json
{
  "v": 1,
  "stream": "drafts",
  "recordId": "draft-123",
  "deviceId": "random-installation-id",
  "revision": 1710000000000000000,
  "deleted": false,
  "payload": {},
  "rawEvent": "optional signed Nostr event JSON",
  "apply": {
    "module": "retention",
    "operation": "interest.set",
    "payload": {"tags": ["friends"]}
  },
  "createdAt": 1710000000
}
```

- `deviceId` is random and installation-stable; it is not a hardware ID.
- `revision` is assigned Unix nanoseconds when omitted. Larger revisions win;
  ties break lexicographically by `deviceId`.
- `deleted` is a tombstone, not physical deletion of the revision history.
- `apply` is executed only by other devices, at most once per accepted revision.
- Losing revisions are retained as visible conflicts, not silently discarded.
- `rawEvent` must have a matching event ID and valid signature. A receiving
  device stores and best-effort republishes the exact signed bytes; relays
  deduplicate by event ID.
- Records are capped at 1 MiB and identifiers at 160 bytes.

Plaintext canonical state is stored only in the account's DocumentStore, not in
public notes. Relays carry the encrypted envelope only.

## Local contact groups

Local groups use the `local-groups` sync stream with payload:

```json
{"name": "Close friends", "members": ["<pubkey>", "..."], "trustTag": "gardening", "minimumTrust": 0.6}
```

They are private recipient lists and author lenses. Membership is never placed
in an ordinary public relay filter. `trustTag` and `minimumTrust` are optional:
effective membership adds active tag authors whose viewer-relative trust meets
the threshold, while the group definition remains local. `circle.localFeed` returns only private
posts delivered to this reader. Local publication has no shared roster and no
full recipient list in any delivery.

## Shared-circle roster and keys (kind 21013)

A roster rumor is sealed separately to every current member and includes:

- random `circleId`, display name, founder, and `publicMailbox` policy;
- current derived members and roles;
- signed full membership history with actor, sequence, action, target, epoch,
  timestamp, and signature;
- current membership and key epochs;
- current epoch key material only for an authorized recipient.

Every add/remove advances both epochs and creates a new key. New members receive
only the current key (join-forward). Removed members receive the roster update
but no future key. Same-sequence/different-state authority conflicts are
rejected. A recipient whose social identity is absent from the adopted roster
loses its cached current key.

## Encrypted posts (kinds 21014 and 21015)

A shared-circle post is a signed kind-21014 event with:

```json
{
  "d": "<circleId>/<keyEpoch>/<random>",
  "h": "circle"
}
```

Its content is NIP-44 ciphertext of a JSON payload containing body, tags,
media descriptors, optional `lang` and `translations`, `mentionPubkeys`,
`geohash`, `eventCoordinate`, and optional `parentId`, `quoteId`, or `repostOf`.
`circle.comment` requires a held parent in the same circle. `circle.boost`
uses `repostOf` for an empty commentary body and `quoteId` otherwise; it never
creates a public repost. A rating uses the same signed encrypted event shape
with a `rating` object (`targetId`, `agreement`, `quality`) instead of a feed
post. Ratings are stored per `(post, rater)` and exposed only as feed
aggregates. It is delivered as a kind-21015 rumor to every current
member, including self so other devices of the author converge. Roster/key
self-delivery also lets a fresh device bootstrap.

`publicMailbox=false` never publishes kind 21014 to an ordinary public relay.
`publicMailbox=true` additionally publishes the signed event as ciphertext.
Public-mailbox subscriptions read that event and adapt it to the same roster,
signature, epoch, and decryption validation as sealed delivery.

An author must be a current member and the event's epoch must equal the current
roster epoch. Removed authors, stale epochs, cross-circle payloads, and invalid
signatures are rejected.

## Encrypted media

Shared-circle media is encrypted before entering the ordinary content-addressed
media plane. The returned descriptor addresses ciphertext and carries its
nonce, MIME metadata, and plaintext SHA-256 for post-decryption verification.
Only current members may call the decryption read.

Local-post media uses per-media keys carried inside the encrypted private
payload. A CID or HTTP URL therefore names ciphertext only; possessing it does
not authorize plaintext retrieval. Native `filePath` and browser `dataBase64`
inputs are supported. Private plaintext never uses an ordinary public media
mirror.

## Self epoch reconciliation (kind 21016)

A self-addressed circle sync rumor announces the device's membership/key epoch
view and may request a full roster refresh. A newer self view triggers a roster
re-delivery, allowing another interactive device to converge after missed
messages.

## Availability mailbox

The independently keyed availability node subscribes to NIP-59 outer wraps
addressed to the family social pubkey and stores their exact raw ciphertext.
Evidence pins protect these envelopes from ordinary cache eviction because
outer authors are ephemeral. The node has no decryption or social-write path.

## Recovery and revocation

Device enrollment may display a QR containing only a NIP-49 `ncryptsec`
backup encrypted under a newly chosen backup password. The receiving device
scans it into the encrypted-backup import form, enters that password, and
chooses its own vault passphrase. The QR never contains plaintext key material
or the backup password.

Revoking a resource-only device requires only a newer family roster. An
interactive device also holds the copied social key: sync access can be rotated,
but its social signatures cannot be revoked. If that key may be compromised,
rotate the social account and future circle epochs, reissue replaceable state,
and use attestation for graph continuity. Plaintext already downloaded remains
unrevocable.

## Implementation and verification map

- `backend/pkg/v3/modules/sync`: delayed convergence, conflicts, tombstones,
  sibling apply exactly once, exact outbox forwarding, invalid records.
- `backend/pkg/v3/modules/circle`: roster/key/post round trips, join-forward,
  removal/rekey, conflicting authority, local recipient privacy, multi-device
  bootstrap, encrypted media, public mailbox on/off and offline retrieval.
- `backend/pkg/v3/modules/mailbox`: family-scoped raw envelope retention and
  evidence pinning without social key custody.
- `frontend/test/circles_ui_test.dart`: group CRUD, shared/local feeds and
  composers, encrypted media success/failure.
- `frontend/test/sync_service_test.dart`: exact raw outbox JSON and draft
  restore/save.
- `frontend/test/devices_screen_test.dart`: enrollment and recovery UI.
- `frontend/integration_test/screenshot_test.dart`: real-font device and circle
  renderer captures.
