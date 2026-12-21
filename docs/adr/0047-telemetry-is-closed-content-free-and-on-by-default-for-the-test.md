# Telemetry is closed, content-free, and on-by-default for the closed test

**Amendment (2026-12-21):** the owner's named first-cohort view adds a separate
`cohort` channel containing public display names, pubkeys, follows, the newest
100 post/comment texts and IDs per participant, tags, and relay provenance.
Snapshots upload only when changed. The invitation and Diagnostics must
therefore no longer claim that names, keys, note IDs, or authored text are
always excluded. Searches, DM text, private keys, and the pseudonymous alias
salt remain excluded. Account deletion drops pending telemetry and rotates the
install ID.

**Amendment (2026-12-18):** the study owner requires sharing on by default
again for builds with `TELEMETRY_URL`; endpointless builds remain off and the
Diagnostics off switch persists. Graph snapshots additionally contain
pseudonymous follow structure, relay hosts, trust tags/scores, and local
counts, never display names, pubkeys, note IDs, or content bodies. Collector
bearer authentication uses the matching `INGEST_TOKEN` dart define.

**Amendment (2026-12-16):** the public field study requires explicit opt-in.
`TelemetryService` now starts with sharing disabled and enables collection
only after the participant turns it on in Diagnostics. Turning it off drops
pending events. This supersedes the closed-test on-by-default premise below.

> **Privacy correction (2026-12-15):** the original “content-free by
> construction” claim is too strong. The fixed schema and collector allowlist
> still block arbitrary payload fields, but diagnostic `message` and `detail`
> values can contain dynamic errors, URLs, event identifiers, paths, or
> user-influenced text. Operation/screen names, timestamps, latency, bytes,
> and a random install ID are behavioral metadata. With no compiled
> `TELEMETRY_URL` the client sends nothing; with an endpoint, closed-test
> sharing remains on by default with an opt-out. The exposed collector still
> needs deployment authentication, rate limits, and retention controls. See
> `docs/limitations.md`.

User-testing ticket 08 added a telemetry client (`frontend/lib/shared/telemetry/telemetry_service.dart`) that batches the same screen/diagnostic events the on-device Diagnostics screen shows and POSTs them to a collector the project owner hosts (`backend/cmd/hyfcollect`). It ships **on by default**, with an off switch on the Diagnostics screen, rather than opt-in.

This is a deliberate choice for the current closed test, not an oversight: the testers are a small, known group recruited for this purpose, feedback quality depends on not losing silent failures nobody would otherwise report, and the data collected cannot carry content by construction — `TelemetryEvent` is a closed class with a fixed field set (no payload, no search term, no post body), and the collector re-keys every line through its own allowlist, so the no-content rule survives even a client bug. Identity is a random per-install id, never the npub, specifically so the usage log cannot be joined against the public relay record of the same person.

This ADR exists to make that stance discoverable outside a source comment, not to change it. If the project moves beyond a closed test with recruited testers — a public beta or general release — this default should be revisited; "on by default because it's a closed test" is the premise, and it stops holding once that premise does.
