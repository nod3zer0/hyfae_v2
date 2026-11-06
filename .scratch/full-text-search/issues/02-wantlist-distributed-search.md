# 02: extend want-lists to distributed content search

Type: task
Status: resolved
Blocked by: 01 (needs the local FTS index to answer against)

## Context

See `../spec.md`. The want-list protocol already supports free-text search
for one narrow case: `WantList.Query` lets a requester ask the network a
name-search question, answered by peers running the query against their own
local kind-0 index. A design-review grilling session (2026-11-05) decided to
extend this to content search (posts, wiki articles) as one more instance of
the same mechanism, not a new protocol.

A prior protocol review (2026-11-04) had already flagged the `Query` field
specifically as higher-risk than an ID-based want — it reveals *what topic*
a requester is interested in, not just which known thing is missing, which
is closer to an enumeration/scraping signal. Today's session explicitly
re-affirmed accepting this, consistent with the project's established public-
network posture, rather than gating content-search differently from
everything else in the protocol — but it's being written down here
explicitly rather than left as an implicit default.

## Decision

1. **Reuse `WantList.Query` and the existing two-phase protocol.** A
   content-search want is distinguished from the existing profile-name
   search by which `Kinds` are set (e.g. posts' kind vs. wiki's revision
   kind) — a responding peer uses that to decide which local index (kind-0
   name index vs. the new FTS index from ticket 01) to run the query
   against. The response shape is unchanged: a `Have` listing matching
   event ids, fetched normally via the existing fetch phase. No new wire
   message type.
2. **Accept the privacy tradeoff explicitly** — content-search wants are
   public, like every other want-list field, consistent with this project's
   current public-network phase. Document this plainly in the code comment
   on the search-want construction path, the way other deliberate tradeoffs
   in this protocol are documented, so it reads as a decision on inspection,
   not an oversight.
3. **A dedicated, tighter emission budget** for search wants specifically —
   through the existing emission-limiter (flood-control ticket 01), with
   its own named constant in `budgets.go`, smaller than the general want-
   list budget, since free-text search is more valuable for scraping a
   peer's content index than a single "do you have id X" ask.
4. **Network search is inherently partial, not exhaustive** — a responding
   peer only searches its own local index (its own content plus whatever
   it's cached from people it follows/trusts). Document this as expected
   behavior consistent with "interest-based caching, not a DHT" (ADR 0048),
   not a gap to close later with broader fan-out or relay-side aggregation.

## Scope

- `backend/pkg/v3/network/events.go`/`backfill.go`: wire content-kind-aware
  query construction and dispatch for search wants.
- `backend/pkg/v3/network/fulfiller.go` (or wherever `OnDiscovery` answers a
  want today): route a content-search want to ticket 01's local FTS query
  instead of (or alongside) the existing kind-0 name search, based on the
  want's `Kinds`.
- `backend/pkg/v3/network/budgets.go`: new named constant for the
  search-want emission budget.
- `backend/pkg/v3/modules/search/search.go`: the "ask the network" leg a
  local-search caller can opt into when local results are insufficient —
  mirroring the shape of ticket 21's on-demand `RequestProfile`/
  `RequestReplies` triggers (explicit action, not automatic).

## Out of scope

- Any consent-gate/UI work (ticket 03 handles the user-facing confirmation
  this ticket's backend action requires before it fires).
- Any change to the profile-name search's existing behavior.

## Testing

A content-search want naming a post/article kind is answered by a peer
whose local FTS index has a match, with a `Have` listing the right event
ids — fetched normally afterward. A search want is capped by its own,
smaller emission budget, distinct from the general want-list budget (an
unknown-trust sender hits the search-specific cap before the general one
would kick in). A peer with no local match for the query answers nothing
(or declines), never fabricating a match.

## Closeout

- Extended `WantList.Query` dispatch by kind: kind 0 retains the existing
  profile-name behavior, kind 1 resolves post FTS ids, and kind 8818 resolves
  wiki revision FTS ids. Unsupported/mixed query kinds are declined rather
  than falling through to profile search or generic note matching.
- Added `Backfill.RequestContentSearch`, used only by the new explicit
  `search.query` `askNetwork` flag. Requested post/article scopes emit their
  own kind-aware want; ordinary local search and people/tag scopes emit no
  content want. The construction path documents that plaintext queries are
  public and answers are partial views of peers' own caches, not DHT/global
  completeness claims (ADR 0048).
- Wired production `SetContentSearcher` hooks to the ticket-01 repositories.
  Matching ids still travel through the existing `Have` phase and the normal
  verbatim fetch path; no new wire message or response shape was added.
- Added `EmissionBudgetContentSearch = 3`, alongside the ordinary discovery
  budget of 10. Content searches spend both counters, while profile-name
  search behavior and its budget remain unchanged.
- Verified with
  `GOFLAGS=-tags=sqlite_fts5 go -C backend test ./pkg/v3/network ./pkg/v3/modules/search`.
  Tests cover both content kinds, kind/limit dispatch, exact `Have` ids,
  no-match silence, unsupported kinds, the normal second-phase signed-content
  fetch, requester construction, scope-gated emission, and the dedicated
  unknown-sender budget reaching its cap before general discovery.
- `make -C backend build`, browser-engine WASM compilation, `go test ./pkg/v3`,
  and both API documentation generators passed.
- An initial combined run including `./cmd/hyfae_ffi` failed once in the
  unrelated `TestRelayModuleFfiRoundTrip` because a removed relay remained
  visible after 5 seconds. Its immediate isolated rerun passed
  (`ok ... ./cmd/hyfae_ffi 0.198s`). The new network and search packages both
  passed in the original combined run and the final rerun.
