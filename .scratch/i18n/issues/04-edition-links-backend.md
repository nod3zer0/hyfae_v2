# 04: Language editions — the link, on the wire and in storage

Type: task
Status: done
Blocked by: 03

## Question

Let one post exist as several signed notes in several languages, and let
this node know they are the same post. Backend only: wire shape,
storage, ingest, and the op surface that lets the frontend ask for a
group. Ticket 06 does the switching UI; ticket 05 does cross-node
discovery, which this ticket deliberately cannot do alone.

## Wire shape (spec decision 1)

A Czech edition of an English original:

```
kind: 1
content: "Pojdte na pivo."
tags: [
  ["L", "lang"],
  ["l", "cs", "lang"],
  ["e", "<original-event-id>", "", "i18n"]
]
```

An edition is an ordinary `kind:1` note. That is the whole point: a
stock Nostr client that knows nothing of Hyfae still renders it as a
post in the reader's feed, which is the correct degradation for a
translation. The alternative — an addressable `kind:30xxx` with a
per-language `d` tag — was considered and rejected because **ADR 0016**
moved wiki revisions off the NIP-33 replaceable space for exactly this
shape of problem: *"a relay deletes the previous revision the instant a
newer one is published for the same (kind, pubkey, d-tag)"*. Language
siblings under one address is that shape. ADR 0023 therefore does not
grow a row, and ADR 0011's reuse-by-default holds apart from the marker
string itself.

## Scope

