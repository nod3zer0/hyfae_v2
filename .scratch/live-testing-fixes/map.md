# Map: live-testing-fixes

## Notes

Bugs found while the user tests the app live, 2026-10-11, during the
network-map-v2 stack: "When clicking on tags in the expertise tab on
user profile it does nothing. It should show posts from those tags."
and "the home feed is empty although I have some friends in follows."
Plus the standing ask: "Also try testing other defined aspects of app
if they actually work and then fix it while I am away" — a module
audit for the same failure class (flows that look wired but are
behaviorally dead), whose findings land as their own tickets here.

## Tickets

- [01-tag-tap-and-friends-feed](issues/01-tag-tap-and-friends-feed.md)
  — done 2026-10-11: the user's two reported bugs.
- [02-social-comms-audit](issues/02-social-comms-audit.md)
  — done 2026-10-11: audit of dm/notifications/friendship/community/
  bazaar — comment-notification dead tap (rootId vs postId), the
  unreachable merge.handled label, the bazaar's inert Follow button
  removed, and the day-zero DM entry (chat action on profiles).
- [03-wiki-trust-profile-audit](issues/03-wiki-trust-profile-audit.md)
  — done 2026-10-11: audit of wiki/profile/trust — the corrections
  tab's hardcoded samples replaced with real rating history, the
  merge-request thread bridge (resolveRoot third leg + surfaced
  comment failures + list pull-to-refresh), the ghost-node fetch
  (8818 kind + anchor lowercase key + the SetDTagSearcher hook so
  peers can answer d-tag wants), tappable wiki-graph backlinks,
  and the dedicated wiki.byDTag op for wikilink resolution.
- [04-feed-search-settings-audit](issues/04-feed-search-settings-audit.md)
  — done 2026-10-12: audit of feed/search/settings/media — the post
  language key (serializer read 'Lang', the wire emits lowercase
  'lang' — the understood-languages filter, the language chip, and
  edition display all dead behind it), the composer's inert intent
  compass (now rates the mentioned post on submit, the thread
  screen's rule), the filter FAB promising composition on
  recency-first slices (now composing-slices only), the backfill
  bar spinning forever (now degrades to an honest still-fetching
  state after 30s), the stale hardcoded version tile (now reads
  the real build version), and the dead MediaPlane.stats method
  (dropped; the op stays in the manifest). Search came back fully
  green.
