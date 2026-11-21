import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/ffi/hyfae_engine.dart';
import '../engine/engine_helper.dart';
import '../engine_provider.dart';

/// Shared tabs and trust rows never elect a lexical winner. An explicit local
/// [displayTag] is the only single-member label; larger groups compact to +N
/// while their expandable detail retains every member.
String compactAliasLabel(List<String> members, {String? displayTag}) {
  if (displayTag != null && displayTag.isNotEmpty) return '#$displayTag';
  if (members.isEmpty) return '';
  final int visibleCount = members.length > 2 ? 2 : members.length;
  final String visible = members
      .take(visibleCount)
      .map((String tag) => '#$tag')
      .join(' + ');
  final int remaining = members.length - visibleCount;
  return remaining > 0 ? '$visible +$remaining' : visible;
}

/// One signed kind-8804 declaration, retained after dismissal, local removal,
/// or withdrawal. The signed spellings are never replaced by display labels.
class AliasDeclaration {
  const AliasDeclaration({
    required this.eventId,
    required this.tagA,
    required this.tagB,
    required this.declarerPubkey,
    required this.createdAt,
    required this.withdrawnBy,
    required this.withdrawnAt,
    required this.localState,
    required this.previousState,
    required this.publicationStatus,
    required this.aliasingScore,
    required this.endpointScores,
  });

  factory AliasDeclaration.fromJson(Map<String, Object?> json) {
    return AliasDeclaration(
      eventId: _string(json, 'eventId'),
      tagA: _string(json, 'tagA'),
      tagB: _string(json, 'tagB'),
      declarerPubkey: _string(json, 'declarerPubkey'),
      createdAt: _seconds(json['createdAt']),
      withdrawnBy: json['withdrawnBy'] as String?,
      withdrawnAt: json['withdrawnAt'] == null
          ? null
          : _seconds(json['withdrawnAt']),
      localState: _string(json, 'localState'),
      previousState: json['previousState'] as String?,
      publicationStatus: _string(json, 'publicationStatus'),
      aliasingScore: _double(json['aliasingScore']),
      endpointScores: _map(
        json['endpointScores'],
      ).map((String tag, Object? score) => MapEntry(tag, _double(score))),
    );
  }

  final String eventId;
  final String tagA;
  final String tagB;
  final String declarerPubkey;
  final DateTime createdAt;
  final String? withdrawnBy;
  final DateTime? withdrawnAt;
  final String localState;
  final String? previousState;
  final String publicationStatus;
  final double aliasingScore;
  final Map<String, double> endpointScores;

  bool get own =>
      publicationStatus == 'published' || publicationStatus == 'unpublished';
  bool get accepted => localState == 'accepted';
  bool get removed => localState == 'removed';
  bool get dismissed => localState == 'dismissed';
  bool get withdrawn => withdrawnBy?.isNotEmpty == true || withdrawnAt != null;
  bool get published => publicationStatus == 'published';
  bool get unpublished => publicationStatus == 'unpublished';
  bool get received => publicationStatus == 'received';
}

class AliasConflict {
  const AliasConflict({required this.kind, required this.tag});

  factory AliasConflict.fromJson(Map<String, Object?> json) =>
      AliasConflict(kind: _string(json, 'kind'), tag: _string(json, 'tag'));

  final String kind;
  final String tag;
}

class AliasGroup {
  const AliasGroup({
    required this.members,
    required this.displayTag,
    required this.declarationIds,
    required this.blockedTags,
    required this.key,
  });

  factory AliasGroup.fromJson(Map<String, Object?> json) => AliasGroup(
    members: _strings(json['members']),
    displayTag: json['displayTag'] as String?,
    declarationIds: _strings(json['declarationIds']),
    blockedTags: _strings(json['blockedTags']),
    key: _string(json, 'key'),
  );

  final List<String> members;
  final String? displayTag;
  final List<String> declarationIds;
  final List<String> blockedTags;

  /// Exact-membership identity. A display choice never changes this key.
  final String key;

  bool contains(String tag) => members.contains(tag);
}

