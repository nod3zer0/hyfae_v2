# 01: retire friendship protocol; make trust-share public; collapse consumers to `followed`

Type: task
Status: resolved 2026-11-06

## Context

See `../spec.md` for the full decision and rationale. This ticket is the
backend half.

## Decision

1. **Trust-share (kind 8803) becomes a public, signed event** — the same
   wire posture as a rating. No NIP-59 seal/gift-wrap, no per-recipient
   envelope, no friend/follower audience computation at send time (every
   node simply publishes its own current per-tag evidence vector).
2. **Debounce stays, reframed as flood control.** Keep the existing
   coalescing window so a burst of rating changes doesn't produce a burst of
   trust-share events, but route emission through the generic emission-
   limiter (`backend/pkg/v3/network/emission_limiter.go`, flood-control
   ticket 01) rather than the bespoke privacy-motivated timer. Give trust-share
   its own named budget constant in `budgets.go`, per that file's "re-cut,
   don't share" convention.
3. **No audit/re-derivation mechanism.** Do not build a "recompute and
   compare" verifier — explicitly out of scope, decided during design review.
4. **Retire the friendship module and kind 30117 entirely**:
   `backend/pkg/v3/modules/friendship/` (module, handlers, bilateral accept/
   reject flow, gift-wrap usage), the kind constant, its repository table(s)
   and FFI operations.
5. **Collapse every remaining "accepted friend" consumer to plain `followed`**,
   confirmed via code trace to be exactly these, no others:
   - `backend/pkg/v3/modules/moderation/moderation.go` (`handleFriendFlags`,
     ~line 1061): switch from `ListByStatus(..., FriendshipAccepted)` to the
     follow-list read already used elsewhere in this module.
   - `backend/pkg/v3/modules/rating/rating.go`:
     - `broadcastTrustShare`'s recipient union (~line 379): deleted entirely
       per decision 1 — a public broadcast has no recipient list.
     - `trustedShareSender`/ingest-side gate (~line 1357): since trust-share
       is now public, this gate's job changes from "only accept from an
       accepted friend or followee" to whatever admission policy a public,
       unencrypted broadcast needs (trust-gating via `ServePolicy`-style
       verdict is the obvious candidate — check whether accepting an
       untrusted stranger's trust-share and just weighting it near-zero,
       consistent with how foreign votes are already handled elsewhere in
       this codebase, is preferable to an outright accept/reject gate).
     - `handleFriendAgreements` (~line 728, feeds `friend_split_badge.dart`):
       switch to `followed`.
     - The `Friend` bool decoration on trust-breakdown rows (~line 1012):
       switch to `followed`, or drop the field if it becomes redundant with
       something else the row already carries.
   - `backend/pkg/v3/modules/rendezvous/relaylist_publish.go`
     (`refreshTrustedFriends`, ticket 18's bootstrap-fallback work, today's
     session): switch its "trusted friends' relay lists" fallback source
     to followed authors' relay lists.
6. **Delete confirmed-dead code**: `backend/pkg/v3/network/p2p/swarm/service.go`'s
   `FriendPeerAddrs` and its `service_stub.go` (`nop2p`) twin — verified zero
   other callers.
7. `docs/adr/0023-custom-kinds-registry.md`: mark kind 30117 retired
   (number not reused), update kind 8803's row to reflect it's no longer a
   sealed-message kind (it moves out of that table's class into the public
   non-replaceable class alongside ratings/disputes).
8. Update or retire any ADR describing the friendship protocol's design
   rationale — mark it superseded, point at this ticket and the spec.

## Out of scope

- Any new bidirectional/scoped relationship concept — deferred to a future
  privacy feature (Circles), not this ticket.
- Any change to DM (kind 8821) or its gift-wrap usage — confirmed unaffected,
  DM gates only on mute status, never friendship.
- Any audit/dispute mechanism for trust-share honesty (decision 3).

## Testing

A published trust-share is readable by any subscriber, not just friends/
followers — no decrypt step, no recipient filtering. `handleFriendFlags`,
`handleFriendAgreements`, and the trust-breakdown `Friend` field all read
from the follow list, not a (now-deleted) friendship table. Repo-wide grep
confirms no leftover references to `Friendship`, kind 30117, or
`FriendshipAccepted` outside historical docs/ADR prose. `FriendPeerAddrs`
and its stub are gone with no new compile errors.

## Closeout (2026-11-06)

- Removed kind 30117, the friendship module/repository/FFI surface, and the
  dead swarm friend-address methods. DM kind 8821 remains gift-wrapped.
  Compatibility operation/field names such as `friendAgreements` and the
  trust-breakdown `friend` bit remain but now use follow semantics.
- Kind 8803 is a public signed, non-replaceable self-vector with the named
  `EmissionBudgetTrustShare = 12` flood-control budget. Incoming traffic is
  classified by `(pubkey, kind)`; bounded unknown-sender processing does not
  bypass `wot.IngestBulk` admission. Relay self-delivery is not peer evidence.
  The retirement and ADR 0050 document the public/trusted-input distinction.
- `go -C backend test -tags 'sqlite_fts5 nop2p' ./pkg/v3/... ./cmd/hyfae_ffi -count=1`
  passed. The relay package passed, and the relay round-trip regression passed
  100 consecutive runs after listener delivery was made deterministic in
  registration order. The feed's per-tag trust cache and hyfsim's FTS5 child
  build were also corrected and covered by the full runs.
- `go -C backend test -tags sqlite_fts5 ./... -count=1` passed every changed
  and consuming package, including all v3 packages and `cmd/hyfae_ffi`. It is
  **not fully green**: untouched `pkg/rtc` failed
  `TestPeerAskRejectsALyingServer/end_after_a_short_transfer` with a closed
  pipe. A focused `-count=20` rerun independently failed with an unexpected
  DATA-before-OK response. That separate RTC defect is not claimed as fixed
  or proven pre-existing here.
