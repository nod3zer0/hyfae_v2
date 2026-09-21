# 07: Text-anchored context notes — the anchor model decision

Type: research
Status: resolved

Design-decision ticket for the anchor model behind the sketched
"select text → attach context" flow (Penpot comment 3). Not a UI ticket —
the UI (text selection → `+ attach context` sheet) is tickets 09/10's
problem. This ticket decides the model the UI will encode.

## Questions to answer

- What do `wiki.getContext` / `wiki.attachContext` payloads carry today?
  If they already support a text span, the model is decided — document it
  and this ticket resolves fast. (Inspection of `frontend/BACKEND_API.md`
  entry, the backend handler, and the wiki module's storage.)
- If not: quote-based anchors (selected text + surrounding context
  prefix/suffix, re-anchoring by search — the W3C Web Annotation
  approach) vs character offsets (simple, break on every edit). Expected
  answer: quote-based, given articles are forked/revised and offset
  stability cannot be assumed.
- Drift rules: when a revision changes the anchored text, does the note
  (a) follow to the best-matching span, (b) park as "stale, unanchored",
  (c) render on the whole article? Cost of each given the wiki module's
  revision model.
- Wire shape: is the anchor stored on the context note event (a tag, e.g.
  quote/prefix/suffix) so any client can re-anchor, or derived in the
  local read model?

## Done when

The anchor representation, drift rule, and storage location are decided,
recorded as an `## Answer` in this file and as a context pointer in the
map's Decisions-so-far. Tickets 09 and 10 build against the answer
without re-opening it.

## Answer

### Q1: What the ops carry today — no span support anywhere

The ops the ticket names live under `post`, not `wiki`:

- `frontend/BACKEND_API.md:388-403` — `post.attachContext` request is
  `{postId, authorPubkey, dTag, revisionId}`; nothing else. There is no
  `wiki.attachContext` / `wiki.getContext` — the wiki module registers 19
  ops (publish, fork, get, listRevisions, feed, proposeMerge, ...,
  seedFromPost — `backend/pkg/v3/modules/wiki/wiki.go:541-563`) and none
  is context-related. The frontend already knows this: its Add Context
  sheet (`frontend/lib/shared/widgets/add_context_sheet.dart:30-32`)
  comments "v3's post.attachContext keys the attachment on the post id
  — an article id is not a post id."
- Handler: `handleAttachContext` at
  `backend/pkg/v3/modules/post/post.go:569-601`. It validates the post
  exists, validates the revision exists AND belongs to the named
  `(authorPubkey, dTag)` article, then saves a `repository.PostWikiContext`
  (post.go:590-597): `PostID, AttacherPubkey, AuthorPubkey, DTag,
  RevisionID, AttachedAt`. No span, no offset, no quote.
- Read: `handleGetContext` at post.go:607-634 — post id in, context rows
  out plus a WoT score per attacher. No anchor data.
- Storage: `post_wiki_context` table,
  `backend/pkg/v3/repository/sql/schema.sql:281-289` — exactly the six
  columns above, `PRIMARY KEY (post_id, attacher_pubkey)` (latest-per
  pair upsert). Repo code: `SavePostContext` /
  `ListPostContext` at `backend/pkg/v3/repository/sql/notes.go:339-391`.
  Critically, this whole mechanism is a **local read-side annotation,
  not federated**: the handler's own doc comment (post.go:559-568) says
  "not federated, no new event kind" — a context card is the attacher's
  private view, weightable by each reader's WoT.

So: article-level attachment exists and is pinned to a revision; text-span
anchoring does not exist anywhere in the backend. The model must be
decided and built.

### Q2: The revision model (ADR 0016) and what it implies

ADR 0016 (`docs/adr/0016-wiki-non-replaceable-revisions.md`) plus the
code that implements it:

- A revision is a fresh, immutable, non-replaceable nostr event
  (`KindRevision = 8818`, wiki.go:47; registry at ADR 0023). One signed
  event = one revision, never deleted by the protocol, identified by its
  event id. Article lineage is the pair `(author_pubkey, d_tag)`; "current
  head" is a query, not a protocol state.
- Storage: `wiki_revisions` table (schema.sql:133-147) — `id, d_tag,
  title, content, author_pubkey, created_at, fork_of, raw_event`. Content
  is **plain markdown in one TEXT column** — no block model, no structural
  node ids, no stable per-element identity the way a CRDT doc would have.
  `WikiRevision` struct (`backend/pkg/v3/repository/repository.go:578+`)
  mirrors this. `fork_of` names the parent revision via an `e` tag
  (wiki.go:617).
- Prior revisions are never mutated or removed — a new revision is a new
  row/event; forks are separate lineages under a new d_tag; merges are
  proposals (`wiki_merge_requests`, kind 8819) the target author accepts
  (post-ADR 0026 they can also be optimistically automerged by WoT
  members). The article a reader views today is some head revision whose
  bytes differ arbitrarily from any earlier revision.

Implication for anchors: **offsets are unusable**. Every revision's
content is a fresh string; an edit anywhere before the anchor shifts
every offset after it, and forks/merges produce entirely different
strings that no offset survives. There is also no node-id structure to
hang stable anchors on. The only stable substrate across revisions is
the text itself — which is exactly the W3C Web Annotation quote-anchor
model (selected text + context prefix/suffix, re-anchored by search).

### Decision 1 — anchor representation: quote-based (W3C Web Annotation style)

The note's anchor carries:

- `quote`: the selected text verbatim,
- `prefix` / `suffix`: ~32-64 chars of surrounding text from the anchored
  revision, enough to disambiguate repeats of the quote,
- `revisionId`: the revision the selection was made against (the anchor's
  birth context — see drift),
- plus the article identity `(authorPubkey, dTag)` the existing
  `post_wiki_context` row already carries.

Re-anchoring against any revision is: find `prefix + quote + suffix` as
a substring; fall back to `quote` alone scored against remaining
candidates (W3C's own fallback ladder). Character offsets are rejected
because plain-markdown, whole-string, non-replaceable revisions guarantee
any upstream edit silently corrupts them; quote anchors degrade
gracefully and are re-computable by any client from text alone.

### Decision 2 — drift rule: (a) follow to best-matching span, then (b) park as stale

When the displayed revision is not the anchor's `revisionId`, re-anchor
by the search above. On unique or best-scoring match: the note follows
the span (option a) — the note stays useful across routine edits
(typos, reflow, insertions elsewhere), which is the common case the
optimistic-automerge world (ADR 0026) makes even commoner: most
automerged revisions are small deltas where the quote still matches.

When no acceptable match exists (quote deleted or rewritten): park as
stale/unanchored (option b) — render the note in a margin/footnote list
marked "unanchored," with the quoted text shown so the reader sees what
it referred to. NOT option (c) whole-article rendering, for two reasons:
(1) it silently lies about intent — the attacher picked a span, and
pretending they addressed the article misattributes scope; (2) the stale
parking is what makes the UI honest cheaply: it costs one boolean/flag
in the read model, whereas silently promoting notes to article level
makes drift invisible and removes the user's cue to re-attach.

Pin-then-drift, not pin-only: the anchor's `revisionId` records birth
context (matching `post_wiki_context`'s existing
revision-id-pins-the-card reasoning, schema.sql:270-280), but re-anchoring
is attempted against whatever revision is being rendered — a note pinned
to revision N must still highlight on N+1 when the quote survives, or
the surface is dead on arrival given how often heads move. The stored
`revisionId` is provenance, not a lock.

### Decision 3 — wire shape: anchor tags on the context-note event, re-anchoring in every client

Two-layer answer, following the repo's own conventions (nostr events as
the wire format, v3 local tables as read models — ADR 0002's substrate /
the split visible throughout `pkg/v3`):

1. **Wire**: a text-anchored context note is a nostr event — the natural
   fit is the comment module's existing pattern (kind 1111 comment
   rooted at the wiki revision event, per ADR 0019 "comments unify all
   discussion, attachable to any event kind") — with anchor data carried
   as tags so ANY client can re-anchor without this repo's backend:
   `["quote", "<selected text>"]`, `["prefix", "<context before>"]`,
   `["suffix", "<context after>"]` (plus the root `E/K/P` tags comment
   create already writes — `backend/pkg/v3/modules/comment/comment.go`).
   Tag-carried anchors are the W3C model's own choice for exactly this
   reason: the anchor travels with the note wherever the event travels.
   A kind:1111 comment rooted at a revision id satisfies the "backfill
   ordering" orphan tolerance the schema uses everywhere (a comment can
   arrive before its root; comment's subscription already handles this).
   Note: `post.attachContext`'s local-row shape stays as-is for the
   post-attachment surface — it is not the text-span path.
2. **Local read model**: `wiki.getContext`/an equivalent read op returns
   the anchored notes for a rendered revision, each carrying the anchor
   tags plus the local re-anchor result (matched span offsets against
   the requested revision, or stale). The v3 table stores the anchor
   fields (quote/prefix/suffix/revisionId) parsed at ingest so the read
   side does not re-parse events, exactly as `wiki_revision_tags`
   (schema.sql:151-157) pre-normalizes revision tags. Re-anchoring
   against the current render target happens per read — it is cheap
   substring search, and caching it would cache drift away.

For ticket 09: extend the flow to send a comment event with
`quote/prefix/suffix` tags when the user selects a span, and a read op
(wiki-side `listContextFor` or an extension of comment list) that
re-anchors against the displayed revision and reports stale anchors.

### Summary

- **Q1** — `post.attachContext` carries no span (post.go:569-601,
  schema.sql:281-289); no wiki-context op exists; the mechanism is a
  local, non-federated annotation pinned to a revision.
- **Anchor model** — quote-based (quote + prefix/suffix + revisionId),
  W3C Web Annotation style; offsets cannot survive whole-string
  immutable revisions (ADR 0016 + plain-markdown content column).
- **Drift** — re-anchor by search against the rendered revision; when no
  match, park as stale/unanchored with the quote shown; never silently
  promote to whole-article.
- **Wire** — anchor as tags on a nostr event (comment kind 1111 rooted
  at the revision, per ADR 0019), v3 table as read model with re-anchor
  computed per read.
