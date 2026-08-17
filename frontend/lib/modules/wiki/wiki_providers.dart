import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/wiki_version.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';

/// Mirrors the backend's NormalizeSlug (pkg/wiki/events.go): lowercase, runs of
/// non-alphanumeric characters (any script) collapsed to a single '-', leading/
/// trailing dashes trimmed. Only used to derive a proposed d-tag before the editor
/// opens — the backend is the source of truth and applies the same normalization
/// again on publish.
String normalizeWikiSlug(String input) {
  final String lowered = input.trim().toLowerCase();
  final String collapsed = lowered.replaceAll(RegExp(r'[^\p{L}\p{N}]+', unicode: true), '-');
  return collapsed.replaceAll(RegExp(r'^-+|-+$'), '');
}

class WikiArticleSummary {
  const WikiArticleSummary({
    required this.id,
    required this.title,
    required this.wotScore,
  });

  final String id;
  final String title;
  final double wotScore;
}

final wikiTrendingProvider =
    NotifierProvider.autoDispose<WikiHomeController, List<WikiArticleSummary>>(
      WikiHomeController.new,
    );

final wikiEditProvider = NotifierProvider.autoDispose<WikiEditController, bool>(
  WikiEditController.new,
);

class WikiHomeController extends Notifier<List<WikiArticleSummary>> {
  StreamSubscription<EngineEvent>? _subscription;
  int _requestId = 0;

  @override
  List<WikiArticleSummary> build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(_requestTrending());
    return const <WikiArticleSummary>[];
  }

  Future<void> search(String query) async {
    await ref
        .read(engineProvider)
        .send(
          EngineRequest(
            requestId: _nextRequestId(),
            module: 'wiki',
            operation: BackendEndpoints.wikiArticlesSearch,
            type: EngineOperationType.query,
            payload: <String, Object?>{'query': query, 'limit': 40},
          ),
        );
  }

  Future<void> _requestTrending() async {
    await ref
        .read(engineProvider)
        .send(
          EngineRequest(
            requestId: _nextRequestId(),
            module: 'wiki',
            operation: BackendEndpoints.wikiArticlesTrending,
            type: EngineOperationType.query,
          ),
        );
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'wiki') {
      return;
    }
    // A new revision from anyone (e.g. a friend on the same relay) can change
    // trending order or introduce a new article — re-fetch rather than waiting for
    // the user to manually pull-to-refresh.
    if (event.operation == 'wiki_article.new') {
      unawaited(_requestTrending());
      return;
    }
    if (event.operation != BackendEndpoints.wikiArticlesTrending &&
        event.operation != BackendEndpoints.wikiArticlesSearch) {
      return;
    }
    final Object? items = event.payload['items'];
    if (items is! List) {
      return;
    }
    state = items
        .whereType<Map>()
        .map((Map item) => item.cast<String, Object?>())
        .map(
          (Map<String, Object?> item) => WikiArticleSummary(
            id: item['id']?.toString() ?? '',
            title: item['title']?.toString() ?? '',
            wotScore: _asDouble(item['wotScore']) ?? 3,
          ),
        )
        .toList(growable: false);
  }

  double? _asDouble(Object? value) {
    if (value is double) {
      return value;
    }
    if (value is int) {
      return value.toDouble();
    }
    if (value is String) {
      return double.tryParse(value);
    }
    return null;
  }

  int _nextRequestId() => ++_requestId;
}

class WikiEditController extends Notifier<bool> {
  @override
  bool build() => false;

