# 03: What happens to ticket 14 (baseline moderation)?

Type: grilling

Status: resolved

Blocked by: none

## Question

Ticket 14 (baseline moderation) is unblocked (08 done) and genuinely unstarted
— every checkbox open, no `## Done`, no moderation module under
`backend/pkg/v3/modules/`, no flag query in the SQL. ADR 0022 already decided
the *design* (a single WoT-weighted kind:1985 flag, no relay-operator
authority), so again what's missing is the build, not the design.

Decide one of:

- keep it open and re-prioritise,
- close it (moderation deferred until there are users),
- or rule it out of lvp-implementation scope entirely.

Worth checking in passing whether ADR 0022's design is still the one you'd
build against, since a Who's-it-for decision is cheaper to revisit before code
lands than after.

## Answer

**Disposition (round 1):** keep open and queued — the user overrode the
recommended "park" with the stronger reading: ADR 0022's constraint (no
network-wide removal, no operator authority) is only *true* when a flag
mechanism exists to vindicate it, so it joins the queue rather than waits
outside it.

**Position (round 2):** end of the backend chain, before 17 Phase B remaining.
The queue out of this reconciliation is now **10 → 20 → 19 Group B → 14 →
17 Phase B remaining** — 14's friend-flagged surface lands while the post/wiki
UI is still being shaped, not reworked after.

**Mechanism (round 3):** flags stay on `kind:1985` per ADR 0022, disambiguated
from wiki endorsements by a label namespace rather than by value — three
namespaces, because the user widened flags beyond negative-only in round 4
("CW ... or some other neutral or even positive flags"). (Correction on
re-check: the premise that v3 wiki endorsements already consume 1985 was
wrong — grep shows no 1985 anywhere in v3; endorse/debunk counts are unbuilt
ticket 19 Group B work. The namespace decision stands regardless: 1985 is a
shared NIP-32 kind, and any future Hyfae label use needs the namespace
discipline just the same.)

- `ugc` — warnings (spam, harassment, misinformation, illegal)
- `annotation` — neutral, the CW refinement: `["L", "annotation"]` +
  `["l", "cw-violence", "annotation"]`, `cw-gore`, `cw-animal-abuse`,
  `cw-sexual`, `missing-source`, `outdated`, …
- `appreciation` — positive (well-sourced, good-faith)

Namespaces are the severity; consumers subscribe to the namespaces they render.
Modular per client — "depends on client which things they support."

**Vocabulary (round 5):** starter set, open extension. The protocol ships the
values above for interoperability, but any unknown `<value>` under a known
namespace is *valid* and rendered generically ("flagged: <value>") — a
community that needs `cw-self-harm` doesn't wait for a spec bump, and a
stranger's novel value is harmless because WoT does the filtering (matches
ADR 0010's accept-and-normalise posture).

ADR 0022 needs amending: it says "no mechanism-level category distinction,"
where this resolution deliberately introduces three namespaces as the
mechanism-level distinction flags carry. Ticket 14's own checkbox list gets
the namespaced-shape and open-vocabulary criteria added, since both change
what "done" means for it.

