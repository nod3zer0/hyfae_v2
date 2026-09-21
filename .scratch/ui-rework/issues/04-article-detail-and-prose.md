# 04: Article detail and article prose surfaces

Type: task
Blocked by: 01, 02, 07

The sketched article surfaces: an article detail/preview screen (header,
metadata, rating row, backlinks) and the article reading surface (prose
rendering). The Penpot comments add load-bearing intent: inline highlight
on spans "disputed by multiple people" (comment 1), and the fork-history /
revision machinery of comment 4 (diff, fork, choose-my-version,
public/private) which is split into its own ticket 08 to keep this one
shippable.

## Scope

- Article detail screen per sketch: title/metadata block, backlinks,
  rating entry (the existing compass entry via `ContentRatingMixin` —
  restyled by tokens, not reworked).
- Article prose surface: rendered body with the token layer's typography.
- **Disputed-span highlighting** (comment 1): article body spans flagged
  by multiple disputes render highlighted inline. Backend substrate
  exists (`rating.resolveDispute` registered, unwired; wiki module's
  dispute machinery live). Research inside this ticket: what the wiki
  module already stores about dispute location — if a span-level anchor
  model is missing, **use ticket 07's anchor model** rather than
  inventing a second one (07 resolves the model; this ticket consumes it).
- Per-reader current-version ordering per ADR 0026: automerge ordering and
  my-version pinning affect what prose the reader sees; this ticket renders
  whatever version the reader's state resolves to (initially: automerge
  order, no pin). Ticket 08 builds the choosing/pinning machinery on top of
  these screens and blocks on this ticket.

## Done when

Both screens exist with token-layer styling, disputed spans highlight,
compass entry unchanged in behavior, prose renders the reader-resolved
current version (automerge order; pinning arrives with 08).
