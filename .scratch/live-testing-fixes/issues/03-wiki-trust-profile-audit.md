# 03 - Wiki/trust/profile audit: fake corrections data, dead merge-request threads, ghost-node fetch

Status: done (2026-10-11)

The wiki/trust/profile leg of the standing audit ask ("try testing
other defined aspects of app if they actually work and then fix
it"). An audit agent traced the wiki module (graph, revisions,
merge requests, search), the profile tabs (expertise, corrections),
and the revision-context / backfill wiring end to end; every
file/line claim it made was re-verified before acting on it.

## Fixed

### 1. Profile Corrections tab was hardcoded fake samples (BROKEN)

The corrections tab rendered three hardcoded sample "disagreements"
for every viewer. Fix: it is now a ConsumerStatefulWidget that loads
the real `rating.history` (own profile only — the op is
first-person) and filters to `agreement < 0`, rendering each as an
excerpt + tags card with an amber left border; other profiles and
load errors show honest copy with retry. Pinned by
`profile_corrections_test.dart` (own profile renders the real
negative-agreement row; the fake samples are gone).

### 2. Merge-request threads existed but nothing could open them (BROKEN)

The notification center links a merge request to
`wiki.mergeRequest.get`, but the wiki module's GetMergeRequest was
unreachable from the comment resolution path: `resolveRoot` bridged
notes -> wiki revisions only, so a merge-request thread failed with
an error. Fix: `resolveRoot` gained the third leg — on revision
ErrNotFound it tries GetMergeRequest and returns a synthetic Note
(kind 8819) so the thread renders. Pinned by
`TestComment_CanCommentOnAMergeRequest` in comment_test.go.
Frontend half: the comment composer now surfaces post failures via
a `commentPostFailed` snackbar instead of swallowing them (the
composer keeps the typed text), and the merge-request list gained
pull-to-refresh (its refresh error was silently swallowed — now a
manual recovery path exists).

### 3. Ghost-node fetch could never be answered, and used the wrong wire kind (BROKEN — two halves)

Tapping a ghost node (an article link that points at a revision
this node doesn't hold) registers a backfill row that could never
complete: (a) the frontend broadcast used the NIP-54 kind 30818 for
the want, but ADR 0016 revisions live on the wire as 8818 — the
button was asking for a kind that doesn't exist on this network;
(b) the answering peer's discovery set (`Snapshot`) excludes wiki
revisions by design, so even a peer holding the revision could
never answer a d-tag want. Fixes: (a) the ghost-node fetch now
broadcasts with `kind: 8818` (ADR 0016 cited at the call site), and
the revision-context provider reads the anchored note's `anchor`
key with the wire's lowercase json tag (was the Go field name
`Anchor` — the anchored data was silently dropped); (b) new
host hook `Fulfiller.SetDTagSearcher` (the SetNameSearcher
precedent): a DTag-carrying want is resolved against the wiki store
via `Wiki().ListByDTag` — the answering peer returns every revision
id under the tag (the kind guard admits only kind 0/8818; a want
for another kind under the same d-tag is not this hook's to
answer). The fetch path itself already bridges wiki revisions
(heldNotes -> ContentSource.Get). Pinned by
`revision_context_wire_test.dart` (verified failing against the
anchor-key bug before restoring the fix).

### 4. Wiki graph backlink nodes were untappable (BROKEN)

Backlink nodes on the wiki article graph used the raw author id as
the node key and had no tap handler — a tappable-looking node that
does nothing. Fix: node keys are `author/dTag` with a
`backlinkById` map; tapping a backlink opens
`WikiArticleScreen` for that exact article (forks included — ADR
0016 keeps the target's d-tag), outbound wikilinks keep the d-tag
search screen. Pinned by `wiki_graph_screen_test.dart` (backlink
tap opens the article; outbound wikilink still searches).

### 5. Wikilink resolution had no dedicated op (BROKEN — resolved by search fallback)

`wiki.dTagSearch` sent no dTag argument to `wiki.search` (the
request went out empty), so wikilink d-tag resolution silently
returned nothing. Fix: new backend op `wiki.byDTag` —
`ListWikiRevisionsByDTag` (GROUP BY author_pubkey, d_tag; newest
per article, forks are their own rows per ADR 0016), deliberately
local-only (no widen — d-tag resolution must not hit the network),
empty dTag errors, nil->empty slice for JSON. The frontend provider
sends `{'dTag': dTag}` to the new endpoint
(`BackendEndpoints.wikiByDTag = 'byDTag'`). Pinned by
`TestWiki_ByDTagResolvesEveryArticleUnderTheTag` (per-article
dedup + fork-as-own-row; the newest-revision assertion is relaxed
for same-second CreatedAt ties, documented in the test) and the
wiki_providers_test dTagSearch group now hits wiki.byDTag.

### 6. `merge.request.received` row rendered its type instead of its label (wrong copy)

The notification center had no branch for the wiki's live merge
request notification, so its rows fell through to rendering the
raw notification type as the title. Fix: covered by the string
added under ticket 02 (`notificationsWikiMergeRequest`) — the
reader now has the branch; the dead `merge.handled` branch removal
is recorded there.

## Verified OK (no action)

- Revision list/detail/restore, merge request propose/respond —
  wire keys match, errors surface.
- Wiki graph rendering and self edges.
- Backfill status provider row lifecycle (the dTag kind doc
  comment was expanded to warn: kind must be a real wire kind,
  default 30818 base-article is a different kind than revisions).

## Not fixed (recorded, judged below the bar)

- Settings WoT stubs (web-of-trust screens) render honest
  "not implemented" copy — honest stubs, no dead controls.
- Merge-inbox error swallow kept (the pull-to-refresh is the
  recovery path; deep invalidation is a larger change).

## Comments
