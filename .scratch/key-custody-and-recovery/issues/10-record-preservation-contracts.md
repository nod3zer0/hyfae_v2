# 10: Record thin-client API and NIP-46 preservation contracts

Type: task
Status: open
Blocked by: (none)
ADR: 0042, plus one new ADR

## Prerequisite

The owner resolved next-horizon ticket 07 on 2026-11-08. These are documentation
deliverables for decisions already made, not permission to start NIP-46,
multi-device operation, a daemon, or a second network protocol.

## Deliverable

- Add a short ADR naming `frontend/BACKEND_API.json` and its generated/freshness/
  frontend-conformance gates as the preservation boundary for a future thin
  client's operations API. Link the existing transport-neutral architecture
  decision rather than designing a new transport.
- State the owner's explicit pre-release exception: backward compatibility is
  not currently owed because no external application compatibility target has
  shipped. Coordinated engine/frontend breaking changes remain permissible; do
  not invent version-negotiation or migration machinery for this future client.
- Update ADR 0042 so it no longer presents high-security and multi-device use as
  mutually exclusive trigger histories. Both are valid demonstrated NIP-46
  triggers. High-security custody can independently justify it; multi-device
  implementation is postponed until most of the app is finished. Neither
  trigger currently authorizes NIP-46 work.
- Update affected architecture/feature references so they point to the new
  decision records without claiming implementation exists.

## Verification

Read every modified statement against current code and existing ADRs. Link the
real manifest and conformance tests by verified paths. No compatibility,
remote-signer, or implementation-completion claim may rest on this docs ticket
alone. Documentation-only changes need no invented runtime test result.
