# report-honored-flags

The fame5 and fame6 overnight runs both printed "honors: nothing
applied" for every persona - and both times that was a measurement
failure, not a moderation fact (fame6's stores hold hundreds of
label rows per persona). Two stacked causes, both found in the
fame6 post-mortem:

1. The report's label sweep calls `moderation.postLabels` once per
   post per persona (~210K engine calls on fame6's ground set), and
   `tallyLabels` rehydrates the whole WoT trust graph on EVERY call.
2. `cmd/hyfsim`'s `writeReport` wraps the entire report - morning
   views included - in a 60-second context. The sweep alone cannot
   fit, and late in the budget even the morning feed reads starve.

Fix: a batched `moderation.postLabelsBatch` op (one rehydration per
call, per-post resilience, per-post err field), the report switched
to it (one call per persona), and a realistic report budget (15
minutes). Then fame6's frozen stores can be re-reported offline:
`hyfsim resume runs/fame6 --max-turns <current>` runs zero turns and
regenerates report.md/metrics.json, recovering the measurement the
run already paid for.
