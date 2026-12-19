import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/engine/engine_helper.dart';
import '../feed/tag_people_provider.dart';
import 'circle_models.dart';
import 'circle_service.dart';

/// The read side every circle screen watches. Providers read the
/// engine's state and nothing else: no local persistence, no cache
/// beyond Riverpod's own — a second device of the same social key sees
/// the same groups and circles because the backend's envelopes carry
/// them, not because this process kept a copy.

/// Device-local groups, derived from sync.list's `local-groups`
/// stream. Tombstones are filtered at the model boundary.
final localGroupsProvider = FutureProvider.autoDispose<List<LocalGroup>>(
  (ref) => ref.read(circleServiceProvider).localGroups(),
);

/// Conflicting `local-groups` records the sync plane kept beside the
/// canonical ones. Empty almost always; shown honestly when not.
final localGroupConflictsProvider =
    FutureProvider.autoDispose<List<LocalGroupConflict>>(
      (ref) => ref.read(circleServiceProvider).localGroupConflicts(),
    );

class FeedGroupFilterController extends Notifier<String?> {
  @override
  String? build() => null;

  void select(String? groupId) => state = groupId;
}

/// Selected local group used as an author filter on a tag feed.
final feedGroupFilterProvider =
    NotifierProvider<FeedGroupFilterController, String?>(
      FeedGroupFilterController.new,
    );

/// Explicit members plus active people whose viewer-relative trust in the
/// group's tag meets its threshold. Reads are local; no roster is published.
final effectiveGroupMembersProvider = FutureProvider.autoDispose
    .family<List<String>, String>((ref, groupId) async {
      final groups = await ref.watch(localGroupsProvider.future);
      final group = groups.firstWhere(
        (row) => row.recordId == groupId,
        orElse: () {
          throw StateError('Unknown local group $groupId');
        },
      );
      if (group.trustTag.isEmpty) return group.members;
      final people = await ref.watch(tagPeopleProvider(group.trustTag).future);
      final candidates = people.people.take(50).toList(growable: false);
      final trustRows = await Future.wait(
        candidates.map(
          (person) => ref
              .read(engineProvider)
              .query(
                module: BackendEndpoints.ratingModule,
                operation: BackendEndpoints.ratingTrustForPerson,
                payload: {
                  'person': person.pubkey,
                  'tags': [group.trustTag],
                },
                retries: 2,
              ),
        ),
      );
      final trusted = <String>[];
      for (var i = 0; i < candidates.length; i++) {
        final trust = (trustRows[i]['trust'] as Map?)?.cast<String, Object?>();
        final score = trust?[group.trustTag];
        if (score is num && score.toDouble() >= group.minimumTrust) {
          trusted.add(candidates[i].pubkey);
        }
      }
      return <String>{...group.members, ...trusted}.toList(growable: false);
    });

/// The member's shared circles.
final circlesProvider = FutureProvider.autoDispose<List<CircleInfo>>(
  (ref) => ref.read(circleServiceProvider).list(),
);

/// One shared circle's decrypted feed.
final circleFeedProvider = FutureProvider.autoDispose
    .family<List<CirclePost>, String>((ref, circleId) {
      return ref.read(circleServiceProvider).feed(circleId: circleId);
    });

/// One local group's delivered private posts.
final localFeedProvider = FutureProvider.autoDispose
    .family<List<LocalPost>, String>((ref, groupId) {
      return ref.read(circleServiceProvider).localFeed(groupId: groupId);
    });

/// The public author lens over one local group's member keys: the
/// ordinary `post.feed {authors}` read (the PostSerializer's row
/// shape), limited. The lens stays local — the read carries author
/// keys and a tag filter only, never the group's identity or its
/// roster, so a public tag query learns nothing about membership.
final localGroupAuthorLensProvider = FutureProvider.autoDispose
    .family<List<Post>, LocalGroupLensQuery>((ref, query) async {
      if (query.authors.isEmpty) return const [];
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.postModule,
            operation: BackendEndpoints.postFeedGet,
            payload: <String, Object?>{
              'authors': query.authors,
              if (query.tag != null && query.tag!.isNotEmpty) 'tag': query.tag!,
              'limit': query.limit,
            },
            retries: 2,
          );
      return (payload['posts'] as List? ?? const [])
          .map(
            (raw) =>
                PostSerializer.fromJson((raw as Map).cast<String, Object?>()),
          )
          .toList(growable: false);
    });

/// The lens read's key: the roster snapshot the read is scoped by plus
/// the optional tag slice. Structural equality via the record keeps a
/// rebuild from minting a new provider per build (the multi-tag lesson).
class LocalGroupLensQuery {
  const LocalGroupLensQuery({required this.authors, this.tag, this.limit = 50});

  final List<String> authors;
  final String? tag;
  final int limit;

  @override
  bool operator ==(Object other) =>
      other is LocalGroupLensQuery &&
      other.limit == limit &&
      other.tag == tag &&
      _listEquals(other.authors, authors);

  @override
  int get hashCode => Object.hash(Object.hashAll(authors), tag, limit);
}

bool _listEquals(List<String> a, List<String> b) {
  if (a.length != b.length) return false;
  for (var i = 0; i < a.length; i++) {
    if (a[i] != b[i]) return false;
  }
  return true;
}

/// One private media blob's decoded bytes. The read runs through
/// circle.media for both shapes — shared descriptors and the
/// `local:<groupId>` routing — because the backend decrypts by the
/// circleId's own key path; the widget never decrypts anything.
final circleMediaProvider = FutureProvider.autoDispose
    .family<Uint8ListBytes, ({String circleId, String cid, String sha256})>((
      ref,
      key,
    ) async {
      final payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.circleModule,
            operation: BackendEndpoints.circleMedia,
            payload: <String, Object?>{
              'circleId': key.circleId,
              if (key.cid.isNotEmpty) 'cid': key.cid,
              if (key.cid.isEmpty) 'sha256': key.sha256,
            },
            timeout: const Duration(seconds: 30),
            retries: 2,
          );
      return Uint8ListBytes(circleMediaBytes(payload));
    });

/// The service. Behind a provider so screens and tests resolve the
/// engine at one seam.
final circleServiceProvider = Provider<CircleService>((ref) {
  return CircleService(ref);
});
