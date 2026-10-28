# Compromise is attested, not adjudicated, and quarantine is viewer-local

Date: 2026-10-28
Status: accepted
Related: ADR 0034 (trust-weighted labelers), ADR 0021 (dual-key identity),
ADR 0042 (rotation via the NIP-06 account index)

## Context

A stolen account key in a trust-ranked network does more damage than posting
as someone. `rank(pubkey, topic)` is trust-weighted, so a compromised key with
good history is a **reputation laundering machine**: the attacker's cheapest
move is not spam, it is spending the victim's vouching power — follows,
ratings, endorsements — to make a fresh key of his own look legitimate. The
defence has to cut off *vouching*, not only posting.

Nostr has no answer to copy. Checked against the NIPs index on 2026-10-28: the
only entry in the whole space is NIP-26 delegated signing, marked
`unrecommended` ("adds unnecessary burden for little gain"). There is no
revocation NIP, no rotation NIP, no migration NIP. NIP-09 deletion requests are
signed by the key that was stolen, and relays treat them as discretionary.
NIP-46's `logout` is the one working revocation in the protocol and it revokes
a *session*, not an identity. So this is a `reuse-a-NIP-by-default` exception by
absence of anything to reuse (ADR 0011), and the new surface has to be small.

The owner's scenario, twice corrected during this discussion and both corrections
load-bearing:

1. **The attacker copied the key and the victim still has it** — malware, a
   leaked backup, a phished nsec. The victim can therefore sign their own alarm,
   which rules out the argument that a compromised key cannot raise the alarm
   because the attacker controls it. What the attacker *can* do is sign the
   opposite, so the constraint is not reachability, it is retractability.
2. **Attacks on ordinary users here are low-effort.** Sybil-resistant quorums,
   guardian sets, cool-down state machines and out-of-band challenge ladders were
   considered and dropped as sized for an adversary this deployment does not
   have. What follows is the minimum that is not a lie to the reader.

## Decision

**A compromise alarm is a self-signed event, and the key that raised it cannot
lower it.** Retractability is the whole design constraint: if a signature from
the same key can clear the flag, the thief's first act with a stolen key is to
clear it, and the mechanism is a no-op in exactly the scenario it exists for.
Recovery comes from what the attacker does not hold — other people's
attestations — or from a long freeze, not from the compromised key.

**Quarantine is a per-viewer rendering decision, derived from the signatures
this viewer holds.** There is no global bit to flip and none should be invented.
If a single self-signature could hide an account network-wide, then silencing a
victim becomes a one-signature attack, after which the attacker turns up as the
victim's "new account" with forged support. Viewer-local derivation degrades one
audience's trust at a time and gives nobody a kill switch.

**Flag, do not unfollow and do not delete.** Auto-unfollowing a hacked account
destroys the reputation the feature exists to protect, and the honest victim
returns to a cold start — the attack succeeds at its worst version under the
victim's own signature. Flagged means: out of feeds and recommendation, trust
weight frozen so it cannot vouch, profile and DMs still reachable. Reachable
matters concretely: if quarantine suppresses the account entirely, the
"prove who you are" conversation that would clear it cannot be delivered.

**A claim of a new identity is an ordinary event anyone can publish, including
the attacker.** The victim's recovery and the attacker's move are the same
message; only the weight differs, and weight is what this design protects.
Three rules keep the weight honest, and they are correctness rather than
hardening:

- **The tally is computed from signatures the viewer received, never from a
  number the claim carried.** Rendering a self-reported "500 attest" is the same
  amount of work as rendering a true one and makes the feature decorative.
- **A quarantined key's attestation of its own successor counts as zero.**
  Otherwise the stolen key supplies the loudest endorsement in the room, which
  is the laundering attack in its cheapest form. Freeze the weight *as a vouching
  source*, not only as a posting source.
- **The denominator is displayed with the numerator.** "20 attested" is noise;
  "20 of the 24 people you trust most on this topic" is a decision the reader can
  make. ADR 0034 already weights labelers rather than counting them; that
  machinery is the carrier.

**Attestations are shareable and therefore public and permanent.** Each is a
signature from a real pubkey, which is what lets every viewer recompute the
tally against their own trust instead of trusting a computed figure someone else
supplied. The consequence is recorded rather than discovered later: an
attestation linking an old pubkey to a new one is a universal, permanent
linkability statement — anyone who ever sees it learns those identities were one
person — and ADR 0006's carry-don't-transcode means it propagates unchanged.

**A key may deny claims made about itself; it may never authorise them.** Denial
from a key the victim still holds is strong evidence of an ongoing hijack and
should be surfaced. Affirmation from a quarantined key proves nothing, and a UI
element that renders attacker-controlled data as reassurance is itself the
vulnerability, no protocol bug required. Not scheduled this round — recorded so
nobody builds "the old account also confirmed" as a trust signal.

## Consequences

- Cross-client this is invisible. Nothing standard honours it, so within hyfae
  the alarm works because the project owns the client, and outside it the victim
  is unprotected either way. The alarm is worth having for exactly that audience
  size, and the doc must not imply it protects users of other clients.
- Nothing already delivered is retracted. Relays and readers keep what they
  fetched; this limits damage forward and freezes weight, and no event kind
  changes that.
- An alarm is deniable-proof but not free: a holder of a key can also burn its
  reputation out of spite, which is why the transition is a freeze rather than a
  destruction, and why clearing it is possible at all.
- The carrier was left open pending a check, and the check answered it: **no kind
  is minted.** NIP-32 lets a label event target a pubkey (`p` tag) and says an
  `l` tag's value "can be any string", and this repo already runs that path
  end-to-end (`labels.BuildForProfile` → `moderation.flagPerson` →
  `person_labels` → the trust-weighted `personFlags` split). So the alarm, the
  claim and the attestation are three `annotation`-namespace label values on kind
  1985. One consequence of the carrier, found by reading `labels.Parse`: a label
  carries exactly **one** pubkey, so a two-pubkey statement has to put one of them
  in the value — hence `migration-from:<old-hex>`. The wire contract is
  `docs/nips/compromise-and-migration.md`.
- Recovery restores a network, not an audience. A restored or migrated identity
  is believable to people who share history with the user and has no stranger-
  facing credibility at all. True of every scheme in this space; the copy should
  not imply otherwise.