  /// Publishes an article.edit or article.fork command and waits for the backend's
  /// actual result/error (via EngineHelper.sendRequest) rather than just confirming
  /// the request was dispatched — a bare engine.send() only resolves once the request
  /// is enqueued, not once it's processed, so it can neither report a backend error
  /// nor confirm the article was actually created. Returns the response payload
  /// ({eventId, dTag}) on success; throws on failure.
  Future<Map<String, Object?>> submitEdit({
    required String articleId,
    required String markdown,
    String? title,
    String? forkOfEventId,
    String? forkOfAuthorPub,
  }) async {
    state = true;
    try {
      final bool isFork = forkOfEventId != null && forkOfAuthorPub != null;
      return await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: 'wiki',
        operation: isFork
            ? BackendEndpoints.wikiArticleFork
            : BackendEndpoints.wikiArticleEdit,
        payload: <String, Object?>{
          if (isFork) 'dTag': articleId else 'articleId': articleId,
          'markdown': markdown,
          if (title != null && title.isNotEmpty) 'title': title,
          if (isFork) 'forkOfEventId': forkOfEventId,
          if (isFork) 'forkOfAuthorPub': forkOfAuthorPub,
        },
      );
    } finally {
      state = false;
    }
  }

  /// Seeds a brand-new article from a post via create_wiki_from_post, then attaches
  /// the resulting article back onto the source post as context — createWikiFromPost
  /// only stores a one-way source_post tag on the article event, it never calls
  /// attachWikiContext itself, so without this the post would show no queryable link
  /// to the article it spawned. Returns {eventId, dTag} from the create step; throws
  /// if either step fails.
  Future<Map<String, Object?>> submitFromPost({
    required String postId,
    required String title,
    required String markdown,
  }) async {
    state = true;
    try {
      final Map<String, Object?> created = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: 'wiki',
        operation: BackendEndpoints.wikiCreateFromPost,
        payload: <String, Object?>{
          'postId': postId,
          'title': title,
          'markdown': markdown,
        },
      );
      final String? dTag = created['dTag']?.toString();
      if (dTag != null && dTag.isNotEmpty) {
        await EngineHelper.sendCommand(
          engine: ref.read(engineProvider),
          module: 'wiki',
          operation: BackendEndpoints.postAttachWikiContext,
          payload: <String, Object?>{'postId': postId, 'articleId': dTag},
        );
      }
      return created;
    } finally {
      state = false;
    }
  }

  /// Proposes a fork the caller already published as an update to the original
  /// author's article (a kind:818 merge request) — the optional "publish back" step
  /// after forking. The fork itself (submitEdit's isFork path) already published
  /// unconditionally under the caller's own pubkey; this just additionally asks
  /// [targetAuthorPub] to review and adopt it.
  Future<Map<String, Object?>> proposeMerge({
    required String targetDTag,
    required String targetAuthorPub,
    required String baseEventId,
    required String proposedEventId,
    String? message,
  }) async {
    state = true;
    try {
      return await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: 'wiki',
        operation: BackendEndpoints.wikiProposeMerge,
        payload: <String, Object?>{
          'targetDTag': targetDTag,
          'targetAuthorPub': targetAuthorPub,
          'baseEventId': baseEventId,
          'proposedEventId': proposedEventId,
          if (message != null && message.isNotEmpty) 'message': message,
        },
      );
    } finally {
      state = false;
    }
  }
}

/// The WoT-synthesized primary revision for one article, as returned by the
/// article.get operation.
class WikiArticlePrimary {
  const WikiArticlePrimary({
    required this.eventId,
    required this.dTag,
    required this.authorPub,
    required this.title,
    required this.content,
    required this.wotScore,
    required this.createdAt,
  });

  final String eventId;
  final String dTag;
  final String authorPub;
  final String title;
  final String content;
  final double wotScore;
  final DateTime createdAt;
}

class WikiArticleState {
  const WikiArticleState({
    this.primary,
    this.revisionCount = 0,
    this.authorCount = 0,
    this.loading = true,
  });

  final WikiArticlePrimary? primary;
  final int revisionCount;
  final int authorCount;
  final bool loading;

  WikiArticleState copyWith({
    WikiArticlePrimary? primary,
    int? revisionCount,
    int? authorCount,
    bool? loading,
  }) {
    return WikiArticleState(
      primary: primary ?? this.primary,
      revisionCount: revisionCount ?? this.revisionCount,
      authorCount: authorCount ?? this.authorCount,
      loading: loading ?? this.loading,
    );
  }
}

final wikiArticleProvider = NotifierProvider.autoDispose
    .family<WikiArticleController, WikiArticleState, String>(
  (String articleId) => WikiArticleController(articleId),
);

class WikiArticleController extends Notifier<WikiArticleState> {
  WikiArticleController(this.articleId);

  final String articleId;
  StreamSubscription<EngineEvent>? _subscription;
  int _requestId = 0;

