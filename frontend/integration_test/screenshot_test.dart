// The render-and-look half of the design doctrine (docs/agents/
// design-doctrine.md): the kit's browser gates screenshot a real page
// and judge the pixels; Flutter's honest equivalent is the desktop
// embed, which renders with REAL fonts and the REAL rasterizer — where
// widget tests draw the fake test font (solid boxes, nothing to judge
// typographically). Not the Playwright gates: there is still no DOM to
// walk, so computed-style checks stay with the exact token math in
// test/theme_contrast_test.dart. This is the layer only pixels can
// prove: hierarchy, rhythm, the slop tells, what the theme actually
// looks like composed.
//
// Run from frontend/:
//
//   flutter test integration_test -d linux
//
// PNGs land in .screenshots/ (gitignored): they are review artifacts,
// not regression goldens — the judgment pass (agent or human) reads
// them. Pinning approved shots as pixel-diff goldens is deliberate
// future work, recorded in the doctrine doc's gate table.
import 'dart:convert' show jsonEncode;
import 'dart:io';
import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:flutter/material.dart';
import 'package:flutter/rendering.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/twitter/twitter_feed_screen.dart';
import 'package:frontend/modules/twitter/widgets/interest_picker_sheet.dart';
import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/providers/pinned_tags_provider.dart';
import 'package:frontend/src/core/contracts/backend_contracts.dart';
import 'package:integration_test/integration_test.dart';
import 'package:shared_preferences/shared_preferences.dart';

import '../test/localized_app_harness.dart';

/// Wraps the pumped app so the capture boundary sees routes pushed on
/// top of home (the tag browser's modal sheet) in the same image.
const Key _shotRootKey = Key('screenshot-root');

const String _authorPubkey =
    'a4311d4f0b1b7bd8d3a8a1d1f6a4b0c2d3e4f5a6b7c8d9e0f1a2b3c4d5e6f708';

Map<String, Object?> _postRow(String id, String content, List<String> tags) {
  return <String, Object?>{
    'note': <String, Object?>{
      'ID': id,
      'Content': content,
      'Tags': tags,
      'lang': 'en',
      'Author': <String, Object?>{
        'Node': <String, Object?>{'Pubkey': _authorPubkey},
      },
      'Timestamp': '2026-01-01T00:00:00Z',
    },
    'repostCount': 0,
    'repostedBySelf': false,
    'numRaters': 3,
    'avgQuality': 0.72,
    'avgAgreement': 0.6,
  };
}

/// The canned network: a warm node with mycology traffic, so every
/// tailoring surface has something honest to render.
Map<String, Map<String, Object?>> _responses({List<Object>? posts}) {
  return <String, Map<String, Object?>>{
    'identity.whoami': <String, Object?>{
      'success': true,
      'pubkey': 'localkey',
      'npub': 'npub1localidentity0000000000000000000000',
    },
    'follow.list': <String, Object?>{'success': true, 'pubkeys': <String>[]},
    'post.feed': <String, Object?>{'posts': posts ?? <Object>[]},
    'post.trendingTags': <String, Object?>{
      'tags': <Object?>[
        <String, Object?>{'tag': 'foraging', 'count': 7},
        <String, Object?>{'tag': 'cultivation', 'count': 3},
      ],
    },
    'post.tagCounts': <String, Object?>{
      'tags': <Object?>[
        <String, Object?>{'tag': 'mycology', 'count': 30},
        <String, Object?>{'tag': 'fermentation', 'count': 12},
        <String, Object?>{'tag': 'foraging', 'count': 9},
        <String, Object?>{'tag': 'cultivation', 'count': 5},
        <String, Object?>{'tag': 'identification', 'count': 4},
      ],
    },
  };
}

List<Object> _feedPosts() => <Object>[
  _postRow(
    'p1',
    'First oyster pins on the coffee-ground block this '
        'morning. Four days from soak, right on schedule.',
    <String>['cultivation'],
  ),
  _postRow(
    'p2',
    'Reminder that spore prints beat guesswork: one foil, '
        'one cap, twelve hours, and the color is data.',
    <String>['identification'],
  ),
  _postRow(
    'p3',
    'The lactarius latex question again — does the slow '
        'yellowing track substrate or age? Field notes welcome.',
    <String>['mycology', 'identification'],
  ),
  _postRow(
    'p4',
    'Tried the modified pasteurized straw tek with lime '
        'instead of heat. Blocks colonized two days faster.',
    <String>['cultivation'],
  ),
  _postRow(
    'p5',
    'Found a chicken of the woods on a wounded oak. '
        'Photographed, left two-thirds, logged the tree for next year.',
    <String>['foraging'],
  ),
  _postRow(
    'p6',
    'Fermenting surplus king oysters in brine with smoked '
        'paprika. Week two report coming.',
    <String>['fermentation'],
  ),
  _postRow(
    'p7',
    'A caution: Galerina margins look friendly in photos. '
        'Do not key anything out from a screen.',
    <String>['identification'],
  ),
  _postRow(
    'p8',
    'My substrate moisture rule of thumb: a squeezed '
        'handful should drip two or three times, not stream.',
    <String>['cultivation', 'mycology'],
  ),
  _postRow(
    'p9',
    'The local myco club swapped cultures at the meet — '
        'eleven strains changed hands, all labeled, all legal.',
    <String>['mycology'],
  ),
  _postRow(
    'p10',
    'Dried the lion’s mane harvest. Sliced thin, low and '
        'slow, and the crisped edges are the best part.',
    <String>['foraging'],
  ),
];

