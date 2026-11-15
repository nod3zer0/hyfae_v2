import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/twitter_compose_screen.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';

import 'localized_app_harness.dart';

void main() {
  testWidgets('editing a quote retains the quote source reference', (
    WidgetTester tester,
  ) async {
    final List<EngineRequest> requests = <EngineRequest>[];
    final String original = 'a' * 64;
    final Post source = Post(
      id: 'quote-version',
      author: Profile(pubkey: 'b' * 64, nickname: 'me'),
      content: 'my original commentary',
      timestamp: DateTime.parse('2026-11-14T10:00:00Z'),
      quoteId: original,
      tags: const <String>['mycology'],
    );
    await pumpLocalizedApp(
      tester,
      Scaffold(body: TwitterComposeScreen(editOf: source)),
      responses: <String, Map<String, Object?>>{
        'identity.whoami': <String, Object?>{
          'pubkey': 'b' * 64,
          'npub': 'npub1self',
        },
      },
      onSend: requests.add,
    );
    await tester.pumpAndSettle();

    await tester.ensureVisible(find.text('Sprout'));
    await tester.tap(find.text('Sprout'));
    // Sprout triggers additional related-content reads whose fixtures can
    // keep animating indefinitely; the emitted create is already deterministic.
    await tester.pump(const Duration(seconds: 1));

    final EngineRequest create = requests.singleWhere(
      (EngineRequest req) => req.module == 'post' && req.operation == 'create',
    );
    expect(create.payload['content'], 'my original commentary');
    expect(create.payload['quoteId'], original);
    expect(create.payload['translateOf'], 'quote-version');
    expect(requests.any((r) => r.module == 'comment'), isFalse);
  });
}