/// Aggregate suggestion for an unordered pair. [declarations] and
/// [declarationIds] freeze the set that a single acceptance can cover.
class AliasSuggestion {
  const AliasSuggestion({
    required this.tagA,
    required this.tagB,
    required this.declarationIds,
    required this.strongestScore,
    required this.declarerCount,
    required this.latestAt,
    required this.declarations,
    required this.conflicts,
    required this.resultingGroups,
    required this.wantTags,
  });

  factory AliasSuggestion.fromJson(Map<String, Object?> json) =>
      AliasSuggestion(
        tagA: _string(json, 'tagA'),
        tagB: _string(json, 'tagB'),
        declarationIds: _strings(json['declarationIds']),
        strongestScore: _double(json['strongestScore']),
        declarerCount: _int(json['declarerCount']),
        latestAt: _seconds(json['latestAt']),
        declarations: _objects(
          json['declarations'],
        ).map(AliasDeclaration.fromJson).toList(growable: false),
        conflicts: _objects(
          json['conflicts'],
        ).map(AliasConflict.fromJson).toList(growable: false),
        resultingGroups: _objects(
          json['resultingGroups'],
        ).map(AliasGroup.fromJson).toList(growable: false),
        wantTags: _strings(json['wantTags']),
      );

  final String tagA;
  final String tagB;
  final List<String> declarationIds;
  final double strongestScore;
  final int declarerCount;
  final DateTime latestAt;
  final List<AliasDeclaration> declarations;
  final List<AliasConflict> conflicts;
  final List<AliasGroup> resultingGroups;
  final List<String> wantTags;

  List<String> get resultingTags => resultingGroups
      .expand((AliasGroup group) => group.members)
      .toSet()
      .toList(growable: false);
}

class AliasWithdrawal {
  const AliasWithdrawal({
    required this.eventId,
    required this.originalEventId,
    required this.tagA,
    required this.tagB,
    required this.withdrawerPubkey,
    required this.createdAt,
    required this.publicationStatus,
  });

  factory AliasWithdrawal.fromJson(Map<String, Object?> json) =>
      AliasWithdrawal(
        eventId: _string(json, 'eventId'),
        originalEventId: _string(json, 'originalEventId'),
        tagA: _string(json, 'tagA'),
        tagB: _string(json, 'tagB'),
        withdrawerPubkey: _string(json, 'withdrawerPubkey'),
        createdAt: _seconds(json['createdAt']),
        publicationStatus: _string(json, 'publicationStatus'),
      );

  final String eventId;
  final String originalEventId;
  final String tagA;
  final String tagB;
  final String withdrawerPubkey;
  final DateTime createdAt;
  final String publicationStatus;
}

class AliasOverview {
  const AliasOverview({
    required this.pending,
    required this.dismissed,
    required this.groups,
    required this.declarations,
    required this.withdrawals,
  });

  factory AliasOverview.fromJson(Map<String, Object?> json) => AliasOverview(
    pending: _objects(
      json['suggestions'],
    ).map(AliasSuggestion.fromJson).toList(growable: false),
    dismissed: _objects(
      json['dismissed'],
    ).map(AliasSuggestion.fromJson).toList(growable: false),
    groups: _objects(
      json['groups'],
    ).map(AliasGroup.fromJson).toList(growable: false),
    declarations: _objects(
      json['declarations'],
    ).map(AliasDeclaration.fromJson).toList(growable: false),
    withdrawals: _objects(
      json['withdrawals'],
    ).map(AliasWithdrawal.fromJson).toList(growable: false),
  );

  final List<AliasSuggestion> pending;
  final List<AliasSuggestion> dismissed;
  final List<AliasGroup> groups;
  final List<AliasDeclaration> declarations;
  final List<AliasWithdrawal> withdrawals;

  bool get isEmpty =>
      pending.isEmpty &&
      dismissed.isEmpty &&
      groups.isEmpty &&
      declarations.isEmpty;

  AliasGroup? groupFor(String tag) {
    for (final AliasGroup group in groups) {
      if (group.contains(tag)) return group;
    }
    return null;
  }
}