  @override
  WikiArticleState build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(_requestArticle());
    return const WikiArticleState();
  }

  Future<void> _requestArticle() async {
    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: ++_requestId,
        module: 'wiki',
        operation: BackendEndpoints.wikiArticleGet,
        type: EngineOperationType.query,
        payload: {'dTag': articleId},
      ),
    );
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'wiki') return;

    // A revision for this exact article arrived via relay sync — from ourselves
    // (another device) or anyone else, e.g. a friend on the same relay. Without this,
    // an already-open reader screen would never learn about it: article.get is
    // pull-only, so the screen would keep showing stale content until manually
    // reopened.
    if (event.operation == 'wiki_article.new') {
      if (event.payload['dTag']?.toString() == articleId) {
        unawaited(refresh());
      }
      return;
    }

    if (event.operation != BackendEndpoints.wikiArticleGet || event.type != 'result') {
      return;
    }

    WikiArticlePrimary? primary;
    final Object? rawPrimary = event.payload['primary'];
    if (rawPrimary is Map) {
      final Map<String, Object?> m = rawPrimary.cast<String, Object?>();
      primary = WikiArticlePrimary(
        eventId: m['eventId']?.toString() ?? '',
        dTag: m['dTag']?.toString() ?? articleId,
        authorPub: m['authorPub']?.toString() ?? '',
        title: m['title']?.toString() ?? '',
        content: m['content']?.toString() ?? '',
        wotScore: _asDouble(m['wotScore']) ?? 2.5,
        createdAt: DateTime.tryParse(m['createdAt']?.toString() ?? '') ?? DateTime.now(),
      );
    }

    state = state.copyWith(
      primary: primary,
      revisionCount: (event.payload['revisionCount'] as num?)?.toInt() ?? 0,
      authorCount: (event.payload['authorCount'] as num?)?.toInt() ?? 0,
      loading: false,
    );
  }

  Future<void> refresh() async {
    state = state.copyWith(loading: true);
    await _requestArticle();
  }

  double? _asDouble(Object? value) {
    if (value is double) return value;
    if (value is int) return value.toDouble();
    if (value is String) return double.tryParse(value);
    return null;
  }
}

final wikiVersionsProvider =
    NotifierProvider.autoDispose<WikiVersionController, List<WikiVersion>>(
      WikiVersionController.new,
    );

class WikiVersionController extends Notifier<List<WikiVersion>> {
  StreamSubscription<EngineEvent>? _subscription;
  int _requestId = 0;
  String? _lastDTag;

  @override
  List<WikiVersion> build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    return [];
  }

  Future<void> fetchVersions(String dTag) async {
    _lastDTag = dTag;
    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: ++_requestId,
        module: 'wiki',
        operation: BackendEndpoints.wikiGetVersions,
        type: EngineOperationType.query,
        payload: {'dTag': dTag},
      ),
    );
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'wiki') return;

    // A new revision for the d-tag we're currently showing alternates for — from a
    // friend on the same relay, most notably — should refresh the list rather than
    // leaving an already-open "Alternate versions" sheet stale.
    if (event.operation == 'wiki_article.new') {
      if (_lastDTag != null && event.payload['dTag']?.toString() == _lastDTag) {
        unawaited(fetchVersions(_lastDTag!));
      }
      return;
    }

    if (event.operation != BackendEndpoints.wikiGetVersions || event.type != 'result') {
      return;
    }
    final Object? items = event.payload['items'];
    if (items is! List) return;
    state = items.whereType<Map>().map((Map item) {
      final Map<String, Object?> m = item.cast<String, Object?>();
      return WikiVersion(
        eventId: m['eventId']?.toString() ?? '',
        authorPub: m['authorPub']?.toString() ?? '',
        authorNickname: m['authorNickname']?.toString() ?? 'anon',
        dTag: m['dTag']?.toString() ?? '',
        title: m['title']?.toString() ?? '',
        content: m['content']?.toString() ?? '',
        wotScore: _asDouble(m['wotScore']) ?? 3.0,
        createdAt: DateTime.tryParse(m['createdAt']?.toString() ?? '') ?? DateTime.now(),
        sections: const [],
      );
    }).toList(growable: false);
  }

  /// Records the reader's explicit preference for [authorPub]'s revision as a direct
  /// trust bump (score 1-5) — the backend
  /// then picks the highest-trust revision as primary on the next article.get. Waits
  /// for the actual backend result/error (EngineHelper.sendCommand) rather than a bare
  /// engine.send(), so a failure surfaces instead of silently no-op'ing and callers can
  /// safely re-fetch article.get right after this resolves.
  Future<void> acceptVersion(String authorPub, String dTag, int score) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: 'wiki',
      operation: BackendEndpoints.wikiAcceptVersion,
      payload: {
        'authorPub': authorPub,
        'dTag': dTag,
        'score': score,
      },
    );
  }

  double? _asDouble(Object? value) {
    if (value is double) return value;
    if (value is int) return value.toDouble();
    if (value is String) return double.tryParse(value);
    return null;
  }
}

