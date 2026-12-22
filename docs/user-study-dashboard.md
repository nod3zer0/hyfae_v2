# Field-study dashboard: deployment and privacy

How to deploy and operate the study collector (`backend/cmd/ingester`) for
the field study described in `.scratch/user-testing-dashboard/spec.md`. It
extends the existing ingester; there is no second service and no frontend
framework — the dashboard and survey are server-rendered `html/template`
pages over the same SQLite file.

## What runs where

| Component | Source | Role |
|---|---|---|
| Study ingester | `backend/cmd/ingester` | Public survey, study ingestion, admin dashboard, CSV export |
| File collector | `backend/cmd/hyfcollect` | Optional JSONL day-file collector (unchanged role) |
| Study build | `make testbuild` | One `BUILD_STAMP` for the whole cohort; telemetry posts to this host |

## Endpoints

| Endpoint | Auth | Purpose |
|---|---|---|
| `POST /v1/telemetry` | optional `INGEST_TOKEN` bearer | Original product-insights telemetry (unchanged) |
| `POST /v1/report` | optional `INGEST_TOKEN` bearer | User reports (unchanged) |
| `GET /v1/reports` | optional `INGEST_TOKEN` bearer | Report review feed (unchanged) |
| `POST /v1/study/events` | optional `INGEST_TOKEN` bearer | Study event batches (NDJSON, allowlisted fields) |
| `GET/POST /survey?installId=<id>` | none (public) | The fixed survey; linked to telemetry by the random install ID |
| `GET/POST /admin/login`, `POST /admin/logout` | admin token on the form | Session issue/clear |
| `GET /admin/`, `/admin/network`, `/admin/events`, `/admin/surveys`, `/admin/participant/{id}` | signed session cookie | Dashboard pages, including the auto-refreshing interactive network view |
| `GET /admin/network/data?installId=<id>` | signed session cookie | Latest graph snapshot, growth history, participant diagnostics, and recent user reports |
| `GET /admin/cohort`, `GET /admin/cohort/data` | signed session cookie | Named-cohort people and merged follow chart |
| `GET /admin/content`, `GET /admin/content/data` | signed session cookie | Authored posts, comments, reposts, calendar events, and relay provenance with author/type/tag/relay/text/order filters |
| `GET /admin/reports` | signed session cookie | User reports with category/participant/text/screenshot/order/limit controls and diagnostic tails |
| `GET /admin/export/{id}` | signed session cookie | CSV export of one participant |
| `POST /admin/delete/{id}` | signed session cookie | Delete every linked record for one ID |

## Flags and environment

```
ingester \
  -addr :8787 \
  -db /var/lib/hyfae-study/ingest.db \
  -reports /var/lib/hyfae-study/reports \
  -token "$INGEST_TOKEN" \
  -admin-token "$ADMIN_TOKEN" \
  -study -survey
```

- `-admin-token` (or `ADMIN_TOKEN`): **required for the dashboard**. When
  empty, `/admin/*` is not registered at all and the dashboard is off.
- `-study` (or `STUDY_EVENTS` non-empty): serves `POST /v1/study/events`.
- `-survey` (or `STUDY_SURVEY` non-empty): serves the public `/survey` page.
  Leave this off until recruitment starts; turn it off when the study ends.
- `-token` (or `INGEST_TOKEN`): optional bearer token for the ingestion
  endpoints, as before.

Generate tokens with enough entropy and keep them out of the shell history:

```
openssl rand -hex 32   # ADMIN_TOKEN
openssl rand -hex 32   # INGEST_TOKEN (optional)
```

Rotating `ADMIN_TOKEN` immediately invalidates every dashboard session:
the session cookie is an HMAC-signed expiry derived from the token, and the
raw token is never stored in the cookie.

## Local development

For a local smoke run, create a throwaway directory and start the collector:

```sh
mkdir -p /tmp/hyfae-study-local
cd backend
go run -tags sqlite_fts5 ./cmd/ingester \
  -addr 127.0.0.1:18787 \
  -db /tmp/hyfae-study-local/ingest.db \
  -reports /tmp/hyfae-study-local/reports \
  -token local-ingest-token \
  -admin-token local-admin-token \
  -study -survey
```

Then run the app with the matching collector URL:

```sh
make -C backend wasm
cd frontend
flutter run -d chrome \
  --dart-define=TELEMETRY_URL=http://127.0.0.1:18787/v1/study/events \
  --dart-define=INGEST_TOKEN=local-ingest-token \
  --dart-define=BUILD_STAMP=local-study
```

