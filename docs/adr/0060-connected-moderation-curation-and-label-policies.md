# Connected moderation: curated lists and viewer-local label policies

Date: 2026-12-20
Status: accepted

## Context

Person reports already carry public signed claims, reasons, evidence pins, and agree/disagree votes. Their presentation and effects are disconnected: unknown custom labels only badge, list-style cooperation has no shared curation layer, and a profile cannot explain how an account relates to the viewer's network. Copying reports into list-specific evidence would fragment that conversation; publishing personal block/mute lists would turn private boundaries into public accusations.

## Decision

### One evidence thread, separate curation

A kind-1985 person label remains the canonical report. Curated lists reference its event id. Add/remove proposals (kind 8826), subject responses (same kind), and curator decisions (kind 8827) are signed public events. List revisions (kind 30012) carry complete current entry snapshots and parent revision ids; held revisions remain inspectable. Forks use a new curator/list coordinate and name their upstream coordinate.

A curator's acceptance is an editorial endorsement, not another direct report and not injected opinion evidence. It must not be counted again as independent behavioral testimony. Rejection never retracts or hides the underlying report.

### Recommendations are data; effects belong to the viewer

Custom label definitions (kind 30013) describe meaning, valid targets, evidence guidance, and a recommended typed effect. Unknown or conflicting trusted definitions badge. A definition authored or trusted by the viewer can recommend an effect; an explicit local preference always wins. Multiple list recommendations never compose silently.

Effects are badge, blur, collapse, hide, hide-author, tag-scoped hide-author, and detach. They execute through the existing read-time post/media/person effect seams and existing trusted tally, standing, disagreement, and corroboration rules. List subscriptions additionally choose evidence-only, annotate, collapse, or hide; target exceptions and personal verdicts override them. Subscription and exception state is device-local.

Blocks remain storage verdicts and mutes remain reading verdicts under ADR 0052. Neither is published. Neither can be produced by a custom definition or curated list: label-driven effects never purge, tombstone, or refuse ingest.

### Connected presentation

An account's Network context names trusted followers, vouchers, real-person attestations, first observation, direct reports and disagreements, and list endorsements. It distinguishes missing observations from zero and never collapses these inputs into a global score. Follow means interest; vouch means flagging judgment; list inclusion means curator endorsement.

The existing report composer optionally proposes its resulting report to lists. List entries, profile evidence, and report detail all open the same report thread. Custom-label badges and Moderation settings open the same local response editor.

## Consequences

- Four public kinds enter the registry: 30012 list revision, 30013 label definition, 8826 proposal/response, and 8827 decision.
- Public revisions/proposals/definitions use signed-event storage; subscriptions, exceptions, and effect preferences use local settings.
- Feed presentation gains a reversible collapsed state. No new effect enters feed ordering, structure, serving policy, or ingest admission.
- Curators gain accountability within their lists, not platform authority. Competing lists and forks can coexist.

## Alternatives considered

- **Publish personal block/mute lists:** rejected; conflates private boundaries with public accusations and exposes blockers to retaliation.
- **List-specific report/evidence threads:** rejected; duplicates claims and makes curator acceptance look like independent evidence.
- **Literal Git repositories and pull requests:** rejected; signed Nostr events already provide identity and distribution. Proposals, revisions, decisions, and forks preserve the useful workflow without a hosting provider.
- **Executable custom-label subclasses or arbitrary effect scripts:** rejected; a finite validated effect vocabulary is inspectable and cannot run publisher-supplied code.
- **Automatic adoption of curator/label-author policy:** rejected; recommendations remain subordinate to viewer choice and existing moderation arithmetic.