/// Renders the boundary to a PNG on disk. pixelRatio 2 keeps the shots
/// legible when reviewed zoomed to real size.
Future<void> _capture(WidgetTester tester, String name) async {
  await tester.pump();
  final RenderRepaintBoundary boundary = tester
      .renderObject<RenderRepaintBoundary>(find.byKey(_shotRootKey));
  assert(!boundary.debugNeedsPaint, 'capture before paint settled: $name');
  final ui.Image image = await boundary.toImage(pixelRatio: 2);
  final ByteData? bytes = await image.toByteData(
    format: ui.ImageByteFormat.png,
  );
  final Directory dir = Directory('.screenshots');
  if (!dir.existsSync()) {
    dir.createSync(recursive: true);
  }
  File(
    '${dir.path}/$name.png',
  ).writeAsBytesSync(bytes!.buffer.asUint8List(), flush: true);
  // The absolute path so a run from any cwd reports where the shots
  // landed — the reviewer should not have to guess.
  // ignore: avoid_print
  print('screenshot: ${dir.absolute.path}/$name.png');
}

/// Bounded settling, deliberately NOT pumpAndSettle: on the desktop
/// embed the live window can keep scheduling frames, and pumpAndSettle
/// then burns its ten-minute timeout and fails the run. A few timed
/// pumps let the engine's async responses land and the entrance
/// animations finish — that is all a screenshot needs.
Future<void> _settle(WidgetTester tester) async {
  await tester.pump(const Duration(milliseconds: 400));
  await tester.pump(const Duration(seconds: 1));
  await tester.pump(const Duration(seconds: 1));
}

Future<void> _pumpFeed(
  WidgetTester tester, {
  Map<String, Object> prefs = const <String, Object>{},
  bool empty = false,
  List<String>? sentOps,
}) async {
  SharedPreferences.setMockInitialValues(<String, Object>{
    // Deterministic shots: English copy regardless of the machine's
    // system locale.
    'app_locale_preference': 'en',
    ...prefs,
  });
  await tester.binding.setSurfaceSize(const Size(390, 844));
  await pumpLocalizedApp(
    tester,
    const TwitterFeedScreen(),
    responses: _responses(posts: empty ? <Object>[] : _feedPosts()),
    appTheme: true,
    onSend: (EngineRequest request) =>
        sentOps?.add('${request.module}.${request.operation}'),
    outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
  );
  await _settle(tester);
}

void main() {
  IntegrationTestWidgetsFlutterBinding.ensureInitialized();

  testWidgets('home feed: posts, activity card, tuning prompt', (tester) async {
    final List<String> sentOps = <String>[];
    await _pumpFeed(
      tester,
      sentOps: sentOps,
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
        // A repeat visitor under an unpinned tag: the subscribe prompt
        // has a true story to tell ("you keep coming back").
        'feed_tuning_data': jsonEncode(<String, Object?>{
          'visits': <String, int>{'identification': 4},
          'lowRated': <String, int>{},
          'answered': <String>[],
        }),
        // Epoch-ancient, so the 24h cooldown does not silence the
        // prompt — the shot must show what a prompt looks like.
        'feed_tuning_last_shown': 1000,
      },
    );
    // Diagnostic: what the screen actually asked the engine for, and
    // what it drew. A shot of an empty feed is only trustworthy once
    // the request path is proven.
    final ProviderContainer probe = ProviderScope.containerOf(
      tester.element(find.byType(TwitterFeedScreen)),
    );
    // ignore: avoid_print
    print(
      'PROBE ops=${sentOps.join(",")} cards=${find.byType(TwitterPostCard).evaluate().length} pinned=${probe.read(pinnedTagsProvider).join("|")} '
      'prefs=${(await SharedPreferences.getInstance()).getKeys().join(",")}',
    );
    await _capture(tester, 'feed_home_tailored');

    // The same feed at the doctrine's narrowest checked width: the
    // responsive row of the gate table, as pixels.
    await tester.binding.setSurfaceSize(const Size(320, 640));
    await _settle(tester);
    await _capture(tester, 'feed_home_narrow');
  });

  testWidgets('cold start: empty Home offers the interest picker', (
    tester,
  ) async {
    await _pumpFeed(
      tester,
      empty: true,
      prefs: <String, Object>{
        // No pins, no prompt history: the true first-run state.
      },
    );
    await _capture(tester, 'feed_cold_start');

    // Open the picker the card offers, and capture the sheet.
    await tester.tap(find.text('Pick interests'));
    await _settle(tester);
    expect(find.byType(InterestPickerSheet), findsOneWidget);
    await _capture(tester, 'interest_picker_sheet');
  });

  testWidgets('tag browser: trending-first discovery', (tester) async {
    await _pumpFeed(
      tester,
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
      },
    );
    // The add-tag button lives in the horizontal rail and sits off the
    // visible strip at phone width; a plain tap hits empty space and
    // the "sheet" shot silently captures the feed instead (it did —
    // the judgment pass caught the lying PNG). Scroll it into view,
    // then prove the sheet opened before spending a capture on it.
    final Finder addTag = find.byTooltip('Join universe');
    await tester.ensureVisible(addTag);
    await tester.pump(const Duration(milliseconds: 400));
    await tester.tap(addTag);
    await _settle(tester);
    expect(find.text('Active now'), findsOneWidget,
        reason: 'the trending-first section must be on screen — a shot '
            'of the feed under the name tag_browser_sheet.png is a lie');
    await _capture(tester, 'tag_browser_sheet');
  });
}
