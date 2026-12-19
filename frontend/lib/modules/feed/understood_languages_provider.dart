import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../shared/engine_provider.dart';
import '../../shared/services/sync_service.dart';

/// The languages the reader understands (i18n ticket 07): a
/// device-local personal preference, never network state — the same
/// stance as pinned tags and feed-filter presets. Empty (the default)
/// means NO filtering: a hard filter hides content the user might
/// want (the spec's own warning), so it only engages when the reader
/// opted in by adding a language. Values are stored as lowercase
/// primary subtags ("cs", not "cs-CZ"), because the feed filter
/// matches on the primary subtag — the one rung `pickDisplayEdition`
/// and this filter share.
final understoodLanguagesProvider =
    NotifierProvider<UnderstoodLanguagesController, List<String>>(
      UnderstoodLanguagesController.new,
    );

class UnderstoodLanguagesController extends Notifier<List<String>> {
  static const String _storageKey = 'understood_languages';

  /// The read kicked off by the most recent [build]; only a test
  /// awaits it (the PostLanguageController convention).
  @visibleForTesting
  Future<void>? pendingLoad;

  @override
  List<String> build() {
    pendingLoad = _load();
    return const <String>[];
  }

  Future<void> _load() async {
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      final String? raw = prefs.getString(_storageKey);
      if (raw != null && raw.isNotEmpty) {
        final List<String> stored = (jsonDecode(raw) as List<dynamic>)
            .cast<String>();
        state = stored;
      }
      final records = await SyncService.list(
        ref.read(engineProvider),
        'settings',
      );
      for (final record in records) {
        final payload = record['payload'];
        if (record['recordId'] == 'understood-languages' &&
            record['deleted'] != true &&
            payload is Map) {
          state = ((payload['languages'] as List? ?? const [])
              .whereType<String>()
              .toList(growable: false));
        }
      }
    } on UnimplementedError {
      // Pure preference tests have no engine.
    } on Exception catch (e) {
      if (!e.toString().contains('engineProvider must be overridden')) {
        debugPrint('understood-languages load failed: $e');
      }
    }
  }

  /// Adds a language the reader understands. [raw] is validated with
  /// the same BCP-47 shape regex the composer chip uses
  /// (normalizeLangOverride) — the UI can never assert a code the
  /// backend's NormalizeLang would treat as junk. Returns false when
  /// the code was rejected, so the sheet can show the invalid-code
  /// message. Normalizes to the lowercase primary subtag; a language
  /// already in the list is a no-op (still true — adding what you
  /// already understand is not an error).
  Future<bool> add(String raw) async {
    final String? normalized = _normalize(raw);
    if (normalized == null) return false;
    if (state.contains(normalized)) return true;
    final List<String> previous = state;
    state = <String>[...state, normalized];
    if (await _persist()) return true;
    state = previous;
    return false;
  }

  /// Drops [lang] (a primary subtag, as stored). A no-op when absent.
  Future<void> remove(String lang) async {
    if (!state.contains(lang)) return;
    final List<String> previous = state;
    state = state.where((String l) => l != lang).toList();
    if (!await _persist()) state = previous;
  }

  /// Same shape the composer chip validates with — see
  /// normalizeLangOverride in post_language_provider.dart. Kept local
  /// (not imported) because only the primary subtag is wanted here:
  /// a fully-tagged entry like "cs-CZ" is stored as "cs".
  static String? _normalize(String raw) {
    final String trimmed = raw.trim().toLowerCase();
    if (trimmed.isEmpty) return null;
    final RegExp pattern = RegExp(r'^[a-z]{2,8}(-[a-z0-9]{2,8})*$');
    if (!pattern.hasMatch(trimmed)) return null;
    return trimmed.split('-').first;
  }

  Future<void> _sync() async {
    try {
      await SyncService.upsert(
        ref.read(engineProvider),
        stream: 'settings',
        recordId: 'understood-languages',
        payload: {'languages': state},
      );
    } on UnimplementedError {
      // Pure preference tests have no engine.
    } on Exception catch (error) {
      if (!error.toString().contains('engineProvider must be overridden')) {
        debugPrint('understood-languages sync failed: $error');
      }
    }
  }

  Future<bool> _persist() async {
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      await prefs.setString(_storageKey, jsonEncode(state));
      unawaited(_sync());
      return true;
    } on Exception catch (e) {
      debugPrint('understood-languages persist failed: $e');
      return false;
    }
  }
}
