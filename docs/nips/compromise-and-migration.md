# Compromise Alarm and Migration Attestations

`draft` `optional`

Lets a person whose account key was **copied** say so with their own signature,
lets a replacement account **claim** to be the continuation of the old one, and
lets other people **attest** that claim — so that every reader derives their own
answer from the signatures they happen to hold and their own trust in the people
who signed.

It mints **no new event kind**: all three statements are NIP-32 profile labels
(kind `1985`, `p` target, namespace `annotation`) distinguished by their label
values. See [Why no new kind](#why-no-new-kind).

The design doctrine behind each rule is
[ADR 0041](../adr/0041-compromise-attestation-and-viewer-local-quarantine.md);
this document is the wire contract, and where the two differ this one is what a
client must implement.

## Who this is for

The scenario is narrow and it is the one that actually happens:

1. **The attacker copied the key and the victim still holds it** — malware, a
   leaked backup, a phished `nsec`. The victim can therefore sign their own
   alarm. The hard part is not *reachability*, it is **retractability**: the
   attacker holds the same key and can sign the opposite.
2. **Attacks on ordinary users are low-effort.** Sybil-resistant quorums,
   guardian sets, cool-down state machines and out-of-band challenge ladders were
   considered and dropped as sized for an adversary this deployment does not have
   (ADR 0041). What follows is the minimum that is not a lie to the reader.

What it defends is not the victim's *posting* — an attacker can post as them
whatever this document says. What it defends is the victim's **vouching power**.
In a trust-ranked network a stolen key with good history is a reputation
laundering machine, and the attacker's cheapest move is to spend the victim's
follows, ratings and endorsements making a fresh key of his own look legitimate.
A mechanism that mutes the victim's posts and leaves their endorsements live
defends the wrong thing.

## Why no new kind

Checked before anything was minted, per ADR 0011 (reuse a NIP by default):

- The NIPs index, checked 2026-10-28, contains **no revocation NIP, no rotation
  NIP and no migration NIP**. The only entry in the whole delegated-signing space
  is NIP-26, marked `unrecommended`. NIP-09 deletion requests are signed by the
  stolen key and honoured at a relay's discretion; NIP-46's `logout` revokes a
  *session*, not an identity. So there is nothing to reuse for the semantics.
- But the **carrier** already exists. NIP-32, quoted rather than summarised
  (`nostr-protocol/nips` `32.md`, read 2026-10-28):

  > "…a new event kind (`kind:1985`) to attach those labels to existing events."
  >
  > "`L` denotes a label namespace" … "`l` denotes a label"
  >
  > "The label event MUST include one or more tags representing the object or
  > objects being labeled: `e`, `p`, `a`, `r`, or `t` tags."
  >
  > "An `l` tag's value can be any string."

  A `p` tag is a first-class target, and the value under a namespace is free
  text. A compromise alarm is, in NIP-32's own terms, exactly what it already
  describes: a signed note attached to a person.

One constraint follows, and it is the reason this NIP has a value grammar instead
of a payload: **a label carries exactly one pubkey** — its `p` target. A
migration statement is about *two* pubkeys, so one of them has to live in the
label value, which NIP-32 leaves free-form. That is the whole trick, and it is
why a client that has never heard of this proposal still relays, stores and
(forwards) every event in it unchanged.

## The three labels

All three are ordinary kind `1985` events with a `p` tag, `{"L","annotation"}`
and one `l` tag. `content` carries the optional human-readable reason.

| label value | `p` target | signed by | reads as |
|---|---|---|---|
| `key-compromised` | the old pubkey | **the old pubkey** | "the key that signed this is not safe; stop trusting what it vouches for" |
| `migration-from:<old>` | the new pubkey | anyone, usually the new key | "this account claims to be the continuation of that one" |
| `attests-migration-from:<old>` | the new pubkey | anyone | "I believe that claim" |

- **Namespace is `annotation` for all three.** The label is a neutral note about
  its subject, not a severity verdict. `ugc` would file a compromise alarm in the
  same band as spam, which is the namespace the acting-effect machinery reads.
- `<old>` is a lowercase 64-character hex pubkey. A value naming a malformed or
  non-hex pubkey is **ignored**, not an error: label values are attacker-supplied
  strings and a reader must not be able to fail on one.
- The alarm is **self-targeted** (`p` = signer). A `key-compromised` label about
  someone else, signed by a third party, is not an alarm — it is a rumour, and
  this NIP gives it no effect. Requiring the self-signature is what stops
  "silence a victim" becoming a one-signature attack.
- The claim is **publishable by anyone, including the attacker.** The victim's
  recovery and the attacker's move are the same message; only the *weight*
  differs, and weight is what this design protects. A client must not render a
  claim as true because it was self-published, and must not refuse to publish one
  because it looks fraudulent.

```jsonc
{
  "kind": 1985,
  "pubkey": "<new-pubkey>",
  "content": "my old account was taken over, this one is me",
  "tags": [
    ["p", "<new-pubkey>"],
    ["L", "annotation"],
    ["l", "migration-from:<old-pubkey-hex>", "annotation"]
  ]
}
```

## The alarm cannot be lowered by the key that raised it

Retractability is the load-bearing rule. If a signature from the compromised key
could clear the flag, the thief's first act with that key is to clear it, and the
mechanism is a no-op in precisely the scenario it exists for.

Therefore:

- there is deliberately **no `key-recovered` value**;
- a later label from the key about itself — any value, any namespace — does not
  remove an alarm a reader already holds;
- the flag clears by **migration** (a successor that the reader's own trust
  endorses, below) or by the reader's own local decision to un-hide someone,
  which is a per-device setting and never a published event.

The cost is stated plainly rather than discovered later: a person who raises an
alarm by mistake cannot take it back, and the key holder can always burn their
own reputation out of spite. That is why the transition is a **freeze** and not a
destruction, and why a successor can ever be believed at all.

## Finding the events

An alarm nobody can discover is not an alarm, so each of the three statements is
placed where an existing subscription already reaches it:

| statement | who signs it | how a reader gets it |
|---|---|---|
| `key-compromised` | the old key | the old key is already followed, so its ordinary event traffic — including this label — arrives on the reader's existing subscription for kind `1985` |
| `attests-migration-from:<old>` | people in the reader's graph | same: attestors are friends, and friends' kind `1985` is already ingested |
| `migration-from:<old>` | anyone, often a **key the reader does not follow** | the weak leg, below |

The claim is the one statement whose author the reader has no reason to be
subscribed to. It rides the same broad-kind label subscription (a client
subscribes to kind `1985` unfiltered, as it must anyway to weigh flags), so a
claim on a relay the reader is connected to does arrive — but "arrives if it
happens to" is not a discovery mechanism, and this document does not pretend
otherwise. Two things close the gap, and both already exist:

- **The alarm is the index.** A reader never has to discover claims in general,
  only claims about an old key they already know is compromised — and for that
  key they can construct the exact tag value to ask for:

  ```json
  {"kinds": [1985], "#l": ["migration-from:<old-pubkey-hex>"]}
  ```

  NIP-01 tag queries match whole values, so this is a precise question rather
  than a scan. It is also exactly what **NIP-HR**'s discovery request (kind
  `21000`) is for — a *generic* filter, answered with ids, then fetched verbatim
  (`docs/nips/content-requests.md`). A client that missed a claim while offline
  can ask peers who hold it instead of hoping a relay still has it.
