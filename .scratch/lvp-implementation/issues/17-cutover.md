# 17: Generate API doc and cut the app over

**What to build:** The Flutter app's move from the old engine to the new one, all at once. The API documentation the frontend relies on is generated from the module registry rather than hand-maintained, so it can't silently drift from what the backend actually does. The app is switched to the new engine only once friendship, tagged posting, comments, and wiki are all working on it — there is no intermediate state where the app talks to both engines at once. Navigation and screens for modules that were dropped (Reddit, market, stories) are removed; the module kept purely as a demonstration of the system's modularity (bazaar) keeps its screen.

**Blocked by:** 06, 09, 11, 13

**Status:** ready-for-agent

- [ ] The API documentation the frontend uses is produced from the module registry, not hand-written, and stays accurate as operations change.
- [ ] The Flutter app performs its full core workflow — add a friend, post with tags, comment, react, write a wiki article — entirely against the new engine.
- [ ] No code path in the app talks to the old engine after this ticket lands.
- [ ] Navigation entries and screens for dropped modules (Reddit, market, stories) are removed from the app.
- [ ] The showcase module's screen remains present and functional, demonstrating the new module contract.
