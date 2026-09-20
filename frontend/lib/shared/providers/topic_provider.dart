import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

/// Tag suggestions for the compose screen and tag-repair sheet. Tags are
/// flat and global (CONTEXT.md: relatedness comes from co-occurrence, never
/// a declared parent or a server-side registry) — so there is nothing to
/// fetch and nothing to "create". Suggestions are harvested locally from
/// recently used tags, and autocomplete is a convenience, never validation:
/// any free-text tag is legitimate.
final tagSuggestionsProvider =
    NotifierProvider<TagSuggestionsController, List<String>>(
  TagSuggestionsController.new,
);

class TagSuggestionsController extends Notifier<List<String>> {
  static const String _storageKey = 'recent_tags';
  static const int _maxKept = 50;

  @override
  List<String> build() {
    unawaited(_load());
    return const <String>[];
  }

  Future<void> _load() async {
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      // State is only written after the await (build calls this).
      state = prefs.getStringList(_storageKey) ?? const <String>[];
    } on Exception catch (e) {
      // A failed read leaves the suggestion list empty — composing tags
      // still works, they just aren't suggested.
      debugPrint('recent-tags load failed: $e');
    }
  }

  Future<void> _persist() async {
    final SharedPreferences prefs = await SharedPreferences.getInstance();
    await prefs.setStringList(_storageKey, state);
  }

  /// Records a tag the user actually used (compose or tag-repair), most
  /// recent first. There is no registry to create it in — remembering it
  /// locally is the whole story.
  Future<void> recordUsed(String tag) async {
    final String normalized = tag.trim().toLowerCase();
    if (normalized.isEmpty) return;
    final List<String> next = <String>[normalized, ...state.where((t) => t != normalized)];
    state = next.length > _maxKept ? next.sublist(0, _maxKept) : next;
    await _persist();
  }
}
