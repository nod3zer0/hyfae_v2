# Widen WebRTC media fetch candidates beyond follows

Status: open
Filed: 2026-11-15.

Owner note, verbatim:

> For WebRTC media fetch, we should ask posters and seen-on-relay for
> files (if they support our protocol) not only follows.

## Problem

The WebRTC blob plane's candidate set is follows-scoped: the fetcher's
`who-has` p-tags the candidate set, and candidates come from the
swarm's live friend view (`Candidates` in `relayleg.Stand`'s deps —
`wireSwarm` wires the follow graph's view). A poster whose media the
viewer just scrolled past is often NOT followed — their attachment is
therefore fetchable only over HTTP (if a mirror URL exists) or
not at all, even when that poster is a hyfae node holding the bytes
and reachable over WebRTC.

## Direction

The candidate source widens to three tiers, ordered:

1. **Follows** (unchanged — the trusted, steady pool).
2. **The post's author** — the poster is by construction the node
   most likely to hold the attachment it published; the author's
   pubkey is already on the note. If the author's node supports our
   protocol (the capability question below), it is the first ask.
3. **Seen-on-relay peers** — pubkeys this node has observed speaking
   the coordination plane on the relays it reads (Have/want traffic
   observed = the node demonstrably runs hyfae), filtered by the
   capability announcement (kind 10094 `webrtc` tag) rather than
   social proximity.

The third tier is the same source the peer-capability announcement
(ADR 0046's design, retired with the peer plane but the capability
shape survives in kind 10094) was built for: "who is hyfae-aware on
the relays I already read." The SeenOn provenance the view already
stamps is the observed-speaker signal.

## Safety invariants (unchanged)

- Widening the ASK set does not widen the SERVE set: the ServePolicy
  and ChunkGate still decide who gets bytes; a stranger asked can
  still be refused.
- The privacy posture of the current design — who-has is p-tagged to
  named recipients only, never broadcast — carries over: asking a
  seen-on-relay peer is one p-tag to one named peer, exactly the
  shape ADR 0038 documents.
- Candidate ranking still prefers follows (the `webrtc` capability
  fetcher already prefers non-ygg peers); the new tiers fill the
  candidate list, they do not outrank it.

## Design questions (grill before building)

- How does a candidate prove "supports our protocol" today, with kind
  11003 retired? The kind-10094 capability tag is the surviving
  shape — does the tag need reviving as the advertisement, or is
  "observed speaking 21006/2100x on a shared relay" the practical
  signal (a node that answers coordination kinds is by construction
  hyfae-aware)?
- The seen-on-relay set's bound: a busy relay yields hundreds of
  pubkeys; the candidate limit (DefaultCandidateLimit 16) needs a
  ranking rule — most-recently-seen first?
- Does the author-tier ask leak "I am fetching this attachment" to
  the poster (privacy: the who-has x tag already names the sha256 —
  the poster knows which of their files; is that acceptable, given
  they published it publicly)?
