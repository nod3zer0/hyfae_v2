// The unified search screen (user-search ticket 01,
// main-functions-readiness): one surface over every searchable
// domain, replacing the feed app bar's wiki-only search route.
//
// Scope chips pick what to search (People / Posts / Tags / Articles). The
// query runs the search module's one op against the local store. An explicit
// network action passes the shared public-request consent gate, then publishes
// name wants for people and content wants for post/article scopes through the
// existing Have->fetch handshake. Peer answers arrive asynchronously and are
// partial: the request-sent copy and local refresh action say exactly that.
//
// People rows reuse the profile screen's follow-button pattern
// (optimistic follow via followsProvider) so a found stranger is
// followable right from the results list — finding a user was the
// core loop's missing front door.
import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../l10n/generated/app_localizations.dart';
import '../../shared/engine/engine_helper.dart';
import '../../shared/engine_provider.dart';
import '../../shared/providers/backfill_status_provider.dart';
import '../../shared/providers/aliases_provider.dart';
import '../../shared/providers/standing_requests_provider.dart';
import '../../shared/widgets/standing_search_query_row.dart';
import '../../shared/theme/app_theme.dart';
import '../../shared/utils/npub.dart' as npub;
import '../../shared/widgets/avatar_widget.dart';
import '../../shared/widgets/copyable_error_text.dart';
import '../../shared/widgets/network_ask_consent.dart';
import '../../shared/widgets/wot_score_badge.dart';
import '../../src/core/contracts/backend_contracts.dart';
import '../../src/core/contracts/backend_endpoints.dart';
import '../profile/network_provider.dart';
import '../profile/profile_screen.dart';
import '../profile/profile_service.dart';
import '../feed/feed_screen.dart';
import '../feed/post_screen.dart';
import '../events/event_details_screen.dart';

/// One people-section row: everything needed to render avatar + name
/// + npub + a follow button.
@immutable
class PersonHit {
  const PersonHit({
    required this.pubkey,
    required this.name,
    required this.avatarUrl,
    this.mutuals,
    this.vouches,
    this.trust,
  });

  factory PersonHit.fromWire(Map<String, Object?> m) {
    final Object? trust = m['trust'];
    return PersonHit(
      pubkey: m['pubkey']?.toString() ?? '',
      name: m['name']?.toString() ?? '',
      avatarUrl: m['avatarUrl']?.toString() ?? '',
      // Optional trust context (friend-suggest trust ticket): present
      // only when the backend carries a follow graph / vouch store;
      // null keeps the old flat render.
      mutuals: (m['mutuals'] as num?)?.toInt(),
      vouches: (m['vouches'] as num?)?.toInt(),
      trust: trust is num ? trust.toDouble() : null,
    );
  }

  final String pubkey;
  final String name;
  final String avatarUrl;
  final int? mutuals;
  final int? vouches;
  final double? trust;
}

/// One tags-section row: the tag and its held-post count.
@immutable
class TagHit {
  const TagHit({
    required this.tag,
    required this.count,
    this.members = const <String>[],
    this.displayTag,
  });

  factory TagHit.fromWire(Map<String, Object?> m) => TagHit(
    tag: m['tag']?.toString() ?? '',
    count: (m['count'] as num?)?.toInt() ?? 0,
    members:
        (m['members'] as List?)?.whereType<String>().toList(growable: false) ??
        const <String>[],
    displayTag: m['displayTag'] as String?,
  );

  final String tag;
  final int count;
  final List<String> members;
  final String? displayTag;

  List<String> get exactMembers => members.isEmpty ? <String>[tag] : members;
}

/// One posts-section row from the content FTS index. Opening the full thread
/// needs only the id; the other fields make the result readable in place.
@immutable
class PostHit {
  const PostHit({
    required this.id,
    required this.authorPubkey,
    required this.content,
    required this.tags,
    required this.createdAt,
    this.kind = 1,
    this.title = '',
    this.location = '',
    this.start = 0,
    this.end = 0,
    this.boostedBy = const <String>[],
    this.boostedAt = 0,
    this.urls = const <String>[],
  });

