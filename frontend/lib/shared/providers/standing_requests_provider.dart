import 'dart:async';

import 'package:flutter/foundation.dart' show visibleForTesting;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// What one standing request chases (relays-as-trackers ticket 14, built
/// on ticket 21's on-demand wiring and ticket 19's saved-article gap
/// scanning). The user-created kinds are the "did I ask for this" half —
/// cancelable, because the user who asked can also change their mind. The
/// automatic kinds are the background sweep's own open work — read-only,
/// because cancelling one would not make the local gap it chases go away;
/// the next sweep just re-detects it.
enum StandingRequestKind { id, profile, replies, wantedId, savedArticle }

/// One row of `Backfill.Pending()`'s readout: what is being chased, since
/// when, and whether this node itself asked for it (as opposed to the
/// sweep deciding to).
class StandingRequestEntry {
  const StandingRequestEntry({
    required this.id,
    required this.requestedAt,
    required this.kind,
  });

  final String id;
  final DateTime requestedAt;
  final StandingRequestKind kind;

  /// Only the on-demand kinds have a cancel RPC on the backend
  /// (`CancelOnDemandID`/`CancelOnDemandProfile`/`CancelOnDemandReplies`) —
  /// see `PendingReadout`'s own comment on why the automatic side has none.
  bool get cancelable => switch (kind) {
    StandingRequestKind.id ||
    StandingRequestKind.profile ||
    StandingRequestKind.replies => true,
    StandingRequestKind.wantedId || StandingRequestKind.savedArticle => false,
  };

  /// The wire word `net.cancelRequest` expects for this kind — null for the
  /// automatic kinds, which have no cancel op to call.
  String? get cancelWireKind => switch (kind) {
    StandingRequestKind.id => 'id',
    StandingRequestKind.profile => 'profile',
    StandingRequestKind.replies => 'replies',
    StandingRequestKind.wantedId || StandingRequestKind.savedArticle => null,
  };
}

/// One completed standing request: both timestamps and the same kind used by
/// the live screen. Unlike a live row it is never cancelable; the content has
/// already arrived. The two automatic kinds still identify background work.
class CompletedStandingRequestEntry {
  const CompletedStandingRequestEntry({
    required this.id,
    required this.kind,
    required this.requestedAt,
    required this.satisfiedAt,
  });

  final String id;
  final StandingRequestKind kind;
  final DateTime requestedAt;
  final DateTime satisfiedAt;

  bool get userCreated => switch (kind) {
    StandingRequestKind.id ||
    StandingRequestKind.profile ||
    StandingRequestKind.replies => true,
    StandingRequestKind.wantedId || StandingRequestKind.savedArticle => false,
  };
}

/// The two halves of what this node is currently chasing over the network:
/// requests the user themselves asked for (profiles, replies, specific
/// missing posts), and requests the background gap scanner issued on its
/// own (missing ids peers have announced, saved-article revisions still
/// absent). Both come off the same `net.state` read ticket 08 already
/// built — this provider is the first consumer of the full `pending`
/// object, where every prior screen read only its three aggregate counts.
class StandingRequestsSnapshot {
  const StandingRequestsSnapshot({
    required this.userCreated,
    required this.automatic,
    this.history = const <CompletedStandingRequestEntry>[],
  });

  final List<StandingRequestEntry> userCreated;
  final List<StandingRequestEntry> automatic;
  final List<CompletedStandingRequestEntry> history;

  bool get isEmpty => userCreated.isEmpty && automatic.isEmpty;
}

List<StandingRequestEntry> _parseRows(Object? raw, StandingRequestKind kind) {
  final List<StandingRequestEntry> out = <StandingRequestEntry>[];
  for (final Object? row in raw as List<Object?>? ?? const <Object?>[]) {
    if (row is! Map) continue;
    final Object? id = row['id'];
    if (id is! String || id.isEmpty) continue;
    final Object? at = row['requestedAt'];
    final DateTime when = at is String
        ? (DateTime.tryParse(at) ?? DateTime.now())
        : DateTime.now();
    out.add(StandingRequestEntry(id: id, requestedAt: when, kind: kind));
  }
  return out;
}

