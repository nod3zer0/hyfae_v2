import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/models/wiki_version.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import 'models/wiki_block.dart' show wotScoreFromWire;
import 'wiki_my_version_provider.dart';

/// One immutable wiki revision as it travels the wire (repository.WikiRevision
/// in API.md): an article's identity is (authorPubkey, dTag) and this revision
/// is one immutable kind:8818 event under it — there is no server-synthesized
/// "primary" anymore (ADR 0016: the current revision is whatever the reader
/// decides from the list, latest by default).
class WikiRevision {
  const WikiRevision({
    required this.id,
    required this.dTag,
    required this.title,
    required this.content,
    required this.authorPubkey,
    required this.createdAt,
    this.tags = const <String>[],
    this.forkOf = '',
  });

  factory WikiRevision.fromWire(Map<String, Object?> m) => WikiRevision(
    id: m['id']?.toString() ?? '',
    dTag: m['dTag']?.toString() ?? '',
    title: m['title']?.toString() ?? '',
    content: m['content']?.toString() ?? '',
    authorPubkey: m['authorPubkey']?.toString() ?? '',
    tags:
        (m['tags'] as List?)?.map((t) => t.toString()).toList() ??
        const <String>[],
    createdAt: DateTime.fromMillisecondsSinceEpoch(
      ((m['createdAt'] as num?)?.toInt() ?? 0) * 1000,
    ),
    forkOf: m['forkOf']?.toString() ?? '',
  );

  final String id;
  final String dTag;
  final String title;
  final String content;
  final String authorPubkey;
  final List<String> tags;
  final DateTime createdAt;
  final String forkOf;

  /// The display handle: v3 carries no author nickname, only the pubkey.
  String get authorNickname => _shortPub(authorPubkey);
}

/// Mirrors the backend's normalizeSlug (wiki.go): lowercase, runs of
/// non-alphanumeric characters (any script) collapsed to a single '-', leading/
/// trailing dashes trimmed. Only used to derive a proposed d-tag before the
/// editor opens — the backend is the source of truth and applies the same
/// normalization again on publish.
String normalizeWikiSlug(String input) {
  final String lowered = input.trim().toLowerCase();
  final String collapsed = lowered.replaceAll(
    RegExp(r'[^\p{L}\p{N}]+', unicode: true),
    '-',
  );
  return collapsed.replaceAll(RegExp(r'^-+|-+$'), '');
}

String _shortPub(String pub) =>
    pub.length > 8 ? pub.substring(0, 8) : (pub.isEmpty ? 'anon' : pub);

/// One article in a trending list (repository.WikiArticleSummary): the
/// article's identity pair plus its latest revision, and the WoT-aware
/// activity score it trended with. Null when the source carries no score
/// (wiki.search) — never a fabricated 0, which would read as distrust.
class WikiArticleSummary {
  const WikiArticleSummary({
    required this.authorPubkey,
    required this.dTag,
    required this.revision,
    this.wotScore,
  });

  factory WikiArticleSummary.fromWire(Map<String, Object?> m) =>
      WikiArticleSummary(
        authorPubkey: m['authorPubkey']?.toString() ?? '',
        dTag: m['dTag']?.toString() ?? '',
        revision: WikiRevision.fromWire(
          (m['revision'] as Map?)?.cast<String, Object?>() ?? const {},
        ),
        // Trending's wotScore is SUM(quality) — unbounded, not the 0-5
        // the card renders — normalized (and clamped) by wotScoreFromWire.
        wotScore: wotScoreFromWire(m['wotScore']),
      );

  final String authorPubkey;
  final String dTag;
  final WikiRevision revision;
  final double? wotScore;
}

/// The article identity a reader screen is opened with: (authorPubkey, dTag)
/// is the article; which revision to show is the reader's choice, not part of
/// the identity.
class WikiArticleRef {
  const WikiArticleRef({required this.authorPubkey, required this.dTag});

  final String authorPubkey;
  final String dTag;

  factory WikiArticleRef.fromSummary(WikiArticleSummary s) =>
      WikiArticleRef(authorPubkey: s.authorPubkey, dTag: s.dTag);

  factory WikiArticleRef.fromRevision(WikiRevision r) =>
      WikiArticleRef(authorPubkey: r.authorPubkey, dTag: r.dTag);

  @override
  bool operator ==(Object other) =>
      other is WikiArticleRef &&
      other.authorPubkey == authorPubkey &&
      other.dTag == dTag;

  @override
  int get hashCode => Object.hash(authorPubkey, dTag);

  @override
  String toString() => '($authorPubkey, $dTag)';
}

/// Discover-tab state: trending lists whole articles; search returns whole
/// revisions (possibly several of the same article), deduped here to the
/// newest revision per article so the list stays one-row-per-article.
class WikiDiscoverState {
  const WikiDiscoverState({
    this.articles = const <WikiArticleSummary>[],
    this.query = '',
    this.loading = true,
    this.error,
  });

  final List<WikiArticleSummary> articles;
  final String query;
  final bool loading;
  final String? error;

  WikiDiscoverState copyWith({
    List<WikiArticleSummary>? articles,
    String? query,
    bool? loading,
    String? error,
  }) {
    return WikiDiscoverState(
      articles: articles ?? this.articles,
      query: query ?? this.query,
      loading: loading ?? this.loading,
      error: error,
    );
  }
}

final wikiTrendingProvider =
    NotifierProvider.autoDispose<WikiHomeController, WikiDiscoverState>(
      WikiHomeController.new,
    );

class WikiHomeController extends Notifier<WikiDiscoverState> {
  @override
  WikiDiscoverState build() {
    unawaited(refresh());
    return const WikiDiscoverState();
  }

  /// Trending: whole articles with their latest revision.
  Future<void> refresh() async {
    final Future<Map<String, Object?>> pending = EngineHelper.sendQuery(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.wikiModule,
      operation: BackendEndpoints.wikiTrending,
      payload: const <String, Object?>{'limit': 40},
    );
    // state is only written after the await: build() calls this, and a
    // synchronous state write there (before the initial value is assigned)
    // throws. The initial state is already loading: true, so nothing is
    // lost by deferring.
    try {
      final Map<String, Object?> payload = await pending;
      final Object? items = payload['articles'];
      if (!ref.mounted) return;
      state = state.copyWith(
        articles: _parseSummaries(items),
        loading: false,
        query: '',
      );
    } on Exception catch (e) {
      if (ref.mounted) {
        state = state.copyWith(loading: false, error: e.toString());
      }
    }
  }

