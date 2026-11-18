import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'package:frontend/shared/theme/app_theme.dart';
import 'package:frontend/shared/widgets/avatar_widget.dart';

/// The fallback face of an avatar — what a person looks like when the app holds
/// no picture of them — used to be composed by each call site out of a free
/// `initials:` string. Eight sites produced eight rules, so one person wore a
/// different face per screen: "MA" in the feed (the first two CHARACTERS of the
/// nickname), "M" in the editor, a person glyph in the profile header (a
/// hand-rolled Container, the only avatar with a hero ring), the literal 'U' in
/// search results, a public-key fragment in the DM list, the entire nickname in
/// the wiki header (a 15-character string in a 20px circle, painted over the
/// text beside it), and a Material `CircleAvatar` speaking its own dialect in
/// the author trust sheet.
///
/// `AvatarWidget(name:)` is the seam. These tests are the rule, written down as
/// measurements so the drift cannot come back by way of a call site that "just
/// needs the initials".
void main() {
  Future<void> mount(WidgetTester tester, AvatarWidget avatar) async {
    await tester.pumpWidget(
      MaterialApp(
        home: Scaffold(body: Center(child: avatar)),
      ),
    );
  }

  testWidgets('the mark is the name\'s first character, uppercased', (
    WidgetTester tester,
  ) async {
    await mount(tester, const AvatarWidget(name: 'marta vosahlova'));
    expect(find.text('M'), findsOneWidget);
    // …and only that. The parameter cannot be handed a whole name and get away
    // with it, which is what the wiki header did.
    expect(find.textContaining('M', findRichText: true), findsOneWidget);
  });

  testWidgets('no name renders the glyph, never a placeholder letter', (
    WidgetTester tester,
  ) async {
    for (final String? name in <String?>[null, '', '   ']) {
      await mount(tester, AvatarWidget(name: name));
      expect(find.byIcon(Icons.person), findsOneWidget);
      // The old fallbacks, all of them: '?', 'U', 'A', 'AN' and a key fragment
      // are a placeholder standing where content will go. "no Text at all" is
      // the assertion that excludes every one of them at once, including the
      // ones nobody has thought of yet.
      expect(find.byType(Text), findsNothing);
      expect(
        tester.takeException(),
        isNull,
        reason:
            'an absent or blank name must not throw — the hand-rolled '
            'substring(0, 1) this replaces threw a RangeError on the empty '
            'string, i.e. an author with a kind-0 record whose name was blank '
            'crashed the wiki version list',
      );
    }
  });

  testWidgets('the mark is never smaller than the type scale\'s own floor', (
    WidgetTester tester,
  ) async {
    // The radii the app actually asks for. `radius * 0.7` — the old rule — put
    // 7.7px in the post preview and 9.8px in the post card: under the app's own
    // 11px floor, on its most repeated element, and invisible to the ratchet
    // because a derived size is not a literal for a regex to catch.
    final double floor = HyfaeText.label.fontSize!;
    for (final double radius in <double>[10, 11, 14, 16, 20, 24, 36, 40]) {
      await mount(tester, AvatarWidget(name: 'M', radius: radius));
      final double size = tester.widget<Text>(find.text('M')).style!.fontSize!;
      expect(
        size,
        greaterThanOrEqualTo(floor),
        reason:
            'radius $radius drew its mark at ${size}px, under the ${floor}px '
            'floor every other line in the app obeys',
      );
    }
  });

  testWidgets('the first character is a character, not a code unit', (
    WidgetTester tester,
  ) async {
    // `substring(0, 1)` takes half a surrogate pair: a name beginning with an
    // emoji drew a lone surrogate (a replacement box) where the initial should
    // be. `runes` takes a code point.
    await mount(tester, const AvatarWidget(name: '🌱 gardener'));
    expect(find.text('🌱'), findsOneWidget);
    expect(tester.takeException(), isNull);

    // And a non-ASCII initial is not mangled on the way to uppercase.
    await mount(tester, const AvatarWidget(name: 'útvalek'));
    expect(find.text('Ú'), findsOneWidget);
  });

  testWidgets('the ring is one rule about size, not one decision per call site', (
    WidgetTester tester,
  ) async {
    // Dense list avatars keep the hairline (solid accent rings on every row of a
    // feed would turn it into a field of green circles); the two hero avatars —
    // the profile header and the editor's preview of it — take the header's own
    // 2px accent ring, which is the fix for the header having had a heavier ring
    // than the screen that previews it.
    // Scoped to the widget's own box: a bare find.byType(Container) walks the
    // whole tree, and Scaffold/Material put Containers in it.
    BoxDecoration ring(WidgetTester tester) {
      final Finder box = find.descendant(
        of: find.byType(AvatarWidget),
        matching: find.byType(Container),
      );
      expect(box, findsOneWidget);
      return tester.widget<Container>(box).decoration! as BoxDecoration;
    }

    for (final double radius in <double>[10, 11, 14, 16, 20, 24]) {
      await mount(tester, AvatarWidget(name: 'M', radius: radius));
      final Border border = ring(tester).border! as Border;
      expect(border.top.color, HyfaeColors.borderActive, reason: 'r $radius');
      expect(border.top.width, 1, reason: 'r $radius');
    }

    for (final double radius in <double>[28, 36, 40]) {
      await mount(tester, AvatarWidget(name: 'M', radius: radius));
      final Border border = ring(tester).border! as Border;
      expect(border.top.color, HyfaeColors.accent, reason: 'r $radius');
      expect(border.top.width, 2, reason: 'r $radius');
    }
  });
}
