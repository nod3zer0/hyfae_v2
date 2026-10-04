# 01: User search — finding people without knowing their key

Type: grilling
Status: implemented

## Question

A test user who follows no one and knows no npubs is stranded: the app's
core loop starts with finding people, and the only "find a user" path
today is pasting an exact hex/npub into the follow dialog on the profile
screen. The backend has no user-search op at all (`profile` has only
get/set/fetch-by-pubkey; the `nodes` table holds name/avatar_url but has
no substring search exposed as an op), and the frontend's search icon
opens wiki article search only.

Decide the way forward:

- **Backend op shape**: a `profile.search` (or similar) over the `nodes`
  table — substring on name/display_name, and/or npub-prefix matching.
  What indexes does the local SQLite table need, and what happens on a
  cold store (no kind-0s ingested yet — does search fall back to a
  network query over relay directory services, a wantlist-shaped ask, or
  stay local-only)?
- **Frontend surface**: does the feed app bar's search icon become a
  unified search (users + wiki articles + tags), or does user search get
  its own entry point? Where do results surface (a people list with
  follow buttons, inline preview)?
- **Reachability of strangers**: search over locally-ingested nodes only
  finds people whose kind-0 the node has already seen (follows ring +
  discovery ring). Is that enough for the test-user bar, or does the
  design need a "not found — fetch by npub" escape hatch?

Ship-blocking by the settled triage: this is the core loop's front door.

## Comments

## Answer

**Resolved 2026-09-29, grilling rounds 1-2 (user answered every question):**

**1. Matching**: name substring (case-insensitive LIKE) + npub/hex-prefix
matching when the query looks like a key + full-npub decode short-
circuiting to the existing `profile.fetch` flow. One surface folds in
what the follow dialog already does.

**2. Where it lives — a new unified `search` module, not
`profile.search`.** The user's call: "we will need search for almost
anything not just profiles." Shape: a **provider registry** — other
modules register searchable surfaces into the search module (profile
registers people-search, wiki registers article-search, tags via
tagCounts), and one op `search.query {query, scopes, limit}` returns
per-scope result sections. In-module searches (feed, profile list)
call the same op scoped to a single provider. `wiki.search` stays as
the wiki module's own op; the search module composes over registered
providers rather than owning their queries.

**3. Cold store — wantlist-backed network search.** The user: "yes +
support for wantlist (first search relays then request it from other
people). I think we have this already generalized for other things."
Verified: the transport IS generalized (`WantList` at
`network/events.go:134` expresses ids/authors/kinds/tags/ref-events/
d-tags; broadcast fans out through DeliveryQueue to relays then peers;
peers answer ids then a capped verbatim fetch). The missing piece is
one new variant: **`name-search`** on `wantlist.broadcast` — a peer
receiving it runs its own local nodes-table substring search and
answers with the **ids of matching authors' kind-0 events** through the
existing Have→fetch handshake (capped, verbatim bytes; kind-0s ingest
through the normal path; the originator re-queries locally and finds
them — the cold-tag backfill pattern with a different matcher).
Relays themselves cannot search kind-0s by name (no NIP-50 on this
network), so the relay leg is the normal broadcast fan-out and the
peer leg is where name matching happens. **Recorded caveat**: name-
search answers are only as good as each peer's ingested ring — this
finds *reachable* people, not all people; the honest ceiling of a
serverless network.

**4. Frontend — one unified search screen with scope selection.**
The user: "One search, with inclusion of smaller searches in each
module (profile, feed etc... for searching in these modules). Search
module should have options to select what and where to search." The
feed app bar's search icon opens the unified screen (today it opens
wiki-only); scope chips (or similar selector) pick what to search;
per-module in-module search surfaces reuse the same op scoped to that
provider. People rows: avatar + name + npub + the existing
`_FollowAuthorButton`.