  /// Search: wiki.search returns whole revisions, newest first — more than
  /// one revision of the same article can match, so keep only each article's
  /// newest (the response is already ordered, so first-seen wins per article).
  Future<void> search(String query) async {
    final String trimmed = query.trim();
    if (trimmed.isEmpty) {
      await refresh();
      return;
    }
    final Future<Map<String, Object?>> pending = EngineHelper.sendQuery(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.wikiModule,
      operation: BackendEndpoints.wikiSearch,
      payload: <String, Object?>{'query': trimmed, 'limit': 40},
    );
    // See refresh(): state is only written after the await (search is never
    // called from build, but the same synchronous-write hazard applies if it
    // ever is).
    try {
      final Map<String, Object?> payload = await pending;
      final Object? raw = payload['revisions'];
      final Map<String, WikiArticleSummary> newestPerArticle =
          <String, WikiArticleSummary>{};
      if (raw is List) {
        for (final Object? item in raw) {
          if (item is! Map) continue;
          final WikiRevision rev = WikiRevision.fromWire(
            item.cast<String, Object?>(),
          );
          if (newestPerArticle.containsKey('${rev.authorPubkey}/${rev.dTag}')) {
            continue; // response is newest-first; later hits are older
          }
          newestPerArticle['${rev.authorPubkey}/${rev.dTag}'] =
              WikiArticleSummary(
                authorPubkey: rev.authorPubkey,
                dTag: rev.dTag,
                revision: rev,
              );
        }
      }
      if (!ref.mounted) return;
      state = state.copyWith(
        articles: newestPerArticle.values.toList(growable: false),
        loading: false,
        query: trimmed,
      );
    } on Exception catch (e) {
      if (ref.mounted) {
        state = state.copyWith(loading: false, error: e.toString());
      }
    }
  }

  List<WikiArticleSummary> _parseSummaries(Object? items) {
    if (items is! List) return const <WikiArticleSummary>[];
    return items
        .whereType<Map>()
        .map((Map item) {
          return WikiArticleSummary.fromWire(item.cast<String, Object?>());
        })
        .toList(growable: false);
  }
}

/// Wikilink d-tag search: a wikilink knows only the target article's d-tag,
/// so the reader gets every author's article under that d-tag and picks one.
/// Separate from [wikiTrendingProvider] so opening a wikilink never clobbers
/// the Discover tab's state (and vice versa).
final wikiDTagSearchProvider = FutureProvider.autoDispose
    .family<List<WikiArticleSummary>, String>((ref, dTag) async {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.watch(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiByDTag,
        payload: <String, Object?>{'dTag': dTag},
      );
      // wiki.byDTag returns one row per article (its newest revision),
      // newest article first — the dedup is the backend's GROUP BY, not a
      // title LIKE that a link slug ("mycology-101") would almost never
      // match in the target's title or body.
      final Object? raw = payload['revisions'];
      if (raw is! List) return const <WikiArticleSummary>[];
      return raw
          .whereType<Map>()
          .map((item) {
            final WikiRevision rev = WikiRevision.fromWire(
              item.cast<String, Object?>(),
            );
            return WikiArticleSummary(
              authorPubkey: rev.authorPubkey,
              dTag: rev.dTag,
              revision: rev,
            );
          })
          .toList(growable: false);
    });

/// The local tag feed (wiki.feed): every revision this node holds carrying
/// the tag, newest first. Reduced to one entry per (authorPubkey, dTag)
/// article — the newest revision, the FeedResponse contract's caller-side
/// reduction — so tapping a tag lists articles, not an article's whole
/// revision history.
final wikiTagFeedProvider = FutureProvider.autoDispose
    .family<List<WikiRevision>, String>((ref, tag) async {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.watch(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiFeed,
        payload: <String, Object?>{'tag': tag},
      );
      final Object? raw = payload['revisions'];
      if (raw is! List) return const <WikiRevision>[];
      final Map<String, WikiRevision> newestPerArticle =
          <String, WikiRevision>{};
      for (final dynamic item in raw) {
        if (item is! Map) continue;
        final WikiRevision rev = WikiRevision.fromWire(
          item.cast<String, Object?>(),
        );
        // Keyed by the article identity pair; ListByTag is newest-first, so
        // the first row per article wins.
        final String key = '${rev.authorPubkey}:${rev.dTag}';
        newestPerArticle.putIfAbsent(key, () => rev);
      }
      return newestPerArticle.values.toList(growable: false);
    });

/// Editing state: true while any wiki write (publish/fork/propose) is in
/// flight, so submit buttons can disable.
final wikiEditProvider = NotifierProvider.autoDispose<WikiEditController, bool>(
  WikiEditController.new,
);

class WikiEditController extends Notifier<bool> {
  @override
  bool build() => false;

  /// Publishes a new revision of an article (or a fork, when [forkOf] names
  /// the revision being forked from). Returns the op's response payload
  /// ({revision, published}) so the caller can extract the revision id.
  Future<Map<String, Object?>> submitEdit({
    required String markdown,
    String? title,
    String? dTag,
    String? forkOf,
    List<String> tags = const <String>[],
  }) async {
    state = true;
    try {
      final bool isFork = forkOf != null && forkOf.isNotEmpty;
      return await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: isFork
            ? BackendEndpoints.wikiFork
            : BackendEndpoints.wikiPublish,
        payload: <String, Object?>{
          'dTag': dTag ?? '',
          'title': title ?? '',
          'content': markdown,
          'tags': tags,
          if (isFork) 'sourceRevisionId': forkOf,
        },
      );
    } finally {
      state = false;
    }
  }

  /// Publishes a brand-new article seeded from a post. v3's escalation is
  /// manual authoring (glossary): seedFromPost is a read that prefills the
  /// editor; this helper does both steps — publish, then attach the new
  /// revision back onto the source post as context (post.attachContext pins
  /// the exact revision). The attach is best-effort: the article exists
  /// either way, a failed attach is a missing context card, not a failed
  /// escalation.
  Future<Map<String, Object?>> submitFromPost({
    required String postId,
    required String title,
    required String markdown,
    List<String> tags = const <String>[],
  }) async {
    state = true;
    try {
      final Map<String, Object?> publishResult = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiPublish,
        payload: <String, Object?>{
          'title': title,
          'content': markdown,
          'tags': tags,
        },
      );
      final Map<String, Object?>? rev = (publishResult['revision'] as Map?)
          ?.cast<String, Object?>();
      if (rev != null) {
        final String revId = rev['id']?.toString() ?? '';
        final String authorPubkey = rev['authorPubkey']?.toString() ?? '';
        final String dTag = rev['dTag']?.toString() ?? '';
        if (revId.isNotEmpty && authorPubkey.isNotEmpty && dTag.isNotEmpty) {
          try {
            await EngineHelper.sendCommand(
              engine: ref.read(engineProvider),
              module: BackendEndpoints.postModule,
              operation: BackendEndpoints.postAttachWikiContext,
              payload: <String, Object?>{
                'postId': postId,
                'authorPubkey': authorPubkey,
                'dTag': dTag,
                'revisionId': revId,
              },
            );
          } on Exception {
            // Best-effort — see the doc comment.
          }
        }
      }
      return publishResult;
    } finally {
      state = false;
    }
  }

  /// Proposes that the article (targetAuthorPub, targetDTag) adopt one of the
  /// caller's own revisions (a kind:8819 merge request). [baseRevisionId] is
  /// the target's revision the proposal builds on.
  Future<Map<String, Object?>> proposeMerge({
    required String targetAuthorPub,
    required String targetDTag,
    required String baseRevisionId,
    required String proposedRevisionId,
    String? message,
  }) async {
    state = true;
    try {
      return await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiProposeMerge,
        payload: <String, Object?>{
          'targetAuthorPubkey': targetAuthorPub,
          'targetDTag': targetDTag,
          'baseRevisionId': baseRevisionId,
          'proposedRevisionId': proposedRevisionId,
          'message': message ?? '',
        },
      );
    } finally {
      state = false;
    }
  }
}

