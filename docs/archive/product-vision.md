# Hyfae — Product Vision (historical)

> **Historical design study.** The wiki/fact-check escalation system and the
> market/bazaar modules described here were retired. This is not a current
> architecture guide or implementation roadmap. For the current scope, see
> [`../../VISION.md`](../../VISION.md), [`../architecture.md`](../architecture.md), and
> [`../using.md`](../using.md). The discussion below is retained only to explain
> the design decisions that led to the current feed, comments, and trust model.

## Goal

A distributed social network that helps people connect and think together — a
"distributed intelligence" layer, not just another feed. The core problem it
solves: on most platforms, debates repeat endlessly because conclusions never
persist. Someone spends an hour rebutting a bad claim; six months later a
different person makes the same claim to a different audience, with no memory
of the prior argument ever existing. The network's job is to make that
argument cumulative even though the conversation itself is ephemeral.

## Core Workflow: three surfaces, one content graph

The network is not a single feed. It's three surfaces over the same
underlying content, connected by manual, social escalation — never an
automated pipeline.

### 1. Idea space (Twitter-like)

Low-friction, real-time, disposable. This is where people post what they
like, what they're doing, and what they think. Two content shapes live here
and are treated differently:

- **Contestable claims** — news, research, opinions with a truth value (e.g.
  "exclusive research: ban social media in schools"). These invite scrutiny.
- **Experiential/lifestyle posts** — festival photos, "I was there," day-to-day
  presence content. No claim to scrutinize, no debate machinery involved.
  This is what keeps the network feeling approachable and social rather than
  like a permanent tribunal.

### 2. Refinement (debate)

When a contestable claim gets contentious, someone forks it into a
structured debate: for/against, sources, counter-evidence. This is entered
manually — a thread doesn't auto-escalate just because it's popular.

### 3. Wiki (federated, NIP-54, `pkg/v3/modules/wiki`)

The persistence layer — the network's memory. Two distinct on-ramps, not one
linear pipeline:

- **Argument path**: a refined debate gets written up as a wiki article
  (e.g. "Do school social-media bans work?") that keeps accumulating as new
  evidence lands, rather than dying with the thread.
- **Reference path**: a useful fact or tip inside a casual post — a festival
  tip about a shorter entrance line, a history note — gets clipped directly
  into a living reference article (guides/tips/history). No debate
  prerequisite. This makes the wiki a natural byproduct of ordinary posting,
  not just a debate-club artifact.

## Web of Trust's role: filter, never gate

WoT scores (`pkg/v3/wot`, see WoT integration plan) exist to reduce noise
and surface people worth listening to within a tier — e.g. ranking replies
from people you trust on education research higher in a debate about school
policy. WoT does **not** decide whether content is allowed to move between
tiers. Every escalation — idea → refinement, refinement → wiki, post → wiki
clip — is a deliberate human action. Automating escalation was explicitly
rejected: it turns a feed people scroll into a workflow tool people manage,
and kills the real-time feel that makes idea space worth using in the first
place.

## Trust as portable infrastructure (commerce & work)

The wiki + WoT combination is not just a knowledge/debate feature — it's the
core infrastructure pillar the rest of the network's economic layer (`market`,
`bazaar`) should be built on, not a separate concern bolted alongside it. A
shop's track record or a freelancer's work history is the same primitive as a
wiki article: an entity with a trust-scored history that accumulates
endorsements, disputes, and evidence over time, moderated the same
filter-not-gate way as any other content. This is what lets someone start a
small business or take on work already carrying trust — their reputation
was built through ordinary participation in the network (debates settled,
tips contributed, endorsements earned), and that capital transfers into a
commercial context instead of starting from zero the way it does on
centralized platforms (new Amazon seller, new Upwork freelancer).

**Implication for existing code**: `market`/`bazaar` currently display trust
as an ad hoc, hardcoded label (`market_home_screen.dart`'s `trustLabel`/
`trusted` bool) disconnected from the real WoT/wiki engine. That's backwards
relative to this pillar — commerce trust should be the *same* engine as
debate trust, surfaced through the same primitives, not a separate fake
signal.

