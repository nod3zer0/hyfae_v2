import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// One label on one person, as this viewer sees it
/// (moderation.personFlags): the trusted side is what the profile's
/// badge row renders — a stranger's report about a person has no
/// effect on what this viewer sees (ADR 0022, the same rule the post
/// label split runs).
class PersonLabelView {
  const PersonLabelView({
    required this.namespace,
    required this.value,
    required this.reason,
    required this.labelerPubkey,
    required this.flaggerTrust,
  });

  factory PersonLabelView.fromJson(Map<String, Object?> row) {
    // The wire row embeds repository.PersonLabel flattened alongside
    // the flaggerTrust wrapper field — both spellings read for fixture
    // tolerance, PostLabelView's own wire-key rule.
    String str(Object? key, Object? fallbackKey) =>
        (row[key] ?? row[fallbackKey]) as String? ?? '';
    return PersonLabelView(
      namespace: str('Namespace', 'namespace'),
      value: str('Value', 'value'),
      reason: str('Reason', 'reason'),
      labelerPubkey: str('LabelerPubkey', 'labelerPubkey'),
      flaggerTrust: ((row['flaggerTrust'] ?? row['FlaggerTrust']) as num? ?? 0)
          .toDouble(),
    );
  }

  /// One of "ugc" (warning), "annotation" (neutral note), "appreciation"
  /// (positive signal) — the mechanism-level severity, ADR 0022 as
  /// amended. Same closed set as post labels: the labelled thing
  /// differs, not the judgement vocabulary.
  final String namespace;

  /// Open vocabulary under the namespace, the same starter set the
  /// report sheet offers for posts.
  final String value;
  final String reason;
  final String labelerPubkey;

  /// This node's overall trust in the labeler (1 for the viewer's own
  /// labels — own flags are trusted outright), only meaningful on the
  /// trusted side of the split.
  final double flaggerTrust;

  bool get isWarning => namespace == 'ugc';
  bool get isPositive => namespace == 'appreciation';
}

/// moderation.personFlags' full read: the trusted/untrusted split for
/// one person. No tally tiers here (deliberately, backend-side too):
/// the tally's acting effects are post render concerns — a person
/// label surfaces as a profile badge for the reader to weigh, it
/// never acts on its own.
class PersonFlagsView {
  const PersonFlagsView({required this.trusted, required this.untrusted});

  factory PersonFlagsView.fromJson(Map<String, Object?> payload) {
    List<PersonLabelView> labelRows(String key) {
      final Object? rows = payload[key];
      if (rows is! List) return const <PersonLabelView>[];
      return rows
          .whereType<Map>()
          .map((row) => PersonLabelView.fromJson(row.cast<String, Object?>()))
          .toList(growable: false);
    }

    return PersonFlagsView(
      trusted: labelRows('trusted'),
      untrusted: labelRows('untrusted'),
    );
  }

  static const PersonFlagsView empty = PersonFlagsView(
    trusted: <PersonLabelView>[],
    untrusted: <PersonLabelView>[],
  );

  final List<PersonLabelView> trusted;
  final List<PersonLabelView> untrusted;
}

/// The labels on one person, read via moderation.personFlags. A
/// FutureProvider (not a Notifier) because there is nothing to write
/// here: the report sheet's flagPerson submission invalidates this
/// provider, and the next read picks up the change — postLabels'
/// own shape.
final personFlagsProvider = FutureProvider.autoDispose
    .family<PersonFlagsView, String>((ref, pubkey) async {
      final engine = ref.watch(engineProvider);
      final payload = await EngineHelper.sendQuery(
        engine: engine,
        module: BackendEndpoints.moderationModule,
        operation: BackendEndpoints.moderationPersonFlags,
        payload: <String, Object?>{'pubkey': pubkey},
      );
      return PersonFlagsView.fromJson(payload);
    });
