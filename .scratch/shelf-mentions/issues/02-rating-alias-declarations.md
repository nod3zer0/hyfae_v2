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

**Status:** unstarted
