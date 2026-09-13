# 11: Unify discussion onto comments

**What to build:** One comment primitive for discussing or arguing about anything — a post, a wiki article, or another comment — replacing every other ad hoc reply mechanism. A comment is freeform at write time: no required stance field, no mandatory source/citation. Comments become a first-class tag-credit target exactly like posts: rating a comment updates the commenter's per-tag trust the same way rating a post does (ticket 08's mechanism extends to reach comments, not a second parallel mechanism).

**Blocked by:** 08

**Status:** ready-for-agent

- [ ] A comment can be created on a post, on a wiki article, and on another comment, using the same mechanism in all three cases.
- [ ] No separate, bespoke reply mechanism remains for posts specifically — any old post-only reply path is removed, not kept alongside the unified one.
- [ ] A comment can be rated the same way a post can, and rating it updates the commenter's per-tag trust.
- [ ] Nothing about the comment-creation flow requires a stance, source, or citation field.
