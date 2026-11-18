# 07: Coordination and WebRTC protocol hardening

## Problem

Several coordination paths accept unbounded or unauthenticated state that can
be used to suppress discovery or exhaust memory.

## Scope

- Count fulfillment markers only when delivery actually contributes.
- Do not let unknown peers' Haves suppress later responders until they have
  completed prior delivery.
- Put marker and Have intake behind per-sender limits.
- Enforce serve policy/metering on WebRTC whole-file delivery.
- Hash normalized fetch/want ledger key material.
- Cap ids/authors accepted per request.
- Bound WebRTC `claimsSeen`.
- Add a per-sender intake limiter for `kind:21006`.
- Reject oversized Have/fetch emissions.
- Batch fetch ids instead of draining the whole wanted set into one event.

## Acceptance

- A forged marker cannot prevent a fetch from being served.
- A forged Have cannot suppress a legitimate discovery answer.
- Oversized requests keep memory bounded.
- A distrusted WebRTC requester receives no DATA frames.
- A fresh-handle Have flood leaves no unbounded map.
