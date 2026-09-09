# Minimum backfill for a working wiki

Type: grilling
Status: open
Blocked by: 06

## Question

Backfill is essential, not optional: without it the wiki does not work on a Nostr-like system, because no single relay retains full history.

Decide the minimum:

- **Which protocol.** The live want-list form (kinds 21000/21001 in `pkg/rendezvous/wantlist.go`) or v3's two-phase discovery/fetch (21000 discovery, 21003 have, 21004 fetch, 21001 marker, 21005 reject)?
- **Kind collision.** The two trees give kind `21001` different meanings — `KindWantRefsResponse` live versus `KindFulfillmentMarker` in v3. Whichever protocol wins must settle this explicitly.
- **How much anti-amplification** is warranted at 10-friend scale, given layers 2–4 are already out of scope.
- **What the wiki specifically needs backfilled**: article revision history, merge requests, endorsements — all of it, or a subset?

Outcome revisits ADRs 0013 (no requester-named destination) and 0014 (two-phase split).
