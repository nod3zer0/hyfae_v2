# 01: Localization infrastructure (EN+CS)

Type: task
Status: done

## Question

Give the app a locale concept end to end, so a string can exist in two
languages and the user can choose which. No string extraction in this
ticket — the machinery plus exactly one screen converted to prove it,
so the sweep in ticket 02 is a mechanical follow-up rather than a
first-time experience.

## Scope

1. **Dependencies.** `flutter_localizations` (SDK) + `intl` into
   `frontend/pubspec.yaml`, and `generate: true` under `flutter:`.
   Neither package appears in the pubspec today (verified).
2. **`frontend/l10n.yaml`** pointing at `lib/l10n/`, template
   `app_en.arb`, output `app_localizations.dart`.
3. **`lib/l10n/app_en.arb` + `app_cs.arb`** with a small starter set:
   the settings screen's own title and the language-picker labels.
   Every key gets a `@key` description — the sweep in ticket 02 will
   have ~230 of them and a description is the only thing that makes a
   bare key name translatable by someone who has not read the widget.
4. **Wire `MaterialApp`.** `frontend/lib/app.dart:43-47` currently
   passes only `title`, `theme`, `darkTheme`, `themeMode`. Add
   `localizationsDelegates` (ours + `GlobalMaterialLocalizations`),
   `supportedLocales`, and `locale` driven by the provider in (5).
5. **Locale provider with three states** — System, English, Czech —
   persisted through `SharedPreferences`, following the existing
   pattern at `lib/shared/providers/topic_provider.dart:30-42`
   (async read in the notifier constructor, write on change).
   `SharedPreferences` because that is the precedent that exists:
   there is **no** backend preference op to reuse — the
   `config.get`/`config.set` pair belongs to the swarm module
   (`backend/pkg/v3/modules/swarm/swarm.go:57`) and `themeMode` is a
   hardcoded `ThemeMode.dark` at `app.dart:47`. Do not invent a backend
   op for a display preference in this ticket.
6. **Language picker** in the settings screen (system/en/cs, with a
   live-preview-free immediate switch).
7. **`timeago` locale.** `lib/shared/widgets/comment_thread_widget.dart:204`
   calls `timeago.format(...)` with no locale registered, so relative
   timestamps stay English whatever the app locale is. Register the
   `cs` locale and pass the active one. This is the class of bug the
   ARB pass does not catch by itself — worth pinning with a test here
   so ticket 02 has a precedent.

## Seams (pre-agreed, TDD order)

1. **Locale persistence + resolution.** Unit-test the provider:
   default is System; persisted value wins over system; setting System
   stores the sentinel rather than a resolved locale; the resolved
   `Locale` for System follows the platform locale when it is `cs`,
   falls back to `en` otherwise. Testable without a widget tree if the
   resolution function is pure — make it pure.
2. **Generated `AppLocalizations` actually resolves.** A widget test
   pumping a `Text(l10n.<key>)` under each locale and finding the
   expected string. This is the seam that proves delegates +
   `supportedLocales` are wired, and every later ticket inherits it.
3. **One real screen under both locales.** Convert the settings screen
   (or its language section) and assert its key strings render in
   Czech. Prefer a `find.text` widget test over a golden — the repo has
   zero golden tests today and there is no reason to start by adding
   ones that a font-metrics change can break.

   The widget-test harness already exists and is used six times; the
   pattern to copy is `test/profile_follow_button_test.dart:20-33` —
   a `MockHyfaeEngine(responses: {...}, onSend: ...)` with canned
   per-op replies, injected through
   `engineProvider.overrideWithValue(engine)` inside a
   `ProviderScope`. That is what makes a widget test under a chosen
   locale cheap rather than a whole-app boot exercise. (Correcting an
   assumption carried into this spec: the app is not strictly
   render-locked behind a full backend boot — `bootstrapApp`
   (`lib/src/app/bootstrap.dart:27-43`) falls back to the mock engine
   when the real one fails to load, though it is a *degraded* mode
   answering empty acks, useful for tests and not for eyeballing
   translated content.)

## Acceptance

- `flutter gen-l10n` (or `flutter pub get`) regenerates cleanly; the
  generated file is either committed or gitignored, decided explicitly
  and consistently with how the repo treats other generated artifacts.
- Picking Czech visibly changes the converted screen and survives an
  app restart; picking System follows the device.
- The relative timestamp under `cs` renders in Czech (seam 3).
- Full frontend suite green; no new analyzer findings.
- `flutter analyze` clean — worth running explicitly because the sweep
  in ticket 02 will rely on it as the primary correctness signal.

## Notes

- Do not set `locale:` on `MaterialApp` to a hardcoded value while also
  adding a `localeResolutionCallback` — one mechanism, chosen
  deliberately, so the System case stays readable.
