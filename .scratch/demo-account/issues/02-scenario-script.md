# 02 — scenario script: cast, acts, counter table

Type: task
Status: resolved (2026-11-03)
Blocked by: 01

## Body

Transcribe the scripted demo into demoseed's act format. Cast (pinned
mnemonics, deterministic pubkeys): `art` Ari Tiller (showcase post
author), `bee` Bea Morel (wiki author, dTag `substrate-pasteurization`),
`cay` Cato Moss (skeptic, disputed post), `dee` Dana Field (demo's
ACCEPTED friend), `elm` Eli Spore (flagger), `fay` Faye Cap
(commenter/DM), `gus` Gus Brine (spam repeater, person-label target),
plus the demo account "Demo Explorer".

Acts (full detail in the approved plan, Context section of
~/.claude/plans/curious-tinkering-toast.md):
- Day −14: follows (art, fay), friendship request/accept (dee), six
  posts P0-P6, bee's wiki.publish.
- Day −10: ratings on P0/P1/P2 (demo's negative P2 row feeds the
  Corrections tab), attachContext P1, community notes + votes on P1/P3.
- Day −6: moderation flags/votes on P2/P5 + flagPerson(gus), reposts
  (dee, fay on P1; demo on P3), DM pair.
- Day −2: demo wiki.save, bee revision publish, comments on P0/P1 incl.
  a mention of demo, art rates P3. Day 0: fay rates P0, final drain.

Deliverable besides code: the counter table the tests pin (feed rows,
reposts, labels per tier, notifications per type, trustBreakdown peers,
wiki revisions, DM messages, ingested share senders ≥3).

## Comments

## Answer

Done 2026-11-03. scenario.go now carries the full 8-persona cast and
the five-batch script (days -14/-10/-6/-2/0); acts.go gained the
@wiki:<name> ref and revision-id recording; demoseed.go's
collectCounters reads every surface through the demo engine's own
Handle dispatch (post.feed, moderation.postLabelsBatch, post.getContext,
dm.conversations, wiki.listRevisions). Counter table, pinned exactly in
seed_counters_test.go: peerShareSenders 3, notifications 7, feedRows 7,
reposts 2, repostedBySelf 1, labeledPosts 2, dmConversations 1,
wikiRevisions 2, attachedChecks 1.

Two findings changed the script as planned:
- The plan's art check-vote on the attachment would have HIDDEN the
  check card: checkWeight gives art zero (demo holds no
  fn:fact-checking judgment of art), so a single vote leaves the tally
  at 0 = tier hidden, and getContext drops hidden-tier attachments. No
  vote leaves the card visible with no verdict state — so no vote.
- One untrusted flagger never clears the 0.55 prompt floor, so cay's
  post was originally unlabeled. The demo now flags it itself: a
  self-label is the one carrier a reader always trusts, and it pushes
  the misinformation tally over the apply cut — cay's post reads
  applied tier, gus's (two outside flaggers) reads prompt tier. Both
  label tiers and the person badge come out of the box.

Tests, one concern per file, each re-running Seed (~0.4s each):
seed_counters (the exact table), seed_feed (engagement numbers, trust
chips per tag, art-above-cay trust ordering, the joined check card),
seed_labels (applied misinformation on cay, prompt spam on gus, gus's
person flag), seed_notifications (>=5 rows, >=4 types, the four named),
seed_wiki (2 revisions, rewrite content, saved-article library row).
Trust fan-in stays pinned by ticket 01's
TestSeededStoreReopensWithTrustFanIn — untouched and green.