/// One revision node in the multiverse DAG — every event ever seen for a d-tag, not
/// just each author's current head.
class WikiDagNode {
  const WikiDagNode({
    required this.eventId,
    required this.authorPub,
    required this.authorNickname,
    required this.title,
    required this.content,
    required this.wotScore,
    required this.endorseCount,
    required this.debunkCount,
    required this.createdAt,
  });

  final String eventId;
  final String authorPub;
  final String authorNickname;
  final String title;
  final String content;
  final double wotScore;
  final int endorseCount;
  final int debunkCount;
  final DateTime createdAt;
}

class WikiDagEdge {
  const WikiDagEdge({required this.from, required this.to, required this.kind});

  final String from;
  final String to;
  final String kind; // "fork" | "defer" | "revision"
}

class WikiDagState {
  const WikiDagState({this.nodes = const [], this.edges = const [], this.loading = true});

  final List<WikiDagNode> nodes;
  final List<WikiDagEdge> edges;
  final bool loading;

  /// Edge endpoints (from a fork/defer tag) that reference a revision not present in
  /// [nodes] — we know it exists somewhere but haven't fetched it locally yet.
  Set<String> get ghostEventIds {
    final known = nodes.map((n) => n.eventId).toSet();
    final referenced = <String>{...edges.map((e) => e.from), ...edges.map((e) => e.to)};
    return referenced.difference(known);
  }

  WikiDagState copyWith({List<WikiDagNode>? nodes, List<WikiDagEdge>? edges, bool? loading}) {
    return WikiDagState(
      nodes: nodes ?? this.nodes,
      edges: edges ?? this.edges,
      loading: loading ?? this.loading,
    );
  }
}

final wikiDagProvider = NotifierProvider.autoDispose
    .family<WikiDagController, WikiDagState, String>(
  (String articleId) => WikiDagController(articleId),
);

class WikiDagController extends Notifier<WikiDagState> {
  WikiDagController(this.articleId);

  final String articleId;
  StreamSubscription<EngineEvent>? _subscription;
  int _requestId = 0;

  @override
  WikiDagState build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(refresh());
    return const WikiDagState();
  }

  Future<void> refresh() async {
    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: ++_requestId,
        module: 'wiki',
        operation: BackendEndpoints.wikiGetDag,
        type: EngineOperationType.query,
        payload: {'dTag': articleId},
      ),
    );
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'wiki') return;

    // A new revision for this d-tag, or a new endorsement on one of the revisions
    // already shown in this DAG, changes what should be rendered (a new node, or a
    // node's size via endorseCount/debunkCount) — refresh rather than leaving an
    // already-open inspector stale.
    if (event.operation == 'wiki_article.new') {
      if (event.payload['dTag']?.toString() == articleId) {
        unawaited(refresh());
      }
      return;
    }
    if (event.operation == 'wiki_endorsement.new') {
      final String? targetEventId = event.payload['targetEventId']?.toString();
      if (targetEventId != null && state.nodes.any((n) => n.eventId == targetEventId)) {
        unawaited(refresh());
      }
      return;
    }

    if (event.operation != BackendEndpoints.wikiGetDag || event.type != 'result') {
      return;
    }

    final Object? rawNodes = event.payload['nodes'];
    final Object? rawEdges = event.payload['edges'];
    if (rawNodes is! List || rawEdges is! List) return;

    final nodes = rawNodes.whereType<Map>().map((raw) {
      final m = raw.cast<String, Object?>();
      return WikiDagNode(
        eventId: m['eventId']?.toString() ?? '',
        authorPub: m['authorPub']?.toString() ?? '',
        authorNickname: m['authorNickname']?.toString() ?? 'anon',
        title: m['title']?.toString() ?? '',
        content: m['content']?.toString() ?? '',
        wotScore: _asDouble(m['wotScore']) ?? 2.5,
        endorseCount: (m['endorseCount'] as num?)?.toInt() ?? 0,
        debunkCount: (m['debunkCount'] as num?)?.toInt() ?? 0,
        createdAt: DateTime.tryParse(m['createdAt']?.toString() ?? '') ?? DateTime.now(),
      );
    }).toList(growable: false);

    final edges = rawEdges.whereType<Map>().map((raw) {
      final m = raw.cast<String, Object?>();
      return WikiDagEdge(
        from: m['from']?.toString() ?? '',
        to: m['to']?.toString() ?? '',
        kind: m['kind']?.toString() ?? 'fork',
      );
    }).toList(growable: false);

    state = state.copyWith(nodes: nodes, edges: edges, loading: false);
  }

  double? _asDouble(Object? value) {
    if (value is double) return value;
    if (value is int) return value.toDouble();
    if (value is String) return double.tryParse(value);
    return null;
  }
}

