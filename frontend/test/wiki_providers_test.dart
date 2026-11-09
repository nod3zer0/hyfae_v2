import 'dart:async';

// ignore: depend_on_referenced_packages
import 'package:riverpod/misc.dart' show Override;
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:frontend/modules/twitter/post_wiki_context_provider.dart';
import 'package:frontend/modules/wiki/models/wiki_block.dart';
import 'package:frontend/modules/wiki/wiki_my_version_provider.dart';
import 'package:frontend/modules/wiki/wiki_providers.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/shared/models/wiki_version.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/contracts/backend_endpoints.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

final String _author = 'a' * 64;
final String _otherAuthor = 'b' * 64;

Map<String, Object?> _revisionJson(
  String id, {
  String? author,
  String dTag = 'mycology-101',
  String title = 'Mycology 101',
  String content = 'fruiting bodies',
  int createdAt = 1770000000,
  String forkOf = '',
}) => <String, Object?>{
  'id': id,
  'dTag': dTag,
  'title': title,
  'content': content,
  'tags': const <String>['fungi'],
  'authorPubkey': author ?? _author,
  'createdAt': createdAt,
  'forkOf': forkOf,
  'rawEvent': '',
};

class _DelayedLibrarySaveEngine extends MockHyfaeEngine {
  _DelayedLibrarySaveEngine()
    : super(
        responses: <String, Map<String, Object?>>{
          'wiki.library': <String, Object?>{
            'authored': <Object>[],
            'saved': <Object>[
              <String, Object?>{
                'authorPubkey': _author,
                'dTag': 'mycology-101',
                'savedAt': 1770000000,
              },
            ],
          },
        },
      );

  bool delaySave = false;
  final Completer<void> allowSave = Completer<void>();

  @override
  Future<int> send(EngineRequest request) async {
    if (delaySave && request.module == 'wiki' && request.operation == 'save') {
      await allowSave.future;
    }
    return super.send(request);
  }
}

