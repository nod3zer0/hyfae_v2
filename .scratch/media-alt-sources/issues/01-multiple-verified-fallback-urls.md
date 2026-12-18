# 01: Multiple verified fallback media URLs

Status: implementing

## Change

Replace the single fallback URL with an ordered list across imeta construction,
parsing, frontend models, `FetchQuery`, and `HTTPSource`. Preserve the primary
`url` as the final HTTP candidate. Deduplicate URLs after normalization, cap the
list, and reject unsupported schemes and non-public addresses per existing
policy. Every accepted blob must match its declared sha256.

## Acceptance

Candidates are attempted in declared order, then the primary URL; failures move
to the next candidate. One poisoned or unreachable URL cannot poison the store.
Empty lists preserve ordinary P2P/primary-URL behavior. Tests exercise ordering,
deduplication, size/scheme/address rejection, and the final hash gate.
