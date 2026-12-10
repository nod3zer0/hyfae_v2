import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// One peer observed active in a tag (people-discovery ticket 01).
/// [serves] is the scarcer half of the evidence — the peer answered a
/// tag-shaped want, not just posted into the tag — so the row can name
/// it. The score is the backend's ranked product (decayed activity ×
/// WoT prior); the UI never re-derives it.
class ActivePerson {
  const ActivePerson({
    required this.pubkey,
    this.name,
    this.avatarUrl,
    required this.score,
    required this.serves,
    required this.lastSeen,
  });

  factory ActivePerson.fromJson(Map<String, Object?> json) => ActivePerson(
    pubkey: json['pubkey']?.toString() ?? '',
    name: (json['name']?.toString() ?? '').isEmpty
        ? null
        : json['name']?.toString(),
    avatarUrl: (json['avatarUrl']?.toString() ?? '').isEmpty
        ? null
        : json['avatarUrl']?.toString(),
    score: (json['score'] as num?)?.toDouble() ?? 0,
    serves: json['serves'] == true,
    lastSeen: (json['lastSeen'] as num?)?.toInt() ?? 0,
  );

  final String pubkey;
  final String? name;
  final String? avatarUrl;
  final double score;
  final bool serves;
  final int lastSeen;
}

/// The ranked people list for one tag. An empty [people] is the honest
/// cold-start state — the backend never fabricates candidates from
/// thin evidence, and neither does this provider.
class TagPeople {
  const TagPeople({required this.tag, required this.people});

  final String tag;
  final List<ActivePerson> people;
}

/// People active in [tag] (people-discovery ticket 01): the section
/// atop a tag feed. AutoDispose-family so closing the tag drops the
/// watch and reopening refetches, the tag feed's own provider idiom.
final tagPeopleProvider = FutureProvider.autoDispose.family<TagPeople, String>((
  ref,
  tag,
) async {
  final Map<String, Object?> payload = await ref.watch(engineProvider).query(
    module: BackendEndpoints.rendezvousModule,
    operation: BackendEndpoints.rendezvousPeopleActiveInTag,
    payload: <String, Object?>{'tag': tag},
    // Boot-window congestion: the read re-issues idempotently.
    retries: 2,
  );
  final rows = (payload['people'] as List<Object?>? ?? <Object?>[])
      .whereType<Map<String, Object?>>()
      .map(ActivePerson.fromJson)
      .toList(growable: false);
  return TagPeople(tag: tag, people: rows);
});