**Open question this raises**: is one global WoT score enough once trust is
load-bearing for money and work? Being trustworthy in a policy debate doesn't
imply being a reliable seller or contractor. This likely argues for
context/topic-scoped trust (debate-trust, commerce-trust, delivery-trust)
rather than one number that follows a person everywhere — consistent with
the existing but not-yet-committed-to "Trust Compass" multi-axis reputation
concept (see `OVERVIEW.md`). Not resolved; flagged for the WoT integration
plan.

## Content-centric, ephemeral relay infrastructure

Nostr's default model treats relays as a durable, user-owned part of identity
— your relay list (NIP-65) is part of who you are and how people find you.
Hyfae inverts that: the durable part of the network is the WoT graph and the
wiki, never any given relay. Relays should be disposable plumbing — fast
where a conversation is currently happening, forgettable everywhere else.
Two concrete goals follow:

**Thread-scoped relay convergence.** The v3 rendezvous module's existing
coverage selection (`pkg/v3/modules/rendezvous`; the pre-v3
`pkg/rendezvous/selector.go` it re-implements was retired — ADR 0040)
already does trust-agnostic convergence — a greedy set-cover
picks up to 4 relays that best cover a user's *follow list*, re-evaluated on
a timer. That's the right primitive aimed at the wrong unit. When a specific
thread — a refinement-tier debate especially — starts getting active, its
actual participants (not just "my follows" in general) should converge onto
a small, shared relay set scoped to that thread, so replies land fast and
everyone knows where the live conversation is without needing broad relay
lists. This is a new selection mode alongside the existing per-user one, not
a replacement — extend the connection manager's existing role system (ConnectionManager; the retired p2p/relay stack it replaced is deleted)
(`inbox|outbox|general|topic`) with a `thread` role, and adapt the greedy
set-cover to run against "who's currently replying to event X."

**Self-healing on relay loss.** If a thread's relays disappear or wipe their
data mid-conversation, nothing should be lost and no human should have to
notice and manually recover. The pieces already exist for a different
reason: clients keep their own local copy of everything they've seen, and
the P2P route-gossip protocol (`pkg/v3/network/p2p/swarm/routing.go`,
`/hyfae/route/1.0.0`; the pre-v3 `wantlist.go` it subsumes was retired —
ADR 0040) already backfills missing content between peers. Relay death should
just be another trigger for the same two mechanisms already built —
re-run thread-relay selection to pick a fresh set, then use wantlist gossip
(inverted: push rather than pull) to reseed the new relays from whichever
participants still have the thread cached locally. Nothing new needs
inventing mechanically; what's actually missing is the trigger itself — no
code anywhere today detects relay data loss or fires recovery. **Open
design question, not yet resolved**: how a client *detects* that a relay
erased data (repeated EOSE with none of the previously-seen event IDs? an
explicit signal?) needs its own design pass before this is buildable.

## Trust-weighted flagging (spam, NSFW, moderation)

The kind-1985 NIP-32 label pattern used for wiki endorse/debunk (`pkg/v3/modules/wiki`,
namespace `hyfae/wiki-endorsement`) has already been independently
reinvented once more for Twitter tag-repair (`pkg/v3/modules/post`, namespace
`hyfae/tag-repair`) — proof the pattern generalizes, but each use hand-rolls
its own tag construction/parsing with no shared code, and **neither one
tallies labels by trust weight** — both are pure storage today. Actual
spam/NSFW flagging ("Distributed Reporting") doesn't exist beyond an empty
doc file and unimplemented pseudocode in the feature tracker.

