# 07: Flat tags, dual wire representation, tag feed

**What to build:** Tagging for posts, and a feed scoped to a tag. Tags are flat — no hierarchy, no parent/child relationship between tags. A post can carry multiple tags and is discoverable through each independently. Tags are published two ways depending on their job: as an ordinary tag on the post itself (so any standard Nostr client, not just Hyfae, can find posts in that tag), and, only where something needs to reference a tag as a distinct object rather than just filter by it, as a dedicated reference. Near-duplicate tags (e.g. differently-cased or trivially different spellings of the same community) are not merged by an automatic rule beyond basic normalization — that's a separate, later concern.

A tag feed is a real, first-class view: given a tag, show the posts carrying it, ordered by recency for now (ranking by trust comes in a later ticket).

**Blocked by:** 06

**Status:** ready-for-agent

- [ ] A post can be created with one or more tags.
- [ ] A post tagged with multiple tags is discoverable via a feed query for any one of those tags.
- [ ] Tags are published in a form a standard, non-Hyfae Nostr client can already read and filter on.
- [ ] Viewing a tag produces a real feed of posts carrying it, not just a client-side filter over an already-loaded general feed.
- [ ] No hierarchical/parent-tag relationship exists anywhere in this implementation — a tag is a flat identifier.
