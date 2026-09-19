# 04: Record the drift the review surfaced (without turning it into new work)

Type: grilling

Status: resolved

Blocked by: 01

## Question

Two code-side findings from the review have no place to live in the current
tracker and would be lost if this map closes without them. They aren't new
build tickets; the question is just where each gets *recorded* so a future
session can find it.

1. **ADR 0003 vs. the code**: ADR 0003 mandates moving `Note` from
   `pkg/v3/network` to `pkg/v3/social` ("data by id, I/O on services"). That
   move never happened — post and comment both consume `network.Note` — and the
   FFI test added this week pins `network.Note`'s Go-default wire shape as the
   frontend contract, so the drift is now load-bearing. Options: amend ADR 0003
   to bless the current location, or open a small follow-up ticket to do the
   move. (ADR 0005's own "implemented shape" note already quietly re-anchors on
   today's reality.)
2. **Rating module's custom kinds**: the rating module introduced custom
   non-replaceable kinds (accepted in ADR 0011's spirit) but unlike wiki's
   8818/8819 — cited to ADR 0016 — no ADR records the rating-kind choice; the
   rationale lives only in `rating.go`'s comment. Options: dismiss as
   adequately covered by 0011, or write the one-ADR record.

Both could also be ruled out of scope as documentation work, like the missing
ADRs already parked in the map's Out of scope — the question is whether these
two are small enough to be worth recording before they're forgotten.

## Answer

Both recorded, two files written.

1. **ADR 0003 amended** (`docs/adr/0003-pure-data-service-split.md`): the
   `Note`-moves-to-social sentence is rescinded, with the reason — the
   pure-data/service principle is intact and doing real work, but the FFI
   bridge pins `network.Note`'s Go wire shape as the public frontend contract,
   so the move would be churn against a now-stable boundary, not a fix.
2. **ADR 0023 created** (`docs/adr/0023-custom-kinds-registry.md`): one
   indexed registry of Hyfae's custom event kinds — 8801/8802/8803 (rating),
   8818/8819 (wiki) — plus the reused-but-loaded kinds (30002 for ticket 10,
   1985 for wiki endorsements and ticket 14's flags) on the same map. The
   non-replaceable-block rationale all five share is recorded once, and future
   custom kinds get a row here, not their own ADR.

The two findings that prompted this ticket are gone: the ADR no longer
contradicts the code's `Note` location, and "which kinds are ours" now has one
answer instead of a grep through module constants.