  factory PostHit.fromWire(Map<String, Object?> m) => PostHit(
    id: m['id']?.toString() ?? '',
    kind: (m['kind'] as num?)?.toInt() ?? 1,
    authorPubkey: m['authorPubkey']?.toString() ?? '',
    content: m['content']?.toString() ?? '',
    title: m['title']?.toString() ?? '',
    location: m['location']?.toString() ?? '',
    start: (m['start'] as num?)?.toInt() ?? 0,
    end: (m['end'] as num?)?.toInt() ?? 0,
    boostedBy:
        (m['boostedBy'] as List?)?.whereType<String>().toList(
          growable: false,
        ) ??
        const <String>[],
    boostedAt: (m['boostedAt'] as num?)?.toInt() ?? 0,
    tags:
        (m['tags'] as List?)?.whereType<String>().toList(growable: false) ??
        const <String>[],
    // Link objects (the objects feature): the hit's r tags, so the
    // row carries the same doorway the feed cards do.
    urls:
        (m['urls'] as List?)?.whereType<String>().toList(growable: false) ??
        const <String>[],
    createdAt: (m['createdAt'] as num?)?.toInt() ?? 0,
  );

  final String id;
  final int kind;
  final String authorPubkey;
  final String content;
  final String title;
  final String location;
  final int start;
  final int end;
  final List<String> boostedBy;
  final int boostedAt;
  final List<String> tags;
  final List<String> urls;
  final int createdAt;
}

/// The one query's result state, mirroring the backend's response
/// sections. Sections not requested come back empty, never missing.
@immutable
class SearchResults {
  const SearchResults({
    this.people = const <PersonHit>[],
    this.tags = const <TagHit>[],
    this.posts = const <PostHit>[],
    this.scopes = const <SearchScope>{
      SearchScope.people,
      SearchScope.posts,
      SearchScope.tags,
    },
    this.loading = false,
    this.networkAsked = false,
    this.error,
  });

  final List<PersonHit> people;
  final List<TagHit> tags;
  final List<PostHit> posts;

  /// The current query was published, not answered. Peers ingest matches
  /// asynchronously; [networkAsked] therefore powers a request-sent message
  /// and a local refresh button, never a fabricated result or pending claim
  /// from the backend.
  final bool networkAsked;

  /// The chip selection the results ran under — mutable state owned
  /// by the controller (toggling a chip re-runs the query), carried
  /// on the results so the chips survive result transitions.
  final Set<SearchScope> scopes;
  final bool loading;
  final String? error;

  bool get isEmpty => people.isEmpty && tags.isEmpty && posts.isEmpty;

  SearchResults withNetworkAsked() => SearchResults(
    people: people,
    tags: tags,
    posts: posts,
    scopes: scopes,
    loading: loading,
    networkAsked: true,
    error: error,
  );
}

/// The scopes the screen offers, in chip order. The strings are the
/// backend's scope names — the query op passes them through.
enum SearchScope { people, posts, tags }

/// The search state: the last query's results plus the chip
/// selection. A Notifier (not a FutureProvider) because the query is
/// debounced from the text field and the scope set mutates without
/// losing the current results.
class SearchController extends Notifier<SearchResults> {
  SearchController();

  Timer? _debounce;
  String _lastQuery = '';
  String? _lastNetworkQuery;
  StreamSubscription<EngineEvent>? _profileEvents;

  /// The full-npub short-circuit's navigation hook: set by the screen
  /// (a Notifier has no BuildContext), called with the decoded hex
  /// when a query IS a key — the ticket's decision that a pasted npub
  /// resolves to the profile.fetch flow instead of a name search.
  void Function(String hexPubkey)? onKeyResolved;

  @override
  SearchResults build() {
    _profileEvents = ref.read(engineProvider).events.listen(_onProfileEvent);
    ref.onDispose(() {
      _debounce?.cancel();
      _profileEvents?.cancel();
    });
    return const SearchResults();
  }