/// The article reader's state: every revision of one article this node holds,
/// with the currently selected one. ADR 0016: no server-synthesized primary —
/// the reader picks a revision explicitly, and the un-pinned default is the
/// viewer-trust resolution (ADR 0034, wiki.resolveCurrent), latest only as
/// the backend's own last fallback.
class WikiArticleState {
  const WikiArticleState({
    this.revisions = const <WikiRevision>[],
    this.selectedIndex = 0,
    this.loading = true,
    this.error,
    this.resolveBasis = '',
    this.contestedWith,
    this.changedSinceRead = false,
    this.lastReadRevisionId = '',
  });

  final List<WikiRevision> revisions;
  final int selectedIndex;
  final bool loading;
  final String? error;

  /// Why the resolved revision is the viewer's current:
  /// "trusted-endorsement", "contested", or "newest" (ADR 0034, ticket
  /// 07 of the subjective-logic effort — the fused-endorsement ladder;
  /// "global-endorsement" was the retired raw-net fallback). Empty
  /// when a pin chose the selection, no revision resolved, or the
  /// resolve op failed — never a fabricated basis.
  final String resolveBasis;

  /// The complete rival revision carried by a contested resolution, not an
  /// id that would require a second fetch. Null for every other basis and
  /// for the rare contested response that has no alternate to compare.
  final WikiRevision? contestedWith;

  /// True when the resolved revision differs from the one this reader
  /// last read — the changed-since-last-read badge. False when never
  /// read: nothing has changed since a check that never happened.
  final bool changedSinceRead;

  /// The revision the reader last read ("" when never) — the badge's
  /// "from" end of the diff.
  final String lastReadRevisionId;

  /// The revision the reader is currently viewing — their own explicit choice,
  /// latest by default. Null only while the article has no local revisions.
  WikiRevision? get selected {
    if (revisions.isEmpty) return null;
    return revisions[selectedIndex.clamp(0, revisions.length - 1)];
  }

  /// The last-read revision's row, when this node still holds it — the
  /// diff screen's "from" content. Null when never read or not held.
  WikiRevision? get lastReadRevision {
    if (lastReadRevisionId.isEmpty) return null;
    for (final WikiRevision r in revisions) {
      if (r.id == lastReadRevisionId) return r;
    }
    return null;
  }

  int get authorCount => revisions.map((r) => r.authorPubkey).toSet().length;

  static const Object _contestedWithUnset = Object();

  WikiArticleState copyWith({
    List<WikiRevision>? revisions,
    int? selectedIndex,
    bool? loading,
    String? error,
    String? resolveBasis,
    Object? contestedWith = _contestedWithUnset,
    bool? changedSinceRead,
    String? lastReadRevisionId,
  }) {
    return WikiArticleState(
      revisions: revisions ?? this.revisions,
      selectedIndex: selectedIndex ?? this.selectedIndex,
      loading: loading ?? this.loading,
      error: error,
      resolveBasis: resolveBasis ?? this.resolveBasis,
      contestedWith: contestedWith == _contestedWithUnset
          ? this.contestedWith
          : contestedWith as WikiRevision?,
      changedSinceRead: changedSinceRead ?? this.changedSinceRead,
      lastReadRevisionId: lastReadRevisionId ?? this.lastReadRevisionId,
    );
  }
}

final wikiArticleProvider = NotifierProvider.autoDispose
    .family<WikiArticleController, WikiArticleState, WikiArticleRef>(
      (WikiArticleRef ref_) => WikiArticleController(ref_),
    );

class WikiArticleController extends Notifier<WikiArticleState> {
  WikiArticleController(this.article);

  final WikiArticleRef article;

  @override
  WikiArticleState build() {
    unawaited(refresh());
    return const WikiArticleState();
  }

