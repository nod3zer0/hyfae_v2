import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/wiki/widgets/attach_context_sheet.dart';
import 'package:frontend/modules/wiki/wiki_anchors.dart';
import 'package:frontend/modules/wiki/wiki_providers.dart';
import 'package:frontend/shared/engine_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

const String _author = 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
final WikiArticleRef _article =
    WikiArticleRef(authorPubkey: _author, dTag: 'mycology-101');

const WikiAnchor _anchor = WikiAnchor(
  quote: 'mycorrhizal networks',
  prefix: 'Fungi are the kingdom of spore-producing organisms. ',
  suffix: ' connect trees.',
);

Widget _wrap(Widget child) => ProviderScope(
      overrides: [
        engineProvider.overrideWithValue(
          MockHyfaeEngine(responses: const <String, Map<String, Object?>>{}),
        ),
      ],
      child: MaterialApp(home: Scaffold(body: Builder(builder: (_) => child))),
    );

Future<void> _openSheet(WidgetTester tester) async {
  await tester.pumpWidget(_wrap(AttachContextSheet(
    article: _article,
    revisionId: 'rev-1',
    authorNickname: 'alice',
    preAnchor: _anchor,
  )));
  await tester.pumpAndSettle();
}

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  testWidgets('context note submits comment.create with the anchor triple',
      (WidgetTester tester) async {
    final requests = <EngineRequest>[];
    await tester.pumpWidget(ProviderScope(
      overrides: [
        engineProvider.overrideWithValue(MockHyfaeEngine(
          responses: const <String, Map<String, Object?>>{},
          onSend: requests.add,
        )),
      ],
      child: MaterialApp(
        home: Scaffold(
          body: AttachContextSheet(
            article: _article,
            revisionId: 'rev-1',
            authorNickname: 'alice',
            preAnchor: _anchor,
          ),
        ),
      ),
    ));
    await tester.pumpAndSettle();

    await tester.enterText(
        find.byType(TextField).first, 'this claim needs a citation');
    await tester.tap(find.text('Attach context note'));
    await tester.pumpAndSettle();

    final createReqs = requests.where(
      (EngineRequest r) => r.module == 'comment' && r.operation == 'create',
    );
    expect(createReqs, hasLength(1));
    final Map<String, Object?> payload = createReqs.single.payload;
    expect(payload['rootId'], 'rev-1');
    expect(payload['content'], 'this claim needs a citation');
    expect(payload['quote'], 'mycorrhizal networks');
    expect(payload['prefix'], _anchor.prefix);
    expect(payload['suffix'], _anchor.suffix);
  });

  testWidgets('label half submits moderation.flag against the revision',
      (WidgetTester tester) async {
    final requests = <EngineRequest>[];
    await tester.pumpWidget(ProviderScope(
      overrides: [
        engineProvider.overrideWithValue(MockHyfaeEngine(
          responses: const <String, Map<String, Object?>>{},
          onSend: requests.add,
        )),
      ],
      child: MaterialApp(
        home: Scaffold(
          body: AttachContextSheet(
            article: _article,
            revisionId: 'rev-1',
            authorNickname: 'alice',
          ),
        ),
      ),
    ));
    await tester.pumpAndSettle();

    await tester.tap(find.text('Missing source').last);
    await tester.pumpAndSettle();
    await tester.tap(find.text('Attach label'));
    await tester.pumpAndSettle();

    final flagReqs = requests.where(
      (EngineRequest r) =>
          r.module == 'moderation' && r.operation == 'flag',
    );
    expect(flagReqs, hasLength(1));
    final Map<String, Object?> payload = flagReqs.single.payload;
    expect(payload['postId'], 'rev-1');
    expect(payload['namespace'], 'annotation');
    expect(payload['value'], 'missing-source');
  });
}
