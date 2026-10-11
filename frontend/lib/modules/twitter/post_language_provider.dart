import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../shared/l10n/locale_provider.dart';
import '../../shared/l10n/locale_resolver.dart';

/// The composer's language chip state (i18n ticket 03, spec decision
/// 3): a manual choice with a remembered default. The chip starts at
/// the current UI language, the author can override it per post, and
/// the override persists per author — the last choice is the next
/// default. [select] with null is the explicit "unspecified" state,
/// which emits no NIP-32 tag at all (an absent label means
/// unspecified, never "English" — an honest "the author didn't say",
/// not a claim). No detection, automatic or otherwise: NIP-32's own
/// wording makes an author-asserted label the honest thing to emit.
final postLanguageProvider = NotifierProvider<PostLanguageController, String?>(
  PostLanguageController.new,
);

/// The UI language the chip defaults to. A function rather than a
/// direct locale read for the same reason `platformLanguageCode` is:
/// under `flutter test` the dispatcher reports `en_US` and cannot be
/// steered from the test body.
@visibleForTesting
String Function() resolveUiLanguage = () {
  // Never a language we do not ship: the default follows the same
  // resolution the app shell uses, so a system locale we have no
  // strings for defaults the chip to English, not to the unshipped
  // language's code.
  return resolveAppLanguageCode(
    preference: AppLocalePreference.system,
    systemLanguage: platformLanguageCode(),
  );
};

/// Normalizes a language override the way the backend's NormalizeLang
/// does (whole-tag lowercase, syntactically plausible BCP-47), so junk
/// typed into the chip is rejected as unspecified rather than emitted
/// as a wire tag. Mirrors the Go regex exactly — two validators that
/// disagree would let the UI assert a tag the backend silently drops.
String? normalizeLangOverride(String? raw) {
  final String trimmed = (raw ?? '').trim().toLowerCase();
  if (trimmed.isEmpty) return null;
  final RegExp pattern = RegExp(r'^[a-z]{2,8}(-[a-z0-9]{2,8})*$');
  return pattern.hasMatch(trimmed) ? trimmed : null;
}

class PostLanguageController extends Notifier<String?> {
  static const String _storageKey = 'post_language_default';

  /// The stored marker for the explicit "unspecified" choice. Distinct
  /// from "never chose" (no value at all): a reload must keep honoring
  /// it rather than re-defaulting to the UI language behind the
  /// author's back.
  static const String _unspecifiedMarker = '-';

  /// How many user selections have happened, checked against when the
  /// pending read started. Same race guard as the locale preference: a
  /// read landing after a tap must not silently revert the tap.
  int _selections = 0;

  /// The read kicked off by the most recent [build]; only a test
  /// awaits it.
  @visibleForTesting
  Future<void>? pendingLoad;

  @override
  String? build() {
    // The UI language renders immediately; the stored override (if any)
    // repaints once the read lands.
    pendingLoad = _load();
    return normalizeLangOverride(resolveUiLanguage());
  }

  Future<void> _load() async {
    final int selectionsAtStart = _selections;
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      if (selectionsAtStart != _selections) return;
      final String? stored = prefs.getString(_storageKey);
      if (stored == _unspecifiedMarker) {
        state = null;
      } else if (stored != null) {
        state = normalizeLangOverride(stored) ?? state;
      }
      // A null stored value is "never chose": the UI-language default
      // from build stands.
    } on Exception catch (e) {
      // A failed read leaves the default, which is what the user got
      // before they ever saw the chip.
      debugPrint('post language load failed: $e');
    }
  }

  /// Applies a choice for this session only, without persisting it —
  /// the "translate this" prefill uses this to default the chip to the
  /// source's other language: a translation session must not silently
  /// change the author's stored default for every later post.
  void selectForSession(String? lang) {
    _selections++;
    state = normalizeLangOverride(lang);
  }

  /// Applies and remembers a choice. Junk normalizes to null — the
  /// same rejection the backend applies, so the chip can never assert
  /// a tag the wire would silently drop.
  Future<void> select(String? lang) async {
    _selections++;
    state = normalizeLangOverride(lang);
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      await prefs.setString(
        _storageKey,
        normalizeLangOverride(lang) ?? _unspecifiedMarker,
      );
    } on Exception catch (e) {
      // The choice took effect for this session; only the memory of it
      // is lost (same honesty note as the locale preference).
      debugPrint('post language persist failed: $e');
    }
  }
}

/// The languages the language chip cycles through (ticket 03's
/// shipped set, plus the honest unspecified): the single source both
/// the chip cycle and the "translate this" prefill read, so the two
/// can never disagree about what we ship. A wider palette comes with
/// a picker when a real need names one.
const List<String?> kComposerLanguages = <String?>['cs', 'en', null];

/// The next language in the composer chip's cycle.
String? nextComposerLanguage(String? current) {
  final int index = kComposerLanguages.indexOf(current);
  // An unknown current (never possible from the chip itself) restarts
  // the cycle at the beginning rather than guessing.
  if (index < 0) return kComposerLanguages.first;
  return kComposerLanguages[(index + 1) % kComposerLanguages.length];
}

/// The "translate this" prefill's default (scope 6): the OTHER
/// language we ship — the source's own language would create an
/// edition that says nothing new. A source language outside the
/// shipped set picks the first shipped language that differs from it.
String? translatePrefillLanguage(String? sourceLang) {
  for (final String? lang in kComposerLanguages) {
    if (lang != null && lang != sourceLang) return lang;
  }
  return null;
}
