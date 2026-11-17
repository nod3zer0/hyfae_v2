// i18n ticket 07, seam 3 + automatic recognition: the understood-languages
// feed filter judges a post by its effective language — the author's
// declared label when one exists, otherwise the on-device detection. A
// group the reader understands no member of loses every member; a body
// the detector cannot judge confidently passes (a guess never hides
// content); an empty preference passes everything (the filter never
// engages unbidden).
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/edition_display.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';

const Profile _author = Profile(pubkey: 'authorpk', nickname: 'author');

Post _post(String id, String? lang, {String? content}) {
  return Post(
    id: id,
    author: _author,
    content: content ?? 'content of $id',
    timestamp: DateTime.fromMillisecondsSinceEpoch(100000),
    lang: lang,
  );
}

void main() {
  group('filterByUnderstoodLanguages (seam 3: the pass)', () {
    test('an all-unknown group loses every member (no card)', () {
      final List<Post> posts = <Post>[
        _post('de-a', 'de'),
        _post('de-b', 'de'),
        _post('cs-a', 'cs'),
      ];
      final List<Post> kept = filterByUnderstoodLanguages(posts, const <String>[
        'cs',
      ]);
      expect(kept.map((Post p) => p.id), <String>['cs-a']);
    });

    test('a mixed group keeps its understood members (groupEditions '
        'still collapses them)', () {
      final List<Post> posts = <Post>[
        _post('orig', 'cs'),
        _post('en-ed', 'en'),
        _post('de-ed', 'de'),
      ];
      final List<Post> kept = filterByUnderstoodLanguages(posts, const <String>[
        'cs',
        'en',
      ]);
      // Both understood members survive the filter; the collapse to
      // one card is groupEditions' job over the filtered list.
      expect(kept.map((Post p) => p.id), <String>['orig', 'en-ed']);
    });

    test('the match is primary-subtag, case-insensitive (cs reads cs-CZ)', () {
      final List<Post> posts = <Post>[_post('pt', 'pt-BR')];
      expect(
        filterByUnderstoodLanguages(posts, const <String>['pt']).length,
        1,
      );
      expect(
        filterByUnderstoodLanguages(posts, const <String>['CS']).length,
        0,
      );
    });

    test('an undeclared readable body is judged by detection', () {
      final List<Post> posts = <Post>[
        _post(
          'en-plain',
          null,
          content: 'This is a long enough English sentence to recognize.',
        ),
        _post(
          'cs-plain',
          null,
          content: 'Toto je dostatečně dlouhá česká věta na rozpoznání jazyka.',
        ),
      ];
      expect(
        filterByUnderstoodLanguages(posts, const <String>[
          'cs',
        ]).map((Post p) => p.id),
        <String>['cs-plain'],
      );
    });

    test('an undeclared ambiguous body passes — a guess never hides it', () {
      final List<Post> posts = <Post>[
        _post('ok', null, content: 'ok'),
        _post('numbers', null, content: '1234567890 😀🔥'),
      ];
      expect(
        filterByUnderstoodLanguages(posts, const <String>['cs']).length,
        2,
      );
    });

    test('an empty preference passes everything (no filter engaged)', () {
      final List<Post> posts = <Post>[
        _post('de', 'de'),
        _post('cs', 'cs'),
        _post('plain', null),
      ];
      expect(filterByUnderstoodLanguages(posts, const <String>[]).length, 3);
    });
  });
}
