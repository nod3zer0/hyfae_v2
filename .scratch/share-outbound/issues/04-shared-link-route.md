# 04: Shared-link route

Status: resolved

`/p/<nevent>` and `hyfae://p/<nevent>` decode the same NIP-19 event pointer.
Anonymous web boots resolve through `post.fetchById` with relay hints and render
the post with create/login actions. Installed-app links open `PostScreen` with
those hints and a close action. Release shares use the repository Pages URL;
self-hosted deployments can override it.

Verified: URI and malformed-input tests, app-level anonymous route, populated and
missing event states, share flow, native post rescue, and analyzer.
