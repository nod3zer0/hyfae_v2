# 08: Trust-weighted flagging — storage exists; tally, shared label code, and the unused `appreciation` namespace do not

Type: grilling
Status: absorbed
Blocked by: 02

LVP ticket 14 shipped the storage half: the moderation module persists
kind:1985 NIP-32 labels in `post_labels` with namespaces closed
(ugc/annotation/appreciation) and values open — and the fact review found
`appreciation` has zero call sites and the module has zero module-level
tests. Product-vision asks for flags-from-trusted-people applying by
default, stranger-flags as votes, and shared label-construction code (the
same kind:1985 pattern has been hand-rolled by wiki endorse/debunk and
twitter tag-repair already).

## Round (claim after 02 lands — the tally reads the same per-tag trust
machinery the refinement tier settles)

❓ **Q1** - **tally rule and per-namespace effect**: trusted flaggers apply
by default; strangers surface as votes. "Apply" needs a per-namespace
rule: spam → hidden-behind-reveal; NSFW → blurred; off-topic → demoted-
in-rank only. And the undo: does my ignoring a friend's flag write
anything (a negative signal event) or stay client-local?

➡️ Recommendation: **namespace-specific effect + undo recorded twice**:
client-local preference immediately, AND a first-class negative-flag
signal event, because persistently ignoring a trusted flagger is itself
evidence about the flagger's judgment the per-tag walk could one day
consume. Threshold: a single trusted flagger suffices to default-apply —
cheap, reversible, and exactly the "filter from people you trust"
semantics — while stranger votes only change ordering, never visibility.

❓ **Q2** - **shared label code: extraction scope**: three hand-rolled
kind:1985 constructions exist today (wiki endorse/debunk, tag-repair,
moderation). Options: (a) a `pkg/v3/labels` package with NewLabel/Parse,
call sites migrate as touched; (b) also generalize the label table's
target (today post-shaped) to coordinates for profile/listing/article
targets. (b) is where market-trust's listings-as-label-targets question
lands; scope-ahead is how shared-code efforts drown, scope-behind is how
the rework doubles.

➡️ Recommendation: **(a) plus the one-column table widening** (target-
kind alongside target-id — one migration) because the market-trust line
already names listings as the next target kind; full coordinate-
generalization waits for its first consumer.

❓ **Q3** - **the `appreciation` namespace: keep and wire, or remove**:
it exists in the CHECK constraint with no writer and no reader. As
designed (per the ticket-14 notes) it was presumably the "this is good"
positive label — a role the *rating* system already occupies (quality
axis exists, per-tag, propagated). Two positive-signal systems create a
where-does-my-praise-go question with no good answer.

➡️ Recommendation: **remove** the namespace at the shared-code extraction
(issue's Q2 work) unless a concrete consumer appears first; ratings are
the positive signal, labels are the negative signal, and keeping that
split clean is worth more than a hypothetical differentiated praise-
vocabulary nobody has asked for. If removal turns out to break a hidden
reader, that's evidence of a consumer — restore and name it.

## Open questions (recorded)

- Counter-flagging (dispute-of-a-flag) shares shape with the Edge
  projection of 02/03's CITES questions; resolve together or explicitly
  sequence.
- Relay-side label filtering (kind:1985 relays already support) vs pure
  client-side application: a network-layer behavior question, parked.

## Answer

**Absorbed by main-functions-readiness** (2026-09-29): re-charted
(drafted recommendations carried as input, not decisions) as
`.scratch/main-functions-readiness/issues/02-trust-weighted-flagging-and-vote-tally.md` — the missing vote-tally tier is ship-blocking for test users. Resolve it there.
