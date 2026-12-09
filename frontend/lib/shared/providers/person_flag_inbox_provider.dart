import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../modules/profile/mutes_provider.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// One original kind:1985 person-label event in the decision surface.
class PersonFlagInboxItem {
  const PersonFlagInboxItem({
    required this.subjectPubkey,
    required this.labelerPubkey,
    required this.namespace,
    required this.value,
    required this.reason,
    required this.createdAt,
    required this.eventId,
    required this.flaggerTrust,
    required this.blocked,
    this.excluded = false,
    this.viewerVote,
    this.flaggingTrust = 0.0,
    this.agreeCount = 0,
    this.disagreeCount = 0,
  });

  factory PersonFlagInboxItem.fromJson(Map<String, Object?> row) {
    final label = (row['label'] as Map?)?.cast<String, Object?>() ?? const {};
    final vote = row['viewerVote'];
    return PersonFlagInboxItem(
      subjectPubkey: label['subjectPubkey']?.toString() ?? '',
      labelerPubkey: label['labelerPubkey']?.toString() ?? '',
      namespace: label['namespace']?.toString() ?? '',
      value: label['value']?.toString() ?? '',
      reason: label['reason']?.toString() ?? '',
      createdAt: (label['createdAt'] as num?)?.toInt() ?? 0,
      eventId: label['eventId']?.toString() ?? '',
      flaggerTrust: (row['flaggerTrust'] as num?)?.toDouble() ?? 0.0,
      blocked: row['blocked'] == true,
      excluded: row['excluded'] == true,
      viewerVote: vote is bool ? vote : null,
      flaggingTrust: (row['flaggingTrust'] as num?)?.toDouble() ?? 0.0,
      agreeCount: (row['agreeCount'] as num?)?.toInt() ?? 0,
      disagreeCount: (row['disagreeCount'] as num?)?.toInt() ?? 0,
    );
  }

  final String subjectPubkey;
  final String labelerPubkey;
  final String namespace;
  final String value;
  final String reason;
  final int createdAt;
  final String eventId;
  final double flaggerTrust;

  /// The flagger's accrued standing on the flag axis (currentFlagTrust
  /// semantics) — the number that prices their judgment, beside the
  /// overall figure (moderation-ux ticket 16's M3).
  final double flaggingTrust;

  /// The held verdict split on this exact flag (latest per voter
  /// included): "N agreed, M disagreed" beside the vote controls.
  final int agreeCount;
  final int disagreeCount;
  final bool blocked;

  /// True when the flagger's moderation influence is switched off for
  /// this viewer (moderation-ux ticket 05): the flag still renders — a
  /// decision surface, not an archive — and a vote on it moves the
  /// flagger's standing, never this viewer's acting set.
  final bool excluded;

  /// Null means no vote held by this viewer; it is never neutral.
  final bool? viewerVote;
}

class PersonFlagInboxState {
  const PersonFlagInboxState({
    this.items = const <PersonFlagInboxItem>[],
    this.loading = true,
    this.error,
  });

  final List<PersonFlagInboxItem> items;
  final bool loading;
  final String? error;

  PersonFlagInboxState copyWith({
    List<PersonFlagInboxItem>? items,
    bool? loading,
    Object? error = _unset,
  }) {
    return PersonFlagInboxState(
      items: items ?? this.items,
      loading: loading ?? this.loading,
      error: identical(error, _unset) ? this.error : error as String?,
    );
  }

  static const Object _unset = Object();
}

final personFlagInboxProvider =
    NotifierProvider.autoDispose<
      PersonFlagInboxController,
      PersonFlagInboxState
    >(PersonFlagInboxController.new);

/// Cross-subject person-flag decisions, newest first. Mutes remain the
/// existing mute provider's authoritative state; the inbox refreshes it
/// alongside its own rows so a newly muted/unmuted subject renders.
class PersonFlagInboxController extends Notifier<PersonFlagInboxState> {
  int _refreshGeneration = 0;

  @override
  PersonFlagInboxState build() {
    unawaited(refresh());
    return const PersonFlagInboxState(loading: true);
  }

  Future<void> refresh() async {
    final generation = ++_refreshGeneration;
    try {
      final payload = await ref.read(engineProvider).query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationPersonFlagInbox,
        payload: <String, Object?>{'limit': 30},
        // OPFS congestion family (ticket 09): idempotent read, retry.
        retries: 2,
      );
      if (!ref.mounted || generation != _refreshGeneration) return;
      final raw = payload['items'] as List? ?? const <dynamic>[];
      final items = raw
          .whereType<Map>()
          .map(
            (row) => PersonFlagInboxItem.fromJson(row.cast<String, Object?>()),
          )
          .toList(growable: false);
      state = state.copyWith(items: items, loading: false, error: null);
    } catch (e) {
      if (!ref.mounted || generation != _refreshGeneration) return;
      state = state.copyWith(loading: false, error: e.toString());
    }
  }

  /// Casts or reverses the viewer's anchored 8825 verdict. The backend
  /// rejects a missing anchor; this is a wire call, never a local
  /// fabricated vote.
  Future<void> vote(PersonFlagInboxItem item, bool agree) async {
    await ref.read(engineProvider).command(
      module: BackendEndpoints.moderationModule,
      operation: BackendEndpoints.moderationVotePerson,
      payload: <String, Object?>{
        'labelEventId': item.eventId,
        'labeler': item.labelerPubkey,
        'namespace': item.namespace,
        'value': item.value,
        'agree': agree,
      },
    );
    unawaited(refresh());
  }

  /// Personal, local-authoritative mute decision. Delegates to the existing
  /// mute provider so the hidden-content log and profile surface see it.
  Future<void> toggleMute(PersonFlagInboxItem item) async {
    final controller = ref.read(mutesProvider.notifier);
    if (controller.isMuted(item.subjectPubkey)) {
      await controller.unmute(item.subjectPubkey, target: item.subjectPubkey);
    } else {
      await controller.mute(item.subjectPubkey, target: item.subjectPubkey);
    }
    unawaited(refresh());
  }
}
