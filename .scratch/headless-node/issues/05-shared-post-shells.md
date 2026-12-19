# 05: Per-post static link shells and unfurl metadata

Status: resolved

Given a Flutter web bundle, export copies it and emits `p/<nevent>/index.html`
for every signed kind-1 post. Each shell carries OG type/title/description,
optional image and URL, a no-script text fallback, and the ordinary anonymous
wasm route. This removes the need for a second server-side HTML renderer and
lets social platforms unfurl shared posts before the wasm client boots.

Verified by an export test covering bytes, OG content, and asset paths.
