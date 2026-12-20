import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../services/sync_service.dart';
import '../models/post.dart';
import '../models/serializers/post_serializer.dart';

/// The subject vocabulary the subscription ops take (retention.go's
/// `subscriptionSubjects`): the UI subscribes to subjects, never to the
/// storage kind strings the rows come back with.
const String noticeSubjectPerson = 'person';
const String noticeSubjectTag = 'tag';
const String noticeSubjectThread = 'thread';
const String watchSubjectThread = 'thread-content';
const String noticeSubjectCircle = 'circle';
const String noticeSubjectCircleReplies = 'circle-replies';
const String noticeSubjectCircleOff = 'circle-off';

/// One notice subscription (notification-forwarding ticket 03, resolved
/// by the thread-content ticket): a subject the node hears about through
/// post notices, or a thread it durably watches. There is one state —
/// subscribed — so the surfaces label the row "Subscribed".
class NoticeSubscriptionRow {
  const NoticeSubscriptionRow({required this.kind, required this.value});

  factory NoticeSubscriptionRow.fromJson(Map<Object?, Object?> row) {
    return NoticeSubscriptionRow(
      kind: row['kind']?.toString() ?? '',
      value: row['value']?.toString() ?? '',
    );
  }

  /// The subscription scope kind: person-notice, exact-tag-notice, thread,
  /// or thread-content.
  final String kind;
  final String value;

  String get scope => '$kind:$value';
}

/// The backend's scope-kind strings, mirrored for the mapping the ops
/// perform (retention.go's `subscriptionSubjects`). Kept next to the
/// subject constants so the pair cannot drift apart silently.
const Map<String, String> _noticeKinds = <String, String>{
  noticeSubjectPerson: 'person-notice',
  noticeSubjectTag: 'exact-tag-notice',
  noticeSubjectThread: 'thread',
  watchSubjectThread: 'thread-content',
  noticeSubjectCircle: 'circle-notice',
  noticeSubjectCircleReplies: 'circle-replies-notice',
  noticeSubjectCircleOff: 'circle-off-notice',
};

String? noticeKindForSubject(String subject) => _noticeKinds[subject];

/// Normalizes a subject value the way each kind's sibling content path
/// does (retention.go's `normalizeSubscriptionValue`): tags lose their
/// leading `#` so `#mycology` and `mycology` are one subscription.
String normalizeSubscriptionValue(String subject, String value) {
  value = value.trim();
  if (subject == noticeSubjectTag) {
    value = value.replaceFirst(RegExp('^#'), '').trim();
  }
  return value;
}

/// Every notice subscription the backend holds, and the ops that change
/// them. Read once at build; set/remove write through optimistically and
/// resync from the backend on failure, so a row the UI shows is a row
/// the backend took (or, after a failed remove, no longer does).
final noticeSubscriptionsProvider =
    AsyncNotifierProvider<
      NoticeSubscriptionsController,
      List<NoticeSubscriptionRow>
    >(NoticeSubscriptionsController.new);

