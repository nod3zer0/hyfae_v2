import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/serializers/post_serializer.dart';

/// kind-0-profiles ticket 03, frontend: the wire's author name/avatar
/// (network.Note.Author.Node.Name/AvatarURL, filled by the backend's
/// attachEngagement from the nodes table) must survive the serializer
/// into [Post.author] — and an author with no ingested metadata
/// falls back to the short npub spelling, never the old fabricated
/// 8-hex stub that made every user "short of their npub".
void main() {
  const String namedPubkey =
      '3bf0c63fcb93463407af97a5e5ee64fa883d107ef9e558472c4eb9aaaefa459d';
  const String unnamedPubkey =
      'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

  Post wirePost({
    required String pubkey,
    String? name,
    String? avatarUrl,
  }) {
    return PostSerializer.fromEngagement(
      <String, Object?>{
        'ID': 'post-1',
        'Content': 'a post',
        'Author': <String, Object?>{
          'Node': <String, Object?>{
            'Pubkey': pubkey,
            if (name != null) 'Name': name,
            if (avatarUrl != null) 'AvatarURL': avatarUrl,
          },
        },
        'Timestamp': '2026-01-01T00:00:00Z',
      },
      const <String, Object?>{},
    );
  }

  test('the serializer carries the author name and avatar from the wire',
      () {
    final Post post = wirePost(
      pubkey: namedPubkey,
      name: 'Alice',
      avatarUrl: 'https://example.com/a.png',
    );
    expect(post.author.nickname, 'Alice');
    expect(post.author.avatarUrl, 'https://example.com/a.png');
  });

  test('an author without metadata falls back to the short npub, never hex',
      () {
    final Post post = wirePost(pubkey: unnamedPubkey);
    // The short npub form, not the old 'a4311d4f' 8-hex stub.
    expect(post.author.nickname, isNot(unnamedPubkey.substring(0, 8)));
    expect(post.author.nickname, startsWith('npub1'));
    expect(post.author.nickname, contains('…'));
    expect(post.author.avatarUrl, isNull);
  });

  test('empty-string metadata reads as absent (the null shape)', () {
    final Post post = wirePost(pubkey: unnamedPubkey, name: '', avatarUrl: '');
    expect(post.author.nickname, isNot(''));
    expect(post.author.nickname, startsWith('npub1'));
    expect(post.author.avatarUrl, isNull);
  });
}
