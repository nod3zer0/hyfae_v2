# 05: Flagged profile, migration claim, and a tally the reader can use

Type: task
Status: done 2026-10-29 (account-screen verbs, flagged profile, both migration
  sides, the tally as a pair; no feed badge — the batch read it would need does
  not exist, see "What did not land")
Blocked by: 04
ADR: 0041

Write the copy before the widgets. The design doctrine applies to all of it —
read `docs/agents/design-doctrine.md` first, and `design_doctrine_guard_test.dart`
plus `theme_contrast_test.dart` run in the normal suite.

## Scope

- **A control the reader can find while panicking**: "my account is compromised"
  on the account screen beside the recovery row (`account_screen.dart:161-169`),
  not three settings deep. Confirmation names the consequence before it signs.
- **Flagged state on a profile and in feeds**: visible, and the profile stays
  readable so attestation can happen. Not a blank page — a blank page is what
  makes a false alarm indistinguishable from a outage.
- **The migration claim shown on both sides**: old profile points at the new
  identity, new profile says where it came from.
- **The tally, recomputed locally**, with its denominator: "20 of the 24 people
  you trust on this topic believe this". "20 attest" alone is not a thing a reader
  can act on, and a number supplied by the claimant is not a number.

## Rules

- Never render the compromised key's own affirmation of a successor. Denial from
  it is meaningful and may be surfaced; agreement is attacker-supplied data shown
  as reassurance, which is the vulnerability the whole design turns on
  (ADR 0041).
- Copy states what this cannot do: nothing already delivered is retracted, and no
  other client honours any of it.
- Recovery restores a network, not an audience — the copy must not imply that a
  migrated account picks up where the old one left off with strangers.

## Tests

- Widget tests against a projected quarantine: flagged banner present, follow
  button state, tally rendered from fixtures, and a fixture where the claim
  carries a fake count that must not appear.
- Contrast and doctrine gates over the new states, including the flagged/warning
  colour pairing.
- No emoji, no raw colours, no one-sided borders on the flag treatment (the
  guards enforce all three).

## Comments

**2026-10-29 — landed.** Copy first, then the widgets, as this file asked.

**The contract.** `moderation.declareCompromised`, `claimMigration`,
`attestMigration` and `identityStatus` joined `BackendEndpoints` and its
`moduleOps` list, so `backend_contract_conformance_test.dart` now fails if a Dart
call names an operation the manifest does not have. `lib/shared/providers/
identity_status_provider.dart` is the parse: a `FutureProvider.autoDispose.family`
in `personFlagsProvider`'s shape (nothing to write; the three verbs invalidate and
let the next read re-derive). It carries **both** numbers of the tally as separate
fields and refuses to hold a third: there is no field for attestations signed by
the old key or by the successor, because the engine does not count them at all
(ADR 0041 — a key may deny claims about itself and may never authorise them) and a
Dart field for that number would be a place to render reassurance the attacker
wrote.

**Copy.** 32 new keys in both locales, each with a substantive `@key`
description in English; the cs-gap ratchet in `secret_store_guard_test.dart`
pins the English-only remainder, so an untranslated one fails the suite. Three
things the codegen taught that are worth keeping:

- a plural that asks ICU for its number with `#` renders the literal `#` in this
  pipeline — the count has to be a named placeholder (`{total}`), and
  `l10n_plural_categories_test.dart` already has a guard for exactly that, which
  is what caught my first draft;
- a placeholder called `new` makes gen-l10n emit `String f(String old, String
  new)` and crash the tool with a formatter error rather than a message about
  the ARB, so the pair is `{oldAccount}`/`{newAccount}`;
- literal apostrophes need doubling (`account''s`), which the en file already
  does elsewhere.

**The three verbs.** `_CompromisedSection` and `_ClaimMigrationSection` sit on the
account screen immediately below the recovery row, for every custody kind — the
alarm is a statement about the key whoever holds it may need to make, and an
extension-held key can be the one that leaks. Each one sets its in-flight flag
*before* opening its dialog, so a second tap cannot stack a second confirmation
over a signature that cannot be withdrawn; each reports the op's own `published`
field, so "the store kept it and no relay took it" is a different sentence from
"signed" — three times over, in `accountCompromisedStoredNotPublished`, because
the person waiting to be warned (or believed) is the same in all three cases.
There is no undo control anywhere in this ticket, and the confirm dialog says so
before signing rather than leaving it to be discovered after.