**5. Day-one scopes**: **People + Articles + Tags**. Tags is nearly
free (tagCounts prefix match) and directly serves the degraded
discover-tags verdict (finding a tag is how you subscribe to it).
**Posts-by-content is fog** for the search module's future (its
wantlist variant would be a second protocol addition; local substring
over notes is cheap but rides with the keyword-filtering degraded
verdict).

**Verdict impact**: ship-blocking gap → decided way forward. The
search module + unified screen is the implementation handoff; sized
as a normal implementation effort (backend module + registry, one
wantlist variant, one frontend screen).

## Implementation notes (overnight, 2026-10-04)

The resolved design landed end to end. Two production gaps the
map's verification missed surfaced during implementation and were
closed as part of this ticket (both were load-bearing for
name-search, and for every other wantlist variant):

1. **The wantlist responder leg was never wired in production.**
   `NewFulfiller`/`SetFulfiller`/`SetRequester` existed only in
   tests (e2e_test.go's newNode was the only wiring that ever
   existed) — no production node answered anyone's want-list, so
   tag-range backfills, cold wiki fetches, AND name-searches all
   broadcast into a network where every peer ignored them. The
   composition root (startBackfill in cmd/hyfae_ffi/engine.go) now
   stands a Fulfiller over the same MultiSource the backfill
   reads, plus a Subscriber on the coordination kinds with the
   Backfill as its Requester — Have answers to our own broadcasts
   now reach the Backfill's wanted set on any node, not just test
   nodes.

2. **Kind-0 event ids/bytes were never persisted** — the profile
   module wrote only the parsed nodes row and discarded the event,
   so no peer could answer "the ids of matching authors' kind-0s."
   The profile module's ingest (subscription, fetch, and
   name-search-delivered paths all route through ingestNote) now
   persists the kind-0 note itself (id + Raw) alongside the
   metadata row; a new SearchNodeEventIDs repository query joins
   nodes x notes to resolve the newest kind-0 event id per
   name-matched author. Authors whose metadata predates the event
   persistence are skipped, not an error.

Other pieces: the Fulfiller gained SetNameSearcher (a host hook —
the nodes table lives on the module side of the storage split);
Backfill.RecordHave now kicks an early sweep (the 2-minute tick
would read as "search found nothing") with an inFlight guard so a
burst of Haves collapses into one fetch; the search module is one
query op over the three day-one scopes with the empty-scope
contract (named scopes return only those sections); the frontend
got the unified screen (scope chips, People rows with follow
buttons, "Ask the network" cold-store action) replacing the feed
app bar's wiki-only search route.

Recorded deviations from the ticket text: none of substance —
posts-by-content stays fog as decided. The wiki screen's own
search field still calls wiki.search directly (the in-module
reuse-the-same-op scoped-to-one-provider refactor is future
cleanup, not part of this ticket's surface).

**Post-landing fix (2026-09-30, user's live test):** "when I click on
something on the search it does nothing." The tag rows had no onTap at
all (a tag feed is a slice of the feed screen, not a route); they now
push TwitterFeedScreen with a new optional initialTag that opens
straight into that tag's slice. The people and article rows' pushes
were present but untested — navigation tests now pin all three row
types (profile, tag feed, wiki article).

**Code-review fixes (2026-09-30, /code-review over both overnight
commits):** three spec-axis findings fixed. (1) The scope chips were
cosmetic — `_scopes` was chip-local state the query payload never
read; scopes now ride the payload and toggling a chip re-runs the
last query (wire-shape test added). (2) SearchNodes lowercased only
the column, so a capitalized query ("Alice") matched nothing; the
query is now lowercased in SQL on both sides (CTE form, case
regression test). (3) The full-npub short-circuit from the ticket's
decision was missing — pasting an npub searched names; a query that
IS a key (npub or 64-hex) now resolves to hex, fires profile.fetch,
and pushes the profile (reference-vector test). Still deferred, as
recorded above: the provider registry is hardcoded scopes and the
wiki screen still calls wiki.search directly.
