# Session report: 2026-10-17 (overnight autonomous run)

Scope set before the run: backlog item 2 (edit-as-new-edition +
delete), backlog item 3 (block-and-report), then review-polish
rounds on whatever the reviews surfaced. All work landed as one jj
change per ticket, both review axes (spec + standards) run before
each commit. Not thesis text.

## Completed, in stack order

### 1. Post lifecycle (backlog item 2)

**`8cd558f1` — ticket 01: edit-as-new-edition.** Editing an existing
post publishes a fresh Nostr event referencing the old one (edition
edges), replacing the displayed content everywhere it is held.

**`9ae15b4517` — ticket 02: post.delete.** NIP-09 kind:5 deletion:
signs the deletion, applies locally first (publish failure degrades
to `published:false`), one repository transaction walks the held
comment tree with the own-comment exception, ratings cascade per the
schema's FK design. Ingest honors a kind:5 only when its signer is
the target's author. The review caught the ingest keying bug (own-
comment exception keyed on the local user instead of the remote
deleter) before it shipped. Frontend: Delete row on own posts with
confirm dialog, optimistic drop, `onDeleted` wiring on feed/thread.

### 2. Block-and-report (backlog item 3)

**`2dee35a432` — spec.** `.scratch/block-and-report/spec.md` + two
tickets, surveyed against code first.

**`c1df5048fb` — ticket 01: person mute.** Local-first NIP-51
kind:10000 replaceable list: `blocked_people` is local-authoritative,
mirrored to the wire for backup/device-restore only. Repository
gates: notes save refuses muted authors (no tombstone), DM save
refuses both directions, feed reads exclude muted in Go while the
deliberately-opened profile (ListByAuthor) stays unfiltered — the
unmute lives there. Own-edition ingest runs through a version-anchor
guard (mute_list_versions) so relay echoes and restores cannot beat a
newer local commit. The review round caught three real bugs (created_
at stamped at build time, the echo race, a nested-tx deadlock) — all
fixed before commit.

**`05b49b127b` — ticket 02: report profile.** A person-targeted
kind:1985 NIP-32 label (p tag) through the same trust-weighted
machinery as post labels: `BuildForProfile`/`Parse` (both-targets
ambiguity resolved as post-target-wins), `person_labels` table,
`moderation.flagPerson`/`personFlags` ops, single-parse ingest
routing, profile Report button + trusted-only badge row. Deliberate
decisions recorded in the ticket: no tally tiers (a person label is
a badge for the reader, not a render effect), no self-label rule,
person report sheet vocabulary minus off-topic/nsfw/cw-*.

### 3. Review-polish round

**`f8d352061e` — both documented pre-existing test flakes fixed**
(test-only, each verified pre-existing at the parent commit in a
throwaway jj workspace before touching anything):
- rating `TestEndorsement_SameSecondTieIsArrivalOrderIndependent`
  (~50%): fresh identities per scenario meant the tie-break winner
  differed run to run. Restructured to one scenario, two observers,
  same signed events — the assertion now measures only delivery-order
  independence.
- rendezvous `TestWatermarkPublish_SecondPublishReplaces` (~10% at
  -count=3): `latest()` raced the async cadence/queue watermarks;
  both publishes now use the file's deterministic `findWatermark`
  triple search.
- Result: **first fully-green serial run of the backend tree in the
  feature's history.**

**`2d8782c09c` — apidocgen manifest-only invocation fixed.** The
ops-manifest write rode inside the `-out` branch after its early
return, so `-ops-out` alone printed markdown and exited without
writing the file — exactly the invocation the frontend contract
conformance gate uses, and the bug two earlier tickets worked around
with throwaway `-out` files. The two outputs are now independent;
both invocation shapes re-verified against the current tree.

**`b5e15c52d3` — ticket close-out.** post-lifecycle 02's gotcha note
now points at the fix below it instead of describing a live bug.

## Verification state at end of run

- Full backend tree green serially (after the flake fixes).
- 373 frontend tests green; `flutter analyze` at the 8-info baseline.
- Frontend contract conformance gate green (re-run after the
  apidocgen fix).
- gofmt clean on touched files; sqlc queries ASCII-only.
- Repositories: only the default workspace remains (both throwaway
  flake-verification workspaces forgotten and removed); working
  copy clean.

## Open items awaiting the user (see questions report)

- Muted-labeler filtering (spec sentence without an implementation —
  recorded in ticket 02, needs a decision).
- The four grilling tickets in main-functions-readiness 07-09 and
  the deferred nos2x live acceptance pass.
- network-map-v2 ticket 05 untouched per standing instruction.
