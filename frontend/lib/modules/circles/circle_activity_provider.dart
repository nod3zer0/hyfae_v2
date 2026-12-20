import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../../shared/models/post.dart';
import 'circle_providers.dart';
import '../../shared/providers/notice_subscriptions_provider.dart';

const String circleKindShared = 'shared';
const String circleKindLocal = 'local';

class CircleFocus {
  const CircleFocus({required this.kind, required this.id, required this.name});

  final String kind;
  final String id;
  final String name;

  @override
  bool operator ==(Object other) =>
      other is CircleFocus && other.kind == kind && other.id == id;

  @override
  int get hashCode => Object.hash(kind, id);
}

class CircleFocusController extends Notifier<CircleFocus?> {
  @override
  CircleFocus? build() => null;

  void open(CircleFocus focus) => state = focus;
  void showAll() => state = null;
}

final circleFocusProvider =
    NotifierProvider<CircleFocusController, CircleFocus?>(
      CircleFocusController.new,
    );

class CircleVisit {
  const CircleVisit({required this.count, required this.at});

  final int count;
  final int at;
}

/// Device-local interaction counters used for honest unread badges.
class CircleVisitController extends Notifier<Map<String, CircleVisit>> {
  static const String _storageKey = 'circle_visit_counters';
  int _writes = 0;

  @override
  Map<String, CircleVisit> build() {
    unawaited(_load());
    return const {};
  }

  Future<void> _load() async {
    try {
      final prefs = await SharedPreferences.getInstance();
      final rows = prefs.getStringList(_storageKey) ?? const [];
      final visits = <String, CircleVisit>{};
      for (final row in rows) {
        final parts = row.split('|');
        if (parts.length != 3) continue;
        visits[parts[0]] = CircleVisit(
          count: int.tryParse(parts[1]) ?? 0,
          at: int.tryParse(parts[2]) ?? 0,
        );
      }
      state = visits;
    } on Exception catch (error) {
      debugPrint('circle-visit load failed: $error');
    }
  }

  Future<void> markVisited(String id, int count) async {
    final generation = ++_writes;
    final visit = CircleVisit(
      count: count,
      at: DateTime.now().millisecondsSinceEpoch ~/ 1000,
    );
    state = {...state, id: visit};
    try {
      final prefs = await SharedPreferences.getInstance();
      if (generation != _writes) return;
      await prefs.setStringList(_storageKey, [
        for (final entry in state.entries)
          '${entry.key}|${entry.value.count}|${entry.value.at}',
      ]);
    } on Exception catch (error) {
      debugPrint('circle-visit persist failed: $error');
    }
  }
}

final circleVisitProvider =
    NotifierProvider<CircleVisitController, Map<String, CircleVisit>>(
      CircleVisitController.new,
    );

class CircleActivitySummary {
  const CircleActivitySummary({
    required this.kind,
    required this.id,
    required this.name,
    required this.latestBody,
    required this.latestAuthor,
    required this.latestAt,
    required this.commentCount,
    required this.totalCount,
    required this.memberCount,
    this.unreadCount = 0,
    this.lastVisitedAt = 0,
  });

  final String kind;
  final String id;
  final String name;
  final String latestBody;
  final String latestAuthor;
  final int latestAt;
  final int commentCount;
  final int totalCount;
  final int memberCount;
  final int unreadCount;
  final int lastVisitedAt;

  CircleActivitySummary copyWith({int? unreadCount, int? lastVisitedAt}) =>
      CircleActivitySummary(
        kind: kind,
        id: id,
        name: name,
        latestBody: latestBody,
        latestAuthor: latestAuthor,
        latestAt: latestAt,
        commentCount: commentCount,
        totalCount: totalCount,
        memberCount: memberCount,
        unreadCount: unreadCount ?? this.unreadCount,
        lastVisitedAt: lastVisitedAt ?? this.lastVisitedAt,
      );
}

final circleActivityBaseProvider =
    FutureProvider.autoDispose<List<CircleActivitySummary>>((ref) async {
      final service = ref.read(circleServiceProvider);
      final summaries = <CircleActivitySummary>[];
      final circles = await service.list();
      for (final circle in circles) {
        final posts = await service.feed(circleId: circle.circleId);
        posts.sort((a, b) => b.createdAt.compareTo(a.createdAt));
        final latest = posts.isEmpty ? null : posts.first;
        final comments = posts.where((post) => post.parentId.isNotEmpty).length;
        summaries.add(
          CircleActivitySummary(
            kind: circleKindShared,
            id: circle.circleId,
            name: circle.name,
            latestBody: latest?.body ?? '',
            latestAuthor: latest?.author ?? '',
            latestAt: latest?.createdAt ?? 0,
            commentCount: comments,
            totalCount: posts.length,
            memberCount: circle.members.length,
          ),
        );
      }
      final groups = await service.localGroups();
      for (final group in groups) {
        final members = await ref.read(
          effectiveGroupMembersProvider(group.recordId).future,
        );
        final posts = await ref.read(
          localGroupAuthorLensProvider(
            LocalGroupLensQuery(authors: members),
          ).future,
        );
        posts.sort((a, b) => b.timestamp.compareTo(a.timestamp));
        final Post? latest = posts.isEmpty ? null : posts.first;
        summaries.add(
          CircleActivitySummary(
            kind: circleKindLocal,
            id: group.recordId,
            name: group.name,
            latestBody: latest?.content ?? '',
            latestAuthor: latest?.author.pubkey ?? '',
            latestAt: latest == null
                ? 0
                : latest.timestamp.millisecondsSinceEpoch ~/ 1000,
            commentCount: latest?.replyCount ?? 0,
            totalCount: posts.length,
            memberCount: members.length,
          ),
        );
      }
      summaries.sort((a, b) => b.latestAt.compareTo(a.latestAt));
      return summaries;
    });

final circleActivityProvider =
    Provider<AsyncValue<List<CircleActivitySummary>>>((ref) {
      final base = ref.watch(circleActivityBaseProvider);
      final visits = ref.watch(circleVisitProvider);
      return base.whenData(
        (rows) => [
          for (final row in rows)
            () {
              final visit = visits[row.id];
              return row.copyWith(
                unreadCount: visit == null
                    ? row.totalCount
                    : (row.totalCount - visit.count).clamp(0, row.totalCount),
                lastVisitedAt: visit?.at ?? 0,
              );
            }(),
        ],
      );
    });

/// Digest is the default. An explicit off marker suppresses Home cards.
bool circleDigestEnabled(List<NoticeSubscriptionRow> rows, String circleId) {
  if (rows.any(
    (row) => row.kind == 'circle-off-notice' && row.value == circleId,
  )) {
    return false;
  }
  return true;
}

bool circleRepliesEnabled(List<NoticeSubscriptionRow> rows, String circleId) {
  return rows.any(
    (row) => row.kind == 'circle-replies-notice' && row.value == circleId,
  );
}
