import 'dart:async';

import 'package:flutter/foundation.dart' show visibleForTesting;
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_endpoints.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';
import '../utils/npub.dart' as npub;

/// The subject vocabulary `rendezvous.noticeCoverage` spells on the wire
/// (notice_coverage_read.go's fixed claim vocabulary, not a free-form
/// label). Mirrored so the UI switches on constants, never on literals
/// scattered across call sites.
const String noticeSubjectTypeAuthor = 'author';
const String noticeSubjectTypeTag = 'tag';
const String noticeSubjectTypeThread = 'thread';

/// One qualifying claimant of a covered subject (network-view ticket 11):
/// who covers it, where their notices publish, and how fresh the presence
/// edition the claim borrows its liveness from is.
class NoticeClaimant {
  const NoticeClaimant({
    required this.pubkey,
    required this.name,
    required this.relayIds,
    required this.presenceAgeSeconds,
  });

  final String pubkey;

  /// Stored profile name when the nodes table holds one. Empty means the
  /// client renders the pubkey fallback — never a raw hex blob
  /// (`shortPubkey`, same rule every other surface renders names by).
  final String name;

  /// The claimant's outbox relays — the notice REQ leg's dial targets for
  /// this subject. Relay identities, not display names: entries that spell
  /// a URL render as its host, the rest as the shortened identity key.
  final List<String> relayIds;

  /// How old the claimant's latest presence edition is. The claim itself
  /// is static while the relationship holds; this number is what makes
  /// the forwarding layer honest about being alive. Rendered as an AGE
  /// ("2m ago"), never as an "online" boolean (ui-ux-principles).
  final int presenceAgeSeconds;

  String get label => name.isNotEmpty ? name : npub.shortPubkey(pubkey);

  /// The display form of one relay identity: a URL shows its host (the
  /// spelling every other relay row uses), anything else is a relay
  /// identity key and shows the shortened key instead of a 64-char blob.
  static String shortForm(String id) {
    for (final String scheme in <String>[
      'wss://',
      'ws://',
      'https://',
      'http://',
    ]) {
      if (id.startsWith(scheme)) {
        String host = id.substring(scheme.length);
        if (host.endsWith('/')) {
          host = host.substring(0, host.length - 1);
        }
        return host;
      }
    }
    // Relay identity keys come back as 64-hex; the shortened head keeps
    // them identifiable without ever reading as a URL.
    if (id.length > 12) {
      return '${id.substring(0, 8)}…';
    }
    return id;
  }
}

/// One covered subject with its qualifying claimants (network-view ticket
/// 11). The list is the covered-set gate's verdict as this viewer computed
/// it — a local truth about THIS node's forwarding layer, never a claim
/// about the network at large.
class NoticeCoverageEntry {
  const NoticeCoverageEntry({
    required this.subjectType,
    required this.subjectId,
    required this.subjectName,
    required this.claimants,
  });

  /// One of [noticeSubjectTypeAuthor], [noticeSubjectTypeTag],
  /// [noticeSubjectTypeThread].
  final String subjectType;
  final String subjectId;

  /// Human rendering when the backend holds one: a tag's own spelling for
  /// tag subjects, the stored profile name for author subjects. Empty
  /// means the client falls back to the ID — same rule the graph's
  /// nameless people render by.
  final String subjectName;
  final List<NoticeClaimant> claimants;

  /// What the row renders: the name when the wire carried one, otherwise
  /// the honest fallback for that subject kind.
  String get label {
    if (subjectName.isNotEmpty) {
      return subjectType == noticeSubjectTypeTag
          ? '#$subjectName'
          : subjectName;
    }
    return switch (subjectType) {
      noticeSubjectTypeTag => '#$subjectId',
      // Author and thread subjects fall back to a shortened key, never a
      // raw 64-hex blob (the notification preview's defect class).
      noticeSubjectTypeAuthor => npub.shortPubkey(subjectId),
      _ => NoticeClaimant.shortForm(subjectId),
    };
  }
}

/// The whole readout (network-view ticket 11): every subject the viewer's
/// covered-set gate currently counts covered. Sorted by subject type then
/// ID off the wire, so rendering order is deterministic without a second
/// sort. Empty is a valid day-zero answer, not an error.
class NoticeCoverage {
  const NoticeCoverage({required this.entries});

  final List<NoticeCoverageEntry> entries;

  bool get isEmpty => entries.isEmpty;

  /// Payload parser, public so provider tests pin it without a widget
  /// tree (the networkGraphProvider.parseForTest idiom). Unknown subject
  /// types still parse — the vocabulary is fixed but the UI must not
  /// silently drop a row the gate counted.
  static NoticeCoverage parse(Map<String, Object?> payload) {
    final List<NoticeCoverageEntry> entries = <NoticeCoverageEntry>[];
    final Object? raw = payload['entries'];
    if (raw is List) {
      for (final Object? row in raw) {
        if (row is! Map) continue;
        final Map<String, Object?> map = Map<String, Object?>.from(row);
        final List<NoticeClaimant> claimants = <NoticeClaimant>[];
        final Object? claimantsRaw = map['claimants'];
        if (claimantsRaw is List) {
          for (final Object? c in claimantsRaw) {
            if (c is! Map) continue;
            final Map<String, Object?> cm = Map<String, Object?>.from(c);
            final String pubkey = cm['pubkey']?.toString() ?? '';
            if (pubkey.isEmpty) continue;
            claimants.add(
              NoticeClaimant(
                pubkey: pubkey,
                name: cm['name']?.toString() ?? '',
                relayIds: <String>[
                  for (final Object? r
                      in cm['relayIds'] as List<Object?>? ?? const <Object?>[])
                    if (r != null && r.toString().isNotEmpty) r.toString(),
                ],
                presenceAgeSeconds:
                    (cm['presenceAgeSeconds'] as num?)?.toInt() ?? 0,
              ),
            );
          }
        }
        final String subjectId = map['subjectId']?.toString() ?? '';
        if (subjectId.isEmpty) continue;
        entries.add(
          NoticeCoverageEntry(
            subjectType: map['subjectType']?.toString() ?? '',
            subjectId: subjectId,
            subjectName: map['subjectName']?.toString() ?? '',
            claimants: claimants,
          ),
        );
      }
    }
    return NoticeCoverage(entries: entries);
  }
}

/// The forwarding layer's read (network-view ticket 11), polled on the
/// netStateProvider's shape rather than fetched once per visit: the
/// readout carries presence AGES, and an age that stops moving while the
/// reader watches is a display lying by omission — "2m ago" would stay
/// "2m ago" through a twenty-minute stare. The op itself is a cheap
/// in-memory projection, so the cadence costs nothing; invalidating after
/// the answer (not on the timer edge) keeps a slow op from stacking reads.
final noticeCoverageProvider = FutureProvider<NoticeCoverage>((ref) async {
  final timer = Timer(noticeCoverageRefresh, ref.invalidateSelf);
  ref.onDispose(timer.cancel);

  final payload = await EngineHelper.sendQuery(
    engine: ref.watch(engineProvider),
    module: BackendEndpoints.rendezvousModule,
    operation: BackendEndpoints.rendezvousNoticeCoverage,
  );
  return NoticeCoverage.parse(payload);
  // Same reasoning as every other read provider: no silent background
  // retry — the screen's error branch is the honest state, and default
  // riverpod retries just hammer an engine that answered.
}, retry: (_, _) => null);

/// The poll cadence behind [noticeCoverageProvider]. A widget test's fake
/// clock would otherwise leak pending timer past its own teardown.
@visibleForTesting
Duration noticeCoverageRefresh = const Duration(seconds: 30);
