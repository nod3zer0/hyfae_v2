# 05: hyfsim — reposts and resurfaced comments in the viewport

Type: task
Status: done
Blocked by: 03, 04

Prompt: post.repost example (share so your followers see it; twice is
a no-op). observe(): decode repostCount/repostedBySelf/read/resurfaced/
newComments/commentCount; compass additions [N reposts], [you reposted
this], [resurfaced: N new comments since you last saw it]; for
resurfaced posts render the latest 2 comments via comment.list as
indented lines. Driver: alreadyReposted dedup (turn-saving only, the
engine is idempotent). Report: PersonaEngagement{RepostsCast,
CommentsPosted} per persona.

Tests: prompt example pinned; observation renders resurfaced marker +
comment lines; repost dedup; report counts.

Commit: `feat(hyfsim): reposts and resurfaced comments in the persona viewport`