  /// A network-asked people query refreshes itself when the fetched
  /// kind-0s land: the backend's profile.updated event is the arrival
  /// evidence, so the user does not have to know that "Refresh local
  /// results" exists. Content search stays explicitly refreshed for now;
  /// its arrival path has no equivalent per-query event yet.
  void _onProfileEvent(EngineEvent event) {
    if (event.type != 'notification' || event.module != 'profile') return;
    final Object? raw = event.payload['payload'];
    if (raw is! Map || raw['type']?.toString() != 'profile.updated') return;
    if (_lastQuery.isEmpty || _lastNetworkQuery != _lastQuery) return;
    final SearchResults current = state;
    if (!current.networkAsked || !current.scopes.contains(SearchScope.people)) {
      return;
    }
    run(_lastQuery);
  }

  /// Debounced entry point from the text field: each keystroke
  /// postpones the query; only a pause (300 ms) runs it.
  void onQueryChanged(String query) {
    _debounce?.cancel();
    _debounce = Timer(const Duration(milliseconds: 300), () {
      run(query);
    });
  }

  /// Cancels a pending debounce (the screen's teardown: a pending
  /// timer would fire run() into a disposed screen).
  void cancelDebounce() {
    _debounce?.cancel();
  }

  /// Toggles one scope chip and re-runs the last query under the new
  /// selection — the chips are an active control, not a dead state
  /// (ui-ux Principle 2): flipping one changes what the next query
  /// asks for.
  void toggleScope(SearchScope scope) {
    // The default scope set is a const (unmodifiable); rebuild it
    // mutable before the first toggle so remove/add work.
    final Set<SearchScope> next = <SearchScope>{...state.scopes};
    next.contains(scope) ? next.remove(scope) : next.add(scope);
    state = SearchResults(scopes: next);
    // A search with no scopes at all asks for nothing: treat it as
    // the null shape rather than an all-empty round trip.
    if (_lastQuery.trim().isEmpty || next.isEmpty) {
      return;
    }
    run(_lastQuery);
  }

  /// Runs the query as-is (the initial submit and the debounce both
  /// land here). An empty query is the null shape: cleared results,
  /// no backend round trip. A full npub (or 64-char hex) short-circuits
  /// the search entirely — the ticket's decision: the key IS the
  /// answer, so the resolved hex goes straight to profile.fetch and
  /// the screen navigates to that profile, the same flow the follow
  /// dialog's npub paste already uses.
  Future<void> run(String query, {bool askNetwork = false}) async {
    final String trimmed = query.trim();
    _lastQuery = trimmed;
    if (trimmed.isEmpty) {
      state = SearchResults();
      return;
    }
    final String? resolvedKey = npub.normalizePubkey(trimmed);
    final bool isFullKey =
        resolvedKey != null &&
        (trimmed.startsWith('npub1') || trimmed.length == 64);
    if (isFullKey && onKeyResolved != null) {
      state = const SearchResults();
      onKeyResolved!(resolvedKey);
      return;
    }
    state = SearchResults(
      scopes: state.scopes,
      loading: true,
      networkAsked: _lastNetworkQuery == trimmed && state.networkAsked,
    );
    try {
      final Map<String, Object?> payload = await ref
          .read(engineProvider)
          .query(
            module: BackendEndpoints.searchModule,
            operation: BackendEndpoints.searchQuery,
            // A full-text walk over the OPFS store is a real await on the
            // browser tier (the same restore-window congestion ticket 09
            // recorded for the storage.* reads): the 4s default died here
            // with a cached TimeoutException, the screen's only state —
            // "Search failed" over a store that answers fine seconds later.
            // retries re-issues the idempotent read; the askNetwork leg
            // below has its own bounded wait and must not be re-issued by
            // this retry (the second ask would re-publish the want).
            timeout: const Duration(seconds: 20),
            retries: 2,
            payload: <String, Object?>{
              'query': trimmed,
              'scopes': <String>[
                for (final SearchScope s in state.scopes) s.name,
              ],
              'limit': 40,
              if (askNetwork) 'askNetwork': true,
            },
          );
      List<T> section<T>(
        String key,
        T Function(Map<String, Object?>) fromWire,
      ) {
        final Object? raw = payload[key];
        if (raw is! List) return <T>[];
        return raw
            .whereType<Map>()
            .map((Map m) => fromWire(m.cast<String, Object?>()))
            .toList(growable: false);
      }

      state = SearchResults(
        people: section<PersonHit>('people', PersonHit.fromWire),
        tags: section<TagHit>('tags', TagHit.fromWire),
        posts: section<PostHit>('posts', PostHit.fromWire),
        scopes: state.scopes,
        networkAsked: _lastNetworkQuery == trimmed && state.networkAsked,
      );
    } on Exception catch (e) {
      state = SearchResults(scopes: state.scopes, error: e.toString());
    }
  }

