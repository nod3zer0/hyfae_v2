// Post-lifecycle ticket 01: "Edit" on one of the viewer's own posts
// opens the composer prefilled with the post's text and its OWN
// language (the one rule that differs from the translate prefill, which
// flips the language), and the options sheet offers the row on own
// posts only. Submitting chains the correction into the source's
// edition group (translateOf pinned to the source id).
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/twitter/twitter_compose_screen.dart';
import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/src/core/identity/identity_provider.dart';

import 'localized_app_harness.dart';

const Profile _self = Profile(pubkey: 'selfpk', nickname: 'me');

Post _ownPost({String? lang}) {
  return Post(
    id: 'own-1',
    author: _self,
    content: 'my original words',
    timestamp: DateTime.fromMillisecondsSinceEpoch(100000),
    lang: lang,
  );
}

void main() {
  testWidgets('the composer prefills the source text and KEEPS the '
      'source language (edit, not translate)', (WidgetTester tester) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: Builder(
          builder: (BuildContext context) => TextButton(
            onPressed: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) =>
                    TwitterComposeScreen(editOf: _ownPost(lang: 'cs')),
              ),
            ),
            child: const Text('open-composer'),
          ),
        ),
      ),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'selfpk',
          'npub': 'npub1self',
        },
      },
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('open-composer'));
    await tester.pumpAndSettle();

    // The source text is the draft's starting point.
    expect(find.text('my original words'), findsOneWidget);
    // The edit keeps the source's OWN language: a cs source shows the
    // CS chip (contrast: the translate prefill would show EN).
    expect(find.text('CS'), findsOneWidget);
    expect(find.text('EN'), findsNothing);
  });

  testWidgets('the edit session does not rewrite the stored language '
      'default', (WidgetTester tester) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: Builder(
          builder: (BuildContext context) => TextButton(
            onPressed: () => Navigator.of(context).push(
              MaterialPageRoute<void>(
                builder: (_) =>
                    TwitterComposeScreen(editOf: _ownPost(lang: 'cs')),
              ),
            ),
            child: const Text('open-composer'),
          ),
        ),
      ),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'selfpk',
          'npub': 'npub1self',
        },
      },
    );
    await tester.pumpAndSettle();
    await tester.tap(find.text('open-composer'));
    await tester.pumpAndSettle();

    final SharedPreferences prefs = await SharedPreferences.getInstance();
    expect(prefs.getString('post_language_default'), isNull);
  });

  testWidgets('the options sheet offers Edit only on own posts', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    // A stranger's post: no Edit row.
    final Post stranger = _ownPost(lang: 'cs').copyWith(
      author: const Profile(pubkey: 'strangerpk', nickname: 'x'),
    );
    await pumpLocalizedApp(
      tester,
      Scaffold(body: TwitterPostCard(post: stranger)),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'selfpk',
          'npub': 'npub1self',
        },
      },
    );
    await tester.pumpAndSettle();

    await tester.tap(find.byIcon(Icons.more_vert));
    await tester.pumpAndSettle();
    expect(find.text('Edit'), findsNothing);
  });

  testWidgets('the options sheet on an own post offers Edit beside '
      'Translate, and Edit opens the composer prefilled', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: TwitterPostCard(post: _ownPost(lang: 'cs')),
      ),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'selfpk',
          'npub': 'npub1self',
        },
      },
    );
    // The identity provider builds lazily and resolves asynchronously;
    // the options sheet reads its resolved value when it opens, so the
    // test warms it first — nothing else in this bare tree watches it
    // (in the app, the shell does).
    final ProviderContainer container = ProviderScope.containerOf(
      tester.element(find.byType(TwitterPostCard)),
    );
    container.listen(identityProvider, (_, __) {});
    await tester.pumpAndSettle(const Duration(seconds: 1));

    await tester.tap(find.byIcon(Icons.more_vert));
    await tester.pumpAndSettle();
    expect(find.text('Edit'), findsOneWidget);
    expect(find.text('Translate this post'), findsOneWidget);

    await tester.tap(find.text('Edit'));
    await tester.pumpAndSettle();

    // The composer opened with the source text and its own language.
    expect(find.text('my original words'), findsOneWidget);
    expect(find.text('CS'), findsOneWidget);
  });
}
