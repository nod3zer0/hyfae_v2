# Resource policy / data saver — the device spends what the user allows

Status: design settled 2026-12-04 (owner: "peers as useful as possible while using the user's device only as much as the user wants"; phones, data plans, batteries are the target)
Context: `backend/pkg/v3/network/budgets.go` (all cadence/budget constants), `cmd/hyfae_ffi/engine.go` (composition root owning the live components), `cmd/hyfae_ffi/netstate_host.go` (the `net` host module pattern), `docs/agents/design-doctrine.md`, ADR 0015 (offline = backfill's job), the subscription-liveness spec's role table (Maintenance is the lowest-priority, preemptable role)

## Outcome

One device-level resource policy answers "how much may this node spend" for every background spender, evaluated from device condition (network metered/unmetered, battery level/charging, app foreground) and a user-set daily data cap. Default = today's behavior (full participation). Saver behavior is the user's explicit choice, per condition — not a hidden default.

The axis is a **condition → posture mapping**, not one boolean:

| Condition (evaluated) | Posture (what the node does) |
| --- | --- |
| Default (unmetered, battery ok/charging, app in any state) | Full: today's shapes unchanged |
| Metered network (user's rule per condition) | Three postures to choose from: full / maintenance-off (serve-only) / quiet (serve-only + slow pump ingest pacing) |
| Battery below threshold, not charging | maintenance-off by default rule; charging returns to full |
| Low battery (critical) | quiet: pump ingest stays (push is cheaper than poll), everything proactive stops |
| Daily cap exceeded | maintenance-off until local midnight; the cap counter rides the same meter as the pacer |

Serving (Fulfiller answering peers from held content) is the LAST thing gated: it is nearly free, and it is what makes peers useful. Even `quiet` keeps serving; only the user's explicit "participate in serving" off-switch (a separate boolean, default on) gates it.

## The spenders and their gates

| Spender | Cost shape | Gate |
| --- | --- | --- |
| Backfill sweep (gap fills, author/tag freshness rotation, saved articles) | historical queries + full pipeline per returned note | `maintenance-off` stops the sweep loop entirely (Backfill.Stop/Start seam); posture evaluation is per sweep-tick, so resume is automatic |
| Background ingest pacer (DispatchSink.Pace, 5/s) | CPU + radio per note | quiet lowers the pacer's rate (2/s) and cuts burst; metered+saver lowers to 1/s |
| Healer/canary (1-min tick) | one small query per pooled relay | tick interval × 5 in saver; paused in quiet (health reads resume from the existing dead-socket detection) |
| Rotations (author freshness, tag freshness) | direct queries per sweep | ride the sweep gate (they run inside `sweep()`); Author/TagFreshnessBatch halved in metered-saver |
| Want publication / retraction | paced 2/s by the delivery queue | never gated: durable subscription wants are correctness, not spend |
| Live pump legs | standing REQs; push delivery | never gated (push is cheaper than poll); only ingest pacing changes |
| Emission of own content (posts, replies, presence) | user actions | never gated: user-initiated traffic is by definition wanted |
| On-demand asks (RequestProfile/Replies/ByID from user taps) | one bounded fetch | never gated: the user asked |
| Serving (Fulfiller) | store reads + Have writes | default on; the explicit serve participation switch gates it in every posture |

## Policy core — `pkg/v3/network/resourcepolicy`

New small package (below the composition root, beside budgets.go's consumers):

```go
type Condition struct {
    Metered   bool      // host reports the network type
    Charging  bool      // host reports power state
    BatteryPct int      // 0-100; -1 unknown
    Now       time.Time // injectable clock
}

type Rule struct { // per-condition posture choice
    Posture    Posture // Full | MaintenanceOff | Quiet
    BatterySaver bool  // rule applies only when not charging and level <= BatteryThreshold
}

type Policy struct {
    MeteredRule      Rule
    BatteryThreshold int     // pct below which (not charging) the battery rule applies
    DailyCapMB       int64   // 0 = no cap
    ServeParticipation bool  // the explicit serving switch (default true)
}

type Meter interface { // bytes charged against DailyCapMB
    Add(n int64)
    Used() int64
    ResetAtLocalMidnight(now time.Time, tz)
}

func Effective(p Policy, c Condition) Posture  // pure, testable
```

`Effective` is a pure function — the whole evaluation is table-driven and unit-testable without a device. The host (frontend FFI) supplies `Condition` observations; the engine never guesses.

## Metering — where bytes are counted

The countable spenders are the wire paths that already funnel through two seams:

- `wssConn.Publish` / `wssConn.Query` (dialer_wss.go) — outgoing bytes
- the pump's note ingest (DispatchSink.Keep / simIngest.deliver) — incoming bytes

A byte counter wraps `Dialer.Publish`/`Query` sends (len of the marshaled envelope) and delivered notes (len(note.Raw)). Media/webRTC is OUT of scope for the counter (its own cache budget screen exists; a webrtc fetch is user-initiated by definition).

Counter persistence: in-memory per day, checkpointed to `SettingsRepository` on change (throttled, once per minute) so a process death loses at most a minute. Local midnight resets (device TZ).

## Setting storage and change propagation

- Keys under `dataSaver.policy` (JSON Policy) and `dataSaver.usage` (JSON {day, usedBytes}) in `SettingsRepository` — the same KV retention/moderation use.
- A new host module op set on `net` (`netstate_host.go` pattern — host module because the policy spans the composition root's live components, exactly the reason `net.state` is a host op):
  - `net.dataSaver.get` → current Policy + effective posture + today's usage
  - `net.dataSaver.set` → validate + save + re-pace live components
  - `net.hostState` (extended Condition push from the frontend: metered/charging/battery, sent on change + on resume via the existing app_resume_observer pattern)
- Propagation: `applyResourcePolicy()` in the FFI root (the single place that owns netBackfill/netHealer/DispatchSink.Pace) re-reads the policy and re-paces: sink pacer rate swap (rate.Limiter is rebuilt, not mutated — SetLimit exists and is the intended use), sweep-gate flag the sweep loop checks per tick, healer tick interval, rotation batch vars. The net host's `dataSaver.get` is the diagnostic truth; no polling loop — posture changes arrive via the same event bridge push the frontend already drives.

## What the policy does NOT do

- No OS doze/job-scheduler integration (the engine is a library inside the host app; the host already owns background execution windows).
- No gate on live pump subscriptions or own-content emission (see table).
- No bandwidth shaping beyond the existing pacers; posture changes multiply/shrink existing budgets, never invent new throttles.
- No per-module UI sprawl: one settings screen, one policy.

## Frontend

Settings screen section "Data & battery" (`lib/modules/settings/data_saver_screen.dart`):
- Profile picker per condition: Unmetered (default full), Metered (three-choice segmented control: Full / Serve only / Quiet), Battery (threshold slider 10-50%, default 30), Charging = always full.
- Daily cap: number field (MB/day, 0 = off) + today's usage row (read from `net.dataSaver.get`).
- Serve-participation switch (default on), with the honest subtitle: "off stops answering other people's requests from this device".
- Screen reads/writes through `net.dataSaver.get/set`; the host pushes Condition updates on lifecycle change (resume/pause) and connectivity/battery plugin events if the host app already carries them — Flutter's connectivity_plus/battery_plus are NOT added this pass unless already in pubspec (check at implementation; the engine accepts absent signals as "unknown" and Effective falls back to the unmetered/full default — fail-open toward usefulness, fail-closed toward spend only when the user said so).

## Acceptance

1. Default policy = byte-for-byte today's behavior (the same sweep, pacer, healer shapes; covered by "saver off equals current behavior" spot check against the world-scale gate's timings).
2. `Effective` table is exhaustively unit-tested (every condition × policy shape).
3. Setting metered→quiet mid-run visibly stops sweeps within one sweep interval and resumes on unmetered — a sim-level test drives the policy source, not a device.
4. Daily cap exceeded → sweeps stop at once; midnight reset resumes them.
5. Serve participation off → Fulfiller declines discovery offers; nothing else changes.
6. Frontend screen renders and round-trips the policy; design-doctrine guard passes.
