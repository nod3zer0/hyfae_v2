# 35: Feed shows nothing + mobile "Null is not a subtype of type String" crash

**What to build:** A bug report, not a feature: the user added
`wss://nrl.ceskar.xyz` as a relay, but (a) no posts show in the feed even
after the add, and (b) the user's own posts don't appear either, and
(c) the mobile app shows an error "Null is not a subtype of type String"
(a Dart null-to-non-nullable-String cast failure — some provider is
reading a JSON field as `String` when the backend sends `null`).

**Blocked by:** 31 phase 2 (currently in progress — finish the DM module
first, then this).

**Status:** filed 2026-09-20 from a user report mid-session; unhandled

## Investigation checklist

- [ ] Reproduce locally: add `wss://nrl.ceskar.xyz`, post, watch the feed.
- [ ] The "Null is not a subtype of type String" stack: run the app,
      capture the actual stack trace (it names the provider/line). Prime
      suspects: a `json['x'] as String` on a field the v3 backend
      legitimately omits (e.g. optional fields like
      `parentAuthor`/`replyTo` on notes, media CIDs, friendship fields)
      — ticket 17's Phase B notes already recorded five repository
      structs that marshaled PascalCase before the json-tag fix, so
      shape drift between backend responses and Dart casts is an
      established failure class here.
- [ ] Feed empty even after adding a relay: check whether the standing
      wire subscription (ADR 0024) picks up manually-pinned relays. The
      known limitation in ADR 0024 says newly-converged relays are NOT
      subscribed until the next init — a *manually pinned* relay may hit
      the same gap if the pump is stood up before relay.add lands, or
      if the pump's plan (Rendezvous + bootstrap) never includes the
      user's pins. Also check `ConnectionManager.Subscribe`'s plan for
      a kinds-only filter: it falls back to `DefaultBootstrapRelays`
      when the plan is empty — do the user's pinned relays make it into
      that plan at all?
- [ ] Own posts not showing: the local echo path — does `post.create`
      publish and does the local feed query (post.feed) return
      locally-authored notes? If the store has the note but the feed
      query filters it out (tag filter? author filter?), find which
      predicate excludes it. If the store does NOT have it, the
      publish path is dropping it (relay plan empty for a tagged/untagged
      post? publish failure swallowed as success?).
- [ ] Check whether relay-add actually persists + dials:
      `TestRelayPinsSurviveFfiRestart` covers persistence; does the
      *live* subscription get re-planned onto the new pin without an
      app restart? If not, that's a real gap (UX shows the relay as
      added, engine never subscribes to it this session).

## Notes

Filed from a mid-session user message; the user will look at results
later. Anything ambiguous should be recorded here rather than asked.
