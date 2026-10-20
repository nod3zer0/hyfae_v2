# 01: Trust-weighted pools and within-pool rank

Type: task
Status: done

`FeedRankParams` gains `TrustShare float64` (json `trustShare`,
default 0.3 when <= 0 or >= 1): within-pool order of the rated pools
becomes `score = (1-trustShare)*avgQuality + trustShare*trustInAuthor`
descending, where trustInAuthor comes from the already-rehydrated
WoT engine — `GetScore(tag, author)`, fallback to the untagged axis,
then the graph mean for the tag. BoD and stranger pools order by
author trust desc instead of recency (trust is the only signal they
carry). Store the trust value on `builderNote` during the
classification pass so the sort never re-queries.

Tests: two viewers with different trust in the same author get
different within-pool order on equal-quality posts; BoD/stranger
ordering follows trust; `TrustShare` 0 reproduces today's
quality-only order exactly.

Commit: `feat(post): author trust ranks inside the builder pools`