Goal: a general-purpose flagging primitive (spam / NSFW / off-topic / etc.,
e.g. namespace `hyfae/flag`) reusing the proven kind-1985 pattern, extracted
into shared code rather than hand-rolled a third time — and, critically, the
WoT-weighted tallying logic that doesn't exist anywhere yet: flags from
people you trust on the relevant tag/topic apply by default (consistent
with the direct-trust, per-tag scoring `pkg/v3/wot` already does (the
subjective-logic engine, ADR 0039; pre-v3 `pkg/network.CalculateOverallWoT`
is retired), while flags from people outside your trust graph
surface as a vote others can weigh in on rather than an automatic default.
This is filter-not-gate applied to moderation — the same rule already
governing WoT everywhere else in this vision, not a new principle.

## Two-axis Trust Compass — revived, and made the escalation trigger

> **Status note (2026-09-21): LANDED, section retained as design rationale.**
> This section describes as future work a redesign that has since shipped:
> ratings are stored two-axis (agreement × quality, quality-only per-tag
> trust derivation, `backend/pkg/v3/modules/rating`), the frontend carries
> one canonical compass path (`ContentRatingMixin` + `CompassGrid`; the
> three parallel UIs named below are gone — TrustCompassSheet and
> WotRatingSheet deleted, WotRatingHoldWrapper dead), and both escalation
> triggers below are live: low-quality offers "Improve" →
> `WikiEditScreen(boundPostId)` pre-filled, disagree offers "Reply"
> (`frontend/lib/shared/widgets/content_rating_mixin.dart`). The
> outstanding leftovers this section no longer names live in
> `.scratch/next-horizon/issues/05-escalation-tail.md` (merge-hint on
> wiki-linked content, `wiki.seedFromPost` wiring, draft-from-thread
> experimentation). Do not plan work from this section's "Concretely"
> bullets without checking them against the code.

The compass isn't dormant code waiting to be turned back on — it's actually
two separate, duplicate UI implementations today (`TrustCompassSheet`, dead
code with zero call sites, and `WotRatingHoldWrapper`, actively used in
Reddit/Stories/Market), both using axes that were never agree/disagree ×
quality — they're Constructive/Destructive × Playful/Serious. A third,
simpler 1–5 chip-picker (`WotRatingSheet`) is what's actually live
everywhere else in the app. None of the three ever reaches the backend as
two separate numbers — `CalculateOverallWoT` produces one blended scalar,
and the Compass's own intended backend endpoint is an unimplemented TODO.
So this is a redesign, not a revival: today's code doesn't do what
LessWrong's split does, and doesn't persist anything a feed could sort by
even if it did.

Concretely:
- Redefine the two axes as **agree/disagree** (epistemic stance on the
  claim) and **quality** (how well-argued/executed, independent of whether
  you agree) — replacing the current Constructive/Playful axes, not adding
  a third rating UI alongside them.
- Consolidate the three existing rating UIs into one canonical compass —
  no reason to carry three parallel "rate this" implementations forward.
- The backend needs to actually store both numbers per rating, not a
  blended scalar, so a feed can be sorted by either axis independently —
  real schema/scoring work, since today's WoT scoring is single-scalar by
  design.
- Wire the two axes directly into tier escalation, closing a gap the vision
  always assumed would happen "manually" without specifying how: marking
  something **low quality** offers "propose an improvement," routing into
  the wiki-escalation flow (pre-filled draft from the source post, the same
  `boundPostId` mechanism already wired up). Marking **disagree** nudges the
  user into starting a reply — refinement's actual entry point. The compass
  becomes the concrete UI trigger for the escalation this document has
  described since the start.

## Open design tension (unresolved)

Writing a wiki article is real effort with delayed reward; posting a tweet is
zero effort with instant reward. This asymmetry is why prior sensemaking
tools (Kialo, LessWrong, wiki-fed-by-forums) have struggled with adoption
even when the underlying debate was good — people don't bother writing up
conclusions even when they exist. The likely lever is making the wiki
write-up/clip step as close to frictionless as possible — e.g. drafting the
wiki article directly from the source thread rather than starting from a
blank page — but this hasn't been designed yet. Treat "how cheap can we make
the wiki write-up step" as a first-class design question going forward.

## Related

- `features/04-Wiki-Module.md` — implementation status tracker (stale as of
  2026-06-27; the wiki module has since shipped, see `pkg/v3/modules/wiki`)
- `features/07-Web-of-Trust-Filtering.md` — WoT filtering implementation notes
- `OVERVIEW.md` — architecture and tech stack
- [topic-graph-architecture.md](topic-graph-architecture.md) — gives this
  document's "one content graph" thesis a concrete substrate: topic as a
  first-class node, a unified edge model (REPLY_TO/CITES/FORK/REVISE/TAGGED),
  and a roadmap to unify the stream/wiki/market tag silos and split
  standalone vs. node-backed clients over a real network API
