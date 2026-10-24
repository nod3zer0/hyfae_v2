import 'package:timeago/timeago.dart' as timeago;

import 'locale_resolver.dart';

/// Relative timestamps ("5 minutes ago"), localized.
///
/// A separate module because it is the one place the ARB pass provably cannot
/// reach: `timeago` carries its own phrase tables and its `format` defaults to
/// `'en'`, so `timeago.format(when)` renders English text in an otherwise
/// Czech UI (`comment_thread_widget.dart` did exactly that before this file
/// existed). Registering the tables once and threading the active language code
/// through one function is what makes "the locale reached the formatter" a
/// checkable claim instead of a hope.

/// Whether [timeago.setLocaleMessages] has been called for the extra locales.
/// The package's registry is a global map, so registration is process-wide and
/// idempotent; the flag just keeps the call out of every render.
bool _extraLocalesRegistered = false;

/// Registers the locale tables `timeago` does not ship pre-registered.
///
/// Only `en`/`en_short`/`es`/`es_short` are in the package's own map, so
/// `cs` — and anything later tickets add to [supportedAppLanguageCodes] —
/// must be registered here or `format` prints a warning and quietly returns
/// English. Deliberately private and driven from [formatRelative] rather than
/// from `main()`: registration is a global, so one lazy call covers every
/// caller, and a widget test that never went through `main()` cannot observe
/// the unregistered state. An app that gains a second formatter (a date picker
/// with its own tables, say) wants a real startup hook then — until then this
/// keeps a startup-ordering failure off the table.
void _ensureRelativeTimeLocales() {
  if (_extraLocalesRegistered) return;
  // The tables come from the package itself (it ships ~50 of them; only four
  // are wired up by default), so this is registration, not translation.
  for (final String code in supportedAppLanguageCodes) {
    switch (code) {
      case 'cs':
        timeago.setLocaleMessages('cs', timeago.CsMessages());
        // The compact tier is a SEPARATE table under a separate key
        // (`cs_short`), and the package pre-registers only
        // `en_short`/`es_short`. Registering `cs` alone would make
        // [formatRelativeCompact] print a warning and quietly return
        // English — the exact failure this file exists to prevent, one
        // register over. Pinned by relative_time_localization_test.
        timeago.setLocaleMessages('cs_short', timeago.CsShortMessages());
      case 'en':
        // `en_short` is pre-registered by the package; registering it
        // again is idempotent and keeps the compact claim stated in one
        // place instead of depending on the package's own defaults.
        timeago.setLocaleMessages('en_short', timeago.EnShortMessages());
        break;
      default:
        // A new supported language with no table registered here would render
        // English relative times under its own UI labels — the exact bug this
        // file exists to prevent, so it is named out loud rather than added
        // to the silent path.
        // ignore: avoid_print
        print('relative_time: no timeago table registered for "$code"');
    }
  }
  _extraLocalesRegistered = true;
}

/// The locale key to hand `timeago` for a language code.
///
/// Codes outside [supportedAppLanguageCodes] deliberately resolve to `'en'`
/// rather than reaching the formatter: an unregistered code makes `timeago`
/// `print` a warning and fall back anyway, and the app cannot ask for one
/// (locale resolution only ever yields a supported code), so this is the
/// belt-and-braces path that keeps the warning reserved for real mistakes.
String relativeTimeLocale(String languageCode) =>
    supportedAppLanguageCodes.contains(languageCode) ? languageCode : 'en';

/// The compact register of [relativeTimeLocale] ("<code>_short").
String relativeTimeLocaleCompact(String languageCode) =>
    '${relativeTimeLocale(languageCode)}_short';

/// Formats [when] in the terse register the dense surfaces need: `290d`,
/// `40m` in English; `290 dní`, `40 min` in Czech (the package's short
/// tables still carry the locale's own plural rules, which is more
/// correct than the `290d ago` they replaced, not less).
///
/// This exists because the alternative was three private formatters
/// (`DateTimeUtils.timeAgo`, `cached_media_screen`'s `_formatAge`, the
/// notification center's deleted `_relativeTime`) each hardcoding English
/// `m ago` / `hr ago` / `d ago` sentences — the same defect the header
/// above describes, re-invented per screen because the sanctioned seam
/// only offered the long form. A post's timestamp is the most-seen string
/// in the app; on the Czech build it read `290d ago`.
String formatRelativeCompact(DateTime when, {required String languageCode}) {
  _ensureRelativeTimeLocales();
  return timeago.format(
    when,
    locale: relativeTimeLocaleCompact(languageCode),
    allowFromNow: false,
  );
}

/// Formats [when] as a relative timestamp in [languageCode].
String formatRelative(DateTime when, {required String languageCode}) {
  _ensureRelativeTimeLocales();
  return timeago.format(
    when,
    locale: relativeTimeLocale(languageCode),
    // Past-tense by construction: a comment or post timestamp is never in the
    // future in normal operation, and passing allowFromNow would let a clock
    // skew render "from now" text with no ago semantics.
    allowFromNow: false,
  );
}