/// A kind:818 merge request proposing [proposedContent] (already published under the
/// proposer's own pubkey) as an update to [targetAuthorPub]'s article, built on top of
/// [baseContent] (the revision the proposer forked from). [verdict] is "pending",
/// "accept" or "reject" — set once the target author responds; accepting never changes
/// this record's content, since NIP-54 doesn't auto-merge (see wiki_merge_requests_screen's
/// "Apply to my article" action for the actual adoption step).
class WikiMergeRequest {
  const WikiMergeRequest({
    required this.eventId,
    required this.targetDTag,
    required this.targetAuthorPub,
    required this.proposerPub,
    required this.message,
    required this.verdict,
    required this.createdAt,
    this.baseTitle,
    this.baseContent,
    this.proposedTitle,
    this.proposedContent,
  });

  final String eventId;
  final String targetDTag;
  final String targetAuthorPub;
  final String proposerPub;
  final String message;
  final String verdict;
  final DateTime createdAt;
  final String? baseTitle;
  final String? baseContent;
  final String? proposedTitle;
  final String? proposedContent;
}

enum WikiMergeDirection { incoming, outgoing }

final wikiMergeRequestsProvider = NotifierProvider.autoDispose
    .family<WikiMergeRequestsController, List<WikiMergeRequest>, WikiMergeDirection>(
  (WikiMergeDirection direction) => WikiMergeRequestsController(direction),
);

class WikiMergeRequestsController extends Notifier<List<WikiMergeRequest>> {
  WikiMergeRequestsController(this.direction);

  final WikiMergeDirection direction;
  StreamSubscription<EngineEvent>? _subscription;
  int _requestId = 0;

  @override
  List<WikiMergeRequest> build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(refresh());
    return const <WikiMergeRequest>[];
  }

  Future<void> refresh() async {
    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: ++_requestId,
        module: 'wiki',
        operation: BackendEndpoints.wikiListMergeRequests,
        type: EngineOperationType.query,
        payload: {
          'direction': direction == WikiMergeDirection.incoming ? 'incoming' : 'outgoing',
        },
      ),
    );
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'wiki') return;

    // A new proposal or a response to one we're tracking - refresh rather than
    // leaving an already-open merge-request list stale.
    if (event.operation == 'wiki_merge_request.new' || event.operation == 'wiki_merge_response.new') {
      unawaited(refresh());
      return;
    }

    if (event.operation != BackendEndpoints.wikiListMergeRequests || event.type != 'result') {
      return;
    }
    final Object? items = event.payload['items'];
    if (items is! List) return;
    state = items.whereType<Map>().map((Map item) {
      final Map<String, Object?> m = item.cast<String, Object?>();
      return WikiMergeRequest(
        eventId: m['eventId']?.toString() ?? '',
        targetDTag: m['targetDTag']?.toString() ?? '',
        targetAuthorPub: m['targetAuthorPub']?.toString() ?? '',
        proposerPub: m['proposerPub']?.toString() ?? '',
        message: m['message']?.toString() ?? '',
        verdict: m['verdict']?.toString() ?? 'pending',
        createdAt: DateTime.tryParse(m['createdAt']?.toString() ?? '') ?? DateTime.now(),
        baseTitle: m['baseTitle']?.toString(),
        baseContent: m['baseContent']?.toString(),
        proposedTitle: m['proposedTitle']?.toString(),
        proposedContent: m['proposedContent']?.toString(),
      );
    }).toList(growable: false);
  }

  /// Publishes a NIP-25 accept/reject reaction on the merge request and refreshes.
  /// Note: accepting doesn't itself change any content — the target author still has to
  /// explicitly apply the proposed content (see wiki_merge_requests_screen.dart).
  Future<void> respond(String mrEventId, {required bool accept}) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: 'wiki',
      operation: BackendEndpoints.wikiRespondMerge,
      payload: {'mrEventId': mrEventId, 'verdict': accept ? 'accept' : 'reject'},
    );
    await refresh();
  }
}

