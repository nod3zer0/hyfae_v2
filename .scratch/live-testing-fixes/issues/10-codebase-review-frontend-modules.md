# 10: codebase-review round 2 — frontend module/UI layer

Source: round 2's frontend module/UI reviewer (the screens and widgets
under frontend/lib/modules/ — no prior round had covered them). Every
finding re-verified against the code by hand before fixing; one
suspicion refuted (TagDispute wire keys match the Go struct exactly).

## Fixed

1. **Unguarded state writes on the wiki providers** (the
   UnmountedRefException class round 1 fixed for shared providers,
   never applied to the wiki module) — seven autoDispose wiki
   controllers wrote `state =` after an await with no `ref.mounted`
   guard: WikiHomeController (refresh + search), WikiArticleController
   (refresh), WikiVersionController (fetchVersions), WikiDagController
   (refresh, both branches), WikiLibraryController (refresh, both
   branches), WikiBacklinksController (refresh, both branches), and
   revision_context_provider. Each one's comment claimed safety for the
   *synchronous*-write hazard but said nothing about dispose. The
   module's own guarded precedent (WikiMergeRequestsController, same
   file) is now the rule everywhere: `if (!ref.mounted) return;` before
   the write, error branches guarded too.

2. **A failed post create was invisible to the user** — createPost's
   error branch returned the local placeholder id ("the caller learns
   the create failed") but no caller could learn anything: the
   composer treats any non-null id as success, pops, and the
   optimistic post sits in the feed never synced, no snackbar. The
   error branch now throws (the composer's catch shows the failure
   snackbar and keeps the screen open for a retry); the timeout branch
   rethrows the same way. The optimistic post stays in the feed —
   local state is real, and a late wire note reconciles it on the next
   read. Pinned by twitter_create_failure_test, verified failing
   against the old swallow first.

3. **The tag-repair Reason field was a lying input** — the sheet
   rendered a "Why should the tags be different?" TextField whose text
   went nowhere and could go nowhere: the backend's DisputeRequest
   carries postId + tag only, no reason slot on the wire or in the
   TagDispute store row. The field, its controller, and the
   tagRepairReasonHint string (EN + CS) removed. Extending the wire to
   carry a reason is a design decision to record for the user, not a
   drive-by.

4. **The wiki block-rating slider dispatched nothing** —
   wiki_paragraph_block's onChangeEnd said "In a real app, this would
   dispatch a network rating update", then showed a success snackbar
   ("Rated block N stars") for an action that never happened —
   reachable on every post card with attached wiki context (long-press
   a paragraph, drag, get confirmed for nothing). The block id is a
   wiki revision id, which rating.rate cannot rate (revisions live in
   their own table, not notes) — but wiki.endorse rates exactly that:
   the verdict op the article screen's own endorse/debunk buttons
   use. The slider now dispatches a real endorsement: stars >= 4
   endorse, <= 2 debunk, 3 sends nothing (the honest abstain — the
   two-verdict wire has no slot for lukewarm). Success and failure
   snackbars reuse the article screen's own strings; a submit in
   flight absorbs further slider moves. The now-unused
   wikiRatedBlockStars string (EN + CS) removed. NOTE: the tap-path
   CompassRatingSheet result in context_list_widget is still dropped
   (its onSubmit gets a TrustCompassResult nobody dispatches) —
   recorded below as not-fixed.

5. **The follow-modal text controller leaked** — profile_screen's
   _showFollowModal created a TextEditingController that no dispose
   path owned. Now disposed via the sheet future's whenComplete (the
   showQuoteDialog rule). Fixed clumsily first (a duplicated
   showModalBottomSheet call caught by reading the diff before
   analyze) — the landed shape is one call, unawaited(...) wrapping,
   .whenComplete(npubController.dispose).

6. **Unguarded substring on bazaar owner** —
   owner.substring(0, 12) RangeErrors on an owner shorter than 12
   chars. Guarded with a length check (real pubkeys never hit it, but
   malformed/sample data should not crash the list).

7. **Unguarded substring on anchored-note author** — same class,
   authorPubkey.substring(0, 8) when the nickname is empty. Guarded.

## Not fixed, recorded

- The tap-path wiki-context rating (context_list_widget opens
  CompassRatingSheet and drops the returned TrustCompassResult — the
  onSubmit callback is wired to pop, nothing dispatches a rating).
  Wiring it needs a decision: the block id is a revision, so a
  two-axis post rating cannot target it; the honest target is the
  compass mapping onto wiki.endorse (finding 4's rule) or a dedicated
  revision-rating op the backend does not have. Recorded for the
  user to rule on, same shelf as finding 3's reason-on-the-wire.
- profile_screen's two inline FutureBuilders construct
  ProfileService.get(...) futures directly in build (every rebuild
  re-queries) — style footnote, below the fix bar this round.

## Refuted

- The reviewer's TagDispute suspicion: repository.TagDispute's json
  tags (postId/tag/disputerPubkey/status) match the frontend readers
  exactly. No drift.

## Verified clean

Everything else examined in modules/ (feed/thread screens, all
tag/discovery/multi-tag/friends feed providers, dm, wiki screens and
sheets, search, profile service/editor, community, settings, network
map, bazaar remainder, notifications, wot_history, trust, friendship,
understood-languages/post-language/suggest-tags/model-download
providers, feed filter sheet and provider): wire keys match the Go
structs, ops all registered, controllers disposed, errors surfaced.

## Suites

332 frontend tests green (330 + 2 new), analyze at the 9-info baseline.
Backend untouched this ticket.
