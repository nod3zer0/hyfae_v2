# 32: Push delivery — give modules a way to tell the app something happened

**What to build:** v3 has no push delivery at all, and it is load-bearing on
three surfaces. `cmd/hyfae_ffi/engine.go:126-132` says so in its own comment —
"Module-initiated push events have no delivery mechanism yet… wiring push
delivery is future work" — and `module.MemoryNotifier` (the engine's default) only
appends to an in-memory slice no transport ever drains. The FFI shim emits exactly
three event types: `result`, `ack`, `error`. Everything the old app treated as a
push is therefore dead code: five `wiki_article.new` handlers,
`wiki_endorsement.new`, `wiki_merge_request.new`/`.response`, `comment.new`,
`chat_update`, `relay/negotiation.update`, and a commented-out `event.new`. The
cutover batch (tickets 22/26/28/31) deletes these handlers and standardizes the
affected lists on explicit refresh/polling — friendship's 5 s poll with its
generation counter (ticket 17) is the working precedent — which is honest but
fundamentally a latency compromise. This ticket is the thing that replaces the
compromise, scoped as a *design* first: it decides who emits, which events, over
what channel, with what backpressure.

It also finally serves the glossary's **Notifier** term (an author-aware "this
happened to *you*" alert, distinct from a feed refresh) which currently has no
implementation behind it at all.

**Blocked by:** None — it's backend-internal, independent of the vocabulary
cutover. But it should land *before* ticket 31 Phase 2 (chat), which is the
surface most hurt by poll-only.

**Status:** open

- [ ] **Design questions answered before code, written down:**
      (1) Which events are worth a push at all — Notifier-grade personal events
      (comment on your post, reaction, accepted friend request, incoming merge
      request) versus ambient feed churn that polling handles fine? A push channel
      for everything is a poll with extra steps.
      (2) Who emits — modules call a `Notifier` port the engine owns, or the
      engine derives pushes from events it already routes?
      (3) Transport — drain `MemoryNotifier` onto the existing FFI event callback
      (one channel, ordered, but shares backpressure with request/response), or a
      second callback registered via a `hy_set_push_callback`-style export?
      (4) Backpressure/coalescing when the UI is backgrounded.
- [ ] `module.MemoryNotifier` becomes more than a placeholder, or is replaced; its
      own doc comment ("a reasonable default before persistence/push delivery
      lands") is this ticket's mandate.
- [ ] `cmd/hyfae_ffi/engine.go` shim gains the chosen push path; the
      "no delivery mechanism yet" comment is updated or removed.
- [ ] A push event carries enough to route on the Dart side without a follow-up
      query (module, operation/name, the subject id), matching how the glossary
      describes **Notifier** — surfaces an already-received event locally, never
      itself delivers over the network.
- [ ] Dart: the surfaces with a real-time product need re-subscribe to pushes —
      friend requests can drop the 5 s poll (17's generation-counter comment points
      here), merge-request inbox, and whichever Notifier surface the design names.
- [ ] Reconnect/replay semantics documented: what a push the app missed while
      backgrounded does (re-query on resume is acceptable and should be said, not
      left to chance).
- [ ] This decision is ADR-worthy (hard to reverse once modules call it; a future
      reader will ask why this shape over polling; real alternatives) — write
      `docs/adr/` entry alongside the code.

## Comments
