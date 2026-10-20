# 01: Batch the honored-flags label sweep and re-report fame6

Type: task
Status: done

`moderation.postLabelsBatch` (request: postIds[]) classifies many
posts' label tiers in one call: rehydrate the WoT graph once, reuse
it for every post (tallyLabels split into rehydrate + per-post
tallyLabelsWith), per-post err field so one bad post never fails
the batch. report.go's ground-set loop becomes one ActJSON call per
persona; per-post failures still land in the checkErrors invariant.
cmd/hyfsim writeReport budget 1m -> 15m. apidoc regen (new op).

Then: `go run ./cmd/hyfsim resume runs/fame6 --max-turns 5342`
(zero new turns) regenerates the fame6 report from its frozen
stores; verify honors go from "nothing applied" (unmeasured) to
real per-persona applied counts.

Tests: batch op agrees with per-post postLabels; failed batch lands
in checkErrors; existing report tests stay green.

Commit: `feat(moderation): batch label reads so honored flags are measurable`
