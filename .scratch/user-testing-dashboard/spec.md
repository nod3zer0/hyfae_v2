# Field-study dashboard and survey

Status: implementation approved by owner on 2026-12-16.

## Study goal and boundaries

Evaluate **usability and moderation comprehension** in an unmoderated field study using the real Nostr network. Do not claim population-level effects on beliefs, misinformation, or real-community behavior. Recruitment is a convenience sample from friends, Facebook, and Discord (roughly 5–50 participants); record Nostr experience and analyze novices separately from experienced users.

The temporary centralized collector does not change Hyfae's decentralized product architecture. Public-relay tasks must use benign, clearly identified test content. No scripted harassment, pile-ons, disinformation, private messages, recovery phrases, private keys, or participants' pre-existing private content.

## Owner decisions

- Public deployment, with TLS and an authenticated admin dashboard.
- Short fixed survey plus deterministic behavior-specific follow-ups; no wholly generated questionnaire.
- Manual retention: linked records remain until deleted by the owner or participant request; aggregate-only statistics may remain afterward.
- Lean evidence: task/action outcomes, latency and errors, survey answers, and optional follow-up interviews.
- Real network with configured relays and a single stamped build for a study cohort.
- Optional activity suggestions only; no mandatory task script or success thresholds. `#hyfae-study` is an optional common discovery tag so participants can find one another, not a requirement.
- Descriptive formative analysis: action counts, completion rates, latency/errors, comprehension distributions, and novice-versus-experienced comparisons without inferential or belief claims.

## Architecture

Extend `backend/cmd/ingester` and its SQLite database; do not add a second ingestion service or a frontend framework.

- Public survey page using the existing random `installId` as the study ID and survey/telemetry link.
- Server-rendered admin dashboard with overview, participant list/detail, recent events, survey answers, and aggregate metrics.
- Optional bearer token for ingestion (`INGEST_TOKEN`) and a separate required admin token (`ADMIN_TOKEN`) for dashboard access.
- Admin login uses an expiring signed HttpOnly session cookie; the raw admin token is never stored in the cookie.
- Public host runs behind TLS. Deployment docs include reverse proxy, token generation, backup/restore, and safe defaults.
- In-memory per-IP request rate limiting only; no IP addresses or access logs are persisted.

## Data contract

### Existing and new event fields

Keep the existing event shape and add only optional `build` and `tier` strings. Reuse `installId`; never use a Nostr pubkey as the study ID.

Allowed fields: `v`, `ts`, `installId`, `kind`, `screen`, `module`, `op`, `result`, `latencyMs`, `rows`, `diagKind`, `message`, `detail`, `build`, `tier`, `graph`, `health`, `cohort`. Unknown fields are dropped server-side. Dynamic message/detail fields remain capped; no arbitrary payload object is accepted. Graph and health use separate closed nested schemas with salted aliases, sanitized relay hosts, and classified error codes. The separate `cohort` schema is for the owner's named first cohort only: display name, pubkey, follows, the newest 100 authored posts/comments/reposts/calendar events per participant (including repost targets and calendar title/time/location), tags, and relay provenance. Snapshots upload only on change. Searches, DM text, private keys, and the pseudonymous alias salt are excluded, and the invitation/Diagnostics must disclose this identifiable channel before launch.

### Dashboard metrics

- Participants started: distinct install IDs, first/last activity, event count, survey status.
- Actions: counts by metric/operation and result, error rate, average and p95 latency where present, build/tier breakdown. Research snapshot calls are excluded from user-action and operation-latency metrics.
- Network evidence: current connection state, last successful response and publish acceptance, classified relay failures, graph truncation, and explicit fresh/stale/unknown states. Missing telemetry never by itself proves the participant is offline.
- Surveys: completed count and completion rate, mean usability/confidence scores, comprehension counts, Nostr experience, hardest-step distribution.
- Participant detail: chronological events and survey response.
- Export CSV and delete all linked records for one install ID. Deletion leaves only aggregate counts without the ID.

### Survey fields

Required: overall ease (1–5), confidence (1–5), understood Agreement vs Quality (yes/no/unsure), understood moderation is viewer-local (yes/no/unsure), Nostr experience (none/some/regular/developer), hardest step (none/onboarding/tags/posting/rating/moderation/media/settings/other), consent to link the survey to the study ID.

Optional: comment and a deterministic follow-up shown when the participant has error/failure events (or a positive follow-up otherwise). Interview contact is not collected by default.

## Flutter integration

- Populate `build` from `BUILD_STAMP` and `tier` from the actual platform for every telemetry event.
- Study builds with a collector default to sharing on; endpointless builds stay off. The invitation and Settings/Diagnostics disclosures must state this before launch. Opting out drops pending events and prevents further collection.
- Diagnostics exposes the study survey link containing the current install ID; it is available only when a collector URL is configured.
- Persist bounded pending batches across native and browser restarts. Uploads use timeouts, event/byte caps, exponential jittered backoff, and Retry-After handling; collector outages must not affect app operation. Preserve account-delete install-ID rotation.
- Update both English and Czech localization and the collector allowlist in `backend/cmd/hyfcollect`.

## Acceptance

- Public survey can be completed and linked to real telemetry events from the same install ID.
- Admin can log in, see participants/actions/surveys/aggregate statistics, inspect a participant, export CSV, and delete linked records.
- Endpointless builds never send; opting out drops pending data and prevents further collection.
- Unknown event fields are not stored, request bodies/rate limits are enforced, and no IP addresses are logged.
- Backend tests cover ingestion, survey validation/storage, admin auth, metrics, deletion/export, and rate limiting. Flutter tests cover consent default and build/tier event fields. Deployment and privacy instructions are current.
