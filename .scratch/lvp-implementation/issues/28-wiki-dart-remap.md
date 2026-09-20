# 28: Wiki Dart remap — the 900-line provider onto the real v3 vocabulary

**What to build:** Cut the wiki UI over from its invented vocabulary to v3's.
Every operation the live wiki provider calls is missing from v3 — not because
v3 lacks wiki ops, but because the names drifted wholesale: the UI calls
`wiki.articles.trending` while v3 ships `wiki.trending`; `wiki.article.get` vs
`wiki.get`; `wiki.list_merge_requests` vs `wiki.listMergeRequests`. Ticket 19
Group A even proved its ops work — its live round-trip test called
`wiki.search`/`wiki.trending` *directly* and passed — while the actual app
silently errors, because the test never went through the providers. The visible
result today: wiki home says "No articles yet." forever, the article reader
spins permanently, search returns nothing, saving throws, and the merge-request
screen is inert. Beyond renames, the provider reads payload fields v3 never
sends (`payload['items']` vs `{articles:[…]}`; library rows read `m['id']`/
`m['wotScore']` which don't exist on `WikiLibraryEntry`, so every row gets an
empty id and tap/unsave are dead), and assumes a "primary revision" concept v3
doesn't have. Per the batch rule: Dart conforms to `API.md` where only
shapes/names differ; features whose backend capability is genuinely absent get
honestly disabled until it lands.

**Blocked by:** 22 (honest failures), 27 (merge respond/inbox + context pair —
remapping onto a half op set would mean cutting twice)

**Status:** done

- [x] `wiki_providers.dart` (+ `wiki_context_requests.dart` leftovers if 22 left
      any) rewritten to the v3 op set: `wiki.publish/get/feed/fork/listRevisions/
      search/trending/save/unsave/library/proposeMerge/listMergeRequests` (+ 27's
      additions). All payload reads against the shapes `API.md` documents.
- [x] Wiki home (trending/search tabs, library sections) populated from real
      responses; article reader renders a `repository.WikiRevision`; save/unsave
      round-trips against `wiki.library`.
- [x] Versions: `wiki.listRevisions` drives the alternate-versions sheet and
      revision screen. The reader picks a revision explicitly (latest by default)
      — there is no server-synthesized "primary revision" anymore.
- [x] WoT-weighted **accept-version** — glossary: *current head is what
      consensus accepts, not what the author last saved* — is a capability v3
      lacks (design not yet recorded anywhere — ticket 19 Group B owns it; no
      ADR exists yet). The per-reader explicit revision choice above is the
      interim honest behavior; WoT-weighted scoring itself lands with ticket 19
      Group B and lifts this line when it does. Do not fabricate a score.
- [x] Merge-request screen remapped to 27's inbox query; Accept/Reject call
      `wiki.respondMerge`.
- [x] Context attach UI (`add_context_sheet.dart`) onto 27's post-side ops; the
      unconditional "Linked … as context" snackbar is gone (22 made failures
      visible; this stops pretending the op exists).
- [x] Features still without backend capability get honest disabled states,
      not spinners: revision-DAG inspector + endorse/debunk (19 Group B),
      backlinks panel (19 Group B), WoT-weighted accept (19 Group B).
- [x] Dead push handlers in the wiki providers (`wiki_article.new` ×5,
      `wiki_endorsement.new`, `wiki_merge_request.new`) deleted per 22's pattern;
      freshness comes from explicit refresh/invalidate.
- [x] `MockHyfaeEngine` provider tests pin the new shapes (pattern:
      `test/comment_thread_provider_test.dart`); one live round trip:
      publish → search finds it → save → library lists it → proposeMerge →
      respondMerge.

## Comments

Done. Implementation notes:

- Article identity is the `(authorPubkey, dTag)` pair everywhere — new
  `WikiArticleRef` value type in wiki_providers.dart replaces the old plain
  `articleId` string plumbing. Library entries whose revision wasn't fetched
  (revision null in v3's `WikiLibraryEntry`) still render: title falls back
  to the d-tag.
- `wiki.search` returns `revisions[]` (newest-first per author+dTag), not
  articles — home search dedupes first-seen-per-article client-side.
- Wikilinks carry only a d-tag, no author, so tapping one can't know whose
  article to open. Added `WikiDTagSearchScreen` (wiki_article_screen.dart):
  it runs the d-tag search and the reader picks whose article to open.
- The "DAG/endorse/backlinks have no backend" lines were written before
  ticket 19B landed — v3 does ship `wiki.dag`, `wiki.endorse`,
  `wiki.backlinks`, so those screens are remapped onto the real ops rather
  than disabled. What's genuinely absent is WoT-weighted *accept-version
  scoring*; the explicit per-reader pick above is the interim, and no score
  is fabricated (trending/DAG rows show their real wotScore, library/version
  rows show none).
- Merge screen: `wiki.mergeInbox` splits incoming/outgoing; Accept has an
  "Accept & adopt" variant that passes `adopt: true` to `respondMerge` (kind
  8821), replacing v2's separate Apply button. Merge-request comments are
  kind-8819-rooted (comment.list takes any event id).
- `post.attachContext` pins the exact revision id; `post.getContext` returns
  `contexts[]` with the joined revision per entry. The attach snackbar only
  fires on success.
- Tests: 14 MockHyfaeEngine provider tests (test/wiki_providers_test.dart)
  + an FFI live round trip in ffi_roundtrip_test.dart (publish → fork own
  article → proposeMerge → mergeInbox outgoing → respondMerge accept+adopt →
  listRevisions contains the improved body). Suite: 75/75 green, analyzer
  0 errors.
- Two-fork review (spec + standards) findings, all fixed before commit:
  the reader's default revision was the *oldest* — wiki.listRevisions is
  ORDER BY created_at ASC on the wire, so the controller now reverses the
  list (index 0 = latest); "use this version" now actually switches the view
  (`selectRevision`: refresh + select, both call sites); the d-tag search
  screen initially only watched the trending provider without ever issuing
  a search — it now uses a dedicated `wikiDTagSearchProvider` family
  (wiki.search, deduped newest-per-article); no fabricated scores anywhere:
  `WotScoreBadge` takes a nullable score and renders "unrated" (the article
  screen's old 2.5 "neutral midpoint", search results' 0, version rows' 0,
  and the author card's `?? 0.0` were all exactly the red distrust display);
  the four unguarded refresh paths (dag/mergeInbox/backlinks/versions) now
  catch and surface errors (DAG screen shows an error state instead of an
  eternal spinner); merge respond gets a failure snackbar; a failed
  proposeMerge after a successful fork says "Published, but the merge
  proposal failed" instead of "Failed to publish"; the attach sheet compares
  the selection by revision id (not object identity, which broke across
  re-searches); the FFI round trip gained the search/save/library legs.
  Suite after fixes: 77/77 green, analyzer 0 errors.

