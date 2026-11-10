import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'wiki_providers.dart';

/// My-version pinning (ui-rework ticket 08, ADR 0026's per-reader current
/// version): the reader's explicit "this revision is my version" choice per
/// article, persisted device-locally. This is personal state, never a claim
/// about what the network believes — the same stance as feed-filter
/// presets and pinned tags.
///
/// The article provider consults this on refresh: a pinned revision wins
/// over latest-by-default, so surviving an app restart is what makes
/// "set as my version" real. Unpinning falls back to latest (the
/// optimistic automerge default, ADR 0026).
class WikiMyVersionController extends Notifier<Map<String, String>> {
  static const String _storageKey = 'wiki_my_version_pins';

  /// The startup load, awaited by every mutation — a pin issued before
  /// SharedPreferences finishes loading would otherwise be clobbered by
  /// the load's own state write (a real race at app start, surfaced by
  /// the resolveCurrent tests: the second pin in one process lifetime
  /// lost to the first's still-pending load).
  Future<void>? _loadFuture;

  @override
  Map<String, String> build() {
    _loadFuture = _load();
    return <String, String>{};
  }

  Future<void> _load() async {
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      final String? raw = prefs.getString(_storageKey);
      if (raw == null || raw.isEmpty) return;
      final Map<String, dynamic> decoded =
          jsonDecode(raw) as Map<String, dynamic>;
      // State is only written after the await (build calls this).
      state = decoded.map((k, v) => MapEntry(k, v.toString()));
    } on Exception catch (e) {
      debugPrint('wiki my-version load failed: $e');
    }
  }

  Future<void> _persist() async {
    final SharedPreferences prefs = await SharedPreferences.getInstance();
    await prefs.setString(_storageKey, jsonEncode(state));
  }

  /// The pinned revision for an article, null when the reader hasn't
  /// pinned (latest-by-default applies). Awaiting startup loading makes
  /// this true on the first fresh read too, not only after the cache settles.
  Future<String?> pinnedRevisionId(WikiArticleRef article) async {
    await _loadFuture;
    return state[_key(article)];
  }

  String _key(WikiArticleRef article) =>
      '${article.authorPubkey}:${article.dTag}';

  /// Pins [revisionId] as the reader's current version of the article —
  /// the explicit choice recorded by "set as my version".
  Future<void> pin(WikiArticleRef article, String revisionId) async {
    await _loadFuture;
    state = <String, String>{...state, _key(article): revisionId};
    await _persist();
  }

  /// Clears the reader's pin — latest-by-default (the automerge order)
  /// takes over again.
  Future<void> unpin(WikiArticleRef article) async {
    await _loadFuture;
    if (state.remove(_key(article)) != null) {
      state = <String, String>{...state};
      await _persist();
    }
  }
}

final wikiMyVersionProvider =
    NotifierProvider<WikiMyVersionController, Map<String, String>>(
      WikiMyVersionController.new,
    );
