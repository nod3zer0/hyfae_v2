# 08: Local data atlas and exploratory topic tunnels

Status: researched design direction; not implemented (2026-11-10).

## Problem

Hyfae needs a durable, local, mobile-sized answer to:

1. Where is this author’s data?
2. Where is this tag active?
3. Which relay actually served this event?
4. Which relay is healthy enough to try next?
5. Which retrieval attempts already failed or returned nothing?

Today those answers are split across durable tables and ephemeral memory:

- `node_relay_lists` durably stores each author’s advertised NIP-65 relays.
- `note_origins` durably stores which relay served each held event.
- `notes` and `note_tags` durably store local content and its tags.
- `relays` durably stores manually pinned relays.
- `NetworkView` holds author relay lists, tag activity, topic-discovered relays,
  liveness, congestion, and dial outcomes **only in memory**.
- The topic module’s kind:30002 signals are held in memory only; the package
  comment explicitly says there is no persistent signal store.
- `post.feed`’s tag widening already opens a bounded “topic tunnel” when a
  tag feed is stale, but it ranks candidates from in-memory counts and has no
  durable outcome or retry ledger.

The result is that a restart can forget which relays were useful for
`#politics`, even though the app still holds the posts that proved it.

## Primary-source research

### Specialized routing indexers

[Nostria discovery-relay](https://github.com/nostria-app/discovery-relay)
is a Nostr relay that stores only discovery kinds:

- kind 3 contact lists;
- kind 10002 relay-list metadata.

It uses LMDB, keeps a single key-value table, and drops an incoming kind-3
event for a pubkey when a kind-10002 event already exists. The important
pattern is not its implementation language but its scope: a discovery index
does not store every note, only the small routing subset.

[purplepag.es](https://github.com/pablof7z/purplepag.es)
is a specialized Nostr relay focused on:

- kind 0 profiles;
- kind 3 contact lists;
- NIP-51 relay-list kinds.

It automatically extracts relay URLs from kind:10002 events, discovers new
relays, syncs from configured relays every 30 seconds, and tracks per-relay
success rates, event contribution, and connection statistics. It also hydrates
missing profiles for popular users. The relevant pattern is again scoped
indexing plus measured relay health.

[nostrdb](http://git.jb55.com/nostrdb) is an embedded LMDB-backed local Nostr
database. Its relay-index work maintains note-to-relay indexes separately from
note ingestion, showing that a local client database can index both content and
where content was observed without a server.

### Protocol surfaces

- [NIP-65](https://nips.nostr.com/65) defines kind 10002 write/read relay
  lists. It recommends small lists and says clients should read an author’s
  events from that author’s write relays.
- [NIP-19](https://nips.nostr.com/19) allows `nprofile`/`nevent`/`naddr` to
  carry relay hints.
- [NIP-50](https://nips.nostr.com/50) defines optional free-text search. It is
  not required for a tag tunnel: NIP-01 already supports structured `#t` tag
  filters. NIP-50 becomes relevant only for free-text exploratory search.
- Hyfae already has kind 30002 topic→relay signals, trust-weighted by the
  reader’s graph. That is the right existing peer-exchange mechanism for
  tag routing.

## Design: local data atlas

The atlas is not a global indexer and not a mirror. It is a small local
database of routing evidence, activity, health, and outcomes.

### Existing durable facts to reuse

- **Author routes:** `node_relay_lists`.
- **Event routes:** `note_origins`.
- **Local content:** `notes`, `note_tags`.
- **Manual pins:** `relays`.

### New durable tables

#### 1. `tag_relay_activity`

One row per `(tag, relay)` observed locally.

```sql
CREATE TABLE IF NOT EXISTS tag_relay_activity (
    tag              TEXT    NOT NULL,
    relay_id         TEXT    NOT NULL,
    observation_count INTEGER NOT NULL DEFAULT 0,
    first_seen_at    INTEGER NOT NULL,
    last_seen_at     INTEGER NOT NULL,
    last_event_at    INTEGER,
    PRIMARY KEY (tag, relay_id)
);
```

Updated whenever a note carrying `tag` is observed from `relay_id`. The score
should combine count and recency, for example:

```text
score = observation_count * 2^(-age(last_seen_at) / half-life)
```

The half-life and top-K retention are implementation choices.

#### 2. `topic_signals`

Durable storage for kind 30002 topic→relay signals.

```sql
CREATE TABLE IF NOT EXISTS topic_signals (
    signaler   TEXT    NOT NULL,
    tag        TEXT    NOT NULL,
    relay_id   TEXT    NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (signaler, tag, relay_id)
);
```

A signal edition replaces the previous edition for `(signaler, tag)`, matching
the current in-memory behavior. At read time, the live trust graph weights the
signalers; a stale signal from a now-untrusted peer carries no weight.

#### 3. `relay_health`

Durable relay health and liveness.

```sql
CREATE TABLE IF NOT EXISTS relay_health (
    relay_id             TEXT    PRIMARY KEY,
    first_seen_at        INTEGER NOT NULL,
    last_seen_at         INTEGER NOT NULL,
    last_success_at      INTEGER,
    last_failure_at      INTEGER,
    success_count        INTEGER NOT NULL DEFAULT 0,
    failure_count        INTEGER NOT NULL DEFAULT 0,
    consecutive_failures INTEGER NOT NULL DEFAULT 0,
    latency_ewma_ms      INTEGER,
    last_error           TEXT
);
```

The atlas does not need to copy every in-memory health field. It should
persist the fields that survive a restart and influence planning.

#### 4. `retrieval_outcomes`

A bounded retry and result ledger.

```sql
CREATE TABLE IF NOT EXISTS retrieval_outcomes (
    scope            TEXT    NOT NULL,
    relay_id         TEXT    NOT NULL,
    outcome          TEXT    NOT NULL,
    attempts         INTEGER NOT NULL DEFAULT 0,
    last_attempt_at  INTEGER NOT NULL,
    next_retry_at    INTEGER,
    result_count     INTEGER,
    PRIMARY KEY (scope, relay_id)
);
```

`scope` is a canonical retrieval key:

- `tag:politics`
- `author:<pubkey>`
- `event:<id>`
- `search:<query-hash>`

`outcome` distinguishes:

- `ok`
- `empty`
- `timeout`
- `unreachable`
- `unsupported`
- `auth-required`

An `empty` result at one relay is not global absence. A timeout is not a
truth claim about the author or tag.

### Optional derived views

An `atlas_author_relays` view can union:

1. declared routes from `node_relay_lists`;
2. observed routes from `notes` joined to `note_origins`.

An `atlas_tag_relays` view can union:

1. `tag_relay_activity`;
2. currently trusted `topic_signals`.

No second convention for author or tag routing should be invented.

## Design: exploratory topic tunnels

A topic tunnel is a bounded, user-triggered retrieval for a tag, author,
event, or search scope.

### Opening `#politics`

1. **Render local data first.**
   The existing `post.feed` read returns held posts immediately.

2. **Resolve candidates from the atlas.**
   Candidate order:

   1. manually pinned relays;
   2. observed `tag_relay_activity`;
   3. trusted kind:30002 topic signals;
   4. graph-scoped coverage for followed authors who publish under the tag;
   5. a small discovery/index fallback only when the atlas has no candidates.

3. **Open a bounded tunnel.**
   - Use NIP-01 structured `#t` tag filters.
   - Query the top two or three candidates in parallel.
   - Keep total in-flight lookups bounded.
   - Use the existing one-page limit rather than asking for the relay’s whole
     history.
   - Set a per-relay deadline.
   - If the first candidates return nothing or fail, try the next bounded
     batch, subject to the retry cooldown.

4. **Ingest results through the normal event path.**
   A fetched event must go through the same Raw re-parse and module ingest
   path as a subscribed event, exactly as `widenThinLiteralTagFeed` already
   does. This keeps storage, tags, moderation, and feed behavior identical.

5. **Update the atlas.**
   On every result:
   - update `note_origins`;
   - increment `tag_relay_activity`;
   - update `relay_health`;
   - record the retrieval outcome.

6. **Keep stable contacts, not a hundred standing connections.**
   The persistent rendezvous set still covers followed authors and the tag
   sources the user actively reads. An exploratory tunnel uses short-lived
   connections through the shared bounded pool and releases them when idle.

7. **Older history is explicit.**
   The first tunnel loads a bounded recent page. Older history uses the
   existing Shelf/backfill path or an explicit “load more” action. The tunnel
   must not claim the relay’s complete tag archive.

### Failure states

The UI and API should report:

- local content shown;
- candidate relays consulted;
- pending lookups;
- partial success;
- empty at consulted sources;
- unreachable source;
- no known source;
- retry cooldown.

An empty result must not be reported as “the tag has no posts” or “the author
does not exist.”

## Peer exchange

### Existing mechanism to keep

Kind 30002 topic signals are already a signed, replaceable, trust-weighted
peer exchange for “this relay serves this tag well.” Persisting them makes the
atlas useful after restart.

### Optional availability hints for common follows

The user’s requirement includes notifying peers about new data from common
follows so they do not have to check many relays.

The existing `Have` event is request-scoped and must not be reused as a
general proactive notification. The existing `Referral` event names where an
author was last seen, but not a specific event or tag.

A possible future coordination kind is an **AtlasHint**:

- signed by the sender;
- ephemeral;
- rate-limited by the existing emission budget;
- carries author, optional event ID, optional tag, relay, and observation time;
- deduplicated by `(event or author, relay, sender)`;
- interpreted only as a routing hint, never as trust, endorsement, or proof of
  truth.

Before adding this kind, the following decisions are needed:

- whether common-follow notifications should be automatic or explicitly
  enabled;
- whether they carry only author/tag routes or also event IDs;
- whether they are relay-published or sent through direct peer sessions;
- how long they remain valid;
- whether they are bounded to common-follow authors only.

Privacy is currently postponed by the owner, but the scope still needs to be
bounded to avoid turning the hint into a firehose.

## Mobile-resource posture

- SQLite already exists; no new database engine is required.
- The atlas stores aggregates and small routing facts, not every event.
- Stable connections remain bounded by the existing convergence budget.
- Exploratory tunnels use short-lived, bounded queries through the shared pool.
- Topic activity and signal rows should have retention limits and top-K caps.
- Automatic background refresh should be event-driven plus a small periodic
  recovery check, not a full-history scan every convergence tick.
- No query should fan out to every known relay.

## Acceptance tests

1. **Restart survival.** Observe `#politics` activity on relay R, restart,
   open `#politics`; the app consults R before falling back to bootstrap.
2. **Topic signal persistence.** A trusted kind:30002 signal survives restart
   and is reweighted by the current trust graph.
3. **Target outside coverage.** A tag source outside the greedy-four graph
   plan is loaded through a topic tunnel even when WantList is unsupported.
4. **Bounded work.** Opening a tab never opens every known relay and never
   downloads a relay’s entire tag history.
5. **Outcome truth.** A dead relay and an empty-but-reachable relay produce
   distinguishable outcomes; neither reports the author or tag as globally
   absent.
6. **Stable contact preservation.** An exploratory tunnel does not evict a
   useful persistent connection while a replacement is unreachable.
7. **Ingest equivalence.** Fetched events land in storage exactly like
   subscribed events, including tags, moderation, and feed composition.
8. **Atlas size.** A long-running device’s atlas remains bounded under a
   documented retention policy.
9. **Peer exchange.** A peer’s kind:30002 signal or availability hint makes
   another client choose the right relay without scanning all candidates.

## Open decisions

1. Exact retention and half-life for `tag_relay_activity`.
2. Whether `topic_signals` should retain all trusted peers’ latest editions or
   only a bounded top set.
3. Topic-tunnel concurrency: two, three, or four candidates in parallel.
4. Whether opening a tab always forces a widen or only when the local tag feed
   is stale.
5. Whether to add a new AtlasHint kind now or rely on kind:30002 plus
   Want/Have/Referral until more evidence exists.
6. Whether background refresh should run for pinned/frequently opened tags
   only.
7. Whether free-text search should use NIP-50 relays or stay out of scope
   until tag tunnels are verified.

## Relationship to other tickets

- Issue 07 defines explicit targeted profile/history retrieval.
- This issue defines the shared local atlas and tag-tunnel machinery those
  retrievals should use.
- Ticket 06 remains the explicit Find-more-context pull wave; it should reuse
  atlas candidate ranking without changing its consent and orphan rules.