  /// listRevisions returns oldest-first rows within each newest-to-oldest
  /// page; the state list is stored reversed so index 0 is the latest revision.
  /// The un-pinned default
  /// selection is the viewer-trust resolution (ADR 0034): wiki.resolveCurrent
  /// picks the revision this reader's graph honors, newest only as the
  /// backend's own last fallback.
  Future<void> refresh() async {
    final Future<Map<String, Object?>> pending = EngineHelper.sendQuery(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.wikiModule,
      operation: BackendEndpoints.wikiListRevisions,
      payload: <String, Object?>{
        'authorPubkey': article.authorPubkey,
        'dTag': article.dTag,
      },
    );
    // state is only written after the await — see WikiHomeController.refresh.
    try {
      final Map<String, Object?> payload = await pending;
      final Object? raw = payload['revisions'];
      // The initial page contains the newest history, ordered oldest-first
      // internally; index 0 (the newest) remains the resolution's failure
      // fallback, so store the list reversed.
      final List<WikiRevision> revisions = raw is List
          ? raw
                .whereType<Map>()
                .map(
                  (Map item) =>
                      WikiRevision.fromWire(item.cast<String, Object?>()),
                )
                .toList(growable: false)
                .reversed
                .toList()
          : <WikiRevision>[];
      // The reader's my-version pin (ADR 0026 per-reader current version)
      // survives the autoDispose provider and the app restart: a pinned
      // revision wins over the resolution. A pin for a revision this
      // node no longer has falls back to the resolution — an honest
      // degrade, not a crash on a stale local preference.
      final String? pinned = await ref
          .read(wikiMyVersionProvider.notifier)
          .pinnedRevisionId(article);
      int index = 0;
      bool pinnedWon = false;
      if (pinned != null) {
        final int pinnedIndex = revisions.indexWhere(
          (WikiRevision r) => r.id == pinned,
        );
        if (pinnedIndex >= 0) {
          index = pinnedIndex;
          pinnedWon = true;
        }
      }
      String basis = '';
      WikiRevision? contestedWith;
      bool changedSinceRead = false;
      String lastReadRevisionId = '';
      if (!pinnedWon && revisions.isNotEmpty) {
        // The un-pinned default (ADR 0034): ask the backend which
        // revision this reader's trust graph honors. Fail-open to the
        // newest (index 0) — a resolution failure must not blank the
        // article. The badge fields stay empty in that case too: an
        // unresolved article has no honest changed-since-read claim.
        try {
          final Map<String, Object?> resolved = await EngineHelper.sendQuery(
            engine: ref.read(engineProvider),
            module: BackendEndpoints.wikiModule,
            operation: BackendEndpoints.wikiResolveCurrent,
            payload: <String, Object?>{
              'authorPubkey': article.authorPubkey,
              'dTag': article.dTag,
            },
          );
          final Map<String, Object?>? revision = (resolved['revision'] as Map?)
              ?.cast<String, Object?>();
          final String resolvedId = revision?['id']?.toString() ?? '';
          int resolvedIndex = revisions.indexWhere(
            (WikiRevision r) => r.id == resolvedId,
          );
          if (resolvedIndex < 0 && revision != null) {
            // listRevisions' first page is the newest history. A trusted
            // resolution can point farther back; include that complete row
            // rather than claiming the page head is the honored revision.
            revisions.add(WikiRevision.fromWire(revision));
            revisions.sort(
              (WikiRevision a, WikiRevision b) =>
                  b.createdAt.compareTo(a.createdAt),
            );
            resolvedIndex = revisions.indexWhere(
              (WikiRevision r) => r.id == resolvedId,
            );
          }
          if (resolvedIndex >= 0) index = resolvedIndex;
          basis = resolved['basis']?.toString() ?? '';
          final Map<String, Object?>? rival =
              (resolved['contestedWith'] as Map?)?.cast<String, Object?>();
          if (rival != null) {
            contestedWith = WikiRevision.fromWire(rival);
          }
          changedSinceRead = resolved['changedSinceRead'] as bool? ?? false;
          lastReadRevisionId = resolved['lastReadRevisionId']?.toString() ?? '';
        } on Exception {
          // Fail-open — see the comment above.
        }
      }
      if (!ref.mounted) return;
      state = state.copyWith(
        revisions: revisions,
        selectedIndex: index,
        loading: false,
        resolveBasis: basis,
        contestedWith: contestedWith,
        changedSinceRead: changedSinceRead,
        lastReadRevisionId: lastReadRevisionId,
      );
    } on Exception catch (e) {
      if (ref.mounted) {
        state = state.copyWith(loading: false, error: e.toString());
      }
    }
  }

  /// Selects a revision explicitly — the reader's own current-view choice
  /// (ADR 0016); there is no server-synthesized primary anymore.
  void select(int index) {
    if (index >= 0 && index < state.revisions.length) {
      state = state.copyWith(selectedIndex: index);
    }
  }

  /// Refreshes, then points the reader's current view at [revisionId] —
  /// "use this version" must actually switch what the reader sees, not just
  /// record the preference.
  Future<void> selectRevision(String revisionId) async {
    await refresh();
    final int index = state.revisions.indexWhere(
      (WikiRevision r) => r.id == revisionId,
    );
    if (index >= 0) {
      state = state.copyWith(selectedIndex: index);
    }
  }
}

/// The alternate-versions sheet's model — the same wire revision shape,
/// adapted to the existing WikiVersion UI class.
final wikiVersionsProvider =
    NotifierProvider.autoDispose<WikiVersionController, List<WikiVersion>>(
      WikiVersionController.new,
    );

class WikiVersionController extends Notifier<List<WikiVersion>> {
  bool hasMore = false;
  WikiArticleRef? _article;
  int _nextOffset = 0;
  bool _loadingMore = false;

  @override
  List<WikiVersion> build() => const <WikiVersion>[];

  Future<void> fetchVersions(WikiArticleRef article) async {
    _article = article;
    _nextOffset = 0;
    hasMore = false;
    await _fetch(append: false);
  }

  Future<void> loadMore() async {
    if (!hasMore || _loadingMore || _article == null) return;
    _loadingMore = true;
    try {
      await _fetch(append: true);
    } finally {
      _loadingMore = false;
    }
  }

  Future<void> _fetch({required bool append}) async {
    final WikiArticleRef? article = _article;
    if (article == null) return;
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiListRevisions,
        payload: <String, Object?>{
          'authorPubkey': article.authorPubkey,
          'dTag': article.dTag,
          'limit': 50,
          'offset': _nextOffset,
        },
      );
      final Object? raw = payload['revisions'];
      if (raw is! List || !ref.mounted) return;
      final List<WikiVersion> versions = raw
          .whereType<Map>()
          .map((Map item) {
            final WikiRevision rev = WikiRevision.fromWire(
              item.cast<String, Object?>(),
            );
            return WikiVersion(
              eventId: rev.id,
              authorPub: rev.authorPubkey,
              authorNickname: rev.authorNickname,
              dTag: rev.dTag,
              title: rev.title,
              content: rev.content,
              tags: rev.tags,
              // listRevisions carries no WoT read — unrated, not a fabricated 0.
              createdAt: rev.createdAt,
              sections: const [],
            );
          })
          .toList(growable: false);
      _nextOffset += raw.length;
      hasMore = payload['hasMore'] as bool? ?? false;
      state = append ? <WikiVersion>[...state, ...versions] : versions;
    } on Exception catch (e) {
      // A failed first fetch leaves the sheet empty; a failed continuation
      // keeps the rows already loaded and lets the reader retry.
      debugPrint('wiki.listRevisions failed: $e');
    }
  }

  /// Records the reader's explicit preference for one revision (score 1-5,
  /// mapping to direct trust in the revision's author). The per-reader choice
  /// is the interim honest behavior; WoT-weighted accept scoring is ticket 19
  /// group B's capability, and this stays a plain direct-trust write until it
  /// lands. No score is fabricated on the display side.
  Future<void> acceptVersion(String revisionId, int score) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.wikiModule,
      operation: BackendEndpoints.wikiAcceptVersion,
      payload: <String, Object?>{'revisionId': revisionId, 'score': score},
    );
  }
}

