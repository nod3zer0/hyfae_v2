import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../../src/core/contracts/backend_contracts.dart'
    show EngineOperationType;

/// The viewer's standing roles over flaggers (moderation-standing
/// ticket 06): the device-local exclusion set (moderation.flaggerPolicy)
/// and the published vouch set.
///
/// Both halves read from the backend: the exclusion kv through
/// moderation.flaggerPolicy.get, the vouch set through
/// moderation.vouches.get — the SELF kind:11005 row the set op writes,
/// the same source the gate loads — so the picker's state survives a
/// restart and a whole-set replace can never clobber a vouch this
/// session never saw. A set op's response still updates the state
/// eagerly; the read is the authority.
final standingRolesProvider =
    NotifierProvider<StandingRolesController, StandingRoles>(
      StandingRolesController.new,
    );

class StandingRoles {
  const StandingRoles({
    this.excluded = const <String>{},
    this.loading = true,
    this.vouched = const <String>{},
  });

  final Set<String> excluded;
  final bool loading;
  final Set<String> vouched;

  /// The tri-state role of one flagger, derived: excluded is the
  /// device-local switch, vouched is the published judgment, and
  /// "standard" is the absence of both. A vouch and an exclusion are
  /// mutually exclusive roles — writing one retracts the other.
  FlaggerRole roleOf(String pubkey) {
    if (excluded.contains(pubkey)) return FlaggerRole.excluded;
    if (vouched.contains(pubkey)) return FlaggerRole.vouched;
    return FlaggerRole.standard;
  }

  bool isVouched(String pubkey) => vouched.contains(pubkey);

  StandingRoles copyWith({
    Set<String>? excluded,
    bool? loading,
    Set<String>? vouched,
  }) {
    return StandingRoles(
      excluded: excluded ?? this.excluded,
      loading: loading ?? this.loading,
      vouched: vouched ?? this.vouched,
    );
  }
}

enum FlaggerRole { vouched, standard, excluded }

/// The real-person attestation tally for one pubkey
/// (moderation.realPersonStanding): how many of the people this viewer
/// trusts attest the person is real. The [attestedCount]/[trustedCount]
/// pair is the badge's whole content — it renders together or not at
/// all, never the denominator alone.
class RealPersonStanding {
  const RealPersonStanding({
    required this.pubkey,
    this.attestedCount = 0,
    this.trustedCount = 0,
  });

  factory RealPersonStanding.fromJson(Map<String, Object?> json) {
    return RealPersonStanding(
      pubkey: json['pubkey']?.toString() ?? '',
      attestedCount: (json['attestedCount'] as num?)?.toInt() ?? 0,
      trustedCount: (json['trustedCount'] as num?)?.toInt() ?? 0,
    );
  }

  final String pubkey;
  final int attestedCount;
  final int trustedCount;
}

final realPersonStandingProvider = FutureProvider.autoDispose
    .family<RealPersonStanding, String>((ref, pubkey) async {
      final payload = await ref.read(engineProvider).query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationRealPersonStanding,
        payload: <String, Object?>{'pubkey': pubkey},
        // Boot-window congestion: the read re-issues idempotently.
        retries: 2,
      );
      return RealPersonStanding.fromJson(payload);
    });

class StandingRolesController extends Notifier<StandingRoles> {
  @override
  StandingRoles build() {
    unawaited(_loadRoles());
    return const StandingRoles();
  }

  Future<void> _loadRoles() async {
    // Both loads run fail-open: an unreadable read leaves that half at
    // its default (nobody excluded, nobody vouched) — the backend's own
    // direction, mirrored. The vouch read is the authority over the
    // set echo, so a vouch set through another session of this identity
    // shows up here.
    final results = await Future.wait(<Future<Map<String, Object?>?>>[
      _readPolicy(),
      _readVouches(),
    ]);
    if (!ref.mounted) return;
    final Object? rawExcluded = results[0]?['excluded'];
    final Object? rawVouched = results[1]?['pubkeys'];
    state = state.copyWith(
      excluded: <String>{
        if (rawExcluded is List)
          for (final Object? value in rawExcluded)
            if (value != null && value.toString().isNotEmpty)
              value.toString(),
      },
      vouched: <String>{
        if (rawVouched is List)
          for (final Object? value in rawVouched)
            if (value != null && value.toString().isNotEmpty)
              value.toString(),
      },
      loading: false,
    );
  }

  Future<Map<String, Object?>?> _readPolicy() async {
    try {
      return await ref.read(engineProvider).query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationFlaggerPolicyGet,
        // Boot-window congestion: the read re-issues idempotently.
        retries: 2,
      );
    } on Exception {
      return null;
    }
  }

  Future<Map<String, Object?>?> _readVouches() async {
    try {
      return await ref.read(engineProvider).query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationVouchesGet,
        // Boot-window congestion: the read re-issues idempotently.
        retries: 2,
      );
    } on Exception {
      return null;
    }
  }

  Future<void> _writePolicy(Set<String> excluded) async {
    await ref.read(engineProvider).command(
      module: BackendEndpoints.moderationModule,
      operation: BackendEndpoints.moderationFlaggerPolicySet,
      payload: <String, Object?>{'excluded': excluded.toList()},
    );
    if (!ref.mounted) return;
    state = state.copyWith(excluded: Set<String>.of(excluded));
  }

  /// The private switch: exclude one flagger (their labels count for
  /// nothing here) or return them to standard. The vouch half of the
  /// role pair is the other operation; neither writes the other.
  Future<void> setExcluded(String pubkey, bool excluded) async {
    final Set<String> next = Set<String>.of(state.excluded);
    if (excluded) {
      next.add(pubkey);
    } else {
      next.remove(pubkey);
    }
    await _writePolicy(next);
  }

  /// The published judgment: one whole-set write that adds or removes
  /// [pubkey]. The response echo is the read-back (no vouch read op
  /// exists — see the provider's head comment).
  Future<void> setVouch(String pubkey, bool vouched) async {
    final Set<String> next = Set<String>.of(state.vouched);
    if (vouched) {
      next.add(pubkey);
    } else {
      next.remove(pubkey);
    }
    // The command's success is the store's commitment; the echo's set
    // (sorted, normalized) updates the state eagerly, while the vouches
    // read remains the authority across sessions.
    await ref.read(engineProvider).request(
      module: BackendEndpoints.moderationModule,
      operation: BackendEndpoints.moderationSetVouches,
      type: EngineOperationType.command,
      payload: <String, Object?>{'pubkeys': next.toList()},
    );
    if (!ref.mounted) return;
    state = state.copyWith(vouched: Set<String>.of(next));
  }

}
