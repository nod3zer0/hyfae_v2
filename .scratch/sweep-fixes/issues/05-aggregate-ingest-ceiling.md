# Ticket 05 - Aggregate ingest ceiling (security M4)

Per-sender budgets do not bound a botnet of keys.

Status: implemented - EmissionLimiter.AllowAggregate (node-wide window
per kind, trusted traffic not counted) + BudgetAggregateIngest (100 per
EmissionWindow); called at the dm/comment gate seams; test in
emission_limiter_test.go.
