import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../engine_provider.dart';
import '../services/sync_service.dart';
import 'locale_resolver.dart';

/// The user's app-language choice (spec decision 8), and the [Locale]s that
/// follows from it.
///
/// State is the [AppLocalePreference] itself — "follow the system" stays
/// observable, which is what lets the settings picker tick the right row and
/// what lets the effective locale track an OS language change while the app
/// runs. Consumers want [effectiveLocale] rather than the raw preference.
final localePreferenceProvider =
    NotifierProvider<LocalePreferenceController, AppLocalePreference>(
      LocalePreferenceController.new,
    );

/// The language actually shown: an explicit override, else the platform locale
/// when it is one we ship, else English.
///
/// Rebuilds when [localePreferenceProvider] changes. It does NOT rebuild when
/// the OS changes language mid-session: the platform dispatcher's locale is
/// read at build time but nothing invalidates this provider, and Flutter
/// itself restarts the widget tree on a real locale change on the platforms
/// where that happens (Android/iOS detach and reattach). Said plainly rather
/// than promised, because "follow the system" reads like a live subscription.
/// Wiring a `didChangePlatformBrightness`-style observer here is the fix if a
/// target platform ever proves it necessary.
final effectiveLocaleProvider = Provider<Locale>((ref) {
  final AppLocalePreference preference = ref.watch(localePreferenceProvider);
  return Locale(
    resolveAppLanguageCode(
      preference: preference,
      systemLanguage: platformLanguageCode(),
    ),
  );
});

/// Asks the platform what language it is in.
///
/// A function rather than a direct `PlatformDispatcher` read so a widget test
/// can stand in for a device: under `flutter test` the fake dispatcher reports
/// `en_US` and cannot be changed from the test body, so the "system locale is
/// Czech" and "system locale is one we do not ship" cases would otherwise be
/// untestable — and those are precisely the cases resolution can get wrong.
String? Function() platformLanguageCode = () =>
    WidgetsBinding.instance.platformDispatcher.locale.languageCode;

class LocalePreferenceController extends Notifier<AppLocalePreference> {
  static const String _storageKey = 'app_locale_preference';

  /// How many user selections have happened, checked against when the pending
  /// read started. See [_load].
  int _selections = 0;

  /// The read kicked off by the most recent [build].
  ///
  /// Nothing in the app awaits it — the UI renders the follow-system default
  /// immediately and repaints once the stored choice lands — so this exists
  /// only so a test can await the read instead of guessing how many microtasks
  /// a SharedPreferences round trip takes.
  @visibleForTesting
  Future<void>? pendingLoad;

  @override
  AppLocalePreference build() {
    pendingLoad = _load();
    return AppLocalePreference.system;
  }

  Future<void> _load() async {
    // Captured before the await, so the comparison below can tell whether the
    // user chose something while this read was in flight.
    final int selectionsAtStart = _selections;
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      if (selectionsAtStart != _selections) {
        // The user picked a language before this read landed (settings opened
        // and tapped fast after launch). Writing the stored value now would
        // silently revert their tap to whatever the previous launch left on
        // disk, so the read is dropped: the user's choice is the newer fact.
        return;
      }
      // State is only written after the await (build calls this).
      state = AppLocalePreference.fromStorage(prefs.getString(_storageKey));
      final records = await SyncService.list(
        ref.read(engineProvider),
        'settings',
      );
      for (final record in records) {
        if (record['recordId'] != 'app-locale' || record['deleted'] == true) {
          continue;
        }
        final payload = record['payload'];
        if (payload is Map && selectionsAtStart == _selections) {
          state = AppLocalePreference.fromStorage(
            payload['preference']?.toString(),
          );
        }
      }
    } on UnimplementedError {
      // Pure preference tests have no engine; local preference still works.
    } on Exception catch (e) {
      if (!e.toString().contains('engineProvider must be overridden')) {
        debugPrint('locale preference load failed: $e');
      }
    }
  }

  /// Applies and remembers a choice. [AppLocalePreference.system] is stored
  /// like any other value rather than cleared, so "follow the system" stays a
  /// positive choice the picker can re-select.
  Future<void> select(AppLocalePreference preference) async {
    // Bumped before the await so a read racing this call sees it; the state
    // assignment is first because the UI must reflect the tap immediately.
    _selections++;
    state = preference;
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      await prefs.setString(_storageKey, preference.storageKey);
      unawaited(_syncPreference(preference));
    } on Exception catch (e) {
      // The choice took effect for this session; only the memory of it is
      // lost. Said out loud because the user will silently get "system" back
      // on the next launch (honesty rule).
      debugPrint('locale preference persist failed: $e');
    }
  }

  Future<void> _syncPreference(AppLocalePreference preference) async {
    try {
      await SyncService.upsert(
        ref.read(engineProvider),
        stream: 'settings',
        recordId: 'app-locale',
        payload: {'preference': preference.storageKey},
      );
    } on UnimplementedError {
      // Pure preference tests have no engine; local preference still works.
    } on Exception catch (error) {
      if (!error.toString().contains('engineProvider must be overridden')) {
        debugPrint('locale preference sync failed: $error');
      }
    }
  }
}
