# 05: Kind 11005 vouch list (wire)

Status: open
Type: task
Blocked by: —

## Problem

Vouches are per-identity config and the identity spans devices (ADR
0040), so the public role needs one wire event: the author's current
vouch list. Replaceable (one current list per author) → the 110xx block,
next to 11002/11004.

## Work

- `KindVouchList = 11005`, public regular replaceable, follow-list-
  shaped: `p` tags, one per vouched pubkey. No ratings, no evidence
  values — names only.
- Publish on edit (debounced like the relay list's publish path);
  ingest stores the current list per author (replaceable semantics).
- The role layer (04) reads vouches as: manual device entries ∪
  latest-11005-per-author. Un-vouching is list replacement (Nostr
  replaceable semantics), plus the private excluded side stays local.
- Add the registry row to `docs/adr/0023-custom-kinds-registry.md`
  (the table is the one place kinds are written down — its own omissions
  history says add the row in the same change).
- Roles still do not ride 8803 — pin in a test.

## Acceptance

- Two devices of one identity converge on the same vouch set.
- A foreign 11005 is stored but gates nothing until the role layer
  reads it as *that author's* vouches (their borrowers, not ours).
- Registry table and `network` kind constants agree.
