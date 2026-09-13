# 12: Wiki on a non-replaceable revision kind

**What to build:** Wiki articles, ported onto the new substrate, using a wire format where publishing a new revision does not destroy the previous one. Each revision is its own immutable event; "the current version" of an article is a query over the revisions a client has, not something enforced by relays silently discarding everything but the newest. Articles are tagged like any other content (ticket 07's tagging applies here too) — a tag doesn't define or own an article; the article's own title/identifier does. Forking and merge-request flows carry over from the old wiki design, adjusted to point at specific immutable revisions rather than a single mutable slot.

**Blocked by:** 06, 07

**Status:** ready-for-agent

- [ ] Publishing a new revision of an article does not cause any relay to discard the previous revision.
- [ ] "Current revision" is computed by the client from whichever revisions it has, not guaranteed unique by the wire format itself.
- [ ] An article can carry tags and appears in the relevant tag feed(s), the same way a post does.
- [ ] Forking an article and proposing a merge both work, referencing specific immutable revisions.
- [ ] An old revision that a client already has locally remains fully readable even after newer revisions exist.
