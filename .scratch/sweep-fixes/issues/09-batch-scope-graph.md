# Ticket 09 - Follow graph hoisted per batch (perf H4)

followGraph (1 + follows queries) runs per tallyLabelsWith call. Hoist
to one graph per page/batch via the tally seam.

Status: implemented — tallyLabelsWith takes the caller-built graph; hoisted per batch in FeedEffectsBatch, postLabelsBatch, both flagger-roster passes, and the hidden-log pass.
