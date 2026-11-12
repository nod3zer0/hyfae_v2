# 14: NIP-44-encrypt the 21006 one-to-one ops

Type: task

Status: done 2026-11-12

Blocked by: none

Origin: 2026-11-12 grilling session, owner's rule of thumb: "1-1
messages can be encrypted, and this is 1-1." Surfaced by the NIP-AC
watch ticket (issue 13, learning 1): NIP-AC NIP-44-encrypts signaling
content to the single recipient; our 21006 `offer`/`answer`/`ice`
content is relay-visible today.

## Decision

Encrypt the content of every 21006 op that has exactly one recipient,
with NIP-44 for that recipient: `have`, `choose`, `offer`, `answer`,
`ice`, `end`. These are 1-1 messages under the owner's standing rule
— same principle that already encrypts DMs (NIP-59 being the heavier,
metadata-hiding form reserved for the DM flow per ADR 0050).

**`who-has` stays plaintext.** It fans out to the candidate set (not
1-1), its `x` sha256 is already known to the asker, and per
riccardobl's #363 reasoning, the correlatable id must remain
subscribeable before participants are known. The relay and any
observer learn only what they already could: the fetcher wants a
sha256 it names, from peers it chose.

What this hides from relays and passive observers: SDP, ICE
candidates (IP/ports of both sides), transfer size/chunk manifests,
and the choose/end coordination — the who-connects-to-whom detail
NIP-AC calls out. What it does not hide: that a signaling exchange is
happening between two pubkeys on a relay (the `p` tag is routing,
required for delivery). If that linkability must also hide someday,
NIP-59 gift-wrap is the heavier form — deliberately not this ticket.

## Implementation notes

- Sender identity stays event-pubkey (`From` is stamped, never
  payload) — NIP-44 conversation keys derive from the two pubkeys,
  which both sides already have.
- The p-tag must carry the recipient for delivery; exactly one
  recipient per encrypted op already holds for every op except
  who-has (the wire contract already says "exactly one `p` for every
  other op").
- Parse failures of encrypted content are already the spec's
  unknown-shape posture: ignore, do not error.
- Backwards compatibility: a mixed population (old plaintext client)
  fails decryption and stays silent; servers old+new coexist because
  who-has is shared. Note the transition cost in the ticket that
  implements it — one cohort, likely acceptable.

## Acceptance

1. Unit test: encrypted ops decrypt only for the named recipient; a
   second peer's key yields garbage and the op is ignored.
2. who-has shape unchanged on the wire (no encryption, no new tags).
3. The WebRTC e2e suite passes against NIP-44-encrypted signaling
   events.

## Done (2026-11-12)

- `network.SignalEncryptor` (new optional seam: `Encrypt`/`Decrypt`
  against a counterparty pubkey — `identity.Signer` satisfies it
  structurally, keeping the network package's no-identity-import
  rule). `MediaSignal.SignedNote` type-asserts it: with the capability
  present, every 1-1 op's content becomes NIP-44 ciphertext for the
  single named recipient and the event carries an
  `["enc","nip44"]` tag; `who-has` stays plaintext.
- Inbound: `DecryptMediaSignal` decrypts through the conversation key
  derived against the note author; `relayleg.Leg.dispatch` runs it
  before `ParseMediaSignal`. Undecryptable (wrong key, plaintext
  reader) → ignore, never error — the spec's unknown-shape posture.
  The pump-side event→note conversion now carries `ExtraTags` so the
  enc tag reaches the decrypt on both conversion paths.
- The NIP's Content section documents the split (what is hidden, what
  deliberately is not, and why who-has must stay subscribable).

Verification:

- `TestMediaSignalOneToOneOpsEncrypt`: offer encrypts (content is not
  JSON, enc tag present), receiver round-trips decrypt→parse, an
  unrelated key cannot decrypt, who-has stays plaintext with the
  capability present, and a bare signer (no seam) still emits parseable
  plaintext — the mixed population.
- The hyfsim fabric e2e (`TestWebrtcFabricFetchAndPScoping`,
  `TestWebrtcNoResponderFallsThroughToHTTP`) now runs with live
  encryption end-to-end (its personas use real `identity.Signer`s), so
  the whole who-has→have→choose→offer→answer→ice→end sequence is
  proven over NIP-44 on real relays — the one-cohort transition cost
  the ticket named, paid and green.
