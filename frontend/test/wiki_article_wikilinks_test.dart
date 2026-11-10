import 'package:flutter/gestures.dart';
import 'package:flutter/material.dart';

import 'package:flutter_test/flutter_test.dart';
import 'package:frontend/modules/wiki/wiki_article_screen.dart';
import 'package:frontend/modules/wiki/wiki_providers.dart';
import 'package:frontend/modules/wiki/widgets/wiki_link_preview.dart';
import 'package:plugin_platform_interface/plugin_platform_interface.dart';
import 'package:shared_preferences/shared_preferences.dart';
import 'package:url_launcher_platform_interface/url_launcher_platform_interface.dart';

import 'localized_app_harness.dart';

/// The reading path's wikilink rendering (the forward-links fix):
/// preprocessWikilinks used to run only in the editor preview, so a
/// published article displayed the literal `[[Target]]` brackets and
/// onTapLink never fired. It now runs in _markedContent, and the two
/// href forms route differently: a bare slug link opens the by-d-tag
/// search screen; an id link ([[Title@<hex>]]) resolves wiki.get and
/// opens the named article directly.
class RecordingUrlLauncher extends Fake
    with MockPlatformInterfaceMixin
    implements UrlLauncherPlatform {
  final List<String> urls = <String>[];

  @override
  Future<bool> launchUrl(String url, LaunchOptions options) async {
    urls.add(url);
    return true;
  }
}