List<CompletedStandingRequestEntry> _parseHistoryRows(Object? raw) {
  final List<CompletedStandingRequestEntry> out =
      <CompletedStandingRequestEntry>[];
  for (final Object? row in raw as List<Object?>? ?? const <Object?>[]) {
    if (row is! Map) continue;
    final Object? id = row['id'];
    if (id is! String || id.isEmpty) continue;
    final StandingRequestKind? kind = switch (row['kind']) {
      'id' => StandingRequestKind.id,
      'profile' => StandingRequestKind.profile,
      'replies' => StandingRequestKind.replies,
      'wantedId' => StandingRequestKind.wantedId,
      'savedArticle' => StandingRequestKind.savedArticle,
      _ => null,
    };
    if (kind == null) continue;
    final Object? requestedAt = row['requestedAt'];
    final Object? satisfiedAt = row['satisfiedAt'];
    if (requestedAt is! String || satisfiedAt is! String) continue;
    final DateTime? requested = DateTime.tryParse(requestedAt);
    final DateTime? satisfied = DateTime.tryParse(satisfiedAt);
    // A completion without either half of its persisted lifetime is not a
    // trustworthy history row. Unlike live timestamps, there is no meaningful
    // "now" fallback to invent.
    if (requested == null || satisfied == null) continue;
    out.add(
      CompletedStandingRequestEntry(
        id: id,
        kind: kind,
        requestedAt: requested,
        satisfiedAt: satisfied,
      ),
    );
  }
  return out;
}

/// The live standing-requests view, polled while a reader watches it — same
/// posture as [netStateProvider] (relays-as-trackers ticket 08), including
/// reading through the identical `net.state` op: this is a second,
/// purpose-built parse of the same payload, not a second network read.
final standingRequestsProvider = FutureProvider<StandingRequestsSnapshot>((
  ref,
) async {
  final Timer timer = Timer(standingRequestsRefresh, ref.invalidateSelf);
  ref.onDispose(timer.cancel);

  final Map<String, Object?> payload = await EngineHelper.sendQuery(
    engine: ref.watch(engineProvider),
    module: BackendEndpoints.netModule,
    operation: BackendEndpoints.netState,
  );

  final Map<dynamic, dynamic> reading =
      payload['reading'] as Map<dynamic, dynamic>? ??
      const <dynamic, dynamic>{};
  final Map<dynamic, dynamic> pending =
      reading['pending'] as Map<dynamic, dynamic>? ??
      const <dynamic, dynamic>{};

  final List<StandingRequestEntry> userCreated = <StandingRequestEntry>[
    ..._parseRows(pending['onDemandIds'], StandingRequestKind.id),
    ..._parseRows(pending['onDemandProfiles'], StandingRequestKind.profile),
    ..._parseRows(pending['onDemandReplies'], StandingRequestKind.replies),
  ]..sort((a, b) => a.requestedAt.compareTo(b.requestedAt));

  final List<StandingRequestEntry> automatic = <StandingRequestEntry>[
    ..._parseRows(pending['wantedIdList'], StandingRequestKind.wantedId),
    ..._parseRows(
      pending['closedDiscoveryWants'],
      StandingRequestKind.savedArticle,
    ),
  ]..sort((a, b) => a.requestedAt.compareTo(b.requestedAt));

  final List<CompletedStandingRequestEntry> history =
      _parseHistoryRows(pending['history'])..sort((a, b) {
        final int bySatisfaction = b.satisfiedAt.compareTo(a.satisfiedAt);
        return bySatisfaction != 0 ? bySatisfaction : a.id.compareTo(b.id);
      });

  return StandingRequestsSnapshot(
    userCreated: userCreated,
    automatic: automatic,
    history: history,
  );
}, retry: (_, _) => null);

/// The poll cadence behind [standingRequestsProvider]. Shorter than
/// [netStateProvider]'s 45s — this screen exists specifically so a reader
/// watching a single "ask network" request can see it resolve, and a
/// loading state that takes 45s to visibly update reads as stuck. A
/// `@visibleForTesting` static for the same reason net_state_provider's is:
/// a widget test's fake clock must not leak a pending timer past teardown.
@visibleForTesting
Duration standingRequestsRefresh = const Duration(seconds: 15);

/// Cancels one on-demand request (relays-as-trackers ticket 14's "stop
/// waiting on this"). A no-op for an automatic entry —
/// [StandingRequestEntry.cancelWireKind] is null, so nothing is sent.
///
/// Takes the engine directly rather than a [WidgetRef]: [WidgetRef] is an
/// interface a test cannot stand up without a real widget tree, and this
/// function's only two jobs — send the command, then tell the caller it
/// worked — do not need anything else a ref would offer. The call site
/// (always inside a [ConsumerWidget]) supplies `ref.read(engineProvider)`
/// and `() => ref.invalidate(standingRequestsProvider)` for the two
/// parameters below.
Future<void> cancelStandingRequest({
  required HyfaeEngine engine,
  required StandingRequestEntry entry,
  required void Function() onCancelled,
}) async {
  final String? kind = entry.cancelWireKind;
  if (kind == null) return;
  await EngineHelper.sendCommand(
    engine: engine,
    module: BackendEndpoints.netModule,
    operation: BackendEndpoints.netCancelRequest,
    payload: <String, Object?>{'kind': kind, 'id': entry.id},
  );
  onCancelled();
}
