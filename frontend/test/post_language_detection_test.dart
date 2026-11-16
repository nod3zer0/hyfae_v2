// Automatic language recognition (feed-integrity ticket 01's
// language follow-up): a post whose author never asserted a NIP-32
// language label gets one on-device detection from its content. The
// declared label stays authoritative; a short or ambiguous body stays
// unknown rather than guessing.
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/edition_display.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';

Post _post(String content, {String? lang}) => Post(
  id: 'p-${content.hashCode}',
  author: const Profile(
    pubkey: 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
  ),
  content: content,
  timestamp: DateTime.utc(2026, 1, 1),
  lang: lang,
);

void main() {
  test('a declared label stays authoritative over the detector', () {
    final Post post = _post('Totally english content here', lang: 'cs');
    expect(effectivePostLanguage(post), 'cs');
  });

  test('an unspecified readable sentence is recognized on-device', () {
    expect(
      effectivePostLanguage(
        _post('This is a long enough English sentence to recognize.'),
      ),
      'en',
    );
    expect(
      effectivePostLanguage(
        _post('Toto je dostatečně dlouhá česká věta na rozpoznání jazyka.'),
      ),
      'cs',
    );
  });

  test('a short or ambiguous body stays unknown, never a guess', () {
    expect(effectivePostLanguage(_post('ok')), isNull);
    expect(effectivePostLanguage(_post('1234567890 😀🔥')), isNull);
  });

  test('the understood-language filter stays declared-only', () {
    // A detection is a renderer guess, not the author's claim: it may
    // show on the chip, but it never hides a post.
    expect(
      filterByUnderstoodLanguages(
        <Post>[_post('This is a long enough English sentence to recognize.')],
        <String>['cs'],
      ).length,
      1,
    );
  });
}