class AliasPreview {
  const AliasPreview({
    required this.groups,
    required this.conflicts,
    required this.wantTags,
    required this.key,
  });

  factory AliasPreview.fromJson(Map<String, Object?> json) => AliasPreview(
    groups: _objects(
      json['groups'],
    ).map(AliasGroup.fromJson).toList(growable: false),
    conflicts: _objects(
      json['conflicts'],
    ).map(AliasConflict.fromJson).toList(growable: false),
    wantTags: _strings(json['wantTags']),
    key: _string(json, 'key'),
  );

  final List<AliasGroup> groups;
  final List<AliasConflict> conflicts;
  final List<String> wantTags;

  /// Proof that acceptance is approving the exact displayed transitive group.
  final String key;

  List<String> get members => groups
      .expand((AliasGroup group) => group.members)
      .toSet()
      .toList(growable: false);
}

class AliasPreviewQuery {
  const AliasPreviewQuery({
    required this.declarationIds,
    required this.pinnedTags,
  });

  final List<String> declarationIds;
  final List<String> pinnedTags;

  @override
  bool operator ==(Object other) =>
      other is AliasPreviewQuery &&
      _listEquals(declarationIds, other.declarationIds) &&
      _listEquals(pinnedTags, other.pinnedTags);

  @override
  int get hashCode =>
      Object.hash(Object.hashAll(declarationIds), Object.hashAll(pinnedTags));
}

class AliasAcceptanceResult {
  const AliasAcceptanceResult({
    required this.accepted,
    required this.conflicts,
  });

  final bool accepted;
  final List<AliasConflict> conflicts;
}

/// All state relevant to [tag]. An empty tag returns the complete catalogue
/// for tag-browser management and accepted-group tab labels.
final aliasOverviewProvider = FutureProvider.autoDispose
    .family<AliasOverview, String>((ref, tag) async {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.watch(engineProvider),
        module: BackendEndpoints.ratingModule,
        operation: BackendEndpoints.ratingAliasOverview,
        payload: <String, Object?>{'tag': tag},
      );
      return AliasOverview.fromJson(payload);
    });

/// The feed's alias prompt source (the engagement ask): every pending
/// alias suggestion across all tags, the overview's tag filter empty.
/// First pending wins the card; the agree/disagree pair rides the same
/// accept/dismiss ops the alias sheet casts.
final aliasPromptProvider =
    FutureProvider.autoDispose<AliasSuggestion?>((ref) async {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.watch(engineProvider),
        module: BackendEndpoints.ratingModule,
        operation: BackendEndpoints.ratingAliasOverview,
        payload: <String, Object?>{'tag': ''},
      );
      final AliasOverview overview = AliasOverview.fromJson(payload);
      return overview.pending.isEmpty ? null : overview.pending.first;
    });

/// Local pin values are deliberately supplied by Flutter: pin state lives in
/// SharedPreferences, not the backend's accepted-alias store.
final aliasPreviewProvider = FutureProvider.autoDispose
    .family<AliasPreview, AliasPreviewQuery>((ref, query) async {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.watch(engineProvider),
        module: BackendEndpoints.ratingModule,
        operation: BackendEndpoints.ratingAliasPreview,
        payload: <String, Object?>{
          'eventIds': query.declarationIds,
          'pinnedTags': query.pinnedTags,
        },
      );
      return AliasPreview.fromJson(payload);
    });

class AliasLiteralTrust {
  const AliasLiteralTrust({required this.tag, required this.score});

  final String tag;

  /// Null means the backend has no literal evidence for this member. It is
  /// not rendered as a fabricated zero.
  final double? score;
}

class AliasGroupTrust {
  const AliasGroupTrust({
    required this.aggregateScore,
    required this.aggregateFound,
    required this.members,
  });

  final double aggregateScore;
  final bool aggregateFound;
  final List<AliasLiteralTrust> members;
}

class AliasGroupTrustQuery {
  const AliasGroupTrustQuery({required this.person, required this.members});

  final String person;
  final List<String> members;

