# 04: Language editions — the link, on the wire and in storage

Type: task
Status: open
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
