# Family devices have independent keys and master-signed rosters

Date: 2026-12-19
Status: accepted

## Context

A personal availability node must serve events and media without copying the
social Nostr private key onto another machine. Cooperative infrastructure needs
per-device audit and revocation, with service attributable to one family rather
than to unrelated device identities. NIP-46 social-authorship delegation remains
deferred (ADR 0004), so an availability node must not become a social author.

## Decision

The social Nostr pubkey is the family identifier and roster signing key. Each
device generates and retains an independent Nostr keypair.

- **Kind 21011, device proof:** the device signs `{v, family, device, deviceId,
  version}`. The proof binds its key to one family and one enrollment version.
  Creating it requires only the device private key and the public family ID.
- **Kind 11007, device list:** the social key signs the full current roster,
  including device proofs, device IDs, and revocation flags. `family` and
  `family-version` tags duplicate the signed content's bindings. A proof's
  version is its enrollment version; later rosters may carry it unchanged.
- A verifier accepts a roster only after checking the master signature and every
  embedded proof. It applies only strictly higher versions, and a device may be
  active in at most one family at the newest known roster time.
- Revocation marks the entry revoked instead of erasing it. It blocks future
  family-priority service but does not falsify service already delivered.
- Resource events carry `family` and `family-version` tags and the device
  signature. Tags alone prove nothing: the verifier must have a current roster
  and the device must be active in it. Only an explicit set of relay, backfill,
  reconciliation, presence, and media kinds is eligible. Social posts, comments,
  profiles, ratings, and DMs cannot receive family service proof.

No key material crosses enrollment files. The device proof and master-signed
roster may travel by file, QR, or relays independently.

## Consequences

An availability node can boot with only its device signer and a verified roster.
It must disable or refuse social-authoring operations. Retention uses the family
ID for authored-content scope, not the device pubkey.

Additional devices do not create additional welcome allowances, trust weight, or
credit. Reciprocity and remote roster-fetch/cache policy are separate work; an
unavailable roster confers no family priority. Unknown trust remains distinct
from negative trust.

This does not restore the retired Yggdrasil device identity, native swarm, or
direct event transport. Relays still carry events and WebRTC carries media bytes
(ADR 0051). Kinds 11003 and 21007 are not reused.
