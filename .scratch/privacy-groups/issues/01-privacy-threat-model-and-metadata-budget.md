# 01: Privacy threat model and metadata budget

Status: proposed
Type: research

## Goal

Define exactly which privacy guarantees Hyfae intends to provide before any
circle, anonymous-request, or anonymity-transport wire format is accepted.
The goal is persistent pseudonymity with real-world unlinkability, not the
absence of a stable public key.

## Required work

- Define adversaries separately: public data miners, ordinary and malicious
  relays, holders/servees, media authors and servers, private-circle hubs,
  ISPs/local networks, global timing observers, and device seizure.
- Classify data as intentionally public evidence, circle-confidential,
  request-pseudonymous, owner-only, or device-local.
- Inventory current disclosures from posts/follows/trust, NIP-65, wants and
  fetches, subscriptions, capabilities, presence, claims/acks,
  follow-observed reports, negentropy, trust asks, media signaling, HTTP,
  WebRTC, telemetry, and local notification/DM storage.
- Mark replaceable and ephemeral events as observable/archivable; neither is
  a deletion guarantee.
- State the distinction between requester pseudonymity, query
  confidentiality, membership privacy, source-IP privacy, and real-world
  unlinkability.
- Record availability, latency, bandwidth, storage, and battery budgets for
  phones, stable NATed desktops, and public servers.
- Define which guarantees are explicitly not claimed against an observer
  watching both ends of a connection or controlling the endpoint.

## Deliverable

A threat-model matrix mapping every network plane and coordination artifact
to its observers, retained metadata, intended mitigation, residual risk, and
performance cost. Include a small-circle intersection-analysis section:
scoping reduces observers but also reduces the requester anonymity set.

## Acceptance

- Every current signed coordination family and every outbound network path
  appears in the matrix.
- Stable public pseudonyms are treated as a feature; accidental linkage to
  legal identity/IP/device is the problem to solve.
- Public-feed privacy claims do not pretend that public content becomes
  confidential.
- The document gives implementers testable privacy invariants and explicit
  high-risk non-guarantees.