/// One revision node in the multiverse DAG (wiki.dag): every revision this
/// node has for the article plus its forks, with per-revision endorsement
/// tallies and this node's WoT score for the author.
class WikiDagNode {
  const WikiDagNode({
    required this.revision,
    required this.wotScore,
    required this.endorseCount,
    required this.debunkCount,
  });

  factory WikiDagNode.fromWire(Map<String, Object?> m) => WikiDagNode(
    revision: WikiRevision.fromWire(
      (m['revision'] as Map?)?.cast<String, Object?>() ?? const {},
    ),
    // DagNode.WotScore is GetScore's [0,1] — the node colors read
    // the 0-5 star scale, so normalize here.
    wotScore: wotScoreFromWire(m['wotScore']) ?? 0,
    endorseCount: (m['endorseCount'] as num?)?.toInt() ?? 0,
    debunkCount: (m['debunkCount'] as num?)?.toInt() ?? 0,
  );

  final WikiRevision revision;

  /// Shorthands for the node's revision-scoped identity, kept because every
  /// consumer of the old node type read them directly.
  String get eventId => revision.id;
  String get authorPub => revision.authorPubkey;
  String get title => revision.title;
  String get content => revision.content;
  String get authorNickname => revision.authorNickname;

  final double wotScore;
  final int endorseCount;
  final int debunkCount;
}

class WikiDagEdge {
  const WikiDagEdge({required this.from, required this.to, required this.kind});

  factory WikiDagEdge.fromWire(Map<String, Object?> m) => WikiDagEdge(
    from: m['from']?.toString() ?? '',
    to: m['to']?.toString() ?? '',
    kind: m['kind']?.toString() ?? 'fork',
  );

  final String from;
  final String to;
  final String kind; // "fork" | "revision"
}

/// One viewer's currently honored revision of the article (kind:8822,
/// ADR 0034): the public graph of what everyone trusts. A resolution
/// for a revision this node doesn't hold still lists — exactly why the
/// DAG renders ghost nodes.
class WikiDagResolution {
  const WikiDagResolution({
    required this.resolverPubkey,
    required this.revisionId,
    required this.resolvedAt,
  });

  factory WikiDagResolution.fromWire(Map<String, Object?> m) =>
      WikiDagResolution(
        resolverPubkey: m['resolverPubkey']?.toString() ?? '',
        revisionId: m['revisionId']?.toString() ?? '',
        resolvedAt: m['resolvedAt']?.toString() ?? '',
      );

  final String resolverPubkey;
  final String revisionId;
  final String resolvedAt;
}

class WikiDagState {
  const WikiDagState({
    this.nodes = const [],
    this.edges = const [],
    this.resolutions = const [],
    this.loading = true,
    this.loadingMore = false,
    this.error,
    this.hasMoreRevisions = false,
    this.hasMoreForks = false,
    this.hasMoreResolutions = false,
    this.revisionOffset = 0,
    this.forkOffset = 0,
    this.resolutionOffset = 0,
  });

  final List<WikiDagNode> nodes;
  final List<WikiDagEdge> edges;
  final List<WikiDagResolution> resolutions;
  final bool loading;
  final bool loadingMore;
  final String? error;
  final bool hasMoreRevisions;
  final bool hasMoreForks;
  final bool hasMoreResolutions;
  final int revisionOffset;
  final int forkOffset;
  final int resolutionOffset;

  bool get hasMore => hasMoreRevisions || hasMoreForks || hasMoreResolutions;

  /// The resolutions honoring one revision, most recently resolved
  /// first (the wire order).
  List<WikiDagResolution> resolversOf(String revisionId) => resolutions
      .where((WikiDagResolution r) => r.revisionId == revisionId)
      .toList(growable: false);

  /// Edge endpoints that reference a revision not present in [nodes] — we know
  /// it exists somewhere but haven't fetched it locally yet.
  Set<String> get ghostEventIds {
    final known = nodes.map((n) => n.eventId).toSet();
    final referenced = <String>{
      ...edges.map((e) => e.from),
      ...edges.map((e) => e.to),
    };
    return referenced.difference(known);
  }

  WikiDagState copyWith({
    List<WikiDagNode>? nodes,
    List<WikiDagEdge>? edges,
    List<WikiDagResolution>? resolutions,
    bool? loading,
    bool? loadingMore,
    String? error,
    bool? hasMoreRevisions,
    bool? hasMoreForks,
    bool? hasMoreResolutions,
    int? revisionOffset,
    int? forkOffset,
    int? resolutionOffset,
  }) {
    return WikiDagState(
      nodes: nodes ?? this.nodes,
      edges: edges ?? this.edges,
      resolutions: resolutions ?? this.resolutions,
      loading: loading ?? this.loading,
      loadingMore: loadingMore ?? this.loadingMore,
      error: error,
      hasMoreRevisions: hasMoreRevisions ?? this.hasMoreRevisions,
      hasMoreForks: hasMoreForks ?? this.hasMoreForks,
      hasMoreResolutions: hasMoreResolutions ?? this.hasMoreResolutions,
      revisionOffset: revisionOffset ?? this.revisionOffset,
      forkOffset: forkOffset ?? this.forkOffset,
      resolutionOffset: resolutionOffset ?? this.resolutionOffset,
    );
  }
}

final wikiDagProvider = NotifierProvider.autoDispose
    .family<WikiDagController, WikiDagState, WikiArticleRef>(
      (WikiArticleRef article) => WikiDagController(article),
    );

class WikiDagController extends Notifier<WikiDagState> {
  WikiDagController(this.article);

  final WikiArticleRef article;

  @override
  WikiDagState build() {
    // _fetch reads and writes state before its first await; schedule it after
    // Riverpod has installed the initial state instead of re-entering build.
    unawaited(Future<void>.microtask(refresh));
    return const WikiDagState();
  }