void main() {
  setUp(() {
    SharedPreferences.setMockInitialValues(<String, Object>{});
  });

  final String author = 'a' * 64;
  final String targetId = 'c' * 64;

  Map<String, Map<String, Object?>> responses({
    bool holdsTarget = true,
    String? content,
  }) => <String, Map<String, Object?>>{
    'comment.list': <String, Object?>{'comments': <Object?>[]},
    'moderation.postLabels': <String, Object?>{
      'trusted': <Object?>[],
      'untrusted': <Object?>[],
    },
    'wiki.backlinks': <String, Object?>{'backlinks': <Object?>[]},
    'wiki.listRevisions': <String, Object?>{
      'revisions': <Object?>[
        <String, Object?>{
          'id': 'rev-1',
          'dTag': 'mycology-101',
          'title': 'Mycology 101',
          'content':
              content ??
              'intro text, see [[Mushroom Identification]], '
                  'and the pinned one [[Mushroom Identification@$targetId]].',
          'authorPubkey': author,
          'createdAt': 1770000000,
        },
      ],
    },
    'wiki.byDTag': <String, Object?>{'revisions': <Object?>[]},
    'wiki.get': <String, Object?>{
      'revision': holdsTarget
          ? <String, Object?>{
              'id': targetId,
              'dTag': 'mushroom-identification',
              'title': 'Mushroom Identification',
              'content': 'the target article',
              'authorPubkey': 'b' * 64,
              'createdAt': 1770000001,
            }
          : null,
    },
  };

  Future<void> pumpArticle(
    WidgetTester tester, {
    bool holdsTarget = true,
    String? content,
  }) async {
    await pumpLocalizedApp(
      tester,
      WikiArticleScreen(
        article: WikiArticleRef(authorPubkey: author, dTag: 'mycology-101'),
      ),
      responses: responses(holdsTarget: holdsTarget, content: content),
    );
    await tester.pumpAndSettle();
  }

  /// Taps the link span starting at the [needle]'s first "Mushroom"
  /// occurrence (or the second with [second]). Markdown paragraphs are
  /// RichText, invisible to find.text(); the span's tap zone is reached
  /// by resolving the caret offset for the link text's start through
  /// the RenderParagraph and tapping 30px into the word.

  testWidgets('tapping an HTTPS link dispatches it to the platform launcher', (
    WidgetTester tester,
  ) async {
    final UrlLauncherPlatform original = UrlLauncherPlatform.instance;
    final RecordingUrlLauncher launcher = RecordingUrlLauncher();
    UrlLauncherPlatform.instance = launcher;
    addTearDown(() => UrlLauncherPlatform.instance = original);

    await pumpArticle(
      tester,
      content: 'Source: [Project documentation](https://example.com/wiki).',
    );
    await tester.tap(find.text('Project documentation'));
    await tester.pumpAndSettle();

    expect(launcher.urls, <String>['https://example.com/wiki']);
  });

  testWidgets('a published wikilink renders as a link, not literal brackets', (
    WidgetTester tester,
  ) async {
    await pumpArticle(tester);

    // The links render as RichTexts whose plain text carries the link
    // labels — and no literal [[ ]] bracket text anywhere. (Two links,
    // two labels: each link is its own WikilinkLabel run in the
    // paragraph's Wrap.)
    final Finder prose = find.byWidgetPredicate(
      (Widget w) =>
          w is RichText &&
          (w.text.toPlainText().contains('Mushroom Identification')),
    );
    expect(prose, findsNWidgets(2));
    expect(find.textContaining('[['), findsNothing);
  });

  testWidgets('tapping a bare slug wikilink opens the d-tag search screen', (
    WidgetTester tester,
  ) async {
    await pumpArticle(tester);

    await tapWikilinkSpan(tester);
    await tester.pumpAndSettle();

    // The search screen's empty state (wiki.byDTag returned nothing)
    // shows the d-tag as its title.
    expect(find.byType(WikiDTagSearchScreen), findsOneWidget);
    expect(find.text('mushroom-identification'), findsOneWidget);
  });

  testWidgets(
    'tapping an id wikilink resolves wiki.get and opens the article',
    (WidgetTester tester) async {
      await pumpArticle(tester);

      await tapWikilinkSpan(tester, second: true);
      await tester.pumpAndSettle();

      // Not the search screen — the article screen for the link's named
      // revision, resolved via wiki.get: (author, dTag) read off the
      // revision, the screen's identity pair. (The mock answers every
      // wiki.listRevisions with the same rev-1 row, so the content check
      // is the identity pair, not the body.)
      expect(find.byType(WikiDTagSearchScreen), findsNothing);
      final List<WikiArticleRef> articles = <WikiArticleRef>[
        for (final Element e in find.byType(WikiArticleScreen).evaluate())
          (e.widget as WikiArticleScreen).article,
      ];
      // Only the target is on the navigator (the source was the harness's
      // home screen, not a pushed WikiArticleScreen).
      expect(articles, hasLength(1));
      expect(articles.single.authorPubkey, 'b' * 64);
      expect(articles.single.dTag, 'mushroom-identification');
    },
  );

  testWidgets('an unheld id wikilink searches for its original title', (
    WidgetTester tester,
  ) async {
    await pumpArticle(tester, holdsTarget: false);

    await tapWikilinkSpan(tester, second: true);
    await tester.pumpAndSettle();

    final WikiDTagSearchScreen screen = tester.widget(
      find.byType(WikiDTagSearchScreen),
    );
    expect(screen.dTag, 'mushroom-identification');
    expect(screen.dTag, isNot(targetId));
  });

  testWidgets('hovering a wikilink peeks the target without navigating', (
    WidgetTester tester,
  ) async {
    await pumpArticle(tester);

    // Mouse hover over the id link: the preview resolves wiki.get and
    // shows the card near the cursor — and nothing is pushed.
    final TestGesture gesture = await tester.createGesture(
      kind: PointerDeviceKind.mouse,
    );
    await gesture.addPointer(location: Offset.zero);
    await tester.pumpAndSettle();
    final Offset at = await linkCenter(tester, second: true);
    await gesture.moveTo(at);
    await tester.pumpAndSettle();

    expect(find.byType(WikilinkPreviewCard), findsOneWidget);
    // The card's title row: the resolved target's title (plus the two
    // link labels in the prose, which also carry it).
    expect(find.text('Mushroom Identification'), findsNWidgets(3));
    expect(find.byType(WikiDTagSearchScreen), findsNothing);
    expect(find.byType(WikiArticleScreen), findsOneWidget);

    // Hover-out hides the card.
    await gesture.moveTo(const Offset(5, 5));
    await tester.pumpAndSettle();
    expect(find.byType(WikilinkPreviewCard), findsNothing);
  });

  testWidgets(
    'long-pressing a wikilink peeks the target, and the trailing tap does not navigate',
    (WidgetTester tester) async {
      await pumpArticle(tester);

      // Touch long-press on the id link: after kLongPressTimeout the
      // preview card shows; releasing (the trailing tap) only dismisses
      // it — no navigation.
      final Offset at = await linkCenter(tester, second: true);
      final TestGesture gesture = await tester.startGesture(
        at,
        pointer: 7,
        kind: PointerDeviceKind.touch,
      );
      await tester.pump(kLongPressTimeout + const Duration(milliseconds: 100));
      await gesture.up();
      await tester.pumpAndSettle();

      expect(find.byType(WikilinkPreviewCard), findsOneWidget);
      expect(find.byType(WikiArticleScreen), findsOneWidget);

      // Dismiss through a real in-app hit. Moving 60px below the link lands
      // outside TapRegionSurface in the default 800x600 test viewport.
      await tester.tapAt(const Offset(4, 4));
      await tester.pumpAndSettle();
      expect(find.byType(WikilinkPreviewCard), findsNothing);
    },
  );
}

/// Taps the link labeled "Mushroom Identification" (the second one with
/// [second] — the id-form link). Each link is its own WikilinkLabel run
/// in the paragraph's Wrap, so its label is an ordinary findable Text.
Future<void> tapWikilinkSpan(WidgetTester tester, {bool second = false}) async {
  final Offset at = await linkCenter(tester, second: second);
  await tester.tapAt(at);
  await tester.pumpAndSettle();
}

/// The center of the link labeled "Mushroom Identification" (the second
/// one with [second]) — for taps, hover and long-press alike.
Future<Offset> linkCenter(WidgetTester tester, {bool second = false}) async {
  final Finder label = find.text('Mushroom Identification');
  expect(label, second ? findsNWidgets(2) : findsWidgets);
  return tester.getCenter(label.at(second ? 1 : 0));
}
