// Post-lifecycle ticket 02: "Delete" on one of the viewer's own posts
// confirms first (the destructive action gets a dialog, the block-tag
// precedent), then sends post.delete with the post's id and fires the
// host's onDeleted when the engine applied it. The row is offered on
// own posts only; an engine error (someone else's post reaching this
// path) shows the failure snackbar and fires nothing.
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/identity/identity_provider.dart';

import 'localized_app_harness.dart';

const Profile _self = Profile(pubkey: 'selfpk', nickname: 'me');

Post _ownPost() {
  return Post(
    id: 'own-1',
    author: _self,
    content: 'my soon-to-be-deleted words',
    timestamp: DateTime.fromMillisecondsSinceEpoch(100000),
  );
}

void main() {
  testWidgets('the options sheet offers Delete only on own posts', (
    WidgetTester tester,
  ) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    final Post stranger = _ownPost().copyWith(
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
    expect(find.text('Delete'), findsNothing);
  });

  testWidgets('Delete on an own post confirms, then sends post.delete '
      'and fires onDeleted', (WidgetTester tester) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    String? deletedId;
    List<Map<String, Object?>> deleteRequests = <Map<String, Object?>>[];
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: TwitterPostCard(
          post: _ownPost(),
          onDeleted: () => deletedId = 'fired',
        ),
      ),
      onSend: (EngineRequest request) {
        if (request.operation == 'delete') {
          deleteRequests.add(request.payload.cast<String, Object?>());
        }
      },
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'selfpk',
          'npub': 'npub1self',
        },
        'post.delete': <String, Object?>{
          'deleted': true,
          'notesGone': 1,
          'published': true,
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
    await tester.tap(find.text('Delete'));
    await tester.pumpAndSettle();

    // Destructive: a confirm dialog stands between the row and the
    // engine call, and nothing has been sent yet.
    expect(deleteRequests, isEmpty);
    expect(deletedId, isNull);
    expect(find.text('Delete this post?'), findsOneWidget);

    // The dialog's confirm action — the sheet already popped, so this
    // "Delete" is the dialog's own button.
    await tester.tap(find.text('Delete'));
    await tester.pumpAndSettle();
    await tester.pumpAndSettle();

    // The engine call went out for the post's id, the host heard it.
    expect(deleteRequests.length, 1);
    expect(deleteRequests.first['id'], 'own-1');
    expect(deletedId, 'fired');
    expect(find.text('Post deleted'), findsOneWidget);
  });

  testWidgets('an engine rejection shows the failure snackbar and '
      'never fires onDeleted', (WidgetTester tester) async {
    SharedPreferences.setMockInitialValues(<String, Object>{});
    tester.platformDispatcher.localeTestValue = const Locale('en');
    addTearDown(tester.platformDispatcher.clearLocaleTestValue);

    String? deletedId;
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: TwitterPostCard(
          post: _ownPost(),
          onDeleted: () => deletedId = 'fired',
        ),
      ),
      // post.delete fails: the engine rejects a foreign or unheld id.
      failures: <String, Map<String, Object?>>{
        'post.delete': <String, Object?>{'message': 'not yours'},
      },
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'selfpk',
          'npub': 'npub1self',
        },
      },
    );
    final ProviderContainer container = ProviderScope.containerOf(
      tester.element(find.byType(TwitterPostCard)),
    );
    container.listen(identityProvider, (_, __) {});
    await tester.pumpAndSettle(const Duration(seconds: 1));

    await tester.tap(find.byIcon(Icons.more_vert));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Delete'));
    await tester.pumpAndSettle();
    // The dialog's confirm.
    await tester.tap(find.text('Delete'));
    await tester.pumpAndSettle();
    await tester.pumpAndSettle();

    expect(deletedId, isNull);
    expect(find.text('Could not delete the post'), findsOneWidget);
  });
}
