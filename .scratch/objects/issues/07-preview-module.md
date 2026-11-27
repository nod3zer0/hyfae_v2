# 07 — Preview module: OG fetch + cache

`Type: task` `Status: resolved`

New backend module: OG metadata (title, description, og:image URL) for
link objects, fetched on read (render-time trigger from frontend), plain
GET no cookies/JS, short timeout, one cached row per normalized URL,
LRU-capped. Operation `preview.get` (+`preview.getMany` for cards).
Tests with httptest server.

## Answer

Done. `modules/preview` (module id `preview`, op `get`): batch cache
read, fetch-on-miss under an 8s budget with 5s per-fetch timeout and
512KB cap, plain GET no cookies, non-public addresses refused
(AllowPrivate for the sim tier), failed rows negative-cached (1h TTL),
successful rows 7d TTL, LRU-capped 500-row table `url_previews`.
Registered in the standard manifest; API.md/BACKEND_API regenerated;
architecture census row added. Tests: httptest fetch/cache/negative/
budget/refusal.
