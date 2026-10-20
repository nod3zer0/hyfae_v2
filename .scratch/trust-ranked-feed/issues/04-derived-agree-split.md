# 04: Omitted AgreeSplit derives from the viewer's pool sizes

Type: task
Status: done

When the request omits `AgreeSplit` (zero), the server derives the
default from the viewer's actual pool sizes instead of the fixed
0.5: the split shifts toward the side with more candidates so the
quota does not degenerate into backfill, clamped to [0.25, 0.75].
An explicit client number wins exactly as today and is still
re-centered into (0,1) — a pure echo chamber stays inexpressible.

Tests: lopsided pools yield a shifted default within the clamp;
explicit AgreeSplit is byte-identical to today's behavior; clamp
bounds hold at empty agree pool.

Commit: `feat(post): derived agree split defaults to the viewer's pool shape`

Depends on 03 (pool sizes come from the stance-aware pools).