- ARB keys are behaviour-bearing names (`settingsLanguageTitle`), never
  `text1`. Ticket 02 has to name ~230 of them and will be tempted.

## Comments

### Implemented

Machinery + the Settings surface converted, nothing else. 201 frontend tests
green, `flutter analyze` back to its 10 pre-existing infos.

What landed:

- `pubspec.yaml`: `flutter_localizations` (SDK) + `intl 0.20.2` promoted to a
  direct dep (it was transitive; `flutter_localizations` pins the exact
  version, so the constraint is pinned too, not caret-ranged), `generate: true`.
- `frontend/l10n.yaml` → `lib/l10n/`, template `app_en.arb`, class
  `AppLocalizations`, output `lib/l10n/generated/`. Also
  `untranslated-messages-file` (the missing-translation inventory as a real
  artifact for ticket 02), `use-escaping`, `required-resource-attributes` (every
  template key needs a `@key` description — enforced, since ticket 02 must name
  ~230), `nullable-getter: false`.
  Flutter 3.35 *removed* `synthetic-package` rather than deprecating it, and
  `format` is a bool, not `arb`; the file only lists keys that exist.
- Generated sources are **gitignored** and regenerate from `flutter pub get` /
  `flutter test` / `gen-l10n` — verified by deleting them and re-running
  `pub get`. Same treatment as the embedding artifact: derived, reproducible.
- `shared/l10n/locale_resolver.dart` — the pure half
  (`AppLocalePreference`, `resolveAppLanguageCode`, `normalizeLanguageCode`,
  `supportedAppLanguageCodes`).
- `shared/l10n/locale_provider.dart` — the persisted preference +
  `effectiveLocaleProvider`, SharedPreferences following the
  `topic_provider.dart` pattern. `platformLanguageCode` is a swappable function
  so the "device is Czech" and "device is a language we don't ship" cases are
  testable; under `flutter test` the real dispatcher says `en_US` and can't be
  changed.
- `app.dart` — `locale`/`supportedLocales`/`localizationsDelegates`, no
  `localeResolutionCallback` (one mechanism, per the Notes).
- Settings: an Appearance section with the three-state picker. Option names are
  the language names *in their own language*; only "Follow system" is
  translated. `storage_settings_screen.dart` converted as the plural-bearing
  screen.
- `shared/l10n/relative_time.dart` + `shared/widgets/relative_timestamp.dart`.

### Deviations worth knowing

1. **The timeago fix is a widget, not a call-site edit.** The ticket asked for
   the locale to be registered and passed. A widget (`RelativeTimestamp`) makes
   "the locale reached the formatter" the only available construction, so seam 3
   is a render test instead of a source grep. Registration is lazy inside
   `formatRelative` rather than in `main()`: the registry is global, so one call
   covers every caller and a test that never runs `main()` can't observe the
   unregistered state.
2. **A real race, found by trying to write the persistence test**: `_load()`
   landing after the user has already tapped fixes the language back to whatever
   the previous launch stored. Observable as "I picked Czech and it stayed
   English". `select()` now bumps a counter the pending read checks before it
   assigns. The test that pins it deliberately does *not* await the load first.
3. **The delegate list is `...GlobalMaterialLocalizations.delegates`**, not a
   hand-written trio — a hand-copied list in a test harness omitted Cupertino and
   Flutter raises that under test as an error. One shared const list means it
   cannot go missing again.
4. **`test/localized_app_harness.dart`** exists because `nullable-getter: false`
   makes a delegate-less tree throw at the lookup (right in production, noise
   elsewhere): `post_card_moderation_test.dart` pumps `SettingsScreen` and had to
   move onto the harness. Ticket 02 will convert ~43 files and every widget test
   that touches one needs this — use it rather than hand-rolling per file.

### Needs a native speaker

The ticket said the cs pass stops at "every key has a cs value" and leaves the
wording to you. These 18 keys **do** have cs values, written by me, so treat the
wording as a draft to correct rather than as settled — in particular
`storagePerFriendLabel` ("Poznámky na sledovaný profil") invents a term for
"followed author", and the four-form plural in `storageCachedPosts`
(one/few/many/other) is the piece most worth eyeballing.

### For ticket 02

`lib/l10n/untranslated.json` is the key inventory with a machine-readable
missing-value list; every key already carries a `@key` description, so the table
translation needs is done. The leftover-literal guard can now be written against
`AppLocalizations.of(context)` usage. Note the nav labels in `app.dart`
('feed'/'wiki'/'bazaar'/'chat'/'profile') and `_ModerationEffectsTile` are still
hardcoded and are deliberately untouched here.
