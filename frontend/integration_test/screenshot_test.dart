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
import 'package:frontend/modules/twitter/twitter_compose_screen.dart';
import 'package:frontend/modules/twitter/twitter_feed_screen.dart';
import 'package:frontend/modules/twitter/widgets/interest_picker_sheet.dart';
import 'package:frontend/modules/twitter/widgets/twitter_post_card.dart';
import 'package:frontend/shared/providers/backfill_status_provider.dart';
import 'package:frontend/shared/providers/pinned_tags_provider.dart';
import 'package:frontend/shared/theme/hyfae_tokens.dart';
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
Map<String, Map<String, Object?>> _responses({
  List<Object>? posts,
  List<Object>? notifications,
}) {
  final List<Object> notes = notifications ?? _notificationItems();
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
    // The per-card and per-chrome reads. This is NOT decoration: the
    // mock answers an op it has no entry for with an `ack` only, so an
    // un-canned QUERY hangs until the 4s timeout - and riverpod then
    // RETRIES, so a request can land after the test's engine shut down
    // and error with nobody listening. That leaked zone error surfaced
    // as a late failure blamed on an unrelated earlier test (this run
    // proved it). Canning every op also makes the shots honest: the
    // cards show their loaded states, which is what is under review.
    'moderation.postLabels': <String, Object?>{
      'trusted': <Object>[],
      'untrusted': <Object>[],
      'applied': <Object>[],
      'prompt': <Object>[],
    },
    'community.list': <String, Object?>{'notes': <Object>[]},
    'post.getContext': <String, Object?>{'contexts': <Object>[]},
    'profile.fetch': <String, Object?>{'success': true},
    // Real rows by default: the bell sheet and the notification center
    // both read this one op, and a shot of a list that was never fed
    // anything judges the empty state twice while the layout that holds
    // a title, a preview, a timestamp and an unread marker goes
    // unjudged. Pass `notifications: []` for the empty state on purpose.
    'notification.list': <String, Object?>{
      'items': notes,
      'unreadCount': notes
          .where((Object n) => (n as Map<String, Object?>)['read'] == false)
          .length,
    },
    'post.discoveryFeed': <String, Object?>{'posts': <Object>[]},
    // The Archive Mode want a tag slice fires when it runs out of held
    // posts. It is a COMMAND, but `sendCommand` still awaits its event
    // with a 4s timeout, so leaving it un-canned would stall the
    // backfill bar the tag-slice shot exists to capture.
    'rendezvous.wantlist.broadcast': <String, Object?>{'success': true},
    // One held article, for the wiki-teaser row wherever it renders (the
    // All slice, the cold-start empty state - Home shows posts only).
    'wiki.trending': <String, Object?>{
      'articles': <Object?>[
        <String, Object?>{
          'authorPubkey': _authorPubkey,
          'dTag': 'substrate-pasteurization',
          'wotScore': 2.4,
          'revision': <String, Object?>{
            'id': 'rev-1',
            'dTag': 'substrate-pasteurization',
            'title': 'Substrate pasteurization',
            'content':
                'Pasteurized straw: hold at 60-80 C, never boil '
                'it - the sugars caramelize and invite contaminants.',
            'tags': <String>['cultivation'],
            'authorPubkey': _authorPubkey,
            'createdAt': 1770000000,
            'forkOf': '',
            'rawEvent': '',
          },
        },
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

/// Notification rows for the bell sheet and the center.
///
/// Four kinds, not four copies: three that carry a preview line (a
/// comment, a rating, a mention) and one that does not (a friend
/// request), one already read so the read styling and the unread
/// marker are BOTH in the frame, and ages spread across minutes, hours
/// and days so the timestamp formatting is exercised rather than the
/// one bucket the fixture happened to pick.
List<Object> _notificationItems() => <Object>[
  _notificationRow(
    id: 'n1',
    type: 'post.commented',
    secondsAgo: 40 * 60,
    payload: <String, Object?>{
      'rootId': 'p1',
      'excerpt':
          'Two days longer than I would have guessed. Do you mist twice a day?',
    },
  ),
  _notificationRow(
    id: 'n2',
    type: 'post.rated',
    secondsAgo: 3 * 60 * 60,
    payload: <String, Object?>{'postId': 'p4', 'quality': 4.2},
  ),
  _notificationRow(
    id: 'n3',
    type: 'post.mentioned',
    secondsAgo: 2 * 24 * 60 * 60,
    payload: <String, Object?>{
      'postId': 'p8',
      'onPostId': 'p1',
      'by': _authorPubkey,
      'excerpt': 'the moisture rule here matches my blocks exactly',
    },
  ),
  _notificationRow(
    id: 'n4',
    type: 'friendship.request.received',
    secondsAgo: 6 * 24 * 60 * 60,
    payload: <String, Object?>{},
    read: true,
  ),
];

Map<String, Object?> _notificationRow({
  required String id,
  required String type,
  required Map<String, Object?> payload,
  required int secondsAgo,
  bool read = false,
}) => <String, Object?>{
  'id': id,
  'module': type.split('.').first,
  'type': type,
  'payload': payload,
  'createdAt': DateTime.now().millisecondsSinceEpoch ~/ 1000 - secondsAgo,
  'read': read,
};

/// Renders the boundary to a PNG on disk. pixelRatio 2 keeps the shots
/// legible when reviewed zoomed to real size.
Future<void> _capture(WidgetTester tester, String name) async {
  // Every shot pays this: a PNG of an overflowing layout is a photo of
  // a bug, and the review pass would have to notice it in the stripes.
  // Overflow and uncaught provider errors arrive as pending exceptions
  // on the tester, so they are asserted here, once, for every surface.
  final Object? pending = tester.takeException();
  expect(pending, isNull, reason: 'layout/framework error before $name');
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

/// Closes whatever sheet or pushed screen is on top. NOT `pageBack`:
/// that helper looks for a back BUTTON (Cupertino chrome) and a modal
/// bottom sheet has none, so it fails the test instead of popping.
Future<void> _popTop(WidgetTester tester) async {
  tester.state<NavigatorState>(find.byType(Navigator).first).pop();
  await _settle(tester);
}

/// The page a tag slice would actually receive: every post carries [tag],
/// and the posts stay distinct.
///
/// The mock answers `post.feed` with whatever page it was handed and
/// ignores the tags in the request, so a slice shot fed the whole feed
/// photographs untagged posts and reads as "the slice does not filter"
/// - a claim this PNG can neither support nor refute (whether the tag
/// rides the request is a wire question, pinned by
/// tag_feed_rank_wire_test.dart). What the PNG CAN show is what a
/// filtered page looks like, so the fixture IS one: the tag added to
/// every row, each row keeping its own body and its own other tags (a
/// slice's posts may carry several tags; that is normal).
///
/// Whole page rather than the three posts that happen to carry the tag:
/// a feed that fits on one screen cannot scroll, and the slice's backfill
/// want fires from the SCROLL listener - the first run of that test
/// measured `maxScrollExtent == 0`, so no want, no bar, no artifact.
/// Duplicating the short page instead would have overflowed the list
/// while photographing the same post three times, which judges nothing.
List<Object> _taggedPage(String tag) => <Object>[
  for (final Object row in _feedPosts()) _withTag(row, tag),
];

Object _withTag(Object row, String tag) {
  final Map<String, Object?> copy = Map<String, Object?>.of(
    row as Map<String, Object?>,
  );
  final Map<String, Object?> note = Map<String, Object?>.of(
    copy['note']! as Map<String, Object?>,
  );
  final List<Object?> tags = List<Object?>.of(note['Tags']! as List<Object?>);
  if (!tags.contains(tag)) tags.add(tag);
  note['Tags'] = tags;
  copy['note'] = note;
  return copy;
}

Future<void> _pumpFeed(
  WidgetTester tester, {
  Map<String, Object> prefs = const <String, Object>{},
  bool empty = false,
  List<Object>? notifications,
  List<String>? sentOps,
  List<Object>? posts,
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
    responses: _responses(
      posts: empty ? <Object>[] : (posts ?? _feedPosts()),
      notifications: notifications,
    ),
    appTheme: true,
    onSend: (EngineRequest request) =>
        sentOps?.add('${request.module}.${request.operation}'),
    outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
  );
  await _settle(tester);
}

/// The rail's selected chip must be READABLE, not merely present.
///
/// `tag_slice_cs.png` showed the chip clipped at the screen's left edge:
/// "cultivation" with the `#` and half the border off-screen. Every
/// finder in this file passed — the widget is there and laid out, it is
/// just positioned partly outside the viewport, which is precisely the
/// class of thing a passing test cannot see.
void _expectTagChipReadable(WidgetTester tester, String label) {
  final Finder rail = find.byWidgetPredicate(
    (Widget w) => w.runtimeType.toString() == '_TagRail',
  );
  // The state first, because it is the cause: the rail is a scroll view
  // and its offset outlives a rebuild. Measured, not inferred from the
  // PNG - and measured here rather than by eye because the first version
  // of this check asserted `chip.left >= 0`, which PASSED on the shot
  // where the `#` was visibly cut: the label's box sat a couple of
  // pixels inside the edge while its first glyph did not.
  final double offset = tester
      .state<ScrollableState>(
        find.descendant(of: rail, matching: find.byType(Scrollable)).first,
      )
      .position
      .pixels;
  expect(
    offset,
    0.0,
    reason:
        'opening a slice inserts the chip that NAMES the tag at the '
        "rail's head, so the rail must start at its head; an inherited "
        'offset pushes the identity affordance off screen',
  );
  final Rect chip = tester.getRect(
    find.descendant(of: rail, matching: find.text(label)),
  );
  expect(
    chip.left,
    greaterThan(tester.getRect(rail).left),
    reason:
        '$label is the rail\'s identity chip; clipped at the left edge '
        'it stops naming the slice and reads as a partial word',
  );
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

  testWidgets('scrolled feed: the activity card mid-feed', (tester) async {
    await _pumpFeed(
      tester,
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
      },
    );
    // Scroll past the interleave: the activity card for a not-yet-
    // followed active tag sits among the posts (the wiki-teaser rail
    // opens the page at the top, so it is in the first shot instead).
    await tester.drag(find.byType(CustomScrollView), const Offset(0, -1400));
    await _settle(tester);
    await _capture(tester, 'feed_scrolled');
  });

  testWidgets('interaction state: the rating panel opens', (tester) async {
    await _pumpFeed(
      tester,
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
      },
    );
    // The compass rating panel, opened the way a reader opens it.
    await tester.tap(find.text('Rate').first);
    await _settle(tester);
    // Assert the panel is OPEN, not just that nothing threw: a tap can
    // miss silently (see the tag-slice test), and a photo of a closed
    // panel labelled rating_panel.png is the lying artifact this tier
    // exists to catch. The drag hint is the panel's own visible copy.
    expect(
      find.textContaining('Drag the dot to where this post sits'),
      findsOneWidget,
      reason: 'the compass panel must be open in this PNG',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'opening the rating panel must not break layout',
    );
    await _capture(tester, 'rating_panel');
  });

  testWidgets('interaction state: a tag chip opens the tag slice', (
    WidgetTester tester,
  ) async {
    await _pumpFeed(
      tester,
      // The page the slice would get, not the raw feed (see
      // _taggedPage: the mock cannot filter, so the artifact must at
      // least not accidentally photograph the wrong page - and it has
      // to overflow the viewport to be able to scroll at all).
      posts: _taggedPage('cultivation'),
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
      },
    );
    // The slice with the most chrome: backfill status, filter dial,
    // the tag's own posts. The chip must be the one ON A POST CARD:
    // the wiki-teaser card above the posts carries the same tag text,
    // and its chip opens the article - this test's first run
    // photographed a wiki article and called it tag_slice.png, the
    // exact lying artifact this tier exists to catch.
    final Finder chip = find
        .descendant(
          of: find.byType(TwitterPostCard).first,
          matching: find.text('#cultivation'),
        )
        .first;
    // NO ensureVisible here, deliberately: its default alignment parks
    // the target at the viewport's leading edge, and this page's header
    // is a pinned SliverAppBar, so "into view" meant "under the app
    // bar" - the tap then landed on the header. `warnIfMissed` cannot
    // see that: under this binding `hitTestOnBinding` probes the
    // binding's implicit view, which is NOT the resized view the app
    // renders into, so it reports the view and nothing else for every
    // point on screen. Only an assertion on what the tap CHANGES can
    // tell a landed tap from a missed one - so that is what follows.
    await tester.tap(chip);
    await _settle(tester);

    // Proof the slice opened, read off the state the rail carries.
    // `find.byType(BackfillStatusBar)` was the first guess here and it
    // cannot work: with no backfill query in flight the bar renders
    // `SizedBox.shrink()`, a zero-size RenderBox reports
    // `visible == false`, and every finder skips offstage candidates -
    // so a widget that is CORRECTLY empty is invisible to a type finder
    // and its absence proves nothing either way.
    expect(
      find.byWidgetPredicate(
        (Widget w) =>
            w.runtimeType.toString() == '_TagRail' &&
            // ignore: avoid_dynamic_calls
            (w as dynamic).activeTag == 'cultivation',
      ),
      findsOneWidget,
      reason: 'the rail must report the cultivation slice as the active one',
    );
    expect(
      find.byType(TwitterPostCard),
      findsWidgets,
      reason: 'the slice must show the tag posts, not an empty page',
    );
    for (final TwitterPostCard card in tester.widgetList<TwitterPostCard>(
      find.byType(TwitterPostCard),
    )) {
      expect(
        card.post.tags,
        contains('cultivation'),
        reason:
            'a tag slice photographed over an untagged post is the '
            'wrong page, whatever the PNG seems to prove',
      );
    }
    // The identity the first pass found missing: a page of posts with
    // no chip selected and no tag named anywhere in the chrome. State
    // is not enough for an artifact - the tag must be READABLE, and its
    // exit drawn.
    final Finder rail = find.byWidgetPredicate(
      (Widget w) => w.runtimeType.toString() == '_TagRail',
    );
    expect(
      find.descendant(of: rail, matching: find.text('#cultivation')),
      findsOneWidget,
      reason: 'the open slice must name its tag in the rail',
    );
    expect(
      find.descendant(of: rail, matching: find.byIcon(Icons.close)),
      findsOneWidget,
      reason: 'the chip must carry its way out, not just its name',
    );
    // And it must be readable in the chrome that cannot scroll away, not
    // only in a chip among chips.
    expect(
      find.descendant(
        of: find.byType(SliverAppBar),
        matching: find.text('#cultivation'),
      ),
      findsOneWidget,
      reason: 'the pinned title must name the open tag',
    );
    expect(
      find.text('Reading tag'),
      findsOneWidget,
      reason: 'the title must say what kind of view this is',
    );
    _expectTagChipReadable(tester, '#cultivation');

    // The page must actually scroll before anything can be proved about
    // scrolling: a short page reports maxScrollExtent 0, no scroll
    // notification is ever emitted, and the backfill want silently never
    // fires. This assertion is the difference between "the bar is broken"
    // and "the fixture was too short to test it" - the first run of this
    // test had no such line and reported the wrong conclusion.
    //
    // The feed's own Scrollable: this Flutter's CustomScrollView is not a
    // StatefulWidget, so `state<ScrollableState>` on IT throws, and
    // pre-order puts the feed's scroll view before the rail's horizontal
    // one, so the descendant lookup's `.first` is the right one.
    final ScrollPosition position = tester
        .state<ScrollableState>(
          find
              .descendant(
                of: find.byType(CustomScrollView),
                matching: find.byType(Scrollable),
              )
              .first,
        )
        .position;
    expect(
      position.maxScrollExtent,
      greaterThan(0),
      reason:
          'the fixture must overflow the viewport or the slice\'s '
          'scroll-triggered behavior cannot be observed at all',
    );

    // The slice's own distinctive state, now on screen: running out of
    // the tag's held posts asks the network for its history (the
    // Archive Mode want), and the bar says so while it waits.
    //
    // The want fires from a scroll listener behind a 300 ms debounce,
    // and under this live binding that is a REAL timer - pumped
    // durations advance the frame clock, not the wall clock - so the
    // beat below is real time.
    await tester.drag(find.byType(CustomScrollView), const Offset(0, -6000));
    await _settle(tester);
    await Future<void>.delayed(const Duration(milliseconds: 600));
    await tester.pump();
    final ProviderContainer probe = ProviderScope.containerOf(
      tester.element(find.byType(TwitterFeedScreen)),
    );
    expect(
      probe
          .read(backfillStatusProvider)
          .values
          .where((BackfillQueryStatus s) => s.state == BackfillState.started),
      isNotEmpty,
      reason:
          'a tag slice that ran out of held posts must ask the network '
          'for its history; with no query the bar has nothing to show',
    );
    // Back to the top so the bar is in frame for the artifact (it sits
    // under the rail, not at the end of the list), and the copy is
    // asserted as VISIBLE copy rather than a widget type, because the
    // bar renders SizedBox.shrink() when it has nothing to say.
    await tester.drag(find.byType(CustomScrollView), const Offset(0, 6000));
    await _settle(tester);
    expect(
      find.text('Querying network...'),
      findsOneWidget,
      reason:
          'the tag slice that ran out of held posts must show the '
          'backfill bar - without it this PNG is a feed, not a slice',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the tag slice must lay out clean',
    );
    await _capture(tester, 'tag_slice');
  });

  testWidgets('surfaces: menu, notifications, subscriptions, compose', (
    WidgetTester tester,
  ) async {
    await _pumpFeed(
      tester,
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
      },
    );
    await tester.tap(find.byTooltip('Menu'));
    await _settle(tester);
    // The menu is ten destinations + three settings: a sheet that
    // clips them (it did - 231px of overflow) is not a compact menu,
    // it is unreachable content. Asserted, so the fix cannot regress
    // into a passing run.
    expect(
      tester.takeException(),
      isNull,
      reason: 'the menu sheet must lay out its whole list',
    );
    await _capture(tester, 'menu_sheet');
    await _popTop(tester);

    await tester.tap(find.byIcon(Icons.notifications_none));
    await _settle(tester);
    // A pushed screen, not a sheet - the artifact says so (an artifact
    // named for the wrong container is how a bad shot gets defended).
    // And it must be the LIST, not the empty state wearing the list's
    // name: this shot was fed nothing for a whole pass, so the harness
    // photographed "nothing yet" twice (bell sheet and center) while the
    // row layout - icon, title, preview, timestamp, unread marker -
    // never appeared in any artifact at all.
    expect(
      find.text('history'),
      findsOneWidget,
      reason: 'the center must show its history section, not its empty state',
    );
    expect(
      find.text('comment on your post'),
      findsOneWidget,
      reason: 'a notification row must render its own title',
    );
    expect(
      find.textContaining('mist twice a day'),
      findsOneWidget,
      reason: 'a comment notification must show the comment it names',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'notification rows must lay out at phone width',
    );
    await _capture(tester, 'notifications_center');
    await _popTop(tester);

    // The rail scrolls horizontally; at phone width the subscriptions
    // chip sits past the edge, and a tap on an off-screen chip warns
    // and captures the wrong thing (this harness has been fooled once).
    final Finder subs = find.text('Subscriptions');
    await tester.ensureVisible(subs);
    await tester.pump(const Duration(milliseconds: 400));
    await tester.tap(subs);
    await _settle(tester);
    await _capture(tester, 'subscriptions_surface');
    await _popTop(tester);

    await tester.tap(find.byIcon(Icons.add));
    await _settle(tester);
    expect(
      find.byType(TwitterComposeScreen),
      findsOneWidget,
      reason: 'the compose shot must be the compose screen',
    );
    await _capture(tester, 'compose_screen');
  });

  testWidgets('interaction state: the composer WITH content in it', (
    WidgetTester tester,
  ) async {
    // Why this shot exists: every other compose artifact photographs the
    // EMPTY composer, so the submit chip's DISABLED state was the only one
    // ever looked at — and its ENABLED state was accent-on-accentDim at
    // 2.17:1, the screen's primary action being unreadable in exactly the
    // state a submission happens in. A tier that only appears when the user
    // has typed is a tier no empty-form screenshot can review.
    await _pumpFeed(tester);
    await tester.tap(find.byIcon(Icons.add));
    await _settle(tester);

    // enterText does not pump, and the chip's enabled state is decided at
    // build (the lesson twitter_create_failure_test learned the hard way).
    await tester.enterText(
      find.byType(TextField).first,
      'Pinned the rye at 4% by weight and moved it to the shelf.',
    );
    await _settle(tester);

    final Text submit = tester.widget<Text>(find.text('Sprout'));
    expect(
      submit.style?.color,
      HyfaeTokens.chipLabelSelected,
      reason:
          'the enabled primary action must not wear the accent label that '
          'measures 2.17:1 on the accentDim chip',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'a filled composer must lay out at phone width',
    );
    await _capture(tester, 'compose_filled');
  });

  testWidgets('notification center: the empty state, named as such', (
    tester,
  ) async {
    // The empty state is worth its own artifact - it is what most new
    // nodes see first, and "never a spinner forever" is a claim only a
    // picture can settle - but it gets a name that says so. Photograph-
    // ing it under the name `notifications_center` is how an empty mock
    // spent a whole pass pretending to review the list.
    await _pumpFeed(tester, notifications: <Object>[]);
    await tester.tap(find.byIcon(Icons.notifications_none));
    await _settle(tester);
    expect(
      find.textContaining('nothing yet'),
      findsOneWidget,
      reason: 'this artifact exists to judge the empty state',
    );
    // Legibility is part of what the shot judges, and the PNG cannot be
    // argued with on a ratio (theme_contrast_test.dart measures; this
    // pins that the state message wears the tier that passes). The same
    // _Message renders load ERRORS, so "dim" here would be an error the
    // user cannot read.
    final Text stateMessage = tester.widget<Text>(
      find.textContaining('nothing yet'),
    );
    expect(
      stateMessage.style?.color,
      HyfaeTokens.textSecondary,
      reason:
          'an empty state explains itself; the decoration tier is '
          'for timestamps, not for the sentence the screen exists to say',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the empty center must lay out clean',
    );
    await _capture(tester, 'notifications_center_empty');
    await _popTop(tester);
  });

  testWidgets('czech copy: the strings that fit in English must fit here', (
    WidgetTester tester,
  ) async {
    // The classic Flutter l10n failure is not a missing string, it is
    // a string that renders: Czech runs longer than English and
    // overflows chips, buttons and rows that were measured in English.
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'cs',
      'pinned_feed_tags': <String>['mycologie', 'kvaseni'],
      'feed_tuning_data': jsonEncode(<String, Object?>{
        'visits': <String, int>{'identifikace': 4},
        'lowRated': <String, int>{},
        'answered': <String>[],
      }),
      'feed_tuning_last_shown': 1000,
    });
    await tester.binding.setSurfaceSize(const Size(390, 844));
    await pumpLocalizedApp(
      tester,
      const TwitterFeedScreen(),
      responses: _responses(posts: _feedPosts()),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    await _capture(tester, 'feed_home_cs');

    // Tooltips are copy too: the Czech string is not the English one,
    // so the finder must speak Czech (an English finder here would
    // match nothing and the shot would be the feed again).
    final Finder addTag = find.byTooltip('Přidat štítek ke sledování');
    await tester.ensureVisible(addTag);
    await tester.pump(const Duration(milliseconds: 400));
    await tester.tap(addTag);
    await _settle(tester);
    expect(
      find.text('Procházet štítky'),
      findsOneWidget,
      reason: 'the Czech tag browser must be open before capturing',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'Czech copy must not overflow the sheet',
    );
    await _capture(tester, 'tag_browser_cs');
    await _popTop(tester);

    // The open tag slice, in Czech. Its title is new copy in a pinned
    // bar at title size, and the English shot cannot vouch for it:
    // Czech runs longer, and a title that fits in English and elides
    // here is exactly the failure this test exists to catch.
    await tester.tap(
      find
          .descendant(
            of: find.byType(TwitterPostCard).first,
            matching: find.text('#cultivation'),
          )
          .first,
    );
    await _settle(tester);
    expect(
      find.text('Čtete štítek'),
      findsOneWidget,
      reason: 'the Czech title must name the slice the reader is in',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the Czech slice title must fit the pinned bar',
    );
    // The clipped chip was seen HERE, in the Czech artifact, and nowhere
    // else: longer rail labels push the scroll offset past the chip's
    // left edge, so the English shot cannot vouch for it.
    _expectTagChipReadable(tester, '#cultivation');
    await _capture(tester, 'tag_slice_cs');
  });

  testWidgets('czech cold start', (WidgetTester tester) async {
    SharedPreferences.setMockInitialValues(<String, Object>{
      'app_locale_preference': 'cs',
    });
    await tester.binding.setSurfaceSize(const Size(390, 844));
    await pumpLocalizedApp(
      tester,
      const TwitterFeedScreen(),
      responses: _responses(posts: <Object>[]),
      appTheme: true,
      outerWrap: (Widget app) => RepaintBoundary(key: _shotRootKey, child: app),
    );
    await _settle(tester);
    await _capture(tester, 'cold_start_cs');
  });

  testWidgets('280dp: the doctrine narrowest width, worst case', (
    tester,
  ) async {
    await _pumpFeed(
      tester,
      prefs: <String, Object>{
        'pinned_feed_tags': <String>['mycology', 'fermentation'],
      },
    );
    await tester.binding.setSurfaceSize(const Size(280, 600));
    await _settle(tester);
    await _capture(tester, 'feed_280');

    // The slice title at the narrowest checked width too. It is new copy
    // at TITLE size in a pinned bar with three actions beside it, which
    // is the exact arrangement that gets squeezed; the phone-width shot
    // cannot speak for it, and an overflow here would be an overflow in
    // the chrome that never scrolls away.
    await tester.tap(
      find
          .descendant(
            of: find.byType(TwitterPostCard).first,
            matching: find.text('#cultivation'),
          )
          .first,
    );
    await _settle(tester);
    expect(
      find.text('Reading tag'),
      findsOneWidget,
      reason: 'the slice must name itself at 280 as well',
    );
    expect(
      tester.takeException(),
      isNull,
      reason: 'the slice title must not overflow the pinned bar at 280',
    );
    _expectTagChipReadable(tester, '#cultivation');
    await _capture(tester, 'tag_slice_280');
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
    final Finder addTag = find.byTooltip('Add a tag to follow');
    await tester.ensureVisible(addTag);
    await tester.pump(const Duration(milliseconds: 400));
    await tester.tap(addTag);
    await _settle(tester);
    expect(
      find.text('Active now'),
      findsOneWidget,
      reason:
          'the trending-first section must be on screen — a shot '
          'of the feed under the name tag_browser_sheet.png is a lie',
    );
    await _capture(tester, 'tag_browser_sheet');
  });
}
