# 04: Alarm, attestation, and the viewer-local quarantine they imply

Type: task
Status: **implemented 2026-10-28** (engine side; the UI is ticket 05) — see
Comments for what "frozen weight" turned out to mean, and for one `must be true`
line this ticket did **not** implement as written
Blocked by: 03
ADR: 0041

## Scope

Engine-side, per whatever ticket 03 settled on:

- Publish the alarm from the account key (a control's op; the key is already in
  the running engine, which is the whole point — nothing to have saved).
- Publish and ingest attestations.
- **Derive** a per-viewer quarantine state from the events this viewer holds and
  this viewer's trust, rather than storing a flag. There is no global bit and none
  gets invented (ADR 0041).
- Freeze trust weight for a quarantined pubkey **as a vouching source**, not only
  as a posting source. This is the part that actually matters in a trust-ranked
  network: a stolen key with good history is a laundering machine, and suppressing
  its posts while leaving its endorsements live defends the wrong thing.

## Must be true when this closes

- The tally the UI will read is computed from received signatures. A
  self-reported count never enters the projection.
- An attestation from a quarantined key about its own successor contributes zero.
- A quarantined pubkey stays reachable — profile readable, DMs deliverable —
  because the conversation that clears the quarantine is delivered through those.
  Flagged out of feeds and recommendation, not deleted and not hidden wholesale.
- Feeds and `rank()` treat quarantine as *frozen weight*, distinguishable from
  zero weight, so an exonerated key resumes where it stopped instead of starting
  cold.

## Tests

- Derivation: alarm alone; claim alone; claim + attestations; claim attested by
  the quarantined key itself (contributes zero); attestation for an unknown key.
- Trust weighting is a pure function over (attestations held, viewer trust) so it
  can be tested without relays — follow the shape of the existing trust tests
  rather than standing up a network.
- Weight freeze actually blocks vouching: a rating or endorsement issued by a
  quarantined key does not move `rank()` for anyone.
- Reachability while flagged: a DM to a flagged key still lands.
- `jj status` before describing — `go test ./pkg/hyfsim` dirties `verification.json`.

## Comments

**2026-10-28 — implemented (engine side).** The wire contract is
`docs/nips/compromise-and-migration.md` (ticket 03); the code is
`modules/moderation/identity_state.go` (ops, derivation, the predicate) and
`modules/rating/quarantine.go` (the freeze's reader side).

**What landed.** Four ops on moderation — `declareCompromised`, `claimMigration`,
`attestMigration`, `identityStatus` — all riding kind:1985 labels, no new kind. The
quarantine is derived on read from the labels *this* viewer holds, never stored as
a bit, and exported as `Moderation.Quarantined` because the parties who must obey
it (rating, moderation's own vote ingest, post's feed) are not the flagged key.

**(a) "Freeze trust weight as a vouching source" = no further accrual, at three
sites.** `rating.ingestTrustShare`, `rating.ingestEndorsement` (the two places
where somebody else's testimony becomes this node's trust) and moderation's
foreign-vote accrual in the `moderation-votes` subscription. It is **not** a pinned
graph weight: nothing writes into the WoT's stored scores, so a flagged key's
*existing* standing keeps scoring exactly as before. That is the difference
between this and zeroing, and `TestQuarantine_TheFreezeDoesNotEraseHistory` pins it
deliberately — destroying the history would hand the attack its worst version
under the victim's own alarm. There is no `rank()` in this codebase to freeze; the
feed's ordering is `post.orderFeed` plus the builder, and neither is touched.

**(b) Feeds do drop a flagged author, and this was the last thing to land.**
`post.dropFrozenAuthors` runs at the head of the three per-viewer passes
(`moderateUntagged`, `detachOffTopic`, `detachOffTopicSet`) — which is all four feed
assembly sites — and asks moderation once per pass per distinct author through the
new `authorQuarantine` seam (`Moderation.FeedAuthorsHidden`). Batched because the
verdict follows the author, not the note. **Deliberate split in the kill-switch:**
the feed leg honours `moderation.effects` (a host that asked for badges-only gets
its feed whole, and one's own posts are never hidden); the vouching freeze does
**not**, because it is not a content effect a host opted out of — it is the reason
a copied key cannot launder itself through the WoT.

**(c) The tally's denominator is NOT this ticket's brief as written, and ADR 0041
has not been amended yet.** ADR 0041:76-77 wants "20 of the 24 people you trust
most on this topic". `migrationState` answers `Attestations` (attestation signers
this viewer holds, minus the successor and the named key, who count zero by
construction) and `TrustedAttestations` (of those, the ones carrying belief and not
themselves quarantined). There is no "top N on this topic" population to divide by:
`wot` exposes `Known(nodeID)` but no node enumeration, and a follows-based
denominator would let the numerator contain people outside it. Ticket 05 must render
the two numbers that exist, not the ADR's sentence — and either the ADR or
`migrationState` should be corrected rather than left contradicting each other.

**(d) `Tests` bullet 2 was not followed as written.** The tally is not a standalone
pure function; it is `migrationState`, and it is tested through the module harness
over `FakeNetwork` like every other trust test in the repo. No relay is stood up, so
the bullet's actual concern holds; its suggested shape does not.

**Tests, all passing:** 9 in `moderation/identity_state_test.go` (alarm wire shape
and self-signature rule, non-retractability incl. a namespace collision, claim
readable from both ends, the tally with its two zero-weight signers, the named key
never authorising its successor, feed exclusion incl. the viewer who does *not* hold
the alarm + kill-switch + direct-read-intact, DM reachability both directions,
impossible inputs) and 3 in `rating/quarantine_test.go` (frozen endorsement derives
nothing while a clean one derives the pinned 23/45, frozen trust-share does not
propagate while a clean one does, history survives). Both the freeze tests and the
feed test were checked for non-vacuity by disabling the gate and watching them fail.

**Not done here, deliberately:** nothing ingests these labels from relays beyond the
kind:1985 subscription moderation already had (no discovery sweep — see the NIP's
"Finding the events"), no UI (ticket 05), and the migration's NIP-06 account-index
rotation itself (ADR 0042) is untouched by this ticket.
