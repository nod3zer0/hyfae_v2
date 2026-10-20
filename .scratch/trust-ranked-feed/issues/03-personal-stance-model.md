# 03: Personal stance model pools and sorts by the viewer's own agreement

Type: task
Status: open

Repository: one grouped query per feed call over the viewer's own
ratings joined to note authors (and tags) — per (tag, author)
average agreement and count, plus per-author overall and per-tag
means as fallbacks. No per-id loops.

Builder: pool membership for a post the viewer has rated uses the
viewer's own agreement sign (not the crowd's AvgAgreement). An
unrated post pools by predicted agreement — fallback ladder
author-in-tag, author-any-tag, tag mean, 0 — and the BoD/stranger
pools order by abs(prediction) desc (most-confident first). The
prediction is a private sort key: never on the wire card, never
propagated (ADR 0009 amendment, ADR 0033).

Tests: viewer-rated post pools by own sign even when the crowd leans
the other way; unrated post by a consistently-agreed-with author
pools agreeing; fallback ladder hits author-then-tag; nothing on the
card exposes a prediction.

Commit: `feat(post): the viewer's own stances pool and sort the composed feed`

Depends on 01 (builderNote shape).
