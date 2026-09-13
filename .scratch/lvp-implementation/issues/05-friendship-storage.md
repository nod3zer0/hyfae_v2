# 05: Friendship-scoped storage

**What to build:** The storage needed for the friendship slice specifically — persisting friend-request and relationship state (pending, accepted, rejected), and whatever minimal trust-sharing data friendship sends to a friend. This is a narrow, purpose-built addition to the new storage layer, not an adoption of the old codebase's full schema and not a generic "edge between any two things" table — just what friendship needs to function.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [x] A friend request's state (pending/accepted/rejected) can be persisted and queried.
- [x] The storage shape is specific to friendship's needs, not a copy of the old codebase's full relationship schema.
- [x] No generic cross-entity edge table is introduced as part of this ticket — that remains explicitly out of scope.

## Done

Added `FriendshipRepository` (Upsert/Get/List/ListByStatus/Delete) to `pkg/v3/repository`, backed by a new `friendships` table (one row per peer, from this node's own point of view — not a shared/global edge table) in the SQLite store, with sqlc-generated queries.

Code review found 8 issues; resolved:

- **Stale-write regression** (a replayed/out-of-order older event could flip a newer `accepted` row back to `pending`): `UpsertFriendship`'s `ON CONFLICT` now guards with `WHERE excluded.updated_at >= friendships.updated_at`, making it last-write-wins by timestamp rather than by call order.
- **No Go-side validation**: `Upsert` now rejects an invalid `Direction`/`Status` with a clear error instead of surfacing an opaque SQLite CHECK-constraint failure.
- **No `Delete`**: added, for symmetry with every other repository (`NodeRepository.Delete`, `NoteRepository.Delete`).
- **Non-deterministic tie ordering**: `List`/`ListByStatus` now break ties on identical `updated_at` with `peer_pubkey ASC`.
- **Missing index**: added `idx_friendships_status`, since `ListByStatus` filters on it.
- **Schema duplicated between `store.go` and `schema.sql`**: `store.go` now `//go:embed`s `schema.sql` instead of carrying a second copy — fixes the drift risk for all four tables, not just this one.
- **Direction clobbered on a simultaneous bilateral request** (both peers request each other near-simultaneously): left as documented last-write-wins behavior — merging that case is a modeling decision for the friendship module built on top of this storage, not something the storage layer should guess at.
- **"Trust-sharing data" mentioned in this ticket's prose but not in a Friendship field**: no schema addition made. `WoTRepository.SavePeerRating`/`BatchSavePeerRatings` (peer matrix, `tag → senderID → targetID → score`) already exists precisely to store a peer's shared trust vector; the friendship module decrypts an incoming trust payload and writes it there, not into a new `Friendship` column.

Added regression tests for each fix (stale-write ignored, invalid-value rejection, tiebreak ordering, delete + delete-on-absent). Full backend suite green (`go build ./...`, `go vet ./...`, `go test ./... -count=1`).
