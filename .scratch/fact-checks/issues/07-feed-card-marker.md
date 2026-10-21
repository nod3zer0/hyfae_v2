# 07: feed cards carry an attached-check marker

Type: task
Status: todo
Blocked by: 06

The post card's wire shape gains a compact attached-check summary
(owner's Q8): attachment presence, the top check's verdict tier, and
revised recency — e.g. the shape behind `📎 atlas · revised 2h ago`.
Purpose: the verdict reaches people who never open the post, and the
composition engine gains a future ranking signal.

Backend: `PostWithEngagement` gains an optional field filled in the
feed path (the `attachEngagement` precedent — capped page only, one
grouped lookup over the page's post ids against `post_wiki_context`
plus each attachment's tally tier from ticket 06's interface).

Frontend rendering rides ticket 09; the wire field is optional so
nothing breaks without it.

Tests: a post with an attached article carries the marker with the
right tier; a post with none omits it; the field degrades when the
community tally interface is absent (no community module registered).
