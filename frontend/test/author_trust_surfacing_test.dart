import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/twitter/feed_filter_provider.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/serializers/post_serializer.dart';

/// trust-surfacing ticket 01, frontend: the wire's per-tag author
/// trust (PostWithEngagement.AuthorTrust, the viewer's trust in the
/// post's author per tag) must survive the serializer into
/// [Post.authorTrustPerTag], drive the feed filter's trust axis, and
/// be absent — never zero — when the backend omitted it.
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

  test('the trust axis ranks the mean of the post tags the viewer rated',
      () {
    final FeedFilter filter =
        FeedFilter(trust: 1.0, quality: 0.5, agreement: 0.5, recency: 0.5);
    final DateTime now = DateTime.utc(2026, 6);

    // Two posts by the same author: one carries trust under its tags
    // (golang 0.8, nostr 0.4 -> mean 0.6), the other none.
    final Post trusted = postWithEngagement(<String, Object?>{
      'authorTrust': <String, Object?>{'golang': 0.8, 'nostr': 0.4},
    });
    final Post unrated = postWithEngagement(<String, Object?>{});

    expect(filter.score(trusted, now), greaterThan(filter.score(unrated, now)));
    // And a neutral filter scores both zero — the axis is off.
    expect(FeedFilter.neutral.score(trusted, now), 0);
  });
}
