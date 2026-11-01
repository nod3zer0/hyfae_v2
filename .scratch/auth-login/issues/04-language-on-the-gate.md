# 04: The language switcher belongs on the gate

Type: task
Status: resolved
Blocked by: (none)
ADR: (none - spec decision 4)

## Why

Owner report 2026-11-01: "language settings need to be also present on
register/login page." The gate is the app's first screen - and for a
Czech-speaking reader the wrong-language first screen is the screen
where they decide whether this app is for them. The preference and
its provider (`locale_provider.dart`, persisted
`app_locale_preference`) are app-level and work fine below the
MaterialApp; only the SETTINGS screen currently offers a picker
(`menu_sheet -> menuSettings`), which is unreachable from behind the
lock: log out or cold-boot, and the language is whatever the system
said.

## Scope

- A compact language control on the account gate, visible in every
  mode (picker, unlock, create, restore, backup, legacy) - it is the
  gate's chrome, not one form's field. It writes the same
  `localePreferenceProvider` the settings picker writes, so the
  choice persists into the app and back.
- Reuse, not reinvention: whatever row/picker widget settings_screen
  uses today is lifted (the same one-rule-one-place rule ticket 03
  cites) rather than a second language UI with its own wording.
- The control changes language live: the gate is under MaterialApp's
  localizations, so a repaint must not reboot anything - the
  passphrase field's typed text must survive a switch (the lesson
  `app.dart` records about kept placeholders).
- l10n: whatever labels the control needs come from existing keys if
  they exist; new ones go through the usual arb + ratchet record.

## Boundaries

- No new languages - en/cs only, follow-system stays an option.
- The menu sheet's own entry point stays where it is (ticket 05 owns
  that sheet's shape).

## Resolution

Shipped 2026-11-02.

- `lib/shared/l10n/language_choice_row.dart` holds two things:
  `appLanguageLabels(l10n)` (the three option names, now the only place
  they are spelled out) and `LanguageChoiceRow`, the control itself. The
  settings screen's `_LanguagePickerTile` reads the same function, so the
  gate and Settings cannot drift into naming the same choice with
  different words. No new l10n keys: the existing `settingsLanguage*`
  set covered every label the control needs.
- The gate opens its column with the row, above the title, so it is in
  every state - the four a boot reports (create, unlock, picker, legacy)
  and the two the reader walks into (restore, backup). All six are
  walked in the test, not sampled.
- Shape: chips, not the settings screen's radio group, and not a
  dropdown. A vertical radio list would push the gate's own form down
  the page for a control that should cost nothing; a closed control
  hides its options behind exactly the literacy the reader may be
  missing. What the two surfaces share is the wording and the provider
  they write (`localePreferenceProvider`), which is the part the ticket
  called one-rule-one-place about - the shapes are allowed to differ.
- The current choice is the filled chip. The two fills are the app's
  already-measured chip pairings (`textSecondary` on `spore`,
  `chipLabelSelected` on `accentDim` - both asserted by
  `theme_contrast_test.dart` on every run). `chipTheme.selectedColor` is
  deliberately not used: `accentGlow` is 12% alpha, so a selected chip
  composites *darker* than an unselected one and the row would say the
  opposite of what it means. `ChoiceChip` has no `selectedSide`, so the
  border is the same hairline in both states and the fill carries the
  selection alone.
- The switch is a repaint, proven both ways: the gate's own Czech heading
  arrives from a tap, and the passphrase already typed into the narrowed
  unlock form is still there afterwards.

Not verified: how it *looks*. Render gates cannot run here (no browser),
so placement, chip size and the row's behaviour at 360 px width are
unmeasured. What ran: `flutter analyze` clean on the four touched files;
`test/gate_language_choice_test.dart` (6 tests); the gate, settings,
locale, doctrine-guard, contrast and l10n-guard files together (117); the
full suite at 665 green. `ux-ui-gates` browser-free set: `lint_hardcodes`,
`lint_native_select` and `validate_component_spec` pass; `check_no_emoji`
is clean on the new file (the em-dash dialect of the pre-existing files
it also scanned is theirs, not this change's).

One thing the ticket did not anticipate: the gate's own strings are still
English-only (the `accountGate*` half of the Czech gap), so a reader who
picks Čeština here sees the control answer in Czech - "Podle systému" -
while the sentences beside it stay English until the Czech pass reaches
the gate. That is the fallback `gen-l10n` provides rather than a new
defect, and the switch is still worth offering for everything *behind*
the gate; but the Czech pass should take `accountGate*` early, because
this screen is where a Czech-speaking reader arrives first.
