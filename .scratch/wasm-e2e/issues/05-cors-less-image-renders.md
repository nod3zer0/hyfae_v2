# 05 — Flow: CORS-less image renders in the feed (img fallback)

Status: resolved (resolved — byte fetch blocked (opaque/rejected) and img element renders, both asserted; the media.get arm was dropped deliberately (a no-ACAO origin is UNFETCHABLE by the rung — that is the premise, not a failure))
Blocked by: 01

## The ticket

The e2e pin for the avatar CORS fix (2026-12-06, `webHtmlElementStrategy:
fallback`). The live site loads cross-origin images whose hosts send no
Access-Control-Allow-Origin — under the byte-fetch default those die in
preflight and render the fallback mark instead of the picture.

## The shape

The harness's static server grows a second origin (a second port
serving the same handler WITHOUT the ACAO header — the same split the
2026-12-06 probe used: `/acao/` sends `*`, `/no-acao/` sends nothing).
The flow:

1. compose a post whose imeta url names the no-acao origin's image
   (the driver can seed the post through the engine op directly —
   `post.create` with media array carrying `{url: no-acao-url,
   sha256}` — composing through the UI is ticket 02's subject, not
   this one's; the render is what's under test);
2. the feed renders the post; the image region carries pixels —
   `pixelsDifferFromBackground` over the image area (the same helper
   ticket 03 uses).

## Acceptance

Green; and the negative control: the same post with
`WebHtmlElementStrategy.never` semantics (a build with the four call
sites reverted) shows the fallback mark, not pixels — run once by
hand, record, revert.

## Notes

- The `sha256` in the imeta must match the served bytes — the harness
  computes it (crypto.subtle in the page, or the driver's Dart side).
- The local server's port makes it cross-origin to the app's origin —
  exactly the live shape; same-origin would dodge the CORS path the
  test exists for.
