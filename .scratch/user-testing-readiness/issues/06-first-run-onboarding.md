# 06: First-run onboarding: what this app actually does

Type: task
Status: open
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