  @override
  bool operator ==(Object other) =>
      other is AliasGroupTrustQuery &&
      person == other.person &&
      _listEquals(members, other.members);

  @override
  int get hashCode => Object.hash(person, Object.hashAll(members));
}

/// One backend-grouped read plus literal reads for every member. The aggregate
/// is display-only; only [setLiteralAliasTrust] writes, to one exact member.
final aliasGroupTrustProvider = FutureProvider.autoDispose
    .family<AliasGroupTrust, AliasGroupTrustQuery>((ref, query) async {
      final HyfaeEngine engine = ref.watch(engineProvider);
      final List<Map<String, Object?>> responses = await Future.wait(
        <Future<Map<String, Object?>>>[
          EngineHelper.sendQuery(
            engine: engine,
            module: BackendEndpoints.ratingModule,
            operation: BackendEndpoints.ratingTrust,
            payload: <String, Object?>{
              'person': query.person,
              'tag': query.members.first,
            },
          ),
          EngineHelper.sendQuery(
            engine: engine,
            module: BackendEndpoints.ratingModule,
            operation: BackendEndpoints.ratingTrustForPerson,
            payload: <String, Object?>{
              'person': query.person,
              'tags': query.members,
              'literal': true,
            },
          ),
        ],
      );
      final Map<String, Object?> literal = _map(responses[1]['trust']);
      return AliasGroupTrust(
        aggregateScore: _double(responses[0]['score']),
        aggregateFound: responses[0]['found'] == true,
        members: query.members
            .map(
              (String tag) => AliasLiteralTrust(
                tag: tag,
                score: literal.containsKey(tag) ? _double(literal[tag]) : null,
              ),
            )
            .toList(growable: false),
      );
    });

Future<void> setLiteralAliasTrust(
  HyfaeEngine engine, {
  required String person,
  required String tag,
  required double score,
}) async {
  await _aliasCommand(
    engine,
    BackendEndpoints.ratingSetTrust,
    <String, Object?>{'person': person, 'tag': tag, 'score': score},
  );
}

/// Legacy raw declaration read retained for existing consumers.
class AliasEntry {
  const AliasEntry({
    required this.otherTag,
    required this.declarerPubkey,
    required this.createdAt,
  });

  final String otherTag;
  final String declarerPubkey;
  final DateTime createdAt;

  static AliasEntry fromJson(Map<String, Object?> json) => AliasEntry(
    otherTag: _string(json, 'otherTag'),
    declarerPubkey: _string(json, 'declarerPubkey'),
    createdAt: _seconds(json['createdAt']),
  );
}

final aliasesForProvider = FutureProvider.autoDispose
    .family<List<AliasEntry>, String>((ref, tag) async {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.watch(engineProvider),
        module: BackendEndpoints.ratingModule,
        operation: BackendEndpoints.ratingAliasesFor,
        payload: <String, Object?>{'tag': tag},
      );
      final Object? rows = payload['aliases'];
      if (rows is! List) return const <AliasEntry>[];
      return rows
          .whereType<Map>()
          .map((Map row) => AliasEntry.fromJson(row.cast<String, Object?>()))
          .toList(growable: false);
    });

class AliasMutationReceipt {
  const AliasMutationReceipt({required this.published});

  /// Null is reserved for local-only operations, which publish nothing.
  final bool? published;
}

Future<AliasMutationReceipt> declareAlias(
  HyfaeEngine engine,
  String tagA,
  String tagB,
) => _aliasMutation(
  engine,
  BackendEndpoints.ratingDeclareAlias,
  <String, Object?>{'tagA': tagA, 'tagB': tagB},
);

Future<AliasAcceptanceResult> acceptAliasDeclarations(
  HyfaeEngine engine, {
  required List<String> eventIds,
  required List<String> pinnedTags,
  required String confirmGroupKey,
}) async {
  final Map<String, Object?> payload = await _aliasCommand(
    engine,
    BackendEndpoints.ratingAcceptAliases,
    <String, Object?>{
      'eventIds': eventIds,
      'pinnedTags': pinnedTags,
      'confirmGroupKey': confirmGroupKey,
    },
  );
  return AliasAcceptanceResult(
    accepted: payload['accepted'] == true,
    conflicts: _objects(
      payload['conflicts'],
    ).map(AliasConflict.fromJson).toList(growable: false),
  );
}

