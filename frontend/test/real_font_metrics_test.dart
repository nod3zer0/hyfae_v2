import 'package:flutter/material.dart';
import 'package:flutter/services.dart' show ByteData, FontLoader, rootBundle;
import 'package:flutter_test/flutter_test.dart';

/// Why this file exists: the doctrine says a widget test cannot measure text,
/// and for five screenshot passes that sentence decided which defects were
/// investigable at all — label fit, truncation, a chip that loses its `#` — and
/// which were left to the linux embed, because "the test font is Ahem" reads
/// like a wall.
///
/// It is a wall only for the font you are given. `flutter_test` draws Ahem, one
/// 1em square per glyph, so a measured width says how many characters a string
/// has and nothing else. But the app bundles its own Inter as ordinary assets,
/// `rootBundle` serves pubspec assets to a widget test, and `FontLoader` loads
/// them into the test engine — which means real glyph advances are available in
/// the ~450-test suite, in milliseconds, without a desktop embed.
///
/// So the sentence is true about a default and false about a limit, and the
/// difference decides where future legibility assertions can live. That is
/// worth pinning: the two numbers below are the wall and the door, and the
/// recipe is executable rather than prose.
///
/// One hazard worth naming, because it is the kind that silently rewrites a
/// suite: load the font under a probe family (`InterProbe` here). Loading it as
/// `Inter` — the family `AppTheme` names — would give every later test in the
/// file real metrics, and a suite whose layout changes depending on whether an
/// earlier test loaded a font is worse than a suite that cannot measure.
void main() {
  const String label = 'Corrections';
  const double size = 12;

  Future<double> widthOf(WidgetTester tester, TextStyle style) async {
    // `Center` rather than a bare child: unconstrained, the paragraph box is
    // handed the viewport's width and the measurement returns 800 — the number
    // the first version of this probe printed for BOTH fonts, which is how it
    // nearly reported "loading the font changed nothing".
    await tester.pumpWidget(
      Directionality(
        textDirection: TextDirection.ltr,
        child: Center(child: Text(label, style: style)),
      ),
    );
    return tester.getSize(find.text(label)).width;
  }

  testWidgets('the test font measures characters, not words', (tester) async {
    final double ahem = await widthOf(tester, const TextStyle(fontSize: size));
    // One 1em square per glyph, exactly: 11 characters at 12px is 132px, which
    // is why no amount of careful widget-test arithmetic ever told anyone
    // whether the Czech tab label fits.
    expect(ahem, label.length * size);
  });

  testWidgets('the app ships its own font, and a test can load it', (
    tester,
  ) async {
    final ByteData ttf = await rootBundle.load(
      'assets/fonts/Inter-Regular.ttf',
    );
    // `addFont` takes a Future; the bytes are already here, so `Future.value`
    // rather than another import for a synchronous wrapper.
    await (FontLoader(
      'InterProbe',
    )..addFont(Future<ByteData>.value(ttf))).load();

    final double inter = await widthOf(
      tester,
      const TextStyle(fontFamily: 'InterProbe', fontSize: size),
    );

    // Less than half the Ahem box: Ahem overstates this word by ~2x, so every
    // fit conclusion drawn from it was drawn in the wrong direction.
    expect(inter, lessThan(label.length * size * 0.6));
    // And the same number the linux embed measures for the same word at the
    // same size (66.3px), i.e. loading worked rather than merely not throwing:
    // a failed load falls back to Ahem and would report 132.
    expect(inter, closeTo(66.3, 0.5));
  });
}
