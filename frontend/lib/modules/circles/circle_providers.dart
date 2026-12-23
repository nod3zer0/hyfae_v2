import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/post.dart';
import '../../shared/models/serializers/post_serializer.dart';
import '../../shared/providers/session_data_cache.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../shared/engine/engine_helper.dart';
import '../feed/tag_people_provider.dart';
import 'circle_models.dart';
import 'circle_service.dart';

/// The read side every circle screen watches. Engine reads remain
/// authoritative; parsed snapshots live only in this engine session so
/// navigation can render immediately while the next read revalidates.

/// Device-local groups, derived from sync.list's `local-groups`
/// stream. Tombstones are filtered at the model boundary.
final localGroupsProvider =
    NotifierProvider.autoDispose<
      LocalGroupsController,
      AsyncValue<List<LocalGroup>>
    >(LocalGroupsController.new);

class LocalGroupsController extends SessionQueryController<List<LocalGroup>> {
  @override
  Object get cacheKey => 'local-groups';

  @override
  Future<List<LocalGroup>> fetch() =>
      ref.read(circleServiceProvider).localGroups();
}

/// Conflicting `local-groups` records the sync plane kept beside the
/// canonical ones. Empty almost always; shown honestly when not.
final localGroupConflictsProvider =
    NotifierProvider.autoDispose<
      LocalGroupConflictsController,
      AsyncValue<List<LocalGroupConflict>>
    >(LocalGroupConflictsController.new);

class LocalGroupConflictsController
    extends SessionQueryController<List<LocalGroupConflict>> {
  @override
  Object get cacheKey => 'local-group-conflicts';

  @override
  Future<List<LocalGroupConflict>> fetch() =>
      ref.read(circleServiceProvider).localGroupConflicts();
}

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

class TrustedCandidate {
  const TrustedCandidate({required this.person, required this.trust});

  final ActivePerson person;
  final double trust;
}

class TrustedPeopleQuery {
  TrustedPeopleQuery({required List<String> tags, required this.minimumTrust})
    : tags = List<String>.unmodifiable(tags);

  final List<String> tags;
  final double minimumTrust;

  @override
  bool operator ==(Object other) =>
      other is TrustedPeopleQuery &&
      other.minimumTrust == minimumTrust &&
      _listEquals(other.tags, tags);

  @override
  int get hashCode => Object.hash(Object.hashAll(tags), minimumTrust);
}

Future<List<TrustedCandidate>> _loadTrustedCandidates(
  Ref ref,
  List<String> tags,
  double minimumTrust,
) async {
  if (tags.isEmpty) return const [];
  final rows = await Future.wait(
    tags.map(
      (tag) => ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.rendezvousModule,
            operation: BackendEndpoints.rendezvousPeopleActiveInTag,
            payload: {'tag': tag},
            retries: 2,
          ),
    ),
  );
  final people = <String, ActivePerson>{};
  for (final result in rows) {
    final candidates = (result['people'] as List<Object?>? ?? const [])
        .whereType<Map<String, Object?>>()
        .map(ActivePerson.fromJson)
        .take(50);
    for (final person in candidates) {
      people[person.pubkey] = person;
    }
  }
  final keys = people.keys.toList(growable: false);
  final trustRows = await Future.wait(
    keys.map(
      (person) => ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.ratingModule,
            operation: BackendEndpoints.ratingTrustForPerson,
            payload: {'person': person, 'tags': tags},
            retries: 2,
          ),
    ),
  );
  final trusted = <TrustedCandidate>[];
  for (var i = 0; i < keys.length; i++) {
    final scores = (trustRows[i]['trust'] as Map?)?.cast<String, Object?>();
    var best = 0.0;
    for (final tag in tags) {
      final score = scores?[tag];
      if (score is num && score.toDouble() > best) best = score.toDouble();
    }
    if (best >= minimumTrust) {
      trusted.add(TrustedCandidate(person: people[keys[i]]!, trust: best));
    }
  }
  trusted.sort((a, b) => b.trust.compareTo(a.trust));
  return trusted;
}

final trustedCandidatesProvider =
    FutureProvider.family<List<TrustedCandidate>, TrustedPeopleQuery>((
      ref,
      query,
    ) {
      return _loadTrustedCandidates(ref, query.tags, query.minimumTrust);
    });

/// Explicit members plus active people whose viewer-relative trust in
/// ANY of the group's selected tags meets its threshold — tags union,
/// never averaging. Reads are local; no roster is published.
final effectiveGroupMembersProvider =
    FutureProvider.family<List<String>, String>((ref, groupId) async {
      final AsyncValue<List<LocalGroup>> heldGroups = ref.watch(
        localGroupsProvider,
      );
      final groups = heldGroups.hasValue
          ? heldGroups.requireValue
          : await ref.read(localGroupsProvider.notifier).load();
      final group = groups.firstWhere(
        (row) => row.recordId == groupId,
        orElse: () {
          throw StateError('Unknown local group $groupId');
        },
      );
      if (group.trustTags.isEmpty) return group.members;
      final trusted = await _loadTrustedCandidates(
        ref,
        group.trustTags,
        group.minimumTrust,
      );
      return <String>{
        ...group.members,
        for (final candidate in trusted) candidate.person.pubkey,
      }.toList(growable: false);
    });

/// The member's shared circles.
final circlesProvider =
    NotifierProvider.autoDispose<
      CirclesController,
      AsyncValue<List<CircleInfo>>
    >(CirclesController.new);

class CirclesController extends SessionQueryController<List<CircleInfo>> {
  @override
  Object get cacheKey => 'circles';

  @override
  Future<List<CircleInfo>> fetch() => ref.read(circleServiceProvider).list();
}

/// One shared circle's decrypted feed.
final circleFeedProvider = NotifierProvider.autoDispose
    .family<CircleFeedController, AsyncValue<List<CirclePost>>, String>(
      CircleFeedController.new,
    );

class CircleFeedController extends SessionQueryController<List<CirclePost>> {
  CircleFeedController(this.circleId);

  final String circleId;

  @override
  Object get cacheKey => ('circle-feed', circleId);

  @override
  Future<List<CirclePost>> fetch() =>
      ref.read(circleServiceProvider).feed(circleId: circleId);
}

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

/// Invitations and membership requests involving the current identity.
final membershipStateProvider =
    NotifierProvider.autoDispose<
      MembershipStateController,
      AsyncValue<MembershipState>
    >(MembershipStateController.new);

class MembershipStateController
    extends SessionQueryController<MembershipState> {
  @override
  Object get cacheKey => 'circle-membership';

  @override
  Future<MembershipState> fetch() =>
      ref.read(circleServiceProvider).membershipState();
}

/// The service. Behind a provider so screens and tests resolve the
/// engine at one seam.
final circleServiceProvider = Provider<CircleService>((ref) {
  return CircleService(ref);
});
