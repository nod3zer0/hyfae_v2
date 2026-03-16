import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/models/wiki_version.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';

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
    return const <WikiArticleSummary>[
      WikiArticleSummary(
        id: 'dummy-wiki-1',
        title: 'Getting started with Hyfae trust model',
        wotScore: 4.7,
      ),
      WikiArticleSummary(
        id: 'dummy-wiki-2',
        title: 'How WoT ratings affect feed ranking',
        wotScore: 4.3,
      ),
      WikiArticleSummary(
        id: 'dummy-wiki-3',
        title: 'Moderation guidelines for community spaces',
        wotScore: 3.9,
      ),
    ];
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
  int _requestId = 0;

  @override
  bool build() => false;

  Future<void> submitEdit({
    required String articleId,
    required String markdown,
    int? rating,
  }) async {
    state = true;
    try {
      await ref
          .read(engineProvider)
          .send(
            EngineRequest(
              requestId: ++_requestId,
              module: 'wiki',
              operation: BackendEndpoints.wikiArticleEdit,
              type: EngineOperationType.command,
              payload: <String, Object?>{
                'articleId': articleId,
                'markdown': markdown,
                if (rating != null) 'wotRating': rating,
              },
            ),
          );
    } finally {
      state = false;
    }
  }
}

final wikiVersionsProvider =
    NotifierProvider.autoDispose<WikiVersionController, List<WikiVersion>>(
      WikiVersionController.new,
    );

class WikiVersionController extends Notifier<List<WikiVersion>> {
  StreamSubscription<EngineEvent>? _subscription;
  int _requestId = 0;

  @override
  List<WikiVersion> build() {
    _subscription = ref.read(engineProvider).events.listen(_onEvent);
    ref.onDispose(() => _subscription?.cancel());
    return [];
  }

  Future<void> fetchVersions(String dTag) async {
    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: ++_requestId,
        module: 'wiki',
        operation: BackendEndpoints.wikiGetVersions,
        type: EngineOperationType.query,
        payload: {'dTag': dTag},
      ),
    );
    // Fallback stub while backend isn't implemented
    if (state.isEmpty) {
      state = [
        WikiVersion(
          authorPub: 'pub1',
          authorNickname: 'Alice',
          dTag: dTag,
          content: 'Alternate content 1',
          wotScore: 4.5,
          createdAt: DateTime.now(),
          sections: [],
        ),
        WikiVersion(
          authorPub: 'pub2',
          authorNickname: 'Bob',
          dTag: dTag,
          content: 'Alternate content 2',
          wotScore: 2.1,
          createdAt: DateTime.now(),
          sections: [],
        ),
      ];
    }
  }

  void _onEvent(EngineEvent event) {
    if (event.module != 'wiki' || event.operation != BackendEndpoints.wikiGetVersions || event.type != 'result') {
      return;
    }
    final Object? items = event.payload['items'];
    if (items is! List) return;
    state = items.whereType<Map>().map((Map item) {
      final Map<String, Object?> m = item.cast<String, Object?>();
      return WikiVersion(
        authorPub: m['authorPub']?.toString() ?? '',
        authorNickname: m['authorNickname']?.toString() ?? 'anon',
        dTag: m['dTag']?.toString() ?? '',
        content: m['content']?.toString() ?? '',
        wotScore: _asDouble(m['wotScore']) ?? 3.0,
        createdAt: DateTime.tryParse(m['createdAt']?.toString() ?? '') ?? DateTime.now(),
        sections: const [],
      );
    }).toList(growable: false);
  }

  Future<void> acceptVersion(String authorPub, String dTag, int score) async {
    await ref.read(engineProvider).send(
      EngineRequest(
        requestId: ++_requestId,
        module: 'wiki',
        operation: BackendEndpoints.wikiAcceptVersion,
        type: EngineOperationType.command,
        payload: {
          'authorPub': authorPub,
          'dTag': dTag,
          'score': score,
        },
      ),
    );
  }

  double? _asDouble(Object? value) {
    if (value is double) return value;
    if (value is int) return value.toDouble();
    if (value is String) return double.tryParse(value);
    return null;
  }
}
