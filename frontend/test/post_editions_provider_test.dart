// i18n ticket 06: the Post model's editionRoot decode (scope 1) — the
// feed's grouping key arrives as a flat engagement sibling on every
// feed row whose post has editions, and must stay null for payloads
// that carry none (post.get/comment.list rows, pre-ticket backends).
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/models/serializers/post_serializer.dart';

Map<String, Object?> _feedRow({String? editionRoot}) {
  return <String, Object?>{
    'note': <String, Object?>{
      'ID': 'some-post',
      'Content': 'hello',
      'Author': <String, Object?>{
        'Node': <String, Object?>{'Pubkey': 'authorpk'},
      },
      'Timestamp': '2026-01-01T00:00:00Z',
      // network.Note's one lowercase wire key (json:"lang") — the
      // serializer fixture must match the real wire shape, not Go casing.
      'lang': 'cs',
    },
    'repostCount': 0,
    'repostedBySelf': false,
    'numRaters': 0,
    'avgQuality': 0,
    'avgAgreement': 0,
    if (editionRoot != null) 'editionRoot': editionRoot,
  };
}

void main() {
  test('a feed row carrying editionRoot decodes it onto the Post', () {
    final post = PostSerializer.fromJson(_feedRow(editionRoot: 'orig-id'));
    expect(post.editionRoot, 'orig-id');
    expect(post.lang, 'cs');
  });

  test('a row without editionRoot decodes null, never an empty string',
      () {
    final post = PostSerializer.fromJson(_feedRow());
    expect(post.editionRoot, isNull);
  });

  test('an empty-string editionRoot decodes null (omitempty-shaped '
      'backends and hand-built fixtures)', () {
    final post = PostSerializer.fromJson(_feedRow(editionRoot: ''));
    expect(post.editionRoot, isNull);
  });

  test('copyWith carries editionRoot', () {
    final post = PostSerializer.fromJson(_feedRow(editionRoot: 'orig-id'));
    expect(post.copyWith(content: 'changed').editionRoot, 'orig-id');
    expect(
      post.copyWith(editionRoot: 'other-root').editionRoot,
      'other-root',
    );
  });
}
