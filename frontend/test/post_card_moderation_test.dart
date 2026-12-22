// Wayfinder ticket 02's frontend half: the value-based label effects
// on the post card — the spam hide-behind-reveal, the nsfw blur, the
// middle tier's agree/disagree prompt row and its moderation.vote wire
// shape — and the settings kill-switch's wire shape. All against the
// MockHyfaeEngine, the same stand-in every provider test here uses.
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/modules/settings/settings_screen.dart' as settings;
import 'package:frontend/modules/feed/widgets/moderation_sheet.dart';
import 'package:frontend/modules/feed/widgets/post_card.dart';
import 'package:frontend/shared/models/post.dart';
import 'package:frontend/shared/theme/app_theme.dart';
import 'package:frontend/shared/models/profile.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:frontend/src/core/ffi/mock_hyfae_engine.dart';

import 'localized_app_harness.dart';

Post _post() {
  return Post(
    id: 'post1',
    author: const Profile(pubkey: 'authorpk', nickname: 'author'),
    content: 'a flagged post',
    timestamp: DateTime.now(),
  );
}

/// Boots the card over a mock engine answering the card tier's
/// moderation.postLabelsBatch (the sweep's ticket 11: the card reads
/// through the page batch) and the sheets' moderation.postLabels with
/// the given tiers, and returns the pumped tester.
Future<MockHyfaeEngine> _pumpCard(
  WidgetTester tester, {
  Map<String, Object?> postLabels = const <String, Object?>{},
  bool collapsed = false,
  List<String> contentWarnings = const <String>[],
}) async {
  final MockHyfaeEngine engine = await pumpLocalizedApp(
    tester,
    Scaffold(
      body: ListView(
        children: <Widget>[
          PostCard(
            post: _post().copyWith(
              collapsed: collapsed,
              contentWarnings: contentWarnings,
            ),
          ),
        ],
      ),
    ),
    responses: {
      'moderation.postLabels': postLabels,
      'moderation.postLabelsBatch': <String, Object?>{
        'posts': <Object>[
          <String, Object?>{
            'postId': _post().id,
            'applied': postLabels['applied'] ?? const <Object>[],
            'prompt': postLabels['prompt'] ?? const <Object>[],
          },
        ],
        'effectsEnabled': postLabels['effectsEnabled'] ?? true,
        if (postLabels['cw'] != null) 'cw': postLabels['cw'],
      },
    },
  );
  // Let the labels provider resolve and the card re-render into its
  // acted-upon shape.
  await tester.pumpAndSettle();
  return engine;
}

