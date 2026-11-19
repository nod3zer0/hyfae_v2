# Ticket 01 - 256 KiB event size cap (security H3)

Owner decision: 256 KiB flat at the engine ingest seam; no large-kind
exemption (wiki/community are deleted at boot). Label value/reason
capped at 1 KB at parse.

- DeliverEvent rejects events whose JSON size exceeds 256 KiB
- moderation parse: reject label value/reason over 1 KB

Status: implemented - engine seam cap (maxIngestEventSize) +
labels.WithinBudget at the moderation ingest seam; tests
TestEngine_OversizedEventDroppedAtTheSeam and the moderation handler check.
