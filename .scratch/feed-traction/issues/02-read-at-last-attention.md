# 02: read_at records last attention on re-report

Type: task
Status: done

The smallest ADR 0031-amending change, isolated: MarkRead keeps its
insert-or-ignore (so the Marked count still counts first impressions),
but an id whose insert returned 0 gets a read_at touch. Effect: a
re-attended post stops resurfacing until newer comments arrive. Engine
side is only the adapter loop; no module change.

Tests: re-report returns Marked 0 but read_at advanced.

Commit: `feat(post): read_at records last attention on re-report`
