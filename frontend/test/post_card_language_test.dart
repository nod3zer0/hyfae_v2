// i18n ticket 03's reader display: a declared language renders as a
// compact chip on the post card, an unspecified one renders nothing —
// never a silent default, because an absent NIP-32 label means "the
// author didn't say", not English.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';

import 'localized_app_harness.dart';

Post _post({String? lang}) {
  return Post(
    id: 'post1',
    author: const Profile(pubkey: 'authorpk', nickname: 'author'),
    content: 'a post in some language',
    timestamp: DateTime.now(),
    lang: lang,
  );
}

Future<void> _pumpCard(WidgetTester tester, {String? lang}) async {
  await pumpLocalizedApp(
    tester,
    Scaffold(
      body: ListView(
        children: <Widget>[TwitterPostCard(post: _post(lang: lang))],
      ),
    ),
  );
  await tester.pumpAndSettle();
}

void main() {
  testWidgets('a declared language renders as a chip next to the timestamp', (
    WidgetTester tester,
  ) async {
    await _pumpCard(tester, lang: 'cs');
    expect(find.text('CS'), findsOneWidget);
  });

  testWidgets('an unspecified language renders no chip at all', (
    WidgetTester tester,
  ) async {
    await _pumpCard(tester);
    expect(find.text('CS'), findsNothing);
    expect(find.text('EN'), findsNothing);
  });
}
