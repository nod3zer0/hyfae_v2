# 02 - "Why this trust score": the fan-in map behind a post's trust number

Status: done (2026-11-02)

## Answer (implemented)

The map can be exact because the math is additive: the engine fuses
trust as evidence counts - your own decayed evidence about the author,
plus each peer's evidence discounted by your decayed trust in that
peer, `Evidence.Add`'ed into one pot per tag. `ExplainScore` walks
exactly those parts, so the UI's fan-in is a decomposition, not an
illustration. Two-hop honesty: "friends influencing each other" lives
only inside the *fused* trust you hold in each friend; the map shows
those fused edges truthfully and never draws a deeper chain than the
math has.

Backend (full `go test ./pkg/v3/...` green, API docs regenerated,
freshness tests green):
- `wot.WoTEngine.ExplainScore(tag, nodeID)`: own decayed cell +
  per-sender split (sender pubkey, your decayed trust weight in the
  sender, their reported R/W, the discounted R/W that reached the pot)
  + the fused totals; `explained=false` when neither half exists -
  never a lying zero. Whole-day-floored decay means the same-day
  explain total equals `GetScore` exactly (pinned in the unit test;
  day-rollover drift documented on the method).
- `rating.trustBreakdown` op: `{person, tags}` → per-tag
  `{explained, own, peers[], fused}` on the LIVE store, modelled on
  `friendAgreements` (fused badge + attributed raw rows; the frontend
  resolves names).

Frontend (`flutter test` suite green incl. guard/contrast/design-doctrine
gates):
- `TrustBreakdownSheet`: tag chips over the post's trust axes; the
  honest sentence per tag (peers-only / own-only / both / nothing -
  sentences, never a fabricated voice or a zero badge); uncertainty as
  a WORD ("uncertain") never color alone; the graphview fan-in map
  (fixed-extent columns you → peers → author; edge width ∝ weight,
  green/red per contribution sign; peer nodes are AvatarWidget + name
  with profile tap-through); a legend sheet over the same paint
  helpers.
- Reached the way a reader reaches it: feed → tap post body → post
  screen → tap the author line → author-trust sheet → "Why this
  score" entry → the map. Screenshot frames judged at 390dp, 280dp
  and Czech (`trust_breakdown_sheet{,_280,_cs}.png`).

Three REAL bugs the work surfaced, all fixed with regression pins:
- graphview 1.5.1 unmounts every node when a child-triggered relayout
  lands without the full-recalc flag (a peer name resolving widened
  its Text). Fixed in OUR code with tight fixed-extent node wrappers
  (relayout boundaries); the trap and the verdict are documented at
  the wrappers (trust_breakdown_sheet.dart `_FanInGraphState`).
- Tapping a post's BODY never opened it: the prose's SelectionArea
  claims single taps on glyphs, falsifying the card's own "the open
  gesture stays on the InkWell" comment - probed in both bindings
  (prose tap opened=0, margin tap opened=1). The card now wraps the
  prose in an explicit innermost open tap; pinned by
  `test/post_card_open_tap_test.dart` (prose opens; show-more still
  expands, not opens).
- The map's fit-on-open transform went stale on viewport resize,
  clipping the author column (caught by the 280dp frame). The map now
  refits when the viewport changes - which also fixes desktop window
  resizes, same path.

## Problem (reported by the user, 2026-11-02)

"It would be really nice if you could click on post and see how the
trust was calculated. Like see graph that shows how the trusts from
you to other people to author adds up."

Entry point (user's choice): the author-trust area on the post card,
which becomes a "Why this score" entry that opens the map.

## Acceptance (checked)

- Any post with an author-trust axis: author line → "Why this score"
  → per-tag map whose fused number equals the number the card shows.
- Peers-only / own-only / nothing states read as sentences.
- Sheet green in unit tests over MockHyfaeEngine (wire shape asserted:
  one `trustBreakdown` per open, person + the selected tag);
  screenshots green at 390dp / 280dp / Czech; full flutter suite
  green.
