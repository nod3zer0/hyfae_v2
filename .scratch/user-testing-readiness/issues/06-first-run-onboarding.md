# 06: First-run onboarding: what this app actually does

Type: task
Status: implemented (2026-10-25); verified on the Flutter widget tier and the
  Linux render tier, browser (WASM) tier unverified here
Depends on: 05 (the recovery-phrase screen is page one of it)

Nothing in the first minutes tells a new user the three things that make this
app behave unlike the one they are thinking of:

1. **The key is the account.** There is no email, no reset link, and the
   mnemonic is not a debugging artifact — it *is* the account. Losing it means
   losing the identity, including its rating and trust history.
2. **A relay is reading for you.** Follows and posts publish to relays, the app
   reads from a handful of other people's hubs too (ADR 0036), and that is why
   content appears without a server of ours in the loop.
3. **The feed is yours to steer.** Trust in authors, tags picked in the interest
   picker, the tuning card the rework added, and the fact-check tiers are all
   per-viewer — two people on the same hub see different pages *by design*,
   which otherwise reads as a bug.

Without this, every piece of feedback we get is filtered through a wrong mental
model, and the interesting failures (the ones about federation and trust) never
get reported because nobody knew to expect them.

## Do

- 3-4 pages, skippable, replayable from settings. Screens, not a wall: the
  doctrine file's rules apply (no raw literals, no emoji glyphs, token type
  only), and each page is one idea with one sentence of body.
- Page one is the recovery phrase from ticket 05, which is onboarding too — do
  not build a second "save your key" screen.
- End on an action, not a dismissal: pick two tags in the interest picker, or
  follow one seeded account, so the first feed is not empty.
- Localize from the start (`app_en.arb` + `@key` metadata is enforced by
  `required-resource-attributes`), and put the Czech strings in `app_cs.arb`
  rather than shipping English-in-Czech — the untranslated inventory
  (`lib/l10n/untranslated.json`) is the list to work down.

## Tests

- A widget test per page's continue/skip path, and one asserting onboarding is
  not shown a second time.

## Shipped (2026-10-25)

Four pages in the order this ticket argues for — key, relay, feed, tags — one
sentence each, localized en + cs from the start:

- `lib/src/app/first_run_tour.dart`: the tour itself. Page one is dropped when
  the create flow just showed ticket 05's recovery-phrase screen
  (`phrasePageShown`), because that screen IS the key page and the same minute
  must not spend two screens on one idea. It mounts two ways: as the app's
  `home` on a first run (ended by the flag write) and as a pushed route from
  the new Settings → About → "Replay the intro" row (ended by a pop; the
  replayed run keeps its key page, because whoever comes back for it is
  usually asking where their key lives). One `_finish` serves both mount
  modes, so neither caller passes a callback down.
- `lib/shared/providers/first_run_tour_provider.dart`: the device-local "seen"
  flag, carried as `bool?` — three answers, because the prefs read lands a
  frame or two after the app builds and reading "the store has not answered"
  as "never shown" would flash the tour at every returning reader. `app.dart`
  holds the boot gate up while it is null.
- `app.dart` mounts the tour BELOW the identity read: the last page opens the
  standing `InterestPickerSheet`, whose options come from a live node, so a
  tour that met the reader while the node was still booting would hand them an
  empty questionnaire. There is deliberately no second picker — pinning here
  reaches `pinnedTagsProvider` the way every other pin does, and the sheet
  marks itself answered.
- `lib/src/app/onboarding_screen.dart` renamed to `boot_waiting_screen.dart`
  (`BootWaitingScreen`): it was a spinner with a greeting, and this ticket's
  actual tour would have been the second thing in the app named "onboarding".
  Tokenized in the same pass — its four raw `Colors.` uses and one
  `fontSize: 32` are the whole of the two ratchet moves below.
- Copy: 14 new ARB keys with the `@key` rationale in descriptions ("-" hyphens,
  no em dashes, per the existing house form); Czech in the informal register
  with the app's own words (relaye, štítky, Domov).
- Tests: `test/first_run_tour_test.dart` (8 tests) — the continue walk across
  all four pages with the spoken page label and the previous page's copy
  asserted gone; skip ends the tour permanently (state + a second container
  reading the same storage); the last page pins through the standing sheet
  (`pinnedTagsProvider` + `interestPickerDoneProvider` both observed); a
  picker dismissed without a choice still ends the tour; the ticket's own
  test — a first launch through `HyfaeApp` shows the tour, a relaunched app
  (new engine, new ProviderScope) shows the shell; the settings replay keeps
  its key page; the Czech build speaks Czech. The walk covers every page's
  continue path in one test rather than four tests doing one page each — the
  claim the ticket asks for is "each page hands to the next", which a walk
  states more tightly than four single-page fixtures would.
- Render tier: `integration_test/screenshot_test.dart` gained
  `first-run tour: the four pages, and the picker on the last` and `first-run
  tour in Czech, and the worst-case pair` — ten artifacts (`tour_key`,
  `tour_relay`, `tour_feed`, `tour_tags`, `tour_tags_picker`, the `_cs`
  four, `tour_tags_cs_280`), each frame asserting the primary action is
  inside the frame rather than below the scroll the `SingleChildScrollView`
  would silently absorb. Verified green on the Linux embed; the Czech
  280dp shot fits with room.
- Doctrine ratchets re-measured, not subtracted: `fontSize:` literals 287 →
  286 and Material `Colors.` uses 72 → 68 (re-measured with the documented
  commands; for once the arithmetic and the measurement agree). The sub-11px
  floor was untouched (58).

## Ledgered decisions and open questions

- **The Skip label's inset stays.** The render artifact shows the row's
  label ~15dp inside the page's single left edge — Material's TextButton
  padding, identical on every dialog action and sheet in the app. Zeroing it
  on one surface buys an alignment the rest of the app does not have, at the
  price of a sub-48dp tap width on the tour's only do-not-care button; per
  the doctrine's ledgering standard (fix what is local and honest, ledger
  what needs a system move), this is ledgered.
- **A cold node's picker can be empty.** The tour mounts after the identity
  read, but nothing waits for relay traffic: on a brand-new node with no
  graph yet, `trendingTags`/`tagCounts` answer empty and the last page opens
  the standing sheet's own empty state. First-run testers are exactly the
  cold nodes, so if the sheet's empty state reads badly there, the tour
  inherits it; the fix belongs to the sheet, not the tour. Untested at
  render tier; worth one look in the user-testing build.
- **The browser (WASM) tier is unverified.** The whole flow is pure widget
  code over SharedPreferences, so there is no known tier-specific risk, but
  the WASM runtime cannot be executed here and the claim is made from two
  tiers, not three.
