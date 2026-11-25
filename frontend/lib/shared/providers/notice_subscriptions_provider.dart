import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../models/post.dart';
import '../models/serializers/post_serializer.dart';

/// The subject vocabulary the subscription ops take (retention.go's
/// `subscriptionSubjects`): the UI subscribes to subjects, never to the
/// storage kind strings the rows come back with.
const String noticeSubjectPerson = 'person';
const String noticeSubjectTag = 'tag';
const String noticeSubjectThread = 'thread';

/// One notice subscription (notification-forwarding ticket 03): a subject
/// the node hears about through post notices, with the relay-fetch plan
/// the subscription surfaces label — notify-only ("you hear about new
/// posts; content is fetched when you open them") vs fetch-everything.
class NoticeSubscriptionRow {
  const NoticeSubscriptionRow({
    required this.kind,
    required this.value,
    required this.notifyOnly,
  });

  factory NoticeSubscriptionRow.fromJson(Map<Object?, Object?> row) {
    return NoticeSubscriptionRow(
      kind: row['kind']?.toString() ?? '',
      value: row['value']?.toString() ?? '',
      notifyOnly: row['notifyOnly'] == true,
    );
  }

  /// The notice-scope kind: person-notice | exact-tag-notice | thread.
  /// Storage vocabulary, not the subject the ops take.
  final String kind;
  final String value;
  final bool notifyOnly;

  String get scope => '$kind:$value';
}

/// The backend's scope-kind strings, mirrored for the mapping the ops
/// perform (retention.go's `subscriptionSubjects`). Kept next to the
/// subject constants so the pair cannot drift apart silently.
const Map<String, String> _noticeKinds = <String, String>{
  noticeSubjectPerson: 'person-notice',
  noticeSubjectTag: 'exact-tag-notice',
  noticeSubjectThread: 'thread',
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
/// revert on failure, so a row the UI shows is a row the backend took.
final noticeSubscriptionsProvider =
    AsyncNotifierProvider<
      NoticeSubscriptionsController,
      List<NoticeSubscriptionRow>
    >(NoticeSubscriptionsController.new);

class NoticeSubscriptionsController
    extends AsyncNotifier<List<NoticeSubscriptionRow>> {
  @override
  Future<List<NoticeSubscriptionRow>> build() async {
    try {
      final Map<String, Object?> response = await EngineHelper.sendQuery(
        engine: ref.watch(engineProvider),
        module: BackendEndpoints.retentionModule,
        operation: BackendEndpoints.retentionSubscriptionList,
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
    } on Exception catch (e) {
      // A failed read leaves the last known state visible and the next
      // invalidation retries, rather than inventing rows (the
      // pinned-tags controller's load-failure stance).
      debugPrint('notice-subscription load failed: $e');
      return const <NoticeSubscriptionRow>[];
    }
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
  /// (`retention.subscription.set`). Optimistic; reverts on failure.
  Future<bool> setPlan({
    required String subject,
    required String value,
    required bool notifyOnly,
  }) async {
    final String? kind = noticeKindForSubject(subject);
    final String normalized = normalizeSubscriptionValue(subject, value);
    if (kind == null || normalized.isEmpty) return false;
    final List<NoticeSubscriptionRow> previous = await _rows();
    final NoticeSubscriptionRow next = NoticeSubscriptionRow(
      kind: kind,
      value: normalized,
      notifyOnly: notifyOnly,
    );
    state = AsyncData(<NoticeSubscriptionRow>[
      ...previous.where((NoticeSubscriptionRow row) => row.scope != next.scope),
      next,
    ]);
    try {
      final Map<String, Object?> response = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.retentionModule,
        operation: BackendEndpoints.retentionSubscriptionSet,
        payload: <String, Object?>{
          'subject': subject,
          'value': normalized,
          'notifyOnly': notifyOnly,
        },
      );
      // The op answers the plan it took; trust the answer over the
      // optimistic value so the row never shows a plan the backend
      // refused.
      final bool taken = response['notifyOnly'] == true;
      if (taken != notifyOnly) {
        state = AsyncData(<NoticeSubscriptionRow>[
          ...previous.where(
            (NoticeSubscriptionRow row) => row.scope != next.scope,
          ),
          NoticeSubscriptionRow(
            kind: kind,
            value: normalized,
            notifyOnly: taken,
          ),
        ]);
      }
      return true;
    } on Exception catch (e) {
      debugPrint('notice-subscription set failed: $e');
      state = AsyncData(previous);
      return false;
    }
  }

  /// Removes one notice subscription (`retention.subscription.remove`).
  /// Optimistic; reverts on failure.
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
      );
      return true;
    } on Exception catch (e) {
      debugPrint('notice-subscription remove failed: $e');
      state = AsyncData(previous);
      return false;
    }
  }

  /// The tag subscription's plan, creating the fetch-everything one when
  /// the tag has no notice subscription yet. Used by the pin flow: the
  /// subscribe action's third effect (relay-fetch plan) must exist once
  /// the tag is subscribed, but an existing plan — a notify-only one in
  /// particular — is never silently reset by re-subscribing.
  Future<bool> ensureTagPlan(String tag, {required bool notifyOnly}) async {
    // The preserve-existing-plan check needs the loaded list; a
    // notify-only plan in particular is never reset by re-subscribing.
    final List<NoticeSubscriptionRow> rows = await _rows();
    final NoticeSubscriptionRow? existing = rows
        .where(
          (NoticeSubscriptionRow row) =>
              row.kind == noticeKindForSubject(noticeSubjectTag) &&
              row.value == normalizeSubscriptionValue(noticeSubjectTag, tag),
        )
        .firstOrNull;
    if (existing != null) return true;
    return setPlan(
      subject: noticeSubjectTag,
      value: tag,
      notifyOnly: notifyOnly,
    );
  }
}

/// The tag census can only list tags this node holds posts for; a notice
/// subscription to a tag with nothing held yet is still a subscription,
/// so the subscription home merges these rows into its inventory.
final noticeOnlyTagValuesProvider = Provider<List<String>>((ref) {
  return ref
          .watch(noticeSubscriptionsProvider)
          .value
          ?.where((NoticeSubscriptionRow row) => row.kind == 'exact-tag-notice')
          .map((NoticeSubscriptionRow row) => row.value)
          .toList(growable: false) ??
      const <String>[];
});

/// Watched threads, keyed by thread root id — the value the thread
/// subscription carries (`Note.ReplyTo.Root`).
final watchedThreadsProvider = Provider<List<NoticeSubscriptionRow>>((ref) {
  return ref
          .watch(noticeSubscriptionsProvider)
          .value
          ?.where((NoticeSubscriptionRow row) => row.kind == 'thread')
          .toList(growable: false) ??
      const <NoticeSubscriptionRow>[];
});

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
        operation: BackendEndpoints.twitterPostGet,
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
