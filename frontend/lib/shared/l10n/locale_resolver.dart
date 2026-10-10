/// Locale resolution, split out of the widget tree on purpose.
///
/// `.scratch/i18n/spec.md` decision 8: the app locale has three states —
/// follow the system, or an explicit override — and the override must win
/// even when the system language is one we do not ship. The second half of
/// that sentence is the whole reason this file exists: the platform's own
/// `Locale` is a *list*, and handing Flutter a `locale:` that is unsupported
/// silently degrades to "first supported locale" (`intl`'s
/// `lookupLocale`), which is the kind of unannounced substitution this
/// project rules out. So the fallback is chosen here, where a test can name
/// it, and `MaterialApp.locale` is only ever set to something in
/// [supportedAppLocales].
library;

/// The three states the settings picker offers. Persisted by its `storageKey`
/// string (see `locale_provider.dart`) — persisting the enum's index would
/// make the stored value depend on declaration order.
enum AppLocalePreference {
  /// Use the OS locale, subject to [supportedAppLocales].
  system('system'),

  /// Czech, regardless of what the OS reports.
  cs('cs'),

  /// English, regardless of what the OS reports.
  en('en');

  const AppLocalePreference(this.storageKey);

  /// The value written to SharedPreferences.
  final String storageKey;

  static AppLocalePreference fromStorage(String? value) =>
      values.firstWhere((p) => p.storageKey == value,
          orElse: () => AppLocalePreference.system);
}

/// The locales this build ships strings for, in fallback order: the first
/// entry is what a user we cannot place gets. Must stay in lockstep with
/// `supportedLocales` in `app.dart` and with the ARB files under `lib/l10n`.
const List<String> supportedAppLanguageCodes = <String>['en', 'cs'];

/// Decides which locale to show, given what the user asked for and what the
/// device reports.
///
/// [systemLanguage] is the bare language subtag of the OS locale
/// (`window.locale.languageCode`), or null when there is no platform
/// (tests, headless). An explicit [AppLocalePreference.cs]/[.en] is honoured
/// outright. [AppLocalePreference.system] honours the OS only when it names a
/// language we ship, and otherwise returns [fallback] — English today, but
/// passed in so a caller (or a test) can hold the claim up rather than let it
/// harden into a hidden constant.
String resolveAppLanguageCode({
  required AppLocalePreference preference,
  String? systemLanguage,
  String fallback = 'en',
}) {
  switch (preference) {
    case AppLocalePreference.cs:
      return 'cs';
    case AppLocalePreference.en:
      return 'en';
    case AppLocalePreference.system:
      final String? language = normalizeLanguageCode(systemLanguage);
      return language != null && supportedAppLanguageCodes.contains(language)
          ? language
          : fallback;
  }
}

/// Normalizes whatever the platform reports to a bare, lowercase,
/// separator-free language subtag, or null when there is nothing usable.
///
/// Sanitization matters because the preference is persisted: a stale or
/// hand-edited value like `"CS"` or `"cs-Cyrl"` must not select a locale with
/// no strings behind it. Only the language subtag is compared — `cs-CZ` and
/// `cs-SK` are the same strings for our purposes, and so is a future `cs`
/// with any other region.
String? normalizeLanguageCode(String? raw) {
  final String trimmed = (raw ?? '').trim().toLowerCase();
  if (trimmed.isEmpty) return null;
  final int cut = trimmed.indexOf(RegExp('[-_@]'));
  final String language = cut < 0 ? trimmed : trimmed.substring(0, cut);
  return language.isEmpty ? null : language;
}
