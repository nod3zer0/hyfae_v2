# 05 — Device-local blocked objects

`Type: task` `Status: resolved`

Mirror the blocked-tags map: device-local blocked objects (kind+value),
strike census rows, shadow subscribed feeds, block/unblock operations,
tests.

## Answer

Done. `blocked_objects` table (url|sha256 check), block/unblock/blocked
ops on the post module, census flags the row, `ListByObjectObserved`
enforces the empty slice at the read (one enforcement point).
Tests in both layers.
