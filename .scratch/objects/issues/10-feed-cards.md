# 10 — Feed trend cards for objects

`Type: task` `Status: resolved`

Feed gains object trend cards (tag activity card pattern): link cards show
fetched preview (title, host, thumbnail if og:image), media cards show
thumbnail from the media plane; tap opens the object's feed slice.

## Answer

Done. `FeedObjectEntry` in the interleave (tags first, objects after,
same 6-post cadence and eligibility), `ObjectActivityCard` (the tag
card's spore sibling: overline, object name, held count scoped to the
network, Join/Leave subscribing), feed screen renders the branch and
opens the object slice in place. Tests: `feed_tailoring_objects_test.dart`.
Note: link cards render host + post count; OG previews render on the
Objects slice surface via preview.get in a follow-up polish card if the
owner wants them inline on the trend card too — the backend op exists.

## Follow-up (same session)

The preview leg landed too: `linkPreviewProvider` reads the backend's
preview.get cache (the app never fetches itself), and the link trend
card shows the fetched title with the host as the fallback — failed
fetches render the host, never a fake title. Media cards keep the
hash + slice thumbnail. The "follow-up polish" note above is
superseded.
