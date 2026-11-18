# 02: Author-signed relay-list discovery over kind:30008

## Problem

Relay lists are usually fetched by relay REQ. If the target relay is
unreachable, Hyfae cannot learn where a peer moved.

## Scope

- Use existing `kind:30008` wants with `Kinds = [10002]` and target authors.
- Peers answer with `Have` naming the `kind:10002` editions they hold.
- Requesters fetch the real event verbatim and ingest it through the normal
  relay-list path.
- Trust the author's signature, not the forwarding peer.
- Prefer the newest `created_at`.
- Use a list older than 24h with reduced priority.
- Use lists older than 7d only as emergency fallback.
- Retire `kind:21007` as a hard protocol break.
- Remove obsolete referral tests/docs/wire paths after cutover.

## Acceptance

- Two nodes can learn a target's new relay list even when that target's relay
  is unreachable.
- A stale forwarded list cannot replace a newer author-signed list.
- A malformed or unsigned forwarded event is ignored.
- No new referral-only wire kind remains.
