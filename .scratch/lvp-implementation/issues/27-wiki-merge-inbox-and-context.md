# 27: Wiki backend gaps — merge respond/inbox, post↔article context, seed-from-post

**What to build:** The four v3 `wiki` module capabilities the app needs that
ticket 19 Group B does *not* already own, kept separate so Group B's size stays
honest and so the Dart-side wiki remap (ticket 28) can land against a complete
op set without waiting on DAG visualization or accept-version scoring. Today all
four are simply absent: accept/reject buttons on a merge request throw, the
merge-request inbox can't exist (v3's `listMergeRequests` requires one specific
article's `targetAuthorPubkey`+`targetDTag`; the UI's incoming/outgoing model has
no backend equivalent), attaching an article to a post and reading a post's
attached articles have no ops at all, and "improve this post into an article"
fails outright.

**Blocked by:** 19 (same module — Group A's search/trending/library already
landed; Group B's backlinks/DAG/accept-version run alongside; whichever of 19B/27
touches `wiki.go` second rebases)

**Status:** done

- [x] `wiki.respondMerge` — accept/reject a merge proposal, with the merge
      author's identity as the responding party (the engine signs internally; the
      wire request names the *proposal*, never a key). — kind:8821 (custom range,
      deliberately not the v2 kind-7 NIP-25 reaction whose shape was
      indistinguishable from a post like), sign-save-publish, only the target
      author may respond. Adoption is the explicit `Adopt: true` field (the
      pre-v3 "Apply to my article" step): a bare accept records the verdict
      alone, an adopt also publishes the proposed revision's content as the
      target author's own next revision under the article's dTag (e-tag marker
      "adopted"). Verdict fate and adoption fate are reported by separate flags
      (`published`, `adoptionPublished`), and an adoption failure after the
      verdict is saved surfaces as `adoptionError` data, never an op error that
      would hide the recorded verdict.
- [x] Merge-request **inbox**: a query keyed to *me* (my incoming proposals, my
      outgoing ones), not to one article's coordinates — otherwise
      `wiki_merge_requests_screen.dart`'s inbox/outgoing tabs can't be built from
      v3 at all. — `wiki.mergeInbox` returns `{incoming, outgoing}` in one
      response, each entry carrying the merge request, the base/proposed
      revisions this node holds (nil when not fetched yet), and the verdict
      ("pending" until the target author responds; only their response counts).
- [x] Post↔article context pair: `attach_wiki_context` (name an article as
      context on a post) and `get_post_wiki_context` (read a post's attached
      articles). — `post.attachContext`/`post.getContext` under the post module
      (it modifies a post, the ticket's call; the Dart constant rename is
      ticket 28's). Reference pins the exact revision (a later revision never
      silently changes the card); the attach validates the post exists locally
      and the revision exists and belongs to the named article. Read is one
      keyed list join plus per-attacher WoT scores — card-cheap. Anyone may
      attach to anyone's post (the v2 op had no ownership restriction and the
      UI's call sites depend on that; weighting is by reader WoT, which is the
      design's whole point).
- [x] `create_wiki_from_post` — seed a draft article from a post: returns whatever
      the editor needs to pre-fill (post content/author/id). — `wiki.seedFromPost`
      is a pure read (`{postId, postContent, postAuthorPubkey, postTimestamp,
      tags}`); no synthesis, the article lands through `wiki.publish` once the
      author has authored it.
- [x] All ops via `module.Op[Req,Resp]`; `API.md` regenerated; freshness green.
- [x] Live round-trip tests: attach context → read it back on the post; propose
      merge (as peer B) → appears in A's inbox → A accepts → article state
      reflects it. Seed-from-post returns the post's content. — Go:
      `TestWiki_RespondMergeAcceptsAndAdoptsTheProposedRevision` (adoptless
      accept adds no revision; adopt adds exactly one under A's pubkey),
      `TestWiki_RespondMergeRejectsARequestTargetingSomeoneElsesArticle`,
      `TestWiki_MergeInboxListsIncomingAndOutgoing`,
      `TestWiki_SeedFromPostReturnsThePostsContent` +
      missing-post failure, `TestPost_AttachContextThenReadItBack`,
      `TestPost_AttachContextRejectsAnUnknownPost`; repository-level:
      stale-replay guard, inbox halves ordering, re-attach replaces, LEFT-JOIN
      nil revision. FFI (Dart): wiki-27 round-trip incl. seedFromPost and
      attach/read context against the real engine.

## Comments

- **Schema**: new `wiki_merge_responses` (latest-per-(mr, responder), verdict
  CHECK accept/reject) and `post_wiki_context` (latest-per-(post, attacher),
  pins revision id) tables, both deliberately without FK to their targets —
  orphans only from backfill ordering, never from local writes (attach validates
  locally).
- **Kind choice**: 8821 rather than v2's kind-7 NIP-25 reaction — v2's own
  `ParseWikiMergeResponse` doc records that the shape was indistinguishable
  from a post like; the custom kind removes the ambiguity.
- **Deferred to ticket 28 (Dart remap)**: the wiki screens still call the v2
  op names (`attach_wiki_context` under `wiki`, `wiki.respond_merge`,
  per-article merge list). Also `wiki_article_screen.dart` passes an *article
  id* as `AddContextSheet`'s targetId — that call site needs the post-id /
  article-id split when remapping (AddContextSheet on a post attaches
  post-context; from an article it was a different v2 flow).
- **Review**: two-fork review (spec + standards) run to completion; all
  confirmed findings fixed: nonexistent-`Adopt` doc drift (field added),
  post-persist abort path (pre-validation + `adoptionError` data), single
  `Published` flag covering two events (split), attachContext ownership
  restriction that silently broke both live Dart call sites (dropped, matches
  v2; revision-existence + article-match checks added instead), missing
  `PostID` in the seed response, inbox swallowing real storage errors
  (only `ErrNotFound` is swallowed), gofmt, test marshal style.
