# 07: Flat tags, dual wire representation, tag feed

**What to build:** Tagging for posts, and a feed scoped to a tag. Tags are flat — no hierarchy, no parent/child relationship between tags. A post can carry multiple tags and is discoverable through each independently. Tags are published two ways depending on their job: as an ordinary tag on the post itself (so any standard Nostr client, not just Hyfae, can find posts in that tag), and, only where something needs to reference a tag as a distinct object rather than just filter by it, as a dedicated reference. Near-duplicate tags (e.g. differently-cased or trivially different spellings of the same community) are not merged by an automatic rule beyond basic normalization — that's a separate, later concern.

A tag feed is a real, first-class view: given a tag, show the posts carrying it, ordered by recency for now (ranking by trust comes in a later ticket).

**Blocked by:** 06

**Status:** ready-for-agent

- [x] A post can be created with one or more tags.
- [x] A post tagged with multiple tags is discoverable via a feed query for any one of those tags.
- [x] Tags are published in a form a standard, non-Hyfae Nostr client can already read and filter on.
- [x] Viewing a tag produces a real feed of posts carrying it, not just a client-side filter over an already-loaded general feed.
- [x] No hierarchical/parent-tag relationship exists anywhere in this implementation — a tag is a flat identifier.

## Done

Added `pkg/v3/modules/post`: `create` signs and publishes a plain (unencrypted) kind:1 event carrying normalized tags as ordinary `t` tags (NIP-12, readable by any standard Nostr client), and `feed` is a real indexed storage query (new `NoteRepository.ListByTag`, backed by a `note_tags` junction table), not a client-side filter. A broad `Subscriber` ingests tagged kind:1 events from the network (including echoes of our own) into local storage, so the feed finds posts regardless of author. Tag normalization is trim+lowercase only (ADR 0010's sanctioned "basic normalization"), applied consistently at publish and at ingestion. No tag hierarchy exists anywhere — flat membership only, per ADR 0010.

Supporting changes: added `Publish messaging.Publisher` to `module.Context`/engine (distinct from `Seal` — a public post must never be gift-wrapped), extended the notes schema/queries for tags, and added a shared `withTx` transaction helper in the repository's `sql` package.

Code review found 10 issues; resolved:

- **Torn reads between a note's row and its tags**: `Get`/`List`/`ListByAuthor`/`ListByKind`/`ListByTag` each ran two independent queries, so a concurrent `Save` could interleave between them and pair one write's row with a different write's tags. Fixed by running both queries inside a single transaction (the new shared `withTx` helper), giving every read a consistent snapshot.
- **Unbounded ingestion**: the `Subscriber`'s filter accepted *any* kind:1 event from the network with no relevance gate — an unbounded-growth, DoS-shaped risk unlike friendship's addressed-only subscription. Narrowed to drop untagged events outright (they can never surface in any tag feed, so storing them is pure waste); real bounding by trust/volume is explicitly deferred to the project's dedicated WoT/NIP-HR anti-amplification work rather than half-solved here with an ad hoc cap.
- **`ON DELETE CASCADE` silently not firing**: SQLite's `foreign_keys` pragma is per-connection, but it was only ever executed once via `pool.Exec(schema)` — a statement served by a different pooled connection could see cascading tag deletes not happen. Fixed via go-sqlite3's `_foreign_keys` DSN parameter, which the driver applies to every connection it opens.
- **Silent-failure-loses-the-note on publish failure**: `handleCreate` returning an error after a successful `Save` would have discarded the persisted note entirely — `module.Op` never delivers a response payload alongside an error, so an earlier attempt to return both was dead code. Fixed properly with a `Published bool` field on `CreateResponse`: a publish failure is now a successful, unpublished create, not an opaque failure that hides an already-existing post.
- **Duplicated transaction-scoping trick**: the pool-nil-means-already-in-a-transaction heuristic existed independently in both `wot.go` and the new `notes.go`. Factored into one shared `withTx` helper both now call.
- **Duplicated event→note construction**: `handleCreate` and the `Subscriber`'s `Handle` each hand-built a `network.Note` from a `nostr.Event` with slightly different tag-derivation paths. Factored into one shared `noteFromEvent`.
- **Reimplemented go-nostr's own tag extraction**: replaced the hand-rolled tag scan with the vendored `nostr.Tags.FindAll`.
- **`Seal` vs `Publish` ambiguity**: no compiler-level guard stops a future module from reaching for the wrong one and leaking gift-wrapped content as plain. Not solved by the type system (a real fix would be disproportionate for a two-field distinction) — strengthened both fields' doc comments to make the risk explicit instead.
- **N+1 tag-attachment queries**: acknowledged as a deliberate, documented tradeoff rather than fixed — `db.Queries` has no batched/IN-clause tag query today, and at this store's current scale (a single local user's own ingested notes) the simplicity outweighs the extra round trips; the doc comment on `ListByTag` says so explicitly, to revisit if a feed's result size ever makes the cost real.
- **Unrelated file corruption** (`backend/docs/Good — that settles the destination. Rec`): the review's diff surfaced that this file's real, legitimate content — a Q1–Q4 decision record from this project's own earlier ADR-to-ticket planning — had been silently overwritten with unrelated Obsidian-vault-skill content at some point before this ticket's work even began (visible in `jj` history: the corruption predates this change entirely). Not something ticket 07 touched, but restored from `jj` history since it's real project history that would otherwise have been lost.

Added regression tests for the publish-failure and untagged-ingestion fixes. Full backend suite green (`go build ./...`, `go vet ./...`, `go test ./... -count=1`), including the existing friendship/WoT repository tests exercising the newly-shared `withTx` path.