  /// Publishes only what the selected scopes support: post/article content
  /// wants ride search.query, while people keep the existing name-search want.
  /// The response contains the results held NOW, not a network-complete answer;
  /// ingested matches appear on a later local refresh.
  Future<bool> askNetwork(String query) async {
    final String trimmed = query.trim();
    final Set<SearchScope> scopes = state.scopes;
    final bool content =
        scopes.contains(SearchScope.posts) || scopes.contains(SearchScope.tags);
    final bool people = scopes.contains(SearchScope.people);
    if (trimmed.isEmpty || (!content && !people)) return false;

    await run(trimmed, askNetwork: content);
    if (state.error != null) return false;
    if (people) {
      final WantlistBroadcaster broadcaster = WantlistBroadcaster(
        ref.read(engineProvider),
      );
      final String queryId = await broadcaster.nameSearch(trimmed);
      ref.read(backfillStatusProvider.notifier).markStarted(queryId);
    }
    _lastNetworkQuery = trimmed;
    state = state.withNetworkAsked();
    return true;
  }
}

final searchProvider = NotifierProvider<SearchController, SearchResults>(
  SearchController.new,
);

/// The screen: a search field, scope chips, and the sectioned results.
class SearchScreen extends ConsumerStatefulWidget {
  const SearchScreen({super.key});

  @override
  ConsumerState<SearchScreen> createState() => _SearchScreenState();
}

class _SearchScreenState extends ConsumerState<SearchScreen> {
  final TextEditingController _textController = TextEditingController();

  /// Saved at initState (ref is unsafe in dispose): the controller whose
  /// navigation hook we set, so teardown can clear it.
  late final SearchController _searchController;

  @override
  void initState() {
    super.initState();
    _searchController = ref.read(searchProvider.notifier);
    // The full-npub short-circuit: a query that IS a key resolves to
    // its hex and pushes that author's profile (fetching their kind-0
    // through the same profile.fetch path the follow dialog uses),
    // never a name search — the key is the answer.
    _searchController.onKeyResolved = (String hexPubkey) {
      ProfileService.fetchMissing(
        engine: ref.read(engineProvider),
        pubkeys: <String>[hexPubkey],
      );
      if (mounted) {
        Navigator.of(context).push(
          MaterialPageRoute<void>(
            builder: (_) => ProfileScreen(authorPubkey: hexPubkey),
          ),
        );
      }
    };
  }

