// The post serializer's language wire key: network.Note is Go-cased on
// the wire EXCEPT its two tagged fields — json:"lang" and
// json:"anchor" — so a payload shaped exactly as the backend emits it
// carries a lowercase "lang". The serializer used to read "Lang" (the
// Go field name), which made every post's declared language decode as
// null: the understood-languages filter never engaged, the language
// chip never rendered, and translations displayed as originals — all
// downstream of Post.lang being always-null. This pins the real wire
// key, and that a backend-shaped payload without the key stays null
// (omitempty, the honest unspecified).
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/models/serializers/post_serializer.dart';

Map<String, Object?> _wireRow({String? lang}) {
  return <String, Object?>{
    'note': <String, Object?>{
      'ID': 'some-post',
      'Content': 'hello',
      // Exactly the key the Go side's json tag emits — lowercase,
      // unlike the note's other Go-cased keys.
      if (lang != null) 'lang': lang,
      'Author': <String, Object?>{
        'Node': <String, Object?>{'Pubkey': 'authorpk'},
      },
      'Timestamp': '2026-01-01T00:00:00Z',
    },
    'repostCount': 0,
    'repostedBySelf': false,
    'numRaters': 0,
    'avgQuality': 0,
    'avgAgreement': 0,
  };
}

void main() {
  test('a backend-shaped payload decodes its lowercase lang key',
      () {
    final post = PostSerializer.fromJson(_wireRow(lang: 'cs'));
    expect(post.lang, 'cs');
  });

  test('a payload without the key decodes null (the honest unspecified)',
      () {
    final post = PostSerializer.fromJson(_wireRow());
    expect(post.lang, isNull);
  });
}