Study builds start with sharing on; **Settings → Diagnostics** can turn it off. `INGEST_TOKEN` must match the collector's `-token` when that is set, or telemetry and issue reports receive `401`. `REPORT_URL` is optional: issue reports use the `TELEMETRY_URL` origin automatically, with `REPORT_URL` available as an override. The dashboard is at `http://127.0.0.1:18787/admin/login` with `local-admin-token`.

Open **Live network** during the test. The participant selector and center node use the latest explicitly shared cohort display name when available; contact aliases remain pseudonymous. The page polls every 5 seconds, animates changed graph membership, supports pan/zoom and relationship/tag/trust/search filters, and exposes person/relay counts on click. The growth chart uses the last 100 changed snapshots; participant diagnostics and the latest user reports update beside it. The client checks graph changes every 15 seconds and sends those immediately. Relay health is captured separately about once a minute and drives response/write evidence, classified failure reasons, and fresh/stale/unknown status. Stop the collector and remove `/tmp/hyfae-study-local` to discard the local run.

## Real-relay cohort QA

With the local collector running, the opt-in FFI live test boots three fresh named QA identities, connects each to the same real relay, and publishes 3 posts, 2 comments, 3 reposts (including a calendar repost), and 2 calendar events. It retries persisted signed notes directly once to ride out publish races, independently queries every event back with a valid signature, records that relay as provenance, and uploads each participant's actual `rendezvous.studyCohort` snapshot to the collector. The same live run also requires main search to return one target-shaped calendar/post hit with boost attribution, `post.feed` to return the boosted target inline, and `calendar.feed` to return the boosted event. Public-relay content is permanent and is tagged `hyfae-e2e`, `hyfae-study`, and a unique run tag.

```sh
cd backend
HYFAE_LIVE_RELAY=wss://relay.nostr.net \
HYFAE_STUDY_COLLECTOR=http://127.0.0.1:18787/v1/study/events \
HYFAE_STUDY_TOKEN=local-ingest-token \
go test -tags sqlite_fts5 ./cmd/hyfae_ffi -run '^TestLiveNamedCohortRelayQA$' -count=1 -v
```

Both environment gates are required; ordinary test runs skip this live path. Review the resulting users and filters under **Cohort network** and **Authored content**. Do not point the test at a production study collector unless the synthetic QA users and content are intended to remain there.

## Cohort artifacts and later review

Build every tier with the same collector and build stamp by passing the study values through `make testbuild`:

```sh
make testbuild \
  TELEMETRY_URL=https://study.example.net/v1/study/events \
  INGEST_TOKEN="$INGEST_TOKEN" \
  PUBLIC_CLIENT_URL=https://app.hyfae.network
```

Without `TELEMETRY_URL`, artifacts remain endpointless and send nothing. The dashboard's **Cohort network** page merges the latest snapshots into a cross-participant directed follow chart (not one participant's view), with named participants shown by default and optional unnamed contacts. **Authored content** lists the newest 100 posts, comments, reposts, and calendar events per participant, including repost targets, calendar title/time/location, tags, and actual relay provenance; combine text, author, type, tag, relay, and chronological filters. **User reports** provides global category totals plus description, category, participant, screenshot, ordering, and page-size controls, with named participant links and failed-operation/diagnostic evidence from each report's telemetry tail. **Overview** labels each install with its latest cohort display name when available. Snapshots upload only when that data changes. **Live network**, **Recent events**, **Surveys**, and each participant page provide the operational and chronological views; CSV export and deletion are per install ID.

The invitation must disclose both channels before launch: ordinary behavioral/pseudonymous telemetry and the named first-cohort channel (display name, pubkey, follows, post/comment/repost/calendar-event text and IDs, repost targets, calendar title/time/location, tags, and relay provenance). Searches, DM text, and private keys are excluded. Diagnostics repeats this disclosure and the same switch controls both channels; opting out drops pending data from both. Deleting an account drops pending telemetry and rotates the install ID.

## TLS reverse proxy

The ingester serves plain HTTP and binds whatever `-addr` says. Public
exposure goes through a TLS-terminating reverse proxy that only forwards
the paths above. nginx sketch:

