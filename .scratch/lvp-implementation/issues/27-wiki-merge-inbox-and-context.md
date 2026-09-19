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

**Status:** open

- [ ] `wiki.respondMerge` — accept/reject a merge proposal, with the merge
      author's identity as the responding party (the engine signs internally; the
      wire request names the *proposal*, never a key).
- [ ] Merge-request **inbox**: a query keyed to *me* (my incoming proposals, my
      outgoing ones), not to one article's coordinates — otherwise
      `wiki_merge_requests_screen.dart`'s inbox/outgoing tabs can't be built from
      v3 at all. Whether this is a new op or a parameter on `listMergeRequests` is
      the implementer's call; the shape must let the UI render both directions in
      one screen.
- [ ] Post↔article context pair: `attach_wiki_context` (name an article as
      context on a post) and `get_post_wiki_context` (read a post's attached
      articles). The old vocabulary hung these on the `wiki` module in the live
      path and the `post` module in dead code with one shared constant — the new
      op lives under `post` (it modifies a post) and the constant is renamed to
      say so. Reading must be cheap enough for post cards.
- [ ] `create_wiki_from_post` — seed a draft article from a post: returns whatever
      the editor needs to pre-fill (post content/author/id). Whether the seed
      itself is then saved through `wiki.publish` or an explicit draft op is the
      implementer's call, but *Escalation* per the glossary is manual authoring —
      no automatic comment-to-article synthesis is wanted.
- [ ] All ops via `module.Op[Req,Resp]`; `API.md` regenerated; freshness green.
- [ ] Live round-trip tests: attach context → read it back on the post; propose
      merge (as peer B) → appears in A's inbox → A accepts → article state
      reflects it. Seed-from-post returns the post's content.

## Comments
