import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'pinned_tags_provider.dart';

/// One named multi-tag subscription (pinned-tags overhaul ticket 11,
/// the aggregates ask): a bundle of tags rendered as one feed tab —
/// "tech: #go #rust #compilers". Device-local, the pinned-tags
/// stance: nothing on the wire, no sync.
class TagAggregate {
  const TagAggregate({
    required this.id,
    required this.name,
    required this.tags,
  });

  factory TagAggregate.fromJson(Map<String, Object?> json) {
    return TagAggregate(
      id: json['id'] as String? ?? '',
      name: json['name'] as String? ?? '',
      tags: (json['tags'] as List? ?? const <dynamic>[])
          .map((dynamic t) => t.toString())
          .toList(growable: false),
    );
  }

  final String id;
  final String name;
  final List<String> tags;

  Map<String, Object?> toJson() => <String, Object?>{
        'id': id,
        'name': name,
        'tags': tags,
      };

  TagAggregate copyWith({String? name, List<String>? tags}) => TagAggregate(
        id: id,
        name: name ?? this.name,
        tags: tags ?? this.tags,
      );
}

/// The named tag aggregates (ticket 11, change B). Each aggregate's
/// member tags are also individually pinned on creation — the
/// backend's retention run consumes the flat pin list, so an
/// aggregate's scope follows through the pins it creates; keeping
/// the two lists hand-synced is deliberate (the alternative is a
/// backend registry for a device-local preference, recorded in the
/// ticket as the shortcut not taken).
final tagAggregatesProvider =
    NotifierProvider<TagAggregatesController, List<TagAggregate>>(
  TagAggregatesController.new,
);

class TagAggregatesController extends Notifier<List<TagAggregate>> {
  static const String _storageKey = 'tag_aggregates';

  // The load-generation rule (blocked_tags_provider's own): _load runs
  // across a SharedPreferences await, and a create/update/delete during
  // that window would be silently reverted when the stale load's state=
  // lands after the mutation (the persisted row survives only until the
  // next reload drops it). Mutations bump the generation so the
  // in-flight load's write is dropped.
  int _loadGeneration = 0;

  @override
  List<TagAggregate> build() {
    unawaited(_load());
    return const <TagAggregate>[];
  }

  Future<void> _load() async {
    final int generation = ++_loadGeneration;
    try {
      final SharedPreferences prefs = await SharedPreferences.getInstance();
      final List<String> raw =
          prefs.getStringList(_storageKey) ?? const <String>[];
      if (!ref.mounted || generation != _loadGeneration) return;
      state = <TagAggregate>[
        for (final String row in raw)
          TagAggregate.fromJson(
            (jsonDecode(row) as Map?)?.cast<String, Object?>() ??
                <String, Object?>{},
          ),
      ];
    } on Exception catch (e) {
      // A failed read leaves no aggregates; creating one rewrites the
      // stored list.
      debugPrint('tag-aggregates load failed: $e');
    }
  }

  Future<bool> _persist() async {
    final SharedPreferences prefs = await SharedPreferences.getInstance();
    return prefs.setStringList(
      _storageKey,
      <String>[for (final TagAggregate a in state) jsonEncode(a.toJson())],
    );
  }

  /// Creates an aggregate. Also pins every member tag (the retention
  /// stance above). Returns whether the create stood.
  Future<bool> create(String name, List<String> tags) async {
    final String trimmed = name.trim();
    final List<String> members =
        tags.map((String t) => t.trim().toLowerCase()).where((String t) => t.isNotEmpty).toList();
    if (trimmed.isEmpty || members.isEmpty) return false;
    // Supersede any in-flight load: the optimistic write below is the
    // freshest verdict until the next explicit load.
    ++_loadGeneration;
    final List<TagAggregate> previous = state;
    state = <TagAggregate>[
      ...state,
      TagAggregate(
        id: 'agg-${DateTime.now().microsecondsSinceEpoch}',
        name: trimmed,
        tags: members,
      ),
    ];
    final bool ok = await _persist();
    if (!ok) {
      state = previous;
      return false;
    }
    await _syncPins(members);
    return true;
  }

  /// Updates an aggregate's name/members. New members get pinned (an
  /// aggregate must never reference a tag retention is free to
  /// forget); removed members are NOT unpinned — they may be pinned
  /// in their own right, and unpinning behind the user's back is the
  /// silent-loss bug this avoids.
  Future<bool> update(String id, {String? name, List<String>? tags}) async {
    // Same supersede rule as create.
    ++_loadGeneration;
    final List<TagAggregate> previous = state;
    state = <TagAggregate>[
      for (final TagAggregate a in state)
        if (a.id == id)
          a.copyWith(
            name: name?.trim().isNotEmpty == true ? name!.trim() : null,
            tags: tags
                ?.map((String t) => t.trim().toLowerCase())
                .where((String t) => t.isNotEmpty)
                .toList()
          )
        else
          a,
    ];
    final TagAggregate? updated = state.where((TagAggregate a) => a.id == id).firstOrNull;
    if (updated == null || updated.tags.isEmpty) {
      state = previous;
      return false;
    }
    final bool ok = await _persist();
    if (!ok) {
      state = previous;
      return false;
    }
    await _syncPins(updated.tags);
    return true;
  }

  /// Deletes an aggregate. Members stay pinned — deleting the bundle
  /// is not deleting the subscriptions' retention scope silently.
  Future<bool> delete(String id) async {
    // Same supersede rule as create.
    ++_loadGeneration;
    final List<TagAggregate> previous = state;
    state = state.where((TagAggregate a) => a.id != id).toList();
    final bool ok = await _persist();
    if (!ok) {
      state = previous;
      return false;
    }
    return true;
  }

  /// The union of every subscribed tag (pins + aggregate members) —
  /// the Home slice's tag set (ticket 11, change C).
  List<String> subscribedUnion(List<String> pinned) {
    return <String>{
      ...pinned,
      for (final TagAggregate a in state) ...a.tags,
    }.toList(growable: false);
  }

  Future<void> _syncPins(List<String> tags) async {
    final List<String> pinned = ref.read(pinnedTagsProvider);
    final List<String> missing = tags
        .where((String t) => !pinned.contains(t))
        .toList(growable: false);
    for (final String tag in missing) {
      await ref.read(pinnedTagsProvider.notifier).pinTag(tag);
    }
  }
}
