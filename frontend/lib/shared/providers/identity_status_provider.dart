import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// One stated successor relationship, as this viewer's own signatures describe
/// it (`moderation.identityStatus`, ADR 0041, docs/nips/compromise-and-migration.md).
///
/// The two counts are the reason this class exists separately from the payload it
/// is parsed from. `attestations` is how many distinct people this viewer holds an
/// attestation from; `trustedAttestations` is the subset whose testimony *this
/// viewer* would carry. Rendered alone, the first number is the attack: five
/// hundred signatures cost an attacker minutes, and "500 attested" is exactly as
/// much work to render as the truth and makes the feature decorative. Rendered as a
/// pair it becomes a decision the reader can actually make, which is why the two are
/// kept side by side here and never collapsed into one field on the way to a
/// widget.
///
/// Note what is *not* here. There is no count of attestations from the old key or
/// from the successor itself, because the engine refuses to count them at all: a key
/// may deny claims about itself and may never authorise them (ADR 0041), and the
/// stolen key supplying the loudest endorsement in the room is the laundering attack
/// in its cheapest form. A Dart field for that number would be an invitation to
/// render reassurance the attacker wrote, so the parse below does not look for one
/// and the copy has nothing available to render.
class MigrationView {
  const MigrationView({
    required this.oldPubkey,
    required this.newPubkey,
    required this.oldCompromised,
    required this.claimedBySuccessor,
    required this.attestations,
    required this.trustedAttestations,
  });

  factory MigrationView.fromJson(Map<String, Object?> row) {
    // Both spellings, the personFlags rule: the Go structs carry lowercase json
    // tags, but a fixture written from the Go field names should read too, and a
    // missing int reads as 0 rather than throwing in a badge builder.
    String str(String key, String upper) =>
        ((row[key] ?? row[upper]) as String?) ?? '';
    int count(String key, String upper) =>
        ((row[key] ?? row[upper]) as num?)?.toInt() ?? 0;
    bool flag(String key, String upper) => (row[key] ?? row[upper]) == true;

    return MigrationView(
      oldPubkey: str('oldPubkey', 'OldPubkey'),
      newPubkey: str('newPubkey', 'NewPubkey'),
      oldCompromised: flag('oldCompromised', 'OldCompromised'),
      claimedBySuccessor: flag('claimedBySuccessor', 'ClaimedBySuccessor'),
      attestations: count('attestations', 'Attestations'),
      trustedAttestations: count('trustedAttestations', 'TrustedAttestations'),
    );
  }

  /// The account being left behind.
  final String oldPubkey;

  /// The account claiming to continue it.
  final String newPubkey;

  /// Whether *this viewer* holds a self-signed alarm about [oldPubkey]. A claim is
  /// publishable whether or not the alarm exists - an ordinary rotation is the same
  /// statement (ADR 0042) - so this decides the words, not whether the row exists.
  final bool oldCompromised;

  /// Whether the successor itself signed the claim. A "migration" that only a third
  /// party published is a rumour about a key, and the UI says which it is holding
  /// rather than rendering both as a migration.
  final bool claimedBySuccessor;

  /// The denominator: every distinct attester this viewer holds a signature from,
  /// the successor and the old key excluded by construction.
  final int attestations;

  /// The numerator: the subset of [attestations] this viewer would carry testimony
  /// from, computed from this viewer's own trust on the read that produced this
  /// value.
  final int trustedAttestations;
}

/// What this device can honestly say about one key: whether this viewer is treating
/// it as compromised, and in which direction any migration runs.
///
/// Derived per viewer, on every read, from the signatures this device happens to
/// hold plus this device's own trust. Two viewers get two answers and neither is
/// authoritative - that is the design, not a synchronisation bug - so nothing here
/// is ever cached across a read or summarised into a network-wide figure.
class IdentityStatusView {
  const IdentityStatusView({
    required this.compromised,
    required this.continues,
    required this.succeededBy,
  });

  factory IdentityStatusView.fromJson(Map<String, Object?> payload) {
    List<MigrationView> rows(String key, String upper) {
      final Object? raw = payload[key] ?? payload[upper];
      if (raw is! List) return const <MigrationView>[];
      return raw
          .whereType<Map>()
          .map((Map raw) => MigrationView.fromJson(raw.cast<String, Object?>()))
          .toList(growable: false);
    }

    return IdentityStatusView(
      compromised: (payload['compromised'] ?? payload['Compromised']) == true,
      continues: rows('continues', 'Continues'),
      succeededBy: rows('succeededBy', 'SucceededBy'),
    );
  }

  static const IdentityStatusView empty = IdentityStatusView(
    compromised: false,
    continues: <MigrationView>[],
    succeededBy: <MigrationView>[],
  );

  /// This viewer's own quarantine flag for the key asked about: true when this
  /// device holds a *self-signed* `key-compromised` alarm about it. A third party's
  /// label about someone else is a rumour and sets nothing, which is what stops
  /// "silence this person" from being a one-signature attack.
  final bool compromised;

  /// The accounts this key says it continues (read from the successor's side).
  final List<MigrationView> continues;

  /// The accounts that claim to continue this key (read from the old one's side):
  /// "this account was compromised, and here is where they say they went".
  final List<MigrationView> succeededBy;

  bool get hasMigration => continues.isNotEmpty || succeededBy.isNotEmpty;
}

/// One key's identity state, via `moderation.identityStatus`.
///
/// A FutureProvider family rather than a Notifier, `personFlagsProvider`'s shape:
/// there is nothing to write here, and the three verbs that change the answer
/// (`declareCompromised`, `claimMigration`, `attestMigration`) invalidate this and
/// let the next read re-derive it. The re-derivation is not a refresh optimisation -
/// the answer is a function of this viewer's trust, so a trust change is supposed to
/// change the tally without anything on the wire being rewritten.
final identityStatusProvider = FutureProvider.autoDispose
    .family<IdentityStatusView, String>((ref, pubkey) async {
      final engine = ref.watch(engineProvider);
      final payload = await engine.query(
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationIdentityStatus,
        payload: <String, Object?>{'pubkey': pubkey},
        // Boot-window congestion: the read re-issues idempotently.
        retries: 2,
      );
      return IdentityStatusView.fromJson(payload);
    });