void main() {
  // The article controller now consults the my-version pin provider
  // (SharedPreferences) on refresh, so the binding and mock prefs must
  // exist before any controller test runs.
  TestWidgetsFlutterBinding.ensureInitialized();
  SharedPreferences.setMockInitialValues(<String, Object>{});

  group('WikiHomeController', () {
    test('trending maps articles[] into summaries', () async {
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.trending': {
            'articles': <Object?>[
              <String, Object?>{
                'authorPubkey': _author,
                'dTag': 'mycology-101',
                'revision': _revisionJson('rev-1'),
                // Backend shape: trending's wotScore is SUM(quality),
                // unbounded (0.7 + 0.9 + 1.9 across the author's rated
                // notes) — clamped to the 0-5 scale the card renders.
                'wotScore': 3.5,
              },
              <String, Object?>{
                'authorPubkey': _otherAuthor,
                'dTag': 'much-rated',
                'revision': _revisionJson(
                  'rev-other',
                  author: _otherAuthor,
                  dTag: 'much-rated',
                ),
                // A sum past the scale's ceiling clamps, not overflows the
                // bar ('7.0 / 5').
                'wotScore': 7.0,
              },
            ],
            'consultedRelays': const <String>[],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final loaded = Completer<void>();
      container.listen<WikiDiscoverState>(wikiTrendingProvider, (prev, next) {
        if (!loaded.isCompleted && !next.loading) loaded.complete();
      });
      container.read(wikiTrendingProvider);
      await loaded.future.timeout(const Duration(seconds: 2));

      final state = container.read(wikiTrendingProvider);
      expect(state.articles, hasLength(2));
      expect(state.articles.first.authorPubkey, _author);
      expect(state.articles.first.dTag, 'mycology-101');
      expect(state.articles.first.revision.title, 'Mycology 101');
      expect(state.articles.first.wotScore, 3.5);
      expect(
        state.articles.firstWhere((a) => a.dTag == 'much-rated').wotScore,
        5.0,
        reason: 'a trending sum past 5 clamps to the 0-5 render scale',
      );
    });

    test('search dedupes revisions[] to the newest per article', () async {
      // wiki.search returns whole revisions newest-first; several revisions
      // of the same article can match a query.
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.search': {
            'revisions': <Object?>[
              _revisionJson('rev-new', createdAt: 1770000100),
              _revisionJson('rev-old', createdAt: 1770000000),
              _revisionJson(
                'other-1',
                author: _otherAuthor,
                dTag: 'other-article',
              ),
            ],
            'consultedRelays': const <String>[],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      await container.read(wikiTrendingProvider.notifier).search('mycology');

      final state = container.read(wikiTrendingProvider);
      expect(state.articles, hasLength(2));
      final mine = state.articles.firstWhere((a) => a.authorPubkey == _author);
      expect(
        mine.revision.id,
        'rev-new',
        reason: 'the newest revision represents the article',
      );
      expect(state.articles.any((a) => a.dTag == 'other-article'), isTrue);
    });

    test(
      'wotScore stays null when the wire carries none (search results)',
      () async {
        // wiki.search returns no wotScore — the row must render unrated, not
        // a fabricated 0 that would read as distrust.
        final engine = MockHyfaeEngine(
          responses: {
            'wiki.search': {
              'revisions': <Object?>[_revisionJson('rev-1')],
              'consultedRelays': const <String>[],
            },
          },
        );
        final container = ProviderContainer(
          overrides: [engineProvider.overrideWithValue(engine)],
        );
        addTearDown(container.dispose);

        await container.read(wikiTrendingProvider.notifier).search('mycology');
        expect(
          container.read(wikiTrendingProvider).articles.first.wotScore,
          isNull,
        );
      },
    );
  });

  group('wikiDTagSearchProvider', () {
    test('a tapped wikilink resolves by d-tag, one row per article', () async {
      // Wikilinks carry no author — wiki.byDTag lists every author's
      // article under the d-tag, one row per article (the dedup is the
      // backend's GROUP BY; the old path was a title LIKE that a link
      // slug like "mycology-101" would almost never match).
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.byDTag': {
            'revisions': <Object?>[
              _revisionJson('rev-a'),
              _revisionJson('rev-b', author: _otherAuthor),
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final List<WikiArticleSummary> result = await container.read(
        wikiDTagSearchProvider('mycology-101').future,
      );
      expect(result, hasLength(2));
      expect(result.first.revision.id, 'rev-a');
      expect(result.any((a) => a.authorPubkey == _otherAuthor), isTrue);
    });
  });

  group('wikiTagFeedProvider', () {
    test('a tag feed reduces revisions to the newest per article', () async {
      // wiki.feed (ListByTag) is newest-first and can carry several
      // revisions of one article — the FeedResponse contract leaves the
      // reduction to the caller, and the screen lists articles, not
      // history.
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.feed': {
            'revisions': <Object?>[
              _revisionJson('rev-new', createdAt: 1770000200),
              _revisionJson('rev-old', createdAt: 1770000100),
              _revisionJson('rev-other', author: _otherAuthor),
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final List<WikiRevision> result = await container.read(
        wikiTagFeedProvider('fungi').future,
      );
      expect(result, hasLength(2));
      expect(
        result.where((r) => r.authorPubkey == _author).single.id,
        'rev-new',
        reason: 'the newest revision wins the (author, d-tag) slot',
      );
      expect(result.any((r) => r.id == 'rev-old'), isFalse);
      expect(result.any((r) => r.authorPubkey == _otherAuthor), isTrue);
    });

    test('an empty feed is an empty list, not an error', () async {
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.feed': <String, Object?>{'revisions': <Object?>[]},
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final List<WikiRevision> result = await container.read(
        wikiTagFeedProvider('nothing').future,
      );
      expect(result, isEmpty);
    });
  });

  group('WikiVersionController', () {
    test(
      'fetchVersions carries the revision tags onto the version rows',
      () async {
        // The version-sheet fork prefills the editor from WikiVersion —
        // without tags on the model, every fork from the sheet silently
        // drops the source's t-tags (the backend only inherits on a nil
        // tags key, which the UI never sends).
        final engine = MockHyfaeEngine(
          responses: {
            'wiki.listRevisions': {
              'revisions': <Object?>[_revisionJson('rev-1')],
            },
          },
        );
        final container = ProviderContainer(
          overrides: [engineProvider.overrideWithValue(engine)],
        );
        addTearDown(container.dispose);

        final WikiArticleRef ref = WikiArticleRef(
          authorPubkey: _author,
          dTag: 'mycology-101',
        );
        await container.read(wikiVersionsProvider.notifier).fetchVersions(ref);

        final List<WikiVersion> versions = container.read(wikiVersionsProvider);
        expect(versions, hasLength(1));
        expect(versions.single.tags, const <String>['fungi']);
      },
    );

    test(
      'loadMore requests the next offset and appends the continuation',
      () async {
        final requests = <EngineRequest>[];
        final responses = <String, Map<String, Object?>>{
          'wiki.listRevisions': {
            'revisions': <Object?>[_revisionJson('rev-new')],
            'hasMore': true,
          },
        };
        final engine = MockHyfaeEngine(
          responses: responses,
          onSend: (EngineRequest request) {
            requests.add(request);
            if (request.operation == 'listRevisions' &&
                request.payload['offset'] == 1) {
              responses['wiki.listRevisions'] = {
                'revisions': <Object?>[
                  _revisionJson('rev-old', createdAt: 1769999999),
                ],
                'hasMore': false,
              };
            }
          },
        );
        final container = ProviderContainer(
          overrides: [engineProvider.overrideWithValue(engine)],
        );
        addTearDown(container.dispose);
        final sub = container.listen<List<WikiVersion>>(
          wikiVersionsProvider,
          (_, __) {},
        );
        addTearDown(sub.close);
        final article = WikiArticleRef(
          authorPubkey: _author,
          dTag: 'mycology-101',
        );
        final controller = container.read(wikiVersionsProvider.notifier);

        await controller.fetchVersions(article);
        expect(controller.hasMore, isTrue);
        await controller.loadMore();

        expect(
          container.read(wikiVersionsProvider).map((v) => v.eventId),
          <String>['rev-new', 'rev-old'],
        );
        expect(controller.hasMore, isFalse);
        final revisions = requests
            .where((r) => r.operation == 'listRevisions')
            .toList();
        expect(revisions, hasLength(2));
        expect(revisions[0].payload['offset'], 0);
        expect(revisions[1].payload['offset'], 1);
        expect(revisions[1].payload['limit'], 50);
      },
    );
  });

  group('WikiArticleController', () {
    final article = WikiArticleRef(authorPubkey: _author, dTag: 'mycology-101');

    test(
      'listRevisions populates the state, latest as the default view',
      () async {
        // The wire order is oldest-first (SQL ORDER BY created_at ASC); the
        // controller reverses so index 0 — the default current view — is the
        // newest revision.
        final engine = MockHyfaeEngine(
          responses: {
            'wiki.listRevisions': {
              'revisions': <Object?>[
                _revisionJson('rev-old', createdAt: 1770000000),
                _revisionJson('rev-new', createdAt: 1770000100),
              ],
            },
          },
        );
        final container = ProviderContainer(
          overrides: [engineProvider.overrideWithValue(engine)],
        );
        addTearDown(container.dispose);

        final loaded = Completer<void>();
        container.listen<WikiArticleState>(wikiArticleProvider(article), (
          prev,
          next,
        ) {
          if (!loaded.isCompleted && !next.loading) loaded.complete();
        });
        container.read(wikiArticleProvider(article));
        await loaded.future.timeout(const Duration(seconds: 2));

        final state = container.read(wikiArticleProvider(article));
        expect(state.revisions, hasLength(2));
        // Default current view: the newest revision.
        expect(state.selected?.id, 'rev-new');
        // createdAt is unix seconds on the wire.
        expect(
          state.selected?.createdAt,
          DateTime.fromMillisecondsSinceEpoch(1770000100 * 1000),
        );
        // No author nickname on the wire — the pubkey prefix is the handle.
        expect(state.selected?.authorNickname, 'aaaaaaaa');
        // 2 revisions, 1 distinct author.
        expect(state.authorCount, 1);
      },
    );

    test("select switches the reader's current view", () async {
      // Wire order is oldest-first; after the controller's reversal the
      // newest is index 0 and the older revision index 1.
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.listRevisions': {
            'revisions': <Object?>[
              _revisionJson('rev-old', createdAt: 1770000000),
              _revisionJson('rev-new', createdAt: 1770000100),
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final loaded = Completer<void>();
      container.listen<WikiArticleState>(wikiArticleProvider(article), (
        prev,
        next,
      ) {
        if (!loaded.isCompleted && !next.loading) loaded.complete();
      });
      container.read(wikiArticleProvider(article));
      await loaded.future.timeout(const Duration(seconds: 2));

      container.read(wikiArticleProvider(article).notifier).select(1);
      expect(
        container.read(wikiArticleProvider(article)).selected?.id,
        'rev-old',
      );
    });

    test('a pinned my-version revision wins over latest-by-default', () async {
      // ADR 0026's per-reader current version: the local pin survives
      // the provider's autoDispose, so refresh consults it.
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.listRevisions': {
            'revisions': <Object?>[
              _revisionJson('rev-old', createdAt: 1770000000),
              _revisionJson('rev-new', createdAt: 1770000100),
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      await container
          .read(wikiMyVersionProvider.notifier)
          .pin(article, 'rev-old');

      final loaded = Completer<void>();
      container.listen<WikiArticleState>(wikiArticleProvider(article), (
        prev,
        next,
      ) {
        if (!loaded.isCompleted && !next.loading) loaded.complete();
      });
      container.read(wikiArticleProvider(article));
      await loaded.future.timeout(const Duration(seconds: 2));

      // The pin (not the newest) is the reader's current view.
      expect(
        container.read(wikiArticleProvider(article)).selected?.id,
        'rev-old',
      );

      // Unpinning falls back to latest — the automerge default.
      await container.read(wikiMyVersionProvider.notifier).unpin(article);
      await container.read(wikiArticleProvider(article).notifier).refresh();
      expect(
        container.read(wikiArticleProvider(article)).selected?.id,
        'rev-new',
      );
    });

    test('a stale pin for a missing revision degrades to latest', () async {
      // A pin this node no longer has revisions for must not crash or
      // blank the screen — honest fallback to latest-by-default.
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.listRevisions': {
            'revisions': <Object?>[
              _revisionJson('rev-old', createdAt: 1770000000),
              _revisionJson('rev-new', createdAt: 1770000100),
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      await container
          .read(wikiMyVersionProvider.notifier)
          .pin(article, 'rev-gone');

      final loaded = Completer<void>();
      container.listen<WikiArticleState>(wikiArticleProvider(article), (
        prev,
        next,
      ) {
        if (!loaded.isCompleted && !next.loading) loaded.complete();
      });
      container.read(wikiArticleProvider(article));
      await loaded.future.timeout(const Duration(seconds: 2));

      expect(
        container.read(wikiArticleProvider(article)).selected?.id,
        'rev-new',
      );
    });

    test(
      'resolveCurrent picks the trusted default and carries the badge fields',
      () async {
        // ADR 0034's un-pinned default: wiki.resolveCurrent, not
        // newest-by-createdAt. The badge half of the same response rides
        // along — basis caption, changed-since-read, last-read revision.
        final engine = MockHyfaeEngine(
          responses: {
            'wiki.listRevisions': {
              'revisions': <Object?>[
                _revisionJson('rev-1', createdAt: 1770000000),
                _revisionJson('rev-2', createdAt: 1770000100),
                _revisionJson('rev-3', createdAt: 1770000200),
              ],
            },
            'wiki.resolveCurrent': {
              'revision': _revisionJson('rev-2', createdAt: 1770000100),
              'basis': 'trusted-endorsement',
              'changedSinceRead': true,
              'lastReadRevisionId': 'rev-1',
            },
          },
        );
        final container = ProviderContainer(
          overrides: [engineProvider.overrideWithValue(engine)],
        );
        addTearDown(container.dispose);

        final loaded = Completer<void>();
        container.listen<WikiArticleState>(wikiArticleProvider(article), (
          prev,
          next,
        ) {
          if (!loaded.isCompleted && !next.loading) loaded.complete();
        });
        container.read(wikiArticleProvider(article));
        await loaded.future.timeout(const Duration(seconds: 2));

        final WikiArticleState state = container.read(
          wikiArticleProvider(article),
        );
        // The trusted resolution (not the newest) is the default view.
        expect(state.selected?.id, 'rev-2');
        expect(state.resolveBasis, 'trusted-endorsement');
        expect(state.changedSinceRead, isTrue);
        // The badge's "see changes" diff anchors on the last-read
        // revision, resolved from the id through the revision list.
        expect(state.lastReadRevision?.id, 'rev-1');
      },
    );

    test('a contested resolve carries the complete rival revision', () async {
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.listRevisions': {
            'revisions': <Object?>[
              _revisionJson('rev-1', createdAt: 1770000000),
              _revisionJson('rev-2', createdAt: 1770000100),
            ],
          },
          'wiki.resolveCurrent': {
            'revision': _revisionJson('rev-2', createdAt: 1770000100),
            'basis': 'contested',
            'contestedWith': _revisionJson(
              'rev-1',
              content: 'the account trusted sources also support',
              createdAt: 1770000000,
            ),
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final loaded = Completer<void>();
      container.listen<WikiArticleState>(wikiArticleProvider(article), (
        prev,
        next,
      ) {
        if (!loaded.isCompleted && !next.loading) loaded.complete();
      });
      container.read(wikiArticleProvider(article));
      await loaded.future.timeout(const Duration(seconds: 2));

      final WikiArticleState state = container.read(
        wikiArticleProvider(article),
      );
      expect(state.selected?.id, 'rev-2');
      expect(state.resolveBasis, 'contested');
      expect(state.contestedWith?.id, 'rev-1');
      expect(
        state.contestedWith?.content,
        'the account trusted sources also support',
        reason: 'the badge can diff immediately, without another lookup',
      );
      expect(
        state.copyWith(contestedWith: null).contestedWith,
        isNull,
        reason: 'a later non-contested resolution must clear the old rival',
      );
    });

    test('a failed resolveCurrent degrades honestly to newest', () async {
      // resolveCurrent is unmapped on the mock engine, so the query
      // throws — the fail-open contract: newest as the view, and the
      // badge fields empty (an unresolved article has no honest
      // changed-since-read claim).
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.listRevisions': {
            'revisions': <Object?>[
              _revisionJson('rev-old', createdAt: 1770000000),
              _revisionJson('rev-new', createdAt: 1770000100),
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final loaded = Completer<void>();
      container.listen<WikiArticleState>(wikiArticleProvider(article), (
        prev,
        next,
      ) {
        if (!loaded.isCompleted && !next.loading) loaded.complete();
      });
      container.read(wikiArticleProvider(article));
      await loaded.future.timeout(const Duration(seconds: 2));

      final WikiArticleState state = container.read(
        wikiArticleProvider(article),
      );
      expect(state.selected?.id, 'rev-new');
      expect(state.resolveBasis, isEmpty);
      expect(state.changedSinceRead, isFalse);
      expect(state.lastReadRevision, isNull);
    });

    test('a pinned my-version revision wins over the resolution', () async {
      // The pin is the reader's own statement; resolveCurrent is only
      // consulted for readers who never chose — and never even sent.
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.listRevisions': {
            'revisions': <Object?>[
              _revisionJson('rev-1', createdAt: 1770000000),
              _revisionJson('rev-2', createdAt: 1770000100),
            ],
          },
        },
        onSend: (EngineRequest request) {
          if (request.operation == 'resolveCurrent') {
            fail('a pinned reader must not consult wiki.resolveCurrent');
          }
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      await container
          .read(wikiMyVersionProvider.notifier)
          .pin(article, 'rev-1');

      final loaded = Completer<void>();
      container.listen<WikiArticleState>(wikiArticleProvider(article), (
        prev,
        next,
      ) {
        if (!loaded.isCompleted && !next.loading) loaded.complete();
      });
      container.read(wikiArticleProvider(article));
      await loaded.future.timeout(const Duration(seconds: 2));

      expect(
        container.read(wikiArticleProvider(article)).selected?.id,
        'rev-1',
      );
      expect(
        container.read(wikiArticleProvider(article)).resolveBasis,
        isEmpty,
      );
    });
  });

  group('WikiMuteController', () {
    test('refresh finds this article row among all mutes', () async {
      // wiki.mutes lists every muted article; the controller keeps
      // only the row its family key names. A failed read (unmapped op)
      // degrades to both-off — a separate assertion below.
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.mutes': {
            'mutes': <Object?>[
              <String, Object?>{
                'authorPubkey': _otherAuthor,
                'dTag': 'something-else',
                'muteRevisions': true,
                'hideAttachments': false,
              },
              <String, Object?>{
                'authorPubkey': _author,
                'dTag': 'mycology-101',
                'muteRevisions': true,
                'hideAttachments': true,
              },
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final article = WikiArticleRef(
        authorPubkey: _author,
        dTag: 'mycology-101',
      );
      final loaded = Completer<void>();
      container.listen<WikiMuteState>(wikiMuteProvider(article), (prev, next) {
        if (!loaded.isCompleted && !next.loading) loaded.complete();
      });
      container.read(wikiMuteProvider(article));
      await loaded.future.timeout(const Duration(seconds: 2));

      final WikiMuteState state = container.read(wikiMuteProvider(article));
      expect(state.loading, isFalse);
      expect(state.muteRevisions, isTrue);
      expect(state.hideAttachments, isTrue);
    });

    test('refresh with no matching row leaves both switches off', () async {
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.mutes': {
            'mutes': <Object?>[
              <String, Object?>{
                'authorPubkey': _otherAuthor,
                'dTag': 'something-else',
                'muteRevisions': true,
                'hideAttachments': true,
              },
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final article = WikiArticleRef(
        authorPubkey: _author,
        dTag: 'mycology-101',
      );
      final loaded = Completer<void>();
      container.listen<WikiMuteState>(wikiMuteProvider(article), (prev, next) {
        if (!loaded.isCompleted && !next.loading) loaded.complete();
      });
      container.read(wikiMuteProvider(article));
      await loaded.future.timeout(const Duration(seconds: 2));

      final WikiMuteState state = container.read(wikiMuteProvider(article));
      expect(state.loading, isFalse);
      expect(state.muteRevisions, isFalse);
      expect(state.hideAttachments, isFalse);
    });

    test('set writes the whole row, both switches, in one wiki.mute', () async {
      // wiki.mute replaces the whole row — a caller toggling one switch
      // re-sends the other's current value, so the wire always carries
      // both.
      EngineRequest? sent;
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.mutes': {'mutes': <Object?>[]},
        },
        onSend: (EngineRequest request) {
          if (request.operation == 'mute') sent = request;
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final article = WikiArticleRef(
        authorPubkey: _author,
        dTag: 'mycology-101',
      );
      final loaded = Completer<void>();
      container.listen<WikiMuteState>(wikiMuteProvider(article), (prev, next) {
        if (!loaded.isCompleted && !next.loading) loaded.complete();
      });
      container.read(wikiMuteProvider(article));
      await loaded.future.timeout(const Duration(seconds: 2));

      await container
          .read(wikiMuteProvider(article).notifier)
          .set(muteRevisions: true, hideAttachments: false);

      expect(sent, isNotNull, reason: 'wiki.mute was never sent');
      expect(sent!.module, BackendEndpoints.wikiModule);
      expect(sent!.payload['authorPubkey'], _author);
      expect(sent!.payload['dTag'], 'mycology-101');
      expect(sent!.payload['muteRevisions'], isTrue);
      expect(sent!.payload['hideAttachments'], isFalse);
      // The optimistic write sticks after the ack.
      final WikiMuteState state = container.read(wikiMuteProvider(article));
      expect(state.muteRevisions, isTrue);
      expect(state.hideAttachments, isFalse);
    });

    test('a rejected wiki.mute reverts the optimistic switch', () async {
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.mutes': {'mutes': <Object?>[]},
        },
        failures: {
          'wiki.mute': {'message': 'storage closed'},
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final article = WikiArticleRef(
        authorPubkey: _author,
        dTag: 'mycology-101',
      );
      final loaded = Completer<void>();
      container.listen<WikiMuteState>(wikiMuteProvider(article), (prev, next) {
        if (!loaded.isCompleted && !next.loading) loaded.complete();
      });
      container.read(wikiMuteProvider(article));
      await loaded.future.timeout(const Duration(seconds: 2));

      final WikiMuteState before = container.read(wikiMuteProvider(article));
      await expectLater(
        container
            .read(wikiMuteProvider(article).notifier)
            .set(muteRevisions: true, hideAttachments: false),
        throwsA(isA<Exception>()),
      );
      final WikiMuteState after = container.read(wikiMuteProvider(article));
      expect(after.muteRevisions, before.muteRevisions);
      expect(after.hideAttachments, before.hideAttachments);
    });
  });

  group('WikiLibraryController', () {
    test('library maps saved and authored halves', () async {
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.library': {
            'authored': <Object?>[
              <String, Object?>{
                'authorPubkey': _author,
                'dTag': 'mine',
                'savedAt': 1770000000,
                'revision': _revisionJson('rev-1', dTag: 'mine'),
              },
            ],
            'saved': <Object?>[
              <String, Object?>{
                'authorPubkey': _otherAuthor,
                'dTag': 'theirs',
                'savedAt': 1770000001,
                // A saved-but-unfetched article carries no revision.
              },
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final loaded = Completer<void>();
      container.listen<WikiLibraryState>(wikiLibraryProvider, (prev, next) {
        if (!loaded.isCompleted && !next.loading) loaded.complete();
      });
      container.read(wikiLibraryProvider);
      await loaded.future.timeout(const Duration(seconds: 2));

      final state = container.read(wikiLibraryProvider);
      expect(state.authored, hasLength(1));
      expect(state.authored.first.title, 'Mycology 101');
      expect(state.saved, hasLength(1));
      // A saved entry without a fetched revision falls back to the d-tag
      // as its title — never a blank card.
      expect(state.saved.first.title, 'theirs');
    });

    test('save sends the identity pair and refreshes', () async {
      final requests = <EngineRequest>[];
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.library': {'authored': <Object?>[], 'saved': <Object?>[]},
        },
        onSend: requests.add,
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final loaded = Completer<void>();
      container.listen<WikiLibraryState>(wikiLibraryProvider, (prev, next) {
        if (!loaded.isCompleted && !next.loading) loaded.complete();
      });
      container.read(wikiLibraryProvider);
      await loaded.future.timeout(const Duration(seconds: 2));

      await container
          .read(wikiLibraryProvider.notifier)
          .save(_author, 'mycology-101');

      final saveReqs = requests.where(
        (r) => r.module == 'wiki' && r.operation == 'save',
      );
      expect(saveReqs, hasLength(1));
      expect(saveReqs.single.payload['authorPubkey'], _author);
      expect(saveReqs.single.payload['dTag'], 'mycology-101');
      // save() terminates with a refresh, so library is queried again.
      final listReqs = requests.where(
        (r) => r.module == 'wiki' && r.operation == 'library',
      );
      expect(listReqs.length, greaterThanOrEqualTo(2));
    });
  });

    testWidgets('saving survives an unwatched library controller', (tester) async {
      await tester.pumpWidget(const SizedBox.shrink());
      final engine = _DelayedLibrarySaveEngine();
      await engine.initialize();
      addTearDown(engine.shutdown);
      final container = ProviderContainer(
        overrides: <Override>[engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      // The article reader uses ref.read(wikiLibraryProvider.notifier),
      // without watching the Saved tab. A mocked instant engine hides the
      // provider's auto-dispose window; a delayed delivery exposes it.
      final controller = container.read(wikiLibraryProvider.notifier);
      engine.delaySave = true;
      final Future<void> saving = controller.save(_author, 'mycology-101');
      await tester.pump();
      engine.allowSave.complete();
      await saving.timeout(const Duration(seconds: 2));

      expect(controller.state.saved, hasLength(1));
      expect(controller.state.saved.single.authorPubkey, _author);
      expect(controller.state.saved.single.dTag, 'mycology-101');
      expect(controller.state.loading, isFalse);
      await tester.pumpAndSettle();
      container.dispose();
      await tester.pump();
    });

  group('WikiMergeRequestsController', () {
    test('mergeInbox splits into the two directions', () async {
      final entry = <String, Object?>{
        'mergeRequest': <String, Object?>{
          'id': 'mr-1',
          'targetAuthorPubkey': _author,
          'targetDTag': 'mycology-101',
          'baseRevisionId': 'rev-old',
          'proposedRevisionId': 'fork-1',
          'message': 'please take my edit',
          'proposerPubkey': _otherAuthor,
          'createdAt': 1770000000,
        },
        'base': _revisionJson('rev-old'),
        'proposed': _revisionJson(
          'fork-1',
          author: _otherAuthor,
          forkOf: 'rev-old',
        ),
        'verdict': 'pending',
      };
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.mergeInbox': {
            'incoming': <Object?>[entry],
            'outgoing': <Object?>[],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final loadedIncoming = Completer<void>();
      final loadedOutgoing = Completer<void>();
      // Both directions are kept alive for the whole test: autoDispose
      // would tear the controllers down between reads (each read only
      // triggers build; the controller's in-flight refresh then writes
      // state through a disposed Ref).
      final subIncoming = container.listen<List<WikiMergeRequest>>(
        wikiMergeRequestsProvider(WikiMergeDirection.incoming),
        (prev, next) {
          if (!loadedIncoming.isCompleted && next.isNotEmpty) {
            loadedIncoming.complete();
          }
        },
        fireImmediately: true,
      );
      addTearDown(subIncoming.close);
      final subOutgoing = container.listen<List<WikiMergeRequest>>(
        wikiMergeRequestsProvider(WikiMergeDirection.outgoing),
        (prev, next) {
          if (!loadedOutgoing.isCompleted) loadedOutgoing.complete();
        },
        fireImmediately: true,
      );
      addTearDown(subOutgoing.close);
      await loadedIncoming.future.timeout(const Duration(seconds: 2));
      await loadedOutgoing.future.timeout(const Duration(seconds: 2));

      final incoming = container.read(
        wikiMergeRequestsProvider(WikiMergeDirection.incoming),
      );
      expect(incoming, hasLength(1));
      expect(incoming.first.eventId, 'mr-1');
      expect(incoming.first.proposerPub, _otherAuthor);
      expect(incoming.first.targetDTag, 'mycology-101');
      expect(incoming.first.verdict, 'pending');
      expect(incoming.first.baseContent, 'fruiting bodies');
      expect(incoming.first.proposedTitle, 'Mycology 101');

      final outgoing = container.read(
        wikiMergeRequestsProvider(WikiMergeDirection.outgoing),
      );
      expect(outgoing, isEmpty);
    });

    test(
      'loadMore advances only this direction and appends its next page',
      () async {
        Map<String, Object?> entry(String id) => <String, Object?>{
          'mergeRequest': <String, Object?>{
            'id': id,
            'targetAuthorPubkey': _author,
            'targetDTag': 'mycology-101',
            'baseRevisionId': 'rev-old',
            'proposedRevisionId': 'fork-$id',
            'message': id,
            'proposerPubkey': _otherAuthor,
            'createdAt': 1770000000,
          },
          'verdict': 'pending',
        };
        final requests = <EngineRequest>[];
        final responses = <String, Map<String, Object?>>{
          'wiki.mergeInbox': {
            'incoming': <Object?>[entry('mr-1')],
            'outgoing': <Object?>[],
            'incomingHasMore': true,
            'outgoingHasMore': false,
          },
        };
        final engine = MockHyfaeEngine(
          responses: responses,
          onSend: (EngineRequest request) {
            requests.add(request);
            if (request.operation == 'mergeInbox' &&
                request.payload['incomingOffset'] == 1) {
              responses['wiki.mergeInbox'] = {
                'incoming': <Object?>[entry('mr-2')],
                'outgoing': <Object?>[],
                'incomingHasMore': false,
                'outgoingHasMore': false,
              };
            }
          },
        );
        final container = ProviderContainer(
          overrides: [engineProvider.overrideWithValue(engine)],
        );
        addTearDown(container.dispose);
        final sub = container.listen<List<WikiMergeRequest>>(
          wikiMergeRequestsProvider(WikiMergeDirection.incoming),
          (_, __) {},
        );
        addTearDown(sub.close);
        final controller = container.read(
          wikiMergeRequestsProvider(WikiMergeDirection.incoming).notifier,
        );
        for (var i = 0; i < 50 && controller.state.isEmpty; i++) {
          await Future<void>.delayed(const Duration(milliseconds: 10));
        }
        expect(controller.hasMore, isTrue);

        await controller.loadMore();

        expect(controller.state.map((mr) => mr.eventId), <String>[
          'mr-1',
          'mr-2',
        ]);
        expect(controller.hasMore, isFalse);
        final inbox = requests
            .where((r) => r.operation == 'mergeInbox')
            .toList();
        expect(inbox, hasLength(2));
        expect(inbox[0].payload['incomingOffset'], 0);
        expect(inbox[1].payload['incomingOffset'], 1);
        expect(inbox[1].payload['outgoingOffset'], 0);
        expect(inbox[1].payload['limit'], 50);
      },
    );

    test('respond sends respondMerge with verdict and adopt flag', () async {
      final requests = <EngineRequest>[];
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.mergeInbox': {'incoming': <Object?>[], 'outgoing': <Object?>[]},
          'wiki.respondMerge': <String, Object?>{
            'response': <String, Object?>{
              'mergeRequestId': 'mr-1',
              'responderPubkey': _author,
              'verdict': 'accept',
              'createdAt': 1770000000,
            },
            'acceptedRevision': _revisionJson('fork-1', author: _otherAuthor),
            'published': true,
            'adoptionPublished': true,
            'adoptionError': '',
          },
        },
        onSend: requests.add,
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      await container
          .read(wikiMergeRequestsProvider(WikiMergeDirection.incoming).notifier)
          .respond('mr-1', accept: true, adopt: true);

      final respondReqs = requests.where(
        (r) => r.module == 'wiki' && r.operation == 'respondMerge',
      );
      expect(respondReqs, hasLength(1));
      expect(respondReqs.single.payload['mergeRequestId'], 'mr-1');
      expect(respondReqs.single.payload['verdict'], 'accept');
      expect(respondReqs.single.payload['adopt'], isTrue);
    });

    test('a merge notification refreshes both inbox directions', () async {
      // Push delivery (ticket 32): merge.request.received /
      // merge.response.received notifications arrive as 'notification'
      // events on the engine stream; both directions' controllers listen
      // and refresh (a verdict moves a proposal out of outgoing-pending,
      // so even a response-shaped notification matters to both lists).
      final entry = <String, Object?>{
        'id': 'mr-2',
        'proposerPubkey': _otherAuthor,
        'targetAuthorPubkey': _author,
        'targetDTag': 'mycology-101',
        'baseRevisionId': 'rev-old',
        'proposedRevisionId': 'fork-2',
        'status': 'pending',
        'createdAt': 1770000000,
        'base': _revisionJson('rev-old'),
        'proposed': _revisionJson(
          'fork-2',
          author: _otherAuthor,
          forkOf: 'rev-old',
        ),
        'verdict': 'pending',
      };
      // The map is deliberately a growable local: the test flips its
      // mergeInbox entry mid-run (MockHyfaeEngine keeps the reference).
      final responses = <String, Map<String, Object?>>{
        'wiki.mergeInbox': {'incoming': <Object?>[], 'outgoing': <Object?>[]},
      };
      final engine = MockHyfaeEngine(responses: responses);
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final subIncoming = container.listen<List<WikiMergeRequest>>(
        wikiMergeRequestsProvider(WikiMergeDirection.incoming),
        (_, __) {},
      );
      addTearDown(subIncoming.close);
      final subOutgoing = container.listen<List<WikiMergeRequest>>(
        wikiMergeRequestsProvider(WikiMergeDirection.outgoing),
        (_, __) {},
      );
      addTearDown(subOutgoing.close);

      // Wait for the initial (empty) loads before flipping the response.
      await Future<void>.delayed(const Duration(milliseconds: 100));

      engine.emit(
        EngineEvent(
          type: 'notification',
          module: 'wiki',
          operation: 'merge.request.received',
          payload: <String, Object?>{
            'for': _author,
            'payload': <String, Object?>{
              'mergeRequestId': 'mr-2',
              'proposerPubkey': _otherAuthor,
              'targetDTag': 'mycology-101',
            },
          },
        ),
      );

      // The notification-triggered refresh re-queries mergeInbox; flip
      // the mock's answer so this second call returns the entry.
      responses['wiki.mergeInbox'] = {
        'incoming': <Object?>[entry],
        'outgoing': <Object?>[],
      };

      var delivered = false;
      for (var i = 0; i < 50; i++) {
        await Future<void>.delayed(const Duration(milliseconds: 10));
        if (container
            .read(wikiMergeRequestsProvider(WikiMergeDirection.incoming))
            .isNotEmpty) {
          delivered = true;
          break;
        }
      }
      expect(
        delivered,
        isTrue,
        reason:
            'merge.request.received notification should have refreshed the inbox',
      );
    });
  });

  group('WikiEditController', () {
    test('submitEdit fork routes to wiki.fork with sourceRevisionId', () async {
      final requests = <EngineRequest>[];
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.fork': <String, Object?>{
            'revision': _revisionJson('fork-9', forkOf: 'rev-old'),
            'published': true,
          },
        },
        onSend: requests.add,
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      await container
          .read(wikiEditProvider.notifier)
          .submitEdit(
            markdown: 'my take',
            title: 'Mycology 101',
            dTag: 'mycology-101',
            forkOf: 'rev-old',
          );

      final forkReqs = requests.where(
        (r) => r.module == 'wiki' && r.operation == 'fork',
      );
      expect(forkReqs, hasLength(1));
      expect(forkReqs.single.payload['sourceRevisionId'], 'rev-old');
      expect(forkReqs.single.payload['dTag'], 'mycology-101');
      expect(forkReqs.single.payload['content'], 'my take');
      expect(
        requests.where((r) => r.operation == 'publish'),
        isEmpty,
        reason: 'a fork must not double-publish',
      );
    });

    test('submitEdit ships the editor\'s tags on publish and fork', () async {
      // Whatever the chips show is what the wire ships — including on a
      // fork, where the explicit list replaces the backend's nil-inherits
      // branch (the prefill is what preserves the source's tags).
      final requests = <EngineRequest>[];
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.fork': <String, Object?>{
            'revision': _revisionJson('fork-9', forkOf: 'rev-old'),
            'published': true,
          },
        },
        onSend: requests.add,
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      await container
          .read(wikiEditProvider.notifier)
          .submitEdit(
            markdown: 'my take',
            title: 'Mycology 101',
            dTag: 'mycology-101',
            forkOf: 'rev-old',
            tags: const <String>['fungi', 'biology'],
          );

      final forkReq = requests
          .where((r) => r.module == 'wiki' && r.operation == 'fork')
          .single;
      expect(forkReq.payload['tags'], const <String>['fungi', 'biology']);
    });

    test(
      'submitFromPost publishes and attaches the revision back to the post',
      () async {
        final requests = <EngineRequest>[];
        final engine = MockHyfaeEngine(
          responses: {
            'wiki.publish': <String, Object?>{
              'revision': _revisionJson('rev-7'),
              'published': true,
            },
            'post.attachContext': <String, Object?>{'attached': true},
          },
          onSend: requests.add,
        );
        final container = ProviderContainer(
          overrides: [engineProvider.overrideWithValue(engine)],
        );
        addTearDown(container.dispose);

        await container
            .read(wikiEditProvider.notifier)
            .submitFromPost(
              postId: 'post-1',
              title: 'Mycology 101',
              markdown: 'escalated body',
              tags: const <String>['fungi'],
            );

        final publishReqs = requests.where(
          (r) => r.module == 'wiki' && r.operation == 'publish',
        );
        expect(publishReqs, hasLength(1));
        expect(publishReqs.single.payload['title'], 'Mycology 101');
        expect(
          publishReqs.single.payload['tags'],
          const <String>['fungi'],
          reason: 'the post-bound publish path carries the editor\'s tags',
        );

        final attachReqs = requests.where(
          (r) => r.module == 'post' && r.operation == 'attachContext',
        );
        expect(attachReqs, hasLength(1));
        expect(attachReqs.single.payload['postId'], 'post-1');
        expect(attachReqs.single.payload['revisionId'], 'rev-7');
        expect(attachReqs.single.payload['dTag'], 'mycology-101');
      },
    );

    test('proposeMerge sends the full lineage', () async {
      final requests = <EngineRequest>[];
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.proposeMerge': <String, Object?>{
            'mergeRequest': <String, Object?>{
              'id': 'mr-2',
              'targetAuthorPubkey': _otherAuthor,
              'targetDTag': 'mycology-101',
              'baseRevisionId': 'rev-old',
              'proposedRevisionId': 'fork-1',
              'message': 'take a look',
              'proposerPubkey': _author,
              'createdAt': 1770000000,
            },
            'published': true,
          },
        },
        onSend: requests.add,
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      await container
          .read(wikiEditProvider.notifier)
          .proposeMerge(
            targetAuthorPub: _otherAuthor,
            targetDTag: 'mycology-101',
            baseRevisionId: 'rev-old',
            proposedRevisionId: 'fork-1',
            message: 'take a look',
          );

      final proposeReqs = requests.where(
        (r) => r.module == 'wiki' && r.operation == 'proposeMerge',
      );
      expect(proposeReqs, hasLength(1));
      expect(proposeReqs.single.payload['targetAuthorPubkey'], _otherAuthor);
      expect(proposeReqs.single.payload['baseRevisionId'], 'rev-old');
      expect(proposeReqs.single.payload['proposedRevisionId'], 'fork-1');
    });
  });

  group('WikiDagController', () {
    test('dag maps nodes with embedded revisions and edges', () async {
      final article = WikiArticleRef(
        authorPubkey: _author,
        dTag: 'mycology-101',
      );
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.dag': {
            'nodes': <Object?>[
              <String, Object?>{
                'revision': _revisionJson('rev-1'),
                // Backend shape: DagNode.WotScore is GetScore's [0,1]
                // trust, stretched onto the 0-5 star scale (0.5 trust
                // reads 2.5 stars, not a red 0.5).
                'wotScore': 0.5,
                'endorseCount': 3,
                'debunkCount': 1,
              },
              <String, Object?>{
                'revision': _revisionJson(
                  'fork-1',
                  author: _otherAuthor,
                  forkOf: 'rev-1',
                ),
                'wotScore': 0,
                'endorseCount': 0,
                'debunkCount': 0,
              },
            ],
            'edges': <Object?>[
              <String, Object?>{
                'from': 'rev-1',
                'to': 'fork-1',
                'kind': 'fork',
              },
              <String, Object?>{
                'from': 'rev-ghost',
                'to': 'rev-1',
                'kind': 'fork',
              },
            ],
            // The resolutions overlay (fact-checks ticket 09, kind 8822):
            // who honors which revision, most recently resolved first on
            // the wire.
            'resolutions': <Object?>[
              <String, Object?>{
                'resolverPubkey': _author,
                'revisionId': 'rev-1',
                'resolvedAt': '2026-01-02T00:00:00Z',
              },
              <String, Object?>{
                'resolverPubkey': _otherAuthor,
                'revisionId': 'rev-1',
                'resolvedAt': '2026-01-01T00:00:00Z',
              },
              <String, Object?>{
                'resolverPubkey': _otherAuthor,
                'revisionId': 'rev-unfetched',
                'resolvedAt': '2026-01-01T00:00:00Z',
              },
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final loaded = Completer<void>();
      container.listen<WikiDagState>(wikiDagProvider(article), (prev, next) {
        if (!loaded.isCompleted && !next.loading) loaded.complete();
      });
      container.read(wikiDagProvider(article));
      await loaded.future.timeout(const Duration(seconds: 2));

      final state = container.read(wikiDagProvider(article));
      expect(state.nodes, hasLength(2));
      expect(state.nodes.first.eventId, 'rev-1');
      expect(state.nodes.first.endorseCount, 3);
      expect(state.nodes.first.debunkCount, 1);
      expect(
        state.nodes.first.wotScore,
        2.5,
        reason: 'GetScore 0.5 normalizes to 2.5 on the star scale',
      );
      expect(state.edges, hasLength(2));
      // Ghost nodes: an edge endpoint this node has no revision for.
      expect(state.ghostEventIds, <String>{'rev-ghost'});
      // The resolutions overlay: two viewers honor rev-1 (the wire's
      // most-recent-first order preserved), and a resolution for a
      // revision this node doesn't hold still lists — the ghost-node
      // contract.
      expect(state.resolutions, hasLength(3));
      expect(state.resolversOf('rev-1'), hasLength(2));
      expect(
        state.resolversOf('rev-1').first.resolverPubkey,
        _author,
        reason: 'most recently resolved first, the wire order',
      );
      expect(state.resolversOf('fork-1'), isEmpty);
      expect(state.resolutions.last.revisionId, 'rev-unfetched');
    });

    test(
      'loadMore uses independent source offsets and deduplicates rows',
      () async {
        final article = WikiArticleRef(
          authorPubkey: _author,
          dTag: 'mycology-101',
        );
        Map<String, Object?> node(
          String id, {
          String forkOf = '',
          int createdAt = 1770000000,
        }) => <String, Object?>{
          'revision': _revisionJson(id, forkOf: forkOf, createdAt: createdAt),
          'wotScore': 0,
          'endorseCount': 0,
          'debunkCount': 0,
        };
        Map<String, Object?> resolution(String pubkey, String revisionId) =>
            <String, Object?>{
              'resolverPubkey': pubkey,
              'revisionId': revisionId,
              'resolvedAt': '2026-01-02T00:00:00Z',
            };
        final requests = <EngineRequest>[];
        final responses = <String, Map<String, Object?>>{
          'wiki.dag': {
            'nodes': <Object?>[node('rev-1'), node('fork-1', forkOf: 'rev-1')],
            'edges': <Object?>[
              <String, Object?>{
                'from': 'rev-1',
                'to': 'fork-1',
                'kind': 'fork',
              },
            ],
            'resolutions': <Object?>[resolution(_author, 'rev-1')],
            'revisionCount': 1,
            'forkCount': 1,
            'hasMoreRevisions': true,
            'hasMoreForks': true,
            'hasMoreResolutions': true,
          },
        };
        final engine = MockHyfaeEngine(
          responses: responses,
          onSend: (EngineRequest request) {
            requests.add(request);
            if (request.operation == 'dag' &&
                request.payload['revisionOffset'] == 1) {
              responses['wiki.dag'] = {
                // fork-1 is deliberately repeated by the backend: source offsets
                // count source rows, not the number of newly appended DAG nodes.
                'nodes': <Object?>[
                  node('rev-old', createdAt: 1769999999),
                  node('fork-1', forkOf: 'rev-1'),
                  node('fork-2', forkOf: 'rev-old'),
                ],
                'edges': <Object?>[
                  <String, Object?>{
                    'from': 'rev-1',
                    'to': 'fork-1',
                    'kind': 'fork',
                  },
                  <String, Object?>{
                    'from': 'rev-old',
                    'to': 'fork-2',
                    'kind': 'fork',
                  },
                ],
                'resolutions': <Object?>[
                  resolution(_author, 'rev-1'),
                  resolution(_otherAuthor, 'rev-old'),
                ],
                'revisionCount': 1,
                'forkCount': 2,
                'hasMoreRevisions': false,
                'hasMoreForks': false,
                'hasMoreResolutions': false,
              };
            }
          },
        );
        final container = ProviderContainer(
          overrides: [engineProvider.overrideWithValue(engine)],
        );
        addTearDown(container.dispose);
        final sub = container.listen<WikiDagState>(
          wikiDagProvider(article),
          (_, __) {},
        );
        addTearDown(sub.close);
        final controller = container.read(wikiDagProvider(article).notifier);
        for (var i = 0; i < 50 && controller.state.loading; i++) {
          await Future<void>.delayed(const Duration(milliseconds: 10));
        }
        expect(controller.state.hasMore, isTrue);

        await controller.loadMore();

        final state = controller.state;
        expect(state.nodes.map((n) => n.eventId), <String>[
          'rev-1',
          'fork-1',
          'rev-old',
          'fork-2',
        ]);
        expect(state.edges, hasLength(2));
        expect(state.resolutions, hasLength(2));
        expect(state.hasMore, isFalse);
        expect(state.revisionOffset, 2);
        expect(state.forkOffset, 3);
        expect(state.resolutionOffset, 3);
        final dag = requests.where((r) => r.operation == 'dag').toList();
        expect(dag, hasLength(2));
        expect(dag[1].payload['revisionOffset'], 1);
        expect(dag[1].payload['forkOffset'], 1);
        expect(dag[1].payload['resolutionOffset'], 1);
      },
    );
  });

  group('WikiBacklinksController', () {
    test('backlinks maps fork and wikilink rows', () async {
      final article = WikiArticleRef(
        authorPubkey: _author,
        dTag: 'mycology-101',
      );
      final engine = MockHyfaeEngine(
        responses: {
          'wiki.backlinks': {
            'backlinks': <Object?>[
              <String, Object?>{
                'authorPubkey': _otherAuthor,
                'dTag': 'related',
                'title': 'A related article',
                'kind': 'wikilink',
              },
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final loaded = Completer<void>();
      container.listen<List<WikiBacklink>>(wikiBacklinksProvider(article), (
        prev,
        next,
      ) {
        if (!loaded.isCompleted && next.isNotEmpty) loaded.complete();
      });
      container.read(wikiBacklinksProvider(article));
      await loaded.future.timeout(const Duration(seconds: 2));

      final backlinks = container.read(wikiBacklinksProvider(article));
      expect(backlinks, hasLength(1));
      expect(backlinks.first.kind, 'wikilink');
      expect(backlinks.first.title, 'A related article');
    });
  });

  group('postWikiContextProvider', () {
    test('getContext maps ContextEntry rows into WikiBlocks', () async {
      final engine = MockHyfaeEngine(
        responses: {
          'post.getContext': {
            'contexts': <Object?>[
              <String, Object?>{
                'context': <String, Object?>{
                  'postId': 'post-1',
                  'attacherPubkey': _author,
                  'authorPubkey': _author,
                  'dTag': 'mycology-101',
                  'revisionId': 'rev-1',
                  'attachedAt': 1770000000,
                  'revision': _revisionJson('rev-1'),
                },
                // Backend shape: ContextEntry.WotScore is GetScore's
                // [0,1] trust, stretched onto the 0-5 star scale.
                'wotScore': 0.8,
              },
            ],
          },
        },
      );
      final container = ProviderContainer(
        overrides: [engineProvider.overrideWithValue(engine)],
      );
      addTearDown(container.dispose);

      final List<WikiBlock> blocks = await container.read(
        postWikiContextProvider('post-1').future,
      );
      expect(blocks, hasLength(1));
      expect(
        blocks.first.id,
        'rev-1',
        reason: 'context cards key on the pinned revision id',
      );
      expect(blocks.first.content, 'fruiting bodies');
      expect(
        blocks.first.wotScore,
        4.0,
        reason: 'GetScore 0.8 normalizes to 4.0 on the star scale',
      );
    });
  });
}
