# 02: Distrust floor demotes below-trust authors

Type: task
Status: done

`FeedRankParams` gains `DistrustFloor float64` (json `distrustFloor`,
default 0.15 when <= 0). A post whose author's trust (same lookup as
ticket 01) falls below the floor joins a new `distrusted` pool —
backfill-only, the same soft posture as `ratedBad` under the quality
floor: no default quota, enters only when the live pools cannot fill
the batch. `PoolDistrusted = "distrusted"` joins the stable pool
keys; unknown-key tolerance already covers old clients.

Tests: below-floor author lands in `distrusted` and appears only via
backfill; above-floor author unaffected; default floor value applies
when omitted.

Commit: `feat(post): distrust floor demotes low-trust authors to backfill`

Depends on 01 (shares the trust lookup on `builderNote`).
