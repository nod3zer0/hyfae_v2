# 12: Wiki on a non-replaceable revision kind

**What to build:** Wiki articles, ported onto the new substrate, using a wire format where publishing a new revision does not destroy the previous one. Each revision is its own immutable event; "the current version" of an article is a query over the revisions a client has, not something enforced by relays silently discarding everything but the newest. Articles are tagged like any other content (ticket 07's tagging applies here too) — a tag doesn't define or own an article; the article's own title/identifier does. Forking and merge-request flows carry over from the old wiki design, adjusted to point at specific immutable revisions rather than a single mutable slot.

**Blocked by:** 06, 07

**Status:** done

- [x] Publishing a new revision of an article does not cause any relay to discard the previous revision.
- [x] "Current revision" is computed by the client from whichever revisions it has, not guaranteed unique by the wire format itself.
- [x] An article can carry tags and appears in the relevant tag feed(s), the same way a post does.
- [x] Forking an article and proposing a merge both work, referencing specific immutable revisions.
- [x] An old revision that a client already has locally remains fully readable even after newer revisions exist.

## Done

Built `pkg/v3/modules/wiki` on two custom, non-replaceable kinds (8818 for revisions, 8819 for merge requests) rather than NIP-54's kind 30818, which sits in Nostr's parameterized-replaceable range and is confirmed (ADR 0016) to have its previous revision deleted by a relay the instant a new one is published for the same `(kind, pubkey, d-tag)`. Every revision is its own immutable event; nothing in this module ever mutates or replaces one.

**Article identity** is the pair `(author pubkey, d-tag)`, not any single revision's own event ID — an author extends their own article by publishing further revisions under the same `d-tag`; `ListRevisions`/`feed` return every matching revision, oldest/newest first respectively, and deliberately never designate one as "current." That's left entirely to the caller, per ADR 0016.

**Storage**: new `WikiRepository` (`SaveRevision`, `GetRevision`, `ListRevisions`, `ListByTag`, `SaveMergeRequest`, `ListMergeRequests`) backed by three new tables (`wiki_revisions`, `wiki_revision_tags`, `wiki_merge_requests`) — genuinely new tables, so a plain `CREATE TABLE IF NOT EXISTS` is safely idempotent with no migration step needed (unlike ticket 11's new columns on the pre-existing `notes` table).

**Forking and merge requests** carry over from the pre-v3 `pkg/wiki` design, adjusted to reference specific revision IDs instead of NIP-33 coordinates. `fork` creates a brand-new article under the forker's own authorship with `ForkOf` set to the source revision's ID. `proposeMerge` asks that a target article adopt one of the proposer's own revisions.

**Code review findings, all fixed with regression tests:**
1. `handleFork` defaulted an omitted `DTag` to the source's own `DTag`, so forking without explicitly choosing one could silently land in — and corrupt — an unrelated article the forker already owned at that same `(author, DTag)` bucket. Fixed by requiring `DTag` (and, for the same reason `Content`/`Title` — see finding 4 below — `Title` and `Content` too) explicitly on every fork; nothing is ever silently inherited from the source anymore.
2. `handleProposeMerge` checked that the base and proposed revisions individually existed and that the proposed one belonged to the proposer, but never checked that the two were actually *related*, or that the target article was real. Added `validateMergeLineage`: the base must belong to the named target article, and the proposer's own article (the one the proposed revision belongs to) must itself descend from that base — checked via the one invariant this module maintains, that `ForkOf` is only ever set on a lineage's genesis revision, so that genesis revision's `ForkOf` is always the article's single fork point regardless of how many revisions came after it.
3. That same validation existed only on the local `handleProposeMerge` path; `ingestMergeRequest` (the network path) accepted any well-formed-looking merge request at face value, letting a remote peer forge a proposal naming someone else's revision as its own. Applied `validateMergeLineage` symmetrically to ingestion, dropping (not erroring on) anything that fails it — mirroring how "not found locally yet" is already handled — while still propagating genuine storage errors.
4. `handleFork` used a falsy-string check (`title == ""`) to decide whether `Title`/`Content` were "provided," making an intentionally blank title or content indistinguishable from "inherit the source's" — unlike `Tags`, whose nil-vs-empty-slice distinction has no such ambiguity. Resolved by requiring `Title` and `Content` explicitly (see finding 1) rather than trying to make emptiness meaningful.
5. `SaveRevision` only ever added tags via `AddWikiRevisionTag` and never cleared the existing set first, unlike `notes.go`'s `Save`, which deletes and reinserts atomically — so a revision's tag set could only grow across repeated saves of the same ID, never shrink or correct. Added `DeleteWikiRevisionTags`, called before reinserting, so `SaveRevision`'s tag set always matches exactly what was passed in, regardless of how many times it's called for the same ID.

All new/changed code covered by tests (18 module tests, 14 repository tests); full `pkg/v3/...` suite plus a whole-backend `go build`/`go vet`/`go test` pass green (two unrelated, pre-existing flaky networking tests in the old `pkg/wiki`-using `cmd/hyfae_ffi`/`pkg/testbench/e2e` suites reproduced as flakes independent of this change, confirmed by re-running clean), with `-race` clean across every changed package tree (`wiki`, `repository/sql`, `standard`).
