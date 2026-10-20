# 03: Blend hot posts into the default feed order

Type: task
Status: done
Blocked by: 01

`orderFeed` weaves the newest-first candidate list with a hot list
(traction >= hotFloor 2 within hotWindow 72h, traction-desc, hotLimit 50)
at 2 fresh : 1 hot, called in all three handleFeed branches after the
per-viewer moderation pass, before the read pass. `req.Rank`/buildFeed
path untouched. PostWithEngagement gains CommentCount (attached on the
capped page). Fail-open on every traction read error. apidoc regen.

Tests: hot blend interleaves, quiet degradation to newest-first, feed
carries comment counts; watch the repost-suite order assertions
(acceptable churn if any — the new order is the feature).

Commit: `feat(post): blend hot posts into the default feed order`
