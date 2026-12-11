//go:build js

package post

// ingestSessionBudget is the wasm tier's per-session ingest ceiling (the
// owner's 2026-12-11 direction: the wasm tier should hold less per
// session — the browser tab is not the node's archive). Every
// session-initiated ingest path multiplies into this: the widen queue's
// per-tag fetch is capped at one batch of this size, the tag-history
// backfill at one batch per pinned tag, the pump's live tail rides on
// top. The seal keeps the feed fresh (newest first); older history
// stays on the relays and fills in through the scroll's wantlist
// backfill — the user reads the top, not the archive.
const ingestSessionBudget = 30