  Future<void> refresh() => _fetch(append: false);

  Future<void> loadMore() async {
    if (!state.hasMore || state.loadingMore) return;
    await _fetch(append: true);
  }

  Future<void> _fetch({required bool append}) async {
    final int revisionOffset = append ? state.revisionOffset : 0;
    final int forkOffset = append ? state.forkOffset : 0;
    final int resolutionOffset = append ? state.resolutionOffset : 0;
    state = state.copyWith(loading: !append, loadingMore: append, error: null);
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiDag,
        payload: <String, Object?>{
          'authorPubkey': article.authorPubkey,
          'dTag': article.dTag,
          'limit': 50,
          'revisionOffset': revisionOffset,
          'forkOffset': forkOffset,
          'resolutionOffset': resolutionOffset,
        },
      );
      final Object? rawNodes = payload['nodes'];
      final Object? rawEdges = payload['edges'];
      final Object? rawResolutions = payload['resolutions'];
      if (rawNodes is! List || rawEdges is! List || !ref.mounted) {
        if (ref.mounted) {
          state = state.copyWith(loading: false, loadingMore: false);
        }
        return;
      }
      final List<WikiDagNode> pageNodes = rawNodes
          .whereType<Map>()
          .map((Map raw) => WikiDagNode.fromWire(raw.cast<String, Object?>()))
          .toList(growable: false);
      final List<WikiDagEdge> pageEdges = rawEdges
          .whereType<Map>()
          .map((Map raw) => WikiDagEdge.fromWire(raw.cast<String, Object?>()))
          .toList(growable: false);
      final List<WikiDagResolution> pageResolutions = rawResolutions is List
          ? rawResolutions
                .whereType<Map>()
                .map((Map raw) {
                  return WikiDagResolution.fromWire(
                    raw.cast<String, Object?>(),
                  );
                })
                .toList(growable: false)
          : const <WikiDagResolution>[];
      final List<WikiDagNode> nodes = append
          ? <WikiDagNode>[...state.nodes]
          : <WikiDagNode>[];
      final Set<String> nodeIds = nodes.map((n) => n.eventId).toSet();
      nodes.addAll(pageNodes.where((n) => nodeIds.add(n.eventId)));
      final List<WikiDagEdge> edges = append
          ? <WikiDagEdge>[...state.edges]
          : <WikiDagEdge>[];
      final Set<String> edgeIds = edges
          .map((e) => '${e.from}|${e.to}|${e.kind}')
          .toSet();
      edges.addAll(
        pageEdges.where((e) => edgeIds.add('${e.from}|${e.to}|${e.kind}')),
      );
      final List<WikiDagResolution> resolutions = append
          ? <WikiDagResolution>[...state.resolutions]
          : <WikiDagResolution>[];
      final Set<String> resolutionIds = resolutions
          .map((r) => '${r.resolverPubkey}|${r.revisionId}|${r.resolvedAt}')
          .toSet();
      resolutions.addAll(
        pageResolutions.where(
          (r) => resolutionIds.add(
            '${r.resolverPubkey}|${r.revisionId}|${r.resolvedAt}',
          ),
        ),
      );
      state = state.copyWith(
        nodes: nodes,
        edges: edges,
        resolutions: resolutions,
        loading: false,
        loadingMore: false,
        hasMoreRevisions: payload['hasMoreRevisions'] as bool? ?? false,
        hasMoreForks: payload['hasMoreForks'] as bool? ?? false,
        hasMoreResolutions: payload['hasMoreResolutions'] as bool? ?? false,
        revisionOffset:
            revisionOffset +
            ((payload['revisionCount'] as num?)?.toInt() ?? pageNodes.length),
        forkOffset: forkOffset + ((payload['forkCount'] as num?)?.toInt() ?? 0),
        resolutionOffset: resolutionOffset + pageResolutions.length,
      );
    } on Exception catch (e) {
      if (ref.mounted) {
        state = state.copyWith(
          loading: false,
          loadingMore: false,
          error: append ? state.error : e.toString(),
        );
      }
    }
  }
}

/// A kind:8819 merge request, as the mergeInbox wires it: the request itself
/// plus the base/proposed revisions when this node has them, and the verdict
/// ("pending", "accept", or "reject" — only the target author's response
/// counts).
class WikiMergeRequest {
  const WikiMergeRequest({
    required this.eventId,
    required this.targetDTag,
    required this.targetAuthorPub,
    required this.proposerPub,
    required this.baseRevisionId,
    required this.proposedRevisionId,
    required this.message,
    required this.verdict,
    required this.createdAt,
    this.baseTitle,
    this.baseContent,
    this.proposedTitle,
    this.proposedContent,
  });

  factory WikiMergeRequest.fromEntry(Map<String, Object?> m) {
    final Map<String, Object?> mr =
        (m['mergeRequest'] as Map?)?.cast<String, Object?>() ?? const {};
    final WikiRevision? base = _optRevision(m['base']);
    final WikiRevision? proposed = _optRevision(m['proposed']);
    return WikiMergeRequest(
      eventId: mr['id']?.toString() ?? '',
      targetDTag: mr['targetDTag']?.toString() ?? '',
      targetAuthorPub: mr['targetAuthorPubkey']?.toString() ?? '',
      proposerPub: mr['proposerPubkey']?.toString() ?? '',
      baseRevisionId: mr['baseRevisionId']?.toString() ?? '',
      proposedRevisionId: mr['proposedRevisionId']?.toString() ?? '',
      message: mr['message']?.toString() ?? '',
      verdict: m['verdict']?.toString() ?? 'pending',
      createdAt: DateTime.fromMillisecondsSinceEpoch(
        ((mr['createdAt'] as num?)?.toInt() ?? 0) * 1000,
      ),
      baseTitle: base?.title,
      baseContent: base?.content,
      proposedTitle: proposed?.title,
      proposedContent: proposed?.content,
    );
  }

  static WikiRevision? _optRevision(Object? raw) =>
      raw is Map ? WikiRevision.fromWire(raw.cast<String, Object?>()) : null;

  final String eventId;
  final String targetDTag;
  final String targetAuthorPub;
  final String proposerPub;
  final String baseRevisionId;
  final String proposedRevisionId;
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
    .family<
      WikiMergeRequestsController,
      List<WikiMergeRequest>,
      WikiMergeDirection
    >((WikiMergeDirection direction) => WikiMergeRequestsController(direction));

class WikiMergeRequestsController extends Notifier<List<WikiMergeRequest>> {
  WikiMergeRequestsController(this.direction);

