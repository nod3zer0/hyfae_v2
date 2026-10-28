# Rotation uses the NIP-06 account index; what carries over is the hard part

Date: 2026-10-28
Status: accepted (deferral with a named trigger)
Related: ADR 0021 (dual-key identity), ADR 0041 (compromise attestation),
`.scratch/next-horizon/issues/07` Q2 (NIP-46, parked)

## Context

The thing users actually do when an account is burned is make a new one and say
"that was me, sorry". This ADR names that as a mechanism instead of treating it
as a failure, and records precisely how far it gets.

Verified against NIP-06 on 2026-10-28: the derivation path is
`m/44'/1237'/<account>'/0/0` and the spec says a user may increase `account`.
**hyfae already implements this path** — `coinTypeNostr = 1237` at
`backend/pkg/v3/identity/identity.go:14`, the path at `:96-101`, and
`deriveSecp256k1(seed, account)` already takes the index as a parameter, with
`RestoreMnemonic` passing `0` at `:55`. So "derive a next identity from the same
backup" is not a design problem; it is one integer plumbed through create and
restore.

It reframes what the backup is for. Today the mnemonic guards one identity, so
losing the key is death. As a *seed* it guards a lineage, and "key burned, move
to account 1" is a recovery path that exists today with no protocol invention.

What it does not get is the graph: inbound follows and ratings are addressed to
the old pubkey and nothing migrates them. That is the whole difficulty, and
Nostr does not solve it — the NIPs index carries no rotation or migration entry
at all (checked 2026-10-28).

## Decision

**Rotation is the NIP-06 account index, and it is scheduled behind ADR 0041, not
ahead of it.** Rotating is easy and worthless on its own — a fresh key with no
history is a new user. The value is entirely in whatever makes the new key
believable, which is the attestation work, so the order is fixed: attestation
first, rotation second, and rotation's UI copy says plainly that it moves the
account and not the reputation.

**No pre-generated recovery artifact of any kind.** GPG's offline revocation
certificate was considered and rejected on behaviour, not cryptography: an
artifact that only helps in the scenario where the user has already lost the
key, that nobody can remember existed under panic, and that a thief who finds it
can use to permanently lock out its owner. The alarm in ADR 0041 is signed by
the key already loaded in the running engine, from a control on the account
screen — nothing to remember, nothing to have saved.

**Bunker custody (NIP-46) is the tier above, and its trigger is now the
high-security user, not multi-device.** ADR 0004 and `next-horizon` ticket 07 Q2
both deferred `RemoteSigner` on multi-device grounds. The independent reason to
want it is recorded here: with the key held by a signer app, losing the phone
loses nothing, and NIP-46's `logout` — the signer "SHOULD remove the session
associated with the requesting `client-pubkey` and reject any further requests"
— is the only revocation that works in this protocol today, because it revokes
the thing that was actually stolen (access) rather than the thing that cannot be
un-issued (a key). Still deferred, but the deferral is now honest about what it
costs, and ADR 0040's vault is explicitly *not* the answer for this tier.

**Nothing here promises un-doing.** A rotated key inherits no rating, no follow,
no post. ADR 0041's attestations are what make a rotated key believable to the
people who knew the old one, and to nobody else.

## Consequences

- The 24-word mnemonic in this design is a seed, not "the account", and the UI
  has to start saying so — a burned key is now survivable in a way the current
  copy explicitly denies (`recoveryBody`: "if you lose them nobody can send them
  back" is still true of the *seed*, and the sentence must not be softened into
  covering keys).
- `RestoreKey` (`backend/pkg/v3/identity/identity.go:68-86`) already accepts a
  raw nsec with no mnemonic, which is why the NIP-49 import path needs no new
  identity code — decrypt, hand it over.
- Increasing the account index on the *same* seed produces a key whose
  relationship to the old one is derivable by anyone holding the seed — which is
  nobody but the user, but note the seed is now a lineage-compromising artifact:
  one leak burns every sibling at once. That is the price of the seed framing and
  it belongs in the ticket, not in a footnote.
- WoT-attested migration (prior raters or ADR 0041's labelers vouching
  old→new, which is the closest thing here to GPG's key-signing trust) is the
  research track this leaves open, and is also the answer to
  `.scratch/next-horizon/issues/07`'s still-open question about whether WoT
  continuity needs anything beyond the nsec. Not scheduled; the shape is named so
  the next person starts from ADR 0041's attestation surface rather than a blank
  page.