  @override
  void dispose() {
    _searchController.onKeyResolved = null;
    // A keystroke's debounce pending at teardown would fire run() into
    // a disposed screen; the controller's own onDispose only runs when
    // the provider is dropped, which outlives this screen.
    _searchController.cancelDebounce();
    _textController.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final SearchResults results = ref.watch(searchProvider);
    final String rawQuery = _textController.text;
    final AppLocalizations l10n = AppLocalizations.of(context);

    return Scaffold(
      backgroundColor: HyfaeColors.bg,
      appBar: AppBar(
        backgroundColor: HyfaeColors.bg,
        title: Text(l10n.searchTitle),
      ),
      body: Column(
        children: <Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 0),
            child: TextField(
              controller: _textController,
              autofocus: true,
              textInputAction: TextInputAction.search,
              onSubmitted: (String q) =>
                  ref.read(searchProvider.notifier).run(q),
              onChanged: (String q) =>
                  ref.read(searchProvider.notifier).onQueryChanged(q),
              style: const TextStyle(color: HyfaeColors.text),
              decoration: InputDecoration(
                hintText: l10n.searchFieldHint,
                hintStyle: const TextStyle(color: HyfaeColors.textMuted),
                prefixIcon: const Icon(
                  Icons.search,
                  color: HyfaeColors.textMuted,
                ),
                suffixIcon: rawQuery.isEmpty
                    ? null
                    : IconButton(
                        icon: const Icon(
                          Icons.close,
                          color: HyfaeColors.textMuted,
                          size: 18,
                        ),
                        onPressed: () {
                          _textController.clear();
                          ref.read(searchProvider.notifier).run('');
                        },
                      ),
                filled: true,
                fillColor: HyfaeColors.card,
                border: OutlineInputBorder(
                  borderRadius: BorderRadius.circular(12),
                  borderSide: BorderSide.none,
                ),
              ),
            ),
          ),
          Padding(
            padding: const EdgeInsets.symmetric(horizontal: 12, vertical: 4),
            child: Row(
              children: <Widget>[
                for (final SearchScope scope in SearchScope.values)
                  Padding(
                    padding: const EdgeInsets.only(right: 4),
                    child: FilterChip(
                      label: Text(_scopeLabel(scope, l10n)),
                      selected: results.scopes.contains(scope),
                      // The chip is an active control (ui-ux Principle
                      // 2): toggling re-runs the last query scoped to
                      // the new selection.
                      onSelected: (bool on) =>
                          ref.read(searchProvider.notifier).toggleScope(scope),
                      selectedColor: HyfaeColors.accent,
                      backgroundColor: HyfaeColors.card,
                      labelStyle: TextStyle(
                        color: results.scopes.contains(scope)
                            ? Colors.white
                            : HyfaeColors.textMuted,
                      ),
                      checkmarkColor: Colors.white,
                      showCheckmark: false,
                    ),
                  ),
              ],
            ),
          ),
          Expanded(child: _buildBody(results, rawQuery)),
        ],
      ),
    );
  }

  String _scopeLabel(SearchScope scope, AppLocalizations l10n) =>
      switch (scope) {
        SearchScope.people => l10n.searchScopePeople,
        SearchScope.posts => l10n.searchScopePosts,
        SearchScope.tags => l10n.searchScopeTags,
      };

  Widget _buildBody(SearchResults results, String rawQuery) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    if (results.loading) {
      return const Center(
        child: CircularProgressIndicator(color: HyfaeColors.accent),
      );
    }
    if (results.error != null) {
      return Center(
        child: Padding(
          padding: const EdgeInsets.all(24),
          child: Text(
            l10n.searchFailed(results.error!),
            style: const TextStyle(color: HyfaeColors.textMuted),
            textAlign: TextAlign.center,
          ),
        ),
      );
    }
    if (results.isEmpty) {
      if (rawQuery.trim().isEmpty) {
        return Center(
          child: Text(
            l10n.searchEmptyHint,
            style: const TextStyle(color: HyfaeColors.textMuted),
          ),
        );
      }
      // The cold-store honesty row: nothing local matched, and the
      // network ask is one tap away — finding reachable people, not
      // all people. The standing section rides here too: an ask you
      // already have standing for this query is the FIRST thing the
      // empty state should say, not a ListView only a local hit can
      // reach.
      return ListView(
        children: <Widget>[
          _StandingQueriesSection(liveQuery: rawQuery),
          Center(
            child: Column(
              mainAxisSize: MainAxisSize.min,
              children: <Widget>[
                Text(
                  l10n.searchNothingFound,
                  style: const TextStyle(color: HyfaeColors.textMuted),
                ),
                const SizedBox(height: 8),
                if (results.scopes.any(_supportsNetworkAsk))
                  _networkControls(results),
              ],
            ),
          ),
        ],
      );
    }
    return ListView(
      children: <Widget>[
        // The standing queries' visible half (the owner's ask: they live
        // in the search, not buried in settings). Renders above the
        // results so an ask is never lost below the fold; empty = no
        // chrome at all. Filtered to the live query — a standing want
        // for an unrelated search renders on the requests screen, not
        // as apparent results here.
        _StandingQueriesSection(liveQuery: rawQuery),
        if (results.scopes.any(_supportsNetworkAsk)) _networkControls(results),
        if (results.people.isNotEmpty)
          _section(
            l10n.searchScopePeople,
            results.people.map(_personTile).toList(),
          ),
        if (results.posts.isNotEmpty)
          _section(
            l10n.searchScopePosts,
            results.posts.map(_postTile).toList(),
          ),
        if (results.tags.isNotEmpty)
          _section(l10n.searchScopeTags, results.tags.map(_tagTile).toList()),
      ],
    );
  }

  static bool _supportsNetworkAsk(SearchScope scope) =>
      scope != SearchScope.tags;

  Future<void> _askNetwork() async {
    final String query = _textController.text.trim();
    if (query.isEmpty) return;
    if (!await confirmNetworkAsk(
          context,
          ref,
          action: NetworkAskAction.search,
        ) ||
        !mounted) {
      return;
    }
    final bool sent = await ref.read(searchProvider.notifier).askNetwork(query);
    if (!sent || !mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(
        content: Text(
          AppLocalizations.of(context).searchAskingPeers,
          style: const TextStyle(color: HyfaeColors.accent),
        ),
      ),
    );
  }

  Widget _networkControls(SearchResults results) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 12, 16, 4),
      child: Column(
        children: <Widget>[
          if (results.networkAsked)
            Padding(
              padding: const EdgeInsets.only(bottom: 4),
              child: Text(
                l10n.searchAskingPeers,
                style: const TextStyle(color: HyfaeColors.textDim),
                textAlign: TextAlign.center,
              ),
            ),
          Wrap(
            alignment: WrapAlignment.center,
            spacing: 8,
            children: <Widget>[
              if (results.networkAsked)
                TextButton.icon(
                  onPressed: () => ref
                      .read(searchProvider.notifier)
                      .run(_textController.text),
                  icon: const Icon(Icons.refresh, size: 16),
                  label: Text(l10n.searchNetworkRefresh),
                ),
              TextButton.icon(
                icon: const Icon(
                  Icons.public,
                  size: 16,
                  color: HyfaeColors.accent,
                ),
                label: Text(
                  l10n.searchAskNetwork,
                  style: const TextStyle(color: HyfaeColors.accent),
                ),
                onPressed: _askNetwork,
              ),
            ],
          ),
        ],
      ),
    );
  }

  Widget _section(String title, List<Widget> children) {
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 16, 16, 4),
          child: Text(
            title.toUpperCase(),
            style: const TextStyle(
              color: HyfaeColors.textMuted,
              fontSize: 12,
              fontWeight: FontWeight.w600,
              letterSpacing: 1,
            ),
          ),
        ),
        ...children,
      ],
    );
  }

  Widget _personTile(PersonHit hit) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    return ListTile(
      // The literal 'U' — one letter for every person in the result list —
      // stood beside a title line that holds the actual name two lines below.
      // A person with no stored name gets the "no identity here" glyph rather
      // than the first letter of their public key: a key is not a name.
      leading: AvatarWidget(
        url: hit.avatarUrl.isNotEmpty ? hit.avatarUrl : null,
        radius: 20,
        name: hit.name.isNotEmpty ? hit.name : null,
      ),
      title: Text(
        hit.name.isNotEmpty ? hit.name : npub.shortPubkey(hit.pubkey),
        style: const TextStyle(
          color: HyfaeColors.text,
          fontWeight: FontWeight.w500,
        ),
      ),
      subtitle: Text(
        <String>[
          npub.shortPubkey(hit.pubkey),
          // Trust context (friend-suggest trust ticket): only when the
          // backend enriched the hit — an un-enriched engine keeps the
          // flat render.
          if (hit.mutuals case final int m when m > 0)
            l10n.personSearchMutuals(m),
          if (hit.vouches case final int v when v > 0)
            l10n.personSearchVouches(v),
        ].join(' · '),
        style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
      ),
      trailing: Row(
        mainAxisSize: MainAxisSize.min,
        children: <Widget>[
          if (hit.trust != null) ...<Widget>[
            WotScoreBadge(score: hit.trust),
            const SizedBox(width: HyfaeTokens.space2),
          ],
          _SearchFollowButton(pubkey: hit.pubkey),
        ],
      ),
      onTap: () => Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => ProfileScreen(authorPubkey: hit.pubkey),
        ),
      ),
    );
  }

  Widget _postTile(PostHit hit) {
    final bool isEvent = hit.kind == 31923;
    return ListTile(
      leading: Icon(
        hit.boostedBy.isNotEmpty
            ? Icons.repeat
            : isEvent
            ? Icons.event_outlined
            : Icons.chat_bubble_outline,
        color: HyfaeColors.accent,
        size: 20,
      ),
      title: Text(
        hit.title.isNotEmpty ? hit.title : hit.content,
        maxLines: 6,
        overflow: TextOverflow.ellipsis,
        style: const TextStyle(color: HyfaeColors.text),
      ),
      subtitle: Text(
        <String>[
          if (hit.boostedBy.isNotEmpty)
            '↻ ${npub.shortPubkey(hit.boostedBy.first)}',
          if (hit.title.isNotEmpty && hit.content.isNotEmpty) hit.content,
          npub.shortPubkey(hit.authorPubkey),
          if (hit.location.isNotEmpty) hit.location,
          for (final String tag in hit.tags) '#$tag',
          // The hit's link objects (the objects feature): the hosts
          // the search matched, one doorway line the row's tap then
          // honors.
          for (final String link in hit.urls.take(2))
            Uri.tryParse(link)?.host ?? link,
        ].join(' · '),
        style: HyfaeText.caption.copyWith(color: HyfaeColors.textMuted),
      ),
      onTap: () => Navigator.of(context).push(
        MaterialPageRoute<void>(
          builder: (_) => isEvent
              ? EventDetailsScreen(eventId: hit.id)
              : PostScreen(postId: hit.id),
        ),
      ),
    );
  }

  Widget _tagTile(TagHit hit) {
    final AppLocalizations l10n = AppLocalizations.of(context);
    final List<String> members = hit.exactMembers;
    void openFeed() => Navigator.of(context).push(
      MaterialPageRoute<void>(builder: (_) => FeedScreen(initialTag: hit.tag)),
    );
    final Widget title = Text(
      compactAliasLabel(members, displayTag: hit.displayTag),
      style: const TextStyle(
        color: HyfaeColors.text,
        fontWeight: FontWeight.w500,
      ),
    );
    final Widget subtitle = Text(
      l10n.searchHeldPosts(hit.count),
      style: const TextStyle(color: HyfaeColors.textMuted, fontSize: 12),
    );
    if (members.length > 1 || hit.displayTag?.isNotEmpty == true) {
      return ExpansionTile(
        leading: const Icon(Icons.link, color: HyfaeColors.accent, size: 20),
        title: InkWell(onTap: openFeed, child: title),
        subtitle: subtitle,
        children: <Widget>[
          for (final String member in members)
            ListTile(
              dense: true,
              title: Text('#$member', style: HyfaeText.bodySmall),
              trailing: const Icon(Icons.arrow_forward, size: 16),
              onTap: openFeed,
            ),
        ],
      );
    }
    return ListTile(
      leading: const Icon(Icons.tag, color: HyfaeColors.accent, size: 20),
      title: title,
      subtitle: subtitle,
      // A tag feed slice opens the literal anchor; the backend expands its
      // accepted group while preserving the query's other filters.
      onTap: openFeed,
    );
  }
}

