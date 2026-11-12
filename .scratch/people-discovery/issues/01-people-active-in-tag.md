# 01: People active in tag — candidate sources, ranking, surface

Type: task

Status: open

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

- Posts and comments carrying the tag (kind 1/1111, `t` tag).
- Wiki edits to articles tagged X (kind 8818 revisions).
- Want-list `Have` answers for tag-shaped wants — observable
  cooperation, weighted highest.
- Kind-0 profiles of authors surfaced by the above.

## Still open (round 2 of the grilling)

- Ranking formula details: where the decay half-life constant lives
  (`budgets.go` convention vs a new named constant home), and whether
  the activity evidence cache persists in the same durable atlas
  network-resilience/02 builds for relay routing or a separate table.
