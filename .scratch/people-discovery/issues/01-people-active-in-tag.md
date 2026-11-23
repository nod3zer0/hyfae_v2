# 01: People active in tag — candidate sources, ranking, surface

Type: task

Status: done 2026-11-13
<!-- The durable atlas dependency (network-resilience/02) landed first;
     its peer-kind rows are what this ticket's writers filled. -->

Blocked by: none

## Question

Which observed activity makes someone "active in tag X", how are
candidates ranked, and where does the user meet the list? See
`../spec.md` for constraints (viewer-local, no firehose, no
trust-from-service on the display path).

## Settled in the 2026-11-12 grilling session

1. **Signal weighting — Have-answers above posting.** Serving is the
   network's scarcest, most honest cooperation signal: anyone can
   post into a tag; only a peer holding content answers a want. Decay
   by recency with one half-life constant (no per-signal tuning).
   The visible reward for cooperation is attention, pre-WoT.
2. **Surface — people section atop a cold tag feed, plus "also
   active here" rows on tag screens.** The cold tag feed is where the
   need bites: an empty tag with a visible community converts "dead
   tag" into "follow these people." Profile-screen "active in" lists
   are deferred (they answer a browsing question, not a discovery
   one).
3. **Candidate distance — both strangers and follows-of-follows,
   ranked, no hard cutoff.** WoT distance as the prior, activity as
   the multiplier: a followed peer active in the tag tops the list; a
   two-hop peer with heavy activity outranks a distant stranger with
   one post. A hard cutoff would repeat the ADR 0046 mistake — a
   filter at the address book cannot be relaxed when load drops, a
   ranking can.
4. **Cold start — the honest empty state** ("no one known here yet —
   try widening"), same posture as `no-known-source`. No candidates
   fabricated from thin evidence; the durable tag-activity work
   (`.scratch/network-resilience/issues/02`) is what makes real
   evidence exist soon after.

## Candidate sources

## Settled in round 2 (2026-11-12)

- **Decay half-life constant lives in `pkg/v3/network/budgets.go`** —
  the house rule (one symbol and the test that reads it), and it
  will interact with tag-activity/relay routing scoring, where two
  constant homes would drift invisibly.
- **Evidence persists in the same durable atlas
  network-resilience/02 builds**, as (tag, peer) rows beside its
  (tag, relay) rows: one durability mechanism, two readers (routing
  and people), never two sources of truth.


## Done (2026-11-13)

Every settled decision from both grilling rounds, implemented:

- **Evidence writers**: the event pump records (tag, author) for every
  delivered tagged note — the posting half (`NetworkView.RecordPeerTagActivity`);
  the backfill records (tag, answering-peer) when one of this node's
  tag-shaped wants hears a Have (`Backfill.SetPeerServeRecorder` →
  `RecordPeerServe`, want tags carried in ticket 11's `wantTrack`) —
  the serving half, the scarcer cooperation signal. Both ride ticket
  02's write-behind: healer-minute flush into `tag_activity` rows of
  kind `peer` and `peer-serve`.
- **Ranking** (`rendezvous.people.activeInTag`): score =
  (posts + PeopleServeWeight×serves) × 2^(−age/PeopleActivityHalfLife)
  × (1 + positive WoT mass), one half-life (7d, matching the freshness
  floors) and one serve multiplier (5), both in `budgets.go` per the
  settled constant home. Self excluded; distrust is not an exclusion —
  no positive mass ranks as unknown, the feed's own trust machinery
  finishes the job; no hard distance cutoff — the prior multiplies.
- **Surface**: `TagPeopleHeader` atop the tag slice's feed (below the
  tag rail, above the backfill bar) — a horizontal people row (shared
  `AvatarWidget`, tap opens the profile), or the honest empty line
  "No one known here yet — try widening" (en + cs). Quiet on
  loading/error: the section arrives or it does not.
- **Cold start**: the backend never fabricates candidates; an unknown
  tag returns an empty list and the UI says so.

Verification: `TestPeopleInTag_RanksServesDecayAndPrior` (serve
outranks post, three half-lives sink an equal poster, the trusted
prior lifts an equal-activity unknown above, self and other-tag
evidence excluded, serve flag named) and
`TestPeopleInTag_UnknownTagIsHonestEmpty`; the widget pair pumps the
real `TwitterFeedScreen` — the people row renders with names, the
unknown tag renders the honest line, and the cold-start empty state
below still works (regression guarded by the existing teaser test).
Full backend suite, wasmtest, API-doc freshness gates green.

Out of scope stays out: the profile-screen "active in" list (deferred,
round 1's decision — it answers a browsing question, not a discovery
one).

## Live bug (2026-11-22, owner report): the answer lands, the UI never shows it

Searcher's flow worked to the delivery hop: want answered (Have with
the kind-0 ids), fetch issued and served — and the profile still never
appeared, even after reload and re-search.

**Root cause**: the fetch handshake delivers the originals as a
verbatim relay publish (`FulfillOn` → `conn.Publish`), and the
requester's live pump carries a since watermark (`marks.control()`)
— a profile's ORIGINAL kind-0 predates the session, so the relay's
since filter drops the delivered event and it never ingests. The
established pattern for old-kind-0 retrieval is the recent-mode query
(profile.fetch, relay-list backfill) — the publish-based delivery
cannot serve it.

**Fix**: the Have is now self-describing for name-search answers —
`Query` (the ask) and `Authors` (the kind-0 authors behind the ids).
The requester's `RecordHave` fires the new
`SetNameSearchProfileFetcher` hook, wired in startBackfill to the
profile module's recent-mode metadata query (`profile.fetch`'s shape
via the engine dispatch), whose results ingest into the nodes table
the searcher's re-query reads. The fetch handshake stays as the
fallback for peers that predate the Authors field (their Haves answer
with ids only, subject to the watermark limit as before).
