# Personal availability node

Status: implementing foundation; family enrollment remains a blocking design

## Purpose

A desktop/server availability replica keeps a user's authored events and media
available while the phone/browser is offline. It answers relay want/fetch
requests through outbound connections and serves verified media through
relay-signaled WebRTC, using TURN where direct connectivity fails. It requires
no domain, public IP, TLS certificate, or inbound listener for these roles.

## Identity boundary

The node is a family device, not a copied account private key. Enrollment,
certification, revocation, and resource-plane signing follow
`.scratch/cooperative-infrastructure/issues/01-matrix-device-family.md`.
Social posts remain authored by the social identity; a node never silently
becomes another author. The current one-key restore path is not an acceptable
family implementation.

## v1 roles

- Signed-event cache and want/fetch responder over relays.
- Retained authored-content media cache and WebRTC source.
- Optional re-mirroring and static export of authored blobs.
- Role-specific storage, bandwidth, and connection ceilings.

Public relay, public indexer, Tor/I2P, and private-circle hub roles are not
included. Capability advertisements make support claims only; availability and
capacity are measured by consumers.

## Tickets

| # | Ticket | Blocked by |
|---|---|---|
| 01 | Reusable headless engine composition and lifecycle | — |
| 02 | Family device enrollment and revocation | cooperative-infrastructure/01 |
| 03 | Authored-content retention and serving profile | 01, 02 |
| 04 | Static blob export and manifest | 01 |
| 05 | Per-post static link shells and unfurl metadata | 04 |
| 06 | Family-aware reciprocity | 02, cooperative-infrastructure/03 |

The headless composition can be developed independently but cannot claim family
identity until 02 is complete. Device theft, list rollback, revocation, and
family-credit multiplication must be resolved before reciprocal benefits ship.

## Verification

Native lifecycle and role tests; no domain/IP required in the default profile;
retention keeps authored blobs across cache eviction; export reproduces bytes
and manifest hashes; node shutdown closes relay/media workers. A wasm or mobile
build must not acquire server-only dependencies.