/// One article's authored-or-saved library entry, or one backlink into an article -
/// both shapes are {id/dTag, title, wotScore}, so a single lightweight model covers both.
class WikiLibraryEntry {
  const WikiLibraryEntry({required this.id, required this.title, required this.wotScore});

  final String id;
  final String title;
  final double wotScore;
}

class WikiLibraryState {
  const WikiLibraryState({
    this.authored = const <WikiLibraryEntry>[],
    this.saved = const <WikiLibraryEntry>[],
    this.loading = true,
  });

  final List<WikiLibraryEntry> authored;
  final List<WikiLibraryEntry> saved;
  final bool loading;

  WikiLibraryState copyWith({
    List<WikiLibraryEntry>? authored,
    List<WikiLibraryEntry>? saved,
    bool? loading,
  }) {
    return WikiLibraryState(
      authored: authored ?? this.authored,
      saved: saved ?? this.saved,
      loading: loading ?? this.loading,
    );
  }
}

final wikiLibraryProvider =
    NotifierProvider.autoDispose<WikiLibraryController, WikiLibraryState>(WikiLibraryController.new);

class WikiLibraryController extends Notifier<WikiLibraryState> {
  StreamSubscription<EngineEvent>? _subscription;
  int _requestId = 0;

  @override
  WikiLibraryState build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(refresh());
    return const WikiLibraryState();
  }

  Future<void> refresh() async {
    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: ++_requestId,
        module: 'wiki',
        operation: BackendEndpoints.wikiListLibrary,
        type: EngineOperationType.query,
      ),
    );
  }

  Future<void> save(String dTag) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: 'wiki',
      operation: BackendEndpoints.wikiSaveArticle,
      payload: {'dTag': dTag},
    );
    await refresh();
  }

  Future<void> unsave(String dTag) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: 'wiki',
      operation: BackendEndpoints.wikiUnsaveArticle,
      payload: {'dTag': dTag},
    );
    await refresh();
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'wiki') return;

    if (event.operation == 'wiki_article.new') {
      unawaited(refresh());
      return;
    }
    if (event.operation != BackendEndpoints.wikiListLibrary || event.type != 'result') {
      return;
    }

    List<WikiLibraryEntry> parse(Object? raw) {
      if (raw is! List) return const <WikiLibraryEntry>[];
      return raw.whereType<Map>().map((Map item) {
        final Map<String, Object?> m = item.cast<String, Object?>();
        return WikiLibraryEntry(
          id: m['id']?.toString() ?? '',
          title: m['title']?.toString() ?? '',
          wotScore: _asDouble(m['wotScore']) ?? 3.0,
        );
      }).toList(growable: false);
    }

    state = state.copyWith(
      authored: parse(event.payload['authored']),
      saved: parse(event.payload['saved']),
      loading: false,
    );
  }

  double? _asDouble(Object? value) {
    if (value is double) return value;
    if (value is int) return value.toDouble();
    if (value is String) return double.tryParse(value);
    return null;
  }
}

final wikiBacklinksProvider = NotifierProvider.autoDispose
    .family<WikiBacklinksController, List<WikiLibraryEntry>, String>(
  (String articleId) => WikiBacklinksController(articleId),
);

class WikiBacklinksController extends Notifier<List<WikiLibraryEntry>> {
  WikiBacklinksController(this.articleId);

  final String articleId;
  StreamSubscription<EngineEvent>? _subscription;
  int _requestId = 0;

  @override
  List<WikiLibraryEntry> build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    unawaited(refresh());
    return const <WikiLibraryEntry>[];
  }

  Future<void> refresh() async {
    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: ++_requestId,
        module: 'wiki',
        operation: BackendEndpoints.wikiGetBacklinks,
        type: EngineOperationType.query,
        payload: {'dTag': articleId},
      ),
    );
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'wiki') return;

    if (event.operation == 'wiki_article.new') {
      unawaited(refresh());
      return;
    }
    if (event.operation != BackendEndpoints.wikiGetBacklinks || event.type != 'result') {
      return;
    }
    final Object? items = event.payload['items'];
    if (items is! List) return;
    state = items.whereType<Map>().map((Map item) {
      final Map<String, Object?> m = item.cast<String, Object?>();
      return WikiLibraryEntry(
        id: m['dTag']?.toString() ?? '',
        title: m['title']?.toString() ?? '',
        wotScore: 3.0,
      );
    }).toList(growable: false);
  }
}
