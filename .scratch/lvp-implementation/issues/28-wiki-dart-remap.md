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

**Status:** open

- [ ] `wiki_providers.dart` (+ `wiki_context_requests.dart` leftovers if 22 left
      any) rewritten to the v3 op set: `wiki.publish/get/feed/fork/listRevisions/
      search/trending/save/unsave/library/proposeMerge/listMergeRequests` (+ 27's
      additions). All payload reads against the shapes `API.md` documents.
- [ ] Wiki home (trending/search tabs, library sections) populated from real
      responses; article reader renders a `repository.WikiRevision`; save/unsave
      round-trips against `wiki.library`.
- [ ] Versions: `wiki.listRevisions` drives the alternate-versions sheet and
      revision screen. The reader picks a revision explicitly (latest by default)
      — there is no server-synthesized "primary revision" anymore.
- [ ] WoT-weighted **accept-version** — glossary: *current head is what
      consensus accepts, not what the author last saved* — is a capability v3
      lacks (design not yet recorded anywhere — ticket 19 Group B owns it; no
      ADR exists yet). The per-reader explicit revision choice above is the
      interim honest behavior; WoT-weighted scoring itself lands with ticket 19
      Group B and lifts this line when it does. Do not fabricate a score.
- [ ] Merge-request screen remapped to 27's inbox query; Accept/Reject call
      `wiki.respondMerge`.
- [ ] Context attach UI (`add_context_sheet.dart`) onto 27's post-side ops; the
      unconditional "Linked … as context" snackbar is gone (22 made failures
      visible; this stops pretending the op exists).
- [ ] Features still without backend capability get honest disabled states,
      not spinners: revision-DAG inspector + endorse/debunk (19 Group B),
      backlinks panel (19 Group B), WoT-weighted accept (19 Group B).
- [ ] Dead push handlers in the wiki providers (`wiki_article.new` ×5,
      `wiki_endorsement.new`, `wiki_merge_request.new`) deleted per 22's pattern;
      freshness comes from explicit refresh/invalidate.
- [ ] `MockHyfaeEngine` provider tests pin the new shapes (pattern:
      `test/comment_thread_provider_test.dart`); one live round trip:
      publish → search finds it → save → library lists it → proposeMerge →
      respondMerge.

## Comments