`claimMigration` is sent as **normalised hex**, never the pasted `npub1…`: the
value lands inside a label that every reader's derivation string-compares, and the
two spellings never match. `moderation.identityStatus` is asked on both ends of a
migration after any write, so the card a reader just changed is the one that
redraws.

**The profile.** `lib/modules/profile/identity_state_section.dart`, placed
*above* the follow and friend-request buttons rather than down with the person
labels: it is a fact about the key those verbs act on. It renders the alarm, then
one card per stated relationship, on both sides of the pair, with the tally
(`profileMigrationTally`) as "you trust N of the M people who signed for it", the
unclaimed case named as somebody else's claim, the flight case named as a flight,
and `profileMigrationOldKeySilent` on the old side — the sentence that tells a
reader looking for the victim's opinion of their own successor where to stop
looking, since that signature is excluded rather than missing.

**Verification.** `flutter analyze` clean on every file touched. Full
`flutter test`: **619 passed** — 594 before, 25 new in
`test/identity_status_test.dart`. Among the new ones: the pair renders so a
payload-inflated count cannot arrive as reassurance (`9999` in the fixture
appears nowhere on screen); a flagged profile still offers its connect verbs and
its content; `published: false` never reads as success on any of the three verbs;
a pasted npub leaves as hex; a bad one never leaves; declining signs nothing and
leaves the control live.

**What did not land.**

- **No feed badge.** This file asked for the flagged state "in feeds" too. There
  is no honest way to do it from Dart today: `identityStatus` is one-key-per-call
  and the manifest has no batch identity read, so a per-card lookup would be a
  request per visible post. The feed effect itself is real and Go-side —
  `Post.dropFrozenAuthors` (`post/post.go:2231`) is called from the three
  note-gathering paths (`post.go:2309`, `:2336`, `:2369`, inside
  `moderateUntagged`/`detachOffTopic`/`detachOffTopicSet`, themselves called from
  the read handlers at `:2020`, `:2056`, `:2138`, `:2530`) and drops a flagged
  author's notes before the per-note effect pass. So the profile's
  `profileCompromisedFeedNote` states something true — checked against those call
  sites, not assumed — and the missing part is only the in-feed *marker*. It needs
  a new op (a batch `identityStatus` over the page's authors); inventing a Dart
  wire contract for it is out of this ticket's scope, so it is named here instead.
- **No "you already signed this" state on the vouch button.** `Migration` reports
  counts, not who attested, so Dart cannot tell a reader their own signature is
  already among them; re-tapping files a second label. Making that visible means a
  field on the Go read (`attestedBySelf`), which is a contract change.
- The tier this runs on is desktop/browser. The custody question — whether an
  extension-signed account can actually complete these three ops — follows the
  same reasoning the mute and follow buttons already do (the engine signs, or the
  whole app could not publish), but it is not exercised by any test on this
  branch.

**Still open, named rather than forgotten.**

- The render claims on the new surfaces — the amber banner over `surface`, the
  migration card at 320 logical px, the tally sentence's wrap — are **UNMEASURED**
  (no browser on this host; see `docs/agents/design-doctrine.md`). The doctrine
  guard and `theme_contrast_test` run in the normal suite over the token values,
  which is a different claim.
- When `identityStatus` fails or has not answered, the profile shows nothing at
  all. That is the deliberate cost, written into the widget's own comment: a red
  warning on every failed read puts an outage-shaped flag on an innocent author.
  The consequence is that *no* banner is not evidence of no flag, and nothing in
  the UI says otherwise.
- The existing `account_screen_test.dart` fixtures were left alone: the screen now
  makes one more read, and un-fixture'd it fails quietly into "nothing to report",
  which every one of those tests still passes on. Its own `identityStatus` fixture
  lives in the new file instead.
