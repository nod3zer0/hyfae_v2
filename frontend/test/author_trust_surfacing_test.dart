import 'package:flutter_test/flutter_test.dart';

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
}
