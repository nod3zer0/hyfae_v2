# Alternative verified media sources

Status: implementing

Media is identified by its declared sha256, not by whichever host supplied it.
Artists may publish several direct-file fallback URLs for an attachment. The
retrieval order remains local bytes, relay-signaled WebRTC, then declared HTTP
sources, with the primary imeta URL last in that HTTP tier. Platform scraping
and page extractors are out of scope: a source serves the exact blob bytes or it
is an ordinary link, not a media mirror.

The ordered list has a small bound, is normalized and deduplicated, and every
HTTP candidate passes the existing scheme, public-address, size, timeout, and
sha256 gates. A failed source never prevents the next candidate. A fallback URL
does not grant access to private media; encrypted media keeps its own audience
and key-distribution rules.

Tickets:
1. `01-multiple-verified-fallback-urls.md` — wire/model/ladder cutover and tests.
2. Static export from the personal availability node, tracked under
   `.scratch/headless-node/`.
