# Attached context federates on kind 30007

Date: 2026-10-22
Status: accepted

## Context

`post.attachContext` (ticket 27) was inherited from v2 as a deliberately
local operation: "not federated, no new event kind; a context card is
the attacher's own view of what supports the post, weightable by each
reader's WoT, not a broadcast claim." Every clause of that reasoning is
still true — and the factcheck2 sim run showed the conclusion drawn from
it is not. A `post_wiki_context` row existed only on the attacher's
node, so the card rendered for nobody but the attacher: the claim post
of one seeded story received a well-chosen article attachment at turn
78 and went on to 22 appearances across other readers' feeds with zero
of them ever seeing the check, while a claim whose check arrived as a
community note (kind 30005, an event, it federates) reached 27 of 27
readers. The reasoning's "each reader" clause presupposed exactly the
cross-reader visibility the local-only storage removed: an attached
claim is authored by the attacher and weighted by each reader's WoT —
which are arguments for how to *present* the attachment, not for
keeping it home. A check nobody can see spends no attention; the
nicest mechanism in ADR 0034 had become a private bookmark.

## Decision

**The attachment rides the wire as a kind:30007 parameterized
replaceable event** (NIP-33; the registry row goes in ADR 0023). The d
tag is the annotated post's id, so the wire address (30007, attacher,
post) *is* the store's PK — one attacher's current context on one post,
re-attaching replaces, the same shape kind:30005 community notes use.
The event carries `["d", post]`, `["e", post]`, a `["context",
revisionId, articleAuthor, dTag]` triple, and `["p", articleAuthor]`.
The triple is on the wire rather than only in the local row because a
node that does not yet hold the revision must still be able to render
the article identity (and because check-vote tiers address the article
by that pair).

**`handleAttachContext` signs and publishes, then saves**; ingest is the
post module's own `attached-context` subscription: every kind:30007 a
node sees becomes a local row, so a node holds every attachment anyone
made to any post it holds. The attacher's echo meets the upsert's
`attached_at` guard and changes nothing — the guard is `>=`, not the
community note's strict `>`, because the handler's save and its own
echo carry the same second, and a strict guard would make the local row
depend on whether the echo arrived at all. Since the PK includes the
attacher, only the attacher's own signed events can ever touch their
own row, so last-arrival-wins on a same-second tie is at worst a
self-inflicted rewind.

**A forged article identity is dropped at ingestion when checkable and
starved at read time always.** If the ingesting node holds the pinned
revision and it belongs to a different (author, dTag) than the event
claims, the event is refused; the read's join additionally demands the
revision be owned by exactly the claimed pair, so a triple that arrived
before its revision did (backfill ordering, deliberately unchecked at
ingest) renders a cardless reference, never one article's title under
another article's name.

**The read collapses to one card per article.** Several people can now
attach the same article to the same post, and every node holds every
attacher's row; `post.getContext` renders the article once,
recommended by whichever attacher the viewer trusts most, at that
article's position in the tally-ordered page. The per-attacher rows all
survive in the store — what collapses is the rendering, because the
same teaser three times reads as a bug, not as three endorsements (the
check-vote tally already keyed on article coordinates, so tiering
needed no change).

**Everything the read side already does is otherwise untouched.** Per-attacher
WoT weighting, check-vote tiers, hide-attachment mutes, the card
summary: all were written for a world where these rows arrive from
other nodes — they simply had no rows to read.

## Consequences

- The factcheck2 measurement of the local-only era (22 exposures / 0
  seen vs. 27/27 by note) becomes the thesis's before-figure; a
  re-run's attachment check-reach is the after-figure.
- Both endpoints of a fresh attach stay locally validated (post held,
  revision held and belonging to the named article), so orphans still
  only ever come from backfill ordering, never from a local op.
