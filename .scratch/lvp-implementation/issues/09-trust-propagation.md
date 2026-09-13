# 09: Trust propagation

**What to build:** How a user's view of someone they haven't personally rated is shaped by their friends' opinions. Quality propagates: if you haven't rated someone yourself, your effective view of their quality in a tag is informed by your direct friends' own ratings of them, weighted by how much you trust each friend's judgment, damped so it doesn't grow without bound as someone accumulates more friends. This computation happens locally from opinions your friends already shared with you directly — nothing is relayed through a chain of people, and nothing loops back on itself.

Agreement does **not** propagate. There is no derived or estimated "you would probably agree with this" value for anyone. When a view wants to show agreement for something the user hasn't personally rated, it shows their friends' real, directly-stated agreement values — ordered so more-trusted friends' opinions surface first — never blended into one synthetic number attributed to the viewer.

**Blocked by:** 08

**Status:** ready-for-agent

- [ ] A user's effective quality view of someone they haven't rated reflects their direct friends' own quality ratings, weighted by trust in each friend.
- [ ] Quality's propagated value stays bounded and comparable regardless of how many friends contribute to it — a user with many friends doesn't trivially outscore one with few.
- [ ] No relaying occurs — a user only ever computes from opinions their own direct friends broadcast to them, never from a friend's friend's opinion passed along.
- [ ] There is no code path that computes or displays a derived/estimated agreement value for content a user hasn't personally rated.
- [ ] A view showing "your friends' opinions" on something displays real, individually-attributed agreement values, ordered by trust, not merged into a single number.
