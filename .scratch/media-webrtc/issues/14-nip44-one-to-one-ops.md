# 14: NIP-44-encrypt the 21006 one-to-one ops

Type: task

Status: open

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
