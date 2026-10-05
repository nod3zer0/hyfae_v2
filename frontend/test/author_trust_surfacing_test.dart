import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/twitter/feed_filter_provider.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/serializers/post_serializer.dart';

/// trust-surfacing ticket 01, frontend: the wire's per-tag author
/// trust (PostWithEngagement.AuthorTrust, the viewer's trust in the
/// post's author per tag) must survive the serializer into
/// [Post.authorTrustPerTag], and be absent — never zero — when the
/// backend omitted it. (Since main-functions ticket 04 the axis is a
/// backend composition param — the BoD share — so the frontend-side
/// ranking assertion moved to the backend's feed-builder suite.)
void main() {
  Post postWithEngagement(Map<String, Object?> engagement) {
    return PostSerializer.fromEngagement(
      <String, Object?>{
        'ID': 'post-1',
        'Content': 'a post',
        'Author': <String, Object?>{
          'Node': <String, Object?>{'Pubkey': 'b' * 64},
        },
        'Timestamp': '2026-01-01T00:00:00Z',
        'Tags': <String>['golang', 'nostr'],
      },
      engagement,
    );
  }

  test('the serializer carries authorTrust per tag through to the model',
      () {
    final Post post = postWithEngagement(<String, Object?>{
      'authorTrust': <String, Object?>{'golang': 0.8, 'nostr': 0.4},
    });
    expect(post.authorTrustPerTag['golang'], 0.8);
    expect(post.authorTrustPerTag['nostr'], 0.4);
  });

  test('an omitted authorTrust reads as an empty map, never fake zeros', () {
    final Post post = postWithEngagement(<String, Object?>{});
    expect(post.authorTrustPerTag, isEmpty);
  });

  test('a neutral filter sends no rank overrides - the backend defaults compose',
      () {
    // Ticket 04: neutral is the default composition, not "unranked" —
    // the provider omits the rank block entirely, so the backend
    // composes with its own defaults (floor 0.4, BoD 0.3, even
    // split, window 30).
    expect(FeedFilter.neutral.toRankParams(), isEmpty);
  });

  test('dial positions map onto the backend rank params', () {
    // Ticket 04's answer 4, the re-meaning: quality -> floor,
    // agreement -> split, trust -> BoD share, recency -> window.
    const FeedFilter dials = FeedFilter(
      quality: 0.7,
      agreement: 0.8,
      trust: 0.6,
      recency: 0.5,
    );
    expect(dials.toRankParams(), <String, Object?>{
      'qualityFloor': 0.7,
      'bodShare': 0.6,
      'agreeSplit': 0.8,
      'window': 30, // recency 0.5 * 60
    });
  });
}
