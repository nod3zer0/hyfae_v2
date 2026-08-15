# Hyfae — Product Vision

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

### 3. Wiki (federated, NIP-54, `pkg/wiki`)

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

WoT scores (`pkg/network`, see WoT integration plan) exist to reduce noise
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
  2026-06-27; the wiki module has since shipped, see `pkg/wiki`)
- `features/07-Web-of-Trust-Filtering.md` — WoT filtering implementation notes
- `OVERVIEW.md` — architecture and tech stack
