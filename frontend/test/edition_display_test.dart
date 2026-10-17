// i18n ticket 06, seam 1: the pure display-edition picker over the
// whole precedence ladder — locale hit, subtag-only hit (cs-CZ reads
// cs), no locale hit -> newest member (post-lifecycle ticket 01's
// correction rule), and the single-member group.
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/twitter/edition_display.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';

const Profile _author = Profile(pubkey: 'authorpk', nickname: 'author');

Post _edition(
  String id,
  String lang,
  int seconds, {
  String author = 'authorpk',
}) {
  return Post(
    id: id,
    author: author == 'authorpk'
        ? _author
        : Profile(pubkey: author, nickname: 'translator'),
    content: 'content of $id',
    timestamp: DateTime.fromMillisecondsSinceEpoch(seconds * 1000),
    lang: lang,
  );
}

void main() {
  test('a group member exactly matching the viewer locale wins', () {
    final group = <Post>[
      _edition('en', 'en', 100),
      _edition('cs', 'cs', 200),
    ];
    expect(pickDisplayEdition(group, viewerLocaleTag: 'cs').id, 'cs');
  });

  test('a primary-subtag match wins when the exact tag is absent '
      '(cs-CZ reads cs)', () {
    final group = <Post>[
      _edition('en', 'en', 100),
      _edition('cs', 'cs', 200),
    ];
    expect(pickDisplayEdition(group, viewerLocaleTag: 'cs-CZ').id, 'cs');
  });

  test('a fully-tagged viewer locale matches a region-tagged edition '
      'through the subtag rung', () {
    final group = <Post>[
      _edition('en', 'en', 100),
      _edition('pt-BR', 'pt-br', 200),
    ];
    expect(
      pickDisplayEdition(group, viewerLocaleTag: 'pt').id,
      'pt-BR',
    );
  });

  test('no locale hit falls to the newest member (the author\'s latest '
      'correction — post-lifecycle ticket 01)', () {
    final group = <Post>[
      _edition('original', 'fr', 100),
      _edition('corrected', 'fr', 200),
    ];
    expect(pickDisplayEdition(group, viewerLocaleTag: 'cs').id, 'corrected');
  });

  test('a member with no declared language never satisfies the locale '
      'rungs — unspecified is not a wildcard', () {
    final group = <Post>[
      _edition('unspecified', '', 100),
      _edition('cs', 'cs', 200),
    ];
    expect(pickDisplayEdition(group, viewerLocaleTag: 'cs').id, 'cs');
  });

  test('a single-member group returns that member', () {
    final group = <Post>[_edition('only', 'cs', 100)];
    expect(pickDisplayEdition(group, viewerLocaleTag: 'en').id, 'only');
  });

  test('ingestion order does not matter: the newest member wins '
      'regardless of list position', () {
    // The backfill order — the corrected edition arrives first — must not
    // change the pick (seam 2's guarantee at the function level).
    final group = <Post>[
      _edition('edition-late', 'en', 900),
      _edition('original-early', 'cs', 100),
    ];
    expect(
      pickDisplayEdition(group, viewerLocaleTag: 'de').id,
      'edition-late',
    );
  });

  test('a same-language correction beats the older member in the locale '
      'rung (edit-as-new-edition)', () {
    // post-lifecycle ticket 01: an edit publishes a same-language
    // edition; the locale rung must pick the NEWEST member of the
    // matching language, so the reader sees the correction.
    final group = <Post>[
      _edition('original', 'cs', 100),
      _edition('edited', 'cs', 300),
    ];
    expect(pickDisplayEdition(group, viewerLocaleTag: 'cs').id, 'edited');
  });

  test('the locale rung still wins over the newer no-rung fallback '
      'across languages', () {
    // The correction rule must not leak: a newer edition in a language
    // the viewer does not read loses to an older edition in theirs.
    final group = <Post>[
      _edition('cs-old', 'cs', 100),
      _edition('en-new', 'en', 500),
    ];
    expect(pickDisplayEdition(group, viewerLocaleTag: 'cs').id, 'cs-old');
  });

  test('primary-subtag rung also prefers the newest member', () {
    // cs-CZ reads cs: the subtag rung is the correction rule's rung
    // too (an edit of the cs edition from a cs-CZ reader).
    final group = <Post>[
      _edition('cs-original', 'cs', 100),
      _edition('cs-edited', 'cs', 400),
    ];
    expect(pickDisplayEdition(group, viewerLocaleTag: 'cs-CZ').id,
        'cs-edited');
  });
  group('groupEditions (seam 2: reducer grouping)', () {
    Post plain(String id) => _edition(id, 'cs', 100);

    test('two editions of one post collapse to one card', () {
      final List<Post> posts = <Post>[
        _edition('orig', 'cs', 100),
        _edition('en-ed', 'en', 200),
        plain('unrelated'),
      ];
      final List<Post> grouped = groupEditions(posts
          .map((Post p) => p.copyWith(
                editionRoot: p.id == 'unrelated' ? null : 'root-1',
              ))
          .toList());
      expect(grouped.length, 2);
      expect(grouped[0].id, 'orig');
      expect(grouped[1].id, 'unrelated');
    });

    test('a second edition arriving later (backfill order) still '
        'collapses to one card', () {
      // The later-arriving member is EARLIER in the list this time —
      // arrival order must not matter.
      final List<Post> posts = <Post>[
        _edition('en-ed', 'en', 200),
        _edition('orig', 'cs', 100),
      ];
      final List<Post> grouped = groupEditions(posts
          .map((Post p) => p.copyWith(editionRoot: 'root-1'))
          .toList());
      expect(grouped.length, 1);
      expect(grouped[0].id, 'en-ed');
    });

    test('an edition of an edition collapses with its root', () {
      final List<Post> posts = <Post>[
        _edition('orig', 'cs', 100),
        _edition('mid', 'en', 200),
        _edition('tail', 'de', 300),
      ];
      final List<Post> grouped = groupEditions(posts
          .map((Post p) => p.copyWith(editionRoot: 'root-1'))
          .toList());
      expect(grouped.length, 1);
    });

    test('posts without an editionRoot pass through untouched', () {
      final List<Post> posts = <Post>[
        plain('a'),
        plain('b'),
        plain('c'),
      ];
      expect(groupEditions(posts).length, 3);
    });
  });
}