- **A human carries the pointer.** In practice the successor is announced
  somewhere outside the protocol — a message, a bio, a mention — and opening it
  is enough to make the claim readable. This is not a fallback bolted on for
  demos; for an audience of people who share history with the victim, it is the
  main path, and the attestations are what make the pointer verifiable once
  followed.

What is deliberately **not** specified is a standing network-wide subscription to
"any migration claim, from anyone." That is a flood surface for a statement whose
attacker can sign it, and the derivation above never needs it: no reader has to
know about a claim about a key they do not care about.

## Quarantine is derived per reader, and it is a flag, not a delete

A reader computes, for each pubkey it knows, whether it holds a self-signed
`key-compromised` label about it. Nothing is stored network-wide and no global
bit exists: if one self-signature could hide an account for everyone, then
silencing a victim is a one-signature attack, after which the attacker turns up
as the victim's "new account" with forged support.

| a flagged pubkey's… | effect on the reader who derived it |
|---|---|
| posts, in feeds and recommendation | excluded |
| **vouching** — ratings, follows, endorsements it issues | **frozen**: no further trust accrues from it, existing history is kept |
| profile | readable |
| DMs | delivered |
| attestation of its own successor | counts **zero** |

Freeze and not zero, deliberately: a key that is later exonerated, or whose
owner migrates, should resume where it stopped rather than start cold — an
attacker should not succeed at the worst version of the attack *under the
victim's own signature*.

