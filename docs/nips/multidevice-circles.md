# Multidevice synchronization and encrypted circles

Status: current (ADR 0058)

This document specifies Hyfae's replicated-social-key multidevice sync,
owner-private local author lenses, founder/manager shared circles, and encrypted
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
{"name": "Close friends", "members": ["<pubkey>", "..."], "trustTags": ["gardening", "bees"], "minimumTrust": 0.6}
```

They are private author lenses only. Membership is never placed in an ordinary
public relay filter. `trustTags` and `minimumTrust` are optional: effective
membership is the union of explicit people and active tag authors whose
viewer-relative trust meets the threshold in **any** selected tag. Scores are
never averaged across tags. Local groups have no private post, local-feed, or
outbound-sharing policy; ordinary public posts and comments are the shared
discussion.

## Shared-circle roster and keys (kind 21013)

A roster rumor is sealed separately to every current member and includes:

- random `circleId`, display name, `visibility`, founder, and `publicMailbox`
  policy;
- current derived members and their `reader`, `writer`, or `manager` roles;
- signed full membership history with actor, sequence, action, target, epoch,
  timestamp, and signature;
- current membership and key epochs;
- current epoch key material only for an authorized recipient.

`private` circles restrict reading to members. `public` circles allow everyone
to read and publish their roster without key material. In both modes, only
`writer` and `manager` roles may post, comment, rate, or upload media. Managers
manage invitations and access roles only; they have no post hiding, deletion,
comment-closing, or other content-moderation authority. Owner-created documents
without visibility migrate to `private`, and legacy `admin`/`member` roles
migrate to `manager`/`writer`, after their original signatures verify.

Every add/remove advances membership and key epochs and creates a new key.
Role and policy changes do not rotate keys. Removed members receive a roster
update with **no new key**. Same-sequence/different-state authority conflicts
are rejected. A recipient whose social identity is absent from the adopted
roster loses its cached current key.

## Invitations and membership requests (kinds 21017 and 21018)

Creation starts with only the founder as manager. Initial contacts receive
signed invitations; nobody is added silently. An invitation names the circle,
inviter, invitee, and proposed role but carries no roster or key. The invitee's
signed acceptance lets the inviter apply the preauthorized add; a decline never
changes the roster or sends keys. Acceptance is idempotent for loss recovery.

A nonmember may also request membership in a known public circle or a
previously known private circle. Requests are sealed to all managers. Approval
adds the requester with the requested or manager-overridden role; decline leaves
the roster unchanged. Responses and self-copies converge the requester's and
managers' devices. There is no direct member-add operation.

## Encrypted posts (kinds 21014 and 21015)

A shared-circle post is a signed kind-21014 event with:

```json
{
  "d": "<circleId>/<keyEpoch>/<random>",
  "h": "circle"
}
```

In a private circle its content is NIP-44 ciphertext of a JSON payload
containing body, tags, media descriptors, optional `lang` and `translations`,
`mentionPubkeys`, `geohash`, `eventCoordinate`, and optional `parentId`,
`quoteId`, or `repostOf`. A public circle carries the same payload as plaintext
JSON so anyone can read it; its roster is published separately as a signed
kind-21013 event without keys. Public-circle authors must have writer or
manager access at the claimed epoch. Private-circle readers may decrypt any
epoch for which they obtain a key.

`circle.comment` requires a held parent in the same circle. `circle.boost`
uses `repostOf` for an empty commentary body and `quoteId` otherwise; it never
creates a public repost. A rating uses the same signed event shape with a
`rating` object (`targetId`, `agreement`, `quality`) instead of a feed post.
Ratings are stored per `(post, rater)` and exposed only as feed aggregates.
Private posts are delivered as a kind-21015 rumor to every current member,
including self so other devices of the author converge. Roster/key self-delivery
also lets a fresh device bootstrap. Public posts are published openly and use
the same verified ingest path.

For a private circle, `publicMailbox` defaults to true and may be explicitly
set to false. When false, kind 21014 is never published to an ordinary public
relay. When true, the signed event is additionally published as ciphertext.
Public-mailbox subscriptions read that event and adapt it to the same roster,
signature, epoch, and decryption validation as sealed delivery. Public circles
always publish plaintext signed posts and media instead.

Cross-circle payloads and invalid signatures are rejected. Posts may arrive
before their roster or epoch key; verified signed ciphertext is retained
locally and retried after catch-up.

## Encrypted media

Private-circle media is encrypted before entering the ordinary
content-addressed media plane. The returned descriptor addresses ciphertext
and carries its nonce, MIME metadata, and plaintext SHA-256 for post-decryption
verification. Only current members may call the private decryption read.
Public-circle media uses the ordinary plaintext media plane and needs no circle
key.

## Historical keys and content recovery (kinds 21019 and 21020)

Current membership grants the whole circle history. Any current member may
request any epoch key from another current member. A holder answers with the
key, its latest signed roster, and exact signed events held for that epoch.
Responses are sealed to the requester's social pubkey and verified before the
key is stored. Removed members cannot request keys; they keep whatever plaintext
and historical keys they already obtained. There is no join-forward restriction
for new members.

Exact signed circle events are retained locally so any current member can serve
history. Missing-key or early-roster ciphertext is retained as pending and
decrypted automatically when the required roster/key arrives. Opening a circle
requests its missing epochs from all current members, including the reader's
own other devices.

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
- `backend/pkg/v3/modules/circle`: roster/key/post round trips, full-history
  recovery, keyless removal/rekey, consensual invitations, membership requests,
  public read/restricted write, role permissions, conflicting authority, rich
  shared interactions, multi-device bootstrap, encrypted and public media.
- `backend/pkg/v3/modules/mailbox`: family-scoped raw envelope retention and
  evidence pinning without social key custody.
- `frontend/test/circle_access_test.dart`, `circle_integration_test.dart`,
  `circles_ui_test.dart`, and `smart_group_filter_test.dart`: access creation,
  invitations, public readers, role restrictions, multi-tag trust union,
  encrypted media success/failure, and shared feed presentation.
- `frontend/test/sync_service_test.dart`: exact raw outbox JSON and draft
  restore/save.
- `frontend/test/devices_screen_test.dart`: enrollment and recovery UI.
- `frontend/integration_test/screenshot_test.dart`: real-font device and circle
  renderer captures.