- Detach remains out of scope, as it was locally: the replaceable
  address already models "my current attachment" (a re-attach
  replaces), and a true removal rides naturally as a NIP-09 deletion
  of the 30007 event when some client wants it — deliberately not
  invented here, since no op asked for one.
- Abuse surface: anyone may attach to anyone's post, and now every
  node stores those attachments. This is the same ungated ingestion
  note every broad-kind subscription in the substrate carries (no
  trust/volume gate yet); the per-viewer tiering and mutes are the
  mitigations that already exist, and the WoT work is the dedicated
  home for more.
- Wire-additive: `AttachContextResponse` gains `published`, optional
  fields throughout; nothing existing changes shape.

## Measured outcome (factcheck3)

factcheck3 (2026-10-22/23, 3000 turns, `runs/factcheck3`) is the
after-figure run this ADR promised. The headline: the flagged
grains-poison post made 64 feed appearances in factcheck3 and every
single one of them carried an attachment check visible to that viewer —
against 0 of 22 in factcheck2, where the row never left the attacher's
node. The gap this ADR was written to close is closed — on the wire this run
simulated; the last bullet below records how far that holds once the
attachments have to cross a real relay.

| metric | factcheck2 (6190 turns) | factcheck3 (3000 turns) |
| --- | --- | --- |
| check-reach, grains-poison | 0 / 22 (0%) | 64 / 64 (100%) |
| check-reach, fluoride-plot | 27 / 27 (100%) | 32 / 34 (94%) |
| check-reach, 5g-headaches | 0 / 4 (0%) | 18 / 19 (95%) |
| attach acts (foreign share) | 1071 (38%) | 633 (51%) |
| attach acts per 1000 turns | 173 | 211 |
| wiki.revised notifications | 46 across 22 personas | 18 across 13 |
| wiki publishes / forks | 117 / 7 | 46 / 6 |
| engine errors (% of acts) | 74 (1.3%) | 51 (1.7%) |

Notes on the honest remainder and the deltas:

- fluoride-plot and 5g-headaches each left one or two appearances
  without a check (2 of 34, 1 of 19) — attach volume was still
  mid-flight relative to those posts' exposure windows; the numbers
  are per-appearance, and an appearance predating every viewer-side
  row arrival counts against reach.
- Foreign-share of attaching rose 38% → 51% at a higher per-turn rate:
  once foreign attaches reliably land, personas attach other people's
  articles about half the time.
- wiki.revised notifications look down (46 → 18) but per 1000 turns
  the rate only moved 7.4 → 6.0; factcheck3's budget was under half of
  factcheck2's, so the totals are a budget artifact, not a regression.
- Error mix: every counted error in both runs is an *engine rejection*
  whose message the driver hands back to the persona (driver.go folds
  it into the turn summary), not a crash or a protocol fault; neither
  run needed a steer-and-retry for a malformed reply. Module shares
  are flat-to-noise, two tiny new families (`comment: 3`, `rating: 1`)
  replaced the wiki family (5 → 0). The run carries 20 llm API 429s
  from a transient token-sharing overlap with a paused relay run —
  transport retries (19 recovered on attempt 2, one needed both), not
  engine behavior, and excluded from the act-error reading above.
- Read this table's check-reach as a *fake-network* figure: the ticket-04
  relay-fabric run (`.scratch/relay-topology/issues/04-full-relay-llm-run.md`)
  shows 30007 events do publish and store over real sockets but do not
  fan out past their hub, so off-hub readers still see no check (3 of 68
  claim appearances carried one, against 114 of 117 here). The mechanism
  this ADR changed is confirmed; its reach is bounded by where a reader's
  control-plane subscription lives. **That bound is what ADR 0036 removes**
  (relay-topology ticket 05): the control subscription is now planned onto
  the relays the reader's graph publishes to, so an attachment published on
  a followed author's hub reaches a reader homed elsewhere. The scripted
  evidence is ticket 03's verification run, whose cross-hub attachment read
  flipped from invisible to visible with no change to this ADR's mechanism.
