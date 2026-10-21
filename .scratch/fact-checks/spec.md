# Trust-weighted fact checks over the distributed wiki

## Problem

Fact-checking today is prose: hyfsim's debunker personas write ordinary
posts, community notes (kind 30005) carry free text with no votes and
no status, wiki endorsements are raw counts nobody weights by the
reader's trust, every caller of the wiki defaults to the newest
revision regardless of who endorsed what, and nothing tells a reader
an article they read last week has changed. The attach-context
surface (quick note / attach existing article / create new article)
is complete and is the right surface — what's missing is the trust
machinery under it.

## Decision

ADR 0034 (`docs/adr/0034-trust-weighted-fact-checks-and-wiki-resolution.md`)
records the full design, settled through the grilling interview:

- `wiki.resolveCurrent`: per-viewer revision selection (newest revision
  endorsed by a trusted endorser; global most-endorsed fallback), the
  module-offered default ADR 0016 always left to callers.
- Kind 8822 resolution events make each viewer's honored version
  public — an exact, replayable graph of what others trust.
- `wiki.revised` notifications to stakeholders (saved, authored,
  commented, attached — endorsement deliberately excluded), per-viewer
  wiki read state with a changed-since-last-read badge, and a
  two-switch article mute (notifications / attachment visibility).
- Check votes (kind 8823): both quick notes and attached articles
  voteable on "should this be connected to this post", the ADR 0030
  tally shape with `fn:fact-checking` expertise carrier weights,
  per-viewer visibility tiers, never any post-level effect — flags
  remain the one post-moderation concept.
- Feed cards carry a compact attached-check marker.

## Consequences

- Build order (owner's choice, dependency-driven): resolution →
  read-state/notifications/mute → voting → card marker, with hyfsim
  driving and frontend surfaces as follow-on tickets.
- All additions are additive: three new tables plus the check-vote
  store, one new repository read, two new registered kinds.
- The validating overnight run re-measures notifications (the fame7
  harness gap fix) and adds check reach / per-viewer verdict
  divergence alongside honoredFlags.