class NoticeSubscriptionsController
    extends AsyncNotifier<List<NoticeSubscriptionRow>> {
  @override
  Future<List<NoticeSubscriptionRow>> build() async {
    // The engine-swap watch the original build held directly;
    // _loadRows reads the engine so the failure resyncs reuse it.
    ref.watch(engineProvider);
    // A burned read ladder (boot burst, backfill storm) used to leave
    // the ledger empty for the whole session — the union home renders
    // pins only, and a tag whose pin write also burned looks gone.
    // Same bounded retry as the pinned-tags load: three rounds spaced
    // 2s; an honest empty answer skips the loop.
    var attempt = 0;
    while (true) {
      try {
        return await _loadRows();
      } on Exception catch (e) {
        if (attempt >= 2) {
          // A failed read leaves the last known state visible and the
          // next invalidation retries, rather than inventing rows (the
          // pinned-tags controller's load-failure stance).
          debugPrint('notice-subscription load failed: $e');
          return const <NoticeSubscriptionRow>[];
        }
        attempt++;
        await Future<void>.delayed(const Duration(seconds: 2));
      }
    }
  }

  /// The backend's rows: the list read plus its shape mapping, one
  /// implementation for the provider's build and the failure resyncs.
  Future<List<NoticeSubscriptionRow>> _loadRows() async {
    final Map<String, Object?> response = await EngineHelper.sendQuery(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.retentionModule,
      operation: BackendEndpoints.retentionSubscriptionList,
      retries: 2, // boot-burst contention: reads re-issue idempotently
    );
    final List<Object?> rows = response['rows'] as List<Object?>? ?? const [];
    return rows
        .whereType<Map>()
        .map(
          (Map row) =>
              NoticeSubscriptionRow.fromJson(row.cast<Object?, Object?>()),
        )
        .where((NoticeSubscriptionRow row) => row.kind.isNotEmpty)
        .toList(growable: false);
  }

  NoticeSubscriptionRow? _find(String subject, String value) {
    final String? kind = noticeKindForSubject(subject);
    final String normalized = normalizeSubscriptionValue(subject, value);
    for (final NoticeSubscriptionRow row in state.value ?? const []) {
      if (row.kind == kind && row.value == normalized) return row;
    }
    return null;
  }

  /// The relay-fetch plan for one subject, or null when the subject has
  /// no notice subscription.
  NoticeSubscriptionRow? subscription(String subject, String value) =>
      _find(subject, value);

  /// The loaded list: the optimistic state when it has one, the build's
  /// own future otherwise. Every mutation waits it out - a still-loading
  /// state reads as empty, and mutating against that would reset a plan
  /// (or skip a removal) the loaded list holds.
  Future<List<NoticeSubscriptionRow>> _rows() async {
    final List<NoticeSubscriptionRow>? current = state.value;
    if (current != null) return current;
    return future;
  }

  /// Creates or updates one notice subscription's plan
  /// (`retention.subscription.set`). Optimistic; on failure resyncs from
  /// the backend rather than reverting to the stale snapshot — the
  /// write may have landed (the timeout-kill shape: the engine took the
  /// idempotent set while the caller's ladder burned), and reverting
  /// would silently undo a plan the backend took.
  Future<bool> setPlan({required String subject, required String value}) async {
    final String? kind = noticeKindForSubject(subject);
    final String normalized = normalizeSubscriptionValue(subject, value);
    if (kind == null || normalized.isEmpty) return false;
    final List<NoticeSubscriptionRow> previous = await _rows();
    final NoticeSubscriptionRow next = NoticeSubscriptionRow(
      kind: kind,
      value: normalized,
    );
    state = AsyncData(<NoticeSubscriptionRow>[
      ...previous.where((NoticeSubscriptionRow row) => row.scope != next.scope),
      next,
    ]);
    try {
      await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.retentionModule,
        operation: BackendEndpoints.retentionSubscriptionSet,
        payload: <String, Object?>{'subject': subject, 'value': normalized},
        retries: 2, // boot-burst contention: the op is idempotent-set
      );
      unawaited(_syncPlan(subject, normalized, deleted: false));
      return true;
    } on Exception catch (e) {
      debugPrint('notice-subscription set failed: $e');
      // The write may have landed while the ladder burned (the
      // timeout-kill shape): the ledger's own resync is the landed
      // oracle, so the report is the backend's truth, not the ladder's
      // outcome — a caller's rollback branch keys on it.
      await resync();
      return _find(subject, value) != null;
    }
  }

  /// Removes one notice subscription (`retention.subscription.remove`).
  /// Optimistic; on failure resyncs from the backend rather than
  /// reverting to the stale snapshot — the remove may have landed
  /// (the timeout-kill shape), and reverting would resurrect a row the
  /// backend dropped.
  Future<bool> remove({required String subject, required String value}) async {
    final String? kind = noticeKindForSubject(subject);
    final String normalized = normalizeSubscriptionValue(subject, value);
    if (kind == null || normalized.isEmpty) return false;
    final List<NoticeSubscriptionRow> previous = await _rows();
    final NoticeSubscriptionRow? removed = _find(subject, value);
    if (removed == null) return true;
    state = AsyncData(
      previous
          .where((NoticeSubscriptionRow row) => row.scope != removed.scope)
          .toList(growable: false),
    );
    try {
      await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.retentionModule,
        operation: BackendEndpoints.retentionSubscriptionRemove,
        payload: <String, Object?>{'subject': subject, 'value': normalized},
        retries: 2, // boot-burst contention: the op is idempotent-remove
      );
      unawaited(_syncPlan(subject, normalized, deleted: true));
      return true;
    } on Exception catch (e) {
      debugPrint('notice-subscription remove failed: $e');
      // The remove may have landed while the ladder burned: the
      // ledger's own resync is the landed oracle — the report is the
      // backend's truth (row gone = remove took), not the ladder's
      // outcome, so a caller's rollback branch keys on it.
      await resync();
      return _find(subject, value) == null;
    }
  }

  Future<void> _syncPlan(
    String subject,
    String value, {
    required bool deleted,
  }) async {
    try {
      await SyncService.applyMutation(
        ref.read(engineProvider),
        stream: 'notice-subscriptions',
        recordId: '$subject/$value',
        module: BackendEndpoints.retentionModule,
        operation: deleted
            ? BackendEndpoints.retentionSubscriptionRemove
            : BackendEndpoints.retentionSubscriptionSet,
        payload: {'subject': subject, 'value': value},
        localView: {'subject': subject, 'value': value},
        deleted: deleted,
      );
    } catch (error) {
      debugPrint('notice-subscription sync failed: $error');
    }
  }

  /// Re-reads the backend's rows into state. The failure handlers'
  /// honest rollback: a burned ladder says nothing about whether the
  /// backend took the op — the idempotent set/remove may have landed —
  /// so the backend's own state is the truth either way. Best-effort:
  /// a failed resync leaves the optimistic state standing (the next
  /// mutation or invalidation re-reads).
  Future<void> resync() async {
    try {
      state = AsyncData(await _loadRows());
    } on Exception catch (e) {
      debugPrint('notice-subscription resync failed: $e');
    }
  }

  /// The tag subscription, creating it when the tag has no notice
  /// subscription yet. Used by the pin flow: the subscribe action's
  /// third effect must exist once the tag is subscribed, but an
  /// existing subscription is never silently reset by re-subscribing.
  Future<bool> ensureTagPlan(String tag) async {
    // The preserve-existing check needs the loaded list; re-subscribing
    // is intentionally idempotent.
    final List<NoticeSubscriptionRow> rows = await _rows();
    final NoticeSubscriptionRow? existing = rows
        .where(
          (NoticeSubscriptionRow row) =>
              row.kind == noticeKindForSubject(noticeSubjectTag) &&
              row.value == normalizeSubscriptionValue(noticeSubjectTag, tag),
        )
        .firstOrNull;
    if (existing != null) return true;
    return setPlan(subject: noticeSubjectTag, value: tag);
  }
}

/// One watched thread's label for the subscription home: the root post's
/// first line when the node holds it, otherwise the honest "not held"
/// line — never raw event-id hex, which the screenshot passes already
/// evicted from every surface that once printed it. A response naming a
/// different post than the one asked for counts as not held, so a mock
/// (or a stale cache) cannot dress one thread up as another.
final threadRootLabelProvider = FutureProvider.autoDispose
    .family<String, String>((ref, rootId) async {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.watch(engineProvider),
        module: BackendEndpoints.postModule,
        operation: BackendEndpoints.postGet,
        payload: <String, Object?>{'postId': rootId},
      );
      final Post post = PostSerializer.fromJson(payload);
      if (post.id != rootId) {
        throw StateError('root post for watched thread not held');
      }
      final String line = post.content.trim().split('\n').first.trim();
      if (line.isEmpty) throw StateError('held root post carries no text');
      return line;
    });
