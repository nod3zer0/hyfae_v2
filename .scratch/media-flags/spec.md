# Media flags — verdicts that travel with the object

Status: spec draft awaiting user confirmation. Grown out of the
2026-10-17 grilling ("same objects shared by different people");
object ratings + search-by-object were split off to backlog
(`.scratch/object-ratings/backlog.md`) — this effort is the flags
half, the part the user called "simple and powerful."

## The problem

The same images, videos, memes, and links are shared by different
people. Today every moderation verdict is pinned to a note (e-target)
or a person (p-target) — flagging a post's nsfw image flags that one
share; the same image re-hosted by the next sharer arrives clean. A
verdict on the object itself must travel with the object.

## Settled design (every branch of the grilling tree)

### Wire form: kind:1985 with an x-tag target

A media label is a NIP-32 kind:1985 whose target tag is `x` — the
sha256 of the media, the same field name imeta (NIP-92) already uses
for the hash. Third target branch beside e/p in the existing labels
Build/Parse; the both-targets resolution rule becomes a three-way
last-wins (post-target still wins over p; x is resolved the same
way — exactly one ingest branch fires per event, one event is one
label about one target). No new kind: nothing in the grammar a
kind:1985 consumer can't already parse.

Storage: `media_labels` beside `post_labels`/`person_labels`, latest
per (hash, labeler, namespace, value) with the created_at stale-
replay guard — the same no-FK backfill reasoning as both siblings.

### Enforcement: render-time, per-attachment, community-driven

A media flag acts at render time per attachment — the post card
consults the flag store per media hash (the frontend already receives
`Media[]` on every note) and blurs/labels just that attachment, even
inside an otherwise fine post. The trusted/untrusted split is the
same machinery as person flags: own labels trusted outright, per-
labeler engine score, split at flagThreshold. No save-time gate —
this is community-driven moderation: people who trust others'
judgement receive their flags weighted by that trust; nothing acts
before the trust question is asked.

No tally tiers in v1 (the block-and-report round-2 decision
person labels took): a media verdict is a signal the reader weighs.

### Flag vocabulary: cw-*, nsfw, spam

Content warnings describe content, and media IS content — the exact
inverse of the person-label exclusion. spam-on-a-hash across sharers
is the genuinely new cross-network signal. off-topic stays out
(feed-placement concept — see Automation for its own path),
appreciation stays out (that is the ratings backlog's slider).

### Report UI: the three-checkbox sheet

The `...` menu's report flow shows three checkboxes —
**[ ] author [ ] post [ ] media** — and one submit files any
combination: one kind:1985 event PER checked target (author → p,
post → e, media → x), each an independent, separately-ingested
verdict; the combined submit is purely a UI convenience (a
moderation act may legitimately object to the person, the post, and
the image at once — deliberately different from the one-tap-one-
verdict rule the ratings round set for quality verdicts).

Multi-attachment posts: when "media" is checked and the post carries
more than one imeta attachment, the sheet expands to a per-attachment
picker (thumbnail checkboxes) — the targets are picked, not assumed.
Single-attachment posts flag that one attachment directly.

### Automation: the namespace decides the acting effect

Trusted flags (only trusted — untrusted never act, they render as
badges) automate by namespace:
- **cw-\* / nsfw** → render effects only (per-attachment blur + chip)
- **spam / off-topic** → feed exclusion: posts carrying a
  trusted-flagged hash are excluded from TAG FEEDS only (the
  meme-spam-floods-a-tag case); the author's profile and
  deliberately-opened threads still render, the same
  deliberately-open principle every other verdict follows
- **suggested-tag values** (a new value form, e.g. a tag-repair
  namespace or value convention) → auto-tagging: posts carrying the
  hash surface the suggested tag (community-driven tag repair)

No auto-mute of sharers in v1: punishing people from object verdicts
is the trust-laundering problem in reverse.

### Surfaces in v1

Post imeta media only (hash-keyed, already parsed and carried in the
note's stored raw form). Bare-URL objects, wiki media, DM media are
follow-ups; the URL extractor does not exist yet.

## Ticketing

Two tickets under `.scratch/media-flags/issues/` (user-approved):
1. **Flags vertical**: x-target Build/Parse, `media_labels` storage,
   moderation ops (flagMedia/mediaFlags or the label-op extension),
   ingest routing, per-attachment render, the three-checkbox report
   sheet with per-attachment picking.
2. **Automation**: trusted-flag feed exclusion in tag feeds and the
   suggested-tag surfacing — rides on the flag store existing; spec
   records the design now so the storage shape needs no rework
   (a suggested-tag flag stores its tag in the value; the namespace
   decides the effect, so no schema change is needed later).

## What this is not

- Not object ratings: no quality slider, no per-object quality
  aggregate, no search-by-object — backlog, may implement in future.
- Not a save-time gate: no hash is refused storage; enforcement is
  render-time and trust-weighted.
- Not platform moderation: no auto-punishment of sharers, no global
  takedowns — a flag only acts for readers whose trust graph accepts
  the flagger.

## Open decisions recorded, none blocking

- The suggested-tag value form (namespace vs value convention) is
  left to ticket 2's design pass; the spec only fixes that the value
  carries the tag and the namespace decides the effect.
- Whether the report sheet's media checkbox also offers cw (a
  content warning as a report) or cw lives only in the attachment
  viewer's own action — ticket 1's UI pass.
