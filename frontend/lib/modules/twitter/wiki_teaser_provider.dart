import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../shared/engine_provider.dart';
import '../../shared/engine/engine_helper.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../../src/core/modules/active_modules_provider.dart';
import '../wiki/wiki_providers.dart';

/// Wiki-article teasers interleaved into the home feed (ui-rework ticket
/// 03: the feed's cards are content-generic, not twitter-only).
///
/// Source is `wiki.trending` — the same op the wiki Discover tab renders —
/// with per-article newest dedupe, matching WikiDiscoverController's
/// parsing. A separate provider from wikiTrendingProvider so feed
/// refreshes and Discover-tab refreshes never clobber each other's state.
class WikiTeaserState {
  const WikiTeaserState({
    this.articles = const <WikiArticleSummary>[],
    this.loading = false,
  });

  final List<WikiArticleSummary> articles;
  final bool loading;

  WikiTeaserState copyWith({
    List<WikiArticleSummary>? articles,
    bool? loading,
  }) {
    return WikiTeaserState(
      articles: articles ?? this.articles,
      loading: loading ?? this.loading,
    );
  }
}

final wikiTeaserProvider =
    NotifierProvider<WikiTeaserController, WikiTeaserState>(
      WikiTeaserController.new,
    );

class WikiTeaserController extends Notifier<WikiTeaserState> {
  @override
  WikiTeaserState build() {
    // The backend retired wiki/community by default; a disabled module must
    // not receive a guaranteed unknown-module query on every feed build.
    if (!ref.watch(moduleVisibilityProvider).factChecksAvailable) {
      return const WikiTeaserState();
    }
    unawaited(refresh());
    return const WikiTeaserState(loading: true);
  }

  Future<void> refresh() async {
    final Future<Map<String, Object?>> pending = EngineHelper.sendQuery(
      engine: ref.read(engineProvider),
      module: BackendEndpoints.wikiModule,
      operation: BackendEndpoints.wikiTrending,
      payload: const <String, Object?>{'limit': 5},
    );
    // See wiki_providers.dart's WikiDiscoverController: state only after
    // the await (never a synchronous write from build()).
    try {
      final Map<String, Object?> payload = await pending;
      final Object? items = payload['articles'];
      final List<WikiArticleSummary> parsed = items is List
          ? items
                .whereType<Map>()
                .map((Map item) {
                  return WikiArticleSummary.fromWire(
                    item.cast<String, Object?>(),
                  );
                })
                .toList(growable: false)
          : const <WikiArticleSummary>[];
      state = state.copyWith(
        articles: _newestPerArticle(parsed),
        loading: false,
      );
    } on Exception {
      // Teasers are a secondary rail: a failure leaves the feed intact
      // rather than erroring the whole home screen.
      state = state.copyWith(loading: false);
    }
  }
}

/// wiki.trending returns whole revisions newest-first; several revisions
/// of one article can appear — keep each article's newest (first seen).
List<WikiArticleSummary> _newestPerArticle(List<WikiArticleSummary> articles) {
  final Map<String, WikiArticleSummary> newest = <String, WikiArticleSummary>{};
  for (final WikiArticleSummary a in articles) {
    newest.putIfAbsent('${a.authorPubkey}/${a.dTag}', () => a);
  }
  return newest.values.toList(growable: false);
}
