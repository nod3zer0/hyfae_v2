import '../../shared/models/post.dart';
import '../../shared/models/local_event.dart';
import 'hidden_feed_summary.dart';

enum ShelfAskPhase { idle, waiting, coalesced, arrived, noResult, failed }

class ShelfRetrievalState {
  const ShelfRetrievalState({
    this.phase = ShelfAskPhase.idle,
    this.hasMore = false,
    this.nextCursor,
  });

  final ShelfAskPhase phase;
  final bool hasMore;
  final Map<String, Object?>? nextCursor;
}

class FeedState {
  const FeedState({
    this.posts = const <Post>[],
    this.events = const <LocalEvent>[],
    this.loading = false,
    this.hidden = const HiddenFeedSummary(),
    this.shelf = const ShelfRetrievalState(),
    this.pageHasMore = false,
    this.pageCursor,
    this.sparseLocality = const <String>[],
  });

  final List<Post> posts;
  final List<LocalEvent> events;
  final bool loading;
  final HiddenFeedSummary hidden;
  final ShelfRetrievalState shelf;

  /// The wire's `hasMore` from the last page read: another held page
  /// exists in this feed's scope, and [pageCursor] is its lower bound —
  /// the scroll-to-bottom load-more's contract (the feed could not
  /// scroll past its first page even when the node held a hundred
  /// posts, the reported pagination dead-end). False when the read
  /// carried no cursor contract at all (older engines, the composed
  /// Rank path), which routes the scroll gesture to the network ask it
  /// always was.
  final bool pageHasMore;
  final Map<String, Object?>? pageCursor;
  final List<String> sparseLocality;

  FeedState copyWith({
    List<Post>? posts,
    List<LocalEvent>? events,
    bool? loading,
    HiddenFeedSummary? hidden,
    ShelfRetrievalState? shelf,
    bool? pageHasMore,
    Map<String, Object?>? pageCursor,
    List<String>? sparseLocality,
  }) {
    return FeedState(
      posts: posts ?? this.posts,
      events: events ?? this.events,
      loading: loading ?? this.loading,
      hidden: hidden ?? this.hidden,
      shelf: shelf ?? this.shelf,
      pageHasMore: pageHasMore ?? this.pageHasMore,
      pageCursor: pageCursor ?? this.pageCursor,
      sparseLocality: sparseLocality ?? this.sparseLocality,
    );
  }
}

/// The cache-first feed seam (the live report: "first use cached posts
/// from database, then append new ones as they go — not wait with an
/// empty feed"): every controller's last read lands here, and a
/// rebuild (invalidate, re-entry, refresh) SEEDS from it instead of
/// rendering an empty page while the read flies. Keyed by the feed's
/// identity; the read still runs — the cache answers "what was held",
/// the wire answers "what is new".
final Map<String, FeedState> feedPageCache = <String, FeedState>{};