/// The people row's follow button — the profile screen's
/// _FollowAuthorButton pattern (optimistic flip via followsProvider,
/// rollback + notification on failure) sized for a list tile.
class _SearchFollowButton extends ConsumerWidget {
  const _SearchFollowButton({required this.pubkey});

  final String pubkey;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<List<String>> followsAsync = ref.watch(followsProvider);
    final bool following = followsAsync.maybeWhen(
      data: (List<String> f) => f.contains(pubkey),
      orElse: () => false,
    );
    final AppLocalizations l10n = AppLocalizations.of(context);
    return TextButton(
      onPressed: () async {
        try {
          final FollowsController controller = ref.read(
            followsProvider.notifier,
          );
          if (following) {
            await controller.unfollow(pubkey);
          } else {
            await controller.follow(pubkey);
          }
        } catch (e) {
          // The controller already rolled the optimistic state back
          // and filed the notification-center row; the snackbar is
          // the transient half.
          if (context.mounted) {
            ScaffoldMessenger.of(context).showSnackBar(
              SnackBar(
                content: CopyableErrorText(
                  l10n.searchFollowFailed(e.toString()),
                ),
                backgroundColor: HyfaeColors.card,
              ),
            );
          }
        }
      },
      style: TextButton.styleFrom(
        backgroundColor: following ? HyfaeColors.card : HyfaeColors.accent,
        foregroundColor: following ? HyfaeColors.accent : Colors.white,
        padding: const EdgeInsets.symmetric(horizontal: 14),
        minimumSize: const Size(0, 32),
        shape: RoundedRectangleBorder(borderRadius: BorderRadius.circular(16)),
      ),
      child: Text(
        following ? l10n.searchFollowing : l10n.commonFollow,
        style: const TextStyle(fontSize: 12, fontWeight: FontWeight.w600),
      ),
    );
  }
}