Reachability is not a courtesy. The conversation that resolves a compromise —
"is this really you?" — is delivered through the profile and the DMs of the
flagged account. A quarantine that suppresses the account wholesale destroys the
only channel that clears it.

## Computing the tally

A claim without support is an assertion; the number that makes it decidable is
computed from signatures **this reader received**, never from a figure the claim
carried. Rendering a self-reported "500 attest" is exactly as much work as
rendering a true one, and makes the feature decorative.

```
claims(old)      = { n : a label "migration-from:<old>" targets n }
supporters(n)    = distinct signers of "attests-migration-from:<old>" targeting n
                   minus n itself, minus every signer this reader quarantines
carries(n, you)  = supporters(n) whose testimony moves a read for you   (trust-weighted)
shown            = |carries(n, you)| of |the population it is drawn from|
```

Three rules, and they are correctness rather than hardening:

1. **Count from received signatures.** The attacker can publish any number he
   likes in `content`; he cannot manufacture signatures from keys you trust.
2. **A quarantined key's attestation of its own successor contributes zero.**
   Otherwise the stolen key supplies the loudest endorsement in the room, which
   is the laundering attack in its cheapest form. Note this is the *vouching*
   freeze applied to this NIP's own surface.
3. **Show the denominator with the numerator.** "20 attested" is noise; "20 of
   the 24 people whose testimony you carry here" is a decision a reader can
   actually make. Weighting labelers rather than counting them is ADR 0034's
   existing machinery, and this NIP rides it rather than inventing a second one.

The population in the denominator is the reader's own, so two readers see two
different figures for the same claim. That is not a bug to reconcile: the
disagreement *is* the answer, and there is no standing at which both are right.

## A key may deny claims about itself; it may never authorise them

A `key-compromised` holder can publish a label denying that a given successor is
them. Denial from a key the victim still holds is strong evidence of an ongoing
hijack and should be surfaced. **Affirmation from a flagged key proves nothing**
(see rule 2 above), and a UI element that renders attacker-controlled data as
reassurance is itself the vulnerability, no protocol bug required. Denial is
specified here and not scheduled in the reference client, so that nobody builds
"the old account also confirmed it" as a trust signal.

## What this does not do

- **It retracts nothing already delivered.** Relays and readers keep what they
  fetched. This limits damage forward.
- **It hides nobody from anyone but the reader who derived it.** Cross-client,
  this is invisible: nothing standard honours it, so outside the reference client
  the victim is unprotected either way. The document must not imply otherwise.
- **It is not private.** Every attestation is a signature from a real pubkey
  linking an old pubkey to a new one — a universal, permanent linkability
  statement, visible to anyone who ever sees it, propagating unchanged
  (ADR 0006's carry-don't-transcode). A user migrating away from a stalker
  should be told this before they migrate.
- **It confers no stranger-facing credibility.** A migrated identity is
  believable to people who share history with its owner and has no standing with
  anyone else. True of every scheme in this space.
- **It does not survive seed compromise.** Both keys come from one mnemonic
  (NIP-06 account indices, ADR 0042), so a leaked *seed* burns every sibling at
  once and the alarm must be raised from the seed's owner's remaining channel.

## Implementation mapping (hyfae v3)

| concern | where it lives |
|---|---|
| the label event | `backend/pkg/v3/labels` — `BuildForProfile` / `Parse`, kind 1985 |
| the three values, and their parsing | `backend/pkg/v3/modules/moderation/identity_state.go` |
| publish ops | `moderation.declareCompromised`, `moderation.claimMigration`, `moderation.attestMigration` |
| the derivation the UI reads | `moderation.identityStatus` (claim, attested/carried counts, quarantined) |
| the trusted/untrusted split | `carriesBelief` over the viewer's rehydrated WoT engine, same rule as `personFlags` |
| the vouching freeze | rating ingest consults moderation's quarantine predicate as a sibling seam |

`key-compromised` labels ride the existing `person_labels` table and its ingest
route, so an alarm from a key this node has never heard of is stored like any
other person label and weighted on read — everything ingested, the view applies
trust.
