# Ticket 07 - moderateUntagged routes through FeedEffectsBatch (perf H2)

The All/discovery feeds still call per-note FeedEffects. Route through
p.effectsBatch.FeedEffectsBatch like the tag feeds; cap before effects
on the All path.

Status: implemented — moderateUntagged routes through effectsBatch.FeedEffectsBatch with the per-note fallback; the cap-before-effects reorder on the All path was DEFERRED (page-scoping hidden.addVerdicts changes the Hidden response semantics — needs its own UX check).