/// The search screen's own view of the standing queries (the owner's
/// ask: they belong in the search, not buried in settings). One watch of
/// the same provider the requests screen reads, rendered through the
/// shared row widget; empty is invisible — no section chrome for a
/// viewer with nothing standing, and a fresh query's ask appears here on
/// the next refresh the provider's poll delivers.
///
/// The owner's second correction (2026-12-09, "see what's waiting, what's
/// answered from whom with what"): the section lists EVERY live want, not
/// only the ones matching the typed text — a standing ask the reader
/// forgot about is exactly the thing this section exists to surface, and
/// hiding it because a different query is in the field is the burial the
/// section was built against. The row whose query matches the live text
/// is marked, so the answer to "is MY ask standing" is still one glance;
/// a row for an unrelated ask renders unmarked with its own query text
/// saying what it is. Each row keeps the full shared shape: responders
/// (short npubs), the gathered count, the expandable samples with their
/// authors, and the cancel.
class _StandingQueriesSection extends ConsumerWidget {
  const _StandingQueriesSection({required this.liveQuery});

  final String liveQuery;

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final AsyncValue<StandingRequestsSnapshot> snapshotAsync = ref.watch(
      standingRequestsProvider,
    );
    final List<SearchStandingEntry> rows = snapshotAsync
        .maybeWhen(
          data: (StandingRequestsSnapshot snapshot) => snapshot.searchWants,
          orElse: () => const <SearchStandingEntry>[],
        )
        .toList(growable: false);
    if (rows.isEmpty) return const SizedBox.shrink();
    final AppLocalizations l10n = AppLocalizations.of(context);
    // The live text marks the row the reader is asking about right now:
    // the substring match either way, so "oyster" typed with "oyster
    // pins" standing finds it (the same rule the one-query filter used).
    final String needle = liveQuery.trim().toLowerCase();
    bool isCurrent(SearchStandingEntry entry) {
      final String q = entry.query?.trim().toLowerCase() ?? '';
      return q.isNotEmpty && (needle.contains(q) || q.contains(needle));
    }