  final WikiMergeDirection direction;
  StreamSubscription<EngineEvent>? _subscription;
  bool hasMore = false;
  bool _loadingMore = false;
  int _nextOffset = 0;

  @override
  List<WikiMergeRequest> build() {
    // Push delivery (ticket 32 / ADR 0024): a merge.request.received or
    // merge.response.received notification re-queries the inbox, so an
    // open inbox screen updates as proposals and verdicts land instead of
    // waiting for the user's next pull-to-refresh. Both notification
    // types refresh both directions — the single inbox query covers
    // incoming and outgoing halves anyway, and a verdict (response)
    // moves a proposal out of the outgoing-pending list.
    _subscription = ref.read(engineProvider).events.listen((event) {
      if (event.type == 'notification' &&
          event.module == 'wiki' &&
          (event.operation == 'merge.request.received' ||
              event.operation == 'merge.response.received')) {
        unawaited(refresh());
      }
    });
    ref.onDispose(() => unawaited(_subscription?.cancel()));
    unawaited(refresh());
    return const <WikiMergeRequest>[];
  }

  /// The inbox (ticket 27): one query returns both halves; this controller
  /// keeps only its own direction's list.
  Future<void> refresh() => _fetch(append: false);

  Future<void> loadMore() async {
    if (!hasMore || _loadingMore) return;
    _loadingMore = true;
    try {
      await _fetch(append: true);
    } finally {
      _loadingMore = false;
    }
  }

  Future<void> _fetch({required bool append}) async {
    final int offset = append ? _nextOffset : 0;
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiMergeInbox,
        payload: <String, Object?>{
          'limit': 50,
          'incomingOffset': direction == WikiMergeDirection.incoming
              ? offset
              : 0,
          'outgoingOffset': direction == WikiMergeDirection.outgoing
              ? offset
              : 0,
        },
      );
      final Object? items = direction == WikiMergeDirection.incoming
          ? payload['incoming']
          : payload['outgoing'];
      if (items is! List) return;
      // The notification subscription can fire a refresh at the moment
      // an autoDispose watcher is closing this controller down; writing
      // state through a disposed Ref throws, so stop here instead.
      if (!ref.mounted) return;
      final List<WikiMergeRequest> page = items
          .whereType<Map>()
          .map((Map item) {
            return WikiMergeRequest.fromEntry(item.cast<String, Object?>());
          })
          .toList(growable: false);
      _nextOffset = offset + items.length;
      hasMore =
          (direction == WikiMergeDirection.incoming
                  ? payload['incomingHasMore']
                  : payload['outgoingHasMore'])
              as bool? ??
          false;
      state = append ? <WikiMergeRequest>[...state, ...page] : page;
    } on Exception catch (e) {
      // A failed refresh shows as an empty list; a failed continuation keeps
      // its existing rows and leaves the continuation available to retry.
      if (ref.mounted && !append) state = <WikiMergeRequest>[];
      debugPrint('wiki.mergeInbox failed: $e');
    }
  }

  /// Records the target author's verdict (a kind:8821 response). With [adopt]
  /// on an accept, the proposed revision's content is also published as the
  /// target author's own next revision — one flag instead of v2's separate
  /// "apply" button.
  Future<void> respond(
    String mrEventId, {
    required bool accept,
    bool adopt = false,
  }) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.wikiModule,
      operation: BackendEndpoints.wikiRespondMerge,
      payload: <String, Object?>{
        'mergeRequestId': mrEventId,
        'verdict': accept ? 'accept' : 'reject',
        'adopt': adopt,
      },
    );
    await refresh();
  }
}

/// One article's authored-or-saved library entry. The wire shape is
/// repository.WikiLibraryEntry: (authorPubkey, dTag, savedAt, revision?) — the
/// article's identity is the (author, dTag) pair, and revision is nil for a
/// saved article this node hasn't fetched.
class WikiLibraryEntry {
  const WikiLibraryEntry({
    required this.authorPubkey,
    required this.dTag,
    this.revision,
  });

  factory WikiLibraryEntry.fromWire(Map<String, Object?> m) {
    final Map<String, Object?>? rev = (m['revision'] as Map?)
        ?.cast<String, Object?>();
    return WikiLibraryEntry(
      authorPubkey: m['authorPubkey']?.toString() ?? '',
      dTag: m['dTag']?.toString() ?? '',
      revision: rev == null ? null : WikiRevision.fromWire(rev),
    );
  }

  /// The row's title: the latest revision's when this node has one, the raw
  /// d-tag otherwise (better than a blank card for a saved-but-unfetched
  /// article).
  String get title =>
      (revision?.title.isNotEmpty ?? false) ? revision!.title : dTag;

  final String authorPubkey;
  final String dTag;
  final WikiRevision? revision;
}

class WikiLibraryState {
  const WikiLibraryState({
    this.authored = const <WikiLibraryEntry>[],
    this.saved = const <WikiLibraryEntry>[],
    this.loading = true,
    this.error,
  });

  final List<WikiLibraryEntry> authored;
  final List<WikiLibraryEntry> saved;
  final bool loading;
  final String? error;

  WikiLibraryState copyWith({
    List<WikiLibraryEntry>? authored,
    List<WikiLibraryEntry>? saved,
    bool? loading,
    String? error,
  }) {
    return WikiLibraryState(
      authored: authored ?? this.authored,
      saved: saved ?? this.saved,
      loading: loading ?? this.loading,
      error: error,
    );
  }
}

final wikiLibraryProvider =
    NotifierProvider.autoDispose<WikiLibraryController, WikiLibraryState>(
      WikiLibraryController.new,
    );

class WikiLibraryController extends Notifier<WikiLibraryState> {
  @override
  WikiLibraryState build() {
    unawaited(refresh());
    return const WikiLibraryState();
  }

  Future<void> refresh() async {
    final Future<Map<String, Object?>> pending = EngineHelper.sendQuery(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.wikiModule,
      operation: BackendEndpoints.wikiLibrary,
      payload: const <String, Object?>{},
    );
    // state is only written after the await — see WikiHomeController.refresh.
    try {
      final Map<String, Object?> payload = await pending;
      List<WikiLibraryEntry> parse(Object? raw) {
        if (raw is! List) return const <WikiLibraryEntry>[];
        return raw
            .whereType<Map>()
            .map((Map item) {
              return WikiLibraryEntry.fromWire(item.cast<String, Object?>());
            })
            .toList(growable: false);
      }

      if (!ref.mounted) return;
      state = state.copyWith(
        authored: parse(payload['authored']),
        saved: parse(payload['saved']),
        loading: false,
      );
    } on Exception catch (e) {
      if (ref.mounted) {
        state = state.copyWith(loading: false, error: e.toString());
      }
    }
  }

