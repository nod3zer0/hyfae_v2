# Ticket 10 - CoFlagStats memoized per batch (perf H5)

The pair memo is per-read; hoist to batch scope or group-prefetch.

Status: implemented — tallyLabelsWith takes a caller-owned pair memo; nil = fresh per-call memo (old behavior).