    // The current query's rows first, the rest after — newest ask first
    // within each group is the ledger's own publishedAt order inverted.
    final List<SearchStandingEntry> current =
        rows.where(isCurrent).toList(growable: false)
          ..sort((a, b) => b.publishedAt.compareTo(a.publishedAt));
    final List<SearchStandingEntry> others =
        rows.where((entry) => !isCurrent(entry)).toList(growable: false)
          ..sort((a, b) => b.publishedAt.compareTo(a.publishedAt));
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: <Widget>[
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 16, 16, 4),
          child: Text(
            l10n.searchStandingQueriesTitle.toUpperCase(),
            style: const TextStyle(
              color: HyfaeColors.textMuted,
              fontSize: 12,
              fontWeight: FontWeight.w600,
              letterSpacing: 1,
            ),
          ),
        ),
        for (final SearchStandingEntry entry in current)
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 0, 16, 0),
            child: StandingSearchQueryRow(entry: entry),
          ),
        if (others.isNotEmpty) ...<Widget>[
          Padding(
            padding: const EdgeInsets.fromLTRB(16, 8, 16, 4),
            child: Text(
              l10n.searchStandingQueriesOtherTitle,
              style: const TextStyle(
                color: HyfaeColors.textMuted,
                fontSize: 11,
                fontWeight: FontWeight.w600,
              ),
            ),
          ),
          for (final SearchStandingEntry entry in others)
            Padding(
              padding: const EdgeInsets.fromLTRB(16, 0, 16, 0),
              child: StandingSearchQueryRow(entry: entry),
            ),
        ],
      ],
    );
  }
}
