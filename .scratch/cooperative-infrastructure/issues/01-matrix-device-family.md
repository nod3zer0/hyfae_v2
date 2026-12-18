# 01: Matrix-style device family without shared private keys

Type: research
Status: open

## Context

See `../spec.md`. The owner explicitly rejected restoring the same Nostr
private key onto every device. The desired model is Matrix's: one account with
multiple independently keyed devices, linked by verifiable cross-signing.
Resource contribution should aggregate to the family while preserving
per-device audit and revocation.

The current identity model supports multiple local account slots and restoring
one Nostr identity, but cross-device content sync and NIP-46 delegation are not
implemented. The retired Yggdrasil device-key transport is not a reason to
avoid device identity; equally, its old wire formats are not automatically the
right new design.

## Questions to resolve

1. **Key hierarchy and family identifier.** Define the long-term family master
   key, the Matrix-style device-list/self-signing key and per-device keys.
   Specify which key signs each document and which public key is the stable
   family ID. Prefer reusing Nostr-compatible signatures for resource-plane
   events rather than adding a second cryptographic stack without a reason.
2. **Enrollment.** A device generates and retains its own private key, signs
   proof of possession, and receives a family certificate binding
   `(family ID, device pubkey, device ID, creation/version)`. Define the user
   verification flow and how an existing trusted device authorizes a new one.
3. **Device list and revocation.** Define signed list versions, rollback and
   replay handling, cache freshness, replacement after loss, and revocation.
   Revocation removes future family privileges; useful service already
   delivered while authorized remains historical family evidence.
4. **Membership cardinality.** One device key belongs to at most one family at
   a time for resource accounting. Decide how a device moves families without
   duplicating credit or presenting conflicting memberships.
5. **Social authorship versus resource service.** Device keys sign relay,
   indexing, cache, backfill and media-service messages with family proof.
   Public social posts must not accidentally become posts by unrelated device
   pubkeys. Evaluate NIP-46's separate client, remote-signer and user keys for
   preserving one social npub without copying its private key.
6. **Request binding.** Define how a serving peer discovers and verifies the
   requester's current device-to-family mapping without trusting an arbitrary
   family field in the request. Specify cache behavior when the device list is
   unavailable, stale or revoked.
7. **Recovery and compromise.** Cover a lost device, compromised device,
   compromised device-list signer, master-key recovery, and a malicious device
   attempting to enroll additional keys or claim another family.

## Scope

Produce an ADR/protocol design for family identity, device certification and
social/resource signing boundaries. Identify the exact existing signer,
capability, want-list, relay-auth and storage seams that would consume it.
Implementation follows only after the design is reviewed.

## Acceptance evidence

- No private key is shared between devices.
- A remote peer can verify a device-to-family mapping from signed evidence,
  not from a self-asserted family string alone.
- A revoked device cannot obtain new family-priority service, while past valid
  service remains attributable.
- Replayed old device lists cannot restore revoked membership.
- Adding or replacing a device does not reset or multiply family credit.
- One social Nostr author identity remains interoperable, or any changed
  authorship model is explicitly rejected rather than silently breaking other
  clients.
- Threat cases cover device theft, certificate replay, list rollback, stale
  caches, signer compromise and one device attempting multiple memberships.

## Prior art

- Matrix devices and per-device keys:
  https://matrix.org/docs/matrix-concepts/end-to-end-encryption/#devices
- Matrix cross-signing overview:
  https://matrix.org/docs/older/e2ee-cross-signing/
- NIP-46 remote signing:
  https://github.com/nostr-protocol/nips/blob/master/46.md
- Current signing deferral: `docs/adr/0004-signing-layer-scope.md`.

## Comments

Filed from the owner's multi-device discussion: use the Matrix approach; do
not use the same Nostr private key on several devices.