Future<void> dismissAliasDeclarations(
  HyfaeEngine engine,
  List<String> eventIds,
) => _localAliasMutation(
  engine,
  BackendEndpoints.ratingDismissAliases,
  <String, Object?>{'eventIds': eventIds},
);

Future<void> undismissAliasPair(HyfaeEngine engine, String tagA, String tagB) =>
    _localAliasMutation(
      engine,
      BackendEndpoints.ratingUndoDismissAlias,
      <String, Object?>{'tagA': tagA, 'tagB': tagB},
    );

Future<void> removeAliasDeclarations(
  HyfaeEngine engine,
  List<String> eventIds,
) => _localAliasMutation(
  engine,
  BackendEndpoints.ratingRemoveAliases,
  <String, Object?>{'eventIds': eventIds},
);

Future<void> restoreAliasDeclarations(
  HyfaeEngine engine,
  List<String> eventIds,
) => _localAliasMutation(
  engine,
  BackendEndpoints.ratingUndoRemoveAliases,
  <String, Object?>{'eventIds': eventIds},
);

Future<AliasMutationReceipt> withdrawAliasDeclaration(
  HyfaeEngine engine,
  String eventId,
) => _aliasMutation(
  engine,
  BackendEndpoints.ratingWithdrawAlias,
  <String, Object?>{'eventId': eventId},
);

Future<void> setAliasDisplay(
  HyfaeEngine engine,
  List<String> members,
  String displayTag,
) => _localAliasMutation(
  engine,
  BackendEndpoints.ratingSetAliasDisplay,
  <String, Object?>{'members': members, 'displayTag': displayTag},
);

Future<Map<String, Object?>> _aliasCommand(
  HyfaeEngine engine,
  String operation,
  Map<String, Object?> payload,
) async {
  final EngineEvent event = await EngineHelper.sendRequest(
    engine: engine,
    module: BackendEndpoints.ratingModule,
    operation: operation,
    type: EngineOperationType.command,
    payload: payload,
  );
  if (event.type == 'error') {
    throw Exception(event.payload['message'] ?? '$operation failed');
  }
  return event.payload;
}

Future<void> _localAliasMutation(
  HyfaeEngine engine,
  String operation,
  Map<String, Object?> payload,
) async {
  await _aliasCommand(engine, operation, payload);
}

Future<AliasMutationReceipt> _aliasMutation(
  HyfaeEngine engine,
  String operation,
  Map<String, Object?> payload,
) async {
  final Map<String, Object?> result = await _aliasCommand(
    engine,
    operation,
    payload,
  );
  return AliasMutationReceipt(published: result['published'] as bool?);
}

Map<String, Object?> _map(Object? value) =>
    value is Map ? value.cast<String, Object?>() : const <String, Object?>{};

List<Map<String, Object?>> _objects(Object? value) => value is List
    ? value
          .whereType<Map>()
          .map((Map row) => row.cast<String, Object?>())
          .toList(growable: false)
    : const <Map<String, Object?>>[];

List<String> _strings(Object? value) => value is List
    ? value.whereType<String>().toList(growable: false)
    : const <String>[];

String _string(Map<String, Object?> json, String key) =>
    json[key]?.toString() ?? '';

int _int(Object? value) => value is num ? value.toInt() : 0;

double _double(Object? value) => value is num ? value.toDouble() : 0;

DateTime _seconds(Object? value) =>
    DateTime.fromMillisecondsSinceEpoch(_int(value) * 1000, isUtc: true);

bool _listEquals(List<String> a, List<String> b) {
  if (identical(a, b)) return true;
  if (a.length != b.length) return false;
  for (int index = 0; index < a.length; index++) {
    if (a[index] != b[index]) return false;
  }
  return true;
}
