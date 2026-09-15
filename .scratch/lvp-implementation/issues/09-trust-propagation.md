# 09: Trust propagation

**What to build:** How a user's view of someone they haven't personally rated is shaped by their friends' opinions. Quality propagates: if you haven't rated someone yourself, your effective view of their quality in a tag is informed by your direct friends' own ratings of them, weighted by how much you trust each friend's judgment, damped so it doesn't grow without bound as someone accumulates more friends. This computation happens locally from opinions your friends already shared with you directly — nothing is relayed through a chain of people, and nothing loops back on itself.

Agreement does **not** propagate. There is no derived or estimated "you would probably agree with this" value for anyone. When a view wants to show agreement for something the user hasn't personally rated, it shows their friends' real, directly-stated agreement values — ordered so more-trusted friends' opinions surface first — never blended into one synthetic number attributed to the viewer.

**Blocked by:** 08

**Status:** ready-for-agent

- [x] A user's effective quality view of someone they haven't rated reflects their direct friends' own quality ratings, weighted by trust in each friend.
- [x] Quality's propagated value stays bounded and comparable regardless of how many friends contribute to it — a user with many friends doesn't trivially outscore one with few.
- [x] No relaying occurs — a user only ever computes from opinions their own direct friends broadcast to them, never from a friend's friend's opinion passed along.
- [x] There is no code path that computes or displays a derived/estimated agreement value for content a user hasn't personally rated.
- [x] A view showing "your friends' opinions" on something displays real, individually-attributed agreement values, ordered by trust, not merged into a single number.

## Done

Activated the previously-unused peerMatrix half of the existing `wot.WoTEngine` (built earlier but only ever fed via `selfVector` in ticket 08): a "trust-share" gift-wrapped rumor (kind 8803), broadcast to every accepted friend individually — "own-opinion broadcast," mirroring the pre-v3 `friendship.ShareTrustData` design ADR 0009 cites — carrying this node's entire current self vector, debounced/coalesced via a new `Rating.Run` (the module now implements `module.Worker`). Inbound, a new subscription verifies the sender is an accepted friend before honoring anything, then feeds `IngestBulk`. `friendAgreements` shows each direct friend's real, individually-attributed agreement on a post, ordered by this node's own trust in them.

**A real, pre-existing formula bug found and fixed, decided with the user first**: `wot.WoTEngine`'s transitive-trust term was a raw, unbounded sum over contributing peers, directly violating this ticket's own boundedness requirement (50 friends reporting the same opinion would outscore 1 friend reporting it by 50x). Changed to a trust-weighted average, still scaled by W2·W3. Updated the existing tests that asserted the old raw-sum values (hand-recomputed, verified independently in review) and added a dedicated test proving 50 friends don't outscore 1.

Code review found 5 more issues; resolved:

- **Peer matrix never rehydrated**: `Provision` reloaded `LoadSelfVector` but never `LoadPeerMatrix`, so every Restart (or process boot) silently discarded every friend's already-ingested propagated trust, contradicting the module's own doc comment claiming a fresh reload was "always safe and correct." Fixed by also loading and re-ingesting the peer matrix, materializing self-trust first so `IngestBulk`'s own gatekeeping sees it. Added a regression test proving propagated trust survives a Restart.
- **Retracted peer opinions lingered forever**: `IngestBulk` only merged entries into a sender's row, never removed ones missing from a later payload — but every trust-share is a full snapshot, not a diff, so a friend retracting a rating left the stale value permanently in every receiver's peer matrix. Fixed by replacing a sender's entire row per tag on each ingest, documenting the one narrower residual gap (a tag disappearing from a sender's broadcast entirely, vs. a target disappearing from an active tag) that full snapshot-replacement alone can't distinguish from "no news."
- **A timer/defer leak in `Run`**: `defer timer.Stop()` sat inside the loop body, accumulating one uncalled defer per debounce burst for the module's entire (process-lifetime, in production) run. Fixed with a single top-level deferred cleanup instead.
- **`TrustShareDebounce` read repeatedly from a mutable package var**: safe today only because of implicit test-ordering, not enforced. Fixed by having `Run` read it exactly once at startup — a test's override now provably happens-before the goroutine that would read it, via the same happens-before edge `engine.New` → `go Run()` already provides.
- **Growing double-decrypt cost**: `ingestTrustShare` and friendship's own gift-wrap subscription now each `Open()` every gift-wrap addressed to this node, discarding the other's. Not fixed (a real engine-level dispatch refactor is out of proportion for a second occurrence of an already-accepted ticket-06 tradeoff) — documented clearly as worth solving generically once a third such module makes the cost concrete.

Full backend suite green (`go build ./...`, `go vet ./...`, `go test ./... -count=1`), and the `wot`/`rating`/`engine`/`standard` packages are race-clean.
