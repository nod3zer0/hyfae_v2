# Every post must carry at least one tag

Date: 2026-10-19
Status: accepted

## Context

Tags are load-bearing in this architecture. The tag feed *is* the
discovery surface; moderation tallies aggregate per namespace over
tagged content; community tags (ticket 02 of the transparency spec)
and the label machinery hang off tags; trust-relevant pool selection
starts from tag scopes. An untagged post participates in none of it —
it sits in the follow feed on pure recency while being invisible to
every judgment surface the trust system has. That is free-riding:
maximum feed exposure, zero accountability surface.

The sim runs made the abstract concrete: seeded scenario posts arrive
with tags (the topic registry validates them), and everything the
personas produce without tags is exactly the content the metrics
machinery then struggles to attribute — perspective retention and
disinfo reach are both measured **per topic**, which means per tag.

The user's product decision, 2026-10-19: *"every post has to have at
least one tag. That will be enforced in the real app also."*

## Decision

`post.create` rejects a request whose tag set is empty **after
normalization** — trim, lowercase, dedupe, drop empties; if nothing
survives, the create fails with `post: at least one tag is required`.
Checked post-normalization deliberately: a request whose only "tag" is
whitespace is a tagless request, and the gate must look at the same
bytes that will actually ride the event.

The gate lives in `handleCreate` — the single choke point for locally
authored kind:1 (editions and mention-posts ride the same handler, so
they carry tags too). It is a contract on **our** publishing path:

- **Ingest is untouched.** Remote nodes are not bound by our gate; an
  untagged kind:1 from the network is stored and surfaced exactly as
  ticket 25's flip of the drop-untagged rule established. The gate
  narrows what this node emits, never what it can read — the
  compatibility posture the whole wire layer keeps.
- Comments, DMs, wiki edits: not posts, not affected.

## Consequences

**The client always sends a tag.** The composer's flow must make tag
choice part of posting (pick or type at least one); the API client
getting the error gets an actionable message, not a mystery. This is
the visible cost, and the product accepted it.

**The simulation rescues instead of failing.** An LLM that forgets
tags would otherwise burn a turn on an engine error every lapse, so
the harness keeps its layered posture (hyfsim `forcing.go`): the
prompt states the requirement, the brain retries once on a tagless
`post.create`, and a still-tagless post gets the content-free
`"general"` fallback label — never a fabricated topical claim — with
the rescue marked in the event log (`{"harness":"add-tag"}`). A
comment reshaped into a post by the forcing clock carries its tags or
the fallback.

**Old "untagged post" fixtures are converted, not deleted.** The
filterless-feed test never was about untagged posts (it is about the
request shape) and was renamed accordingly; the untagged-ingest test
now injects an externally signed untagged event over the fake wire —
the only way an untagged post can exist in this system anymore, and
the exact case the compatibility posture covers.

**Discovery quality improves measurably.** Every post in the feed is
now attributable to at least one topic, which is what per-topic
metrics — in the sim and in the hidden-content surfaces — always
assumed.
