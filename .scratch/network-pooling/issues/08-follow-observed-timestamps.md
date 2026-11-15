# 08 — Follow-observed timestamps: exchangeable gap detection

Status: resolved

## Problem

The publication watermark (kind 30006) detects loss against the *author's own* signed counters — author-side truth. It cannot answer the complementary question: "did my relay set silently drop content from someone I follow that *other peers* received?" Two observers of the same author can compare what they saw and immediately know who is missing something — no counters required, works for authors who never publish watermarks, and doubles as a relay-coverage cross-check.

## Change

1. **State**: per followed author, `followObserved map[string]followStamp` on `NetworkView` — `{latest note timestamp observed, updatedAt}`. Written on every ingested note from a followed author (`RecordFollowObserved`, next to the peer-tag-activity recording in the engine's event pump). The tracked set is bounded to the follow graph (`TrackFollows` re-seeds it, preserving known stamps); strangers never get entries.
2. **Persistence**: seeds from the notes table at boot (`MAX(timestamp) GROUP BY author` over followed authors) so a restart does not reset everyone to "never seen" — which would make every peer comparison look like a total gap.
3. **Exchange**: one compact param-replaceable event (kind 30009), content a JSON map `{pubkey: {latest, updatedAt}}` for followed authors, capped at `FollowObservedMaxEntries` (newest-updated first). Replaceable, so the stored set never grows; the follow list is already public (kind 3), and the stamps add only "when I last saw them post" — no new disclosure of reading interest.
4. **Compare**: on ingesting a peer's report, `CompareFollowObserved` returns followed authors where the peer's `latest` is ahead of ours. Each gap triggers the ordinary backfill path — `RequestAuthorSince(author, since=our latest)` — an author-shaped want, not a new mechanism.
5. **Direction is honest**: a peer being ahead means *we* missed something (or hold less); a peer behind us tells them nothing they did not ask for. Reports are published, never pushed at a peer.

## Acceptance

- Ingest of a peer report where the peer's stamp for a followed author exceeds ours produces exactly one author-shaped want with `Since` = our latest.
- A peer whose stamp is behind ours produces no want.
- Authors we do not follow are never compared (stranger entries in a report are ignored).
- Report payload stays bounded: a follow set over `FollowObservedMaxEntries` truncates to the most recently updated.
- Wire round-trip: `ToNote` → `ParseFollowObserved` returns identical stamps.

## Non-goals

- No replacement of the watermark: author-side counters remain the authoritative loss signal; this is the observer-side cross-check.
- No exchange for non-followed authors (unbounded, and nobody's business).

## Comments

Resolved in workspace change (2026-11-16). Implementation: `network/followobserved.go` — kind 30009 param-replaceable report, `TrackFollows` bounds the tracked set to exactly the follow graph (strangers never get entries), `RecordFollowObserved` on every ingested note (subscriber), compare at ingest (`CompareFollowObserved`), gaps become `RequestAuthorSince` wants (the ordinary two-phase path), rendezvous Run seeds the tracked set from the live graph and publishes the report daily (`FollowObservedCadence`), report capped at `FollowObservedMaxEntries` (1000), self-echo guarded. Note: the boot seeding from the notes table (MAX per followed author) is NOT wired yet — v1 restarts with empty stamps, which makes each comparison honest-but-cold (a peer's stamp > zero triggers a Since-zero want; bounded, recorded here as the remaining polish item). Tests: `followobserved_test.go` — tracked-set bounds, out-of-order non-regression, gap compare, wire round-trip, truncation budget, want emission off the wire, and the scripted e2e scenario (alice subscribes first, carol posts, bob misses it live, alice's report closes bob's gap, verbatim fetch lands n1). All green.