void main() {
  testWidgets('an applied spam label hides the post behind a reveal', (
    WidgetTester tester,
  ) async {
    await _pumpCard(
      tester,
      postLabels: <String, Object?>{
        'trusted': <Object>[],
        'untrusted': <Object>[],
        'applied': <Object>[
          <String, Object?>{
            'namespace': 'ugc',
            'value': 'spam',
            'tally': 0.4,
            'flagCount': 2,
            'selfLabel': false,
          },
        ],
        'prompt': <Object>[],
        'effectsEnabled': true,
      },
    );

    // The prose is gone; the reveal row is there with the flag count.
    expect(find.text('a flagged post'), findsNothing);
    expect(find.textContaining('flagged as spam by 2 people'), findsOneWidget);
    expect(find.text('Show anyway'), findsOneWidget);

    // The reveal restores the prose — hidden-behind-reveal, never
    // removed.
    await tester.tap(find.text('Show anyway'));
    await tester.pumpAndSettle();
    expect(find.text('a flagged post'), findsOneWidget);
  });

  testWidgets('the effects kill-switch keeps the prose visible for spam', (
    WidgetTester tester,
  ) async {
    await _pumpCard(
      tester,
      postLabels: <String, Object?>{
        'trusted': <Object>[],
        'untrusted': <Object>[],
        'applied': <Object>[
          <String, Object?>{
            'namespace': 'ugc',
            'value': 'spam',
            'tally': 0.4,
            'flagCount': 2,
            'selfLabel': false,
          },
        ],
        'prompt': <Object>[],
        'effectsEnabled': false,
      },
    );
    expect(
      find.text('a flagged post'),
      findsOneWidget,
      reason: 'kill-switch off: badges only, no acting effects',
    );
  });

  testWidgets('an applied nsfw label blurs the prose until tapped', (
    WidgetTester tester,
  ) async {
    await _pumpCard(
      tester,
      postLabels: <String, Object?>{
        'trusted': <Object>[],
        'untrusted': <Object>[],
        'applied': <Object>[
          <String, Object?>{
            'namespace': 'annotation',
            'value': 'nsfw',
            'tally': 1,
            'flagCount': 1,
            'selfLabel': true,
          },
        ],
        'prompt': <Object>[],
        'effectsEnabled': true,
      },
    );

    // The prose text is blurred (ImageFiltered wraps it) but still
    // present in the tree.
    expect(find.byType(ImageFiltered), findsOneWidget);
    expect(find.text('a flagged post'), findsOneWidget);

    // Tapping reveals: the blur filter goes away.
    await tester.tap(find.text('a flagged post'));
    await tester.pumpAndSettle();
    expect(find.byType(ImageFiltered), findsNothing);
  });

  testWidgets('an applied cw-* content warning blurs like nsfw does', (
    WidgetTester tester,
  ) async {
    await _pumpCard(
      tester,
      postLabels: <String, Object?>{
        'trusted': <Object>[],
        'untrusted': <Object>[],
        'applied': <Object>[
          <String, Object?>{
            'namespace': 'annotation',
            // A content-warning value not named anywhere in code: the
            // cw-* family is value-based, so it blurs without a code
            // change per new warning.
            'value': 'cw-food',
            'tally': 1,
            'flagCount': 1,
            'selfLabel': true,
          },
        ],
        'prompt': <Object>[],
        'effectsEnabled': true,
        'cw': <String, Object?>{
          'default': 'show',
          'actions': <String, Object?>{'food': 'blur'},
          'synonyms': <String, Object?>{},
        },
      },
    );

    expect(
      find.byType(ImageFiltered),
      findsOneWidget,
      reason: 'cw-* values are blur-effect, like nsfw',
    );
    expect(find.text('a flagged post'), findsOneWidget);
  });

  testWidgets('a native author warning uses the viewer synonym policy', (
    WidgetTester tester,
  ) async {
    await _pumpCard(
      tester,
      contentWarnings: <String>['strobe'],
      postLabels: <String, Object?>{
        'cw': <String, Object?>{
          'default': 'show',
          'actions': <String, Object?>{'flashing': 'blur'},
          'synonyms': <String, Object?>{'strobe': 'flashing'},
        },
      },
    );
    expect(find.byType(ImageFiltered), findsOneWidget);
    expect(find.text('Author warning: Flashing lights'), findsOneWidget);
  });

  testWidgets('a native spoilers warning blurs with no saved preferences', (
    WidgetTester tester,
  ) async {
    await _pumpCard(tester, contentWarnings: <String>['spoilers']);
    expect(find.byType(ImageFiltered), findsOneWidget);
    expect(find.text('Author warning: Spoilers'), findsOneWidget);
  });

  testWidgets(
    'a prompt-tier label renders the agree/disagree row and the vote wire shape',
    (WidgetTester tester) async {
      EngineRequest? sent;
      await pumpLocalizedApp(
        tester,
        Scaffold(
          body: ListView(children: <Widget>[PostCard(post: _post())]),
        ),
        responses: <String, Map<String, Object?>>{
          'moderation.postLabels': <String, Object?>{
            'trusted': <Object>[
              <String, Object?>{
                'PostID': 'post1',
                'LabelerPubkey': 'flaggerpk',
                'Namespace': 'ugc',
                'Value': 'spam',
                'Reason': '',
                'CreatedAt': 1,
                'flaggerTrust': 0.05,
                'weight': 0.05,
              },
            ],
            'untrusted': <Object>[],
            'applied': <Object>[],
            'prompt': <Object>[
              <String, Object?>{
                'namespace': 'ugc',
                'value': 'spam',
                'tally': 0.05,
                'flagCount': 1,
                'selfLabel': false,
              },
            ],
            'effectsEnabled': true,
          },
          // The card tier's page batch (the sweep's ticket 11): the same
          // prompt tier item-shaped, with the carrier row the prompt's
          // vote target resolves from.
          'moderation.postLabelsBatch': <String, Object?>{
            'posts': <Object>[
              <String, Object?>{
                'postId': 'post1',
                'trusted': <Object>[
                  <String, Object?>{
                    'PostID': 'post1',
                    'LabelerPubkey': 'flaggerpk',
                    'Namespace': 'ugc',
                    'Value': 'spam',
                    'Reason': '',
                    'CreatedAt': 1,
                    'flaggerTrust': 0.05,
                    'weight': 0.05,
                  },
                ],
                'untrusted': const <Object>[],
                'applied': const <Object>[],
                'prompt': <Object>[
                  <String, Object?>{
                    'namespace': 'ugc',
                    'value': 'spam',
                    'tally': 0.05,
                    'flagCount': 1,
                    'selfLabel': false,
                  },
                ],
              },
            ],
            'effectsEnabled': true,
          },
        },
        // The card fires several requests per render (community notes,
        // wiki context, labels); keep only the vote.
        onSend: (EngineRequest request) {
          if (request.module == 'moderation' && request.operation == 'vote') {
            sent = request;
          }
        },
      );
      await tester.pumpAndSettle();

      // The middle tier IS the prompt: the flag count shows, the prose
      // stays visible (a prompt-tier label never acts).
      expect(find.textContaining('(1 flag)'), findsOneWidget);
      expect(find.text('a flagged post'), findsOneWidget);

      await tester.tap(find.text('Agree'));
      await tester.pumpAndSettle();

      // The vote op's wire shape: moderation.vote with the labeler,
      // namespace, value, and agree verdict.
      expect(sent, isNotNull);
      expect(sent!.module, 'moderation');
      expect(sent!.operation, 'vote');
      expect(sent!.payload, <String, Object?>{
        'postId': 'post1',
        'labeler': 'flaggerpk',
        'namespace': 'ugc',
        'value': 'spam',
        'agree': true,
      });

      // The row is gone after answering: the question was asked and
      // answered.
      expect(find.text('Agree'), findsNothing);
    },
  );

  testWidgets('the settings kill-switch writes moderation.setEffects', (
    WidgetTester tester,
  ) async {
    EngineRequest? sent;
    // SettingsScreen now reads AppLocalizations (i18n ticket 01), so it needs
    // the delegate in its tree — hence the shared harness rather than a bare
    // MaterialApp. The canned reply and the request capture are the harness's
    // own parameters, so nothing about the wire assertion below changed.
    await pumpLocalizedApp(
      tester,
      const settings.SettingsScreen(),
      responses: <String, Map<String, Object?>>{
        'moderation.getEffects': <String, Object?>{'enabled': true},
      },
      onSend: (EngineRequest request) {
        if (request.module == 'moderation' &&
            request.operation == 'setEffects') {
          sent = request;
        }
      },
    );
    await tester.pumpAndSettle();

    // The tile moved onto the dedicated moderation screen (f1806a44);
    // cw_blur_settings_test follows the same door.
    await tester.tap(find.text('Moderation'));
    await tester.pumpAndSettle();

    // The tile read its state on open.
    expect(find.text('Label effects'), findsOneWidget);

    // The settings screen now carries a second switch (the usage-data
    // consent tile, product-insights ticket 01) - the kill-switch is
    // the one inside ITS tile.
    final effectsTile = find.ancestor(
      of: find.text('Label effects'),
      matching: find.byType(SwitchListTile),
    );
    await tester.tap(
      find.descendant(of: effectsTile, matching: find.byType(Switch)),
    );
    await tester.pumpAndSettle();

    expect(sent, isNotNull);
    expect(sent!.module, 'moderation');
    expect(sent!.operation, 'setEffects');
    expect(sent!.payload, <String, Object?>{'enabled': false});
  });

  testWidgets('the report modal keeps the opaque themed surface', (
    WidgetTester tester,
  ) async {
    await pumpLocalizedApp(
      tester,
      Scaffold(
        body: ColoredBox(
          color: HyfaeColors.accent,
          child: Center(
            child: Builder(
              builder: (BuildContext context) => FilledButton(
                onPressed: () => ModerationSheet.show(
                  context,
                  postId: 'post1',
                  postAuthorPubkey: 'authorpk',
                  authorNickname: 'author',
                ),
                child: const Text('open report'),
              ),
            ),
          ),
        ),
      ),
      appTheme: true,
    );

    await tester.tap(find.text('open report'));
    await tester.pumpAndSettle();

    final BuildContext sheetContext = tester.element(
      find.byType(ModerationSheet),
    );
    final Material? surface = sheetContext
        .findAncestorWidgetOfExactType<Material>();
    expect(surface, isNotNull);
    expect(
      surface!.color,
      HyfaeColors.surface,
      reason: 'media behind the modal must not bleed through its controls',
    );
  });

  testWidgets('a collapsed policy keeps the row behind an explicit reveal', (
    WidgetTester tester,
  ) async {
    await _pumpCard(tester, collapsed: true);
    expect(find.text('a flagged post'), findsNothing);
    expect(
      find.textContaining('Collapsed by your moderation settings'),
      findsOneWidget,
    );
    await tester.tap(find.text('Show anyway'));
    await tester.pumpAndSettle();
    expect(find.text('a flagged post'), findsOneWidget);
    expect(
      find.textContaining('Collapsed by your moderation settings'),
      findsNothing,
    );
  });
}
