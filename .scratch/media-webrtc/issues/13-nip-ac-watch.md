# 13: Watch NIP-AC (PR #2461) — align or record divergence when it lands

Type: research

Status: open

Blocked by: none

Origin: 2026-11-12 prior-art analysis (recommendation 6) + grilling
session; owner asked for the learning extraction now. Sources read
2026-11-12: PR #2461 (NIP-AC), PR #363 (NIP-100, its 28-comment
discussion), PR #2301 referenced as the calls-focused sibling.

## What NIP-AC is (as of 2026-11-12)

Open, unmerged, kind numbers provisional, 3 comments. Same core
shape as kind 21006: relays as bootstrap/signaling, p-addressed
ephemeral events, identity = event pubkey, relays drop out once the
channel is up. Differences: session correlation via e-tags (21006's
minted `h` handle is not chainable to a first event — keep ours);
addressable "who holds identifier X" announcements queried by
ordinary REQ (ours is request-driven want-list — better for the cold
long tail; theirs suits stable services).

## What we learn from it and its discussion now

1. **Metadata privacy is the one place NIP-AC is ahead of us.** It
   recommends NIP-59 gift-wrap when who-connects-to-whom must stay
   off relay, and NIP-44-encrypts content to the single intended
   recipient. Our 21006 `offer`/`answer`/`ice` content is
   relay-visible; only the p-tag and ephemerality bound it. Concrete
   cheap upgrade, compatibly with riccardobl's #363 point (do not
   encrypt the correlatable id — encrypted ids cannot be subscribed
   to before participants are known): encrypt offer/answer/ice
   content with NIP-44 for the named recipient; keep `who-has`
   plaintext with its visible `x` (the asker already knows the
   sha256; the relay learns nothing new).
2. **The critique that stalled NIP-100 for three years is answered by
   our spec.** fiatjaf's recurring objection (2024-02-08): "not
   really a standard if it doesn't specify what clients should do
   once they get the webRTC connection." NIP-AC explicitly does not
   define post-connection messages either. Our 21006 data-channel
   frame dialect (OPEN/OK/DATA/END/ERR/REQUEST/CHUNK) does. If we ever
   propose NIP-HR/21006 upstream, frame it as the complete specific
   protocol — signaling + frame dialect + per-leaf verification —
   never as a generic signaling layer; generic ones do not merge.
3. **The community independently wanted our retired peer plane — and
   the retirement was scope-sizing, not a forever-verdict.** bu5hm4nn
   (2023) proposed gossiping relays and publishing each other's notes
   over WebRTC pools; tekknolagi (2024) proposed
   browser-relay-over-WebRTC. Owner context (2026-11-12): we retired
   the peer plane because two signaling axes was too much for the
   thesis — but it "theoretically would and will make sense when we
   add temp relays." So ADR 0051's boundary is a thesis-scope
   decision; the community's interest is the evidence that reopening
   it (via temp relays, ADR 0014) is a real direction, not a dead one.
4. **Interop requires wire-level compatibility first.** NIP-100 sat
   unmerged partly on 0xchat shipping a custom incompatible variant.
   Our coordination kinds cannot even be parsed by a generic client
   until relays-as-trackers issue 25 (wire encoding) lands — that
   ticket is the precondition for any upstream conversation.

## Trigger

When NIP-AC merges (or gains kind reservations), revisit: adopt its
envelope shape for encrypted signaling where it converges with item 1,
or record divergence reasons here. Until then this ticket's value is
the four lessons above, already extracted.
