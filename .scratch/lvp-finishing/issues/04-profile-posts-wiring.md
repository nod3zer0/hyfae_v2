# 04: Profile — my posts wiring

**What to build:** The profile's own-posts section is a hardcoded
placeholder — `profile_screen.dart:468-477` renders
'— your posts will appear here —' with a `// TODO: Backend hook - fetch
posts by authorPubkey`; no backend call is made at all (external users'
posts are also never fetched). This is NOT the ticket-35 feed class: the
fix is new UI wiring, not a query fix.

- Wire the own-posts section to `post.feed {authors: [selfPubkey]}`
  (the author-filtered path already exists and works — Friends tab uses
  it). Render with the existing post-card widgets.
- External profiles: same call with the viewed pubkey, so profile
  navigation from feed/tap-on-author shows their posts.
- When the shelf-mentions track lands its `post.shelf` op, this wiring
  migrates to it (shelf = author + optional tag filter over the same
  seam) — build the provider so the op swap is one line.

**Status:** unstarted