  /// The library is keyed by the article's identity pair, so both the author
  /// and the d-tag are needed.
  Future<void> save(String authorPubkey, String dTag) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.wikiModule,
      operation: BackendEndpoints.wikiSave,
      payload: <String, Object?>{'authorPubkey': authorPubkey, 'dTag': dTag},
    );
    await refresh();
  }

  Future<void> unsave(String authorPubkey, String dTag) async {
    await EngineHelper.sendCommand(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.wikiModule,
      operation: BackendEndpoints.wikiUnsave,
      payload: <String, Object?>{'authorPubkey': authorPubkey, 'dTag': dTag},
    );
    await refresh();
  }
}

/// One backlink into an article (repository.WikiBacklink): the referencing
/// article's identity pair, its title, and which reference mechanism produced
/// it ("fork" or "wikilink").
class WikiBacklink {
  const WikiBacklink({
    required this.authorPubkey,
    required this.dTag,
    required this.title,
    required this.kind,
  });

  factory WikiBacklink.fromWire(Map<String, Object?> m) => WikiBacklink(
    authorPubkey: m['authorPubkey']?.toString() ?? '',
    dTag: m['dTag']?.toString() ?? '',
    title: m['title']?.toString() ?? '',
    kind: m['kind']?.toString() ?? 'fork',
  );

  final String authorPubkey;
  final String dTag;
  final String title;
  final String kind;
}

final wikiBacklinksProvider = NotifierProvider.autoDispose
    .family<WikiBacklinksController, List<WikiBacklink>, WikiArticleRef>(
      (WikiArticleRef article) => WikiBacklinksController(article),
    );

class WikiBacklinksController extends Notifier<List<WikiBacklink>> {
  WikiBacklinksController(this.article);

  final WikiArticleRef article;

  @override
  List<WikiBacklink> build() {
    unawaited(refresh());
    return const <WikiBacklink>[];
  }

  Future<void> refresh() async {
    final Future<Map<String, Object?>> pending = EngineHelper.sendQuery(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.wikiModule,
      operation: BackendEndpoints.wikiBacklinks,
      payload: <String, Object?>{
        'authorPubkey': article.authorPubkey,
        'dTag': article.dTag,
      },
    );
    try {
      final Map<String, Object?> payload = await pending;
      final Object? items = payload['backlinks'];
      if (items is! List) return;
      if (!ref.mounted) return;
      state = items
          .whereType<Map>()
          .map((Map item) {
            return WikiBacklink.fromWire(item.cast<String, Object?>());
          })
          .toList(growable: false);
    } on Exception catch (e) {
      // A failed backlinks query shows as an empty panel; the reader retries
      // by reopening the article.
      if (ref.mounted) state = <WikiBacklink>[];
      debugPrint('wiki.backlinks failed: $e');
    }
  }
}

/// One article's two node-local mute switches (fact-checks ticket 05,
/// ADR 0034): mute revision notifications, hide the article's
/// attachments on posts. Independent — either, neither, or both.
class WikiMuteState {
  const WikiMuteState({
    this.muteRevisions = false,
    this.hideAttachments = false,
    this.loading = true,
  });

  final bool muteRevisions;
  final bool hideAttachments;
  final bool loading;

  WikiMuteState copyWith({
    bool? muteRevisions,
    bool? hideAttachments,
    bool? loading,
  }) {
    return WikiMuteState(
      muteRevisions: muteRevisions ?? this.muteRevisions,
      hideAttachments: hideAttachments ?? this.hideAttachments,
      loading: loading ?? this.loading,
    );
  }
}

final wikiMuteProvider = NotifierProvider.autoDispose
    .family<WikiMuteController, WikiMuteState, WikiArticleRef>(
      (WikiArticleRef article) => WikiMuteController(article),
    );

class WikiMuteController extends Notifier<WikiMuteState> {
  WikiMuteController(this.article);

  final WikiArticleRef article;

  @override
  WikiMuteState build() {
    unawaited(refresh());
    return const WikiMuteState();
  }

  /// wiki.mutes lists every muted article; this controller keeps the
  /// one row its family key names. A failed read degrades to both-off
  /// — the sheet's switches start unset rather than stuck spinning.
  Future<void> refresh() async {
    try {
      final Map<String, Object?> payload = await EngineHelper.sendQuery(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiMutes,
        payload: const <String, Object?>{},
      );
      if (!ref.mounted) return;
      final Object? raw = payload['mutes'];
      if (raw is List) {
        for (final Object? item in raw) {
          if (item is! Map) continue;
          final Map<String, Object?> m = item.cast<String, Object?>();
          if (m['authorPubkey']?.toString() == article.authorPubkey &&
              m['dTag']?.toString() == article.dTag) {
            state = WikiMuteState(
              muteRevisions: m['muteRevisions'] as bool? ?? false,
              hideAttachments: m['hideAttachments'] as bool? ?? false,
              loading: false,
            );
            return;
          }
        }
      }
      state = state.copyWith(loading: false);
    } on Exception {
      if (ref.mounted) state = state.copyWith(loading: false);
    }
  }

  /// Sets both switches in one wiki.mute call — the op replaces the
  /// whole row, so a caller toggling one switch re-sends the other's
  /// current value (why the refresh read exists).
  Future<void> set({
    required bool muteRevisions,
    required bool hideAttachments,
  }) async {
    // Optimistic: the switch flips immediately and reverts on a
    // rejected write (the toggle is the feedback, no spinner needed).
    final WikiMuteState before = state;
    state = state.copyWith(
      muteRevisions: muteRevisions,
      hideAttachments: hideAttachments,
    );
    try {
      await EngineHelper.sendCommand(
        engine: ref.read(engineProvider),
        module: BackendEndpoints.wikiModule,
        operation: BackendEndpoints.wikiMute,
        payload: <String, Object?>{
          'authorPubkey': article.authorPubkey,
          'dTag': article.dTag,
          'muteRevisions': muteRevisions,
          'hideAttachments': hideAttachments,
        },
      );
    } on Exception {
      if (ref.mounted) state = before;
      rethrow;
    }
  }
}
