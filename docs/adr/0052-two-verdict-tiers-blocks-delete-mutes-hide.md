# Two verdict tiers: blocks delete, mutes hide — crossed with person and tag scopes

Date: 2026-11-21
Status: accepted

## Context

The block-and-report surface offered exactly two verdicts at opposite
ends of the cross product: the tag block (ADR 0027's wayfinder ticket
03 — purge plus ingest gate, a store verdict) and the person mute
(ADR 0045's block-and-report ticket 01 — a local reading choice,
forward-looking only). The post's "..." menu had no block or mute at
all, and the user's spec asks for the full cross: block {person, tag,
tag-from-person}, mute {person, tag, tag-from-person}, with a
placeholder card and an undo where the hidden post used to render.

The two existing verdicts are deliberately different promises, and the
cross must not blur them:

- a **block** is about storage — what this device holds and accepts;
- a **mute** is about reading — what this device shows the reader.

## Decision

Every verdict is (tier, scope). The tier is `block` (store) or `mute`
(reading). The scope is `person`, `tag`, or the cross `(author, tag)`.

- **block(person)** — `blocked_authors`: the ingest gate refuses every
  arrival by the author (own content excepted) and the op purges what
  is already held, tombstoning each deleted note. Lossy on reversal.
- **block(tag)** — `blocked_tags` (unchanged, wayfinder ticket 03).
- **block(author, tag)** — `author_tag_verdicts` with verdict
  `'block'`: the gate refuses only that author's notes carrying that
  tag; the op purges that author's held notes carrying it.
- **mute(person)** — `blocked_people` (unchanged, ticket 01).
- **mute(tag)** — `muted_tags`: arrivals refused without a tombstone,
  held rows stay stored and the read paths exclude them, nothing is
  purged, and an unmute is not lossy.
- **mute(author, tag)** — `author_tag_verdicts` with verdict `'mute'`:
  the reading tier scoped to the cross.

Tier precedence is fixed wherever two verdicts could fire on one note:
the store tier wins the tombstone (tag block, then author-tag block,
then author block), then the mute tier refuses without one (person
mute, tag mute, author-tag mute). A note is tombstoned in exactly one
of the two tombstone tables; the rescue-dialog read spans both.

The explicit fetch (`SaveIgnoringBlock`) skips topic-scoped verdicts
(tag block, tag mute) and keeps person-scoped ones — one named note the
reader asked to see outranks a topic, never a person.

Placeholder honesty: a verdict the reader just took replaces its post
with a card naming what happened, with the undo that reverses exactly
that verdict; pre-existing hidden rows render from the feed response's
`hidden.entries` (id, reason, tag, author) rather than vanishing into a
count.

## Consequences

- The block/mute sheet writes through four repositories; the undo maps
  a descriptor back to exactly the provider that took the verdict.
- A mute that quietly deleted history would be a block wearing a
  mute's label — the split exists so that cannot happen, at the cost of
  two rows in `author_tag_verdicts` when a mute is later upgraded.
- Blocks are strictly local (like every verdict here); a decentralized
  block cannot stop the other side from seeing you, only this device
  from holding or showing them.