```
server {
    listen 443 ssl;
    server_name study.example.net;
    # certificate/key per your cert workflow

    location = /survey                      { proxy_pass http://127.0.0.1:8787; }
    location = /v1/study/events             { proxy_pass http://127.0.0.1:8787; }
    location = /v1/telemetry                { proxy_pass http://127.0.0.1:8787; }
    location = /v1/report                   { proxy_pass http://127.0.0.1:8787; }
    location = /v1/reports                  { proxy_pass http://127.0.0.1:8787; }
    location /admin/                        { proxy_pass http://127.0.0.1:8787; }

    # Do NOT add access logging for these locations: the study stores no
    # participant source IPs, and a proxy log would join them to install IDs
    # — the exact association the study design avoids.
    access_log off;
    proxy_set_header X-Forwarded-Proto $scheme;

    client_max_body_size 10m;
}
```

The rate limiter keys on the socket peer. When the app is behind a proxy on
the same host, every request shares the proxy's source address; the per-IP
limit then applies to the whole study population together. The default is 60
requests/minute/window. Set a deliberate VPS ceiling with `-rate-limit`; for
example, `-rate-limit 300` gives a 50-person cohort recovery headroom while
remaining bounded. Do not disable limiting or move it per individual (that
would require per-client identity, which the study does not keep). A 429
carries the remaining `Retry-After` window, and clients add jitter before
retrying. Limiter address buckets are swept during traffic, and oversized
request bodies receive 413 instead of being truncated.

Clients send at most 250 events or 512 KiB per POST, time out after 15 seconds,
and back off exponentially with jitter up to 15 minutes. Pending queues are
bounded and persisted across app/browser restarts. A collector outage therefore
does not block the app or cause an immediate retry burst when the VPS returns.

## Backups and restore

Everything except report screenshots lives in one SQLite file.

```
# consistent backup (online, WAL-safe)
sqlite3 /var/lib/hyfae-study/ingest.db ".backup '/var/backups/ingest-$(date +%F).db'"

# restore
systemctl stop hyfae-study
cp /var/backups/ingest-YYYY-MM-DD.db /var/lib/hyfae-study/ingest.db
systemctl start hyfae-study
```

Report screenshots are plain files under `-reports`; back the directory up
alongside the database. Backups contain survey answers, install IDs, and the
named-cohort's public profile keys and authored text — store them with the
same care as the live data.

## Manual deletion

- Dashboard: overview and participant detail pages each carry a
  **Delete** button (`POST /admin/delete/{id}`). It removes all study
  events, graph and health history, the survey row, and issue reports whose
  telemetry tail contains that ID inside one transaction. Linked report
  screenshots are removed from the reports directory as well.
  What remains afterwards are only aggregates over the other participants;
  the deleted ID appears nowhere.
- On a participant request, ask for the survey link or the app's
  Diagnostics screen (it shows the install ID), or match the day the
  participant reports activity on the participants list.
- For a full stop of processing, restart without `-study -survey` — the
  endpoints disappear, the stored data stays until deleted or retained.

## Privacy posture

- **No participant source IP addresses stored.** The ingester keeps no access
  log, and the rate limiter's per-address buckets live only in process memory
  and are swept. The reverse proxy must run with `access_log off` for these
  locations (above). Literal relay IP addresses and Nostr-identity hostnames
  are replaced by `localhost`, `private-ip`, `ip-literal`, or
  `nostr-identity-host`; ordinary public relay DNS names remain.
- **Operational channel.** Event fields are allowlisted (`v, ts, installId,
  kind, screen, module, op, result, latencyMs, rows, diagKind, message, detail,
  build, tier, graph, health, cohort`); unknown fields are dropped server-side
  before storage. `message`/`detail` are capped at 400 characters. Graph
  snapshots use random per-install aliases, follow edges, sanitized relay
  hosts, trust tags/scores, and counts. Health uses the same aliases plus
  connection/latency evidence, response/publish timestamps, and closed error
  codes. Alias salts and raw relay errors have no wire fields.
- **Identifiable first-cohort channel.** The separate `cohort` schema
  deliberately carries the participant's public display name, pubkey, follow
  edges, newest 100 post/comment texts and IDs per participant, tags, and relay
  provenance. It exists only for the owner's named testing cohort and must be
  disclosed in the invitation and Diagnostics. It never includes searches, DM
  text, or private keys. Both channels stop and drop pending data on opt-out.
- **Survey minimality.** The form stores only the fixed spec fields plus
  optional capped comment/follow-up text. Interview contact is not
  collected by default.
- **Deletion is real deletion.** No soft-delete columns; aggregates after
  deletion contain no trace of the removed ID.
- **Session cookie.** HttpOnly, SameSite=Lax, 12-hour expiry, HMAC-signed
  expiry value derived from `ADMIN_TOKEN`; `Secure` is set for direct TLS and
  for `X-Forwarded-Proto: https` from the reverse proxy (the sketch above
  sets that header).