1. **Authoring.** `CreateRequest` gains `TranslateOf string` (an event
   id). When set, `handleCreate` emits the `e` tag with marker `i18n`.
   Validate that the referenced note exists locally — the same rule
   `resolveMention` already applies to `MentionsPostID` (post.go:580:
   *"the reference is only meaningful when this node actually holds the
   mentioned post ... so mentioning an unknown post is a request error"*).
   An edition pointing at bytes we have never seen is an edge no reader
   can follow.
2. **Follow the shelf-mention precedent exactly.** This is the load-
   bearing convention in the ticket, so copy it deliberately:
   - Emission: `nostr.Tag{"e", mentioned.ID, "mention"}` at
     `post.go:583`.
   - Ingest: `post.go:1707` —
     `len(tag) >= 3 && tag[0] == "e" && (tag[2] == "mention" || (len(tag) >= 4 && tag[3] == "mention"))`.
     The marker sits at index 2 on a bare tag and at index 3 once a
     relay hint lands between id and marker (NIP-01's
     `["e", id, hint, marker]` form). Honour both or real relays will
     silently lose edition links.
   - Edge persistence: a `post_editions` table modelled on
     `post_mentions` (`schema.sql:116-123`), including that file's
     reasoning about why `mentioning_id` deliberately has **no**
     cascade FK — an edge whose source note this node no longer holds
     (relay backfill pruning) must survive rather than vanish from SQL.
     `edition_of_id` cascades, mirroring `mentioned_id`.
   - "Target not held yet" is not an error: the edge simply stays out,
     and the group is over held notes. Same rule, same reason.
3. **Ingest must not read an edition as a reply.** This is the trap
   specific to the chosen wire shape — an `e` tag is how replies point
   at parents. The reason it works today is worth stating in a comment:
   `NoteFromEvent` (`note.go:92`, body through :112) **never reads `e` tags at all**;
   `ReplyTo` is only ever set by `NewReply` (`note.go:127`) for locally
   authored replies. So ingest is safe by construction — but that is an
   invariant nobody would guess, and any future change that starts
   populating `ReplyTo` from `e` tags would silently turn every edition
   into a reply, complete with inbox delivery to the original's author
   (`Recipients`, note.go:149). Pin it with a test and say so in a
   comment.
4. **Group reads.** `Notes().EditionGroup(ctx, id)` returning the
   connected component over held notes in one relation — the original
   plus all editions of it, and editions-of-editions reached transitively
   (an author who translates a translation is normal, not an edge case).
   Return it as ordered editions with each one's `Lang`, oldest first,
   so the caller does not have to sort.
5. **Ops.** `post.editions {id}` → the group (ids, langs, author,
   timestamps), over held notes only. Extend `post.list`/feed payloads
   to include each post's `lang` and, where known, its edition root, so
   ticket 06 can group without N+1 op calls per feed page. Regenerate
   the API docs (`pkg/v3/API.md`, `frontend/BACKEND_API.md`,
   `frontend/BACKEND_API.json`) and let the freshness tests prove it.
6. **Watermark/counter parity.** An edition is a new post and must count
   as one in the kind-30006 publication counters. Check it does rather
   than assuming; a translation that does not advance the watermark
   would look like a gap to followers and trigger bogus gap-fills.

## Explicitly not in this ticket

Cross-node discovery — finding someone's Czech edition that this node
has never received. It needs spec decision 5 (`network.Filter` has no
`#e` capability today; `toNostrFilter` at `dialer_wss.go:150` is the
single conversion point) and a relay plan, and it is ticket 05. Build
here so that ticket is additive, not a rewrite.

## Seams (pre-agreed, TDD order)

1. **Wire shape at the event level.** Create with `TranslateOf` →
   assert the signed event carries `["e", id, "", "i18n"]` *and* the
   `L`/`l` pair *and* is still `kind:1`. Assert an ordinary create
   carries no `e` tag at all.
2. **Ingest, both marker positions, and the reply non-reaction.**
   Feed in an edition event with the marker at index 2 and at index 3;
   assert the edge persists in both cases. Feed the same event through
   the subscription path and assert `ReplyTo` stays nil and the
   original's author is **not** added to any inbox recipient set — that
   misfire is user-visible as a phantom notification, so it is worth its
   own assertion rather than an implicit one.
3. **Group read.** A small graph: original, cs edition, sk edition of
   the cs edition, and one unrelated post. Assert the group has three
   members with the right langs, excludes the unrelated post, and that
   deleting the middle note leaves the surviving pair in one component
   (transitive closure, not a single-hop lookup).
4. **Engine `Handle` seam for `post.editions`,** through the existing
   post test harness, including "unknown id" and "post with no
   editions" answering cleanly rather than as errors.

## Acceptance

- Edges persist from both local creation and remote ingest, in both tag
  shapes; a note whose target we do not hold yields no edge and no
  error.
- `post.editions` returns the transitive group over held notes; a
  three-deep chain resolves.
- An edition never becomes a reply: no `ReplyTo`, no inbox delivery, no
  thread rendering. Pinned by test, per seam 2.
- Deleting a post leaves no dangling edge that crashes the group read.
- Publication watermark counts editions (scope 6 verified, not assumed).
- Full backend suite green; API docs fresh.

## Notes

- **The marker string `i18n` is not registered anywhere and is the one
  thing in this design that is ours.** It is cheap to change now and
  expensive once data exists. The spec records it as an open question.
- An edition by a *different* author than the original is a translation
  by someone else, which is legitimate and should round-trip; do not
  encode "same author" as an invariant.

## Completion record

Landed as its own jj change. Every scope item and acceptance clause,
mapped to where it lives:

- **Authoring (scope 1).** `CreateRequest.TranslateOf` on post.go;
  `handleCreate` emits `nostr.Tag{"e", translated.ID, "", "i18n"}`
  alongside the t-tags, and `resolveEdition` applies the
  mention-analogous rule: the referenced note must be held locally, or
  the create is a request error (same wording as `resolveMention`).
  No same-author invariant — an edition by a different author is a
  translation by someone else and round-trips fine (per the note
  below, pinned by the ingested-different-author case in seam 2).
- **Shelf-mention precedent (scope 2), followed exactly.** Ingest
  recognizes the marker at index 2 and index 3 (relay hint between
  id and marker, NIP-01 form) in the subscription Handle loop; the
  edge is persisted only when the target is held (via Get, the
  not-held-yet case is silence, not an error); no notification is
  emitted — translating someone is not an inbox event. The
  `post_editions` table (schema.sql, after the post_mentions index)
  is modeled on `post_mentions`: composite PK, `original_id` cascades
  (target row gone = edge meaningless), `edition_id` has no FK
  (relay backfill pruning must not erase outbound edges), index on
  `original_id`. Queries in `queries/editions.sql`: SavePostEdition
  (INSERT ... ON CONFLICT DO NOTHING — idempotent), ListEditionsOf
  (INNER JOIN notes, oldest first), EditionPointsAt,
  DeletePostEditionsFor.
- **Reply non-reaction (scope 3).** Safe by construction —
  `NoteFromEvent` never reads `e` tags; `ReplyTo` is only set by
  `NewReply`. Pinned by TestPost_IngestEditionIsNotAReply (ReplyTo
  nil, no phantom notification to the original's author) with the
  reasoning stated in a comment at the ingest loop.
- **Group read (scope 4).** `Notes().EditionGroup` — BFS
  connected-component walk inside withTx: downward ListEditionsOf per
  node, upward EditionPointsAt + GetNote per edge, missing parent
  hops continue (the withTx variant of the not-held rule), members
  sorted oldest-first. Repository-level tests in notes_test.go
  (chain, unrelated post excluded, unknown id empty, from-middle
  both directions, idempotent save, edge survives source deletion).
- **Ops + docs (scope 5).** `post.editions {id}` →
  EditionsResponse (id, lang, author, content, timestamp per member)
  through `module.Op("editions", p.handleEditions)` in editions.go;
  unknown id and no-editions answer empty cleanly. Feed payloads
  (`PostWithEngagement`) gained `editionRoot` — attachEngagement
  computes it with a per-group memo so a feed page costs one walk per
  distinct group, not per row. Lang on feed rows came in with ticket
  03. Docs regenerated (API.md post.editions section; BACKEND_API
  .md/.json; frontend `postEditions` in BackendEndpoints.moduleOps,
  conformance gate green).
- **Watermark parity (scope 6), verified not assumed.** By inspection
  of countKindsSince: it counts all of an author's notes per kind, an
  edition is an ordinary kind:1 note (that is the wire shape's point),
  so it counts. No code change needed; recorded here as the
  verification.

**Deviation from seam 3's literal clause.** The ticket says
"deleting the middle note leaves the surviving pair in one
component." Under the prescribed post_mentions-modeled schema that
literal clause cannot hold: the middle note's *outbound* edge (its
own edition_id row) survives — edition_id deliberately has no FK —
but the tail→middle edge is cascade-deleted with the middle's note
row (original_id FK), splitting the pair. The cascade direction is
mandated by the precedent the same ticket designates load-bearing,
so the schema is right and the clause is wrong.
TestPost_EditionGroupDeletingTheOriginal pins the actual behavior
(no crash, survivors stay reachable from each other, the deleted
note's group answers empty) with this reasoning in a comment.

**Acceptance:** full backend suite green (`go test ./pkg/v3/... ./cmd/hyfae_ffi/`),
wasm cross-compile green, API freshness tests green, 236 frontend
tests green (the moduleOps addition passing the manifest conformance
gate), analyze at the 10-info baseline. Seams 1–4 all land as tests:
editions_test.go (authoring, ingest both slots via signed events
through FakeNetwork, op group answers, non-reply, deletion,
feed-payload lang+root) and notes_test.go (repository-level group
walk).

**Incidental fix:** the scriptedDialer in post_test.go had a
pre-existing data race — fanOutEndpoints dials concurrently and the
bare `d.dialed = append(...)` raced, intermittently dropping dial
records and making TestPost_ColdTagFallsBackToBootstrapRelays flaky
(2-of-3 seeds). Now mutex-guarded; verified over 25 consecutive
runs plus `-race`.

## Post-review fix (the /code-review pass over tickets 03-06)

The multi-original promise the schema's own EditionPointsAt comment
makes ("an edition naming two originals would be two rows, but the
group read follows both") was unreachable: the ingest loop and the
fetch loop broke after the first i18n e tag, and EditionPointsAt was
:one with LIMIT 1. All three fixed — every i18n e tag walks, the
query is :many, the BFS follows every parent hop — and
TestPost_IngestEditionWithTwoOriginals pins the end-to-end shape (a
shared edition belongs to both originals' groups). The i18n-marker
predicate itself is now one named function, network.IsEditionTag,
instead of three hand-copied comparisons.
