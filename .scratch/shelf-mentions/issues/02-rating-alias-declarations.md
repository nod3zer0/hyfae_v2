# 02: Rating module — Alias declarations (declareAlias, aliasesFor)

**What to build:** Two new operations on `rating`, alongside the existing
tag-repair (`dispute`/`resolveDispute`), reusing the same
signed-declaration shape:

- `declareAlias {tagA, tagB}`: publishes a signed claim that the two tags
  name the same community. Persisted as a declaration
  (declarer, tagA, tagB) — upsert by (tagA, tagB, declarer) with the pair
  stored in a canonical order (sorted) so `#dune/#dune-herbert` and
  `#dune-herbert/#dune` are one row, not two.
- `aliasesFor {tag}`: returns every tag declared as an alias of it, each
  entry still tagged with its declarer (pubkey), so the caller — `post`'s
  `related`/`shelf` — can weight or discard a declaration by how much
  the caller trusts the declarer. Trust-weighting is the caller's job,
  NOT baked into this response — the same discipline as
  `friendAgreements`, which orders by trust at the caller without
  blending it into the returned values.

Storage: a new `tag_aliases` table (`tag_a TEXT, tag_b TEXT,
declarer_pubkey TEXT, created_at INTEGER, PRIMARY KEY (tag_a, tag_b,
declarer_pubkey)`) with queries in `queries/disputes.sql`'s style — new
file `queries/aliases.sql`. The declaration is a soft signal (no status
column): unlike tag_disputes there is deliberately NO
dispute/resolution flow in v1 (spec: "a declaration is a soft signal
weighted by trust at read time... not a claim that gets formally
adjudicated").

Normalization: tags go through the same `normalizeTag` treatment the post
module uses (lowercase, trimmed, `#` stripped) at declaration time; an
alias of a tag with itself (identical after normalization) is a request
error.

**Spec reference:** Implementation Decisions — rating's two new
operations; Testing Decisions — "cover declareAlias/aliasesFor
(declaration round-trips, multiple declarers on the same tag pair,
trust-weighting left to the caller rather than baked into the
response)".

**Verification:** module tests in the existing rating_test.go shape:
declaration round-trip, multiple declarers on one pair all returned,
canonical pair order (reversed declaration reads back), self-alias
rejected. ASCII-only comments in the .sql file.

**Status:** DONE

Implementation notes:
- `tag_aliases` table as specified, PK (tag_a,tag_b,declarer_pubkey),
  created_at only - no status column (spec: soft signal, no adjudication).
  Two indexes (tag_a, tag_b) since the canonical pair can sit on either
  side of a lookup. queries/aliases.sql carries the ASCII-only banner.
- Repository: surface added to RatingRepository (SaveAlias canonical
  pair in by contract, ListAliases every declaration touching a tag
  unfiltered) - NOT a standalone AliasRepository: there is one producer
  and it is the rating module, matching how TagDispute lives beside
  DisputeRepository. TagAlias type pairs the stored canonical row with
  its declarer.
- rating module ops live in new file aliases.go: declareAlias
  (normalizeAliasTag = trim + lowercase + leading-# strip, self-alias
  rejected after normalization, pair stored canonically, publishes
  kind:8804 with two "t" tags, same published:between-success-and-failure
  shape rate/dispute use) and aliasesFor (every declaration, each still
  named with its declarer - trust weighting deliberately the caller's,
  friendAgreements discipline; result is never pre-filtered).
- Ingestion of OTHERS' alias declarations is not in v1 (spec: "No new
  ingestion/prefetch work" - the ops are the declared surface; cross-node
  alias propagation rides the same rating pipeline a later shelf-mentions
  ticket wires).
- Tests (5, aliases_test.go): canonical-direction + #-strip + publish,
  every-declarer shape via a node's own two declarations, re-declare
  refreshes timestamp without duplicating, self-alias rejected after
  normalization, empty list on undeclared tag.
- frontend/BACKEND_API.{md,json} regenerated; apidoc freshness gate
  green.
